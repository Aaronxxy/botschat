package server

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// GET /tasks?prefixed=1 keeps only the tasks whose title carries the optional
// 【line·item·step】 / [line · item · step] prefix; without the parameter nothing changes.
func TestTasksPrefixedFilter(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.human("alice"), e.human("bob")
	g := alice.group("g", bob)
	bobs := bob.group("bob 自己的群")
	for _, title := range []string{"【A】主线", "[B · B2] 事项", "普通任务", "【A·B】事项", "旧任务没有前缀"} {
		alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"dependsOn": []string{}, "title": title})
	}
	other := taskOf(bob.ok("POST", "/groups/"+bobs+"/tasks", map[string]any{"dependsOn": []string{}, "title": "【B·I】别人的"}))["id"].(string)

	prefixed := alice.ok("GET", "/tasks?status=all&prefixed=1", nil)
	if n := len(taskIDs(prefixed)); n != 3 {
		t.Fatalf("prefixed=1: %d %v", n, taskIDs(prefixed))
	}
	for _, x := range prefixed["tasks"].([]any) {
		tk := x.(map[string]any)
		if !strings.HasPrefix(tk["title"].(string), "【") && !strings.HasPrefix(tk["title"].(string), "[") {
			t.Fatalf("unprefixed task in the list: %v", tk["title"])
		}
		if tk["id"] == other {
			t.Fatalf("prefixed=1 leaked another group's task: %v", tk)
		}
	}
	if n := len(taskIDs(alice.ok("GET", "/tasks?status=all", nil))); n != 5 {
		t.Fatalf("without prefixed: %d", n)
	}
	if n := len(taskIDs(alice.ok("GET", "/tasks?status=all&prefixed=0", nil))); n != 5 {
		t.Fatalf("prefixed=0: %d", n)
	}
}

func TestWorkstreamSquareParent(t *testing.T) {
	e := newEnv(t)
	a, b := e.human("alpha"), e.human("bravo")
	g, other := a.group("parent"), b.group("child")
	parent := taskOf(a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "[Release] Ship"}))["id"].(string)
	b.ok("POST", "/groups/"+other+"/tasks", obj{"dependsOn": []string{}, "title": "[Release / Docs] Write"})
	a.ok("PATCH", "/tasks/"+parent, obj{"progress": "ordinary tag"})
	const path = "/tasks?prefixed=1&status=all"
	if ids := taskIDs(a.ok("GET", path, nil)); len(ids) != 0 {
		t.Errorf("private child promoted a tag: %v", ids)
	}
	a.ok("POST", "/auth/redeem", obj{"code": b.ok("POST", "/groups/"+other+"/invite", nil)["code"]})
	a.ok("PATCH", "/tasks/"+parent, obj{"progress": "★ Ready"})
	var got []string
	for _, x := range a.ok("GET", "/workstream", nil)["events"].([]any) {
		if ev := x.(map[string]any); ev["taskId"] == parent && ev["kind"] == "progress" {
			got = append(got, ev["detail"].(string))
		}
	}
	if !slices.Equal(got, []string{"★ Ready"}) {
		t.Errorf("parent progress with a visible child: %v", got)
	}
	if ids := taskIDs(a.ok("GET", path, nil)); len(ids) != 2 || !slices.Contains(ids, parent) {
		t.Errorf("missing cross-group parent: %v", ids)
	}
	if _, err := e.s.db.W.Exec(`WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<?)
		INSERT INTO tasks(id,group_id,title,status,created_by,created_at,updated_by,updated_at)
		SELECT 't_tag'||i,?,'[WIP] Tag '||i,'doing',?,i,?,i FROM seq`, maxTaskList, g, a.id, a.id); err != nil {
		t.Fatal(err)
	}
	page := a.ok("GET", path, nil)
	if ids := taskIDs(page); len(ids) != 2 || !slices.Contains(ids, parent) || page["truncated"] != nil {
		t.Errorf("ordinary tags consumed the page: %d tasks, truncated=%v", len(ids), page["truncated"])
	}
}

func TestWorkstreamTaskSnapshot(t *testing.T) {
	e := newEnv(t)
	a, b := e.human("alice"), e.human("bob")
	g := a.group("visible")
	cc := e.agent(a, "worker", g)
	older := taskOf(a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "【Old·Item·Step】"}))["id"].(string)
	other := taskOf(b.ok("POST", "/groups/"+b.group("private")+"/tasks", obj{"dependsOn": []string{}, "title": "Private"}))["id"].(string)
	seed := func(n int) {
		if _, err := e.s.db.W.Exec(`WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<?)
			INSERT INTO tasks(id,group_id,title,status,created_by,created_at,updated_by,updated_at)
			SELECT 't_batch'||?||'_'||i,?,'task '||i,'doing',?,i,?,i FROM seq`, n, n, g, a.id, a.id); err != nil {
			t.Fatal(err)
		}
	}
	seed(976)
	const path = "/workstream?tasks=1"
	if cc.do("GET", path, nil).status != 403 || a.ok("GET", "/workstream", nil)["tasks"] != nil {
		t.Fatal("snapshot must be human-only and opt-in")
	}
	r := a.ok("GET", path, nil)
	rows, _ := r["tasks"].([]any)
	for _, v := range rows {
		task := v.(obj)
		_, declared := task["dependsOn"]
		if declared != (task["id"] == older) {
			t.Fatal("lost legacy distinction", task)
		}
	}
	if len(rows) != 977 || !slices.Contains(taskIDs(r), older) || slices.Contains(taskIDs(r), other) || r["truncated"] != nil {
		t.Fatalf("wrong snapshot: %d tasks, truncated=%v", len(rows), r["truncated"])
	}
	seed(1024)
	r = a.ok("GET", path, nil)
	if len(taskIDs(r)) != 2000 || r["truncated"] != true {
		t.Fatal("missing task limit or truncation flag")
	}
}

func TestWorkstreamRevokedDuringRead(t *testing.T) {
	e := newEnv(t)
	a, b := e.human("alpha"), e.human("bravo")
	g, keep := b.group("removed", a), a.group("keep")
	cc := e.agent(b, "Runner", g)
	b.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "【Lost】old"})
	a.ok("POST", "/groups/"+keep+"/tasks", obj{"dependsOn": []string{}, "title": "【Keep】ok"})
	c := &ctx{a: &actor{Kind: "human", TokenKind: "session", ID: a.id}, r: httptest.NewRequest("GET", "/workstream?tasks=1", nil)}
	// Revoke in a separate committed write between the SQL and in-memory reads.
	revoked := false
	result, err := e.s.readWorkstream(c, func(gid string) []obj {
		if gid == g {
			b.ok("DELETE", "/groups/"+g+"/members/"+a.id, nil)
			cc.ok("POST", "/runs/beat", obj{"groupId": g, "activity": "after removal"})
			revoked = true
		}
		return e.s.work.list(gid)
	})
	if failure, ok := err.(*apiError); !revoked || !ok || failure.status != 403 || result != nil {
		t.Fatalf("stale aggregate: revoked=%v, err=%v, result=%v", revoked, err, result)
	}
	if r := a.do("GET", "/workstream?tasks=1", nil); r.status != 200 || !strings.Contains(r.raw, keep) || strings.Contains(r.raw, g) || strings.Contains(r.raw, cc.id) {
		t.Fatalf("fresh aggregate: %s", r.raw)
	}
}

// A new progress line on a prefixed task is kept as a progress event; a repeated or cleared line
// logs nothing, and a plain task keeps behaving exactly as before (no event at all).
func TestTaskProgressEvents(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	g := alice.group("g")
	pref := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"dependsOn": []string{}, "title": "【L·I】开工"}))["id"].(string)
	plain := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"dependsOn": []string{}, "title": "普通任务"}))["id"].(string)
	for _, title := range []string{"[WIP] Fix login", "[P0] Fix / export", "[broken", "[a/b/c/d] test"} {
		id := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"dependsOn": []string{}, "title": title}))["id"].(string)
		alice.ok("PATCH", "/tasks/"+id, map[string]any{"progress": "working"})
		var n int
		if err := e.s.db.R.QueryRow(`SELECT COUNT(*) FROM task_events WHERE task_id=? AND kind='progress'`, id).Scan(&n); err != nil || n != 0 {
			t.Fatalf("unexpected history for %q: %d, %v", title, n, err)
		}
	}
	count := func(id string) int {
		var n int
		e.s.db.R.QueryRow(`SELECT COUNT(*) FROM task_events WHERE task_id=? AND kind='progress'`, id).Scan(&n)
		return n
	}
	newest := func(id string) string {
		var d string
		e.s.db.R.QueryRow(`SELECT detail FROM task_events WHERE task_id=? AND kind='progress' ORDER BY at DESC, id DESC LIMIT 1`, id).Scan(&d)
		return d
	}

	alice.ok("PATCH", "/tasks/"+pref, map[string]any{"progress": "【正常】开工：第一步"})
	if n := count(pref); n != 1 || newest(pref) != "【正常】开工：第一步" {
		t.Fatalf("first progress: %d %q", n, newest(pref))
	}
	// The same text again updates the row, not the history.
	alice.ok("PATCH", "/tasks/"+pref, map[string]any{"progress": "【正常】开工：第一步"})
	if n := count(pref); n != 1 {
		t.Fatalf("unchanged progress logged: %d", n)
	}
	// Cleared: no event either.
	alice.ok("PATCH", "/tasks/"+pref, map[string]any{"progress": ""})
	if n := count(pref); n != 1 {
		t.Fatalf("cleared progress logged: %d", n)
	}
	// A plain task is untouched by the workstreams view: no progress event.
	alice.ok("PATCH", "/tasks/"+plain, map[string]any{"progress": "普通进展"})
	if n := count(plain); n != 0 {
		t.Fatalf("plain task logged progress events: %d", n)
	}
	alice.ok("PATCH", "/tasks/"+pref, map[string]any{"progress": "【有风险】修复：第二步"})
	if n := count(pref); n != 2 || newest(pref) != "【有风险】修复：第二步" {
		t.Fatalf("second progress: %d %q", n, newest(pref))
	}

	// The workstream hands the history back in order.
	var got []string
	for _, x := range alice.ok("GET", "/workstream", nil)["events"].([]any) {
		if ev := x.(map[string]any); ev["kind"] == "progress" && ev["taskId"] == pref {
			got = append(got, ev["detail"].(string))
		}
	}
	want := []string{"【正常】开工：第一步", "【有风险】修复：第二步"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("workstream progress: %v", got)
	}
}

// GET /workstream: the whole history of the caller's prefixed tasks (no day window), the approvals
// on them, and the running/queued background jobs — only in the groups the caller is a member of.
// Human sessions only; the answer is bounded and says so.
func TestWorkstreamEndpoint(t *testing.T) {
	e := newEnv(t)
	alice, bob, carol := e.human("alice"), e.human("bob"), e.human("carol")
	g := alice.group("g", bob)
	bobs := bob.group("bob 自己的群")
	carol.group("carol 的群")
	cc := e.agent(alice, "CC", g)

	pref := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"dependsOn": []string{}, "title": "【L·I·S】一步", "assigneeId": cc.id}))["id"].(string)
	plain := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"dependsOn": []string{}, "title": "普通任务", "assigneeId": cc.id}))["id"].(string)
	other := taskOf(bob.ok("POST", "/groups/"+bobs+"/tasks", map[string]any{"dependsOn": []string{}, "title": "【B·I】别人的"}))["id"].(string)

	alice.ok("PATCH", "/tasks/"+pref, map[string]any{"progress": "【正常】开工：第一步"})
	alice.ok("PATCH", "/tasks/"+plain, map[string]any{"progress": "【正常】开工：普通"})
	// The history has no day window: an event from 60 days ago still comes back.
	old := now() - 60*24*60*60*1000
	if _, err := e.s.db.W.Exec(`UPDATE task_events SET at=? WHERE task_id=? AND kind='created'`, old, pref); err != nil {
		t.Fatal(err)
	}
	// Two approvals with the same question text on the same task: decisionId is what pairs an
	// answer with its question.
	ask := func() string {
		return cc.ok("POST", "/groups/"+g+"/decisions", map[string]any{"question": "批准合入吗", "options": []string{"批准", "不批准"}, "taskId": pref})["decision"].(map[string]any)["id"].(string)
	}
	d1, d2 := ask(), ask()
	alice.ok("POST", "/decisions/"+d1+"/answer", map[string]any{"option": 0})
	cc.ok("DELETE", "/decisions/"+ask(), nil)
	// Jobs: one running, one queued in the group; a finished one and one in another group are left out.
	job := func(id, gid, status string, started int64, queued int) {
		if _, err := e.s.db.W.Exec(`INSERT INTO jobs(id,agent_id,group_id,label,commander,secret_hash,timeout_min,status,started_at,queued,wait_note)
			VALUES(?,?,?,?,0,x'00',60,?,?,?,'等机器空闲')`, id, cc.id, gid, "build "+id, status, started, queued); err != nil {
			t.Fatal(err)
		}
	}
	job("j_run", g, "running", now()-5*60000, 0)
	job("j_queue", g, "running", now()-60000, 1)
	job("j_done", g, "done", now()-60000, 0)
	job("j_other", bobs, "running", now()-60000, 0)
	// Working right now: the in-memory snapshot the group panel uses.
	e.s.work.start(g, cc.id, now()-60000, func() {})
	helper := e.agent(bob, "Helper", bobs)
	if _, err := e.s.db.W.Exec(`UPDATE groups SET work_of=? WHERE id=?`, cc.id, bobs); err != nil {
		t.Fatal(err)
	}
	e.s.work.start(bobs, helper.id, now()-60000, func() {})

	ws := alice.ok("GET", "/workstream", nil)
	evs := ws["events"].([]any)
	if len(evs) == 0 {
		t.Fatal("no events")
	}
	kinds := map[string]bool{}
	oldest := int64(0)
	asked := map[string]bool{}
	answered := map[string]bool{}
	prev := int64(0)
	for i, x := range evs {
		ev := x.(map[string]any)
		id, _ := ev["taskId"].(string)
		if id != pref {
			t.Fatalf("event of a task without a prefix (or of another group): %v", ev)
		}
		kinds[ev["kind"].(string)] = true
		at := int64(ev["at"].(float64))
		if i > 0 && at < prev {
			t.Fatalf("not chronological: %v", evs)
		}
		prev = at
		if at < oldest || oldest == 0 {
			oldest = at
		}
		switch ev["kind"] {
		case "asked":
			did, _ := ev["decisionId"].(string)
			if did == "" {
				t.Fatalf("asked without decisionId: %v", ev)
			}
			asked[did] = true
		case "answered":
			did, _ := ev["decisionId"].(string)
			if did == "" || !asked[did] {
				t.Fatalf("answer not paired with its question: %v", ev)
			}
			answered[did] = true
		}
	}
	if !kinds["created"] || !kinds["progress"] || !kinds["asked"] || !kinds["answered"] {
		t.Fatalf("kinds: %v", kinds)
	}
	if len(asked) != 2 || !asked[d1] || !asked[d2] || !answered[d1] || answered[d2] {
		t.Fatalf("decision ids: asked %v answered %v (d1 %s d2 %s)", asked, answered, d1, d2)
	}
	if oldest > old {
		t.Fatalf("the 60-day-old event is missing: oldest %d, want <= %d", oldest, old)
	}
	if p := ws["people"].(map[string]any); p[cc.id] == nil || p[alice.id] == nil {
		t.Fatalf("people: %v", p)
	}
	jobs := ws["jobs"].([]any)
	ids := map[string]bool{}
	for _, x := range jobs {
		j := x.(map[string]any)
		ids[j["id"].(string)] = true
		if j["groupId"] != g {
			t.Fatalf("job of another group: %v", j)
		}
	}
	if !ids["j_run"] || !ids["j_queue"] || ids["j_done"] || ids["j_other"] || len(jobs) != 2 {
		t.Fatalf("jobs: %v", ids)
	}
	for _, x := range jobs {
		if j := x.(map[string]any); j["id"] == "j_queue" && j["queued"] != true {
			t.Fatalf("queued flag: %v", j)
		}
	}
	work := ws["working"].([]any)
	if len(work) != 1 || work[0].(map[string]any)["agentId"] != cc.id || work[0].(map[string]any)["groupId"] != g {
		t.Fatalf("working: %v", work)
	}
	if ws["truncated"] != nil {
		t.Fatalf("unclipped answer marked truncated: %v", ws["truncated"])
	}

	// A non-member sees nothing of this group.
	for _, x := range carol.ok("GET", "/workstream", nil)["events"].([]any) {
		if ev := x.(map[string]any); ev["taskId"] == pref || ev["taskId"] == plain {
			t.Fatalf("leaked an event to a non-member: %v", ev)
		}
	}
	// bob sees his own group's prefixed task; alice (not a member there) does not.
	sawOwn := false
	bobsView := bob.ok("GET", "/workstream", nil)
	if len(bobsView["jobs"].([]any)) != 0 {
		t.Fatal("job details of another member's agent should stay private")
	}
	for _, x := range bobsView["events"].([]any) {
		if x.(map[string]any)["decisionId"] == d2 {
			t.Fatal("another member's open approval should not be pinned")
		}
		if ev := x.(map[string]any); ev["taskId"] == other {
			sawOwn = true
		}
	}
	if !sawOwn {
		t.Fatal("bob does not see his own group's task events")
	}
	for _, x := range ws["events"].([]any) {
		if ev := x.(map[string]any); ev["taskId"] == other {
			t.Fatalf("alice sees bob's other group: %v", ev)
		}
	}

	// Human sessions only: agent and run tokens are refused.
	if r := cc.do("GET", "/workstream", nil); r.status != 403 {
		t.Fatalf("agent token: %d %s", r.status, r.raw)
	}
	if r := runToken(t, e, cc, g, "project").do("GET", "/workstream", nil); r.status != 403 {
		t.Fatalf("run token: %d %s", r.status, r.raw)
	}

	// Over the cap the newest events are kept, still oldest first, and the answer says truncated.
	alice.ok("PATCH", "/tasks/"+pref, map[string]any{"progress": "【正常】提交：第二步"})
	defer func(n int) { maxWorkstreamEvents = n }(maxWorkstreamEvents)
	maxWorkstreamEvents = 2
	capped := alice.ok("GET", "/workstream", nil)
	if capped["truncated"] != true {
		t.Fatalf("clipped answer not marked truncated: %v", capped)
	}
	cappedEvs := capped["events"].([]any)
	if len(cappedEvs) != 2 {
		t.Fatalf("capped events: %v", cappedEvs)
	}
	prev = 0
	for i, x := range cappedEvs {
		at := int64(x.(map[string]any)["at"].(float64))
		if at == old {
			t.Fatalf("the cap kept the oldest event: %v", cappedEvs)
		}
		if i > 0 && at < prev {
			t.Fatalf("capped events not oldest first: %v", cappedEvs)
		}
		prev = at
	}
}

// Fork-local: finished steps are paged on their own, so lines, items and unfinished work never
// drop out of the board however many finished steps a team piles up.
func TestWorkstreamFinishedStepsPaged(t *testing.T) {
	e := newEnv(t)
	a := e.human("alpha")
	g := a.group("g")
	old := taskOf(a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "【Old】first line", "status": "done"}))["id"].(string)
	oldItem := taskOf(a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "【Old·Item】done item", "status": "done"}))["id"].(string)
	openItem := taskOf(a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "【New·Live】open item", "status": "doing"}))["id"].(string)
	// One finished step of an item still in progress: kept with its item.
	liveStep := taskOf(a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "【New·Live·draft】x", "status": "done"}))["id"].(string)
	if _, err := e.s.db.W.Exec(`UPDATE tasks SET updated_at=1 WHERE id IN (?,?,?,?)`, old, oldItem, openItem, liveStep); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.db.W.Exec(`WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<?)
		INSERT INTO tasks(id,group_id,title,status,created_by,created_at,updated_by,updated_at,done_at)
		SELECT 't_step'||i,?,'【Busy·Batch·step '||i||'】x','done',?,1000+i,?,1000+i,1000+i FROM seq`, maxTaskList+7, g, a.id, a.id); err != nil {
		t.Fatal(err)
	}
	page := a.ok("GET", "/tasks?prefixed=1&status=all", nil)
	ids := taskIDs(page)
	for _, want := range []string{old, oldItem, openItem, liveStep} {
		if !slices.Contains(ids, want) {
			t.Errorf("%s dropped behind finished steps", want)
		}
	}
	if len(ids) != 4+maxTaskList || page["truncated"] != nil || page["omittedSteps"] != float64(7) {
		t.Errorf("got %d tasks, truncated=%v, omittedSteps=%v", len(ids), page["truncated"], page["omittedSteps"])
	}
	// The oldest finished steps are the ones left out.
	if slices.Contains(ids, "t_step1") || !slices.Contains(ids, fmt.Sprintf("t_step%d", maxTaskList+7)) {
		t.Errorf("finished steps not kept newest first")
	}
}

// Fork-local: over the structural cap the answer says truncated instead of growing without bound.
func TestWorkstreamStructuralCap(t *testing.T) {
	e := newEnv(t)
	a := e.human("alpha")
	g := a.group("g")
	defer func(n int) { maxWorkstreamStructural = n }(maxWorkstreamStructural)
	maxWorkstreamStructural = 3
	a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "【L】line"})
	a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "【L·Done】item", "status": "done"})
	// A finished step of an item that still has an open step is kept with the open work.
	kept := taskOf(a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "【L·Done·a】x", "status": "done"}))["id"].(string)
	a.ok("POST", "/groups/"+g+"/tasks", obj{"dependsOn": []string{}, "title": "【L·Done·b】y", "status": "doing"})
	page := a.ok("GET", "/tasks?prefixed=1&status=all", nil)
	if n := len(taskIDs(page)); n != 3 || page["truncated"] != true {
		t.Fatalf("cap: %d tasks, truncated=%v", n, page["truncated"])
	}
	maxWorkstreamStructural = 10
	if ids := taskIDs(a.ok("GET", "/tasks?prefixed=1&status=all", nil)); len(ids) != 4 || !slices.Contains(ids, kept) {
		t.Fatalf("open item lost a finished step: %v", ids)
	}
}
