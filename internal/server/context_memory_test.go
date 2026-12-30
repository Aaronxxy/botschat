package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestTidyHandoffBelongsToOneScheduledExecution(t *testing.T) {
	e := newEnv(t)
	h := e.human("owner")
	g := h.group("work")
	a := e.agent(h, "Agent", g)
	sc := h.ok("GET", "/agents/"+a.id+"/schedules", nil)["schedules"].([]any)[0].(obj)
	dm := sc["groupId"].(string)
	fire := func() any {
		_, err := e.s.db.W.Exec("UPDATE agent_schedules SET skip_idle=0,next_at=? WHERE id=?", now()-1000, sc["id"])
		if err != nil {
			t.Fatal(err)
		}
		e.s.fireSchedules()
		return lastMessage(t, h, dm)["seq"]
	}
	write := func(c *client, content string) {
		t.Helper()
		if msg, fail := botTool(t, e, c.token, "memory_write", obj{"content": content}); fail {
			t.Fatal(msg)
		}
	}
	seq := fire()
	one := planningRun(t, a, dm, seq, "tidy-attempt-001")
	write(one, "交接：check original task")
	first, ok := one.ok("GET", "/me", nil)["tidyReceipt"].(obj)
	if !ok || first["seq"] != seq || first["scheduleId"] != sc["id"] || first["groupId"] != dm || first["executionId"] != "tidy-attempt-001" {
		t.Fatal(first)
	}
	retry := planningRun(t, a, dm, seq, "tidy-attempt-001")
	write(retry, "交接：check original task")
	if got := retry.ok("GET", "/me", nil)["tidyReceipt"].(obj); got["memoryId"] != first["memoryId"] {
		t.Fatal(got)
	}
	other := planningRun(t, a, dm, seq, "tidy-attempt-002")
	write(other, "交接：unrelated")
	if got := other.ok("GET", "/me", nil)["tidyReceipt"]; got != nil {
		t.Fatal(got)
	}
	regular := runToken(t, e, a, g, "project")
	write(regular, "交接：ordinary note")
	write(regular, "偏好：see task t_test")
	if got := mustJSON(regular.ok("GET", "/me", nil)["memories"]); strings.Contains(got, "original task") || strings.Contains(got, "t_test") {
		t.Fatal(got)
	}
	if got := one.ok("GET", "/me", nil)["tidyReceipt"].(obj); got["memoryId"] != first["memoryId"] {
		t.Fatal(got)
	}
	next := planningRun(t, a, dm, fire(), "tidy-attempt-003")
	write(next, "交接：second day")
	write(one, "交接：late")
	if got := one.ok("GET", "/me", nil)["tidyReceipt"]; got != nil {
		t.Fatal(got)
	}
	if got := mustJSON(next.ok("GET", "/me", nil)["memories"]); !strings.Contains(got, "second day") || strings.Contains(got, "original task") {
		t.Fatal(got)
	}
}

func TestMemoryContextKeepsOwnerAndIsolatesHistory(t *testing.T) {
	e := newEnv(t)
	owner := e.human("owner")
	gid := owner.group("project")
	bot := e.agent(owner, "Researcher", gid)
	cmd := runToken(t, e, bot, gid, "project")
	insert := func(s, source string) memory {
		m, err := e.s.addMemory(bot.id, s, source)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	pinned := insert("keep this even if old", "owner")
	if _, err := e.s.db.W.Exec("UPDATE bot_memories SET updated_at=1 WHERE id=?", pinned.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 60; i++ {
		insert(fmt.Sprintf("legacy note %d", i), "agent")
	}
	for i := 0; i < 12; i++ {
		insert(fmt.Sprintf("偏好：summary %d", i), "agent")
	}
	first := insert("交接：only the old task", "agent")
	second := insert("Hand-off: fresh task", "agent")
	if duplicate := insert("偏好：summary 10", "agent"); duplicate.Purpose != "preference" {
		t.Fatal(duplicate)
	}
	for i := 0; i < promptPreferences; i++ {
		if insert(fmt.Sprintf("偏好：%s%d", strings.Repeat("x", promptPreferenceChars), i), "agent").Purpose != "archive" {
			t.Fatal("oversized preference should not displace a usable one")
		}
	}
	current := bot.ok("GET", "/me", nil)["memories"].([]any)
	raw := mustJSON(current)
	if len(current) != promptPreferences+2 || !strings.Contains(raw, pinned.ID) || !strings.Contains(raw, second.ID) ||
		strings.Contains(raw, "legacy note") || strings.Contains(raw, first.ID) {
		t.Fatal(raw)
	}
	if _, fail := botTool(t, e, cmd.token, "memory_forget", obj{"memoryId": pinned.ID}); !fail {
		t.Fatal("owner note removed by agent")
	}
	active, fail := botTool(t, e, cmd.token, "memory_list", obj{})
	if fail || strings.Contains(active, "legacy note") || strings.Contains(active, "only the old task") || strings.Count(active, "summary 10") != 1 {
		t.Fatal(active)
	}
	hidden, fail := botTool(t, e, cmd.token, "memory_list", obj{"query": "legacy note 51"})
	if fail || !strings.Contains(hidden, "没有匹配") || strings.Contains(hidden, "mem_") {
		t.Fatal(hidden)
	}
	history, fail := botTool(t, e, bot.token, "memory_list", obj{"query": "legacy note 51"})
	if fail || !strings.Contains(history, "legacy note 51") || !strings.Contains(history, "mem_") {
		t.Fatal(history)
	}
	if _, err := e.s.db.W.Exec(`CREATE TRIGGER fail_handoff BEFORE INSERT ON bot_memories WHEN NEW.purpose='handoff' BEGIN SELECT RAISE(ABORT,'failed'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.addMemory(bot.id, "交接：failed write", "agent"); err == nil {
		t.Fatal("expected failed write")
	}
	if !strings.Contains(mustJSON(bot.ok("GET", "/me", nil)), second.ID) {
		t.Fatal("lost last valid handoff")
	}
	owner.ok("DELETE", "/memories/"+second.ID, nil)
	if strings.Contains(mustJSON(bot.ok("GET", "/me", nil)), first.ID) {
		t.Fatal("retired handoff returned")
	}
}

func TestPrivateArchiveDoesNotConsumePreferenceSlots(t *testing.T) {
	e := newEnv(t)
	h := e.human("owner")
	a := e.agent(h, "Agent", "")
	if _, err := e.s.db.W.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<?)
		INSERT INTO bot_memories(id,agent_id,content,source,created_at,updated_at,purpose)
		SELECT 'mem_'||i,?,'old'||i,'agent',i,i,'archive' FROM n`, maxMemories, a.id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.addMemory(a.id, "keep", "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.addMemory(a.id, "Preference: concise", "agent"); err != nil {
		t.Fatal(err)
	}
	path := "/memories/mem_1"
	for _, purpose := range []string{"review", "archive"} {
		h.ok("PATCH", path, obj{"purpose": purpose})
		var text, kind string
		if err := e.s.db.R.QueryRow("SELECT content,purpose FROM bot_memories WHERE id='mem_1'").Scan(&text, &kind); err != nil || text != "old1" || kind != purpose {
			t.Fatal(text, kind, err)
		}
		if a.do("PATCH", path, obj{"purpose": purpose}).status != 404 {
			t.Fatal("agent changed protected review status")
		}
	}
}

func TestPersonalNoteRecallRespectsSourceGroup(t *testing.T) {
	e := newEnv(t)
	h := e.human("owner")
	g, other := h.group("first"), h.group("second")
	a := e.agent(h, "Agent", g)
	h.ok("POST", "/groups/"+other+"/members", obj{"agentId": a.id})
	cmd, second := runToken(t, e, a, g, "project"), runToken(t, e, a, other, "project")
	if msg, fail := botTool(t, e, cmd.token, "memory_write", obj{"content": "needle local room body"}); fail {
		t.Fatal(msg)
	}
	for _, client := range []*client{cmd, second} {
		txt, fail := botTool(t, e, client.token, "memory_list", obj{"query": "needle"})
		if fail || strings.Contains(txt, "local room body") != (client == cmd) {
			t.Fatal(txt)
		}
	}
}

func TestTaskContextKeepsActiveWorkAndWake(t *testing.T) {
	e := newEnv(t)
	alice := e.human("owner")
	g := alice.group("room")
	a := e.agent(alice, "Agent", g)
	for i := 1; i <= 12; i++ {
		status := "blocked"
		if i <= 4 {
			status = "doing"
		}
		_, err := e.s.db.W.Exec(`INSERT INTO tasks(id,group_id,title,status,assignee_id,source_seq,created_by,created_at,updated_by,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, fmt.Sprintf("t_%02d", i), g, "topic", status, a.id, i, alice.id, i, alice.id, i)
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := e.s.db.W.Exec(`INSERT INTO messages(group_id,seq,kind,body,created_at) VALUES(?,400,'system','',100)`, g)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.s.db.W.Exec(`UPDATE messages SET meta='{"taskId":"t_05"}' WHERE group_id=? AND seq=400`, g)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.s.db.W.Exec(`INSERT INTO wakes(id,agent_id,group_id,cause_hop,commander,created_at,command_seq) VALUES ('w_focus',?,?,0,1,20,400)`, a.id, g)
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.s.runTasks(a.id, g, "w_focus")
	if err != nil || len(got) != 6 || got[0]["id"] != "t_05" || got[1]["id"] != "t_12" {
		t.Fatal(got, err)
	}
	for _, r := range got[2:] {
		if r["status"] != "doing" {
			t.Fatal(got)
		}
	}
	if _, err = e.s.db.W.Exec(`UPDATE messages SET meta=? WHERE group_id=? AND seq=400`, mustJSON(obj{"type": "job", "agentId": a.id, "commander": true, "workTaskId": "t_05"}), g); err != nil {
		t.Fatal(err)
	}
	if _, err = e.s.db.W.Exec(`INSERT INTO jobs(id,group_id,agent_id,label,commander,secret_hash,timeout_min,status,started_at,swarm_task)
		VALUES ('j_active',?,?,'worker',1,x'00',60,'running',10,'t_05')`, g, a.id); err != nil {
		t.Fatal(err)
	}
	got, err = e.s.runTasks(a.id, g, "w_focus")
	if err != nil || len(got) == 0 || got[0]["id"] != "t_05" || !strings.Contains(mustJSON(got[0]["runningJobs"]), "j_active") {
		t.Fatal(got, err)
	}
}

func TestProjectContextFindsOlderFactsAndDeduplicates(t *testing.T) {
	var ms []projectMemory
	for i := 0; i < 40; i++ {
		ms = append(ms, projectMemory{ID: fmt.Sprint(i), Content: "unrelated"})
	}
	ms = append(ms, projectMemory{ID: "older", Content: "回测性能分析"}, projectMemory{ID: "oldest", Content: "cache_config instructions"})
	if got := relevantProjectMemories(ms, "other topic", nil); len(got) != 0 {
		t.Fatal(got)
	}
	got := relevantProjectMemories(ms, "CACHE_CONFIG", []obj{{"title": "修复回测性能", "status": "doing"}})
	if len(got) != 2 || got[0].ID != "oldest" || got[1].ID != "older" {
		t.Fatal(got)
	}
	e := newEnv(t)
	h := e.human("owner")
	g := h.group("project")
	for i := 0; i < 2; i++ {
		h.ok("POST", "/groups/"+g+"/memories", obj{"content": "same fact"})
	}
	if got := h.ok("GET", "/groups/"+g+"/memories", nil)["memories"].([]any); len(got) != 1 {
		t.Fatal(got)
	}
}
