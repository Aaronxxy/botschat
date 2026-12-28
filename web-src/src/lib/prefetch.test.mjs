import { afterEach, beforeEach, test } from 'node:test'
import assert from 'node:assert/strict'
import { getAndKeep, lastGet } from './api.ts'
import { prefetchAfterLogin, prefetchTaskPage, resetPrefetch, TASK_VIEW_KEY } from './prefetch.ts'
import { resetState, setState } from './store.ts'

const goals = '/api/v1/workstream/goals'
beforeEach(() => {
  globalThis.__PICHAT_DEMO__ = false
  globalThis.location = { hash: '#/tasks' }
  setState({ me: { id: 'user' }, taskTick: 3 })
})
afterEach(() => {
  resetPrefetch()
  resetState()
  for (const key of ['location', 'localStorage', 'window', 'requestIdleCallback', '__PICHAT_DEMO__']) delete globalThis[key]
})

test('entering Tasks starts the overview without queuing it behind the board or timeline', async t => {
  const slow = Promise.withResolvers()
  const calls = []
  t.mock.method(globalThis, 'fetch', async url => {
    calls.push(url)
    if (url !== goals) await slow.promise
    return Response.json({})
  })
  const started = prefetchTaskPage()
  try {
    assert.ok(calls.some(url => url.includes('/tasks?')))
    assert.ok(calls.includes(goals))
    await getAndKeep('/workstream/goals', { share: 3 })
    assert.equal(calls.filter(url => url === goals).length, 1)
  } finally {
    slow.resolve()
    await started
  }
  assert.ok(!calls.some(url => url.includes('/timeline')))
})

test('opening workstreams does not download other boards, time ranges or details', async t => {
  const calls = []
  globalThis.localStorage = { getItem: key => key === TASK_VIEW_KEY ? 'lines' : null }
  t.mock.method(globalThis, 'fetch', async url => {
    calls.push(url)
    return Response.json({})
  })
  await prefetchTaskPage()
  assert.deepEqual(calls, [goals])
  assert.deepEqual(lastGet('/workstream/goals'), {})
})

test('login only warms the remembered task tab and the overview', async t => {
  const calls = []
  globalThis.location.hash = '#/'
  globalThis.localStorage = { getItem: key => key === TASK_VIEW_KEY ? 'lines' : null }
  globalThis.window = globalThis
  globalThis.requestIdleCallback = cb => cb()
  t.mock.method(globalThis, 'fetch', async url => {
    calls.push(url)
    return Response.json({})
  })
  prefetchAfterLogin()
  await new Promise(resolve => setImmediate(resolve))
  assert.deepEqual(calls.filter(url => /\/(workstream|tasks|timeline|orgs\/chart)/.test(url)), [goals])
})
