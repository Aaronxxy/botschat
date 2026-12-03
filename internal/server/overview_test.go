package server

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestTerminalOffline(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	a1 := e.agent(alice, "A1", gid)
	_, stop := openSSE(t, a1, "")
	defer stop()
	a1.ok("PUT", "/me/runtime", map[string]any{"state": "attached"})
	e.s.started = time.Now().Add(-time.Hour) // past the start-up grace

	mem := func() map[string]any {
		for _, x := range alice.ok("GET", "/groups/"+gid, nil)["group"].(map[string]any)["members"].([]any) {
			if m := x.(map[string]any); m["id"] == a1.id {
				return m
			}
		}
		return nil
	}
	if m := mem(); m["state"] != "attached" || m["terminalOffline"] != true {
		t.Fatalf("no watch: %v", m)
	}
	// An @ while nobody watches: one system notice, not one per @.
	alice.send(gid, map[string]any{"text": "@A1 在吗"})
	alice.send(gid, map[string]any{"text": "@A1 在吗？"})
	if n := countSystem(t, alice, gid, "终端现在没有在监听"); n != 1 {
		t.Fatalf("notices: %d", n)
	}
	// A watch long-poll counts as listening.
	a1.ok("GET", "/inbox?wait=1", nil)
	if m := mem(); m["terminalOffline"] == true {
		t.Fatalf("watching but offline: %v", m)
	}
	if ov := alice.ok("GET", "/agents/overview", nil)["agents"].([]any)[0].(map[string]any); ov["terminalOffline"] != false {
		t.Fatalf("overview: %v", ov)
	}
}

func TestRunModelEffort(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	a1 := e.agent(alice, "A1", "")
	if r := alice.do("PATCH", "/agents/"+a1.id, map[string]any{"effort": "huge"}); r.status != 400 {
		t.Fatalf("bad effort: %d", r.status)
	}
	if r := alice.do("PATCH", "/agents/"+a1.id, map[string]any{"model": "a b; rm -rf"}); r.status != 400 {
		t.Fatalf("bad model: %d", r.status)
	}
	ag := alice.ok("PATCH", "/agents/"+a1.id, map[string]any{"model": "ant-5.5-ops-nexus", "effort": "max"})["agent"].(map[string]any)
	if ag["model"] != "ant-5.5-ops-nexus" || ag["effort"] != "max" {
		t.Fatalf("agent: %v", ag)
	}
	if me := a1.ok("GET", "/me", nil); me["runModel"] != "ant-5.5-ops-nexus" || me["runEffort"] != "max" {
		t.Fatalf("me: %v", me)
	}
	ag = alice.ok("PATCH", "/agents/"+a1.id, map[string]any{"model": "", "effort": ""})["agent"].(map[string]any)
	if ag["model"] != "" || ag["effort"] != "" {
		t.Fatalf("cleared: %v", ag)
	}
}

func TestOverview(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.human("alice"), e.human("bob")
	gid := alice.group("g", bob)
	a1 := e.agent(alice, "A1", gid)
	e.agent(bob, "B1", gid)
	a1.ok("POST", "/runs/start", map[string]any{"groupId": gid})
	a1.ok("POST", "/runs", map[string]any{"groupId": gid, "ok": false, "detail": "失败：模型服务暂时不可用", "durationMs": 60000, "inputTokens": 10})
	a1.ok("POST", "/runs/start", map[string]any{"groupId": gid})
	a1.ok("POST", "/groups/"+gid+"/tasks", map[string]any{"title": "下一步", "status": "todo", "assigneeId": "me"})
	a1.ok("POST", "/jobs", map[string]any{"groupId": gid, "label": "全量回测"})
	ov := alice.ok("GET", "/agents/overview", nil)
	ags := ov["agents"].([]any)
	if len(ags) != 1 {
		t.Fatalf("only my agents: %v", ags)
	}
	a := ags[0].(map[string]any)
	if len(a["working"].([]any)) != 1 || len(a["runs"].([]any)) != 1 || a["tokensToday"].(float64) != 10 {
		t.Fatalf("overview: %v", a)
	}
	r := a["runs"].([]any)[0].(map[string]any)
	if r["ok"] != false || r["end"].(float64)-r["start"].(float64) < 59000 {
		t.Fatalf("run block: %v", r)
	}
	if f := a["lastFailure"].(map[string]any); !strings.Contains(f["detail"].(string), "模型服务") {
		t.Fatalf("last failure: %v", f)
	}
	if len(a["tasks"].([]any)) != 1 || len(a["jobs"].([]any)) != 1 {
		t.Fatalf("tasks/jobs: %v %v", a["tasks"], a["jobs"])
	}
	if r := a1.do("GET", "/agents/overview", nil); r.status != 403 {
		t.Fatalf("agent overview: %d", r.status)
	}
}

func TestContextLimit(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	a1 := e.agent(alice, "A1", gid)
	ag := alice.ok("GET", "/agents", nil)["agents"].([]any)[0].(map[string]any)
	if ag["contextMax"].(float64) != defaultContextMax || ag["contextTokens"].(float64) != 0 {
		t.Fatalf("default: %v %v", ag["contextMax"], ag["contextTokens"])
	}
	if r := alice.do("PATCH", "/agents/"+a1.id, map[string]any{"contextMax": 1000}); r.status != 400 {
		t.Fatalf("too small: %d", r.status)
	}
	if v := alice.ok("PATCH", "/agents/"+a1.id, map[string]any{"contextMax": 400000})["agent"].(map[string]any)["contextMax"].(float64); v != 400000 {
		t.Fatalf("set: %v", v)
	}
	if v := a1.ok("GET", "/me", nil)["contextMax"].(float64); v != 400000 {
		t.Fatalf("me: %v", v)
	}
	if v := alice.ok("PATCH", "/agents/"+a1.id, map[string]any{"contextMax": -1})["agent"].(map[string]any)["contextMax"].(float64); v != -1 {
		t.Fatalf("unlimited: %v", v)
	}
	// The run report carries the session's size; the overview shows it.
	a1.ok("POST", "/runs", map[string]any{"groupId": gid, "ok": true, "contextTokens": 123456})
	ov := alice.ok("GET", "/agents/overview", nil)["agents"].([]any)[0].(map[string]any)
	if ov["contextTokens"].(float64) != 123456 {
		t.Fatalf("overview: %v", ov)
	}
	// Forward mode is reported by the listener and shown.
	a1.ok("PUT", "/me/runtime", map[string]any{"state": "idle", "listener": map[string]any{"sha256": "x", "version": "0.8.8", "forward": "orca"}})
	ag = alice.ok("GET", "/agents", nil)["agents"].([]any)[0].(map[string]any)
	if ag["runtime"].(map[string]any)["listener"].(map[string]any)["forward"] != "orca" {
		t.Fatalf("forward: %v", ag["runtime"])
	}

	// v0.8.14: a recent run shows its provider, model and tokens; the listener names its default provider.
	a1.ok("PUT", "/me/runtime", map[string]any{"state": "idle", "listener": map[string]any{"sha256": "x", "version": "0.8.14", "provider": "tokenhub"}})
	a1.ok("POST", "/runs", map[string]any{"groupId": gid, "ok": true, "detail": "claude full 9s", "model": "grok-4.7", "provider": "xiaojukeji", "inputTokens": 10, "outputTokens": 20, "cacheTokens": 30})
	ag = alice.ok("GET", "/agents", nil)["agents"].([]any)[0].(map[string]any)
	run := ag["recentRuns"].([]any)[0].(map[string]any)
	if run["model"] != "grok-4.7" || run["provider"] != "xiaojukeji" || run["outputTokens"].(float64) != 20 || run["cacheTokens"].(float64) != 30 {
		t.Fatalf("run: %v", run)
	}
	if ag["runtime"].(map[string]any)["listener"].(map[string]any)["provider"] != "tokenhub" {
		t.Fatalf("provider: %v", ag["runtime"])
	}
	// Session history keeps the latest 5.
	for i := 0; i < 7; i++ {
		a1.ok("PUT", "/me/runtime", map[string]any{"state": "idle", "session": fmt.Sprintf("00000000-0000-4000-8000-00000000000%d", i)})
	}
	ag = alice.ok("GET", "/agents", nil)["agents"].([]any)[0].(map[string]any)
	if n := len(ag["sessions"].([]any)); n != 5 {
		t.Fatalf("sessions: %d", n)
	}
}
