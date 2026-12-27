package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestQualifiedTaskOrigin(t *testing.T) {
	l := newSwarmLab(t, "A")
	msg := l.u.send(l.src, obj{"text": "@Coordinator private research instruction"})["message"].(obj)
	seq := msg["seq"]
	first := planningRun(t, l.lead, l.src, seq, "source-test-run")
	path := "/groups/" + l.ws + "/tasks"
	body := obj{"title": "a simple test", "sourceSeq": seq, "dependsOn": []string{}}
	task := taskOf(first.ok("POST", path, body))
	if task["sourceSeq"] != nil || task["origin"] != nil {
		t.Fatal("confused task namespaces or leaked chat", task)
	}
	body["sourceGroupId"] = l.src
	args := obj{"title": "explicit", "groupId": l.ws, "sourceGroupId": l.src, "sourceSeq": seq, "dependsOn": []string{}}
	if _, bad := botTool(t, l.env, first.token, "task_add", args); !bad {
		t.Fatal("run token crossed the MCP group restriction")
	}
	if txt, bad := botTool(t, l.env, l.lead.token, "task_add", args); bad {
		t.Fatal(txt)
	}
	check := func(want bool) {
		t.Helper()
		data := l.u.ok("GET", path, nil)["tasks"].([]any)
		if len(data) != 2 {
			t.Fatal(data)
		}
		for _, row := range data {
			origin, ok := row.(obj)["origin"].(obj)
			if ok != want || ok && (origin["groupId"] != l.src || origin["seq"] != seq) {
				t.Fatal(row)
			}
		}
		if strings.Contains(mustJSON(l.agents["A"].ok("GET", path, nil)), l.src) {
			t.Fatal("origin leaked into target")
		}
	}
	check(true)
	body["sourceGroupId"] = l.u.group("elsewhere")
	if first.do("POST", path, body).status < 400 {
		t.Fatal("run linked arbitrary third group")
	}
	body["sourceGroupId"] = l.src
	if l.agents["A"].do("POST", path, body).status < 400 {
		t.Fatal("non-member linked private instruction")
	}
	l.u.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%v", l.src, seq), nil)
	if l.u.do("POST", path, body).status < 400 {
		t.Fatal("linked recalled instruction")
	}
	check(false)
}
