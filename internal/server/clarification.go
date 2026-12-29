package server

import (
	"database/sql"
	"strings"
	"unicode/utf8"
)

// A question is a restricted reply to the asking agent, not a decision.
// It is visible in the original conversation and never grants a command,
// advances a task, or writes an answer option.
func (s *Server) clarifyDecision(c *ctx) (any, error) {
	var in struct{ Text, OpKey string }
	if err := c.decode(&in); err != nil {
		return nil, err
	}
	question := strings.TrimSpace(in.Text)
	if utf8.RuneCountInString(question) > 1000 {
		return nil, badRequest("追问最多 1000 字")
	}
	if question == "" {
		question = c.t("请用日常用语解释各选项的影响、风险和你的建议。")
	}
	id := c.r.PathValue("id")
	d, err := s.decisionJSON(s.db.R, id)
	if err != nil {
		return nil, err
	}
	gid, seq, agent := d["groupId"].(string), d["seq"].(int64), d["agent"].(obj)["id"].(string)
	check := func(tx *sql.Tx, _ *[]func(), _ int64) error {
		role, err := s.role(tx, c.a, gid)
		if err != nil {
			return err
		}
		if d["askTo"].(obj)["id"] != c.a.ID && (!isManager(role) || d["taskApproval"] != nil || d["changes"] != nil) {
			return errForbidden()
		}
		var ok bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM decisions d JOIN members m ON m.group_id=d.group_id AND m.principal_id=d.agent_id JOIN principals p ON p.id=m.principal_id
			WHERE d.id=? AND d.status='open' AND p.disabled=0 AND p.deleted_at IS NULL)`, id).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return errf(409, "decision_changed", "申请已结束或提问人已离开，请刷新后查看")
		}
		return nil
	}
	out, err := s.postMessage(c.a, c.r, gid, sendReq{
		Text:    c.t("追问（未做决定，只解释，不执行）%s", strings.ReplaceAll(question, "@", "＠")),
		ReplyTo: &seq, ExpectedAgents: []string{agent}, IgnoreNew: true, OpKey: in.OpKey,
		meta: obj{"type": "clarification", "decisionId": id}, saveDelegation: check,
	})
	if err != nil {
		return nil, err
	}
	s.emitClarification(id)
	out["decision"], err = s.decisionJSON(s.db.R, id)
	return out, err
}

// Refresh both the inbox and the original card, without the advancement
// side effects of emitDecision. Look up the current state inside the write.
func (s *Server) emitClarification(id string) {
	if err := s.tx(func(tx *sql.Tx, after *[]func()) error {
		d, err := s.decisionJSON(tx, id)
		if err != nil {
			return err
		}
		return s.emit(tx, after, d["groupId"].(string), "decision", obj{"groupId": d["groupId"], "decision": d})
	}); err != nil {
		s.log.Warn("clarification refresh", "err", err)
	}
}

func (s *Server) updateClarification(tx *sql.Tx, after *[]func(), gid string, seq int64) {
	var id string
	if tx.QueryRow(`SELECT json_extract(meta,'$.decisionId') FROM messages
		WHERE group_id=? AND seq=? AND json_extract(meta,'$.type')='clarification'`, gid, seq).Scan(&id) == nil && id != "" {
		*after = append(*after, func() { s.emitClarification(id) })
	}
}
