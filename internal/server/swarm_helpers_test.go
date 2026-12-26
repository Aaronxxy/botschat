package server

import (
	"fmt"
	"strings"
	"testing"
)

const execPath = "/me/swarm-exec"

func (l *swarmLab) spawnWorkers(agent string, count int) {
	l.t.Helper()
	v := l.current().step(agent)
	pieces := []swarmPiece{}
	for i := 0; i < count; i++ {
		pieces = append(pieces, swarmPiece{Name: fmt.Sprintf("factor-%d", i), Brief: "Check the sample on a separate slice"})
	}
	l.u.ok("POST", "/swarms", swarmRequest{Action: "spawn", Step: agent, ID: l.id, Revision: l.current().Revision, TaskID: v.Task, Workspace: "worktree", Fork: v.Key, Pieces: pieces})
}
func (l *swarmLab) claim(key string, required bool) obj {
	l.t.Helper()
	m := l.agents[key].ok("POST", execPath, obj{"op": "claim"})
	if !required {
		if m["helper"] != nil {
			l.t.Fatal("unexpected claim")
		}
		return nil
	}
	h, ok := m["helper"].(obj)
	if !ok || h["agentId"] != l.agents[key].id || h["state"] != "running" || m["lease"] == "" || m["context"].(obj)["taskId"] != h["taskId"] {
		l.t.Fatal("invalid claim")
	}
	return obj{"op": "finish", "id": h["id"], "lease": m["lease"], "state": "done", "result": "bounded temporary result", "branch": "pichat/sw-test_123"}
}
func TestSwarmHelperLeases(t *testing.T) {
	l := newSwarmLab(t, "ABC")
	l.start(stepSpec("A"), stepSpec("B", "A"))
	a, b := l.agents["A"], l.agents["B"]
	l.patch("A", obj{"status": "doing", "progress": "self report 18/63"})
	l.spawnWorkers("A", 3)
	info := a.ok("GET", "/inbox", nil)
	if info["swarmQueue"] != true {
		t.Fatal("missing durable signal")
	}
	r1, r2 := l.claim("A", true), l.claim("A", true)
	l.claim("A", false)
	l.claim("B", false)
	if b.do("POST", execPath, r1).status != 404 {
		t.Fatal("peer accepted someone else's lease")
	}
	if a.do("PATCH", "/tasks/"+l.current().step("A").Task, obj{"deliverySeq": 500}).status != 409 {
		t.Fatal("premature closure")
	}
	if x := a.ok("POST", execPath, r1); x["state"] != "done" {
		t.Fatal("exit report")
	}
	r3 := l.claim("A", true)
	a.ok("POST", execPath, r2)
	if l.notifications("A", "helpers") != 0 {
		t.Fatal("early rollup")
	}
	a.ok("POST", execPath, r3)
	a.ok("POST", execPath, r3)
	if l.notifications("A", "helpers") != 1 {
		t.Fatal("expected one integration wake")
	}
	l.deliver("A")
	l.patch("A", obj{"status": "done"})
	l.want("A:done B:queued")
	l.finish("B")
	m := l.u.ok("GET", "/swarms/"+l.id, nil)
	if len(m["helpers"].([]any)) != 3 || len(m["members"].([]any)) != 3 {
		t.Fatal("team size changed")
	}
}
func TestSwarmHelperCancellationAndLoss(t *testing.T) {
	l := newSwarmLab(t, "AB")
	l.start(stepSpec("A"))
	tok := commanderRun(t, l.env, l.agents["A"], l.ws)
	l.patch("A", obj{"status": "doing"})
	l.spawnWorkers("A", 2)
	a := l.agents["A"]
	claim := l.claim("A", true)
	if err := l.s.expireHelpers(now() + swarmLeaseTime + 1000); err != nil {
		t.Fatal(err)
	}
	beat := obj{"op": "heartbeat", "id": claim["id"], "lease": claim["lease"]}
	if res := a.ok("POST", execPath, beat); res["stop"] != true {
		t.Fatal("lost lease resumed without approval")
	}
	v := l.current().step("A")
	req := obj{"action": "release", "id": l.id, "revision": l.current().Revision, "step": "A", "taskId": v.Task, "helper": claim["id"]}
	if _, bad := botTool(t, l.env, tok, "swarm", req); !bad {
		t.Fatal("agent released unconfirmed process")
	}
	l.u.ok("POST", "/swarms", req)
	second := l.claim("A", true)
	l.control("cancel", "")
	if res := a.ok("POST", execPath, second); res["state"] != "cancelled" {
		t.Fatal("obsolete output accepted")
	}
	if l.notifications("A", "helpers") != 0 {
		t.Fatal("old supervisor notified")
	}
}
func TestSwarmModelAndTurnBudget(t *testing.T) {
	l := newSwarmLab(t, "AB")
	a := l.agents["A"]
	a.ok("PUT", "/me/runtime", obj{"state": "idle", "models": []string{"alpha", "beta", "gamma"}})
	l.start(stepSpec("A"))
	model := func(name string) obj {
		return obj{"action": "model", "id": l.id, "revision": l.current().Revision, "worker": a.id, "model": name}
	}
	first := model("alpha")
	first["maxTurns"] = 1
	first["allowed"] = []string{"beta"}
	l.u.ok("POST", "/swarms", first)
	rt := commanderRun(t, l.env, a, l.ws)
	if _, bad := botTool(t, l.env, rt, "swarm", model("beta")); !bad {
		t.Fatal("member changed its authorization")
	}
	next := func() obj {
		var ev int64
		if err := l.s.db.R.QueryRow("SELECT max(id) FROM swarm_events WHERE run_id=? AND kind='assign' AND dispatch='sent'", l.id).Scan(&ev); err != nil {
			t.Fatal(err)
		}
		return obj{"op": "turn", "eventId": ev, "executionId": "turn-111111111"}
	}
	req := next()
	for i := 0; i < 2; i++ {
		if res := a.ok("POST", execPath, req); res["allow"] != true || res["model"] != "alpha" {
			t.Fatal(res)
		}
	}
	req["op"] = "report"
	req["state"] = "quota"
	req["model"] = "alpha"
	a.ok("POST", execPath, req)
	if l.current().Policies[a.id].Hold != "quota" {
		t.Fatal("quota not held")
	}
	if l.u.do("POST", "/swarms", model("nonexistent")).status < 400 {
		t.Fatal("unknown model")
	}
	lead := commanderRun(t, l.env, l.lead, l.ws)
	if _, bad := botTool(t, l.env, lead, "swarm", model("gamma")); !bad {
		t.Fatal("unapproved switch")
	}
	if text, bad := botTool(t, l.env, lead, "swarm", model("beta")); bad || !strings.Contains(text, "beta") {
		t.Fatal(text)
	}
	if l.current().Policies[a.id].Hold != "turns" {
		t.Fatal("overran budget")
	}
	req = model("beta")
	req["maxTurns"] = 2
	l.u.ok("POST", "/swarms", req)
	if res := a.ok("POST", execPath, next()); res["model"] != "beta" || res["allow"] != true {
		t.Fatal(res)
	}
	used, err := swarmUsage(l.s.db.R, l.id, a.id)
	if err != nil || used != 2 {
		t.Fatal(used, err)
	}
}
func TestSwarmCapacityTree(t *testing.T) {
	l, c := openBranch(t)
	l.u.ok("POST", "/swarms", obj{"action": "limits", "maxParallel": 1, "perHost": 1, "id": l.id, "revision": l.current().Revision})
	c.patch("C", obj{"status": "doing"})
	c.spawnWorkers("C", 2)
	first := c.claim("C", true)
	c.claim("C", false)
	c.agents["C"].ok("POST", execPath, first)
	c.claim("C", true)
}
func TestSwarmForkSnapshotAndGit(t *testing.T) {
	l := newSwarmLab(t, "AB")
	a, b := stepSpec("A"), stepSpec("B", "A")
	b.Fork = "A"
	b.Workspace = "worktree"
	a.Fork = "B"
	if l.u.do("POST", "/swarms", swarmRequest{Action: "start", Lead: l.lead.id, Goal: "Plan", Steps: []swarmSpec{a, b}}).status < 400 {
		t.Fatal("forward reference fork")
	}
	l.start(stepSpec("A"), b)
	l.finish("A")
	var ev int64
	if err := l.s.db.R.QueryRow("SELECT id FROM swarm_events WHERE run_id=? AND step='B' AND kind='assign'", l.id).Scan(&ev); err != nil {
		t.Fatal(err)
	}
	req := obj{"op": "turn", "eventId": ev, "executionId": "fork-exec-12345"}
	got := l.agents["B"].ok("POST", execPath, req)
	if got["workspace"] != "worktree" || got["context"].(obj)["delivery"] != "Completed new evidence for A" {
		t.Fatal(got)
	}
	if l.agents["A"].do("POST", execPath, req).status < 400 {
		t.Fatal("other user's context")
	}
}
