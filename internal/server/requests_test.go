package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestRequestCoverage(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("control")
	a := e.agent(u, "A", g)
	b := e.agent(u, "B", g)
	ask := func(text string) float64 { return u.send(g, obj{"text": text})["message"].(obj)["seq"].(float64) }
	x := ask("@A first")
	y := ask("@A second")
	z := ask("@B other")
	ask("@all broadcast")
	check := func(n int) {
		t.Helper()
		got := a.ok("GET", "/inbox", nil)["directRequests"].([]any)
		if len(got) != n {
			t.Fatalf("pending %+v, want %d", got, n)
		}
	}
	check(2)
	a.ok("GET", "/groups/"+g+"/messages", nil)
	check(2)
	post := func(body obj) float64 {
		body["ignoreNew"] = true
		return a.send(g, body)["message"].(obj)["seq"].(float64)
	}
	post(obj{"text": "daily summary"})
	post(obj{"text": "收到", "replyTo": x})
	post(obj{"text": "working on it", "replyTo": y, "response": "progress"})
	post(obj{"text": "failed", "replyTo": x, "response": "notice"})
	check(2)
	reply := post(obj{"text": "first result", "replyTo": x})
	check(1)
	requests := func(seq float64) obj {
		t.Helper()
		r := a.ok("GET", fmt.Sprintf("/groups/%s/messages?after=%d&limit=1", g, int(seq)-1), nil)["messages"].([]any)[0].(obj)
		return r["requests"].([]any)[0].(obj)
	}
	if rx, ry := requests(x), requests(y); rx["firstKind"] != "ack" || ry["firstKind"] != "progress" || rx["readAt"] == nil || rx["answerAt"] == nil || rx["answerAt"] != rx["updateAt"] || ry["firstAt"] != ry["updateAt"] {
		t.Fatal(rx, ry)
	}
	if requests(x)["answerSeq"] != reply || requests(y)["answerSeq"] != nil || requests(y)["firstSeq"] == nil {
		t.Fatal("wrong coverage")
	}
	if r := a.do("POST", "/groups/"+g+"/messages", obj{"text": "invalid", "replyTo": y, "covers": []float64{z}}); r.status != 400 {
		t.Fatal(r)
	}
	check(1)
	a.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%d", g, int(reply)), nil)
	check(2)
	cmd := runToken(t, e, a, g, "full")
	if s, bad := botTool(t, e, cmd.token, "send_message", obj{"groupId": g, "text": "answers to both", "replyTo": x, "covers": []float64{y, y}}); bad {
		t.Fatal(s)
	}
	check(0)
	if requests(x)["answerSeq"] != requests(y)["answerSeq"] {
		t.Fatal("explicit combination was lost")
	}
	if len(b.ok("GET", "/inbox", nil)["directRequests"].([]any)) != 1 {
		t.Fatal("another agent cleared B's request")
	}
	w := ask("@A third")
	a.ok("POST", "/runs/start", obj{"groupId": g, "requestSeq": w})
	check(0)
	if requests(w)["startedAt"] == nil || requests(w)["answerSeq"] != nil {
		t.Fatal("starting a run must not clear a question")
	}
	v := ask("@A fourth")
	u.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%d", g, int(v)), nil)
	check(0)
}

func TestDirectedPrivateMessage(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	a := e.agent(u, "Private", "")
	dm := u.ok("POST", "/chats", obj{"with": a.id})["group"].(obj)["id"].(string)
	m := u.send(dm, obj{"text": "please check"})["message"].(obj)
	if len(m["requests"].([]any)) != 1 {
		t.Fatal(m)
	}
}

func TestQuickStatusDoesNotSettleOrWake(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("review")
	sec := u.group("other")
	a := e.agent(u, "Agent", g)
	b := e.agent(u, "Bob", g)
	x := u.send(g, obj{"text": "@Agent progress?"})["message"].(obj)["seq"].(float64)
	u.ok("POST", "/groups/"+sec+"/members", obj{"agentId": a.id})
	u.ok("POST", "/groups/"+sec+"/tasks", obj{"dependsOn": []string{}, "title": "private", "assigneeId": a.id})
	endpoint := fmt.Sprintf("/groups/%s/brief?seq=%d", g, int(x))
	if got := a.ok("GET", endpoint, nil); got["pending"] != true || len(got["tasks"].([]any)) != 0 {
		t.Fatal(got)
	}
	if got := b.ok("GET", endpoint, nil); got["pending"] == true {
		t.Fatal(got)
	}
	brief := obj{"text": "@Bob work now", "response": "brief", "replyTo": x, "ignoreNew": true}
	if r := a.send(g, brief); len(r["woken"].([]any)) != 0 {
		t.Fatal(r)
	}
	if r := a.do("POST", "/groups/"+g+"/messages", brief); r.status != 409 {
		t.Fatal(r)
	}
	if r := a.ok("GET", endpoint, nil); r["pending"] != false {
		t.Fatal(r)
	}
	if r := a.ok("GET", "/inbox", nil)["directRequests"].([]any); len(r) != 1 || r[0].(obj)["firstSeq"] == nil || r[0].(obj)["firstKind"] != "brief" || r[0].(obj)["updateAt"] != nil || r[0].(obj)["readAt"] != nil {
		t.Fatal(r)
	}
	y := u.send(g, obj{"text": "@Agent results?"})["message"].(obj)["seq"]
	a.send(g, obj{"replyTo": y, "text": "done", "ignoreNew": true})
	brief["replyTo"] = y
	if r := a.do("POST", "/groups/"+g+"/messages", brief); r.status != 409 {
		t.Fatal(r)
	}
}
func TestOwnerCorrectionStopsOldRunAtDecisionPoint(t *testing.T) {
	e := newEnv(t)
	u := e.human("owner")
	v := e.human("someone")
	g := u.group("team", v)
	a, b := e.agent(u, "Lead", g), e.agent(u, "Dev", g)
	u.ok("PUT", "/agents/"+a.id+"/helpers", obj{"helperIds": []string{b.id}})
	dm := u.ok("POST", "/chats", obj{"with": a.id})["group"].(obj)["id"].(string)
	seq := u.send(g, obj{"text": "@Lead start plan A"})["message"].(obj)["seq"]
	issue := func(key string) *client {
		r := a.ok("POST", "/run-tokens", obj{"groupId": g, "fromSeq": seq, "untilSeq": seq, "executionId": key})
		if r["commander"] != true || r["tier"] == "restricted" {
			t.Fatal("need commander")
		}
		return &client{e: e, hc: a.hc, token: r["token"].(string), id: a.id}
	}
	const oldKey = "busy_0123456789"
	old := issue(oldKey)
	create := "/groups/" + g + "/tasks"
	v.send(g, obj{"text": "@Lead stop now"})
	u.send(dm, obj{"text": "收到"})
	task := taskOf(old.ok("POST", create, obj{"dependsOn": []string{}, "title": "A", "assigneeId": a.id}))
	url := "/tasks/" + task["id"].(string)
	stop := u.send(dm, obj{"text": "change direction and pause A"})["message"].(obj)["seq"]
	expectStop := func(c *client) {
		t.Helper()
		if r := c.do("PATCH", url, obj{"review": "pass"}); r.errCode() != "direction_changed" {
			t.Fatal(r)
		}
		if r := c.do("POST", create, obj{"dependsOn": []string{}, "title": "more A"}); r.errCode() != "direction_changed" {
			t.Fatal(r)
		}
		if txt, fail := botTool(t, e, c.token, "delegate", obj{"dependsOn": []string{}, "helper": "Dev", "task": "obsolete A"}); !fail || !strings.Contains(txt, "暂停原计划") {
			t.Fatal(txt)
		}
		c.ok("PATCH", url, obj{"progress": "paused"})
		c.send(g, obj{"replyTo": seq, "text": "paused", "response": "progress", "ignoreNew": true})
	}
	expectStop(old)
	old.ok("DELETE", "/run-tokens", nil)
	expectStop(issue(oldKey))
	fresh := issue("next_0123456789")
	fresh.ok("POST", create, obj{"dependsOn": []string{}, "title": "plan B"})
	// A group correction must also survive a token rotation or a request
	// that was queued while an older execution was arriving.
	q := u.send(g, obj{"text": "@Lead stop B"})["message"].(obj)["seq"]
	if r := fresh.do("PATCH", url, obj{"status": "done"}); r.errCode() != "direction_changed" {
		t.Fatal(r)
	}
	u.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%d", g, int(q.(float64))), nil)
	fresh.ok("PATCH", url, obj{"status": "doing"})
	u.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%d", dm, int(stop.(float64))), nil)
}
func TestPendingRequestsByOwner(t *testing.T) {
	e := newEnv(t)
	u, v := e.human("alice"), e.human("other")
	g := u.group("test", v)
	a := e.agent(u, "Lead", g)
	dm := u.ok("POST", "/chats", obj{"with": a.id})["group"].(obj)["id"].(string)
	route := "/agents/" + a.id + "/requests"
	x := u.send(g, obj{"text": "@Lead private request body"})["message"].(obj)["seq"]
	v.send(g, obj{"text": "@Lead someone else's question"})
	u.send(dm, obj{"text": "谢谢！"})
	a.ok("POST", "/runs/start", obj{"groupId": g, "requestSeq": x})
	a.send(g, obj{"ignoreNew": true, "text": "checking", "replyTo": x, "response": "progress"})
	if v.do("GET", route, nil).status != 404 || a.do("GET", route, nil).status != 403 {
		t.Fatal("unauthorised access to pending requests")
	}
	list := u.ok("GET", route, nil)["requests"].([]any)
	if len(list) != 1 || list[0].(obj)["seq"] != x || list[0].(obj)["startedAt"] == nil || strings.Contains(fmt.Sprint(list), "private request body") {
		t.Fatal(list)
	}
	a.send(g, obj{"ignoreNew": true, "text": "done", "replyTo": x})
	if n := len(u.ok("GET", route, nil)["requests"].([]any)); n != 0 {
		t.Fatal(n)
	}
}
