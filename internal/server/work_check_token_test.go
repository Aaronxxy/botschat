package server

import "testing"

// An unread page, a replay range or a coalesced wake can contain both
// a real owner instruction and a read-only check. Neither the batch nor
// the check can be used as a project token. The owner item still can.
func TestCompactMixedCheckToken(t *testing.T) {
	l, _, _, _, child := dispatchedCheck(t)
	worker := l.agents["A"]
	row, err := l.s.loadTask(l.s.db.R, child)
	if err != nil {
		t.Fatal(err)
	}
	check := row.SourceSeq.Int64
	human := int64(l.u.send(l.ws, obj{"text": "@GroupA 进度怎么样了？", "ignoreNew": true})["message"].(obj)["seq"].(float64))
	if _, err := l.s.db.W.Exec("INSERT INTO wakes(id,agent_id,group_id,cause_hop,commander,created_at,command_seq) VALUES('w_mixed',?,?,0,1,?,?)", worker.id, l.ws, now(), human); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name             string
		args             obj
		split, commander bool
	}{
		{"inbox", obj{}, true, false},
		{"range", obj{"fromSeq": check, "untilSeq": human}, true, false},
		{"coalesced", obj{"wakeId": "w_mixed"}, true, false},
		{"check", obj{"fromSeq": check, "untilSeq": check}, false, false},
		{"owner", obj{"fromSeq": human, "untilSeq": human}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := tc.args
			req["groupId"] = l.ws
			req["executionId"] = "mixed-read-only-" + tc.name
			rt := worker.ok("POST", "/run-tokens", req)
			if rt["commander"] != tc.commander || (rt["tier"] != "restricted") != tc.commander || (rt["splitWorkCheck"] == true) != tc.split {
				t.Fatalf("commander=%v tier=%v split=%v", rt["commander"], rt["tier"], rt["splitWorkCheck"])
			}
			if !tc.commander {
				token := *worker
				token.token = rt["token"].(string)
				if got := token.do("POST", "/jobs", obj{"groupId": l.ws, "label": "forbidden"}); got.status != 403 {
					t.Fatal("execution permitted", got.status)
				}
			}
		})
	}
}
