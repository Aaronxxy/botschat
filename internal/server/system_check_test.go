package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Use the same batch API for both one and many hosts.
func checkHost(owner, agent *client) resp {
	r := owner.do("POST", "/me/system-checks?ids="+agent.id, nil)
	if r.status == 200 {
		r.body = r.body["hosts"].(obj)[agent.id].(obj)
	}
	return r
}

func TestSystemCheck(t *testing.T) {
	e := newEnv(t)
	owner, other := e.human("alice"), e.human("bob")
	gid := owner.group("dev")
	a, b := e.agent(owner, "Alpha", gid), e.agent(owner, "Beta", gid)
	path := "/me/system-checks?ids=" + a.id
	if r := other.do("POST", path, nil); r.status != 404 {
		t.Fatalf("other owner: %v", r)
	}
	if r := a.do("POST", path, nil); r.status != 403 {
		t.Fatalf("agent may not request: %v", r)
	}
	if r := checkHost(owner, a).body; r["status"] != "offline" {
		t.Fatal(r)
	}
	sub := e.s.hub.subscribe(a.id, true)
	defer e.s.hub.unsubscribe(sub)
	end := make(chan resp, 1)
	go func() { end <- checkHost(owner, a) }()
	var req struct{ ID string }
	select {
	case f := <-sub.ch:
		data, ok := strings.CutPrefix(string(f.data), "event: system_check\ndata: ")
		if !ok || json.Unmarshal([]byte(data), &req) != nil || req.ID == "" {
			t.Fatal(string(f.data))
		}
	case r := <-end:
		t.Fatalf("no probe: %v", r)
	case <-time.After(2 * time.Second):
		t.Fatal("probe not delivered")
	}
	if r := checkHost(owner, a).body; r["status"] != "busy" {
		t.Fatal(r)
	}
	const reply = "/me/system-check"
	valid := obj{"id": req.ID, "sample": obj{"cpuPct": 0, "cpuCores": 6, "quota": true, "memTotal": 123, "memAvailable": 17, "secret": "private path",
		"pidsCurrent": 105, "pidsMax": 100, "pidsDenied": 0, "oomKills": 1, "cpuWindowMs": 15020, "eventWindowMs": 15020,
		"psiCpu": 1.45, "psiGroup": true, "psiMemory": 0, "throttledPct": 2, "inodeTotal": 300, "inodeFree": 0}}
	if r := owner.do("PUT", reply, valid); r.status != 403 {
		t.Fatalf("owner may not report: %v", r)
	}
	if r := runToken(t, e, a, gid, "full").do("PUT", reply, valid); r.status != 403 {
		t.Fatal("run token accepted", r)
	}
	for _, m := range []obj{{"cpuPct": 101}, {"memTotal": 1, "memAvailable": 2}, {"diskTotal": 1, "diskAvailable": 2}, {"inodeTotal": 10, "inodeFree": 11}, {"psiCpu": 110}, {"psiIO": -1}, {"throttledPct": 120}} {
		if r := a.ok("PUT", reply, obj{"id": req.ID, "sample": m}); r["accepted"] != false {
			t.Fatal(r)
		}
	}
	if r := b.ok("PUT", reply, valid); r["accepted"] != false {
		t.Fatal(r)
	}
	if r := a.ok("PUT", reply, obj{"id": "stale", "sample": obj{}}); r["accepted"] != false {
		t.Fatal(r)
	}
	if r := a.ok("PUT", reply, valid); r["accepted"] != true {
		t.Fatal(r)
	}
	r := <-end
	if r.status != 200 || r.body["status"] != "ok" || strings.Contains(r.raw, "private") {
		t.Fatal(r)
	}
	sample := r.body["sample"].(map[string]any)
	if sample["cpuPct"] != float64(0) || sample["memAvailable"] != float64(17) || sample["diskTotal"] != nil {
		t.Fatal(sample)
	}
	for k, want := range valid["sample"].(obj) {
		if k != "secret" && fmt.Sprint(sample[k]) != fmt.Sprint(want) {
			t.Errorf("lost %s: %v", k, sample)
		}
	}
	if r := a.ok("PUT", reply, valid); r["accepted"] != false {
		t.Fatal(r)
	}
}

// An old listener ignores the event. The request must expire, and a late
// report cannot be seen by an owner who opens the panel later.
func TestSystemCheckExpires(t *testing.T) {
	e := newEnv(t)
	owner := e.human("alice")
	a := e.agent(owner, "Alpha", "")
	sub := e.s.hub.subscribe(a.id, true)
	defer e.s.hub.unsubscribe(sub)
	if r := checkHost(owner, a).body; r["status"] != "timeout" {
		t.Fatal(r)
	}
	// The batch may return just before its worker observes cancellation.
	deadline := time.Now().Add(time.Second)
	for {
		if _, pending := e.s.systemChecks.Load(a.id); !pending {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("leaked pending check")
		}
		time.Sleep(time.Millisecond)
	}
	if r := a.ok("PUT", "/me/system-check", obj{"id": "sc_expired", "sample": obj{}}); r["accepted"] != false {
		t.Fatal("accepted expired sample")
	}
}
