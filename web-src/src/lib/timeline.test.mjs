// Run: node --test src/lib/timeline.test.mjs
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { cells, laneBlocks, orgSections, segments } from './timeline.ts'

const cell = (n) => ({ events: Array(n).fill({}), created: 0, done: 0, rejected: 0, other: 0, runs: 0, fail: 0 })

test('two empty days break the line', () => {
  // days 0,1 active; 2 empty; 3 active (joined); 4,5 empty; 6 active (new segment)
  const row = [1, 1, 0, 1, 0, 0, 1].map(cell)
  assert.deepEqual(segments(row), [
    [0, 3],
    [6, 6],
  ])
  assert.deepEqual(segments([0, 0, 0].map(cell)), [])
})

test('cells count by kind and runs', () => {
  const d = {
    days: 3,
    events: [
      { day: 0, laneId: 'a', kind: 'created' },
      { day: 0, laneId: 'a', kind: 'passed' },
      { day: 2, laneId: 'a', kind: 'status', status: 'done' },
      { day: 2, laneId: 'b', kind: 'rejected' },
      { day: 9, laneId: 'b', kind: 'created' },
    ],
    runs: [{ laneId: 'c', day: 1, n: 4, fail: 1 }],
  }
  const g = cells(d)
  assert.equal(g.get('a')[0].created, 1)
  assert.equal(g.get('a')[0].done, 1)
  assert.equal(g.get('a')[2].done, 1)
  assert.equal(g.get('b')[2].rejected, 1)
  assert.equal(g.get('c')[1].runs, 4)
  assert.equal(g.get('c')[1].fail, 1)
})

test('lanes by organisation, boss first', () => {
  const d = {
    days: 1,
    events: [
      { day: 0, laneId: 'w', kind: 'created' },
      { day: 0, laneId: 'u', kind: 'created' },
    ],
    runs: [],
    people: { u: { name: '我' } },
    orgs: [{ id: 'o', name: '研发' }],
    chart: [
      { id: 'b', name: 'Boss', orgId: 'o', depth: 0, title: '' },
      { id: 'w', name: 'Worker', orgId: 'o', depth: 1, title: '' },
    ],
  }
  const blocks = laneBlocks(d, cells(d))
  assert.deepEqual(
    blocks.map((b) => [b.name, b.lanes.map((l) => l.id)]),
    [
      ['研发', ['b', 'w']],
      ['其他', ['u']],
    ],
  )
})

test('task sections by organisation', () => {
  const t = (id, who) => ({ id, assignee: who ? { id: who, name: who } : null })
  const s = orgSections([t(1, 'w'), t(2, 'w'), t(3, 'me'), t(4)], [{ id: 'o', name: '研发' }], [
    { id: 'b', name: 'Boss', orgId: 'o', depth: 0 },
    { id: 'w', name: 'Worker', orgId: 'o', depth: 1 },
  ], 'me')
  assert.deepEqual(s.map((x) => [x.name, x.count, x.people.map((p) => p.key)]), [
    ['研发', 2, ['w']],
    ['组织之外', 2, ['me', '-']],
  ])
})
