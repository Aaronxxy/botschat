package server

import (
	"database/sql"
	"strings"
)

// Only prose may address a recipient. Keep the stored text intact. Explicit
// recipient IDs, DMs and the author being replied to are handled independently.
func addressableText(text string) string {
	if !strings.ContainsAny(text, "`>~\\\t") && !strings.Contains(text, "    ") {
		return text
	}
	text = strings.TrimPrefix(strings.TrimPrefix(text, "[Visualize] "), "[Swarm] ")
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
	fence := ""
	inline := 0
	for i, line := range lines {
		t := strings.TrimLeft(line, " \t")
		if fence != "" {
			if strings.HasPrefix(t, fence) && strings.TrimSpace(strings.TrimLeft(t, fence[:1])) == "" {
				fence = ""
			}
			lines[i] = ""
			continue
		}
		if strings.HasPrefix(t, ">") || strings.HasPrefix(line, "    ") || strings.HasPrefix(strings.TrimLeft(line, " "), "\t") {
			lines[i] = ""
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
			inline = 0
			lines[i] = ""
			continue
		}
		if t == "" {
			inline = 0
		}
		b := []byte(line)
		for j := 0; j < len(b); j++ {
			if b[j] == '\\' && j+1 < len(b) && inline == 0 {
				j++
				if b[j] == '@' {
					b[j] = ' '
				}
			} else if b[j] == '`' {
				k := j + 1
				for k < len(b) && b[k] == '`' {
					k++
				}
				if inline == k-j {
					inline = 0
				} else if inline == 0 {
					inline = k - j
				}
				j = k - 1
			} else if inline != 0 && b[j] == '@' {
				b[j] = ' '
			}
		}
		lines[i] = string(b)
	}
	return strings.Join(lines, "\n")
}

// These are the agents a human can select for a visualization without
// explicitly mentioning anyone. A manually addressed restricted chat retains
// the existing permission and wake policy.
func visualRecipients(q querier, user, gid string) ([]string, error) {
	grant := strings.NewReplacer("?2", "m.principal_id", "?3", "?2").Replace(canCommandSQL)
	return scanStrings(q.Query(`SELECT m.principal_id FROM members m JOIN principals p ON p.id=m.principal_id
		WHERE m.group_id=?2 AND p.kind='agent' AND p.disabled=0 AND p.deleted_at IS NULL AND `+grant+` ORDER BY m.principal_id`, user, gid))
}

func sameRecipients(expected []string, targets []target, members map[string]gm) bool {
	selected := make(map[string]bool)
	for _, id := range expected {
		selected[id] = true
	}
	for _, t := range targets {
		if members[t.id].kind != "agent" {
			continue
		}
		if !selected[t.id] {
			return false
		}
		delete(selected, t.id)
	}
	return len(selected) == 0
}

// A lost POST response is not a reason to repeat a command. Look up only
// this user's own keys in one current group. Never expose keys on SSE.
func (s *Server) messageReceipts(c *ctx) (any, error) {
	var req struct {
		Keys []string `json:"keys"`
	}
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	if len(req.Keys) == 0 || len(req.Keys) > 100 {
		return nil, badRequest("请求参数无效")
	}
	gid := c.r.PathValue("id")
	out := map[string]int64{}
	err := s.tx(func(tx *sql.Tx, _ *[]func()) error {
		if _, err := s.role(tx, c.a, gid); err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT op_key,seq FROM messages WHERE group_id=? AND author_id=? AND op_key<>'' AND op_key IN (SELECT value FROM json_each(?))`, gid, c.a.ID, mustJSON(req.Keys))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			var seq int64
			if err := rows.Scan(&k, &seq); err != nil {
				return err
			}
			out[k] = seq
		}
		return rows.Err()
	})
	return obj{"receipts": out}, err
}
