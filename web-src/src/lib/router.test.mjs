import { test } from 'node:test'
import assert from 'node:assert/strict'
import { parseRoute } from './router.ts'

test('system check has a shareable agent tab without changing agent deep links', () => {
  assert.deepEqual(parseRoute('#/agents/system'), { name: 'agents', system: true })
  assert.deepEqual(parseRoute('#/agents/a_one'), { name: 'agents', focus: 'a_one' })
  assert.deepEqual(parseRoute('#/agents'), { name: 'agents' })
})
