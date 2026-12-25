// A series belongs to one host. Each point retains its collector for inspection.
export type Point = {
  // Only live samples combined in this browser, for reconciling a delayed history response.
  pending?: Point[]
  stats?: Totals
  at: number; from?: number; source?: string; cpu?: number; memory?: number; disk?: number; diskTotal?: number
}
export const ranges = {
  '5m': { span: 300000, step: 0 },
  '1h': { span: 3600000, step: 0 },
  '24h': { span: 86400000, step: 300000 },
  '7d': { span: 604800000, step: 1800000 },
}
export type HistoryRange = keyof typeof ranges

// One representative per machine. Keep requests and history payloads bounded.
export function hostBatches(roster: string) {
  const ids = roster ? roster.split(',') : []
  const batches: string[] = []
  for (let i = 0; i < ids.length; i += 12) batches.push(ids.slice(i, i + 12).map(encodeURIComponent).join(','))
  return batches
}

export function chartWindow(series: Point[][], range: HistoryRange, now: number) {
  let start = now
  let end = now
  for (const points of series) {
    if (!points.length) continue
    start = Math.min(start, points[0].from ?? points[0].at)
    end = Math.max(end, points.at(-1)!.at)
  }
  return { start: Math.max(start, end - ranges[range].span), end }
}

export function usedPercent(total?: number, available = 0) {
  return total ? 100 * (1 - available / total) : undefined
}

export function trendPoint(at: number, s: {
  cpuPct?: number; memTotal?: number; memAvailable?: number; diskTotal?: number; diskAvailable?: number
}): Point {
  return {
    at, cpu: s.cpuPct, memory: usedPercent(s.memTotal, s.memAvailable),
    disk: usedPercent(s.diskTotal, s.diskAvailable), diskTotal: s.diskTotal,
  }
}

const keys = ['cpu', 'memory', 'disk'] as const
export type Metric = typeof keys[number]
type Stats = { min: number; sum: number; n: number }
type Totals = Partial<Record<Metric, Stats>>

function totals(p: Point, key: Metric): Stats | undefined {
  const v = p[key]
  return p.stats?.[key] ?? (v == null ? undefined : { min: v, sum: v, n: 1 })
}

function canGroup(a: Point, b: Point, step: number) {
  return step > 0 && Math.floor(a.at / step) === Math.floor(b.at / step) &&
    (b.from ?? b.at) - a.at <= 90000 && a.source === b.source && a.diskTotal === b.diskTotal
}

// The response to a range request can arrive after a live sample. Keep sums
// and counts alongside peaks so a live sample has the correct weight.
export function appendReading(history: Point[], next: Point, range: HistoryRange = '1h', step = ranges[range].step) {
  const last = history.at(-1)
  if (last && next.at <= last.at) return history
  const result = history.filter(p => next.at - p.at <= ranges[range].span)
  if (last && canGroup(last, next, step)) {
    const stats: Totals = {}
    const pending = [...(last.pending ?? (last.stats ? [] : [last])), ...(next.pending ?? (next.stats ? [] : [next]))]
    const merged = { ...next, from: last.from ?? last.at, stats, pending }
    for (const key of keys) {
      const a = totals(last, key)
      const b = totals(next, key)
      if (a || b) {
        stats[key] = a && b ? { min: Math.min(a.min, b.min), sum: a.sum + b.sum, n: a.n + b.n } : a ?? b
        merged[key] = Math.max(last[key] ?? 0, next[key] ?? 0)
      }
    }
    result.pop()
    result.push(merged)
  } else result.push(next)
  return result.slice(-1000)
}

export function restoreReadings(saved: Point[], local: Point[], range: HistoryRange, step: number, now: number) {
  const last = saved.at(-1)?.at ?? 0
  let points = saved
  for (const p of local) {
    if (p.at <= last || p.at < now - ranges[range].span) continue
    // If the server already included part of the local bucket, only replay
    // individual readings newer than its result.
    if (p.from != null && p.from <= last) {
      for (const raw of p.pending ?? []) points = appendReading(points, raw, range, step)
    } else points = appendReading(points, p, range, step)
  }
  return points
}

type Interval = Stats & {
  from: number; at: number; peak: number; mean: number; samples: Point[]
  source?: string; gap: boolean; resized: boolean
}

// The hour view reuses individual readings already on the page. The longer
// views arrive pre-grouped and must not be averaged a second time.
export function metricIntervals(points: Point[], key: Metric, step: number) {
  const out: Interval[] = []
  let prev: Point | undefined
  let missing = false
  for (const p of points) {
    const value = p[key]
    const stats = totals(p, key)
    if (value == null || !stats) { missing = true; continue }
    const last = out.at(-1)
    const from = p.from ?? p.at
    if (last && prev && !missing && !prev.stats && !p.stats && canGroup(prev, p, step)) {
      last.at = p.at
      last.min = Math.min(last.min, value)
      last.peak = Math.max(last.peak, value)
      last.sum += value
      last.n++
      last.mean = last.sum / last.n
      last.samples.push(p)
    } else {
      out.push({
        ...stats, from, at: p.at, source: p.source, mean: stats.sum / stats.n, peak: value,
        samples: p.stats ? [] : [p],
        gap: !!prev && (missing || from - prev.at > 90000),
        resized: !!prev && key === 'disk' && prev.diskTotal !== p.diskTotal,
      })
    }
    prev = p
    missing = false
  }
  return out
}

// Draw steps between adjacent intervals only. Real gaps get a separate
// connector and no band. Do not extend a line beyond the last observation.
export function intervalPaths(data: Interval[], start: number, end: number, width: number, stepped: boolean) {
  const x = (at: number) => Math.round(width * Math.max(0, at - start) / (end - start || 1) * 100) / 100
  const y = (v: number) => Math.round((100 - v) * 100) / 100
  const gaps: { x: number; width: number }[] = []
  let mean = '', peak = '', band = '', bridge = ''
  const spans = data.map((p, i) => {
    const prev = data[i - 1], next = data[i + 1]
    const broken = p.gap || p.resized
    const left = x(stepped && prev && !broken ? (prev.at + p.from) / 2 : p.from)
    const right = x(stepped && next && !next.gap && !next.resized ? (p.at + next.from) / 2 : p.at)
    if (prev && broken) {
      if (p.gap) gaps.push({ x: x(prev.at), width: left - x(prev.at) })
      bridge += 'M' + x(prev.at) + ',' + y(prev.mean) + 'L' + left + ',' + y(p.mean)
    }
    const line = (value: number) => {
      const v = y(value)
      const move = !prev || broken ? 'M' + left + ',' + v : stepped ? 'V' + v : 'L' + left + ',' + v
      return stepped || !prev || broken ? move + 'H' + right : move
    }
    mean += line(p.mean)
    peak += line(p.peak)
    if (p.peak > p.min) band += 'M' + left + ',' + y(p.peak) + 'H' + right + 'V' + y(p.min) + 'H' + left + 'Z'
    return { left, right }
  })
  return { mean, peak, band, bridge, gaps, spans }
}

// Join actual values on the shared time axis. Missing readings never become
// zeroes, and a collector change does not start a different host series.
export function trendPath(history: Point[], key: Metric, width: number, height: number,
  first = history[0]?.at, end = history.at(-1)?.at) {
  if (!history.length || end == null) return ''
  const span = end - first || 1
  const path: string[] = []
  for (const p of history) {
    const value = p[key]
    if (value == null) continue
    const x = width * (p.at - first) / span
    const y = height * (1 - value / 100)
    path.push((path.length ? 'L' : 'M') + x + ',' + y)
  }
  // A round-capped zero-length stroke keeps an isolated sample visible.
  if (path.length === 1) path[0] += 'h0'
  return path.join(' ')
}

// Only gaps and changes of disk capacity need a lighter connecting stroke.
// Draw the uninterrupted path underneath, then overlay comparable spans.
export function trendStrokes(points: Point[], key: Metric, width: number, height: number, start: number, end: number) {
  const draw = (rows: Point[]) => trendPath(rows, key, width, height, start, end)
  const solid: string[] = []
  let first = 0
  let last = -1
  for (let i = 0; i < points.length; i++) {
    const p = points[i]
    if (p[key] == null) continue
    const prev = points[last]
    if (prev && (i > last + 1 || (p.from ?? p.at) - prev.at > 90000 ||
      (key === 'disk' && p.diskTotal !== prev.diskTotal))) {
      solid.push(draw(points.slice(first, last + 1)))
      first = i
    }
    last = i
  }
  if (solid.length) solid.push(draw(points.slice(first)))
  return { path: draw(points), solid: solid.length ? solid.join(' ') : undefined }
}
