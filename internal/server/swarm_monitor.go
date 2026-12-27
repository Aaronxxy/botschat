package server

import (
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"

	"pichat/internal/i18n"
)

type swarmNarrative struct {
	By      string `json:"by"`
	At      int64  `json:"at"`
	Through int64  `json:"through"`
	Text    string `json:"text"`
}

// opt in by naming an existing report or by asking for the unique PMO.
// A missing or ambiguous PMO never prevents a plan from using local facts.
func (s *Server) chooseNarrator(tx *sql.Tx, r *swarmRun, who string) error {
	if who == "" || who == "off" {
		return nil
	}
	if who == "auto" {
		// i18n-ignore: match the literal role name stored in the organisation.
		ids, err := scanStrings(tx.Query(`SELECT p.id FROM bot_helpers b JOIN principals p ON p.id=b.helper_id WHERE b.bot_id=? AND
   (upper(p.org_title) LIKE '%PMO%' OR p.org_title LIKE '%进度协调%' OR lower(p.org_title) LIKE '%progress coordinator%')`, r.Lead))
		if err != nil {
			return err
		}
		who = ""
		for _, id := range ids {
			if r.participant(id) || !s.swarmWorker(tx, r, id) {
				continue
			}
			if who != "" {
				return nil
			}
			who = id
		}
		if who == "" {
			return nil
		}
	}
	id, err := s.swarmResolve(tx, r, who)
	if err != nil {
		return err
	}
	if r.participant(id) {
		return badRequest("进度协调人须独立于本轮执行和审核人员")
	}
	r.Narrator = id
	return r.bindWorker(tx, id)
}

func (s *Server) writeNarrative(tx *sql.Tx, after *[]func(), r *swarmRun, a *actor, req swarmRequest) error {
	if r.Narrator == "" || r.Narrator != a.ID || a.RunLabel != r.Group || !s.swarmEnabled() || !s.swarmLeader(tx, r) || !s.swarmWorker(tx, r, a.ID) || r.State != "running" || !r.currentDirection(tx) {
		return controlDenied()
	}
	text := strings.TrimSpace(req.Text)
	if req.Through != r.Pulse || req.Through == 0 || text == "" || utf8.RuneCountInString(text) > 1600 {
		return swarmConflict()
	}
	if r.Narrative != nil && r.Narrative.Through == req.Through {
		return nil
	}
	var sent bool
	if tx.QueryRow("SELECT EXISTS(SELECT 1 FROM swarm_events WHERE run_id=? AND kind='narrate' AND recipient=? AND dispatch='sent')", r.ID, a.ID).Scan(&sent) != nil || !sent {
		return controlDenied()
	}
	if err := recordEffect(tx, a, "swarm", r.ID); err != nil {
		return err
	}
	r.Narrative = &swarmNarrative{By: a.ID, At: now(), Through: req.Through, Text: text}
	if err := r.event(tx, nil, "summary", a.ID, "", text, 0); err != nil {
		return err
	}
	if err := r.closeSignals(tx, "narrate"); err != nil {
		return err
	}
	return s.swarmSave(tx, after, r)
}

func (r *swarmRun) closeOlderNarration(tx *sql.Tx, id int64) error {
	// Only sent envelopes need retiring. The new one is still pending.
	_, err := tx.Exec(`DELETE FROM mentions WHERE group_id=? AND seq IN (SELECT message_seq FROM swarm_events WHERE run_id=? AND kind='narrate' AND dispatch='sent' AND id<?)`, r.Group, r.ID, id)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE swarm_events SET dispatch='closed' WHERE run_id=? AND kind='narrate' AND dispatch='sent' AND id<?`, r.ID, id)
	return err
}
func (r *swarmRun) closeSignals(tx *sql.Tx, kind string) error {
	const ids = `SELECT message_seq FROM swarm_events WHERE run_id=? AND kind=? AND dispatch='sent'`
	if _, err := tx.Exec(`UPDATE messages SET meta=json_set(meta,'$.commander',json('false'),'$.inactive',json('true')) WHERE kind='system' AND group_id=? AND seq IN (`+ids+`)`, r.Group, r.ID, kind); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM mentions WHERE group_id=? AND seq IN (`+ids+`)`, r.Group, r.ID, kind); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE swarm_events SET dispatch=CASE WHEN dispatch='sent' THEN 'closed' ELSE 'cancelled' END WHERE run_id=? AND kind=? AND dispatch IN ('sent','pending','held')`, r.ID, kind)
	return err
}

// A board conversation or a PMO's own summary is not progress. Record
// only a material change, queue at most one narrator and let the existing
// per-step check take priority over a whole-plan stall alarm.
func (s *Server) swarmPulse(tx *sql.Tx, after *[]func(), r *swarmRun) error {
	var head, at int64
	err := tx.QueryRow(`SELECT id,created_at FROM swarm_events WHERE run_id=? AND id>? AND kind IN
 ('start','adopt','assign','accepted','progress','delivery','review','done','blocked','reject','skip','retry','reassign','resume','limits','invalidated','branch','branch_completed','branch_cancelled','job_done','helper_queued','helper_started','helper_done','helper_failed','model','quota','restored','parent_resume')
 ORDER BY id DESC LIMIT 1`, r.ID, r.Pulse).Scan(&head, &at)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if head > 0 {
		if r.Stalled {
			if err = r.closeSignals(tx, "stall"); err != nil {
				return err
			}
		}
		r.Stalled = false
		r.Pulse = head
		r.PulseAt = at
		r.WatchAt = at + 15*time.Minute.Milliseconds()
		if r.Narrator != "" && r.State == "running" && s.swarmWorker(tx, r, r.Narrator) {
			var pending bool
			var last int64
			if err = tx.QueryRow(`SELECT coalesce(max(dispatch='pending'),0),coalesce(max(created_at),0) FROM swarm_events WHERE run_id=? AND kind='narrate'`, r.ID).Scan(&pending, &last); err != nil {
				return err
			}
			if !pending {
				// Batch quick bursts and respect the recipient's own batch window.
				due := max(now()+45000, last+300000, now()+s.wakePolicy(r.Narrator).batch.Milliseconds())
				msg := i18n.T(s.langOf(r.Narrator), "Swarm %s 有新进展，请按当前记录更新进度摘要。", r.ID)
				if _, err = r.record(tx, nil, swarmEvent{Kind: "narrate", To: r.Narrator, Text: msg, Dispatch: "pending", Due: due}); err != nil {
					return err
				}
			}
		}
	}
	if r.State != "running" {
		r.WatchAt = 0
		r.Stalled = false
		return nil
	}
	if r.WatchAt == 0 && !r.Stalled {
		r.WatchAt = now() + 900000
	}
	if r.WatchAt == 0 || r.WatchAt > now() {
		return nil
	}
	r.WatchAt = now() + 300000
	if !r.currentDirection(tx) || !s.swarmLeader(tx, r) || !s.swarmEnabled() {
		return nil
	}
	var work bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM jobs j JOIN swarm_links l ON j.swarm_task=l.task_id WHERE l.run_id=?1 AND j.status='running' AND j.queued=0) OR EXISTS(SELECT 1 FROM swarm_helpers WHERE run_id=?1 AND state='running')`, r.ID).Scan(&work); err != nil {
		return err
	}
	if work {
		return nil
	}
	for _, v := range r.Steps {
		if v.liveChild(tx) || v.State == "ready_review" && v.Reason == "approval_pending" {
			return nil
		}
		// A queued helper can be waiting indefinitely for an offline
		// Listener. Its periodically deferred step check is not activity.
		if v.active() != "" && v.Due > now() && v.Reminders < 2 && v.Reason != "quota" && !swarmHasHelpers(tx, v.Task) {
			var stalled bool
			if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM swarm_events WHERE run_id=? AND task_id=? AND dispatch='held' AND kind IN ('assign','review','rework','continue','return','helpers')) OR EXISTS(SELECT 1 FROM jobs WHERE swarm_task=? AND status='running' AND queued=1)`, r.ID, v.Task, v.Task).Scan(&stalled); err != nil {
				return err
			}
			if !stalled {
				return nil
			}
		}
	}
	var alerted bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM swarm_events WHERE run_id=? AND kind='attention' AND dispatch IN ('pending','sent') AND id>=?)`, r.ID, r.Pulse).Scan(&alerted); err != nil {
		return err
	}
	r.Stalled = true
	r.WatchAt = 0
	if alerted {
		return r.event(tx, nil, "quiet", "", "", "", 0)
	}
	text := i18n.T(s.langOf(r.Lead), "Swarm %s 所有工作线均缺少可核验的新进展，请检查未处理的依赖、受阻原因与额度，恢复有效任务。", r.ID)
	return s.swarmNotify(tx, after, r, nil, "stall", r.Lead, text)
}

// Deterministic summary available even if the PMO is disabled or offline.
func (r *swarmRun) facts() obj {
	var done, doing, waiting, queued, blocked, review, skipped int
	var next int64
	var latest *swarmStep
	depend := map[string]int{}
	for _, v := range r.Steps {
		switch v.State {
		case "done":
			done++
		case "doing":
			doing++
		case "queued":
			queued++
		case "blocked", "frozen", "stale":
			blocked++
		case "ready_review", "review":
			review++
		case "skipped", "cancelled":
			skipped++
		default:
			waiting++
		}
		if v.ProgressAt > 0 && v.Progress != "" && v.State == "doing" && (latest == nil || v.ProgressAt > latest.ProgressAt) {
			latest = v
		}
		if v.Due > 0 && (next == 0 || v.Due < next) && r.State == "running" {
			next = v.Due
		}
		if v.State == "waiting" {
			for _, k := range v.Needs {
				if x := r.step(k); x != nil && x.State != "done" {
					depend[k]++
				}
			}
		}
	}
	key := ""
	for _, v := range r.Steps {
		if depend[v.Key] > depend[key] {
			key = v.Key
		}
	}
	f := obj{"done": done, "doing": doing, "waiting": waiting, "queued": queued, "blocked": blocked, "review": review, "skipped": skipped, "total": len(r.Steps), "next": next, "gate": key, "waitingOnGate": depend[key]}
	if latest != nil {
		f["report"] = obj{"step": latest.Key, "at": latest.ProgressAt, "text": truncRunes(latest.Progress, 260)}
	}
	return f
}
