// English text for the workstream (【主线·事项·步骤】) additions, keyed by the Chinese text in t('…').
export const workstream: Record<string, string> = {
  // lib/workstream.ts: health and actions
  '正常': 'On track',
  '有风险': 'At risk',
  '卡住': 'Blocked',
  '开工': 'Started',
  '提交': 'Submit',
  '修复': 'Fix',
  '审核': 'Review',
  '测试': 'Test',
  '审批': 'Approve',
  '合入': 'Merge',
  '通过': 'Passed',
  '进展': 'Progress',
  '打回第 {n} 轮': 'Sent back, round {n}',
  '审批申请': 'Decision asked',
  '批复': 'Decision decided',
  '★里程碑': '★ Milestone',
  '{who}：{detail}': '{who}: {detail}',
  '◆目标变更': '◆ Goal changed',
}
