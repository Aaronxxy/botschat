package server

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

func TestDelegationChecksAndReceipts(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	lead := e.agent(alice, "Lead", gid)
	dev := e.agent(alice, "Dev", gid)
	info := alice.ok("PUT", "/agents/"+lead.id+"/helpers", obj{"helperIds": []string{dev.id}})["agent"].(obj)
	ws := info["workspaceId"].(string)
	cmd := runToken(t, e, lead, gid, "project")
	send := func() string {
		t.Helper()
		r, failed := botTool(t, e, cmd.token, "delegate", obj{"dependsOn": []string{}, "helper": "Dev", "task": "Inspect issue"})
		if failed {
			t.Fatal(r)
		}
		return r
	}
	if got := send(); !strings.Contains(got, "已设一次跟进") || !strings.Contains(got, "待确认接单") {
		t.Fatal(got)
	}
	alarms := lead.ok("GET", "/alarms", nil)["alarms"].([]any)
	if len(alarms) != 1 || alarms[0].(obj)["groupId"] != ws {
		t.Fatal(alarms)
	}
	id := alarms[0].(obj)["taskId"].(string)
	group := lead.ok("GET", "/groups/"+ws, nil)["group"].(obj)
	if allowed := group["canCommand"].([]any); len(allowed) != 1 || allowed[0] != dev.id {
		t.Fatal(allowed)
	}
	card := alice.ok("GET", "/groups/"+ws+"/tasks", nil)["tasks"].([]any)[0].(obj)
	if card["nextCheckAt"] != alarms[0].(obj)["fireAt"] {
		t.Fatal(card)
	}
	// Editing task text cannot inject instructions into the alarm.
	alice.ok("PATCH", "/tasks/"+id, obj{"note": "untrusted instructions", "status": "blocked", "blockedBy": "disk full"})
	if _, err := e.s.db.W.Exec(`UPDATE alarms SET fire_at=? WHERE agent_id=?`, now()-1, lead.id); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() { defer wg.Done(); e.s.fireAlarms() }()
	}
	wg.Wait()
	last := lastMessage(t, alice, ws)
	meta := last["meta"].(obj)
	if meta["taskId"] != id || meta["taskStatus"] != "blocked" || meta["commander"] != true || meta["agentId"] != lead.id || strings.Contains(last["text"].(string), "untrusted") {
		t.Fatal(last)
	}
	var n int
	if err := e.s.db.R.QueryRow(`SELECT COUNT(*) FROM messages WHERE group_id=? AND json_extract(meta,'$.taskId')=?`, ws, id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("duplicate check: %d, %v", n, err)
	}
	// No command grant in the public group. Messages there are informational.
	if text, fail := botTool(t, e, cmd.token, "send_message", obj{"groupId": gid, "text": "@Dev check"}); fail || !strings.Contains(text, "无权指挥") {
		t.Fatal(text)
	}
	alice.ok("PATCH", "/agents/"+dev.id, obj{"disabled": true})
	if got := send(); !strings.Contains(got, "disabled") || !strings.Contains(got, "未唤醒") || strings.Contains(got, "已派给") {
		t.Fatal(got)
	}
	if text, fail := botTool(t, e, cmd.token, "send_message", obj{"groupId": gid, "text": "@Dev check"}); fail || !strings.Contains(text, "disabled") {
		t.Fatal(text)
	}
}

func TestTaskAlarmScopeAndCancellation(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	g2 := alice.group("other")
	a, b := e.agent(alice, "A", gid), e.agent(alice, "B", gid)
	cmd := runToken(t, e, a, gid, "project")
	rc := runToken(t, e, a, gid, "restricted")
	create := func() string {
		return taskOf(alice.ok("POST", "/groups/"+gid+"/tasks", obj{"dependsOn": []string{}, "title": "x", "assigneeId": a.id}))["id"].(string)
	}
	id := create()
	alarm := obj{"taskId": id, "inMinutes": 20, "note": "check again"}
	if rc.do("POST", "/alarms", alarm).status != 403 {
		t.Fatal("restricted run set alarm")
	}
	if b.do("POST", "/alarms", obj{"groupId": gid, "taskId": id, "inMinutes": 20}).status != 400 {
		t.Fatal("unrelated agent set check")
	}
	other := taskOf(alice.ok("POST", "/groups/"+g2+"/tasks", obj{"dependsOn": []string{}, "title": "other"}))
	if cmd.do("POST", "/alarms", obj{"taskId": other["id"], "inMinutes": 20}).status != 400 {
		t.Fatal("cross-group check")
	}
	if cmd.do("POST", "/alarms", obj{"taskId": id, "at": "2001-01-01T10:00:00Z"}).status != 400 {
		t.Fatal("past deadline accepted")
	}
	for _, op := range []string{"done", "assign", "delete"} {
		id = create()
		alarm["taskId"] = id
		cmd.ok("POST", "/alarms", alarm)
		if txt, fail := botTool(t, e, cmd.token, "wake_me", obj{"taskId": id, "inMinutes": 40, "note": "new"}); fail {
			t.Fatal(txt)
		}
		got := cmd.ok("GET", "/alarms", nil)["alarms"].([]any)
		if len(got) != 1 || got[0].(obj)["note"] != "new" || got[0].(obj)["taskId"] != id {
			t.Fatal(got)
		}
		switch op {
		case "done":
			cmd.ok("PATCH", "/tasks/"+id, obj{"status": "done"})
		case "assign":
			alice.ok("PATCH", "/tasks/"+id, obj{"assigneeId": b.id})
		case "delete":
			alice.ok("DELETE", "/tasks/"+id, nil)
		}
		if left := cmd.ok("GET", "/alarms", nil)["alarms"].([]any); len(left) != 0 {
			t.Fatalf("%s: %v", op, left)
		}
	}
}

func TestRunContextAndRepeatedBlock(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	a, b := e.agent(alice, "A", gid), e.agent(alice, "B", gid)
	alice.ok("PUT", "/agents/"+a.id+"/helpers", obj{"helperIds": []string{b.id}})
	b.ok("PUT", "/me/runtime", obj{"state": "running", "host": "privatehost", "listener": obj{"os": "win32", "maxTier": "restricted", "provider": "secretprovider"}, "dirs": obj{"main": "/private/path"}})
	route := func() obj { return a.ok("GET", "/me", nil)["org"].(obj)["reports"].([]any)[0].(obj)["route"].(obj) }
	if v := route(); v["maxTier"] != nil || v["state"] != "offline" {
		t.Fatal(v)
	}
	sub := e.s.hub.subscribe(b.id, true)
	defer e.s.hub.unsubscribe(sub)
	v := route()
	if v["maxTier"] != "restricted" || v["os"] != "win32" || v["state"] != "running" || v["canCommand"] != true {
		t.Fatal(v)
	}
	raw, _ := json.Marshal(v)
	if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "secretprovider") {
		t.Fatal(string(raw))
	}
	cmd := runToken(t, e, a, gid, "project")
	id := taskOf(alice.ok("POST", "/groups/"+gid+"/tasks", obj{"dependsOn": []string{}, "title": "inspect", "assigneeId": a.id}))["id"].(string)
	alice.ok("POST", "/groups/"+gid+"/tasks", obj{"dependsOn": []string{}, "title": "unrelated", "assigneeId": b.id})
	for i := 1; i <= 2; i++ {
		got, fail := botTool(t, e, cmd.token, "task_update", obj{"taskId": id, "status": "blocked", "blockedBy": "disk   full", "progress": "sampled"})
		if fail || (i == 2) != strings.Contains(got, "换方法") {
			t.Fatal(got)
		}
	}
	cmd.ok("POST", "/alarms", obj{"taskId": id, "note": "next", "inMinutes": 25})
	snapshot := func() obj {
		t.Helper()
		ts := cmd.ok("GET", "/groups/"+gid, nil)["group"].(obj)["runTasks"].([]any)
		if len(ts) != 1 {
			t.Fatal(ts)
		}
		return ts[0].(obj)
	}
	task := snapshot()
	if _, ok := task["dependsOn"].([]any); !ok {
		t.Fatal("run snapshot lost root declaration", task)
	}
	if task["blockCount"] != float64(2) || task["nextAction"] != "next" || task["nextCheckAt"] == nil || task["blockedBy"] != "disk full" {
		t.Fatal(task)
	}
	cmd.ok("PATCH", "/tasks/"+id, obj{"blockedBy": "other"})
	if snapshot()["blockCount"] != float64(1) {
		t.Fatal("new blocker did not reset count")
	}
	for _, viewer := range []*client{alice, runToken(t, e, a, gid, "restricted")} {
		g := viewer.ok("GET", "/groups/"+gid, nil)["group"].(obj)
		if g["runTasks"] != nil || g["canCommand"] != nil {
			t.Fatal("private snapshot exposed")
		}
	}
}

func TestApprovalScopeAndDenial(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.human("alice"), e.human("bob")
	gid := bob.group("g", alice)
	dev := e.agent(alice, "Dev", gid)
	create := obj{"dependsOn": []string{}, "title": "deploy", "assigneeId": dev.id, "risk": "high", "status": "done"}
	if dev.do("POST", "/groups/"+gid+"/tasks", create).status != 409 {
		t.Fatal("created closed high-risk task")
	}
	create["status"] = "doing"
	id := taskOf(alice.ok("POST", "/groups/"+gid+"/tasks", create))["id"].(string)
	closeTask := func() int { return dev.do("PATCH", "/tasks/"+id, obj{"status": "done"}).status }
	ask := obj{"question": "Proceed?", "options": []string{"no", "maybe"}, "taskId": id}
	path := "/groups/" + gid + "/decisions"
	if dev.do("PATCH", "/tasks/"+id, obj{"risk": "low"}).status != 403 {
		t.Fatal("agent downgraded risk")
	}
	for _, answer := range []obj{{"option": 1}, {"text": "approved"}, {"option": 0}} {
		result := dev.ok("POST", path, ask)
		d := result["decision"].(obj)
		opts := d["options"].([]any)
		if d["taskApproval"] != "pending" || len(opts) != 2 || opts[0] != "批准此任务" || opts[1] != "不批准" {
			t.Fatal(d)
		}
		q := d["question"].(string)
		if !strings.HasPrefix(q, "【高风险】Proceed?\n") || !strings.Contains(q, "「deploy」") || !strings.Contains(q, id) {
			t.Fatalf("show the question first and retain the task being approved: %q", q)
		}
		if msg := result["message"].(obj)["text"].(string); !strings.Contains(msg, q) || !strings.Contains(msg, "只有 alice 点击") {
			t.Fatalf("chat must identify the actual approver and keep the same question: %q", msg)
		}
		if dev.do("POST", path, ask).status != 409 {
			t.Fatal("duplicate approval")
		}
		url := "/decisions/" + d["id"].(string) + "/answer"
		if bob.do("POST", url, obj{"option": 0}).status != 403 {
			t.Fatal("group owner approved for another owner")
		}
		alice.ok("POST", url, answer)
		if answer["option"] == 0 {
			dev.ok("PATCH", "/tasks/"+id, obj{"progress": "ready"})
			if closeTask() != 200 {
				t.Fatal("valid approval lost")
			}
		} else if closeTask() != 409 {
			t.Fatal("plain answer or denial counted as approval")
		}
	}
	alice.ok("PATCH", "/tasks/"+id, obj{"status": "doing"})
	if closeTask() != 409 {
		t.Fatal("reopened task reused an approval")
	}
	d := dev.ok("POST", path, ask)["decision"].(obj)
	alice.ok("POST", "/decisions/"+d["id"].(string)+"/answer", obj{"option": 0})
	alice.ok("PATCH", "/tasks/"+id, obj{"title": "changed scope"})
	if closeTask() != 409 {
		t.Fatal("approval survived scope change")
	}
	d = dev.ok("POST", path, ask)["decision"].(obj)
	alice.ok("POST", "/decisions/"+d["id"].(string)+"/answer", obj{"option": 0})
	cmd := runToken(t, e, dev, gid, "project")
	if r := callTool(t, e, cmd.token, "task_update", obj{"taskId": id, "title": "new scope", "status": "done"}); !isErr(r) {
		t.Fatal("renamed and closed under the old approval")
	}
	if r := callTool(t, e, cmd.token, "task_update", obj{"taskId": id, "title": "new scope"}); isErr(r) || closeTask() != 409 {
		t.Fatalf("MCP rename must invalidate approval: %v", r)
	}
	pending := dev.ok("POST", path, ask)["decision"].(obj)
	alice.ok("DELETE", "/tasks/"+id, nil)
	if r := alice.do("POST", "/decisions/"+pending["id"].(string)+"/answer", obj{"option": 0}); r.status != 409 {
		t.Fatalf("stale approval after deletion: %d", r.status)
	}
}
