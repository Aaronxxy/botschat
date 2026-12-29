package server

import (
	"database/sql"
	"time"

	"pichat/internal/i18n"
)

// A planning turn is an opportunity to reconcile an existing owner goal.
// It does not carry the triggering room, grant a new dispatch, or reuse a
// historical command. Selection and redemption share the same live checks.
// Never use task titles, notes, or the model's description as evidence.
var readyGoals = `
FROM task_checkpoints c JOIN tasks t ON t.id=c.task_id AND t.group_id=c.group_id
 JOIN principals p ON p.id=t.assignee_id
 JOIN principals owner ON owner.id=p.owner_id AND owner.kind='human'
 JOIN members me ON me.group_id=t.group_id AND me.principal_id=p.id
 JOIN members human ON human.group_id=t.group_id AND human.principal_id=owner.id
 JOIN messages src ON src.group_id=t.group_id AND src.seq=t.source_seq AND src.author_id=owner.id
 JOIN direct_requests original ON original.group_id=t.group_id AND original.seq=src.seq AND original.agent_id=p.id
 WHERE p.id=?1 AND p.disabled=0 AND p.deleted_at IS NULL AND p.successor_id IS NULL
 AND owner.disabled=0 AND owner.deleted_at IS NULL AND t.created_by IN (owner.id,p.id)
 AND original.owner_direction=1 AND src.recalled_at IS NULL AND src.kind='text' AND ` + viaCommandsSQL("src") + `
 AND c.dismissed=0 AND c.tracking='active' AND c.checkpoint<>'' AND t.goal<>''
 AND t.status IN ('doing','todo') AND t.freeze_reason='' AND t.blocked_by=''
 AND (t.lead_id IS NULL OR t.lead_id=p.id)
 AND NOT (t.independent_review=1 AND t.delivery_seq>0 AND t.reviewed_by IS NULL)
 AND NOT EXISTS(SELECT 1 FROM task_parents l WHERE l.task_id=t.id)
 AND NOT EXISTS(SELECT 1 FROM swarm_links l WHERE l.task_id=t.id)
 AND NOT EXISTS(SELECT 1 FROM task_parents l JOIN tasks child ON child.id=l.task_id
     WHERE l.parent_id=t.id AND child.status IN ('doing','todo'))
 AND NOT EXISTS(SELECT 1 FROM json_each(t.depends_on) d LEFT JOIN tasks dep ON dep.id=d.value AND dep.group_id=t.group_id
     WHERE dep.id IS NULL OR dep.status<>'done' OR dep.freeze_reason<>'')
 AND NOT EXISTS(SELECT 1 FROM alarms a WHERE a.task_id=t.id)
 AND NOT EXISTS(SELECT 1 FROM decisions d WHERE d.task_id=t.id AND
   (d.status='open' OR (d.status='answered' AND d.answered_at>=t.updated_at)))
 AND NOT EXISTS(SELECT 1 FROM jobs j WHERE j.agent_id=p.id AND j.group_id=t.group_id AND j.status IN ('queued','running'))
 AND NOT EXISTS(SELECT 1 FROM swarm_runs r WHERE r.lead_id=p.id AND r.state IN ('running','paused')
   AND r.origin=t.group_id AND (r.source_seq=t.source_seq OR EXISTS(
     SELECT 1 FROM messages link WHERE link.group_id=r.origin AND link.kind='system' AND link.author_id IS NULL
     AND json_extract(link.meta,'$.type')='swarm_link' AND json_extract(link.meta,'$.swarmId')=r.id
     AND json_extract(link.meta,'$.parentTaskId')=t.id)))
 AND NOT EXISTS(SELECT 1 FROM direct_requests d JOIN groups g ON g.id=d.group_id
    WHERE d.agent_id=p.id AND d.owner_direction=1 AND (d.group_id=t.group_id OR g.kind='dm')
    AND d.created_at>=t.updated_at AND (d.group_id<>t.group_id OR d.seq>t.source_seq))` + noNextReceipt

// A system notice is its own durable inbox receipt. Limit every transition
// to one local goal, and do not wake the same checkpoint on every report.
func (s *Server) resumeGoal(tx *sql.Tx, after *[]func(), lead, execution string, current *swarmRun) error {
	if repairWorker(lead) == "" || execution == "" || !s.swarmEnabled() {
		return nil
	}
	// The originating task already owns the handoff. Even a card with
	// its own active checkpoint must not also get a second planning turn.
	var parent, origin string
	var sourceSeq int64
	if current != nil {
		bound, err := sourceParent(tx, current)
		if err != nil {
			return err
		}
		parent, origin, sourceSeq = bound, current.Origin, current.Source
	}
	var id, gid, source string
	var version, stamp, checkpoint int64
	rows, err := tx.Query(`SELECT t.id,t.group_id,t.scope_version,t.updated_at,c.changed_at,src.body `+readyGoals+`
 AND t.id<>?4 AND NOT (t.group_id=?5 AND t.source_seq=?6)
 AND NOT EXISTS(SELECT 1 FROM direct_requests newer JOIN run_directions x ON x.agent_id=newer.agent_id
     JOIN groups g ON g.id=newer.group_id
     WHERE x.execution_id=?2 AND x.agent_id=p.id AND newer.owner_direction=1
     AND ((newer.group_id=x.group_id AND newer.seq>x.through_seq) OR
       (g.kind='dm' AND newer.group_id<>x.group_id AND newer.seq>x.dm_seq)))
 AND NOT EXISTS(SELECT 1 FROM run_effects f WHERE f.agent_id=p.id AND f.execution_id=?2 AND f.ref=t.id)
 AND NOT EXISTS(SELECT 1 FROM task_returns h JOIN run_effects f ON f.ref=h.task_id AND f.agent_id=h.agent_id
    WHERE h.goal_id=t.id AND h.agent_id=p.id AND f.execution_id=?2)
 AND NOT EXISTS(SELECT 1 FROM messages n WHERE n.group_id=t.group_id AND n.kind='system'
   AND n.author_id IS NULL AND json_extract(n.meta,'$.type')='plan' AND json_extract(n.meta,'$.agentId')=p.id
   AND json_extract(n.meta,'$.taskId')=t.id AND (n.created_at>=?3 OR json_extract(n.meta,'$.checkpoint')=c.changed_at))
 ORDER BY t.status='doing' DESC,c.changed_at,t.id LIMIT 32`, lead, execution, now()-time.Hour.Milliseconds(), parent, origin, sourceSeq)
	if err != nil {
		return err
	}
	for rows.Next() {
		if err = rows.Scan(&id, &gid, &version, &stamp, &checkpoint, &source); err != nil {
			rows.Close()
			return err
		}
		if !inquiryOnly(source) {
			break
		}
		id = ""
	}
	rows.Close()
	if err = rows.Err(); err != nil || id == "" {
		return err
	}

	meta := obj{"type": "plan", "agentId": lead, "taskId": id, "commander": true, "version": version, "stamp": stamp, "checkpoint": checkpoint}
	text := i18n.T(s.langOf(lead), "核对本群主任务 %s 的最新规划、授权和前置条件。只推进独立且已明确获准的下一项，核实实际回执。共享依赖失效、停点、待批和在途工作不得绕过。无可做项时记录真实依赖和恢复条件，不重复请示。本通知不授权新工作。", id)
	return s.sendPlanNotice(tx, after, lead, gid, text, meta)
}

func (s *Server) sendPlanNotice(tx *sql.Tx, after *[]func(), lead, gid, text string, meta obj) error {
	return s.sendLocalNotice(tx, after, lead, gid, text, meta, true)
}

func (s *Server) sendLocalNotice(tx *sql.Tx, after *[]func(), lead, gid, text string, meta obj, commander bool) error {
	_, err := s.tryLocalNotice(tx, after, lead, gid, text, meta, commander)
	return err
}

// A budget miss is distinct from a committed notice. Callers that own a
// result must record the pending receipt in the same transaction.
func (s *Server) tryLocalNotice(tx *sql.Tx, after *[]func(), lead, gid, text string, meta obj, commander bool) (bool, error) {
	lim := s.groupLimits(tx, gid)
	var owner string
	if err := tx.QueryRow("SELECT owner_id FROM principals WHERE id=?", lead).Scan(&owner); err != nil {
		return false, err
	}
	if !s.rl.peek(agentBudgetKey(lead, gid), lim.perAgent, time.Hour) || !s.rl.allow(budgetKey(owner, gid), lim.wakes, time.Hour) {
		return false, nil
	}
	s.rl.allow(agentBudgetKey(lead, gid), lim.perAgent, time.Hour)
	seq, err := s.systemMessageFor(tx, after, gid, text, meta, lead)
	if err != nil {
		return false, err
	}
	*after = append(*after, func() { s.wk.schedule(lead, gid, "mention", seq, 0, commander) })
	return true, nil
}

func (s *Server) planCommand(q querier, gid string, seq int64, lead string) bool {
	if repairWorker(lead) == "" || !s.swarmEnabled() {
		return false
	}
	var receipt int64
	if err := q.QueryRow(`SELECT coalesce(json_extract(n.meta,'$.receiptSeq'),0)
 FROM messages n JOIN principals p ON p.id=?1 WHERE n.group_id=?2 AND n.seq=?3
 AND n.kind='system' AND n.author_id IS NULL AND n.recalled_at IS NULL AND n.authority_version=p.handoff_note_seq
 AND n.created_at>?4 AND json_extract(n.meta,'$.type')='plan' AND json_extract(n.meta,'$.agentId')=p.id
 AND NOT EXISTS(SELECT 1 FROM run_effects f WHERE f.agent_id=p.id AND f.kind='plan_consumed'
   AND f.ref=n.group_id||'#'||n.seq AND f.created_at>=n.created_at)`, lead, gid, seq, now()-24*time.Hour.Milliseconds()).Scan(&receipt); err != nil {
		return false
	}
	if receipt > 0 {
		got, err := s.pendingTransfer(q, lead, gid, "", receipt)
		return err == nil && got == receipt
	}
	var source string
	return q.QueryRow(`SELECT src.body `+readyGoals+`
 AND t.group_id=?2 AND EXISTS(SELECT 1 FROM messages n WHERE n.group_id=t.group_id AND n.seq=?3
   AND json_extract(n.meta,'$.taskId')=t.id AND json_extract(n.meta,'$.stamp')=t.updated_at
   AND json_extract(n.meta,'$.version')=t.scope_version AND json_extract(n.meta,'$.checkpoint')=c.changed_at
)`, lead, gid, seq).Scan(&source) == nil && !inquiryOnly(source)
}

// Non-Swarm PM turns can end at exactly the same boundary. Only trust
// committed receipts from a live commander run, never client-supplied OK,
// detail, or a generic chat response. A plan check cannot schedule itself.
func (s *Server) resumeAfterRun(tx *sql.Tx, after *[]func(), lead, gid, key string, planSeq int64) error {
	if repairWorker(lead) == "" || key == "" || gid == "" {
		return nil
	}
	if planSeq > 0 {
		// Only the selected notice counts, not other messages in the same
		// unread batch. A terminal report consumes it, even on model failure.
		_, err := tx.Exec(`INSERT OR IGNORE INTO run_effects(agent_id,execution_id,kind,ref,created_at)
   SELECT x.agent_id,x.execution_id,'plan_consumed',x.group_id||'#'||n.seq,?5
   FROM run_directions x JOIN messages n ON n.group_id=x.group_id AND n.seq=?4
   WHERE x.agent_id=?1 AND x.group_id=?2 AND x.execution_id=?3 AND n.seq<=x.through_seq
     AND n.kind='system' AND n.author_id IS NULL AND json_extract(n.meta,'$.type')='plan'
     AND json_extract(n.meta,'$.agentId')=x.agent_id`, lead, gid, key, planSeq, now())
		return err
	}
	if sent, err := s.resumeTransfer(tx, after, lead, gid, key); sent || err != nil {
		return err
	}
	var eligible bool
	err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM run_directions x
 JOIN tokens tok ON tok.principal_id=x.agent_id AND tok.execution_id=x.execution_id AND tok.kind='run'
 JOIN messages trigger ON trigger.group_id=x.group_id AND trigger.seq=x.through_seq
 WHERE x.agent_id=?1 AND x.execution_id=?2 AND x.group_id=?3 AND tok.label=x.group_id AND tok.expires_at>?4 AND x.created_at>?5
 AND tok.run_tier IN ('project','full') AND coalesce(json_extract(trigger.meta,'$.type'),'')<>'plan'
 AND NOT EXISTS(SELECT 1 FROM swarm_turns u WHERE u.agent_id=x.agent_id AND u.execution=x.execution_id)
 AND (SELECT count(*) FROM runs WHERE agent_id=?1 AND execution_id=?2)=1
 AND EXISTS(SELECT 1 FROM run_effects f LEFT JOIN tasks t ON t.id=f.ref AND t.group_id=x.group_id AND t.assignee_id=x.agent_id
 WHERE f.agent_id=x.agent_id AND f.execution_id=x.execution_id AND
 (f.kind='decision' OR (f.kind IN ('updated','done') AND (t.status IN ('blocked','done') OR (t.independent_review=1 AND t.delivery_seq>0 AND t.reviewed_by IS NULL))))))`, lead, key, gid, now(), now()-24*time.Hour.Milliseconds()).Scan(&eligible)
	if err != nil || !eligible {
		return err
	}
	return s.resumeGoal(tx, after, lead, key, nil)
}
