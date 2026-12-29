package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func repairPlanLab(t *testing.T) (*swarmLab, *client, obj, []obj) {
	t.Helper()
	l := newSwarmLab(t, "AB")
	// Inspect committed assignment events. Keep the coalescing window
	// open until teardown so no delayed callback races the temporary DB.
	l.s.WakeDelay = time.Minute
	allowRepairForLab(t, l)
	for k, name := range map[string]string{"A": "Developer-1", "B": "Reviewer-1"} {
		if _, err := l.s.db.W.Exec("UPDATE members SET nick=? WHERE group_id=? AND principal_id=?", name, l.ws, l.agents[k].id); err != nil {
			t.Fatal(err)
		}
	}
	seq := l.u.send(l.src, obj{"text": "@Coordinator 请并行核对两组已有审计依据", "ignoreNew": true})["message"].(obj)["seq"]
	pm := planningRun(t, l.lead, l.src, seq, "parallel-audit-12345")
	steps := []obj{
		{"key": "dev_check", "title": "Review input", "worker": "Developer-1", "needs": []string{}, "risk": "medium"},
		{"key": "audit", "title": "Independent audit", "worker": "Reviewer-1", "needs": []string{}, "risk": "low"},
	}
	return l, pm, obj{"action": "start", "sourceSeq": seq, "goal": "Verify existing receipts", "steps": steps}, steps
}

func TestSwarmRepairOmitted(t *testing.T) {
	for _, tc := range []struct {
		name   string
		repair any
	}{
		{"absent", nil},
		{"null", nil},
		{"empty", obj{}},
		{"disabled", obj{"brief": "无自动修复"}},
		{"no_automatic_repair", obj{"brief": "no automatic repair", "exitCode": 76}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, pm, plan, steps := repairPlanLab(t)
			if tc.name != "absent" {
				for _, step := range steps {
					step["repair"] = tc.repair
				}
			}
			for range 2 {
				body, bad := botTool(t, l.env, pm.token, "swarm", plan)
				var res struct{ Run swarmRun }
				if bad || json.Unmarshal([]byte(body), &res) != nil || len(res.Run.Steps) != 2 {
					t.Fatal(body)
				}
				if l.id != "" && l.id != res.Run.ID {
					t.Fatal("replay duplicated the plan")
				}
				l.id = res.Run.ID
			}
			l.want("dev_check:queued audit:queued")
			for _, v := range l.current().Steps {
				if v.Repair != nil || l.notifications(v.Key, "assign") != 1 {
					t.Fatal("unexpected repair or repeated dispatch", v.Key)
				}
			}
		})
	}
}

func TestSwarmRepairConflict(t *testing.T) {
	l, pm, plan, steps := repairPlanLab(t)
	active := obj{"label": "probe", "verifyLabel": "verify", "exitCode": 5, "brief": "Repair only the declared failure"}
	for _, step := range steps {
		step["repair"] = active
	}
	body, bad := botTool(t, l.env, pm.token, "swarm", plan)
	if !bad || !strings.Contains(body, "audit") || !strings.Contains(body, "Reviewer-1") || !strings.Contains(body, "worker") || !strings.Contains(body, "repair") || strings.Contains(body, "解除冻结") {
		t.Errorf("ambiguous refusal: %s", body)
	}
	refusal := callTool(t, l.env, pm.token, "swarm", plan)
	if !isErr(refusal) {
		t.Fatal("missing refusal")
	}
	info, _ := refusal["structuredContent"].(obj)
	if info["code"] != "swarm_repair_forbidden" || info["field"] != "repair" || info["role"] != "worker" || info["step"] != "audit" || info["worker"] != "Reviewer-1" {
		t.Error("missing MCP repair diagnostic", info)
	}
	if len(l.u.ok("GET", "/swarms", nil)["runs"].([]any)) != 0 {
		t.Fatal("partial plan after refusal")
	}
	delete(steps[1], "repair")
	body, bad = botTool(t, l.env, pm.token, "swarm", plan)
	var res struct{ Run swarmRun }
	if bad || json.Unmarshal([]byte(body), &res) != nil {
		t.Fatal(body)
	}
	l.id = res.Run.ID
	if l.current().step("dev_check").Repair == nil || l.current().step("audit").Repair != nil {
		t.Fatal("wrong worker repair scope")
	}
}

func TestSwarmRepairAuditIsSeparateFromDevelopment(t *testing.T) {
	l, _, _, steps := repairPlanLab(t)
	steps[0]["reviewer"] = "Reviewer-1"
	steps[0]["repair"] = obj{"label": "probe", "verifyLabel": "verify", "exitCode": 5, "brief": "Repair the isolated input"}
	got := l.u.ok("POST", "/swarms", obj{"action": "start", "lead": l.lead.id, "goal": "Test and independently review", "steps": steps[:1]})
	l.id = got["run"].(obj)["id"].(string)
	v := l.current().step("dev_check")
	if v.Reviewer != l.agents["B"].id || v.Repair == nil {
		t.Fatal("reviewer changed worker eligibility")
	}
}

func TestSwarmRepairInvalidField(t *testing.T) {
	l, _, _, steps := repairPlanLab(t)
	for _, tc := range []struct {
		field string
		value any
	}{
		{"label", " "}, {"verifyLabel", "probe"}, {"exitCode", 0}, {"brief", ""},
	} {
		repair := obj{"label": "probe", "verifyLabel": "verify", "exitCode": 5, "brief": "Repair the isolated input"}
		repair[tc.field] = tc.value
		steps[1]["repair"] = repair
		got := l.u.do("POST", "/swarms", obj{"action": "start", "lead": l.lead.id, "goal": "Verify both", "steps": steps})
		if got.status != 400 || !strings.Contains(got.raw, "audit") || !strings.Contains(got.raw, "repair."+tc.field) || !strings.Contains(got.raw, "Reviewer-1") {
			t.Errorf("%s: %d %s", tc.field, got.status, got.raw)
		}
	}
}

func TestSwarmRepairPilotRoster(t *testing.T) {
	l, pm, _, _ := repairPlanLab(t)
	me := pm.ok("GET", "/me", nil)
	n := 0
	for _, raw := range me["helpers"].([]any) {
		h := raw.(obj)
		if h["repairEnabled"] == true {
			n++
			if h["id"] != l.agents["A"].id {
				t.Fatal("wrong helper")
			}
		}
	}
	if n != 1 {
		t.Fatal("missing configured repair worker")
	}
}

// Both rejected PM1 calls used identical placeholder labels. The second
// switched from names to IDs. The high-risk step still needs a reviewer.
func TestSwarmRepairParallelAudit(t *testing.T) {
	for _, mode := range []string{"names", "ids", "without_repair"} {
		t.Run(mode, func(t *testing.T) {
			l, pm, plan, steps := repairPlanLab(t)
			dev, review := "Developer-1", "Reviewer-1"
			if mode == "ids" {
				dev, review = l.agents["A"].id, l.agents["B"].id
			}
			steps[0]["key"], steps[0]["risk"], steps[0]["worker"], steps[0]["reviewer"] = "evidence", "high", dev, review
			steps[1]["key"], steps[1]["risk"], steps[1]["worker"] = "independent", "medium", review
			if mode != "without_repair" {
				for i, brief := range []string{"仅作审计取证，无重跑权限", "仅静态底稿，不重跑"} {
					label := "not-authorised"
					if mode == "ids" {
						label, brief = "none", "无自动修复"
					}
					steps[i]["repair"] = obj{"label": label, "verifyLabel": label, "exitCode": 76, "brief": brief}
				}
			}
			for range 2 {
				result := callTool(t, l.env, pm.token, "swarm", plan)
				if isErr(result) {
					t.Fatal(resultText(result))
				}
				var res struct{ Run swarmRun }
				if err := json.Unmarshal([]byte(result["content"].([]any)[0].(obj)["text"].(string)), &res); err != nil || res.Run.ID == "" {
					t.Fatal("missing receipt", err)
				}
				if l.id != "" && l.id != res.Run.ID {
					t.Fatal("replayed plan twice")
				}
				l.id = res.Run.ID
			}
			state := l.current()
			if state.step("evidence").Reviewer != l.agents["B"].id || state.step("independent").Worker != l.agents["B"].id {
				t.Fatal("changed underlying assignments")
			}
			for _, v := range state.Steps {
				if v.Repair != nil || strings.Contains(mustJSON(v), `"repair":`) || l.notifications(v.Key, "assign") != 1 {
					t.Fatal("unexpected repair or assignment count", v.Key)
				}
			}
		})
	}
}

func TestSwarmRepairBoundWorker(t *testing.T) {
	l := newSwarmLab(t, "AB")
	allowRepairForLab(t, l)
	a := stepSpec("A")
	a.Risk = "medium"
	a.Repair = &swarmRepair{Label: "probe", VerifyLabel: "verify", ExitCode: 5, Brief: "repair the isolated input"}
	l.start(a)
	refused := l.u.do("POST", "/swarms", obj{"action": "reassign", "id": l.id, "revision": l.current().Revision, "step": "A", "worker": "GroupB"})
	if refused.status != 403 || refused.errCode() != "swarm_repair_forbidden" || !strings.Contains(refused.raw, "GroupB") {
		t.Error("reassignment needs an actionable refusal", refused.raw)
	}
	if l.current().step("A").Worker != l.agents["A"].id {
		t.Fatal("reassigned repair")
	}
	worker := l.agents["A"]
	run := *worker
	run.token = commanderRun(t, l.env, worker, l.ws)
	l.patch("A", obj{"status": "doing"})
	repairPairs = ""
	denied := run.do("POST", "/jobs", obj{"groupId": l.ws, "swarmTask": l.current().step("A").Task, "label": "probe"})
	if denied.status != 403 || denied.errCode() != "swarm_repair_forbidden" || !strings.Contains(denied.raw, "GroupA") {
		t.Error("job needs an actionable refusal", denied.raw)
	}
}

func TestSwarmRepairConflictDoesNotGrantOrDowngrade(t *testing.T) {
	l, _, _, steps := repairPlanLab(t)
	review := steps[1]
	review["repair"] = obj{"label": "probe", "verifyLabel": "verify", "exitCode": 76, "brief": "无自动修复"}
	plan := obj{"action": "start", "lead": l.lead.id, "goal": "Verify", "steps": []obj{review}}
	res := l.u.do("POST", "/swarms", plan)
	if res.status != 400 || !strings.Contains(res.raw, "repair.brief") {
		t.Fatalf("contradictory repair settings should be corrected, status=%d", res.status)
	}
	review["repair"] = obj{"label": "probe", "verifyLabel": "verify", "exitCode": 76, "brief": "Real repair, no automatic repair in another scope"}
	res = l.u.do("POST", "/swarms", plan)
	if res.status != 403 || res.errCode() != "swarm_repair_forbidden" {
		t.Fatal("incorrect role refusal", res.status)
	}
	for k, want := range map[string]string{"role": "worker", "step": "audit", "worker": "Reviewer-1", "field": "repair"} {
		if res.body["error"].(obj)[k] != want {
			t.Fatal("missing conflict detail", k)
		}
	}
	if len(l.u.ok("GET", "/swarms", nil)["runs"].([]any)) != 0 {
		t.Fatal("created partial plan")
	}
}

func TestSwarmRepairRevokedRoster(t *testing.T) {
	l, pm, _, _ := repairPlanLab(t)
	if _, err := l.s.db.W.Exec("DELETE FROM grants WHERE agent_id=? AND user_id=?", l.agents["A"].id, l.lead.id); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(mustJSON(pm.ok("GET", "/me", nil)["helpers"]), "repairEnabled") {
		t.Fatal("revoked grant still listed")
	}
}

func TestSwarmRepairBranch(t *testing.T) {
	l, c, req, token, _ := startManagedStep(t, nil)
	steps := req["steps"].([]swarmSpec)
	steps[0].Risk = "medium"
	steps[0].Repair = &swarmRepair{Label: "compile", VerifyLabel: "check", ExitCode: 1, Brief: "repair an input"}
	if _, bad := botTool(t, l.env, token, "swarm", req); !bad {
		t.Fatal("unauthorised repair accepted")
	}
	l.want("A:queued")
	steps[0].Repair = &swarmRepair{Label: "not-authorised", VerifyLabel: "not-authorised", ExitCode: 76, Brief: "audit only"}
	body, bad := botTool(t, l.env, token, "swarm", req)
	var result struct{ Run swarmRun }
	if bad || json.Unmarshal([]byte(body), &result) != nil || result.Run.ID == "" {
		t.Fatal(body)
	}
	c.id = result.Run.ID
	l.want("A:doing")
	c.want("C:queued")
	if c.current().step("C").Repair != nil || c.notifications("C", "assign") != 1 {
		t.Fatal("branch did not omit repair")
	}
}
