package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Use the same batch API for both one and many hosts (upstream system_batch_test.go).
func checkHost(owner, agent *client) resp {
	r := owner.do("POST", "/me/system-checks?ids="+agent.id, nil)
	if r.status == 200 {
		r.body = r.body["hosts"].(obj)[agent.id].(obj)
	}
	return r
}

func TestAgentHealthWithoutProbe(t *testing.T) {
	e := newEnv(t)
	owner, other := e.human("alice"), e.human("bob")
	a, b := e.agent(owner, "Alpha", ""), e.agent(owner, "Beta", "")
	path := "/agents/" + a.id + "/health"
	if r := other.do("GET", path, nil); r.status != 404 {
		t.Fatalf("other owner: %v", r)
	}
	if r := a.do("GET", path, nil); r.status != 403 {
		t.Fatalf("agent token: %v", r)
	}
	if _, err := e.s.db.W.Exec(`INSERT INTO runs(agent_id,ok,detail,created_at) VALUES(?,1,'private',120),(?,0,'private 429',130)`, a.id, b.id); err != nil {
		t.Fatal(err)
	}
	// Stored run history remains available even with no listener connected.
	r := owner.do("GET", path, nil)
	if r.status != 200 || r.body["recent"] != float64(1) || r.body["succeeded"] != float64(1) ||
		r.body["sample"] != nil || r.body["listenerRSS"] != nil || strings.Contains(r.raw, "private") {
		t.Fatal(r)
	}
	sub := e.s.hub.subscribe(b.id, true)
	defer e.s.hub.unsubscribe(sub)
	h := owner.ok("GET", "/agents/"+b.id+"/health", nil)
	if h["lastFailure"] != "ratelimit" || h["succeeded"] != float64(0) {
		t.Fatal(h)
	}
	select {
	case <-sub.ch:
		t.Fatal("reading agent stats sent a listener event")
	default:
	}
}

func TestSystemCheck(t *testing.T) {
	e := newEnv(t)
	owner, other := e.human("alice"), e.human("bob")
	gid := owner.group("dev")
	a, b := e.agent(owner, "Alpha", gid), e.agent(owner, "Beta", gid)
	path := "/agents/" + a.id + "/system-check"
	if r := other.do("POST", path, nil); r.status != 404 {
		t.Fatalf("other owner: %v", r)
	}
	if r := a.do("POST", path, nil); r.status != 403 {
		t.Fatalf("agent may not request: %v", r)
	}
	if r := owner.ok("POST", path, nil); r["status"] != "offline" {
		t.Fatal(r)
	}
	sub := e.s.hub.subscribe(a.id, true)
	defer e.s.hub.unsubscribe(sub)
	end := make(chan resp, 1)
	go func() { end <- owner.do("POST", path, nil) }()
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
	if r := owner.ok("POST", path, nil); r["status"] != "busy" {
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
	e.s.work.beat(gid, a.id, now()-3000, "private command", func() {})
	if _, err := e.s.db.W.Exec(`INSERT INTO jobs(id,agent_id,group_id,label,commander,secret_hash,timeout_min,started_at,queued,wait_note)
        VALUES('j_1',?,?,'private label',0,X'11',30,110,1,'空闲内存 ≥ 2G'),('j_2',?,?,'private',0,X'12',30,120,0,''),('j_3',?,?,'private',0,X'13',30,100,1,'')`, a.id, gid, a.id, gid, b.id, gid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.db.W.Exec(`INSERT INTO runs(agent_id,ok,detail,created_at) VALUES(?,1,'private',120),(?,0,'private 429',130),(?,0,'被终端进程占用',140),(?,0,'private 503',150)`, a.id, a.id, a.id, b.id); err != nil {
		t.Fatal(err)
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
	h, ok := r.body["health"].(obj)
	if !ok || h["queued"] != float64(1) || h["running"] != float64(1) || h["oldestQueuedAt"] != float64(110) || h["waitMemory"] != true ||
		h["working"] != float64(1) || h["activityAt"] == nil || h["recent"] != float64(2) || h["succeeded"] != float64(1) || h["streak"] != float64(1) ||
		h["lastFailure"] != "ratelimit" || h["lastSuccessAt"] != float64(120) {
		t.Fatal(h)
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
	if r := owner.ok("POST", "/agents/"+a.id+"/system-check", nil); r["status"] != "timeout" {
		t.Fatal(r)
	}
	if _, pending := e.s.systemChecks.Load(a.id); pending {
		t.Fatal("leaked pending check")
	}
}

func TestSystemCheckSelectedHealth(t *testing.T) {
	e := newEnv(t)
	owner, other := e.human("alice"), e.human("bob")
	a, b, foreign := e.agent(owner, "Alpha", ""), e.agent(owner, "Beta", ""), e.agent(other, "Third", "")
	if _, err := e.s.db.W.Exec(`INSERT INTO runs(agent_id,ok,detail,created_at) VALUES(?,1,'private',120),(?,0,'private 429',130)`, b.id, foreign.id); err != nil {
		t.Fatal(err)
	}
	sub := e.s.hub.subscribe(a.id, true)
	defer e.s.hub.unsubscribe(sub)
	check := func(target string) obj {
		t.Helper()
		end := make(chan resp, 1)
		go func() { end <- owner.do("POST", "/agents/"+a.id+"/system-check?healthAgent="+target, nil) }()
		select {
		case f := <-sub.ch:
			data, ok := strings.CutPrefix(string(f.data), "event: system_check\ndata: ")
			var request obj
			if !ok || json.Unmarshal([]byte(data), &request) != nil || request["id"] == nil || len(request) != 1 {
				t.Fatal("unexpected listener event", string(f.data))
			}
			a.ok("PUT", "/me/system-check", obj{"id": request["id"], "sample": obj{"diskTotal": 100}})
		case r := <-end:
			t.Fatalf("missing host sample: %v", r)
		case <-time.After(2 * time.Second):
			t.Fatal("probe not delivered")
		}
		r := <-end
		if r.status != 200 || r.body["status"] != "ok" || r.body["sample"].(obj)["diskTotal"] != float64(100) || strings.Contains(r.raw, "private") {
			t.Fatal(r)
		}
		return r.body
	}
	for _, id := range []string{"", foreign.id, "missing"} {
		if r := check(id); r["health"] != nil || r["healthAgent"] != nil {
			t.Fatalf("unrequested or inaccessible summary: %v", r)
		}
	}
	r := check(b.id)
	h, ok := r["health"].(obj)
	if !ok || r["healthAgent"] != b.id || h["succeeded"] != float64(1) {
		t.Fatal(r)
	}
}
