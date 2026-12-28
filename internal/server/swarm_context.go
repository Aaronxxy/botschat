package server

import (
	"database/sql"
	"encoding/json"
	"slices"
)

// The fast reply runs outside the main model. Only a shared workspace or
// the owner's DM may receive progress text. Never forward private step names,
// paths, job IDs or workspace IDs to the originating project group.
func (s *Server) swarmSnapshots(lead, owner, gid string, dm, forPrompt bool) ([]obj, error) {
	rows, err := s.db.R.Query(`SELECT r.plan FROM swarm_runs r
 JOIN members l ON l.group_id=r.group_id AND l.principal_id=r.lead_id
 JOIN members o ON o.group_id=r.group_id AND o.principal_id=?2
 JOIN principals p ON p.id=l.principal_id AND p.owner_id=?2
 WHERE r.lead_id=?1 AND r.state IN ('running','paused') AND (r.group_id=?3 OR r.origin=?3 OR ?4)
 AND p.handoff_note_seq=json_extract(r.plan,'$.authority') AND p.disabled=0 AND p.deleted_at IS NULL
 ORDER BY r.updated_at DESC LIMIT 3`, lead, owner, gid, dm)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []obj
	for rows.Next() {
		var data string
		if err = rows.Scan(&data); err != nil {
			return nil, err
		}
		var r swarmRun
		if err = json.Unmarshal([]byte(data), &r); err != nil {
			return nil, err
		}
		counts := map[string]int{"waiting": 0, "doing": 0, "queued": 0, "blocked": 0, "review": 0, "done": 0, "skipped": 0, "total": len(r.Steps)}
		var progress []obj
		for _, v := range r.Steps {
			state := v.State
			switch state {
			case "ready_rework":
				state = "waiting"
			case "ready_review":
				state = "review"
				switch v.Reason {
				case "approval", "approval_pending":
					state = "waiting"
				case "approval_missing", "approval_comment", "approval_canceled", "approval_declined":
					state = "blocked"
				}
			case "stale", "frozen":
				state = "blocked"
			}
			counts[state]++
			if (r.Group == gid || dm) && v.Progress != "" && v.State == "doing" {
				progress = append(progress, obj{"key": v.Key, "text": truncRunes(v.Progress, 100), "at": v.ProgressAt})
			}
		}
		x := obj{"counts": counts, "state": r.State}
		if len(progress) > 0 {
			x["progress"] = progress[:min(len(progress), 3)]
		}
		if forPrompt {
			x["id"] = r.ID
			x["revision"] = r.Revision
		}
		list = append(list, x)
	}
	return list, rows.Err()
}

func (s *Server) swarmLeads(owner, gid string) ([]string, error) {
	return scanStrings(s.db.R.Query(`SELECT DISTINCT l.id FROM principals l JOIN members m ON m.principal_id=l.id AND m.group_id=?1
 JOIN groups g ON g.work_of=l.id JOIN members o ON o.group_id=g.id AND o.principal_id=?2
 JOIN bot_helpers b ON b.bot_id=l.id JOIN principals h ON h.id=b.helper_id AND h.owner_id=?2
 JOIN members a ON a.group_id=g.id AND a.principal_id=h.id
 JOIN grants z ON z.agent_id=h.id AND z.user_id=l.id AND z.group_id IN (g.id,'*')
 WHERE l.owner_id=?2 AND l.disabled=0 AND l.deleted_at IS NULL AND l.successor_id IS NULL
 AND h.disabled=0 AND h.deleted_at IS NULL AND h.successor_id IS NULL ORDER BY l.id`, gid, owner))
}

// Starting from a chat requires a *direct* instruction to the coordinator.
// A recalled source, removed grant or change of command stops further release.
func (s *Server) swarmSource(q querier, r *swarmRun) bool {
	if r.Parent != nil {
		return r.Source == 0 && r.Origin == r.Parent.Group
	}
	if r.Source == 0 {
		return r.Origin == ""
	}
	var by, body string
	var direct bool
	err := q.QueryRow(`SELECT m.author_id,d.seq IS NOT NULL,CASE WHEN ?4 THEN m.body ELSE '' END FROM messages m
 JOIN members me ON me.group_id=m.group_id AND me.principal_id=?3
 JOIN members sender ON sender.group_id=m.group_id AND sender.principal_id=m.author_id
 JOIN principals p ON p.id=m.author_id AND p.kind='human' AND p.disabled=0 AND p.deleted_at IS NULL
 LEFT JOIN direct_requests d ON d.group_id=m.group_id AND d.seq=m.seq AND d.agent_id=me.principal_id
 WHERE m.group_id=?1 AND m.seq=?2 AND m.recalled_at IS NULL AND `+viaCommandsSQL("m"), r.Origin, r.Source, r.Lead, r.ID == "" && repairWorker(r.Lead) != "").Scan(&by, &direct, &body)
	if err != nil || !s.canCommand(q, by, r.Lead, r.Origin) {
		return false
	}
	if direct {
		return body == "" || !inquiryOnly(body)
	}
	_, _, scope := s.dispatchApproval(q, r)
	return scope != nil
}

// Server-written system messages are revocable. The runner must not get an
// elevated tier on an old wake after retirement, loss of authority, recall or
// plan changes. Also check the live row before accepting a task update.
func (s *Server) swarmCommand(q querier, gid string, seq int64, who string) bool {
	var id, kind, key, task, sender, channel string
	var ref int64
	if !s.swarmEnabled() || q.QueryRow(`SELECT e.run_id,e.kind,e.step,e.task_id,e.sender,e.channel,e.ref FROM swarm_events e JOIN swarm_runs r ON r.id=e.run_id
 JOIN messages m ON m.group_id=? AND m.seq=e.message_seq AND m.kind='system'
 WHERE e.message_seq=? AND e.recipient=? AND e.dispatch='sent'
 AND CASE WHEN e.kind IN ('handoff','handoff_check') AND e.task_id='' THEN r.origin ELSE r.group_id END=m.group_id
 AND (e.kind NOT IN ('handoff','handoff_check') OR json_extract(m.meta,'$.eventId')=e.id)`, gid, seq, who).Scan(&id, &kind, &key, &task, &sender, &channel, &ref) != nil {
		return false
	}
	r, err := swarmLoad(q, id)
	if err != nil || !s.swarmLeader(q, r) || !r.currentDirection(q) {
		return false
	}
	if isHandoff(kind) {
		parent, err := s.handoffParent(q, r, ref)
		if err != nil || who != r.Lead || parent == "" || (task != "" && parent != task) {
			return false
		}
		var valid bool
		return q.QueryRow("SELECT EXISTS(SELECT 1 FROM messages WHERE group_id=? AND seq=? AND json_extract(meta,'$.taskId')=? AND recalled_at IS NULL)", gid, seq, parent).Scan(&valid) == nil && valid
	}
	if kind == "complete" {
		return who == r.Lead && r.State == "completed"
	}
	if r.State != "running" {
		return false
	}
	if kind == "narrate" {
		return r.Narrator == who && s.swarmWorker(q, r, who)
	}
	if kind == "recover" {
		return who == r.Lead && r.Policies[who].Hold == ""
	}
	if kind == "stall" {
		return who == r.Lead && r.Stalled
	}
	v := r.step(key)
	if v == nil || v.Task != task {
		return false
	}
	if kind == "job_receipt" && !jobReceiptLive(q, r, v, who, ref) {
		return false
	}
	if kind == "peer" {
		if !s.swarmPeerOK(q, r, v, sender, who, channel) {
			return false
		}
		if channel != "" && who != r.Lead && ref <= r.Channels[channel].Members[who] {
			return false
		}
		if who == r.Lead {
			return true
		}
	}
	if kind == "attention" {
		return who == r.Lead
	}
	if (kind == "assign" && v.State != "queued") || (kind == "review" && v.State != "review") || (kind == "rework" || kind == "continue" || kind == "return" || kind == "helpers") && v.State != "doing" {
		return false
	}
	if (kind == "continue" || kind == "check" || kind == "helpers" || kind == "return") && (v.liveChild(q) || swarmHasHelpers(q, v.Task)) {
		return false
	}
	if v.active() != who || !s.swarmWorker(q, r, who) || !s.swarmWorker(q, r, v.Worker) || v.Reviewer != "" && !s.swarmWorker(q, r, v.Reviewer) || !r.inputsValid(q, v) {
		return false
	}
	var valid bool
	return q.QueryRow(`SELECT EXISTS(SELECT 1 FROM tasks WHERE id=? AND group_id=? AND scope_version=? AND freeze_reason='' AND assignee_id=?)`, task, gid, v.Version, v.Worker).Scan(&valid) == nil && valid
}

func swarmNotified(tx *sql.Tx, r *swarmRun, v *swarmStep, agent string) bool {
	var ok bool
	// Only the original assignment is inherited. Once review, rework or
	// continuation begins, require a sent receipt for that new handoff.
	if v.Imported {
		return agent != "" && v.active() == agent && tx.QueryRow(`SELECT recipient=? AND (kind='adopt' OR dispatch='sent')
		 FROM swarm_events WHERE run_id=? AND step=? AND task_id=? AND kind IN ('adopt','assign','review','rework','continue','return')
		 ORDER BY id DESC LIMIT 1`, agent, r.ID, v.Key, v.Task).Scan(&ok) == nil && ok
	}
	return tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM swarm_events WHERE run_id=? AND step=? AND task_id=? AND recipient=? AND kind IN ('assign','review','rework','continue','return') AND dispatch='sent')`, r.ID, v.Key, v.Task, agent).Scan(&ok) == nil && ok
}

func (r *swarmRun) participant(id string) bool {
	return r.Lead == id || r.Narrator != "" && r.Narrator == id || slices.ContainsFunc(r.Steps, func(v *swarmStep) bool { return v.Worker == id || v.Reviewer == id })
}
