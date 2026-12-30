package server

import "pichat/internal/i18n"

func init() {
	i18n.Add(map[string]string{
		relayToolHelp: " For a pending system relay decision, set send replyTo to the notice sequence. Begin with [relay:continue] and mention the selected leads, or begin with [relay:pause] without mentions. After a pause, use pmRelay.replyTo from work_status in a fresh turn only if new evidence warrants continuing. This affects communication only.",
		"两位主管的接力已到上限，原消息 #%d 未唤醒对方。请核对任务、最新授权和已接单情况，自行决定。用 message 工具（action=send，replyTo 取本条通知序号）回复。继续时以【继续接力】开头并点名需要行动的主管，写明下一步和停止条件。暂停时以【暂停接力】开头，不点名并说明原因。无新工作就暂停，不重放旧消息，不扩大业务授权。每轮最多互叫 %d 次。": "The relay has stopped. Message #%d did not wake its peer. Review current instructions and receipts. Reply to this system notice with the message tool, action=send and the notice sequence as replyTo. Start with [relay:continue] and mention only the leads needed, giving the next step and stopping criteria, or start with [relay:pause] without mentions and explain why. Pause if there is no new work. Never replay old messages or extend business authority. Each round allows %d peer wakes.",
		"请回复当前接力通知。继续用【继续接力】并点名主管，暂停用【暂停接力】且不要点名。": "Reply to the current notice with [relay:continue] and mention the leads, or use [relay:pause] without mentions.",
	})
}
