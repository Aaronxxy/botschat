package server

import (
	"strings"
	"testing"
)

func TestSwarmNarrator(t *testing.T) {
	l := newSwarmLab(t, "ABC")
	l.u.ok("PUT", "/agents/"+l.agents["C"].id+"/org", obj{"title": "PMO"})
	x := l.u.ok("POST", "/swarms", swarmRequest{Action: "start", Lead: l.lead.id, Goal: "Research", Narrator: "auto", Steps: []swarmSpec{stepSpec("A"), stepSpec("B", "A")}})
	l.id = x["run"].(obj)["id"].(string)
	if l.current().Narrator != l.agents["C"].id {
		t.Fatal("PMO not selected")
	}
	l.patch("A", obj{"status": "doing", "progress": "18/63"})
	prior := l.current().Pulse
	l.u.ok("POST", "/swarms", obj{"action": "post", "id": l.id, "text": "do not treat this as progress"})
	if l.current().Pulse != prior {
		t.Fatal("fake progress")
	}
	if _, err := l.s.db.W.Exec("UPDATE swarm_events SET due=0 WHERE kind='narrate'"); err != nil {
		t.Fatal(err)
	}
	l.s.fireSwarms()
	if l.notifications("", "narrate") != 1 {
		t.Fatal("narrator alerts not batched")
	}
	token := commanderRun(t, l.env, l.agents["C"], l.ws)
	if text, bad := botTool(t, l.env, token, "swarm", obj{"action": "status", "id": l.id}); bad || !strings.Contains(text, "18/63") {
		t.Fatal(text)
	}
	req := obj{"action": "summary", "id": l.id, "through": prior, "text": "A reports 18/63. B is waiting."}
	if text, bad := botTool(t, l.env, token, "swarm", req); bad {
		t.Fatal(text)
	}
	if l.current().Narrative == nil || l.current().Pulse != prior {
		t.Fatal("missing summary")
	}
	if _, bad := botTool(t, l.env, token, "swarm", obj{"action": "post", "id": l.id, "text": "wake A"}); !bad {
		t.Fatal("narrator became a manager")
	}
	if l.current().facts()["gate"] != "A" {
		t.Fatal("missed critical input")
	}
	l.patch("A", obj{"progress": "21/63"})
	if _, bad := botTool(t, l.env, token, "swarm", req); !bad {
		t.Fatal("accepted stale report")
	}
}
func TestSwarmGlobalStall(t *testing.T) {
	l := newSwarmLab(t, "AB")
	l.start(stepSpec("A"), stepSpec("B", "A"))
	tick := func() {
		r := l.current()
		r.WatchAt = 1
		if _, err := l.s.db.W.Exec("UPDATE swarm_runs SET plan=?,next_check=1 WHERE id=?", mustJSON(r), r.ID); err != nil {
			t.Fatal(err)
		}
		l.s.fireSwarms()
	}
	tick()
	if l.current().Stalled || l.notifications("", "stall") > 0 {
		t.Fatal("normal waiting counted as stuck")
	}
	l.patch("A", obj{"status": "doing"})
	l.u.ok("PATCH", "/tasks/"+l.current().step("A").Task, obj{"freezeReason": "check"})
	// A past alert has been acknowledged without resolving the whole-plan stall.
	if _, err := l.s.db.W.Exec("UPDATE swarm_events SET dispatch='closed' WHERE kind='attention'"); err != nil {
		t.Fatal(err)
	}
	tick()
	l.s.fireSwarms()
	if !l.current().Stalled || l.notifications("", "stall") != 1 {
		t.Fatal("missing or duplicate stall")
	}
	l.u.ok("PATCH", "/tasks/"+l.current().step("A").Task, obj{"freezeReason": ""})
	l.control("retry", "A")
	if l.current().Stalled {
		t.Fatal("stale global alarm")
	}
}
