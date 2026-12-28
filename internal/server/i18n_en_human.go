package server

import "pichat/internal/i18n"

func init() {
	i18n.Add(map[string]string{
		plainLanguageSkill: plainLanguageSkillEn,
		"每项决定说明最多 %d 字，请把长篇依据放在相关消息中": "Each decision detail can be up to %d characters. Put longer evidence in related messages.",
		"会发生什么": "What will happen",
		"其他选择":  "Alternatives",
		"风险和限制": "Risks and limits",
		"建议和理由": "Recommendation and rationale",
		"同意后谁会做什么，会影响谁，时间和费用是多少。":     "Who will act, what will change, who is affected, and any timing or costs.",
		"不同意或暂缓会怎样，能否保持现状。":           "What happens if declined or postponed, including whether things can stay as they are.",
		"最大风险、不可撤回的动作、还没核实的条件。":       "Main risk, irreversible actions and unverified conditions.",
		"明确建议选哪项并解释原因。证据不足就说缺什么，不猜测。": "Name the recommended choice and explain why. Identify missing evidence without guessing.",
		"高风险任务「%s」，负责人 %s":            "High-risk task “%s”, assigned to %s",
		"\n只有所有者点选批准才会更改设置。":          "\nOnly the owner can apply changes by selecting Approve.",
		"仅缺授权、关键信息或重大取舍时使用。先核对已有决定。一次只问一件事，用 brief 解释影响、替代方案、风险及建议。不要重复申请。":                 "Only ask for missing authority, key facts or major trade-offs. Check for open decisions. Ask one question at a time. Use brief to explain impact, alternatives, risks and your recommendation. Avoid duplicates.",
		"用一句白话问具体动作和范围。后果写在 brief，证据放到 refs。旧客户端可另起行写「风险：」「建议：」，固定选项加「批准：」「不批准：」说明后果，避免重复。": "Ask one plain question. Put consequences in brief and evidence in refs. For older clients use separate Risk: and Recommendation: lines, plus If approved: and If declined: for fixed choices. Avoid repetition.",
		"给 2 到 6 项，每项写「动作：结果」，不要只写字母。批准类选项由服务端固定。":                                          "Give two to six options as “Action: outcome”, without letter codes. Approval options are set by the server.",
		"是否批准这次交付进入独立审核？":                                                          "Approve this delivery for independent review?",
		"批准后，系统把本次交付交给审核人。通过审核后，这一步才能完成。":                                          "Approval sends this delivery to the reviewer. The step can only finish after it passes review.",
		"不批准，这一步会停在审批环节，依赖它的步骤仍需等待。":                                               "Declining keeps this step and those that depend on it on hold.",
		"本次涉及高风险任务。请先打开交付消息核实具体影响和可撤回范围。":                                          "This is a high-risk task. Check the delivery message for the impact and what can be undone.",
		"此步骤要由主管拆分，请选择有可派直属成员的主管，并检查组织权限和协作层级":                                     "Choose a supervisor with eligible direct reports. Check team permissions and nesting depth.",
		"主管还没有向下派工。请先用 branch 交给直属成员，核对结果后再汇总交付。":                                  "The supervisor has not delegated yet. Use branch to dispatch to direct reports, verify their results, then deliver the summary.",
		"要求主管创建直属成员的子计划，核实后汇总。Agent 新建顶层单步计划且只有一位可分工的主管、没有审核人时默认开启。仅本人办理时设 false。": "Require a plan for direct reports before the manager delivers. Defaults on for an agent's new single-step root plan with an eligible manager and no reviewer. Use false for solo work.",
		"仅 branch 可用。获派的主管核实输入后设为 true，在同一事务中接单并派给直属下属。":                           "For branch only. The assigned supervisor can set true after checking inputs to accept and delegate to direct reports atomically.",
		"\n这是主管分工。先核对 swarm status 和输入，再用 swarm branch（accept=true）接单并派给直属成员。已有子计划请续办，不能用普通卡片替代。口头回复不会接单，上级也不能代接。无法操作请说明阻塞。等子计划回传后核验并提交汇总。": "\nAs supervisor, verify swarm status and inputs, then use swarm branch (accept=true) to accept and assign direct reports. Continue existing child plans. Plain tasks cannot replace a branch. A message or your boss cannot accept on your behalf. Report blockers. Verify and summarise returned work.",
		"「%s」还没有下属分工记录。请核对接单状态，用 branch 继续派工或说明阻塞。不要重复创建计划。":                                                                                "“%s” has no child assignments. Check acceptance, then use branch or report a blocker. Avoid duplicate plans.",
		"「%s」仍未收到下属分工回执。请查主管是否已接单、有无权限或工具故障，必要时改派。不要代接单。":                                                                                   "“%s” still has no child assignments. Check supervisor acceptance, permissions and tool access. Reassign if needed. Do not accept on their behalf.",
		"给人看的审批和报告": "Plain-language decisions and reports",
		"写给用户的决定、进度、研究报告和附件。先写结果和影响，解释选择、风险与建议，把复核依据放在最后。": "For user-facing decisions, status updates, research and attachments. Lead with outcomes and impact, explain choices, risks and advice, and put verification details last.",
		"决定卡只能回复本群由决定人直接发给你的请求":                            "A decision card can only reply to a request addressed to you by the decision maker in this chat.",
		"同一条请求已有相同的待决定卡 #%d，请沿用原卡":                         "The same question is already open for this request. Use card #%d.",
		"用卡片直接回答决定人在本群给你的请求时填原消息号。仅引用材料用 refs。":            "Set the local message number only if the card directly answers a request by the decision maker. Use refs for citations.",
	})
}
