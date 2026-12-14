package server

import (
	"fmt"
	"strings"
	"testing"

	"pichat/internal/store"
)

// One member and one message per group isolate the overhead of building the sidebar.
func BenchmarkListGroups100(b *testing.B) {
	db, err := store.Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	if _, err := db.W.Exec(`
		INSERT INTO principals(id,kind,name,display_name,created_at) VALUES('u_a','human','alice','Alice',1);
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<100)
		INSERT INTO groups(id,kind,name,owner_id,last_seq,created_at) SELECT 'g_'||i,'group','g','u_a',1,i FROM n;
		INSERT INTO members(group_id,principal_id,nick,role,joined_at) SELECT id,'u_a','Alice','owner',1 FROM groups;
		INSERT INTO messages(group_id,seq,author_id,kind,body,created_at) SELECT id,1,'u_a','text','hello',created_at FROM groups;
	`); err != nil {
		b.Fatal(err)
	}
	s := &Server{db: db, work: newWorking()}
	c := &ctx{a: &actor{ID: "u_a", Kind: "human"}}
	for b.Loop() {
		r, err := s.listGroups(c)
		if err != nil {
			b.Fatal(err)
		}
		if got := len(r.(obj)["groups"].([]obj)); got != 100 {
			b.Fatalf("got %d groups", got)
		}
	}
}

func TestGroupSummaryMessageAndPeer(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.human("alice"), e.human("bob")
	gid := alice.group("team", bob)
	cc := e.agent(alice, "CC", "")
	// A DM with no messages should still have a name and peer.
	dm := alice.ok("POST", "/chats", obj{"with": cc.id})["group"].(map[string]any)["id"].(string)
	if _, err := e.s.db.W.Exec("UPDATE members SET nick='B' WHERE group_id=? AND principal_id=?", gid, bob.id); err != nil {
		t.Fatal(err)
	}
	text := "@alice " + strings.Repeat("长", 100)
	msg := bob.send(gid, obj{"text": text})["message"].(map[string]any)
	list := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, v := range alice.ok("GET", "/groups", nil)["groups"].([]any) {
			g := v.(map[string]any)
			id := g["id"].(string)
			if out[id] != nil {
				t.Fatalf("duplicate group %s", id)
			}
			out[id] = g
		}
		return out
	}
	all := list()
	g := all[gid]
	last := g["lastMessage"].(map[string]any)
	if last["authorName"] != "B" || last["text"] != truncRunes(text, 80) || last["seq"] != msg["seq"] || g["mentionsMe"] != float64(1) {
		t.Fatalf("message summary: %v", g)
	}
	d := all[dm]
	peer := d["peer"].(map[string]any)
	if d["lastMessage"] != nil || d["name"] != "CC" || peer["id"] != cc.id || peer["platform"] != "claude_code" {
		t.Fatalf("DM summary: %v", d)
	}
	bob.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%.0f", gid, msg["seq"]), nil)
	g = list()[gid]
	if g["lastMessage"].(map[string]any)["text"] != "[已撤回]" || g["mentionsMe"] != float64(0) {
		t.Fatalf("summary after recall: %v", g)
	}
}
