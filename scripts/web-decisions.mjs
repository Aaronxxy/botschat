// A real isolated service and browser. Only the sample messages are synthetic.
// node scripts/web-decisions.mjs ./pichat /path/to/playwright/index.mjs /path/to/chrome [output-dir]
import assert from 'node:assert/strict'
import { join } from 'node:path'
import { runViews } from './visual-test.mjs'

await runViews(async ({ engine, page, base, gid, api, post, route, input, row, output, screenshot, messages }) => {
  const report = await post('**建议明早再更新通知服务。** 今晚还有一批提醒要发，重启时可能延迟两分钟。\n\n测试环境的 100 条提醒都已送达，正式环境能否补发仍未验证。值班同事明早会先检查补发功能。\n\n## 核查依据\n\n- 测试记录 `notify-dry-run.log`\n- 送达 100 条，漏发 0 条。')
  const { task } = await api('/groups/' + gid + '/tasks', { title: '更新通知服务', goal: '保留所有待发提醒', assigneeId: report.author.id, dependsOn: [], risk: 'high', status: 'doing' })
  const ask = async fields => (await api('/groups/' + gid + '/decisions', fields, true)).decision
  const choices = await ask({
    question: '下周的周报什么时候发？', options: ['周一上午：开会前看完上周的结果。', '周五下午：提前安排下周的工作。'],
    brief: { risk: '周五的报告不含周末数据。', recommendation: '选周一上午，这样能看完一整周。' },
  })
  const approval = await ask({
    question: '今晚 8 点重启通知服务吗？', taskId: task.id, options: ['No','Yes'], refs: [report.seq, report.seq],
    brief: { impact: '值班同事今晚更新，所有人都会用上新版。', alternative: '今晚照常发提醒，明早再安排更新。', risk: '提醒可能晚到两分钟。还没验证漏发后能否补发。', recommendation: '明早再更新，先保证今晚的提醒按时送达。' },
  })
  assert.equal(approval.taskApproval, 'pending')
  const writes = []
  page.on('request', req => {
    if (req.method() !== 'GET' && /\/decisions\/|\/messages$/.test(req.url())) writes.push(req.url())
  })
  const button = (el, name) => el.getByRole('button', { name, exact: true })
  const goto = seq => page.goto(base + '/#/g/' + gid + '?seq=' + seq, { waitUntil: 'domcontentloaded' })
  const fits = el => el.evaluate(e => e.scrollWidth <= e.clientWidth + 1 && e.getBoundingClientRect().right <= innerWidth + 1)
  const shot = async (el, label) => {
    if (output) await el.screenshot({ path: join(output, label + '.png'), animations: 'disabled' })
  }
  await page.setViewportSize({ width: 1060, height: 930 })
  await page.goto(base + '/#/decisions', { waitUntil: 'domcontentloaded' })
  const main = page.locator('main')
  const card = main.locator('article').filter({ hasText: approval.scope.question })
  await card.locator('h3').waitFor()
  await page.evaluate(() => document.fonts.ready)
  assert((await card.innerText()).includes(approval.brief.risk))
  assert.equal(await card.getByText('#' + report.seq, { exact: true }).count(), 1)
  await screenshot('inbox')
  await shot(card, 'approval')
  for (const width of [320, 390, 768]) {
    await page.setViewportSize({width, height: 900})
    assert(await fits(card), 'inbox layout exceeded ' + width)
    if (width === 390) await shot(card, 'approval-mobile')
  }
  await button(card, '请解释一下').click()
  await page.waitForFunction(() => document.querySelector('textarea')?.value.includes('还没做决定'))
  assert.deepEqual(writes, [])
  // Explicitly send the clarification to the synthetic agent. It must
  // notify the author without closing the card or granting permission.
  const [sent] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'POST' && r.url() === base + '/api/v1' + route),
    input.press('Enter'),
  ])
  const question = (await sent.json()).message
  assert.equal(question.replyTo, approval.seq)
  const inbox = await api('/inbox', undefined, true, 'GET')
  assert(inbox.groups.some(g => g.id === gid && g.repliesToMe > 0 && g.lastSeq === question.seq))
  assert.deepEqual(inbox.directRequests.map(r => [r.groupId, r.seq, r.agentId]), [[gid, question.seq, report.author.id]])
  assert.equal(writes.length, 1)
  assert(writes[0].endsWith('/messages'))
  writes.length = 0
  const pending = (await api('/decisions', undefined, false, 'GET')).decisions
  assert(pending.some(d => d.id === approval.id && d.status === 'open' && d.taskApproval === 'pending'))
  await page.reload({ waitUntil: 'domcontentloaded' })
  await goto(approval.seq)
  const chat = row(approval.seq).locator('article')
  await chat.locator('h3').waitFor()
  assert(await fits(chat))
  assert.equal((await chat.innerText()).split(approval.scope.question).length, 2)
  const explain = button(chat, '请解释一下')
  await input.fill('未发送草稿')
  await explain.click()
  assert.equal(await input.inputValue(), '未发送草稿')
  await input.fill('')
  await explain.click()
  assert.match(await input.inputValue(), /还没做决定.*请勿执行/)
  await input.fill('')
  await button(chat, '批准此任务').click()
  const dialog = page.getByRole('alertdialog')
  const confirm = button(dialog, '确认批准')
  await confirm.waitFor()
  assert((await dialog.innerText()).includes(approval.brief.risk))
  assert(await fits(dialog))
  await button(dialog, '取消').click()
  await dialog.waitFor({state: 'hidden'})
  assert.deepEqual(writes, [])
  await page.reload({ waitUntil: 'domcontentloaded' })
  const appendix = row(report.seq).locator('details').filter({ hasText: '核查依据' })
  await appendix.locator('summary').waitFor()
  assert(!(await appendix.evaluate(el => el.open)))
  assert((await row(report.seq).innerText()).includes('仍未验证'))
  assert(!(await row(report.seq).innerText()).includes('notify-dry-run.log'))
  await appendix.locator('summary').click()
  await appendix.getByText('notify-dry-run.log').waitFor()
  await shot(row(report.seq), 'report')
  await button(row(report.seq), '请简明解释').click()
  assert.match(await input.inputValue(), /三句白话.*请勿执行/)
  assert.deepEqual(writes, [])
  assert.equal((await api(route, undefined, false, 'GET')).messages.at(-1).seq, question.seq)
  // Explicitly approve only this synthetic card, and verify the server receipt.
  await button(chat, '批准此任务').click()
  await confirm.waitFor()
  const [receipt] = await Promise.all([
    page.waitForResponse(base + '/api/v1/decisions/' + approval.id + '/answer'),
    confirm.click(),
  ])
  const result = (await receipt.json()).decision
  assert.equal(result.answerOption, 0)
  assert.equal(result.taskApproval, 'approved')
  await row(approval.seq).getByText('已批准此任务', {exact: true}).waitFor()
  assert.equal(writes.length, 1)
  const regular = row(choices.seq).locator('article')
  await button(regular, '选「周五下午」').click()
  await regular.waitFor({state:'hidden'})
  const answer = (await api(route, undefined, false, 'GET')).messages.find(m=>m.seq===choices.seq).decision
  assert.equal(answer.answerOption, 1)
  assert.equal(answer.answer, choices.options[1])
  assert.equal(writes.length, 2)
  // A text answer that matches a real button label is still only a comment.
  const other = (await api('/groups/' + gid + '/tasks', { title: '更新报表服务', assigneeId: report.author.id, dependsOn: [], risk: 'high', status: 'doing' })).task
  const check = await ask({ question: '现在更新报表吗？', taskId: other.id, options: ['Yes', 'No'] })
  await api('/decisions/' + check.id + '/answer', { text: '批准此任务' })
  await row(check.seq).getByText('仅文字回复，未批准', {exact:true}).waitFor()
  assert.equal(await row(check.seq).getByText('已批准此任务', {exact:true}).count(), 0)
  assert.deepEqual(messages, [])
  console.log('PASS',engine,'decisions, linked evidence, real click receipts, drafts and report appendix')
})
