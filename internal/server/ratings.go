package server

// v1.0.0 ratings: a person's 👍 / 👎 on an agent's message. The run that posted the message
// (runs.reply_seq) gets the rating, so quality can be compared across context sizes.

import (
	"database/sql"
	"strconv"
	"strings"
	"time"
)

// fillRatings adds "rating" {up, down, mine} to agent messages that have any, or that the
// reader can rate.
func (s *Server) fillRatings(q querier, reader *actor, gid string, ms []obj) {
	if len(ms) == 0 {
		return
	}
	lo, hi := ms[0]["seq"].(int64), ms[len(ms)-1]["seq"].(int64)
	rows, err := q.Query(`SELECT seq,SUM(value=1),SUM(value=-1),COALESCE(MAX(CASE WHEN rater_id=? THEN value END),0)
		FROM message_ratings WHERE group_id=? AND seq BETWEEN ? AND ? GROUP BY seq`, reader.ID, gid, lo, hi)
	if err != nil {
		return
	}
	defer rows.Close()
	got := map[int64]obj{}
	for rows.Next() {
		var seq, up, down, mine int64
		rows.Scan(&seq, &up, &down, &mine)
		got[seq] = obj{"up": up, "down": down, "mine": mine}
	}
	for _, m := range ms {
		if r, ok := got[m["seq"].(int64)]; ok {
			m["rating"] = r
		}
	}
}

// PUT /groups/{id}/messages/{seq}/rating {value: 1 | -1 | 0}: a person rates an agent's message
// (0 takes the rating back).
func (s *Server) rateMessage(c *ctx) (any, error) {
	if !c.a.isHuman() {
		return nil, errf(403, "forbidden", "只有人能给 agent 的回答打分")
	}
	gid := c.r.PathValue("id")
	seq, err := strconv.ParseInt(c.r.PathValue("seq"), 10, 64)
	if err != nil {
		return nil, badRequest("seq 不对")
	}
	if _, err := s.role(s.db.R, c.a, gid); err != nil {
		return nil, err
	}
	var req struct {
		Value int `json:"value"`
	}
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	if req.Value != 1 && req.Value != -1 && req.Value != 0 {
		return nil, badRequest("value 只能是 1（👍）、-1（👎）或 0（取消）")
	}
	var kind string
	if err := s.db.R.QueryRow(`SELECT COALESCE(p.kind,'') FROM messages m LEFT JOIN principals p ON p.id=m.author_id WHERE m.group_id=? AND m.seq=?`, gid, seq).Scan(&kind); err != nil {
		return nil, notFoundIf(err)
	}
	if kind != "agent" {
		return nil, badRequest("只能给 agent 的消息打分")
	}
	err = s.tx(func(tx *sql.Tx, after *[]func()) error {
		if req.Value == 0 {
			_, err := tx.Exec(`DELETE FROM message_ratings WHERE group_id=? AND seq=? AND rater_id=?`, gid, seq, c.a.ID)
			return err
		}
		_, err := tx.Exec(`INSERT INTO message_ratings(group_id,seq,rater_id,value,at) VALUES(?,?,?,?,?)
			ON CONFLICT(group_id,seq,rater_id) DO UPDATE SET value=excluded.value,at=excluded.at`, gid, seq, c.a.ID, req.Value, now())
		return err
	})
	if err != nil {
		return nil, err
	}
	var up, down int64
	s.db.R.QueryRow(`SELECT COALESCE(SUM(value=1),0),COALESCE(SUM(value=-1),0) FROM message_ratings WHERE group_id=? AND seq=?`, gid, seq).Scan(&up, &down)
	return obj{"rating": obj{"up": up, "down": down, "mine": req.Value}}, nil
}

// contextBuckets: an agent's runs over the last `days`, grouped by the session size at the run, with
// the quality signals for each size: failures, runs that posted nothing, and people's 👍 / 👎 on
// what it posted (v1.0.0).
var contextBuckets = []int64{50_000, 100_000, 200_000, 400_000, 800_000}

func (s *Server) contextQuality(agent string, days int) []obj {
	since := time.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
	rows, err := s.db.R.Query(`SELECT r.context_tokens,r.ok,r.detail,COALESCE(r.group_id,''),r.reply_seq,r.created_at,
		COALESCE((SELECT SUM(value=1) FROM message_ratings x WHERE x.group_id=r.group_id AND x.seq=r.reply_seq AND r.reply_seq>0),0),
		COALESCE((SELECT SUM(value=-1) FROM message_ratings x WHERE x.group_id=r.group_id AND x.seq=r.reply_seq AND r.reply_seq>0),0)
		FROM runs r WHERE r.agent_id=? AND r.created_at>=? AND r.context_tokens>0`, agent, since)
	if err != nil {
		return []obj{}
	}
	defer rows.Close()
	type acc struct{ runs, failed, silent, up, down int64 }
	b := make([]acc, len(contextBuckets)+1)
	for rows.Next() {
		var ctxT, ok, seq, at, up, down int64
		var detail, gid string
		rows.Scan(&ctxT, &ok, &detail, &gid, &seq, &at, &up, &down)
		i := 0
		for i < len(contextBuckets) && ctxT >= contextBuckets[i] {
			i++
		}
		b[i].runs++
		if ok == 0 {
			b[i].failed++
		} else if strings.Contains(detail, "无回复") { // i18n-ignore: the listener's run detail
			b[i].silent++
		}
		b[i].up += up
		b[i].down += down
	}
	out := []obj{}
	for i, a := range b {
		if a.runs == 0 {
			continue
		}
		lo, hi := int64(0), int64(-1)
		if i > 0 {
			lo = contextBuckets[i-1]
		}
		if i < len(contextBuckets) {
			hi = contextBuckets[i]
		}
		out = append(out, obj{"from": lo, "to": hi, "runs": a.runs, "failed": a.failed, "silent": a.silent, "up": a.up, "down": a.down})
	}
	return out
}

// GET /agents/{id}/quality?days=14
func (s *Server) getAgentQuality(c *ctx) (any, error) {
	id := c.r.PathValue("id")
	if err := s.ownAgent(s.db.R, c.a, id); err != nil {
		return nil, err
	}
	days, _ := strconv.Atoi(c.r.URL.Query().Get("days"))
	if days <= 0 || days > 90 {
		days = 14
	}
	return obj{"days": days, "buckets": s.contextQuality(id, days)}, nil
}
