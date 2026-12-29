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

// Bind the source task in its own room. Old plans can also have an
// unambiguous opening execution receipt. Never extract IDs from text.
func sourceParent(q querier, r *swarmRun) (string, error) {
	if r.Source == 0 || r.Origin == "" {
		return "", nil
	}
	var id string
	err := q.QueryRow(`SELECT task_id FROM decisions WHERE group_id=? AND answer_seq=? AND agent_id=?
 AND status='answered' AND answer_option=0 AND json_extract(details,'$.dispatch') IS NOT NULL`, r.Origin, r.Source, r.Lead).Scan(&id)
	if err != sql.ErrNoRows {
		return id, err
	}
	err = q.QueryRow(`SELECT json_extract(meta,'$.parentTaskId') FROM messages WHERE group_id=? AND author_id IS NULL AND kind='system'
 AND json_extract(meta,'$.type')='swarm_link' AND json_extract(meta,'$.swarmId')=? AND json_extract(meta,'$.parentTaskId') IS NOT NULL`, r.Origin, r.ID).Scan(&id)
	if err != sql.ErrNoRows {
		return id, err
	}
	ids, err := scanStrings(q.Query(`SELECT DISTINCT t.id FROM run_effects s
 JOIN run_effects f ON f.agent_id=s.agent_id AND f.execution_id=s.execution_id AND f.kind IN ('updated','created')
 JOIN tasks t ON f.ref=t.id AND t.group_id=? AND t.assignee_id=s.agent_id
 WHERE s.agent_id=? AND s.kind='swarm' AND s.ref=? AND s.created_at BETWEEN ? AND ?
 AND NOT EXISTS(SELECT 1 FROM swarm_links WHERE task_id=t.id)
 AND NOT EXISTS(SELECT 1 FROM run_effects n WHERE n.agent_id=s.agent_id AND n.execution_id=s.execution_id AND n.kind='swarm' AND n.ref<>s.ref)
 LIMIT 2`, r.Origin, r.Lead, r.ID, r.Created, r.Created+5000))
	if err != nil || len(ids) != 1 {
		return "", err
	}
	return ids[0], nil
}

func isHandoff(kind string) bool { return kind == "handoff" || kind == "handoff_check" }

// A foreign parent is never named in the workspace event. The source
// room receives only its own task ID and the already linked plan ID.
func (r *swarmRun) noticeGroup(kind, task string) string {
	if isHandoff(kind) && task == "" {
		return r.Origin
	}
	return r.Group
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
	bound, err := sourceParent(q, r)
	if err != nil {
		return "", err
	}
	ids, err := scanStrings(q.Query(`SELECT t.id FROM swarm_events e
 JOIN swarm_turns u ON u.event_id=e.id AND u.agent_id=e.recipient AND u.state IN ('ok','failed')
 LEFT JOIN swarm_events h ON h.run_id=e.run_id AND h.ref=e.id AND h.kind='handoff' AND h.dispatch='sent' AND h.recipient=e.recipient
 LEFT JOIN swarm_turns receipt ON receipt.event_id=h.id AND receipt.agent_id=e.recipient AND receipt.state IN ('ok','failed')
 JOIN tasks t ON t.assignee_id=e.recipient AND t.group_id IN (?3,?5)
 WHERE e.id=?1 AND e.run_id=?2 AND e.recipient=?4 AND e.kind='complete' AND e.dispatch='sent'
 AND u.updated_at>=?7 AND t.status<>'done'
 -- A failed delivery often ends with a progress/blocked write. Only the
 -- actual handoff execution may move the observation boundary forward.
 AND (t.updated_at<=u.updated_at OR (
   t.updated_by=e.recipient AND t.updated_at BETWEEN h.created_at AND receipt.updated_at
   AND EXISTS(SELECT 1 FROM run_effects f WHERE f.agent_id=e.recipient AND f.execution_id=receipt.execution
     AND f.kind='updated' AND f.ref=t.id)
   AND NOT EXISTS(SELECT 1 FROM task_events x WHERE x.task_id=t.id AND x.at>u.updated_at
     AND (x.actor_id<>e.recipient OR x.kind IN ('scope','risk','dependencies','frozen','withdrawn')))
   AND NOT EXISTS(SELECT 1 FROM run_effects x WHERE x.agent_id=e.recipient AND x.ref=t.id
     AND x.kind='updated' AND x.created_at>u.updated_at AND x.execution_id<>receipt.execution)
 ))
 AND (
   (?6='' AND t.group_id=?3 AND t.status IN ('blocked','doing') AND t.updated_by=e.recipient AND t.updated_at>=e.created_at AND EXISTS(
      SELECT 1 FROM run_effects f WHERE f.agent_id=u.agent_id AND f.execution_id=u.execution AND f.kind='updated' AND f.ref=t.id))
   OR (t.id=?6 AND t.group_id=?5))
 AND EXISTS(SELECT 1 FROM members WHERE group_id=t.group_id AND principal_id=e.recipient)
 AND NOT EXISTS(SELECT 1 FROM json_each(t.depends_on) dep LEFT JOIN tasks p ON p.id=dep.value AND p.group_id=t.group_id
     WHERE p.id IS NULL OR p.status<>'done' OR p.freeze_reason<>'')
 AND NOT EXISTS(SELECT 1 FROM task_parents p JOIN tasks c ON c.id=p.task_id WHERE p.parent_id=t.id AND c.status IN ('todo','doing'))
 AND NOT EXISTS(SELECT 1 FROM decisions d WHERE d.task_id=t.id AND
     (d.status='open' OR d.created_at>=e.created_at OR d.answered_at>=e.created_at))
 AND NOT EXISTS(SELECT 1 FROM direct_requests d JOIN groups g ON d.group_id=g.id WHERE d.agent_id=e.recipient
     AND (d.group_id IN (?3,?5) OR g.kind='dm') AND d.owner_direction=1 AND d.created_at>=e.created_at)
 AND NOT EXISTS(SELECT 1 FROM run_effects f JOIN tasks c ON c.id=f.ref AND c.group_id=t.group_id
     WHERE f.agent_id=e.recipient AND f.execution_id IN (u.execution,receipt.execution) AND f.kind='created'
     AND c.status IN ('todo','doing') AND NOT EXISTS(SELECT 1 FROM task_parents p WHERE p.task_id=c.id AND p.parent_id<>t.id))
 AND NOT EXISTS(SELECT 1 FROM swarm_runs n JOIN messages m ON m.group_id=n.origin AND m.kind='system'
     AND json_extract(m.meta,'$.type')='swarm_link' AND json_extract(m.meta,'$.swarmId')=n.id
     WHERE n.lead_id=e.recipient AND n.id<>e.run_id AND n.created_at>=e.created_at AND json_extract(m.meta,'$.parentTaskId')=t.id)
 LIMIT 2`, event, r.ID, r.Group, r.Lead, r.Origin, bound, now()-24*time.Hour.Milliseconds()))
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
	return s.enqueueParent(tx, after, r, event, "handoff")
}

func (s *Server) enqueueParent(tx *sql.Tx, after *[]func(), r *swarmRun, event int64, kind string) error {
	if repairWorker(r.Lead) == "" || !s.swarmEnabled() || !s.swarmLeader(tx, r) || !r.currentDirection(tx) {
		return nil
	}
	var seen bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM swarm_events WHERE run_id=? AND kind=?)", r.ID, kind).Scan(&seen); err != nil || seen {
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
	parent, err := s.loadTask(tx, task)
	if err != nil {
		return err
	}
	if parent.GroupID != r.Group {
		task = ""
		text = i18n.T(s.langOf(r.Lead), "原任务接续。核实已关联的协作回执和原授权，仅衔接未办的已批准事项。确缺新授权才关联原任务请示一次。不得复跑、代批或披露工作区内容。")
	}
	due := now()
	if kind == "handoff_check" {
		text = i18n.T(s.langOf(r.Lead), "上次接续缺少有效回执。最后核实一次原卡、停点和在途动作。若验收卡仅有 progress，先查已有正式成果，必要时用 send_message 发一次正式结论并指定 response=final。单独提交 deliverySeq，重新读取后按原独审权限交接，不自验、不重复审核或重跑。审批只问真实缺口。共享依赖未核清不得起跑。")
		due += 2 * time.Minute.Milliseconds()
	}
	id, err := r.record(tx, nil, swarmEvent{Kind: kind, Task: task, To: r.Lead, Ref: event, Text: text, Dispatch: "pending", Due: due})
	if err != nil {
		return err
	}
	*after = append(*after, func() { s.deliverSwarm(id) })
	return nil
}

// Reconcile only a completed handoff whose own execution recorded a
// blocked source card. A server restart cannot replay an assignment or
// reset the one-check limit. The normal release checks still apply.
func (s *Server) recoverInterruptedHandoffs() {
	ids, err := scanStrings(s.db.R.Query(`SELECT DISTINCT e.run_id FROM swarm_events e
 JOIN swarm_turns u ON u.event_id=e.id AND u.agent_id=e.recipient
 JOIN run_effects f ON f.agent_id=e.recipient AND f.execution_id=u.execution AND f.kind='updated'
 JOIN tasks t ON t.id=f.ref AND t.status='blocked' AND t.updated_by=e.recipient
 WHERE e.kind='handoff' AND e.dispatch='sent' AND u.state IN ('ok','failed')
 AND e.created_at>? AND t.updated_at BETWEEN e.created_at AND u.updated_at
 AND NOT EXISTS(SELECT 1 FROM swarm_events c WHERE c.run_id=e.run_id AND c.kind='handoff_check')
 ORDER BY e.id DESC LIMIT 32`, now()-24*time.Hour.Milliseconds()))
	if err != nil {
		s.log.Error("interrupted handoff lookup", "err", err)
		return
	}
	for _, id := range ids {
		err = s.tx(func(tx *sql.Tx, after *[]func()) error {
			r, err := swarmLoad(tx, id)
			if err != nil {
				return err
			}
			var ref int64
			if err = tx.QueryRow("SELECT ref FROM swarm_events WHERE run_id=? AND kind='handoff' AND dispatch='sent'", id).Scan(&ref); err != nil {
				return err
			}
			return s.enqueueParent(tx, after, r, ref, "handoff_check")
		})
		if err != nil {
			s.log.Error("interrupted handoff", "err", err)
		}
	}
}

// Upgrade recovery only. Normal reports enqueue in the receipt transaction.
// Do not scan historical tasks or revisit a handoff on the scheduler tick.
func (s *Server) recoverHandoffs() {
	if repairPairs == "" {
		return
	}
	s.recoverInterruptedHandoffs()
	s.recoverTransfers()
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
