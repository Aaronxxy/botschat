package server

// Fork-local tests: the optional 【line·item·step】 title convention (workstream.go).

import (
	"fmt"
	"strings"
	"testing"
)

func TestWorkPrefixParse(t *testing.T) {
	long := strings.Repeat("长", workSegMax+1)
	cases := []struct {
		title string
		segs  []string
		rest  string
		ok    bool
	}{
		{"【N8优化】N8 策略优化", []string{"N8优化"}, "N8 策略优化", true},
		{"【N8优化·研究账本】给卡死的尝试留结算出口", []string{"N8优化", "研究账本"}, "给卡死的尝试留结算出口", true},
		{"【N8优化·研究账本·结算出口开发】…", []string{"N8优化", "研究账本", "结算出口开发"}, "…", true},
		// Every separator, padded segments, mixed separators.
		{"【 N8优化 / 研究账本 】做", []string{"N8优化", "研究账本"}, "做", true},
		{"【A・B｜C】x", []string{"A", "B", "C"}, "x", true},
		{"【A | B／C】x", []string{"A", "B", "C"}, "x", true},
		{"[Perf / cache-fix / review] ...", []string{"Perf", "cache-fix", "review"}, "...", true},
		{"[a · b · c] x", []string{"a", "b", "c"}, "x", true},
		{"[A]x", []string{"A"}, "x", true},
		{"【A】", []string{"A"}, "", true},
		{"【A】B】", []string{"A"}, "B】", true},
		// Not prefixes.
		{"【】x", nil, "【】x", false},
		{"[]x", nil, "[]x", false},
		{"【A·B·C·D】x", nil, "【A·B·C·D】x", false},
		{"【" + long + "】x", nil, "【" + long + "】x", false},
		{"【A]x", nil, "【A]x", false}, // brackets do not pair
		{"[A】x", nil, "[A】x", false}, // nor across shapes
		{"【A", nil, "【A", false},     // no closer
		{"## 派活 m1-abc", nil, "## 派活 m1-abc", false},
		{"写周报", nil, "写周报", false},
	}
	for _, c := range cases {
		segs, rest, ok := parseWorkPrefix(c.title)
		if ok != c.ok || rest != c.rest || fmt.Sprint(segs) != fmt.Sprint(c.segs) {
			t.Fatalf("%q -> %v %q %v, want %v %q %v", c.title, segs, rest, ok, c.segs, c.rest, c.ok)
		}
	}
}

func TestWorkPrefixNormalize(t *testing.T) {
	cases := []struct{ in, want string }{
		{"【N8优化】N8 策略优化", "【N8优化】N8 策略优化"},
		{"【 N8优化 · 研究账本 】 做 X", "【N8优化·研究账本】做 X"},
		{"【A / B | C】x", "【A·B·C】x"},
		// Square brackets stay as written (an ordinary title in many teams).
		{"[ a ・ b ]x", "[ a ・ b ]x"},
		{"[client/server] refactor", "[client/server] refactor"},
		{"[A] x", "[A] x"},
		{"[A]", "[A]"},
		{"【A】", "【A】"},
		// Untouched: not a prefix.
		{"普通标题", "普通标题"},
		{"【A·B·C·D】x", "【A·B·C·D】x"},
		{"[A】x", "[A】x"},
		{"## 派活 m1-abc", "## 派活 m1-abc"},
	}
	for _, c := range cases {
		if got := normalizeWorkPrefix(c.in); got != c.want {
			t.Fatalf("%q -> %q, want %q", c.in, got, c.want)
		}
	}
}

// A task_add / task_update title is normalised on the way in, and a missing line or item gets one
// line of advice after the usual result (the write itself always succeeds).
func TestWorkstreamHint(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.human("alice"), e.human("bob")
	g := alice.group("g", bob)
	cc := e.agent(alice, "CC", g)
	cmd := runToken(t, e, cc, g, "project")
	add := func(title string) string {
		t.Helper()
		res := callTool(t, e, cmd.token, "task_add", map[string]any{"title": title})
		if isErr(res) {
			t.Fatalf("task_add %q: %s", title, resultText(res))
		}
		return resultText(res)
	}

	// One segment, and a plain title: nothing to advise.
	if txt := add("【A】主线任务"); strings.Contains(txt, "提醒") {
		t.Fatalf("1-segment title hinted: %q", txt)
	}
	if txt := add("## 派活 m1-abc"); strings.Contains(txt, "提醒") {
		t.Fatalf("plain title hinted: %q", txt)
	}
	// The line does not exist yet: say so, and say there is none to reuse.
	txt := add("【N8优化 · 研究账本】给卡死的尝试留结算出口")
	if !strings.Contains(txt, "主线「N8优化」不存在") || !strings.Contains(txt, "已有主线：A。") {
		t.Fatalf("missing line hint: %q", txt)
	}
	// The title was normalised on the way in.
	var title string
	e.s.db.R.QueryRow(`SELECT title FROM tasks WHERE title LIKE '%研究账本%'`).Scan(&title)
	if title != "【N8优化·研究账本】给卡死的尝试留结算出口" {
		t.Fatalf("normalised title: %q", title)
	}
	// Add the line task: the existing lines are listed by name, and the 2-segment title passes.
	alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"title": "【Zz 别的主线】x"})
	txt = add("【N8优化】N8 策略优化")
	if strings.Contains(txt, "提醒") {
		t.Fatalf("line task hinted: %q", txt)
	}
	txt = add("【L2·研究账本】还在缺主线")
	if !strings.Contains(txt, "主线「L2」不存在") || !strings.Contains(txt, "已有主线：") ||
		!strings.Contains(txt, "N8优化") || !strings.Contains(txt, "Zz 别的主线") {
		t.Fatalf("existing lines: %q", txt)
	}
	// A 2-segment title under an existing line creates the item: no hint.
	if txt := add("【N8优化·待办清单】新事项"); strings.Contains(txt, "提醒") {
		t.Fatalf("new item hinted: %q", txt)
	}
	if txt := add("【N8优化·待办清单·第一步】做"); strings.Contains(txt, "提醒") {
		t.Fatalf("known line and item hinted: %q", txt)
	}
	// A step under an item the line does not have: name the items it does have.
	txt = add("【N8优化·没建的事项·第一步】做")
	if !strings.Contains(txt, "事项「没建的事项」不存在") || !strings.Contains(txt, "研究账本") || !strings.Contains(txt, "待办清单") {
		t.Fatalf("missing item hint: %q", txt)
	}

	// The hint only looks at the caller's team: bob's own group is not alice's.
	bobg := bob.group("bob 自己的群")
	bob.ok("POST", "/groups/"+bobg+"/tasks", map[string]any{"title": "【Bob 主线】x"})
	if txt := add("【Bob 主线·事项】y"); !strings.Contains(txt, "主线「Bob 主线」不存在") {
		t.Fatalf("hint leaked into another team: %q", txt)
	}

	// task_update: only a changed title gets the hint; an empty title changes nothing.
	id := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"title": "旧标题", "assigneeId": cc.id}))["id"].(string)
	res := callTool(t, e, cc.token, "task_update", map[string]any{"taskId": id, "status": "doing"})
	if txt := resultText(res); isErr(res) || strings.Contains(txt, "提醒") {
		t.Fatalf("status-only update: %q", txt)
	}
	res = callTool(t, e, cc.token, "task_update", map[string]any{"taskId": id, "title": "【New 主线·事项】改标题"})
	if txt := resultText(res); isErr(res) || !strings.Contains(txt, "主线「New 主线」不存在") {
		t.Fatalf("title update hint: %q", txt)
	}
	e.s.db.R.QueryRow(`SELECT title FROM tasks WHERE id=?`, id).Scan(&title)
	if title != "【New 主线·事项】改标题" {
		t.Fatalf("updated title: %q", title)
	}
	res = callTool(t, e, cc.token, "task_update", map[string]any{"taskId": id, "title": " [ a ・ b ] 改好了 "})
	if txt := resultText(res); isErr(res) || !strings.Contains(txt, "[ a ・ b ] 改好了") || !strings.Contains(txt, "主线「a」不存在") {
		t.Fatalf("square brackets: %q", txt)
	}
	if res := callTool(t, e, cc.token, "task_update", map[string]any{"taskId": id, "title": ""}); !isErr(res) || !strings.Contains(resultText(res), "没有要改的内容") {
		t.Fatalf("empty title: %v", res)
	}
	// A reviewer may not change the title of a task it only reviews (unchanged rule).
	bobTask := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"title": "bob 的活", "assigneeId": bob.id}))["id"].(string)
	if res := callTool(t, e, cc.token, "task_update", map[string]any{"taskId": bobTask, "title": "改别人的"}); !isErr(res) {
		t.Fatalf("agent changes another's title: %v", res)
	}
}

// A changed progress line lands on the timeline once; an unchanged or cleared one does not.
func TestTaskProgressEvents(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	g := alice.group("g")
	id := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"title": "【L·I·S】步骤"}))["id"].(string)
	count := func() int {
		var n int
		e.s.db.R.QueryRow(`SELECT COUNT(*) FROM task_events WHERE task_id=? AND kind='progress'`, id).Scan(&n)
		return n
	}
	detail := func() string {
		var d string
		e.s.db.R.QueryRow(`SELECT detail FROM task_events WHERE task_id=? AND kind='progress' ORDER BY at DESC LIMIT 1`, id).Scan(&d)
		return d
	}
	alice.ok("PATCH", "/tasks/"+id, map[string]any{"progress": "【正常】★提交：第一步"})
	if n := count(); n != 1 || detail() != "【正常】★提交：第一步" {
		t.Fatalf("first progress: %d %q", n, detail())
	}
	// Same text again: the row and its timestamp update, the timeline does not grow.
	alice.ok("PATCH", "/tasks/"+id, map[string]any{"progress": "【正常】★提交：第一步"})
	if n := count(); n != 1 {
		t.Fatalf("unchanged progress logged: %d", n)
	}
	// Cleared: no event either.
	alice.ok("PATCH", "/tasks/"+id, map[string]any{"progress": ""})
	if n := count(); n != 1 {
		t.Fatalf("cleared progress logged: %d", n)
	}
	alice.ok("PATCH", "/tasks/"+id, map[string]any{"progress": "【有风险】修复：第二步"})
	if n := count(); n != 2 || detail() != "【有风险】修复：第二步" {
		t.Fatalf("second progress: %d %q", n, detail())
	}
	// It shows on the timeline like any other task event, in the assignee's lane.
	var found bool
	for _, x := range alice.ok("GET", "/timeline?groupId="+g, nil)["events"].([]any) {
		if ev := x.(map[string]any); ev["kind"] == "progress" && ev["taskId"] == id && ev["detail"] == "【有风险】修复：第二步" {
			found = true
		}
	}
	if !found {
		t.Fatal("progress event missing from the timeline")
	}
}

// Decision timeline events carry the task they are about, so a page can tie a pending decision to
// its workstream task.
func TestTimelineDecisionTaskID(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	g := alice.group("g")
	cc := e.agent(alice, "CC", g)
	id := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"title": "高风险的一步", "risk": "high", "assigneeId": cc.id}))["id"].(string)
	d := cc.ok("POST", "/groups/"+g+"/decisions", map[string]any{"question": "批准合入吗", "options": []string{"批准", "不批准"}, "taskId": id})["decision"].(map[string]any)
	alice.ok("POST", "/decisions/"+d["id"].(string)+"/answer", map[string]any{"option": 0})
	asked, answered := false, false
	for _, x := range alice.ok("GET", "/timeline?groupId="+g, nil)["events"].([]any) {
		ev := x.(map[string]any)
		if ev["kind"] != "asked" && ev["kind"] != "answered" {
			continue
		}
		if ev["taskId"] != id {
			t.Fatalf("decision event without its task: %v", ev)
		}
		if ev["kind"] == "asked" {
			asked = true
		} else {
			answered = true
		}
	}
	if !asked || !answered {
		t.Fatalf("asked=%v answered=%v", asked, answered)
	}
}

// GET /tasks?prefixed=1 keeps only the tasks that carry a prefix; without it nothing changes.
func TestTasksPrefixedFilter(t *testing.T) {
	e := newEnv(t)
	alice := e.human("alice")
	g := alice.group("g")
	for _, title := range []string{"【A】主线", "[B · B2] 事项", "普通任务", "【A·B】事项"} {
		alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"title": title})
	}
	got := fmt.Sprint(taskIDs(alice.ok("GET", "/tasks?status=all&prefixed=1", nil)))
	if n := len(taskIDs(alice.ok("GET", "/tasks?status=all&prefixed=1", nil))); n != 3 {
		t.Fatalf("prefixed=1: %d %s", n, got)
	}
	for _, x := range alice.ok("GET", "/tasks?status=all&prefixed=1", nil)["tasks"].([]any) {
		if tk := x.(map[string]any); !strings.HasPrefix(tk["title"].(string), "【") && !strings.HasPrefix(tk["title"].(string), "[") {
			t.Fatalf("unprefixed task in the list: %v", tk["title"])
		}
	}
	if n := len(taskIDs(alice.ok("GET", "/tasks?status=all", nil))); n != 4 {
		t.Fatalf("without prefixed: %d", n)
	}
}

// GET /workstream: the whole history of the team's prefixed tasks (no day window), the approvals on
// them, and the running/queued background jobs — only in the caller's groups.
func TestWorkstreamEndpoint(t *testing.T) {
	e := newEnv(t)
	alice, bob, carol := e.human("alice"), e.human("bob"), e.human("carol")
	g := alice.group("g", bob)
	bobs := bob.group("bob 自己的群")
	carol.group("carol 的群")
	cc := e.agent(alice, "CC", g)

	pref := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"title": "【L·I·S】一步", "assigneeId": cc.id}))["id"].(string)
	plain := taskOf(alice.ok("POST", "/groups/"+g+"/tasks", map[string]any{"title": "普通任务", "assigneeId": cc.id}))["id"].(string)
	carols := taskOf(bob.ok("POST", "/groups/"+bobs+"/tasks", map[string]any{"title": "【B·I】别人的"}))

	alice.ok("PATCH", "/tasks/"+pref, map[string]any{"progress": "【正常】开工：第一步"})
	alice.ok("PATCH", "/tasks/"+plain, map[string]any{"progress": "【正常】开工：普通"})
	// The history has no day window: an event from 60 days ago still comes back.
	old := now() - 60*24*60*60*1000
	if _, err := e.s.db.W.Exec(`UPDATE task_events SET at=? WHERE task_id=? AND kind='progress'`, old, pref); err != nil {
		t.Fatal(err)
	}
	// An approval on the prefixed task: asked then answered, both with the task id.
	d := cc.ok("POST", "/groups/"+g+"/decisions", map[string]any{"question": "批准合入吗", "options": []string{"批准", "不批准"}, "taskId": pref})["decision"].(map[string]any)
	alice.ok("POST", "/decisions/"+d["id"].(string)+"/answer", map[string]any{"option": 0})
	// Jobs: one running, one queued in the group; a finished one and one in another group are left out.
	job := func(id, gid, status string, started int64, queued int) {
		if _, err := e.s.db.W.Exec(`INSERT INTO jobs(id,agent_id,group_id,label,commander,secret_hash,timeout_min,status,started_at,queued,wait_note)
			VALUES(?,?,?,?,0,x'00',60,?,?,?,'等机器空闲')`, id, cc.id, gid, "跑回测 "+id, status, started, queued); err != nil {
			t.Fatal(err)
		}
	}
	job("j_run", g, "running", now()-5*60000, 0)
	job("j_queue", g, "running", now()-60000, 1)
	job("j_done", g, "done", now()-60000, 0)
	job("j_other", bobs, "running", now()-60000, 0)
	// Working right now: the in-memory snapshot the group panel uses.
	e.s.work.start(g, cc.id, now()-60000, func() {})

	ws := alice.ok("GET", "/workstream", nil)
	evs := ws["events"].([]any)
	if len(evs) == 0 {
		t.Fatal("no events")
	}
	kinds := map[string]bool{}
	oldest := int64(0)
	for _, x := range evs {
		ev := x.(map[string]any)
		id, _ := ev["taskId"].(string)
		if id != pref {
			t.Fatalf("event of a task without a prefix (or of another group): %v", ev)
		}
		kinds[ev["kind"].(string)] = true
		if at := ev["at"].(float64); int64(at) < oldest || oldest == 0 {
			oldest = int64(at)
		}
	}
	if !kinds["created"] || !kinds["progress"] || !kinds["asked"] || !kinds["answered"] {
		t.Fatalf("kinds: %v", kinds)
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

	// A non-member sees nothing of this group.
	for _, x := range carol.ok("GET", "/workstream", nil)["events"].([]any) {
		if ev := x.(map[string]any); ev["taskId"] == pref || ev["taskId"] == plain {
			t.Fatalf("leaked an event to a non-member: %v", ev)
		}
	}
	// bob does see his own group's prefixed task, alice does not.
	sawOwn := false
	for _, x := range bob.ok("GET", "/workstream", nil)["events"].([]any) {
		if ev := x.(map[string]any); ev["taskId"] == carols["id"] {
			sawOwn = true
		}
	}
	if !sawOwn {
		t.Fatal("bob does not see his own group's task events")
	}
	for _, x := range ws["events"].([]any) {
		if ev := x.(map[string]any); ev["taskId"] == carols["id"] {
			t.Fatalf("alice sees bob's other group: %v", ev)
		}
	}

	// Over the cap the newest events are kept (the 60-day-old one falls off first), oldest first.
	alice.ok("PATCH", "/tasks/"+pref, map[string]any{"progress": "【正常】提交：第二步"})
	defer func(n int) { maxWorkstreamEvents = n }(maxWorkstreamEvents)
	maxWorkstreamEvents = 2
	var taskEvs []map[string]any
	for _, x := range alice.ok("GET", "/workstream", nil)["events"].([]any) {
		if ev := x.(map[string]any); ev["kind"] != "asked" && ev["kind"] != "answered" {
			taskEvs = append(taskEvs, ev)
		}
	}
	if len(taskEvs) != 2 {
		t.Fatalf("capped events: %v", taskEvs)
	}
	for i, ev := range taskEvs {
		if int64(ev["at"].(float64)) == old {
			t.Fatalf("the cap dropped new events and kept the oldest: %v", taskEvs)
		}
		if i > 0 && ev["at"].(float64) < taskEvs[i-1]["at"].(float64) {
			t.Fatalf("not oldest first: %v", taskEvs)
		}
	}
}
