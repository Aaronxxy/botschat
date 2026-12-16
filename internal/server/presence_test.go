package server

import (
	"testing"
	"time"
)

func TestPollingPresence(t *testing.T) {
	e := newEnv(t)
	owner := e.human("alice")
	gid := owner.group("test")
	a := e.agent(owner, "poller", gid)
	check := func(want string) {
		t.Helper()
		for _, path := range []string{"/agents", "/agents/overview"} {
			row := owner.ok("GET", path, nil)["agents"].([]any)[0].(map[string]any)
			if row["presence"] != want {
				t.Fatalf("%s presence=%v, want %s", path, row["presence"], want)
			}
			if path == "/agents" && row["online"] != (want == "live") {
				t.Fatal("polling must not simulate SSE")
			}
		}
	}
	a.ok("GET", "/inbox", nil)
	check("recent")
	a.ok("GET", "/groups/"+gid+"/messages?before=100", nil)
	check("recent")
	a.ok("GET", "/groups/"+gid+"/messages", nil)
	check("polling")
	if e.s.effectiveState(a.id, "attached") != "offline" {
		t.Fatal("polling changed dispatch state")
	}
	_, closeStream := openSSE(t, a, "")
	defer closeStream()
	check("live")
}

func TestPresenceExpiryAndRunToken(t *testing.T) {
	e := newEnv(t)
	owner := e.human("alice")
	gid := owner.group("test")
	a := e.agent(owner, "agent", gid)
	token := a.ok("POST", "/run-tokens", obj{"groupId": gid})
	run := &client{e: e, hc: a.hc, id: a.id, token: token["token"].(string)}
	for range 2 {
		run.ok("GET", "/groups/"+gid+"/messages", nil)
	}
	if got := e.s.ownerPresence(a.id, false, false, 0); got != "offline" {
		t.Fatalf("run token counted as %s", got)
	}
	e.s.watchMu.Lock()
	e.s.polls[a.id] = pollWindow{time.Now().Add(-4 * time.Minute), time.Now().Add(-3 * time.Minute)}
	e.s.watchMu.Unlock()
	if got := e.s.ownerPresence(a.id, false, false, now()-180000); got != "offline" {
		t.Fatal(got)
	}
	if got := e.s.ownerPresence(a.id, false, true, now()); got != "offline" {
		t.Fatal(got)
	}
	a.ok("GET", "/inbox", nil)
	if got := e.s.ownerPresence(a.id, false, false, 0); got != "recent" {
		t.Fatal(got)
	}
}

func TestRuntimeNoticeEncoding(t *testing.T) {
	e := newEnv(t)
	owner := e.human("alice")
	a := e.agent(owner, "dsh", "")
	for _, text := range []string{"DSH agent：监听正常，每 30 秒收消息。你好 👋", "DSH agent:? listener ??,??????? + 30 ????"} {
		a.ok("PUT", "/me/runtime", obj{"state": "idle", "notice": text})
		row := owner.ok("GET", "/agents", nil)["agents"].([]any)[0].(obj)
		if got := row["runtime"].(obj)["notice"]; got != text {
			t.Fatalf("notice=%q want %q", got, text)
		}
	}
}
