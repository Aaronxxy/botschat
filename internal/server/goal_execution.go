package server

import "database/sql"

// The newest action plus, when distinct, one result or recovery. Never
// promote a child's status, deadline or reviewer to the primary task.
type goalUpdate struct {
	TaskID string `json:"taskId"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Who    string `json:"who"`
	At     int64  `json:"at"`
	id     int64
}

func (g *goalLine) reportAt() int64 {
	return max(g.CreatedAt, g.ProgressAt, g.StatusAt, g.TrackingAt)
}

// Replacing a progress report alone does not reconfirm an older check.
func (g *goalLine) evidenceSince() int64 {
	if g.Checkpoint != "" {
		return min(g.reportAt(), g.CheckpointAt)
	}
	return g.reportAt()
}

func (u *goalUpdate) newer(old *goalUpdate) bool {
	return old == nil || u.At > old.At || (u.At == old.At && u.id > old.id)
}

func (g *goalLine) record(u goalUpdate) {
	if g.Checkpoint != "" && u.At > g.CheckpointAt {
		g.CheckpointOutdated = true
	}
	if u.At <= g.reportAt() {
		return
	}
	if u.newer(g.Execution) {
		g.Execution = &u
	}
	switch u.Kind {
	case "passed", "completed", "resumed", "delivered":
		if u.newer(g.Milestone) {
			g.Milestone = &u
		}
	}
}

// One batch for visible children edited since the report or check. Seek
// the latest transition, latest report and (only for a restart) the previous
// state by task ID. Neither the 40-entry history window nor note edits
// determine what counts as news. Use the actual reporter, not the assignee.
const executionQuery = `
SELECT t.id,t.title,t.status,t.progress,t.progress_at,t.progress_outdated,t.blocked_by,
 coalesce(e.id,0),coalesce(e.at,0),coalesce(e.kind,''),coalesce(nullif(em.nick,''),ep.display_name,''),
 coalesce(r.id,0),coalesce(nullif(rm.nick,''),rp.display_name,''),
 coalesce(prev.status,''),CASE WHEN prev.kind IN ('progress','blocked') THEN prev.detail ELSE '' END
FROM json_each(?) v CROSS JOIN tasks t ON t.id=v.value
LEFT JOIN task_events e ON e.id=(
 SELECT id FROM task_events INDEXED BY ix_task_events_transition WHERE task_id=t.id
 AND kind IN ('status','passed','rejected','withdrawn','scope','delivered','unfrozen','frozen')
 ORDER BY id DESC LIMIT 1) AND e.group_id=t.group_id
LEFT JOIN task_events prev ON prev.id=CASE WHEN e.kind='status' AND e.status='doing' THEN
 (SELECT id FROM task_events WHERE task_id=t.id AND id<e.id ORDER BY id DESC LIMIT 1) END AND prev.group_id=t.group_id
LEFT JOIN task_events r ON r.id=CASE WHEN t.progress<>'' AND t.progress_outdated=0 THEN
 (SELECT id FROM task_events WHERE task_id=t.id AND kind='progress' ORDER BY id DESC LIMIT 1) END
 AND r.group_id=t.group_id AND r.detail=t.progress
LEFT JOIN principals ep ON ep.id=e.actor_id LEFT JOIN members em ON em.group_id=t.group_id AND em.principal_id=e.actor_id
LEFT JOIN principals rp ON rp.id=r.actor_id LEFT JOIN members rm ON rm.group_id=t.group_id AND rm.principal_id=r.actor_id`

func loadExecution(tx *sql.Tx, ids []string, visible map[string]string, goals map[string]*goalLine) error {
	rows, err := tx.Query(executionQuery, mustJSON(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e, r goalUpdate
		var title, status, blocked, prev, reason string
		var retired bool
		if err := rows.Scan(&e.TaskID, &title, &status, &r.Text, &r.At, &retired, &blocked, &e.id, &e.At, &e.Kind, &e.Who, &r.id, &r.Who, &prev, &reason); err != nil {
			return err
		}
		g := goals[visible[e.TaskID]]
		r.TaskID, r.Kind = e.TaskID, "progress"
		hasReport := !retired && r.id > e.id && r.Text != ""
		e.Text = title
		if e.Kind == "status" {
			switch status {
			case "done":
				e.Kind = "completed"
			case "doing":
				e.Kind = "started"
				if prev == "blocked" {
					e.Kind = "resumed"
					if reason != "" {
						e.Text = reason
					}
				}
			case "blocked":
				e.Kind = "blocked"
				if blocked != "" {
					e.Text = blocked
				}
			default:
				e.Kind = "pending"
			}
		}
		if e.Kind != "" && e.Kind != "scope" {
			if hasReport && (e.Kind == "passed" || e.Kind == "completed" || e.Kind == "delivered" || e.Kind == "started") && r.At <= e.At {
				e.Text = r.Text
				hasReport = false
			}
			g.record(e)
		}
		if hasReport {
			g.record(r)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, g := range goals {
		if g.Execution == g.Milestone {
			g.Milestone = nil
		}
	}
	return nil
}
