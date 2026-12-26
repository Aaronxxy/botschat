package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func openBranch(t *testing.T) (*swarmLab, *swarmLab) {
	t.Helper()
	l := newSwarmLab(t, "ABF")
	c := &swarmLab{env: l.env, u: l.u, lead: l.agents["A"], agents: map[string]*client{}}
	c.agents["C"] = l.agent(l.u, "GroupC", "")
	c.ws = l.u.ok("PUT", "/agents/"+c.lead.id+"/helpers", obj{"helperIds": []string{c.agents["C"].id}})["agent"].(obj)["workspaceId"].(string)
	a := stepSpec("A")
	a.Reviewer = "GroupF"
	l.start(a, stepSpec("B", "A"))
	tok := commanderRun(t, l.env, c.lead, l.ws)
	req := obj{"action": "branch", "id": l.id, "step": "A", "revision": l.current().Revision, "taskId": l.current().step("A").Task, "goal": "Private child target", "steps": []swarmSpec{stepSpec("C")}}
	if _, bad := botTool(t, l.env, tok, "swarm", req); !bad {
		t.Fatal("unaccepted assignment branched")
	}
	l.patch("A", obj{"status": "doing"})
	req["revision"] = l.current().Revision
	for i := 0; i < 2; i++ {
		text, bad := botTool(t, l.env, tok, "swarm", req)
		var reply struct{ Run swarmRun }
		if bad || json.Unmarshal([]byte(text), &reply) != nil || reply.Run.Parent == nil || reply.Run.Parent.ID != l.id || reply.Run.Group != c.ws || reply.Run.Lead != c.lead.id {
			t.Fatal(text)
		}
		if i == 1 && c.id != reply.Run.ID {
			t.Fatal("duplicate child")
		}
		c.id = reply.Run.ID
	}
	if c.notifications("C", "assign") != 1 {
		t.Fatal("duplicate assignment")
	}
	return l, c
}
func TestSwarmTree(t *testing.T) {
	l, c := openBranch(t)
	if l.current().step("A").Child != c.id {
		t.Fatal("missing link")
	}
	l.want("A:doing B:waiting")
	c.want("C:queued")
	if view, bad := botTool(t, l.env, commanderRun(t, l.env, c.agents["C"], c.ws), "swarm", obj{"action": "status", "id": c.id}); bad || strings.Contains(view, l.id) || !strings.Contains(view, c.id) {
		t.Fatal("child worker scope", view)
	}
	if _, bad := botTool(t, l.env, commanderRun(t, l.env, c.agents["C"], c.ws), "swarm", obj{"action": "status", "id": l.id}); !bad {
		t.Fatal("grandchild read parent")
	}
	if l.agents["A"].do("PATCH", "/tasks/"+l.current().step("A").Task, obj{"deliverySeq": 100}).status != 409 {
		t.Fatal("closed before child")
	}
	l.control("pause", "")
	if c.current().State != "paused" || c.u.do("POST", "/swarms", obj{"action": "resume", "id": c.id, "revision": c.current().Revision}).status < 400 {
		t.Fatal("child bypassed hold")
	}
	l.control("resume", "")
	if c.current().State != "running" {
		t.Fatal("not resumed")
	}
	c.finish("C")
	if c.current().State != "completed" || l.notifications("A", "return") != 1 {
		t.Fatal("missing one rollup")
	}
	s := l.u.ok("GET", "/swarms/"+l.id, nil)
	if s["children"].([]any)[0].(obj)["done"] != float64(1) {
		t.Fatal("counts")
	}
	l.deliver("A")
	l.want("A:review B:waiting")
	l.agents["F"].ok("PATCH", "/tasks/"+l.current().step("A").Task, obj{"scopeVersion": l.current().step("A").Version, "review": "pass", "note": "reviewed independent evidence"})
	l.finish("B")
	l.want("A:done B:done")
	x := c.current().step("C")
	c.u.ok("PATCH", "/tasks/"+x.Task, obj{"freezeReason": "wrong dates"})
	l.want("A:stale B:stale")
}
func TestSwarmTreeCancel(t *testing.T) {
	l, c := openBranch(t)
	c.control("pause", "")
	l.control("pause", "")
	l.control("resume", "")
	if c.current().State != "paused" || c.current().HeldByParent {
		t.Fatal("manual child pause lost")
	}
	c.control("resume", "")
	l.control("cancel", "")
	if c.current().State != "cancelled" {
		t.Fatal("child not cancelled")
	}
	if v := c.current().step("C"); c.agents["C"].do("PATCH", "/tasks/"+v.Task, obj{"status": "doing"}).status < 400 {
		t.Fatal("accepted cancelled task")
	}
}
func TestSwarmTreeReassign(t *testing.T) {
	l, c := openBranch(t)
	old := l.current().step("A").Task
	l.u.ok("POST", "/swarms", obj{"id": l.id, "revision": l.current().Revision, "action": "reassign", "step": "A", "worker": l.agents["B"].id})
	if c.current().State != "cancelled" || l.current().step("A").Task == old || l.current().step("A").Child != "" {
		t.Fatal("assignment retained stale branch")
	}
	b, _ := json.Marshal(l.u.ok("GET", "/swarms/"+l.id, nil))
	if strings.Contains(string(b), "Private child target") {
		t.Fatal("child goal in parent")
	}
}
