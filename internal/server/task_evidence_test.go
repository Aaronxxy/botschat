package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestActualAuthorCannotReviewOwnWork(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	lead, dev, qa := e.agent(u, "Lead", g), e.agent(u, "Dev", g), e.agent(u, "QA", g)
	task := taskOf(lead.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "spec", "goal": "verify every row", "assigneeId": dev.id, "independentReview": true}))
	url := "/tasks/" + task["id"].(string)
	update := func(a *client, p obj) obj { return taskOf(a.ok("PATCH", url, p)) }
	deny := func(a *client, p obj) {
		t.Helper()
		if r := a.do("PATCH", url, p); r.status != 409 && r.status != 403 && r.status != 400 {
			t.Fatal("bypassed independent review", p, r)
		}
	}
	deny(lead, obj{"review": "pass"})
	deny(dev, obj{"status": "done"})
	msg := func(a *client, text string) any {
		return a.send(g, obj{"text": text, "ignoreNew": true})["message"].(obj)["seq"]
	}
	deny(lead, obj{"deliverySeq": msg(lead, "收到")})
	deny(lead, obj{"deliverySeq": msg(dev, "a different output")})
	seq := msg(lead, "attached specification and 2000 rows")
	task = update(lead, obj{"deliverySeq": seq})
	if task["deliveredBy"] != lead.id || task["assignee"].(obj)["id"] != dev.id {
		t.Fatal(task)
	}
	deny(lead, obj{"review": "pass"})
	deny(lead, obj{"status": "done"})
	deny(lead, obj{"independentReview": false})
	deny(lead, obj{"review": "pass", "assigneeId": qa.id})
	deny(lead, obj{"reviewerId": lead.id})
	update(lead, obj{"reviewerId": qa.id})
	deny(dev, obj{"review": "pass"})
	deny(qa, obj{"review": "pass", "goal": "easier scope"})
	deny(qa, obj{"review": "pass", "scopeVersion": 1})
	task = update(qa, obj{"review": "pass", "note": "checked complete coverage"})
	if task["reviewedBy"] != qa.id || task["status"] != "done" {
		t.Fatal(task)
	}
	lead.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%.0f", g, seq), nil)
	refreshed, err := e.s.loadTask(e.s.db.R, task["id"].(string))
	if err != nil || refreshed.Status != "blocked" || refreshed.DeliveredBy != "" || refreshed.ReviewedBy != "" {
		t.Fatal(refreshed, err)
	}
	deny(qa, obj{"review": "pass"})
	plain := taskOf(dev.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "ordinary", "risk": "low", "assigneeId": dev.id}))
	dev.ok("PATCH", "/tasks/"+plain["id"].(string), obj{"status": "done"})
}
func TestReleaseAuthorityRequiresCurrentScopeAndBinding(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	lead, dev, qa := e.agent(u, "Lead", g), e.agent(u, "Dev", g), e.agent(u, "QA", g)
	u.ok("PATCH", "/agents/"+lead.id, obj{"bridgeIdentity": "bridge:lead"})
	task := taskOf(u.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "build", "goal": "ship tested version", "assigneeId": dev.id, "risk": "high", "leadId": lead.id, "reviewerId": qa.id}))
	id := task["id"].(string)
	url := "/tasks/" + id
	update := func(a *client, p obj) obj { t.Helper(); return taskOf(a.ok("PATCH", url, p)) }
	apply := func() string {
		t.Helper()
		d := lead.ok("POST", "/groups/"+g+"/decisions", obj{"taskId": id, "question": "release?", "options": []string{"yes", "no"}})["decision"].(obj)
		return d["id"].(string)
	}
	approve := func() string {
		t.Helper()
		d := apply()
		u.ok("POST", "/decisions/"+d+"/answer", obj{"option": 0})
		return d
	}
	pending := apply()
	update(lead, obj{"freezeReason": "waiting for evidence"})
	if r := u.do("POST", "/decisions/"+pending+"/answer", obj{"option": 0}); r.status != 409 {
		t.Fatal("approval still live", r)
	}
	for _, p := range []obj{{"review": "pass"}, {"status": "done"}, {"freezeReason": ""}, {"leadId": dev.id}} {
		if r := lead.do("PATCH", url, p); r.status == 200 {
			t.Fatal("bypassed freeze", p)
		}
	}
	if r := lead.do("POST", "/groups/"+g+"/decisions", obj{"taskId": id, "question": "release?", "options": []string{"yes", "no"}}); r.status != 409 {
		t.Fatal(r)
	}
	update(u, obj{"freezeReason": ""})
	approved := approve()
	seq := dev.send(g, obj{"text": "completed independent test report", "ignoreNew": true})["message"].(obj)["seq"]
	updated := update(dev, obj{"deliverySeq": seq})
	if updated["approvalId"] != "" {
		t.Fatal("new evidence kept old approval", updated)
	}
	if r := qa.do("PATCH", url, obj{"review": "pass"}); r.status != 409 {
		t.Fatal(r)
	}
	approved = apply()
	input := taskOf(u.ok("POST", "/groups/"+g+"/tasks", obj{"title": "input", "dependsOn": []string{}}))
	update(lead, obj{"dependsOn": []any{input["id"]}, "scopeVersion": updated["scopeVersion"]})
	u.ok("POST", "/decisions/"+approved+"/answer", obj{"option": 0})
	task = update(qa, obj{"review": "pass"})
	if task["approvalId"] != approved || task["reviewedBy"] != qa.id {
		t.Fatal(task)
	}
	links := obj{"dependsOn": []string{}, "scopeVersion": task["scopeVersion"]}
	if dev.do("PATCH", url, links).status != 403 || qa.do("PATCH", url, links).status != 403 {
		t.Fatal("assignee or reviewer bypassed lead control")
	}
	linked := update(lead, links)
	for _, k := range []string{"approvalId", "reviewedBy", "status", "doneAt", "deliverySeq", "deliveredBy", "goal", "title", "risk"} {
		if linked[k] != task[k] {
			t.Fatalf("dependency edit changed %s: %v", k, linked)
		}
	}
	task = linked
	data := obj{"agentId": lead.id, "groupId": g, "authorityVersion": lead.ok("GET", "/me", nil)["authorityVersion"], "scopeVersion": task["scopeVersion"], "bridgeIdentity": "bridge:lead", "operation": "release", "approvalId": approved, "goal": task["goal"]}
	check := func(a *client) bool { return a.do("POST", url+"/authority", data).status == 200 }
	if v := lead.ok("POST", url+"/authority", data); v["allowed"] != true {
		t.Fatal(v)
	}
	if check(dev) || check(runToken(t, e, lead, g, "restricted")) {
		t.Fatal("wrong caller was accepted")
	}
	for k := range data {
		value := data[k]
		delete(data, k)
		if check(lead) {
			t.Fatal("missing field", k)
		}
		data[k] = value
	}
	update(lead, obj{"freezeReason": "hold release"})
	if check(lead) {
		t.Fatal("already-approved item was allowed during freeze")
	}
	update(u, obj{"freezeReason": ""})
	if check(lead) {
		t.Fatal("unfreeze restored old approval")
	}
}
func TestReviewControlsFollowHandoff(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("team")
	a, b, d := e.agent(u, "Old", g), e.agent(u, "Next", g), e.agent(u, "Dev", g)
	u.ok("PUT", "/agents/"+a.id+"/helpers", obj{"helperIds": []string{d.id}})
	task := taskOf(u.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "release", "assigneeId": d.id, "leadId": a.id}))
	id := task["id"].(string)
	a.ok("PATCH", "/tasks/"+id, obj{"freezeReason": "hold"})
	u.ok("POST", "/org/replace", obj{"from": a.id, "to": b.id})
	row, err := e.s.loadTask(e.s.db.R, id)
	if err != nil || row.LeadID != b.id || row.FreezeReason != "hold" {
		t.Fatal(row, err)
	}
	if r := a.do("PATCH", "/tasks/"+id, obj{"freezeReason": ""}); r.status == 200 {
		t.Fatal("old lead retained control")
	}
	ws := wsOf(t, u, b.id)
	cmd := runToken(t, e, b, ws, "full")
	s, bad := botTool(t, e, cmd.token, "delegate", obj{"dependsOn": []string{}, "helper": d.id, "task": "write complete report", "goal": "verify all changes", "independentReview": true})
	if bad || !strings.Contains(s, "t_") {
		t.Fatal(s)
	}
	var required bool
	var goal string
	if err := e.s.db.R.QueryRow(`SELECT goal,independent_review FROM tasks WHERE group_id=? AND assignee_id=?`, ws, d.id).Scan(&goal, &required); err != nil || !required || goal != "verify all changes" {
		t.Fatal(goal, required, err)
	}
}
func TestRevisionAfterRejection(t *testing.T) {
	e := newEnv(t)
	u := e.human("owner")
	g := u.group("team")
	lead, dev, qa := e.agent(u, "Lead", g), e.agent(u, "Dev", g), e.agent(u, "QA", g)
	high := taskOf(lead.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "important", "risk": "high", "assigneeId": dev.id}))
	if high["independentReview"] != true {
		t.Fatal(high)
	}
	task := taskOf(lead.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "spec", "assigneeId": dev.id, "reviewerId": qa.id}))
	url := "/tasks/" + task["id"].(string)
	submit := func(text string) any {
		seq := lead.send(g, obj{"ignoreNew": true, "text": text})["message"].(obj)["seq"]
		lead.ok("PATCH", url, obj{"deliverySeq": seq})
		return seq
	}
	first := submit("my draft")
	task = taskOf(qa.ok("PATCH", url, obj{"review": "reject", "note": "missing tests"}))
	if task["deliverySeq"] != nil && task["deliverySeq"] != float64(0) {
		t.Fatal(task)
	}
	if r := qa.do("PATCH", url, obj{"review": "pass"}); r.errCode() != "review_required" {
		t.Fatal(r)
	}
	if r := lead.do("PATCH", url, obj{"deliverySeq": first}); r.errCode() != "delivery_rejected" {
		t.Fatal(r)
	}
	submit("the new report with tests")
	qa.ok("PATCH", url, obj{"review": "pass"})
}
