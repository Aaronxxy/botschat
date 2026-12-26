package server

import (
	"database/sql"
	"strings"
)

// The task itself is the stable goal ID. Edges always point from a newly
// inserted task to an existing task. A prerequisite alone is never a parent.
func (s *Server) linkGoalTask(tx *sql.Tx, a *actor, gid, id string, in newTask) error {
	parent, relation := strings.TrimSpace(in.ParentTaskID), "subtask"
	switch {
	case parent != "":
		if in.ReviewOf != "" || in.ReworkOf != "" {
			return badRequest("审核和返工已有来源，不要再指定 parentTaskId")
		}
		origin := gid
		// Only toolDelegate can cross groups. It has already checked the
		// receiving workspace and dispatch authority in this transaction.
		if in.delegation {
			relation = "delegate"
			if a.TokenKind == "run" {
				origin = a.RunLabel
			}
		}
		if _, err := s.role(tx, a, origin); err != nil {
			return err
		}
		t, err := s.loadTask(tx, parent)
		if err != nil || t.GroupID != origin || !canEditTask(a, t) || t.FreezeReason != "" {
			return badRequest("parentTaskId 必须是来源会话中有权修改的未冻结任务")
		}
	case in.ReviewOf != "":
		// Already checked in taskDependencies.resolve, including delivery.
		parent, relation = in.ReviewOf, "reviewOf"
	case in.ReworkOf != "":
		parent, relation = in.ReworkOf, "reworkOf"
	default:
		if strings.TrimSpace(in.Checkpoint) == "" {
			return nil
		}
		return putCheckpoint(tx, id, cleanProgress(cleanTaskNote(in.Checkpoint)))
	}
	_, err := tx.Exec(`INSERT INTO task_parents(task_id,parent_id,relation) VALUES(?,?,?)`, id, parent, relation)
	return err
}

func putCheckpoint(tx *sql.Tx, id, text string) error {
	if text == "" {
		_, err := tx.Exec(`UPDATE task_checkpoints SET dismissed=1,checkpoint='',changed_at=? WHERE task_id=? AND dismissed=0`, now(), id)
		return err
	}
	// A child can report progress, but never becomes a second goal, even
	// after the parent is removed. Never copy a private parent ID to it.
	// Explicitly restating the same check reconfirms its applicability.
	_, err := tx.Exec(`INSERT INTO task_checkpoints(task_id,group_id,checkpoint,changed_at)
		SELECT id,group_id,?,? FROM tasks WHERE id=? AND NOT EXISTS(SELECT 1 FROM task_parents WHERE task_id=tasks.id)
		ON CONFLICT(task_id) DO UPDATE SET dismissed=0,checkpoint=excluded.checkpoint,changed_at=excluded.changed_at`, text, now(), id)
	return err
}

func onHold(state string) bool {
	return state == "paused" || state == "taken_over"
}

// Keep the original checkpoint for the audit trail while on hold. On an
// explicit restart require fresh evidence before displaying a plan again.
// This changes no assignment, approval, job, wake or execution status.
func updateTracking(tx *sql.Tx, a *actor, t *taskRow, p taskPatch, done bool) error {
	state := *p.Tracking
	if state != "active" && !onHold(state) {
		return badRequest("跟进状态只能是 active、paused 或 taken_over")
	}
	if done || t.Status == "done" || t.Tracking == "" || t.Goal == "" || (p.Goal != nil && strings.TrimSpace(*p.Goal) == "") {
		return badRequest("只能调整未完成主任务的跟进状态")
	}
	if p.Checkpoint != nil && cleanProgress(cleanTaskNote(*p.Checkpoint)) == "" {
		return badRequest("调整跟进状态时不能取消跟进")
	}
	if a.isHuman() {
		if !ownerControls(tx, a.ID, t.GroupID, t.AssigneeID, t.CreatedBy, t.LeadID) && !(t.LeadID == "" && a.ID == t.CreatedBy) {
			return controlDenied()
		}
	} else if a.ID != t.LeadID && a.ID != t.AssigneeID && a.ID != t.CreatedBy {
		return controlDenied()
	}
	if state == t.Tracking {
		return nil
	}
	result, err := tx.Exec(`UPDATE task_checkpoints SET tracking=?1, tracking_at=?2,
		checkpoint=CASE WHEN ?1='active' THEN '' ELSE checkpoint END,
		changed_at=CASE WHEN ?1='active' THEN ?2 ELSE changed_at END
		WHERE task_id=?3 AND dismissed=0`, state, now(), t.ID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return badRequest("只能调整未完成主任务的跟进状态")
	}
	return nil
}
