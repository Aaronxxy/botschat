package server

// v0.8.2 recurring schedules: the owner sets "every day at HH:MM" or "every N minutes" for an
// agent with a prompt (e.g. "tidy your memory"). Each firing posts a message addressed to the
// agent in the chosen group and wakes it as a commander, like the owner asking.

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"pichat/internal/store"
)

const (
	maxSchedules      = 10
	minScheduleMin    = 30
	maxSchedulePrompt = 2000
)

type scheduleReq struct {
	GroupID  *string `json:"groupId"`
	Name     *string `json:"name"`
	Prompt   *string `json:"prompt"`
	At       *string `json:"at"`       // "HH:MM" daily
	EveryMin *int    `json:"everyMin"` // or every N minutes
	Enabled  *bool   `json:"enabled"`
}

// nextFire: the next time after t for a daily HH:MM or every-N-minutes schedule.
func (s *Server) nextFire(at string, every int, t time.Time) int64 {
	t = t.In(s.loc)
	if at != "" {
		hm, _ := time.ParseInLocation("15:04", at, s.loc)
		n := time.Date(t.Year(), t.Month(), t.Day(), hm.Hour(), hm.Minute(), 0, 0, s.loc)
		if !n.After(t) {
			n = n.AddDate(0, 0, 1)
		}
		return n.UnixMilli()
	}
	return t.Add(time.Duration(every) * time.Minute).UnixMilli()
}

func (s *Server) scheduleJSON(q querier, id string) (obj, error) {
	var agent, gid, name, prompt string
	var at sql.NullString
	var every, last sql.NullInt64
	var enabled int
	var next, created int64
	if err := q.QueryRow(`SELECT agent_id,group_id,name,prompt,at_hhmm,every_min,enabled,next_at,last_at,created_at FROM agent_schedules WHERE id=?`, id).
		Scan(&agent, &gid, &name, &prompt, &at, &every, &enabled, &next, &last, &created); err != nil {
		return nil, notFoundIf(err)
	}
	var gname, gkind string
	q.QueryRow(`SELECT name,kind FROM groups WHERE id=?`, gid).Scan(&gname, &gkind)
	if gkind == "dm" {
		gname = "私聊"
	}
	o := obj{"id": id, "agentId": agent, "groupId": gid, "groupName": gname, "name": name, "prompt": prompt, "at": nil, "everyMin": nil,
		"enabled": enabled != 0, "nextAt": next, "lastAt": nil, "createdAt": created}
	if at.Valid {
		o["at"] = at.String
	}
	if every.Valid {
		o["everyMin"] = every.Int64
	}
	if last.Valid {
		o["lastAt"] = last.Int64
	}
	return o, nil
}

func (s *Server) checkScheduleGroup(agent, gid string) error {
	var n int
	s.db.R.QueryRow(`SELECT COUNT(*) FROM members WHERE group_id=? AND principal_id=?`, gid, agent).Scan(&n)
	if n == 0 {
		return badRequest("agent 不在这个群里")
	}
	return nil
}

func cleanSchedule(name, prompt string) (string, string, error) {
	name, prompt = strings.TrimSpace(name), strings.TrimSpace(prompt)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return "", "", badRequest("名字 1 到 40 字")
	}
	if prompt == "" || utf8.RuneCountInString(prompt) > maxSchedulePrompt {
		return "", "", badRequest("要做的事 1 到 %d 字", maxSchedulePrompt)
	}
	return name, prompt, nil
}

func checkWhen(at *string, every *int) (string, int, error) {
	a, e := "", 0
	if at != nil {
		a = strings.TrimSpace(*at)
	}
	if every != nil {
		e = *every
	}
	switch {
	case a != "" && e != 0:
		return "", 0, badRequest("「每天几点」和「每隔多久」只能选一个")
	case a != "":
		if _, err := time.Parse("15:04", a); err != nil {
			return "", 0, badRequest("时间格式是 HH:MM，比如 02:00")
		}
	case e != 0:
		if e < minScheduleMin || e > 7*24*60 {
			return "", 0, badRequest("间隔 %d 分钟到 7 天", minScheduleMin)
		}
	default:
		return "", 0, badRequest("给 at（每天几点）或 everyMin（每隔几分钟）")
	}
	return a, e, nil
}

func (s *Server) getSchedules(c *ctx) (any, error) {
	agent := c.r.PathValue("id")
	if err := s.ownAgent(s.db.R, c.a, agent); err != nil {
		return nil, err
	}
	ids, err := scanStrings(s.db.R.Query(`SELECT id FROM agent_schedules WHERE agent_id=? ORDER BY created_at`, agent))
	if err != nil {
		return nil, err
	}
	out := []obj{}
	for _, id := range ids {
		o, err := s.scheduleJSON(s.db.R, id)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return obj{"schedules": out}, nil
}

func (s *Server) postSchedule(c *ctx) (any, error) {
	agent := c.r.PathValue("id")
	if err := s.ownAgent(s.db.R, c.a, agent); err != nil {
		return nil, err
	}
	var r scheduleReq
	if err := c.decode(&r); err != nil {
		return nil, err
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	name, prompt, err := cleanSchedule(deref(r.Name), deref(r.Prompt))
	if err != nil {
		return nil, err
	}
	at, every, err := checkWhen(r.At, r.EveryMin)
	if err != nil {
		return nil, err
	}
	gid := strings.TrimSpace(deref(r.GroupID))
	if err := s.checkScheduleGroup(agent, gid); err != nil {
		return nil, err
	}
	var n int
	s.db.R.QueryRow(`SELECT COUNT(*) FROM agent_schedules WHERE agent_id=?`, agent).Scan(&n)
	if n >= maxSchedules {
		return nil, errf(409, "conflict", "每个 agent 最多 %d 个定时任务", maxSchedules)
	}
	id := store.NewID("sc_")
	if _, err := s.db.W.Exec(`INSERT INTO agent_schedules(id,agent_id,group_id,name,prompt,at_hhmm,every_min,next_at,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		id, agent, gid, name, prompt, nullStr(at), nullPositive(every), s.nextFire(at, every, time.Now()), now()); err != nil {
		return nil, err
	}
	o, err := s.scheduleJSON(s.db.R, id)
	return obj{"schedule": o}, err
}

func (s *Server) ownSchedule(c *ctx) (string, error) {
	id := c.r.PathValue("id")
	var agent string
	if err := s.db.R.QueryRow(`SELECT agent_id FROM agent_schedules WHERE id=?`, id).Scan(&agent); err != nil {
		return "", errf(404, "not_found", "没有这个定时任务")
	}
	if err := s.ownAgent(s.db.R, c.a, agent); err != nil {
		return "", errf(404, "not_found", "没有这个定时任务")
	}
	return agent, nil
}

func (s *Server) patchSchedule(c *ctx) (any, error) {
	agent, err := s.ownSchedule(c)
	if err != nil {
		return nil, err
	}
	id := c.r.PathValue("id")
	var r scheduleReq
	if err := c.decode(&r); err != nil {
		return nil, err
	}
	cur, err := s.scheduleJSON(s.db.R, id)
	if err != nil {
		return nil, err
	}
	name, prompt := cur["name"].(string), cur["prompt"].(string)
	if r.Name != nil {
		name = *r.Name
	}
	if r.Prompt != nil {
		prompt = *r.Prompt
	}
	if name, prompt, err = cleanSchedule(name, prompt); err != nil {
		return nil, err
	}
	at, _ := cur["at"].(string)
	every := 0
	if v, ok := cur["everyMin"].(int64); ok {
		every = int(v)
	}
	if r.At != nil || r.EveryMin != nil {
		if at, every, err = checkWhen(r.At, r.EveryMin); err != nil {
			return nil, err
		}
	}
	gid := cur["groupId"].(string)
	if r.GroupID != nil {
		gid = strings.TrimSpace(*r.GroupID)
		if err := s.checkScheduleGroup(agent, gid); err != nil {
			return nil, err
		}
	}
	enabled := cur["enabled"].(bool)
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	if _, err := s.db.W.Exec(`UPDATE agent_schedules SET group_id=?,name=?,prompt=?,at_hhmm=?,every_min=?,enabled=?,next_at=? WHERE id=?`,
		gid, name, prompt, nullStr(at), nullPositive(every), b2i(enabled), s.nextFire(at, every, time.Now()), id); err != nil {
		return nil, err
	}
	o, err := s.scheduleJSON(s.db.R, id)
	return obj{"schedule": o}, err
}

func (s *Server) deleteSchedule(c *ctx) (any, error) {
	if _, err := s.ownSchedule(c); err != nil {
		return nil, err
	}
	_, err := s.db.W.Exec(`DELETE FROM agent_schedules WHERE id=?`, c.r.PathValue("id"))
	return obj{}, err
}

// POST /schedules/{id}/run: fire it now (the next regular time stays as it was).
func (s *Server) runScheduleNow(c *ctx) (any, error) {
	if _, err := s.ownSchedule(c); err != nil {
		return nil, err
	}
	if !s.rl.allow("schedrun:"+c.r.PathValue("id"), 10, time.Hour) {
		return nil, errf(429, "rate_limited", "手动运行太频繁，每小时最多 10 次")
	}
	return obj{}, s.fireSchedule(c.r.PathValue("id"), false)
}

// fireSchedules runs every due schedule once and moves it to its next time. A schedule missed
// while the server was down fires once, not once per missed slot.
func (s *Server) fireSchedules() {
	ids, err := scanStrings(s.db.R.Query(`SELECT id FROM agent_schedules WHERE enabled=1 AND next_at<=? ORDER BY next_at LIMIT 50`, now()))
	if err != nil {
		s.log.Error("schedules", "err", err)
		return
	}
	for _, id := range ids {
		if err := s.fireSchedule(id, true); err != nil {
			s.log.Error("fire schedule", "id", id, "err", err)
		}
	}
}

func (s *Server) fireSchedule(id string, advance bool) error {
	var agent, gid, name, prompt string
	var at sql.NullString
	var every sql.NullInt64
	if err := s.db.R.QueryRow(`SELECT agent_id,group_id,name,prompt,at_hhmm,every_min FROM agent_schedules WHERE id=?`, id).
		Scan(&agent, &gid, &name, &prompt, &at, &every); err != nil {
		return err
	}
	var seq int64
	err := s.tx(func(tx *sql.Tx, after *[]func()) error {
		if advance {
			res, err := tx.Exec(`UPDATE agent_schedules SET next_at=?,last_at=? WHERE id=? AND next_at<=?`, s.nextFire(at.String, int(every.Int64), time.Now()), now(), id, now())
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return errNotFound() // fired already
			}
		} else if _, err := tx.Exec(`UPDATE agent_schedules SET last_at=? WHERE id=?`, now(), id); err != nil {
			return err
		}
		var in int
		tx.QueryRow(`SELECT COUNT(*) FROM members m JOIN principals p ON p.id=m.principal_id WHERE m.group_id=? AND m.principal_id=? AND p.deleted_at IS NULL AND p.disabled=0`, gid, agent).Scan(&in)
		if in == 0 {
			return nil
		}
		text := fmt.Sprintf("🗓 定时任务「%s」：%s\n%s", name, s.principalName(tx, gid, agent), prompt)
		var err error
		seq, err = s.systemMessageFor(tx, after, gid, text, obj{"type": "schedule", "scheduleId": id, "name": name, "agentId": agent, "commander": true}, agent)
		return err
	})
	if err != nil {
		if err == errNotFound() || strings.Contains(err.Error(), "not_found") {
			return nil
		}
		return err
	}
	if seq > 0 {
		s.wk.schedule(agent, gid, "mention", seq, 0, true)
	}
	return nil
}
