package server

import (
	"strings"
	"testing"
)

func TestSharedModelCircuit(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	a, b := e.agent(u, "A", ""), e.agent(u, "B", "")
	other := e.agent(e.human("bob"), "C", "")
	route := strings.Repeat("1", 32)
	call := func(ag *client, action, lease string) obj {
		return ag.ok("POST", "/model-route", obj{"route": route, "action": action, "lease": lease, "reason": "exhausted"})
	}
	if v := call(a, "check", ""); v["allow"] != true || v["lease"] != nil {
		t.Fatal(v)
	}
	first := call(a, "fail", "")
	if first["announce"] != true || first["waitMs"] != float64(90000) {
		t.Fatal(first)
	}
	if v := call(b, "fail", ""); v["announce"] == true || v["allow"] != false {
		t.Fatal(v)
	}

	dm, err := e.s.ensureOwnerDM(a.id)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		a.ok("POST", "/runs", obj{"groupId": dm, "ok": false, "detail": "已暂停故障线路并保留任务。HTTP 503"})
	}
	if n := countSystem(t, u, dm, "模型线路暂不可用"); n != 1 || countSystem(t, u, dm, "连续 3 次") != 0 {
		t.Fatal(n)
	}
	if v := call(other, "check", ""); v["allow"] != true {
		t.Fatal("other owner blocked", v)
	}
	if v := call(b, "success", ""); v["allow"] != false {
		t.Fatal("stale response cleared cooldown")
	}
	expire := func() {
		if _, err := e.s.db.W.Exec(`UPDATE model_circuits SET probe_at=0,lease_until=0`); err != nil {
			t.Fatal(err)
		}
	}
	expire()
	ch := make(chan obj, 2)
	for _, ag := range []*client{a, b} {
		go func() { ch <- call(ag, "check", "") }()
	}
	v, w := <-ch, <-ch
	if v["allow"] == w["allow"] {
		t.Fatal("expected one recovery probe", v, w)
	}
	if v["allow"] != true {
		v = w
	}
	lease := v["lease"].(string)
	if r := call(a, "renew", lease); r["allow"] != true {
		t.Fatal(r)
	}
	if r := call(b, "fail", lease); r["announce"] == true || r["waitMs"] != float64(180000) {
		t.Fatal(r)
	}
	expire()
	next := call(b, "check", "")["lease"].(string)
	if r := call(a, "success", lease); r["allow"] != false {
		t.Fatal(r)
	}
	if r := call(b, "success", next); r["recovered"] != true {
		t.Fatal(r)
	}
	if r := call(a, "check", ""); r["allow"] != true || r["lease"] != nil {
		t.Fatal(r)
	}
	if r := call(b, "fail", next); r["allow"] != true {
		t.Fatal("stale probe reopened circuit", r)
	}
}
func TestRoutingIsAnOwnerPreference(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	a := e.agent(u, "A", "")
	endpoint := "/agents/" + a.id
	pref := obj{"routineEffort": "low", "complexEffort": "high", "briefModel": "quick", "pool": "local-a", "fallbackModel": "alt::other"}
	for _, r := range []obj{{"fallbackModel": "implicit"}, {"complexEffort": "maybe"}, {"briefModel": "../../a::b"}, {"routineModel": "a::b::c"}, {"pool": "not valid*"}} {
		if got := u.do("PATCH", endpoint, obj{"routing": r}); got.status != 400 {
			t.Fatal(got)
		}
	}
	if r := a.do("PATCH", endpoint, obj{"routing": pref}); r.status == 200 {
		t.Fatal("listener changed its own approval")
	}
	u.ok("PATCH", endpoint, obj{"routing": pref})
	if v := a.ok("GET", "/me", nil)["routing"].(obj); v["routineEffort"] != "low" || v["fallbackModel"] != "alt::other" {
		t.Fatal(v)
	}
	u.ok("PATCH", endpoint, obj{"runAgent": "codex"})
	if v := a.ok("GET", "/me", nil)["routing"].(obj); len(v) != 0 {
		t.Fatal("CLI change must clear model-specific choices", v)
	}
}
