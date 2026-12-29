package server

import (
	"database/sql"
	"strings"
	"time"

	"pichat/internal/i18n"
)

// A return is not a dependency or a grant. The same lead must already own
// both tasks. The private binding never appears in the other room's data.
func (s *Server) createCompactTask(a *actor, gid string, in newTask, args toolArgs) (obj, bool, error) {
	var task obj
	var duplicate bool
	key := compactKey(a, "create", gid, args)
	err := s.tx(func(tx *sql.Tx, after *[]func()) error {
		if _, err := s.role(tx, a, gid); err != nil {
			return err
		}
		if err := checkDirections(tx, a); err != nil {
			return err
		}
		var tid string
		err := tx.QueryRow("SELECT task_id FROM task_create_keys WHERE op_key=?", key).Scan(&tid)
		if err == nil {
			row, err := s.loadTask(tx, tid)
			if err != nil || row.GroupID != gid || row.CreatedBy != a.ID || row.SwarmArchived {
				return errNotFound()
			}
			task = s.tasksJSON(tx, a.ID, []taskRow{*row})[0]
			duplicate = true
			return nil
		}
		if err != sql.ErrNoRows {
			return err
		}
		task, err = s.createTaskTx(tx, after, a, gid, in)
		if err != nil {
			return err
		}
		tid = task["id"].(string)
		if _, err := tx.Exec("INSERT INTO task_create_keys(op_key,task_id) VALUES(?,?)", key, tid); err != nil {
			return err
		}
		if args.ReturnTaskID == "" {
			return nil
		}
		if in.SourceSeq <= 0 || in.ParentTaskID != "" || in.ReworkOf != "" || in.ReviewOf != "" || !s.validReturnSource(tx, a, in.SourceSeq) {
			return controlDenied()
		}
		res, err := tx.Exec(`INSERT INTO task_returns(task_id,goal_id,agent_id,authority,goal_version,bound_at)
   SELECT ?1,t.id,?3,?4,t.scope_version,?5 FROM tasks t WHERE t.id=?2 AND t.assignee_id=?3`, tid, args.ReturnTaskID, a.ID, a.AuthorityVersion, now())
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return controlDenied()
		}
		route, err := s.taskReturnRoute(tx, tid, returnForWork)
		if err != nil {
			return err
		}
		if route.lead != a.ID || task["status"] == "done" {
			return controlDenied()
		}
		return nil
	})
	return task, duplicate, err
}

// A PM may mark the coordinating task blocked while waiting for an
// existing job or evidence check. These states permit only reporting.
// Starting or resuming execution still requires a runnable task.
const workResultStates = "('todo','doing','blocked')"

type returnRoute struct {
	lead, room, goal, owner, result string
	seq                             int64
}

// Every use must still validate the link, identities, original grants,
// card versions, recalls and tracking state. New instructions gate work,
// never the delivery or reading of a non-command result.
type returnUse uint8

const (
	returnForWork    returnUse = iota // Binding and job admission use the original DM boundary.
	returnForRuling                   // checkRuling checks DMs to both actors since the request.
	returnForReceipt                  // Includes budget retries, inbox validation and snapshots.
)

func (s *Server) taskReturnRoute(q querier, tid string, use returnUse) (returnRoute, error) {
	var r returnRoute
	var from, other, body string
	var source int64
	err := q.QueryRow(`SELECT p.id,g.group_id,g.id,p.owner_id,h.result,h.notice_seq,src.author_id,t.group_id,src.seq,ref.body
 FROM task_returns h JOIN tasks t ON t.id=h.task_id
 JOIN tasks g ON g.id=h.goal_id AND g.group_id<>t.group_id
 JOIN principals p ON p.id=h.agent_id AND p.handoff_note_seq=h.authority
 JOIN principals owner ON owner.id=p.owner_id AND owner.kind='human'
 JOIN task_checkpoints c ON c.task_id=g.id AND c.group_id=g.group_id
 JOIN messages ref ON ref.group_id=g.group_id AND ref.seq=g.source_seq AND ref.author_id=p.owner_id
 JOIN direct_requests d ON d.agent_id=p.id AND d.group_id=ref.group_id AND d.seq=ref.seq AND d.owner_direction=1
 JOIN messages src ON src.group_id=t.group_id AND src.seq=t.source_seq AND src.author_id<>p.id
 JOIN members sm ON sm.group_id=src.group_id AND sm.principal_id=src.author_id
 WHERE h.task_id=? AND p.disabled=0 AND p.deleted_at IS NULL AND p.successor_id IS NULL
 AND owner.disabled=0 AND owner.deleted_at IS NULL
 AND t.assignee_id=p.id AND t.created_by=p.id AND t.freeze_reason='' AND (t.lead_id IS NULL OR t.lead_id=p.id)
 AND g.assignee_id=p.id AND g.created_by IN (p.id,p.owner_id) AND (g.lead_id IS NULL OR g.lead_id=p.id)
 AND (h.result='' OR (h.result IN ('job_done','job_failed','check_done','check_blocked') AND t.status IN `+workResultStates+`)
 OR (h.result='done' AND t.status='done') OR (h.result='blocked' AND t.status='blocked') OR (h.result='rejected' AND t.status IN ('doing','blocked') AND t.delivery_seq=0))
 AND g.scope_version=h.goal_version AND g.status IN ('todo','doing','blocked') AND g.freeze_reason='' AND g.goal<>''
 AND c.tracking='active' AND c.dismissed=0 AND c.checkpoint<>''
 AND ref.recalled_at IS NULL AND src.recalled_at IS NULL AND src.kind='text'
 AND `+viaCommandsSQL("ref")+` AND `+viaCommandsSQL("src")+`
 AND (SELECT count(*) FROM members WHERE group_id IN (g.group_id,t.group_id) AND principal_id IN (p.id,p.owner_id))=4
 AND (SELECT count(*) FROM groups WHERE id IN (g.group_id,t.group_id) AND kind='group')=2
 AND EXISTS(SELECT 1 FROM mentions WHERE group_id=src.group_id AND seq=src.seq AND target_id=p.id AND hop_stopped=0)
 AND NOT EXISTS(SELECT 1 FROM swarm_links WHERE task_id IN (t.id,g.id))
 AND NOT EXISTS(SELECT 1 FROM task_parents WHERE task_id=g.id)
 AND NOT EXISTS(SELECT 1 FROM task_checkpoints z WHERE z.task_id=t.id AND z.tracking<>'active')
 AND (?2 OR NOT EXISTS(SELECT 1 FROM direct_requests n JOIN groups room ON room.id=n.group_id WHERE n.agent_id=p.id AND n.owner_direction=1
 AND ((n.group_id=g.group_id AND n.seq>g.source_seq AND (n.created_at>=g.updated_at OR n.created_at>h.bound_at))
 OR (n.group_id=t.group_id AND n.seq>t.source_seq) OR (?3 AND room.kind='dm' AND n.created_at>h.bound_at))))`,
		tid, use == returnForReceipt, use != returnForRuling).Scan(&r.lead, &r.room, &r.goal, &r.owner, &r.result, &r.seq, &from, &other, &source, &body)
	if err == sql.ErrNoRows {
		return returnRoute{}, nil
	}
	if err != nil {
		return returnRoute{}, err
	}
	if repairWorker(r.lead) == "" || inquiryOnly(body) || !s.canCommand(q, from, r.lead, other) || pilotPeerStop(q, other, from, r.lead, source) > 0 {
		return returnRoute{}, nil
	}
	return r, nil
}

func (s *Server) recordTaskReturn(tx *sql.Tx, after *[]func(), before, t *taskRow, review string) error {
	// An unsent check belongs to this transition only. A reopened card
	// may reach the same status again before the budget recovers.
	if t.Status != before.Status {
		if _, err := tx.Exec("DELETE FROM work_result_queue WHERE source_id=?", t.ID); err != nil {
			return err
		}
	}
	var result string
	switch {
	case review == "reject":
		result = "rejected"
	case t.Status != before.Status && t.Status == "done":
		result = "done"
	case t.Status != before.Status && t.Status == "blocked":
		result = "blocked"
	case t.Status != before.Status: // A reopened card supersedes the old receipt.
		_, err := tx.Exec("UPDATE task_returns SET result='',due=0,notice_seq=0,ack_at=0 WHERE task_id=?", t.ID)
		return err
	default:
		return nil
	}
	if t.Status != before.Status && (t.Status == "done" || t.Status == "blocked") {
		if err := s.returnRulingCheck(tx, after, t.ID, t.Status); err != nil {
			return err
		}
	}
	return s.queueTaskReturn(tx, after, t.ID, result)
}
func (s *Server) queueTaskReturn(tx *sql.Tx, after *[]func(), id, result string) error {
	stamp := now()
	res, err := tx.Exec("UPDATE task_returns SET result=?,changed_at=?,due=?,notice_seq=0,ack_at=0 WHERE task_id=?", result, stamp, stamp, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	return s.flushTaskReturn(tx, after, id)
}

func (s *Server) flushTaskReturn(tx *sql.Tx, after *[]func(), id string) error {
	var due bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM task_returns WHERE task_id=? AND due>0 AND due<=? AND notice_seq=0)", id, now()).Scan(&due); err != nil || !due {
		return err
	}
	r, err := s.taskReturnRoute(tx, id, returnForReceipt)
	if err != nil {
		return err
	}
	if r.lead == "" {
		_, err = tx.Exec("UPDATE task_returns SET due=0 WHERE task_id=?", id)
		return err
	}
	lim := s.groupLimits(tx, r.room)
	agent := agentBudgetKey(r.lead, r.room)
	if !s.rl.peek(agent, lim.perAgent, time.Hour) || !s.rl.allow(budgetKey(r.owner, r.room), lim.wakes, time.Hour) {
		_, err = tx.Exec("UPDATE task_returns SET due=? WHERE task_id=?", now()+time.Minute.Milliseconds(), id)
		return err
	}
	s.rl.allow(agent, lim.perAgent, time.Hour)
	// Not a new command. A return can report a result even when the goal is
	// blocked, but must not unlock the goal, an approval, or a new job.
	meta := obj{"type": "task_return", "agentId": r.lead, "taskId": r.goal, "outcome": r.result, "commander": false}
	text := i18n.T(s.langOf(r.lead), "本群主卡 %s 收到关联事项回执（%s）。只核对原阻因和下一步，不得据此解禁、结案或派工。", r.goal, r.result)
	seq, err := s.systemMessageFor(tx, after, r.room, text, meta, r.lead)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE task_returns SET notice_seq=?,due=0 WHERE task_id=?", seq, id); err != nil {
		return err
	}
	*after = append(*after, func() { s.wk.schedule(r.lead, r.room, "mention", seq, 0, false) })
	return nil
}

func (s *Server) liveTaskReturn(q querier, gid string, seq int64, lead string) bool {
	var id string
	if q.QueryRow(`SELECT h.task_id FROM task_returns h JOIN tasks g ON g.id=h.goal_id
 WHERE g.group_id=? AND h.notice_seq=? AND h.agent_id=? AND h.ack_at=0`, gid, seq, lead).Scan(&id) != nil {
		return false
	}
	r, err := s.taskReturnRoute(q, id, returnForReceipt)
	return err == nil && r.lead == lead && r.room == gid && r.seq == seq
}

func (s *Server) retryTaskReturns() {
	if repairPairs == "" {
		return
	}
	s.retryWorkResults()
	ids, err := scanStrings(s.db.R.Query("SELECT task_id FROM task_returns WHERE due>0 AND due<=? ORDER BY due LIMIT 32", now()))
	if err != nil {
		s.log.Error("load pending task returns", "err", err)
		return
	}
	for _, id := range ids {
		if err := s.tx(func(tx *sql.Tx, after *[]func()) error { return s.flushTaskReturn(tx, after, id) }); err != nil {
			s.log.Error("retry task return", "err", err)
		}
	}
}

// Claim and revalidate under the same writer transaction as delivery.
// A stale result is retired, a budget miss requeues it, and any SQL
// error rolls back the claim. Repeated sweeps cannot send it twice.
func (s *Server) retryWorkResults() {
	ids, err := scanStrings(s.db.R.Query("SELECT source_id FROM work_result_queue WHERE due<=? ORDER BY due LIMIT 32", now()))
	if err != nil {
		s.log.Error("load pending work results", "err", err)
		return
	}
	for _, id := range ids {
		err := s.tx(func(tx *sql.Tx, after *[]func()) error {
			var parent, outcome string
			err := tx.QueryRow("DELETE FROM work_result_queue WHERE source_id=? AND due<=? RETURNING parent_id,outcome", id, now()).Scan(&parent, &outcome)
			if err == sql.ErrNoRows {
				return nil
			}
			if err != nil {
				return err
			}
			if status, ok := strings.CutPrefix(outcome, "check_"); ok {
				return s.returnRulingCheck(tx, after, id, status)
			}
			return s.reportJobBatch(tx, after, id, parent, outcome)
		})
		if err != nil {
			s.log.Error("retry work result", "err", err)
		}
	}
}

// A normal agent message may direct this PM without qualifying as a human
// Swarm origin. Check the exact source and its grant before routing.
func (s *Server) validReturnSource(q querier, a *actor, seq int64) bool {
	if !compactEligible(a) || !sourceInTurn(q, a, seq) {
		return false
	}
	var from, body string
	err := q.QueryRow(`SELECT m.author_id,m.body FROM messages m JOIN mentions t ON t.group_id=m.group_id AND t.seq=m.seq
 JOIN members member ON member.group_id=m.group_id AND member.principal_id=m.author_id
 WHERE m.group_id=? AND m.seq=? AND m.kind='text' AND m.recalled_at IS NULL AND t.target_id=? AND t.hop_stopped=0 AND `+viaCommandsSQL("m"), a.RunLabel, seq, a.ID).Scan(&from, &body)
	return err == nil && !inquiryOnly(body) && s.canCommand(q, from, a.ID, a.RunLabel) && pilotPeerStop(q, a.RunLabel, from, a.ID, seq) == 0
}

// Read cursors and a successful model turn are not acknowledgements. Return
// only the receiving room's identifiers. Close the cursor before rechecking
// each link so a small reader pool cannot deadlock.
func (s *Server) pendingTaskReturns(a *actor) ([]obj, error) {
	ids, err := scanStrings(s.db.R.Query(`SELECT h.task_id FROM task_returns h JOIN tasks g ON g.id=h.goal_id
 WHERE g.group_id=? AND h.agent_id=? AND h.notice_seq>0 AND h.ack_at=0 ORDER BY h.notice_seq DESC LIMIT 100`, a.RunLabel, a.ID))
	if err != nil {
		return nil, err
	}
	pending := []obj{}
	for _, id := range ids {
		r, err := s.taskReturnRoute(s.db.R, id, returnForReceipt)
		if err != nil {
			return nil, err
		}
		if r.lead == a.ID && r.room == a.RunLabel {
			pending = append(pending, obj{"taskId": r.goal, "returnSeq": r.seq, "outcome": r.result})
		}
	}
	return pending, nil
}

func (s *Server) ackTaskReturn(tx *sql.Tx, a *actor, id string, seq int64) error {
	if a.TokenKind != "run" || a.ExecutionID == "" || !s.liveTaskReturn(tx, a.RunLabel, seq, a.ID) {
		return controlDenied()
	}
	if err := checkDirections(tx, a); err != nil {
		return err
	}
	result, err := tx.Exec(`UPDATE task_returns SET ack_at=? WHERE goal_id=? AND notice_seq=? AND agent_id=? AND ack_at=0
 AND EXISTS(SELECT 1 FROM run_directions d WHERE d.agent_id=task_returns.agent_id AND d.group_id=? AND d.execution_id=? AND d.through_seq>=task_returns.notice_seq)`, now(), id, seq, a.ID, a.RunLabel, a.ExecutionID)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return controlDenied()
	}
	return recordEffect(tx, a, "return_ack", id)
}
