import { test } from 'node:test'
import assert from 'node:assert/strict'
import { decisionBrief } from './decision-brief.ts'

test('ordinary choices separate the request, a risk inside a paragraph and the proposed timing', () => {
  const d = {
    question: '能否在空闲时更新通知程序？\n之前说好了要发日报。检查通过了，但重启时可能收不到新消息。建议今天 11:05 确认没人使用再更新。\n批准：先备份，失败就恢复。\n不批准或未回复：两个服务保持原状。',
    options: ['不批准：继续用旧版。', '批准：检查后更新。'],
  }
  const b = decisionBrief(d)
  assert.equal(b.title, '能否在空闲时更新通知程序？')
  assert.equal(b.context, '之前说好了要发日报。检查通过了。')
  assert.equal(b.risk, '重启时可能收不到新消息。')
  assert.equal(b.advice, '今天 11:05 确认没人使用再更新。')
  assert.deepEqual(b.choices, [
    { title: '不批准', detail: '继续用旧版。', explanation: '不批准或未回复：两个服务保持原状。' },
    { title: '批准', detail: '检查后更新。', explanation: '先备份，失败就恢复。' },
  ])
  assert.deepEqual(d.options, ['不批准：继续用旧版。', '批准：检查后更新。'])
})

test('fixed approval choices keep the actual task in view and distinguish the agent’s promises', () => {
  const b = decisionBrief({
    taskApproval: 'pending', taskId: 't_x',
    question: '【高风险】这件事可以算完成了吗？\n风险：还没收到通知。\n建议：等下一条。\n批准后，登记结果。\n不批准，等收到通知再问。\n申请批准的任务是「更新程序」（t_x）',
    options: ['批准此任务', '不批准'],
  })
  assert.equal(b.title, '这件事可以算完成了吗？')
  assert.match(b.context, /更新程序/)
  assert.equal(b.risk, '还没收到通知。')
  assert.equal(b.advice, '等下一条。')
  assert.deepEqual(b.choices.map(c => c.explanation), ['登记结果。', '等收到通知再问。'])
})

test('unlabelled choices never pick up an approval effect or risk from their position', () => {
  const b = decisionBrief({ question: '选哪个时段？\n批准：本周执行。', options: ['15:00', '16:30', 'https://example.org'] })
  assert.equal(b.risk, '')
  assert.equal(b.advice, '')
  assert.equal(b.context, '批准：本周执行。')
  assert.deepEqual(b.choices.map(c => c.title), ['15:00', '16:30', 'https://example.org'])
  assert.ok(b.choices.every(c => !c.explanation))
})

test('ambiguous mappings stay with the original context without dropping conditions', () => {
  const b = decisionBrief({
    question: '请选一个地点。\n要等确认。\n批准：马上出发。\n不批准的话，明天再看。',
    options: ['批准：去甲地', '批准：去乙地', '暂缓'],
  })
  assert.equal(b.context, '要等确认。\n批准：马上出发。\n不批准的话，明天再看。')
  assert.ok(b.choices.every(c => !c.explanation))
})

test('settings changes and explicit labels work in English, including a conditional risk', () => {
  const b = decisionBrief({
    changes: [{ agentId: 'a_1', title: 'Editor' }],
    question: 'Change this title?\nRisk: Other users may see it. Check spelling first.\nRecommendation: Wait.\nIf approved: I will verify the change.\nIf declined: I will ask later.',
    options: ['Approve all', 'Decline'],
  })
  assert.equal(b.risk, 'Other users may see it. Check spelling first.')
  assert.equal(b.advice, 'Wait.')
  assert.deepEqual(b.choices.map(c => c.explanation), ['I will verify the change.', 'I will ask later.'])
})

test('when no structure is available the complete question and arbitrary choices survive', () => {
  const b = decisionBrief({ question: 'Which file?', options: ['A', 'B', 'C', 'D', 'E', 'F'] })
  assert.equal(b.title, 'Which file?')
  assert.equal(b.context, '')
  assert.equal(b.choices.length, 6)
  assert.equal(b.choices[5].title, 'F')
})

test('a qualifier stays with the risk and a task reference stays visible', () => {
  const b = decisionBrief({
    question: '【高风险】可以执行吗？如果测试通过了，但新文件还没同步，可能丢失记录。\n申请批准的任务是「风险报表」（t_sample）',
    taskApproval: 'pending', options: ['批准此任务', '不批准'],
  })
  assert.equal(b.risk, '如果测试通过了，但新文件还没同步，可能丢失记录。')
  assert.equal(b.context, '申请批准的任务是「风险报表」（t_sample）')
})

test('labels do not imply a fixed approval for generic choices', () => {
  const b = decisionBrief({
    question: '选哪个？\n批准：压缩图片。\n不批准：不动。', options: ['Yes', 'No'],
  })
  assert.equal(b.choices[0].explanation, '')
  assert.equal(b.context, '批准：压缩图片。\n不批准：不动。')
})
