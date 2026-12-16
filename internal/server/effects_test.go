package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestExecutionReceipts(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("control")
	a := e.agent(u, "A", g)
	b := e.agent(u, "B", g)
	seq := u.send(g, obj{"text": "@A please deliver"})["message"].(obj)["seq"]
	const key = "01234567-89ab-cdef-0123-456789abcdef"
	body := obj{"groupId": g, "executionId": key}
	issue := func(a *client) obj { return a.ok("POST", "/run-tokens", body) }
	rt := issue(a)
	if len(rt["effects"].([]any)) != 0 {
		t.Fatal(rt)
	}
	r := &client{e: e, hc: a.hc, token: rt["token"].(string), id: a.id}
	r.send(g, obj{"text": "private detail", "replyTo": seq, "ignoreNew": true})
	task := r.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "do something"})["task"].(obj)["id"].(string)
	r.ok("PATCH", "/tasks/"+task, obj{"review": "pass"})
	if s := r.do("POST", "/groups/"+g+"/messages", obj{"text": "rollback", "replyTo": seq, "covers": []int{100000}, "ignoreNew": true}); s.status != 400 {
		t.Fatal(s)
	}
	effects := r.ok("GET", "/run-effects", nil)["effects"].([]any)
	if len(effects) != 3 || strings.Contains(fmt.Sprint(effects), "private") || !strings.Contains(fmt.Sprint(effects), "review_pass") {
		t.Fatal(effects)
	}
	r.ok("DELETE", "/run-tokens", nil)
	if len(issue(a)["effects"].([]any)) != 3 {
		t.Fatal("revocation lost receipts")
	}
	if len(issue(b)["effects"].([]any)) != 0 {
		t.Fatal("leaked another agent's actions")
	}
	if r := a.do("POST", "/run-tokens", obj{"groupId": g, "executionId": "bad key"}); r.status != 400 {
		t.Fatal(r)
	}
}
