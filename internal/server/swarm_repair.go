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

func validateRepairs(r *swarmRun) error {
	for _, v := range r.Steps {
		x := v.Repair
		if x == nil {
			continue
		}
		if v.Worker == "" || v.Worker != repairWorker(r.Lead) {
			return controlDenied()
		}
		x.Label = strings.Join(strings.Fields(x.Label), " ")
		x.VerifyLabel = strings.Join(strings.Fields(x.VerifyLabel), " ")
		x.Brief = cleanTaskNote(x.Brief)
		if x.Label == "" || x.VerifyLabel == "" || x.Label == x.VerifyLabel ||
			utf8.RuneCountInString(x.Label) > maxJobLabel || utf8.RuneCountInString(x.VerifyLabel) > maxJobLabel ||
			x.ExitCode < 1 || x.ExitCode > 255 || x.Brief == "" || utf8.RuneCountInString(x.Brief) > 1200 ||
			(v.Risk != "low" && v.Risk != "medium") {
			return badRequest("修复需要低或中风险、不同的主作业与验证作业名、明确退出码和修复范围")
		}
	}
	return nil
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
