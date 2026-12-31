package server

import "testing"

func TestRunReportRetryDoesNotDuplicateUsageOrConsumeAnotherAttempt(t *testing.T) {
	e := newEnv(t)
	u := e.human("alice")
	g := u.group("work")
	a := e.agent(u, "One", g)
	key := "sample_execution_1"
	rt := a.ok("POST", "/run-tokens", obj{"groupId": g, "executionId": key})
	if rt["runReportRetry"] != true {
		t.Fatal("retry capability missing")
	}
	send := func(report string, out int) {
		t.Helper()
		res := a.ok("POST", "/runs", obj{"executionId": key, "reportId": report, "groupId": g, "ok": true, "outputTokens": out})
		if res["reportId"] != report {
			t.Fatal("missing acknowledgement")
		}
	}
	send("report_first_try", 16)
	send("report_second_try", 20)
	send("report_first_try", 16)
	var n, total int
	if err := e.s.db.R.QueryRow("SELECT count(*),sum(output_tokens) FROM runs WHERE agent_id=?", a.id).Scan(&n, &total); err != nil || n != 2 || total != 36 {
		t.Fatal(n, total, err)
	}
	effects, err := executionEffects(e.s.db.R, a.id, key)
	if err != nil || len(effects) != 0 {
		t.Fatal("report retries must not affect replay of work", effects, err)
	}
}
