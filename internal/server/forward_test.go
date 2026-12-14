package server

import (
	"fmt"
	"strings"
	"testing"
)

// v1.5.0: forwarding selected messages into another group as one chat-history card.
func TestForwardMessages(t *testing.T) {
	e := newEnv(t)
	alice, bob, carol := e.human("alice"), e.human("bob"), e.human("carol")
	src := alice.group("src", bob)
	dst := alice.group("dst", carol)
	a := e.agent(alice, "AA", src)
	alice.ok("POST", "/groups/"+dst+"/members", map[string]any{"agentId": a.id})
	seq := func(r map[string]any) any { return r["message"].(map[string]any)["seq"] }

	fid := uploadAs(t, bob, "notes.txt", []byte("secret notes"))
	s1 := seq(bob.send(src, map[string]any{"text": "@AA please run the report", "files": []string{fid}}))
	s2 := seq(alice.send(src, map[string]any{"text": "and @all look at this"}))

	// The card: one message in dst, the note is its text, the snapshot is in meta.
	r := alice.ok("POST", "/forward", map[string]any{"fromGroupId": src, "toGroupId": dst, "seqs": []any{s2, s1}, "text": "@AA see these"})
	m := r["message"].(map[string]any)
	meta := m["meta"].(map[string]any)
	if m["text"] != "@AA see these" || meta["type"] != "forward" || meta["fromGroupName"] != "src" || meta["fromGroupId"] != src {
		t.Fatalf("card: %v", m)
	}
	items := meta["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["seq"].(float64) != s1.(float64) {
		t.Fatalf("items in seq order: %v", items)
	}
	first := items[0].(map[string]any)
	if first["author"].(map[string]any)["name"] != "bob" || !strings.Contains(first["text"].(string), "run the report") || len(first["files"].([]any)) != 1 {
		t.Fatalf("first item: %v", first)
	}
	// Only the note's @ wakes; the @AA and @all inside the forwarded messages don't.
	if w := strs(r["woken"]); len(w) != 1 || w[0] != a.id {
		t.Fatalf("woken: %v", r["woken"])
	}
	// The snapshot carries no command authority.
	if _, ok := first["author"].(map[string]any)["canCommandYou"]; ok {
		t.Fatal("snapshot author carries canCommandYou")
	}

	// carol (only in dst) can open the forwarded attachment; a stranger can't.
	if r := carol.do("GET", "/files/"+fid, nil); r.status != 200 || r.raw != "secret notes" {
		t.Fatalf("carol download: %d %q", r.status, r.raw)
	}
	dave := e.human("dave")
	if r := dave.do("GET", "/files/"+fid, nil); r.status != 404 {
		t.Fatalf("stranger download: %d", r.status)
	}

	// carol can't forward from src, which she isn't in; nobody can forward into a group they aren't in.
	if r := carol.do("POST", "/forward", map[string]any{"fromGroupId": src, "toGroupId": dst, "seqs": []any{s1}}); r.status != 404 {
		t.Fatalf("forward from a group you aren't in: %d", r.status)
	}
	if r := bob.do("POST", "/forward", map[string]any{"fromGroupId": src, "toGroupId": dst, "seqs": []any{s1}}); r.status != 404 {
		t.Fatalf("forward into a group you aren't in: %d", r.status)
	}
	// Bad input.
	if r := alice.do("POST", "/forward", map[string]any{"fromGroupId": src, "toGroupId": dst, "seqs": []any{}}); r.status != 400 {
		t.Fatalf("no seqs: %d", r.status)
	}
	if r := alice.do("POST", "/forward", map[string]any{"fromGroupId": src, "toGroupId": dst, "seqs": []any{999}}); r.status != 400 {
		t.Fatalf("missing seq: %d", r.status)
	}
	// Only invalid or duplicate seqs: refused, no empty card.
	if r := alice.do("POST", "/forward", map[string]any{"fromGroupId": src, "toGroupId": dst, "seqs": []any{0, -1}}); r.status != 400 {
		t.Fatalf("invalid seqs: %d", r.status)
	}
	// Recalling the card takes back carol's access to the attachment.
	c2 := seq(alice.ok("POST", "/forward", map[string]any{"fromGroupId": src, "toGroupId": dst, "seqs": []any{s1}}))
	alice.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%v", dst, c2), nil)
	e.s.db.W.Exec(`DELETE FROM forwarded_files WHERE group_id=? AND seq<>?`, dst, c2) // leave only the recalled card's grant (none)
	if r := carol.do("GET", "/files/"+fid, nil); r.status != 404 {
		t.Fatalf("download after the card was recalled: %d", r.status)
	}
	// A card with no note is fine; forwarding a card again flattens it one level.
	card := seq(alice.ok("POST", "/forward", map[string]any{"fromGroupId": src, "toGroupId": dst, "seqs": []any{s1}}))
	again := alice.ok("POST", "/forward", map[string]any{"fromGroupId": dst, "toGroupId": src, "seqs": []any{card}})["message"].(map[string]any)
	inner := again["meta"].(map[string]any)["items"].([]any)
	if len(inner) != 1 || inner[0].(map[string]any)["seq"].(float64) != s1.(float64) {
		t.Fatalf("re-forwarded card: %v", inner)
	}
	// The agent can forward too (it is in both groups).
	if r := a.do("POST", "/forward", map[string]any{"fromGroupId": src, "toGroupId": dst, "seqs": []any{s1}, "text": "for the record"}); r.status != 200 {
		t.Fatalf("agent forward: %d %v", r.status, r.body)
	}
	// Reading dst returns the card with its meta.
	ms := carol.ok("GET", "/groups/"+dst+"/messages", nil)["messages"].([]any)
	found := false
	for _, x := range ms {
		if mm, ok := x.(map[string]any)["meta"].(map[string]any); ok && mm["type"] == "forward" {
			found = true
		}
	}
	if !found {
		t.Fatal("card not returned with meta")
	}
}

// v1.5.0: agents forward with the forward_messages tool; a restricted run can't.
func TestForwardTool(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	g1, g2 := alice.group("g1"), alice.group("g2")
	cc := e.agent(alice, "CC", g1)
	alice.ok("POST", "/groups/"+g2+"/members", map[string]any{"agentId": cc.id})
	s1 := alice.send(g1, map[string]any{"text": "the numbers are in"})["message"].(map[string]any)["seq"]

	// A restricted run (no commander @) can't forward.
	rt := cc.ok("POST", "/run-tokens", map[string]any{"groupId": g1})["token"].(string)
	// It isn't even offered the tool, like the other write tools.
	_, out := mcpPost(t, e, rt, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "forward_messages", "arguments": map[string]any{"fromGroupId": g1, "groupId": g2, "seqs": []any{s1}}}})
	if out["error"] == nil && !isErr(out["result"].(map[string]any)) {
		t.Fatalf("restricted run forwarded: %v", out)
	}
	// The agent's own token can.
	r := callTool(t, e, cc.token, "forward_messages", map[string]any{"fromGroupId": g1, "groupId": g2, "seqs": []any{s1}, "text": "FYI"})
	if isErr(r) || !strings.Contains(resultText(r), g2) {
		t.Fatalf("agent forward: %v", r)
	}
	ms := alice.ok("GET", "/groups/"+g2+"/messages", nil)["messages"].([]any)
	last := ms[len(ms)-1].(map[string]any)
	if last["text"] != "FYI" || last["meta"].(map[string]any)["type"] != "forward" {
		t.Fatalf("card in g2: %v", last)
	}
}

func TestForwardExpiresWithSourceFile(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.human("alice"), e.human("bob")
	src, dst, third := alice.group("src"), alice.group("dst", bob), bob.group("third")
	fid := uploadAs(t, alice, "notes.txt", []byte("snapshot attachment"))
	m := alice.send(src, obj{"text": "keep this text", "files": []string{fid}})["message"].(obj)
	card := alice.ok("POST", "/forward", obj{"fromGroupId": src, "toGroupId": dst, "seqs": []any{m["seq"]}})["message"].(obj)
	assertCard := func(msg obj, expired bool) {
		t.Helper()
		item := msg["meta"].(obj)["items"].([]any)[0].(obj)
		file := item["files"].([]any)[0].(obj)
		if item["text"] != "keep this text" || file["name"] != "notes.txt" || (file["unavailable"] == true) != expired {
			t.Fatalf("bad snapshot: %v", item)
		}
	}
	assertCard(card, false)
	alice.ok("DELETE", "/groups/"+src, nil)
	assertCard(lastMessage(t, bob, dst), true)
	if r := bob.do("GET", "/files/"+fid, nil); r.status != 404 {
		t.Fatalf("expired download: %d", r.status)
	}
	again := bob.ok("POST", "/forward", obj{"fromGroupId": dst, "toGroupId": third, "seqs": []any{card["seq"]}})["message"].(obj)
	assertCard(again, true)
	var n int
	if err := e.s.db.R.QueryRow("SELECT count(*) FROM forwarded_files WHERE file_id=?", fid).Scan(&n); err != nil || n != 0 {
		t.Fatalf("expired grants=%d err=%v", n, err)
	}
}
