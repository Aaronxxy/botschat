package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"
)

// Many agents in an organisation reading their inbox at the same moment (listeners poll on the
// same 10-minute tick) must not exhaust the read pool: no query may run while a cursor is open.
func TestInboxNoPoolDeadlock(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	org := alice.ok("POST", "/orgs", map[string]any{"name": "o"})["org"].(map[string]any)
	boss := e.agent(alice, "Boss", gid)
	alice.ok("PUT", "/agents/"+boss.id+"/org", map[string]any{"orgId": org["id"]})
	var ags []*client
	for i := 0; i < 8; i++ {
		a := e.agent(alice, fmt.Sprintf("A%d", i), gid)
		alice.ok("PUT", "/agents/"+a.id+"/org", map[string]any{"bossId": boss.id})
		ags = append(ags, a)
	}
	// Unread agent @s between them, so every inbox walks held mentions.
	for i, a := range ags {
		a.send(gid, map[string]any{"text": fmt.Sprintf("@A%d 看一下", (i+1)%len(ags)), "ignoreNew": true})
	}
	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		for round := 0; round < 3; round++ {
			for _, a := range append(ags, boss) {
				wg.Add(1)
				go func(c *client) { defer wg.Done(); c.do("GET", "/inbox", nil) }(a)
			}
		}
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("concurrent inbox reads deadlocked the read pool")
	}
}

// The group list and the agents page, loaded by many clients at once, must not deadlock either.
func TestListsNoPoolDeadlock(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	boss := e.agent(alice, "Boss", "")
	var gids []string
	for i := 0; i < 6; i++ {
		gids = append(gids, alice.group(fmt.Sprintf("g%d", i)))
	}
	for i := 0; i < 6; i++ {
		a := e.agent(alice, fmt.Sprintf("A%d", i), gids[i])
		alice.ok("POST", "/groups/"+gids[i]+"/members", map[string]any{"agentId": boss.id})
		alice.ok("PUT", "/agents/"+a.id+"/org", map[string]any{"bossId": boss.id})
	}
	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			wg.Add(3)
			go func() { defer wg.Done(); alice.do("GET", "/groups", nil) }()
			go func() { defer wg.Done(); alice.do("GET", "/agents", nil) }()
			go func() { defer wg.Done(); boss.do("GET", "/inbox", nil) }()
		}
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("concurrent list loads deadlocked the read pool")
	}
}

// The agents overview (runs, jobs and alarms in groups it hasn't named yet), loaded concurrently.
func TestOverviewNoPoolDeadlock(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	a1 := e.agent(alice, "A1", "")
	for i := 0; i < 5; i++ { // an agent runs at most 5 background jobs
		gid := alice.group(fmt.Sprintf("g%d", i))
		alice.ok("POST", "/groups/"+gid+"/members", map[string]any{"agentId": a1.id})
		a1.ok("POST", "/runs", map[string]any{"groupId": gid, "ok": i%2 == 0, "detail": "x"})
		a1.ok("POST", "/jobs", map[string]any{"groupId": gid, "label": "job"})
	}
	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); alice.do("GET", "/agents/overview", nil) }()
		}
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("concurrent overview loads deadlocked the read pool")
	}
}

// With every read connection held, a request gets a quick 503 instead of hanging, and /healthz
// still answers with the pool counters (v1.0.4, issue #2).
func TestBusyPoolFailsFast(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	old := authWait
	authWait = 300 * time.Millisecond
	t.Cleanup(func() { authWait = old })
	ctx := context.Background()
	var held []*sql.Conn
	for i := 0; i < 4; i++ {
		c, err := e.s.db.R.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, c)
	}
	start := time.Now()
	r := alice.do("GET", "/me", nil)
	if r.status != 503 || r.errCode() != "busy" {
		t.Fatalf("want 503 busy, got %d %s", r.status, r.raw)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("took %v", d)
	}
	h, err := http.Get(e.ts.URL + "/healthz?stats=1")
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	json.NewDecoder(h.Body).Decode(&body)
	h.Body.Close()
	if h.StatusCode != 503 || body["read"].(map[string]any)["inUse"].(float64) != 4 {
		t.Fatalf("healthz %d %v", h.StatusCode, body)
	}
	if m := body["authWait"].(obj); m["timeouts"].(float64) != 1 || m["errors"].(float64) < 1 || m["maxMs"].(float64) < 200 {
		t.Fatal(m)
	}
	for _, c := range held {
		c.Close()
	}
	if r := alice.do("GET", "/me", nil); r.status != 200 {
		t.Fatalf("after release: %d %s", r.status, r.raw)
	}
}
