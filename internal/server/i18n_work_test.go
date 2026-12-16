package server

import (
	"strings"
	"testing"
)

// v1.4.0: with the instance in English a task system message in a group is English; a failure
// alert follows its owner's own language (principals.lang), not the instance default.
func TestWorkTextEnglish(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	lead := e.agent(alice, "Lead", gid)
	dev := e.agent(alice, "Dev", gid)
	alice.ok("PUT", "/agents/"+dev.id+"/org", map[string]any{"bossId": lead.id})

	alice.ok("PUT", "/admin/lang", map[string]any{"lang": "en"})
	task := alice.ok("POST", "/groups/"+gid+"/tasks", map[string]any{"dependsOn": []string{}, "title": "fix backtest", "assigneeId": dev.id, "status": "doing"})["task"].(map[string]any)
	for i := 0; i < maxReviewRounds; i++ {
		if txt, isErr := botTool(t, e, lead.token, "task_update", map[string]any{"taskId": task["id"], "review": "reject", "note": "tests fail"}); isErr {
			t.Fatalf("reject %d: %s", i, txt)
		}
	}
	if n := countSystem(t, alice, gid, `Task "fix backtest" failed review 3 rounds`); n != 1 {
		t.Fatalf("English review-stop notice: %d", n)
	}

	// Instance back to Chinese; alice herself reads English.
	alice.ok("PUT", "/admin/lang", map[string]any{"lang": "zh"})
	if _, err := e.s.db.W.Exec(`UPDATE principals SET lang='en' WHERE id=?`, alice.id); err != nil {
		t.Fatal(err)
	}
	fail := map[string]any{"groupId": gid, "ok": false, "detail": "claude full 3s 失败：模型服务暂时不可用（网关返回 5xx）；API Error: 503 No available accounts"}
	for i := 0; i < failAlertRuns; i++ {
		dev.ok("POST", "/runs", fail)
	}
	dm, err := e.s.ensureOwnerDM(dev.id)
	if err != nil {
		t.Fatal(err)
	}
	m := lastMessage(t, alice, dm)
	txt, _ := m["text"].(string)
	if !strings.Contains(txt, "failed 3 runs in a row") || !strings.Contains(txt, "The model gateway is temporarily unavailable") || strings.Contains(txt, "连续") {
		t.Fatalf("alert not in the owner's language: %q", txt)
	}
}
