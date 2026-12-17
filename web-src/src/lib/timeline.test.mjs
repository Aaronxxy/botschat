// Run: node --test src/lib/timeline.test.mjs
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { KIND_LABEL, isDone, colorMap, dayBlocks, hourRange, layoutBars, MIN_BLOCK_MIN, orgSections } from './timeline.ts'

test('editing dependencies on a completed card is not another completion', () => {
  assert.equal(KIND_LABEL.dependencies, '更新前置依赖')
  assert.equal(isDone({ kind: 'dependencies', status: 'done' }), false)
})

const H = 3_600_000
const D = 24 * H
const day0 = Date.UTC(2026, 11, 4)
const starts = [day0, day0 + D, day0 + 2 * D]
const now = day0 + 2 * D + 15 * H
const task = (id, start, end, who = 'a') => ({ id, start, ...(end ? { end } : {}), assigneeId: who, status: end ? 'done' : 'doing', rejects: 0 })

test('day view: every task is one bar from its first to its last day', () => {
  const { bars, rows } = layoutBars(
    [
      task('morning', day0 + 9 * H, day0 + 11 * H),
      task('long', day0 + 10 * H, day0 + D + 12 * H),
      task('open', day0 + 2 * D + 13 * H),
      task('before', day0 - 3 * D, day0 + 2 * H),
      task('gone', day0 - 5 * D, day0 - 4 * D),
      task('late', day0 + D + 9 * H, day0 + D + 10 * H),
    ],
    starts,
    now,
  )
  const by = Object.fromEntries(bars.map((b) => [b.task.id, [b.from, b.to, b.row]]))
  assert.equal(by.gone, undefined)
  assert.deepEqual(by.long, [0, 1, 0]) // longest of day 0 goes first
  assert.deepEqual(by.before.slice(0, 2), [0, 0])
  assert.deepEqual(by.morning.slice(0, 2), [0, 0])
  assert.deepEqual(by.open.slice(0, 2), [2, 2]) // open: to today
  assert.deepEqual(by.late.slice(0, 2), [1, 1])
  assert.notEqual(by.late[2], by.long[2]) // day 1 is taken by "long" in its row
  assert.equal(rows, 3)
})

test('a day opened by the hour: tasks alive that day, clipped to the day', () => {
  const day1 = day0 + D
  const { allDay, blocks } = dayBlocks(
    [
      task('x', day1 + 9 * H, day1 + 12 * H),
      task('y', day1 + 10 * H, day1 + 11 * H, 'b'),
      task('z', day1 + 13 * H, day1 + 13 * H + 60_000),
      task('span', day0 + 20 * H, day1 + 2 * H),
      task('other', day0 + 9 * H, day0 + 10 * H),
      task('whole', day0 + 9 * H, day0 + 2 * D + 9 * H),
      task('stillOpen', day0 + 9 * H),
    ],
    day1,
    now,
  )
  // Covering the whole day: the all-day strip, not a column.
  assert.deepEqual(allDay.map((t) => t.id).sort(), ['stillOpen', 'whole'])
  const by = Object.fromEntries(blocks.map((b) => [b.task.id, b]))
  assert.equal(by.other, undefined)
  assert.equal(by.span.startMin, 0) // started the day before: from midnight
  assert.equal(by.span.endMin, 120)
  assert.equal(by.z.endMin - by.z.startMin, MIN_BLOCK_MIN)
  assert.deepEqual([by.x.col, by.x.cols, by.y.col, by.y.cols], [0, 2, 1, 2])
  // An open task on today runs to now.
  const today = dayBlocks([task('o', day0 + 2 * D + 13 * H), task('old', day0 + 9 * H)], day0 + 2 * D, now)
  assert.equal(today.blocks[0].endMin, 15 * 60)
  assert.deepEqual(today.allDay.map((t) => t.id), ['old'])
})

test('hours shown cover the blocks, at least 4 hours', () => {
  const day1 = day0 + D
  assert.deepEqual(hourRange(dayBlocks([task('x', day1 + 9 * H + 20 * 60_000, day1 + 10 * H), task('y', day1 + 21 * H, day1 + 22 * H + 30 * 60_000)], day1, now).blocks), [9, 23])
  assert.deepEqual(hourRange(dayBlocks([task('x', day1 + 22 * H, day1 + 23 * H)], day1, now).blocks), [20, 24])
  assert.deepEqual(hourRange([]), [9, 18])
})

test('each assignee keeps one colour', () => {
  const m = colorMap(['b', 'a', 'b', 'c'])
  assert.equal(m.size, 3)
  assert.notEqual(m.get('a'), m.get('b'))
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

test('30 days as a month: Sunday-first weeks, a bar split where it crosses a week', async () => {
  const { layoutMonth } = await import('./timeline.ts')
  // 2026-11-07 is a Saturday; 30 days run to Sunday 12-06.
  const s0 = new Date(2026, 10, 7).getTime()
  const ds = Array.from({ length: 30 }, (_, i) => new Date(2026, 10, 7 + i).getTime())
  const n = ds[29] + 15 * H
  const weeks = layoutMonth([task('cross', s0 + 10 * H, ds[2] + 10 * H), task('today', ds[29] + 9 * H)], ds, n)
  assert.equal(weeks.length, 6)
  assert.deepEqual(weeks[0].days, [-1, -1, -1, -1, -1, -1, 0])
  assert.deepEqual(weeks[0].bars.map((b) => [b.task.id, b.from, b.to]), [['cross', 6, 6]])
  assert.deepEqual(weeks[1].bars.map((b) => [b.task.id, b.from, b.to]), [['cross', 0, 1]])
  assert.deepEqual(weeks[5].days.slice(0, 1), [29])
  assert.deepEqual(weeks[5].bars.map((b) => [b.task.id, b.from]), [['today', 0]])
})
