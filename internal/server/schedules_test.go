package server

import (
	"strings"
	"testing"
	"time"
)

func TestSchedules(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.human("alice"), e.human("bob")
	gid := alice.group("g", bob)
	a1 := e.agent(alice, "A1", gid)
	base := map[string]any{"groupId": gid, "name": "整理记忆", "prompt": "用 memory_list 看一遍，删掉过时的"}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for kk, vv := range base {
			m[kk] = vv
		}
		m[k] = v
		return m
	}
	if r := alice.do("POST", "/agents/"+a1.id+"/schedules", base); r.status != 400 {
		t.Fatalf("no time: %d", r.status)
	}
	if r := alice.do("POST", "/agents/"+a1.id+"/schedules", with("everyMin", 5)); r.status != 400 {
		t.Fatalf("too often: %d", r.status)
	}
	if r := alice.do("POST", "/agents/"+a1.id+"/schedules", with("at", "25:00")); r.status != 400 {
		t.Fatalf("bad time: %d", r.status)
	}
	if r := bob.do("POST", "/agents/"+a1.id+"/schedules", with("at", "02:00")); r.status != 404 {
		t.Fatalf("not owner: %d", r.status)
	}
	sc := alice.ok("POST", "/agents/"+a1.id+"/schedules", with("at", "02:00"))["schedule"].(map[string]any)
	next := time.UnixMilli(int64(sc["nextAt"].(float64))).In(e.s.loc)
	if next.Hour() != 2 || next.Minute() != 0 || !next.After(time.Now()) {
		t.Fatalf("next: %v", next)
	}
	// Due: one message addressed to A1, a commander wake, next_at moves a day on; a second pass does nothing.
	e.s.db.W.Exec(`UPDATE agent_schedules SET next_at=? WHERE id=?`, now()-1000, sc["id"])
	e.s.fireSchedules()
	last := lastMessage(t, alice, gid)
	if !strings.Contains(last["text"].(string), "定时任务「整理记忆」") || strs(last["mentions"])[0] != a1.id || last["meta"].(map[string]any)["type"] != "schedule" {
		t.Fatalf("message: %v", last)
	}
	n := alice.ok("GET", "/groups/"+gid, nil)["group"].(map[string]any)["lastSeq"]
	e.s.fireSchedules()
	if alice.ok("GET", "/groups/"+gid, nil)["group"].(map[string]any)["lastSeq"] != n {
		t.Fatal("fired twice")
	}
	time.Sleep(150 * time.Millisecond)
	if rt := a1.ok("POST", "/run-tokens", map[string]any{"groupId": gid}); rt["commander"] != true {
		t.Fatalf("not commander: %v", rt)
	}
	got := alice.ok("GET", "/agents/"+a1.id+"/schedules", nil)["schedules"].([]any)[0].(map[string]any)
	if got["lastAt"] == nil || got["nextAt"].(float64) <= float64(now()) {
		t.Fatalf("after fire: %v", got)
	}
	// Disable, switch to an interval, run now, delete.
	alice.ok("PATCH", "/schedules/"+sc["id"].(string), map[string]any{"enabled": false, "everyMin": 60})
	alice.ok("POST", "/schedules/"+sc["id"].(string)+"/run", nil)
	if !strings.Contains(lastMessage(t, alice, gid)["text"].(string), "整理记忆") {
		t.Fatal("run now didn't post")
	}
	alice.ok("DELETE", "/schedules/"+sc["id"].(string), nil)
	if l := alice.ok("GET", "/agents/"+a1.id+"/schedules", nil)["schedules"].([]any); len(l) != 0 {
		t.Fatalf("not deleted: %v", l)
	}
}
