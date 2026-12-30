package server

// v0.7.0 bots. A bot is an agent with a soul (persona text in every prompt), long-term memories
// kept on the server, and helpers: other agents of the same owner that work in the bot's private
// workspace (a group with work_of = the bot) instead of in the owner's groups. The bot hands work
// to a helper with delegate, the helper delivers in the workspace (which wakes the bot), and the
// bot reports the result back to the group it came from with send_message.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"pichat/internal/i18n"
	"pichat/internal/store"
)

const (
	maxSoulChars          = 4000
	maxMemoryChars        = 1000
	maxMemories           = 200
	promptPreferences     = 8
	promptPreferenceChars = 800
	maxHelpers            = 10
	maxReportedModel      = 300
)

// ---- soul ----

func (s *Server) setSoul(id, soul string) error {
	soul = strings.TrimSpace(soul)
	if utf8.RuneCountInString(soul) > maxSoulChars {
		return badRequest("灵魂（角色设定）最多 %d 字", maxSoulChars)
	}
	_, err := s.db.W.Exec(`UPDATE principals SET soul=? WHERE id=?`, soul, id)
	return err
}

// ---- memories ----

type memory struct {
	ID, Content, Source, Purpose string
	OriginGroup                  string
	CreatedAt, UpdatedAt         int64
}

func (m memory) json() obj {
	return obj{"id": m.ID, "content": m.Content, "source": m.Source, "purpose": m.Purpose, "createdAt": m.CreatedAt, "updatedAt": m.UpdatedAt}
}

func (s *Server) memories(agent string, activeOnly bool) ([]memory, error) {
	where := "agent_id=?"
	if activeOnly {
		where += " AND (source='owner' OR purpose IN ('handoff','preference','note'))"
	}
	rows, err := s.db.R.Query(`SELECT id,content,source,purpose,created_at,updated_at,origin_group FROM bot_memories WHERE `+where+` ORDER BY updated_at DESC,id`, agent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []memory
	for rows.Next() {
		var m memory
		if err := rows.Scan(&m.ID, &m.Content, &m.Source, &m.Purpose, &m.CreatedAt, &m.UpdatedAt, &m.OriginGroup); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func cleanMemory(c string) (string, error) {
	c = strings.TrimSpace(c)
	if c == "" || utf8.RuneCountInString(c) > maxMemoryChars {
		return "", badRequest("一条记忆 1 到 %d 字", maxMemoryChars)
	}
	return c, nil
}

// A label alone must not turn a task, incident or a grant into a standing
// preference. Ambiguous entries stay searchable without being broadcast.
var taskReference = regexp.MustCompile(`(?i)\b(?:t|j|g|sw|pmem)_[a-z0-9_]+\b|(?:^|\s)#[0-9]+\b|(?:^|\s)(?:~/|/home/|/Users/)|\b[0-9a-f]{8,40}\b|(?:已批准|批准派工|暂停执行|停止执行|停工|封存期|验收通过|权限变更)`) // i18n-ignore: stored data patterns

func memoryPurpose(content, source string) string {
	if source == "owner" {
		return "owner"
	}
	prefix, body, ok := strings.Cut(strings.Replace(content, "：", ":", 1), ":") // i18n-ignore: bilingual prefix syntax
	if ok && strings.TrimSpace(body) != "" {
		switch strings.ToLower(prefix) {
		case "交接", "hand-off": // i18n-ignore: stored prefixes
			return "handoff"
		case "偏好", "preference": // i18n-ignore: stored prefixes
			if taskReference.MatchString(body) || utf8.RuneCountInString(content) > promptPreferenceChars {
				return "archive"
			}
			return "preference"
		}
	}
	// Untyped writes from older MCP clients can still be read back in
	// the current cycle. They never enter the automatic prompt.
	return "note"
}

func (s *Server) addMemory(agent, content, source string) (memory, error) {
	return s.saveMemory(agent, content, source, nil)
}

func (s *Server) ownerMemoryContext(a *actor) bool {
	if a.TokenKind != "run" {
		return true
	}
	if !opsCommander(a) || a.OwnerID == "" {
		return false
	}
	var found bool
	err := s.db.R.QueryRow(`SELECT EXISTS(SELECT 1 FROM groups WHERE id=? AND kind='dm' AND dm_key=?)`,
		a.RunLabel, min(a.ID, a.OwnerID)+"|"+max(a.ID, a.OwnerID)).Scan(&found)
	return err == nil && found
}

// Match the token's exact command against the latest scheduled reset.
// Claim and insert in the same transaction, so a failed insert cannot
// retire a good hand-off. Token rotation preserves the execution ID.
func claimHandoff(tx *sql.Tx, a *actor, m *memory) (bool, error) {
	if !opsCommander(a) || a.ExecutionID == "" {
		m.Purpose = "archive"
		return false, nil
	}
	var execution, mid string
	err := tx.QueryRow(`SELECT h.execution_id,h.memory_id FROM tidy_handoffs h
		JOIN tokens t ON t.hash=? AND t.command_seq=h.seq AND t.label=h.group_id
		JOIN messages msg ON msg.group_id=h.group_id AND msg.seq=h.seq
		JOIN agent_schedules sc ON sc.id=h.schedule_id AND sc.agent_id=h.agent_id AND sc.group_id=h.group_id
		WHERE h.agent_id=? AND h.group_id=? AND msg.recalled_at IS NULL AND msg.authority_version=?
		AND sc.enabled=1 AND sc.name IN (?,?)`,
		a.TokenHash, a.ID, a.RunLabel, a.AuthorityVersion, defaultTidyName, i18n.T("en", defaultTidyName)).Scan(&execution, &mid)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && execution != "" && execution != a.ExecutionID) {
		m.Purpose = "archive"
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if execution != "" {
		m.ID = mid
		err = tx.QueryRow(`SELECT content,created_at,updated_at FROM bot_memories WHERE agent_id=? AND id=? AND purpose='handoff'`, a.ID, mid).Scan(&m.Content, &m.CreatedAt, &m.UpdatedAt)
		return true, err
	}
	_, err = tx.Exec(`UPDATE tidy_handoffs SET execution_id=?,memory_id=? WHERE agent_id=?`, a.ExecutionID, m.ID, a.ID)
	return false, err
}

func (s *Server) saveMemory(agent, content, source string, caller *actor) (memory, error) {
	c, err := cleanMemory(content)
	if err != nil {
		return memory{}, err
	}
	m := memory{ID: store.NewID("mem_"), Content: c, Source: source, Purpose: memoryPurpose(c, source)}
	err = s.tx(func(tx *sql.Tx, _ *[]func()) error {
		m.CreatedAt = now()
		m.UpdatedAt = m.CreatedAt
		if m.Purpose == "handoff" && caller != nil {
			if replay, err := claimHandoff(tx, caller, &m); err != nil || replay {
				return err
			}
		}
		if caller != nil && caller.TokenKind == "run" && (m.Purpose == "note" || m.Purpose == "archive") {
			m.OriginGroup = caller.RunLabel
		}
		if m.Purpose == "handoff" {
			// Retire the old bridge only if its replacement commits. Its
			// text remains private and is never revived by a later deletion.
			if _, err := tx.Exec(`UPDATE bot_memories SET purpose=CASE purpose WHEN 'handoff' THEN 'retired' ELSE 'archive' END
				WHERE agent_id=? AND source='agent' AND purpose IN ('handoff','note')`, agent); err != nil {
				return err
			}
		} else {
			// A retried write must not consume another slot. Never let a
			// client deduplicate into an owner's record or a retired bridge.
			err := tx.QueryRow(`SELECT id,created_at,updated_at FROM bot_memories
				WHERE agent_id=? AND source=? AND purpose=? AND content=? AND origin_group=? LIMIT 1`, agent, source, m.Purpose, c, m.OriginGroup).Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt)
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			var n int
			if err := tx.QueryRow(`SELECT count(*) FROM bot_memories WHERE agent_id=? AND purpose=?`, agent, m.Purpose).Scan(&n); err != nil {
				return err
			}
			if n >= maxMemories && m.Purpose != "archive" {
				return errf(409, "conflict", "记忆已经有 %d 条了，先删掉过时的", maxMemories)
			}
		}
		_, err := tx.Exec(`INSERT INTO bot_memories(id,agent_id,content,source,created_at,updated_at,purpose,origin_group) VALUES(?,?,?,?,?,?,?,?)`, m.ID, agent, m.Content, m.Source, m.CreatedAt, m.UpdatedAt, m.Purpose, m.OriginGroup)
		return err
	})
	return m, err
}

// memoryOwner returns the agent a memory belongs to, if caller may change it: the agent itself
// (not from a restricted run) or the agent's owner.
func (s *Server) memoryOwner(a *actor, mid string) (string, error) {
	var agent, source, purpose, origin string
	if err := s.db.R.QueryRow(`SELECT agent_id,source,purpose,origin_group FROM bot_memories WHERE id=?`, mid).Scan(&agent, &source, &purpose, &origin); err != nil {
		return "", errf(404, "not_found", "没有这条记忆")
	}
	if a.isHuman() {
		if err := s.ownAgent(s.db.R, a, agent); err != nil {
			return "", errf(404, "not_found", "没有这条记忆")
		}
		return agent, nil
	}
	if source == "owner" || purpose == "handoff" || purpose == "retired" || purpose == "review" || a.ID != agent || opsAllowed(a) != nil ||
		(a.TokenKind == "run" && purpose != "preference" && (origin == "" || origin != a.RunLabel)) {
		return "", errf(404, "not_found", "没有这条记忆")
	}
	return agent, nil
}

func (s *Server) getAgentMemories(c *ctx) (any, error) {
	id := c.r.PathValue("id")
	if err := s.ownAgent(s.db.R, c.a, id); err != nil {
		return nil, err
	}
	ms, err := s.memories(id, false)
	if err != nil {
		return nil, err
	}
	out := []obj{}
	for _, m := range ms {
		out = append(out, m.json())
	}
	return obj{"memories": out}, nil
}

func (s *Server) postAgentMemory(c *ctx) (any, error) {
	id := c.r.PathValue("id")
	if err := s.ownAgent(s.db.R, c.a, id); err != nil {
		return nil, err
	}
	var req struct{ Content string }
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	m, err := s.addMemory(id, req.Content, "owner")
	if err != nil {
		return nil, err
	}
	return obj{"memory": m.json()}, nil
}

func (s *Server) patchMemory(c *ctx) (any, error) {
	mid := c.r.PathValue("id")
	if _, err := s.memoryOwner(c.a, mid); err != nil {
		return nil, err
	}
	var req struct{ Content, Purpose string }
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	if req.Purpose != "" {
		// Only the owner can resolve or reopen a review. Neither state
		// publishes the text or promotes it to standing instructions.
		if !c.a.isHuman() || req.Content != "" || (req.Purpose != "archive" && req.Purpose != "review") {
			return nil, errf(404, "not_found", "没有这条记忆")
		}
		r, err := s.db.W.Exec(`UPDATE bot_memories SET purpose=? WHERE id=? AND source='agent' AND purpose IN ('review','archive')`, req.Purpose, mid)
		if err != nil {
			return nil, err
		}
		if n, err := r.RowsAffected(); err != nil || n != 1 {
			return nil, errf(404, "not_found", "没有这条记忆")
		}
		return obj{}, nil
	}
	content, err := cleanMemory(req.Content)
	if err != nil {
		return nil, err
	}
	// Editing a past handoff must never reactivate it or confirm a reset.
	purpose := memoryPurpose(content, "agent")
	if _, err := s.db.W.Exec(`UPDATE bot_memories SET content=?,updated_at=?,purpose=CASE
		WHEN source='owner' THEN 'owner' WHEN purpose IN ('review','archive','retired') THEN purpose
		WHEN ?='handoff' AND purpose<>'handoff' THEN 'retired'
		ELSE ? END WHERE id=?`, content, now(), purpose, purpose, mid); err != nil {
		return nil, err
	}
	return obj{}, nil
}

func (s *Server) deleteMemory(c *ctx) (any, error) {
	mid := c.r.PathValue("id")
	if _, err := s.memoryOwner(c.a, mid); err != nil {
		return nil, err
	}
	_, err := s.db.W.Exec(`DELETE FROM bot_memories WHERE id=?`, mid)
	return obj{}, err
}

// ---- helpers and the workspace ----

func (s *Server) helpersOf(bot string) []obj {
	rows, err := s.db.R.Query(`SELECT h.helper_id,p.display_name,COALESCE(p.platform,'') FROM bot_helpers h JOIN principals p ON p.id=h.helper_id
		WHERE h.bot_id=? AND p.deleted_at IS NULL ORDER BY h.created_at`, bot)
	if err != nil {
		return []obj{}
	}
	defer rows.Close()
	out := []obj{}
	for rows.Next() {
		var id, name, platform string
		rows.Scan(&id, &name, &platform)
		out = append(out, obj{"id": id, "name": name, "platform": platform})
	}
	return out
}

// botsOf lists the bots agent works for, with their workspaces.
func (s *Server) botsOf(agent string) []obj {
	rows, err := s.db.R.Query(`SELECT h.bot_id,p.display_name,COALESCE(g.id,'') FROM bot_helpers h JOIN principals p ON p.id=h.bot_id
		LEFT JOIN groups g ON g.work_of=h.bot_id WHERE h.helper_id=? AND p.deleted_at IS NULL`, agent)
	if err != nil {
		return []obj{}
	}
	defer rows.Close()
	out := []obj{}
	for rows.Next() {
		var id, name, ws string
		rows.Scan(&id, &name, &ws)
		out = append(out, obj{"id": id, "name": name, "workspaceId": ws})
	}
	return out
}

func (s *Server) workspaceOf(bot string) string {
	var gid string
	s.db.R.QueryRow(`SELECT id FROM groups WHERE work_of=?`, bot).Scan(&gid)
	return gid
}

// PUT /agents/{id}/helpers {helperIds}: the owner sets the bot's helpers. The workspace is made on
// first use; helpers join it and get a grant so the bot commands them there (only there).
func (s *Server) putHelpers(c *ctx) (any, error) {
	bot := c.r.PathValue("id")
	if err := s.ownAgent(s.db.R, c.a, bot); err != nil {
		return nil, err
	}
	var req struct {
		HelperIDs []string `json:"helperIds"`
	}
	if err := c.decode(&req); err != nil {
		return nil, err
	}
	if err := s.tx(func(tx *sql.Tx, after *[]func()) error {
		return s.setHelpers(tx, after, c.a, bot, req.HelperIDs)
	}); err != nil {
		return nil, err
	}
	a, err := s.agentJSON(bot)
	return obj{"agent": a}, err
}

// setHelpers makes helperIDs the bot's helpers (owner's agents only): the workspace is made on first
// use, helpers join it and get the grants that let the bot command them there (only there).
func (s *Server) setHelpers(tx *sql.Tx, after *[]func(), owner *actor, bot string, helperIDs []string) error {
	if err := s.ownAgent(tx, owner, bot); err != nil {
		return err
	}
	if len(helperIDs) > maxHelpers {
		return badRequest("一个 bot 最多 %d 个手下", maxHelpers)
	}
	want := map[string]bool{}
	for _, h := range helperIDs {
		if h == bot {
			return badRequest("bot 不能是自己的手下")
		}
		if err := s.ownAgent(tx, owner, h); err != nil {
			return badRequest("手下必须是你自己的 agent")
		}
		var isBot int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM bot_helpers WHERE bot_id=? AND helper_id=?`, h, bot).Scan(&isBot); err != nil {
			return err
		}
		if isBot > 0 {
			return badRequest("%s 已经把这个 bot 当手下了，不能互为手下", s.principalName(tx, "", h))
		}
		want[h] = true
	}

	ws, err := workspaceID(tx, owner.ID, bot)
	if err != nil {
		return err
	}
	if ws == "" && len(want) > 0 {
		ws, err = s.newWorkspace(tx, after, owner.ID, bot, s.principalName(tx, "", bot))
		if err != nil {
			return err
		}
	}
	cur, err := scanStrings(tx.Query(`SELECT helper_id FROM bot_helpers WHERE bot_id=?`, bot))
	if err != nil {
		return err
	}
	for _, h := range cur {
		if want[h] {
			delete(want, h)
			continue
		}
		if _, err := tx.Exec(`DELETE FROM bot_helpers WHERE bot_id=? AND helper_id=?`, bot, h); err != nil {
			return err
		}
		if ws != "" {
			// removeMember unassigns tasks even when the workspace itself survives.
			if err := checkDeparture(tx, ws, h); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM grants WHERE group_id=? AND ((agent_id=? AND user_id=?) OR (agent_id=? AND user_id=?))`, ws, h, bot, bot, h); err != nil {
				return err
			}
			if err := s.removeMember(tx, after, ws, h, s.t(" 不再是手下，离开了工作区")); err != nil {
				return err
			}
		}
	}
	for h := range want {
		if _, err := tx.Exec(`INSERT INTO bot_helpers(bot_id,helper_id,created_at) VALUES(?,?,?)`, bot, h, now()); err != nil {
			return err
		}
		if err := s.joinReport(tx, after, ws, bot, h); err != nil {
			return err
		}
	}
	if ws != "" {
		if _, err := s.dissolveIfEmpty(tx, after, bot, ws); err != nil {
			return err
		}
	}
	*after = append(*after, func() { s.hub.sendHumans(owner.ID, encodeEvent(0, "groups", obj{})) })
	return nil
}

// sweepEmptyWorkspaces (v1.6.2): dissolve every workspace whose bot has no helper left. Run once at
// startup for the workspaces left behind before this version; idempotent, it logs each one it removed.
func (s *Server) sweepEmptyWorkspaces() {
	rows, err := s.db.R.Query(`SELECT g.id,g.work_of,COALESCE(p.display_name,'') FROM groups g LEFT JOIN principals p ON p.id=g.work_of
		WHERE g.work_of IS NOT NULL AND g.work_of <> ''
		AND NOT EXISTS (SELECT 1 FROM bot_helpers h JOIN principals hp ON hp.id=h.helper_id WHERE h.bot_id=g.work_of AND hp.deleted_at IS NULL)`)
	if err != nil {
		return
	}
	type ws struct{ gid, bot, name string }
	var list []ws
	for rows.Next() {
		var w ws
		if rows.Scan(&w.gid, &w.bot, &w.name) == nil {
			list = append(list, w)
		}
	}
	rows.Close()
	for _, w := range list {
		var removed bool
		err := s.tx(func(tx *sql.Tx, after *[]func()) error {
			var err error
			removed, err = s.dissolveIfEmpty(tx, after, w.bot, w.gid)
			return err
		})
		if err != nil {
			s.log.Error("解散空工作区失败", "group", w.gid, "bot", w.bot, "err", err)
			continue
		}
		if !removed {
			continue
		}
		s.log.Info("解散了没有手下的工作区", "group", w.gid, "bot", w.bot, "name", w.name)
	}
}

// workspaceBot: the bot whose workspace gid is ("" for ordinary groups).
func (s *Server) workspaceBot(q querier, gid string) string {
	var bot sql.NullString
	q.QueryRow(`SELECT work_of FROM groups WHERE id=?`, gid).Scan(&bot)
	return bot.String
}

// ---- MCP tools ----

func (s *Server) toolMemoryWrite(a *actor, args toolArgs) obj {
	if err := opsAllowed(a); err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	m, err := s.saveMemory(a.ID, args.Content, "agent", a)
	if err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	if m.Purpose == "note" || m.Purpose == "archive" {
		return toolText(s.ta(a, "已记下（%s），仅供本人检索。项目事实请在获准的项目群维护。", m.ID))
	}
	return toolText(s.ta(a, "已记下（%s）。", m.ID))
}

func (s *Server) toolMemoryList(a *actor, args toolArgs) obj {
	if err := opsAllowed(a); err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	q := strings.ToLower(strings.TrimSpace(args.Query))
	ms, err := s.memories(a.ID, q == "")
	if err != nil {
		return toolErr(s.ta(a, "读取记忆失败"))
	}
	var b strings.Builder
	n := 0
	private := s.ownerMemoryContext(a)
	for _, m := range ms {
		if !private && m.Source != "owner" && m.Purpose != "preference" &&
			(m.Purpose == "review" || m.OriginGroup == "" || m.OriginGroup != a.RunLabel) {
			continue
		}
		if q != "" && m.ID != q && !strings.Contains(strings.ToLower(m.Content), q) {
			continue
		}
		n++
		fmt.Fprintf(&b, "\n%s [%s %s] %s", m.ID, m.Purpose, time.UnixMilli(m.UpdatedAt).In(s.loc).Format("01-02"), m.Content)
	}
	if n == 0 {
		if q != "" {
			return toolText(s.ta(a, "没有匹配「%s」的记忆。", args.Query))
		}
		return toolText(s.ta(a, "没有记忆。"))
	}
	return toolText(s.ta(a, "你的记忆（%d 条，新→旧）：%s", n, b.String()))
}

func (s *Server) toolMemoryForget(a *actor, args toolArgs) obj {
	if err := opsAllowed(a); err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	id := strings.TrimSpace(args.MemoryID)
	if _, err := s.memoryOwner(a, id); err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	if _, err := s.db.W.Exec(`DELETE FROM bot_memories WHERE id=?`, id); err != nil {
		return toolErr(s.ta(a, "删除失败"))
	}
	return toolText(s.ta(a, "已删除 %s", id))
}

// delegate: the bot posts the task to a helper in its workspace (with an @, which wakes the
// helper when allowed) and records it as a todo task assigned to the helper.
func (s *Server) toolDelegate(a *actor, args toolArgs) obj {
	if err := opsAllowed(a); err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	ws := s.workspaceOf(a.ID)
	helpers := s.helpersOf(a.ID)
	if ws == "" || len(helpers) == 0 {
		return toolErr(s.ta(a, "你还没有下属：owner 要先在「组织架构」里把别的 agent 设成你的下属"))
	}
	who := strings.TrimPrefix(strings.TrimSpace(args.Helper), "@")
	var helper obj
	for _, h := range helpers {
		if h["id"] == who || strings.EqualFold(h["name"].(string), who) || strings.EqualFold(s.principalName(s.db.R, ws, h["id"].(string)), who) {
			helper = h
			break
		}
	}
	if helper == nil {
		var names []string
		for _, h := range helpers {
			names = append(names, s.principalName(s.db.R, ws, h["id"].(string)))
		}
		return toolErr(s.ta(a, "没有这个手下：%s。你的手下：%s", who, strings.Join(names, s.ta(a, "、"))))
	}
	task := strings.TrimSpace(args.Task)
	if task == "" || utf8.RuneCountInString(task) > 8000 {
		return toolErr(s.ta(a, "task 1 到 8000 字：写清楚要做什么、交付什么、验收标准"))
	}
	if _, err := taskGoal(taskGoalArg(args)); err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	if reviewer := taskReviewerArg(args); reviewer != "" {
		if err := checkTaskMember(s.db.R, ws, reviewer); err != nil {
			return toolErrFrom(s.actorLang(a), err)
		}
	}
	hid := helper["id"].(string)
	nick := s.principalName(s.db.R, ws, hid)
	if args.SourceGroupID != "" && (args.SourceGroupID != a.RunLabel || args.SourceSeq <= 0) || args.SourceSeq < 0 {
		return toolErr(s.ta(a, "跨群来源必须同时指定有效的来源群和消息序号"))
	}
	var origin taskOrigin
	if args.SourceSeq > 0 {
		origin = taskOrigin{a.RunLabel, int64(args.SourceSeq)}
	}
	if !validRisk(strings.TrimSpace(args.Risk)) {
		return toolErr(s.ta(a, "risk 只能是 low、medium 或 high"))
	}
	riskLine := ""
	if k := map[string]string{
		"low":    i18n.K("\n风险：低。自查通过（测试和自动检查都过）就直接交付，不用等验收。"),
		"medium": i18n.K("\n风险：中。交付时附自检结果，会验收一次。"),
		"high":   i18n.K("\n风险：高。先说方案再动手；交付时附完整自检和影响范围，会逐项验收。"),
	}[strings.TrimSpace(args.Risk)]; k != "" {
		riskLine = s.ta(a, k)
	}
	if goal := taskGoalArg(args); goal != "" {
		riskLine += "\n" + s.ta(a, "业务目标 %s", goal)
	}
	if boolOr(args.IndependentReview, false) || taskReviewerArg(args) != "" || strings.TrimSpace(args.Risk) == "high" {
		riskLine += "\n" + s.ta(a, "需要独立审核。请用 deliverySeq 关联你实际发出的交付消息，交由另一人审核。")
	}
	text := "@" + nick + " " + task + riskLine + s.ta(a, "\n\n做完后在这里回复交付（写清楚改了什么、结果在哪、怎么验证）。")
	title := strings.SplitN(task, "\n", 2)[0]
	if utf8.RuneCountInString(title) > 80 {
		title = string([]rune(title)[:79]) + "…" // i18n-ignore: ellipsis
	}
	var t obj
	req := sendReq{Text: text, Mentions: []string{hid}, IgnoreNew: true, OpKey: compactKey(a, "delegate", ws, args), dispatchSeq: int64(args.SourceSeq)}
	var assignment string
	if a.compactMCP && args.ParentTaskID != "" && repairWorker(a.ID) == hid {
		assignment = store.NewID("t_")
		kind := "work_assignment"
		if args.ruling != nil {
			kind = "work_check"
		}
		req.meta = obj{"type": kind, "taskId": assignment, "agentId": hid}
	}
	if args.ruling != nil {
		req.OpKey = fmt.Sprintf("ruling:%s:%d:dispatch", args.ruling.task, args.ruling.version)
	}
	req.saveTask = func(tx *sql.Tx, after *[]func(), seq int64) error {
		if args.ruling != nil {
			if err := s.checkRuling(tx, *args.ruling); err != nil {
				return err
			}
			if hid != args.ruling.worker || a.ID != args.ruling.lead {
				return controlDenied()
			}
		}
		if s.workspaceBot(tx, ws) != a.ID || !directBoss(tx, hid, a.ID) {
			return errForbidden()
		}
		note := s.ta(a, "派活：#%d", seq)
		var err error
		t, err = s.createTaskTx(tx, after, a, ws, newTask{assignmentID: assignment, taskDependencies: args.taskDependencies, delegation: true, ParentTaskID: args.ParentTaskID, Title: title, Note: note, Status: "todo", Assignee: &hid, SourceGroupID: ws, origin: origin, SourceSeq: seq, Risk: strings.TrimSpace(args.Risk), Goal: taskGoalArg(args), IndependentReview: boolOr(args.IndependentReview, false), ReviewerID: taskReviewerArg(args)})
		if err == nil && args.ruling != nil {
			r := args.ruling
			result, e := tx.Exec("UPDATE work_rulings SET state='dispatched',child_id=? WHERE task_id=? AND version=? AND decision_seq=? AND state='approve'", t["id"], r.task, r.version, r.decision)
			if e != nil {
				return e
			}
			if n, _ := result.RowsAffected(); n != 1 {
				return controlDenied()
			}
		}
		return err
	}
	res, err := s.postMessage(a, nil, ws, req)
	if err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	seq := res["message"].(obj)["seq"].(int64)
	if res["duplicate"] == true {
		var taskID string
		if err := s.db.R.QueryRow("SELECT id FROM tasks WHERE group_id=? AND source_seq=? AND assignee_id=? AND created_by=? ORDER BY created_at,id LIMIT 1", ws, seq, hid, a.ID).Scan(&taskID); err != nil || res["message"].(obj)["recalled"] == true {
			return toolErr(s.ta(a, "原卡已交付、暂停或结束，请核对原卡后再处理。"))
		}
		row, err := s.loadTask(s.db.R, taskID)
		if err != nil || row.GroupID != ws || row.CreatedBy != a.ID || row.AssigneeID != hid {
			return toolErrFrom(s.actorLang(a), errNotFound())
		}
		return s.compactReceipt(a, ws, res, row.json(), "")
	}
	finish := func(text string) obj {
		if a.compactMCP {
			return s.compactReceipt(a, ws, res, t, text)
		}
		return toolText(text)
	}
	queued := slices.Contains(res["woken"].([]string), hid)
	result := s.ta(a, "已发到 %s，#%d", ws, seq)
	if queued && s.canCommand(s.db.R, a.ID, hid, ws) {
		result = s.ta(a, "已派给 @%s（工作区 %s #%d），尚未确认接单。", nick, ws, seq)
	}
	result += s.wakeReceipt(a, ws, res)
	taskID := t["id"].(string)
	result += s.ta(a, "，任务 %v", taskID) + dependencyReceipt(t)
	if opsCommander(a) && s.builtinFor(a, "wake_me") {
		// One check beyond the helper's batching window. Never poll indefinitely.
		delay := 30 + int(s.wakePolicy(hid).batch/time.Minute)
		al, err := s.setAlarm(a, ws, alarmReq{TaskID: taskID, InMinutes: flexInt(delay)}, hid)
		if err == nil {
			// Fork-local: a delegated title may carry a 【主线·事项·步骤】 prefix too; advise when new.
			return finish(s.withWorkstreamHint(a, result+s.ta(a, "。已设一次跟进 %s（%s），完成或改派后自动取消。", al["id"], time.UnixMilli(al["fireAt"].(int64)).In(s.loc).Format(time.RFC3339)), title))
		}
	}
	return finish(s.withWorkstreamHint(a, result+s.ta(a, "。未能自动安排跟进，请核对定时权限、名额和任务状态。"), title))
}

// Only server-generated ids and reason codes go into the diagnostic. A queued
// wake is neither a confirmed delivery nor proof the recipient may execute.
func (s *Server) wakeReceipt(a *actor, gid string, res obj) string {
	var b strings.Builder
	if hint, ok := res["mentionHint"].(string); ok {
		b.WriteString(" " + hint)
	}
	for _, x := range res["notWoken"].([]obj) {
		b.WriteString(s.ta(a, " 未唤醒 %s（%s）。核对路由、限制或改派，不要重复发送。", x["id"], x["reason"]))
	}
	for _, id := range res["woken"].([]string) {
		if !s.canCommand(s.db.R, a.ID, id, gid) {
			b.WriteString(s.ta(a, " %s 仅排队收到信息，你在本群无权指挥它执行。", id))
		} else {
			b.WriteString(s.ta(a, " 已排队唤醒 %s，待确认接单。", id))
		}
	}
	return b.String()
}

// send_message: post to a group the agent is in (a bot reporting back from its workspace, or any
// agent that needs to say something in another group). Restricted runs never see it.
func (s *Server) toolSendMessage(a *actor, args toolArgs) obj {
	if err := opsAllowed(a); err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	gid := strings.TrimSpace(args.GroupID)
	if gid == "" {
		return toolErr(s.ta(a, "缺少 groupId"))
	}
	text := strings.TrimSpace(args.Text)
	req := sendReq{Text: text, IgnoreNew: true, Covers: args.Covers, Response: args.Response, OpKey: compactKey(a, "send", gid, args)}
	if req.Response == "final" && repairWorker(a.ID) != "" {
		req.Response = ""
	}
	if args.ReplyTo > 0 {
		r := int64(args.ReplyTo)
		req.ReplyTo = &r
	}
	res, err := s.postMessage(a, nil, gid, req)
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.code == "silent" {
			return toolErr(s.ta(a, "这条是静默标记，没有发出"))
		}
		return toolErrFrom(s.actorLang(a), err)
	}
	result := s.ta(a, "已发到 %s，#%d", gid, res["message"].(obj)["seq"]) + s.wakeReceipt(a, gid, res)
	if a.compactMCP {
		return s.compactReceipt(a, gid, res, nil, result)
	}
	return toolText(result)
}

// ---- models the listener reports (v0.7.0 dropdown) ----

func cleanModels(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range in {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] || !modelRe.MatchString(m) {
			continue
		}
		seen[m] = true
		out = append(out, m)
		if len(out) >= maxReportedModel {
			break
		}
	}
	return out
}

func (s *Server) reportedModels(id string) []string {
	var raw sql.NullString
	s.db.R.QueryRow(`SELECT runtime_models FROM principals WHERE id=?`, id).Scan(&raw)
	out := []string{}
	if raw.Valid {
		json.Unmarshal([]byte(raw.String), &out)
	}
	return out
}

// ---- CLIs the listener reports installed (v1.6.0) ----

// cleanClis keeps only the known CLIs, in the order they were sent.
func cleanClis(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, c := range in {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] || !runAgents[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

func (s *Server) reportedClis(id string) []string {
	var raw sql.NullString
	s.db.R.QueryRow(`SELECT runtime_clis FROM principals WHERE id=?`, id).Scan(&raw)
	out := []string{}
	if raw.Valid {
		json.Unmarshal([]byte(raw.String), &out)
	}
	return out
}
