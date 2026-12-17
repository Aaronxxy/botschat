package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestTaskDependencies(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	p := "/groups/" + g + "/tasks"
	foreign := taskOf(u.ok("POST", "/groups/"+u.group("other")+"/tasks", obj{"title": "other", "dependsOn": []string{}}))["id"]
	for _, body := range []obj{{"title": "omitted"}, {"title": "null", "dependsOn": nil}, {"title": "bad", "dependsOn": []any{foreign}}, {"title": "bad", "dependsOn": []string{"t_unknown"}}, {"title": "bad", "dependsOn": []string{""}}} {
		if r := u.do("POST", p, body); r.status != 400 {
			t.Errorf("accepted invalid dependencies: %v status %d", body, r.status)
		}
	}
	if len(taskIDs(u.ok("GET", p, nil))) != 0 {
		t.Fatal("invalid cards persisted")
	}
	a := taskOf(u.ok("POST", p, obj{"title": "A", "dependsOn": []string{}}))
	id := a["id"].(string)
	if fmt.Sprint(a["dependsOn"]) != "[]" {
		t.Fatal(a)
	}
	if r := u.do("POST", p, obj{"title": "duplicate", "dependsOn": []string{id, id}}); r.status != 400 {
		t.Fatal("duplicate accepted")
	}
	b := taskOf(u.ok("POST", p, obj{"title": "B", "dependsOn": []string{id}}))["id"].(string)
	if u.do("PATCH", "/tasks/"+id, obj{"title": "cycle", "dependsOn": []string{b}}).status != 400 {
		t.Fatal("allowed cycle or silent partial edit")
	}
	if u.do("DELETE", "/tasks/"+id, nil).status != 409 {
		t.Fatal("dangling edge")
	}
	for _, path := range []string{p, "/tasks?status=all", "/workstream?tasks=1"} {
		got := map[string]string{}
		for _, v := range u.ok("GET", path, nil)["tasks"].([]any) {
			row := v.(obj)
			got[row["id"].(string)] = fmt.Sprint(row["dependsOn"])
		}
		if got[id] != "[]" || got[b] != "["+id+"]" {
			t.Fatalf("%s: %v", path, got)
		}
	}
	u.ok("DELETE", "/tasks/"+b, nil)
	u.ok("DELETE", "/tasks/"+id, nil)
}

func TestTaskDependencyReviewFlow(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	dev := e.agent(u, "Dev", g)
	qa := e.agent(u, "QA", g)
	p := "/groups/" + g + "/tasks"
	create := func(c *client, body obj, want ...string) string {
		t.Helper()
		row := taskOf(c.ok("POST", p, body))
		if fmt.Sprint(row["dependsOn"]) != fmt.Sprint(want) {
			t.Fatalf("want %v: %v", want, row)
		}
		return row["id"].(string)
	}
	deliver := func(c *client, id string) {
		seq := c.send(g, obj{"text": "report for " + id, "ignoreNew": true})["message"].(obj)["seq"]
		c.ok("PATCH", "/tasks/"+id, obj{"deliverySeq": seq})
	}
	a := create(dev, obj{"title": "develop", "status": "doing", "independentReview": true, "dependsOn": []string{}})
	review := obj{"title": "review", "reviewOf": a, "dependsOn": []string{}}
	if qa.do("POST", p, review).status != 400 {
		t.Fatal("review before delivery")
	}
	deliver(dev, a)
	b := create(qa, review, a)
	fix := obj{"title": "fix", "reworkOf": b, "dependsOn": []string{b}}
	if dev.do("POST", p, fix).status != 400 {
		t.Fatal("repair before review result")
	}
	deliver(qa, b)
	qa.ok("PATCH", "/tasks/"+a, obj{"review": "reject", "note": "missing totals"})
	c := create(dev, fix, a, b)
	for id, version := range map[string]int{b: 2, c: 1} {
		if u.do("PATCH", "/tasks/"+id, obj{"dependsOn": []string{}, "scopeVersion": version}).status != 400 {
			t.Fatal("removed required upstream", id)
		}
	}
	deliver(dev, c)
	create(qa, obj{"title": "review", "reviewOf": c, "dependsOn": []string{c}}, c)
	if dev.do("POST", p, obj{"title": "wrong", "reworkOf": a, "dependsOn": []string{}}).status != 400 {
		t.Fatal("not a review")
	}
}

func TestDependencyDelegation(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	boss := e.agent(u, "Boss", g)
	h := e.agent(u, "Worker", "")
	ws := u.ok("PUT", "/agents/"+boss.id+"/helpers", obj{"helperIds": []string{h.id}})["agent"].(obj)["workspaceId"].(string)
	u.send(g, obj{"text": "@Boss work"})
	rt := commanderRun(t, e, boss, g)
	if _, bad := botTool(t, e, rt, "task_add", obj{"title": "missing"}); !bad {
		t.Fatal("task_add accepted omission")
	}
	foreign := taskOf(u.ok("POST", "/groups/"+g+"/tasks", obj{"title": "not in workspace", "dependsOn": []string{}}))["id"]
	_, tools := mcpPost(t, e, rt, obj{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	found := 0
	for _, raw := range tools["result"].(obj)["tools"].([]any) {
		tool := raw.(obj)
		if tool["name"] != "task_add" && tool["name"] != "delegate" {
			continue
		}
		schema := tool["inputSchema"].(obj)
		if !strings.Contains(fmt.Sprint(schema["required"]), "dependsOn") {
			t.Fatal(tool)
		}
		for _, field := range []string{"dependsOn", "reviewOf", "reworkOf"} {
			if schema["properties"].(obj)[field] == nil {
				t.Fatal(field)
			}
		}
		found++
	}
	if found != 2 {
		t.Fatal(found)
	}
	snapshot := func() []int {
		t.Helper()
		var counts []int
		for _, table := range []string{"messages", "tasks", "task_events", "events", "wakes", "alarms", "direct_requests"} {
			var n int
			if err := e.s.db.R.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE group_id=?", ws).Scan(&n); err != nil {
				t.Fatal(err)
			}
			counts = append(counts, n)
		}
		return counts
	}
	before := snapshot()
	for _, args := range []obj{{"helper": h.id, "task": "missing"}, {"helper": h.id, "task": "wrong", "dependsOn": []any{foreign}}} {
		if _, bad := botTool(t, e, rt, "delegate", args); !bad {
			t.Error("bad delegation accepted")
		}
	}
	if got := snapshot(); !slices.Equal(got, before) {
		t.Fatal("bad delegation changed workspace", before, got)
	}
	p := "/groups/" + ws + "/tasks"
	a := taskOf(u.ok("POST", p, obj{"title": "prep", "dependsOn": []string{}}))["id"].(string)
	txt, bad := botTool(t, e, rt, "delegate", obj{"helper": h.id, "task": "work", "dependsOn": []string{a}})
	if bad || !strings.Contains(txt, a) {
		t.Fatal(txt)
	}
	commanderRun(t, e, h, ws) // Wait for asynchronous wake delivery.
	if got := snapshot(); got[0] != before[0]+1 || got[4] != before[4]+1 || got[5] != before[5]+1 {
		t.Fatal("successful delegation missing message, wake or alarm", before, got)
	}
	rows := u.ok("GET", p, nil)["tasks"].([]any)
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	for _, v := range rows {
		r := v.(obj)
		if r["id"] != a && fmt.Sprint(r["dependsOn"]) != "["+a+"]" {
			t.Fatal(r)
		}
	}

	// Simulate removal after helper lookup but before the card is saved, without removing membership.
	if _, err := e.s.db.W.Exec(`CREATE TRIGGER revoke_helper AFTER INSERT ON messages BEGIN DELETE FROM bot_helpers; END`); err != nil {
		t.Fatal(err)
	}
	before = snapshot()
	if _, bad := botTool(t, e, rt, "delegate", obj{"helper": h.id, "task": "late", "dependsOn": []string{a}}); !bad || !slices.Equal(snapshot(), before) {
		t.Error("delegated after direct assignment was revoked")
	}
}

func TestTaskDependencyLimitAndRecall(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	p := "/groups/" + g + "/tasks"
	var ids []string
	for i := 0; i < 33; i++ {
		ids = append(ids, taskOf(u.ok("POST", p, obj{"title": fmt.Sprint(i), "dependsOn": []string{}}))["id"].(string))
	}
	join := taskOf(u.ok("POST", p, obj{"title": "join", "dependsOn": ids[:32]}))["id"].(string)
	if u.do("PATCH", "/tasks/"+join, obj{"dependsOn": ids, "scopeVersion": 1}).status != 400 {
		t.Fatal("33 predecessors accepted")
	}
	updated := taskOf(u.ok("PATCH", "/tasks/"+join, obj{"dependsOn": ids[1:], "scopeVersion": 1}))
	var detail string
	if err := e.s.db.R.QueryRow(`SELECT detail FROM task_events WHERE task_id=? AND kind='dependencies'`, join).Scan(&detail); err != nil || detail != mustJSON(ids[1:]) || fmt.Sprint(updated["dependsOn"]) != fmt.Sprint(ids[1:]) {
		t.Fatal("incomplete dependency record", detail, err)
	}
	seq := u.send(g, obj{"text": "actual result for review"})["message"].(obj)["seq"]
	u.ok("PATCH", "/tasks/"+ids[32], obj{"deliverySeq": seq})
	for _, body := range []obj{{"title": "overflow", "dependsOn": ids}, {"title": "merge overflow", "dependsOn": ids[:32], "reviewOf": ids[32]}, {"title": "conflict", "dependsOn": []string{}, "reviewOf": ids[32], "reworkOf": ids[32]}} {
		if u.do("POST", p, body).status != 400 {
			t.Fatal(body)
		}
	}
	u.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%v", g, seq), nil)
	if u.do("POST", p, obj{"title": "review", "dependsOn": []string{}, "reviewOf": ids[32]}).status == 200 {
		t.Fatal("review after recall")
	}
}

func TestTaskDependencyUpdateMCP(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	a := e.agent(u, "Worker", g)
	cmd := runToken(t, e, a, g, "project")
	id := taskOf(u.ok("POST", "/groups/"+g+"/tasks", obj{"title": "A", "assigneeId": a.id, "dependsOn": []string{}}))["id"]
	for _, key := range []string{"dependsOn", "reviewOf", "reworkOf"} {
		if _, bad := botTool(t, e, cmd.token, "task_update", obj{"taskId": id, "title": "partial", key: nil}); !bad {
			t.Error("ignored forbidden field", key)
		}
	}
}
