package server

import (
	"strings"
	"testing"
)

func TestRunTokenAdvertisesWakeListSemanticsOnlyForPilotCommanders(t *testing.T) {
	l, _ := compactLab(t)
	seq := l.sourceSeqForTest(t)
	rt := l.lead.ok("POST", "/run-tokens", obj{
		"groupId": l.src, "fromSeq": seq, "untilSeq": seq, "throughSeq": seq,
		"executionId": "wake-list-capability-01",
	})
	if rt["commander"] != true || rt["wakeListReadOnly"] != true {
		t.Fatalf("pilot commander token did not advertise action-aware alarm listing: %v", rt)
	}

	helper := l.agents["A"]
	l.u.ok("POST", "/groups/"+l.src+"/members", obj{"agentId": helper.id})
	n := l.u.send(l.src, obj{"text": "@GroupA inspect this", "ignoreNew": true})["message"].(obj)["seq"]
	ordinary := helper.ok("POST", "/run-tokens", obj{
		"groupId": l.src, "fromSeq": n, "untilSeq": n, "throughSeq": n,
		"executionId": "wake-list-ordinary-01",
	})
	if ordinary["commander"] != true || ordinary["wakeListReadOnly"] == true {
		t.Fatalf("ordinary commander was given the pilot-only capability: %v", ordinary)
	}

	peer := l.agent(l.u, "Peer", l.src)
	restrictedSeq := peer.send(l.src, obj{"text": "@Coordinator check this", "ignoreNew": true})["message"].(obj)["seq"]
	restricted := l.lead.ok("POST", "/run-tokens", obj{
		"groupId": l.src, "fromSeq": restrictedSeq, "untilSeq": restrictedSeq,
		"throughSeq": restrictedSeq, "executionId": "wake-list-restricted-01",
	})
	if restricted["commander"] != false || restricted["wakeListReadOnly"] == true {
		t.Fatalf("restricted token was given write-capable list semantics: %v", restricted)
	}
}

func TestWakeToolDescriptionExplainsActionFields(t *testing.T) {
	l, c := compactLab(t)
	tools := compactRPC(t, l.env, c.token, "tools/list", nil)["result"].(obj)["tools"].([]any)
	var description string
	for _, raw := range tools {
		tool := raw.(obj)
		if tool["name"] == "wake_me" {
			description = tool["description"].(string)
			break
		}
	}
	if description == "" || !strings.Contains(description, "action=list 只查") ||
		!strings.Contains(description, "重试时删除不用的字段") || !strings.Contains(description, "action=cancel 只填 cancel") {
		t.Fatalf("wake_me guidance does not explain action-specific fields: %q", description)
	}
}

// Reproduce clients that send the entire advertised read-tool property
// set on every action, including filters belonging to other reads.
func TestCompactReadPadding(t *testing.T) {
	l, pm := compactLab(t)
	goalTask(pm, l.src, obj{"title": "local proof", "assigneeId": l.lead.id, "status": "doing"})
	goalTask(l.u, l.src, obj{"title": "someone elses proof", "assigneeId": l.u.id, "status": "doing"})
	goalTask(l.u, l.ws, obj{"title": "private proof", "assigneeId": l.lead.id, "status": "doing"})
	pm.ok("POST", "/alarms", obj{"inMinutes": 30, "note": "local reminder"})
	l.lead.ok("POST", "/alarms", obj{"groupId": l.ws, "inMinutes": 30, "note": "private reminder"})
	for _, act := range []string{"snapshot", "tasks", "alarms", "team"} {
		t.Run(act, func(t *testing.T) {
			fields := obj{"action": act, "groupId": l.src, "exceptionsOnly": act == "team", "hours": 24, "mine": true, "status": "open"}
			got := resultText(compactCall(t, l.env, pm.token, "work_status", fields, false))
			if strings.Contains(got, "private proof") || strings.Contains(got, "private reminder") {
				t.Fatal("wrong group", got)
			}
			switch act {
			case "tasks":
				if !strings.Contains(got, "local proof") || strings.Contains(got, "someone elses proof") {
					t.Fatal("lost selected task filter", got)
				}
			case "snapshot":
				if !strings.Contains(got, "local proof") || !strings.Contains(got, "someone elses proof") || !strings.Contains(got, "local reminder") {
					t.Fatal("snapshot was narrowed", got)
				}
			case "alarms":
				if !strings.Contains(got, "local reminder") || strings.Contains(got, "local proof") {
					t.Fatal("wrong operation", got)
				}
			}
		})
	}
	t.Run("lookup", func(t *testing.T) {
		l.u.send(l.src, obj{"text": "Local needle", "ignoreNew": true})
		got := resultText(compactCall(t, l.env, pm.token, "lookup", obj{"action": "messages", "groupId": l.src, "fileId": "", "query": "needle", "from": "", "after": 0, "before": 99999, "limit": 10}, false))
		if !strings.Contains(got, "Local needle") {
			t.Fatal("missing message hit", got)
		}
	})
	t.Run("empty_group", func(t *testing.T) {
		compactCall(t, l.env, pm.token, "work_status", obj{"action": "tasks", "groupId": "", "hours": 1, "mine": false, "status": "open", "exceptionsOnly": false}, false)
	})
}

func TestCompactReadPaddingBoundaries(t *testing.T) {
	l, pm := compactLab(t)
	for _, args := range []obj{
		{"action": "team", "groupId": l.ws, "exceptionsOnly": false, "mine": true, "status": "open", "hours": 24},
		{"action": "snapshot", "groupId": l.ws}, {"action": "tasks", "groupId": l.ws, "hours": 24},
		{"action": "alarms", "groupId": l.ws, "mine": false}, {"action": "snapshot", "groupId": nil},
		{"action": "tasks", "hours": nil}, {"action": "snapshot", "mine": "true"},
		{"action": "snapshot", "hours": -1}, {"action": "alarms", "status": "unknown"},
		{"action": "snapshot", "cancel": "al_missing"}, {"action": "snapshot", "deliverySeq": 0},
		{"action": "snapshot", "unexpected": ""}, {"action": "deliver", "hours": 24},
	} {
		compactCall(t, l.env, pm.token, "work_status", args, true)
	}
	for _, args := range []obj{
		{"action": "messages", "fileId": "f_other", "query": "needle"}, {"action": "messages", "fileId": nil, "query": "needle"},
		{"action": "messages", "fileId": "", "groupId": l.ws, "query": "needle"}, {"action": "messages", "fileId": ""},
		{"action": "messages", "fileId": "", "query": "needle", "text": "not a write"},
	} {
		compactCall(t, l.env, pm.token, "lookup", args, true)
	}
	compactCall(t, l.env, pm.token, "message", obj{"action": "send", "text": "must not send", "fromGroupId": "", "seqs": []int{1}}, true)
	compactCall(t, l.env, pm.token, "task", obj{"action": "create", "title": "must not create", "hours": 12, "dependsOn": []string{}}, true)
	var count int
	if err := l.s.db.R.QueryRow("SELECT (SELECT count(*) FROM messages WHERE group_id=? AND author_id=?)+(SELECT count(*) FROM tasks WHERE group_id=?)", l.src, l.lead.id, l.src).Scan(&count); err != nil || count != 0 {
		t.Fatal("unexpected side effect", count, err)
	}
}

// The client also echoes the current room on updates, and the exact
// reply sequence as a one-item list on same-room sends. Neither may
// become an independent target, cross-room edit or forward.
func TestCompactRedundantLocalFields(t *testing.T) {
	l, pm := compactLab(t)
	local := goalTask(pm, l.src, obj{"title": "local task", "assigneeId": l.lead.id, "status": "doing"})
	other := goalTask(l.u, l.ws, obj{"title": "outside task", "assigneeId": l.lead.id, "status": "doing"})
	source := l.sourceSeqForTest(t)
	for _, bad := range []obj{
		{"action": "update", "taskId": local, "groupId": l.ws, "scopeVersion": 1, "progress": "must fail"},
		{"action": "update", "taskId": other, "groupId": l.src, "scopeVersion": 1, "progress": "must fail"},
		{"action": "update", "taskId": local, "groupId": l.src, "scopeVersion": 2, "progress": "must fail"},
		{"action": "update", "taskId": local, "groupId": l.src, "scopeVersion": 1, "progress": "must fail", "verdict": "approve"},
		{"action": "update", "taskId": local, "groupId": l.src, "returnSeq": source, "progress": "must fail"},
		{"action": "update", "taskId": local, "groupId": l.src, "review": "pass", "progress": "must fail"},
	} {
		compactCall(t, l.env, pm.token, "task", bad, true)
	}
	for _, id := range []string{local, other} {
		if card, err := l.s.loadTask(l.s.db.R, id); err != nil || card.Progress != "" || card.Status != "doing" {
			t.Fatal("invalid update applied")
		}
	}
	for _, bad := range []obj{
		{"groupId": l.ws}, {"fromGroupId": l.ws}, {"seqs": []int64{source + 1}}, {"seqs": []int64{source, source + 1}},
		{"seqs": nil}, {"replyTo": 0}, {"action": "forward"}, {"seqs": []string{"x"}}, {"fileId": "f_bad"},
	} {
		fields := obj{"action": "send", "groupId": l.src, "text": "must fail", "replyTo": source, "seqs": []int64{source}, "fromGroupId": ""}
		for k, v := range bad {
			fields[k] = v
		}
		compactCall(t, l.env, pm.token, "message", fields, true)
	}
	var n int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM messages WHERE author_id=?", l.lead.id).Scan(&n); err != nil || n != 0 {
		t.Fatal("unexpected send", n, err)
	}
	t.Run("update", func(t *testing.T) {
		compactCall(t, l.env, pm.token, "task", obj{"action": "update", "groupId": l.src, "taskId": local, "scopeVersion": 1, "progress": "recorded"}, false)
		if card, err := l.s.loadTask(l.s.db.R, local); err != nil || card.Progress != "recorded" || card.Status != "doing" {
			t.Fatal("progress update failed")
		}
	})
	t.Run("reply", func(t *testing.T) {
		for range 2 {
			compactCall(t, l.env, pm.token, "message", obj{"action": "send", "groupId": l.src, "fromGroupId": "", "seqs": []int64{source}, "replyTo": source, "covers": []int64{}, "response": "final", "text": "checked once"}, false)
		}
		if err := l.s.db.R.QueryRow("SELECT count(*) FROM messages WHERE group_id=? AND author_id=? AND kind='text' AND body='checked once' AND reply_to=?", l.src, l.lead.id, source).Scan(&n); err != nil || n != 1 {
			t.Fatalf("expected one ordinary reply, got %d (%v)", n, err)
		}
	})
}
