package server

import (
	"strings"
	"testing"
)

func TestContinuationReceipt(t *testing.T) {
	for _, result := range []string{"blocked", "progress", "decision", "alarm", "ownerEdit", "done", "pause", "newHold", "externalAfter"} {
		t.Run(result, func(t *testing.T) {
			l, _, parent, ev := blockedSummary(t)
			reportSummary(l, ev)
			var id, seq int64
			if err := l.s.db.R.QueryRow("SELECT id,message_seq FROM swarm_events WHERE kind='handoff'").Scan(&id, &seq); err != nil {
				t.Fatal(err)
			}
			const key = "lead-correction-1234"
			c := planningRun(t, l.lead, l.ws, seq, key)
			if l.lead.ok("POST", execPath, obj{"op": "turn", "executionId": key, "eventId": id})["allow"] != true {
				t.Fatal("denied")
			}
			c.ok("PATCH", "/tasks/"+parent, obj{"progress": "summary accepted, delivery failed"})
			switch result {
			case "blocked":
				c.ok("PATCH", "/tasks/"+parent, obj{"status": "blocked", "blockedBy": "invalid receipt"})
			case "decision":
				c.ok("POST", "/groups/"+l.ws+"/decisions", obj{"taskId": parent, "question": "allow?", "options": []string{"yes", "no"}})
			case "alarm":
				c.ok("POST", "/alarms", obj{"groupId": l.ws, "taskId": parent, "inMinutes": 30})
			case "ownerEdit":
				l.u.ok("PATCH", "/tasks/"+parent, obj{"note": "stop"})
			case "done":
				c.ok("PATCH", "/tasks/"+parent, obj{"status": "done"})
			case "pause":
				if _, err := l.s.db.W.Exec("INSERT OR REPLACE INTO task_checkpoints(task_id,group_id,changed_at,tracking) VALUES(?,?,?,'paused')", parent, l.ws, now()); err != nil {
					t.Fatal(err)
				}
			case "newHold":
				l.u.send(l.ws, obj{"text": "@Coordinator pause now", "ignoreNew": true})
			}
			req := obj{"op": "report", "executionId": key, "eventId": id, "state": "ok"}
			l.lead.ok("POST", execPath, req)
			l.lead.ok("POST", execPath, req)
			if result == "externalAfter" {
				l.u.ok("PATCH", "/tasks/"+parent, obj{"note": "hold"})
			}
			if _, err := l.s.db.W.Exec("UPDATE swarm_events SET due=1 WHERE kind='handoff_check'"); err != nil {
				t.Fatal(err)
			}
			l.s.fireSwarms()
			var sent int
			if err := l.s.db.R.QueryRow("SELECT count(*) FROM swarm_events WHERE kind='handoff_check' AND dispatch='sent'").Scan(&sent); err != nil {
				t.Fatal(err)
			}
			if (result == "blocked" || result == "progress") != (sent == 1) || sent > 1 {
				t.Fatal("correction turns", sent)
			}
		})
	}
}

func TestContinuationDelivery(t *testing.T) {
	l, c, parent, _ := blockedSummary(t)
	seq := c.send(l.ws, obj{"ignoreNew": true, "text": "Implementation and tests verified", "response": "progress"})["message"].(obj)["seq"]
	msg, bad := botTool(t, l.env, c.token, "task_update", obj{"taskId": parent, "deliverySeq": seq, "status": "done"})
	if !bad || !strings.Contains(msg, "progress") || !strings.Contains(msg, "deliverySeq") {
		t.Errorf("missing actionable recovery: %s", msg)
	}
	final := c.send(l.ws, obj{"ignoreNew": true, "text": "Final results and test artifacts verified."})["message"].(obj)["seq"]
	if _, bad = botTool(t, l.env, c.token, "task_update", obj{"taskId": parent, "deliverySeq": final}); bad {
		t.Fatal("valid delivery rejected")
	}
	var got int64
	if err := l.s.db.R.QueryRow("SELECT delivery_seq FROM tasks WHERE id=?", parent).Scan(&got); err != nil || got == 0 {
		t.Fatal(got, err)
	}
}

func TestContinuationReplan(t *testing.T) {
	for _, reason := range []string{"decision", "blocked", "paused", "dismissed", "liveChild", "awaitingReview", "pending", "direction", "stale", "revoked", "other", "nonpilot"} {
		t.Run(reason, func(t *testing.T) {
			l, c, parent, ev := blockedSummary(t)
			seq := l.u.send(l.src, obj{"text": "@Coordinator continue the approved work"})["message"].(obj)["seq"]
			ac := planningRun(t, l.lead, l.src, seq, "initial-roadmap-123")
			root := goalTask(ac, l.src, obj{"title": "independent", "goal": "verify approved work", "sourceSeq": seq, "checkpoint": "verify next item", "assigneeId": l.lead.id, "status": "doing"})
			switch reason {
			case "paused":
				l.u.ok("PATCH", "/tasks/"+root, obj{"tracking": "paused"})
			case "dismissed":
				l.u.ok("PATCH", "/tasks/"+root, obj{"checkpoint": ""})
			case "liveChild":
				goalTask(l.u, l.src, obj{"title": "active", "parentTaskId": root, "status": "doing"})
			case "awaitingReview":
				d := ac.send(l.src, obj{"ignoreNew": true, "text": "delivery for independent verification"})["message"].(obj)["seq"]
				ac.ok("PATCH", "/tasks/"+root, obj{"independentReview": true, "deliverySeq": d})
			case "pending":
				ac.ok("POST", "/groups/"+l.src+"/decisions", obj{"taskId": root, "question": "go?", "options": []string{"yes", "no"}})
			case "direction":
				l.u.send(l.src, obj{"text": "@Coordinator stop now", "ignoreNew": true})
			case "nonpilot":
				repairPairs = ""
			case "other":
				if _, err := l.s.db.W.Exec("UPDATE tasks SET assignee_id=? WHERE id=?", l.u.id, root); err != nil {
					t.Fatal(err)
				}
			}
			if reason != "blocked" {
				c.ok("POST", "/groups/"+l.ws+"/decisions", obj{"taskId": parent, "question": "need source approval?", "options": []string{"yes", "no"}})
			}
			reportSummary(l, ev)
			for range 2 {
				l.lead.ok("POST", "/runs", obj{"groupId": l.ws, "executionId": summaryExec, "ok": true})
			}
			var n int
			var notice int64
			var body string
			if err := l.s.db.R.QueryRow("SELECT count(*),coalesce(max(seq),0),coalesce(max(body),'') FROM messages WHERE group_id=? AND kind='system' AND json_extract(meta,'$.type')='plan' AND json_extract(meta,'$.taskId')=?", l.src, root).Scan(&n, &notice, &body); err != nil {
				t.Fatal(err)
			}
			want := reason == "decision" || reason == "blocked" || reason == "stale" || reason == "revoked"
			if (n == 1) != want || n > 1 || strings.Contains(body, parent) || strings.Contains(body, l.ws) {
				t.Fatal(reason, n, body)
			}
			if !want {
				return
			}
			if reason == "stale" {
				l.u.ok("PATCH", "/tasks/"+root, obj{"tracking": "taken_over"})
			}
			if reason == "revoked" {
				l.u.send(l.src, obj{"text": "@Coordinator stop", "ignoreNew": true})
			}
			rt := l.lead.ok("POST", "/run-tokens", obj{"groupId": l.src, "fromSeq": notice, "untilSeq": notice, "throughSeq": notice, "executionId": "plan-next-123456"})
			if (rt["commander"] == true) != (reason != "stale" && reason != "revoked") {
				t.Fatal("wrong admission", rt["commander"])
			}
		})
	}
}

func TestContinuationRestart(t *testing.T) {
	l, _, parent, ev := blockedSummary(t)
	reportSummary(l, ev)
	var id, seq int64
	if err := l.s.db.R.QueryRow("SELECT id,message_seq FROM swarm_events WHERE kind='handoff'").Scan(&id, &seq); err != nil {
		t.Fatal(err)
	}
	const key = "handoff-legacy-123"
	c := planningRun(t, l.lead, l.ws, seq, key)
	l.lead.ok("POST", execPath, obj{"op": "turn", "executionId": key, "eventId": id})
	c.ok("PATCH", "/tasks/"+parent, obj{"status": "blocked", "blockedBy": "delivery failed"})
	repairPairs = ""
	l.lead.ok("POST", execPath, obj{"op": "report", "executionId": key, "eventId": id, "state": "ok"})
	if _, err := l.s.db.W.Exec("UPDATE swarm_runs SET updated_at=1 WHERE id=?", l.id); err != nil {
		t.Fatal(err)
	}
	allowRepairForLab(t, l)
	l.s.recoverHandoffs()
	l.s.recoverHandoffs()
	var n int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM swarm_events WHERE kind='handoff_check' AND dispatch='pending'").Scan(&n); err != nil || n != 1 {
		t.Fatal(err, n)
	}
}

func TestContinuationOrdinary(t *testing.T) {
	for _, kind := range []string{"decision", "blocked", "done", "progress", "stop", "review", "inquiry", "invalidSource", "frozen", "dependency", "claimed", "stale"} {
		t.Run(kind, func(t *testing.T) {
			l := newSwarmLab(t, "A")
			allowRepairForLab(t, l)
			source := "@Coordinator verify the release in the sandbox"
			if kind == "inquiry" {
				source = "@Coordinator why was this delayed?"
			}
			seq := l.u.send(l.src, obj{"text": source})["message"].(obj)["seq"]
			ac := planningRun(t, l.lead, l.src, seq, "initial-roadmap-123")
			fields := obj{"title": "roadmap", "goal": "verify inputs", "sourceSeq": seq, "checkpoint": "verify", "assigneeId": l.lead.id, "status": "doing"}
			if kind == "dependency" {
				fields["dependsOn"] = []string{goalTask(l.u, l.src, obj{"title": "pending prerequisite"})}
			}
			root := goalTask(ac, l.src, fields)
			if kind == "invalidSource" {
				if _, err := l.s.db.W.Exec("UPDATE messages SET recalled_at=? WHERE group_id=? AND seq=?", now(), l.src, seq); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "frozen" {
				if _, err := l.s.db.W.Exec("UPDATE tasks SET freeze_reason='hold' WHERE id=?", root); err != nil {
					t.Fatal(err)
				}
			}
			const key = "ordinary-lead-1234"
			trig := l.u.send(l.ws, obj{"text": "@Coordinator verify result", "ignoreNew": true})["message"].(obj)["seq"]
			c := planningRun(t, l.lead, l.ws, trig, key)
			parent := goalTask(c, l.ws, obj{"title": "one local item", "assigneeId": l.lead.id, "status": "doing"})
			switch kind {
			case "decision":
				c.ok("POST", "/groups/"+l.ws+"/decisions", obj{"taskId": parent, "question": "authorize?", "options": []string{"yes", "no"}})
			case "done":
				c.ok("PATCH", "/tasks/"+parent, obj{"status": "done"})
			case "progress":
				c.ok("PATCH", "/tasks/"+parent, obj{"progress": "generating inputs"})
			case "review":
				d := c.send(l.ws, obj{"text": "One final evidence item", "ignoreNew": true})["message"].(obj)["seq"]
				c.ok("PATCH", "/tasks/"+parent, obj{"deliverySeq": d, "independentReview": true})
			default:
				c.ok("PATCH", "/tasks/"+parent, obj{"status": "blocked", "blockedBy": "waiting for local inputs"})
			}
			if kind == "stop" {
				l.u.send(l.ws, obj{"text": "@Coordinator stop all", "ignoreNew": true})
			}
			for range 2 {
				l.lead.ok("POST", "/runs", obj{"groupId": l.ws, "executionId": key, "ok": true})
			}
			var n int
			var notice int64
			if err := l.s.db.R.QueryRow("SELECT count(*),coalesce(max(seq),0) FROM messages WHERE group_id=? AND json_extract(meta,'$.type')='plan'", l.src).Scan(&n, &notice); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "decision", "blocked", "done", "review", "claimed", "stale":
				if n != 1 {
					t.Fatalf("%s: expected 1 planning turn, got %d", kind, n)
				}
			default:
				if n != 0 {
					t.Fatalf("%s: unexpected planning turn", kind)
				}
			}
			if kind == "claimed" {
				planningRun(t, l.lead, l.src, notice, "consume-checkpoint-123")
				l.lead.ok("POST", "/runs", obj{"groupId": l.src, "executionId": "consume-checkpoint-123", "ok": true, "planSeq": notice})
				if l.s.planCommand(l.s.db.R, l.src, notice, l.lead.id) {
					t.Fatal("completed turn still actionable")
				}
			}
			if kind == "stale" {
				l.u.ok("PATCH", "/tasks/"+root, obj{"note": "updated"})
				if l.s.planCommand(l.s.db.R, l.src, notice, l.lead.id) {
					t.Fatal("stale turn still actionable")
				}
			}
		})
	}
}

func TestContinuationFinal(t *testing.T) {
	l, c, parent, _ := blockedSummary(t)
	args := obj{"groupId": l.ws, "text": "initial progress", "response": "progress"}
	send := func() (string, bool) { return botTool(t, l.env, c.token, "send_message", args) }
	if msg, bad := send(); bad {
		t.Fatal(msg)
	}
	args["text"] = "reworded progress"
	if msg, bad := send(); !bad || !strings.Contains(msg, "final") {
		t.Errorf("second progress: %s", msg)
	}
	args["response"] = "final"
	args["text"] = "completed verification, tests passed"
	if msg, bad := send(); bad {
		t.Fatal(msg)
	}
	var seq int64
	var n int
	if err := l.s.db.R.QueryRow("select max(seq),count(*) from messages where group_id=? and author_id=?", l.ws, l.lead.id).Scan(&seq, &n); err != nil || n != 2 {
		t.Fatal(err, n)
	}
	if msg, bad := botTool(t, l.env, c.token, "task_update", obj{"taskId": parent, "deliverySeq": seq}); bad {
		t.Fatal(msg)
	}
}

func TestContinuationAlarmList(t *testing.T) {
	l, c, _, _ := blockedSummary(t)
	if msg, bad := botTool(t, l.env, c.token, "wake_me", obj{"action": "list", "groupId": l.ws, "inMinutes": 10, "note": "list existing alarms"}); bad {
		t.Fatal(msg)
	}
	var n int
	if err := l.s.db.R.QueryRow("select count(*) from alarms where agent_id=?", l.lead.id).Scan(&n); err != nil || n != 0 {
		t.Fatal(err, n)
	}
}
