/** v1.1.0 timelines: types and pure helpers for the group panel and the #/tasks timeline. */
import type { Task } from './tasks'

export type TimelineKind = 'created' | 'status' | 'assigned' | 'rejected' | 'passed' | 'deleted' | 'asked' | 'answered'

export interface TimelineEvent {
  at: number
  day: number
  kind: TimelineKind
  groupId: string
  title: string
  actorId: string
  laneId: string
  taskId?: string
  status?: string
  detail?: string
  seq?: number
  /** Tasks from before v1.1.0: only their creation and completion times are known. */
  approx?: boolean
}

export interface TimelinePerson {
  id: string
  name: string
  kind: string
}

export interface ChartAgent {
  id: string
  name: string
  orgId: string
  bossId: string
  title: string
  depth: number
}

export interface TimelineData {
  days: number
  dayStarts: number[]
  now: number
  events: TimelineEvent[]
  runs: { laneId: string; day: number; n: number; fail: number }[]
  people: Record<string, TimelinePerson>
  groups: Record<string, string>
  orgs?: { id: string; name: string }[]
  chart?: ChartAgent[]
}

export const TIMELINE_DAYS = [3, 7, 14] as const

export const KIND_LABEL: Record<TimelineKind, string> = {
  created: '新建',
  status: '改状态',
  assigned: '换负责人',
  rejected: '打回',
  passed: '审核通过',
  deleted: '删除',
  asked: '请人决定',
  answered: '已决定',
}

export interface Cell {
  events: TimelineEvent[]
  created: number
  done: number
  rejected: number
  other: number
  runs: number
  fail: number
}

const emptyCell = (): Cell => ({ events: [], created: 0, done: 0, rejected: 0, other: 0, runs: 0, fail: 0 })

export const isDone = (e: TimelineEvent) => e.kind === 'passed' || (e.kind === 'status' && e.status === 'done')

/** laneId → day index → what happened. */
export function cells(d: TimelineData): Map<string, Cell[]> {
  const out = new Map<string, Cell[]>()
  const at = (lane: string, day: number) => {
    let row = out.get(lane)
    if (!row) {
      row = Array.from({ length: d.days }, emptyCell)
      out.set(lane, row)
    }
    return row[day]
  }
  for (const e of d.events) {
    if (e.day < 0 || e.day >= d.days) continue
    const c = at(e.laneId, e.day)
    c.events.push(e)
    if (e.kind === 'created') c.created++
    else if (isDone(e)) c.done++
    else if (e.kind === 'rejected') c.rejected++
    else c.other++
  }
  for (const r of d.runs) {
    if (r.day < 0 || r.day >= d.days) continue
    const c = at(r.laneId, r.day)
    c.runs += r.n
    c.fail += r.fail
  }
  return out
}

export const active = (c: Cell) => c.events.length > 0 || c.runs > 0

/**
 * Runs of active days, as VibeDays draws them: two empty days in a row break the line, so a lane
 * shows where work stopped and where it picked up again. Returns [start, end] day indexes.
 */
export function segments(row: Cell[]): [number, number][] {
  const out: [number, number][] = []
  for (let i = 0; i < row.length; i++) {
    if (!active(row[i])) continue
    const last = out.at(-1)
    if (last && i - last[1] < 3) last[1] = i
    else out.push([i, i])
  }
  return out
}

export interface Lane {
  id: string
  name: string
  depth: number
  title?: string
}

export interface LaneBlock {
  key: string
  name: string
  lanes: Lane[]
}

/**
 * Lanes laid out for display. With a chart (the #/tasks page): one block per organisation, its
 * agents boss first, then everyone else who did something. Without one (a group): one block, the
 * busiest first.
 */
export function laneBlocks(d: TimelineData, grid: Map<string, Cell[]>): LaneBlock[] {
  const weight = (id: string) => (grid.get(id) ?? []).reduce((n, c) => n + c.events.length * 3 + c.runs, 0)
  const name = (id: string) => d.people[id]?.name || id
  if (!d.chart) {
    const lanes = [...grid.keys()].sort((a, b) => weight(b) - weight(a) || name(a).localeCompare(name(b), 'zh-CN'))
    return lanes.length ? [{ key: 'all', name: '', lanes: lanes.map((id) => ({ id, name: name(id), depth: 0 })) }] : []
  }
  const placed = new Set<string>()
  const blocks: LaneBlock[] = []
  for (const o of d.orgs ?? []) {
    const lanes = d.chart.filter((a) => a.orgId === o.id).map((a) => ({ id: a.id, name: a.name, depth: a.depth, title: a.title || undefined }))
    lanes.forEach((l) => placed.add(l.id))
    if (lanes.length) blocks.push({ key: o.id, name: o.name, lanes })
  }
  const known = new Set((d.orgs ?? []).map((o) => o.id))
  const loose = d.chart.filter((a) => !known.has(a.orgId) && grid.has(a.id)).map((a) => ({ id: a.id, name: a.name, depth: 0, title: a.title || undefined }))
  loose.forEach((l) => placed.add(l.id))
  const others = [...grid.keys()]
    .filter((id) => !placed.has(id))
    .sort((a, b) => weight(b) - weight(a))
    .map((id) => ({ id, name: name(id), depth: 0 }))
  const rest = [...loose, ...others]
  if (rest.length) blocks.push({ key: 'other', name: blocks.length ? '其他' : '', lanes: rest })
  return blocks
}

const str = (v: unknown) => (typeof v === 'string' ? v : '')
const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : Number(v) || 0)

export function normalizeTimeline(raw: Record<string, unknown>): TimelineData {
  const arr = (v: unknown) => (Array.isArray(v) ? (v as Record<string, unknown>[]) : [])
  const people: Record<string, TimelinePerson> = {}
  for (const [id, p] of Object.entries((raw.people as Record<string, Record<string, unknown>>) ?? {})) people[id] = { id, name: str(p?.name) || id, kind: str(p?.kind) }
  return {
    days: num(raw.days) || 7,
    dayStarts: arr(raw.dayStarts).map(num),
    now: num(raw.now),
    events: arr(raw.events).map((e) => ({
      at: num(e.at),
      day: num(e.day),
      kind: str(e.kind) as TimelineKind,
      groupId: str(e.groupId),
      title: str(e.title),
      actorId: str(e.actorId),
      laneId: str(e.laneId),
      ...(e.taskId ? { taskId: str(e.taskId) } : {}),
      ...(e.status ? { status: str(e.status) } : {}),
      ...(e.detail ? { detail: str(e.detail) } : {}),
      ...(e.seq ? { seq: num(e.seq) } : {}),
      ...(e.approx ? { approx: true } : {}),
    })),
    runs: arr(raw.runs).map((r) => ({ laneId: str(r.laneId), day: num(r.day), n: num(r.n), fail: num(r.fail) })),
    people,
    groups: (raw.groups as Record<string, string>) ?? {},
    ...(raw.chart
      ? {
          orgs: arr(raw.orgs).map((o) => ({ id: str(o.id), name: str(o.name) })),
          chart: arr(raw.chart).map((a) => ({ id: str(a.id), name: str(a.name), orgId: str(a.orgId), bossId: str(a.bossId), title: str(a.title), depth: num(a.depth) })),
        }
      : {}),
  }
}

/** "12/5 周五" for a day start. */
export function dayLabel(ms: number): { date: string; week: string } {
  const d = new Date(ms)
  return { date: `${d.getMonth() + 1}/${d.getDate()}`, week: '周' + '日一二三四五六'[d.getDay()] }
}

export interface OrgPeople {
  key: string
  name: string
  depth: number
  title?: string
  tasks: Task[]
}

export interface OrgSection {
  key: string
  name: string
  count: number
  people: OrgPeople[]
}

/**
 * The #/tasks page "按组织": one section per organisation with its agents in reporting order
 * (boss first, each with its tasks), then everyone else (people, agents outside organisations,
 * unassigned). People without tasks are left out.
 */
export function orgSections(tasks: Task[], orgs: { id: string; name: string }[], chart: ChartAgent[], meId?: string): OrgSection[] {
  const by = new Map<string, Task[]>()
  for (const t of tasks) {
    const k = t.assignee?.id ?? ''
    by.set(k, [...(by.get(k) ?? []), t])
  }
  const out: OrgSection[] = []
  const placed = new Set<string>()
  for (const o of orgs) {
    const people = chart
      .filter((a) => a.orgId === o.id && by.has(a.id))
      .map((a) => ({ key: a.id, name: a.name, depth: a.depth, title: a.title || undefined, tasks: by.get(a.id)! }))
    people.forEach((p) => placed.add(p.key))
    if (people.length) out.push({ key: o.id, name: o.name, count: people.reduce((n, p) => n + p.tasks.length, 0), people })
  }
  const rest = [...by.entries()]
    .filter(([k]) => !placed.has(k))
    .map(([k, ts]) => ({ key: k || '-', name: k ? ts[0].assignee!.name + (k === meId ? '（我）' : '') : '未指派', depth: 0, tasks: ts }))
    .sort((a, b) => (a.key === '-' ? 1 : b.key === '-' ? -1 : a.key === meId ? -1 : b.key === meId ? 1 : a.name.localeCompare(b.name, 'zh-CN')))
  if (rest.length) out.push({ key: 'other', name: out.length ? '组织之外' : '全部', count: rest.reduce((n, p) => n + p.tasks.length, 0), people: rest })
  return out
}
