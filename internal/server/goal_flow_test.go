package server

import (
	"strings"
	"testing"
)

func TestGoalFlowReport(t *testing.T) {
	e := newEnv(t)
	u, peer := e.human("one"), e.human("two")
	g := u.group("project", peer)
	root := goalTask(u, g, obj{"title": "book", "status": "doing", "goal": "publish", "checkpoint": "proof review"})
	get := func() obj {
		return u.ok("GET", goalsPath+"?id="+root, nil)["goals"].([]any)[0].(obj)
	}
	flow := obj{"completed": "outline", "current": "proofread 5/8", "next": "layout", "concern": "two image rights pending"}
	patch := func(p obj) { u.ok("PATCH", "/tasks/"+root, p) }
	patch(obj{"progress": "5 of 8 chapters checked", "flow": flow})
	if r := get(); r["flow"] == nil || r["flow"].(obj)["current"] != flow["current"] || r["flow"].(obj)["concern"] != flow["concern"] || r["status"] != "doing" {
		t.Fatal(r)
	}
	if got := goalsOf(u)[0].(obj); got["flow"] != nil || got["notice"] != nil {
		t.Fatal("plan leaked into summary or changed task risk", got)
	}
	if r := peer.do("GET", goalsPath+"?id="+root, nil); r.status != 404 {
		t.Fatal(r.status)
	}
	patch(obj{"note": "style note"})
	if r := get(); r["flow"] == nil {
		t.Fatal(r)
	}
	patch(obj{"progress": "bare new report"})
	if r := get(); r["flow"] != nil {
		t.Fatal("stale flow", r)
	}
	patch(obj{"progress": "report A", "flow": flow})
	patch(obj{"goal": "a different edition"})
	if r := get(); r["flow"] != nil || r["progressOutdated"] != true {
		t.Fatal("old scope remained current", r)
	}
	patch(obj{"goal": "third edition", "progress": "report B", "flow": flow})
	if r := get(); r["flow"] == nil || r["progressOutdated"] == true {
		t.Fatal("same write lost the report", r)
	}
	patch(obj{"status": "done", "progress": "printed", "flow": flow})
	if r := get(); r["flow"] != nil {
		t.Fatal("closed goal retained a plan", r)
	}
	patch(obj{"status": "doing"})
	if r := get(); r["flow"] != nil {
		t.Fatal("reopen resurrected the previous plan", r)
	}
}

func TestGoalFlowControls(t *testing.T) {
	e := newEnv(t)
	u := e.human("editor")
	g := u.group("books")
	a := e.agent(u, "Painter", g)
	root := goalTask(u, g, obj{"title": "book", "assigneeId": a.id, "leadId": a.id, "status": "doing", "goal": "publish", "checkpoint": "proof"})
	url := "/tasks/" + root
	for _, p := range []obj{
		{"flow": obj{"current": "paint"}},
		{"progress": "invalid", "flow": obj{"current": "  "}},
		{"progress": "invalid", "flow": obj{"current": "test", "next": "test"}},
		{"progress": "invalid", "flow": obj{"current": strings.Repeat("x", 41)}},
		{"progress": "invalid", "flow": obj{"current": "x", "skipReview": true}},
	} {
		if r := a.do("PATCH", url, p); r.status != 400 {
			t.Fatalf("invalid flow %v: %d", p, r.status)
		}
	}
	good := obj{"progress": "painting", "flow": obj{"current": "paint"}}
	if r := runToken(t, e, a, g, "restricted").do("PATCH", url, good); r.status != 403 {
		t.Fatal(r.status)
	}
	a.ok("PATCH", url, obj{"freezeReason": "hold"})
	if r := a.do("PATCH", url, good); r.status != 409 {
		t.Fatal(r.status)
	}
	if r := goalsOf(u)[0].(obj); r["progress"] != "" {
		t.Fatal("partial update", r)
	}
}

func TestGoalFlowTool(t *testing.T) {
	e := newEnv(t)
	u := e.human("reader")
	g := u.group("group")
	a := e.agent(u, "Editor", g)
	seq := u.send(g, obj{"text": "@Editor publish an album"})["message"].(obj)["seq"]
	root := goalTask(a, g, obj{"title": "album", "goal": "publish", "assigneeId": a.id, "sourceSeq": seq, "status": "doing", "checkpoint": "proof"})
	run := commanderRun(t, e, a, g)
	if txt, bad := botTool(t, e, run, "task_update", obj{"taskId": root, "progress": "revised", "flow": obj{"current": "layout", "next": "print"}}); bad {
		t.Fatal(txt)
	}
	r := u.ok("GET", goalsPath+"?id="+root, nil)["goals"].([]any)[0].(obj)
	if r["flow"] == nil || r["flow"].(obj)["next"] != "print" {
		t.Fatal(r)
	}
}

func TestGoalFlowScopeAndReview(t *testing.T) {
	e := newEnv(t)
	u, peer := e.human("one"), e.human("two")
	g := u.group("project", peer)
	root := goalTask(u, g, obj{"title": "guide", "status": "doing", "goal": "print", "checkpoint": "proof"})
	get := func() obj {
		return u.ok("GET", goalsPath+"?id="+root, nil)["goals"].([]any)[0].(obj)
	}
	patch := func(p obj) { u.ok("PATCH", "/tasks/"+root, p) }
	patch(obj{"progress": "page 1"})
	patch(obj{"reviewerId": peer.id})
	if r := get(); r["progressOutdated"] == true {
		t.Fatal("changing reviewer retired a valid report", r)
	}
	patch(obj{"goal": "print and publish"})
	if got := goalsOf(u)[0].(obj); got["progressOutdated"] != true {
		t.Fatal("old report still current on the board", got)
	}
	patch(obj{"goal": "print and publish online", "progress": "page 2"})
	if r := get(); r["progressOutdated"] == true {
		t.Fatal("new report retired", r)
	}
	plain := goalTask(u, g, obj{"title": "misc", "goal": "proof", "status": "doing"})
	u.ok("PATCH", "/tasks/"+plain, obj{"progress": "page 3", "flow": obj{"current": "editing"}})
	if len(goalsOf(u)) != 1 {
		t.Fatal("a stage qualified a standalone task")
	}
}
