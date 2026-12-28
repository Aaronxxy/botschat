package server

import (
	"database/sql"
	"encoding/json"
	"regexp"
	"strings"
)

// Saved only on a newly created dispatch choice. Neither the option index
// alone nor matching free text in a chat response can grant a dispatch.
type dispatchScope struct {
	Version        int64  `json:"version"`
	Authority      int64  `json:"authority"`
	Worker         string `json:"worker"`
	Title          string `json:"title"`
	Goal           string `json:"goal"`
	Risk           string `json:"risk"`
	Review         bool   `json:"review"`
	RequiredReview bool   `json:"requiredReview,omitempty"`
}

// The build names the two authorised reviewer pairs. Existing cards
// retain their original scope snapshot. Review can only be strengthened.
var reviewPairs string

// i18n-ignore: explicit review language on the selected dispatch option.
var dispatchReview = regexp.MustCompile(`(?i)独审|独立(?:复核|审核|审查)|复核只读|只读(?:复核|审查|审核)|independent (?:audit|review)|\breviewer-[12]\b`)

func dispatchOption(option string) bool {
	// i18n-ignore: literal, owner-visible option markers.
	for _, marker := range []string{"批准派工：", "批准派工:", "Approve dispatch:"} {
		if rest, ok := strings.CutPrefix(option, marker); ok && strings.TrimSpace(rest) != "" {
			return true
		}
	}
	return false
}

func snapshotDispatch(t *taskRow, lead string, authority int64) *dispatchScope {
	worker := repairWorker(lead)
	if worker == "" || t.AssigneeID != lead || t.SwarmID != "" || t.FreezeReason != "" || t.Status == "done" || t.DeliverySeq != 0 || t.Tracking == "paused" || t.Tracking == "taken_over" {
		return nil
	}
	return &dispatchScope{Version: t.ScopeVersion, Authority: authority, Worker: worker, Title: t.Title, Goal: t.Goal, Risk: t.Risk, Review: t.IndependentReview}
}

// Recheck the card, selection and original task on every release. Personal
// messages stay in their source group. Only the approved option is the goal.
func (s *Server) dispatchApproval(q querier, r *swarmRun) (task, option string, scope *dispatchScope) {
	if repairWorker(r.Lead) == "" {
		return
	}
	var details string
	var epoch int64
	err := q.QueryRow(`SELECT d.task_id,d.answer,d.details,p.handoff_note_seq
 FROM messages m JOIN decisions d ON d.group_id=m.group_id AND d.seq=m.reply_to AND d.answer_seq=m.seq
 JOIN messages card ON card.group_id=d.group_id AND card.seq=d.seq AND card.author_id=d.agent_id
 JOIN principals p ON p.id=d.agent_id AND p.owner_id=d.ask_to
 WHERE m.group_id=? AND m.seq=? AND d.agent_id=? AND m.author_id=d.ask_to AND d.answered_by=d.ask_to
 AND d.status='answered' AND d.task_approval IS NULL AND d.changes IS NULL
 AND d.answer_option=0 AND d.answer=json_extract(d.options,'$[0]')
 AND m.recalled_at IS NULL AND card.recalled_at IS NULL`, r.Origin, r.Source, r.Lead).Scan(&task, &option, &details, &epoch)
	var saved decisionDetails
	if err != nil || json.Unmarshal([]byte(details), &saved) != nil || saved.Dispatch == nil || !dispatchOption(option) {
		return "", "", nil
	}
	t, err := s.loadTask(q, task)
	if err != nil || t.GroupID != r.Origin {
		return "", "", nil
	}
	current := snapshotDispatch(t, r.Lead, epoch)
	if current != nil {
		current.RequiredReview = saved.Dispatch.RequiredReview
	}
	if current == nil || *current != *saved.Dispatch {
		return "", "", nil
	}
	// Older cards predate the explicit constraint. They can gain a review
	// requirement, never lose one.
	current.RequiredReview = current.RequiredReview || dispatchReview.MatchString(option)
	return task, option, current
}

// This is an exclusion, never an authority grant. Existing plans retain
// their original provenance even when the wording would be rejected today.
// i18n-ignore: patterns for follow-up questions and explicit holds.
var dispatchInquiry = regexp.MustCompile(`(?i)[?？]\s*$|^(?:\s*@[^\s,，:：]+[\s,，:：]*)*(?:(?:那|现在|目前|接下来)?(?:怎么|如何|为什么|什么|啥情况|是否|能否|有没有|进度如何|进展如何|到哪|谁在|可以吗)|请问|解释一下|说一下原因|what\b|why\b|how\b|when\b|where\b|is\b|are\b|can you explain\b)|(?:不要|禁止|暂不|先别|无需)(?:派工|执行|启动|操作)|\b(do not|don't) (start|dispatch|execute)\b`)

// Only complete, unambiguous status questions can leave an existing plan
// running. dispatchInquiry also matches holds and is unsafe for this purpose.
// i18n-ignore: allowlisted owner status questions, including multi-mentions.
var pilotStatus = regexp.MustCompile(`(?i)^(?:@[a-z0-9_.-]+[\s,，:：]+)*(?:(?:请问)?(?:现在|目前|最近)?(?:都在推进了吧[，, ]*)?(?:进[度展](?:如何|怎么样了?|到哪了|呢)|怎么样了|还在推进吗|都在推进吗|到哪一步了|到哪了|有进展吗|进展到哪一步了|在推进吗|进展顺利吗|进度怎样|有什么进展|是不是又没有主动推进|什么时候完成|还要多久)|status(?: update)?|any (?:progress|updates?)|how(?:'s| is) it going|what(?:'s| is) the (?:status|eta)|eta)[?？。！!.]*$`)

func statusOnly(body string) bool {
	return pilotStatus.MatchString(strings.TrimSpace(body))
}

func inquiryOnly(body string) bool {
	return statusOnly(body) || dispatchInquiry.MatchString(strings.TrimSpace(body)) || shortAck(body)
}

func (s *Server) checkPilotStart(tx *sql.Tx, a *actor, req *swarmRequest) error {
	if repairWorker(a.ID) == "" {
		return nil
	}
	var body string
	var human, decision bool
	err := tx.QueryRow(`SELECT m.body,p.kind='human',EXISTS(SELECT 1 FROM decisions d WHERE d.group_id=m.group_id AND d.seq=m.reply_to)
 FROM messages m JOIN principals p ON p.id=m.author_id WHERE m.group_id=? AND m.seq=?`, a.RunLabel, req.SourceSeq).Scan(&body, &human, &decision)
	if err != nil {
		return controlDenied()
	}
	// Manager relays have their own verified chain.
	if !human {
		return nil
	}
	if a.ExecutionID != "" && !sourceInTurn(tx, a, req.SourceSeq) {
		return swarmConflict()
	}
	if !decision {
		if inquiryOnly(body) {
			return errf(403, "swarm_inquiry", "询问或确认收到不能用于新派工。请回答问题或核对原计划。")
		}
		return nil
	}
	task, option, scope := s.dispatchApproval(tx, &swarmRun{Lead: a.ID, Origin: a.RunLabel, Source: req.SourceSeq})
	if scope == nil || a.ExecutionID == "" || req.TaskID != "" && req.TaskID != task {
		return errf(403, "swarm_decision", "该答复没有有效的派工授权。请核对原任务、批准选项和当前范围。")
	}
	// Never reuse an older choice after another card superseded it.
	var newer bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM decisions WHERE task_id=? AND agent_id=? AND status<>'canceled' AND (seq>? OR answer_seq>?))`, task, a.ID, req.SourceSeq, req.SourceSeq).Scan(&newer); err != nil {
		return err
	}
	if newer {
		return swarmConflict()
	}
	if err := requireUndispatched(tx, a); err != nil {
		return err
	}
	req.TaskID = task
	req.Goal = option
	req.dispatchWorker = scope.Worker
	for i := range req.Steps {
		v := &req.Steps[i]
		if scope.RequiredReview && v.Reviewer == "" && !scope.Review && scope.Risk != "high" {
			for pair := range strings.SplitSeq(reviewPairs, ",") {
				if id, reviewer, ok := strings.Cut(pair, "="); ok && id == a.ID {
					v.Reviewer = reviewer
					break
				}
			}
		}
		if (scope.Review || scope.Risk == "high" || scope.RequiredReview) && v.Reviewer == "" {
			return independentRequired()
		}
		if scope.Risk == "high" {
			v.Risk = "high"
		}
	}
	return nil
}
