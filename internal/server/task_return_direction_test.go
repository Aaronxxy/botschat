package server

import (
	"strings"
	"testing"
	"time"
)

func ownerSideRequest(l *swarmLab) {
	dm := l.u.ok("POST", "/chats", obj{"with": l.lead.id})["group"].(obj)["id"].(string)
	l.u.send(dm, obj{"text": "顺便把周报整理一下", "ignoreNew": true})
}

// New directions block launches and further commander wakes. They cannot
// suppress, consume or invalidate a non-command result on an intact link.
func TestCompactLinkedResultDirection(t *testing.T) {
	for _, mode := range []string{"dm", "dm_after", "dm_throttled", "coordination", "origin", "queued_dm", "queued_origin", "check", "paused", "frozen", "reassigned", "recalled"} {
		t.Run(mode, func(t *testing.T) {
			l, c, r, _ := rulingLab(t)
			room, goal, parent := linkedWorkCards(t, l, c)
			root, err := l.s.loadTask(l.s.db.R, goal)
			if err != nil {
				t.Fatal(err)
			}
			lead := planningRun(t, l.lead, room, root.SourceSeq.Int64, "inspect-linked-result")
			queued := strings.HasPrefix(mode, "queued_")
			var job workTestJob
			var token, child string
			outcome := "job_done"
			if mode == "check" {
				_, token, child = dispatchCheckFor(t, l, c, r, parent)
				outcome = "check_done"
			} else {
				job = delegatedJob(t, l, c, parent, "private-label", queued)
				child = job.task
			}
			budget := agentBudgetKey(l.lead.id, room)
			if mode == "dm_throttled" {
				if _, err := l.s.db.W.Exec("UPDATE groups SET agent_wakes_per_agent_hour=1 WHERE id=?", room); err != nil {
					t.Fatal(err)
				}
				l.s.rl.allow(budget, 1, time.Hour)
			}
			want := 1
			switch mode {
			case "origin", "queued_origin":
				l.u.send(room, obj{"text": "@Coordinator stop new work", "ignoreNew": true})
			case "coordination":
				l.u.send(l.src, obj{"text": "@Coordinator stop new work", "ignoreNew": true})
			case "dm_after", "dm_throttled":
				// Intervene after commit to check read-time and retry-time validation.
			default:
				ownerSideRequest(l)
			}
			switch mode {
			case "paused":
				l.u.ok("PATCH", "/tasks/"+goal, obj{"tracking": "paused"})
				want = 0
			case "frozen":
				l.u.ok("PATCH", "/tasks/"+goal, obj{"freezeReason": "hold"})
				want = 0
			case "reassigned":
				l.u.ok("PATCH", "/tasks/"+goal, obj{"assigneeId": nil})
				want = 0
			case "recalled":
				if _, err := l.s.db.W.Exec("UPDATE messages SET recalled_at=? WHERE group_id=? AND seq=?", now(), room, root.SourceSeq.Int64); err != nil {
					t.Fatal(err)
				}
				want = 0
			}
			switch {
			case queued:
				if got := l.anon().ok("POST", "/jobs/"+job.id+"/started", obj{"secret": job.secret}); got["start"] != false {
					t.Fatal("stale launch", got)
				}
				outcome = "job_failed"
			case mode == "check":
				if msg, bad := botTool(t, l.env, token, "task_update", obj{"taskId": child, "status": "done", "progress": "private result"}); bad {
					t.Fatal(msg)
				}
			default:
				job.finish(l, 0)
				job.finish(l, 0)
			}
			if mode == "dm_after" || mode == "dm_throttled" {
				ownerSideRequest(l)
			}
			if mode == "dm_throttled" {
				l.s.rl.reset(budget)
				res, err := l.s.db.W.Exec("UPDATE task_returns SET due=1 WHERE task_id=? AND due>0 AND notice_seq=0", parent)
				if err != nil {
					t.Fatal(err)
				}
				if n, _ := res.RowsAffected(); n != 1 {
					t.Fatal("result was not queued")
				}
			}
			for range 2 {
				l.s.retryTaskReturns()
			}
			var count int
			var seq int64
			var body string
			if err := l.s.db.R.QueryRow(`SELECT count(*),coalesce(max(seq),0),coalesce(max(body||meta),'') FROM messages
   WHERE group_id=? AND json_extract(meta,'$.type')='task_return' AND json_extract(meta,'$.taskId')=?
   AND json_extract(meta,'$.outcome')=? AND json_extract(meta,'$.commander')=0`, room, goal, outcome).Scan(&count, &seq, &body); err != nil || count != want {
				t.Fatalf("got %d %s receipts, want %d (%v)", count, outcome, want, err)
			}
			if want == 0 {
				return
			}
			if !l.s.liveTaskReturn(l.s.db.R, room, seq, l.lead.id) {
				t.Fatal("receipt marked inactive")
			}
			sc := compactCall(t, l.env, lead.token, "work_status", obj{}, false)["structuredContent"].(obj)
			pending := sc["pendingReturns"].([]any)
			if len(pending) != 1 || pending[0].(obj)["outcome"] != outcome || pending[0].(obj)["returnSeq"] != float64(seq) {
				t.Fatal("receipt missing from snapshot", pending)
			}
			if mode != "check" && !strings.Contains(mustJSON(sc["jobs"]), goal) {
				t.Fatal("missing local job summary")
			}
			for _, private := range []string{"周报", "private", parent, child, l.ws, l.src} {
				if strings.Contains(body+mustJSON(sc), private) {
					t.Fatal("workspace or DM details leaked", private)
				}
			}
			rt := l.lead.ok("POST", "/run-tokens", obj{"groupId": room, "fromSeq": seq, "untilSeq": seq, "throughSeq": seq, "executionId": "acknowledge-result"})
			if rt["commander"] != false || rt["tier"] != "restricted" {
				t.Fatal("receipt elevated privileges")
			}
			args := obj{"taskId": goal, "returnSeq": seq, "progress": "noted, still blocked"}
			if msg, bad := botTool(t, l.env, rt["token"].(string), "task_update", args); bad {
				t.Fatal(msg)
			}
			if l.s.liveTaskReturn(l.s.db.R, room, seq, l.lead.id) {
				t.Fatal("ack not recorded")
			}
			if card, err := l.s.loadTask(l.s.db.R, goal); err != nil || card.Status != "blocked" || card.BlockedBy != "missing original evidence" {
				t.Fatal("original hold changed")
			}
		})
	}
}

func TestCompactLinkedRulingDirection(t *testing.T) {
	for _, mode := range []string{"prior_dm", "new_origin_instruction"} {
		t.Run(mode, func(t *testing.T) {
			l, c, r, _ := rulingLab(t)
			room, _, parent := linkedWorkCards(t, l, c)
			if mode == "prior_dm" {
				ownerSideRequest(l)
				n := l.u.send(l.src, obj{"text": "@Coordinator 进度怎么样了？", "ignoreNew": true})["message"].(obj)["seq"]
				pm := planningRun(t, l.lead, l.src, n, "linked-check-fresh-run")
				dispatchCheckFor(t, l, pm, r, parent)
			} else {
				l.u.send(room, obj{"text": "@Coordinator stop new work", "ignoreNew": true})
				evidence := l.lead.send(l.ws, obj{"text": "existing record", "ignoreNew": true})["message"].(obj)["seq"]
				compactCall(t, l.env, c.token, "task", obj{"action": "propose", "taskId": parent, "scopeVersion": 1, "evidenceSeq": evidence}, true)
			}
		})
	}
}

// A pre-request DM may be harmless even on a linked card, but the
// approval cannot outlive a direction received before actual pickup.
func TestCompactLinkedRulingLateDM(t *testing.T) {
	for _, who := range []string{"lead", "arbiter"} {
		t.Run(who, func(t *testing.T) {
			l, c, arbiter, _ := rulingLab(t)
			_, _, parent := linkedWorkCards(t, l, c)
			request := compactCall(t, l.env, c.token, "task", rulingProposalArgs(l, t, parent), false)["structuredContent"].(obj)
			reviewer := planningRun(t, arbiter, l.src, request["seq"], "linked-ruling-decision")
			approved := compactCall(t, l.env, reviewer.token, "task", obj{"action": "decide", "requestSeq": request["seq"], "verdict": "approve"}, false)["structuredContent"].(obj)
			target := l.lead.id
			if who == "arbiter" {
				target = arbiter.id
			}
			dm := l.u.ok("POST", "/chats", obj{"with": target})["group"].(obj)["id"].(string)
			l.u.send(dm, obj{"text": "请暂停派工并核实新要求", "ignoreNew": true})
			pm := planningRun(t, l.lead, l.src, approved["seq"], "linked-ruling-pickup")
			compactCall(t, l.env, pm.token, "task", obj{"action": "dispatch", "decisionSeq": approved["seq"]}, true)
			var n int
			if err := l.s.db.R.QueryRow("SELECT count(*) FROM task_parents WHERE parent_id=?", parent).Scan(&n); err != nil || n != 0 {
				t.Fatal("stale ruling dispatched", n, err)
			}
		})
	}
}
