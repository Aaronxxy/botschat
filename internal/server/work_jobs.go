package server

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"pichat/internal/i18n"
)

// A job is attached to the exact delegated card, never by matching its
// label or the latest message in a busy group. Its parent may itself be
// linked to an original goal, but that reference stays server-side.
type workBinding struct {
	parent, lead                                      string
	taskVersion, parentVersion, agentEpoch, leadEpoch int64
}

// Starting work and returning a result share provenance checks, not
// execution rights. A newer direction can stop execution without
// suppressing a non-command report of what already happened.
const workDelegation = ` FROM tasks t JOIN task_parents l ON l.task_id=t.id AND l.relation='delegate'
 JOIN tasks p ON p.id=l.parent_id AND p.assignee_id=t.created_by
 JOIN principals w ON w.id=t.assignee_id JOIN principals a ON a.id=p.assignee_id AND a.owner_id=w.owner_id
 JOIN groups g ON g.id=t.group_id AND g.work_of=a.id
 JOIN members m ON m.group_id=t.group_id AND m.principal_id=t.assignee_id
 JOIN members lead ON lead.group_id=t.group_id AND lead.principal_id=a.id
 JOIN members orig ON orig.group_id=p.group_id AND orig.principal_id=a.id
 JOIN messages src ON src.group_id=t.group_id AND src.seq=t.source_seq AND src.author_id=a.id
 JOIN mentions target ON target.group_id=t.group_id AND target.seq=t.source_seq AND target.target_id=w.id AND target.hop_stopped=0
`

var workProvenance = `
 AND t.freeze_reason='' AND p.freeze_reason=''
 AND w.disabled=0 AND w.deleted_at IS NULL AND w.successor_id IS NULL
 AND a.disabled=0 AND a.deleted_at IS NULL AND a.successor_id IS NULL
 AND NOT EXISTS(SELECT 1 FROM task_origins orig LEFT JOIN messages source ON source.group_id=orig.group_id AND source.seq=orig.seq
 WHERE orig.task_id=t.id AND (source.seq IS NULL OR source.recalled_at IS NOT NULL))
 AND src.recalled_at IS NULL AND ` + viaCommandsSQL("src") + `
 AND NOT EXISTS(SELECT 1 FROM task_checkpoints c WHERE c.task_id IN (p.id,t.id) AND c.tracking<>'active')
 AND NOT EXISTS(SELECT 1 FROM swarm_links WHERE task_id IN (p.id,t.id))
`

func (s *Server) workBinding(q querier, gid, agent, task string) (workBinding, error) {
	var b workBinding
	var linked bool
	err := q.QueryRow(`SELECT p.id,p.assignee_id,t.scope_version,p.scope_version,w.handoff_note_seq,a.handoff_note_seq,
  EXISTS(SELECT 1 FROM task_returns WHERE task_id=p.id)
`+workDelegation+`
 WHERE t.id=? AND t.group_id=? AND t.assignee_id=? AND t.status IN ('todo','doing') AND p.status IN ('todo','doing')
 AND t.blocked_by='' AND p.blocked_by='' AND t.delivery_seq=0 AND p.delivery_seq=0
`+workProvenance+`
 AND NOT EXISTS(SELECT 1 FROM tasks u,json_each(u.depends_on) d LEFT JOIN tasks dep ON dep.id=d.value
   WHERE u.id IN (t.id,p.id) AND (dep.id IS NULL OR dep.status<>'done' OR dep.freeze_reason<>''))
 AND NOT EXISTS(SELECT 1 FROM decisions WHERE task_id IN (t.id,p.id) AND status='open')
 AND NOT EXISTS(SELECT 1 FROM direct_requests n JOIN groups room ON room.id=n.group_id
   WHERE n.owner_direction=1 AND n.agent_id IN (w.id,a.id) AND n.created_at>t.created_at AND
    (n.group_id IN (t.group_id,p.group_id) OR room.kind='dm'))`, task, gid, agent).Scan(&b.parent, &b.lead, &b.taskVersion, &b.parentVersion, &b.agentEpoch, &b.leadEpoch, &linked)
	if errors.Is(err, sql.ErrNoRows) {
		return b, controlDenied()
	}
	if err != nil {
		return b, err
	}
	if repairWorker(b.lead) != agent || !directBoss(q, agent, b.lead) || !s.canCommand(q, b.lead, agent, gid) {
		return b, controlDenied()
	}
	if linked {
		route, err := s.taskReturnRoute(q, b.parent, returnForWork)
		if err != nil {
			return b, err
		}
		if route.lead != b.lead {
			return b, controlDenied()
		}
	}
	return b, nil
}

func (s *Server) bindWorkJob(tx *sql.Tx, a *actor, job, task, label string) error {
	if !opsCommander(a) || a.ExecutionID == "" {
		return controlDenied()
	}
	b, err := s.workBinding(tx, a.RunLabel, a.ID, task)
	if err != nil {
		return err
	}
	var duplicate bool
	label = fmt.Sprintf("%x", sha256.Sum256([]byte(label)))
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM work_jobs w JOIN jobs j ON j.id=w.job_id WHERE w.task_id=? AND w.label=? AND j.status='running')", task, label).Scan(&duplicate); err != nil {
		return err
	}
	if duplicate {
		return errf(409, "job_exists", "此轮同卡同名作业已登记，请先核对原作业。")
	}
	var active string
	err = tx.QueryRow(`SELECT w.batch FROM work_jobs w JOIN jobs j ON j.id=w.job_id
 WHERE w.parent_id=? AND w.parent_version=? AND j.agent_id=? AND w.agent_epoch=? AND w.lead_epoch=?
 AND j.status='running' LIMIT 1`, b.parent, b.parentVersion, a.ID, b.agentEpoch, b.leadEpoch).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		active = job
	} else if err != nil {
		return err
	}
	r, err := tx.Exec(`INSERT INTO work_jobs(job_id,task_id,parent_id,task_version,parent_version,agent_epoch,lead_epoch,execution,label,batch,issued_at)
 VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(task_id,execution,label) DO NOTHING`, job, task, b.parent, b.taskVersion, b.parentVersion, b.agentEpoch, b.leadEpoch, a.ExecutionID, label, active, now())
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return errf(409, "job_exists", "此轮同卡同名作业已登记，请先核对原作业。")
	}
	return nil
}

// A queued job may outlive its run token. Revalidate the original binding
// before leaving the queue. A deleted task must never become an unbound job.
func (s *Server) boundJob(q querier, id, gid, agent string) (string, string, bool, error) {
	var task, batch string
	var old workBinding
	err := q.QueryRow("SELECT task_id,parent_id,task_version,parent_version,agent_epoch,lead_epoch,batch FROM work_jobs WHERE job_id=?", id).Scan(&task, &old.parent, &old.taskVersion, &old.parentVersion, &old.agentEpoch, &old.leadEpoch, &batch)
	if err == sql.ErrNoRows {
		return "", "", true, nil
	}
	if err != nil {
		return "", "", false, err
	}
	b, err := s.workBinding(q, gid, agent, task)
	var api *apiError
	if err != nil && !errors.As(err, &api) {
		return "", "", false, err
	}
	return task, batch, err == nil && old.parent == b.parent && old.taskVersion == b.taskVersion && old.parentVersion == b.parentVersion && old.agentEpoch == b.agentEpoch && old.leadEpoch == b.leadEpoch, nil
}

func (s *Server) jobReturn(tx *sql.Tx, after *[]func(), batch string) error {
	var parent string
	var running, failed int
	err := tx.QueryRow(`SELECT w.parent_id,sum(j.status='running'),sum(j.status NOT IN ('running','done'))
 FROM work_jobs w JOIN jobs j ON j.id=w.job_id WHERE w.batch=? GROUP BY w.parent_id`, batch).Scan(&parent, &running, &failed)
	if err != nil || running > 0 {
		return err
	}
	outcome := "job_done"
	if failed > 0 {
		outcome = "job_failed"
	}
	return s.reportJobBatch(tx, after, batch, parent, outcome)
}

// At least one delegation must still lead to this exact parent. Any
// failures count, including jobs on a sibling frozen during execution.
// Never let the order of the callbacks select the route.
func (s *Server) reportJobBatch(tx *sql.Tx, after *[]func(), batch, parent, outcome string) error {
	var lead string
	err := tx.QueryRow("SELECT coalesce(assignee_id,'') FROM tasks WHERE id=?", parent).Scan(&lead)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	worker := repairWorker(lead)
	if worker == "" || !directBoss(tx, worker, lead) {
		return nil
	}
	var gid string
	err = tx.QueryRow(`SELECT t.group_id `+workDelegation+`
 JOIN work_jobs x ON x.task_id=t.id AND x.parent_id=p.id
 JOIN jobs j ON j.id=x.job_id AND j.group_id=t.group_id AND j.agent_id=w.id
 WHERE x.batch=? AND p.id=? AND w.id=? AND p.status IN `+workResultStates+`
 AND t.scope_version=x.task_version AND p.scope_version=x.parent_version
 AND w.handoff_note_seq=x.agent_epoch AND a.handoff_note_seq=x.lead_epoch`+workProvenance+` LIMIT 1`, batch, parent, worker).Scan(&gid)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if !s.canCommand(tx, lead, worker, gid) {
		return nil
	}
	return s.workOutcome(tx, after, parent, batch, outcome)
}

// Return a typed, local-only receipt. A workspace event never carries
// task text, a job ID or evidence into the coordination or goal room.
func (s *Server) workOutcome(tx *sql.Tx, after *[]func(), parent, source, outcome string) error {
	var linked bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM task_returns WHERE task_id=?)", parent).Scan(&linked); err != nil {
		return err
	}
	if linked {
		return s.queueTaskReturn(tx, after, parent, outcome)
	}
	// No further hop: notify the local goal's lead without job text, IDs
	// or a project-tier command. A process exit is not a review result.
	card, err := s.loadTask(tx, parent)
	if err != nil {
		return err
	}
	meta := obj{"type": "work_result", "taskId": parent, "agentId": card.AssigneeID, "commander": false, "outcome": outcome}
	text := i18n.T(s.langOf(card.AssigneeID), "本群任务 %s 收到工作区回执（%s）。请核对交付，此通知不代表已验收。", parent, outcome)
	sent, err := s.tryLocalNotice(tx, after, card.AssigneeID, card.GroupID, text, meta, false)
	if err != nil || sent {
		return err
	}
	// A separate durable entry per job batch or evidence check. A later
	// transition of the same check supersedes its previous pending result.
	_, err = tx.Exec(`INSERT INTO work_result_queue(source_id,parent_id,outcome,due) VALUES(?,?,?,?)
 ON CONFLICT(source_id) DO UPDATE SET outcome=excluded.outcome,due=excluded.due`, source, parent, outcome, now()+time.Minute.Milliseconds())
	return err
}

// The coordination room sees only a local card and aggregate state. File
// paths, labels, private task IDs, output and job secrets stay in the workspace.
func (s *Server) workJobStatus(a *actor) ([]obj, error) {
	rows, err := s.db.R.Query(`SELECT p.id,CASE WHEN p.group_id=?1 THEN p.id ELSE h.goal_id END,sum(j.queued=1 AND j.status='running'),sum(j.queued=0 AND j.status='running'),sum(j.status='done'),sum(j.status IN ('failed','lost'))
 FROM work_jobs w JOIN jobs j ON j.id=w.job_id JOIN tasks p ON p.id=w.parent_id
 JOIN tasks t ON t.id=w.task_id AND t.assignee_id=j.agent_id AND t.group_id=j.group_id
 JOIN members me ON me.group_id=j.group_id AND me.principal_id=p.assignee_id
 JOIN principals lead ON lead.id=p.assignee_id AND lead.handoff_note_seq=w.lead_epoch
 LEFT JOIN task_returns h ON h.task_id=p.id AND h.agent_id=p.assignee_id
 LEFT JOIN tasks root ON root.id=h.goal_id AND root.assignee_id=p.assignee_id
 WHERE (p.group_id=?1 OR root.group_id=?1) AND p.assignee_id=?2 AND t.created_by=p.assignee_id AND p.scope_version=w.parent_version
 AND EXISTS(SELECT 1 FROM principals emp WHERE emp.id=t.assignee_id AND emp.handoff_note_seq=w.agent_epoch AND emp.disabled=0 AND emp.deleted_at IS NULL)
 AND (j.status='running' OR j.ended_at>?3) GROUP BY p.id ORDER BY max(w.issued_at) DESC LIMIT 100`, a.RunLabel, a.ID, now()-24*time.Hour.Milliseconds())
	if err != nil {
		return nil, err
	}
	type aggregate struct {
		card, visible string
		stats         obj
	}
	var list []aggregate
	for rows.Next() {
		var id, visible string
		var queued, running, done, failed int
		if err := rows.Scan(&id, &visible, &queued, &running, &done, &failed); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, aggregate{id, visible, obj{"taskId": visible, "queued": queued, "running": running, "done": done, "failed": failed}})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []obj{}
	for _, v := range list {
		if v.card != v.visible {
			route, err := s.taskReturnRoute(s.db.R, v.card, returnForReceipt)
			if err != nil {
				return nil, err
			}
			if route.lead != a.ID || route.room != a.RunLabel || route.goal != v.visible {
				continue
			}
		}
		out = append(out, v.stats)
	}
	return out, nil
}
