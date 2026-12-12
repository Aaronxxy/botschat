package server

// Fork-local file (kept out of upstream's task code so the change stays easy to carry up): tasks
// may be organised with an optional title prefix 【line·item·step】 / [line · item · step]. One
// segment is a workstream (a main line of work), two segments a work item under it, three a step
// of that item. Nothing here is team-specific: the platform only knows the shapes, the pages group
// by them, and a title without a valid prefix is left exactly as written.
//
// Besides normalising the prefix into one canonical form, this file only *advises*: when an agent
// files a task under a line (or item) that the team does not have yet, the tool result gets one
// line saying so and naming the existing ones. The write always succeeds — hints never reject.

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	workSegMax      = 32  // a segment longer than this means "not a prefix", not an error
	workSegsMax     = 3   // line · item · step
	workHintNames   = 10  // names listed in a hint
	workHintScanMax = 500 // titles read to build a hint
)

// workSeps are the separators allowed between the segments of a prefix.
var workSeps = []rune{'·', '・', '|', '｜', '/', '／'}

func isWorkSep(r rune) bool {
	for _, x := range workSeps {
		if r == x {
			return true
		}
	}
	return false
}

var workBrackets = "【】[]"

// parseWorkPrefix splits an optional 【a·b】 / [a · b] prefix off a task title. ok is false for
// every title that is not such a prefix: no bracket, unpaired brackets, no segment, more than three
// segments, a segment over workSegMax characters. rest is the title without the prefix.
func parseWorkPrefix(title string) (segs []string, rest string, ok bool) {
	r := []rune(title)
	if len(r) < 3 {
		return nil, title, false
	}
	var close rune
	switch r[0] {
	case '【':
		close = '】'
	case '[':
		close = ']'
	default:
		return nil, title, false
	}
	end := -1
	for i := 1; i < len(r); i++ {
		if r[i] == close {
			end = i
			break
		}
		// Another bracket before the closer means the pair does not match.
		if strings.ContainsRune(workBrackets, r[i]) {
			return nil, title, false
		}
	}
	if end < 0 {
		return nil, title, false
	}
	segs = splitWorkSegs(string(r[1:end]))
	if len(segs) == 0 || len(segs) > workSegsMax {
		return nil, title, false
	}
	for _, s := range segs {
		if utf8.RuneCountInString(s) > workSegMax {
			return nil, title, false
		}
	}
	return segs, strings.TrimSpace(string(r[end+1:])), true
}

// splitWorkSegs splits on the separators, trims each part and drops the empty ones.
func splitWorkSegs(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, isWorkSep) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// workName joins segments in the canonical form (·, no spaces).
func workName(segs ...string) string { return strings.Join(segs, "·") }

// normalizeWorkPrefix rewrites a valid 【a · b】 prefix into its canonical form 【a·b】rest, so the
// names agents type with stray spaces or other separators still match. Square-bracket titles are
// left exactly as written: "[client/server] refactor" is an ordinary title in many teams, and the
// pages parse [a / b] prefixes as they are. Titles without a prefix come back unchanged.
func normalizeWorkPrefix(title string) string {
	if !strings.HasPrefix(title, "【") {
		return title
	}
	segs, rest, ok := parseWorkPrefix(title)
	if !ok {
		return title
	}
	return "【" + workName(segs...) + "】" + rest
}

// workstreamHint returns one line of advice when title names a line (or item) the caller's team
// does not have yet, and "" otherwise. The team is the caller's owner (the caller itself, for a
// person): every task in every group that person is a member of. Only advice: the write is kept.
func (s *Server) workstreamHint(a *actor, title string) string {
	segs, _, ok := parseWorkPrefix(title)
	if !ok || len(segs) < 2 {
		return ""
	}
	owner := a.OwnerID
	if owner == "" {
		owner = a.ID
	}
	rows, err := s.db.R.Query(`SELECT t.title FROM tasks t
		WHERE t.group_id IN (SELECT group_id FROM members WHERE principal_id=?)
		AND (substr(t.title,1,1)='【' OR substr(t.title,1,1)='[')
		ORDER BY t.updated_at DESC, t.id LIMIT ?`, owner, workHintScanMax)
	if err != nil {
		return ""
	}
	defer rows.Close()
	var lines, items []string
	seenLine, seenItem := map[string]bool{}, map[string]bool{}
	hasLine, hasItem := false, false
	for rows.Next() {
		var t string
		if rows.Scan(&t) != nil {
			continue
		}
		ps, _, ok := parseWorkPrefix(t)
		if !ok {
			continue
		}
		switch len(ps) {
		case 1:
			if !seenLine[ps[0]] {
				seenLine[ps[0]] = true
				lines = append(lines, ps[0])
			}
			if ps[0] == segs[0] {
				hasLine = true
			}
		case 2:
			if ps[0] != segs[0] || seenItem[ps[1]] {
				continue
			}
			seenItem[ps[1]] = true
			items = append(items, ps[1])
			if len(segs) > 2 && ps[1] == segs[1] {
				hasItem = true
			}
		}
	}
	if !hasLine {
		return s.ta(a, "提醒（只提醒，任务已经建好）：标题里的主线「%s」不存在，你的团队里还没有以「%s」开头的主线任务。已有主线：%s。建议改用已有名字，或者先建一个主线任务。",
			segs[0], segs[0], s.workNameList(a, lines))
	}
	if len(segs) == 3 && !hasItem {
		return s.ta(a, "提醒（只提醒，任务已经建好）：标题里的事项「%s」不存在，主线「%s」下还没有这个事项。这条主线下已有事项：%s。建议改用已有名字，或者先建一个事项任务。",
			segs[1], segs[0], s.workNameList(a, items))
	}
	return ""
}

// workNameList renders up to workHintNames names for a hint ("暂无" when there is none yet).
func (s *Server) workNameList(a *actor, names []string) string {
	if len(names) == 0 {
		return s.ta(a, "暂无")
	}
	if len(names) > workHintNames {
		names = names[:workHintNames]
	}
	return strings.Join(names, s.ta(a, "、"))
}

// withWorkstreamHint appends the prefix advice to a tool result, on its own line.
func (s *Server) withWorkstreamHint(a *actor, text, title string) string {
	if h := s.workstreamHint(a, title); h != "" {
		return text + "\n" + h
	}
	return text
}

// ---- GET /workstream ----

// maxWorkstreamEvents caps one answer of the whole history of a team's prefixed tasks; the
// newest are kept and older events fall off first (read newest first, sorted back at the end).
var maxWorkstreamEvents = 20000 // a var so a test can lower it

// getWorkstream is the workstreams page's one request: the full event history of the caller's
// prefixed tasks (no day window), the approvals on them, the running and queued background jobs,
// and who is working right now. Fork-local, read-only.
func (s *Server) getWorkstream(c *ctx) (any, error) {
	gids, err := s.callerGroups(c.a)
	if err != nil {
		return nil, err
	}
	evs := []obj{}
	people := map[string]obj{}
	jobs := []obj{}
	working := []obj{}
	if len(gids) > 0 {
		in := "(" + strings.TrimSuffix(strings.Repeat("?,", len(gids)), ",") + ")"
		args := make([]any, 0, len(gids))
		for _, g := range gids {
			args = append(args, g)
		}
		// Tasks spelled with the optional 【line·item】 / [line / item] prefix, now or when the event
		// was logged (a deleted task keeps its last title on the event).
		const prefixed = `(substr(COALESCE(t.title,e.title),1,1)='【' OR substr(COALESCE(t.title,e.title),1,1)='[')`
		var actors []string
		rows, err := s.db.R.Query(`SELECT e.task_id,e.group_id,e.at,e.actor_id,e.kind,e.status,e.assignee_id,e.title,e.detail,COALESCE(t.source_seq,0)
			FROM task_events e LEFT JOIN tasks t ON t.id=e.task_id
			WHERE e.group_id IN `+in+` AND `+prefixed+`
			ORDER BY e.at DESC, e.id DESC LIMIT `+strconv.Itoa(maxWorkstreamEvents), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var taskID, gid, actor, kind, status, assignee, title, detail string
			var at, seq int64
			if err := rows.Scan(&taskID, &gid, &at, &actor, &kind, &status, &assignee, &title, &detail, &seq); err != nil {
				rows.Close()
				return nil, err
			}
			lane := assignee
			if lane == "" {
				lane = actor
			}
			o := obj{"at": at, "kind": kind, "groupId": gid, "taskId": taskID, "title": title, "actorId": actor, "laneId": lane}
			if status != "" {
				o["status"] = status
			}
			if detail != "" {
				o["detail"] = detail
			}
			if seq > 0 {
				o["seq"] = seq
			}
			evs = append(evs, o)
			actors = append(actors, actor, lane)
		}
		rows.Close()
		// Approvals asked on those tasks: the same asked / answered events the timeline shows.
		rows, err = s.db.R.Query(`SELECT d.group_id,d.seq,d.agent_id,d.question,COALESCE(d.answer,''),COALESCE(d.answered_by,''),COALESCE(d.answer_seq,0),d.created_at,COALESCE(d.answered_at,0),d.task_id
			FROM decisions d JOIN tasks t ON t.id=d.task_id
			WHERE d.group_id IN `+in+` AND (substr(t.title,1,1)='【' OR substr(t.title,1,1)='[')`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var gid, agent, q, ans, by, task string
			var seq, aseq, created, answered int64
			if err := rows.Scan(&gid, &seq, &agent, &q, &ans, &by, &aseq, &created, &answered, &task); err != nil {
				rows.Close()
				return nil, err
			}
			evs = append(evs, obj{"at": created, "kind": "asked", "groupId": gid, "taskId": task, "title": truncRunes(q, 120), "actorId": agent, "laneId": agent, "seq": seq})
			actors = append(actors, agent)
			if answered != 0 && by != "" {
				o := obj{"at": answered, "kind": "answered", "groupId": gid, "taskId": task, "title": truncRunes(q, 120), "actorId": by, "laneId": agent, "seq": aseq}
				if ans != "" {
					o["detail"] = ans
				}
				evs = append(evs, o)
				actors = append(actors, by, agent)
			}
		}
		rows.Close()
		// Background jobs: running now, or still queued on the machine.
		rows, err = s.db.R.Query(`SELECT j.id,j.agent_id,j.group_id,j.label,j.started_at,j.queued,COALESCE(j.wait_note,'')
			FROM jobs j WHERE j.group_id IN `+in+` AND j.status='running' ORDER BY j.queued DESC, j.started_at, j.id`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, agent, gid, label, wait string
			var started int64
			var queued int
			if err := rows.Scan(&id, &agent, &gid, &label, &started, &queued, &wait); err != nil {
				rows.Close()
				return nil, err
			}
			jobs = append(jobs, obj{"id": id, "agentId": agent, "groupId": gid, "label": label, "startedAt": started, "queued": queued != 0, "wait": wait})
			actors = append(actors, agent)
		}
		rows.Close()
		for _, g := range gids {
			for _, w := range s.workingList(g) {
				w["groupId"] = g
				working = append(working, w)
			}
		}
		// Names last, once every cursor is closed (read-pool deadlock, v1.0.3).
		for _, id := range actors {
			if id == "" || people[id] != nil {
				continue
			}
			var name, kind string
			s.db.R.QueryRow(`SELECT display_name,kind FROM principals WHERE id=?`, id).Scan(&name, &kind)
			people[id] = obj{"id": id, "name": name, "kind": kind}
		}
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i]["at"].(int64) < evs[j]["at"].(int64) })
	return obj{"events": evs, "people": people, "jobs": jobs, "working": working}, nil
}

// callerGroups is the set of groups the caller may read tasks of: its run group for a run token,
// every group it is a member of otherwise.
func (s *Server) callerGroups(a *actor) ([]string, error) {
	if a.TokenKind == "run" {
		if a.RunLabel == "" {
			return nil, nil
		}
		return []string{a.RunLabel}, nil
	}
	return scanStrings(s.db.R.Query(`SELECT group_id FROM members WHERE principal_id=?`, a.ID))
}
