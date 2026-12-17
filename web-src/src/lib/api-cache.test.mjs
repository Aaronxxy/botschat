import assert from 'node:assert/strict'
import { test } from 'node:test'
import { forgetGets, getAndKeep, lastGet, resetApiSession } from './api.ts'

test('task prefetch and the mounted tab share a request without sharing cancellation', async (t) => {
  globalThis.__PICHAT_DEMO__ = false
  const responses = []
  t.mock.method(globalThis, 'fetch', () => new Promise((resolve) => responses.push(resolve)))
  t.after(forgetGets)
  const path = '/tasks?status=open'
  const warm = getAndKeep(path, { share: 0 })
  const ac = new AbortController()
  const tab = getAndKeep(path, { share: 0, signal: ac.signal })
  ac.abort()
  assert.equal(responses.length, 1)
  responses[0](Response.json({ tasks: [] }))
  await assert.rejects(tab, { name: 'AbortError' })
  assert.deepEqual(await warm, { tasks: [] })
  assert.deepEqual(lastGet(path), { tasks: [] })
})

test('a task event or logout invalidates an older in-flight cache write', async (t) => {
  globalThis.__PICHAT_DEMO__ = false
  const responses = []
  t.mock.method(globalThis, 'fetch', () => new Promise((resolve) => responses.push(resolve)))
  t.after(forgetGets)
  const path = '/workstream'
  const older = getAndKeep(path, { share: 0 })
  const newer = getAndKeep(path, { share: 1 })
  assert.equal(responses.length, 2)
  responses[1](Response.json({ revision: 1 }))
  await newer
  responses[0](Response.json({ revision: 0 }))
  await older
  assert.deepEqual(lastGet(path), { revision: 1 })
  // A membership change drops the kept answer; a pending request still answers its caller but
  // cannot put its (possibly older-membership) answer back.
  const pending = getAndKeep(path, { share: 2 })
  forgetGets()
  assert.equal(lastGet(path), undefined)
  responses[2](Response.json({ revision: 2 }))
  assert.deepEqual(await pending, { revision: 2 })
  assert.equal(lastGet(path), undefined)
  // Logout aborts what is still pending.
  const loggedOut = getAndKeep(path, { share: 3 })
  resetApiSession()
  responses[3](Response.json({ revision: 3 }))
  await assert.rejects(loggedOut, { name: 'AbortError' })
  assert.equal(lastGet(path), undefined)
})
