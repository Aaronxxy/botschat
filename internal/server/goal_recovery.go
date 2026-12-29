package server

import (
	"database/sql"
	"strings"
	"time"

	"pichat/internal/i18n"
)

// A bounded recovery path for a pilot goal that missed its triggering
// transition. The normal event path remains primary. Never infer scope
// from task titles, and use the same live admission at redemption.
const goalQuiet = 30 * time.Minute

func (s *Server) resumeUnclaimedGoals() {
	if repairPairs == "" || !s.swarmEnabled() {
		return
	}
	for pair := range strings.SplitSeq(repairPairs, ",") {
		lead, _, ok := strings.Cut(pair, "=")
		if !ok || repairWorker(lead) == "" {
			continue
		}
		err := s.tx(func(tx *sql.Tx, after *[]func()) error {
			var id, gid, body string
			var version, stamp, checkpoint int64
			rows, err := tx.Query(`SELECT t.id,t.group_id,src.body,t.scope_version,t.updated_at,c.changed_at `+readyGoals+`
 AND max(t.updated_at,c.changed_at)<=?2 AND coalesce(p.runtime_state,'') NOT IN ('running','attached')
 AND NOT EXISTS(SELECT 1 FROM messages n WHERE n.kind='system' AND n.author_id IS NULL AND n.group_id=t.group_id
 AND json_extract(n.meta,'$.type')='plan' AND json_extract(n.meta,'$.agentId')=p.id
 AND (n.created_at>=?3 OR (json_extract(n.meta,'$.taskId')=t.id AND json_extract(n.meta,'$.checkpoint')=c.changed_at)))
 ORDER BY c.changed_at,t.id LIMIT 32`, lead, now()-goalQuiet.Milliseconds(), now()-time.Hour.Milliseconds())
			if err != nil {
				return err
			}
			for rows.Next() {
				if err := rows.Scan(&id, &gid, &body, &version, &stamp, &checkpoint); err != nil {
					rows.Close()
					return err
				}
				if !inquiryOnly(body) {
					break
				}
				id = ""
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			if id == "" {
				return s.notifyFollowupGap(tx, after, lead)
			}
			meta := obj{"type": "plan", "agentId": lead, "taskId": id, "stamp": stamp, "checkpoint": checkpoint, "version": version, "commander": true, "reconcile": true}
			return s.sendPlanNotice(tx, after, lead, gid, i18n.T(s.langOf(lead), "主卡 %s 尚无后续回执。只核实接单、在途动作和有效授权，更新检查点或推进已有授权内的一项。不得重复派工或解除停点。", id), meta)
		})
		if err != nil {
			s.log.Error("recover unclaimed goal", "err", err)
		}
	}
}

// A missing recipient or blocked item is a request to reconcile, never
// permission to run. The owning PM may inspect it in the current room.
const noNextReceipt = `
 AND NOT EXISTS(SELECT 1 FROM work_result_queue w WHERE w.parent_id=t.id)
 AND NOT EXISTS(SELECT 1 FROM work_rulings wr WHERE wr.task_id=t.id AND wr.version=t.scope_version AND wr.state IN ('pending','approve') AND wr.expires_at>CAST(strftime('%s','now') AS INTEGER)*1000)
 AND NOT EXISTS(SELECT 1 FROM work_jobs w JOIN jobs j ON j.id=w.job_id WHERE w.parent_id=t.id AND j.status='running')
 AND NOT EXISTS(SELECT 1 FROM task_returns h JOIN tasks child ON child.id=h.task_id
   WHERE h.goal_id=t.id AND h.agent_id=p.id AND h.goal_version=t.scope_version AND h.authority=p.handoff_note_seq
    AND (child.status IN ('doing','todo') OR h.due>0 OR (h.notice_seq>0 AND h.ack_at=0)))`

func (s *Server) followupGaps(q querier, lead, gid string) ([]obj, error) {
	out := []obj{}
	if repairWorker(lead) == "" {
		return out, nil
	}
	rows, err := q.Query(`SELECT t.id,t.group_id,t.updated_at,c.changed_at,t.assignee_id IS NULL
 FROM tasks t JOIN task_checkpoints c ON c.task_id=t.id JOIN principals p ON p.id=?1
 JOIN members m ON m.principal_id=p.id AND m.group_id=t.group_id
 WHERE (?2='' OR t.group_id=?2) AND (t.assignee_id IS NULL AND t.created_by=p.id OR t.assignee_id=p.id AND t.status='blocked')
 AND t.status<>'done' AND t.freeze_reason='' AND t.delivery_seq=0 AND t.goal<>''
 AND (t.lead_id IS NULL OR t.lead_id=p.id) AND p.disabled=0 AND p.deleted_at IS NULL AND p.successor_id IS NULL
 AND c.tracking='active' AND c.dismissed=0 AND c.checkpoint<>'' AND max(t.updated_at,c.changed_at)<=?3
 AND NOT EXISTS(SELECT 1 FROM alarms WHERE task_id=t.id)
 AND NOT EXISTS(SELECT 1 FROM decisions WHERE task_id=t.id AND status='open')
 AND NOT EXISTS(SELECT 1 FROM swarm_links WHERE task_id=t.id)
 AND NOT EXISTS(SELECT 1 FROM task_parents l JOIN tasks child ON child.id=l.task_id WHERE l.parent_id=t.id AND child.status<>'done')
 AND NOT EXISTS(SELECT 1 FROM jobs j WHERE j.group_id=t.group_id AND j.agent_id=p.id AND j.status='running')
 AND NOT EXISTS(SELECT 1 FROM direct_requests d JOIN groups g ON g.id=d.group_id WHERE d.agent_id=p.id AND d.owner_direction=1 AND d.created_at>t.updated_at AND (g.kind='dm' OR d.group_id=t.group_id) AND (d.group_id<>t.group_id OR d.seq<>coalesce(t.source_seq,0)))
 `+noNextReceipt+`
 AND (?2<>'' OR (coalesce(p.runtime_state,'') NOT IN ('running','attached') AND NOT EXISTS(
  SELECT 1 FROM messages n WHERE n.group_id=t.group_id AND n.kind='system' AND n.author_id IS NULL
  AND json_extract(n.meta,'$.agentId')=p.id AND json_extract(n.meta,'$.type') IN ('plan','followup_gap')
  AND (n.created_at>=?4 OR (json_extract(n.meta,'$.taskId')=t.id AND json_extract(n.meta,'$.stamp')=t.updated_at AND json_extract(n.meta,'$.checkpoint')=c.changed_at)))))
 ORDER BY t.updated_at,t.id LIMIT 100`, lead, gid, now()-goalQuiet.Milliseconds(), now()-time.Hour.Milliseconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, group, reason string
		var stamp, checkpoint int64
		var unassigned bool
		if err := rows.Scan(&id, &group, &stamp, &checkpoint, &unassigned); err != nil {
			return nil, err
		}
		reason = "blocked_without_followup"
		if unassigned {
			reason = "unassigned"
		}
		out = append(out, obj{"taskId": id, "groupId": group, "stamp": stamp, "checkpoint": checkpoint, "reason": reason})
	}
	return out, rows.Err()
}

func (s *Server) notifyFollowupGap(tx *sql.Tx, after *[]func(), lead string) error {
	gaps, err := s.followupGaps(tx, lead, "")
	if err != nil || len(gaps) == 0 {
		return err
	}
	meta := gaps[0]
	gid := meta["groupId"].(string)
	delete(meta, "groupId")
	meta["agentId"], meta["commander"], meta["type"] = lead, false, "followup_gap"
	text := i18n.T(s.langOf(lead), "本群任务 %s 未找到接续人或跟进回执。仅核实负责人和恢复条件，不解禁、不派工、不重跑。", meta["taskId"])
	return s.sendLocalNotice(tx, after, lead, gid, text, meta, false)
}

// Re-check at read time. A changed card is not a fresh instruction.
func (s *Server) liveFollowupNotice(q querier, gid string, seq int64, agent string) bool {
	var live bool
	return repairWorker(agent) != "" && q.QueryRow(`SELECT EXISTS(SELECT 1 FROM messages m JOIN tasks t ON t.id=json_extract(m.meta,'$.taskId') AND t.group_id=m.group_id
 LEFT JOIN task_checkpoints c ON c.task_id=t.id
 WHERE m.group_id=? AND m.seq=? AND m.kind='system' AND m.author_id IS NULL AND m.recalled_at IS NULL
 AND t.freeze_reason='' AND t.status<>'done' AND coalesce(c.tracking,'active')='active'
 AND (t.assignee_id=? OR (t.assignee_id IS NULL AND t.created_by=?))
 AND (json_extract(m.meta,'$.type')='work_result' OR (c.dismissed=0 AND c.changed_at=json_extract(m.meta,'$.checkpoint')
 AND t.updated_at=json_extract(m.meta,'$.stamp') AND NOT EXISTS(SELECT 1 FROM alarms WHERE task_id=t.id)
 AND NOT EXISTS(SELECT 1 FROM decisions WHERE task_id=t.id AND status='open'))))`, gid, seq, agent, agent).Scan(&live) == nil && live
}
