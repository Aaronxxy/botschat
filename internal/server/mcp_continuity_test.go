package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func rulingLab(t *testing.T) (*swarmLab, *client, *client, string) {
	t.Helper()
	l, c := compactLab(t)
	r := l.agent(l.u, "Arbiter", l.src)
	old := decisionRoute
	t.Cleanup(func() { decisionRoute = old })
	decisionRoute = l.src + "=" + r.id
	for _, pair := range [][2]string{{r.id, l.lead.id}, {l.lead.id, r.id}} {
		l.u.ok("PUT", "/agents/"+pair[0]+"/grants", obj{"userId": pair[1], "groupId": l.src})
	}
	card := goalTask(c, l.src, obj{"title": "Isolated input check", "goal": "Review existing evidence", "assigneeId": l.lead.id, "risk": "medium", "sourceSeq": l.sourceSeqForTest(t), "status": "doing"})
	return l, c, r, card
}
func TestCompactRuling(t *testing.T) {
	for _, mode := range []string{"approved", "rejected", "revoke", "wrong_role", "new_direction", "frozen", "changed", "expired", "lost_grant", "recall", "high", "wrong_room", "other_worker"} {
		t.Run(mode, func(t *testing.T) {
			l, c, r, id := rulingLab(t)
			ev := l.lead.send(l.ws, obj{"text": "verify these existing records", "ignoreNew": true})["message"].(obj)["seq"]
			propose := obj{"action": "propose", "taskId": id, "scopeVersion": 1, "evidenceSeq": ev}
			if mode == "high" {
				l.u.ok("PATCH", "/tasks/"+id, obj{"risk": "high"})
				propose["scopeVersion"] = 2
				compactCall(t, l.env, c.token, "task", propose, true)
				return
			}
			if mode == "wrong_room" {
				n := l.u.send(l.ws, obj{"text": "@Coordinator inspect evidence", "ignoreNew": true})["message"].(obj)["seq"]
				x := planningRun(t, l.lead, l.ws, n, "another-room-123")
				compactCall(t, l.env, x.token, "task", propose, true)
				return
			}
			request := compactCall(t, l.env, c.token, "task", propose, false)["structuredContent"].(obj)
			if got := compactCall(t, l.env, c.token, "task", propose, false)["structuredContent"].(obj); got["seq"] != request["seq"] || got["duplicate"] != true {
				t.Fatal(got)
			}
			reviewer := planningRun(t, r, l.src, request["seq"], "decision-run-123")
			decide := obj{"action": "decide", "requestSeq": request["seq"], "verdict": "approve"}
			if mode == "wrong_role" {
				compactCall(t, l.env, c.token, "task", decide, true)
				return
			}
			if mode == "rejected" {
				decide["verdict"] = "reject"
			}
			d := compactCall(t, l.env, reviewer.token, "task", decide, false)["structuredContent"].(obj)
			approved := planningRun(t, l.lead, l.src, d["seq"], "dispatch-run-123")
			dispatch := obj{"action": "dispatch", "decisionSeq": d["seq"]}
			switch mode {
			case "revoke":
				decide["verdict"] = "revoke"
				compactCall(t, l.env, reviewer.token, "task", decide, false)
			case "new_direction":
				l.u.send(l.src, obj{"text": "@Coordinator stop all work now", "ignoreNew": true})
			case "frozen":
				l.u.ok("PATCH", "/tasks/"+id, obj{"freezeReason": "stop"})
			case "changed":
				l.u.ok("PATCH", "/tasks/"+id, obj{"title": "different scope"})
			case "expired":
				if _, err := l.s.db.W.Exec("update work_rulings set expires_at=1"); err != nil {
					t.Fatal(err)
				}
			case "lost_grant":
				l.u.ok("DELETE", "/agents/"+l.lead.id+"/grants", obj{"userId": r.id, "groupId": l.src})
			case "recall":
				if _, err := l.s.db.W.Exec("update messages set recalled_at=? where group_id=? and seq=?", now(), l.src, d["seq"]); err != nil {
					t.Fatal(err)
				}
			case "other_worker":
				dispatch["helper"] = "somebody"
			}
			got := compactCall(t, l.env, approved.token, "task", dispatch, mode != "approved")
			if mode == "approved" {
				receipt := got["structuredContent"].(obj)
				if receipt["taskId"] == nil || receipt["duplicate"] != false || receipt["state"] != "queued" {
					t.Fatal(receipt)
				}
				second := planningRun(t, l.lead, l.src, d["seq"], "second-dispatch-run")
				replay := compactCall(t, l.env, second.token, "task", dispatch, false)["structuredContent"].(obj)
				if replay["duplicate"] != true || replay["taskId"] != receipt["taskId"] {
					t.Fatal(replay)
				}
			}
			var n int
			if err := l.s.db.R.QueryRow("select count(*) from tasks where group_id=? and created_by=?", l.ws, l.lead.id).Scan(&n); err != nil || n > 1 || (n == 1) != (mode == "approved") {
				t.Fatal(n, err)
			}
		})
	}
}

func TestCompactOrdinaryJobs(t *testing.T) {
	for _, mode := range []string{"success", "failure", "stale", "foreign", "unassigned", "swarm", "duplicate", "paused", "parallel"} {
		t.Run(mode, func(t *testing.T) {
			l, c := compactLab(t)
			orig := l.u.send(l.ws, obj{"text": "@Coordinator verify on return", "ignoreNew": true})["message"].(obj)["seq"]
			root := goalTask(l.u, l.ws, obj{"title": "root", "goal": "verify", "checkpoint": "after evidence", "assigneeId": l.lead.id, "sourceSeq": orig, "status": "doing"})
			parent := compactCall(t, l.env, c.token, "task", obj{"action": "create", "title": "sensitive check", "returnTaskId": root, "sourceSeq": l.sourceSeqForTest(t), "dependsOn": []string{}}, false)["structuredContent"].(obj)["taskId"]
			child := compactCall(t, l.env, c.token, "delegate", obj{"helper": "GroupA", "task": "worker local task", "sourceSeq": l.sourceSeqForTest(t), "parentTaskId": parent, "dependsOn": []string{}}, false)["structuredContent"].(obj)
			w := planningRun(t, l.agents["A"], l.ws, child["seq"], "worker-execution-id1")
			job := obj{"groupId": l.ws, "label": "secret-label", "taskId": child["taskId"], "queued": true}
			if mode == "foreign" || mode == "unassigned" || mode == "swarm" {
				if mode == "foreign" {
					job["taskId"] = parent
				}
				if mode == "unassigned" {
					job["taskId"] = root
				}
				if mode == "swarm" {
					job["swarmTask"] = child["taskId"]
				}
				if r := w.do("POST", "/jobs", job); r.status < 400 {
					t.Fatal("forbidden task bound", r.status)
				}
				return
			}
			result := w.ok("POST", "/jobs", job)
			id := result["job"].(obj)["id"].(string)
			if mode == "duplicate" && w.do("POST", "/jobs", job).status != 409 {
				t.Fatal("duplicate registered")
			}
			if mode == "stale" {
				l.u.ok("PATCH", "/tasks/"+child["taskId"].(string), obj{"freezeReason": "stop"})
			}
			if mode == "paused" {
				l.u.ok("PATCH", "/tasks/"+root, obj{"tracking": "paused"})
			}
			started := l.anon().ok("POST", "/jobs/"+id+"/started", obj{"secret": result["secret"]})
			if mode == "stale" || mode == "paused" {
				if started["start"] != false {
					t.Fatal(started)
				}
				return
			}
			if started["start"] != true {
				t.Fatal(started)
			}
			active := compactCall(t, l.env, c.token, "work_status", obj{}, false)["structuredContent"].(obj)
			local := planningRun(t, l.lead, l.ws, orig, "local-root-check-001")
			localView := compactCall(t, l.env, local.token, "work_status", obj{}, false)["structuredContent"].(obj)
			stats := mustJSON(localView["jobs"])
			if !strings.Contains(stats, root) || strings.Contains(stats, parent.(string)) || strings.Contains(stats, id) || !strings.Contains(stats, "running") {
				t.Fatal(stats)
			}
			if !strings.Contains(mustJSON(active), "running") || strings.Contains(mustJSON(active), "secret-label") {
				t.Fatal(active)
			}
			var more obj
			if mode == "parallel" {
				job["label"] = "other"
				job["queued"] = false
				more = w.ok("POST", "/jobs", job)
			}
			code := 0
			if mode == "failure" || mode == "parallel" {
				code = 76
			}
			done := obj{"secret": result["secret"], "exitCode": code, "tail": "private job data"}
			l.anon().ok("POST", "/jobs/"+id+"/done", done)
			l.anon().ok("POST", "/jobs/"+id+"/done", done)
			notices := func() int {
				var n int
				if err := l.s.db.R.QueryRow("select count(*) from messages where group_id=? and json_extract(meta,'$.type')='task_return'", l.ws).Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n
			}
			if mode == "parallel" {
				if notices() != 0 {
					t.Fatal("batch still active")
				}
				l.anon().ok("POST", "/jobs/"+more["job"].(obj)["id"].(string)+"/done", obj{"secret": more["secret"], "exitCode": 0})
			}
			if notices() != 1 {
				t.Fatal("missing or duplicate outcome", notices())
			}
			var outcome, body string
			if err := l.s.db.R.QueryRow("select json_extract(meta,'$.outcome'),body||meta from messages where group_id=? and json_extract(meta,'$.type')='task_return'", l.ws).Scan(&outcome, &body); err != nil || strings.Contains(body, "secret-label") || strings.Contains(body, "private job data") || strings.Contains(body, id) {
				t.Fatal(body, err)
			}
			if (code != 0) != (outcome == "job_failed") || code == 0 && outcome != "job_done" {
				t.Fatal(outcome)
			}
			if card, err := l.s.loadTask(l.s.db.R, root); err != nil || card.Status != "doing" {
				t.Fatal("closure inferred from job")
			}
		})
	}
}

func TestCompactUnclaimedGoal(t *testing.T) {
	for _, mode := range []string{"ready", "new", "blocked", "alarm", "frozen", "paused", "owner_stop", "active_child", "no_owner", "decision"} {
		t.Run(mode, func(t *testing.T) {
			l, c := compactLab(t)
			args := obj{"goal": "inspect", "checkpoint": "check progress", "title": "goal", "assigneeId": l.lead.id, "status": "doing", "sourceSeq": l.sourceSeqForTest(t)}
			if mode == "no_owner" {
				delete(args, "sourceSeq")
			}
			root := goalTask(c, l.src, args)
			switch mode {
			case "blocked":
				c.ok("PATCH", "/tasks/"+root, obj{"status": "blocked", "blockedBy": "unknown inputs"})
			case "alarm":
				c.ok("POST", "/alarms", obj{"taskId": root, "inMinutes": 30})
			case "paused":
				l.u.ok("PATCH", "/tasks/"+root, obj{"tracking": "paused"})
			case "owner_stop":
				l.u.send(l.src, obj{"text": "@Coordinator pause new tasks", "ignoreNew": true})
			case "frozen":
				l.u.ok("PATCH", "/tasks/"+root, obj{"freezeReason": "stop"})
			case "active_child":
				goalTask(l.u, l.src, obj{"title": "child", "parentTaskId": root, "status": "doing"})
			case "decision":
				c.ok("POST", "/groups/"+l.src+"/decisions", obj{"taskId": root, "question": "Approve release?", "options": []string{"yes", "no"}})
			}
			if mode != "new" {
				age := now() - time.Hour.Milliseconds()
				if _, err := l.s.db.W.Exec("update tasks set updated_at=? where id=?", age, root); err != nil {
					t.Fatal(err)
				}
				if _, err := l.s.db.W.Exec("update task_checkpoints set changed_at=? where task_id=?", age, root); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				l.s.resumeUnclaimedGoals()
			}
			var n int
			if err := l.s.db.R.QueryRow("select count(*) from messages where group_id=? and json_extract(meta,'$.type')='plan'", l.src).Scan(&n); err != nil || n > 1 || (n == 1) != (mode == "ready") {
				t.Fatal(mode, n, err)
			}
		})
	}
}

func dispatchedCheck(t *testing.T) (*swarmLab, *client, string, string, string) {
	t.Helper()
	l, c, r, id := rulingLab(t)
	pm, token, child := dispatchCheckFor(t, l, c, r, id)
	return l, pm, id, token, child
}

func dispatchCheckFor(t *testing.T, l *swarmLab, c, r *client, id string) (*client, string, string) {
	t.Helper()
	ev := l.lead.send(l.ws, obj{"text": "only check this workspace evidence", "ignoreNew": true})["message"].(obj)["seq"]
	req := compactCall(t, l.env, c.token, "task", obj{"action": "propose", "taskId": id, "scopeVersion": 1, "evidenceSeq": ev}, false)["structuredContent"].(obj)
	reviewer := planningRun(t, r, l.src, req["seq"], "arbiter-check-001")
	d := compactCall(t, l.env, reviewer.token, "task", obj{"action": "decide", "requestSeq": req["seq"], "verdict": "approve"}, false)["structuredContent"].(obj)
	pm := planningRun(t, l.lead, l.src, d["seq"], "only-check-dispatch")
	got := compactCall(t, l.env, pm.token, "task", obj{"action": "dispatch", "decisionSeq": d["seq"]}, false)["structuredContent"].(obj)
	rt := l.agents["A"].ok("POST", "/run-tokens", obj{"groupId": l.ws, "fromSeq": got["seq"], "untilSeq": got["seq"], "executionId": "isolated-review-01"})
	if rt["commander"] == true || rt["tier"] != "restricted" {
		t.Fatal("evidence check issued command authority")
	}
	return pm, rt["token"].(string), got["taskId"].(string)
}

func TestCompactCheckDoesNotGrantWork(t *testing.T) {
	l, _, id, token, child := dispatchedCheck(t)
	if _, bad := botTool(t, l.env, token, "task_update", obj{"taskId": child, "progress": "reviewed workspace evidence"}); bad {
		t.Fatal("cannot report evidence check")
	}
	for range 2 {
		if msg, bad := botTool(t, l.env, token, "task_update", obj{"taskId": child, "status": "done", "progress": "completed evidence check"}); bad {
			t.Fatal(msg)
		}
	}
	var n int
	if err := l.s.db.R.QueryRow(`SELECT count(*) FROM messages WHERE group_id=? AND json_extract(meta,'$.type')='work_result' AND json_extract(meta,'$.taskId')=? AND json_extract(meta,'$.outcome')='check_done'`, l.src, id).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	parent, err := l.s.loadTask(l.s.db.R, id)
	if err != nil || parent.Status != "doing" {
		t.Fatal("child incorrectly closed parent")
	}
}

func TestCompactFollowupGaps(t *testing.T) {
	l, c := compactLab(t)
	free := goalTask(c, l.src, obj{"title": "unclaimed", "goal": "verify", "status": "todo", "sourceSeq": l.sourceSeqForTest(t), "checkpoint": "await owner"})
	hidden := goalTask(l.u, l.src, obj{"title": "not assigned to lead", "goal": "verify", "status": "todo", "checkpoint": "await owner"})
	waiting := goalTask(c, l.src, obj{"title": "stale", "goal": "reconcile", "status": "doing", "assigneeId": l.lead.id, "sourceSeq": l.sourceSeqForTest(t), "checkpoint": "due"})
	c.ok("PATCH", "/tasks/"+waiting, obj{"status": "blocked", "blockedBy": "hold"})
	age := now() - time.Hour.Milliseconds()
	if _, err := l.s.db.W.Exec("UPDATE tasks SET updated_at=? WHERE id IN (?,?,?)", age, free, hidden, waiting); err != nil {
		t.Fatal(err)
	}
	if _, err := l.s.db.W.Exec("UPDATE task_checkpoints SET changed_at=? WHERE task_id IN (?,?,?)", age, free, hidden, waiting); err != nil {
		t.Fatal(err)
	}
	s := compactCall(t, l.env, c.token, "work_status", obj{}, false)["structuredContent"].(obj)
	gaps := mustJSON(s["followupGaps"])
	if !strings.Contains(gaps, free) || !strings.Contains(gaps, waiting) || strings.Contains(gaps, hidden) {
		t.Fatal(gaps)
	}
	l.s.resumeUnclaimedGoals()
	l.s.resumeUnclaimedGoals()
	var count int
	if err := l.s.db.R.QueryRow("SELECT count(*) from messages where group_id=? AND json_extract(meta,'$.type')='followup_gap' AND json_extract(meta,'$.commander')=0", l.src).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}

func TestCompactDecisionPending(t *testing.T) {
	l, c, r, id := rulingLab(t)
	ev := l.lead.send(l.ws, obj{"text": "old receipt in the workspace", "ignoreNew": true})["message"].(obj)["seq"]
	p := compactCall(t, l.env, c.token, "task", obj{"action": "propose", "taskId": id, "scopeVersion": 1, "evidenceSeq": ev}, false)["structuredContent"].(obj)
	rc := planningRun(t, r, l.src, p["seq"], "structured-pending-id")
	snapshot := func(token string) string {
		return mustJSON(compactCall(t, l.env, token, "work_status", obj{}, false)["structuredContent"].(obj)["rulings"])
	}
	if s := snapshot(rc.token); !strings.Contains(s, "pending") || !strings.Contains(s, id) || strings.Contains(s, l.ws) {
		t.Fatal(s)
	}
	result := compactCall(t, l.env, rc.token, "task", obj{"action": "decide", "requestSeq": p["seq"], "verdict": "approve"}, false)["structuredContent"].(obj)
	run := planningRun(t, l.lead, l.src, result["seq"], "approval-resume-01")
	if s := snapshot(run.token); !strings.Contains(s, "approve") {
		t.Fatal(s)
	}
	compactCall(t, l.env, run.token, "task", obj{"action": "dispatch", "decisionSeq": result["seq"]}, false)
	if s := snapshot(run.token); !strings.Contains(s, "dispatched") || strings.Contains(s, l.ws) {
		t.Fatal(s)
	}
}

func TestCompactConcurrentDispatch(t *testing.T) {
	l, c, arb, id := rulingLab(t)
	ev := l.lead.send(l.ws, obj{"text": "first evidence reference", "ignoreNew": true})["message"].(obj)["seq"]
	proposal := obj{"action": "propose", "taskId": id, "scopeVersion": 1, "evidenceSeq": ev}
	r := compactCall(t, l.env, c.token, "task", proposal, false)["structuredContent"].(obj)
	reviewer := planningRun(t, arb, l.src, r["seq"], "concurrent-review-01")
	verdict := obj{"action": "decide", "requestSeq": r["seq"], "verdict": "approve"}
	result := compactCall(t, l.env, reviewer.token, "task", verdict, false)["structuredContent"].(obj)
	var wg sync.WaitGroup
	receipts := make(chan string, 4)
	for i := 0; i < 4; i++ {
		a := planningRun(t, l.lead, l.src, result["seq"], fmt.Sprintf("concurrent-pickup-%02d", i))
		wg.Add(1)
		go func(tok string) {
			defer wg.Done()
			raw := compactRPC(t, l.env, tok, "tools/call", obj{"name": "task", "arguments": obj{"action": "dispatch", "decisionSeq": result["seq"]}})
			got, ok := raw["result"].(obj)
			if !ok || got["isError"] != false {
				t.Error("no dispatch receipt", raw)
				return
			}
			receipts <- got["structuredContent"].(obj)["taskId"].(string)
		}(a.token)
	}
	wg.Wait()
	close(receipts)
	var child string
	for ref := range receipts {
		if child != "" && child != ref {
			t.Fatal("different child ids")
		}
		child = ref
	}
	if child == "" {
		t.Fatal("no dispatch")
	}
	var count int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM task_parents WHERE parent_id=?", id).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}

func TestCompactProposalScopeAndExpiry(t *testing.T) {
	l, c, r, id := rulingLab(t)
	evidence := func() any {
		return l.lead.send(l.ws, obj{"text": "workspace evidence", "ignoreNew": true})["message"].(obj)["seq"]
	}
	args := obj{"action": "propose", "taskId": id, "scopeVersion": 1, "evidenceSeq": evidence()}
	receipt := compactCall(t, l.env, c.token, "task", args, false)["structuredContent"].(obj)
	args["evidenceSeq"] = evidence()
	compactCall(t, l.env, c.token, "task", args, true)
	rc := planningRun(t, r, l.src, receipt["seq"], "review-after-expiry")
	if _, err := l.s.db.W.Exec("UPDATE work_rulings SET expires_at=1"); err != nil {
		t.Fatal(err)
	}
	compactCall(t, l.env, rc.token, "task", obj{"action": "decide", "requestSeq": receipt["seq"], "verdict": "approve"}, true)
}

func TestCompactActiveReturnHoldsRecovery(t *testing.T) {
	l, c := compactLab(t)
	n := l.u.send(l.ws, obj{"text": "@Coordinator review recent evidence", "ignoreNew": true})["message"].(obj)["seq"]
	root := goalTask(l.u, l.ws, obj{"title": "existing task", "sourceSeq": n, "goal": "one authorised item", "checkpoint": "do next", "status": "doing", "assigneeId": l.lead.id})
	compactCall(t, l.env, c.token, "task", obj{"action": "create", "title": "current check", "returnTaskId": root, "sourceSeq": l.sourceSeqForTest(t), "dependsOn": []string{}}, false)
	for _, sql := range []string{"update tasks set updated_at=1 where id=?", "update task_checkpoints set changed_at=1 where task_id=?"} {
		if _, err := l.s.db.W.Exec(sql, root); err != nil {
			t.Fatal(err)
		}
	}
	l.s.resumeUnclaimedGoals()
	var count int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM messages WHERE group_id=? AND json_extract(meta,'$.type') IN ('followup_gap','plan')", l.ws).Scan(&count); err != nil || count != 0 {
		t.Fatal("parallel recovery while waiting on linked work", count, err)
	}
}
