package server

import "pichat/internal/i18n"

// English for the workstream (【主线·事项·步骤】) additions (fork-local, kept apart from upstream's
// files).
func init() {
	i18n.Add(map[string]string{
		// workstream.go: the hint appended to task_add / task_update / delegate results
		"提醒（只提醒，任务已经建好）：标题里的主线「%s」不存在，你的团队里还没有以「%s」开头的主线任务。已有主线：%s。建议改用已有名字，或者先建一个主线任务。": "Note (advice only, the task is saved): the line \"%s\" in the title does not exist yet, your team has no line task starting with \"%s\". Existing lines: %s. Reuse one of those names, or create the line task first.",
		"提醒（只提醒，任务已经建好）：标题里的事项「%s」不存在，主线「%s」下还没有这个事项。这条主线下已有事项：%s。建议改用已有名字，或者先建一个事项任务。":  "Note (advice only, the task is saved): the item \"%s\" in the title does not exist yet under the line \"%s\". Items under that line: %s. Reuse one of those names, or create the item task first.",
		"暂无": "none yet",
	})
}
