package server

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func allowRepairForLab(t *testing.T, l *swarmLab) {
	prev := repairPairs
	t.Cleanup(func() { repairPairs = prev })
	repairPairs = l.lead.id + "=" + l.agents["A"].id
}

// Only the initial request uses a mock owner. The actual MCP tool, job
// callbacks, review endpoints, SQLite and dispatch queue run locally.
func startPMExample(t *testing.T, n string) *swarmLab {
	t.Helper()
	l := newSwarmLab(t, "A")
	allowRepairForLab(t, l)
	raw, err := os.ReadFile("testdata/continuation/pm" + n + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var req obj
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	for _, item := range req["steps"].([]any) {
		step := item.(obj)
		if step["worker"] != "Developer-"+n {
			t.Fatal(step)
		}
		step["worker"] = "GroupA"
		l.agents[step["key"].(string)] = l.agents["A"]
	}
	req["sourceSeq"] = l.u.send(l.src, obj{"text": "@Coordinator " + req["goal"].(string)})["message"].(obj)["seq"]
	tok := commanderRun(t, l.env, l.lead, l.src)
	body, bad := botTool(t, l.env, tok, "swarm", req)
	var response struct {
		Run swarmRun `json:"run"`
	}
	if bad || json.Unmarshal([]byte(body), &response) != nil || response.Run.ID == "" {
		t.Fatal(body)
	}
	l.id = response.Run.ID
	return l
}

func TestSwarmPM1Continuation(t *testing.T) {
	l := startPMExample(t, "1")
	l.want("R3:queued R4:waiting")
	l.patch("R3", obj{"status": "doing"})
	seq := l.agents["A"].send(l.ws, obj{"text": "补测证据完整，未过研究阈值，判负", "ignoreNew": true})["message"].(obj)["seq"]
	l.patch("R3", obj{"deliverySeq": seq})
	l.want("R3:doing R4:waiting")
	l.patch("R3", obj{"status": "done"})
	l.want("R3:done R4:queued")
	r := l.current()
	next := r.step("R4")
	if next.Task == "" || len(next.Inputs) != 1 || next.Inputs[0].Seq != r.step("R3").Seq || l.notifications("R4", "assign") != 1 {
		t.Fatal(next)
	}
	t.Log("已交付并结单（研究判负） → 已派 R4 提案，绑定原交付")
	l.finish("R4")
	l.want("R3:done R4:done")
}

func (l *swarmLab) pmJob(label string) (string, any) {
	l.t.Helper()
	a := l.agents["A"]
	rt := &client{e: l.env, hc: a.hc, token: commanderRun(l.t, l.env, a, l.ws), id: a.id}
	l.patch("R3", obj{"status": "doing"})
	j := rt.ok("POST", "/jobs", obj{"groupId": l.ws, "swarmTask": l.current().step("R3").Task, "label": label})
	return j["job"].(obj)["id"].(string), j["secret"]
}
func (l *swarmLab) pmExit(id string, secret, code any) obj {
	l.t.Helper()
	return l.anon().ok("POST", "/jobs/"+id+"/done", obj{"secret": secret, "exitCode": code, "tail": "untrusted-output"})
}

func (l *swarmLab) pmRefuse(label string) {
	l.t.Helper()
	a := l.agents["A"]
	rt := &client{e: l.env, hc: a.hc, token: commanderRun(l.t, l.env, a, l.ws), id: a.id}
	if res := rt.do("POST", "/jobs", obj{"groupId": l.ws, "swarmTask": l.current().step("R3").Task, "label": label}); res.status != 409 {
		l.t.Fatal("unexpected start", res)
	}
}
func TestSwarmPM2Continuation(t *testing.T) {
	l := startPMExample(t, "2")
	orig := l.current().step("R3")
	id, sec := l.pmJob("R3-probe")
	l.pmExit(id, sec, 5)
	l.want("R3:doing")
	if l.pmExit(id, sec, 5)["duplicate"] != true || l.notifications("R3", "continue") != 1 {
		t.Fatal("duplicate repair")
	}
	v := l.current().step("R3")
	if v.FailedJob != id || v.VerifiedJob != "" || v.Task != orig.Task || v.Version != orig.Version {
		t.Fatal(v)
	}
	var body string
	if err := l.s.db.R.QueryRow("SELECT body FROM swarm_events WHERE run_id=? AND kind='continue' AND dispatch='sent'", l.id).Scan(&body); err != nil || !strings.Contains(body, id) || !strings.Contains(body, "R3-check") || strings.Contains(body, "untrusted-output") {
		t.Fatal(body, err)
	}
	var wakes int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM swarm_events WHERE run_id=? AND kind='job_failed' AND dispatch='sent'", l.id).Scan(&wakes); err != nil || wakes != 0 {
		t.Fatal(err, wakes)
	}
	l.pmRefuse("R3-probe")
	seq := l.agents["A"].send(l.ws, obj{"text": "尚未核验", "ignoreNew": true})["message"].(obj)["seq"]
	if l.agents["A"].do("PATCH", "/tasks/"+v.Task, obj{"deliverySeq": seq}).status != 409 {
		t.Fatal("premature delivery")
	}
	t.Log("主作业失败 → 原卡交回开发修复一次，拦截提前补跑和交付")
	check, key := l.pmJob("R3-check")
	l.pmExit(check, key, 0)
	v = l.current().step("R3")
	if v.VerifiedJob != check || v.RetryJob != "" || l.notifications("R3", "continue") != 2 {
		t.Fatal(v)
	}
	t.Log("指定验证作业成功 → 原卡交回开发核账，未自动执行命令")
	if l.agents["A"].do("PATCH", "/tasks/"+v.Task, obj{"deliverySeq": seq}).status != 409 {
		t.Fatal("stale delivery")
	}
	next, secret := l.pmJob("R3-probe")
	if next == id || next != l.current().step("R3").RetryJob {
		t.Fatal("retry")
	}
	l.pmExit(next, secret, 0)
	l.want("R3:doing")
	l.pmRefuse("R3-probe")
	l.deliver("R3")
	l.patch("R3", obj{"status": "done"})
	l.want("R3:done")
	if l.current().step("R3").Task != orig.Task || l.notifications("R3", "assign") != 1 || l.notifications("", "complete") != 1 {
		t.Fatal("duplicate task or no PM handoff")
	}
	t.Log("新编号补跑 → 交付结单 → 交给 PM 裁决。全程同一张卡")
}
func TestSwarmPM2Stop(t *testing.T) {
	for _, k := range []string{"checkFailed", "retryFailed"} {
		t.Run(k, func(t *testing.T) {
			l := startPMExample(t, "2")
			id, sec := l.pmJob("R3-probe")
			l.pmExit(id, sec, 5)
			id, sec = l.pmJob("R3-check")
			if k == "retryFailed" {
				l.pmExit(id, sec, 0)
				id, sec = l.pmJob("R3-probe")
			}
			l.pmExit(id, sec, 5)
			l.want("R3:blocked")
			if l.notifications("R3", "attention") != 1 || l.notifications("R3", "assign") != 1 {
				t.Fatal("exhaustion")
			}
		})
	}
}
func TestSwarmPM2NoRepair(t *testing.T) {
	for _, k := range []string{"pause", "cancel", "noCode", "otherCode", "success", "freeze", "redirect", "otherJob", "lost"} {
		t.Run(k, func(t *testing.T) {
			l := startPMExample(t, "2")
			label := "R3-probe"
			if k == "otherJob" {
				label = "aux"
			}
			id, sec := l.pmJob(label)
			var code any = 5
			switch k {
			case "pause", "cancel":
				l.control(k, "")
			case "noCode":
				code = nil
			case "otherCode":
				code = 4
			case "success":
				code = 0
			case "freeze":
				l.u.ok("PATCH", "/tasks/"+l.current().step("R3").Task, obj{"freezeReason": "暂停研究"})
			case "redirect":
				l.u.send(l.src, obj{"text": "@Coordinator 先暂停，方向改变", "ignoreNew": true})
			}
			if k == "lost" {
				if err := l.s.endJob(id, "lost", nil, "", ""); err != nil {
					t.Fatal(err)
				}
			} else {
				l.pmExit(id, sec, code)
			}
			if l.current().step("R3").FailedJob != "" || l.notifications("R3", "continue") != 0 {
				t.Fatal("unexpected release")
			}
		})
	}
}

func TestSwarmPMRepairPlanChecks(t *testing.T) {
	l := newSwarmLab(t, "AF")
	allowRepairForLab(t, l)
	for _, k := range []string{"high", "missingVerify", "missingLabel", "noBrief", "badCode", "sameLabel"} {
		a := stepSpec("A")

		a.Risk = "medium"
		a.Repair = &swarmRepair{Label: "Probe", VerifyLabel: "check", ExitCode: 5, Brief: "verify"}

		switch k {
		case "high":
			a.Risk = "high"
			a.Reviewer = "GroupF"
		case "missingVerify":
			a.Repair.VerifyLabel = ""
		case "missingLabel":
			a.Repair.Label = " "
		case "noBrief":
			a.Repair.Brief = ""
		case "badCode":
			a.Repair.ExitCode = 0
		case "sameLabel":
			a.Repair.VerifyLabel = a.Repair.Label
		}
		if got := l.u.do("POST", "/swarms", swarmRequest{Action: "start", Lead: l.lead.id, Goal: "Plan", Steps: []swarmSpec{a}}); got.status != 400 {
			t.Fatalf("%s %v", k, got)
		}
	}
}

func TestSwarmRepairPilotScope(t *testing.T) {
	l := newSwarmLab(t, "AB")
	allowRepairForLab(t, l)
	if repairWorker("other") != "" {
		t.Fatal("unrelated lead")
	}
	for _, k := range []string{"A", "B"} {
		a := stepSpec(k)
		a.Risk = "medium"
		a.Repair = &swarmRepair{Label: "probe", VerifyLabel: "check", ExitCode: 5, Brief: "verify"}
		if k == "B" {
			if got := l.u.do("POST", "/swarms", swarmRequest{Action: "start", Lead: l.lead.id, Goal: "test", Steps: []swarmSpec{a}}); got.status < 400 {
				t.Fatal("worker outside pilot accepted")
			}
			continue
		}
		l.start(a)
	}
	if got := l.u.do("POST", "/swarms", swarmRequest{Action: "reassign", ID: l.id, Revision: l.current().Revision, Step: "A", Worker: "GroupB"}); got.status < 400 {
		t.Fatal("reassigned outside pilot")
	}
	for _, raw := range l.u.ok("GET", "/swarms", nil)["teams"].([]any) {
		team := raw.(obj)
		if (team["repairEnabled"] == true) != (team["worker"] == l.agents["A"].id) {
			t.Fatal(team)
		}
	}
	for _, who := range []string{l.lead.id, l.agents["B"].id} {
		def := l.s.swarmDefinition(&actor{ID: who, Kind: "agent"})
		if strings.Contains(mustJSON(def), "verifyLabel") != (who == l.lead.id) {
			t.Fatal("tool scope")
		}
	}
}
