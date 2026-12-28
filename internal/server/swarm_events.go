package server

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"pichat/internal/i18n"
)

const swarmProtocol = 2

type swarmEvent struct {
	Channel  string `json:"channel,omitempty"`
	Ref      int64  `json:"ref,omitempty"`
	ID       int64  `json:"id"`
	Key      string `json:"step,omitempty"`
	Task     string `json:"taskId,omitempty"`
	Kind     string `json:"kind"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Text     string `json:"text,omitempty"`
	Seq      int64  `json:"seq,omitempty"`
	At       int64  `json:"at"`
	Dispatch string `json:"dispatch,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Due      int64  `json:"due,omitempty"`
}

const swarmEventCols = `id,step,task_id,kind,sender,recipient,body,message_seq,created_at,dispatch,reason,due,channel,ref`

func (e *swarmEvent) fields() []any {
	return []any{&e.ID, &e.Key, &e.Task, &e.Kind, &e.From, &e.To, &e.Text, &e.Seq, &e.At, &e.Dispatch, &e.Reason, &e.Due, &e.Channel, &e.Ref}
}
func (r *swarmRun) record(tx *sql.Tx, v *swarmStep, e swarmEvent) (int64, error) {
	if v != nil {
		e.Key = v.Key
		e.Task = v.Task
	}
	var id int64
	err := tx.QueryRow(`INSERT INTO swarm_events(run_id,step,task_id,kind,sender,recipient,body,message_seq,created_at,dispatch,due,channel,ref)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) RETURNING id`, r.ID, e.Key, e.Task, e.Kind, e.From, e.To, e.Text, e.Seq, now(), e.Dispatch, e.Due, e.Channel, e.Ref).Scan(&id)
	return id, err
}
func (r *swarmRun) event(tx *sql.Tx, v *swarmStep, kind, from, to, text string, seq int64) error {
	_, err := r.record(tx, v, swarmEvent{Kind: kind, From: from, To: to, Text: text, Seq: seq})
	return err
}

// Expire the command, not the history. A reconnect or replay of an old wake
// must not give a worker a commander run for withdrawn or paused work.
func (r *swarmRun) retire(tx *sql.Tx, step string) error {
	if _, err := tx.Exec(`UPDATE messages SET meta=json_set(meta,'$.commander',json('false'),'$.inactive',json('true'))
 WHERE group_id=?1 AND seq IN (SELECT message_seq FROM swarm_events WHERE run_id=?2 AND (?3='' OR step=?3) AND dispatch='sent') AND kind='system' AND json_extract(meta,'$.type')='swarm'`, r.Group, r.ID, step); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM mentions WHERE group_id=?1 AND seq IN (SELECT message_seq FROM swarm_events WHERE run_id=?2 AND (?3='' OR step=?3) AND dispatch='sent')`, r.Group, r.ID, step); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE swarm_events SET dispatch=CASE WHEN dispatch='sent' THEN 'closed' ELSE 'cancelled' END WHERE run_id=? AND (?='' OR step=?) AND dispatch IN ('pending','sent','held')`, r.ID, step, step)
	return err
}
func (s *Server) swarmNotify(tx *sql.Tx, after *[]func(), r *swarmRun, v *swarmStep, kind, to, text string) error {
	from := r.Lead
	var delay int
	if to != r.Lead {
		if err := tx.QueryRow("SELECT wake_batch_min FROM principals WHERE id=?", to).Scan(&delay); err != nil {
			return err
		}
	} else {
		from = "" // Scheduled escalation and completion are system records, not worker posts.
	}
	if r.Urgent && (kind == "assign" || kind == "review" || kind == "rework" || kind == "return" || kind == "continue") {
		delay = 0
	}
	if kind == "check" {
		from = ""
	}
	at := now() + int64(delay)*time.Minute.Milliseconds()
	id, err := r.record(tx, v, swarmEvent{Kind: kind, From: from, To: to, Text: text, Dispatch: "pending", Due: at})
	if err != nil {
		return err
	}
	if delay == 0 {
		*after = append(*after, func() { s.deliverSwarm(id) })
	} else if v != nil && v.Due > 0 {
		v.Due += int64(delay) * time.Minute.Milliseconds()
	}
	return nil
}

// Every dispatch is an effect of an authorized plan, never of a free-form
// board post. We recheck grants, membership and budgets at time of delivery.
// Delayed notifications remain in SQLite across server restarts.
func (s *Server) deliverSwarm(id int64) {
	err := s.tx(func(tx *sql.Tx, after *[]func()) error {
		var ev swarmEvent
		var rid string
		err := tx.QueryRow("SELECT run_id,"+swarmEventCols+" FROM swarm_events WHERE id=? AND dispatch='pending' AND due<=?", id, now()).Scan(append([]any{&rid}, ev.fields()...)...)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		r, err := swarmLoad(tx, rid)
		if err != nil {
			return err
		}
		v := r.step(ev.Key)
		hold := func(why string) error {
			// A short-lived budget or direction hold must not require an
			// operator, create a second event, or consume another alarm slot.
			state, due := "held", ev.Due
			switch why {
			case "direction":
				state, due = "pending", now()+30000
			case "agent_budget", "budget":
				state, due = "pending", now()+60000
			}
			if _, err := tx.Exec(`UPDATE swarm_events SET dispatch=?,reason=?,due=? WHERE id=?`, state, why, due, id); err != nil {
				return err
			}
			if state == "held" && ev.Kind != "peer" && v != nil && ev.To != r.Lead && v.Task == ev.Task && r.State == "running" && s.swarmEnabled() && s.swarmLeader(tx, r) {
				if err := s.swarmNotify(tx, after, r, v, "attention", r.Lead, i18n.T(s.langOf(r.Lead), "Swarm %s 步骤 %s 的通知未送达（%s），请核对权限和唤醒设置后重发或改派。", r.ID, v.Key, why)); err != nil {
					return err
				}
			}
			if ev.Reason == why && state == "pending" {
				return nil
			}
			return s.emit(tx, after, r.Group, "swarm", obj{"groupId": r.Group, "id": rid})
		}
		if !s.swarmEnabled() || !s.swarmLeader(tx, r) {
			return hold("authority")
		}
		if r.State != "running" && !(r.State == "completed" && (ev.Kind == "complete" || isHandoff(ev.Kind))) {
			return hold("paused")
		}
		gid := r.noticeGroup(ev.Kind, ev.Task)
		localTask := ev.Task
		if isHandoff(ev.Kind) {
			task, err := s.handoffParent(tx, r, ev.Ref)
			if err != nil {
				return err
			}
			if task == "" || (ev.Task != "" && task != ev.Task) || ev.To != r.Lead {
				_, err := tx.Exec("UPDATE swarm_events SET dispatch='cancelled',reason='stale' WHERE id=?", id)
				return err
			}
			t, err := s.loadTask(tx, task)
			if err != nil || t.GroupID != gid {
				return hold("stale")
			}
			localTask = task
		}
		if !r.currentDirection(tx) {
			return hold("direction")
		}
		if v != nil && v.Task != ev.Task {
			return hold("stale")
		}
		if ev.Kind == "job_receipt" && !jobReceiptLive(tx, r, v, ev.To, ev.Ref) {
			_, err := tx.Exec("UPDATE swarm_events SET dispatch='cancelled',reason='stale' WHERE id=?", id)
			return err
		}
		if ev.Kind == "peer" && (!s.swarmPeerOK(tx, r, v, ev.From, ev.To, ev.Channel) || ev.Channel != "" && ev.To != r.Lead && ev.Ref <= r.Channels[ev.Channel].Members[ev.To]) {
			return hold("peer")
		}
		if ev.Kind == "narrate" {
			if ev.To != r.Narrator || !s.swarmWorker(tx, r, ev.To) || !s.wakePolicy(ev.To).allows(r.Lead) || s.orgBlocks(r.Lead, ev.To) != "" {
				return hold("authority")
			}
			if err := r.closeOlderNarration(tx, id); err != nil {
				return err
			}
		} else if ev.To != r.Lead {
			if v == nil || v.active() != ev.To || !s.swarmWorker(tx, r, ev.To) || !s.swarmWorker(tx, r, v.Worker) || v.Reviewer != "" && !s.swarmWorker(tx, r, v.Reviewer) {
				return hold("authority")
			}
			if !s.wakePolicy(ev.To).allows(r.Lead) {
				return hold("wake_from")
			}
			if s.orgBlocks(r.Lead, ev.To) != "" {
				return hold("org")
			}
			if ev.Task != "" {
				t, err := s.loadTask(tx, ev.Task)
				if err != nil {
					return err
				}
				if t.GroupID != r.Group || t.FreezeReason != "" || t.AssigneeID != v.Worker || t.ReviewerID != v.Reviewer || t.ScopeVersion != v.Version || !r.inputsValid(tx, v) {
					return hold("stale")
				}
			}
		}
		lim := s.groupLimits(tx, gid)
		if !s.rl.peek(agentBudgetKey(ev.To, gid), lim.perAgent, time.Hour) {
			return hold("agent_budget")
		}
		if !s.rl.allow(budgetKey(r.Owner, gid), lim.wakes, time.Hour) {
			return hold("budget")
		}
		s.rl.allow(agentBudgetKey(ev.To, gid), lim.perAgent, time.Hour)
		meta := obj{"type": "swarm", "protocol": swarmProtocol, "swarmId": r.ID, "action": ev.Kind, "agentId": ev.To, "commander": true, "eventId": id, "step": ev.Key, "taskId": localTask}
		if v != nil && v.pendingTeam() && ev.To == v.Worker {
			meta["team"] = true
		}
		if ev.To == r.Lead {
			meta["coordinator"] = true
		}
		if ev.Ref != 0 && gid == r.Group {
			meta["ref"] = ev.Ref
		}
		if v != nil && v.State == "review" && ev.To == v.Reviewer {
			meta["review"] = true
		}
		seq, err := s.systemMessageFor(tx, after, gid, ev.Text, meta, ev.To)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE swarm_events SET dispatch='sent',reason='',message_seq=? WHERE id=?", seq, id); err != nil {
			return err
		}
		if ev.Kind == "assign" || ev.Kind == "rework" {
			if _, err = tx.Exec("UPDATE tasks SET source_seq=? WHERE id=?", seq, ev.Task); err != nil {
				return err
			}
			t, err := s.loadTask(tx, ev.Task)
			if err != nil {
				return err
			}
			if err := s.emitTask(tx, after, t, false); err != nil {
				return err
			}
		}
		*after = append(*after, func() { s.wk.schedule(ev.To, gid, "swarm", seq, 0, true) })
		return s.emit(tx, after, r.Group, "swarm", obj{"groupId": r.Group, "id": rid})
	})
	if err != nil {
		s.log.Error("swarm notification", "id", id, "err", err)
	}
}

func (s *Server) fireSwarms() {
	at := now()
	if err := s.expireHelpers(at); err != nil {
		s.log.Error("swarm lease", "err", err)
	}
	ids, err := scanStrings(s.db.R.Query(`SELECT id FROM swarm_runs WHERE next_check>0 AND next_check<=? ORDER BY next_check LIMIT 64`, at))
	if err != nil {
		s.log.Error("swarm check", "err", err)
		return
	}
	for _, id := range ids {
		err = s.tx(func(tx *sql.Tx, after *[]func()) error {
			r, err := swarmLoad(tx, id)
			if err != nil {
				return err
			}
			if r.State != "running" {
				return nil
			}
			return s.swarmAdvance(tx, after, r)
		})
		if err != nil {
			s.log.Error("swarm advance", "id", id, "err", err)
		}
	}
	pending, err := scanStrings(s.db.R.Query(`SELECT id FROM swarm_events WHERE dispatch='pending' AND due<=? ORDER BY due,id LIMIT 128`, at))
	if err != nil {
		s.log.Error("swarm outbox", "err", err)
		return
	}
	for _, k := range pending {
		var id int64
		if _, err := fmt.Sscan(k, &id); err == nil {
			s.deliverSwarm(id)
		}
	}
}

func (s *Server) swarmBrief(tx *sql.Tx, r *swarmRun, v *swarmStep, action string) string {
	to := v.Worker
	if action == "review" {
		to = v.Reviewer
	}
	lang := s.langOf(to)
	var b strings.Builder
	fmt.Fprintf(&b, "Swarm %s · %s · %s\n%s\n%s\n%s", r.ID, v.Key, v.Task, r.Goal, v.Title, v.Brief)
	if v.Repair != nil && action == "assign" {
		b.WriteString(i18n.T(lang, "\n主作业名 %q，验证作业名 %q。仅在授权范围内使用。", v.Repair.Label, v.Repair.VerifyLabel))
	}
	if action == "continue" && v.FailedJob != "" {
		b.WriteString(i18n.T(lang, "\n原作业 %s。", v.FailedJob))
		if v.VerifiedJob == "" {
			b.WriteString(i18n.T(lang, "原卡接续修复。保留失败记录，核进程、产物与账本，禁止原样重跑。%s 验证作业使用 job --label %q。无法安全接续时提交阻塞原因。", v.Repair.Brief, v.Repair.VerifyLabel))
		} else {
			b.WriteString(i18n.T(lang, "核验作业 %s 已退出成功。核对实际验证证据、账本和原授权。已有成功结果只对账。不得重复判负或动用封存机会。", v.VerifiedJob))
			if v.RetryJob == "" {
				b.WriteString(i18n.T(lang, "仅在验证相符、预算足够时，用新编号按原口径补失败部分一次，作业名 %q。", v.Repair.Label))
			} else {
				b.WriteString(i18n.T(lang, "已提交续接作业 %s，不得重复提交。", v.RetryJob))
			}
		}
	}
	if action == "review" {
		b.WriteString(i18n.T(lang, "\n独审交付 #%d，先核对文件和证据，再用 task_update 提交 review 及 scopeVersion=%d。", v.Seq, v.Version))
	} else {
		for _, in := range v.Inputs {
			fmt.Fprintf(&b, "\n%s · #%d · v%d", in.Task, in.Seq, in.Version)
		}
		if len(v.Outputs) > 0 {
			b.WriteString(i18n.T(lang, "\n必须用 send_file 在同一条消息交付以下文件并关联本任务 %s", strings.Join(v.Outputs, ", ")))
		}
		if v.pendingTeam() {
			b.WriteString(i18n.T(lang, "\n这是主管分工。先核对 swarm status 和输入，再用 swarm branch（accept=true）接单并派给直属成员。已有子计划请续办，不能用普通卡片替代。口头回复不会接单，上级也不能代接。无法操作请说明阻塞。等子计划回传后核验并提交汇总。"))
		} else {
			b.WriteString(i18n.T(lang, "\n先读取 swarm 状态，校验全部指定输入后才接单。task_update 标 doing，记录 progress，提交当前任务的新 deliverySeq。"))
		}
		if v.Reviewer != "" {
			b.WriteString(i18n.T(lang, " 交付后由系统通知独立审核人。"))
		} else {
			b.WriteString(i18n.T(lang, " 关联交付后另行标 done。"))
		}
	}
	return b.String()
}

// A real change supersedes an old check, including one waiting in a
// wake-batch window. Keep the original grant for the accepted assignment.
func (r *swarmRun) closeChecks(tx *sql.Tx, v *swarmStep) error {
	const old = `SELECT message_seq FROM swarm_events WHERE run_id=? AND task_id=? AND kind IN ('check','attention') AND dispatch='sent'`
	if _, err := tx.Exec(`UPDATE messages SET meta=json_set(meta,'$.commander',json('false'),'$.inactive',json('true')) WHERE group_id=? AND seq IN (`+old+`)`, r.Group, r.ID, v.Task); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM mentions WHERE group_id=? AND seq IN (`+old+`)`, r.Group, r.ID, v.Task); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE swarm_events SET dispatch=CASE WHEN dispatch='sent' THEN 'closed' ELSE 'cancelled' END WHERE run_id=? AND task_id=? AND kind IN ('check','attention') AND dispatch IN ('sent','pending','held')`, r.ID, v.Task)
	return err
}
