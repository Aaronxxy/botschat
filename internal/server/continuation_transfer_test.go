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
