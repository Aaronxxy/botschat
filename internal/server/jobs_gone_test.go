package server

import (
	"strings"
	"testing"
)

func TestJobGone(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	gid := alice.group("g")
	a1 := e.agent(alice, "A1", gid)
	a2 := e.agent(alice, "A2", gid)
	id := a1.ok("POST", "/jobs", map[string]any{"groupId": gid, "label": "迁移"})["job"].(map[string]any)["id"].(string)
	// Only the job's own agent may say its process is gone; people and other agents may not.
	if r := a2.do("POST", "/jobs/"+id+"/gone", map[string]any{}); r.status != 404 {
		t.Fatalf("another agent: %d", r.status)
	}
	if r := alice.do("POST", "/jobs/"+id+"/gone", map[string]any{}); r.status != 403 {
		t.Fatalf("a person: %d", r.status)
	}
	if r := a1.ok("POST", "/jobs/"+id+"/gone", map[string]any{"tail": "[..] 开始：x\nstep 3 of 9"}); r["status"] != "lost" {
		t.Fatalf("gone: %v", r)
	}
	txt := lastMessage(t, alice, gid)["text"].(string)
	if !strings.Contains(txt, "迁移") || !strings.Contains(txt, "进程已经不在") || !strings.Contains(txt, "没有回报结果就消失") || !strings.Contains(txt, "step 3 of 9") {
		t.Fatalf("message: %q", txt)
	}
	var st string
	e.s.db.R.QueryRow(`SELECT status FROM jobs WHERE id=?`, id).Scan(&st)
	if st != "lost" {
		t.Fatalf("status %s", st)
	}
	// Twice, or after a real report: nothing changes.
	if r := a1.ok("POST", "/jobs/"+id+"/gone", map[string]any{}); r["duplicate"] != true {
		t.Fatalf("again: %v", r)
	}
}
