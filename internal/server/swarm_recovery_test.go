package server

import "testing"

func TestSwarmUpgradeGuard(t *testing.T) {
	l := newSwarmLab(t, "AB")
	step := stepSpec("A")
	step.Workspace = "clone"
	l.start(step, stepSpec("B"))
	a, b := l.agents["A"], l.agents["B"]
	req := obj{"groupId": l.ws, "host": "old-listener"}
	if res := a.do("POST", "/run-tokens", req); res.status != 409 {
		t.Fatal("old client received isolated assignment", res.status)
	}
	if b.ok("POST", "/run-tokens", req)["commander"] != true {
		t.Fatal("old simple assignment blocked")
	}
	req["swarmProtocol"] = 2
	if a.ok("POST", "/run-tokens", req)["commander"] != true {
		t.Fatal("updated client lost the assignment")
	}
}

func TestSwarmFinalSummaryRecovery(t *testing.T) {
	l := newSwarmLab(t, "A")
	l.lead.ok("PUT", "/me/runtime", obj{"state": "idle", "models": []string{"alpha", "beta"}})
	l.start(stepSpec("A"))
	l.finish("A")
	event := func() int64 {
		var id int64
		if err := l.s.db.R.QueryRow("SELECT id FROM swarm_events WHERE run_id=? AND kind='complete' AND dispatch='sent'", l.id).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	id := event()
	req := obj{"op": "turn", "eventId": id, "executionId": "summary-run-123"}
	if l.lead.ok("POST", execPath, req)["allow"] != true {
		t.Fatal("missing first turn")
	}
	req["op"] = "report"
	req["state"] = "quota"
	l.lead.ok("POST", execPath, req)
	if p := l.current().Policies[l.lead.id]; !p.Awaiting || p.Hold != "quota" {
		t.Fatal("final failure hidden", p)
	}
	model := obj{"action": "model", "id": l.id, "revision": l.current().Revision, "model": "beta", "worker": l.lead.id}
	l.u.ok("POST", "/swarms", model)
	newID := event()
	if id == newID || l.current().State != "completed" || l.current().step("A").State != "done" {
		t.Fatal("should reissue summary only")
	}
	req["op"] = "turn"
	req["executionId"] = "summary-run-456"
	if l.lead.ok("POST", execPath, req)["allow"] == true {
		t.Fatal("old event revived")
	}
	req["eventId"] = newID
	if reply := l.lead.ok("POST", execPath, req); reply["allow"] != true || reply["model"] != "beta" {
		t.Fatal(reply)
	}
	req["executionId"] = "summary-run-789"
	if l.lead.ok("POST", execPath, req)["allow"] == true {
		t.Fatal("same notification double billed")
	}
	model["revision"] = l.current().Revision
	if l.u.do("POST", "/swarms", model).status < 400 {
		t.Fatal("reopened completed plan")
	}
}

func TestSwarmReassignWaitsForLeasedWriter(t *testing.T) {
	l := newSwarmLab(t, "AB")
	l.start(stepSpec("A"))
	l.patch("A", obj{"status": "doing"})
	l.spawnWorkers("A", 1)
	h := l.claim("A", true)
	l.u.ok("POST", "/swarms", obj{"id": l.id, "revision": l.current().Revision, "action": "reassign", "step": "A", "worker": l.agents["B"].id})
	if v := l.current().step("A"); v.State != "waiting" || v.Reason != "prior_job" {
		t.Fatal("replacement ran early", v)
	}
	if l.agents["A"].ok("POST", execPath, h)["state"] != "cancelled" {
		t.Fatal("stale result accepted")
	}
	l.want("A:queued")
	if v := l.current().step("A"); v.Worker != l.agents["B"].id {
		t.Fatal("missing replacement")
	}
}

func TestSwarmMonitorSeesAbandonedHelperQueue(t *testing.T) {
	l := newSwarmLab(t, "A")
	l.start(stepSpec("A"))
	l.patch("A", obj{"status": "doing"})
	l.spawnWorkers("A", 1)
	r := l.current()
	r.WatchAt = 1
	if _, err := l.s.db.W.Exec("UPDATE swarm_runs SET plan=?,next_check=1 WHERE id=?", mustJSON(r), r.ID); err != nil {
		t.Fatal(err)
	}
	l.s.fireSwarms()
	if !l.current().Stalled || l.notifications("", "stall") != 1 {
		t.Fatal("queue suppressed stall")
	}
	l.claim("A", true)
	if l.current().Stalled {
		t.Fatal("claim did not clear stall")
	}
}

func (l *swarmLab) checkNow(key string) {
	l.t.Helper()
	r := l.current()
	r.step(key).Due = 1
	if _, err := l.s.db.W.Exec("UPDATE swarm_runs SET plan=?,next_check=1 WHERE id=?", mustJSON(r), r.ID); err != nil {
		l.t.Fatal(err)
	}
	l.s.fireSwarms()
}

func TestSwarmRetiredBranchStillHoldsWriter(t *testing.T) {
	l, c := openBranch(t)
	c.patch("C", obj{"status": "doing"})
	c.spawnWorkers("C", 1)
	lease := c.claim("C", true)
	l.u.ok("POST", "/swarms", obj{"id": l.id, "revision": l.current().Revision, "action": "reassign", "step": "A", "worker": l.agents["B"].id})
	if v := l.current().step("A"); v.State != "waiting" || v.Reason != "prior_job" || v.Child != "" {
		t.Fatal("cancelled branch still writing", v)
	}
	if err := l.s.expireHelpers(now() + swarmLeaseTime + 1); err != nil {
		t.Fatal(err)
	}
	l.checkNow("A")
	l.want("A:waiting B:waiting")
	if c.agents["C"].ok("POST", execPath, lease)["state"] != "cancelled" {
		t.Fatal("accepted detached result")
	}
	l.checkNow("A")
	l.want("A:queued B:waiting")
}

func TestSwarmExpiredLeaseBeforeSweep(t *testing.T) {
	l := newSwarmLab(t, "A")
	l.start(stepSpec("A"))
	l.patch("A", obj{"status": "doing"})
	l.spawnWorkers("A", 1)
	h := l.claim("A", true)
	if _, err := l.s.db.W.Exec("UPDATE swarm_helpers SET expires=1 WHERE id=?", h["id"]); err != nil {
		t.Fatal(err)
	}
	a := l.agents["A"]
	if a.ok("POST", execPath, obj{"op": "heartbeat", "id": h["id"], "lease": h["lease"]})["stop"] != true {
		t.Fatal("revived expired lease before sweep")
	}
	if a.ok("POST", execPath, h)["state"] != "cancelled" {
		t.Fatal("late output accepted")
	}
	var data string
	if err := l.s.db.R.QueryRow("SELECT result||branch FROM swarm_helpers WHERE id=?", h["id"]).Scan(&data); err != nil || data != "" {
		t.Fatal("retained invalid result", data, err)
	}
	if l.notifications("A", "helpers") != 1 {
		t.Fatal("no notice of expired worker")
	}
}

func TestSwarmHostLoadAdmission(t *testing.T) {
	l := newSwarmLab(t, "AB")
	if _, err := l.s.db.W.Exec("UPDATE principals SET runtime_host='busy' WHERE id=?", l.agents["A"].id); err != nil {
		t.Fatal(err)
	}
	sample := func(owner string, age int64, cpu float64) {
		x := &hostCheck{done: make(chan struct{}), result: hostReading{status: "ok", at: now() - age, sample: systemSample{CPUPct: &cpu}}}
		close(x.done)
		l.s.hostChecks.Store(monitorHost{owner, "busy"}, x)
	}
	sample("other", 0, 99)
	if l.s.hostPressure(l.u.id, "busy") {
		t.Fatal("shared load across owners")
	}
	sample(l.u.id, 0, 99)
	l.start(stepSpec("A"), stepSpec("B"))
	l.want("A:waiting B:queued")
	if l.current().step("A").Reason != "pressure" {
		t.Fatal("missing load signal")
	}
	sample(l.u.id, 91000, 99)
	if l.s.hostPressure(l.u.id, "busy") {
		t.Fatal("stale reading")
	}
	sample(l.u.id, 0, 46)
	l.checkNow("A")
	l.want("A:queued B:queued")
}

func TestSwarmRestoresOnlyFilteredDispatch(t *testing.T) {
	l := newSwarmLab(t, "AB")
	if _, err := l.s.db.W.Exec("UPDATE principals SET wake_batch_min=1 WHERE id IN (?,?)", l.agents["A"].id, l.agents["B"].id); err != nil {
		t.Fatal(err)
	}
	l.start(stepSpec("A"), stepSpec("B"))
	if _, err := l.s.db.W.Exec("UPDATE swarm_events SET dispatch='held',reason=CASE WHEN step='A' THEN 'org' ELSE 'authority' END WHERE run_id=? AND kind='assign'", l.id); err != nil {
		t.Fatal(err)
	}
	l.checkNow("A")
	l.checkNow("B")
	l.s.fireSwarms()
	var count int
	if err := l.s.db.R.QueryRow("SELECT count(*) FROM swarm_events WHERE run_id=? AND kind='assign'", l.id).Scan(&count); err != nil || count != 2 || l.notifications("A", "assign") != 1 || l.notifications("B", "assign") != 0 {
		t.Fatal("unwanted retries", err, count)
	}
}

func TestSwarmUnreadLegacyNoticeUsesCurrentPolicy(t *testing.T) {
	l := newSwarmLab(t, "A")
	l.start(stepSpec("A"))
	if _, err := l.s.db.W.Exec("UPDATE messages SET meta=json_remove(meta,'$.protocol') WHERE group_id=? AND json_extract(meta,'$.type')='swarm'", l.ws); err != nil {
		t.Fatal(err)
	}
	a := l.agents["A"]
	a.ok("PUT", "/me/runtime", obj{"state": "idle", "models": []string{"alpha"}})
	l.u.ok("POST", "/swarms", obj{"action": "model", "worker": a.id, "model": "alpha", "maxTurns": 1, "id": l.id, "revision": l.current().Revision})
	messages := a.ok("GET", "/groups/"+l.ws+"/messages", nil)["messages"].([]any)
	for _, item := range messages {
		meta, _ := item.(obj)["meta"].(obj)
		if meta["type"] != "swarm" {
			continue
		}
		if meta["protocol"] != float64(swarmProtocol) || meta["inactive"] == true {
			t.Fatal("legacy notice bypasses registration", meta)
		}
		out := a.ok("POST", execPath, obj{"op": "turn", "eventId": meta["eventId"], "executionId": "upgraded-receipt-001"})
		if out["allow"] != true || out["model"] != "alpha" {
			t.Fatal("skipped policy", out)
		}
		return
	}
	t.Fatal("missing pre-upgrade assignment")
}
