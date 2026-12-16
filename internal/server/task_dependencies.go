package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

const maxTaskDependencies = 32

// nil is legacy (or an invalid new request); a non-nil empty slice declares a root.
type taskDependencies struct {
	DependsOn []string `json:"dependsOn"`
	ReviewOf  string   `json:"reviewOf,omitempty"`
	ReworkOf  string   `json:"reworkOf,omitempty"`
}

func (d taskDependencies) addTo(t obj) {
	if d.DependsOn != nil {
		t["dependsOn"] = d.DependsOn
	}
	if d.ReviewOf != "" {
		t["reviewOf"] = d.ReviewOf
	}
	if d.ReworkOf != "" {
		t["reworkOf"] = d.ReworkOf
	}
}

func hasDependencyFields(raw map[string]json.RawMessage) bool {
	for key := range raw {
		if strings.EqualFold(key, "dependsOn") || strings.EqualFold(key, "reviewOf") || strings.EqualFold(key, "reworkOf") {
			return true
		}
	}
	return false
}

func dependencyReceipt(t obj) string {
	ids, ok := t["dependsOn"].([]string)
	if !ok {
		return ""
	}
	text := " dependsOn=[" + strings.Join(ids, ",") + "]"
	for _, k := range []string{"reviewOf", "reworkOf"} {
		if id, ok := t[k].(string); ok {
			text += " " + k + "=" + id
		}
	}
	return text
}

// The only writer is INSERT. Each predecessor already exists in this group in
// the same write transaction, so every edge points backwards in insertion order.
func (d *taskDependencies) resolve(tx *sql.Tx, gid string) error {
	if d.DependsOn == nil {
		return badRequest("必须提供 dependsOn；无前置任务请传 []")
	}
	if len(d.DependsOn) > maxTaskDependencies {
		return badRequest("前置任务最多 %d 个", maxTaskDependencies)
	}
	if d.ReviewOf != "" && d.ReworkOf != "" {
		return badRequest("reviewOf 和 reworkOf 不能同时设置")
	}
	var required []string
	if d.ReviewOf != "" || d.ReworkOf != "" {
		id := d.ReviewOf
		if d.ReworkOf != "" {
			id = d.ReworkOf
		}
		var original, frozen string
		var seq int64
		err := tx.QueryRow(`SELECT review_of, delivery_seq, freeze_reason FROM tasks WHERE id=? AND group_id=?`, id, gid).Scan(&original, &seq, &frozen)
		if errors.Is(err, sql.ErrNoRows) {
			return badRequest("前置任务必须是本群已有任务")
		}
		if err != nil {
			return err
		}
		if frozen != "" {
			return controlDenied()
		}
		if seq == 0 {
			return badRequest("审核或返工需要关联前置任务的交付消息")
		}
		if d.ReworkOf != "" {
			if original == "" {
				return badRequest("reworkOf 必须指向带 reviewOf 的审核任务")
			}
			required = append(required, original)
		}
		required = append(required, id)
	}
	seen := make(map[string]bool)
	ids := make([]string, 0, len(d.DependsOn)+len(required))
	for _, id := range required {
		seen[id] = true
		ids = append(ids, id)
	}
	explicit := make(map[string]bool)
	for _, id := range d.DependsOn {
		if explicit[id] {
			return badRequest("前置任务不能重复")
		}
		explicit[id] = true
		if !seen[id] {
			ids = append(ids, id)
		}
		seen[id] = true
	}
	if len(ids) > maxTaskDependencies {
		return badRequest("前置任务最多 %d 个", maxTaskDependencies)
	}
	if len(ids) != 0 {
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM tasks WHERE group_id=? AND id IN (SELECT value FROM json_each(?))`, gid, mustJSON(ids)).Scan(&n); err != nil {
			return err
		}
		if n != len(ids) {
			return badRequest("前置任务必须是本群已有任务")
		}
	}
	d.DependsOn = ids
	return nil
}
