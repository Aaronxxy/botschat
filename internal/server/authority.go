package server

import (
	"database/sql"
	"regexp"
	"strings"
)

func authorityChanged() error {
	return errf(409, "authority_changed", "指挥关系已更改，请按最新授权重新确认任务")
}

// Authentication may have preceded a handoff. Check the epoch again while
// holding the write transaction, before a message, assignment or review.
func currentActor(q querier, a *actor) error {
	if !a.isAgent() {
		return nil
	}
	var version int64
	if err := q.QueryRow(`SELECT handoff_note_seq FROM principals WHERE id=? AND disabled=0 AND deleted_at IS NULL`, a.ID).Scan(&version); err != nil || version != a.AuthorityVersion {
		return authorityChanged()
	}
	if a.TokenKind == "run" && len(a.TokenHash) != 0 {
		var live bool
		if err := q.QueryRow(`SELECT EXISTS(SELECT 1 FROM tokens WHERE principal_id=? AND hash=? AND kind='run')`, a.ID, a.TokenHash).Scan(&live); err != nil || !live {
			return authorityChanged()
		}
	}
	return nil
}

var bridgeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:@/-]{0,119}$`)

func (s *Server) bindBridge(id, name string) error {
	name = strings.TrimSpace(name)
	if name != "" && !bridgeName.MatchString(name) {
		return badRequest("外部身份必须是 1 到 120 个字符的平台账号标识")
	}
	// Rebinding also revokes outstanding run tokens. A token from the previous
	// bridge must not speak as the new external identity.
	_, err := s.db.W.Exec(`UPDATE principals SET bridge_identity=?,handoff_note_seq=handoff_note_seq+1 WHERE id=? AND bridge_identity<>?`, name, id, name)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return errf(409, "conflict", "这个外部身份已绑定到另一个 agent")
	}
	return err
}

func retireLead(tx *sql.Tx, from, to string, plan *replacePlan) error {
	if _, err := tx.Exec(`UPDATE principals SET successor_id=? WHERE id=?`, to, from); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE principals SET successor_id=NULL WHERE id=?`, to); err != nil {
		return err
	}
	// Explicit grants to unrelated agents and groups outside the transfer are
	// untouched. Do not silently grant new rights in an ordinary shared group.
	for _, gid := range plan.groups {
		for _, h := range plan.fromHelpers {
			if _, err := tx.Exec(`DELETE FROM grants WHERE group_id=? AND user_id=? AND agent_id=?`, gid, from, h); err != nil {
				return err
			}
		}
		// Jobs still report their results. Their old alarm or completion must
		// not turn into a fresh command with the former lead's authority.
		for _, stmt := range []string{
			`UPDATE alarms SET commander=0 WHERE group_id=? AND agent_id=?`,
			`UPDATE jobs SET commander=0 WHERE group_id=? AND agent_id=? AND status='running'`,
		} {
			if _, err := tx.Exec(stmt, gid, from); err != nil {
				return err
			}
		}
	}
	return nil
}
