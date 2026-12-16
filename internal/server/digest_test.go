package server

import (
	"crypto/ecdh"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// v1.3.0: a non-urgent decision is posted but not pushed; the 09:00 digest pushes it once.
// urgent:true is pushed right away, as before.
func TestDecisionDigest(t *testing.T) {
	e := newEnv(t)
	e.s.PushDelay = 50 * time.Millisecond
	var mu sync.Mutex
	hits := 0
	push := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		mu.Lock()
		hits++
		mu.Unlock()
		w.WriteHeader(201)
	}))
	defer push.Close()
	e.s.pushClient = push.Client()
	count := func() int { mu.Lock(); defer mu.Unlock(); return hits }

	alice := e.human("alice")
	gid := alice.group("g")
	a1 := e.agent(alice, "A1", gid)
	ua, _ := ecdh.P256().GenerateKey(nil)
	keys := map[string]any{"p256dh": base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()), "auth": base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef"))}
	alice.ok("POST", "/push/subscriptions", map[string]any{"endpoint": push.URL + "/alice", "keys": keys})

	a1.ok("POST", "/groups/"+gid+"/decisions", map[string]any{"question": "要不要合并 PR？", "options": []string{"合并", "先不"}})
	time.Sleep(300 * time.Millisecond)
	if n := count(); n != 0 {
		t.Fatalf("non-urgent decision pushed at once: %d", n)
	}
	a1.ok("POST", "/groups/"+gid+"/decisions", map[string]any{"question": "实盘要不要停？", "options": []string{"停", "不停"}, "urgent": true})
	time.Sleep(300 * time.Millisecond)
	if n := count(); n != 1 {
		t.Fatalf("urgent decision pushes: %d", n)
	}

	// Outside a digest slot: nothing. At 09:05: one push for alice; again in the same slot: nothing.
	day := time.Date(2026, 12, 8, 0, 0, 0, 0, e.s.loc)
	e.s.decisionDigest(day.Add(11 * time.Hour))
	e.s.decisionDigest(day.Add(9*time.Hour + 5*time.Minute))
	e.s.decisionDigest(day.Add(9*time.Hour + 6*time.Minute))
	time.Sleep(300 * time.Millisecond)
	if n := count(); n != 2 {
		t.Fatalf("digest pushes: %d (want 1 urgent + 1 digest)", n)
	}
}

// v1.3.0: an agent writes where it is on its task instead of posting progress messages.
func TestTaskProgress(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	a1 := e.agent(alice, "A1", gid)
	tk := a1.ok("POST", "/groups/"+gid+"/tasks", map[string]any{"dependsOn": []string{}, "title": "回测", "assigneeId": "me", "status": "doing"})["task"].(map[string]any)
	id := tk["id"].(string)
	before := lastMessage(t, alice, gid)["seq"]
	r := a1.ok("PATCH", "/tasks/"+id, map[string]any{"progress": "  跑完 2018–2020，\n还剩 2021–2024  "})["task"].(map[string]any)
	if r["progress"] != "跑完 2018–2020， 还剩 2021–2024" || r["progressAt"].(float64) == 0 {
		t.Fatalf("progress: %v", r)
	}
	if lastMessage(t, alice, gid)["seq"] != before {
		t.Fatal("progress update posted a message")
	}
	a1.ok("PATCH", "/tasks/"+id, map[string]any{"progress": ""})
	if p := alice.ok("GET", "/groups/"+gid+"/tasks", nil)["tasks"].([]any)[0].(map[string]any)["progress"]; p != "" {
		t.Fatalf("progress not cleared: %v", p)
	}
}
