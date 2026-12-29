package server

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// Bound to one logical execution, not an MCP transport request ID. An
// uncertain replay after a token rotation must not create another effect.
func compactKey(a *actor, action, gid string, input any) string {
	if !a.compactMCP {
		return ""
	}
	return fmt.Sprintf("mcp:%x", sha256.Sum256([]byte(mustJSON([]any{a.ID, a.AuthorityVersion, a.ExecutionID, a.RunLabel, action, gid, input}))))
}

func (s *Server) compactReceipt(a *actor, gid string, res obj, task obj, text string) obj {
	msg := res["message"].(obj)
	duplicate := res["duplicate"] == true
	state := "posted"
	switch {
	case duplicate:
		state = "duplicate"
		text = s.ta(a, "复用原消息 #%d。没有再次发送或唤醒，接单情况请核对原回执。", msg["seq"])
	case len(res["notWoken"].([]obj)) > 0:
		state = "not_woken"
	case len(res["woken"].([]string)) > 0:
		state = "queued"
	}
	receipt := obj{"groupId": gid, "seq": msg["seq"], "duplicate": duplicate, "state": state, "woken": res["woken"], "notWoken": res["notWoken"]}
	if msg["recalled"] == true {
		receipt["state"] = "recalled"
	}
	if task != nil {
		receipt["taskId"] = task["id"]
		receipt["status"] = task["status"]
		receipt["scopeVersion"] = task["scopeVersion"]
		receipt["reviewRequired"] = task["independentReview"]
		receipt["deliverySeq"] = task["deliverySeq"]
	}
	// CLI adapters that only keep text must see the same receipt.
	out := toolText(text + "\n" + mustJSON(receipt))
	out["structuredContent"] = receipt
	return out
}

// A final message and its evidence link must commit together. Reuse the
// regular task mutation path (access, direction, frozen/obsolete scope,
// evidence, review and Swarm checks). Never imply acceptance or completion.
func (s *Server) compactDeliver(a *actor, raw json.RawMessage) obj {
	var args toolArgs
	if err := json.Unmarshal(raw, &args); err != nil || args.ScopeVersion == nil || *args.ScopeVersion < 1 || strings.TrimSpace(args.TaskID) == "" || args.ReplyTo < 0 {
		return toolErr(s.ta(a, "工具动作不可用或参数不匹配。只传当前动作需要的字段。"))
	}
	gid := a.RunLabel
	id := strings.TrimSpace(args.TaskID)
	req := sendReq{Text: strings.TrimSpace(args.Text), IgnoreNew: true, OpKey: compactKey(a, "deliver", gid, args)}
	if args.ReplyTo > 0 {
		n := int64(args.ReplyTo)
		req.ReplyTo = &n
	}
	var task obj
	req.saveTask = func(tx *sql.Tx, after *[]func(), seq int64) error {
		if err := checkDirections(tx, a); err != nil {
			return err
		}
		row, err := s.loadTask(tx, id)
		if err != nil || row.GroupID != gid || row.AssigneeID != a.ID {
			return errNotFound()
		}
		if row.Status == "done" || row.FreezeReason != "" || onHold(row.Tracking) || row.DeliverySeq != 0 {
			return errf(409, "delivery_conflict", "原卡已交付、暂停或结束，请核对原卡后再处理。")
		}
		task, err = s.updateTaskUsing(a, id, taskPatch{ScopeVersion: args.ScopeVersion, DeliverySeq: &seq}, func(apply func(*sql.Tx, *[]func()) error) error { return apply(tx, after) })
		return err
	}
	res, err := s.postMessage(a, nil, gid, req)
	if err != nil {
		return toolErrFrom(s.actorLang(a), err)
	}
	seq := res["message"].(obj)["seq"].(int64)
	if res["duplicate"] == true {
		row, err := s.loadTask(s.db.R, id)
		if err != nil || row.GroupID != gid || row.AssigneeID != a.ID || row.DeliveredBy != a.ID || row.DeliverySeq != seq || res["message"].(obj)["recalled"] == true {
			return toolErr(s.ta(a, "原卡已交付、暂停或结束，请核对原卡后再处理。"))
		}
		task = row.json()
	}
	return s.compactReceipt(a, gid, res, task, s.ta(a, "正式成果 #%d 已绑定。验收和结案仍按原卡要求处理。", seq)+s.wakeReceipt(a, gid, res))
}
