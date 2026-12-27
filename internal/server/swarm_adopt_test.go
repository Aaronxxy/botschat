package server

import (
	"testing"
	"time"
)

func (l *swarmLab) ordinary(key, status string, extra obj) obj {
	l.t.Helper()
	body := obj{"title": "Task for " + key, "status": status, "assigneeId": l.agents[key].id, "dependsOn": []string{}}
	for k, v := range extra {
		body[k] = v
	}
	return taskOf(l.lead.ok("POST", "/groups/"+l.ws+"/tasks", body))
}
func adoptBody(l *swarmLab, cards ...obj) obj {
	refs := []obj{}
	for _, c := range cards {
		refs = append(refs, obj{"id": c["id"], "scopeVersion": c["scopeVersion"], "updatedAt": c["updatedAt"]})
	}
	return obj{"action": "adopt", "lead": l.lead.id, "goal": "Take over running work", "tasks": refs}
}
func (l *swarmLab) adopt(req obj) {
	l.t.Helper()
	l.id = l.u.ok("POST", "/swarms", req)["run"].(obj)["id"].(string)
}
func TestSwarmAdoptInPlace(t *testing.T) {
	l := newSwarmLab(t, "ABCF")
	a := l.ordinary("A", "doing", nil)
	a = taskOf(l.agents["A"].ok("PATCH", "/tasks/"+a["id"].(string), obj{"progress": "half complete"}))
	b := l.ordinary("B", "todo", obj{"reviewerId": l.agents["F"].id})
	c := l.ordinary("C", "blocked", nil)
	snapshot := func() (n, seq int64) {
		if err := l.s.db.R.QueryRow("SELECT (SELECT count(*) FROM tasks WHERE group_id=?1),last_seq FROM groups WHERE id=?1", l.ws).Scan(&n, &seq); err != nil {
			t.Fatal(err)
		}
		return
	}
	prev, last := snapshot()
	req := adoptBody(l, a, b, c)
	l.adopt(req)
	id := l.id
	l.adopt(req)
	if n, seq := snapshot(); n != prev || seq != last || l.id != id {
		t.Fatal("duplicate work", n, seq)
	}
	l.want("T1:doing T2:queued T3:blocked")
	r := l.current()
	for i, card := range []obj{a, b, c} {
		v := r.Steps[i]
		if !v.Imported || v.Task != card["id"] || l.notifications(v.Key, "assign") != 0 {
			t.Fatal("re-dispatched", v)
		}
	}
	if r.step("T1").Progress != "half complete" || r.step("T2").Reviewer != l.agents["F"].id {
		t.Fatal(r)
	}
	l.agents["T1"] = l.agents["A"]
	l.agents["T2"] = l.agents["B"]
	if l.agents["A"].do("PATCH", "/tasks/"+a["id"].(string), obj{"status": "done"}).status < 400 {
		t.Fatal("accepted without proof")
	}
	l.deliver("T1")
	l.patch("T1", obj{"status": "done"})
	l.patch("T2", obj{"status": "doing"})
	l.deliver("T2")
	l.want("T1:done T2:review T3:blocked")
	v := l.current().step("T2")
	if l.notifications("T2", "review") != 1 {
		t.Fatal("review lost")
	}
	l.agents["F"].ok("PATCH", "/tasks/"+v.Task, obj{"scopeVersion": v.Version, "review": "pass"})
	l.want("T1:done T2:done T3:blocked")
}

func TestSwarmAdoptRejectsStaleAndUnauthorizedSets(t *testing.T) {
	l := newSwarmLab(t, "AB")
	a := l.ordinary("A", "doing", nil)
	b := l.ordinary("B", "todo", nil)
	mustFail := func(who *client, body obj) {
		t.Helper()
		if who.do("POST", "/swarms", body).status < 400 {
			t.Fatal("unexpected adoption")
		}
		var n int
		if err := l.s.db.R.QueryRow("SELECT count(*) FROM swarm_links").Scan(&n); err != nil || n != 0 {
			t.Fatal("partial takeover", n)
		}
	}
	mustFail(l.u, adoptBody(l, a, a))
	mustFail(l.human("visitor"), adoptBody(l, a))
	mustFail(l.lead, adoptBody(l, a))
	mustFail(l.u, adoptBody(l, a, l.ordinary("B", "doing", obj{"independentReview": true})))
	mustFail(l.u, adoptBody(l, a, l.ordinary("B", "doing", obj{"dependsOn": []string{a["id"].(string)}})))
	mustFail(l.u, adoptBody(l, a, l.ordinary("B", "done", nil)))
	frozen := taskOf(l.u.ok("PATCH", "/tasks/"+b["id"].(string), obj{"freezeReason": "paused by owner"}))
	mustFail(l.u, adoptBody(l, a, frozen))
	mustFail(l.u, adoptBody(l, a, b))
	time.Sleep(2 * time.Millisecond)
	l.agents["A"].ok("PATCH", "/tasks/"+a["id"].(string), obj{"progress": "updated since selection"})
	mustFail(l.u, adoptBody(l, a))
}

func TestSwarmAdoptEvidenceAndGraph(t *testing.T) {
	l := newSwarmLab(t, "ABC")
	send := func() any {
		return l.agents["A"].send(l.ws, obj{"text": "Verified report with signed-off inputs", "ignoreNew": true})["message"].(obj)["seq"]
	}
	old := send()
	time.Sleep(time.Millisecond * 2)
	a := l.ordinary("A", "doing", nil)
	path := "/tasks/" + a["id"].(string)
	l.agents["A"].ok("PATCH", path, obj{"deliverySeq": send()})
	a = taskOf(l.agents["A"].ok("PATCH", path, obj{"status": "done"}))
	b := l.ordinary("B", "doing", obj{"dependsOn": []string{a["id"].(string)}})
	c := l.ordinary("A", "doing", nil)
	if l.u.do("POST", "/swarms", adoptBody(l, b)).status < 400 {
		t.Fatal("lost dependency")
	}
	l.adopt(adoptBody(l, b, a, c))
	l.want("T1:done T2:doing T3:doing")
	r := l.current()
	if r.step("T2").Inputs[0].Task != a["id"] || !r.inputsValid(l.s.db.R, r.step("T2")) {
		t.Fatal("lost input")
	}
	for _, seq := range []any{old, a["deliverySeq"]} {
		if l.agents["A"].do("PATCH", "/tasks/"+c["id"].(string), obj{"deliverySeq": seq}).status < 400 {
			t.Fatal("old or shared delivery accepted")
		}
	}
	if l.u.do("POST", "/swarms", adoptBody(l, b, c)).status < 400 {
		t.Fatal("ambiguous retry reused unrelated plan")
	}
}
