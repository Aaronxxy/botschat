import { test } from 'node:test'
import assert from 'node:assert/strict'
import * as groups from './agent-groups.ts'

test('management instructions use the local name and shell, never arbitrary shell input', () => {
  assert.equal(groups.listenerCommand?.('Windows', 'stop', 'a.b-1'), 'node "$HOME\\.pichat\\pichat-listen.mjs" stop --name a.b-1')
  assert.equal(groups.listenerCommand('macOS', 'autostart off', 'cc'), 'node ~/.pichat/pichat-listen.mjs autostart off --name cc')
  for (const name of ['..', '.', '--help', 'x;id', 'a\n', 'a b', '$(id)', '']) assert.equal(groups.listenerCommand('Linux', 'start', name), '')
})

test('activity labels never claim push delivery or override a live listener', () => {
  const hint = groups.accessHint
  assert.equal(hint('offline', 'polling'), '轮询中')
  assert.equal(hint('offline', 'recent'), '最近活跃')
  assert.equal(hint('offline', 'live'), '')
  assert.equal(hint('running', 'polling'), '')
  assert.equal(hint('offline', undefined), '')
})

test('detects the lossy notice shape without warning on normal punctuation', () => {
  const damaged = groups.noticeEncodingHint
  assert.equal(damaged('DSH agent:? listener ??,??????? + 30 ????;@dsh ??'), true)
  assert.equal(damaged('监听正常 👋，30 秒轮询，是否继续？'), false)
  assert.equal(damaged('What??? Really?'), false)
  assert.equal(damaged('???'), false)
  assert.equal(damaged('notice: �� @agent'), true)
})
