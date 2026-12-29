package server

import (
	"database/sql"
	"time"

	"pichat/internal/i18n"
)

// A public reply and a file posted by the same execution establish a transfer.
// The only authority is the original peer request in the coordination room.
// Never read the private text, identify its location in the notice, or turn
// any restricted response into a new request. A newer reply or stop wins.
func (s *Server) pendingTransfer(q querier, lead, gid, key string, receipt int64) (int64, error) {
	var peer, dm string
	var seq, source int64
	err := q.QueryRow(`SELECT pub.seq,src.author_id,d.group_id,src.seq
 FROM run_effects r
 JOIN messages pub ON pub.group_id=?2 AND pub.seq=CAST(substr(r.ref,instr(r.ref,'#')+1) AS INTEGER)
   AND r.ref=pub.group_id||'#'||pub.seq AND pub.author_id=r.agent_id
 JOIN run_directions x ON x.agent_id=r.agent_id AND x.execution_id=r.execution_id AND x.group_id=pub.group_id
 JOIN messages src ON src.group_id=x.group_id AND src.seq=x.through_seq AND pub.reply_to=src.seq
 JOIN principals p ON p.id=x.agent_id
 JOIN principals other ON other.id=src.author_id AND other.owner_id=p.owner_id AND other.id<>p.id
 JOIN run_effects a ON a.agent_id=r.agent_id AND a.execution_id=r.execution_id AND a.kind='delivery'
 JOIN messages d ON d.group_id=substr(a.ref,1,instr(a.ref,'#')-1)
   AND d.seq=CAST(substr(a.ref,instr(a.ref,'#')+1) AS INTEGER) AND d.author_id=p.id
 JOIN groups g ON g.id=d.group_id AND g.kind='dm' AND g.id<>pub.group_id
 WHERE r.agent_id=?1 AND r.kind='reply' AND r.created_at>=?5 AND x.created_at>=?5
 AND (?3='' OR r.execution_id=?3) AND (?4=0 OR pub.seq=?4)
 AND EXISTS(SELECT 1 FROM mentions m WHERE m.group_id=src.group_id AND m.seq=src.seq AND m.target_id=p.id AND m.hop_stopped=0 AND m.reason IN ('mention','reply'))
 AND NOT EXISTS(SELECT 1 FROM swarm_turns t WHERE t.agent_id=x.agent_id AND t.execution=x.execution_id)
 AND NOT EXISTS(SELECT 1 FROM run_effects u WHERE u.agent_id=x.agent_id AND u.execution_id=x.execution_id AND u.kind='plan_consumed')
 AND p.disabled=0 AND p.deleted_at IS NULL AND p.successor_id IS NULL
 AND other.disabled=0 AND other.deleted_at IS NULL AND other.successor_id IS NULL
 AND (SELECT count(*) FROM members WHERE group_id IN (g.id,pub.group_id) AND principal_id IN (p.id,other.id))=4
 AND pub.kind='text' AND src.kind='text' AND pub.recalled_at IS NULL AND src.recalled_at IS NULL AND d.recalled_at IS NULL
 AND json_extract(pub.via,'$.tier') IN ('project','full') AND json_extract(d.via,'$.tier') IN ('project','full')
 AND `+viaCommandsSQL("src")+` AND `+viaCommandsSQL("pub")+` AND `+viaCommandsSQL("d")+`
 AND EXISTS(SELECT 1 FROM files f WHERE f.group_id=g.id AND f.seq=d.seq AND f.uploader_id=p.id
    AND NOT EXISTS(SELECT 1 FROM file_receipts v WHERE v.group_id=g.id AND v.file_id=f.id AND v.principal_id=other.id AND v.verified_at>0))
 AND NOT EXISTS(SELECT 1 FROM messages n WHERE n.group_id=x.group_id AND n.seq>pub.seq
   AND (n.author_id IN (other.id,p.owner_id) OR (n.kind='system' AND json_extract(n.meta,'$.type')='ping_pong')))
 AND NOT EXISTS(SELECT 1 FROM direct_requests newer JOIN groups room ON room.id=newer.group_id
    WHERE newer.agent_id=x.agent_id AND newer.owner_direction=1 AND
    ((newer.group_id=x.group_id AND newer.seq>x.through_seq) OR (room.kind='dm' AND newer.seq>x.dm_seq)))
 AND EXISTS(SELECT 1 FROM runs u WHERE u.agent_id=x.agent_id AND u.execution_id=x.execution_id AND u.group_id=x.group_id)
 ORDER BY pub.seq DESC LIMIT 1`, lead, gid, key, receipt, now()-time.Hour.Milliseconds()).Scan(&seq, &peer, &dm, &source)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if repairWorker(peer) == "" || pilotPeerStop(q, gid, peer, lead, source) > 0 || pilotPeerStop(q, gid, peer, lead, seq) > 0 || !s.canCommand(q, peer, lead, gid) || !s.canCommand(q, lead, peer, gid) || s.canCommand(q, lead, peer, dm) {
		return 0, nil
	}
	return seq, nil
}

func (s *Server) resumeTransfer(tx *sql.Tx, after *[]func(), lead, gid, key string) (bool, error) {
	if repairWorker(lead) == "" || !s.swarmEnabled() {
		return false, nil
	}
	var delivered bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM run_effects WHERE agent_id=? AND execution_id=? AND kind='delivery')`, lead, key).Scan(&delivered); err != nil || !delivered {
		return false, err
	}
	seq, err := s.pendingTransfer(tx, lead, gid, key, 0)
	if err != nil || seq == 0 {
		return false, err
	}
	var exists bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM messages WHERE group_id=? AND seq>? AND kind='system' AND author_id IS NULL
 AND json_extract(meta,'$.type')='plan' AND json_extract(meta,'$.receiptSeq')=?)`, gid, seq, seq).Scan(&exists); err != nil || exists {
		return true, err
	}
	text := i18n.T(s.langOf(lead), "仅核对本群 #%d 的交接回执。发送成功不代表对方有权完整取件。只核对既有授权和可用渠道，跨群指令不能授予取件权限。缺少条件只记录实际缺口，不重复互叫、不重传、不转发、不改权限、不启动作业。", seq)
	return true, s.sendPlanNotice(tx, after, lead, gid, text, obj{"type": "plan", "agentId": lead, "commander": true, "receiptSeq": seq})
}

func (s *Server) recoverTransfers() {
	rows, err := s.db.R.Query(`SELECT x.agent_id,x.group_id,x.execution_id FROM run_effects f JOIN run_directions x
 ON x.agent_id=f.agent_id AND x.execution_id=f.execution_id WHERE f.created_at>=? AND f.kind='delivery'
 ORDER BY f.created_at DESC LIMIT 32`, now()-time.Hour.Milliseconds())
	if err != nil {
		s.log.Error("transfer recovery", "err", err)
		return
	}
	var candidates [][3]string
	for rows.Next() {
		var c [3]string
		if err = rows.Scan(&c[0], &c[1], &c[2]); err != nil {
			break
		}
		if repairWorker(c[0]) != "" {
			candidates = append(candidates, c)
		}
	}
	rows.Close()
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		s.log.Error("transfer recovery", "err", err)
		return
	}
	for _, c := range candidates {
		if err := s.tx(func(tx *sql.Tx, after *[]func()) error {
			_, err := s.resumeTransfer(tx, after, c[0], c[1], c[2])
			return err
		}); err != nil {
			s.log.Error("transfer recovery", "err", err)
		}
	}
}
