package server

import "testing"

func TestRunAgentSwitch(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	a1 := e.agent(alice, "A1", gid)
	_, stop := openSSE(t, a1, "")
	defer stop()
	if r := alice.do("PATCH", "/agents/"+a1.id, map[string]any{"runAgent": "weird"}); r.status != 400 {
		t.Fatalf("bad agent: %d", r.status)
	}
	ag := alice.ok("PATCH", "/agents/"+a1.id, map[string]any{"model": "m1", "runAgent": "codex"})["agent"].(map[string]any)
	if ag["runAgent"] != "codex" || ag["model"] != "" {
		t.Fatalf("agent: %v", ag)
	}
	ag = alice.ok("PATCH", "/agents/"+a1.id, map[string]any{"runAgent": "agy", "model": "m2"})["agent"].(map[string]any)
	if ag["runAgent"] != "agy" || ag["model"] != "" {
		t.Fatalf("agent: %v", ag)
	}
	if me := a1.ok("GET", "/me", nil); me["runAgent"] != "agy" || me["runModel"] != "" {
		t.Fatalf("me: %v", me)
	}
	ag = alice.ok("PATCH", "/agents/"+a1.id, map[string]any{"runAgent": ""})["agent"].(map[string]any)
	if ag["runAgent"] != "" || ag["model"] != "" {
		t.Fatalf("agent: %v", ag)
	}
	// Same CLI again keeps the model it has.
	alice.ok("PATCH", "/agents/"+a1.id, map[string]any{"model": "keep-me"})
	ag = alice.ok("PATCH", "/agents/"+a1.id, map[string]any{"runAgent": ""})["agent"].(map[string]any)
	if ag["model"] != "keep-me" {
		t.Fatalf("same CLI cleared the model: %v", ag)
	}
	a1.ok("PUT", "/me/runtime", map[string]any{"state": "idle", "clis": []string{"claude", "agy", "bad", "agy"}})
	lists := alice.ok("GET", "/agents", nil)["agents"].([]any)
	var got []string
	for _, x := range lists {
		if m := x.(map[string]any); m["id"] == a1.id {
			for _, c := range m["clis"].([]any) {
				got = append(got, c.(string))
			}
		}
	}
	if len(got) != 2 || got[0] != "claude" || got[1] != "agy" {
		t.Fatalf("clis: %v", got)
	}
}
