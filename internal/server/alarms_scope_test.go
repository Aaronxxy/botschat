package server

import (
	"strings"
	"testing"
)

func TestCompactAlarmScope(t *testing.T) {
	l, c := compactLab(t)
	c.ok("POST", "/alarms", obj{"inMinutes": 30, "note": "local followup"})
	remote := []obj{}
	for i := 1; i <= maxAlarmsPerAgent-1; i++ {
		note := "private reminder " + string(rune('0'+i))
		remote = append(remote, l.lead.ok("POST", "/alarms", obj{"groupId": l.ws, "inMinutes": 30, "note": note})["alarm"].(obj))
	}
	// work_status is local-room only, in both snapshot and explicit alarms.
	for _, action := range []string{"snapshot", "alarms"} {
		response := mustJSON(compactCall(t, l.env, c.token, "work_status", obj{"action": action}, false))
		if !strings.Contains(response, "local followup") || strings.Contains(response, "private reminder") {
			t.Fatalf("work_status %s leaked another room: %s", action, response)
		}
		for _, alarm := range remote {
			if strings.Contains(response, alarm["id"].(string)) {
				t.Fatalf("work_status %s included another room's alarm: %s", action, response)
			}
		}
	}
	// wake_me list and the agent alarm API keep the original all-room view.
	for _, tc := range []struct {
		name    string
		compact bool
	}{
		{"compact_list", true},
		{"legacy_list", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var response string
			if !tc.compact {
				var bad bool
				response, bad = botTool(t, l.env, c.token, "wake_me", obj{"action": "list"})
				if bad {
					t.Fatal(response)
				}
			} else {
				response = mustJSON(compactCall(t, l.env, c.token, "wake_me", obj{"action": "list"}, false))
			}
			if !strings.Contains(response, "local followup") || !strings.Contains(response, "private reminder") {
				t.Fatalf("wake_me list lost another room's alarm: %s", response)
			}
			for _, alarm := range remote {
				if !strings.Contains(response, alarm["id"].(string)) {
					t.Fatalf("wake_me list omitted %s: %s", alarm["id"], response)
				}
			}
		})
	}
	all := l.lead.ok("GET", "/alarms", nil)["alarms"].([]any)
	if len(all) != maxAlarmsPerAgent {
		t.Fatal("global agent view changed", all)
	}
	// A commander run can use the original alarm view to free its global cap.
	compactCall(t, l.env, c.token, "wake_me", obj{"action": "cancel", "cancel": remote[0]["id"]}, false)
	if left := l.lead.ok("GET", "/alarms", nil)["alarms"].([]any); len(left) != maxAlarmsPerAgent-1 {
		t.Fatalf("cancel from another room failed: %v", left)
	}
}

func TestCommanderRunKeepsGlobalAlarms(t *testing.T) {
	e := newEnv(t)
	e.s.AlarmMinDelay = 0
	alice := e.human("alice")
	gid := alice.group("g")
	other := alice.group("other")
	a := e.agent(alice, "A", gid)
	alice.ok("POST", "/groups/"+other+"/members", obj{"agentId": a.id})
	a.ok("POST", "/alarms", obj{"groupId": gid, "inMinutes": 30, "note": "first room"})
	a.ok("POST", "/alarms", obj{"groupId": other, "inMinutes": 30, "note": "second room"})
	alice.send(gid, obj{"text": "@A check progress", "ignoreNew": true})
	tok := commanderRun(t, e, a, gid)
	text, bad := botTool(t, e, tok, "wake_me", obj{"action": "list"})
	if bad || !strings.Contains(text, "first room") || !strings.Contains(text, "second room") {
		t.Fatalf("commander wake_me list lost an alarm: %s", text)
	}
	run := &client{e: e, hc: a.hc, token: tok, id: a.id}
	if all := run.ok("GET", "/alarms", nil)["alarms"].([]any); len(all) != 2 {
		t.Fatalf("commander alarm API lost an alarm: %v", all)
	}
	// Restricted runs retain their original one-room visibility.
	restricted := runToken(t, e, a, gid, "restricted")
	visible := restricted.ok("GET", "/alarms", nil)["alarms"].([]any)
	if len(visible) != 1 || visible[0].(obj)["note"] != "first room" {
		t.Fatalf("restricted alarm view crossed rooms: %v", visible)
	}
}
