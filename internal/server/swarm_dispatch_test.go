package server

import (
	"encoding/json"
	"testing"
)

const testDispatchChoice = "批准派工：仅在独立副本验证并独审，不放行批跑"

func pilotDecision(t *testing.T, choice string, answer obj) (*swarmLab, *client, obj) {
	t.Helper()
	l := newSwarmLab(t, "AB")
	allowRepairForLab(t, l)
	src := l.u.send(l.src, obj{"text": "@Coordinator 核对范围"})["message"].(obj)["seq"]
	lead := planningRun(t, l.lead, l.src, src, "opening-execution-01")
	id := goalTask(lead, l.src, obj{"title": "Investigate", "assigneeId": l.lead.id, "independentReview": true})
	card := lead.ok("POST", "/groups/"+l.src+"/decisions", obj{"taskId": id, "question": "Allow this scoped change?", "options": []string{choice, "不批准"}})["decision"].(obj)
	selected := l.u.ok("POST", "/decisions/"+card["id"].(string)+"/answer", answer)["message"].(obj)["seq"]
	run := planningRun(t, l.lead, l.src, selected, "decision-execution-01")
	step := stepSpec("A")
	step.Risk = "high"
	step.Reviewer = l.agents["B"].id
	step.Repair = &swarmRepair{Brief: "no automatic repair", ExitCode: 76}
	return l, run, obj{"action": "start", "sourceSeq": selected, "taskId": id, "goal": "model goal", "steps": []swarmSpec{step}}
}

func TestSwarmDispatchDecision(t *testing.T) {
	l, c, req := pilotDecision(t, testDispatchChoice, obj{"option": 0})
	var n int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM direct_requests WHERE group_id=? AND seq=?", l.src, req["sourceSeq"]).Scan(&n); err != nil || n != 0 {
		t.Fatal("unexpected generic request", n, err)
	}
	for i := 0; i < 2; i++ {
		body, bad := botTool(t, l.env, c.token, "swarm", req)
		var got struct{ Run swarmRun }
		if bad || json.Unmarshal([]byte(body), &got) != nil || got.Run.ID == "" {
			t.Fatal(body)
		}
		if i == 1 && got.Run.ID != l.id {
			t.Fatal("duplicate dispatch")
		}
		l.id = got.Run.ID
	}
	r := l.current()
	step := r.step("A")
	if r.Goal != testDispatchChoice || step.Risk != "high" || step.Repair != nil || step.Reviewer != l.agents["B"].id || l.notifications("A", "assign") != 1 {
		t.Fatal("dispatch scope", r, step)
	}
	l.patch("A", obj{"status": "doing"})
	if _, err := l.s.db.W.Exec("UPDATE tasks SET freeze_reason='hold' WHERE id=?", req["taskId"]); err != nil {
		t.Fatal(err)
	}
	if l.s.swarmLeader(l.s.db.R, r) {
		t.Fatal("frozen source remained valid")
	}
}

func TestSwarmDispatchDeny(t *testing.T) {
	for _, k := range []string{"decline", "freeText", "note", "generic", "old", "task", "scope", "recalled", "noReview", "newer", "otherWorker"} {
		t.Run(k, func(t *testing.T) {
			opt, answer := testDispatchChoice, obj{"option": 0}
			switch k {
			case "decline":
				answer = obj{"option": 1}
			case "freeText":
				answer = obj{"text": opt}
			case "note":
				answer["text"] = "等待通知"
			case "generic":
				opt = "上午"
			}
			l, c, req := pilotDecision(t, opt, answer)
			var err error
			switch k {
			case "old":
				_, err = l.s.db.W.Exec("UPDATE decisions SET details=NULL WHERE group_id=?", l.src)
			case "task":
				req["taskId"] = "t_other"
			case "scope":
				_, err = l.s.db.W.Exec("UPDATE tasks SET scope_version=scope_version+1 WHERE id=?", req["taskId"])
			case "recalled":
				_, err = l.s.db.W.Exec("UPDATE messages SET recalled_at=? WHERE group_id=? AND seq=?", now(), l.src, req["sourceSeq"])
			case "noReview":
				req["steps"] = []swarmSpec{stepSpec("A")}
			case "otherWorker":
				v := stepSpec("B")
				v.Risk = "high"
				v.Reviewer = l.agents["A"].id
				req["steps"] = []swarmSpec{v}
			case "newer":
				l.u.send(l.src, obj{"text": "@Coordinator stop this work", "ignoreNew": true})
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, bad := botTool(t, l.env, c.token, "swarm", req); !bad {
				t.Fatal("unexpected grant")
			}
			if len(l.u.ok("GET", "/swarms", nil)["runs"].([]any)) != 0 {
				t.Fatal("side effect")
			}
		})
	}
}

func TestSwarmDispatchInquiry(t *testing.T) {
	l := newSwarmLab(t, "AB")
	allowRepairForLab(t, l)
	for i, text := range []string{"那怎么办？", "什么叫派工被拒绝", "进度如何", "不要派工", "Why did this fail?", "请按已经批准的范围分工并独立审核"} {
		seq := l.u.send(l.src, obj{"text": "@Coordinator " + text, "ignoreNew": true})["message"].(obj)["seq"]
		c := planningRun(t, l.lead, l.src, seq, "inquiry-execution-0"+string(rune('a'+i)))
		v := stepSpec("A")
		v.Reviewer = l.agents["B"].id
		v.Risk = "high"
		v.Repair = &swarmRepair{}
		body, bad := botTool(t, l.env, c.token, "swarm", obj{"action": "start", "sourceSeq": seq, "goal": "scope", "steps": []swarmSpec{v}})
		if bad != (i < 5) {
			t.Fatal(text, body)
		}
	}
}
