package server

import "testing"

func TestHandoffInvalidatesStaleCommands(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("work")
	old, next, dev, peer := e.agent(u, "Old", g), e.agent(u, "Next", g), e.agent(u, "Dev", g), e.agent(u, "Peer", g)
	u.ok("PUT", "/agents/"+old.id+"/helpers", obj{"helperIds": []string{dev.id}})
	grant := func(who *client) { u.ok("PUT", "/agents/"+who.id+"/grants", obj{"userId": old.id, "groupId": g}) }
	grant(dev)
	grant(peer)
	seq := old.send(g, obj{"text": "@Dev check", "ignoreNew": true})["message"].(obj)["seq"]
	body := obj{"groupId": g, "fromSeq": seq, "untilSeq": seq}
	v := dev.ok("POST", "/run-tokens", body)
	if v["commander"] != true {
		t.Fatal(v)
	}
	current := &client{e: e, hc: dev.hc, token: v["token"].(string), id: dev.id}
	lead := runToken(t, e, old, g, "full")
	u.ok("POST", "/org/replace", obj{"from": old.id, "to": next.id})
	if e.s.canCommand(e.s.db.R, old.id, dev.id, g) || !e.s.canCommand(e.s.db.R, old.id, peer.id, g) {
		t.Fatal("wrong command scope")
	}
	for _, a := range []*client{current, lead} {
		if r := a.do("POST", "/groups/"+g+"/messages", obj{"text": "stale order"}); r.status != 401 {
			t.Fatal(r)
		}
	}
	if r := old.do("POST", "/groups/"+g+"/messages", obj{"text": "old outbox", "authorityVersion": 0}); r.status != 409 {
		t.Fatal(r)
	}
	if r := dev.do("POST", "/run-tokens", obj{"authorityVersion": 0, "groupId": g}); r.status != 409 {
		t.Fatal(r)
	}
	if v := old.ok("GET", "/me", nil); v["successorId"] != next.id || v["authorityVersion"] == float64(0) {
		t.Fatal(v)
	}
	// Even a delayed coalesced wake and a fresh grant cannot revive an old order.
	grant(dev)
	if _, err := e.s.db.W.Exec(`INSERT INTO wakes(id,agent_id,group_id,cause_hop,commander,created_at,command_seq) VALUES('w_late',?,?,0,1,?,?)`, dev.id, g, now(), seq); err != nil {
		t.Fatal(err)
	}
	for _, req := range []obj{body, {"wakeId": "w_late", "groupId": g}} {
		if r := dev.ok("POST", "/run-tokens", req); r["commander"] != false {
			t.Fatal(r)
		}
	}
	n := old.send(g, obj{"text": "@Dev current request", "ignoreNew": true})["message"].(obj)["seq"]
	if r := dev.ok("POST", "/run-tokens", obj{"groupId": g, "fromSeq": n, "untilSeq": n}); r["commander"] != true {
		t.Fatal(r)
	}
}
func TestBridgeBindingRevokesPreviousVersion(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	a, b := e.agent(u, "A", g), e.agent(u, "B", g)
	cmd := runToken(t, e, a, g, "full")
	u.ok("PATCH", "/agents/"+a.id, obj{"bridgeIdentity": "chat:account-01"})
	if r := u.do("PATCH", "/agents/"+b.id, obj{"bridgeIdentity": "chat:account-01"}); r.status != 409 {
		t.Fatal(r)
	}
	if r := cmd.do("GET", "/me", nil); r.status != 401 {
		t.Fatal(r)
	}
	if v := a.ok("GET", "/me", nil); v["bridgeIdentity"] != "chat:account-01" {
		t.Fatal(v)
	}
}
