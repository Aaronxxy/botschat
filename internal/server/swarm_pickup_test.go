package server

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPilotDecisionPickup(t *testing.T) {
	for _, k := range []string{"status", "hold", "declined"} {
		t.Run(k, func(t *testing.T) {
			opt := 0
			if k == "declined" {
				opt = 1
			}
			l, _, req := pilotDecision(t, testDispatchChoice, obj{"option": opt})
			body := "@Coordinator 现在到哪一步了？"
			if k == "hold" {
				body += " 先暂停"
			}
			seq := l.u.send(l.src, obj{"text": body, "ignoreNew": true})["message"].(obj)["seq"]
			c := planningRun(t, l.lead, l.src, seq, "combined-turn-12345")
			pending, err := dispatchInbox(l.s.db.R, l.lead.id, "", 0, 0)
			if err != nil || (len(pending) == 1) != (k == "status") {
				t.Fatal(pending, err)
			}
			_, bad := botTool(t, l.env, c.token, "swarm", req)
			if bad != (k != "status") {
				t.Fatal("wrong dispatch outcome")
			}
			if xs, err := dispatchInbox(l.s.db.R, l.lead.id, "", 0, 0); err != nil || len(xs) != 0 {
				t.Fatal("residual dispatch", xs, err)
			}
		})
	}
}

func TestPilotReviewAndOrigin(t *testing.T) {
	l := newSwarmLab(t, "AB")
	allowRepairForLab(t, l)
	prev := reviewPairs
	t.Cleanup(func() { reviewPairs = prev })
	reviewPairs = l.lead.id + "=" + l.agents["B"].id
	seq := l.u.send(l.src, obj{"text": "@Coordinator 核验范围"})["message"].(obj)["seq"]
	c := planningRun(t, l.lead, l.src, seq, "prepare-card-12345")
	parent := goalTask(c, l.src, obj{"title": "parent", "assigneeId": l.lead.id, "status": "doing", "risk": "medium", "sourceSeq": seq, "goal": "verify results", "checkpoint": "do not duplicate handoff"})
	card := c.ok("POST", "/groups/"+l.src+"/decisions", obj{"taskId": parent, "question": "scope?", "options": []string{"批准派工：仅二组侧执行，复核只读审查代码差异和回执", "hold"}})["decision"].(obj)
	answer := l.u.ok("POST", "/decisions/"+card["id"].(string)+"/answer", obj{"option": 0})["message"].(obj)["seq"]
	c = planningRun(t, l.lead, l.src, answer, "approved-turn-1234")
	body, bad := botTool(t, l.env, c.token, "swarm", obj{"action": "start", "sourceSeq": answer, "goal": "sample", "steps": []swarmSpec{stepSpec("A")}})
	var resp struct{ Run swarmRun }
	if bad || json.Unmarshal([]byte(body), &resp) != nil || resp.Run.Steps[0].Reviewer != l.agents["B"].id {
		t.Fatal(body)
	}
	l.id = resp.Run.ID
	c.ok("PATCH", "/tasks/"+parent, obj{"progress": "in progress after dispatch"})
	l.patch("A", obj{"status": "doing"})
	l.deliver("A")
	v := l.current().step("A")
	l.agents["B"].ok("PATCH", "/tasks/"+v.Task, obj{"scopeVersion": v.Version, "review": "pass", "note": "verified"})
	var event int64
	if err := l.s.db.R.QueryRow("SELECT id FROM swarm_events WHERE run_id=? AND kind='complete'", l.id).Scan(&event); err != nil {
		t.Fatal(err)
	}
	l.lead.ok("POST", execPath, obj{"op": "turn", "eventId": event, "executionId": summaryExec})
	reportSummary(l, event)
	var dup int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM messages WHERE group_id=? AND json_extract(meta,'$.type')='plan'", l.src).Scan(&dup); err != nil || dup != 0 {
		t.Fatal("duplicate planning turn for the same active handoff", err, dup)
	}
	var h, source int64
	var task string
	if err := l.s.db.R.QueryRow("SELECT id,message_seq,task_id FROM swarm_events WHERE run_id=? AND kind='handoff'", l.id).Scan(&h, &source, &task); err != nil || task != "" {
		t.Fatal(err, task)
	}
	var correct bool
	if err := l.s.db.R.QueryRow("SELECT json_extract(meta,'$.taskId')=? FROM messages WHERE group_id=? AND seq=?", parent, l.src, source).Scan(&correct); err != nil || !correct {
		t.Fatal("wrong room", err)
	}
	follow := planningRun(t, l.lead, l.src, source, "origin-turn-1234")
	if l.lead.ok("POST", execPath, obj{"op": "turn", "eventId": h, "executionId": "origin-turn-1234"})["allow"] != true {
		t.Fatal("handoff denied")
	}
	follow.ok("PATCH", "/tasks/"+parent, obj{"note": "handled original"})
	l.lead.ok("POST", execPath, obj{"op": "report", "state": "ok", "eventId": h, "executionId": "origin-turn-1234"})
	var n int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM swarm_events WHERE kind='handoff_check'").Scan(&n); err != nil || n != 1 {
		t.Fatal("a note alone cannot settle the source task", err, n)
	}
}

func TestPilotRecoveryBound(t *testing.T) {
	l, _, _, ev := blockedSummary(t)
	l.u.send(l.src, obj{"text": "@Coordinator 整理其他项目", "ignoreNew": true})
	l.lead.ok("POST", execPath, obj{"op": "report", "state": "failed", "eventId": ev, "executionId": summaryExec})
	for _, kind := range []string{"handoff", "handoff_check"} {
		if _, err := l.s.db.W.Exec("UPDATE swarm_events SET due=1 WHERE kind=? AND dispatch='pending'", kind); err != nil {
			t.Fatal(err)
		}
		l.s.fireSwarms()
		var id int64
		if err := l.s.db.R.QueryRow("SELECT id FROM swarm_events WHERE kind=? AND dispatch='sent'", kind).Scan(&id); err != nil {
			t.Fatal(kind, err)
		}
		req := obj{"eventId": id, "op": "turn", "executionId": "exec-123456-" + kind}
		if l.lead.ok("POST", execPath, req)["allow"] != true {
			t.Fatal(kind)
		}
		req["op"], req["state"] = "report", "ok"
		l.lead.ok("POST", execPath, req)
	}
	l.s.recoverHandoffs()
	var n int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM swarm_events WHERE kind LIKE 'handoff%'").Scan(&n); err != nil || n != 2 {
		t.Fatal("unexpected retries", err, n)
	}
}

func TestPilotDeferredExit(t *testing.T) {
	for _, k := range []string{"resume", "pause", "newJob"} {
		t.Run(k, func(t *testing.T) {
			l := startPMExample(t, "2")
			var source int64
			if err := l.s.db.R.QueryRow("SELECT message_seq FROM swarm_events WHERE run_id=? AND kind='assign'", l.id).Scan(&source); err != nil {
				t.Fatal(err)
			}
			rt := planningRun(t, l.agents["A"], l.ws, source, "new-job-123456")
			id, sec := l.pmJob("R3-probe")
			time.Sleep(2 * time.Millisecond)
			seq := l.u.send(l.src, obj{"text": "@Coordinator 核查本轮耗时和条件", "ignoreNew": true})["message"].(obj)["seq"]
			l.pmExit(id, sec, 0)
			l.s.fireSwarms()
			if l.notifications("R3", "job_receipt") != 0 {
				t.Fatal("premature wake")
			}
			if k == "pause" {
				l.control("pause", "")
			}
			l.lead.send(l.src, obj{"text": "已核实当前状态和耗时", "replyTo": seq, "ignoreNew": true})
			if k == "newJob" {
				rt.ok("POST", "/jobs", obj{"groupId": l.ws, "swarmTask": l.current().step("R3").Task, "label": "new work"})
			}
			if _, err := l.s.db.W.Exec("UPDATE swarm_events SET due=1 WHERE kind='job_receipt'"); err != nil {
				t.Fatal(err)
			}
			l.s.fireSwarms()
			l.s.fireSwarms()
			if k != "resume" {
				if l.notifications("R3", "job_receipt") != 0 {
					t.Fatal("stale wake")
				}
				return
			}
			var e int64
			if err := l.s.db.R.QueryRow("SELECT id FROM swarm_events WHERE kind='job_receipt' AND dispatch='sent'").Scan(&e); err != nil || l.notifications("R3", "job_receipt") != 1 {
				t.Fatal(err)
			}
			if l.agents["A"].ok("POST", execPath, obj{"op": "turn", "eventId": e, "executionId": "result-only-1234"})["allow"] != true {
				t.Fatal("no receipt")
			}
		})
	}
}
