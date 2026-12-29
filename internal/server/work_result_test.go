package server

import (
	"strings"
	"sync"
	"testing"
	"time"

	"pichat/internal/store"
)

// Use the real compact delegation, run token, job queue and callback. Each
// job owns a different engineering card under the same coordination card.
type workTestJob struct {
	id, task, secret string
}

func delegatedJob(t *testing.T, l *swarmLab, c *client, parent, label string, queued bool) workTestJob {
	t.Helper()
	child := compactCall(t, l.env, c.token, "delegate", obj{"helper": "GroupA", "task": "verify " + label, "sourceSeq": l.sourceSeqForTest(t), "parentTaskId": parent, "dependsOn": []string{}}, false)["structuredContent"].(obj)
	worker := planningRun(t, l.agents["A"], l.ws, child["seq"], "engineer-execution-"+label)
	result := worker.ok("POST", "/jobs", obj{"groupId": l.ws, "label": label, "taskId": child["taskId"], "queued": queued})
	return workTestJob{result["job"].(obj)["id"].(string), child["taskId"].(string), result["secret"].(string)}
}

func (j workTestJob) finish(l *swarmLab, code int) {
	l.anon().ok("POST", "/jobs/"+j.id+"/done", obj{"secret": j.secret, "exitCode": code, "tail": "private output"})
}

func localParent(t *testing.T, l *swarmLab, c *client) string {
	t.Helper()
	return goalTask(c, l.src, obj{"title": "verify ordinary work", "goal": "compare", "checkpoint": "review after job", "assigneeId": l.lead.id, "sourceSeq": l.sourceSeqForTest(t), "status": "doing"})
}

func workReceipts(t *testing.T, l *swarmLab, parent, outcome string) int {
	t.Helper()
	var n int
	if err := l.s.db.R.QueryRow(`SELECT count(*) FROM messages WHERE group_id=? AND kind='system' AND json_extract(meta,'$.type')='work_result'
 AND json_extract(meta,'$.taskId')=? AND json_extract(meta,'$.agentId')=? AND json_extract(meta,'$.commander')=0 AND json_extract(meta,'$.outcome')=?
 AND body NOT LIKE '%private output%'`, l.src, parent, l.lead.id, outcome).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCompactWorkerDirection(t *testing.T) {
	for _, tc := range []struct {
		name, nick, ask string
		queued, stop    bool
	}{
		{"status_queued", "GroupA", "进度怎么样了？", true, false},
		{"status_running", "GroupA", "进度怎么样了？", false, false},
		{"chinese_mention", "工程", "进度怎么样了？", true, false},
		{"stop_queued", "GroupA", "进度怎么样了？先暂停", true, true},
		{"stop_running", "GroupA", "停止工作", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, c := compactLab(t)
			parent := localParent(t, l, c)
			j := delegatedJob(t, l, c, parent, "status", tc.queued)
			if tc.nick != "GroupA" {
				if _, err := l.s.db.W.Exec("UPDATE members SET nick=? WHERE group_id=? AND principal_id=?", tc.nick, l.ws, l.agents["A"].id); err != nil {
					t.Fatal(err)
				}
			}
			seq := l.u.send(l.ws, obj{"text": "@" + tc.nick + " " + tc.ask, "ignoreNew": true})["message"].(obj)["seq"]
			var direction bool
			if err := l.s.db.R.QueryRow("SELECT owner_direction FROM direct_requests WHERE group_id=? AND agent_id=? AND seq=?", l.ws, l.agents["A"].id, seq).Scan(&direction); err != nil || direction != tc.stop {
				t.Error("owner direction", direction, err)
			}
			if tc.queued {
				got := l.anon().ok("POST", "/jobs/"+j.id+"/started", obj{"secret": j.secret})
				if got["start"] != !tc.stop {
					t.Fatalf("wrong launch decision %v", got)
				}
			}
			outcome := "job_done"
			if tc.queued && tc.stop {
				outcome = "job_failed"
			} else {
				j.finish(l, 0)
			}
			if n := workReceipts(t, l, parent, outcome); n != 1 {
				t.Errorf("got %d %s receipts", n, outcome)
			}
			var commander bool
			if err := l.s.db.R.QueryRow("SELECT json_extract(meta,'$.commander') FROM messages WHERE group_id=? AND json_extract(meta,'$.jobId')=?", l.ws, j.id).Scan(&commander); err != nil || commander == tc.stop {
				t.Errorf("worker commander=%v err=%v", commander, err)
			}
		})
	}
}

func TestCompactBatchReturnOrder(t *testing.T) {
	for _, mode := range []string{"frozen_last", "frozen_first", "frozen_failed", "parent_frozen", "all_frozen", "parent_changed", "worker_replaced"} {
		t.Run(mode, func(t *testing.T) {
			l, c := compactLab(t)
			parent := localParent(t, l, c)
			a, b := delegatedJob(t, l, c, parent, "first", false), delegatedJob(t, l, c, parent, "second", false)
			first, last := b, a
			if mode == "frozen_first" {
				first, last = a, b
			}
			if mode == "frozen_first" {
				l.u.ok("PATCH", "/tasks/"+a.task, obj{"freezeReason": "hold"})
			}
			first.finish(l, 0)
			if mode != "frozen_first" {
				l.u.ok("PATCH", "/tasks/"+a.task, obj{"freezeReason": "hold"})
			}
			if n := workReceipts(t, l, parent, "job_done"); n != 0 {
				t.Fatal("reported before all jobs ended")
			}
			want, code, result := 1, 0, "job_done"
			switch mode {
			case "parent_frozen":
				l.u.ok("PATCH", "/tasks/"+parent, obj{"freezeReason": "hold"})
				want = 0
			case "all_frozen":
				l.u.ok("PATCH", "/tasks/"+b.task, obj{"freezeReason": "hold"})
				want = 0
			case "parent_changed":
				l.u.ok("PATCH", "/tasks/"+parent, obj{"title": "different scope"})
				want = 0
			case "worker_replaced":
				if _, err := l.s.db.W.Exec("UPDATE principals SET handoff_note_seq=handoff_note_seq+1 WHERE id=?", l.agents["A"].id); err != nil {
					t.Fatal(err)
				}
				want = 0
			case "frozen_failed":
				code, result = 1, "job_failed"
			}
			last.finish(l, code)
			last.finish(l, code)
			if got := workReceipts(t, l, parent, result); got != want {
				t.Errorf("got %d %s receipts, want %d", got, result, want)
			}
		})
	}
}

func exhaustResultBudget(t *testing.T, l *swarmLab, owner bool) string {
	t.Helper()
	key := agentBudgetKey(l.lead.id, l.src)
	if owner {
		key = budgetKey(l.u.id, l.src)
	}
	if _, err := l.s.db.W.Exec("UPDATE groups SET agent_wakes_per_agent_hour=1,agent_wakes_per_hour=1 WHERE id=?", l.src); err != nil {
		t.Fatal(err)
	}
	l.s.rl.reset(agentBudgetKey(l.lead.id, l.src))
	l.s.rl.reset(budgetKey(l.u.id, l.src))
	l.s.rl.allow(key, 1, time.Hour)
	return key
}

func flushWorkReceipts(t *testing.T, l *swarmLab, key string) {
	t.Helper()
	l.s.rl.reset(key)
	if _, err := l.s.db.W.Exec("UPDATE work_result_queue SET due=1"); err != nil {
		t.Fatal(err)
	}
	l.s.retryTaskReturns()
	l.s.rl.reset(agentBudgetKey(l.lead.id, l.src))
	l.s.rl.reset(budgetKey(l.u.id, l.src))
	l.s.retryTaskReturns()
}

func TestCompactLocalReceiptBudget(t *testing.T) {
	for _, mode := range []string{"job", "job_frozen", "job_reassigned", "job_held", "two_batches", "check", "check_frozen", "check_revoked"} {
		t.Run(mode, func(t *testing.T) {
			var l *swarmLab
			var parent, key, outcome string
			if strings.HasPrefix(mode, "check") {
				var worker, child string
				var pm *client
				l, pm, parent, worker, child = dispatchedCheck(t)
				key = exhaustResultBudget(t, l, true)
				if _, err := l.s.db.W.Exec("UPDATE work_rulings SET expires_at=1"); err != nil {
					t.Fatal(err)
				}
				if msg, bad := botTool(t, l.env, worker, "task_update", obj{"taskId": child, "status": "done", "progress": "evidence read"}); bad {
					t.Fatal(msg)
				}
				outcome = "check_done"
				snap := compactCall(t, l.env, pm.token, "work_status", obj{}, false)["structuredContent"].(obj)
				rulings := mustJSON(snap["rulings"])
				if !strings.Contains(rulings, parent) || !strings.Contains(rulings, "dispatched") || !strings.Contains(rulings, "done") || strings.Contains(rulings, child) {
					t.Errorf("lost completed check after expiry: %s", rulings)
				}
			} else {
				var c *client
				l, c = compactLab(t)
				parent = localParent(t, l, c)
				j := delegatedJob(t, l, c, parent, "queued-return", false)
				key = exhaustResultBudget(t, l, false)
				j.finish(l, 0)
				outcome = "job_done"
				if mode == "two_batches" {
					next := delegatedJob(t, l, c, parent, "later", false)
					next.finish(l, 1)
				}
			}
			if workReceipts(t, l, parent, outcome) != 0 {
				t.Fatal("bypassed wake budget")
			}
			want := 1
			switch mode {
			case "job_frozen", "check_frozen":
				l.u.ok("PATCH", "/tasks/"+parent, obj{"freezeReason": "hold"})
				want = 0
			case "job_reassigned":
				l.u.ok("PATCH", "/tasks/"+parent, obj{"assigneeId": l.u.id})
				want = 0
			case "job_held":
				l.u.ok("PATCH", "/tasks/"+parent, obj{"tracking": "paused"})
				want = 0
			case "check_revoked":
				if _, err := l.s.db.W.Exec("UPDATE principals SET handoff_note_seq=handoff_note_seq+1 WHERE id=?", l.lead.id); err != nil {
					t.Fatal(err)
				}
				want = 0
			}
			for range 2 {
				flushWorkReceipts(t, l, key)
			}
			if n := workReceipts(t, l, parent, outcome); n != want {
				t.Errorf("got %d %s receipts after budget reset, want %d", n, outcome, want)
			}
			if want == 0 {
				var delivered int
				if err := l.s.db.R.QueryRow("SELECT count(*) FROM messages WHERE group_id=? AND json_extract(meta,'$.type')='work_result'", l.src).Scan(&delivered); err != nil || delivered != 0 {
					t.Fatal("stale receipt redirected", delivered, err)
				}
			}
			if mode == "two_batches" && workReceipts(t, l, parent, "job_failed") != 1 {
				t.Fatal("later failure lost")
			}
			var count int
			if err := l.s.db.R.QueryRow("SELECT count(*) FROM work_result_queue").Scan(&count); err != nil || count != 0 {
				t.Fatal("pending result not retired", count, err)
			}
		})
	}
}

func TestCompactSupersededCheckReceipt(t *testing.T) {
	l, _, parent, token, child := dispatchedCheck(t)
	update := func(status string) {
		args := obj{"taskId": child, "status": status}
		if status == "blocked" {
			args["blockedBy"] = "missing evidence"
		}
		if msg, bad := botTool(t, l.env, token, "task_update", args); bad {
			t.Fatal(msg)
		}
	}
	key := exhaustResultBudget(t, l, true)
	update("blocked")
	if workReceipts(t, l, parent, "check_blocked") != 0 {
		t.Fatal("budget ignored")
	}
	update("doing")
	l.s.rl.reset(key)
	update("blocked")
	for range 2 {
		flushWorkReceipts(t, l, key)
	}
	if n := workReceipts(t, l, parent, "check_blocked"); n != 1 {
		t.Fatalf("expected one current block, got %d", n)
	}
}

// A new service and database pool have no access to the original in-memory
// limiter or callback. Duplicate sweeps must claim the stored result once.
func TestCompactResultRecovery(t *testing.T) {
	l, c := compactLab(t)
	parent := localParent(t, l, c)
	j := delegatedJob(t, l, c, parent, "restart", false)
	exhaustResultBudget(t, l, false)
	j.finish(l, 1)
	db, err := store.Open(l.s.cfg.Data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	next := New(l.s.cfg, db, l.s.assets)
	defer next.Close()
	next.retryTaskReturns()
	if n := workReceipts(t, l, parent, "job_failed"); n != 0 {
		t.Fatal("early retry", n)
	}
	if _, err := db.W.Exec("UPDATE work_result_queue SET due=1"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(next.retryTaskReturns)
	}
	wg.Wait()
	next.rl.reset(agentBudgetKey(l.lead.id, l.src))
	next.rl.reset(budgetKey(l.u.id, l.src))
	if _, err := db.W.Exec("UPDATE work_result_queue SET due=1"); err != nil {
		t.Fatal(err)
	}
	next.retryTaskReturns()
	if n := workReceipts(t, l, parent, "job_failed"); n != 1 {
		t.Fatal("lost or duplicated after restart", n)
	}
}
