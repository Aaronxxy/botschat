package server

import (
	"strings"
	"testing"
)

func TestSwarmChannelAndPeer(t *testing.T) {
	l := newSwarmLab(t, "ABC")
	l.start(stepSpec("A"), stepSpec("B"), stepSpec("C", "B"))
	ta := commanderRun(t, l.env, l.agents["A"], l.ws)
	tb := commanderRun(t, l.env, l.agents["B"], l.ws)
	manage := func(op, key string) {
		req := obj{"id": l.id, "action": "channel", "revision": l.current().Revision, "op": op, "channel": "science"}
		if key != "" {
			req["to"] = l.agents[key].id
		}
		l.u.ok("POST", "/swarms", req)
	}
	manage("create", "")
	manage("subscribe", "A")
	post := func(to, text string, wake bool) bool {
		_, bad := botTool(t, l.env, ta, "swarm", obj{"id": l.id, "action": "post", "step": "B", "channel": "science", "to": to, "wake": wake, "text": text})
		return !bad
	}
	if !post("", "before_join", false) || post("GroupB", "private", false) {
		t.Fatal("channel access")
	}
	manage("subscribe", "B")
	if post("", "@all trigger", true) || post("GroupC", "unreleased", true) || l.notifications("B", "peer") != 0 {
		t.Fatal("free-form wake")
	}
	if !post("GroupB", "sensitive_peer_question", true) || post("GroupB", "again", true) {
		t.Fatal("peer wake deduplication")
	}
	if l.notifications("B", "peer") != 1 || l.notifications("B", "assign") != 1 {
		t.Fatal("peer did not wake once")
	}
	var seq int64
	var body string
	if err := l.s.db.R.QueryRow("SELECT m.seq,m.body FROM messages m JOIN swarm_events e ON e.message_seq=m.seq WHERE e.run_id=? AND e.kind='peer' AND m.group_id=?", l.id, l.ws).Scan(&seq, &body); err != nil || strings.Contains(body, "sensitive_peer_question") || !l.s.swarmCommand(l.s.db.R, l.ws, seq, l.agents["B"].id) {
		t.Fatal("invalid peer envelope", err, body)
	}
	view := func() string {
		text, bad := botTool(t, l.env, tb, "swarm", obj{"id": l.id, "action": "status"})
		if bad {
			t.Fatal(text)
		}
		return text
	}
	if text := view(); strings.Contains(text, "before_join") || !strings.Contains(text, "sensitive_peer_question") {
		t.Fatal("wrong history", text)
	}
	manage("unsubscribe", "B")
	if strings.Contains(view(), "sensitive_peer_question") || l.s.swarmCommand(l.s.db.R, l.ws, seq, l.agents["B"].id) {
		t.Fatal("read after unsubscribe")
	}
	manage("subscribe", "B")
	if strings.Contains(view(), "sensitive_peer_question") || l.s.swarmCommand(l.s.db.R, l.ws, seq, l.agents["B"].id) {
		t.Fatal("rejoined with stale command")
	}
	manage("archive", "")
	if post("", "write into archive", false) {
		t.Fatal("archived channel accepted a post")
	}
	l.want("A:queued B:queued C:waiting")
}
