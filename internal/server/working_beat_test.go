package server

import (
	"testing"
	"time"
)

func TestBeatSupersedesExpiringTimer(t *testing.T) {
	w := newWorking()
	defer w.stop()
	w.beat("g", "a", 1, "first", func() {})
	old := w.m["g"]["a"]
	w.beat("g", "a", 2, "", func() {})
	// A timer callback already waiting on the mutex can still run after Stop.
	if w.finishEntry("g", "a", old) {
		t.Fatal("the old timer removed a renewed heartbeat")
	}
	if e, ok := w.get("g", "a"); !ok || e.startedAt != 1 || e.activity != "first" {
		t.Fatalf("lost heartbeat state: %+v", e)
	}
}

func TestRunBeats(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("stock")
	bot := e.agent(alice, "Boss", gid)
	h := e.agent(alice, "Worker", "")
	ws := alice.ok("PUT", "/agents/"+bot.id+"/helpers", map[string]any{"helperIds": []string{h.id}})["agent"].(map[string]any)["workspaceId"].(string)

	// A beat without /runs/start creates the entry (e.g. after a server restart) with its activity.
	started := now() - 20*60*1000
	bot.ok("POST", "/runs/beat", map[string]any{"groupId": gid, "activity": "运行：make build", "startedAt": started})
	w := alice.ok("GET", "/groups/"+gid, nil)["group"].(map[string]any)["working"].([]any)
	if len(w) != 1 || w[0].(map[string]any)["activity"] != "运行：make build" || int64(w[0].(map[string]any)["startedAt"].(float64)) != started {
		t.Fatalf("working: %v", w)
	}
	// A helper working in the bot's workspace shows in the bot's group too.
	h.ok("POST", "/runs/beat", map[string]any{"groupId": ws, "activity": "改 bots.go"})
	w = alice.ok("GET", "/groups/"+gid, nil)["group"].(map[string]any)["working"].([]any)
	found := false
	for _, x := range w {
		o := x.(map[string]any)
		if o["agentId"] == h.id && o["viaBot"] == "Boss" && o["activity"] == "改 bots.go" {
			found = true
		}
	}
	if !found {
		t.Fatalf("helper not shown in the bot's group: %v", w)
	}
	for _, g := range alice.ok("GET", "/groups", nil)["groups"].([]any) {
		if s := g.(map[string]any); s["id"] == gid && len(strs(s["working"])) != 2 {
			t.Fatalf("summary working: %v", s["working"])
		}
	}
	// The report ends it; a stray beat outside the group is refused.
	h.ok("POST", "/runs", map[string]any{"groupId": ws, "ok": true})
	if r := h.do("POST", "/runs/beat", map[string]any{"groupId": gid}); r.status != 404 && r.status != 403 {
		t.Fatalf("beat outside its groups: %d", r.status)
	}
	time.Sleep(10 * time.Millisecond)
	if w := alice.ok("GET", "/groups/"+gid, nil)["group"].(map[string]any)["working"].([]any); len(w) != 1 {
		t.Fatalf("after report: %v", w)
	}
}
