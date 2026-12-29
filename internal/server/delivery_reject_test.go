package server

import "testing"

func TestCompactRejectClearsDeliveryForOrdinaryReview(t *testing.T) {
	l, c := compactLab(t)
	ownerSeq := l.u.send(l.ws, obj{"text": "@Coordinator wait for the revised report", "ignoreNew": true})["message"].(obj)["seq"]
	root := goalTask(l.u, l.ws, obj{
		"title": "original goal", "goal": "accept the revised report", "status": "doing",
		"assigneeId": l.lead.id, "sourceSeq": ownerSeq, "checkpoint": "wait for report",
	})
	l.u.ok("PATCH", "/tasks/"+root, obj{"status": "blocked", "blockedBy": "waiting for engineering"})
	originSeq := l.sourceSeqForTest(t)
	local := compactCall(t, l.env, c.token, "task", obj{
		"action": "create", "title": "ordinary check", "goal": "submit the report",
		"sourceSeq": originSeq, "returnTaskId": root, "dependsOn": []string{},
	}, false)["structuredContent"].(obj)["taskId"].(string)

	first := compactCall(t, l.env, c.token, "task", obj{
		"action": "deliver", "taskId": local, "scopeVersion": 1, "text": "first draft",
	}, false)["structuredContent"].(obj)
	if first["deliverySeq"] == nil {
		t.Fatal("first delivery not recorded", first)
	}
	l.u.ok("PATCH", "/tasks/"+local, obj{"review": "reject", "note": "add the missing tests"})

	var count int
	if err := l.s.db.R.QueryRow(`SELECT count(*) FROM messages
 WHERE group_id=? AND json_extract(meta,'$.type')='task_return'
 AND json_extract(meta,'$.outcome')='rejected' AND json_extract(meta,'$.commander')=0`, l.ws).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("ordinary rejection produced %d original-room receipts", count)
	}
	row, err := l.s.loadTask(l.s.db.R, local)
	if err != nil || row.DeliverySeq != 0 || row.DeliveredBy != "" || row.Status != "doing" {
		t.Fatalf("rejection left delivery state behind: %#v, %v", row, err)
	}
	if r := l.u.do("PATCH", "/tasks/"+local, obj{"deliverySeq": first["deliverySeq"]}); r.errCode() != "delivery_rejected" {
		t.Fatalf("rejected delivery could be reused: %s", r.raw)
	}

	next := planningRun(t, l.lead, l.src, originSeq, "rejection-redelivery-001")
	second := compactCall(t, l.env, next.token, "task", obj{
		"action": "deliver", "taskId": local, "scopeVersion": row.ScopeVersion, "text": "revised report with tests",
	}, false)["structuredContent"].(obj)
	if second["deliverySeq"] == nil || second["deliverySeq"] == first["deliverySeq"] {
		t.Fatalf("revised delivery was not recorded: %v", second)
	}
}
