package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"pichat/internal/store"
)

func TestSystemHistory(t *testing.T) {
	e := newEnv(t)
	owner, other := e.human("amy"), e.human("ben")
	a, b, c := e.agent(owner, "Alpha", ""), e.agent(owner, "Bravo", ""), e.agent(other, "Charlie", "")
	for _, x := range []*client{a, b, c} {
		x.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "linux"})
	}
	path := "/agents/" + a.id + "/system-history?range=1h"
	if other.do("GET", path, nil).status != 404 || a.do("GET", path, nil).status != 403 {
		t.Fatal("history not private")
	}
	if owner.do("GET", "/agents/"+a.id+"/system-history?range=99d", nil).status != 400 {
		t.Fatal("unknown range")
	}
	const prefs = "/me/system-monitor"
	if a.do("PUT", prefs, obj{"enabled": true}).status != 403 || owner.do("PUT", prefs, nil).status != 400 {
		t.Fatal("invalid setting accepted")
	}
	if owner.ok("GET", path, nil)["enabled"] != false {
		t.Fatal("not opt-in")
	}
	sample := systemSample{DiskTotal: 100, DiskAvailable: 25, MemTotal: 400, MemAvailable: 0, ListenerRSS: 299}
	at := now() - 300000
	save := func(id string, stamp int64) {
		t.Helper()
		if err := e.s.saveSystemPoint(monitorHost{owner.id, "linux"}, id, stamp, sample); err != nil {
			t.Fatal(err)
		}
	}
	save(a.id, at-30000)
	owner.ok("PUT", prefs, obj{"enabled": true})
	save(a.id, at)
	save(a.id, at+60000)
	save(b.id, at+120000)
	save(c.id, at+180000)
	save(a.id, at-8*86400000)
	r := owner.do("GET", path, nil)
	rows := r.body["points"].([]any)
	if r.status != 200 || len(rows) != 3 || r.body["enabled"] != true || strings.Contains(r.raw, "listenerRSS") {
		t.Fatal(r)
	}
	if p := rows[0].(obj); p["cpu"] != nil || p["memory"] != float64(100) || p["disk"] != float64(75) || p["source"] != a.id {
		t.Fatal(p)
	}
	if rows[2].(obj)["source"] != b.id {
		t.Fatal("host history did not follow source")
	}
	if len(other.ok("GET", "/agents/"+c.id+"/system-history", nil)["points"].([]any)) != 0 {
		t.Fatal("host shared across accounts")
	}
	b.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "windows"})
	if len(owner.ok("GET", "/agents/"+b.id+"/system-history", nil)["points"].([]any)) != 0 {
		t.Fatal("mixed hosts")
	}
	owner.ok("PUT", prefs, obj{"enabled": false})
	save(a.id, now())
	e.s.cleanup()
	var n int
	if err := e.s.db.R.QueryRow("SELECT count(*) FROM system_history").Scan(&n); err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestSystemMonitorPerHost(t *testing.T) {
	e := newEnv(t)
	owner := e.human("amy")
	a, b := e.agent(owner, "Alpha", ""), e.agent(owner, "Beta", "")
	for _, x := range []*client{a, b} {
		x.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "one"})
	}
	sub, sub2 := e.s.hub.subscribe(a.id, true), e.s.hub.subscribe(b.id, true)
	defer e.s.hub.unsubscribe(sub)
	defer e.s.hub.unsubscribe(sub2)
	e.s.collectSystemHistory(context.Background())
	owner.ok("PUT", "/me/system-monitor", obj{"enabled": true})
	done := make(chan struct{})
	go func() { e.s.collectSystemHistory(context.Background()); close(done) }()
	var f frame
	who := a
	select {
	case f = <-sub.ch:
	case f = <-sub2.ch:
		who = b
	case <-time.After(time.Second):
		t.Fatal("no scheduled probe")
	}
	var req obj
	if json.Unmarshal([]byte(strings.TrimPrefix(string(f.data), "event: system_check\ndata: ")), &req) != nil || len(req) != 1 {
		t.Fatal("unexpected event", string(f.data))
	}
	if r := who.ok("PUT", "/me/system-check", obj{"id": req["id"], "sample": obj{"cpuPct": 0, "diskTotal": 20}}); r["accepted"] != true {
		t.Fatal(r)
	}
	<-done
	e.s.collectSystemHistory(context.Background())
	if len(sub.ch)+len(sub2.ch) != 0 {
		t.Fatal("duplicate host probes")
	}
	e.s.hub.unsubscribe(sub)
	e.s.hub.unsubscribe(sub2)
	if r := owner.ok("GET", "/agents/"+a.id+"/system-history", nil); len(r["points"].([]any)) != 1 {
		t.Fatal(r)
	}
}

func TestHistoryRollupAndReopen(t *testing.T) {
	e := newEnv(t)
	owner := e.human("owner")
	a := e.agent(owner, "Alpha", "")
	a.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "office"})
	path := "/agents/" + a.id + "/system-history?range=7d"
	owner.ok("PUT", "/me/system-monitor", obj{"enabled": true})
	at := now()
	save := func(at int64, cpu float64) {
		t.Helper()
		if err := e.s.saveSystemPoint(monitorHost{owner.id, "office"}, a.id, at, systemSample{CPUPct: &cpu}); err != nil {
			t.Fatal(err)
		}
	}
	save(at-120000, 88)
	save(at-60000, 20)
	if r := owner.ok("GET", path, nil); r["stepMs"] != float64(0) || len(r["points"].([]any)) != 2 {
		t.Fatal("short history was collapsed", r)
	}
	start := (at/1800000 - 80) * 1800000
	save(start, 10)
	save(start+60000, 97)
	save(start+120000, 30)
	save(start+300000, 13)
	save(start+300001, 11)
	r := owner.ok("GET", path, nil)
	rows := r["points"].([]any)
	if r["stepMs"] != float64(1800000) || rows[0].(obj)["cpu"] != float64(97) || rows[1].(obj)["cpu"] != float64(11) {
		t.Fatal("lost peak or gap", r)
	}
	// Close the original server and its writer before reopening this data dir.
	e.ts.Close()
	e.s.Close()
	if err := e.s.db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(e.s.cfg.Data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.R.QueryRow("SELECT COUNT(*) FROM system_history h JOIN system_monitors m ON m.owner_id=h.owner_id").Scan(&n); err != nil || n != 6 {
		t.Fatal(n, err)
	}
}

// A browser addressing any member of a host must observe the same live
// reading and timestamp as the scheduler. Only the expanded health row varies.
func TestSystemMonitorSharedReading(t *testing.T) {
	e := newEnv(t)
	owner := e.human("owner")
	a, b := e.agent(owner, "Alpha", ""), e.agent(owner, "Beta", "")
	for _, x := range []*client{a, b} {
		x.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "laptop"})
	}
	owner.ok("PUT", "/me/system-monitor", obj{"enabled": true})
	// A previous successful sample pins Beta even when Alpha is addressed.
	if err := e.s.saveSystemPoint(monitorHost{owner.id, "laptop"}, b.id, now()-60000, systemSample{DiskTotal: 100}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.db.W.Exec("INSERT INTO runs(agent_id,ok,detail,created_at) VALUES(?,1,'ok',123)", a.id); err != nil {
		t.Fatal(err)
	}
	sa, sb := e.s.hub.subscribe(a.id, true), e.s.hub.subscribe(b.id, true)
	defer e.s.hub.unsubscribe(sa)
	defer e.s.hub.unsubscribe(sb)
	path := func(x *client) string { return "/agents/" + x.id + "/system-check" }
	respond := func(want *client) {
		t.Helper()
		var who *client
		var f frame
		select {
		case f = <-sa.ch:
			who = a
		case f = <-sb.ch:
			who = b
		case <-time.After(time.Second):
			t.Fatal("missing live probe")
		}
		var req obj
		if err := json.Unmarshal([]byte(strings.TrimPrefix(string(f.data), "event: system_check\ndata: ")), &req); err != nil {
			t.Fatal(err)
		}
		if r := who.ok("PUT", "/me/system-check", obj{"id": req["id"], "sample": obj{"cpuPct": 22, "diskTotal": 100, "listenerRSS": 42}}); r["accepted"] != true {
			t.Fatal(r)
		}
		if who != want {
			t.Fatalf("request changed host sampler, got %s want %s", who.id, want.id)
		}
	}
	r1, r2 := make(chan resp, 1), make(chan resp, 1)
	go func() { r1 <- owner.do("POST", path(a), nil) }()
	respond(b)
	first := (<-r1).body
	if first["source"] != b.id || first["healthAgent"] != a.id || first["health"].(obj)["succeeded"] != float64(1) {
		t.Fatal(first)
	}
	go func() { r2 <- owner.do("POST", path(b), nil) }()
	select {
	case result := <-r2:
		second := result.body
		if second["sampledAt"] != first["sampledAt"] || second["source"] != b.id || second["health"].(obj)["succeeded"] != float64(0) {
			t.Fatal(second)
		}
	case <-time.After(time.Second):
		t.Fatal("second window did not reuse reading")
	}
	e.s.collectSystemHistory(context.Background())
	if len(sa.ch)+len(sb.ch) != 0 {
		t.Fatal("duplicate listener probe")
	}
	// Disconnecting the current source must invalidate its cache immediately.
	e.s.hub.unsubscribe(sb)
	go func() { r1 <- owner.do("POST", path(b)+"?healthAgent=", nil) }()
	respond(a)
	if next := (<-r1).body; next["source"] != a.id || next["health"] != nil {
		t.Fatal(next)
	}
}

func TestSystemMonitorConcurrentWindows(t *testing.T) {
	e := newEnv(t)
	owner := e.human("owner")
	a, b := e.agent(owner, "Alpha", ""), e.agent(owner, "Beta", "")
	for _, x := range []*client{a, b} {
		x.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "workstation"})
	}
	owner.ok("PUT", "/me/system-monitor", obj{"enabled": true})
	sa, sb := e.s.hub.subscribe(a.id, true), e.s.hub.subscribe(b.id, true)
	defer e.s.hub.unsubscribe(sa)
	defer e.s.hub.unsubscribe(sb)
	done := make(chan struct{})
	go func() { e.s.collectSystemHistory(context.Background()); close(done) }()
	var f frame
	var who *client
	select {
	case f = <-sa.ch:
		who = a
	case f = <-sb.ch:
		who = b
	case <-time.After(time.Second):
		t.Fatal("no scheduled probe")
	}
	out := make(chan resp, 2)
	for _, x := range []*client{a, b} {
		go func() { out <- owner.do("POST", "/agents/"+x.id+"/system-check?healthAgent=", nil) }()
	}
	select {
	case r := <-out:
		t.Fatalf("did not await shared sample: %s", r.raw)
	case <-sa.ch:
		t.Fatal("second probe to Alpha")
	case <-sb.ch:
		t.Fatal("second probe to Beta")
	case <-time.After(80 * time.Millisecond):
	}
	var req obj
	if err := json.Unmarshal([]byte(strings.TrimPrefix(string(f.data), "event: system_check\ndata: ")), &req); err != nil {
		t.Fatal(err)
	}
	who.ok("PUT", "/me/system-check", obj{"id": req["id"], "sample": obj{"diskTotal": 10}})
	<-done
	p, q := (<-out).body, (<-out).body
	if p["source"] != who.id || q["source"] != who.id || p["sampledAt"] != q["sampledAt"] || p["sampledAt"] == nil {
		t.Fatal(p, q)
	}
	if r := owner.ok("GET", "/agents/"+a.id+"/system-history", nil); len(r["points"].([]any)) != 1 {
		t.Fatal(r)
	}
}

func TestSystemMonitorCacheIsolation(t *testing.T) {
	e := newEnv(t)
	owner, other := e.human("amy"), e.human("ben")
	a, b := e.agent(owner, "Alpha", ""), e.agent(other, "Beta", "")
	for _, x := range []*client{a, b} {
		x.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "office"})
	}
	sa, sb := e.s.hub.subscribe(a.id, true), e.s.hub.subscribe(b.id, true)
	defer e.s.hub.unsubscribe(sa)
	defer e.s.hub.unsubscribe(sb)
	for _, pair := range []struct {
		user, agent *client
		ch          <-chan frame
	}{{owner, a, sa.ch}, {other, b, sb.ch}} {
		out := make(chan resp, 1)
		go func() { out <- pair.user.do("POST", "/agents/"+pair.agent.id+"/system-check", nil) }()
		select {
		case f := <-pair.ch:
			var req obj
			if err := json.Unmarshal([]byte(strings.TrimPrefix(string(f.data), "event: system_check\ndata: ")), &req); err != nil {
				t.Fatal(err)
			}
			pair.agent.ok("PUT", "/me/system-check", obj{"id": req["id"], "sample": obj{"diskTotal": 10}})
			if r := (<-out).body; r["source"] != pair.agent.id {
				t.Fatal(r)
			}
		case r := <-out:
			t.Fatal("used another account's host reading", r)
		case <-time.After(time.Second):
			t.Fatal("no independent probe")
		}
	}
	// Moving the source must not make a late reply appear on its new machine.
	owner.ok("PUT", "/me/system-monitor", obj{"enabled": true})
	a.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "new-host"})
	if err := e.s.saveSystemPoint(monitorHost{owner.id, "office"}, a.id, now(), systemSample{DiskTotal: 42}); err != nil {
		t.Fatal(err)
	}
	if r := owner.ok("GET", "/agents/"+a.id+"/system-history", nil); len(r["points"].([]any)) != 0 {
		t.Fatal(r)
	}
}

func TestHistoryRollupStats(t *testing.T) {
	zero, high, low := 0., 80., 10.
	raw := []historyPoint{
		{At: 240000, CPU: &low, Disk: &high},
		{At: 180000, CPU: &high, Memory: &high},
		{At: 120000, CPU: &zero, Disk: &low},
		{At: 10000, CPU: &high},
	}
	var rows []historyPoint
	for _, p := range raw {
		rows = appendHistory(rows, p, 300000)
	}
	if len(rows) != 2 || *rows[0].CPU != high || rows[0].From != 120000 {
		t.Fatal("lost peak or gap", rows)
	}
	b, _ := json.Marshal(rows[0])
	var r struct {
		Stats map[string]struct {
			Min, Sum float64
			N        int
		}
	}
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	c, m, d := r.Stats["cpu"], r.Stats["memory"], r.Stats["disk"]
	if c.N != 3 || c.Min != 0 || c.Sum != 90 || m.N != 1 || m.Min != high || d.N != 2 || d.Min != low || d.Sum != 90 {
		t.Fatalf("invalid independent metric totals %s", b)
	}
	b, _ = json.Marshal(appendHistory(nil, raw[0], 0))
	if strings.Contains(string(b), "stats") {
		t.Fatalf("raw readings should stay compact %s", b)
	}
}
