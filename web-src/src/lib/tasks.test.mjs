// Run: node --test src/lib/tasks.test.mjs (Node 22.18+ strips the TypeScript types).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { boardQuery, dependencyOptions, MAX_TASK_DEPENDENCIES, matchesBoard, normalizeTask, normalizeTasks, openCount, removeTask, sectionTasks, sortTasks, taskDependsOnValue, taskTitleFrom, upsertTask } from './tasks.ts'

const t = (id, status, assignee, updatedAt = 1, extra = {}) =>
  normalizeTask({ id, groupId: 'g1', title: id, status, assignee: assignee ? { id: assignee, name: assignee.toUpperCase(), kind: 'human' } : null, updatedAt, ...extra })

test('normalizes the API shape and tolerates missing fields', () => {
  const x = normalizeTask({
    id: 't_1',
    groupId: 'g',
    groupName: '开发',
    title: '修 bug',
    note: null,
    status: 'doing',
    assignee: { id: 'a1', name: 'CC', kind: 'agent' },
    sourceSeq: 12,
    createdBy: { id: 'u1', name: '朱' },
    updatedBy: null,
    createdAt: 5,
    updatedAt: 7,
    doneAt: null,
  })
  assert.equal(x.note, '')
  assert.deepEqual(x.assignee, { id: 'a1', name: 'CC', kind: 'agent' })
  assert.equal(x.sourceSeq, 12)
  assert.equal(x.updatedBy, null)
  assert.equal(x.doneAt, null)
  assert.equal(normalizeTask({ title: 'no id' }), null)
  assert.equal(normalizeTask({ id: 'x', status: 'weird' }).status, 'todo')
  assert.equal(normalizeTask({ id: 'x', sourceSeq: 0 }).sourceSeq, null)
  assert.equal(normalizeTask({ id: 'x', createdAt: 3 }).updatedAt, 3)
  assert.deepEqual(normalizeTasks(null), [])
  assert.equal(normalizeTasks([{ id: 'a' }, null, {}]).length, 1)
})

test('sorts doing, blocked, todo, done; newest first within a status', () => {
  const list = [t('a', 'done', 'u'), t('b', 'todo', 'u', 1), t('c', 'todo', 'u', 9), t('d', 'blocked', 'u'), t('e', 'doing', 'u')]
  assert.deepEqual(sortTasks(list).map((x) => x.id), ['e', 'd', 'c', 'b', 'a'])
})

test('sections: me first, then by name, unassigned last; done split off', () => {
  const list = [t('1', 'todo', null), t('2', 'doing', 'zed'), t('3', 'done', 'me'), t('4', 'todo', 'amy'), t('5', 'blocked', 'me')]
  const s = sectionTasks(list, 'me', (id) => (id === 'amy' ? '阿美' : undefined))
  assert.deepEqual(s.map((x) => x.key), ['me', 'amy', 'zed', ''])
  assert.deepEqual(s[0].open.map((x) => x.id), ['5'])
  assert.deepEqual(s[0].done.map((x) => x.id), ['3'])
  assert.equal(s[1].assignee.name, '阿美')
  assert.equal(s[3].assignee, null)
})

test('upsert, remove and open count', () => {
  let list = [t('a', 'todo', 'u')]
  list = upsertTask(list, t('b', 'doing', 'u'))
  list = upsertTask(list, t('a', 'done', 'u'))
  assert.deepEqual(list.map((x) => `${x.id}:${x.status}`), ['a:done', 'b:doing'])
  assert.equal(openCount(list), 1)
  assert.equal(openCount(undefined), 0)
  assert.deepEqual(removeTask(list, 'a').map((x) => x.id), ['b'])
})

test('title from a message: whitespace collapsed, 80 characters', () => {
  assert.equal(taskTitleFrom('  部署\n  到  生产 '), '部署 到 生产')
  assert.equal(Array.from(taskTitleFrom('字'.repeat(100))).length, 80)
  assert.equal(taskTitleFrom('😀'.repeat(90)).length, 160)
})

test('board query and live filter', () => {
  assert.equal(boardQuery({ assignee: 'me', status: 'open' }), 'assignee=me&status=open')
  assert.equal(boardQuery({}), 'status=open')
  assert.equal(matchesBoard(t('a', 'done', 'me'), { assignee: 'me', status: 'open' }, 'me'), false)
  assert.equal(matchesBoard(t('a', 'done', 'me'), { assignee: 'me', status: 'all' }, 'me'), true)
  assert.equal(matchesBoard(t('a', 'todo', 'u2'), { assignee: 'me' }, 'me'), false)
  assert.equal(matchesBoard(t('a', 'todo', 'u2'), { assignee: 'u2' }, 'me'), true)
  assert.equal(matchesBoard(t('a', 'todo', null), {}, 'me'), true)
})

test('task dependencies keep legacy missing separate from explicit empty and ids', () => {
  const legacy = normalizeTask({ id: 't_legacy', title: 'legacy' })
  assert.equal(legacy.dependsOn, undefined)
  assert.equal('dependsOn' in legacy, false)
  const none = normalizeTask({ id: 't_none', title: 'none', dependsOn: [] })
  assert.deepEqual(none.dependsOn, [])
  const some = normalizeTask({ id: 't_some', title: 'some', dependsOn: ['t_a', ' t_b ', 't_a', '', 3, 't_c'] })
  assert.deepEqual(some.dependsOn, ['t_a', 't_b', 't_c'])
  assert.equal(normalizeTask({ id: 't_bad', dependsOn: 't_a' }).dependsOn, undefined)
  const linked = normalizeTask({ id: 't_review', reviewOf: 't_a', reworkOf: 't_b' })
  assert.equal(linked.reviewOf, 't_a')
  assert.equal(linked.reworkOf, 't_b')
})

test('new task dependency choice must be explicit and stays in the same group', () => {
  const a = t('t_a', 'todo', 'u1', 1, { groupId: 'g1' })
  const b = t('t_b', 'doing', 'u1', 2, { groupId: 'g1' })
  const other = t('t_other', 'todo', 'u1', 3, { groupId: 'g2' })
  const opts = dependencyOptions([a, b, other], 'g1')
  assert.deepEqual(opts.map((x) => x.id), ['t_a', 't_b'])
  assert.deepEqual(dependencyOptions([a, b, other], 'g1', 't_a').map((x) => x.id), ['t_b'])
  assert.equal(taskDependsOnValue(null, [], opts), null)
  assert.deepEqual(taskDependsOnValue('none', ['t_a'], opts), [])
  assert.equal(taskDependsOnValue('selected', [], opts), null)
  assert.deepEqual(taskDependsOnValue('selected', ['t_b', 't_other', 't_b'], opts), ['t_b'])
  assert.equal(MAX_TASK_DEPENDENCIES, 32)
  const many = Array.from({ length: 33 }, (_, i) => t(`t_${i}`, 'todo', 'u1', i, { groupId: 'g1' }))
  const manyOpts = dependencyOptions(many, 'g1')
  assert.equal(taskDependsOnValue('selected', many.slice(0, 32).map((x) => x.id), manyOpts)?.length, 32)
  assert.equal(taskDependsOnValue('selected', many.map((x) => x.id), manyOpts), null)
})

test('editing prerequisites preserves undeclared, explicit roots and completed inputs', async () => {
  const { dependencyChoice, dependencyEditValue, canEditDependencies } = await import('./tasks.ts')
  const old = t('t_old', 'done', 'u', 1, { scopeVersion: 4 })
  const inputs = [t('t_a', 'done', 'u'), t('t_b', 'doing', 'u')]
  assert.equal(canEditDependencies(old), true)
  for (const lock of [{ freezeReason: 'hold' }, { reviewOf: 't_a' }, { reworkOf: 't_b' }, { scopeVersion: 0 }])
    assert.equal(canEditDependencies({ ...old, ...lock }), false)
  assert.equal(dependencyChoice(old.dependsOn), null)
  assert.equal(dependencyChoice([]), 'none')
  assert.equal(dependencyChoice(['t_a']), 'selected')
  assert.equal(dependencyEditValue(old, null, [], inputs), null)
  assert.deepEqual(dependencyEditValue(old, 'none', [], inputs), [])
  assert.equal(dependencyEditValue({ ...old, dependsOn: [] }, 'none', [], inputs), null)
  const linked = { ...old, dependsOn: ['t_a', 't_b'] }
  assert.equal(dependencyEditValue(linked, 'selected', ['t_a', 't_b'], inputs), null)
  assert.equal(dependencyEditValue(linked, 'selected', ['t_a'], inputs.slice(0, 1)), null)
  assert.equal(dependencyEditValue(linked, 'selected', ['t_b', 't_unknown'], inputs), null)
  assert.deepEqual(dependencyEditValue(linked, 'selected', ['t_a'], inputs), ['t_a'])
  assert.deepEqual(dependencyEditValue(linked, 'none', [], inputs), [])
})

test('task card keeps the next check and repeated blocker, including a cleared alarm', () => {
  const task = t('t_follow', 'blocked', 'worker', 1, { blockedBy: 'disk', blockCount: 2, nextCheckAt: 9000 })
  assert.equal(task.blockedBy, 'disk')
  assert.equal(task.blockCount, 2)
  assert.equal(task.nextCheckAt, 9000)
  assert.equal(normalizeTask({ ...task, nextCheckAt: 0 }).nextCheckAt, 0)
})
test('the board preserves evidence separately from the assignee and the human request', () => {
  const item = t('t_3', 'doing', 'dev', 20, { sourceSeq: 11, goal: 'verify all rows', deliverySeq: 33, deliveredBy: 'lead',
    deliveredName: 'Alice', independentReview: true, reviewerId: 'qa', leadId: 'lead', freezeReason: 'evidence required', scopeVersion: 4 })
  assert.equal(item.assignee.id, 'dev')
  assert.equal(item.deliveredBy, 'lead')
  assert.equal(item.sourceSeq, 11)
  assert.equal(item.deliverySeq, 33)
  assert.equal(item.goal, 'verify all rows')
  assert.equal(item.independentReview, true)
  assert.equal(item.reviewerId, 'qa')
  assert.equal(item.freezeReason, 'evidence required')
  assert.equal(item.scopeVersion, 4)
})

test('the original instruction is distinct from the local assignment, including equal numbers', () => {
  const origin = { groupId: 'g_private', seq: 17 }
  const row = normalizeTask({ id: 'task', groupId: 'g_here', sourceSeq: 17, origin })
  assert.deepEqual(row.origin, origin)
  assert.equal(row.groupId, 'g_here')
  assert.equal(row.sourceSeq, 17)
  for (const bad of [{ seq: 1 }, { groupId: 'g', seq: -10 }, { groupId: '', seq: 3 }, {}])
    assert.equal(normalizeTask({ id: 'task', origin: bad }).origin, undefined)
})
