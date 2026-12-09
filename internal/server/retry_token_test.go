package server

import "testing"

// v1.4.4: a retry whose wake expired names its message range; the first attempt already marked those
// messages read, so the commander check looks at the range instead of unread @s.
func TestRetryRunTokenUsesRange(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.human("alice"), e.human("bob")
	gid := alice.group("g", bob)
	a := e.agent(alice, "AA", gid)

	seq := func(r map[string]any) int64 { return int64(r["message"].(map[string]any)["seq"].(float64)) }
	own := seq(alice.send(gid, map[string]any{"text": "@AA tidy up"}))
	other := seq(bob.send(gid, map[string]any{"text": "@AA do this too"}))
	// The first attempt read everything.
	e.s.db.W.Exec(`UPDATE members SET last_read_seq=? WHERE group_id=? AND principal_id=?`, other, gid, a.id)

	tier := func(body map[string]any) any { body["groupId"] = gid; return a.ok("POST", "/run-tokens", body)["tier"] }
	if got := tier(map[string]any{}); got != "restricted" {
		t.Fatalf("no range, all read: %v", got)
	}
	if got := tier(map[string]any{"fromSeq": own, "untilSeq": own}); got != "project" {
		t.Fatalf("range with the owner's @: %v", got)
	}
	// A range holding only someone who can't command it stays restricted.
	if got := tier(map[string]any{"fromSeq": other, "untilSeq": other}); got != "restricted" {
		t.Fatalf("range with a non-commander's @: %v", got)
	}
	// A range that misses the @ stays restricted.
	if got := tier(map[string]any{"fromSeq": other + 1, "untilSeq": other + 5}); got != "restricted" {
		t.Fatalf("range without the @: %v", got)
	}
	// A recalled @ doesn't count.
	e.s.db.W.Exec(`UPDATE messages SET recalled_at=? WHERE group_id=? AND seq=?`, now(), gid, own)
	if got := tier(map[string]any{"fromSeq": own, "untilSeq": other}); got != "restricted" {
		t.Fatalf("recalled @: %v", got)
	}
	e.s.db.W.Exec(`UPDATE messages SET recalled_at=NULL WHERE group_id=? AND seq=?`, gid, own)
	// Older than a day doesn't count (the listener drops such retries).
	e.s.db.W.Exec(`UPDATE messages SET created_at=created_at-? WHERE group_id=? AND seq=?`, int64(25*3600e3), gid, own)
	if got := tier(map[string]any{"fromSeq": own, "untilSeq": other}); got != "restricted" {
		t.Fatalf("day-old @: %v", got)
	}
	// The listener's local ceiling still caps it.
	if got := tier(map[string]any{"fromSeq": own, "untilSeq": other, "maxTier": "restricted"}); got != "restricted" {
		t.Fatalf("maxTier cap: %v", got)
	}
}
