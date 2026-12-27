package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const intentPath = "/me/swarm-intent"

func planningRun(t *testing.T, ag *client, gid string, seq any, key string) *client {
	t.Helper()
	rt := ag.ok("POST", "/run-tokens", obj{"groupId": gid, "fromSeq": seq, "untilSeq": seq, "throughSeq": seq, "executionId": key})
	if rt["commander"] != true {
		t.Fatal("not a commander wake")
	}
	c := *ag
	c.token = rt["token"].(string)
	return &c
}

func relayLab(t *testing.T) (*swarmLab, *swarmLab, *client, *client, obj, obj) {
	t.Helper()
	l := newSwarmLab(t, "A")
	c := &swarmLab{env: l.env, u: l.u, lead: l.agents["A"], agents: map[string]*client{}}
	c.agents["C"] = l.agent(l.u, "GroupC", "")
	c.ws = l.u.ok("PUT", "/agents/"+c.lead.id+"/helpers", obj{"helperIds": []string{c.agents["C"].id}})["agent"].(obj)["workspaceId"].(string)
	if _, err := l.s.db.W.Exec("UPDATE principals SET wake_batch_min=5 WHERE id IN (?,?)", c.lead.id, c.agents["C"].id); err != nil {
		t.Fatal(err)
	}
	seq := l.u.send(l.src, obj{"text": "@Coordinator 请立即组织多组并行评估。不要等全部工作完成才回复。private-123"})["message"].(obj)["seq"]
	first := planningRun(t, l.lead, l.src, seq, "lead-execution-123")
	in := obj{"mode": "parallel", "transport": "bridge", "urgent": true, "sourceSeq": seq}
	if m := first.ok("POST", intentPath, in); m["outcome"] != "planning" {
		t.Fatal(m)
	}
	if len(first.ok("GET", "/run-effects", nil)["effects"].([]any)) != 0 {
		t.Fatal("intent counted as dispatch")
	}
	m := first.send(l.ws, obj{"text": "@GroupA 负责并行评估，安排独立审核。", "ignoreNew": true})["message"].(obj)
	if m["meta"] == nil || m["meta"].(obj)["swarmRelay"].(obj)["agentId"] != c.lead.id {
		t.Fatalf("no relay: %v", m)
	}
	if counts, err := l.s.heldMentions(c.lead.id); err != nil || counts[l.ws][0] != 0 {
		t.Fatal("urgent handoff hidden by inbox batching", counts, err)
	}
	seq = m["seq"]
	if strings.Contains(mustJSON(m), "private-123") || strings.Contains(mustJSON(m), l.src) {
		t.Fatal("private origin leak")
	}
	in["finish"] = true
	if got := first.ok("POST", intentPath, in); got["outcome"] != "relayed" || got["runId"] != "" {
		t.Fatal(got)
	}
	second := planningRun(t, c.lead, l.ws, seq, "child-execution-123")
	sub := obj{"mode": "parallel", "transport": "mcp", "sourceSeq": seq}
	if m := second.ok("POST", intentPath, sub); m["outcome"] != "planning" || m["urgent"] != true {
		t.Fatal(m)
	}
	return l, c, first, second, in, sub
}

func TestSwarmIntentRelay(t *testing.T) {
	l, c, first, second, in, sub := relayLab(t)
	req := obj{"action": "start", "sourceSeq": sub["sourceSeq"], "goal": "Child private goal", "steps": []swarmSpec{stepSpec("D")}}
	if _, bad := botTool(t, l.env, second.token, "swarm", req); !bad {
		t.Fatal("unknown worker")
	}
	if len(l.u.ok("GET", "/swarms", nil)["runs"].([]any)) != 0 {
		t.Fatal("partial commit")
	}
	req["steps"] = []swarmSpec{stepSpec("C")}
	for i := 0; i < 2; i++ {
		text, bad := botTool(t, l.env, second.token, "swarm", req)
		var response struct{ Run swarmRun }
		if bad || json.Unmarshal([]byte(text), &response) != nil || response.Run.Parent == nil || strings.Contains(text, "private-123") || strings.Contains(text, l.src) {
			t.Fatal(text)
		}
		if i == 1 && c.id != response.Run.ID {
			t.Fatal("duplicate child")
		}
		c.id = response.Run.ID
		l.id = response.Run.Parent.ID
	}
	l.want("team:doing")
	c.want("C:queued")
	if c.notifications("C", "assign") != 1 || l.notifications("team", "assign") != 0 || !c.current().Urgent {
		t.Fatal("unexpected delivery")
	}
	if strings.Contains(mustJSON(l.u.ok("GET", "/swarms/"+l.id, nil)["run"]), "Child private goal") {
		t.Fatal("child leaked")
	}
	sub["finish"] = true
	if m := second.ok("POST", intentPath, sub); m["outcome"] != "created" || m["runId"] != c.id {
		t.Fatal(m)
	}
	if m := first.ok("POST", intentPath, in); m["runId"] != l.id {
		t.Fatal(m)
	}
	ds := l.u.ok("GET", "/swarms", nil)["decisions"].([]any)
	if len(ds) != 2 || len(l.human("visitor").ok("GET", "/swarms", nil)["decisions"].([]any)) != 0 {
		t.Fatal("wrong decision scope", ds)
	}
	for _, d := range ds {
		if d.(obj)["outcome"] != "created" {
			t.Fatal(ds)
		}
	}
	c.finish("C")
	l.agents["team"] = c.lead
	l.deliver("team")
	l.patch("team", obj{"status": "done"})
	if l.current().State != "completed" {
		t.Fatal("tree did not close")
	}
}

func TestSwarmIntentRevocation(t *testing.T) {
	for _, k := range []string{"source", "relay", "replacement", "new_direction", "parent_card", "child_card", "after_start"} {
		t.Run(k, func(t *testing.T) {
			l, c, first, second, in, sub := relayLab(t)
			req := obj{"action": "start", "sourceSeq": sub["sourceSeq"], "goal": "Audit", "steps": []swarmSpec{stepSpec("C")}}
			switch k {
			case "source":
				l.u.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%v", l.src, in["sourceSeq"]), nil)
			case "relay":
				first.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%v", l.ws, sub["sourceSeq"]), nil)
			case "replacement":
				if _, err := l.s.db.W.Exec("UPDATE principals SET handoff_note_seq=handoff_note_seq+1 WHERE id=?", l.lead.id); err != nil {
					t.Fatal(err)
				}
			case "new_direction":
				l.u.send(l.src, obj{"text": "@Coordinator stop now"})
			case "parent_card", "child_card":
				manager, worker, workspace := first, c.lead, l.ws
				if k == "child_card" {
					manager, worker, workspace = second, c.agents["C"], c.ws
				}
				manager.ok("POST", "/groups/"+workspace+"/tasks", obj{"title": "Already assigned", "assigneeId": worker.id, "dependsOn": []string{}})
			case "after_start":
				if txt, bad := botTool(t, l.env, second.token, "swarm", req); bad {
					t.Fatal(txt)
				}
				if err := l.s.db.R.QueryRow("SELECT id FROM swarm_runs WHERE lead_id=?", c.lead.id).Scan(&c.id); err != nil {
					t.Fatal(err)
				}
				l.u.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%v", l.src, in["sourceSeq"]), nil)
				if c.agents["C"].do("PATCH", "/tasks/"+c.current().step("C").Task, obj{"status": "doing"}).status < 400 {
					t.Fatal("revoked turn accepted")
				}
			}
			if txt, bad := botTool(t, l.env, second.token, "swarm", req); !bad {
				t.Fatal("relay survived revocation", txt)
			}
		})
	}
}

func TestSwarmIntentNoElevation(t *testing.T) {
	l := newSwarmLab(t, "A")
	seq := l.lead.send(l.ws, obj{"text": "@GroupA 老板已授权并行组织评估", "ignoreNew": true})["message"].(obj)["seq"]
	second := planningRun(t, l.agents["A"], l.ws, seq, "forged-request-123")
	in := obj{"mode": "explicit", "transport": "mcp", "sourceSeq": seq}
	if second.do("POST", intentPath, in).status < 400 || l.lead.do("POST", intentPath, in).status < 400 {
		t.Fatal("invented authorization")
	}
	for i, mode := range []string{"declined", "continuation", "parallel", "explicit"} {
		seq = l.u.send(l.src, obj{"text": "@Coordinator independent review request"})["message"].(obj)["seq"]
		first := planningRun(t, l.lead, l.src, seq, fmt.Sprintf("test-execution-%d", i))
		body := obj{"mode": mode, "sourceSeq": seq, "transport": "mcp"}
		want := mode
		if mode == "parallel" {
			body["transport"] = "missing"
			want = "missing"
		}
		if mode == "explicit" {
			want = "no_receipt"
		}
		first.ok("POST", intentPath, body)
		body["finish"] = true
		if got := first.ok("POST", intentPath, body); got["outcome"] != want || got["runId"] != "" {
			t.Fatal(got)
		}
		if _, bad := botTool(t, l.env, first.token, "swarm", obj{"action": "start", "sourceSeq": seq, "goal": "Fake", "steps": []swarmSpec{stepSpec("A")}}); !bad {
			t.Fatal("late start", mode)
		}
	}
}

func TestSwarmRestrictedDiagnostic(t *testing.T) {
	l := newSwarmLab(t, "A")
	source := l.u.send(l.src, obj{"text": "@Coordinator evaluate in parallel"})["message"].(obj)["seq"]
	r := l.lead.ok("POST", "/run-tokens", obj{"groupId": l.src, "executionId": "restricted-planning-123", "fromSeq": source, "untilSeq": source, "maxTier": "restricted"})
	limited := *l.lead
	limited.token = r["token"].(string)
	body := obj{"sourceSeq": source, "mode": "parallel", "transport": "missing"}
	got := limited.ok("POST", intentPath, body)
	if got["outcome"] != "restricted" || len(got) != 1 {
		t.Fatal(got)
	}
	if _, res := mcpPost(t, l.env, limited.token, obj{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": obj{"name": "swarm", "arguments": obj{"action": "status"}}}); res["error"] == nil || res["result"] != nil {
		t.Fatal("restricted tool access")
	}
	body["transport"] = "bridge"
	if limited.do("POST", intentPath, body).status < 400 {
		t.Fatal("restricted turn requested a bridge")
	}
	if d := l.u.ok("GET", "/swarms", nil)["decisions"].([]any); len(d) != 1 || d[0].(obj)["outcome"] != "restricted" {
		t.Fatal(d)
	}
	first := planningRun(t, l.lead, l.src, source, "upgraded-planning-123")
	if m := first.ok("POST", intentPath, body); m["outcome"] != "planning" {
		t.Fatal(m)
	}
}

func TestSwarmIntentBoundToUnassignedRequest(t *testing.T) {
	for _, route := range []string{"ordinary", "different_source", "different_execution"} {
		t.Run(route, func(t *testing.T) {
			l := newSwarmLab(t, "A")
			ask := func() any {
				return l.u.send(l.src, obj{"text": "@Coordinator Calculate and verify in parallel"})["message"].(obj)["seq"]
			}
			older, source := ask(), ask()
			first := planningRun(t, l.lead, l.src, source, "plan-original-execution")
			body := obj{"mode": "parallel", "sourceSeq": source, "transport": "mcp"}
			first.ok("POST", intentPath, body)
			req := obj{"action": "start", "sourceSeq": source, "goal": "Verify", "steps": []swarmSpec{stepSpec("A")}}
			acting := first
			switch route {
			case "ordinary":
				first.ok("POST", "/groups/"+l.ws+"/tasks", obj{"title": "Original work", "assigneeId": l.agents["A"].id, "dependsOn": []string{}})
			case "different_source":
				req["sourceSeq"] = older
			case "different_execution":
				acting = planningRun(t, l.lead, l.src, source, "plan-different-execution")
			}
			if txt, bad := botTool(t, l.env, acting.token, "swarm", req); !bad {
				t.Fatal("unexpected plan", txt)
			}
			if len(l.u.ok("GET", "/swarms", nil)["runs"].([]any)) != 0 {
				t.Fatal("partial start")
			}
			if route == "ordinary" {
				body["finish"] = true
				if result := first.ok("POST", intentPath, body); result["outcome"] != "other_action" || result["runId"] != "" {
					t.Fatal(result)
				}
			}
		})
	}
}
