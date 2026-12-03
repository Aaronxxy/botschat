package server

import (
	"strings"
	"testing"
	"time"
)

func inboxMentions(c *client, gid string) float64 {
	for _, x := range c.ok("GET", "/inbox", nil)["groups"].([]any) {
		g := x.(map[string]any)
		if g["id"] == gid {
			return g["mentionsMe"].(float64)
		}
	}
	return 0
}

func TestWakeRules(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	boss := e.agent(alice, "Boss", gid)
	lead := e.agent(alice, "Lead", gid)
	peer := e.agent(alice, "Peer", gid)
	alice.ok("PUT", "/agents/"+lead.id+"/helpers", map[string]any{"helperIds": []string{}})
	alice.ok("PUT", "/agents/"+boss.id+"/helpers", map[string]any{"helperIds": []string{lead.id}})

	if r := alice.do("PATCH", "/agents/"+boss.id, map[string]any{"wakeFrom": "everyone"}); r.status != 400 {
		t.Fatalf("bad wakeFrom: %d", r.status)
	}
	if r := alice.do("PATCH", "/agents/"+boss.id, map[string]any{"wakeBatchMin": 500}); r.status != 400 {
		t.Fatalf("bad batch: %d", r.status)
	}
	ag := alice.ok("PATCH", "/agents/"+boss.id, map[string]any{"wakeFrom": "chain"})["agent"].(map[string]any)
	if ag["wakeFrom"] != "chain" || ag["wakeBatchMin"].(float64) != 0 {
		t.Fatalf("agent: %v", ag)
	}

	// chain: a peer agent's @ is held (not woken, not in the inbox count); its helper and a person wake it.
	r := peer.send(gid, map[string]any{"text": "@Boss 进度汇报", "ignoreNew": true})
	if notWokenReasons(r)[boss.id] != "wake_from" {
		t.Fatalf("peer woke boss: %v", r)
	}
	if n := inboxMentions(boss, gid); n != 0 {
		t.Fatalf("held @ counted: %v", n)
	}
	r = lead.send(gid, map[string]any{"text": "@Boss 交付了", "ignoreNew": true})
	if len(r["woken"].([]any)) != 1 {
		t.Fatalf("helper did not wake boss: %v", r)
	}
	r = alice.send(gid, map[string]any{"text": "@Boss 看一下", "ignoreNew": true})
	if len(r["woken"].([]any)) != 1 {
		t.Fatalf("owner did not wake boss: %v", r)
	}

	// batch: an agent's @ waits for the batch (hidden from the inbox until due); a person's comes at once.
	alice.ok("PATCH", "/agents/"+lead.id, map[string]any{"wakeBatchMin": 30})
	r = boss.send(gid, map[string]any{"text": "@Lead 做这个", "ignoreNew": true})
	if len(r["woken"].([]any)) != 1 {
		t.Fatalf("batched wake not scheduled: %v", r)
	}
	e.s.wk.mu.Lock()
	p := e.s.wk.pending[lead.id+"|"+gid]
	e.s.wk.mu.Unlock()
	if p == nil || time.Until(p.due) < 29*time.Minute {
		t.Fatalf("not batched: %+v", p)
	}
	if n := inboxMentions(lead, gid); n != 0 {
		t.Fatalf("not-yet-due @ counted: %v", n)
	}
	alice.send(gid, map[string]any{"text": "@Lead 急事", "ignoreNew": true})
	e.s.wk.mu.Lock()
	p = e.s.wk.pending[lead.id+"|"+gid]
	e.s.wk.mu.Unlock()
	if p != nil && time.Until(p.due) > time.Second {
		t.Fatalf("a person's @ did not bring the wake forward: %v", time.Until(p.due))
	}
	if n := inboxMentions(lead, gid); n != 1 {
		t.Fatalf("person's @ not counted: %v", n)
	}
	// Once due, the batched @ counts again.
	e.s.db.W.Exec(`UPDATE messages SET created_at=created_at-1900000 WHERE group_id=?`, gid)
	if n := inboxMentions(lead, gid); n != 2 {
		t.Fatalf("due @ not counted: %v", n)
	}
}

func TestScheduleModel(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	a1 := e.agent(alice, "A1", gid)
	if r := alice.do("POST", "/agents/"+a1.id+"/schedules", map[string]any{"groupId": gid, "name": "复盘", "prompt": "x", "at": "21:00", "model": "a b"}); r.status != 400 {
		t.Fatalf("bad model: %d", r.status)
	}
	sc := alice.ok("POST", "/agents/"+a1.id+"/schedules", map[string]any{"groupId": gid, "name": "复盘", "prompt": "x", "at": "21:00", "model": "xiaojukeji::ant-5.5-ops-nexus"})["schedule"].(map[string]any)
	if sc["model"] != "xiaojukeji::ant-5.5-ops-nexus" {
		t.Fatalf("schedule: %v", sc)
	}
	alice.ok("POST", "/schedules/"+sc["id"].(string)+"/run", nil)
	if m := lastMessage(t, alice, gid)["meta"].(map[string]any); m["runModel"] != "xiaojukeji::ant-5.5-ops-nexus" {
		t.Fatalf("meta: %v", m)
	}
	sc = alice.ok("PATCH", "/schedules/"+sc["id"].(string), map[string]any{"model": ""})["schedule"].(map[string]any)
	if sc["model"] != "" {
		t.Fatalf("cleared: %v", sc)
	}
}

func TestTeamReport(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	ceo := e.agent(alice, "CEO", gid)
	lead := e.agent(alice, "Lead", gid)
	dev := e.agent(alice, "Dev", gid)
	other := e.agent(alice, "Other", gid)
	alice.ok("PUT", "/agents/"+ceo.id+"/helpers", map[string]any{"helperIds": []string{lead.id}})
	alice.ok("PUT", "/agents/"+lead.id+"/helpers", map[string]any{"helperIds": []string{dev.id}})
	dev.ok("POST", "/runs", map[string]any{"groupId": gid, "ok": true, "detail": "x", "inputTokens": 100, "outputTokens": 50})
	alice.ok("POST", "/groups/"+gid+"/tasks", map[string]any{"title": "修回测脚本", "assigneeId": dev.id, "status": "blocked", "note": "缺数据"})
	alice.ok("POST", "/groups/"+gid+"/tasks", map[string]any{"title": "别人的活", "assigneeId": other.id, "status": "doing"})
	txt, isErr := botTool(t, e, ceo.token, "team_report", map[string]any{})
	if isErr {
		t.Fatal(txt)
	}
	for _, want := range []string{"下面的 2 个 agent", "## Lead", "## Dev：运行 1 次（失败 0），150 token", "[卡住] 修回测脚本（g）：缺数据"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("missing %q in:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "Other") || strings.Contains(txt, "别人的活") {
		t.Fatalf("report includes an agent outside the team:\n%s", txt)
	}
}
