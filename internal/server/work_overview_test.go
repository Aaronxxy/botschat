package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestWorkOverviewTracksHierarchyWithoutDispatch(t *testing.T) {
	l, c, req, tok, _ := startManagedStep(t, nil)
	source := l.current().Source
	path := fmt.Sprintf("/work-overview?groupId=%s&seqs=%d", l.src, source)
	snapshot := func(owner *client) obj { return owner.ok("GET", path, nil) }
	if got := snapshot(l.u); len(got["plans"].([]any)) != 1 || len(got["tasks"].([]any)) != 1 {
		t.Fatal(got)
	}
	text, bad := botTool(t, l.env, tok, "swarm", req)
	var response struct{ Run swarmRun }
	if bad || json.Unmarshal([]byte(text), &response) != nil || response.Run.Parent == nil {
		t.Fatal(text)
	}
	c.id = response.Run.ID
	count := func(data obj, n int) {
		t.Helper()
		if len(data["tasks"].([]any)) != n || len(data["plans"].([]any)) != n {
			t.Fatal(data)
		}
	}
	for i := 0; i < 2; i++ {
		data := snapshot(l.u)
		count(data, 2)
		if strings.Contains(mustJSON(data), `"brief":`) || strings.Contains(mustJSON(data), `"policies":`) {
			t.Fatal(data)
		}
		for _, row := range data["plans"].([]any) {
			plan := row.(obj)
			step := plan["steps"].([]any)[0].(obj)
			if plan["id"] == l.id {
				if step["state"] != "doing" || step["child"] != c.id || plan["sourceSeq"] != float64(source) {
					t.Fatal(plan)
				}
			} else if plan["id"] != c.id || plan["parent"].(obj)["id"] != l.id || step["state"] != "queued" || plan["names"].(obj)[c.agents["C"].id] != "DirectC" {
				t.Fatal(plan)
			}
		}
	}
	l.want("A:doing")
	c.want("C:queued")
	if c.notifications("C", "assign") != 1 || l.notifications("A", "assign") != 1 {
		t.Fatal("reading progress must not re-dispatch")
	}
	c.patch("C", obj{"status": "doing"})
	c.want("C:doing")
	if strings.Contains(mustJSON(snapshot(l.u)), `"state":"queued"`) {
		t.Fatal("stale receipt")
	}
	outsider := l.human("guest")
	if outsider.do("GET", path, nil).status != 403 {
		t.Fatal("source not visible")
	}
	invite := l.u.ok("POST", "/groups/"+l.src+"/invite", nil)["code"]
	outsider.ok("POST", "/auth/redeem", obj{"code": invite})
	count(snapshot(outsider), 0)
	count(l.u.ok("GET", path+"99", nil), 0)
	if l.lead.do("GET", path, nil).status < 400 {
		t.Fatal("agent listed human work")
	}
	// A raw task link and a common source chat must not expose the private branch.
	if _, err := l.s.db.W.Exec("DELETE FROM members WHERE group_id=? AND principal_id=?", c.ws, l.u.id); err != nil {
		t.Fatal(err)
	}
	visible := snapshot(l.u)
	count(visible, 1)
	if strings.Contains(mustJSON(visible), c.id) || strings.Contains(mustJSON(visible), "Private verification") {
		t.Fatal(visible)
	}
}

func TestWorkOverviewExplicitTaskSourceAndRecall(t *testing.T) {
	e := newEnv(t)
	owner := e.human("Owner")
	g := owner.group("Tasks")
	seq := owner.send(g, obj{"text": "Test a new idea"})["message"].(obj)["seq"]
	prefix := "/groups/" + g
	for i := 0; i < 2; i++ {
		owner.ok("POST", prefix+"/tasks", obj{"title": "Same title", "sourceSeq": seq, "dependsOn": []string{}})
	}
	owner.ok("POST", prefix+"/tasks", obj{"title": "Same title", "dependsOn": []string{}})
	path := fmt.Sprintf("/work-overview?groupId=%s&seqs=%.0f", g, seq)
	if xs := owner.ok("GET", path, nil)["tasks"].([]any); len(xs) != 2 {
		t.Fatal(xs)
	}
	owner.ok("DELETE", fmt.Sprintf("%s/messages/%.0f", prefix, seq), nil)
	if xs := owner.ok("GET", path, nil)["tasks"].([]any); len(xs) != 0 {
		t.Fatal(xs)
	}
	if xs := owner.ok("GET", "/work-overview", nil)["tasks"].([]any); len(xs) != 3 {
		t.Fatal(xs)
	}
}

// The last runner can be disconnected after a manager has cancelled the
// plan. Never infer its exit from the task state or from a manual release.
func TestWorkOverviewNeedsExecutionReceipt(t *testing.T) {
	l := newSwarmLab(t, "AB")
	l.start(stepSpec("A"))
	l.patch("A", obj{"status": "doing"})
	l.spawnWorkers("A", 3)
	check := func(expected string) {
		t.Helper()
		all := l.u.ok("GET", "/work-overview", nil)["plans"].([]any)
		for _, raw := range all {
			plan := raw.(obj)
			if plan["id"] == l.id {
				if got := mustJSON(plan["execution"]); got != expected {
					t.Fatalf("execution = %s, want %s", got, expected)
				}
				return
			}
		}
		t.Fatal("missing plan")
	}
	check("null")
	first := l.claim("A", true)
	check(`{"running":1}`)
	if err := l.s.expireHelpers(now() + swarmLeaseTime + 1000); err != nil {
		t.Fatal(err)
	}
	check(`{"unknown":1}`)
	v := l.current().step("A")
	l.u.ok("POST", "/swarms", obj{"action": "release", "id": l.id, "revision": l.current().Revision, "step": "A", "taskId": v.Task, "helper": first["id"]})
	second := l.claim("A", true)
	check(`{"running":1,"unknown":1}`)
	l.control("cancel", "")
	check(`{"stopping":1,"unknown":1}`)
	l.agents["A"].ok("POST", execPath, second)
	check(`{"ended":1,"unknown":1}`)
}
