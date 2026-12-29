package server

import (
	"database/sql"
	"strings"
	"unicode/utf8"

	"pichat/internal/i18n"
)

// Empty by default. Supply comma-separated lead=worker IDs at build time.
// These pairs only narrow the normal plan, membership and grant checks.
var repairPairs string

func repairWorker(lead string) string {
	if lead != "" {
		for pair := range strings.SplitSeq(repairPairs, ",") {
			if id, worker, ok := strings.Cut(pair, "="); ok && id == lead {
				return worker
			}
		}
	}
	return ""
}

// Some clients fill every optional object. These exact opt-outs only
// remove a capability. Never use a task title, a display name or a
// substring in an instruction to infer permission to repair.
func (x *swarmRepair) disabled() bool {
	if x.Label == "" && x.VerifyLabel == "" {
		return (x.ExitCode == 0 && x.Brief == "") || x.optOutBrief()
	}
	if strings.EqualFold(x.Label, x.VerifyLabel) {
		switch strings.ToLower(x.Label) {
		case "none", "not-authorised", "not-authorized":
			return true
		}
	}
	return false
}

func (x *swarmRepair) optOutBrief() bool {
	switch strings.ToLower(x.Brief) {
	case "无自动修复", "no automatic repair": // i18n-ignore: exact opt-outs only
		return true
	}
	return false
}

func (s *Server) validateRepairs(q querier, r *swarmRun) error {
	for _, v := range r.Steps {
		x := v.Repair
		if x == nil {
			continue
		}
		x.Label = strings.Join(strings.Fields(x.Label), " ")
		x.VerifyLabel = strings.Join(strings.Fields(x.VerifyLabel), " ")
		x.Brief = cleanTaskNote(x.Brief)
		if x.disabled() {
			v.Repair = nil
			continue
		}
		// Report the field that needs correcting before checking the extra
		// capability. This transaction cannot create a partial plan.
		var field string
		switch {
		case x.Label == "" || utf8.RuneCountInString(x.Label) > maxJobLabel:
			field = "repair.label"
		case x.VerifyLabel == "" || x.VerifyLabel == x.Label || utf8.RuneCountInString(x.VerifyLabel) > maxJobLabel:
			field = "repair.verifyLabel"
		case x.ExitCode < 1 || x.ExitCode > 255:
			field = "repair.exitCode"
		case x.Brief == "" || x.optOutBrief() || utf8.RuneCountInString(x.Brief) > 1200:
			field = "repair.brief"
		case v.Risk != "low" && v.Risk != "medium":
			field = "risk"
		}
		if field != "" {
			name := s.principalName(q, r.Group, v.Worker)
			return errf(400, "swarm_repair_invalid", "步骤 %s 的执行人 worker=%s，字段 %s 无效。未启用自动修复请省略整个 repair。启用时需要 low 或 medium 风险、不同的作业名、1 到 255 的退出码和明确修复范围。", v.Key, name, field).
				with("step", v.Key).with("role", "worker").with("worker", name).with("field", field)
		}
		if v.Worker == "" || v.Worker != repairWorker(r.Lead) {
			return s.repairForbidden(q, r, v, v.Worker)
		}
	}
	return nil
}

// Use the resolved workspace nickname only for diagnostics. Bindings
// and grants are always checked using the principal ID.
func (s *Server) repairForbidden(q querier, r *swarmRun, v *swarmStep, worker string) error {
	name := s.principalName(q, r.Group, worker)
	return errf(403, "swarm_repair_forbidden", "步骤 %s 的执行人 worker=%s 没有 repair 自动修复权限。普通派工和独立审核请省略该步的整个 repair。已绑定修复的步骤请核对原授权执行人。", v.Key, name).
		with("step", v.Key).with("role", "worker").with("worker", name).with("field", "repair")
}

func repairUnblocked(tx *sql.Tx, task string) bool {
	var ok bool
	return tx.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM decisions WHERE task_id=? AND (status='open' OR task_approval IS NOT NULL))`, task).Scan(&ok) == nil && ok
}

// Match the registered job, never command output. Normal result delivery stays
// unchanged for unconfigured tasks, reviewers and unrelated jobs.
func (s *Server) repairAction(tx *sql.Tx, v *swarmStep, id, status string, meta obj) (string, error) {
	x := v.Repair
	if x == nil || v.State != "doing" || v.Seq != 0 || v.Imported || v.Child != "" || swarmHasHelpers(tx, v.Task) {
		return "", nil
	}
	code, reported := meta["exitCode"].(int)
	action := ""
	switch {
	case v.FailedJob == "" && meta["label"] == x.Label && status == "failed" && reported && code == x.ExitCode:
		action = "repair"
	case v.FailedJob != "" && v.VerifiedJob == "" && meta["label"] == x.VerifyLabel:
		action = "stop"
		if reported && code == 0 && status == "done" {
			action = "verified"
		}
	case v.RetryJob == id && status != "done":
		action = "stop"
	default:
		return "", nil
	}
	t, err := s.loadTask(tx, v.Task)
	if err != nil {
		return "", err
	}
	if t.Status != "doing" || t.DeliverySeq != 0 || t.FreezeReason != "" || t.ScopeVersion != v.Version || t.SwarmArchived ||
		t.AssigneeID != v.Worker || t.ReviewerID != v.Reviewer || t.Risk != v.Risk {
		return "", nil
	}
	var ok bool
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM jobs WHERE id=?1 AND swarm_task=?2 AND queued=0)`, id, v.Task).Scan(&ok)
	if err != nil || !ok || !repairUnblocked(tx, v.Task) {
		return "", err
	}
	return action, nil
}

func (s *Server) continueRepair(tx *sql.Tx, after *[]func(), r *swarmRun, v *swarmStep, id, action string, seq int64) error {
	if err := r.event(tx, v, action, "", "", id, 0); err != nil {
		return err
	}
	switch action {
	case "repair":
		v.FailedJob = id
	case "verified":
		v.VerifiedJob = id
		v.VerifiedSeq = seq
	case "stop":
		v.Reason = "repair_exhausted"
		if err := s.swarmBlock(tx, after, r, v, r.Lead); err != nil {
			return err
		}
		v.State = "blocked"
		v.resetCheck()
		if err := s.swarmNotify(tx, after, r, v, "attention", r.Lead, i18n.T(s.langOf(r.Lead), "步骤 %s 作业 %s 未成功。原卡已停，请核查原因并调整方案，不得原样重跑。", v.Key, id)); err != nil {
			return err
		}
		return s.swarmAdvance(tx, after, r)
	default:
		return swarmConflict()
	}
	// Same active worker, task, version and approval scope. Retire stale wakes.
	if err := s.swarmReissue(tx, after, r, v); err != nil {
		return err
	}
	return s.swarmSave(tx, after, r)
}
