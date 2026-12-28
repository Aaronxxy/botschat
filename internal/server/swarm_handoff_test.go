package server

import (
	"testing"
	"time"
)

func TestPilotStatusDirection(t *testing.T) {
	for _, s := range []string{"@PM-1 @PM-2 都在推进了吧，进展如何", "进度如何", "怎么样了？", "是不是又没有主动推进？", "@Coordinator Any updates?"} {
		if !statusOnly(s) || !inquiryOnly(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"进度如何？先暂停", "暂停了吗？先别继续", "@PM-1换方向 进度如何", "不批准", "@PM-2 不要启动", "ETA? stop", "同意吗？"} {
		if statusOnly(s) {
			t.Fatal(s)
		}
	}
	l := startPMExample(t, "2")
	time.Sleep(2 * time.Millisecond)
	seq := l.u.send(l.src, obj{"text": "@Coordinator @PM-2 都在推进了吧，进展如何", "ignoreNew": true})["message"].(obj)["seq"]
	var d bool
	if err := l.s.db.R.QueryRow("SELECT owner_direction FROM direct_requests WHERE agent_id=? AND group_id=? AND seq=?", l.lead.id, l.src, seq).Scan(&d); err != nil || d || !l.current().currentDirection(l.s.db.R) {
		t.Fatal(d, err)
	}
	l.pmJob("R3-probe")
	l.u.send(l.src, obj{"text": "@Coordinator 进度如何？先暂停", "ignoreNew": true})
	if l.current().currentDirection(l.s.db.R) {
		t.Fatal("pause lost")
	}
}

const summaryExec = "completion-turn-1234"

func blockedSummary(t *testing.T) (*swarmLab, *client, string, int64) {
	t.Helper()
	l := newSwarmLab(t, "A")
	allowRepairForLab(t, l)
	parent := goalTask(l.u, l.ws, obj{"title": "parent", "assigneeId": l.lead.id, "status": "doing"})
	l.start(stepSpec("A"))
	l.finish("A")
	var ev, seq int64
	if err := l.s.db.R.QueryRow("SELECT id,message_seq FROM swarm_events WHERE kind='complete' AND run_id=?", l.id).Scan(&ev, &seq); err != nil {
		t.Fatal(err)
	}
	c := planningRun(t, l.lead, l.ws, seq, summaryExec)
	if l.lead.ok("POST", execPath, obj{"op": "turn", "eventId": ev, "executionId": summaryExec})["allow"] != true {
		t.Fatal("summary denied")
	}
	c.ok("PATCH", "/tasks/"+parent, obj{"status": "blocked", "blockedBy": "pending roadmap choice", "progress": "completed validation"})
	return l, c, parent, ev
}
func reportSummary(l *swarmLab, ev int64) obj {
	return l.lead.ok("POST", execPath, obj{"op": "report", "eventId": ev, "executionId": summaryExec, "state": "ok"})
}
func TestPilotHandoff(t *testing.T) {
	for _, restart := range []bool{false, true} {
		l, _, parent, ev := blockedSummary(t)
		if restart {
			repairPairs = ""
		}
		reportSummary(l, ev)
		if restart {
			if l.notifications("", "handoff") != 0 {
				t.Fatal("non-pilot wake")
			}
			allowRepairForLab(t, l)
			l.s.recoverHandoffs()
		}
		if reportSummary(l, ev)["duplicate"] != true {
			t.Fatal("duplicate report")
		}
		l.s.recoverHandoffs()
		l.s.fireSwarms()
		var id, seq int64
		if err := l.s.db.R.QueryRow("SELECT id,message_seq FROM swarm_events WHERE run_id=? AND kind='handoff' AND ref=? AND task_id=? AND recipient=?", l.id, ev, parent, l.lead.id).Scan(&id, &seq); err != nil {
			t.Fatal(restart, err)
		}
		c := planningRun(t, l.lead, l.ws, seq, "handoff-turn-1234")
		if l.lead.ok("POST", execPath, obj{"op": "turn", "eventId": id, "executionId": "handoff-turn-1234"})["allow"] != true {
			t.Fatal("handoff denied")
		}
		c.ok("POST", "/groups/"+l.ws+"/decisions", obj{"taskId": parent, "question": "allow next step?", "options": []string{testDispatchChoice, "hold"}})
		l.lead.ok("POST", execPath, obj{"op": "report", "eventId": id, "executionId": "handoff-turn-1234", "state": "ok"})
		l.s.recoverHandoffs()
		if l.notifications("", "handoff") != 1 || l.notifications("", "complete") != 1 || l.notifications("A", "assign") != 1 || l.current().State != "completed" {
			t.Fatal("repeated work")
		}
	}
}
func TestPilotHandoffStops(t *testing.T) {
	for _, reason := range []string{"decision", "alarm", "frozen", "done", "direction", "changed", "created", "lateDecision", "stale", "paused", "taken_over", "activeChild", "ambiguous"} {
		t.Run(reason, func(t *testing.T) {
			l, c, parent, ev := blockedSummary(t)
			decision := func() {
				c.ok("POST", "/groups/"+l.ws+"/decisions", obj{"taskId": parent, "question": "approve?", "options": []string{"yes", "no"}})
			}
			switch reason {
			case "decision":
				decision()
			case "alarm":
				c.ok("POST", "/alarms", obj{"groupId": l.ws, "taskId": parent, "inMinutes": 30, "note": "verify delivery"})
			case "frozen":
				if _, err := l.s.db.W.Exec("UPDATE tasks SET freeze_reason='stop' WHERE id=?", parent); err != nil {
					t.Fatal(err)
				}
			case "done":
				c.ok("PATCH", "/tasks/"+parent, obj{"status": "done"})
			case "direction":
				l.u.send(l.ws, obj{"text": "@Coordinator 先暂停", "ignoreNew": true})
			case "changed":
				l.u.ok("PATCH", "/tasks/"+parent, obj{"note": "hold"})
			case "created":
				goalTask(c, l.ws, obj{"title": "next", "assigneeId": l.lead.id})
			case "paused", "taken_over":
				if _, err := l.s.db.W.Exec("INSERT OR REPLACE INTO task_checkpoints(task_id,group_id,changed_at,tracking) VALUES(?,?,?,?)", parent, l.ws, now(), reason); err != nil {
					t.Fatal(err)
				}
			case "activeChild":
				child := goalTask(l.u, l.ws, obj{"title": "in flight", "assigneeId": l.agents["A"].id, "status": "doing"})
				if _, err := l.s.db.W.Exec("INSERT INTO task_parents VALUES(?,?,'delegate')", child, parent); err != nil {
					t.Fatal(err)
				}
			case "ambiguous":
				other := goalTask(l.u, l.ws, obj{"title": "other", "assigneeId": l.lead.id, "status": "doing"})
				c.ok("PATCH", "/tasks/"+other, obj{"status": "blocked", "blockedBy": "unknown"})
			case "stale":
				repairPairs = ""
			}
			reportSummary(l, ev)
			if reason == "stale" {
				if _, err := l.s.db.W.Exec("UPDATE swarm_events SET created_at=1 WHERE id=?", ev); err != nil {
					t.Fatal(err)
				}
				allowRepairForLab(t, l)
			}
			if reason == "lateDecision" {
				decision()
				var seq int64
				if err := l.s.db.R.QueryRow("SELECT message_seq FROM swarm_events WHERE run_id=? AND kind='handoff'", l.id).Scan(&seq); err != nil || l.s.swarmCommand(l.s.db.R, l.ws, seq, l.lead.id) {
					t.Fatal("stale wake", err)
				}
				return
			}
			l.s.recoverHandoffs()
			if l.notifications("", "handoff") != 0 {
				t.Fatal("unneeded wake")
			}
		})
	}
}
