package server

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestGoalExecution(t *testing.T) {
	e := newEnv(t)
	u, worker := e.human("reader"), e.human("painter")
	g := u.group("edition", worker)
	root := goalTask(u, g, obj{"title": "album", "goal": "publish", "checkpoint": "proof by noon", "status": "doing"})
	patch := func(c *client, id string, v obj) { c.ok("PATCH", "/tasks/"+id, v) }
	patch(u, root, obj{"progress": "selecting", "flow": obj{"current": "choose photos"}})
	part := goalTask(worker, g, obj{"title": "proof", "parentTaskId": root, "assigneeId": worker.id, "status": "doing"})
	work := goalTask(worker, g, obj{"title": "print", "parentTaskId": root, "assigneeId": worker.id, "status": "doing"})
	time.Sleep(3 * time.Millisecond)
	patch(u, part, obj{"review": "pass", "progress": "all 96 accepted"})
	time.Sleep(3 * time.Millisecond)
	patch(worker, work, obj{"progress": "packing 5/8"})
	patch(u, work, obj{"note": "not a report"})
	for _, path := range []string{goalsPath, goalsPath + "?id=" + root} {
		r := u.ok("GET", path, nil)["goals"].([]any)[0].(obj)
		ex, ok := r["execution"].(obj)
		m, ok2 := r["milestone"].(obj)
		if !ok || !ok2 || ex["text"] != "packing 5/8" || ex["who"] != "painter" || ex["taskId"] != work || m["kind"] != "passed" || m["text"] != "all 96 accepted" || m["who"] != "reader" || r["progress"] != "selecting" || r["status"] != "doing" || r["checkpoint"] != "proof by noon" || (path == goalsPath && (r["history"] != nil || r["sources"] != nil)) {
			t.Fatal(r)
		}
	}
	time.Sleep(3 * time.Millisecond)
	patch(u, root, obj{"progress": "packing", "checkpoint": "check at 4"})
	patch(u, work, obj{"title": "pack", "note": "old content"})
	if r := goalsOf(u)[0].(obj); r["execution"] != nil || r["milestone"] != nil {
		t.Fatal(r)
	}
	time.Sleep(3 * time.Millisecond)
	patch(worker, work, obj{"status": "blocked", "blockedBy": "timeout", "progress": "step timed out"})
	if r := goalsOf(u)[0].(obj); r["notice"].(obj)["kind"] != "blocked" || r["execution"] == nil {
		t.Fatal(r)
	}
	time.Sleep(3 * time.Millisecond)
	patch(u, work, obj{"status": "doing", "blockedBy": "", "progress": "approved retry"})
	time.Sleep(3 * time.Millisecond)
	patch(worker, work, obj{"progress": "retry running, ETA 18:30"})
	r := goalsOf(u)[0].(obj)
	if r["notice"] != nil || r["execution"].(obj)["text"] != "retry running, ETA 18:30" || r["milestone"].(obj)["kind"] != "resumed" || r["milestone"].(obj)["who"] != "reader" || !strings.Contains(fmt.Sprint(r["milestone"]), "timed out") {
		t.Fatal(r)
	}
	patch(u, root, obj{"status": "done"})
	if r := goalsOf(u)[0].(obj); r["execution"] != nil || r["milestone"] != nil {
		t.Fatal(r)
	}
}

func TestGoalTracking(t *testing.T) {
	e := newEnv(t)
	u, peer := e.human("reader"), e.human("other")
	g := u.group("studio", peer)
	a := e.agent(u, "Editor", g)
	root := goalTask(u, g, obj{"title": "album", "goal": "publish", "checkpoint": "old check", "assigneeId": a.id, "status": "doing"})
	part := goalTask(u, g, obj{"title": "proof", "parentTaskId": root})
	path := "/tasks/" + root
	pause := obj{"tracking": "taken_over"}
	u.ok("PATCH", path, obj{"progress": "old report", "flow": obj{"current": "select"}})
	for _, tc := range []struct {
		c    *client
		id   string
		p    obj
		code int
	}{
		{peer, root, pause, 403}, {u, part, pause, 400}, {u, root, obj{"tracking": "typo"}, 400},
		{runToken(t, e, a, g, "restricted"), root, pause, 403},
	} {
		if res := tc.c.do("PATCH", "/tasks/"+tc.id, tc.p); res.status != tc.code {
			t.Fatalf("tracking %v %d, want %d", tc.p, res.status, tc.code)
		}
	}
	if r := u.ok("PATCH", path, pause)["task"].(obj); r["tracking"] != "taken_over" || r["status"] != "doing" || r["progress"] != "old report" {
		t.Fatal(r)
	}
	u.ok("PATCH", "/tasks/"+part, obj{"progress": "late delivery"})
	r := u.ok("GET", goalsPath+"?id="+root, nil)["goals"].([]any)[0].(obj)
	if r["tracking"] != "taken_over" || r["trackingAt"] == nil || r["notice"] != nil || r["execution"] != nil || r["flow"] != nil || r["checkAt"] != nil || !strings.Contains(fmt.Sprint(r["history"]), "taken_over") {
		t.Fatal(r)
	}
	u.send(g, obj{"text": "@Editor check the status"})
	run := commanderRun(t, e, a, g)
	if txt, bad := botTool(t, e, run, "task_list", obj{}); bad || !strings.Contains(txt, "taken_over") || strings.Contains(txt, "old check") {
		t.Fatal(txt)
	}
	if txt, bad := botTool(t, e, run, "task_update", obj{"taskId": root, "tracking": "active", "progress": "checking final proof", "checkpoint": "proof 2"}); bad {
		t.Fatal(txt)
	}
	if r := goalsOf(u)[0].(obj); r["tracking"] == "taken_over" || r["checkpoint"] != "proof 2" || r["execution"] != nil {
		t.Fatal(r)
	}
	if txt, bad := botTool(t, e, run, "task_update", obj{"taskId": root, "tracking": "paused"}); bad || !strings.Contains(txt, "paused") {
		t.Fatal(txt)
	}
	u.ok("PATCH", path, obj{"freezeReason": "hold"})
	if r := a.do("PATCH", path, obj{"tracking": "active"}); r.status != 409 {
		t.Fatal(r.status)
	}
	u.ok("PATCH", path, obj{"freezeReason": ""})
	u.ok("PATCH", path, obj{"tracking": "active"})
	if r := goalsOf(u)[0].(obj); r["tracking"] == "paused" || r["checkpoint"] != "" || r["progressOutdated"] != true {
		t.Fatal(r)
	}
}

func TestGoalExecutionCheckpoint(t *testing.T) {
	e := newEnv(t)
	u := e.human("editor")
	g := u.group("edition")
	root := goalTask(u, g, obj{"title": "album", "goal": "publish", "checkpoint": "after proofs", "status": "doing"})
	part := goalTask(u, g, obj{"title": "printing", "parentTaskId": root, "status": "doing"})
	time.Sleep(3 * time.Millisecond)
	u.ok("PATCH", "/tasks/"+part, obj{"progress": "retry at 5"})
	time.Sleep(3 * time.Millisecond)
	u.ok("PATCH", "/tasks/"+root, obj{"progress": "printing again"})
	if r := goalsOf(u)[0].(obj); r["execution"] != nil || r["checkpointOutdated"] != true {
		t.Fatal("old check resurrected", r)
	}
	u.ok("PATCH", "/tasks/"+root, obj{"checkpoint": "after proofs"})
	if r := goalsOf(u)[0].(obj); r["checkpointOutdated"] == true {
		t.Fatal("explicit confirmation ignored", r)
	}
	time.Sleep(3 * time.Millisecond)
	seq := u.send(g, obj{"text": "printing receipt"})["message"].(obj)["seq"]
	u.ok("PATCH", "/tasks/"+part, obj{"deliverySeq": seq})
	if r := goalsOf(u)[0].(obj); r["execution"].(obj)["kind"] != "delivered" || r["status"] != "doing" {
		t.Fatal("wrong delivery", r)
	}
	time.Sleep(3 * time.Millisecond)
	u.ok("PATCH", "/tasks/"+root, obj{"progress": "printing again", "flow": obj{"current": "verify receipt"}, "checkpoint": "verify"})
	if r := goalsOf(u)[0].(obj); r["execution"] != nil || r["checkpointOutdated"] == true {
		t.Fatal("new plan ignored", r)
	}
}
