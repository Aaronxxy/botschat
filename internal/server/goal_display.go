package server

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

var goalTaskRef = regexp.MustCompile(`\bt_[a-z2-7]{16}\b`)

// Optional personal short titles. These never decide which tasks belong
// together. Read once at startup, never on a dashboard refresh.
func (s *Server) loadGoalLabels() {
	b, err := os.ReadFile(filepath.Join(s.cfg.Data, "workstream-labels.json"))
	if os.IsNotExist(err) {
		return
	}
	var labels map[string]map[string]string
	if err == nil {
		err = json.Unmarshal(b, &labels)
	}
	if err != nil {
		s.log.Warn("ignoring workstream-labels.json", "err", err)
		return
	}
	s.goalLabels = labels
}

// Ignore the routing line only if the task's project tag also appears
// in the human request. The rest of the brief must match in full.
type goalBrief struct{ name, instructions string }

func matchingBrief(name, body string) (goalBrief, bool) {
	header, rest, ok := strings.Cut(body, "\n")
	rest = strings.TrimSpace(rest)
	if !ok || name == "" || len(body) > 16384 || utf8.RuneCountInString(rest) < 96 ||
		!(strings.Contains(header, "【"+name+"】") || strings.Contains(header, "["+name+"]")) {
		return goalBrief{}, false
	}
	return goalBrief{name, rest}, true
}

// Display grouping is not task ancestry. Only compare active roots already
// visible to this viewer. Never follow an ID in a note to fetch another task.
// Keep each root's evidence, questions, read state and permissions separate.
func groupGoalSummaries(tx *sql.Tx, goals []*goalLine, viewer string, labels map[string]string) error {
	active := make(map[string]*goalLine)
	count := make(map[string]int)
	tag := make(map[string]string)
	chat := make(map[string]string)
	cross := make(map[string]bool)
	for _, g := range goals {
		if g.Seq > 0 && g.Status != "done" && !onHold(g.Tracking) {
			active[g.ID] = g
			count[g.GroupID]++
			if name, depth := workstreamPrefix(g.Title); depth == 1 {
				tag[g.ID] = name
				if previous := chat[name]; previous != "" && previous != g.GroupID {
					cross[name] = true
				}
				chat[name] = g.GroupID
			}
		}
	}
	var ids, candidates []string
	for id, g := range active {
		if cross[tag[id]] {
			candidates = append(candidates, id)
		}
		if count[g.GroupID] > 1 || cross[tag[id]] {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	// Only inspect the viewer's own source messages for matching tags across
	// chats. One indexed batch for at most maxGoalLines authorized roots.
	rows, err := tx.Query(`SELECT t.id,t.created_by,coalesce(t.lead_id,t.assignee_id,t.created_by),m.author_id,t.note,m.created_at,
		CASE WHEN m.author_id=?2 AND t.id IN (SELECT value FROM json_each(?3))
		 AND length(CAST(m.body AS BLOB))<=16384 THEN m.body ELSE '' END
		FROM json_each(?1) v CROSS JOIN tasks t ON t.id=v.value
		CROSS JOIN principals a ON a.id=t.created_by AND a.kind='agent'
		CROSS JOIN messages m ON m.group_id=t.group_id AND m.seq=t.source_seq
		ORDER BY m.created_at,t.created_at,t.id`, mustJSON(ids), viewer, mustJSON(candidates))
	if err != nil {
		return err
	}
	defer rows.Close()
	type request struct {
		gid string
		seq int64
	}
	type identity struct{ creator, responsible, author string }
	owners := make(map[string]identity)
	requests := make(map[request][]string)
	briefs := make(map[goalBrief][]string)
	sent := make(map[string]int64)
	refs := make(map[string]map[string]bool)
	for rows.Next() {
		var id, note, body string
		var at int64
		var owner identity
		if err := rows.Scan(&id, &owner.creator, &owner.responsible, &owner.author, &note, &at, &body); err != nil {
			return err
		}
		g := active[id]
		owners[id] = owner
		key := request{g.GroupID, g.Seq}
		requests[key] = append(requests[key], id)
		if brief, ok := matchingBrief(tag[id], body); ok {
			briefs[brief] = append(briefs[brief], id)
			sent[id] = at
		}
		for _, ref := range goalTaskRef.FindAllString(note, -1) {
			if other := active[ref]; other != nil && other.GroupID == g.GroupID && other.Seq != g.Seq {
				if refs[id] == nil {
					refs[id] = make(map[string]bool)
				}
				refs[id][ref] = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// One workstream, separate branches. Preserve the earliest root as a
	// stable selector when individual progress reports change the ordering.
	join := func(ids []string) {
		if len(ids) < 2 {
			return
		}
		var title string
		for _, id := range ids {
			if label := strings.TrimSpace(labels[id]); label != "" && utf8.RuneCountInString(label) <= 64 {
				title = label
				break
			}
			if name, _ := workstreamPrefix(active[id].Title); name != "" {
				if title != "" && title != name {
					title = active[ids[0]].Title
				} else {
					title = name
				}
			}
		}
		active[ids[0]].DisplayTitle = title
		for _, id := range ids[1:] {
			active[id].SharedWith = ids[0]
		}
	}
	// A single creator with multiple outcomes is ambiguous, so keep them separate.
	shared := make(map[string]bool)
	for _, ids := range requests {
		if len(ids) < 2 {
			continue
		}
		creators := make(map[string]bool)
		for _, id := range ids {
			shared[id] = true
			creators[owners[id].creator] = true
		}
		if len(creators) == len(ids) {
			join(ids)
		}
	}
	// Later requests can carry their own checkpoints. Require an unambiguous
	// two-way reference by the same parties. Never chain pairs through a hub.
	peer := make(map[string]string)
	for id, links := range refs {
		for other := range links {
			if shared[id] || shared[other] || owners[id] != owners[other] || !refs[other][id] {
				continue
			}
			if _, seen := peer[id]; seen {
				peer[id] = ""
				break
			}
			peer[id] = other
		}
	}
	for id, other := range peer {
		if other != "" && peer[other] == id && active[id].Seq > active[other].Seq {
			active[id].DisplayWith = other
		}
	}
	// A shared brief is stronger than a title match. Only combine separate
	// recipients in separate chats within two minutes of the FIRST send.
	// Never join a local follow-up as a second branch or chain clusters.
	for _, ids := range briefs {
		for len(ids) > 0 {
			n := 0
			groups, creators := map[string]bool{}, map[string]bool{}
			var roots []string
			for n < len(ids) && sent[ids[n]]-sent[ids[0]] <= 120000 {
				id := ids[n]
				n++
				if shared[id] || active[id].DisplayWith != "" {
					continue
				}
				roots = append(roots, id)
				groups[active[id].GroupID] = true
				creators[owners[id].creator] = true
			}
			if len(groups) == len(roots) && len(creators) == len(roots) {
				join(roots)
			}
			ids = ids[n:]
		}
	}
	return nil
}
