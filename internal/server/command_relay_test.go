package server

import (
	"fmt"
	"strings"
	"testing"
)

type commandLab struct {
	*env
	owner, left, right, lead, other *client
	g, otherGroup                   string
}

func newCommandLab(t *testing.T) *commandLab {
	e := newEnv(t)
	h := e.human("Owner")
	g := h.group("command")
	l := &commandLab{env: e, owner: h, g: g, otherGroup: h.group("other")}
	l.left = e.agent(h, "Left", g)
	l.right = e.agent(h, "Right", g)
	l.lead = e.agent(h, "Arbiter", g)
	l.other = e.agent(h, "Third", g)
	for _, v := range []*client{l.left, l.right, l.other} {
		org := h.ok("POST", "/orgs", obj{"name": "org-" + v.id, "strict": true})["org"].(obj)
		h.ok("PUT", "/agents/"+v.id+"/org", obj{"orgId": org["id"]})
	}
	for _, a := range []*client{l.left, l.right, l.lead, l.other} {
		h.ok("POST", "/groups/"+l.otherGroup+"/members", obj{"agentId": a.id})
		for _, b := range []*client{l.left, l.right, l.lead, l.other} {
			if a.id == b.id {
				continue
			}
			for _, room := range []string{g, l.otherGroup} {
				h.ok("PUT", "/agents/"+a.id+"/grants", obj{"userId": b.id, "groupId": room})
			}
		}
	}
	for _, room := range []string{g, l.otherGroup} {
		h.ok("PATCH", "/groups/"+room, obj{"hopLimit": 20, "agentWakesPerHour": 150, "agentWakesPerAgentHour": 100})
	}
	prev, route, bind := repairPairs, decisionRoute, commandRelay
	t.Cleanup(func() { repairPairs, decisionRoute, commandRelay = prev, route, bind })
	repairPairs = l.left.id + "=worker1," + l.right.id + "=worker2," + l.other.id + "=worker3"
	decisionRoute = g + "=" + l.lead.id
	n := h.send(g, obj{"text": "Start handoff", "ignoreNew": true})["message"].(obj)["seq"].(float64)
	commandRelay = fmt.Sprintf("%s=%s,%s,%.0f", g, l.left.id, l.right.id, n)
	return l
}

func (l *commandLab) pass() obj {
	return l.left.send(l.g, obj{"text": "@Right evidence", "ignoreNew": true})
}

func (l *commandLab) gate(t *testing.T) (int, int64) {
	t.Helper()
	var count int
	var seq int64
	err := l.s.db.R.QueryRow("select count(*),coalesce(max(seq),0) from messages where group_id=? and kind='system' and json_extract(meta,'$.type')='pm_relay' and json_extract(meta,'$.agentId')=?", l.g, l.lead.id).Scan(&count, &seq)
	if err != nil {
		t.Fatal(err)
	}
	return count, seq
}

func (l *commandLab) stop(t *testing.T) (int64, any) {
	t.Helper()
	var last any
	for i := 1; i <= 10; i++ {
		r := l.pass()
		if len(r["woken"].([]any)) != 1 {
			t.Fatalf("stopped at %d: %v", i, notWokenReasons(r))
		}
		last = r["message"].(obj)["seq"]
	}
	l.right.ok("POST", "/groups/"+l.g+"/read", obj{"seq": last})
	r := l.pass()
	if notWokenReasons(r)[l.right.id] != "ping_pong" {
		t.Fatal("no stop on eleventh request", r)
	}
	count, n := l.gate(t)
	if n == 0 || count != 1 {
		t.Fatal("missing arbiter request", n, count)
	}
	return n, r["message"].(obj)["seq"]
}

func TestCommandRelayFreshRound(t *testing.T) {
	l := newCommandLab(t)
	n, denied := l.stop(t)
	if inboxMentions(l.right, l.g) != 0 || inboxMentions(l.lead, l.g) != 1 {
		t.Fatal("wrong recipients at limit")
	}
	for range 2 {
		r := l.right.send(l.g, obj{"text": "@Left reverse direction", "ignoreNew": true})
		if notWokenReasons(r)[l.left.id] != "ping_pong" {
			t.Error("reverse direction went through")
		}
	}
	if count, _ := l.gate(t); count != 1 {
		t.Fatal("repeated arbiter prompt")
	}
	rt := planningRun(t, l.lead, l.g, n, "command-relay-first")
	args := obj{"action": "send", "groupId": l.g, "replyTo": n, "text": "【继续接力】 @Left verify the new report"}
	for range 2 {
		compactCall(t, l.env, rt.token, "message", args, false)
	}
	if l.right.ok("POST", "/run-tokens", obj{"groupId": l.g, "fromSeq": denied, "untilSeq": denied})["commander"] == true {
		t.Fatal("original held message revived")
	}
	if l.lead.ok("POST", "/run-tokens", obj{"groupId": l.g, "fromSeq": n, "untilSeq": n})["commander"] == true {
		t.Fatal("resolved notice replayed")
	}
	if inboxMentions(l.right, l.g) != 0 {
		t.Fatal("old message back in inbox")
	}
	if inboxMentions(l.left, l.g) != 1 {
		t.Fatal("missing or duplicate decision wake")
	}
	for i := 1; i <= 10; i++ {
		var r obj
		if i%2 == 1 {
			r = l.right.send(l.g, obj{"text": "@Left new evidence", "ignoreNew": true})
		} else {
			r = l.pass()
		}
		if len(r["woken"].([]any)) != 1 {
			t.Fatalf("new relay failed at %d", i)
		}
	}
	if notWokenReasons(l.pass())[l.right.id] != "ping_pong" {
		t.Fatal("second round had no limit")
	}
	if count, next := l.gate(t); count != 2 || next <= n {
		t.Fatal("new stop suppressed by old cooldown")
	}
}

func TestCommandRelayOtherScopes(t *testing.T) {
	l := newCommandLab(t)
	for _, v := range []struct{ gid, name, id string }{{l.otherGroup, "Right", l.right.id}, {l.g, "Third", l.other.id}} {
		for i := 1; i <= 7; i++ {
			res := l.left.send(v.gid, obj{"text": "@" + v.name + " other room or peer", "ignoreNew": true})
			if (notWokenReasons(res)[v.id] == "ping_pong") != (i > 6) {
				t.Fatal("unrelated policy changed", i)
			}
		}
	}
	if count, _ := l.gate(t); count != 0 {
		t.Fatal("unrelated stop sent to designated arbiter")
	}
}

func TestCommandRelayActivationPreservesHistory(t *testing.T) {
	l := newCommandLab(t)
	bind := commandRelay
	commandRelay = ""
	for range 6 {
		l.pass()
	}
	r := l.pass()
	if notWokenReasons(r)[l.right.id] != "ping_pong" {
		t.Fatal("old limit missing")
	}
	seq := r["message"].(obj)["seq"]
	n := l.owner.send(l.g, obj{"text": "new window", "ignoreNew": true})["message"].(obj)["seq"]
	commandRelay = bind[:len(bind)-1] + fmt.Sprintf("%.0f", n)
	if l.right.ok("POST", "/run-tokens", obj{"groupId": l.g, "fromSeq": seq, "untilSeq": seq})["commander"] == true {
		t.Fatal("old denied request now eligible")
	}
	l.stop(t)
}

func TestCommandRelayHopStopAndPause(t *testing.T) {
	l := newCommandLab(t)
	// Mixed chains can hit the group cap before ten PM-to-PM mentions.
	if _, err := l.s.db.W.Exec("INSERT INTO wakes(id,agent_id,group_id,cause_hop,commander,created_at,command_seq) VALUES('w_relay',?,?,19,1,?,1)", l.left.id, l.g, now()); err != nil {
		t.Fatal(err)
	}
	denied := l.pass()
	if notWokenReasons(denied)[l.right.id] != "hop_limit" {
		t.Fatal("hop not stopped")
	}
	count, n := l.gate(t)
	if count != 1 {
		t.Fatal("no route for the group cap")
	}
	rt := planningRun(t, l.lead, l.g, n, "hop-stop-pause-001")
	for _, txt := range []string{"继续", "【暂停接力】 @Left wait", "【继续接力】 @Third work", "【继续接力】 @all read", "【继续接力】 no target"} {
		compactCall(t, l.env, rt.token, "message", obj{"action": "send", "text": txt, "replyTo": n}, true)
	}
	compactCall(t, l.env, rt.token, "message", obj{"action": "send", "text": "【暂停接力】 no evidence", "replyTo": n}, false)
	if inboxMentions(l.right, l.g) != 0 || inboxMentions(l.left, l.g) != 0 {
		t.Fatal("pause woke a PM")
	}
	if l.lead.ok("POST", "/run-tokens", obj{"groupId": l.g, "fromSeq": n, "untilSeq": n})["commander"] == true {
		t.Fatal("paused notice woke again")
	}
	if notWokenReasons(l.right.send(l.g, obj{"text": "@Left again", "ignoreNew": true}))[l.left.id] != "ping_pong" {
		t.Fatal("pause was ignored")
	}
	if count, _ = l.gate(t); count != 1 {
		t.Fatal("duplicate pause request")
	}
	if _, err := l.s.db.W.Exec("INSERT INTO wakes(id,agent_id,group_id,cause_hop,commander,created_at,command_seq) VALUES('w_blocked',?,?,19,1,?,1)", l.lead.id, l.g, now()); err != nil {
		t.Fatal(err)
	}
	// Another authorised message can give the arbiter a new opportunity.
	fresh := l.right.send(l.g, obj{"text": "@Arbiter the missing check arrived", "ignoreNew": true})["message"].(obj)["seq"]
	retry := planningRun(t, l.lead, l.g, fresh, "hop-stop-resume-002")
	snapshot := compactCall(t, l.env, retry.token, "work_status", obj{}, false)["structuredContent"].(obj)
	notice, ok := snapshot["pmRelay"].(obj)
	if !ok || notice["state"] != "paused" || notice["replyTo"] != float64(n) {
		t.Fatal("paused relay is not discoverable from a fresh run", notice)
	}
	res := compactCall(t, l.env, retry.token, "message", obj{"action": "send", "text": "【继续接力】 @Left @Right reconcile new evidence", "replyTo": notice["replyTo"]}, false)
	if compactCall(t, l.env, retry.token, "work_status", obj{}, false)["structuredContent"].(obj)["pmRelay"] != nil {
		t.Fatal("resolved notification still suggested")
	}
	if res["structuredContent"].(obj)["state"] != "queued" {
		t.Fatal("resume inherited the old hop cap")
	}
	if inboxMentions(l.right, l.g) != 1 || inboxMentions(l.left, l.g) != 1 {
		t.Fatal("resume didn't wake exactly the addressed leads")
	}
	if len(l.right.send(l.g, obj{"text": "@Left checked", "ignoreNew": true})["woken"].([]any)) != 1 {
		t.Fatal("relay still held")
	}
}

func TestCommandRelayOnlyCurrentAuthorisedArbiter(t *testing.T) {
	for _, mode := range []string{"wrong-agent", "long-token", "new-direction", "revoked", "restricted", "moved-room", "stale-execution"} {
		t.Run(mode, func(t *testing.T) {
			l := newCommandLab(t)
			first := l.owner.send(l.g, obj{"text": "@Arbiter review only", "ignoreNew": true})["message"].(obj)["seq"]
			prev := planningRun(t, l.lead, l.g, first, "old-execution-001")
			n, _ := l.stop(t)
			c := planningRun(t, l.lead, l.g, n, "arbiter-execution-001")
			switch mode {
			case "wrong-agent":
				c = l.other
			case "long-token":
				c = l.lead
			case "stale-execution":
				c = prev
			case "new-direction":
				l.owner.send(l.g, obj{"text": "@Arbiter hold all existing work", "ignoreNew": true})
			case "revoked":
				l.owner.ok("DELETE", "/agents/"+l.right.id+"/grants", obj{"userId": l.lead.id, "groupId": l.g})
			case "restricted":
				c = runToken(t, l.env, l.lead, l.g, "restricted")
			case "moved-room":
				decisionRoute = l.otherGroup + "=" + l.lead.id
			}
			res := c.do("POST", "/groups/"+l.g+"/messages", obj{"text": "【继续接力】 @Right not authorised", "replyTo": n, "ignoreNew": true})
			if res.status < 400 && mode != "moved-room" {
				t.Fatalf("stale or wrong approval accepted: %d", res.status)
			}
			var releases int
			if err := l.s.db.R.QueryRow("SELECT count(*) FROM messages WHERE group_id=? AND json_extract(meta,'$.relayState')='resume'", l.g).Scan(&releases); err != nil || releases != 0 {
				t.Fatal("unexpected release", releases)
			}
		})
	}
}

func TestCommandRelayNoImpliedDecision(t *testing.T) {
	l := newCommandLab(t)
	n, _ := l.stop(t)
	rt := planningRun(t, l.lead, l.g, n, "relay-typed-pause-01")
	var body string
	if err := l.s.db.R.QueryRow("SELECT body FROM messages WHERE group_id=? AND seq=?", l.g, n).Scan(&body); err != nil || !strings.Contains(body, "action=send") {
		t.Error("incorrect compact tool guidance", body)
	}
	info, ok := compactCall(t, l.env, rt.token, "work_status", obj{}, false)["structuredContent"].(obj)["pmRelay"].(obj)
	if !ok || info["replyTo"] != float64(n) || info["state"] != "pending" {
		t.Error("missing pending relay")
	}
	tools := compactRPC(t, l.env, rt.token, "tools/list", nil)["result"].(obj)["tools"].([]any)
	if !strings.Contains(mustJSON(tools), resumeRelay) {
		t.Error("arbiter has no relay instructions")
	}
	compactCall(t, l.env, rt.token, "message", obj{"action": "send", "text": "@Left check state only"}, false)
	if notWokenReasons(l.pass())[l.right.id] != "ping_pong" {
		t.Fatal("ordinary arbiter message reopened relay")
	}
	compactCall(t, l.env, rt.token, "message", obj{"action": "send", "replyTo": n, "text": "【暂停接力】 no work remaining"}, false)
	if inboxMentions(l.lead, l.g) != 0 {
		t.Error("resolved stop still in inbox")
	}
	res := rt.do("POST", "/groups/"+l.g+"/messages", obj{"replyTo": n, "text": "【继续接力】 @Left stale decision", "ignoreNew": true})
	if res.status < 400 {
		t.Error("same turn reversed a pause")
	}
}

func TestCommandRelayOldNoticeIsInertAfterHumanReset(t *testing.T) {
	l := newCommandLab(t)
	n, _ := l.stop(t)
	l.owner.send(l.g, obj{"text": "new direction", "ignoreNew": true})
	if inboxMentions(l.lead, l.g) != 0 {
		t.Fatal("obsolete notice in inbox")
	}
	if l.lead.ok("POST", "/run-tokens", obj{"groupId": l.g, "fromSeq": n, "untilSeq": n})["commander"] == true {
		t.Fatal("obsolete notice granted a run")
	}
	if len(l.pass()["woken"].([]any)) != 1 {
		t.Fatal("human reset did not reopen this pair")
	}
}
