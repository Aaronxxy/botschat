package server

import (
	"database/sql"
	"time"

	"pichat/internal/i18n"
)

func (s *Server) completionText(r *swarmRun) string {
	lang := s.langOf(r.Lead)
	if repairWorker(r.Lead) != "" && r.Parent == nil {
		return i18n.T(lang, "Swarm %s 已结束。核实交付与跳过项，回查原任务、规划和最新授权。本轮直接衔接已获准且前置齐全的下一项，核对投递回执，局部阻塞继续其他可做项。确缺新授权才给一次最小范围的决定和建议。明确停点、已有决定或在途工作勿重启、重复请示。向原请求人汇总，本通知不扩大权限。", r.ID)
	}
	return i18n.T(lang, "Swarm %s 已结束。核对有效交付和未执行项，再向原请求人汇总。", r.ID)
}

// A successful summary is not a handoff. Only consider a single parent
// demonstrably touched by this completion or bound to the dispatch card.
// Check live state again on outbox delivery and on command redemption.
func (s *Server) handoffParent(q querier, r *swarmRun, event int64) (string, error) {
	if r.Parent != nil || r.State != "completed" || repairWorker(r.Lead) == "" || r.Policies[r.Lead].Hold != "" {
		return "", nil
	}
	for _, v := range r.Steps {
		if v.State != "done" {
			return "", nil
		}
	}
	ids, err := scanStrings(q.Query(`SELECT t.id FROM swarm_events e
 JOIN swarm_turns u ON u.event_id=e.id AND u.agent_id=e.recipient AND u.state='ok'
 JOIN tasks t ON t.group_id=?3 AND t.assignee_id=e.recipient
 WHERE e.id=?1 AND e.run_id=?2 AND e.recipient=?4 AND e.kind='complete' AND e.dispatch='sent'
 AND u.updated_at>=?7 AND t.updated_at<=u.updated_at AND t.status<>'done' AND (
   (t.status IN ('blocked','doing') AND t.updated_by=e.recipient AND t.updated_at>=e.created_at AND EXISTS(
      SELECT 1 FROM run_effects f WHERE f.agent_id=u.agent_id AND f.execution_id=u.execution AND f.kind='updated' AND f.ref=t.id))
   OR EXISTS(SELECT 1 FROM decisions d WHERE d.task_id=t.id AND d.group_id=?5 AND d.agent_id=e.recipient
      AND d.answer_seq=?6 AND ?6>0 AND d.status='answered' AND d.answer_option=0 AND json_extract(d.details,'$.dispatch') IS NOT NULL))
 AND NOT EXISTS(SELECT 1 FROM json_each(t.depends_on) dep LEFT JOIN tasks p ON p.id=dep.value AND p.group_id=t.group_id
     WHERE p.id IS NULL OR p.status<>'done' OR p.freeze_reason<>'')
 AND NOT EXISTS(SELECT 1 FROM task_parents p JOIN tasks c ON c.id=p.task_id WHERE p.parent_id=t.id AND c.status IN ('todo','doing'))
 AND NOT EXISTS(SELECT 1 FROM decisions d WHERE (d.task_id=t.id OR (d.task_id IS NULL AND d.agent_id=e.recipient AND d.group_id=?3))
     AND (d.status='open' OR d.created_at>=e.created_at OR d.answered_at>=e.created_at))
 AND NOT EXISTS(SELECT 1 FROM direct_requests d WHERE d.agent_id=e.recipient AND d.owner_direction=1 AND d.created_at>=e.created_at)
 AND NOT EXISTS(SELECT 1 FROM swarm_runs n WHERE n.lead_id=e.recipient AND n.id<>e.run_id AND n.created_at>=e.created_at)
 AND NOT EXISTS(SELECT 1 FROM run_effects f WHERE f.agent_id=e.recipient AND f.execution_id=u.execution
     AND f.kind IN ('created','decision','alarm','job','swarm','done'))
 AND NOT EXISTS(SELECT 1 FROM jobs j WHERE j.group_id=?3 AND j.agent_id=e.recipient AND j.status='running')
 LIMIT 2`, event, r.ID, r.Group, r.Lead, r.Origin, r.Source, now()-time.Hour.Milliseconds()))
	if err != nil || len(ids) != 1 {
		return "", err
	}
	t, err := s.loadTask(q, ids[0])
	if err != nil {
		return "", err
	}
	if t.NextCheckAt != 0 || snapshotDispatch(t, r.Lead, r.Authority) == nil {
		return "", nil
	}
	return t.ID, nil
}

func (s *Server) queueHandoff(tx *sql.Tx, after *[]func(), r *swarmRun, event int64) error {
	if repairWorker(r.Lead) == "" || !s.swarmEnabled() || !s.swarmLeader(tx, r) || !r.currentDirection(tx) {
		return nil
	}
	var seen bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM swarm_events WHERE run_id=? AND kind='handoff')", r.ID).Scan(&seen); err != nil || seen {
		return err
	}
	task, err := s.handoffParent(tx, r, event)
	if err != nil || task == "" {
		return err
	}
	hold, err := swarmModelHold(tx, r, r.Lead)
	if err != nil || hold != "" {
		return err
	}
	text := i18n.T(s.langOf(r.Lead), "接续异常。Swarm %s 已结单，原任务 %s 未见下一步回执。本轮核对原规划、最新授权和在途工作，执行已获准且前置齐全的下一项并核实投递。若唯一缺口是新授权，查重后用 ask_decision 关联原任务，给出依据、最小下一步和建议。需派工才用首项「批准派工：具体范围」并提供维持现状选项。遵守明确停点和禁令，不重复请示或复跑，不以等巡检代替处理。本通知不授权新工作。", r.ID, task)
	id, err := r.record(tx, nil, swarmEvent{Kind: "handoff", Task: task, To: r.Lead, Ref: event, Text: text, Dispatch: "pending", Due: now()})
	if err != nil {
		return err
	}
	*after = append(*after, func() { s.deliverSwarm(id) })
	return nil
}

// Upgrade recovery only. Normal reports enqueue in the receipt transaction.
// Do not scan historical tasks or revisit a handoff on the scheduler tick.
func (s *Server) recoverHandoffs() {
	if repairPairs == "" {
		return
	}
	ids, err := scanStrings(s.db.R.Query(`SELECT id FROM swarm_runs WHERE state='completed' AND updated_at>=? ORDER BY updated_at DESC LIMIT 32`, now()-time.Hour.Milliseconds()))
	if err != nil {
		s.log.Error("handoff recovery", "err", err)
		return
	}
	for _, id := range ids {
		err = s.tx(func(tx *sql.Tx, after *[]func()) error {
			r, err := swarmLoad(tx, id)
			if err != nil || repairWorker(r.Lead) == "" {
				return err
			}
			var event int64
			err = tx.QueryRow(`SELECT id FROM swarm_events WHERE run_id=? AND kind='complete' AND dispatch='sent' AND created_at>=? ORDER BY id DESC LIMIT 1`, id, now()-time.Hour.Milliseconds()).Scan(&event)
			if err == sql.ErrNoRows {
				return nil
			}
			if err != nil {
				return err
			}
			return s.queueHandoff(tx, after, r, event)
		})
		if err != nil {
			s.log.Error("handoff recovery", "run", id, "err", err)
		}
	}
}
