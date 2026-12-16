// Run: node --test src/lib/graph-route.test.mjs (Node 22.18+ strips the TypeScript types).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { routeGraphEdges, roundedPath } from './graph-route.ts'

const rect = (left, top, right, bottom) => ({ left, top, right, bottom })

// True when an axis-aligned segment crosses a rectangle's interior.
function crosses(ax, ay, bx, by, r) {
  if (ax === bx) {
    const lo = Math.min(ay, by), hi = Math.max(ay, by)
    return ax > r.left && ax < r.right && hi > r.top && lo < r.bottom
  }
  const lo = Math.min(ax, bx), hi = Math.max(ax, bx)
  return ay > r.top && ay < r.bottom && hi > r.left && lo < r.right
}

test('a cross-column route goes around intermediate columns, not behind their cards', () => {
  const a = rect(0, 16, 100, 66)
  const b = rect(140, 16, 240, 104)
  const c = rect(280, 16, 380, 66)
  const boxes = [rect(0, 0, 100, 80), rect(140, 0, 240, 120), rect(280, 0, 380, 80)]
  const rects = new Map([['a', a], ['b', b], ['c', c]])
  const colOf = new Map([['a', 0], ['b', 1], ['c', 2]])
  const [r] = routeGraphEdges([{ key: 'a>c', from: 'a', to: 'c', declared: true }], rects, colOf, boxes)
  assert.equal(r.cross, true)
  assert.equal(r.points[0].x, a.right)
  assert.equal(r.entry.x, c.left)
  assert.ok(r.entry.y > c.top && r.entry.y < c.bottom)
  for (let i = 1; i < r.points.length; i++) {
    const p = r.points[i - 1], q = r.points[i]
    assert.equal(crosses(p.x, p.y, q.x, q.y, b), false, `segment ${i} crosses the middle card`)
    assert.equal(crosses(p.x, p.y, q.x, q.y, boxes[1]), false, `segment ${i} crosses the middle column`)
  }
  assert.ok(r.maxY >= 132, 'bottom route extends below the middle column')
})

test('a cross-column route can pass above intermediate columns too', () => {
  const a = rect(0, 28, 100, 76)
  const b = rect(140, 28, 240, 116)
  const c = rect(280, 28, 380, 76)
  const boxes = [rect(0, 16, 100, 92), rect(140, 16, 240, 132), rect(280, 16, 380, 92)]
  const rects = new Map([['a', a], ['b', b], ['c', c]])
  const colOf = new Map([['a', 0], ['b', 1], ['c', 2]])
  const [r] = routeGraphEdges([{ key: 'a>c', from: 'a', to: 'c', declared: true }], rects, colOf, boxes)
  assert.equal(r.cross, true)
  assert.ok(r.points.some((p) => p.y < boxes[1].top), 'route goes above the middle column')
  for (let i = 1; i < r.points.length; i++) {
    const p = r.points[i - 1], q = r.points[i]
    assert.equal(crosses(p.x, p.y, q.x, q.y, boxes[1]), false, `segment ${i} crosses the middle column`)
  }
})

test('several incoming edges enter a card at separate points', () => {
  const top = rect(0, 16, 100, 56)
  const bottom = rect(0, 84, 100, 124)
  const target = rect(140, 16, 240, 84)
  const boxes = [rect(0, 0, 100, 136), rect(140, 0, 240, 96)]
  const rects = new Map([['top', top], ['bottom', bottom], ['target', target]])
  const colOf = new Map([['top', 0], ['bottom', 0], ['target', 1]])
  const routes = routeGraphEdges([
    { key: 'top>target', from: 'top', to: 'target', declared: true },
    { key: 'bottom>target', from: 'bottom', to: 'target', declared: true },
  ], rects, colOf, boxes)
  const r1 = routes.find((r) => r.key === 'top>target')
  const r2 = routes.find((r) => r.key === 'bottom>target')
  for (const r of [r1, r2]) {
    assert.equal(r.entry.x, target.left)
    assert.ok(r.entry.y >= target.top && r.entry.y <= target.bottom)
  }
  assert.notEqual(r1.entry.y, r2.entry.y)
})

test('same-column and rework links arc underneath with their arrow at the target bottom', () => {
  const from = rect(0, 16, 100, 66)
  const to = rect(140, 16, 240, 66)
  const boxes = [rect(0, 0, 100, 80), rect(140, 0, 240, 80)]
  const rects = new Map([['from', from], ['to', to]])
  const colOf = new Map([['from', 0], ['to', 0]])
  const [r] = routeGraphEdges([{ key: 'from>to', from: 'from', to: 'to', declared: true, back: true }], rects, colOf, boxes)
  assert.equal(r.back, true)
  assert.equal(r.cross, false)
  assert.ok(r.label)
  assert.ok(r.maxY > 66)
  assert.ok(r.head.includes('L'))
})

test('rounded path keeps corners and drops duplicate points', () => {
  const d = roundedPath([[0, 0], [10, 0], [10, 0], [10, 10]], 3)
  assert.ok(d.startsWith('M0,0'))
  assert.ok(d.includes('Q10,0'))
  assert.ok(d.endsWith('L10,10'))
  assert.equal(d.includes('NaN'), false)
})
