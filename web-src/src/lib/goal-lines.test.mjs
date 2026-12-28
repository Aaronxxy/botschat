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

test('the overview counts a request once and keeps every report and decision reachable', () => {
  const part = {...primary, id:'t3', displayWith:'t1', status:'blocked', progressAt:30}
  const next = {...primary, id:'t4', progressAt:20}
  const questions = [...pending, {id:'d2', goalId:part.id}]
  const page = {goals:[next, part, primary, part], pending:questions}
  const b = goalBoard(page,{},false)
  assert.deepEqual(b.active,[primary,next])
  assert.deepEqual(b.related.get(primary.id),[part])
  assert.equal(b.fresh.size,2)
  assert.deepEqual(b.pending,questions)
  const seen = markRead(markRead({},primary),next)
  const fresh = goalBoard(page,seen,true)
  assert.deepEqual(fresh.visible,[primary])
  assert.deepEqual([...fresh.unread],[part.id])
  assert.equal(goalBoard(page,markRead(seen,part),true).visible.length,0)
  assert.deepEqual(goalBoard({goals:[part]},seen,false).visible,[part])
  for(const change of [{tracking:'paused'}, {status:'done'}, {groupId:'g1'}, {displayWith:part.id}]) {
    const shown = goalBoard({goals:[part,{...primary,...change}]},{},false)
    assert.ok(shown.visible.includes(part))
  }
})

test('a shared brief counts once across chats with its own follow-ups in each chat', () => {
  const left = {...primary,displayTitle:'Atlas'}
  const extra = {...primary,id:'appendix',displayWith:left.id}
  const right = {...primary,id:'t3',groupId:'east',sharedWith:left.id}
  const last = {...right,id:'correction',sharedWith:undefined,displayWith:right.id,progressAt:40}
  const other = {...primary,id:'t4',progressAt:25,displayTitle:'Atlas'}
  const page = {goals:[last,right,extra,other,left],pending:[{id:'q',goalId:last.id}]}
  const seen = [left,extra,right,other].reduce(markRead,{})
  const b = goalBoard(page,seen,true)
  assert.deepEqual(b.active,[left,other])
  assert.deepEqual(b.visible,[left])
  assert.deepEqual(b.branches.get(left.id),[left,right])
  assert.deepEqual(b.related.get(right.id),[last])
  assert.deepEqual(b.related.get(left.id),[extra])
  assert.deepEqual(b.rowFor.get(last.id),left)
  assert.deepEqual([...b.unread],[last.id])
  assert.equal(b.fresh.size,1)
  assert.deepEqual(b.pending,page.pending)
  assert.equal(goalBoard(page,markRead(seen,last),true).visible.length,0)
  const lost = goalBoard({goals:[right,last]},seen,false)
  assert.deepEqual(lost.active,[right])
  assert.deepEqual(lost.related.get(right.id),[last])
  assert.deepEqual(lost.rowFor.get(last.id),right)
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
