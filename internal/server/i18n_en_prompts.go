package server

import "pichat/internal/i18n"

// English versions of server text (prompts area), keyed by the Chinese format string.
func init() {
	i18n.Add(map[string]string{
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
		"高风险改动（交易、实盘、数据、权限、全局机制）交付前用：开一个没参与开发的 subagent，只看这次改动，独立找问题。": "Use before handing in a high-risk change (trading, live trading, data, permissions, global mechanisms): start a subagent that took no part in the development, have it look only at this change and find problems independently.",
		`# 独立复查

自己写的东西自己很难看出问题。高风险的改动交付前，找一个没参与开发的人再看一遍。

## 什么时候用
- 任务风险是高（交易、实盘、资金、删数据、权限、全局机制）。
- 或者项目明确要求独立复查。

## 怎么做
1. 开一个新的 subagent（不要用开发时的会话，它会带着你的思路）。能选模型时用便宜的模型。
2. 只给它这些：任务目标、验收标准、这次改动的 diff、相关的测试结果。不给你的分析过程。
3. 让它回答：会不会出错、哪里可能出错、有没有漏掉的情况、怎么回滚。
4. 它指出的问题：确实存在的改掉；你认为不是问题的，在交付里写一句为什么。
5. 把复查结论附在交付里。`: `# Independent check

It's hard to see the problems in what you wrote yourself. Before handing in a high-risk change, have someone who took no part in the development look it over.

## When to use it
- The task's risk is high (trading, live trading, funds, deleting data, permissions, global mechanisms).
- Or the project requires an independent review.

## How
1. Start a new subagent (don't use the development session, it carries your line of thinking). If you can choose the model, use a cheap one.
2. Give it only: the task goal, the acceptance criteria, the diff of this change, the relevant test results. Don't give it your analysis.
3. Have it answer: will it go wrong, where could it go wrong, are there cases that were missed, how to roll back.
4. Problems it points out: fix the ones that are real; for ones you think aren't problems, write a sentence in the hand-in saying why.
5. Attach the check's conclusion to the hand-in.`,
		"没有这个 skill":    "no such skill",
		"skill 最多 %d 字": "a skill can be at most %d characters",
	})
}
