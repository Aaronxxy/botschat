package server

import (
	"strings"
	"testing"
)

func TestCompactAlarmScope(t *testing.T) {
	l, c := compactLab(t)
	c.ok("POST", "/alarms", obj{"inMinutes": 30, "note": "local followup"})
	other := l.lead.ok("POST", "/alarms", obj{"groupId": l.ws, "inMinutes": 30, "note": "private reminder"})["alarm"].(obj)
	for _, tc := range []struct{ name, tool, action string }{
		{"snapshot", "work_status", "snapshot"},
		{"alarms", "work_status", "alarms"},
		{"compact_list", "wake_me", "list"},
		{"legacy_list", "wake_me", "list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var response string
			if tc.name == "legacy_list" {
				var bad bool
				response, bad = botTool(t, l.env, c.token, tc.tool, obj{"action": tc.action})
				if bad {
					t.Fatal(response)
				}
			} else {
				response = mustJSON(compactCall(t, l.env, c.token, tc.tool, obj{"action": tc.action}, false))
			}
			if !strings.Contains(response, "local followup") || strings.Contains(response, "private reminder") || strings.Contains(response, other["id"].(string)) || strings.Contains(response, l.ws) {
				t.Fatal("wrong alarm scope", response)
			}
		})
	}
	all := l.lead.ok("GET", "/alarms", nil)["alarms"].([]any)
	if len(all) != 2 {
		t.Fatal("global agent view changed", all)
	}
}
