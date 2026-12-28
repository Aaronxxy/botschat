package server

import (
	"database/sql"
	"encoding/json"
	"strings"
)

const (
	maxGoalLines   = 200
	maxGoalSources = 4000
	maxGoalHistory = 40
)

// Start with the sparse checkpoint index, never with all messages or all
// prefixed tasks. The request must have actually targeted the creating
// agent. A human-created task can itself serve as the original instruction.
// Check membership at every hop: a visible grandchild behind a hidden
// workspace must not affect the answer, even its order or counters.
// CROSS JOIN keeps SQLite on the small, indexed set of IDs at each
// stage. Reordering the walk can otherwise scan the entire task list.
const goalQuery = `
WITH RECURSIVE related(id) AS (
 -- Direct questions and assignments may be on a child. Walk up only
 -- readable paths. This does not confer membership in the source chat.
 SELECT q.task_id FROM decisions q CROSS JOIN members me ON me.group_id=q.group_id AND me.principal_id=?1
 WHERE q.ask_to=?1 AND q.status='open' AND q.task_id IS NOT NULL
 UNION
 SELECT t.id FROM tasks t CROSS JOIN task_parents l ON l.task_id=t.id
 CROSS JOIN members me ON me.group_id=t.group_id AND me.principal_id=?1
 WHERE t.assignee_id=?1
 UNION
 SELECT l.parent_id FROM related r CROSS JOIN task_parents l ON l.task_id=r.id
 CROSS JOIN tasks t ON t.id=l.parent_id
 CROSS JOIN members me ON me.group_id=t.group_id AND me.principal_id=?1
), roots(id) AS (
 SELECT t.id FROM members me
 CROSS JOIN task_checkpoints c ON c.group_id=me.group_id
 CROSS JOIN tasks t ON t.id=c.task_id AND t.group_id=c.group_id AND c.dismissed=0
 CROSS JOIN principals creator ON creator.id=t.created_by
 LEFT JOIN messages m ON m.group_id=t.group_id AND m.seq=t.source_seq AND m.kind='text' AND m.recalled_at IS NULL
 LEFT JOIN direct_requests d ON d.group_id=m.group_id AND d.seq=m.seq AND d.agent_id=t.created_by
 WHERE me.principal_id=?1 AND (?2='' OR c.task_id=?2) AND t.goal<>''
 AND (creator.kind='human' AND (t.source_seq IS NULL OR m.seq IS NOT NULL)
      OR d.agent_id IS NOT NULL AND EXISTS (SELECT 1 FROM principals h WHERE h.id=m.author_id AND h.kind='human'))
 AND (?1 IN (t.created_by,t.assignee_id,t.lead_id,t.reviewer_id,m.author_id)
      OR t.id IN (SELECT id FROM related))
 ORDER BY t.status='done', c.tracking<>'active', coalesce(t.done_at,nullif(t.progress_at,0),t.created_at) DESC,t.id LIMIT ?3
), path(root,id,relation,parent) AS (
 SELECT id,id,'primary','' FROM roots
 UNION ALL
 SELECT p.root,t.id,l.relation,p.id FROM path p
 CROSS JOIN task_parents l ON l.parent_id=p.id
 CROSS JOIN tasks t ON t.id=l.task_id
 CROSS JOIN members me ON me.group_id=t.group_id AND me.principal_id=?1
 LIMIT ?4
)
SELECT p.root,p.relation,p.parent,t.id,t.group_id,t.title,t.status,t.goal,t.progress,t.progress_at,t.progress_outdated,
 CASE WHEN ?2<>'' AND p.root=p.id THEN t.report_flow ELSE '' END,
 t.created_at,t.updated_at,coalesce(t.done_at,0),coalesce(t.source_seq,0),t.delivery_seq,
 t.freeze_reason,t.blocked_by,t.risk,t.rejected_seq,
 coalesce(c.checkpoint,''),coalesce(c.changed_at,0),coalesce(nullif(c.tracking,'active'),''),coalesce(c.tracking_at,0),
 coalesce((SELECT min(a.fire_at) FROM alarms a WHERE a.task_id=t.id),0),
 coalesce(nullif(o.nick,''),person.display_name,''),
 CASE WHEN p.root=p.id THEN coalesce((SELECT at FROM task_events WHERE task_id=t.id
  AND kind IN ('status','scope','passed','rejected','withdrawn') ORDER BY id DESC LIMIT 1),t.created_at) ELSE 0 END,
 CASE WHEN t.status<>'done' AND (t.status='blocked' OR t.freeze_reason<>'' OR t.risk='high' OR t.delivery_seq>0 OR t.rejected_seq>0)
  THEN coalesce((SELECT CASE WHEN kind='scope' THEN 0 ELSE at END FROM task_events WHERE task_id=t.id AND CASE
   WHEN t.freeze_reason<>'' THEN kind='frozen'
   WHEN t.status='blocked' THEN kind IN ('blocked','status','rejected')
   WHEN t.rejected_seq>0 AND t.delivery_seq=0 THEN kind='rejected'
   WHEN t.risk='high' THEN kind='risk'
   -- Keep the delivery link, but don't advertise a past scope's submission
   -- as current. A required independent review remains actionable.
   ELSE kind='delivered' OR (kind='scope' AND t.independent_review=0) END ORDER BY id DESC LIMIT 1),t.created_at)
  ELSE 0 END
FROM path p CROSS JOIN tasks t ON t.id=p.id
 LEFT JOIN task_checkpoints c ON c.task_id=t.id
 LEFT JOIN principals person ON person.id=coalesce(t.lead_id,t.assignee_id,t.created_by)
 LEFT JOIN members o ON o.group_id=t.group_id AND o.principal_id=person.id
ORDER BY p.relation='primary' DESC,t.status='done',coalesce(t.done_at,nullif(t.progress_at,0),t.created_at) DESC,t.id`

type goalSource struct {
	ParentTaskID string `json:"parentTaskId,omitempty"`
	ID           string `json:"id"`
	GroupID      string `json:"groupId"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	Who          string `json:"who"`
	Relation     string `json:"relation"`
	Progress     string `json:"progress"`
	ProgressAt   int64  `json:"progressAt"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
	DoneAt       int64  `json:"doneAt,omitempty"`
	Seq          int64  `json:"sourceSeq,omitempty"`
	Delivery     int64  `json:"deliverySeq,omitempty"`
}

type goalLine struct {
	// Overview only. Shared assignments are peers. DisplayWith keeps a
	// follow-up under its local assignment without changing task ancestry.
	SharedWith         string      `json:"sharedWith,omitempty"`
	DisplayWith        string      `json:"displayWith,omitempty"`
	DisplayTitle       string      `json:"displayTitle,omitempty"`
	CheckpointOutdated bool        `json:"checkpointOutdated,omitempty"`
	Tracking           string      `json:"tracking,omitempty"`
	TrackingAt         int64       `json:"trackingAt,omitempty"`
	Execution          *goalUpdate `json:"execution,omitempty"`
	Milestone          *goalUpdate `json:"milestone,omitempty"`
	Flow               *taskFlow   `json:"flow,omitempty"`
	ProgressOutdated   bool        `json:"progressOutdated,omitempty"`
	goalSource
	ActivityAt   int64        `json:"activityAt"`
	StatusAt     int64        `json:"statusAt"`
	Goal         string       `json:"goal"`
	Checkpoint   string       `json:"checkpoint"`
	CheckpointAt int64        `json:"checkpointAt"`
	CheckAt      int64        `json:"checkAt,omitempty"`
	SourceCount  int          `json:"sourceCount"`
	Notice       *goalNotice  `json:"notice,omitempty"`
	Sources      []goalSource `json:"sources,omitempty"`
	History      []obj        `json:"history,omitempty"`
}

type goalNotice struct {
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	At       int64  `json:"at"`
	TaskID   string `json:"taskId"`
	Who      string `json:"who"`
	priority int
}

// An execution risk never replaces the primary report. Prefer a current
// obstacle to a risk classification or a pending delivery.
func (g *goalLine) observe(src goalSource, frozen, blocked, risk string, rejected, at int64) {
	if g.Status == "done" || onHold(g.Tracking) || src.Status == "done" {
		return
	}
	n := &goalNotice{At: at, TaskID: src.ID, Who: src.Who, Text: src.Title}
	switch {
	case frozen != "":
		n.Kind, n.priority, n.Text = "frozen", 4, frozen
	case src.Status == "blocked":
		n.Kind, n.priority = "blocked", 4
		if blocked != "" {
			n.Text = blocked
		}
	case rejected > 0 && src.Delivery == 0:
		n.Kind, n.priority = "rejected", 3
	case risk == "high":
		n.Kind, n.priority = "risk", 2
	case src.Delivery > 0 && at > 0:
		n.Kind, n.priority = "delivered", 1
	default:
		return
	}
	if old := g.Notice; old == nil || n.priority > old.priority || (n.priority == old.priority && n.At > old.At) {
		g.Notice = n
	}
}

func (s *Server) getGoalLines(c *ctx) (any, error) {
	if !c.a.isHuman() || c.a.TokenKind != "session" {
		return nil, errForbidden()
	}
	viewer, id := c.a.ID, strings.TrimSpace(c.r.URL.Query().Get("id"))
	tx, err := s.db.R.BeginTx(c.r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	gids, err := scanStrings(tx.Query(workstreamGroups, viewer))
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(goalQuery, viewer, id, maxGoalLines+1, maxGoalSources+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	goals := []*goalLine{}
	byID := map[string]*goalLine{}
	visible := map[string]string{}
	clipped := false
	var changed []string
	for rows.Next() {
		var root, frozen, blocked, risk, flow string
		var rejected, noticeAt int64
		var r goalLine
		if err := rows.Scan(&root, &r.Relation, &r.ParentTaskID, &r.ID, &r.GroupID, &r.Title, &r.Status, &r.Goal, &r.Progress, &r.ProgressAt, &r.ProgressOutdated, &flow,
			&r.CreatedAt, &r.UpdatedAt, &r.DoneAt, &r.Seq, &r.Delivery, &frozen, &blocked, &risk, &rejected, &r.Checkpoint, &r.CheckpointAt, &r.Tracking, &r.TrackingAt, &r.CheckAt, &r.Who, &r.StatusAt, &noticeAt); err != nil {
			return nil, err
		}
		if len(visible) >= maxGoalSources {
			clipped = true
			break
		}
		if r.ID == root {
			if len(goals) >= maxGoalLines {
				clipped = true
				continue
			}
			if r.Status == "done" {
				r.Tracking = ""
			}
			if onHold(r.Tracking) {
				r.CheckAt, r.Checkpoint = 0, ""
			}
			if flow != "" && !onHold(r.Tracking) {
				if err := json.Unmarshal([]byte(flow), &r.Flow); err != nil {
					return nil, err
				}
			}
			goals = append(goals, &r)
			byID[root] = &r
		}
		g := byID[root]
		if g == nil {
			continue
		}
		visible[r.ID] = root
		g.SourceCount++
		g.ActivityAt = max(g.ActivityAt, r.UpdatedAt)
		g.observe(r.goalSource, frozen, blocked, risk, rejected, noticeAt)
		if r.ID != root && g.Status != "done" && !onHold(g.Tracking) && r.UpdatedAt >= g.evidenceSince() {
			changed = append(changed, r.ID)
		}
		if id != "" {
			g.Sources = append(g.Sources, r.goalSource)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if id != "" && byID[id] == nil {
		return nil, errNotFound()
	}
	if id == "" {
		if err := groupGoalSummaries(tx, goals, viewer, s.goalLabels[viewer]); err != nil {
			return nil, err
		}
	}
	if len(changed) > 0 {
		if err := loadExecution(tx, changed, visible, byID); err != nil {
			return nil, err
		}
	}
	pending := []obj{}
	if len(visible) > 0 {
		// Only task IDs from the authorized traversal may select questions
		// and history. Do not fetch notes, decision settings or chat bodies.
		keys := make([]string, 0, len(visible))
		for k := range visible {
			keys = append(keys, k)
		}
		ids := mustJSON(keys)
		q, err := tx.Query(`SELECT d.id,d.task_id,d.group_id,d.seq,d.question,d.created_at
			FROM json_each(?) v CROSS JOIN decisions d ON d.task_id=v.value
			CROSS JOIN tasks t ON t.id=d.task_id AND t.group_id=d.group_id
			WHERE d.status='open' AND d.ask_to=? ORDER BY d.created_at DESC,d.id`, ids, viewer)
		if err != nil {
			return nil, err
		}
		defer q.Close()
		for q.Next() {
			var decision, task, group, question string
			var seq, at int64
			if err := q.Scan(&decision, &task, &group, &seq, &question, &at); err != nil {
				return nil, err
			}
			if root := visible[task]; byID[root].Status != "done" {
				pending = append(pending, obj{"id": decision, "goalId": root, "groupId": group, "seq": seq, "question": question, "at": at})
			}
		}
		if err := q.Err(); err != nil {
			return nil, err
		}
		q.Close()
		if id != "" {
			if err := byID[id].loadHistory(tx, ids); err != nil {
				return nil, err
			}
		}
	}
	if err := s.finishWorkstreamRead(tx, viewer, gids); err != nil {
		return nil, err
	}
	return obj{"goals": goals, "pending": pending, "truncated": clipped}, nil
}

func (g *goalLine) loadHistory(tx *sql.Tx, ids string) error {
	rows, err := tx.Query(`SELECT e.task_id,e.kind,e.at,e.status,e.title,e.detail,coalesce(nullif(m.nick,''),p.display_name,'')
		FROM json_each(?) v CROSS JOIN task_events e ON e.task_id=v.value
		CROSS JOIN tasks t ON t.id=e.task_id AND t.group_id=e.group_id
		LEFT JOIN principals p ON p.id=e.actor_id LEFT JOIN members m ON m.group_id=e.group_id AND m.principal_id=e.actor_id
		WHERE e.kind<>'dependencies' ORDER BY e.at DESC,e.id DESC LIMIT ?`, ids, maxGoalHistory)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var task, kind, status, title, detail, who string
		var at int64
		if err := rows.Scan(&task, &kind, &at, &status, &title, &detail, &who); err != nil {
			return err
		}
		g.History = append(g.History, obj{"taskId": task, "kind": kind, "at": at, "status": status, "title": title, "detail": detail, "who": who})
	}
	return rows.Err()
}
