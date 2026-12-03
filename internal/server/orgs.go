package server

// v0.9.3 named organisations. An owner groups agents (from any machine) into organisations such as
// "pichat 开发" and "stock 项目". Inside one, reporting lines (bot_helpers) decide who may wake whom
// when strict is on (the default): an agent's @ wakes only its boss and its direct reports; across
// organisations only the heads (agents with no boss) wake each other. People are never limited.
// The message is always posted; a blocked @ just doesn't wake, and the group is told why.

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"pichat/internal/store"
)

const (
	maxOrgs      = 20
	maxOrgName   = 30
	maxOrgGoal   = 1000
	orgNoticeKey = "org|"
)

func (s *Server) orgJSON(id string) (obj, error) {
	var owner, name, goal string
	var strict int
	var created int64
	if err := s.db.R.QueryRow(`SELECT owner_id,name,goal,strict,created_at FROM orgs WHERE id=?`, id).Scan(&owner, &name, &goal, &strict, &created); err != nil {
		return nil, notFoundIf(err)
	}
	ids, _ := scanStrings(s.db.R.Query(`SELECT id FROM principals WHERE org_id=? AND deleted_at IS NULL ORDER BY created_at`, id))
	if ids == nil {
		ids = []string{} // JSON [] not null: the page reads .length
	}
	return obj{"id": id, "name": name, "goal": goal, "strict": strict != 0, "createdAt": created, "agentIds": ids}, nil
}

func (s *Server) getOrgs(c *ctx) (any, error) {
	ids, err := scanStrings(s.db.R.Query(`SELECT id FROM orgs WHERE owner_id=? ORDER BY created_at`, c.a.ID))
	if err != nil {
		return nil, err
	}
	out := []obj{}
	for _, id := range ids {
		o, err := s.orgJSON(id)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return obj{"orgs": out}, nil
}

type orgReq struct {
	Name   *string `json:"name"`
	Goal   *string `json:"goal"`
	Strict *bool   `json:"strict"`
}

func cleanOrg(r orgReq) (name, goal *string, err error) {
	if r.Name != nil {
		n := strings.TrimSpace(*r.Name)
		if n == "" || utf8.RuneCountInString(n) > maxOrgName {
			return nil, nil, badRequest("组织名 1 到 %d 字", maxOrgName)
		}
		name = &n
	}
	if r.Goal != nil {
		g := strings.TrimSpace(*r.Goal)
		if utf8.RuneCountInString(g) > maxOrgGoal {
			return nil, nil, badRequest("组织目标最多 %d 字", maxOrgGoal)
		}
		goal = &g
	}
	return name, goal, nil
}

func (s *Server) postOrg(c *ctx) (any, error) {
	var r orgReq
	if err := c.decode(&r); err != nil {
		return nil, err
	}
	if r.Name == nil {
		return nil, badRequest("缺少组织名")
	}
	name, goal, err := cleanOrg(r)
	if err != nil {
		return nil, err
	}
	var n int
	s.db.R.QueryRow(`SELECT COUNT(*) FROM orgs WHERE owner_id=?`, c.a.ID).Scan(&n)
	if n >= maxOrgs {
		return nil, errf(409, "conflict", "最多 %d 个组织", maxOrgs)
	}
	g := ""
	if goal != nil {
		g = *goal
	}
	strict := true
	if r.Strict != nil {
		strict = *r.Strict
	}
	id := store.NewID("org_")
	if _, err := s.db.W.Exec(`INSERT INTO orgs(id,owner_id,name,goal,strict,created_at) VALUES(?,?,?,?,?,?)`, id, c.a.ID, *name, g, b2i(strict), now()); err != nil {
		return nil, err
	}
	o, err := s.orgJSON(id)
	return obj{"org": o}, err
}

func (s *Server) ownOrg(c *ctx) (string, error) {
	id := c.r.PathValue("id")
	var owner string
	if err := s.db.R.QueryRow(`SELECT owner_id FROM orgs WHERE id=?`, id).Scan(&owner); err != nil || owner != c.a.ID {
		return "", errf(404, "not_found", "没有这个组织")
	}
	return id, nil
}

func (s *Server) patchOrg(c *ctx) (any, error) {
	id, err := s.ownOrg(c)
	if err != nil {
		return nil, err
	}
	var r orgReq
	if err := c.decode(&r); err != nil {
		return nil, err
	}
	name, goal, err := cleanOrg(r)
	if err != nil {
		return nil, err
	}
	if name != nil {
		s.db.W.Exec(`UPDATE orgs SET name=? WHERE id=?`, *name, id)
	}
	if goal != nil {
		s.db.W.Exec(`UPDATE orgs SET goal=? WHERE id=?`, *goal, id)
	}
	if r.Strict != nil {
		s.db.W.Exec(`UPDATE orgs SET strict=? WHERE id=?`, b2i(*r.Strict), id)
	}
	o, err := s.orgJSON(id)
	return obj{"org": o}, err
}

// DELETE /orgs/{id}: the agents stay, outside any organisation (reporting lines are kept).
func (s *Server) deleteOrg(c *ctx) (any, error) {
	id, err := s.ownOrg(c)
	if err != nil {
		return nil, err
	}
	err = s.tx(func(tx *sql.Tx, _ *[]func()) error {
		if _, err := tx.Exec(`UPDATE principals SET org_id=NULL WHERE org_id=?`, id); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM orgs WHERE id=?`, id)
		return err
	})
	return obj{}, err
}

// setAgentOrg puts the agent and everyone below it into org ("" = none).
func (s *Server) setAgentOrg(id, org string) error {
	for _, x := range s.teamOf(id) {
		if _, err := s.db.W.Exec(`UPDATE principals SET org_id=? WHERE id=?`, nullStr(org), x); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) orgOf(id string) string {
	var o sql.NullString
	s.db.R.QueryRow(`SELECT org_id FROM principals WHERE id=?`, id).Scan(&o)
	return o.String
}

// orgBrief: name, goal and strictness of an organisation (zero values when none).
func (s *Server) orgBrief(org string) (name, goal string, strict bool) {
	if org == "" {
		return "", "", false
	}
	var st int
	s.db.R.QueryRow(`SELECT name,goal,strict FROM orgs WHERE id=?`, org).Scan(&name, &goal, &st)
	return name, goal, st != 0
}

// orgBlocks reports why an agent's @ of target must not wake it ("" = it may). Same organisation:
// only boss and direct reports. Different organisations (either strict): only heads of both.
func (s *Server) orgBlocks(author, target string) string {
	ao, to := s.orgOf(author), s.orgOf(target)
	if ao == "" || to == "" {
		return ""
	}
	_, _, aStrict := s.orgBrief(ao)
	_, _, tStrict := s.orgBrief(to)
	if ao == to {
		if !aStrict || s.bossOf(author) == target || s.bossOf(target) == author {
			return ""
		}
		return "same"
	}
	if !aStrict && !tStrict {
		return ""
	}
	if s.bossOf(author) == "" && s.bossOf(target) == "" {
		return ""
	}
	return "cross"
}

// orgBlockNotice tells the group once per 30 minutes per pair why an @ didn't wake.
func (s *Server) orgBlockNotice(gid, author, target, why string) {
	key := orgNoticeKey + gid + "|" + author + "|" + target
	s.hopMu.Lock()
	if last, ok := s.agentNotice[key]; ok && time.Since(last) < agentNoticeEvery {
		s.hopMu.Unlock()
		return
	}
	s.agentNotice[key] = time.Now()
	s.hopMu.Unlock()
	an, tn := s.principalName(s.db.R, gid, author), s.principalName(s.db.R, gid, target)
	via := "它的上级"
	if b := s.bossOf(author); b != "" {
		via = s.principalName(s.db.R, gid, b)
	}
	var text string
	if why == "same" {
		text = fmt.Sprintf("按组织架构，%s 的 @ 没有叫醒 %s：agent 只能叫醒自己的上级和直接下属。这件事请交给 %s 协调；%s 下次运行时仍会看到这条消息。", an, tn, via, tn)
	} else {
		text = fmt.Sprintf("按组织架构，%s 的 @ 没有叫醒 %s：两人不在同一个组织，跨组织只有负责人之间能互相叫醒。请交给 %s 处理；%s 下次运行时仍会看到这条消息。", an, tn, via, tn)
	}
	if err := s.tx(func(tx *sql.Tx, after *[]func()) error { return s.systemMessage(tx, after, gid, text) }); err != nil {
		s.log.Error("org notice", "err", err)
	}
}
