package server

import (
	"database/sql"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"pichat/internal/i18n"
	"pichat/internal/store"
)

// Temporary helpers are leased to the Listener of an existing assignee.
// They have no principal, pairing, chat token, votes, or task authority.
// Their reports are evidence for the assignee to inspect and integrate.
type swarmPiece struct {
	Name  string `json:"name"`
	Brief string `json:"brief"`
}
type swarmHelper struct {
	ID        string `json:"id"`
	Run       string `json:"runId"`
	Task      string `json:"taskId"`
	Step      string `json:"step"`
	Version   int64  `json:"version"`
	Agent     string `json:"agentId"`
	Name      string `json:"name"`
	Brief     string `json:"brief,omitempty"`
	Workspace string `json:"workspace"`
	Fork      string `json:"fork,omitempty"`
	Model     string `json:"model,omitempty"`
	State     string `json:"state"`
	Created   int64  `json:"createdAt"`
	Updated   int64  `json:"updatedAt"`
	Started   int64  `json:"startedAt,omitempty"`
	Result    string `json:"result,omitempty"`
	Branch    string `json:"branch,omitempty"`
}

const helperCols = `id,run_id,task_id,step,version,agent_id,name,brief,workspace,fork,model,state,created_at,updated_at,started_at,result,branch`

func (h *swarmHelper) fields() []any {
	return []any{&h.ID, &h.Run, &h.Task, &h.Step, &h.Version, &h.Agent, &h.Name, &h.Brief, &h.Workspace, &h.Fork, &h.Model, &h.State, &h.Created, &h.Updated, &h.Started, &h.Result, &h.Branch}
}
func swarmHelpers(q querier, r *swarmRun, a *actor) ([]swarmHelper, error) {
	rows, err := q.Query("SELECT "+helperCols+" FROM swarm_helpers WHERE run_id=? ORDER BY created_at,name", r.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []swarmHelper{}
	for rows.Next() {
		var h swarmHelper
		if err = rows.Scan(h.fields()...); err != nil {
			return nil, err
		}
		if a.isAgent() && a.ID != h.Agent {
			h.Brief = ""
			if !r.manager(a) {
				h.Result = ""
			}
		}
		if a.isAgent() {
			h.Result = truncRunes(h.Result, 1200)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Server) helperControl(tx *sql.Tx, after *[]func(), r *swarmRun, a *actor, req swarmRequest) error {
	v := r.step(req.Step)
	if req.Revision != r.Revision || v == nil || req.TaskID == "" {
		return swarmConflict()
	}
	if !r.manager(a) && (a.ID != v.Worker || a.RunLabel != r.Group || req.TaskID != v.Task) {
		return controlDenied()
	}
	if err := recordEffect(tx, a, "swarm", r.ID); err != nil {
		return err
	}
	if req.Action == "release" {
		var h swarmHelper
		if tx.QueryRow("SELECT "+helperCols+" FROM swarm_helpers WHERE id=? AND run_id=? AND step=? AND task_id=?", req.Helper, r.ID, v.Key, req.TaskID).Scan(h.fields()...) != nil {
			return swarmConflict()
		}
		if h.State == "unknown" && !a.isHuman() {
			return controlDenied()
		}
		if h.State != "unknown" && h.State != "queued" && h.State != "running" {
			return swarmConflict()
		}
		state := "cancelled"
		if h.State == "running" {
			state = "stopping"
		}
		if _, err := tx.Exec("UPDATE swarm_helpers SET state=?,updated_at=?,expires=CASE WHEN ?='cancelled' THEN 0 ELSE expires END WHERE id=?", state, now(), state, h.ID); err != nil {
			return err
		}
		if err := r.event(tx, v, "helper_"+state, a.ID, h.Agent, h.Name, 0); err != nil {
			return err
		}
		if h.Task == v.Task && state == "cancelled" {
			if err := s.helperRollup(tx, after, r, v); err != nil {
				return err
			}
		}
		return s.swarmAdvance(tx, after, r)
	}
	if req.TaskID != v.Task || v.State != "doing" || v.Seq != 0 || v.pendingTeam() || v.liveChild(tx) || !s.swarmJobLive(tx, r, v, r.Group, v.Worker, v.Task) {
		return swarmConflict()
	}
	if req.Workspace == "" {
		req.Workspace = "empty"
	}
	if req.Workspace != "worktree" && req.Workspace != "clone" && req.Workspace != "empty" {
		return badRequest("临时执行者须使用空目录或独立 Git 工作目录")
	}
	if req.Fork != "" && req.Fork != v.Key && !slices.Contains(v.Needs, req.Fork) {
		return badRequest("仅可继承当前步骤或其有效前置的上下文")
	}
	n := len(req.Pieces)
	if n == 0 || n > 8 {
		return badRequest("每批需要 1 到 8 个独立分工")
	}
	var total int
	var job bool
	if err := tx.QueryRow(`SELECT (SELECT count(*) FROM swarm_helpers WHERE run_id=?),EXISTS(SELECT 1 FROM jobs WHERE swarm_task=? AND status='running')`, r.ID, v.Task).Scan(&total, &job); err != nil {
		return err
	}
	if job || total+n > 32 {
		return badRequest("已有作业或本轮临时执行者超过 32 个")
	}
	for _, piece := range req.Pieces {
		brief := cleanTaskNote(piece.Brief)
		name := strings.TrimSpace(piece.Name)
		if !swarmKey.MatchString(name) || strings.EqualFold(name, "all") || strings.EqualFold(name, "coordinator") || brief == "" || utf8.RuneCountInString(brief) > 1500 {
			return badRequest("请为每位临时执行者填写唯一短名和 1 到 1500 字的分工")
		}
		res, err := tx.Exec(`INSERT INTO swarm_helpers(id,run_id,task_id,agent_id,step,version,name,brief,workspace,fork,state,created_at,updated_at)
 VALUES(?,?,?,?,?,?,?,?,?,?,'queued',?,?) ON CONFLICT(run_id,name) DO NOTHING`, store.NewID("sh_"), r.ID, v.Task, v.Worker, v.Key, v.Version, name, brief, req.Workspace, req.Fork, now(), now())
		if err != nil {
			return err
		}
		if count, _ := res.RowsAffected(); count != 1 {
			return badRequest("本轮已使用此临时执行者名称")
		}
		if err = r.event(tx, v, "helper_queued", a.ID, v.Worker, name, 0); err != nil {
			return err
		}
	}
	v.resetCheck()
	*after = append(*after, func() { s.hub.send(v.Worker, encodeEvent(0, "swarm_queue", obj{})) })
	return s.swarmSave(tx, after, r)
}

func cancelHelpers(tx *sql.Tx, task string) error {
	if task == "" {
		return nil
	}
	_, err := tx.Exec(`UPDATE swarm_helpers SET state=CASE state WHEN 'queued' THEN 'cancelled' ELSE 'stopping' END,updated_at=? WHERE task_id=? AND state IN ('queued','running')`, now(), task)
	return err
}

func (s *Server) helperRollup(tx *sql.Tx, after *[]func(), r *swarmRun, v *swarmStep) error {
	if r.State != "running" || v.State != "doing" || swarmHasHelpers(tx, v.Task) {
		return nil
	}
	v.resetCheck()
	return s.swarmNotify(tx, after, r, v, "helpers", v.Worker, i18n.T(s.langOf(v.Worker), "Swarm %s 步骤 %s 的临时执行者已结束。检查各项结果、失败和代码分支，核验并整合后再交付。", r.ID, v.Key))
}

func (s *Server) helperLeaseValid(tx *sql.Tx, r *swarmRun, v *swarmStep, h *swarmHelper) bool {
	return v != nil && s.wakePolicy(h.Agent).allows(r.Lead) && s.orgBlocks(r.Lead, h.Agent) == "" && v.Version == h.Version && v.State == "doing" && v.Seq == 0 && v.Worker == h.Agent && s.swarmJobLive(tx, r, v, r.Group, h.Agent, h.Task)
}

const swarmLeaseTime = 90000

func (s *Server) claimHelper(tx *sql.Tx, after *[]func(), a *actor) (obj, error) {
	ids, err := scanStrings(tx.Query(`SELECT id FROM swarm_helpers WHERE agent_id=? AND state='queued' ORDER BY created_at,id LIMIT 100`, a.ID))
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		var h swarmHelper
		if err = tx.QueryRow("SELECT "+helperCols+" FROM swarm_helpers WHERE id=?", id).Scan(h.fields()...); err != nil {
			return nil, err
		}
		r, err := swarmLoad(tx, h.Run)
		if err != nil {
			return nil, err
		}
		v := r.step(h.Step)
		if !s.helperLeaseValid(tx, r, v, &h) {
			continue
		}
		host := swarmMachine(tx, a.ID)
		cap, err := swarmFamily(tx, r, "", true)
		if err != nil {
			return nil, err
		}
		ancestors, err := swarmAncestors(tx, r)
		if err != nil {
			return nil, err
		}
		if cap.draining[v.Key] || cap.count >= r.Limit || cap.hosts[host] >= r.PerHost || exceedsFamily(ancestors, host, cap.count, cap.hosts[host]) || s.hostPressure(r.Owner, host) {
			continue
		}
		policy := r.Policies[a.ID]
		if policy.Hold != "" {
			continue
		}
		if hold, err := swarmModelHold(tx, r, a.ID); err != nil {
			return nil, err
		} else if hold != "" {
			if err = s.holdSwarmModel(tx, after, r, v, a.ID, hold); err != nil {
				return nil, err
			}
			continue
		}
		lim := s.groupLimits(tx, r.Group)
		if !s.rl.peek(agentBudgetKey(a.ID, r.Group), lim.perAgent, time.Hour) || !s.rl.allow(budgetKey(r.Owner, r.Group), lim.wakes, time.Hour) {
			continue
		}
		s.rl.allow(agentBudgetKey(a.ID, r.Group), lim.perAgent, time.Hour)
		at, lease := now(), store.RandString(24)
		h.Started, h.Updated, h.State, h.Model = at, at, "running", policy.Model
		if _, err = tx.Exec(`UPDATE swarm_helpers SET state='running',lease=?,expires=?,started_at=?,updated_at=?,model=? WHERE id=?`, lease, at+swarmLeaseTime, at, at, h.Model, h.ID); err != nil {
			return nil, err
		}
		if err = r.event(tx, v, "helper_started", a.ID, "", h.Name, 0); err != nil {
			return nil, err
		}
		if err = s.swarmSave(tx, after, r); err != nil {
			return nil, err
		}
		snapshot, err := r.forkSnapshot(tx, h.Fork)
		if err != nil {
			return nil, err
		}
		return obj{"helper": h, "lease": lease, "groupId": r.Group, "goal": r.Goal, "title": v.Title, "sourceWorkspace": v.Workspace, "context": snapshot}, nil
	}
	return obj{"pending": len(ids) > 0}, nil
}

func (s *Server) updateHelper(tx *sql.Tx, after *[]func(), a *actor, req swarmExecRequest) (obj, error) {
	var h swarmHelper
	var expires int64
	if req.Lease == "" || tx.QueryRow("SELECT "+helperCols+",expires FROM swarm_helpers WHERE id=? AND agent_id=? AND lease=?", req.ID, a.ID, req.Lease).Scan(append(h.fields(), &expires)...) != nil {
		return nil, swarmMissing()
	}
	if h.State != "running" && h.State != "stopping" && h.State != "unknown" {
		return obj{"stop": true}, nil
	}
	r, err := swarmLoad(tx, h.Run)
	if err != nil {
		return nil, err
	}
	v := r.step(h.Step)
	valid := s.helperLeaseValid(tx, r, v, &h)
	// Don't extend an expired lease in the window before the next sweep.
	// Its exit can free capacity, but its output is no longer authoritative.
	at := now()
	live := h.State == "running" && expires > at
	if req.Op == "heartbeat" {
		if !valid || !live {
			return obj{"stop": true}, nil
		}
		_, err = tx.Exec("UPDATE swarm_helpers SET updated_at=?,expires=? WHERE id=?", at, at+swarmLeaseTime, h.ID)
		return obj{"stop": false}, err
	}
	if req.Op != "finish" {
		return nil, badRequest("未知的协作执行操作")
	}
	state := "failed"
	if req.State == "done" && strings.TrimSpace(req.Result) != "" {
		state = "done"
	}
	result := truncRunes(cleanTaskNote(req.Result), 4000)
	if !valid || !live || req.State == "cancelled" {
		state = "cancelled"
		result = ""
	}
	branch := validSwarmBranch(req.Branch)
	if state == "cancelled" {
		branch = ""
	}
	if _, err = tx.Exec("UPDATE swarm_helpers SET state=?,updated_at=?,reported_exit_at=?,expires=0,result=?,branch=? WHERE id=?", state, at, at, result, branch, h.ID); err != nil {
		return nil, err
	}
	// A reissued task cannot absorb a late result from its predecessor.
	if v != nil && h.Task == v.Task {
		if err = r.event(tx, v, "helper_"+state, h.Agent, "", h.Name, 0); err != nil {
			return nil, err
		}
		if valid && req.State == "quota" && state == "failed" {
			if err = s.holdSwarmModel(tx, after, r, v, a.ID, "quota"); err != nil {
				return nil, err
			}
		} else if valid {
			if err = s.helperRollup(tx, after, r, v); err != nil {
				return nil, err
			}
		}
	}
	if err = s.swarmAdvance(tx, after, r); err != nil {
		return nil, err
	}
	return obj{"state": state}, nil
}

// A missing heartbeat is not evidence of a process exit. Leave the slot
// reserved until the old lease reports an exit or the owner confirms it.
func (s *Server) expireHelpers(at int64) error {
	ids, err := scanStrings(s.db.R.Query(`SELECT id FROM swarm_helpers WHERE expires>0 AND expires<=? ORDER BY expires LIMIT 64`, at))
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = s.tx(func(tx *sql.Tx, after *[]func()) error {
			var rid, task, key, name string
			err := tx.QueryRow(`UPDATE swarm_helpers SET state='unknown',expires=0,updated_at=? WHERE id=? AND expires>0 AND expires<=? RETURNING run_id,task_id,step,name`, at, id, at).Scan(&rid, &task, &key, &name)
			if err == sql.ErrNoRows {
				return nil
			}
			if err != nil {
				return err
			}
			r, err := swarmLoad(tx, rid)
			if err != nil {
				return err
			}
			if v := r.step(key); v != nil && r.State == "running" {
				if err = r.event(tx, v, "helper_unknown", "", "", name, 0); err != nil {
					return err
				}
				if err = s.swarmNotify(tx, after, r, v, "attention", r.Lead, i18n.T(s.langOf(r.Lead), "Swarm %s 临时执行者 %s 失联，请确认进程已退出后由 owner 释放名额。", r.ID, name)); err != nil {
					return err
				}
			}
			return s.swarmSave(tx, after, r)
		}); err != nil {
			return err
		}
	}
	return nil
}
