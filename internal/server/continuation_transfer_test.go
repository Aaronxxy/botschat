package server

import (
	"strings"
	"testing"
)

func TestContinuationPeerTransfer(t *testing.T) {
	for _, mode := range []string{"restricted", "restart", "allowed", "revoked", "privateOnly", "changed", "noAttachment", "verified", "recalled", "answered", "limit"} {
		t.Run(mode, func(t *testing.T) {
			l := newSwarmLab(t, "A")
			allowRepairForLab(t, l)
			peer := l.agent(l.u, "Peer", l.src)
			repairPairs += "," + peer.id + "=" + l.agents["A"].id
			dm := l.lead.ok("POST", "/chats", obj{"with": peer.id})["group"].(obj)["id"].(string)
			grants := func(method string) {
				l.u.ok(method, "/agents/"+l.lead.id+"/grants", obj{"userId": peer.id, "groupId": l.src})
			}
			grants("PUT")
			l.u.ok("PUT", "/agents/"+peer.id+"/grants", obj{"userId": l.lead.id, "groupId": l.src})
			if mode == "allowed" {
				if _, err := l.s.db.W.Exec("INSERT INTO grants(agent_id,user_id,group_id,created_at) VALUES(?,?,?,?)", peer.id, l.lead.id, dm, now()); err != nil {
					t.Fatal(err)
				}
			}
			seq := peer.send(l.src, obj{"text": "@Coordinator ready to receive", "ignoreNew": true})["message"].(obj)["seq"]
			const key = "coord-transfer-1234"
			c := planningRun(t, l.lead, l.src, seq, key)
			send := obj{"text": "@Peer private-body-abc", "ignoreNew": true}
			if mode != "noAttachment" {
				if _, err := l.s.db.W.Exec("INSERT INTO files(id,uploader_id,name,mime,size,sha256,created_at) VALUES('f_hidden',?,'private.bin','application/octet-stream',1,?,?)", l.lead.id, strings.Repeat("1", 64), now()); err != nil {
					t.Fatal(err)
				}
				send["files"] = []string{"f_hidden"}
			}
			sent := c.send(dm, send)["message"].(obj)["seq"]
			if mode != "privateOnly" {
				c.send(l.src, obj{"text": "sent for verification", "replyTo": seq, "ignoreNew": true})
			}
			if mode == "verified" {
				if _, err := l.s.db.W.Exec("INSERT INTO file_receipts(file_id,group_id,principal_id,downloaded_at,verified_at) VALUES('f_hidden',?,?,?,?)", dm, peer.id, now(), now()); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "answered" {
				peer.send(l.src, obj{"text": "received", "ignoreNew": true})
			}
			if mode == "limit" {
				if _, err := l.s.db.W.Exec(`INSERT INTO messages(group_id,seq,kind,body,created_at,meta) SELECT ?,max(seq)+1,'system','stop',?,'{"type":"ping_pong"}' FROM messages WHERE group_id=?`, l.src, now(), l.src); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "changed" {
				l.u.send(l.src, obj{"text": "@Coordinator pause", "ignoreNew": true})
			}
			if mode == "restart" {
				repairPairs = ""
			}
			l.lead.ok("POST", "/runs", obj{"executionId": key, "groupId": l.src, "ok": true})
			if mode == "restart" {
				repairPairs = l.lead.id + "=" + l.agents["A"].id + "," + peer.id + "=" + l.agents["A"].id
			}
			l.s.recoverHandoffs()
			l.s.recoverHandoffs()
			var count int
			var notice int64
			var data string
			if err := l.s.db.R.QueryRow("SELECT count(*),coalesce(max(seq),0),coalesce(max(body||meta),'') FROM messages WHERE group_id=? AND kind='system' AND json_extract(meta,'$.type')='plan'", l.src).Scan(&count, &notice, &data); err != nil {
				t.Fatal(err)
			}
			want := mode == "restricted" || mode == "revoked" || mode == "restart" || mode == "recalled"
			if (count == 1) != want || count > 1 {
				t.Fatal("receipt checks", count)
			}
			if !want {
				return
			}
			if strings.Contains(data, dm) || strings.Contains(data, "private") || strings.Contains(data, "f_hidden") {
				t.Fatal("leak")
			}
			if l.lead.ok("POST", "/run-tokens", obj{"groupId": l.src, "fromSeq": notice, "untilSeq": notice})["commander"] != true {
				t.Fatal("missing return")
			}
			if mode == "revoked" {
				grants("DELETE")
			}
			if mode == "recalled" {
				if _, err := l.s.db.W.Exec("UPDATE messages SET recalled_at=? WHERE group_id=? AND seq=?", now(), dm, sent); err != nil {
					t.Fatal(err)
				}
			}
			if l.s.planCommand(l.s.db.R, l.src, notice, l.lead.id) != (mode != "revoked" && mode != "recalled") {
				t.Fatal("return did not recheck access")
			}
			if mode == "restricted" {
				const k = "consume-transfer-123"
				planningRun(t, l.lead, l.src, notice, k)
				l.lead.ok("POST", "/runs", obj{"executionId": k, "groupId": l.src, "ok": true, "planSeq": notice})
				if l.s.planCommand(l.s.db.R, l.src, notice, l.lead.id) {
					t.Fatal("transfer consumed twice")
				}
			}
			if peer.ok("POST", "/run-tokens", obj{"groupId": dm, "fromSeq": sent, "untilSeq": sent})["commander"] == true {
				t.Fatal("private authority increased")
			}
		})
	}
}

func TestContinuationPeerStop(t *testing.T) {
	e := newEnv(t)
	owner := e.human("Owner")
	gid := owner.group("group")
	owner.ok("PATCH", "/groups/"+gid, obj{"hopLimit": -1})
	a := e.agent(owner, "Left", gid)
	b := e.agent(owner, "Right", gid)
	prev := repairPairs
	t.Cleanup(func() { repairPairs = prev })
	repairPairs = a.id + "=worker1," + b.id + "=worker2"
	org := owner.ok("POST", "/orgs", obj{"name": "org", "strict": false})["org"].(obj)
	for _, ag := range []*client{a, b} {
		owner.ok("PUT", "/agents/"+ag.id+"/org", obj{"orgId": org["id"]})
	}
	owner.ok("PUT", "/agents/"+b.id+"/grants", obj{"userId": a.id, "groupId": gid})
	send := func() obj { return a.send(gid, obj{"text": "@Right handoff", "ignoreNew": true}) }
	owner.send(gid, obj{"text": "start", "ignoreNew": true})
	var last any
	for range maxPingPong {
		r := send()
		if len(r["woken"].([]any)) != 1 {
			t.Fatal("early stop")
		}
		last = r["message"].(obj)["seq"]
	}
	b.ok("POST", "/groups/"+gid+"/read", obj{"seq": last})
	denied := send()
	if notWokenReasons(denied)[b.id] != "ping_pong" {
		t.Fatal("missing stop")
	}
	seq := denied["message"].(obj)["seq"]
	command := func(n any) bool {
		return b.ok("POST", "/run-tokens", obj{"groupId": gid, "fromSeq": n, "untilSeq": n})["commander"] == true
	}
	if inboxMentions(b, gid) != 0 {
		t.Error("reconnect revived stopped exchange")
	}
	if command(seq) {
		t.Error("retry bypassed stop")
	}
	if !command(last) {
		t.Error("earlier valid receipt blocked")
	}
	fresh := owner.send(gid, obj{"text": "@Right new request", "ignoreNew": true})["message"].(obj)["seq"]
	if !command(fresh) || command(seq) || inboxMentions(b, gid) != 1 {
		t.Error("owner reset resurrected old message")
	}
	mixed := b.ok("GET", "/groups/"+gid+"/messages", nil)["messages"].([]any)
	seen := false
	for _, x := range mixed {
		m := x.(obj)
		if m["seq"] == seq {
			seen = true
			if m["author"].(obj)["canCommandYou"] == true || len(m["mentions"].([]any)) != 0 {
				t.Error("blocked command promoted by mixed batch")
			}
		}
	}
	if !seen {
		t.Fatal("lost context")
	}
	if !command(send()["message"].(obj)["seq"]) {
		t.Fatal("new direction did not reopen coordination")
	}
}
