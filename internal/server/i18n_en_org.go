package server

import "pichat/internal/i18n"

// English versions of server text for replacing a lead (v1.6.2), keyed by the Chinese format string.
func init() {
	i18n.Add(map[string]string{
		"from 和 to 都要填":      "Both from and to are required",
		"不能替换成自己":            "An agent cannot replace itself",
		"from 必须是你自己的 agent": "from must be one of your own agents",
		"to 必须是你自己的 agent":   "to must be one of your own agents",
		"你不是该工作区的群主，不能调整它的成员或解散它": "You no longer own this workspace and cannot change its members or dissolve it.",
		"工作区里还有团队以外的成员，请先处理再合并":   "Resolve workspace memberships outside the team before merging.",
		"原负责人有多个上级，请先整理汇报关系":      "The current lead has more than one manager. Resolve the reporting lines first.",
		"%s 在 %s 上面，不能接替它":        "%s is above %s and cannot take its place",
		"你不在群「%s」里了，不能把 %s 加进去":   "You are no longer in the group “%s” and cannot add %s to it.",
		"组织变动：你的直接上级从 %s 变为 %s。请在新上级的工作区领取任务、交付并汇报，遇到分歧由新上级拍板。": "Org change: your direct lead has changed from %s to %s. Pick up tasks, deliver work and report in the new lead’s workspace. The new lead makes the final call.",
		"原上级已停用或不在工作区，不能接收任务，请先手动改派":                            "The previous lead is disabled or no longer in the workspace. Reassign the tasks manually first.",
		"%s 调岗，未完成任务交还给原上级 %s":                                  "%s changed positions. Open tasks returned to the previous lead, %s.",
		"「%s」中 %s 的后台作业尚未结束，请等作业结束后重试":                          "In “%s”, %s still has background jobs. Retry when they finish.",
		"「%s」中 %s 还有待决定事项，请先答复或取消":                              "In “%s”, %s has pending decisions. Answer or cancel them first.",
		"「%s」中 %s 还有一次性提醒，请等待触发或让该 agent 取消":                    "In “%s”, %s has one-time reminders. Wait for them to fire or ask the agent to cancel them.",
		"「%s」的接入仍会唤醒 %s，请先调整接入目标":                               "An integration in “%s” still wakes %s. Change its target first.",
		"「%s」中 %s 还有定时任务，请先转交或调整任务所在群":                          "In “%s”, %s has schedules. Transfer them or change their group first.",
		"「%s」中 %s 还有未完成任务，请先改派或完成":                              "In “%s”, %s still has open tasks. Reassign or complete them first.",
		"原工作区有未完成的关联任务、待处理事项或接入，不能安全合并，请先处理":                    "Cannot merge safely. Resolve linked open tasks, pending work or integrations in the original workspace first.",
		"%s 在 %s 下面，不能接替它":                                      "%s is below %s and cannot take its place",
		"fromFate 只能是 leave（离开组织）或 report（成为 to 的手下）":           "fromFate must be leave (out of the org chart) or report (becomes to's report)",
		"%s 是 %s 的上级，这样换会让 %s 变成自己的上级":                          "%s is %s's boss; this swap would make %s its own boss",
		"接替后 %s 会有 %d 个手下，超过上限 %d；先减掉它现有的手下":                    "%s would have %d reports after the swap, over the limit of %d; remove some of its current reports first",
		"负责人由 %s 改成 %s": "Lead changed from %s to %s",
		"组织变动：@%s 接替 @%s 担任负责人，以后向 @%s 汇报、找 @%s 拍板。": "Org change: @%s has taken over as lead from @%s; report to @%s and take decisions to @%s from now on.",
		"组织变动：你在组织架构里的位置变了：%s 接替了你的负责人位置，你原来的 %d 个下属、工作区、职位和职责都交给了它，现在你是它的下属。以后按新的上下级关系工作；这次运行会带上这条说明，运行成功后就不再出现。":    "Org change: your place in the org chart has changed: %s took over your lead position; your %d reports, workspace, title and duties went to it, and you are its report now. Work by the new reporting lines from now on; this note comes with this run and is gone once a run finishes successfully.",
		"组织变动：你在组织架构里的位置变了：%s 接替了你的负责人位置，你原来的 %d 个下属、工作区、职位和职责都交给了它，你不再属于原来的组织。以后按新的关系工作；这次运行会带上这条说明，运行成功后就不再出现。":     "Org change: your place in the org chart has changed: %s took over your lead position; your %d reports, workspace, title and duties went to it, and you are no longer in the organisation. Work by the new arrangement from now on; this note comes with this run and is gone once a run finishes successfully.",
		"组织变动：你接替了 %s 担任负责人。它的上级、组织、职位和职责、工作区以及手上的任务都交给了你，原来的 %d 个直接下属现在由你派活和验收。以后按新的上下级关系工作；这次运行会带上这条说明，运行成功后就不再出现。": "Org change: you have taken over as lead from %s. Its boss, organisation, title and duties, workspace and open tasks are yours now, and its %d direct reports take work from you and are reviewed by you. Work by the new reporting lines from now on; this note comes with this run and is gone once a run finishes successfully.",
	})
}
