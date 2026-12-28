package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func startManagedStep(t *testing.T, team *bool) (*swarmLab, *swarmLab, obj, string, string) {
	t.Helper()
	l := newSwarmLab(t, "AB")
	c := &swarmLab{env: l.env, u: l.u, lead: l.agents["A"], agents: map[string]*client{}}
	c.agents["C"] = l.agent(l.u, "DirectC", "")
	c.ws = l.u.ok("PUT", "/agents/"+c.lead.id+"/helpers", obj{"helperIds": []string{c.agents["C"].id}})["agent"].(obj)["workspaceId"].(string)
	seq := l.u.send(l.src, obj{"text": "@Coordinator compare two sources and verify the results"})["message"].(obj)["seq"]
	top := commanderRun(t, l.env, l.lead, l.src)
	step := stepSpec("A")
	step.Team = team
	text, bad := botTool(t, l.env, top, "swarm", obj{"action": "start", "goal": "Verify both sources", "sourceSeq": seq, "steps": []swarmSpec{step}})
	var got struct{ Run swarmRun }
	if bad || json.Unmarshal([]byte(text), &got) != nil || got.Run.ID == "" {
		t.Fatal(text)
	}
	l.id = got.Run.ID
	token := commanderRun(t, l.env, c.lead, l.ws)
	child := stepSpec("C")
	child.Worker = c.agents["C"].id
	req := obj{"action": "branch", "accept": true, "id": l.id, "revision": got.Run.Revision, "taskId": got.Run.Steps[0].Task, "step": "A", "goal": "Private verification", "steps": []swarmSpec{child}}
	return l, c, req, token, top
}

func TestSwarmTeamAtomicAcceptance(t *testing.T) {
	l, c, req, tok, top := startManagedStep(t, nil)
	if !l.current().step("A").pendingTeam() || lastMessage(t, l.u, l.ws)["meta"].(obj)["team"] != true {
		t.Fatal("missing supervisor requirement")
	}
	// Do not accept for a subordinate, even on a request made by the owner.
	if l.u.do("POST", "/swarms", req).status < 400 {
		t.Fatal("owner impersonated the supervisor")
	}
	if _, bad := botTool(t, l.env, top, "swarm", req); !bad {
		t.Fatal("parent accepted for supervisor")
	}
	good := req["steps"]
	req["steps"] = []swarmSpec{stepSpec("B")}
	if _, bad := botTool(t, l.env, tok, "swarm", req); !bad {
		t.Fatal("accepted an out-of-team worker")
	}
	req["steps"] = good
	rev := req["revision"]
	req["revision"] = int64(0)
	if _, bad := botTool(t, l.env, tok, "swarm", req); !bad {
		t.Fatal("accepted an old revision")
	}
	req["revision"] = rev
	l.want("A:queued")
	var state string
	if err := l.s.db.R.QueryRow("SELECT status FROM tasks WHERE id=?", req["taskId"]).Scan(&state); err != nil || state != "todo" {
		t.Fatalf("partial acceptance %q %v", state, err)
	}
	if len(l.u.ok("GET", "/swarms", nil)["runs"].([]any)) != 1 {
		t.Fatal("stray child")
	}
	for i := 0; i < 2; i++ {
		text, bad := botTool(t, l.env, tok, "swarm", req)
		var response struct{ Run swarmRun }
		if bad || json.Unmarshal([]byte(text), &response) != nil || response.Run.Parent == nil || response.Run.Parent.ID != l.id || i > 0 && c.id != response.Run.ID {
			t.Fatal(text)
		}
		c.id = response.Run.ID
	}
	l.want("A:doing")
	c.want("C:queued")
	if c.notifications("C", "assign") != 1 {
		t.Fatal("duplicate child work")
	}
	var n int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM swarm_events WHERE run_id=? AND kind='accepted'", l.id).Scan(&n); err != nil || n != 1 {
		t.Fatal("acceptance count", n, err)
	}
	data := l.u.ok("GET", "/swarms/"+l.id, nil)["children"].([]any)[0].(obj)
	if data["queued"] != float64(1) || data["doing"] != float64(0) || mustJSON(data["workers"]) != "[\"DirectC\"]" {
		t.Fatal(data)
	}
	if text, bad := botTool(t, l.env, top, "swarm", obj{"action": "status", "id": l.id}); bad || strings.Contains(text, "DirectC") || strings.Contains(text, c.id) || strings.Contains(text, "Private verification") {
		t.Fatal("private child details leaked", text)
	}
	c.finish("C")
	if l.notifications("A", "return") != 1 {
		t.Fatal("missing return")
	}
	l.deliver("A")
	l.patch("A", obj{"status": "done"})
	l.want("A:done")
}

func TestSwarmTeamDeliveryRequiresHandoff(t *testing.T) {
	l, _, req, _, _ := startManagedStep(t, new(true))
	l.patch("A", obj{"status": "doing"})
	seq := l.agents["A"].send(l.ws, obj{"text": "I delegated all work", "ignoreNew": true})["message"].(obj)["seq"]
	if res := l.agents["A"].do("PATCH", "/tasks/"+req["taskId"].(string), obj{"deliverySeq": seq}); res.status != 409 {
		t.Fatal(res.status)
	}
	if l.u.do("POST", "/swarms", obj{"action": "reassign", "step": "A", "id": l.id, "revision": l.current().Revision, "worker": l.agents["B"].id}).status < 400 {
		t.Fatal("no eligible reports for replacement")
	}
	if !l.current().step("A").pendingTeam() {
		t.Fatal("lost handoff requirement")
	}
}

func TestSwarmTeamSoloOptOut(t *testing.T) {
	l, _, _, _, _ := startManagedStep(t, new(false))
	if l.current().step("A").needsTeam() {
		t.Fatal("ignored solo instruction")
	}
	l.finish("A")
	l.want("A:done")
}
