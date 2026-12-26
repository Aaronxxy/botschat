import { afterEach, beforeEach, test } from 'node:test'
import assert from 'node:assert/strict'
import { setImmediate } from 'node:timers/promises'
import { api, getAndKeep, lastGet, setUnauthorizedHandler } from './api.ts'
import {
  applyDecisionEvent, applyTaskEvent, catchUp, chatOf, getState, loadAgents, loadGroups, loadInfo, loadOlder, loadQuote, loadTasks, markRead, patchChat, prefetchChat,
  receiveMessage, receiveRecall, resetState, setState,
} from './store.ts'

const gid = 'g_one'
const message = seq => ({ groupId: gid, seq, text: 'original', files: [{ id: 'f' }], recalled: false })
const page = (first, count) => Array.from({ length: count }, (_, i) => message(first + i))

beforeEach(() => {
  globalThis.__PICHAT_DEMO__ = false
  globalThis.document = { visibilityState: 'visible' }
  setState({ me: { id: 'alice' } })
})

afterEach(() => {
  resetState()
  setUnauthorizedHandler(() => {})
  delete globalThis.__PICHAT_DEMO__
  delete globalThis.document
})

test('an old response cannot refill caches, replace account data or log out the next user', async t => {
  const gate = Promise.withResolvers()
  let unauthorized = 0
  setUnauthorizedHandler(() => unauthorized++)
  t.mock.method(globalThis, 'fetch', async url => {
    await gate.promise
    return url.endsWith('/me') ? Response.json({}, { status: 401 }) : Response.json({ agents: ['alice'] })
  })
  const pending = [getAndKeep('/orgs'), loadAgents(), api('GET', '/me')]
  resetState()
  setState({ me: { id: 'bob' } })
  gate.resolve()
  await Promise.allSettled(pending)
  assert.equal(lastGet('/orgs'), undefined)
  assert.equal(getState().agents, null)
  assert.equal(unauthorized, 0)
})

test('malformed successful responses cannot masquerade as saved changes', async t => {
  t.mock.method(globalThis, 'fetch', async () => new Response('<html>offline</html>'))
  await assert.rejects(api('PATCH', '/me', {}), { code: 'invalid_response' })
})

test('a recall wins over a late quote, a stale history page and a duplicate live message', async t => {
  patchChat(gid, () => ({ loaded: true, msgs: [message(51)] }))
  const gate = Promise.withResolvers()
  t.mock.method(globalThis, 'fetch', async () => {
    await gate.promise
    return Response.json({ messages: [message(50)] })
  })
  loadQuote(gid, 50)
  const older = loadOlder(gid)
  receiveRecall(gid, 50)
  gate.resolve()
  await older
  await setImmediate()
  receiveMessage(message(50))
  for (const m of [chatOf(gid).msgs[0], chatOf(gid).quotes[50]]) {
    assert.equal(m.recalled, true)
    assert.equal(m.text, '')
    assert.deepEqual(m.files, [])
  }
})

test('a recall during initial load removes forwarded content as well as text', async t => {
  const m = { ...message(8), meta: { type: 'forward', items: [{ text: 'forwarded' }] } }
  t.mock.method(globalThis, 'fetch', async url => Response.json(
    url.includes('/messages') ? { messages: [m] } : { group: { members: [] } },
  ))
  const opening = prefetchChat(gid)
  receiveRecall(gid, 8)
  await opening
  assert.equal(chatOf(gid).msgs[0].recalled, true)
  assert.ok(!chatOf(gid).msgs[0].meta)
})

test('a live message ahead of a catch-up page cannot skip the next page', async t => {
  patchChat(gid, () => ({ loaded: true, msgs: [message(1)] }))
  const after = []
  t.mock.method(globalThis, 'fetch', async url => {
    const seq = Number(new URL(url, 'https://example.org').searchParams.get('after'))
    after.push(seq)
    return Response.json({ messages: page(seq + 1, Math.min(50, 54 - seq)), lastSeq: 54 })
  })
  const syncing = catchUp(gid)
  receiveMessage(message(54))
  await syncing
  assert.deepEqual(after, [1, 51])
  assert.deepEqual(chatOf(gid).msgs.map(m => m.seq), page(1, 54).map(m => m.seq))
})

test('an empty chat that sees #2 first still fetches #1', async t => {
  patchChat(gid, () => ({ loaded: true, hasMore: false }))
  receiveMessage(message(2))
  t.mock.method(globalThis, 'fetch', async url => {
    assert.match(url, /after=0&/)
    return Response.json({ messages: page(1, 2) })
  })
  await catchUp(gid)
  assert.deepEqual(chatOf(gid).msgs.map(m => m.seq), [1, 2])
})

test('read receipts stop at a gap and a logout cancels pending receipts', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const reads = []
  t.mock.method(globalThis, 'fetch', async (_url, init) => {
    reads.push(JSON.parse(init.body).seq)
    return Response.json({})
  })
  setState({ route: { name: 'chat', gid } })
  patchChat(gid, () => ({ loaded: true, msgs: [message(20), message(22)] }))
  markRead(gid)
  t.mock.timers.tick(450)
  await setImmediate()
  assert.deepEqual(reads, [20])
  receiveMessage(message(21))
  markRead(gid)
  resetState()
  t.mock.timers.tick(450)
  assert.deepEqual(reads, [20])
})

test('removing a group discards cached data and late group responses', async t => {
  const other = 'g_other'
  setState({
    groupsLoaded: true, groups: [{ id: gid }, { id: other }],
    info: { [gid]: {}, [other]: {} }, tasks: { [gid]: [{}], [other]: [] },
    decisions: [{ groupId: gid }, { groupId: other }],
    focus: { gid, seq: 10 }, taskPanel: gid,
  })
  patchChat(gid, () => ({ loaded: true, msgs: [message(1)] }))
  const gate = Promise.withResolvers()
  t.mock.method(globalThis, 'fetch', async url => {
    if (url.endsWith('/groups')) return Response.json({ groups: [{ id: other }] })
    await gate.promise
    return Response.json({ group: { id: gid }, tasks: [] })
  })
  const pending = [loadInfo(gid), loadTasks(gid), getAndKeep('/tasks')]
  await loadGroups()
  gate.resolve()
  await Promise.allSettled(pending)
  applyDecisionEvent({ groupId: gid, decision: { id: 'd1', groupId: gid, status: 'open', askTo: { id: 'alice' } } })
  applyTaskEvent({ groupId: gid, taskId: 't1', deleted: true })
  const s = getState()
  assert.equal(s.lastTaskEvent, null)
  for (const map of [s.info, s.tasks, s.chats, s.working, s.workingInfo]) assert.ok(!(gid in map))
  assert.ok(s.info[other])
  assert.deepEqual(s.decisions, [{ groupId: other }])
  assert.equal(s.focus, null)
  assert.equal(s.taskPanel, null)
  assert.equal(lastGet('/tasks'), undefined)
})

test('one shared catch-up reaches the snapshot after more than 1,000 missed messages', async t => {
  patchChat(gid, () => ({ loaded: true, msgs: [message(1)] }))
  let calls = 0
  t.mock.method(globalThis, 'fetch', async url => {
    const after = Number(new URL(url, 'https://example.org').searchParams.get('after'))
    calls++
    return Response.json({ messages: page(after + 1, Math.min(50, 1052 - after)), lastSeq: 1052 })
  })
  await Promise.all([catchUp(gid), catchUp(gid)])
  assert.equal(calls, 22)
  assert.equal(chatOf(gid).msgs.length, 1052)
  assert.equal(chatOf(gid).msgs.at(-1).seq, 1052)
})

test('a stale page cannot leave a catch-up spinning', async t => {
  patchChat(gid, () => ({ loaded: true, msgs: page(1, 50) }))
  let calls = 0
  t.mock.method(globalThis, 'fetch', async () => {
    assert.equal(++calls, 1)
    return Response.json({ messages: page(1, 50), lastSeq: 550 })
  })
  await catchUp(gid)
  assert.equal(calls, 1)
})

test('workstream membership stays stable through initial loading and changes on actual joins and removals', async t => {
  let ids = ['g_a', 'g_b']
  t.mock.method(globalThis, 'fetch', async () => Response.json({ groups: ids.map(id => ({ id })) }))
  const revision = () => getState().membershipRevision
  const initial = revision()
  await loadGroups()
  assert.equal(revision(), initial)
  ids.reverse()
  await loadGroups()
  assert.equal(revision(), initial)
  ids = ['g_a', 'g_c']
  await loadGroups()
  const changed = revision()
  assert.notEqual(changed, initial)
  ids = ['g_a']
  await loadGroups()
  const removed = revision()
  assert.notEqual(removed, changed)
  ids = ['g_a', 'g_d']
  await loadGroups()
  assert.notEqual(revision(), removed)
  resetState()
  assert.equal(revision(), initial)
})
