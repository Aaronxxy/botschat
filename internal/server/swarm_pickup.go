package server

import (
	"database/sql"
	"time"
)

// A dispatch choice is not an ordinary direction or an open question.
// Give it a durable pickup receipt so that an adjacent status request
// cannot consume it when the Listener advances the shared read cursor.
func (s *Server) markDispatchReady(tx *sql.Tx, id, gid, lead string, seq int64) error {
	if repairWorker(lead) == "" {
		return nil
	}
	_, _, scope := s.dispatchApproval(tx, &swarmRun{Lead: lead, Origin: gid, Source: seq})
	if scope == nil {
		return nil
	}
	_, err := tx.Exec("UPDATE decisions SET details=json_set(details,'$.pickup',0) WHERE id=?", id)
	return err
}

func dispatchInbox(q querier, lead, gid string, lo, hi int64) ([]requestStatus, error) {
	if repairWorker(lead) == "" {
		return nil, nil
	}
	rows, err := q.Query(`SELECT d.group_id,d.answer_seq,d.answered_at,m.last_read_seq>=d.answer_seq,m.nick
 FROM decisions d JOIN members m ON m.group_id=d.group_id AND m.principal_id=d.agent_id
 JOIN messages a ON a.group_id=d.group_id AND a.seq=d.answer_seq AND a.recalled_at IS NULL
 JOIN messages c ON c.group_id=d.group_id AND c.seq=d.seq AND c.recalled_at IS NULL
 WHERE d.agent_id=?1 AND d.status='answered' AND d.answered_at>?2 AND json_extract(d.details,'$.pickup')=0
 AND (?3='' OR (d.group_id=?3 AND d.answer_seq BETWEEN ?4 AND ?5))
 AND NOT EXISTS(SELECT 1 FROM swarm_runs r WHERE r.origin=d.group_id AND r.source_seq=d.answer_seq AND r.lead_id=d.agent_id)
 AND NOT EXISTS(SELECT 1 FROM direct_requests x JOIN groups g ON x.group_id=g.id WHERE x.agent_id=d.agent_id AND x.owner_direction=1
 AND ((x.group_id=d.group_id AND x.seq>d.answer_seq) OR (g.kind='dm' AND x.created_at>d.answered_at)))
 AND NOT EXISTS(SELECT 1 FROM decisions n WHERE n.task_id=d.task_id AND n.agent_id=d.agent_id AND n.status<>'canceled' AND (n.seq>d.answer_seq OR n.answer_seq>d.answer_seq))
 ORDER BY d.answered_at LIMIT 32`, lead, now()-24*time.Hour.Milliseconds(), gid, lo, hi)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []requestStatus
	for rows.Next() {
		x := requestStatus{AgentID: lead, Dispatch: true}
		if err = rows.Scan(&x.GroupID, &x.Seq, &x.CreatedAt, &x.Read, &x.Nick); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
