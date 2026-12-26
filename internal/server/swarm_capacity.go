package server

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"pichat/internal/i18n"
)

// The hierarchy shares the root's ceilings. A supervisor waiting for a
// sub-plan yields their slot. A row for a single held helper represents
// the unknown state of an external process until acknowledged by its owner.
type swarmCapacity struct {
	count    int
	hosts    map[string]int
	draining map[string]bool
}

func newSwarmCapacity() *swarmCapacity {
	return &swarmCapacity{hosts: map[string]int{}, draining: map[string]bool{}}
}
func (b *swarmCapacity) take(host string) { b.count++; b.hosts[host]++ }

// Cancellation revokes authority immediately, but a branch can still be
// draining local processes after a reassignment has removed its forward
// link. Follow persisted parent edges, never the new worker's identity.
func (b *swarmCapacity) countExits(q querier, id string, direct bool) error {
	rows, err := q.Query(`WITH RECURSIVE retired(id,step) AS (
 SELECT id,json_extract(plan,'$.parent.step') FROM swarm_runs
 WHERE json_extract(plan,'$.parent.id')=? AND state IN ('completed','cancelled')
 UNION
 SELECT c.id,p.step FROM retired p JOIN swarm_runs c ON json_extract(c.plan,'$.parent.id')=p.id
 ), held(step,agent) AS (
 SELECT r.step,h.agent_id FROM retired r JOIN swarm_helpers h ON h.run_id=r.id AND h.state IN ('running','stopping','unknown')
 UNION ALL
 SELECT r.step,j.agent_id FROM retired r JOIN swarm_links l ON l.run_id=r.id
 JOIN jobs j ON j.swarm_task=l.task_id WHERE j.status='running' AND j.queued=0
 )
 SELECT h.step,coalesce(nullif(p.runtime_host,''),'@'||p.id) FROM held h JOIN principals p ON p.id=h.agent`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key, host string
		if err = rows.Scan(&key, &host); err != nil {
			return err
		}
		b.take(host)
		if direct {
			b.draining[key] = true
		}
	}
	return rows.Err()
}

// Load only the active *other* plans in the same tree. The current plan
// can be ahead of its saved row within the scheduler's transaction.
func swarmFamily(q querier, r *swarmRun, omit string, claim bool) (*swarmCapacity, error) {
	result := newSwarmCapacity()
	if r.depth() > maxSwarmDepth {
		return nil, swarmConflict()
	}
	var visit func(*swarmRun) error
	visit = func(p *swarmRun) error {
		if err := result.countExits(q, p.ID, p.ID == r.ID); err != nil {
			return err
		}
		for _, x := range p.Steps {
			if x.liveChild(q) {
				child, err := swarmLoad(q, x.Child)
				if err != nil || child.depth() != p.depth()+1 {
					return swarmConflict()
				}
				if child.ID != omit {
					if err = visit(child); err != nil {
						return err
					}
				}
				continue
			}
			if w := x.active(); w != "" && p.ID != omit {
				// A helper pool replaces the step's own executor while it awaits replies.
				if claim && x.State == "doing" && swarmHasHelpers(q, x.Task) {
					continue
				}
				result.take(swarmMachine(q, w))
			}
		}
		rows, err := q.Query(`SELECT coalesce(nullif(p.runtime_host,''),'@'||p.id) FROM swarm_helpers h JOIN principals p ON p.id=h.agent_id WHERE h.run_id=? AND h.state IN ('running','stopping','unknown')`, p.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var host string
			if err = rows.Scan(&host); err != nil {
				return err
			}
			result.take(host)
		}
		return rows.Err()
	}
	return result, visit(r)
}

type swarmCeiling struct {
	Max, PerHost int
	Others       *swarmCapacity
}

func swarmAncestors(q querier, r *swarmRun) ([]swarmCeiling, error) {
	var limits []swarmCeiling
	for r.Parent != nil {
		parent, _, err := r.parentStep(q)
		if err != nil {
			return nil, err
		}
		others, err := swarmFamily(q, parent, r.ID, false)
		if err != nil {
			return nil, err
		}
		limits = append(limits, swarmCeiling{parent.Limit, parent.PerHost, others})
		r = parent
	}
	return limits, nil
}
func exceedsFamily(limits []swarmCeiling, host string, count, onHost int) bool {
	for _, p := range limits {
		count += p.Others.count
		onHost += p.Others.hosts[host]
		if count >= p.Max || onHost >= p.PerHost {
			return true
		}
	}
	return false
}

// Only reuse a recent sample already requested by the owner. Never enable
// telemetry or wake a host to estimate load. Unknown hosts use static limits.
func (s *Server) hostPressure(owner, host string) bool {
	v, ok := s.hostChecks.Load(monitorHost{owner, host})
	if !ok {
		return false
	}
	check := v.(*hostCheck)
	select {
	case <-check.done:
	default:
		return false
	}
	data := check.result
	if data.status != "ok" || now()-data.at > 90*time.Second.Milliseconds() {
		return false
	}
	m := data.sample
	return m.MemTotal > 0 && float64(m.MemAvailable)/float64(m.MemTotal) < .06 || m.CPUPct != nil && *m.CPUPct >= 95 || m.PidsMax != nil && *m.PidsMax > 0 && m.PidsCurrent != nil && float64(*m.PidsCurrent)/float64(*m.PidsMax) > .96
}

func swarmHasHelpers(q querier, task string) bool {
	if task == "" {
		return false
	}
	var active bool
	return q.QueryRow(`SELECT EXISTS(SELECT 1 FROM swarm_helpers WHERE task_id=? AND state IN ('queued','running','stopping','unknown'))`, task).Scan(&active) != nil || active
}

type swarmModel struct {
	Model    string   `json:"model,omitempty"`
	Allowed  []string `json:"allowed,omitempty"`
	Max      int      `json:"maxTurns,omitempty"`
	Hold     string   `json:"hold,omitempty"`
	Awaiting bool     `json:"awaiting,omitempty"`
}

func swarmUsage(q querier, run, id string) (int, error) {
	var n int
	err := q.QueryRow(`SELECT (SELECT count(*) FROM swarm_turns WHERE run_id=?1 AND agent_id=?2)+(SELECT count(*) FROM swarm_helpers WHERE run_id=?1 AND agent_id=?2 AND started_at>0)`, run, id).Scan(&n)
	return n, err
}
func swarmChoices(q querier, id string) ([]string, string, error) {
	var raw, current string
	if err := q.QueryRow(`SELECT coalesce(runtime_models,'[]'),coalesce(run_model,'') FROM principals WHERE id=?`, id).Scan(&raw, &current); err != nil {
		return nil, "", err
	}
	var names []string
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &names); err != nil {
			return nil, "", err
		}
	}
	return cleanModels(names), current, nil
}
func (s *Server) swarmModels(q querier, r *swarmRun, a *actor, names map[string]bool) (map[string]obj, error) {
	out := map[string]obj{}
	for id := range names {
		if !r.manager(a) && a.ID != id {
			continue
		}
		if id != r.Lead && !s.swarmWorker(q, r, id) {
			continue
		}
		choices, current, err := swarmChoices(q, id)
		if err != nil {
			return nil, err
		}
		n, err := swarmUsage(q, r.ID, id)
		if err != nil {
			return nil, err
		}
		policy := r.Policies[id]
		if !a.isHuman() {
			choices = slices.DeleteFunc(choices, func(m string) bool { return !slices.Contains(policy.Allowed, m) })
		}
		entry := obj{"choices": choices, "default": current, "used": n, "policy": policy}
		out[id] = entry
		var model, state string
		var at int64
		err = q.QueryRow("SELECT model,state,updated_at FROM swarm_turns WHERE run_id=? AND agent_id=? ORDER BY updated_at DESC,event_id DESC LIMIT 1", r.ID, id).Scan(&model, &state, &at)
		if err == nil {
			entry["last"] = obj{"model": model, "state": state, "at": at}
		} else if err != sql.ErrNoRows {
			return nil, err
		}
		branches := map[string]string{}
		rows, err := q.Query(`SELECT e.task_id,t.workspace FROM swarm_turns t JOIN swarm_events e ON e.id=t.event_id WHERE t.run_id=? AND t.agent_id=? AND t.workspace<>'' ORDER BY t.updated_at`, r.ID, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var tid, branch string
			if err = rows.Scan(&tid, &branch); err != nil {
				rows.Close()
				return nil, err
			}
			branches[tid] = branch
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return nil, err
		}
		if len(branches) > 0 {
			entry["branches"] = branches
		}
	}
	return out, nil
}
func (s *Server) configureSwarmModel(tx *sql.Tx, after *[]func(), r *swarmRun, a *actor, req swarmRequest) error {
	id := req.Worker
	finalSummary := r.State == "completed" && id == r.Lead && r.Policies[id].Awaiting && a.isHuman()
	if r.Revision != req.Revision || !r.manager(a) || !r.participant(id) || (r.State != "running" && !finalSummary) || !s.swarmEnabled() || !s.swarmLeader(tx, r) || !r.currentDirection(tx) || id != r.Lead && !s.swarmWorker(tx, r, id) {
		return controlDenied()
	}
	names, _, err := swarmChoices(tx, id)
	if err != nil {
		return err
	}
	p := r.Policies[id]
	model := strings.TrimSpace(req.Model)
	if model != "" && !slices.Contains(names, model) {
		return badRequest("请选择成员当前报告的模型")
	}
	if a.isHuman() {
		if req.MaxTurns != nil {
			if *req.MaxTurns < 0 || *req.MaxTurns > 500 {
				return badRequest("每位成员的协作调用上限须为 0 到 500")
			}
			p.Max = *req.MaxTurns
		}
		if req.Allowed != nil {
			if len(req.Allowed) > 16 {
				return badRequest("最多预授权 16 个模型")
			}
			for _, m := range req.Allowed {
				if !slices.Contains(names, m) {
					return badRequest("请选择成员当前报告的模型")
				}
			}
			p.Allowed = req.Allowed
		}
	} else if req.Allowed != nil || req.MaxTurns != nil || model == "" || !slices.Contains(p.Allowed, model) {
		return controlDenied()
	}
	used, err := swarmUsage(tx, r.ID, id)
	if err != nil {
		return err
	}
	recover := p.Hold != ""
	p.Model = model
	p.Hold = ""
	if p.Max > 0 && used >= p.Max {
		p.Hold = "turns"
		recover = false
	}
	if r.Policies == nil {
		r.Policies = map[string]swarmModel{}
	}
	waiting := p.Awaiting
	if recover {
		p.Awaiting = false
	}
	r.Policies[id] = p
	if err = recordEffect(tx, a, "swarm", r.ID); err != nil {
		return err
	}
	if err = r.event(tx, nil, "model", a.ID, id, model, 0); err != nil {
		return err
	}
	if recover {
		if waiting && id == r.Lead {
			kind := "recover"
			text := i18n.T(s.langOf(id), "Swarm %s 的模型调用已恢复。请核实待处理提醒、依赖和作业状态，决定下一步。", r.ID)
			if finalSummary {
				kind = "complete"
				text = i18n.T(s.langOf(id), "Swarm %s 已结束。核对有效交付和未执行项，再向原请求人汇总。", r.ID)
			}
			if err = r.closeSignals(tx, kind); err != nil {
				return err
			}
			if err = s.swarmNotify(tx, after, r, nil, kind, id, text); err != nil {
				return err
			}
		}
		for _, v := range r.Steps {
			if v.active() != id || v.liveChild(tx) {
				continue
			}
			if v.Reason == "quota" {
				v.Reason = ""
			}
			if swarmHasHelpers(tx, v.Task) {
				*after = append(*after, func() { s.hub.send(id, encodeEvent(0, "swarm_queue", obj{})) })
				continue
			}
			var live bool
			if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM jobs WHERE swarm_task=? AND status='running')`, v.Task).Scan(&live); err != nil {
				return err
			}
			if live {
				continue
			}
			v.Reason = ""
			if err = s.swarmReissue(tx, after, r, v); err != nil {
				return err
			}
		}
	}
	return s.swarmAdvance(tx, after, r)
}

func (s *Server) holdSwarmModel(tx *sql.Tx, after *[]func(), r *swarmRun, v *swarmStep, who, reason string) error {
	p := r.Policies[who]
	if p.Hold != "" && (who != r.Lead || p.Awaiting) {
		return nil
	}
	p.Awaiting = who == r.Lead
	p.Hold = reason
	if r.Policies == nil {
		r.Policies = map[string]swarmModel{}
	}
	r.Policies[who] = p
	if err := r.event(tx, v, "quota", who, "", reason, 0); err != nil {
		return err
	}
	if v != nil && v.active() == who {
		v.Reason = "quota"
		v.Due = 0
		if err := s.swarmNotify(tx, after, r, v, "attention", r.Lead, i18n.T(s.langOf(r.Lead), "Swarm %s 步骤 %s 已暂停模型调用。核实额度后由 owner 选模型，或使用已授权备选。", r.ID, v.Key)); err != nil {
			return err
		}
	}
	return s.swarmSave(tx, after, r)
}
