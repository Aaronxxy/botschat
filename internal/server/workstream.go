package server

// Workstreams view (read-only): one request returns the recent event history of the caller's
// title-prefixed tasks, the approvals linked to them, the background jobs running or waiting in the
// caller's groups, and who is working right now.
//
// The page groups tasks by the optional 【line·item·step】 / [line · item · step] title prefix. The
// prefix is only a convention of the titles: nothing here rewrites a title, and a task without a
// prefix is simply not part of the view.
//
// Visibility is membership only. The route is for a person's session; agent and run tokens are
// refused. A person sees exactly the groups they are a member of — owning an agent or a group does
// not widen that — and every query below (task events, decisions, jobs, working) is filtered by
// those groups.

import (
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

var (
	// maxWorkstreamEvents bounds one answer to the newest events; older ones are dropped and the
	// answer says truncated:true. A var so a test can lower it.
	maxWorkstreamEvents = 20000
	// maxWorkstreamJobs bounds the jobs listed (running or queued ones of the caller's groups).
	maxWorkstreamJobs = 200
	// maxWorkstreamStructural bounds the lines, items and unfinished steps of the prefixed task
	// list (fork-local); finished steps are paged separately by maxTaskList.
	maxWorkstreamStructural = 3000
)

// prefixedTitleCond and prefixedEventTitleCond match a title that starts with the optional
// 【line·item·step】 / [line · item · step] prefix. The second one falls back to the title stored on
// the event when the task is gone: a deleted task keeps its last title on its events.
const (
	prefixedTitleCond      = `(substr(t.title,1,1)='【' OR substr(t.title,1,1)='[')`
	prefixedEventTitleCond = `(substr(COALESCE(t.title,e.title),1,1)='【' OR substr(COALESCE(t.title,e.title),1,1)='[')`
)

// Match parsePrefix in the web view, including its trimming of empty segments.
func workstreamPrefix(title string) (line string, depth int) {
	close := "】"
	if strings.HasPrefix(title, "[") {
		close = "]"
	} else if !strings.HasPrefix(title, "【") {
		return "", 0
	}
	_, size := utf8.DecodeRuneInString(title)
	name, _, ok := strings.Cut(title[size:], close)
	if !ok || strings.ContainsAny(name, "【】[]") {
		return "", 0
	}
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("·・|｜/／", r) }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if depth == 3 || utf8.RuneCountInString(part) > 32 {
			return "", 0
		}
		if depth == 0 {
			line = part
		}
		depth++
	}
	return line, depth
}

// workstreamItemKey is "line\x00item" of a 2- or 3-segment prefix, as parsePrefix splits it.
func workstreamItemKey(title string) string {
	close := "】"
	if strings.HasPrefix(title, "[") {
		close = "]"
	}
	_, size := utf8.DecodeRuneInString(title)
	name, _, _ := strings.Cut(title[size:], close)
	var segs []string
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("·・|｜/／", r) }) {
		if part = strings.TrimSpace(part); part != "" {
			segs = append(segs, part)
		}
	}
	if len(segs) < 2 {
		return ""
	}
	return segs[0] + "\x00" + segs[1]
}

// A single square tag is a parent only if the caller can see a child. Never use a
// private group (or another group under a run token) to classify an ordinary tag.
func workstreamParents(tx *sql.Tx, a *actor) (map[string]bool, error) {
	query := `SELECT t.title FROM tasks t WHERE t.group_id IN (` + workstreamGroups + `) AND ` + prefixedTitleCond + ` AND t.title GLOB '*[·・|｜/／]*'`
	args := []any{a.ID}
	if a.TokenKind == "run" {
		query += ` AND t.group_id=?`
		args = append(args, a.RunLabel)
	}
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	parents := map[string]bool{}
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return nil, err
		}
		if name, depth := workstreamPrefix(title); depth > 1 {
			parents[name] = true
		}
	}
	return parents, rows.Err()
}

func logWorkstreamProgress(tx *sql.Tx, a *actor, t *taskRow) error {
	// Record reports on requested outcomes regardless of title. Reuse
	// migration 52's indexed predicate for this one task, in the same write.
	var tracked, candidate bool
	if err := tx.QueryRow(`SELECT
		EXISTS(SELECT 1 FROM task_checkpoints WHERE task_id=?1 UNION ALL SELECT 1 FROM task_parents WHERE task_id=?1),
		EXISTS(SELECT 1 FROM goal_candidates WHERE id=?1)`, t.ID).Scan(&tracked, &candidate); err != nil {
		return err
	}
	if tracked || candidate {
		if err := logTaskEvent(tx, t, a.ID, "progress", t.Progress); err != nil {
			return err
		}
		if candidate {
			_, err := tx.Exec(`INSERT INTO task_checkpoints(task_id,group_id,changed_at)
				SELECT id,group_id,progress_at FROM sustained_goals WHERE id=?`, t.ID)
			return err
		}
		return nil
	}
	name, depth := workstreamPrefix(t.Title)
	if depth == 0 {
		return nil
	}
	if depth == 1 && strings.HasPrefix(t.Title, "[") {
		parents, err := workstreamParents(tx, a)
		if err != nil || !parents[name] {
			return err
		}
	}
	return logTaskEvent(tx, t, a.ID, "progress", t.Progress)
}

// Filter before the cap. Read just IDs and titles until the page fills, not hundreds
// of unrelated notes, member names and other task details for ordinary issue tags.
func (s *Server) listWorkstreamTasks(c *ctx, conds []string, args []any) (any, error) {
	tx, err := s.db.R.BeginTx(c.r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	gids, err := scanStrings(tx.Query(workstreamGroups, c.a.ID))
	if err != nil {
		return nil, err
	}
	parents, err := workstreamParents(tx, c.a)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(`SELECT t.id,t.title,t.status FROM tasks t WHERE `+strings.Join(conds, " AND ")+` AND `+prefixedTitleCond+taskOrder, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// Fork-local: lines, items, unfinished steps and every step of an item still in progress always
	// come back (up to a generous cap), so an old line never drops out of the board; other finished
	// steps fill a page of their own, newest first, and the answer says how many were left out.
	type row struct{ id, title, status, item string }
	var list []row
	open := map[string]bool{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.title, &r.status); err != nil {
			return nil, err
		}
		name, depth := workstreamPrefix(r.title)
		if depth == 0 || (depth == 1 && strings.HasPrefix(r.title, "[") && !parents[name]) {
			continue
		}
		if depth == 3 && r.status == "done" {
			r.item = workstreamItemKey(r.title)
		} else if depth > 1 && r.status != "done" {
			open[workstreamItemKey(r.title)] = true
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var ids []any
	structural, doneSteps, omitted := 0, 0, 0
	res := obj{"tasks": []obj{}}
	for _, r := range list {
		if r.item != "" && !open[r.item] {
			if doneSteps == maxTaskList {
				omitted++
				continue
			}
			doneSteps++
		} else {
			if structural == maxWorkstreamStructural {
				res["truncated"] = true
				continue
			}
			structural++
		}
		ids = append(ids, r.id)
	}
	if omitted > 0 {
		res["omittedSteps"] = omitted
	}
	rows.Close()
	if len(ids) > 0 {
		in := strings.Repeat("?,", len(ids)-1) + "?"
		ts, err := scanTasks(tx.Query(taskSelect+` WHERE coalesce(sl.archived,0)=0 AND t.id IN (`+in+`)`+taskOrder, ids...))
		if err != nil {
			return nil, err
		}
		res["tasks"] = s.tasksJSON(tx, c.a.ID, ts)
	}
	if err := s.finishWorkstreamRead(tx, c.a.ID, gids); err != nil {
		return nil, err
	}
	return res, nil
}

// wsEvent is one row of the answer while it is being ordered: the timeline fields (reused, so the
// two pages agree on what an event is), a stable tie-break, and the decision the row belongs to
// when it is an approval.
type wsEvent struct {
	tlEvent
	ord        string
	decisionID string
}

// json renders the event as the page expects it. No day bucket: the workstream has no day window.
func (e wsEvent) json() obj {
	o := obj{"at": e.At, "kind": e.Kind, "groupId": e.GroupID, "taskId": e.TaskID, "title": e.Title, "actorId": e.Actor, "laneId": e.Lane}
	if e.Status != "" {
		o["status"] = e.Status
	}
	if e.Detail != "" {
		o["detail"] = e.Detail
	}
	if e.Seq > 0 {
		o["seq"] = e.Seq
	}
	if e.decisionID != "" {
		o["decisionId"] = e.decisionID
	}
	return o
}

// GET /workstream
func (s *Server) getWorkstream(c *ctx) (any, error) {
	// The view reads a person's own groups; agent and run tokens have no business here.
	if !c.a.isHuman() || c.a.TokenKind != "session" {
		return nil, errForbidden()
	}
	return s.readWorkstream(c, s.work.list)
}

const workstreamGroups = `SELECT group_id FROM members WHERE principal_id=? ORDER BY group_id`

// Release the snapshot before rechecking membership: a query inside the transaction would
// still see revoked grants, and a second connection can deadlock a saturated reader pool.
func (s *Server) finishWorkstreamRead(tx *sql.Tx, viewer string, gids []string) error {
	if err := tx.Commit(); err != nil {
		return err
	}
	current, err := scanStrings(s.db.R.Query(workstreamGroups, viewer))
	if err != nil {
		return err
	}
	if !slices.Equal(gids, current) {
		return errForbidden()
	}
	return nil
}

func (s *Server) readWorkstream(c *ctx, listWorking func(string) []obj) (any, error) {
	tx, err := s.db.R.BeginTx(c.r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	gids, err := scanStrings(tx.Query(workstreamGroups, c.a.ID))
	if err != nil {
		return nil, err
	}
	evs := []wsEvent{}
	jobs := []obj{}
	jobsClipped := false
	working := []obj{}
	peopleIDs := map[string]bool{} // named after every cursor is closed (read-pool deadlock, v1.0.3)
	if len(gids) > 0 {
		in := "(" + strings.TrimSuffix(strings.Repeat("?,", len(gids)), ",") + ")"
		args := func(extra ...any) []any {
			a := make([]any, 0, len(gids)+len(extra))
			for _, g := range gids {
				a = append(a, g)
			}
			return append(a, extra...)
		}
		// One extra row per query says whether older rows were clipped; the merge below then keeps
		// the newest maxWorkstreamEvents events overall.
		limit := maxWorkstreamEvents + 1
		if limit < 1 {
			limit = 1
		}
		// Task events of prefixed tasks, newest first.
		rows, err := tx.Query(`SELECT e.id,e.task_id,e.group_id,e.at,e.actor_id,e.kind,e.status,e.assignee_id,e.title,e.detail,COALESCE(t.source_seq,0)
			FROM task_events e LEFT JOIN tasks t ON t.id=e.task_id
			WHERE e.group_id IN `+in+` AND `+prefixedEventTitleCond+`
			ORDER BY e.at DESC, e.id DESC LIMIT ?`, args(limit)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, seq int64
			var e tlEvent
			if err := rows.Scan(&id, &e.TaskID, &e.GroupID, &e.At, &e.Actor, &e.Kind, &e.Status, &e.Lane, &e.Title, &e.Detail, &seq); err != nil {
				rows.Close()
				return nil, err
			}
			e.Seq = seq
			if e.Lane == "" {
				e.Lane = e.Actor
			}
			evs = append(evs, wsEvent{tlEvent: e, ord: fmt.Sprintf("e%020d", id)})
			peopleIDs[e.Actor], peopleIDs[e.Lane] = true, true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		// Approvals asked on those tasks: the same asked / answered events the timeline shows. Only
		// the question and the chosen answer are copied, never the options or the settings a
		// decision may carry.
		rows, err = tx.Query(`SELECT d.id,d.group_id,d.seq,d.agent_id,d.question,COALESCE(d.answer,''),COALESCE(d.answered_by,''),COALESCE(d.answer_seq,0),d.created_at,COALESCE(d.answered_at,0),d.task_id
			FROM decisions d JOIN tasks t ON t.id=d.task_id AND t.group_id=d.group_id
			WHERE d.group_id IN `+in+` AND `+prefixedTitleCond+`
			AND (d.status='answered' OR (d.status='open' AND d.ask_to=?))
			ORDER BY MAX(d.created_at,COALESCE(d.answered_at,0)) DESC, d.id DESC LIMIT ?`, args(c.a.ID, limit)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var decisionID, gid, agent, q, ans, by, task string
			var seq, aseq, created, answered int64
			if err := rows.Scan(&decisionID, &gid, &seq, &agent, &q, &ans, &by, &aseq, &created, &answered, &task); err != nil {
				rows.Close()
				return nil, err
			}
			title := truncRunes(q, 120)
			asked := tlEvent{At: created, Kind: "asked", GroupID: gid, TaskID: task, Title: title, Actor: agent, Lane: agent, Seq: seq}
			evs = append(evs, wsEvent{tlEvent: asked, ord: "d" + decisionID + ":a", decisionID: decisionID})
			peopleIDs[agent] = true
			if answered != 0 && by != "" {
				done := tlEvent{At: answered, Kind: "answered", GroupID: gid, TaskID: task, Title: title, Detail: ans, Actor: by, Lane: agent, Seq: aseq}
				evs = append(evs, wsEvent{tlEvent: done, ord: "d" + decisionID + ":b", decisionID: decisionID})
				peopleIDs[by], peopleIDs[agent] = true, true
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		// As on the agent overview, job labels and queue details are for the owner only.
		rows, err = tx.Query(`SELECT j.id,j.agent_id,j.group_id,j.label,j.started_at,j.queued,COALESCE(j.wait_note,'')
			FROM jobs j JOIN principals p ON p.id=j.agent_id
			WHERE j.group_id IN `+in+` AND j.status='running' AND p.owner_id=?
			ORDER BY j.queued DESC, j.started_at, j.id LIMIT ?`, args(c.a.ID, maxWorkstreamJobs+1)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			if len(jobs) == maxWorkstreamJobs {
				jobsClipped = true
				break
			}
			var id, agent, gid, label, wait string
			var started int64
			var queued int
			if err := rows.Scan(&id, &agent, &gid, &label, &started, &queued, &wait); err != nil {
				rows.Close()
				return nil, err
			}
			jobs = append(jobs, obj{"id": id, "agentId": agent, "groupId": gid, "label": label, "startedAt": started, "queued": queued != 0, "wait": wait})
			peopleIDs[agent] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		for _, g := range gids {
			// workingList also includes helpers from other workspaces.
			for _, w := range listWorking(g) {
				w["groupId"] = g
				working = append(working, w)
				if id, _ := w["agentId"].(string); id != "" {
					peopleIDs[id] = true
				}
			}
		}
	}
	people := map[string]obj{}
	for id := range peopleIDs {
		if id == "" {
			continue
		}
		var name, kind string
		if err := tx.QueryRow(`SELECT display_name,kind FROM principals WHERE id=?`, id).Scan(&name, &kind); err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		people[id] = obj{"id": id, "name": name, "kind": kind}
	}
	// Oldest first, with a stable tie-break for rows logged in the same millisecond.
	sort.SliceStable(evs, func(i, j int) bool {
		if evs[i].At != evs[j].At {
			return evs[i].At < evs[j].At
		}
		return evs[i].ord < evs[j].ord
	})
	truncated := len(evs) > maxWorkstreamEvents
	if truncated {
		evs = evs[len(evs)-maxWorkstreamEvents:]
	}
	out := make([]obj, 0, len(evs))
	for _, e := range evs {
		out = append(out, e.json())
	}
	res := obj{"events": out, "people": people, "jobs": jobs, "working": working}
	// Opt in to the board in the same membership-checked snapshot. The ordinary
	// task list is capped at 500 and would crowd older workstreams out.
	if c.r.URL.Query().Get("tasks") == "1" {
		const limit = 2000
		ts, err := scanTasks(tx.Query(taskSelect+` WHERE coalesce(sl.archived,0)=0 AND t.group_id IN (`+workstreamGroups+`)`+taskOrder+` LIMIT ?`, c.a.ID, limit+1))
		if err != nil {
			return nil, err
		}
		if len(ts) > limit {
			ts = ts[:limit]
			truncated = true
		}
		res["tasks"] = s.tasksJSON(tx, c.a.ID, ts)
	}
	if truncated || jobsClipped {
		res["truncated"] = true
	}
	if err := s.finishWorkstreamRead(tx, c.a.ID, gids); err != nil {
		return nil, err
	}
	return res, nil
}
