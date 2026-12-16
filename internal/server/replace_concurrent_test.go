package server

import (
	"database/sql"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDeparturePreventsLateWork(t *testing.T) {
	for _, kind := range []string{"job", "alarm", "schedule", "move schedule", "decision"} {
		t.Run(kind, func(t *testing.T) {
			e := newEnv(t)
			a := e.human("alice")
			boss, h := e.agent(a, "Boss", ""), e.agent(a, "Helper", "")
			a.ok("PUT", "/agents/"+boss.id+"/helpers", obj{"helperIds": []string{h.id}})
			ws := wsOf(t, a, boss.id)
			a.ok("POST", "/groups/"+ws+"/tasks", obj{"dependsOn": []string{}, "title": "stay", "assigneeId": boss.id})
			owner := &actor{ID: a.id, Kind: "human"}
			agent := &actor{ID: h.id, Kind: "agent", TokenKind: "agent", OwnerID: a.id}
			body := `{"groupId":"` + ws + `","label":"job","inMinutes":60,"name":"daily","prompt":"x","at":"21:00"}`
			c := &ctx{a: agent, r: httptest.NewRequest("POST", "/", strings.NewReader(body))}
			var write func() error
			switch kind {
			case "job":
				write = func() error { _, err := e.s.postJob(c); return err }
			case "alarm":
				write = func() error { _, err := e.s.createAlarm(agent, alarmReq{GroupID: ws, InMinutes: 60}); return err }
			case "decision":
				write = func() error {
					_, err := e.s.createDecision(agent, decisionReq{GroupID: ws, Question: "ok?", Options: []string{"yes", "no"}})
					return err
				}
			case "schedule":
				c.a = owner
				c.r.SetPathValue("id", h.id)
				write = func() error { _, err := e.s.postSchedule(c); return err }
			case "move schedule":
				sc := a.ok("POST", "/agents/"+h.id+"/schedules", obj{"groupId": "owner-dm", "name": "daily", "prompt": "x", "at": "21:00"})
				c.a = owner
				c.r.SetPathValue("id", sc["schedule"].(map[string]any)["id"].(string))
				write = func() error { _, err := e.s.patchSchedule(c); return err }
			}
			// Hold the sole writer until the operation has passed any read-side checks and queued for it.
			result := make(chan error, 1)
			err := e.s.tx(func(tx *sql.Tx, after *[]func()) error {
				if err := e.s.setHelpers(tx, after, owner, boss.id, nil); err != nil {
					return err
				}
				waits := e.s.db.W.Stats().WaitCount
				go func() { result <- write() }()
				deadline := time.Now().Add(3 * time.Second)
				for e.s.db.W.Stats().WaitCount == waits {
					if time.Now().After(deadline) {
						return errors.New("operation did not queue for the writer")
					}
					time.Sleep(time.Millisecond)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			var failure *apiError
			if err := <-result; !errors.As(err, &failure) || (failure.status != 404 && failure.status != 400) {
				t.Errorf("expected rejection after departure, got %v", err)
			}
			for _, table := range []string{"jobs", "alarms", "decisions", "agent_schedules"} {
				var n int
				if err := e.s.db.R.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE group_id=? AND agent_id=?`, ws, h.id).Scan(&n); err != nil || n != 0 {
					t.Fatalf("orphan %s: %d %v", table, n, err)
				}
			}
		})
	}
}

func TestDecisionMessageRollsBackWithDecision(t *testing.T) {
	e := newEnv(t)
	a := e.human("alice")
	gid := a.group("group")
	h := e.agent(a, "Helper", gid)
	if _, err := e.s.db.W.Exec(`CREATE TRIGGER reject_decision BEFORE INSERT ON decisions BEGIN SELECT RAISE(ABORT,'test'); END`); err != nil {
		t.Fatal(err)
	}
	if r := h.do("POST", "/groups/"+gid+"/decisions", obj{"question": "orphan-decision", "options": []string{"yes", "no"}}); r.status != 500 {
		t.Fatalf("decision write should fail: %d", r.status)
	}
	var n int
	if err := e.s.db.R.QueryRow(`SELECT COUNT(*) FROM messages WHERE group_id=? AND author_id=? AND body LIKE '%orphan-decision%'`, gid, h.id).Scan(&n); err != nil || n != 0 {
		t.Fatalf("message committed without decision: %d %v", n, err)
	}
}
