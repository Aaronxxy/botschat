package server

import "pichat/internal/i18n"

// English for the workstream (【主线·事项·步骤】) additions (fork-local, kept apart from upstream's
// files).
func init() {
	i18n.Add(map[string]string{
		"仅按真人明确指令更新原主任务。暂停用 paused，人工接管用 taken_over，明确恢复用 active 并补充新进展和验收。此字段只记录跟进状态，不控制作业和提醒。": "On explicit human instruction, mark the original main task paused or taken_over for human takeover. Resume with active and fresh progress and checkpoint only on explicit instruction. Tracking has no effect on jobs or alarms.",
		"只能调整未完成主任务的跟进状态":                    "Change tracking only for an open, tracked primary task.",
		"跟进状态只能是 active、paused 或 taken_over": "Tracking must be active, paused or taken_over.",
		"调整跟进状态时不能取消跟进":                      "Cannot dismiss tracking while changing its state.",
		"持续目标汇报 progress 时附上本轮阶段。current 写正在做的步骤和实测进度，completed 写最近完成的阶段，next 写下一步，concern 写具体风险。未知项省略，验收条件填 checkpoint。": "With progress on an ongoing outcome, report the current step and measured progress in current, last finished step in completed, next action in next and specific risks in concern. Omit unknowns. Use checkpoint for the next verification.",
		"flow 必须和非空 progress 一起提交，只能填写 completed、current、next 和 concern":                                                  "Include flow with nonempty progress. Use only completed, current, next and concern.",
		"每个阶段名称最多 40 字":         "Limit each stage to 40 characters.",
		"请填写 current，各阶段名称不能重复": "Provide current and use distinct stage labels.",
		"concern 最多 80 字":       "Limit concern to 80 characters.",
		"仅独立且持续的交付目标填写下次验收条件或时间，同时给出 goal 和原始真人请求 sourceSeq。单次事项、辅助步骤和例行工作即使设置提醒也留空。": "For an independent ongoing outcome, specify the next verification condition or time with goal and the original human request sourceSeq. Omit for one-offs, supporting steps and routine work, even with a reminder.",
		"持续目标的下一次验收条件或时间，更新原主任务，留空字符串可取消跟进。":                                          "Next check condition or time for an ongoing outcome. Update the original main task. An empty string clears tracking.",
		"拆分任务时填本群的直接父任务 ID。前置依赖不代表拆分。":                                                "For a subtask, the direct parent task ID in this chat. Prerequisites do not imply parentage.",
		"派工属于现有目标时填写本次运行来源会话的父任务 ID。":                                                 "For work delegated under an existing goal, the parent task ID in the chat that triggered this run.",
		"｜下次验收 %s": " | Next check %s",
		"审核和返工已有来源，不要再指定 parentTaskId":    "Reviews and rework already have an origin. Omit parentTaskId.",
		"parentTaskId 必须是来源会话中有权修改的未冻结任务": "parentTaskId must be an unfrozen task you may edit in the originating chat.",
		"只能在创建任务时指定 parentTaskId":         "Set parentTaskId only when creating a task.",
		// workstream.go: the hint appended to task_add / task_update / delegate results
		"流程图提醒（任务已保存）：标题里的主线「%s」不存在，你的团队里还没有以「%s」开头的主线任务。已有主线：%s。仅影响流程图，无需额外建任务。": "Note (advice only, the task is saved): the line \"%s\" in the title does not exist yet, your team has no line task starting with \"%s\". Existing lines: %s. Only the flowchart is affected. No extra task is needed.",
		"流程图提醒（任务已保存）：标题里的事项「%s」不存在，主线「%s」下还没有这个事项。这条主线下已有事项：%s。仅影响流程图，无需额外建任务。":  "Note (advice only, the task is saved): the item \"%s\" in the title does not exist yet under the line \"%s\". Items under that line: %s. Only the flowchart is affected. No extra task is needed.",
		"暂无": "none yet",
		// jobs_gone.go: a background job whose process is gone without a report
		"它没有回报结果就消失了，可能被 kill -9、因内存不足被系统结束，或机器重启了。": "It vanished without reporting a result: killed with kill -9, ended by the system for lack of memory, or the machine restarted.",
		"⚠️ 后台任务的进程已经不在": "⚠️ Background job process gone",
	})
}
