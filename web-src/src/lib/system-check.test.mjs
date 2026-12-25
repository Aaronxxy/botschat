import { test } from 'node:test'
import assert from 'node:assert/strict'
import * as system from './system-check.ts'
import { appendReading, usedPercent, trendPath, trendPoint } from './system-check.ts'

test('the dashboard batches up to 12 hosts, including only one reference per group', () => {
  const ids = Array.from({ length: 28 }, (_, i) => 'a_' + i)
  const batches = system.hostBatches(ids.join(','))
  assert.deepEqual(batches.map(s => s.split(',').length), [12, 12, 4])
  assert.deepEqual(batches.join(',').split(','), ids)
  assert.deepEqual(system.hostBatches(''), [])
})

test('all charts align to the same window and preserve an offline gap at the end', () => {
  const series = [[{ at: 220000, from: 210000 }, { at: 230000 }], [{ at: 250000 }], []]
  assert.deepEqual(system.chartWindow(series, '1h', 300000), { start: 210000, end: 300000 })
  assert.deepEqual(system.chartWindow(series, '5m', 520000), { start: 220000, end: 520000 })
})

test('a full filesystem and a missing reading are distinct', () => {
  assert.equal(usedPercent(120, 0), 100)
  assert.equal(usedPercent(120, undefined), 100) // old listener omits zero availability
  assert.equal(usedPercent(undefined, 0), undefined)
  assert.equal(usedPercent(0, 0), undefined)
  assert.equal(usedPercent(100, 25), 75)
})

test('work disk connects real readings across missing or resized volumes and marks those spans', () => {
  const rows = [
    trendPoint(0, { diskTotal: 100, diskAvailable: 75 }),
    trendPoint(10, { diskTotal: 100 }),
    trendPoint(20, {}),
    trendPoint(30, { diskTotal: 100, diskAvailable: 100 }),
    trendPoint(40, { diskTotal: 200, diskAvailable: 100 }),
    trendPoint(50, { diskTotal: 200, diskAvailable: 50 }),
  ]
  assert.deepEqual(rows.map(p => p.disk), [25, 100, undefined, 0, 50, 75])
  assert.equal(trendPath(rows, 'disk', 50, 20), 'M0,15 L10,0 L30,20 L40,10 L50,5')
  assert.equal(system.trendStrokes(rows, 'disk', 50, 20, 0, 50).solid, 'M0,15 L10,0 M30,20h0 M40,10 L50,5')
  assert.equal(trendPath(rows, 'memory', 50, 20), '')
})

test('history survives pauses and late arrivals', () => {
  let history = []
  for (let at = 0; at <= 360000; at += 15000) history = appendReading(history, { at, cpu: 20 }, '5m')
  assert.equal(history.length, 21)
  assert.equal(history[0].at, 60000)
  assert.equal(appendReading(history, { at: 500000 }).length, 22)
  assert.equal(appendReading(history, { at: 0 }), history)
})

test('a collector switch on one host stays solid while a missing interval gets a lighter connector', () => {
  const pts = [{ at: 0, cpu: 50, source: 'a' }, { at: 60000, cpu: 0, source: 'a' },
    { at: 120000, cpu: 50, source: 'b' }, { at: 240000, cpu: 100, source: 'b' }]
  assert.equal(trendPath(pts, 'cpu', 40, 20), 'M0,10 L10,20 L20,10 L40,0')
  assert.equal(system.trendStrokes(pts, 'cpu', 40, 20, 0, 240000).solid, 'M0,10 L10,20 L20,10 M40,0h0')
  assert.equal(trendPath([], 'cpu', 40, 20), '')
})

test('adjacent peak intervals from different collectors stay connected on all three lines', () => {
  const pts = [
    { from: 0, at: 240000, cpu: 0, memory: 50, disk: 75, diskTotal: 10, source: 'a' },
    { from: 300000, at: 540000, cpu: 100, memory: 25, disk: 75, diskTotal: 10, source: 'b' },
  ]
  for (const k of ['cpu', 'memory', 'disk']) {
    const { path, solid } = system.trendStrokes(pts, k, 54, 20, 0, 540000)
    assert.match(path, /^M24,\d+ L54,\d+$/)
    assert.equal(solid, undefined)
  }
})

test('long views retain peaks and skip missing readings within a bucket', () => {
  const a = { at: 120000, cpu: 70, memory: 0 }
  const b = { at: 180000, cpu: 30, disk: 90 }
  const c = { at: 300000, cpu: 50 }
  const pts = appendReading([a], b, '24h')
  assert.deepEqual(pts, [{ ...b, pending: [a, b], from: a.at, cpu: 70, memory: 0, stats: {
    cpu: { min: 30, sum: 100, n: 2 }, memory: { min: 0, sum: 0, n: 1 }, disk: { min: 90, sum: 90, n: 1 },
  } }])
  assert.equal(appendReading(pts, c, '24h').length, 2)
})

test('missing CPU readings never become zeroes or extend either end of the trace', () => {
  const rows = [{ at: 0, cpu: 50 }, { at: 10000, cpu: 0 }, { at: 30000 }, { at: 40000, cpu: 100 }]
  assert.equal(trendPath(rows, 'cpu', 40, 20), 'M0,10 L10,20 L40,0')
  assert.equal(system.trendStrokes(rows, 'cpu', 40, 20, 0, 40000).solid, 'M0,10 L10,20 M40,0h0')
  assert.equal(trendPath([{ at: 0 }, { at: 5, cpu: 25 }, { at: 10 }], 'cpu', 40, 20), 'M20,15h0')
  assert.equal(trendPath(rows, 'memory', 40, 20), '')
})

test('hour view uses real samples and keeps the observed bounds of each group', () => {
  const rows = [17.6, 18.3, 16.8, 55.2, 74.2].map((cpu, i) => ({ at: i * 60000, cpu }))
  const [p] = system.metricIntervals(rows, 'cpu', 300000)
  assert.equal(p.mean.toFixed(2), '36.42')
  assert.deepEqual([p.min, p.peak, p.n, p.from, p.at], [16.8, 74.2, 5, 0, 240000])
  assert.deepEqual(p.samples, rows)
  assert.equal(system.metricIntervals(rows, 'cpu', 0).length, 5)
  assert.equal(system.metricIntervals(rows, 'disk', 0).length, 0)
})

test('aggregated history merges live samples once, weighted by observed count', () => {
  const p = { at: 120000, from: 0, cpu: 70, stats: { cpu: { n: 3, min: 0, sum: 90 } } }
  const next = { at: 180000, cpu: 10 }
  const rows = appendReading([p], next, '24h')
  assert.equal(appendReading(rows, next, '24h'), rows)
  const [r] = system.metricIntervals(rows, 'cpu', 300000)
  assert.deepEqual([r.min, r.peak, r.mean, r.n], [0, 70, 25, 4])
  assert.equal(p.stats.cpu.n, 3)
})

test('a source switch stays connected, gaps are bridged without extending either end', () => {
  const rows = [{ at: 10000, cpu: 0 }, { at: 70000, cpu: 30, source: 'a' },
    { at: 190000, cpu: 50, source: 'a' }, { at: 250000, cpu: 80, source: 'a' }]
  const data = system.metricIntervals(rows, 'cpu', 300000)
  assert.equal(data.length, 3)
  const paths = system.intervalPaths(data, 0, 300000, 300, true)
  assert.deepEqual(paths.gaps, [{ x: 70, width: 120 }])
  assert.match(paths.mean, /^M10,100.*M190,35.*250$/)
  assert.equal(paths.bridge, 'M70,70L190,35')
})

test('a late history refresh never adds an overlapping bucket to itself', () => {
  const head = { at: 60000, from: 0, cpu: 70, stats: { cpu: { n: 2, min: 10, sum: 80 } } }
  const live = { at: 120000, cpu: 40 }
  const local = appendReading([head], live, '24h')
  const refreshed = system.restoreReadings([head], local, '24h', 300000, 180000)
  assert.deepEqual(refreshed[0].stats.cpu, { n: 3, min: 10, sum: 120 })
})
