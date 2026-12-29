package server

import (
	"database/sql"
	"regexp"
	"slices"
	"strings"
)

// Listener-only transport. Models get neither the agent credential nor a
// lease. Derive the run, step, filesystem mode and identity from the stored
// notification rather than an arbitrary tool payload.
type swarmExecRequest struct {
	Op        string `json:"op"`
	ID        string `json:"id"`
	Lease     string `json:"lease"`
	Event     int64  `json:"eventId"`
	Execution string `json:"executionId"`
	State     string `json:"state"`
	Result    string `json:"result"`
	Branch    string `json:"branch"`
	Model     string `json:"model"`
}

var swarmBranchPattern = regexp.MustCompile(`^pichat/sw-[a-zA-Z0-9_-]{6,110}$`)

func validSwarmBranch(branch string) string {
	if swarmBranchPattern.MatchString(branch) {
		return branch
	}
	return ""
}
func (s *Server) swarmExec(c *ctx) (any, error) {
	var req swarmExecRequest
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	var res obj
	err := s.tx(func(tx *sql.Tx, after *[]func()) error {
		if c.a.TokenKind != "agent" {
			return controlDenied()
		}
		if err := currentActor(tx, c.a); err != nil {
			return err
		}
		var err error
		switch req.Op {
		case "claim":
			res, err = s.claimHelper(tx, after, c.a)
		case "heartbeat", "finish":
			res, err = s.updateHelper(tx, after, c.a, req)
		case "turn", "report":
			res, err = s.registerTurn(tx, after, c.a, req)
		default:
			return badRequest("未知的协作执行操作")
		}
		return err
	})
	return res, err
}

// Legacy API clients without host/session labels still use the scoped
// task API. This compatibility check concerns host-based CLI execution.
func (s *Server) swarmNeedsListener(q querier, group, who string, from, until int64) (bool, error) {
	rows, err := q.Query(`SELECT e.run_id,e.step,e.kind FROM members m
 JOIN mentions n ON n.group_id=m.group_id AND n.target_id=m.principal_id
 JOIN swarm_events e ON e.recipient=m.principal_id AND e.message_seq=n.seq
 JOIN swarm_runs r ON r.id=e.run_id AND r.group_id=m.group_id
 WHERE m.group_id=? AND m.principal_id=? AND (n.seq>m.last_read_seq OR n.seq BETWEEN ? AND ?) AND e.dispatch='sent'`, group, who, from, until)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, key, kind string
		if err = rows.Scan(&id, &key, &kind); err != nil {
			return false, err
		}
		r, err := swarmLoad(q, id)
		if err != nil {
			return false, err
		}
		p := r.Policies[who]
		if r.Parent != nil || p.Model != "" || p.Max > 0 || p.Hold != "" || slices.Contains([]string{"narrate", "stall", "recover", "peer", "helpers", "return"}, kind) {
			return true, nil
		}
		if v := r.step(key); v != nil && (v.needsTeam() || v.Fork != "" || v.Workspace != "" && v.Workspace != "inherit" || v.Child != "") {
			return true, nil
		}
	}
	return false, rows.Err()
}

// A portable context fork is an immutable view of work product, never
// the hidden transcript, unrelated workspace history, or a file grant.
// Only the current step itself or a declared dependency can be selected.
func (r *swarmRun) forkSnapshot(q querier, key string) (obj, error) {
	if key == "" {
		return nil, nil
	}
	v := r.step(key)
	if v == nil || (v.State != "done" && v.State != "doing") {
		return nil, swarmConflict()
	}
	out := obj{"step": v.Key, "taskId": v.Task, "version": v.Version, "title": v.Title, "progress": v.Progress, "at": v.ProgressAt, "seq": v.Seq}
	if v.Seq > 0 {
		var text string
		if q.QueryRow(`SELECT substr(body,1,4096) FROM messages WHERE group_id=? AND seq=? AND author_id=? AND recalled_at IS NULL`, r.Group, v.Seq, v.Worker).Scan(&text) != nil {
			return nil, swarmConflict()
		}
		out["delivery"] = text
	}
	return out, nil
}

func swarmModelHold(tx *sql.Tx, r *swarmRun, id string) (string, error) {
	p := r.Policies[id]
	if p.Hold != "" {
		return p.Hold, nil
	}
	if p.Max > 0 {
		used, err := swarmUsage(tx, r.ID, id)
		if err != nil {
			return "", err
		}
		if used >= p.Max {
			return "turns", nil
		}
	}
	if p.Model != "" {
		names, _, err := swarmChoices(tx, id)
		if err != nil {
			return "", err
		}
		if !slices.Contains(names, p.Model) {
			return "unavailable", nil
		}
	}
	return "", nil
}

func (s *Server) registerTurn(tx *sql.Tx, after *[]func(), a *actor, req swarmExecRequest) (obj, error) {
	if req.Event <= 0 || !executionIDPattern.MatchString(req.Execution) {
		return nil, swarmConflict()
	}
	var rid, step, kind, task string
	var seq int64
	if tx.QueryRow(`SELECT run_id,step,kind,task_id,message_seq FROM swarm_events WHERE id=? AND recipient=?`, req.Event, a.ID).Scan(&rid, &step, &kind, &task, &seq) != nil {
		return nil, swarmMissing()
	}
	r, err := swarmLoad(tx, rid)
	if err != nil {
		return nil, err
	}
	v := r.step(step)
	p := r.Policies[a.ID]
	if req.Op == "report" {
		if !slices.Contains([]string{"ok", "failed", "quota", "stopped"}, req.State) {
			return nil, badRequest("无效的协作运行结果")
		}
		model := strings.TrimSpace(req.Model)
		if !modelRe.MatchString(model) {
			model = ""
		}
		result, err := tx.Exec(`UPDATE swarm_turns SET state=?,updated_at=?,workspace=?,model=coalesce(nullif(?,''),model) WHERE event_id=? AND execution=? AND state='running'`, req.State, now(), validSwarmBranch(req.Branch), model, req.Event, req.Execution)
		if err != nil {
			return nil, err
		}
		if n, _ := result.RowsAffected(); n == 0 {
			return obj{"duplicate": true}, nil
		}
		if (req.State == "ok" || req.State == "failed") && kind == "complete" && a.ID == r.Lead {
			if err = s.queueHandoff(tx, after, r, req.Event); err != nil {
				return nil, err
			}
		}
		if (req.State == "ok" || req.State == "failed") && kind == "handoff" && a.ID == r.Lead {
			var ref int64
			if err = tx.QueryRow("SELECT ref FROM swarm_events WHERE id=?", req.Event).Scan(&ref); err != nil {
				return nil, err
			}
			// One bounded reconciliation after silence, never replay a worker.
			if err = s.enqueueParent(tx, after, r, ref, "handoff_check"); err != nil {
				return nil, err
			}
		}
		// A single blocked or completed thread must not idle an entire PM.
		if (req.State == "ok" || req.State == "failed") && a.ID == r.Lead && repairWorker(a.ID) != "" && r.Parent == nil &&
			(kind == "attention" || kind == "complete" || isHandoff(kind) || kind == "stall") && s.swarmLeader(tx, r) && r.currentDirection(tx) {
			if err = s.resumeGoal(tx, after, a.ID, req.Execution, r); err != nil {
				return nil, err
			}
		}
		if req.State == "quota" && (r.State == "running" || r.State == "completed" && kind == "complete") && (a.ID == r.Lead || v == nil || v.Task == task && v.active() == a.ID) && (model == "" || p.Model == "" || p.Model == model) {
			if err = s.holdSwarmModel(tx, after, r, v, a.ID, "quota"); err != nil {
				return nil, err
			}
		}
		if err = s.emit(tx, after, r.Group, "swarm", obj{"groupId": r.Group, "id": rid}); err != nil {
			return nil, err
		}
		return obj{}, nil
	}
	gid := r.noticeGroup(kind, task)
	if !s.swarmCommand(tx, gid, seq, a.ID) {
		return obj{"allow": false, "reason": "stale"}, nil
	}
	var state, selected string
	err = tx.QueryRow("SELECT state,model FROM swarm_turns WHERE event_id=? AND execution=?", req.Event, req.Execution).Scan(&state, &selected)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == nil && state != "running" {
		return obj{"allow": false, "reason": "handled"}, nil
	}
	if err == sql.ErrNoRows {
		var seen bool
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM swarm_turns WHERE event_id=?)", req.Event).Scan(&seen); err != nil {
			return nil, err
		}
		if seen {
			return obj{"allow": false, "reason": "handled"}, nil
		}
		hold, err := swarmModelHold(tx, r, a.ID)
		if err != nil {
			return nil, err
		}
		if hold != "" {
			if err = s.holdSwarmModel(tx, after, r, v, a.ID, hold); err != nil {
				return nil, err
			}
			return obj{"allow": false, "reason": hold}, nil
		}
		selected = p.Model
		if _, err = tx.Exec(`INSERT INTO swarm_turns(run_id,agent_id,event_id,execution,model,state,updated_at) VALUES (?,?,?,?,?,'running',?)`, rid, a.ID, req.Event, req.Execution, selected, now()); err != nil {
			return nil, err
		}
	}
	// The token was minted before reading the trigger, when a main
	// conversation was still possible. Never label a role as that main.
	if _, err = tx.Exec("UPDATE tokens SET run_session=NULL WHERE principal_id=? AND kind='run' AND label=? AND execution_id=?", a.ID, gid, req.Execution); err != nil {
		return nil, err
	}
	out := obj{"allow": true, "model": selected, "workspace": "inherit"}
	if v != nil && v.Worker == a.ID && v.Task == task {
		if v.pendingTeam() && slices.Contains([]string{"assign", "check", "continue", "recover"}, kind) && swarmNotified(tx, r, v, a.ID) {
			out["handoff"] = obj{"id": r.ID, "step": v.Key, "taskId": v.Task, "revision": r.Revision}
		}
		out["workspace"] = v.Workspace
		out["context"], err = r.forkSnapshot(tx, v.Fork)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
