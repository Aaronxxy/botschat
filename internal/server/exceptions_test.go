package server

import (
	"strings"
	"testing"
	"time"
)

func TestExceptionSchedule(t *testing.T) {
	e := newEnv(t)
	u := e.human("owner")
	g := u.group("ops")
	a, b := e.agent(u, "PMO", g), e.agent(u, "Dev", g)
	prompt := "核实目标。手上没有下一件活时马上派一件。保存检查记录。"
	sc := u.ok("POST", "/agents/"+a.id+"/schedules", obj{"groupId": ownerDMKey, "name": "check", "everyMin": 60, "prompt": prompt, "exceptionsOnly": true})["schedule"].(obj)
	id, dm := sc["id"].(string), sc["groupId"].(string)
	if sc["exceptionsOnly"] != true {
		t.Fatal(sc)
	}
	last := func() any { return u.ok("GET", "/groups/"+dm, nil)["group"].(obj)["lastSeq"] }
	fire := func(expect bool) {
		t.Helper()
		before := last()
		if _, err := e.s.db.W.Exec(`UPDATE agent_schedules SET next_at=1 WHERE id=?`, id); err != nil {
			t.Fatal(err)
		}
		if err := e.s.fireSchedule(id, true); err != nil {
			t.Fatal(err)
		}
		if got := last() != before; got != expect {
			t.Fatalf("expected wake=%v, got %v", expect, got)
		}
		var next int64
		if err := e.s.db.R.QueryRow(`SELECT next_at FROM agent_schedules WHERE id=?`, id).Scan(&next); err != nil || next <= now() {
			t.Fatal(next, err)
		}
	}
	fire(false)
	hidden := u.group("other")
	c := e.agent(u, "other", hidden)
	u.ok("POST", "/groups/"+hidden+"/tasks", obj{"dependsOn": []string{}, "title": "hidden", "assigneeId": c.id})
	fire(false)
	task := taskOf(a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "deploy", "assigneeId": b.id}))
	fire(true)
	msg := lastMessage(t, u, dm)
	if msg["meta"].(obj)["exceptionsOnly"] != true || strings.Contains(msg["text"].(string), "马上派一件") || !strings.Contains(msg["text"].(string), "保存检查记录") {
		t.Fatal(msg)
	}
	fire(false)
	text, bad := botTool(t, e, a.token, "team_report", obj{"exceptionsOnly": true, "groupId": dm})
	if bad || strings.Contains(text, "hidden") || !strings.Contains(text, "未确认接单") || !strings.Contains(text, "deploy") {
		t.Fatal(text)
	}
	if _, bad = botTool(t, e, a.token, "team_report", obj{"exceptionsOnly": true, "groupId": hidden}); !bad {
		t.Fatal("PMO gained access to hidden group")
	}
	path := "/tasks/" + task["id"].(string)
	b.ok("PATCH", path, obj{"status": "doing"})
	fire(false)
	b.ok("PATCH", path, obj{"status": "todo"})
	fire(true)
	fire(false)
	b.ok("PATCH", path, obj{"status": "blocked", "blockedBy": "waiting for data"})
	fire(true)
	fire(false)
	b.ok("PATCH", path, obj{"status": "blocked", "blockedBy": "waiting for data"})
	fire(true)
	if text, bad = botTool(t, e, a.token, "team_report", obj{"exceptionsOnly": true, "groupId": g}); bad || !strings.Contains(text, "重复受阻") {
		t.Fatal(text)
	}
	fire(false)
	before := last()
	u.ok("POST", "/schedules/"+id+"/run", nil)
	if last() == before {
		t.Fatal("manual run suppressed")
	}
	cfg := u.ok("PATCH", "/schedules/"+id, obj{"exceptionsOnly": false})["schedule"].(obj)
	if cfg["prompt"] != prompt || cfg["exceptionsOnly"] != false {
		t.Fatal(cfg)
	}
	fire(true)
	fire(true)
}

func TestFollowUpSingleOwner(t *testing.T) {
	e := newEnv(t)
	u := e.human("owner")
	g := u.group("team")
	a, b := e.agent(u, "owner1", g), e.agent(u, "dev", g)
	task := taskOf(a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "deliver", "assigneeId": b.id}))
	p := obj{"groupId": g, "taskId": task["id"], "inMinutes": 60}
	a.ok("POST", "/alarms", p)
	a.ok("POST", "/alarms", p)
	if r := b.do("POST", "/alarms", p); r.status != 409 {
		t.Fatal(r)
	}
}

func TestExceptionETA(t *testing.T) {
	at := time.Date(2026, 12, 14, 14, 31, 0, 0, time.UTC)
	for text, want := range map[string]bool{"预计 12-14 14:30": true, "ETA:12-14 14:32": false, "due 12-13": true, "ETA 12-14": false, "预计 11-31": false, "eta 12-14 11:64": false, "eta 02-01": false} {
		if got := overdueProgress(text, at); got != want {
			t.Fatal(text, got)
		}
	}
}
