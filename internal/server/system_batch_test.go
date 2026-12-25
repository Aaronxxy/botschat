package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSystemBatch(t *testing.T) {
	e := newEnv(t)
	owner, other := e.human("Ava"), e.human("Bob")
	a, b, c, d, foreign := e.agent(owner, "A", ""), e.agent(owner, "B", ""), e.agent(owner, "C", ""), e.agent(owner, "D", ""), e.agent(other, "F", "")
	for _, x := range []*client{a, b, foreign} {
		x.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "one"})
	}
	c.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "two"})
	d.ok("PUT", "/me/runtime", obj{"state": "idle", "host": "three"})
	ids := strings.Join([]string{a.id, b.id, c.id, d.id}, ",")
	const live = "/me/system-checks?ids="
	const history = "/me/system-history?ids="
	for _, route := range []struct{ method, path string }{{"POST", live}, {"GET", history}} {
		if r := owner.do(route.method, route.path+a.id+","+foreign.id, nil); r.status != 404 {
			t.Fatal("foreign", r)
		}
		if r := a.do(route.method, route.path+a.id, nil); r.status != 403 {
			t.Fatal("agent", r)
		}
		if r := owner.do(route.method, route.path+strings.Repeat(a.id+",", 12)+a.id, nil); r.status != 400 {
			t.Fatal("unbounded", r)
		}
		if r := owner.do(route.method, route.path, nil); r.status != 400 {
			t.Fatal("empty", r)
		}
	}
	if r := owner.do("GET", history+ids+"&range=2d", nil); r.status != 400 {
		t.Fatal("range", r)
	}
	owner.ok("PUT", "/me/system-monitor", obj{"enabled": true})
	subs := []*client{a, b, c, foreign}
	events := make(chan *client, 10)
	stop := make(chan struct{})
	defer close(stop)
	for _, x := range subs {
		sub := e.s.hub.subscribe(x.id, true)
		defer e.s.hub.unsubscribe(sub)
		go func() {
			for {
				select {
				case <-stop:
					return
				case f, ok := <-sub.ch:
					if !ok {
						return
					}
					var req obj
					if json.Unmarshal([]byte(strings.TrimPrefix(string(f.data), "event: system_check\ndata: ")), &req) != nil {
						continue
					}
					events <- x
					cpu := 10
					if x == c {
						cpu = 80
					}
					x.do("PUT", "/me/system-check", obj{"id": req["id"], "sample": obj{"cpuPct": cpu, "diskTotal": 100, "memTotal": 200, "listenerRSS": 77}})
				}
			}
		}()
	}
	res := owner.do("POST", live+ids, nil)
	if res.status != 200 || res.body["enabled"] != true || strings.Contains(res.raw, "listenerRSS") || strings.Contains(res.raw, "health") {
		t.Fatal(res)
	}
	readings := res.body["hosts"].(obj)
	ra, rb, rc, rd := readings[a.id].(obj), readings[b.id].(obj), readings[c.id].(obj), readings[d.id].(obj)
	if len(events) != 2 || ra["source"] != rb["source"] || ra["sampledAt"] != rb["sampledAt"] || ra["sample"].(obj)["cpuPct"] != float64(10) || rc["sample"].(obj)["cpuPct"] != float64(80) || rd["status"] != "offline" {
		t.Fatal(readings, len(events))
	}
	h := owner.ok("GET", history+ids+"&range=7d", nil)
	rows := h["hosts"].(obj)
	if len(rows) != 4 || len(rows[a.id].(obj)["points"].([]any)) != 1 || len(rows[d.id].(obj)["points"].([]any)) != 0 || h["enabled"] != true {
		t.Fatal(h)
	}
	// Simulate an existing scheduled reading. Opening the dashboard reuses it,
	// whereas an explicitly requested fast refresh can take a new sample.
	key := monitorHost{owner.id, "two"}
	cached, ok := e.s.hostChecks.Load(key)
	if !ok {
		t.Fatal("no shared cache")
	}
	previous := cached.(*hostCheck)
	<-previous.done
	older := &hostCheck{done: make(chan struct{}), result: previous.result}
	older.result.at = now() - 45*time.Second.Milliseconds()
	close(older.done)
	e.s.hostChecks.Store(key, older)
	owner.ok("POST", live+ids, nil)
	if len(events) != 2 {
		t.Fatal("extra probes on background mode", len(events))
	}
	owner.ok("POST", live+ids+"&fast=1", nil)
	if len(events) != 3 {
		t.Fatal("fast mode", len(events))
	}
	for len(events) > 0 {
		if x := <-events; x == foreign {
			t.Fatal("foreign host probed")
		}
	}
}
