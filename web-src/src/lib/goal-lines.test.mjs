import test from 'node:test'
import assert from 'node:assert/strict'
import { detailVersion, goalBoard, markRead, readKey, restoreRead, trimRead } from './goal-lines.ts'

const primary = {id:'t1', title:'same', groupId:'g0', progress:'main report', progressAt:10, status:'doing', checkpointAt:9, checkpoint:'after proof', who:'owner'}
const issue = {kind:'blocked', at:12, text:'private risk', taskId:'private-task'}
const pending = [{id:'d1', goalId:'t1', groupId:'g0', question:'choose'}]
const data = { goals:[primary, { ...primary, id:'t2', status:'done' }], pending }

test('active and archived goals are keyed by ID, reading never answers a question', () => {
  const first = goalBoard(data, {}, true)
  assert.deepEqual(first.visible, [primary])
  assert.deepEqual(first.archived.map(g => g.id), ['t2'])
  const seen = markRead({}, primary)
  const next = goalBoard(data, seen, true)
  assert.equal(next.visible.length, 0)
  assert.deepEqual(next.pending, pending)
  assert.equal(goalBoard(data, seen, false).visible.length, 1)
  assert.deepEqual(goalBoard({goals:[], pending}, seen, false).pending, [])
})

test('fresh reports, checks and risks count, unrelated edits and hidden risks do not', () => {
  const risk = {...primary, notice:issue}
  const seen = markRead({}, primary)
  const unread = (goal, record=seen) => goalBoard({goals:[goal]}, record, true).visible.length
  assert.equal(unread({...primary, updatedAt:20, sourceCount:3}),0)
  assert.equal(unread({...primary, progressAt:20}),1)
  assert.equal(unread({...primary, checkpointAt:20}),1)
  assert.equal(unread(risk),1)
  const readRisk = markRead(seen, risk)
  assert.equal(unread(risk, readRisk),0)
  assert.equal(unread(primary, readRisk),0)
  assert.equal(unread({...primary, notice:{...issue, at:21}}, readRisk),1)
  assert.equal(unread({...primary, statusAt:22}, readRisk),1)
  assert.equal(readRisk.t1.notice,12)
  assert.equal(trimRead(readRisk,[primary]).t1.notice,0)
})

test('read markers contain no text or child ID, are scoped by account and pruned on revocation', () => {
  const saved = markRead({}, {...primary, notice:issue})
  const raw = JSON.stringify(saved)
  for (const text of ['main report','private','after proof','owner','g0']) assert.ok(!raw.includes(text))
  assert.notEqual(readKey('me'),readKey('other'))
  assert.deepEqual(restoreRead(raw),saved)
  assert.deepEqual(restoreRead('{'),{})
  assert.deepEqual(restoreRead('null'),{})
  assert.deepEqual(trimRead(saved,[]),{})
})

test('only activity on the selected visible path should refresh its open drawer', () => {
  const row = {...primary, activityAt:20, sourceCount:3}
  assert.equal(detailVersion(row),detailVersion({...row, anotherLineUpdated:true}))
  assert.notEqual(detailVersion(row),detailVersion({...row, activityAt:21}))
  assert.notEqual(detailVersion(row),detailVersion({...row, sourceCount:2}))
  assert.notEqual(detailVersion(row),detailVersion({...row, checkAt:555}))
})

test('a linked update is news once, and paused or taken over work has its own section', () => {
  const execution = { taskId:'private-task', at:24, kind:'progress', text:'secret', who:'worker' }
  const latest = {...primary, execution}
  const paused = {...primary, id:'t3', tracking:'paused', trackingAt:31}
  const held = {...primary, id:'t4', tracking:'taken_over', trackingAt:32}
  const other = {...primary, id:'t2', progressAt:14}
  const page = {goals:[other,paused,held,latest], pending:[...pending,{id:'d2',goalId:'t4'}]}
  const b = goalBoard(page,markRead({},primary),false)
  assert.deepEqual(b.active,[latest,other])
  assert.deepEqual(b.held,[paused,held])
  assert.equal(b.archived.length,0)
  assert.equal(b.fresh.size,2)
  assert.deepEqual(b.pending,pending)
  const read = markRead({},latest)
  assert.doesNotMatch(JSON.stringify(read), /secret|private|worker/)
  assert.deepEqual(restoreRead(JSON.stringify(read)),read)
  assert.deepEqual(trimRead(read,[primary]),markRead({},primary))
  assert.equal(goalBoard(data,read,true).fresh.size,0)
  assert.deepEqual(goalBoard(page,read,true).visible,[other])
  assert.ok(goalBoard({goals:[{...latest,execution:{...execution,at:25}}]},read,true).fresh.has('t1'))
  assert.notEqual(detailVersion(primary),detailVersion(latest))
  assert.notEqual(detailVersion(paused),detailVersion({...paused,tracking:'taken_over'}))
})
