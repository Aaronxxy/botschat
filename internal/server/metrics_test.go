package server

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestRunMetricsIsolation(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("control")
	a, b := e.agent(u, "One", g), e.agent(u, "Two", g)
	const execution = "this_is_an_opaque_key"
	issue := func(agent *client) string {
		return agent.ok("POST", "/run-tokens", obj{"groupId": g, "executionId": execution})["token"].(string)
	}
	r := issue(a)
	if txt, bad := botTool(t, e, r, "task_list", obj{}); bad {
		t.Fatal(txt)
	}
	if _, bad := botTool(t, e, r, "task_list", obj{"groupId": "hidden"}); !bad {
		t.Fatal("expected rejection")
	}
	if txt, bad := botTool(t, e, issue(b), "task_list", obj{}); bad {
		t.Fatal(txt)
	}
	a.ok("POST", "/runs", obj{"executionId": execution, "groupId": g, "ok": true, "sseReconnects": 2})
	b.ok("POST", "/runs", obj{"executionId": execution, "groupId": g, "ok": true})
	for _, v := range u.ok("GET", "/agents", nil)["agents"].([]any) {
		ag := v.(obj)
		run := ag["recentRuns"].([]any)[0].(obj)
		diag := run["diagnostics"].(obj)
		if run["id"].(float64) < 1 || run["executionId"] != execution {
			t.Fatal(run)
		}
		if ag["id"] == a.id {
			if diag["mcpCalls"] != float64(2) || diag["mcpErrors"] != float64(1) || diag["sseReconnects"] != float64(2) {
				t.Fatal(run)
			}
		} else if diag["mcpCalls"] != float64(1) || diag["mcpErrors"] != float64(0) {
			t.Fatal(run)
		}
	}
	s := e.s.stats(true)
	if s["mcp"].(obj)["count"] != int64(3) || s["mcp"].(obj)["errors"] != int64(1) {
		t.Fatal(s)
	}
	for _, private := range []string{a.id, b.id, g, execution, "task_list", "hidden", r} {
		if strings.Contains(fmt.Sprint(s), private) {
			t.Fatal("public metrics contain client data")
		}
	}
	var m timing
	m.observe(2*time.Second, true)
	m.observe(50*time.Millisecond, false)
	if m.snapshot()["maxMs"] != int64(2000) || m.slow.Load() != 1 || m.errors.Load() != 1 || m.snapshot()["totalMs"] != int64(2050) {
		t.Fatal(m.snapshot())
	}
}
