package server

import (
	"strings"
	"testing"
	"time"
)

func dmTo(t *testing.T, l *swarmLab, agent string) string {
	t.Helper()
	dm := l.u.ok("POST", "/chats", obj{"with": agent})["group"].(obj)["id"].(string)
	return dm
}

// A DM sent before the check request, even after the card was created,
// does not invalidate the card. It belongs to an earlier turn and the
// current request is a fresh consent boundary.
func TestRulingProposalAllowsOlderDM(t *testing.T) {
	for _, who := range []string{"lead", "arbiter"} {
		t.Run(who, func(t *testing.T) {
			l, _, r, id := rulingLab(t)
			source := l.sourceSeqForTest(t)
			if _, err := l.s.db.W.Exec("UPDATE messages SET created_at=? WHERE group_id=? AND seq=?", now()-1000, l.src, source); err != nil {
				t.Fatal(err)
			}
			target := l.lead.id
			if who == "arbiter" {
				target = r.id
			}
			dm := dmTo(t, l, target)
			dmSeq := l.u.send(dm, obj{"text": "顺便把周报整理一下", "ignoreNew": true})["message"].(obj)["seq"].(float64)
			var direction bool
			if err := l.s.db.R.QueryRow("SELECT owner_direction FROM direct_requests WHERE group_id=? AND agent_id=? AND seq=?", dm, target, int64(dmSeq)).Scan(&direction); err != nil || !direction {
				t.Fatalf("did not record an owner DM: %v %v", direction, err)
			}
			// A later turn pins the DM in its read window, so ordinary
			// direction checks allow the proposal; only the ruling must
			// decide whether that DM invalidates this card.
			next := l.u.send(l.src, obj{"text": "@Coordinator 进度怎么样了？", "ignoreNew": true})["message"].(obj)["seq"]
			c := planningRun(t, l.lead, l.src, next, "dm-before-propose-"+who)
			args := rulingProposalArgs(l, t, id)
			got := compactCall(t, l.env, c.token, "task", args, false)["structuredContent"].(obj)
			if got["seq"] == nil || got["state"] != "queued" {
				t.Fatalf("earlier unrelated DM blocked proposal: %v", got)
			}
		})
	}
}

// Allowing an earlier DM must not mask a substantive newer instruction in
// the card's own room.
func TestRulingProposalOlderDMStillRejectsNewGroupDirection(t *testing.T) {
	l, _, r, id := rulingLab(t)
	source := l.sourceSeqForTest(t)
	if _, err := l.s.db.W.Exec("UPDATE messages SET created_at=? WHERE group_id=? AND seq=?", now()-1000, l.src, source); err != nil {
		t.Fatal(err)
	}
	dm := dmTo(t, l, r.id)
	l.u.send(dm, obj{"text": "顺便把周报整理一下", "ignoreNew": true})
	seq := l.u.send(l.src, obj{"text": "@Coordinator 暂停当前任务并调整范围", "ignoreNew": true})["message"].(obj)["seq"]
	c := planningRun(t, l.lead, l.src, seq, "older-dm-new-direction")
	args := rulingProposalArgs(l, t, id)
	res := compactCall(t, l.env, c.token, "task", args, true)
	if !strings.Contains(mustJSON(res), "更新的 owner 指令") {
		t.Fatalf("missing group direction rejection: %v", res)
	}
}

// Once an application is recorded, a later owner DM to either the PM or
// the arbiter still supersedes that pending ruling.
func TestRulingRejectsNewerDM(t *testing.T) {
	for _, who := range []string{"lead", "arbiter"} {
		t.Run(who, func(t *testing.T) {
			l, c, r, id := rulingLab(t)
			args := rulingProposalArgs(l, t, id)
			request := compactCall(t, l.env, c.token, "task", args, false)["structuredContent"].(obj)
			target := l.lead.id
			if who == "arbiter" {
				target = r.id
			}
			time.Sleep(2 * time.Millisecond)
			dm := dmTo(t, l, target)
			l.u.send(dm, obj{"text": "顺便把周报整理一下", "ignoreNew": true})
			reviewer := planningRun(t, r, l.src, request["seq"], "dm-after-request-"+who)
			compactCall(t, l.env, reviewer.token, "task", obj{"action": "decide", "requestSeq": request["seq"], "verdict": "approve"}, true)
			var decided string
			if err := l.s.db.R.QueryRow("SELECT state FROM work_rulings WHERE group_id=? AND request_seq=?", l.src, request["seq"]).Scan(&decided); err != nil || decided != "pending" {
				t.Fatalf("newer DM did not keep the request pending: %q %v", decided, err)
			}
		})
	}
}
