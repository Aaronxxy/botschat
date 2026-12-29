package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Explicit build binding of a coordination room to its assigned arbiter.
// Display names, user text and approvals in other rooms confer no authority.
var decisionRoute string

func decisionAgent(gid string) string {
	room, actor, ok := strings.Cut(decisionRoute, "=")
	if !ok || room == "" || room != gid {
		return ""
	}
	return actor
}

type workRuling struct {
	workspace                                                                          string
	evidence                                                                           int64
	task, room, lead, arbiter, worker, state, child                                    string
	version, request, decision, leadEpoch, arbiterEpoch, workerEpoch, created, expires int64
}

// A check request evaluates the card's durable provenance, not whether its
// original instruction happened to fit in this run's recent message range.
// The sender's current authority is still required. A later real direction
// is checked separately by checkDirections and checkRuling.
func (s *Server) rulingProposalSource(q querier, a *actor, t *taskRow) error {
	if !compactEligible(a) {
		return controlDenied()
	}
	if t == nil || !t.SourceSeq.Valid || t.SourceSeq.Int64 <= 0 {
		return errf(409, "ruling_source", "卡片缺少有效的指令来源。")
	}
	var from, body string
	var direction bool
	err := q.QueryRow(`SELECT m.author_id,m.body,m.author_id<>?5 OR EXISTS(
 SELECT 1 FROM direct_requests d WHERE d.group_id=m.group_id AND d.seq=m.seq AND d.agent_id=?3 AND d.owner_direction=1)
 FROM messages m
 JOIN run_directions x ON x.group_id=m.group_id AND x.agent_id=?3 AND x.execution_id=?4 AND x.through_seq>=m.seq
 JOIN mentions target ON target.group_id=m.group_id AND target.seq=m.seq
 JOIN members member ON member.group_id=m.group_id AND member.principal_id=m.author_id
 WHERE m.group_id=?1 AND m.seq=?2 AND m.kind='text' AND m.recalled_at IS NULL
 AND target.target_id=?3 AND target.hop_stopped=0 AND `+viaCommandsSQL("m"),
		t.GroupID, t.SourceSeq.Int64, a.ID, a.ExecutionID, a.OwnerID).Scan(&from, &body, &direction)
	if err == sql.ErrNoRows {
		return errf(409, "ruling_source", "来源消息已失效或超出本轮已读范围，请核对原始指令。")
	}
	if err != nil {
		return err
	}
	if !direction || inquiryOnly(body) {
		return errf(409, "ruling_source", "卡片来源为询问或确认，请核对原始任务指令。")
	}
	if !s.canCommand(q, from, a.ID, t.GroupID) || pilotPeerStop(q, t.GroupID, from, a.ID, t.SourceSeq.Int64) > 0 {
		return errf(403, "ruling_source", "原指令来源已不能指挥当前主管。")
	}
	return nil
}

func (s *Server) rulingActors(q querier, r *workRuling) error {
	if r.arbiter == "" || r.arbiter != decisionAgent(r.room) || r.worker == "" || r.worker != repairWorker(r.lead) || r.arbiter == r.lead || r.arbiter == r.worker {
		return controlDenied()
	}
	var workspace string
	err := q.QueryRow(`SELECT l.handoff_note_seq,a.handoff_note_seq,w.handoff_note_seq,ws.id
 FROM principals l JOIN principals a ON a.id=?2 JOIN principals w ON w.id=?3
 JOIN groups g ON g.id=?4 AND g.kind='group' JOIN groups ws ON ws.work_of=l.id
 JOIN principals owner ON owner.id=l.owner_id AND owner.kind='human' AND owner.disabled=0 AND owner.deleted_at IS NULL
 WHERE l.id=?1 AND a.owner_id=l.owner_id AND w.owner_id=l.owner_id
 AND l.disabled=0 AND a.disabled=0 AND w.disabled=0 AND l.deleted_at IS NULL AND a.deleted_at IS NULL AND w.deleted_at IS NULL
 AND l.successor_id IS NULL AND a.successor_id IS NULL AND w.successor_id IS NULL
 AND (SELECT count(*) FROM members WHERE group_id=g.id AND principal_id IN (l.id,a.id,l.owner_id))=3
 AND (SELECT count(*) FROM members WHERE group_id=ws.id AND principal_id IN (l.id,w.id))=2`, r.lead, r.arbiter, r.worker, r.room).Scan(&r.leadEpoch, &r.arbiterEpoch, &r.workerEpoch, &workspace)
	if err != nil || !directBoss(q, r.worker, r.lead) || !s.canCommand(q, r.lead, r.worker, workspace) || !s.canCommand(q, r.lead, r.arbiter, r.room) || !s.canCommand(q, r.arbiter, r.lead, r.room) {
		return errf(403, "ruling_actors", "请核对主管、裁决人和直属工程的群成员身份与有效授权。")
	}
	if r.workspace != "" && r.workspace != workspace {
		return controlDenied()
	}
	r.workspace = workspace
	var valid bool
	if err := q.QueryRow(`SELECT EXISTS(SELECT 1 FROM messages WHERE group_id=? AND seq=? AND kind='text' AND recalled_at IS NULL AND author_id IN (?,?))`, workspace, r.evidence, r.lead, r.worker).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return errf(409, "ruling_evidence", "请核对 evidenceSeq，须指向直属工作区内主管或工程发出且未撤回的证据。")
	}
	return nil
}

func rulingRefusal(reason string) error {
	switch reason {
	case "frozen":
		return errf(409, "ruling_frozen", "卡片已冻结，不能申请核证。")
	case "blocked":
		return errf(409, "ruling_blocked", "卡片受阻，请先核对原阻因。")
	case "closed":
		return errf(409, "ruling_closed", "卡片已交付或结束，请核对交付状态。")
	case "risk":
		return errf(409, "ruling_risk", "核证仅适用于风险等级为 low 或 medium 的卡片。")
	case "goal":
		return errf(409, "ruling_goal", "卡片缺少核证目标。")
	case "type":
		return errf(409, "ruling_type", "该卡片不属于可申请核证的普通任务。")
	case "paused":
		return errf(409, "ruling_paused", "该卡片已暂停跟进或被接管。")
	case "decision":
		return errf(409, "ruling_decision", "卡片已有决定或待决事项，请先核对已有记录。")
	case "child":
		return errf(409, "ruling_child", "还有未完成的子卡，请先核对已有派工。")
	case "dependencies":
		return errf(409, "ruling_dependencies", "卡片的前置任务未满足，请核对依赖状态。")
	case "direction":
		return errf(409, "ruling_direction", "存在更新的 owner 指令，请先核对当前任务范围。")
	}
	return controlDenied()
}

// Only one non-executing check on an existing, unfrozen, owner-directed
// pilot card. Do not interpret chat text as an approval or start a job.
func (s *Server) checkRuling(q querier, r workRuling) error {
	live := r
	if err := s.rulingActors(q, &live); err != nil || live.leadEpoch != r.leadEpoch || live.workerEpoch != r.workerEpoch || live.arbiterEpoch != r.arbiterEpoch || r.expires <= now() {
		return controlDenied()
	}
	// Derive the refusal from the same snapshot that gates the write.
	// Only the proposing lead sees local details. Cross-role checks fail closed.
	var reason string
	var linked bool
	err := q.QueryRow(`SELECT CASE
 WHEN t.freeze_reason<>'' THEN 'frozen'
 WHEN t.status='blocked' OR t.blocked_by<>'' THEN 'blocked'
 WHEN t.status NOT IN ('doing','todo') OR t.delivery_seq<>0 THEN 'closed'
 WHEN t.risk NOT IN ('low','medium') THEN 'risk'
 WHEN t.goal='' THEN 'goal'
 WHEN t.lead_id IS NOT NULL OR t.review_of<>'' OR t.rework_of<>'' OR EXISTS(SELECT 1 FROM swarm_links WHERE task_id=t.id) THEN 'type'
 WHEN EXISTS(SELECT 1 FROM task_checkpoints WHERE task_id=t.id AND tracking<>'active') THEN 'paused'
 WHEN EXISTS(SELECT 1 FROM decisions WHERE task_id=t.id AND status IN ('open','answered')) THEN 'decision'
 WHEN EXISTS(SELECT 1 FROM task_parents x JOIN tasks c ON c.id=x.task_id WHERE x.parent_id=t.id AND c.status<>'done') THEN 'child'
 WHEN EXISTS(SELECT 1 FROM json_each(t.depends_on) d LEFT JOIN tasks dep ON dep.id=d.value AND dep.group_id=t.group_id
   WHERE dep.id IS NULL OR dep.status<>'done' OR dep.freeze_reason<>'') THEN 'dependencies'
 WHEN EXISTS(SELECT 1 FROM direct_requests n JOIN groups g ON n.group_id=g.id WHERE n.agent_id IN (?4,?5) AND n.owner_direction=1
   AND ((n.group_id=t.group_id AND n.seq>t.source_seq) OR (g.kind='dm' AND n.created_at>?6))) THEN 'direction'
 ELSE '' END, EXISTS(SELECT 1 FROM task_returns WHERE task_id=t.id)
 FROM tasks t JOIN principals pm ON pm.id=t.assignee_id
 JOIN messages src ON src.group_id=t.group_id AND src.seq=t.source_seq AND src.recalled_at IS NULL
 JOIN mentions orig ON orig.group_id=src.group_id AND orig.seq=src.seq AND orig.target_id=pm.id AND orig.hop_stopped=0
 WHERE t.id=?1 AND t.scope_version=?2 AND t.group_id=?3 AND t.assignee_id=?4 AND t.created_by IN (pm.id,pm.owner_id)
 AND (src.author_id=pm.owner_id OR src.author_id=?5) AND `+viaCommandsSQL("src"), r.task, r.version, r.room, r.lead, r.arbiter, r.created).Scan(&reason, &linked)
	if err == sql.ErrNoRows {
		return controlDenied()
	}
	if err != nil {
		return err
	}
	if reason != "" {
		if r.request != 0 {
			return controlDenied()
		}
		return rulingRefusal(reason)
	}
	if linked {
		route, err := s.taskReturnRoute(q, r.task, returnForRuling)
		if err != nil || route.lead != r.lead {
			return controlDenied()
		}
	}
	for _, x := range []struct {
		seq      int64
		from, to string
	}{{r.request, r.lead, r.arbiter}, {r.decision, r.arbiter, r.lead}} {
		if x.seq == 0 {
			continue
		}
		var live bool
		if q.QueryRow(`SELECT EXISTS(SELECT 1 FROM messages m JOIN mentions t ON t.group_id=m.group_id AND t.seq=m.seq
 WHERE m.group_id=? AND m.seq=? AND m.author_id=? AND t.target_id=? AND t.hop_stopped=0 AND m.recalled_at IS NULL
 AND json_extract(m.via,'$.tier') IN ('project','full') AND `+viaCommandsSQL("m")+`)`, r.room, x.seq, x.from, x.to).Scan(&live) != nil || !live {
			return controlDenied()
		}
	}
	return nil
}

func loadRuling(q querier, gid string, seq int64, decision bool) (workRuling, error) {
	var r workRuling
	column := "request_seq"
	if decision {
		column = "decision_seq"
	}
	err := q.QueryRow(`SELECT workspace_id,evidence_seq,task_id,version,group_id,lead_id,arbiter_id,worker_id,lead_epoch,arbiter_epoch,worker_epoch,
 request_seq,coalesce(decision_seq,0),state,coalesce(child_id,''),created_at,expires_at FROM work_rulings WHERE group_id=? AND `+column+"=?", gid, seq).
		Scan(&r.workspace, &r.evidence, &r.task, &r.version, &r.room, &r.lead, &r.arbiter, &r.worker, &r.leadEpoch, &r.arbiterEpoch, &r.workerEpoch, &r.request, &r.decision, &r.state, &r.child, &r.created, &r.expires)
	if err == sql.ErrNoRows {
		return r, controlDenied()
	}
	return r, err
}

type rulingInput struct {
	Evidence int64  `json:"evidenceSeq"`
	TaskID   string `json:"taskId"`
	Version  int64  `json:"scopeVersion"`
	Request  int64  `json:"requestSeq"`
	Decision int64  `json:"decisionSeq"`
	Verdict  string `json:"verdict"`
}

func (s *Server) rulingTool(a *actor, op string, raw json.RawMessage) obj {
	fail := func(err error) obj { return toolErrFrom(s.actorLang(a), err) }
	var args rulingInput
	if json.Unmarshal(raw, &args) != nil || !a.compactMCP || !s.compactAllowed(a, op) {
		return fail(controlDenied())
	}
	if op == "dispatch" {
		return s.dispatchRuling(a, args.Decision)
	}
	gid := a.RunLabel
	var r workRuling
	var req sendReq
	req.IgnoreNew = true
	if op == "propose" {
		t, err := s.loadTask(s.db.R, args.TaskID)
		if err != nil || t.GroupID != gid || t.AssigneeID != a.ID {
			return fail(errNotFound())
		}
		if args.Version != t.ScopeVersion {
			return fail(errf(409, "ruling_version", "任务范围已变化，请核对当前版本后再申请。"))
		}
		if err := s.rulingProposalSource(s.db.R, a, t); err != nil {
			return fail(err)
		}
		r = workRuling{evidence: args.Evidence, task: t.ID, room: gid, version: t.ScopeVersion, lead: a.ID, arbiter: decisionAgent(gid), worker: repairWorker(a.ID), created: now(), expires: now() + time.Hour.Milliseconds()}
		if err := s.rulingActors(s.db.R, &r); err != nil {
			return fail(err)
		}
		req.OpKey = fmt.Sprintf("ruling:%s:%d:request", r.task, r.version)
		req.Text = s.ta(a, "请裁决本群任务 %s 版本 %d 的一次只读核证。限直属工程核对已有证据，不批准运行、改动、解冻或发布。", r.task, r.version)
		req.Mentions = []string{r.arbiter}
		req.meta = obj{"type": "work_request", "agentId": r.arbiter, "taskId": r.task, "scopeVersion": r.version}
	} else {
		var err error
		r, err = loadRuling(s.db.R, gid, args.Request, false)
		if err != nil || r.arbiter != a.ID || args.Request <= 0 || !sourceInTurn(s.db.R, a, args.Request) {
			return fail(controlDenied())
		}
		if args.Verdict != "approve" && args.Verdict != "reject" && args.Verdict != "revoke" {
			return fail(controlDenied())
		}
		req.OpKey = fmt.Sprintf("ruling:%s:%d:%s", r.task, r.version, args.Verdict)
		req.Text = s.ta(a, "本群任务 %s 版本 %d 的只读核证裁决为 %s。限原核证范围，不批准运行、改动、解冻或发布。", r.task, r.version, args.Verdict)
		req.Mentions = []string{r.lead}
		req.meta = obj{"type": "work_decision", "agentId": r.lead, "requestSeq": args.Request, "taskId": r.task, "verdict": args.Verdict}
	}
	req.saveTask = func(tx *sql.Tx, after *[]func(), seq int64) error {
		if err := checkDirections(tx, a); err != nil {
			return err
		}
		if err := s.checkRuling(tx, r); err != nil {
			return err
		}
		if op == "propose" {
			_, err := tx.Exec(`INSERT INTO work_rulings(workspace_id,evidence_seq,task_id,version,group_id,lead_id,arbiter_id,worker_id,lead_epoch,arbiter_epoch,worker_epoch,request_seq,expires_at,state,created_at)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,'pending',?)`, r.workspace, r.evidence, r.task, r.version, gid, r.lead, r.arbiter, r.worker, r.leadEpoch, r.arbiterEpoch, r.workerEpoch, seq, r.expires, r.created)
			return err
		}
		expected := "pending"
		if args.Verdict == "revoke" {
			expected = "approve"
		}
		result, err := tx.Exec("UPDATE work_rulings SET decision_seq=?,state=? WHERE group_id=? AND request_seq=? AND state=?", seq, args.Verdict, gid, r.request, expected)
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return controlDenied()
		}
		return nil
	}
	res, err := s.postMessage(a, nil, gid, req)
	if err != nil {
		return fail(err)
	}
	// postMessage replays an OpKey before calling saveTask. Check whether a
	// different reference, a revoked vote or a stale approval owns that key.
	if res["duplicate"] == true {
		seq := res["message"].(obj)["seq"].(int64)
		actual, err := loadRuling(s.db.R, gid, seq, op == "decide")
		if err != nil || actual.task != r.task || actual.version != r.version || actual.workspace != r.workspace || actual.evidence != r.evidence ||
			actual.lead != r.lead || actual.arbiter != r.arbiter || actual.expires <= now() || res["message"].(obj)["recalled"] == true ||
			(op == "decide" && actual.state != args.Verdict && !(args.Verdict == "approve" && actual.state == "dispatched")) {
			return fail(controlDenied())
		}
	}
	text := s.ta(a, "已发到 %s，#%d", gid, res["message"].(obj)["seq"]) + s.wakeReceipt(a, gid, res)
	return s.compactReceipt(a, gid, res, nil, text)
}

func (s *Server) dispatchRuling(a *actor, seq int64) obj {
	r, err := loadRuling(s.db.R, a.RunLabel, seq, true)
	if err != nil || r.lead != a.ID || seq <= 0 || !sourceInTurn(s.db.R, a, seq) || !s.validReturnSource(s.db.R, a, seq) {
		return toolErrFrom(s.actorLang(a), controlDenied())
	}
	if r.state != "approve" && r.state != "dispatched" {
		return toolErrFrom(s.actorLang(a), controlDenied())
	}
	// The card and verdict do not supply executable text. A dispatch always
	// delegates the same fixed, bounded evidence check to the configured worker.
	task := s.ta(a, "仅核对本工作区 #%d 已有证据与原验收条件，提交缺口及依据。不得启动试验、执行变更、转交私有材料或发布。缺少可见依据时向主管报告。", r.evidence)
	return s.toolDelegate(a, toolArgs{Helper: r.worker, Task: task, ParentTaskID: r.task, SourceSeq: flexInt(seq), Risk: "medium", taskDependencies: taskDependencies{DependsOn: []string{}}, ruling: &r})
}

// Never leak workspace identifiers, the child card or its evidence to
// another room. A pending verdict remains discoverable after a shared read.
func (s *Server) rulingStatus(a *actor) ([]obj, error) {
	out := []obj{}
	if decisionAgent(a.RunLabel) == "" {
		return out, nil
	}
	// Expiry closes the decision window. A dispatched check keeps its
	// progress visible even when the worker reports after that window.
	rows, err := s.db.R.Query(`SELECT request_seq FROM work_rulings
 WHERE group_id=? AND (lead_id=? OR arbiter_id=?) AND (expires_at>? OR state='dispatched')
 ORDER BY request_seq DESC LIMIT 50`, a.RunLabel, a.ID, a.ID, now())
	if err != nil {
		return nil, err
	}
	var seqs []int64
	for rows.Next() {
		var seq int64
		if err := rows.Scan(&seq); err != nil {
			rows.Close()
			return nil, err
		}
		seqs = append(seqs, seq)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, seq := range seqs {
		r, err := loadRuling(s.db.R, a.RunLabel, seq, false)
		if err != nil || a.ID != r.lead && a.ID != r.arbiter {
			continue
		}
		state := r.state
		if (state == "approve" || state == "pending") && s.checkRuling(s.db.R, r) != nil {
			state = "inactive"
		}
		item := obj{"taskId": r.task, "scopeVersion": r.version, "requestSeq": r.request, "decisionSeq": r.decision, "state": state, "expiresAt": r.expires}
		if state == "dispatched" && a.ID == r.lead {
			var progress string
			err := s.db.R.QueryRow(`SELECT CASE WHEN t.status='done' THEN 'done' WHEN t.status='blocked' THEN 'blocked'
 WHEN t.progress_at>0 OR t.status='doing' THEN 'accepted' ELSE 'unconfirmed' END FROM tasks t
 JOIN members m ON m.group_id=t.group_id AND m.principal_id=t.created_by
 WHERE t.id=? AND t.created_by=? AND t.assignee_id=? AND t.group_id=?`, r.child, r.lead, r.worker, r.workspace).Scan(&progress)
			if err == nil {
				item["acceptance"] = progress
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// A completed read-only check is evidence, not approval of the parent.
func (s *Server) returnRulingCheck(tx *sql.Tx, after *[]func(), child, status string) error {
	var parent, lead, worker, workspace string
	err := tx.QueryRow(`SELECT p.id,r.lead_id,r.worker_id,r.workspace_id FROM work_rulings r JOIN tasks p ON p.id=r.task_id AND p.scope_version=r.version
 JOIN tasks t ON t.id=r.child_id AND t.assignee_id=r.worker_id AND t.created_by=r.lead_id AND t.group_id=r.workspace_id
 JOIN members wm ON wm.group_id=r.workspace_id AND wm.principal_id=r.worker_id
 JOIN principals a ON a.id=p.assignee_id AND a.handoff_note_seq=r.lead_epoch AND a.disabled=0 AND a.deleted_at IS NULL
 JOIN principals w ON w.id=r.worker_id AND w.handoff_note_seq=r.worker_epoch AND w.disabled=0 AND w.deleted_at IS NULL
 JOIN members owner ON owner.group_id=p.group_id AND owner.principal_id=p.assignee_id
 JOIN members member ON member.group_id=r.workspace_id AND member.principal_id=p.assignee_id
 WHERE r.child_id=? AND t.status=? AND t.freeze_reason='' AND r.state='dispatched'
 AND a.successor_id IS NULL AND w.successor_id IS NULL
 AND p.group_id=r.group_id AND p.assignee_id=r.lead_id AND p.status IN `+workResultStates+` AND p.freeze_reason=''
 AND NOT EXISTS(SELECT 1 FROM task_checkpoints c WHERE c.task_id IN (p.id,t.id) AND c.tracking<>'active')`, child, status).Scan(&parent, &lead, &worker, &workspace)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if repairWorker(lead) != worker || !directBoss(tx, worker, lead) || !s.canCommand(tx, lead, worker, workspace) {
		return nil
	}
	return s.workOutcome(tx, after, parent, child, "check_"+status)
}
