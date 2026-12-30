package server

import (
	"database/sql"
	"strconv"
	"strings"

	"pichat/internal/i18n"
)

// Optional build binding: room=leadA,leadB,lastLegacySeq. The boundary
// must stay fixed across releases so a reconnect cannot reclassify an old
// refusal. The room must also be bound to its existing decision agent.
var commandRelay string

const relayTurns = 10
const resumeRelay = "【继续接力】" // i18n-ignore: exact protocol marker
const pauseRelay = "【暂停接力】"  // i18n-ignore: exact protocol marker

type relayPair struct {
	room, left, right, arbiter string
	after                      int64
}

func relayFor(room string) (relayPair, bool) {
	gid, spec, ok := strings.Cut(commandRelay, "=")
	if !ok || room == "" || room != gid {
		return relayPair{}, false
	}
	fields := strings.Split(spec, ",")
	if len(fields) != 3 {
		return relayPair{}, false
	}
	n, err := strconv.ParseInt(fields[2], 10, 64)
	r := relayPair{room, fields[0], fields[1], decisionAgent(room), n}
	return r, err == nil && n > 0 && r.arbiter != "" && r.left != r.right && !r.member(r.arbiter) && repairWorker(r.left) != "" && repairWorker(r.right) != ""
}

func isRelayArbiter(id string) bool {
	room, _, _ := strings.Cut(commandRelay, "=")
	r, ok := relayFor(room)
	return ok && id == r.arbiter
}

func (r relayPair) member(id string) bool { return id == r.left || id == r.right }

func (r relayPair) matches(from, to string, seq int64) bool {
	return seq > r.after && from != to && r.member(from) && r.member(to)
}

// Only a server-authored stop or a validated arbiter reply carries this
// marker. A regular mention, quoted text, or an unrelated decision cannot
// change the window. History is evaluated at the original message sequence.
func (r relayPair) boundary(q querier, through int64) (int64, string, error) {
	var seq int64
	var state string
	err := q.QueryRow(`SELECT m.seq,coalesce(json_extract(m.meta,'$.relayState'),'')
 FROM messages m LEFT JOIN principals p ON p.id=m.author_id
 WHERE m.group_id=?1 AND m.seq>?2 AND (?3=0 OR m.seq<=?3) AND
 (p.kind='human' OR (json_extract(m.meta,'$.relayPair')=?4 AND
 ((m.kind='system' AND m.author_id IS NULL AND json_extract(m.meta,'$.relayState')='held')
 OR (m.author_id=?5 AND json_extract(m.meta,'$.relayState')='resume'))))
 ORDER BY m.seq DESC LIMIT 1`, r.room, r.after, through, commandRelay, r.arbiter).Scan(&seq, &state)
	if err == sql.ErrNoRows {
		return r.after, "", nil
	}
	return seq, state, err
}

func (r relayPair) limitAt(q querier, seq int64) int {
	start, state, err := r.boundary(q, seq)
	if err != nil || state == "held" {
		return relayTurns
	}
	var over bool
	err = q.QueryRow(`SELECT EXISTS(SELECT 1 FROM mentions t JOIN messages m ON m.group_id=t.group_id AND m.seq=t.seq
 WHERE t.group_id=?1 AND t.seq>?2 AND t.seq<=?3 AND t.reason IN ('mention','reply')
 AND ((m.author_id=?4 AND t.target_id=?5) OR (m.author_id=?5 AND t.target_id=?4))
 LIMIT 1 OFFSET ?6)`, r.room, start, seq, r.left, r.right, relayTurns).Scan(&over)
	if err != nil || over {
		return relayTurns
	}
	return 0
}

// Recheck the same three active members, their common owner and the
// existing grants at dispatch, token redemption and decision time.
func (r relayPair) eligible(s *Server, q querier) bool {
	var ok bool
	err := q.QueryRow(`SELECT count(*)=3 AND count(distinct p.owner_id)=1 AND
 count(distinct CASE WHEN p.id<>?4 THEN p.org_id END)=2
 FROM members m JOIN principals p ON p.id=m.principal_id JOIN principals h ON h.id=p.owner_id
 WHERE m.group_id=?1 AND p.id IN (?2,?3,?4) AND p.kind='agent' AND p.disabled=0 AND p.deleted_at IS NULL AND p.successor_id IS NULL
 AND h.kind='human' AND h.disabled=0 AND h.deleted_at IS NULL`, r.room, r.left, r.right, r.arbiter).Scan(&ok)
	if err != nil || !ok {
		return false
	}
	for _, lead := range []string{r.left, r.right} {
		if !s.canCommand(q, lead, r.arbiter, r.room) || !s.canCommand(q, r.arbiter, lead, r.room) {
			return false
		}
	}
	return s.canCommand(q, r.left, r.right, r.room) && s.canCommand(q, r.right, r.left, r.room)
}

func (r relayPair) pending(s *Server, q querier, n int64) bool {
	seq, state, err := r.boundary(q, 0)
	if err != nil || state != "held" || n != seq || !r.eligible(s, q) {
		return false
	}
	var ok bool
	err = q.QueryRow(`SELECT EXISTS(SELECT 1 FROM messages m JOIN principals a ON a.id=?3
 JOIN principals x ON x.id=?4 JOIN principals y ON y.id=?5
 WHERE m.group_id=?1 AND m.seq=?2 AND m.kind='system' AND m.author_id IS NULL AND m.recalled_at IS NULL
 AND json_extract(m.meta,'$.type')='pm_relay' AND json_extract(m.meta,'$.agentId')=a.id
 AND m.authority_version=a.handoff_note_seq AND json_extract(m.meta,'$.leftEpoch')=x.handoff_note_seq
 AND json_extract(m.meta,'$.rightEpoch')=y.handoff_note_seq)`, r.room, n, r.arbiter, r.left, r.right).Scan(&ok)
	return err == nil && ok
}

func (s *Server) relayCommand(q querier, gid string, n int64, id string) bool {
	r, ok := relayFor(gid)
	if !ok || id != r.arbiter || !r.pending(s, q, n) {
		return false
	}
	paused, err := r.paused(q, n)
	return err == nil && !paused
}

func (r relayPair) paused(q querier, n int64) (bool, error) {
	var paused bool
	err := q.QueryRow("SELECT EXISTS(SELECT 1 FROM messages WHERE group_id=? AND author_id=? AND reply_to=? AND json_extract(meta,'$.relayState')='pause')", r.room, r.arbiter, n).Scan(&paused)
	return paused, err
}

func (s *Server) relayNotice(tx *sql.Tx, after *[]func(), r relayPair, source int64, reason string) error {
	_, state, err := r.boundary(tx, 0)
	if err != nil || state == "held" {
		return err
	}
	var x, y int64
	if err = tx.QueryRow("SELECT a.handoff_note_seq,b.handoff_note_seq FROM principals a JOIN principals b ON b.id=?2 WHERE a.id=?1", r.left, r.right).Scan(&x, &y); err != nil {
		return err
	}
	// A single addressed system notification replaces the old human-only
	// notice. No failed message is resent, and no additional PM wake is issued.
	meta := obj{"type": "pm_relay", "relayPair": commandRelay, "relayState": "held", "agentId": r.arbiter, "commander": true, "sourceSeq": source, "reason": reason, "leftEpoch": x, "rightEpoch": y}
	text := s.t("两位主管的接力已到上限，原消息 #%d 未唤醒对方。请核对任务、最新授权和已接单情况，自行决定。用 message 工具（action=send，replyTo 取本条通知序号）回复。继续时以【继续接力】开头并点名需要行动的主管，写明下一步和停止条件。暂停时以【暂停接力】开头，不点名并说明原因。无新工作就暂停，不重放旧消息，不扩大业务授权。每轮最多互叫 %d 次。", source, relayTurns)
	seq, err := s.systemMessageFor(tx, after, r.room, text, meta, r.arbiter)
	if err != nil {
		return err
	}
	*after = append(*after, func() { s.wk.schedule(r.arbiter, r.room, "mention", seq, 0, true) })
	return nil
}

func relayInRun(q querier, a *actor, n int64) bool {
	var saw bool
	if err := q.QueryRow(`SELECT EXISTS(SELECT 1 FROM run_directions x WHERE agent_id=?1 AND execution_id=?2 AND group_id=?3 AND through_seq>=?4
 AND NOT EXISTS (SELECT 1 FROM messages p WHERE p.group_id=?3 AND p.reply_to=?4 AND p.author_id=?1 AND p.seq>=x.through_seq
 AND json_extract(p.meta,'$.relayState')='pause'))`, a.ID, a.ExecutionID, a.RunLabel, n).Scan(&saw); err != nil {
		return false
	}
	return saw
}

// A paused notice is no longer an inbox trigger. Make the reply target
// discoverable on fresh evidence without waking the arbiter again.
func (s *Server) relayStatus(a *actor) obj {
	r, ok := relayFor(a.RunLabel)
	if !ok || a.ID != r.arbiter || !opsCommander(a) {
		return nil
	}
	q := s.db.R
	n, state, err := r.boundary(q, 0)
	if err != nil || state != "held" || !r.pending(s, q, n) || !relayInRun(q, a, n) || checkDirections(q, a) != nil {
		return nil
	}
	paused, err := r.paused(q, n)
	if err != nil {
		return nil
	}
	status := "pending"
	if paused {
		status = "paused"
	}
	return obj{"state": status, "replyTo": n}
}

// Returning true starts a new hop chain only for the specific decision
// addressed to the selected leads. All normal dispatch budgets still apply.
func (s *Server) decideRelay(tx *sql.Tx, a *actor, gid string, req *sendReq, targets []target, all bool) (bool, error) {
	r, ok := relayFor(gid)
	if !ok || req.ReplyTo == nil || !a.isAgent() {
		return false, nil
	}
	var kind string
	if err := tx.QueryRow("SELECT coalesce(json_extract(meta,'$.type'),'') FROM messages WHERE group_id=? AND seq=?", gid, *req.ReplyTo).Scan(&kind); err != nil {
		return false, err
	}
	if kind != "pm_relay" {
		return false, nil
	}
	n := *req.ReplyTo
	if a.ID != r.arbiter || !opsCommander(a) || a.RunLabel != gid || a.ExecutionID == "" || req.meta != nil || req.saveTask != nil || req.saveDecision != nil || all || len(req.Files) > 0 || len(req.Covers) > 0 || !r.pending(s, tx, n) {
		return false, controlDenied()
	}
	if err := checkDirections(tx, a); err != nil {
		return false, err
	}
	if !relayInRun(tx, a, n) {
		return false, controlDenied()
	}
	text := strings.TrimSpace(req.Text)
	action := ""
	switch {
	case (strings.HasPrefix(text, resumeRelay) || strings.HasPrefix(text, "[relay:continue]")) && len(targets) > 0:
		for _, t := range targets {
			if !r.member(t.id) || t.reason != "mention" {
				return false, controlDenied()
			}
		}
		action = "resume"
	case (strings.HasPrefix(text, pauseRelay) || strings.HasPrefix(text, "[relay:pause]")) && len(targets) == 0 && s.relayCommand(tx, gid, n, a.ID):
		action = "pause"
	default:
		return false, badRequest("请回复当前接力通知。继续用【继续接力】并点名主管，暂停用【暂停接力】且不要点名。")
	}
	req.meta = obj{"relayState": action, "relayPair": commandRelay}
	return action == "resume", nil
}

var relayToolHelp = i18n.K(" 仅处理当前系统接力通知时，send 的 replyTo 必须是通知序号。继续时以【继续接力】开头并 @ 需行动的主管，暂停时以【暂停接力】开头且不点名。暂停后有新依据时，可在新回合用 work_status 的 pmRelay.replyTo 回复原通知继续。只恢复沟通，不代表批准业务。")
