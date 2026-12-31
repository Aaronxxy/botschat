package server

import (
	"regexp"
	"strconv"
)

var executionIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{12,80}$`)

// Save only opaque IDs, never arguments, messages, file names or credentials.
// Except for external tools (where only intent is known), a receipt and the
// operation it describes commit together. A retry cannot see one without the other.
func recordEffect(q querier, a *actor, kind, ref string) error {
	if a.TokenKind != "run" || a.ExecutionID == "" {
		return nil
	}
	_, err := q.Exec(`INSERT INTO run_effects(agent_id,execution_id,kind,ref,created_at) VALUES(?,?,?,?,?)
  ON CONFLICT(agent_id,execution_id,kind,ref) DO NOTHING`, a.ID, a.ExecutionID, kind, ref, now())
	return err
}

func messageEffect(q querier, a *actor, gid string, seq int64, r sendReq) error {
	if a.ExecutionID == "" {
		return nil
	}
	kind := "message"
	switch {
	case len(r.Files) > 0:
		kind = "delivery"
	case r.saveDecision != nil:
		kind = "decision"
	case r.Response == "notice" || r.Response == "progress" || r.Response == "brief" || shortAck(r.Text):
		kind = "progress"
	case r.ReplyTo != nil:
		kind = "reply"
	}
	return recordEffect(q, a, kind, gid+"#"+strconv.FormatInt(seq, 10))
}

func executionEffects(q querier, id, key string) ([]obj, error) {
	// Prefer changes over status updates even for exceptionally long runs.
	rows, err := q.Query(`SELECT kind,ref FROM run_effects WHERE agent_id=? AND execution_id=? AND kind<>'run_report'
 ORDER BY kind='progress',created_at DESC,kind,ref LIMIT 64`, id, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []obj{}
	for rows.Next() {
		var kind, ref string
		if err := rows.Scan(&kind, &ref); err != nil {
			return nil, err
		}
		list = append(list, obj{"kind": kind, "ref": ref})
	}
	return list, rows.Err()
}

func (s *Server) runEffects(c *ctx) (any, error) {
	if c.a.TokenKind != "run" || c.a.ExecutionID == "" {
		return nil, errUnauthorized()
	}
	effects, err := executionEffects(s.db.R, c.a.ID, c.a.ExecutionID)
	return obj{"effects": effects}, err
}
