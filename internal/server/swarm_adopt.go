package server

import (
	"database/sql"
	"fmt"
)

// An owner imports a snapshot of existing assignments. IDs are references
// only. No new owner, role, task state, dependency or evidence can be supplied.
type adoptTask struct {
	ID      string `json:"id"`
	Version int64  `json:"scopeVersion"`
	Updated int64  `json:"updatedAt"`
}

func cannotAdopt() error {
	return errf(409, "swarm_adopt", "请选同一主管工作区内的直属任务。需保留原审核人、有效交付和已完成的前置任务，任务不能冻结或已被接管")
}

func (s *Server) swarmAdopt(a *actor, req swarmRequest) (*swarmRun, error) {
	if !a.isHuman() || !s.swarmEnabled() {
		return nil, controlDenied()
	}
	if req.Lead == "" || len(req.Tasks) < 1 || len(req.Tasks) > maxSwarmSteps || len(req.Steps) > 0 || req.SourceSeq != 0 || req.ID != "" {
		return nil, cannotAdopt()
	}
	var run *swarmRun
	err := s.tx(func(tx *sql.Tx, after *[]func()) error {
		var gid string
		if tx.QueryRow(`SELECT g.id FROM groups g JOIN principals p ON p.id=g.work_of
		 JOIN members m ON m.group_id=g.id AND m.principal_id=p.owner_id
		 WHERE g.work_of=? AND p.owner_id=?`, req.Lead, a.ID).Scan(&gid) != nil {
			return swarmMissing()
		}
		tasks := map[string]*taskRow{}
		var previous string
		for _, ref := range req.Tasks {
			t, err := s.loadTask(tx, ref.ID)
			if err != nil || t.GroupID != gid || t.SwarmArchived || tasks[t.ID] != nil {
				return cannotAdopt()
			}
			if t.SwarmID != "" {
				previous = t.SwarmID
			}
			tasks[t.ID] = t
		}
		// A repeat POST after response loss is a read of the same plan.
		if previous != "" {
			r, err := swarmLoad(tx, previous)
			if err != nil || !s.swarmCanRead(tx, r, a) || r.Lead != req.Lead || len(r.Steps) != len(req.Tasks) {
				return cannotAdopt()
			}
			for _, v := range r.Steps {
				if !v.Imported || tasks[v.Task] == nil {
					return cannotAdopt()
				}
			}
			run = r
			return nil
		}
		for _, ref := range req.Tasks {
			t := tasks[ref.ID]
			if t.ScopeVersion != ref.Version || t.UpdatedAt != ref.Updated {
				return swarmConflict()
			}
			if t.FreezeReason != "" || t.AssigneeID == "" || t.LeadID != "" && t.LeadID != req.Lead ||
				t.IndependentReview && t.ReviewerID == "" || t.DependsOn == nil {
				return cannotAdopt()
			}
			if t.Status == "done" && t.DeliverySeq == 0 {
				return cannotAdopt()
			}
			if t.DeliverySeq != 0 {
				author, err := deliveryAuthor(tx, gid, t.DeliverySeq)
				if err != nil || author != t.AssigneeID || author != t.DeliveredBy || !adoptedDelivery(tx, t, t.DeliverySeq) || t.Status != "doing" && t.Status != "done" {
					return cannotAdopt()
				}
				if t.Status == "done" && t.IndependentReview && (t.ReviewedBy != t.ReviewerID || t.ReviewedBy == author) {
					return cannotAdopt()
				}
				if t.Status == "done" && t.Risk == "high" && s.highNeedsOwner(tx, t.AssigneeID, t.ReviewedBy) && !taskApproved(tx, t.ID, t.AssigneeID, a.ID) {
					return highApprovalRequired()
				}
			}
		}
		// Preserve the existing graph regardless of selection order. Never
		// turn an unresolved ordinary edge into permission to release work.
		keys := map[string]string{}
		ordered := []*taskRow{}
		plan := swarmRequest{Lead: req.Lead, Goal: req.Goal, Limit: req.Limit, PerHost: req.PerHost}
		var visit func(*taskRow) error
		visit = func(t *taskRow) error {
			if key, ok := keys[t.ID]; ok {
				if key == "" {
					return cannotAdopt()
				}
				return nil
			}
			keys[t.ID] = ""
			needs := []string{}
			for _, dep := range t.DependsOn {
				up := tasks[dep]
				if up == nil || up.Status != "done" {
					return cannotAdopt()
				}
				if err := visit(up); err != nil {
					return err
				}
				needs = append(needs, keys[dep])
			}
			key := fmt.Sprintf("T%d", len(ordered)+1)
			keys[t.ID] = key
			ordered = append(ordered, t)
			plan.Steps = append(plan.Steps, swarmSpec{Key: key, Title: t.Title, Brief: t.Goal, Worker: t.AssigneeID, Reviewer: t.ReviewerID, Risk: t.Risk, Needs: needs})
			return nil
		}
		for _, ref := range req.Tasks {
			if err := visit(tasks[ref.ID]); err != nil {
				return err
			}
		}
		r, err := s.swarmPlan(tx, a, plan)
		if err != nil {
			return err
		}
		if err = s.registerSwarm(tx, after, a, r); err != nil {
			return err
		}
		for i, v := range r.Steps {
			t := ordered[i]
			v.Imported = true
			v.Task, v.Version, v.Seq = t.ID, t.ScopeVersion, t.DeliverySeq
			v.State = t.Status
			if t.Status == "todo" {
				v.State = "queued"
			}
			if t.Status == "doing" && t.DeliverySeq > 0 && t.ReviewerID != "" {
				v.State = "review"
			}
			v.Started = t.CreatedAt
			v.Progress, v.ProgressAt = t.Progress, t.ProgressAt
			if t.Status == "blocked" && t.BlockedBy != "" {
				v.Progress = t.BlockedBy
			}
			v.resetCheck()
			if v.Due > 0 && t.NextCheckAt > v.Due {
				v.Due = t.NextCheckAt
			}
			for _, key := range v.Needs {
				up := r.step(key)
				v.Inputs = append(v.Inputs, swarmInput{up.Task, up.Version, up.Seq})
			}
			if !r.inputsValid(tx, v) {
				return cannotAdopt()
			}
			if _, err := tx.Exec(`INSERT INTO swarm_links(task_id,run_id,step) VALUES(?,?,?)`, t.ID, r.ID, v.Key); err != nil {
				return err
			}
			t.SwarmID, t.SwarmStep = r.ID, v.Key
			if err := s.emitTask(tx, after, t, false); err != nil {
				return err
			}
			if err := r.event(tx, v, "adopt", a.ID, v.active(), "", 0); err != nil {
				return err
			}
			if v.Seq > 0 {
				if err := r.event(tx, v, "delivery", t.DeliveredBy, "", "", v.Seq); err != nil {
					return err
				}
			}
		}
		run = r
		// No advance, dispatch, alarm reset, or synthetic acceptance on import.
		// Even a fully finished selection remains a historical plan only.
		complete := true
		for _, v := range r.Steps {
			if v.State != "done" {
				complete = false
				break
			}
		}
		if complete {
			r.State = "completed"
		}
		return s.swarmSave(tx, after, r)
	})
	return run, err
}

// Ordinary cards may have no assignment message. Proof must still be
// newer than the card, local, live and unique across tasks.
func adoptedDelivery(tx *sql.Tx, t *taskRow, seq int64) bool {
	var ok bool
	return tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM messages m WHERE m.group_id=?1 AND m.seq=?2 AND m.recalled_at IS NULL
	 AND m.created_at>=?3 AND m.author_id=?4)
	 AND NOT EXISTS(SELECT 1 FROM tasks WHERE group_id=?1 AND delivery_seq=?2 AND id<>?5)`,
		t.GroupID, seq, t.CreatedAt, t.AssigneeID, t.ID).Scan(&ok) == nil && ok
}
