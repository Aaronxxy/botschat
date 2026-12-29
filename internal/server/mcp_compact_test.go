package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func compactRPC(t *testing.T, e *env, tok, method string, params obj) obj {
	t.Helper()
	b, _ := json.Marshal(obj{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, _ := http.NewRequest("POST", e.ts.URL+"/mcp?profile=compact", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var out obj
	if err = json.NewDecoder(r.Body).Decode(&out); err != nil || r.StatusCode != 200 {
		t.Fatal(err, r.StatusCode)
	}
	return out
}

func compactCall(t *testing.T, e *env, tok, name string, args obj, bad bool) obj {
	t.Helper()
	rpc := compactRPC(t, e, tok, "tools/call", obj{"name": name, "arguments": args})
	result, ok := rpc["result"].(obj)
	if !ok || result["isError"] != bad {
		t.Fatalf("%s(%v) expected error=%v, got %v", name, args, bad, rpc)
	}
	return result
}

func compactLab(t *testing.T) (*swarmLab, *client) {
	l := newSwarmLab(t, "A")
	allowRepairForLab(t, l)
	seq := l.u.send(l.src, obj{"text": "@Coordinator verify this plan", "ignoreNew": true})["message"].(obj)["seq"]
	return l, planningRun(t, l.lead, l.src, seq, "compact-flow-execution-01")
}

func TestCompactDiscovery(t *testing.T) {
	l, c := compactLab(t)
	list := func(tok string) []any {
		return compactRPC(t, l.env, tok, "tools/list", nil)["result"].(obj)["tools"].([]any)
	}
	tools := list(c.token)
	if len(tools) != 12 {
		t.Fatalf("compact tool count %d", len(tools))
	}
	for _, tool := range tools {
		name := tool.(obj)["name"]
		if name == "task_update" || name == "memory_write" {
			t.Fatal("unmerged tool", name)
		}
	}
	_, legacy := mcpPost(t, l.env, c.token, obj{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	original := legacy["result"].(obj)["tools"].([]any)
	_, direct := mcpPost(t, l.env, l.lead.token, obj{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	if len(original) != 20 || mustJSON(list(l.lead.token)) != mustJSON(direct["result"].(obj)["tools"]) {
		t.Fatal("legacy changed")
	}
	t.Logf("discovery count %d -> %d, serialized bytes %d -> %d", len(original), len(tools), len(mustJSON(original)), len(mustJSON(tools)))
	if len(mustJSON(tools)) >= len(mustJSON(original)) {
		t.Error("schema grew")
	}
}

func TestCompactSnapshot(t *testing.T) {
	l, c := compactLab(t)
	id := goalTask(c, l.src, obj{"title": "current room only", "assigneeId": l.lead.id, "status": "doing"})
	goalTask(l.u, l.ws, obj{"title": "private-workspace-title", "assigneeId": l.lead.id})
	c.ok("POST", "/alarms", obj{"groupId": l.src, "taskId": id, "inMinutes": 30, "note": "follow up here"})
	result := compactCall(t, l.env, c.token, "work_status", obj{}, false)
	if !strings.Contains(mustJSON(result), "current room only") || !strings.Contains(mustJSON(result), "follow up here") || strings.Contains(mustJSON(result), "private-workspace-title") {
		t.Fatal(result)
	}
	compactCall(t, l.env, c.token, "work_status", obj{"action": "snapshot", "cancel": "al_missing"}, true)
	compactCall(t, l.env, c.token, "work_status", obj{"action": "tasks", "groupId": l.ws}, true)
	var n int
	if err := l.s.db.R.QueryRow("select count(*) from alarms where agent_id=?", l.lead.id).Scan(&n); err != nil || n != 1 {
		t.Fatal(err, n)
	}
}

func TestCompactDelivery(t *testing.T) {
	l, c := compactLab(t)
	id := goalTask(c, l.src, obj{"title": "owned card", "assigneeId": l.lead.id, "status": "doing", "independentReview": true})
	args := obj{"action": "deliver", "taskId": id, "scopeVersion": 1, "text": "Completed tests with reproducible evidence"}
	for _, invalid := range []obj{{"scopeVersion": 99}, {"status": "done"}, {"response": "progress"}, {"review": "pass"}, {"taskId": "t_other"}, {"scopeVersion": nil}} {
		bad := obj{}
		for k, v := range args {
			bad[k] = v
		}
		for k, v := range invalid {
			bad[k] = v
		}
		compactCall(t, l.env, c.token, "task", bad, true)
	}
	var n int
	if err := l.s.db.R.QueryRow("select count(*) from messages where author_id=? and group_id=?", l.lead.id, l.src).Scan(&n); err != nil || n != 0 {
		t.Fatal("rolled back?", err, n)
	}
	for i := 0; i < 2; i++ {
		r := compactCall(t, l.env, c.token, "task", args, false)
		receipt := r["structuredContent"].(obj)
		if receipt["status"] != "doing" || receipt["reviewRequired"] != true || receipt["duplicate"] != (i == 1) || receipt["deliverySeq"] != receipt["seq"] {
			t.Fatal(receipt)
		}
	}
	if err := l.s.db.R.QueryRow("select count(*) from messages where author_id=? and group_id=?", l.lead.id, l.src).Scan(&n); err != nil || n != 1 {
		t.Fatal("count", err, n)
	}
	compactCall(t, l.env, c.token, "task", obj{"action": "update", "taskId": id, "review": "pass"}, true)
	compactCall(t, l.env, c.token, "task", obj{"action": "update", "taskId": id, "status": "done"}, true)
}

func TestCompactMessageAndDelegate(t *testing.T) {
	l, c := compactLab(t)
	for _, tc := range []struct {
		name string
		args obj
	}{
		{"message", obj{"action": "send", "text": "one announcement"}},
		{"delegate", obj{"helper": "GroupA", "task": "single read-only verification", "dependsOn": []string{}}},
	} {
		for i := 0; i < 2; i++ {
			result := compactCall(t, l.env, c.token, tc.name, tc.args, false)
			if result["structuredContent"].(obj)["duplicate"] != (i == 1) {
				t.Fatal(result)
			}
		}
	}
	var n int
	if err := l.s.db.R.QueryRow("select count(*) from tasks where assignee_id=?", l.agents["A"].id).Scan(&n); err != nil || n != 1 {
		t.Fatal(err, n)
	}
	if err := l.s.db.R.QueryRow("select count(*) from alarms where agent_id=?", l.lead.id).Scan(&n); err != nil || n != 1 {
		t.Fatal(err, n)
	}
}

// The target room can create one explicit return path. The other direction
// (writing a foreign card through an ordinary token) must remain unavailable.
func TestCompactReturn(t *testing.T) {
	for _, mode := range []string{"review", "blocked", "done", "reject", "stale", "revoked", "paused", "frozen", "unlinked", "superseded"} {
		t.Run(mode, func(t *testing.T) {
			l, c := compactLab(t)
			root := goalTask(l.u, l.ws, obj{"title": "private original goal", "goal": "coordinate existing scope", "status": "doing", "checkpoint": "wait for receipt", "assigneeId": l.lead.id,
				"sourceSeq": l.u.send(l.ws, obj{"text": "@Coordinator verify only the authorised work", "ignoreNew": true})["message"].(obj)["seq"]})
			l.u.ok("PATCH", "/tasks/"+root, obj{"status": "blocked", "blockedBy": "unverified input"})
			reviewer := l.agent(l.u, "Approver", l.src)
			args := obj{"action": "create", "title": "secret local check", "sourceSeq": l.sourceSeqForTest(t), "dependsOn": []string{}, "returnTaskId": root}
			if mode == "review" || mode == "reject" {
				args["reviewerId"] = reviewer.id
			}
			if mode == "unlinked" {
				delete(args, "returnTaskId")
			}
			if mode == "stale" {
				l.u.ok("PATCH", "/tasks/"+root, obj{"tracking": "paused"})
				compactCall(t, l.env, c.token, "task", args, true)
				return
			}
			result := compactCall(t, l.env, c.token, "task", args, false)
			if strings.Contains(mustJSON(result), root) {
				t.Fatal("foreign id disclosed")
			}
			var id string
			if err := l.s.db.R.QueryRow("select id from tasks where group_id=? and title='secret local check'", l.src).Scan(&id); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "revoked":
				l.u.ok("PATCH", "/tasks/"+root, obj{"assigneeId": nil})
			case "paused":
				l.u.ok("PATCH", "/tasks/"+root, obj{"tracking": "paused"})
			case "frozen":
				l.u.ok("PATCH", "/tasks/"+root, obj{"freezeReason": "pause"})
			case "superseded":
				l.u.send(l.ws, obj{"text": "@Coordinator stop now", "ignoreNew": true})
			}
			if mode == "review" || mode == "reject" {
				compactCall(t, l.env, c.token, "task", obj{"action": "deliver", "taskId": id, "scopeVersion": 1, "text": "local evidence, do not copy"}, false)
				seq := l.u.send(l.src, obj{"text": "@Approver review independently", "ignoreNew": true})["message"].(obj)["seq"]
				r := planningRun(t, reviewer, l.src, seq, "expert-review-0001")
				act := "pass"
				if mode == "reject" {
					act = "reject"
				}
				r.ok("PATCH", "/tasks/"+id, obj{"review": act})
			} else if mode == "blocked" {
				c.ok("PATCH", "/tasks/"+id, obj{"status": "blocked", "blockedBy": "need new inputs"})
			} else {
				c.ok("PATCH", "/tasks/"+id, obj{"status": "done"})
			}
			var count, seq int64
			var data string
			if err := l.s.db.R.QueryRow("select count(*),coalesce(max(seq),0),coalesce(max(body||meta),'') from messages where group_id=? and json_extract(meta,'$.type')='task_return'", l.ws).Scan(&count, &seq, &data); err != nil {
				t.Fatal(err)
			}
			// A new direction prevents further execution. A committed
			// result still reaches the same owner as a restricted notice.
			want := mode == "review" || mode == "reject" || mode == "done" || mode == "blocked" || mode == "superseded"
			if (count == 1) != want || count > 1 {
				t.Fatal(mode, count)
			}
			if !want {
				return
			}
			if strings.Contains(data, id) || strings.Contains(data, l.src) || strings.Contains(data, "secret") || strings.Contains(data, "local evidence") || !strings.Contains(data, root) {
				t.Fatal("disclosed private content", data)
			}
			rt := l.lead.ok("POST", "/run-tokens", obj{"groupId": l.ws, "fromSeq": seq, "untilSeq": seq})
			if rt["commander"] == true || rt["tier"] != "restricted" {
				t.Fatal("return elevated execution")
			}
			task, err := l.s.loadTask(l.s.db.R, root)
			if err != nil || task.Status != "blocked" || task.BlockedBy != "unverified input" {
				t.Fatal("parent was released")
			}
			compactCall(t, l.env, c.token, "task", obj{"action": "update", "taskId": root, "progress": "cross-room edit"}, true)
		})
	}
}

func (l *swarmLab) sourceSeqForTest(t *testing.T) int64 {
	t.Helper()
	var seq int64
	if err := l.s.db.R.QueryRow("select through_seq from run_directions where group_id=? and agent_id=?", l.src, l.lead.id).Scan(&seq); err != nil {
		t.Fatal(err)
	}
	return seq
}

func TestCompactHopAndDispatch(t *testing.T) {
	l, c := compactLab(t)
	l.u.ok("PATCH", "/groups/"+l.src, obj{"hopLimit": 2})
	peer := l.agent(l.u, "Peer", l.src)
	l.u.ok("PUT", "/agents/"+peer.id+"/grants", obj{"userId": l.lead.id, "groupId": l.src})
	if _, err := l.s.db.W.Exec("insert into wakes(id,agent_id,group_id,cause_hop,commander,created_at,command_seq) values('w_test',?,?,19,1,?,1)", l.lead.id, l.src, now()); err != nil {
		t.Fatal(err)
	}
	res := compactCall(t, l.env, c.token, "message", obj{"action": "send", "text": "@Peer this exceeds the cap"}, false)
	receipt := res["structuredContent"].(obj)
	if receipt["state"] != "not_woken" || !strings.Contains(mustJSON(receipt), "hop_limit") {
		t.Fatal(receipt)
	}
	check := func() {
		t.Helper()
		seq := receipt["seq"]
		if inboxMentions(peer, l.src) != 0 || peer.ok("POST", "/run-tokens", obj{"groupId": l.src, "fromSeq": seq, "untilSeq": seq})["commander"] == true {
			t.Error("hop limit lost on reconnect")
		}
		for _, item := range peer.ok("GET", "/groups/"+l.src+"/messages?after=0", nil)["messages"].([]any) {
			row := item.(obj)
			if row["seq"] == seq && (row["author"].(obj)["canCommandYou"] != false || row["wakeHeld"] != true || len(row["mentions"].([]any)) != 0) {
				t.Error("revived in mixed history")
			}
		}
	}
	check()
	l.u.ok("PATCH", "/groups/"+l.src, obj{"hopLimit": -1})
	check()
	res = compactCall(t, l.env, c.token, "delegate", obj{"helper": "GroupA", "task": "fresh workspace assignment", "dependsOn": []string{}, "sourceSeq": l.sourceSeqForTest(t)}, false)
	var hop int64
	if err := l.s.db.R.QueryRow("SELECT hop FROM messages WHERE group_id=? AND seq=?", l.ws, res["structuredContent"].(obj)["seq"]).Scan(&hop); err != nil || hop != 1 {
		t.Fatal(hop, err)
	}
	if res["structuredContent"].(obj)["state"] != "queued" {
		t.Fatal("new assignment inherited another room's chat", res)
	}
}

func TestCompactPermissions(t *testing.T) {
	l, c := compactLab(t)
	l.s.toolMu.Lock()
	l.s.disabled = map[string]bool{"task_update": true, "project_memory_write": true, "wake_me": true}
	l.s.toolMu.Unlock()
	tools := compactRPC(t, l.env, c.token, "tools/list", nil)["result"].(obj)["tools"]
	if strings.Contains(mustJSON(tools), `"deliver"`) || strings.Contains(mustJSON(tools), `"snapshot"`) {
		t.Fatal("disabled composite advertised")
	}
	compactCall(t, l.env, c.token, "task", obj{"action": "deliver", "taskId": "t_x", "scopeVersion": 1, "text": "must not send"}, true)
	compactCall(t, l.env, c.token, "work_status", obj{}, true)
	compactCall(t, l.env, c.token, "remember", obj{"action": "project", "content": "private"}, true)
	compactCall(t, l.env, c.token, "remember", obj{"action": "personal", "content": "remember me"}, false)
	compactCall(t, l.env, c.token, "recall", obj{"action": "personal", "groupId": l.ws}, true)
	if got := compactCall(t, l.env, c.token, "recall", obj{"action": "personal"}, false); !strings.Contains(mustJSON(got), "remember me") {
		t.Fatal(got)
	}
}

func TestCompactReturnAck(t *testing.T) {
	l, c := compactLab(t)
	ownerSeq := l.u.send(l.ws, obj{"text": "@Coordinator verify the existing input", "ignoreNew": true})["message"].(obj)["seq"]
	lead := planningRun(t, l.lead, l.ws, ownerSeq, "origin-turn-000123")
	root := goalTask(lead, l.ws, obj{"title": "goal", "sourceSeq": ownerSeq, "goal": "independent", "status": "doing", "checkpoint": "check here", "assigneeId": l.lead.id})
	lead.ok("PATCH", "/tasks/"+root, obj{"status": "blocked", "blockedBy": "hold"})
	input := obj{"action": "create", "title": "isolated review", "dependsOn": []string{}, "sourceSeq": l.sourceSeqForTest(t), "returnTaskId": root}
	result := compactCall(t, l.env, c.token, "task", input, false)["structuredContent"].(obj)
	local := result["taskId"].(string)
	duplicate := compactCall(t, l.env, c.token, "task", input, false)["structuredContent"].(obj)
	if duplicate["duplicate"] != true || duplicate["taskId"] != local {
		t.Fatal(duplicate)
	}
	c.ok("PATCH", "/tasks/"+local, obj{"status": "done"})
	var seq int64
	if err := l.s.db.R.QueryRow("select notice_seq from task_returns where task_id=?", local).Scan(&seq); err != nil || seq < 1 {
		t.Fatal(seq, err)
	}
	l.s.retryTaskReturns()
	token := l.lead.ok("POST", "/run-tokens", obj{"groupId": l.ws, "fromSeq": seq, "untilSeq": seq, "throughSeq": seq, "executionId": "local-readonly-001"})
	if token["commander"] == true {
		t.Fatal("return is a command")
	}
	snapshot := func(want int) {
		r := compactCall(t, l.env, lead.token, "work_status", obj{}, false)
		sc, _ := r["structuredContent"].(obj)
		rec, ok := sc["pendingReturns"].([]any)
		if !ok || len(rec) != want || strings.Contains(mustJSON(rec), local) {
			t.Fatalf("pending=%d want=%d (structured=%t)", len(rec), want, ok)
		}
	}
	snapshot(1)
	args := obj{"returnSeq": seq, "taskId": root, "progress": "blocked pending verification", "status": "done"}
	if _, bad := botTool(t, l.env, token["token"].(string), "task_update", args); !bad {
		t.Fatal("ack must not close a task")
	}
	delete(args, "status")
	args["returnSeq"] = seq + 1
	if _, bad := botTool(t, l.env, token["token"].(string), "task_update", args); !bad {
		t.Fatal("unrelated acknowledgement")
	}
	snapshot(1)
	args["returnSeq"] = seq
	if msg, bad := botTool(t, l.env, token["token"].(string), "task_update", args); bad {
		t.Fatal(msg)
	}
	snapshot(0)
	if l.s.liveTaskReturn(l.s.db.R, l.ws, seq, l.lead.id) {
		t.Fatal("acknowledged receipt active")
	}
	card, err := l.s.loadTask(l.s.db.R, root)
	if err != nil || card.Status != "blocked" || card.BlockedBy != "hold" || card.Progress != args["progress"] {
		t.Fatal(err, card)
	}
}

func TestCompactSnapshotPrivateRoom(t *testing.T) {
	l, _ := compactLab(t)
	foreign := goalTask(l.u, l.src, obj{"title": "hidden investigation elsewhere", "assigneeId": l.lead.id, "status": "doing"})
	l.u.ok("PATCH", "/tasks/"+foreign, obj{"status": "blocked", "blockedBy": "unrelated"})
	dm := l.u.ok("POST", "/chats", obj{"with": l.lead.id})["group"].(obj)["id"].(string)
	seq := l.u.send(dm, obj{"text": "check this room", "ignoreNew": true})["message"].(obj)["seq"]
	c := planningRun(t, l.lead, dm, seq, "private-snapshot-001")
	result := compactCall(t, l.env, c.token, "work_status", obj{}, false)
	if strings.Contains(mustJSON(result), foreign) || strings.Contains(mustJSON(result), "hidden investigation") {
		t.Fatal("default snapshot spilled a different group")
	}
}

func TestCompactRestrictedNotOptedIn(t *testing.T) {
	l, _ := compactLab(t)
	peer := l.agent(l.u, "Outside", l.src)
	n := peer.send(l.src, obj{"text": "@Coordinator update", "ignoreNew": true})["message"].(obj)["seq"]
	rt := l.lead.ok("POST", "/run-tokens", obj{"groupId": l.src, "fromSeq": n, "untilSeq": n, "throughSeq": n, "executionId": "restricted-view-01"})
	if rt["commander"] == true {
		t.Fatal("fixture not restricted")
	}
	token := rt["token"].(string)
	for _, tool := range compactRPC(t, l.env, token, "tools/list", nil)["result"].(obj)["tools"].([]any) {
		if _, exists := compactHelp[tool.(obj)["name"].(string)]; exists {
			t.Fatal("compact tool visible to restricted caller")
		}
	}
	if res := compactRPC(t, l.env, token, "tools/call", obj{"name": "message", "arguments": obj{"action": "send", "text": "denied"}}); res["error"] == nil {
		t.Fatal("restricted send accepted")
	}
}

func TestCompactJointReturn(t *testing.T) {
	l, _ := compactLab(t)
	second := l.agent(l.u, "Other", l.src)
	repairPairs += "," + second.id + "=" + l.agents["A"].id
	otherRoom := l.u.group("independent")
	l.u.ok("POST", "/groups/"+otherRoom+"/members", obj{"agentId": second.id})
	source := l.u.send(l.src, obj{"text": "@Coordinator @Other confirm both checks", "ignoreNew": true})["message"].(obj)["seq"]
	first := planningRun(t, l.lead, l.src, source, "dual-flow-first-000")
	other := planningRun(t, second, l.src, source, "dual-flow-other-000")
	bind := func(gid string, ag, runner *client, nick string) (string, string) {
		seq := l.u.send(gid, obj{"text": "@" + nick + " check original", "ignoreNew": true})["message"].(obj)["seq"]
		root := goalTask(l.u, gid, obj{"title": "root", "goal": "coordinate", "status": "doing", "checkpoint": "wait for results", "assigneeId": ag.id, "sourceSeq": seq})
		r := compactCall(t, l.env, runner.token, "task", obj{"action": "create", "title": "check", "sourceSeq": source, "dependsOn": []string{}, "returnTaskId": root}, false)
		return root, r["structuredContent"].(obj)["taskId"].(string)
	}
	g1, c1 := bind(l.ws, l.lead, first, "Coordinator")
	g2, c2 := bind(otherRoom, second, other, "Other")
	if _, err := l.s.db.W.Exec("UPDATE groups SET agent_wakes_per_agent_hour=1 WHERE id=?", otherRoom); err != nil {
		t.Fatal(err)
	}
	key := agentBudgetKey(second.id, otherRoom)
	l.s.rl.allow(key, 1, time.Hour)
	for _, id := range []string{c1, c2} {
		l.u.ok("PATCH", "/tasks/"+id, obj{"status": "done"})
	}
	count := func(room string) int {
		var n int
		if err := l.s.db.R.QueryRow("SELECT count(*) FROM messages WHERE group_id=? AND json_extract(meta,'$.type')='task_return'", room).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count(l.ws) != 1 || count(otherRoom) != 0 {
		t.Fatal("budget not respected")
	}
	l.s.rl.reset(key)
	if _, err := l.s.db.W.Exec("UPDATE task_returns SET due=1 WHERE due>0"); err != nil {
		t.Fatal(err)
	}
	l.s.retryTaskReturns()
	l.s.retryTaskReturns()
	if count(l.ws) != 1 || count(otherRoom) != 1 {
		t.Fatal("lost or repeated return")
	}
	for _, tc := range []struct{ gid, agent, own, foreign string }{{l.ws, l.lead.id, g1, g2}, {otherRoom, second.id, g2, g1}} {
		var meta string
		if err := l.s.db.R.QueryRow("SELECT meta FROM messages WHERE group_id=? AND json_extract(meta,'$.type')='task_return'", tc.gid).Scan(&meta); err != nil || !strings.Contains(meta, tc.agent) || !strings.Contains(meta, tc.own) || strings.Contains(meta, tc.foreign) {
			t.Fatal("invalid return", err, meta)
		}
	}
}
