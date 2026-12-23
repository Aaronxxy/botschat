package server

import "pichat/internal/i18n"

// English versions of server text (prompts area), keyed by the Chinese format string.
func init() {
	i18n.Add(map[string]string{
		"[交互视图 %d]": "[Interactive view %d]",
		"交互视图":      "Interactive views",
		"在 Pi-Chat 回答里主动设计自包含 HTML。适用于地图与围栏、趋势、调参推演、数据探索、核验依据和原理演示。": "Proactively design self-contained HTML for Pi-Chat replies about maps, geofences, trends, simulations, data exploration, verification and explanations.",
		visualizeSkill: visualizeSkillEn,
		// shared skill self-check
		"交付前自查": "Self-check before handing in",
		"改代码、配置或报告时使用。按验收目标与风险选择验证，交付时说明结果、证据和限制。": "Use for code, configuration and reports. Match checks to acceptance criteria and risk, then report results, evidence and limitations.",
		`# 交付前自查

先明确要改变的行为和验收条件。优先解决真实问题，选满足要求的简单方案。新增抽象、依赖、开关或兼容层前，确认具体需求和维护成本。

## 按影响验证
- 修复缺陷先复现，修改后验证原例和相关边界。数据计算抽样独立核算，页面改变核对相关交互和布局。
- 局部改动先跑相关检查。共享逻辑、跨模块或发布改动扩大回归范围。遵守项目要求的全部检查。
- 资金、生产、数据完整性和权限变更严格核实授权、失败路径和回滚。清理数据前核实备份和恢复能力。高风险交付安排独立复查。
- 缺少证据就查原始结果或换低成本验证，无法验证时说明缺什么、影响和替代证据。

回复派活消息，简述结果位置、通过的检查、遗留风险和下一步。不要把尝试过或仅已启动的工作报成完成。`: `# Self-check before handing in

Define the expected behaviour and acceptance criteria. Solve real problems with the simplest adequate approach. Justify abstractions, dependencies, switches and compatibility layers with concrete needs and maintenance cost.

## Match verification to impact
- Reproduce defects and verify the original case and related boundaries. Check calculations independently on a sample. Exercise relevant UI interactions and layout.
- Start with relevant checks for a local change. Expand regression testing for shared logic, cross-module work or releases. Run all checks required by the project.
- For money, production, data integrity or access changes verify authority, failure paths and rollback. Verify backups and recovery before cleanup. Arrange independent review for high risk.
- Seek primary results or a cheaper test when evidence is missing. Identify remaining gaps, impact and alternative evidence.

Reply to the assignment with results, location, checks, remaining risk and next step. Never claim completion based on an attempt or start alone.`,
		// shared skill review
		"审核规则": "Review rules",
		"验收代码、方案或报告时使用。按风险核对约定标准，集中给出可验证的缺陷，最多打回三轮。": "Review code, plans or reports against agreed criteria. Consolidate verifiable findings, with at most three rounds of rejection.",
		`# 审核规则

先核对目标、验收条件、变更范围和自查结果。低风险核对相关检查，中风险验证关键路径和边界，高风险逐项验证授权、数据完整性、生产影响和回滚。

- 第一轮集中列出阻塞交付的缺陷。每项说明触发条件、证据、实际影响和修复通过标准。证据不足先自己核实，能用最小实验确认就做。
- 偏好、推测和额外需求列为建议。后续只验证修复和受影响的回归；发现新的重大风险仍须指出。
- 用 task_update 给结论。review=pass 标完成；review=reject 在 note 写未通过项和验证方法。第三次打回自动暂停，由主管换方案、改派或处理缺口，不得重复同一轮。
- 审核不能代替必要的 owner 批准。`: `# Review rules

Check the goal, acceptance criteria, scope and self-check. Verify relevant checks for low risk, key paths and boundaries for medium risk, and authority, integrity, production impact and rollback for high risk.

- Consolidate blocking defects in the first round. Give the trigger, evidence, concrete impact and pass criteria. Resolve uncertainty directly with a small test when possible.
- Keep preferences, speculation and extra requirements advisory. Later rounds focus on fixes and related regressions. Always flag newly discovered material risks.
- Use task_update with review=pass to close, or review=reject with failed items and verification in note. After three rejections the task pauses automatically. The lead should change approach, reassign or resolve the gap.
- Review cannot substitute for required owner approval.`,
		// shared skill independent-check
		"独立复查": "Independent check",
		"交付高风险改动前，请未参与制作的审核人独立核对交付和风险。": "Before delivering high-risk changes, have a reviewer who did not produce them independently verify the results and risks.",
		`# 独立复查

自己写的东西自己很难看出问题。高风险的改动交付前，找一个没参与开发的人再看一遍。

## 什么时候用
- 任务风险是高（交易、实盘、资金、删数据、权限、全局机制）。
- 或者项目明确要求独立复查。

## 怎么做
1. 核实实际作者和指定审核人。请未参与制作、具备相应权限和能力的审核人复查。只能在允许的范围内委派，缺人时标为待验收。辅助检查不能代替终审或 owner 审批。
2. 提供任务目标、验收标准、成果消息编号、本次改动的 diff 和相关测试结果，让审核人独立判断。
3. 请审核人回答：会不会出错、哪里可能出错、有没有漏掉的情况、怎么回滚。
4. 审核人指出的问题：确实存在的改掉；你认为不是问题的，在交付里写一句为什么。
5. 把复查结论附在交付里。`: `# Independent check

It's hard to see the problems in what you wrote yourself. Before handing in a high-risk change, have someone who took no part in the development look it over.

## When to use it
- The task's risk is high (trading, live trading, funds, deleting data, permissions, global mechanisms).
- Or the project requires an independent review.

## How
1. Verify actual authorship and the assigned reviewer. Ask a qualified, authorised reviewer who did not produce the work. Delegate within permissions and mark the delivery pending if no reviewer is available. Supplementary checks cannot replace final review or owner approval.
2. Share the goal, acceptance criteria, delivery message number, diff and test results. Let the reviewer form an independent judgement.
3. Ask the reviewer: will it go wrong, where could it go wrong, are there cases that were missed, how to roll back.
4. For issues raised by the reviewer, fix the ones that are real; for ones you think aren't problems, write a sentence in the hand-in saying why.
5. Attach the check's conclusion to the hand-in.`,
		"没有这个 skill":    "no such skill",
		"skill 最多 %d 字": "a skill can be at most %d characters",
	})
}
