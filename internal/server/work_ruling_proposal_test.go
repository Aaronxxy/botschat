package server

import (
	"strings"
	"testing"
	"time"
)

func rulingProposalArgs(l *swarmLab, t *testing.T, id string) obj {
	evidence := l.lead.send(l.ws, obj{"text": "existing workspace evidence", "ignoreNew": true})["message"].(obj)["seq"]
	return obj{"action": "propose", "taskId": id, "scopeVersion": 1, "evidenceSeq": evidence}
}

func TestRulingProposalUsesDurableCardSource(t *testing.T) {
	for _, mode := range []string{"aged", "status_after", "aged_status_after"} {
		t.Run(mode, func(t *testing.T) {
			l, c, _, id := rulingLab(t)
			source := l.sourceSeqForTest(t)
			args := rulingProposalArgs(l, t, id)
			if mode == "status_after" || mode == "aged_status_after" {
				seq := l.u.send(l.src, obj{"text": "@Coordinator 进度怎么样了？", "ignoreNew": true})["message"].(obj)["seq"]
				c = planningRun(t, l.lead, l.src, seq, "status-check-after-card")
			}
			if mode == "aged" || mode == "aged_status_after" {
				age := now() - (25 * time.Hour).Milliseconds()
				if _, err := l.s.db.W.Exec("UPDATE messages SET created_at=? WHERE group_id=? AND seq=?", age, l.src, source); err != nil {
					t.Fatal(err)
				}
			}
			got := compactCall(t, l.env, c.token, "task", args, false)["structuredContent"].(obj)
			if got["seq"] == nil || got["state"] != "queued" {
				t.Fatalf("proposal not created: %v", got)
			}
		})
	}
}

func TestRulingProposalStillRejectsChangedDirection(t *testing.T) {
	l, _, _, id := rulingLab(t)
	args := rulingProposalArgs(l, t, id)
	seq := l.u.send(l.src, obj{"text": "@Coordinator 暂停当前任务并调整范围", "ignoreNew": true})["message"].(obj)["seq"]
	c := planningRun(t, l.lead, l.src, seq, "direction-after-card")
	res := compactCall(t, l.env, c.token, "task", args, true)
	if text := mustJSON(res); !strings.Contains(text, "更新的 owner 指令") || strings.Contains(text, l.ws) {
		t.Fatalf("missing actionable rejection: %s", text)
	}
}

func TestRulingProposalRequiresLiveSourceAuthority(t *testing.T) {
	for _, mode := range []string{"valid", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			l, c, r, _ := rulingLab(t)
			src := r.send(l.src, obj{"text": "@Coordinator inspect specific evidence", "ignoreNew": true})["message"].(obj)["seq"]
			id := goalTask(c, l.src, obj{"title": "Source from arbiter", "goal": "Review existing evidence", "assigneeId": l.lead.id, "risk": "medium", "sourceSeq": src, "status": "doing"})
			if _, err := l.s.db.W.Exec("UPDATE messages SET created_at=? WHERE group_id=? AND seq=?", now()-(25*time.Hour).Milliseconds(), l.src, src); err != nil {
				t.Fatal(err)
			}
			if mode == "revoked" {
				l.u.ok("DELETE", "/agents/"+l.lead.id+"/grants", obj{"userId": r.id, "groupId": l.src})
			}
			next := l.u.send(l.src, obj{"text": "@Coordinator 进度怎么样了？", "ignoreNew": true})["message"].(obj)["seq"]
			run := planningRun(t, l.lead, l.src, next, "arbiter-source-"+mode)
			args := rulingProposalArgs(l, t, id)
			compactCall(t, l.env, run.token, "task", args, mode == "revoked")
		})
	}
}

func TestRulingProposalExplainsRejection(t *testing.T) {
	for _, mode := range []string{"version", "missing_source", "recalled_source", "question_source", "high_risk", "missing_grant", "frozen", "blocked", "decision", "bad_evidence", "future", "direction_dm", "status_origin"} {
		t.Run(mode, func(t *testing.T) {
			l, c, r, id := rulingLab(t)
			args := rulingProposalArgs(l, t, id)
			want := "核证申请未通过"
			switch mode {
			case "version":
				args["scopeVersion"] = 99
				want = "任务范围已变化"
			case "missing_source":
				id = goalTask(c, l.src, obj{"title": "No source", "goal": "Review existing evidence", "assigneeId": l.lead.id, "risk": "medium", "status": "doing"})
				args["taskId"] = id
				want = "指令来源"
			case "recalled_source":
				if _, err := l.s.db.W.Exec("UPDATE messages SET recalled_at=? WHERE group_id=? AND seq=?", now(), l.src, l.sourceSeqForTest(t)); err != nil {
					t.Fatal(err)
				}
				want = "来源消息已失效"
			case "question_source":
				seq := l.u.send(l.src, obj{"text": "@Coordinator 现在进度是怎么回事？", "ignoreNew": true})["message"].(obj)["seq"]
				id = goalTask(l.u, l.src, obj{"title": "Question source", "goal": "Review existing evidence", "assigneeId": l.lead.id, "risk": "medium", "sourceSeq": seq, "status": "doing"})
				c = planningRun(t, l.lead, l.src, seq, "question-source-run")
				args["taskId"] = id
				want = "询问或确认"
			case "high_risk":
				l.u.ok("PATCH", "/tasks/"+id, obj{"risk": "high"})
				args["scopeVersion"] = 2
				want = "风险等级"
			case "frozen":
				l.u.ok("PATCH", "/tasks/"+id, obj{"freezeReason": "hold"})
				args["scopeVersion"] = 2
				want = "卡片已冻结"
			case "blocked":
				c.ok("PATCH", "/tasks/"+id, obj{"status": "blocked", "blockedBy": "waiting"})
				want = "卡片受阻"
			case "bad_evidence":
				args["evidenceSeq"] = 98765
				want = "evidenceSeq"
			case "decision":
				c.ok("POST", "/groups/"+l.src+"/decisions", obj{"taskId": id, "question": "Do this?", "options": []string{"yes", "no"}})
				want = "已有决定"
			case "direction_dm":
				dm := l.u.ok("POST", "/chats", obj{"with": l.lead.id})["group"].(obj)["id"].(string)
				l.u.send(dm, obj{"text": "please stop", "ignoreNew": true})
				n := l.u.send(l.src, obj{"text": "@Coordinator 进度怎么样了？", "ignoreNew": true})["message"].(obj)["seq"]
				c = planningRun(t, l.lead, l.src, n, "assess-after-private-hold")
				want = "更新的 owner 指令"
			case "future":
				n := r.send(l.src, obj{"text": "@Coordinator compare these records", "ignoreNew": true})["message"].(obj)["seq"]
				args["taskId"] = goalTask(l.u, l.src, obj{"title": "later task", "goal": "compare", "assigneeId": l.lead.id, "risk": "medium", "sourceSeq": n, "status": "doing"})
				want = "来源消息"
			case "status_origin":
				if _, err := l.s.db.W.Exec("UPDATE members SET nick='主管' WHERE group_id=? AND principal_id=?", l.src, l.lead.id); err != nil {
					t.Fatal(err)
				}
				n := l.u.send(l.src, obj{"text": "@主管 进展如何", "ignoreNew": true})["message"].(obj)["seq"]
				c = planningRun(t, l.lead, l.src, n, "question-chinese-source")
				args["taskId"] = goalTask(l.u, l.src, obj{"title": "status", "goal": "compare", "assigneeId": l.lead.id, "risk": "medium", "sourceSeq": n, "status": "doing"})
				want = "询问或确认"
			case "missing_grant":
				l.u.ok("DELETE", "/agents/"+l.lead.id+"/grants", obj{"userId": r.id, "groupId": l.src})
				want = "有效授权"
			}
			res := compactCall(t, l.env, c.token, "task", args, true)
			text := mustJSON(res)
			if !strings.Contains(text, want) || strings.Contains(text, l.ws) {
				t.Fatalf("expected reason %q without workspace details, got %s", want, text)
			}
		})
	}
}
