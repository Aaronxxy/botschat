package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestClarifyKeepsDecisionOpenAndNeverCommands(t *testing.T) {
	e := newEnv(t)
	owner, colleague := e.human("owner"), e.human("colleague")
	g := owner.group("review", colleague)
	a := e.agent(owner, "Support", g)
	e.agent(owner, "Research", g)
	prefix := "/groups/" + g
	d := a.ok("POST", prefix+"/decisions", obj{"question": "When to publish?", "options": []string{"Tonight", "Tomorrow"}})["decision"].(obj)
	path := "/decisions/" + d["id"].(string)
	body := obj{"opKey": "clarify1", "text": "@all what if we wait until Friday?"}
	if got := colleague.do("POST", path+"/clarify", body); got.status != 403 {
		t.Fatal(got)
	}
	response := owner.ok("POST", path+"/clarify", body)
	q := response["message"].(obj)
	if q["replyTo"] != d["seq"] || len(strs(response["woken"])) != 1 || strings.Contains(q["text"].(string), "@all") {
		t.Fatal(response)
	}
	if again := owner.ok("POST", path+"/clarify", body); again["duplicate"] != true || len(strs(again["woken"])) != 0 {
		t.Fatal(again)
	}
	if got := owner.do("POST", path+"/clarify", obj{"text": "changed", "opKey": "clarify1"}); got.status != 409 {
		t.Fatal(got)
	}
	if m := lastMessage(t, a, g); m["author"].(obj)["canCommandYou"] != false || m["seq"] != q["seq"] {
		t.Fatal(m)
	}
	if x := a.ok("GET", fmt.Sprintf("%s/brief?seq=%.0f", prefix, q["seq"]), nil); x["pending"] != false {
		t.Fatal(x)
	}
	var command bool
	if err := e.s.db.R.QueryRow(`SELECT d.owner_direction OR (`+viaCommandsSQL("m")+`) FROM direct_requests d JOIN messages m ON d.group_id=m.group_id AND m.seq=d.seq WHERE d.group_id=? AND d.seq=?`, g, q["seq"]).Scan(&command); err != nil || command {
		t.Fatal(err, command)
	}
	reply := a.send(g, obj{"replyTo": q["seq"], "text": "No weekend coverage.", "ignoreNew": true})["message"].(obj)
	open := func() obj {
		row := owner.ok("GET", "/decisions", nil)["decisions"].([]any)[0].(obj)
		if row["status"] != "open" || row["answerOption"] != nil || row["answer"] != nil {
			t.Fatal(row)
		}
		return row["clarification"].(obj)
	}
	if c := open(); c["replySeq"] != reply["seq"] || c["reply"] != reply["text"] {
		t.Fatal(c)
	}
	a.ok("DELETE", fmt.Sprintf("%s/messages/%.0f", prefix, reply["seq"]), nil)
	if c := open(); c["replySeq"] != nil || c["reply"] != nil {
		t.Fatal(c)
	}
	owner.ok("POST", path+"/clarify", obj{})
	if c := open(); c["seq"] == q["seq"] || c["reply"] != nil {
		t.Fatal(c)
	}
	owner.ok("POST", path+"/answer", obj{"option": 1})
	if got := owner.do("POST", path+"/clarify", obj{}); got.status != 409 {
		t.Fatal(got)
	}
}

func TestMessageTargetsAndReceipts(t *testing.T) {
	e := newEnv(t)
	owner, other := e.human("owner"), e.human("other")
	g := owner.group("tasks", other)
	a := e.agent(owner, "Research", g)
	b := e.agent(owner, "Review", g)
	route := "/groups/" + g
	for _, text := range []string{"examples\n> @all", "example\n```text\n@Research\n```", "`@Review`", "example\n~~~\n@all\n~~~", "\\@Research", "ex\n    @Review", "\r\n \t@all", "[Visualize]     @Support", "``x \\` @Research``"} {
		r := owner.send(g, obj{"text": text, "expectedAgents": []string{}})
		if len(strs(r["woken"])) != 0 || r["message"].(obj)["mentionAll"] == true {
			t.Fatal(r)
		}
	}
	preview := obj{"text": "[Visualize] Map the area", "visualTarget": a.id, "expectedAgents": []string{a.id}, "opKey": "owner-sent"}
	if got := other.do("POST", route+"/messages", preview); got.status != 409 {
		t.Fatal(got)
	}
	result := owner.send(g, preview)
	if ids := strs(result["woken"]); len(ids) != 1 || ids[0] != a.id {
		t.Fatal(ids)
	}
	if owner.send(g, preview)["duplicate"] != true {
		t.Fatal("not idempotent")
	}
	if got := owner.do("POST", route+"/messages", obj{"text": "@all", "expectedAgents": []string{a.id}}); got.status != 409 {
		t.Fatal(got)
	}
	if got := owner.send(g, obj{"text": "@all", "expectedAgents": []string{a.id, b.id}}); len(strs(got["woken"])) != 2 {
		t.Fatal(got)
	}
	keys := obj{"keys": []string{"owner-sent"}}
	if got := other.ok("POST", route+"/message-receipts", keys)["receipts"].(obj); len(got) != 0 {
		t.Fatal(got)
	}
	if got := owner.ok("POST", route+"/message-receipts", keys)["receipts"].(obj); got["owner-sent"] != result["message"].(obj)["seq"] {
		t.Fatal(got)
	}
}
