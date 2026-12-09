package server

import "testing"

// v1.4.6: agents can't create groups (an Orca worker made a test group as strategy-research on 12-09,
// which pulled its owner in); people still can, and agents still open DMs.
func TestAgentCannotCreateGroup(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	a := e.agent(alice, "AA", gid)
	if r := a.do("POST", "/groups", map[string]any{"name": "zz-test"}); r.status != 403 {
		t.Fatalf("agent created a group: %d", r.status)
	}
	if r := a.do("POST", "/chats", map[string]any{"with": alice.id}); r.status != 200 {
		t.Fatalf("agent DM: %d", r.status)
	}
}

// v1.4.6: an agent can't answer a person's message that wasn't aimed at it.
func TestAgentRepliesOnlyWhenAddressed(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	a, b := e.agent(alice, "AA", gid), e.agent(alice, "BB", gid)
	seq := func(r map[string]any) any { return r["message"].(map[string]any)["seq"] }

	toB := seq(alice.send(gid, map[string]any{"text": "@BB can you restart?"}))
	if r := a.do("POST", "/groups/"+gid+"/messages", map[string]any{"text": "yes", "replyTo": toB, "ignoreNew": true}); r.status != 403 || r.body["error"].(map[string]any)["code"] != "not_addressed" {
		t.Fatalf("reply to someone else's question: %d %v", r.status, r.body)
	}
	if r := b.do("POST", "/groups/"+gid+"/messages", map[string]any{"text": "yes", "replyTo": toB, "ignoreNew": true}); r.status != 200 {
		t.Fatalf("addressed agent: %d", r.status)
	}
	// A plain message with no @ is not aimed at anyone.
	plain := seq(alice.send(gid, map[string]any{"text": "anyone around?"}))
	if r := a.do("POST", "/groups/"+gid+"/messages", map[string]any{"text": "me", "replyTo": plain, "ignoreNew": true}); r.status != 403 {
		t.Fatalf("reply to un-aimed message: %d", r.status)
	}
	// A person replying to the agent, and @all, are aimed at it.
	own := seq(a.send(gid, map[string]any{"text": "report ready", "ignoreNew": true}))
	re := seq(alice.send(gid, map[string]any{"text": "thanks, one more", "replyTo": own}))
	if r := a.do("POST", "/groups/"+gid+"/messages", map[string]any{"text": "sure", "replyTo": re, "ignoreNew": true}); r.status != 200 {
		t.Fatalf("reply to a reply: %d", r.status)
	}
	all := seq(alice.send(gid, map[string]any{"text": "@all status?", "mentionAll": true}))
	if r := a.do("POST", "/groups/"+gid+"/messages", map[string]any{"text": "ok", "replyTo": all, "ignoreNew": true}); r.status != 200 {
		t.Fatalf("reply to @all: %d", r.status)
	}
	// Posting without a reply, and replying to another agent, are unchanged.
	if r := a.do("POST", "/groups/"+gid+"/messages", map[string]any{"text": "done with the task", "ignoreNew": true}); r.status != 200 {
		t.Fatalf("plain post: %d", r.status)
	}
	if r := a.do("POST", "/groups/"+gid+"/messages", map[string]any{"text": "noted", "replyTo": seq(b.send(gid, map[string]any{"text": "b says", "ignoreNew": true})), "ignoreNew": true}); r.status != 200 {
		t.Fatalf("reply to an agent: %d", r.status)
	}
}
