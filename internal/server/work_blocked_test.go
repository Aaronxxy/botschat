package server

import (
	"strings"
	"testing"
	"time"
)

func linkedWorkCards(t *testing.T, l *swarmLab, c *client) (room, visible, parent string) {
	t.Helper()
	room = l.u.group("original goal")
	l.u.ok("POST", "/groups/"+room+"/members", obj{"agentId": l.lead.id})
	n := l.u.send(room, obj{"text": "@Coordinator reconcile existing evidence", "ignoreNew": true})["message"].(obj)["seq"]
	visible = goalTask(l.u, room, obj{"title": "original", "goal": "verify existing evidence", "status": "doing", "sourceSeq": n, "assigneeId": l.lead.id, "checkpoint": "verify after return"})
	l.u.ok("PATCH", "/tasks/"+visible, obj{"status": "blocked", "blockedBy": "missing original evidence"})
	parent = compactCall(t, l.env, c.token, "task", obj{"action": "create", "title": "restricted coordination", "goal": "verify only", "risk": "medium", "returnTaskId": visible, "sourceSeq": l.sourceSeqForTest(t), "dependsOn": []string{}}, false)["structuredContent"].(obj)["taskId"].(string)
	return room, visible, parent
}

// Keep the original goal, coordination and engineering rooms distinct.
// Only the configured destination gets the outcome, even during a hold.
func TestCompactBlockedCoordination(t *testing.T) {
	for _, route := range []string{"local", "linked"} {
		for _, outcome := range []string{"job_done", "job_failed", "check_done", "check_blocked"} {
			t.Run(route+"/"+outcome, func(t *testing.T) {
				l, c, r, parent := rulingLab(t)
				room, visible, kind := l.src, parent, "work_result"
				if route == "linked" {
					room, visible, parent = linkedWorkCards(t, l, c)
					kind = "task_return"
				}
				var child string
				var finish func()
				if strings.HasPrefix(outcome, "check_") {
					_, token, task := dispatchCheckFor(t, l, c, r, parent)
					child = task
					finish = func() {
						args := obj{"taskId": task, "status": strings.TrimPrefix(outcome, "check_"), "progress": "private result"}
						if outcome == "check_blocked" {
							args["blockedBy"] = "private dependency"
						}
						if msg, bad := botTool(t, l.env, token, "task_update", args); bad {
							t.Fatal(msg)
						}
					}
				} else {
					job := delegatedJob(t, l, c, parent, "private-job", false)
					child = job.task
					finish = func() {
						code := 0
						if outcome == "job_failed" {
							code = 8
						}
						job.finish(l, code)
					}
				}
				c.ok("PATCH", "/tasks/"+parent, obj{"status": "blocked", "blockedBy": "waiting for engineering"})
				// Exercise a delayed receipt as well as the immediate path.
				delayed := outcome == "job_failed" || outcome == "check_blocked"
				if delayed {
					if _, err := l.s.db.W.Exec("UPDATE groups SET agent_wakes_per_agent_hour=1 WHERE id=?", room); err != nil {
						t.Fatal(err)
					}
					l.s.rl.allow(agentBudgetKey(l.lead.id, room), 1, time.Hour)
				}
				finish()
				if delayed {
					var pending int
					if err := l.s.db.R.QueryRow(`SELECT (SELECT count(*) FROM work_result_queue WHERE parent_id=? AND outcome=? AND due>0)
      +(SELECT count(*) FROM task_returns WHERE task_id=? AND result=? AND due>0)`, parent, outcome, parent, outcome).Scan(&pending); err != nil || pending != 1 {
						t.Fatalf("pending outcome %d, %v", pending, err)
					}
					l.s.rl.reset(agentBudgetKey(l.lead.id, room))
					if _, err := l.s.db.W.Exec("UPDATE work_result_queue SET due=1; UPDATE task_returns SET due=1 WHERE due>0"); err != nil {
						t.Fatal(err)
					}
				}
				l.s.retryTaskReturns()
				l.s.retryTaskReturns()
				var count int
				var seq int64
				var body string
				err := l.s.db.R.QueryRow(`SELECT count(*),coalesce(max(seq),0),coalesce(max(body||meta),'') FROM messages
      WHERE group_id=? AND kind='system' AND json_extract(meta,'$.type')=? AND json_extract(meta,'$.taskId')=?
       AND json_extract(meta,'$.commander')=0 AND json_extract(meta,'$.outcome')=?`, room, kind, visible, outcome).Scan(&count, &seq, &body)
				if err != nil || count != 1 {
					t.Fatalf("expected one %s, got %d (%v)", outcome, count, err)
				}
				if strings.Contains(body, child) || strings.Contains(body, "private") || (route == "linked" && strings.Contains(body, parent)) {
					t.Fatal("foreign data in result", body)
				}
				if route == "linked" {
					if !l.s.liveTaskReturn(l.s.db.R, room, seq, l.lead.id) {
						t.Fatal("outcome inactive at read")
					}
					root, err := l.s.loadTask(l.s.db.R, visible)
					if err != nil || root.Status != "blocked" || root.BlockedBy != "missing original evidence" {
						t.Fatal("original hold changed", root, err)
					}
				} else if !l.s.liveFollowupNotice(l.s.db.R, room, seq, l.lead.id) {
					t.Fatal("local result inactive at read")
				}
				rt := l.lead.ok("POST", "/run-tokens", obj{"groupId": room, "fromSeq": seq, "untilSeq": seq})
				if rt["commander"] != false || rt["tier"] != "restricted" {
					t.Fatal("result granted execution rights")
				}
				card, err := l.s.loadTask(l.s.db.R, parent)
				if err != nil || card.Status != "blocked" || card.BlockedBy != "waiting for engineering" {
					t.Fatal("coordination hold changed", card, err)
				}
			})
		}
	}
}

func TestCompactStaleJobStart(t *testing.T) {
	for _, mode := range []string{"queued", "immediate", "repeat", "valid"} {
		t.Run(mode, func(t *testing.T) {
			l, c := compactLab(t)
			parent := localParent(t, l, c)
			j := delegatedJob(t, l, c, parent, "verify-start", mode == "queued" || mode == "repeat")
			start := func() any { return l.anon().ok("POST", "/jobs/"+j.id+"/started", obj{"secret": j.secret})["start"] }
			if mode == "repeat" && start() != true {
				t.Fatal("initial launch denied")
			}
			if mode != "valid" {
				c.ok("PATCH", "/tasks/"+parent, obj{"status": "blocked", "blockedBy": "waiting for engineering"})
			}
			if r := l.anon().do("POST", "/jobs/"+j.id+"/started", obj{"secret": "wrong"}); r.status != 404 {
				t.Fatal("accepted wrong secret")
			}
			if start() != (mode == "valid") {
				t.Fatal("unexpected start decision")
			}
			var status string
			var ended int64
			if err := l.s.db.R.QueryRow("SELECT status,coalesce(ended_at,0) FROM jobs WHERE id=?", j.id).Scan(&status, &ended); err != nil {
				t.Fatal(err)
			}
			if mode == "valid" {
				if status != "running" || ended != 0 {
					t.Fatal("active job incorrectly closed")
				}
				j.finish(l, 0)
				return
			}
			if status != "failed" || ended <= 0 {
				t.Fatalf("refused start still %s, ended=%d", status, ended)
			}
			j.finish(l, 0)
			if workReceipts(t, l, parent, "job_failed") != 1 || workReceipts(t, l, parent, "job_done") != 0 {
				t.Fatal("duplicate completion changed the job outcome")
			}
		})
	}
}
