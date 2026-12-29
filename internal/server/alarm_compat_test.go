package server

import (
	"testing"
	"time"
)

func TestLegacyAlarmRejectsEvenMatchingTimeFields(t *testing.T) {
	e := newEnv(t)
	e.s.AlarmMinDelay = 0
	owner := e.human("owner")
	gid := owner.group("team")
	agent := e.agent(owner, "Agent", gid)
	nowT := time.Now().In(e.s.loc)
	target := nowT.Add(30 * time.Minute)
	r := agent.do("POST", "/alarms", obj{
		"groupId": gid, "inMinutes": 30, "at": target.Format(time.RFC3339),
		"note": "legacy dual fields",
	})
	if r.status != 400 {
		t.Fatalf("legacy dual times accepted: HTTP %d %v", r.status, r.body)
	}
	var count int
	if err := e.s.db.R.QueryRow("SELECT count(*) FROM alarms WHERE agent_id=?", agent.id).Scan(&count); err != nil || count != 0 {
		t.Fatalf("conflicting call created an alarm: count=%d err=%v", count, err)
	}
}

func TestWakeSetAcceptsMatchingClientFilledTimes(t *testing.T) {
	l, c := compactLab(t)
	nowT := time.Now().In(l.s.loc)
	target := nowT.Add(20 * time.Minute).Truncate(time.Second)
	minutes := int(target.Sub(nowT).Round(time.Minute) / time.Minute)
	compactCall(t, l.env, c.token, "wake_me", obj{
		"action": "set", "at": target.Format(time.RFC3339), "cancel": "", "groupId": l.src,
		"inMinutes": minutes, "note": "check audit receipt", "taskId": "",
	}, false)
	var count int
	var fireAt int64
	if err := l.s.db.R.QueryRow("SELECT count(*),coalesce(max(fire_at),0) FROM alarms WHERE agent_id=?", l.lead.id).Scan(&count, &fireAt); err != nil || count != 1 || fireAt != target.UnixMilli() {
		t.Fatalf("matching times were not stored once at the absolute deadline: count=%d fireAt=%d err=%v", count, fireAt, err)
	}
	compactCall(t, l.env, c.token, "wake_me", obj{
		"action": "set", "at": target.Add(5 * time.Minute).Format(time.RFC3339), "cancel": "", "groupId": l.src,
		"inMinutes": minutes, "note": "must not replace", "taskId": "",
	}, true)
	if err := l.s.db.R.QueryRow("SELECT count(*),max(fire_at) FROM alarms WHERE agent_id=?", l.lead.id).Scan(&count, &fireAt); err != nil || count != 1 || fireAt != target.UnixMilli() {
		t.Fatalf("conflicting times changed the existing alarm: count=%d fireAt=%d err=%v", count, fireAt, err)
	}
}
