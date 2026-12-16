package server

import "testing"

// v1.1.0: every task change lands on the timeline, in the assignee's lane, and survives deletion;
// the org chart lists agents boss first.
func TestTimeline(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	boss := e.agent(alice, "Boss", gid)
	w := e.agent(alice, "Worker", gid)
	org := alice.ok("POST", "/orgs", map[string]any{"name": "研发"})["org"].(map[string]any)
	alice.ok("PUT", "/agents/"+boss.id+"/org", map[string]any{"orgId": org["id"]})
	alice.ok("PUT", "/agents/"+w.id+"/org", map[string]any{"bossId": boss.id})

	task := boss.ok("POST", "/groups/"+gid+"/tasks", map[string]any{"dependsOn": []string{}, "title": "写接口", "assigneeId": w.id, "status": "doing"})["task"].(map[string]any)
	tid := task["id"].(string)
	boss.ok("PATCH", "/tasks/"+tid, map[string]any{"review": "reject", "note": "缺测试"})
	boss.ok("PATCH", "/tasks/"+tid, map[string]any{"review": "pass"})
	gone := alice.ok("POST", "/groups/"+gid+"/tasks", map[string]any{"dependsOn": []string{}, "title": "临时"})["task"].(map[string]any)
	alice.ok("DELETE", "/tasks/"+gone["id"].(string), nil)

	tl := alice.ok("GET", "/timeline?groupId="+gid, nil)
	if tl["days"].(float64) != 7 || len(tl["dayStarts"].([]any)) != 7 {
		t.Fatalf("default days: %v", tl["days"])
	}
	var kinds []string
	for _, x := range tl["events"].([]any) {
		ev := x.(map[string]any)
		kinds = append(kinds, ev["kind"].(string))
		if ev["taskId"] == tid && ev["laneId"] != w.id {
			t.Fatalf("task event not in the assignee's lane: %v", ev)
		}
		if ev["kind"] == "rejected" && ev["detail"] == nil {
			t.Fatalf("rejection without its text: %v", ev)
		}
	}
	want := []string{"created", "rejected", "passed", "created", "deleted"}
	if len(kinds) != len(want) {
		t.Fatalf("kinds %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("kinds %v, want %v", kinds, want)
		}
	}
	// v1.1.1 calendar: the done task and the deleted one, each with its span and assignee.
	spans := map[string]map[string]any{}
	for _, x := range tl["tasks"].([]any) {
		sp := x.(map[string]any)
		spans[sp["status"].(string)] = sp
	}
	if d := spans["done"]; d == nil || d["id"] != tid || d["assigneeId"] != w.id || d["end"] == nil || d["rejects"].(float64) != 1 {
		t.Fatalf("done span: %v", spans)
	}
	if spans["deleted"] == nil || spans["deleted"]["title"] != "临时" {
		t.Fatalf("deleted span: %v", spans)
	}
	if _, ok := tl["runs"]; ok {
		t.Fatal("run counts are gone from the task timeline")
	}
	if r := alice.do("GET", "/timeline?days=5", nil); r.status != 400 {
		t.Fatalf("days=5: %d", r.status)
	}
	if len(alice.ok("GET", "/timeline?days=14", nil)["dayStarts"].([]any)) != 14 {
		t.Fatal("14 days")
	}
	if len(alice.ok("GET", "/timeline?days=30", nil)["dayStarts"].([]any)) != 30 {
		t.Fatal("30 days")
	}
	// A non-member cannot read the group's timeline.
	bob := e.human("bob")
	if r := bob.do("GET", "/timeline?groupId="+gid, nil); r.status != 404 {
		t.Fatalf("outsider: %d", r.status)
	}
	chart := alice.ok("GET", "/orgs/chart", nil)["chart"].([]any)
	if len(chart) != 2 || chart[0].(map[string]any)["id"] != boss.id || chart[1].(map[string]any)["depth"].(float64) != 1 {
		t.Fatalf("chart %v", chart)
	}
	// Agents may read the timeline of their own group too.
	w.ok("GET", "/timeline?groupId="+gid+"&days=3", nil)
}
