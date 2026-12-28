package server

import (
	"fmt"
	"strings"
	"testing"
)

const goalsPath = "/workstream/goals"

func goalTask(c *client, gid string, fields obj) string {
	if fields["dependsOn"] == nil {
		fields["dependsOn"] = []string{}
	}
	return taskOf(c.ok("POST", "/groups/"+gid+"/tasks", fields))["id"].(string)
}
func goalsOf(c *client) []any { return c.ok("GET", goalsPath, nil)["goals"].([]any) }

func TestGoalLinesAuto(t *testing.T) {
	e := newEnv(t)
	u, peer := e.human("one"), e.human("two")
	g := u.group("public", peer)
	root := goalTask(u, g, obj{"title": "整理", "goal": "交付相册", "checkpoint": "完成选片后生成预览", "assigneeId": peer.id})
	for _, name := range []string{"【团队协作·整理记忆】", "【工程·长期记忆·整理】", "【团队运维·夜间整理】", "【链路守护·记忆整理】", "【研究底座·团队规则·整理记忆】"} {
		goalTask(u, g, obj{"title": name, "status": "done", "goal": "例行维护"})
	}
	goalTask(u, g, obj{"title": "整理", "dependsOn": []string{root}})
	child := goalTask(peer, g, obj{"title": "导出", "parentTaskId": root})
	u.ok("PATCH", "/tasks/"+root, obj{"title": "renamed", "progress": "42 photos selected"})
	peer.ok("PATCH", "/tasks/"+child, obj{"status": "blocked", "blockedBy": "missing input"})
	for _, c := range []*client{u, peer} {
		got := goalsOf(c)
		if len(got) != 1 {
			t.Fatalf("goals %v", got)
		}
		r := got[0].(obj)
		if r["id"] != root || r["title"] != "renamed" || r["progress"] != "42 photos selected" || r["notice"].(obj)["text"] != "missing input" || r["sourceCount"] != float64(2) || r["sources"] != nil {
			t.Fatal(r)
		}
	}
	detail := u.ok("GET", goalsPath+"?id="+root, nil)["goals"].([]any)[0].(obj)
	if len(detail["sources"].([]any)) != 2 || !strings.Contains(fmt.Sprint(detail["history"]), "42 photos selected") {
		t.Fatal(detail)
	}
	peer.ok("PATCH", "/tasks/"+child, obj{"status": "done"})
	if r := goalsOf(u)[0].(obj); r["status"] == "done" || r["notice"] != nil {
		t.Fatal(r)
	}
	u.ok("PATCH", "/tasks/"+root, obj{"status": "done"})
	if r := goalsOf(u)[0].(obj); r["status"] != "done" {
		t.Fatal(r)
	}
	u.ok("PATCH", "/tasks/"+root, obj{"status": "doing"})
	if r := goalsOf(u)[0].(obj); r["status"] != "doing" || r["id"] != root {
		t.Fatal(r)
	}
}

func TestGoalLinesScope(t *testing.T) {
	e := newEnv(t)
	u, b := e.human("one"), e.human("other")
	g := u.group("team", b)
	x := u.group("other")
	bot := e.agent(u, "writer", g)
	goalTask(bot, g, obj{"title": "maintenance", "goal": "always", "checkpoint": "tomorrow"})
	root := goalTask(u, g, obj{"title": "weekly", "goal": "produce guide"})
	if got := goalsOf(u); len(got) != 0 {
		t.Fatal(got)
	}
	u.ok("PATCH", "/tasks/"+root, obj{"checkpoint": "once draft ready"})
	if len(goalsOf(u)) != 1 || len(goalsOf(b)) != 0 {
		t.Fatal("audience")
	}
	if r := b.do("GET", goalsPath+"?id="+root, nil); r.status != 404 {
		t.Fatal(r.status)
	}
	if r := bot.do("GET", goalsPath, nil); r.status != 403 {
		t.Fatal(r.status)
	}
	if r := u.do("POST", "/groups/"+x+"/tasks", obj{"dependsOn": []string{}, "title": "guess", "parentTaskId": root}); r.status != 400 {
		t.Fatalf("unverified cross-group link %d", r.status)
	}
}

func TestGoalLinesReview(t *testing.T) {
	e := newEnv(t)
	u := e.human("one")
	g := u.group("team")
	root := goalTask(u, g, obj{"title": "A", "goal": "edition 1", "checkpoint": "sample"})
	deliver := func(id string) {
		seq := u.send(g, obj{"text": "proof " + id})["message"].(obj)["seq"]
		u.ok("PATCH", "/tasks/"+id, obj{"deliverySeq": seq})
	}
	deliver(root)
	audit := goalTask(u, g, obj{"title": "B", "reviewOf": root})
	deliver(audit)
	goalTask(u, g, obj{"title": "C", "reworkOf": audit})
	detail := u.ok("GET", goalsPath+"?id="+root, nil)["goals"].([]any)[0].(obj)
	for _, item := range detail["sources"].([]any) {
		src := item.(obj)
		if (src["relation"] == "reworkOf" && src["parentTaskId"] != audit) || (src["relation"] == "reviewOf" && src["parentTaskId"] != root) {
			t.Fatal(src)
		}
	}
	if r := goalsOf(u)[0].(obj); r["sourceCount"] != float64(3) {
		t.Fatal(r)
	}
}

func TestGoalLinesRequests(t *testing.T) {
	e := newEnv(t)
	u, b := e.human("author"), e.human("another")
	g := u.group("chat", b)
	a, other := e.agent(u, "Sketch", g), e.agent(u, "Other", g)
	seq := u.send(g, obj{"text": "@Sketch make two booklets"})["message"].(obj)["seq"]
	fields := obj{"title": "print", "goal": "booklet", "sourceSeq": seq, "checkpoint": "proof ready"}
	goalTask(other, g, fields)
	root := goalTask(a, g, fields)
	goalTask(a, g, fields)
	if got := goalsOf(u); len(got) != 2 || got[0].(obj)["sharedWith"] != nil || got[1].(obj)["sharedWith"] != nil {
		t.Fatal(got)
	}
	if got := goalsOf(b); len(got) != 0 {
		t.Fatal(got)
	}
	d := a.ok("POST", "/groups/"+g+"/decisions", obj{"question": "print now?", "options": []string{"yes", "no"}, "taskId": root})["decision"].(obj)
	for i := 0; i < 2; i++ {
		res := u.ok("GET", goalsPath, nil)
		if p := res["pending"].([]any); len(p) != 1 || p[0].(obj)["id"] != d["id"] || p[0].(obj)["goalId"] != root {
			t.Fatal(res)
		}
	}
	if p := b.ok("GET", goalsPath, nil)["pending"].([]any); len(p) != 0 {
		t.Fatal(p)
	}
	u.ok("POST", "/decisions/"+d["id"].(string)+"/answer", obj{"option": 0})
	if p := u.ok("GET", goalsPath, nil)["pending"].([]any); len(p) != 0 {
		t.Fatal(p)
	}
	u.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%.0f", g, seq), nil)
	if got := goalsOf(u); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestGoalLinesCheck(t *testing.T) {
	e := newEnv(t)
	u := e.human("requester")
	g := u.group("chat")
	a := e.agent(u, "Artist", g)
	seq := u.send(g, obj{"text": "@Artist paint this"})["message"].(obj)["seq"]
	root := goalTask(a, g, obj{"sourceSeq": seq, "title": "paint", "goal": "print"})
	al := a.ok("POST", "/alarms", obj{"groupId": g, "taskId": root, "inMinutes": 60})["alarm"].(obj)
	if g := goalsOf(u); len(g) != 0 {
		t.Fatal("alarm alone promoted a one-off", g)
	}
	a.ok("PATCH", "/tasks/"+root, obj{"checkpoint": "after draft review"})
	if g := goalsOf(u); len(g) != 1 || g[0].(obj)["checkAt"] != al["fireAt"] {
		t.Fatal(g)
	}
	a.ok("DELETE", "/alarms/"+al["id"].(string), nil)
	if g := goalsOf(u); len(g) != 1 || g[0].(obj)["checkAt"] != nil {
		t.Fatal(g)
	}
}

func TestGoalLinesAgent(t *testing.T) {
	e := newEnv(t)
	u, peer := e.human("user"), e.human("peer")
	g := u.group("source", peer)
	a, h := e.agent(u, "Sketch", g), e.agent(u, "Print", "")
	ws := u.ok("PUT", "/agents/"+a.id+"/helpers", obj{"helperIds": []string{h.id}})["agent"].(obj)["workspaceId"].(string)
	seq := u.send(g, obj{"text": "@Sketch prepare a preview"})["message"].(obj)["seq"]
	rt := commanderRun(t, e, a, g)
	call := func(tool string, args obj) string {
		t.Helper()
		txt, bad := botTool(t, e, rt, tool, args)
		if bad {
			t.Fatal(txt)
		}
		return txt
	}
	call("task_add", obj{"title": "album", "sourceSeq": seq, "dependsOn": []string{}, "goal": "printed album", "checkpoint": "select photos"})
	got := goalsOf(u)
	if len(got) != 1 {
		t.Fatal("missing agent goal", got)
	}
	root := got[0].(obj)["id"].(string)
	call("task_update", obj{"taskId": root, "checkpoint": "when proof is ready"})
	if txt := call("task_list", obj{}); !strings.Contains(txt, "when proof is ready") {
		t.Fatal(txt)
	}
	if _, bad := botTool(t, e, rt, "task_update", obj{"taskId": root, "parentTaskId": "a", "status": "done"}); !bad {
		t.Fatal("moved an existing goal")
	}
	call("task_add", obj{"title": "edit", "parentTaskId": root, "dependsOn": []string{}})
	call("delegate", obj{"helper": h.id, "task": "secret print", "parentTaskId": root, "dependsOn": []string{}, "goal": "proof"})
	ts := h.ok("GET", "/groups/"+ws+"/tasks", nil)["tasks"].([]any)
	if len(ts) != 1 || strings.Contains(fmt.Sprint(ts), root) {
		t.Fatalf("parent leaked: %v", ts)
	}
	child := ts[0].(obj)["id"].(string)
	h.ok("PATCH", "/tasks/"+child, obj{"status": "blocked", "blockedBy": "secret ink"})
	// Both people can read the original task. Only one may see the
	// workspace. Put another readable task beyond it to verify the path.
	u.ok("PATCH", "/tasks/"+root, obj{"assigneeId": peer.id})
	grandchild := goalTask(u, g, obj{"title": "hidden relation"})
	if _, err := e.s.db.W.Exec(`INSERT INTO task_parents VALUES(?,?,'delegate')`, grandchild, child); err != nil {
		t.Fatal(err)
	}
	get := func(c *client) obj {
		t.Helper()
		return c.ok("GET", goalsPath+"?id="+root, nil)["goals"].([]any)[0].(obj)
	}
	if r := get(u); r["sourceCount"] != float64(4) || r["notice"].(obj)["text"] != "secret ink" || r["checkpoint"] != "when proof is ready" {
		t.Fatal(r)
	}
	assertHidden := func(r obj) {
		t.Helper()
		if r["sourceCount"] != float64(2) || r["notice"] != nil || strings.Contains(fmt.Sprint(r), "secret") || strings.Contains(fmt.Sprint(r), grandchild) {
			t.Fatal(r)
		}
	}
	if _, err := e.s.db.W.Exec(`UPDATE tasks SET updated_at=9999999999999 WHERE id=?`, child); err != nil {
		t.Fatal(err)
	}
	if r := get(u); r["activityAt"] != float64(9999999999999) {
		t.Fatal("missing visible update", r)
	}
	hidden := get(peer)
	if hidden["activityAt"] == float64(9999999999999) {
		t.Fatal("private timestamp leaked")
	}
	assertHidden(hidden)
	if _, err := e.s.db.W.Exec(`DELETE FROM members WHERE group_id=? AND principal_id=?`, ws, u.id); err != nil {
		t.Fatal(err)
	}
	assertHidden(get(u))
	if r := goalsOf(u)[0].(obj); r["notice"] != nil || r["sourceCount"] != float64(2) {
		t.Fatal(r)
	}
}

func TestGoalLinesSolo(t *testing.T) {
	e := newEnv(t)
	u := e.human("reader")
	a := e.agent(u, "Solo", "")
	g := u.ok("POST", "/chats", obj{"with": a.id})["group"].(obj)["id"].(string)
	seq := u.send(g, obj{"text": "Please prepare my travel album"})["message"].(obj)["seq"]
	root := goalTask(a, g, obj{"title": "旅行相册", "goal": "60 photos", "sourceSeq": seq, "checkpoint": "draft ready", "independentReview": true, "assigneeId": a.id})
	if r := goalsOf(u); len(r) != 1 || r[0].(obj)["id"] != root {
		t.Fatal(r)
	}
	if a.do("PATCH", "/tasks/"+root, obj{"status": "done", "checkpoint": "print"}).status != 409 {
		t.Fatal("skipped review")
	}
	if r := goalsOf(u)[0].(obj); r["checkpoint"] != "draft ready" || r["status"] == "done" {
		t.Fatal(r)
	}
	seq = a.send(g, obj{"text": "here is the proof", "ignoreNew": true})["message"].(obj)["seq"]
	a.ok("PATCH", "/tasks/"+root, obj{"deliverySeq": seq})
	if r := goalsOf(u)[0].(obj); r["notice"].(obj)["kind"] != "delivered" || r["status"] == "done" {
		t.Fatal(r)
	}
	u.ok("PATCH", "/tasks/"+root, obj{"review": "pass"})
	if r := goalsOf(u)[0].(obj); r["status"] != "done" || r["notice"] != nil {
		t.Fatal(r)
	}
}

func TestGoalLinesTimestamps(t *testing.T) {
	e := newEnv(t)
	u := e.human("planner")
	g := u.group("planning")
	root := goalTask(u, g, obj{"title": "release", "goal": "report", "checkpoint": "review", "status": "doing"})
	sub := goalTask(u, g, obj{"title": "input", "parentTaskId": root})
	u.ok("PATCH", "/tasks/"+sub, obj{"status": "blocked", "blockedBy": "need data"})
	// Put the original blocker in the past. An unrelated edit must not
	// refresh the risk or the primary report.
	if _, err := e.s.db.W.Exec(`UPDATE task_events SET at=7 WHERE task_id=? AND status='blocked'`, sub); err != nil {
		t.Fatal(err)
	}
	u.ok("PATCH", "/tasks/"+sub, obj{"note": "reminder"})
	row := goalsOf(u)[0].(obj)
	if row["notice"].(obj)["at"] != float64(7) || row["statusAt"] == nil {
		t.Fatal(row)
	}
	u.ok("PATCH", "/tasks/"+sub, obj{"blockedBy": "need answers"})
	row = goalsOf(u)[0].(obj)
	if row["notice"].(obj)["at"] == float64(7) || row["notice"].(obj)["text"] != "need answers" {
		t.Fatal(row)
	}
}

func TestGoalLinesParticipation(t *testing.T) {
	e := newEnv(t)
	u, peer := e.human("planner"), e.human("colleague")
	g := u.group("team", peer)
	a := e.agent(u, "Editor", g)
	root := goalTask(u, g, obj{"title": "manual", "goal": "guides", "checkpoint": "proof"})
	child := goalTask(a, g, obj{"title": "layout", "parentTaskId": root})
	if r := goalsOf(peer); len(r) != 0 {
		t.Fatal(r)
	}
	d := a.ok("POST", "/groups/"+g+"/decisions", obj{"question": "color?", "options": []string{"blue", "pink"}, "taskId": child, "to": peer.id})["decision"].(obj)
	if q := peer.ok("GET", goalsPath, nil)["pending"].([]any); len(q) != 1 || q[0].(obj)["goalId"] != root {
		t.Fatal(q)
	}
	peer.ok("POST", "/decisions/"+d["id"].(string)+"/answer", obj{"option": 1})
	if r := goalsOf(peer); len(r) != 0 {
		t.Fatal(r)
	}
	u.ok("PATCH", "/tasks/"+child, obj{"assigneeId": peer.id})
	if r := goalsOf(peer); len(r) != 1 || r[0].(obj)["id"] != root {
		t.Fatal(r)
	}
}

func TestGoalLinesControls(t *testing.T) {
	e := newEnv(t)
	u, peer := e.human("planner"), e.human("colleague")
	g := u.group("team", peer)
	a := e.agent(u, "Editor", g)
	id := goalTask(u, g, obj{"title": "guide", "assigneeId": a.id, "leadId": a.id, "goal": "book", "checkpoint": "proof"})
	if r := peer.do("PATCH", "/tasks/"+id, obj{"checkpoint": "fake"}); r.status != 403 {
		t.Fatal(r.status)
	}
	if r := runToken(t, e, a, g, "restricted").do("PATCH", "/tasks/"+id, obj{"checkpoint": "fake"}); r.status != 403 {
		t.Fatal(r.status)
	}
	a.ok("PATCH", "/tasks/"+id, obj{"freezeReason": "hold"})
	if r := a.do("PATCH", "/tasks/"+id, obj{"checkpoint": "fake"}); r.status != 409 {
		t.Fatal(r.status)
	}
	u.ok("PATCH", "/tasks/"+id, obj{"freezeReason": ""})
	u.ok("PATCH", "/tasks/"+id, obj{"status": "done", "checkpoint": ""})
	if r := goalsOf(u); len(r) != 1 || r[0].(obj)["status"] != "done" {
		t.Fatal(r)
	}
	u.ok("PATCH", "/tasks/"+id, obj{"status": "doing"})
	if r := goalsOf(u); len(r) != 1 || r[0].(obj)["id"] != id {
		t.Fatal(r)
	}
}

func TestGoalLinesSustained(t *testing.T) {
	e := newEnv(t)
	u := e.human("reader")
	g := u.group("one")
	a := e.agent(u, "Writer", g)
	seq := u.send(g, obj{"text": "@Writer prepare a new edition"})["message"].(obj)["seq"]
	root := goalTask(a, g, obj{"sourceSeq": seq, "title": "plain", "status": "doing", "goal": "publish"})
	for _, pr := range []string{"drafted", "edited"} {
		a.ok("PATCH", "/tasks/"+root, obj{"progress": pr})
	}
	if rows := goalsOf(u); len(rows) != 0 {
		t.Fatal("burst of edits", rows)
	}
	if _, err := e.s.db.W.Exec(`UPDATE task_events SET at=at-90000000 WHERE task_id=? AND kind='progress' AND detail='drafted'`, root); err != nil {
		t.Fatal(err)
	}
	a.ok("PATCH", "/tasks/"+root, obj{"progress": "proof read"})
	if rows := goalsOf(u); len(rows) != 1 || rows[0].(obj)["id"] != root || rows[0].(obj)["checkpoint"] != "" {
		t.Fatal("missing unprefixed sustained goal", rows)
	}
	a.ok("PATCH", "/tasks/"+root, obj{"status": "done"})
	if rows := goalsOf(u); len(rows) != 1 || rows[0].(obj)["status"] != "done" {
		t.Fatal("lost archive", rows)
	}
}

func TestGoalLinesOptOut(t *testing.T) {
	e := newEnv(t)
	u := e.human("reader")
	g := u.group("project")
	for _, cp := range []string{"", "draft review"} {
		root := goalTask(u, g, obj{"title": "manual", "goal": "book", "status": "doing", "checkpoint": cp})
		u.ok("PATCH", "/tasks/"+root, obj{"progress": "outline"})
		if _, err := e.s.db.W.Exec(`UPDATE task_events SET at=at-90000000 WHERE task_id=? AND kind='progress'`, root); err != nil {
			t.Fatal(err)
		}
		u.ok("PATCH", "/tasks/"+root, obj{"progress": "draft"})
		if len(goalsOf(u)) != 1 {
			t.Fatal("missing ongoing outcome")
		}
		u.ok("PATCH", "/tasks/"+root, obj{"checkpoint": "", "progress": "stand down"})
		u.ok("PATCH", "/tasks/"+root, obj{"progress": "last corrections"})
		if r := goalsOf(u); len(r) != 0 {
			t.Fatal("cleared goal reappeared", r)
		}
		u.ok("PATCH", "/tasks/"+root, obj{"checkpoint": "review final"})
		if r := goalsOf(u); len(r) != 1 || r[0].(obj)["checkpoint"] != "review final" {
			t.Fatal(r)
		}
		u.ok("PATCH", "/tasks/"+root, obj{"checkpoint": ""})
	}
}

func TestGoalLinesNewScope(t *testing.T) {
	e := newEnv(t)
	u := e.human("reader")
	g := u.group("project")
	root := goalTask(u, g, obj{"title": "manual", "goal": "book", "status": "doing", "checkpoint": "proof"})
	seq := u.send(g, obj{"text": "first proof"})["message"].(obj)["seq"]
	u.ok("PATCH", "/tasks/"+root, obj{"deliverySeq": seq})
	if _, err := e.s.db.W.Exec(`UPDATE task_events SET at=3 WHERE task_id=? AND kind='delivered'`, root); err != nil {
		t.Fatal(err)
	}
	u.ok("PATCH", "/tasks/"+root, obj{"goal": "second edition"})
	if r := goalsOf(u)[0].(obj); r["notice"] != nil || r["deliverySeq"] != seq {
		t.Fatal("old submission still shown as current", r)
	}
}

// Background agent maintenance should not fill the small index used on every
// overview read. Each report still follows normal task permissions.
func TestGoalLinesNoDirectRequest(t *testing.T) {
	e := newEnv(t)
	u := e.human("reader")
	g := u.group("one")
	a := e.agent(u, "Writer", g)
	root := goalTask(a, g, obj{"title": "maintenance", "status": "doing", "goal": "clean"})
	a.ok("PATCH", "/tasks/"+root, obj{"progress": "night one"})
	if _, err := e.s.db.W.Exec(`UPDATE task_events SET at=1 WHERE task_id=? AND kind='progress'`, root); err != nil {
		t.Fatal(err)
	}
	a.ok("PATCH", "/tasks/"+root, obj{"progress": "night two"})
	var n int
	if err := e.s.db.R.QueryRow(`SELECT count(*) FROM task_checkpoints WHERE task_id=?`, root).Scan(&n); err != nil || n != 0 {
		t.Fatalf("unrequested task in goal index: %d %v", n, err)
	}
	if err := e.s.db.R.QueryRow(`SELECT count(*) FROM task_events WHERE task_id=? AND kind='progress'`, root).Scan(&n); err != nil || n != 0 {
		t.Fatalf("plain background task accumulated progress events: %d %v", n, err)
	}
}
