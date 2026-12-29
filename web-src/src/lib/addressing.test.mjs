import { test } from 'node:test'
import assert from 'node:assert/strict'
import { outgoingText, previewRoute, recipients } from './addressing.ts'

const alex = { kind: 'agent', nick: '研发', id: 'a' }
const eve = { kind: 'agent', nick: '研发-二', id: 'b' }
const me = { id: 'me', kind: 'human', nick: '甲' }
const peer = { id: 'h', kind: 'human', nick: '审核' }
const team = { id: 'g', kind: 'group', myRole: 'owner', members: [me, peer, alex, eve], visualRecipients: ['a', 'b'] }
const preview = (text, reply, visual = '', group = team) =>
  previewRoute(group, me.id, outgoingText(text), reply, undefined, visual)

test('examples remain silent even when the first line is blank or a request has a mode prefix', () => {
  for (const txt of [
    '\r\n   \r\n    @研发',
    '  \t@all',
    '> @all\r\n> @研发',
    '\\@研发',
    'dev@研发',
    '代码：`@研发-二`',
    '``用 \\` @研发``',
    '[Visualize]     @研发',
    '[Visualize] [Swarm] ~~~~text\n@all\n~~~\n@研发\n~~~~',
    '```txt\r\n@研发\r\n@all\r\n```',
    '```@研发 未闭合\n@all',
  ]) {
    const r = recipients(outgoingText(txt), team.members)
    assert.equal(r.all, false, txt)
    assert.equal(r.ids.size, 0, txt)
  }
  const mixed = preview('```\n@all\n```\n@研发-二，参考 `@研发`。')
  assert.deepEqual(mixed.addressed, [eve])
  assert.equal(mixed.choose, false)
  assert.deepEqual(preview('`x\\` @研发').addressed, [alex])
})

test('plain posts stay quiet, and explicit addressees, replies and direct chats win over inference', () => {
  assert.deepEqual(previewRoute(team, me.id, '群公告').notify, [])
  assert.deepEqual(preview('@all 复核').addressed, [alex, eve])
  assert.deepEqual(preview('作图', 'b').addressed, [eve])
  assert.deepEqual(preview('作图', undefined, 'a').addressed, [alex])
  assert.equal(preview('作图').target, undefined)
  const one = { ...team, visualRecipients: ['a'] }
  for (const text of ['@研发3 画图', '@审核 画图', '@all 画图']) {
    assert.equal(preview(text, undefined, '', { ...one, myRole: 'member' }).target, undefined)
  }
  assert.equal(preview('作图', undefined, '', one).target, alex)
  assert.equal(preview('作图', undefined, 'b', one).target, undefined)
  assert.deepEqual(preview('作图', undefined, '', { ...one, kind: 'dm', members: [me, alex] }).addressed, [alex])
})
