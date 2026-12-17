package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestBackfillTaskDependencies(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	create := func(group, title string, inputs ...string) string {
		t.Helper()
		return taskOf(u.ok("POST", "/groups/"+group+"/tasks", obj{"title": title, "dependsOn": append([]string{}, inputs...)}))["id"].(string)
	}
	a := create(g, "old")
	b := create(g, "input")
	c := create(g, "follow-up", a)
	d := create(g, "last", c)
	other := create(u.group("other"), "foreign")
	if _, err := e.s.db.W.Exec(`UPDATE tasks SET depends_on=NULL WHERE id=?`, a); err != nil {
		t.Fatal(err)
	}
	path := "/tasks/" + a
	edit := func(version int, ids ...string) obj {
		t.Helper()
		return taskOf(u.ok("PATCH", path, obj{"dependsOn": append([]string{}, ids...), "scopeVersion": version}))
	}
	got := edit(1, b)
	if got["id"] != a || fmt.Sprint(got["dependsOn"]) != "["+b+"]" || got["scopeVersion"] != float64(2) {
		t.Fatal(got)
	}
	if edit(2, b)["scopeVersion"] != float64(2) {
		t.Fatal("idempotent edit changed the version")
	}
	for _, body := range []obj{
		{"dependsOn": []string{}}, {"dependsOn": nil, "scopeVersion": 2}, {"dependsOn": "bad", "scopeVersion": 2},
		{"dependsOn": []string{}, "scopeVersion": 2, "title": "partial"}, {"dependsOn": []string{}, "scopeVersion": 2, "status": "done"},
		{"dependsOn": []string{}, "scopeVersion": 2, "reviewOf": nil}, {"reworkOf": b}, {"DependsOn": []string{}, "scopeVersion": 2},
		{"dependsOn": []string{a}, "scopeVersion": 2}, {"dependsOn": []string{d}, "scopeVersion": 2},
		{"dependsOn": []string{other}, "scopeVersion": 2}, {"dependsOn": []string{b, b}, "scopeVersion": 2},
		{"dependsOn": []string{"missing"}, "scopeVersion": 2}, {"dependsOn": make([]string, 33), "scopeVersion": 2},
	} {
		if r := u.do("PATCH", path, body); r.status != 400 {
			t.Errorf("%v: status %d", body, r.status)
		}
	}
	if r := u.do("PATCH", path, obj{"dependsOn": []string{}, "scopeVersion": 1}); r.status != 409 || r.errCode() != "task_changed" {
		t.Fatal("stale edit", r)
	}
	if u.do("DELETE", "/tasks/"+b, nil).status != 409 {
		t.Fatal("lost reference protection")
	}
	var n int
	if err := e.s.db.R.QueryRow(`SELECT count(*) FROM task_events WHERE task_id=? AND kind='dependencies'`, a).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if root := edit(2); fmt.Sprint(root["dependsOn"]) != "[]" || root["title"] != "old" || root["status"] != "todo" {
		t.Fatal(root)
	}
	u.ok("DELETE", "/tasks/"+b, nil)
	frozen := taskOf(u.ok("PATCH", path, obj{"freezeReason": "hold"}))
	if u.do("PATCH", path, obj{"scopeVersion": frozen["scopeVersion"], "dependsOn": []string{}}).status != 409 {
		t.Fatal("freeze bypass")
	}
}

func TestBackfillTaskMCP(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	a := e.agent(u, "Worker", g)
	cmd := runToken(t, e, a, g, "project")
	p := "/groups/" + g + "/tasks"
	id := taskOf(u.ok("POST", p, obj{"title": "target", "assigneeId": a.id, "dependsOn": []string{}}))["id"].(string)
	b := taskOf(u.ok("POST", p, obj{"title": "source", "dependsOn": []string{}}))["id"].(string)
	_, tools := mcpPost(t, e, cmd.token, obj{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	for _, raw := range tools["result"].(obj)["tools"].([]any) {
		tool := raw.(obj)
		if tool["name"] == "task_update" && tool["inputSchema"].(obj)["properties"].(obj)["dependsOn"] == nil {
			t.Fatal("task_update lacks dependsOn")
		}
	}
	for _, args := range []obj{{"taskId": id, "dependsOn": nil, "scopeVersion": 1}, {"taskId": id, "dependsOn": []string{b}, "scopeVersion": 1, "progress": "partial"}, {"taskId": id, "dependsOn": []string{b}, "scopeVersion": 1, "reviewOf": b}} {
		if _, bad := botTool(t, e, cmd.token, "task_update", args); !bad {
			t.Fatal("invalid edit accepted", args)
		}
	}
	args := obj{"taskId": id, "dependsOn": []string{b}, "scopeVersion": 1}
	if e.agent(u, "Other", g).do("PATCH", "/tasks/"+id, obj{"dependsOn": []string{b}, "scopeVersion": 1}).status != 403 {
		t.Fatal("non-editor updated dependencies")
	}
	restricted := runToken(t, e, a, g, "restricted")
	if restricted.do("PATCH", "/tasks/"+id, obj{"scopeVersion": 1, "dependsOn": []string{b}}).status != 403 {
		t.Fatal("restricted run edited links")
	}
	other := runToken(t, e, a, u.group("other"), "project")
	if _, bad := botTool(t, e, other.token, "task_update", args); !bad {
		t.Fatal("cross-group run edited links")
	}
	cmd.ok("POST", "/alarms", obj{"taskId": id, "inMinutes": 20, "note": "verify"})
	before := taskOf(cmd.ok("PATCH", "/tasks/"+id, obj{"status": "blocked", "blockedBy": "awaiting input"}))
	if text, bad := botTool(t, e, cmd.token, "task_update", args); bad || !strings.Contains(text, "dependsOn=["+b+"]") || !strings.Contains(text, "scopeVersion=2") {
		t.Fatal(text)
	}
	after := taskOf(cmd.ok("PATCH", "/tasks/"+id, obj{"dependsOn": []string{b}, "scopeVersion": 2}))
	if before["blockedBy"] != "awaiting input" || before["nextCheckAt"].(float64) <= 0 {
		t.Fatal(before)
	}
	for _, key := range []string{"blockedBy", "blockCount", "status", "nextCheckAt"} {
		if before[key] != after[key] {
			t.Fatal(key, after)
		}
	}
	if text, bad := botTool(t, e, cmd.token, "task_list", obj{}); bad || !strings.Contains(text, "dependsOn=["+b+"]") {
		t.Fatal(text)
	}
}

func TestBackfillDoesNotRecalculateLegacyReviewPolicy(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	group := "/groups/" + u.group("team") + "/tasks"
	id := taskOf(u.ok("POST", group, obj{"title": "legacy", "dependsOn": []string{}}))["id"].(string)
	if _, err := e.s.db.W.Exec(`UPDATE tasks SET depends_on=NULL,risk='high',goal='historic',independent_review=0 WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	var version int64
	if err := e.s.db.R.QueryRow(`SELECT scope_version FROM tasks WHERE id=?`, id).Scan(&version); err != nil {
		t.Fatal(err)
	}
	root := taskOf(u.ok("PATCH", "/tasks/"+id, obj{"scopeVersion": version, "dependsOn": []string{}}))
	if root["independentReview"] != false || root["scopeVersion"] != float64(version+1) {
		t.Fatal(root)
	}
}

func TestBackfillLegacyRootAndConcurrentCycle(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	group := "/groups/" + u.group("team") + "/tasks"
	create := func(name string) string {
		return taskOf(u.ok("POST", group, obj{"title": name, "dependsOn": []string{}}))["id"].(string)
	}
	a, b := create("A"), create("B")
	if _, err := e.s.db.W.Exec(`UPDATE tasks SET depends_on=NULL WHERE id=?`, a); err != nil {
		t.Fatal(err)
	}
	root := taskOf(u.ok("PATCH", "/tasks/"+a, obj{"scopeVersion": 1, "dependsOn": []string{}}))
	if fmt.Sprint(root["dependsOn"]) != "[]" || root["scopeVersion"] != float64(2) {
		t.Fatal(root)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	var first, second int
	link := func(id, other string, version int) int {
		<-start
		return u.do("PATCH", "/tasks/"+id, obj{"scopeVersion": version, "dependsOn": []string{other}}).status
	}
	wg.Go(func() { first = link(a, b, 2) })
	wg.Go(func() { second = link(b, a, 1) })
	close(start)
	wg.Wait()
	if min(first, second) != 200 || max(first, second) != 400 {
		t.Fatal(first, second)
	}
}
