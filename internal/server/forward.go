package server

import (
	"encoding/json"
	"net/http"
	"strings"
)

// v1.5.0 forwarding: selected messages of one group are copied into another group as one
// chat-history card. The card is a text message whose meta holds a snapshot of the messages
// (author, time, text, files); its body is the forwarder's note, the only part that @s or wakes.
// Forwarded text never commands: listeners show it as material, and the snapshot carries no
// commander flags. Attachments of the snapshot may be opened by members of the target group.

const (
	maxForwardItems = 50
	maxForwardBytes = 256 << 10
)

type forwardReq struct {
	FromGroupID string  `json:"fromGroupId"`
	ToGroupID   string  `json:"toGroupId"`
	Seqs        []int64 `json:"seqs"`
	Text        string  `json:"text"`
	OpKey       string  `json:"opKey"`
}

func (s *Server) postForward(c *ctx) (any, error) {
	var req forwardReq
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	return s.forward(c.a, c.r, req)
}

// forward checks the request, builds the snapshot and posts the card through postMessage.
func (s *Server) forward(a *actor, r *http.Request, req forwardReq) (obj, error) {
	from, to := strings.TrimSpace(req.FromGroupID), strings.TrimSpace(req.ToGroupID)
	if from == "" || to == "" {
		return nil, badRequest("fromGroupId 和 toGroupId 都要填")
	}
	if a.isAgent() {
		if err := opsAllowed(a); err != nil {
			return nil, err
		}
	}
	if _, err := s.role(s.db.R, a, from); err != nil {
		return nil, err
	}
	if _, err := s.role(s.db.R, a, to); err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	seqs := make([]int64, 0, len(req.Seqs))
	for _, q := range req.Seqs {
		if q <= 0 || seen[q] {
			continue
		}
		seen[q] = true
		seqs = append(seqs, q)
	}
	if len(seqs) == 0 || len(seqs) > maxForwardItems {
		return nil, badRequest("一次转发 1 到 %d 条消息", maxForwardItems)
	}
	ms, err := s.fetchMessages(s.db.R, a, from, `m.seq IN (SELECT value FROM json_each(?2))`, mustJSON(seqs))
	if err != nil {
		return nil, err
	}
	if len(ms) != len(seqs) {
		return nil, badRequest("有的消息不存在")
	}
	g, err := s.loadGroup(s.db.R, from)
	if err != nil {
		return nil, err
	}
	fromName := g.Name
	if g.Kind == "dm" {
		fromName = s.t("私聊")
	}
	var items []obj
	var files []string
	for _, m := range ms {
		if m["recalled"].(bool) {
			return nil, badRequest("#%d 已撤回，不能转发", m["seq"])
		}
		// A card forwarded again: its messages go in as they are, one level deep.
		if meta, ok := m["meta"].(obj); ok && meta["type"] == "forward" {
			if inner, ok := meta["items"].([]any); ok {
				for _, x := range inner {
					if it, ok := x.(map[string]any); ok {
						items = append(items, obj(it))
						files = append(files, itemFiles(it)...)
					}
				}
			}
			if strings.TrimSpace(m["text"].(string)) == "" {
				continue
			}
		}
		it := obj{"seq": m["seq"], "kind": m["kind"], "text": m["text"], "createdAt": m["createdAt"], "files": m["files"]}
		if au, ok := m["author"].(obj); ok {
			it["author"] = obj{"id": au["id"], "kind": au["kind"], "name": au["name"]}
		}
		for _, f := range m["files"].([]fileJSON) {
			files = append(files, f.ID)
		}
		items = append(items, it)
	}
	if len(items) > maxForwardItems {
		return nil, badRequest("一次转发 1 到 %d 条消息", maxForwardItems)
	}
	meta := obj{"type": "forward", "fromGroupId": from, "fromGroupName": fromName, "items": items}
	if b, _ := json.Marshal(meta); len(b) > maxForwardBytes {
		return nil, badRequest("转发的内容太长（超过 256 KB），少选几条")
	}
	return s.postMessage(a, r, to, sendReq{Text: req.Text, OpKey: req.OpKey, IgnoreNew: true, meta: meta, fwdFiles: files, fwdSeqs: seqs})
}

// Recheck the snapshot's source in the write transaction. Membership or a
// message may have been revoked while the forward was being assembled.
func (s *Server) checkForward(q querier, a *actor, req sendReq) error {
	from := req.meta["fromGroupId"].(string)
	if _, err := s.role(q, a, from); err != nil {
		return err
	}
	var count int
	if err := q.QueryRow(`SELECT COUNT(*) FROM messages WHERE group_id=? AND recalled_at IS NULL
		AND seq IN (SELECT value FROM json_each(?))`, from, mustJSON(req.fwdSeqs)).Scan(&count); err != nil {
		return err
	}
	if count != len(req.fwdSeqs) {
		return badRequest("有的消息不存在")
	}
	return nil
}

// Keep the historical filename in the snapshot. Only advertise downloads for
// grants that still exist on this particular card. Ordinary pages do no extra I/O.
func markExpiredForwards(q querier, gid string, messages []obj) error {
	type ref struct {
		seq int64
		id  string
	}
	var seqs []int64
	var refs map[ref][]obj
	for _, m := range messages {
		meta, _ := m["meta"].(obj)
		if meta["type"] != "forward" {
			continue
		}
		seq := m["seq"].(int64)
		seqs = append(seqs, seq)
		items, _ := meta["items"].([]any)
		for _, value := range items {
			item, _ := value.(obj)
			files, _ := item["files"].([]any)
			for _, value := range files {
				file, _ := value.(obj)
				id, _ := file["id"].(string)
				if id == "" {
					continue
				}
				if refs == nil {
					refs = make(map[ref][]obj)
				}
				key := ref{seq, id}
				refs[key] = append(refs[key], file)
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	rows, err := q.Query(`SELECT seq,file_id FROM forwarded_files WHERE group_id=?
		AND seq IN (SELECT value FROM json_each(?))`, gid, mustJSON(seqs))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key ref
		if err := rows.Scan(&key.seq, &key.id); err != nil {
			return err
		}
		delete(refs, key)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, files := range refs {
		for _, file := range files {
			file["unavailable"] = true
		}
	}
	return nil
}

func itemFiles(it map[string]any) []string {
	var out []string
	fs, _ := it["files"].([]any)
	for _, f := range fs {
		if fm, ok := f.(map[string]any); ok && fm["unavailable"] != true {
			if id, ok := fm["id"].(string); ok {
				out = append(out, id)
			}
		}
	}
	return out
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// fileForwardedTo: whether file id was forwarded into a group the actor is a member of.
func (s *Server) fileForwardedTo(q querier, a *actor, id string) bool {
	gids, err := scanStrings(q.Query(`SELECT DISTINCT group_id FROM forwarded_files WHERE file_id=?`, id))
	if err != nil {
		return false
	}
	for _, gid := range gids {
		// Run tokens see only the group the run is for, as with the file's own group.
		if a.TokenKind == "run" && gid != a.RunLabel {
			continue
		}
		if _, err := s.role(q, a, gid); err == nil {
			return true
		}
	}
	return false
}

func (s *Server) toolForward(a *actor, args toolArgs) obj {
	seqs := make([]int64, 0, len(args.Seqs))
	for _, q := range args.Seqs {
		seqs = append(seqs, int64(q))
	}
	res, err := s.forward(a, nil, forwardReq{OpKey: compactKey(a, "forward", args.GroupID, args), FromGroupID: args.FromGroupID, ToGroupID: args.GroupID, Seqs: seqs, Text: strings.TrimSpace(args.Text)})
	if err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	text := s.ta(a, "已转发 %d 条到 %s，#%d", len(seqs), args.GroupID, res["message"].(obj)["seq"])
	if a.compactMCP {
		return s.compactReceipt(a, args.GroupID, res, nil, text+s.wakeReceipt(a, args.GroupID, res))
	}
	return toolText(text)
}
