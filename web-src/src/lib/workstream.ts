/**
 * Fork-local (kept in its own file so it stays easy to carry upstream): the optional
 * 【line·item·step】 / [line · item · step] task-title convention. One segment is a workstream (a
 * main line of work), two an item under it, three a step of that item. Every page here works from
 * plain tasks + timeline events; a title without a valid prefix is left alone, and nothing in this
 * file knows about any team's roles or stage names.
 *
 * Pure functions only, so the grouping is unit-testable without a DOM.
 */
import type { Task } from './tasks.ts'
import type { TimelineEvent } from './timeline.ts'
import { t, tk } from './t.ts'

export type Health = 'ok' | 'risk' | 'blocked'
export type ActionKind = 'start' | 'submit' | 'fix' | 'review' | 'test' | 'approve' | 'merge' | 'blocked' | 'done'

const HEALTH_RANK: Record<Health, number> = { ok: 0, risk: 1, blocked: 2 }

/** Translation keys: show with t(). */
export const HEALTH_LABEL: Record<Health, string> = { ok: tk('正常'), risk: tk('有风险'), blocked: tk('卡住') }
/** Translation keys: show with t(). */
export const ACTION_LABEL: Record<ActionKind, string> = {
  start: tk('开工'),
  submit: tk('提交'),
  fix: tk('修复'),
  review: tk('审核'),
  test: tk('测试'),
  approve: tk('审批'),
  merge: tk('合入'),
  blocked: tk('卡住'),
  done: tk('完成'),
}

const worst = (a: Health, b: Health) => (HEALTH_RANK[b] > HEALTH_RANK[a] ? b : a)

const DAY = 86_400_000
const MAX_SEG = 32
const MAX_SEGS = 3
/** A change of goal is "stale" when new items appear within this window and the line note is older. */
export const STALE_DAYS = 3

// ---- prefix ----

export interface Prefix {
  segs: string[]
  rest: string
}

/**
 * The optional prefix of a task title, or null when the title has none. Same rules as the server:
 * 【…】 or […], segments split on · ・ | ｜ / ／, trimmed, empty ones dropped, 1–3 segments of at
 * most 32 characters, brackets paired.
 */
export function parsePrefix(title: string): Prefix | null {
  const r = Array.from(title)
  if (r.length < 3) return null
  const close = r[0] === '【' ? '】' : r[0] === '[' ? ']' : '' // i18n-ignore: matched input
  if (!close) return null
  let end = -1
  for (let i = 1; i < r.length; i++) {
    if (r[i] === close) {
      end = i
      break
    }
    if ('【】[]'.includes(r[i])) return null // i18n-ignore: matched input (brackets do not pair)
  }
  if (end < 0) return null
  const segs = r
    .slice(1, end)
    .join('')
    .split(/[·・|｜/／]/)
    .map((s) => s.trim())
    .filter(Boolean)
  if (!segs.length || segs.length > MAX_SEGS) return null
  if (segs.some((s) => Array.from(s).length > MAX_SEG)) return null
  return { segs, rest: r.slice(end + 1).join('').trim() }
}

/** Canonical name of the first n segments: a·b. */
export const nameOf = (segs: string[], n: number) => segs.slice(0, n).join('·')

// ---- progress ----

export interface Progress {
  /** 【正常】/【有风险】/【卡住】 or [On track]/[At risk]/[Blocked]; null when there is no tag. */
  health: Health | null
  milestone: boolean
  goalChange: boolean
  /** Normalised action, or null when the text has no action from the vocabulary. */
  action: ActionKind | null
  /** The action word as written ('' when there is none). */
  label: string
  /** What is left: the text after "action:" , or the whole line without its tags. */
  text: string
}

const HEALTH_TAGS: [string, Health][] = [
  ['【正常】', 'ok'], // i18n-ignore: matched input
  ['【有风险】', 'risk'], // i18n-ignore: matched input
  ['【卡住】', 'blocked'], // i18n-ignore: matched input
  ['[On track]', 'ok'],
  ['[At risk]', 'risk'],
  ['[Blocked]', 'blocked'],
]

const ACTION_WORDS: Record<string, ActionKind> = {
  开工: 'start', // i18n-ignore: accepted input
  提交: 'submit', // i18n-ignore: accepted input
  修复: 'fix', // i18n-ignore: accepted input
  审核: 'review', // i18n-ignore: accepted input
  审计: 'review', // i18n-ignore: accepted input
  测试: 'test', // i18n-ignore: accepted input
  审批: 'approve', // i18n-ignore: accepted input
  合入: 'merge', // i18n-ignore: accepted input
  卡住: 'blocked', // i18n-ignore: accepted input
  完成: 'done', // i18n-ignore: accepted input
  start: 'start',
  started: 'start',
  submit: 'submit',
  submitted: 'submit',
  fix: 'fix',
  fixed: 'fix',
  review: 'review',
  reviewed: 'review',
  audit: 'review',
  test: 'test',
  tested: 'test',
  approve: 'approve',
  approved: 'approve',
  merge: 'merge',
  merged: 'merge',
  block: 'blocked',
  blocked: 'blocked',
  done: 'done',
  finish: 'done',
  finished: 'done',
  complete: 'done',
  completed: 'done',
}

/** The action of a progress line: "submit: …", "提交：…". */
export function parseAction(s: string): { action: ActionKind | null; label: string; text: string } {
  const m = s.match(/^([^\s:：]{1,12})\s*[:：]\s*([\s\S]*)$/)
  if (!m) return { action: null, label: '', text: s }
  const key = m[1].toLowerCase()
  return { action: ACTION_WORDS[key] ?? ACTION_WORDS[m[1]] ?? null, label: m[1], text: m[2].trim() }
}

/**
 * One progress line: optional health tag, optional ★ (milestone) or ◆ (goal changed), then
 * "action: text". Everything the convention does not recognise is kept in text, untranslated.
 */
export function parseProgress(input: string): Progress {
  let s = String(input ?? '').trim()
  const out: Progress = { health: null, milestone: false, goalChange: false, action: null, label: '', text: s }
  // Tags may come in any order, at the front only.
  for (let i = 0; i < 4; i++) {
    const tag = HEALTH_TAGS.find(([t]) => s.toLowerCase().startsWith(t.toLowerCase()))
    if (tag) {
      out.health ??= tag[1]
      s = s.slice(tag[0].length).trim()
      continue
    }
    if (s.startsWith('★')) {
      out.milestone = true
      s = s.slice(1).trim()
      continue
    }
    if (s.startsWith('◆')) {
      out.goalChange = true
      s = s.slice(1).trim()
      continue
    }
    break
  }
  const a = parseAction(s)
  out.action = a.action
  out.label = a.label
  out.text = a.text
  return out
}

/** Whether a progress line carries the milestone mark. */
export const isMilestone = (s: string) => String(s ?? '').includes('★')

// ---- note sections ----

export interface NoteSections {
  context: string
  summary: string
  highlights: string
  artifacts: string
  /** Everything that is not in one of the four sections. */
  records: string
}

const SECTION_WORDS: [RegExp, keyof NoteSections][] = [
  [/^说明\s*[:：]/, 'context'], // i18n-ignore: matched input
  [/^context\s*:/i, 'context'],
  [/^总结\s*[:：]/, 'summary'], // i18n-ignore: matched input
  [/^summary\s*:/i, 'summary'],
  [/^重点\s*[:：]/, 'highlights'], // i18n-ignore: matched input
  [/^highlights\s*:/i, 'highlights'],
  [/^产物\s*[:：]/, 'artifacts'], // i18n-ignore: matched input
  [/^artifacts\s*:/i, 'artifacts'],
]

/**
 * The four optional note sections (说明 / 总结 / 重点 / 产物, English Context / Summary /
 * Highlights / Artifacts). A section runs until the next section name; everything else is records.
 */
export function parseNoteSections(note: string): NoteSections {
  const out: NoteSections = { context: '', summary: '', highlights: '', artifacts: '', records: '' }
  const rest: string[] = []
  let cur: keyof NoteSections | '' = ''
  for (const line of String(note ?? '').split('\n')) {
    const hit = SECTION_WORDS.find(([re]) => re.test(line.trim()))
    if (hit) {
      cur = hit[1]
      const body = line.trim().replace(hit[0], '').trim()
      if (body) out[cur] = out[cur] ? out[cur] + '\n' + body : body
      continue
    }
    if (cur === '') rest.push(line)
    else out[cur] = out[cur] ? out[cur] + '\n' + line : line
  }
  out.records = rest.join('\n').trim()
  for (const k of ['context', 'summary', 'highlights', 'artifacts'] as const) out[k] = out[k].trim()
  return out
}

const DEPS_RE = /(?:^|\n)\s*(?:依赖|depends?)\s*[:：]\s*([^\n]*)/gi // i18n-ignore: matched input

/** Task ids a note depends on: `依赖：t_a, t_b` / `Depends: t_a`. */
export function parseDeps(note: string): string[] {
  const out: string[] = []
  for (const m of String(note ?? '').matchAll(DEPS_RE)) {
    for (const id of m[1].split(/[,，、\s]+/)) if (/^t_[\w-]+$/.test(id) && !out.includes(id)) out.push(id)
  }
  return out
}

// ---- grouping ----

export interface Step {
  name: string
  /** Every round of this step, oldest first (the same step name used again is another round). */
  rounds: Task[]
  current: Task
  round: number
  rejects: number
  deps: string[]
  /** First round's createdAt. */
  start: number
  /** The current round's doneAt, while it is done. */
  end?: number
}

export interface Item {
  name: string
  /** The 2-segment task, if the team made one. */
  task?: Task
  steps: Step[]
  /** Steps laid out by column: parallel steps share a column. */
  columns: Step[][]
  health: Health
  done: number
  total: number
  updatedAt: number
}

export interface Milestone {
  at: number
  text: string
  taskId: string
}

/** A decision the timeline shows as asked and never answered, tied to a task of the line. */
export interface PendingDecision {
  groupId: string
  seq: number
  at: number
  title: string
  actorId: string
  taskId: string
}

export interface Line {
  name: string
  task?: Task
  /** The 1-segment title without its prefix. */
  rest: string
  items: Item[]
  health: Health
  summary: string
  goal: string
  lastMilestone?: Milestone
  counts: { open: number; blocked: number; needsDecision: number }
  updatedAt: number
  /** New items appeared within STALE_DAYS while the line task's note is older (approximation: task.updatedAt). */
  staleGoal: boolean
  decisions: PendingDecision[]
}

export interface Workstreams {
  lines: Line[]
  /** 2/3-segment tasks whose line has no 1-segment task. */
  unknown: { name: string; tasks: Task[] }[]
  /** Tasks without a valid prefix. */
  unclassified: Task[]
}

const taskHealth = (t: Task): Health => {
  const p = parseProgress(t.progress)
  if (p.health) return p.health
  return t.status === 'blocked' ? 'blocked' : 'ok'
}

const firstSentence = (s: string) => (s.trim().match(/^[^。！？.!?\n]*[。！？.!?]?/)?.[0] ?? '').trim()

interface ItemDraft {
  name: string
  task?: Task
  steps: Map<string, Task[]>
}

interface LineDraft {
  name: string
  task?: Task
  items: Map<string, ItemDraft>
  tasks: Task[]
}

const newer = (a?: Task, b?: Task) => (!a ? b : !b ? a : b.updatedAt > a.updatedAt ? b : a)

/**
 * Groups tasks into workstreams, the items under each and the steps of each item, with the health
 * rolled up, the columns laid out and the milestones / pending decisions picked out of the events.
 * `now` is injectable for tests.
 */
export function buildWorkstreams(tasks: Task[], events: TimelineEvent[], now = Date.now()): Workstreams {
  const lines = new Map<string, LineDraft>()
  const unclassified: Task[] = []
  const lineOf = (name: string) => {
    let l = lines.get(name)
    if (!l) lines.set(name, (l = { name, items: new Map(), tasks: [] }))
    return l
  }
  for (const t of tasks) {
    const p = parsePrefix(t.title)
    if (!p) {
      unclassified.push(t)
      continue
    }
    const l = lineOf(p.segs[0])
    l.tasks.push(t)
    if (p.segs.length === 1) {
      l.task = newer(l.task, t) ?? t
      continue
    }
    let item = l.items.get(p.segs[1])
    if (!item) l.items.set(p.segs[1], (item = { name: p.segs[1], steps: new Map() }))
    if (p.segs.length === 2) {
      item.task = newer(item.task, t) ?? t
      continue
    }
    item.steps.set(p.segs[2], [...(item.steps.get(p.segs[2]) ?? []), t])
  }

  const eventOf = new Map<string, TimelineEvent[]>()
  for (const e of events) if (e.taskId) eventOf.set(e.taskId, [...(eventOf.get(e.taskId) ?? []), e])

  const buildStep = (name: string, list: Task[]): Step => {
    const rounds = [...list].sort((a, b) => a.createdAt - b.createdAt || a.id.localeCompare(b.id))
    const current = rounds[rounds.length - 1]
    const deps: string[] = []
    for (const r of rounds) for (const d of parseDeps(r.note)) if (!deps.includes(d)) deps.push(d)
    return {
      name,
      rounds,
      current,
      round: rounds.length,
      rejects: rounds.reduce((n, r) => Math.max(n, r.reviewRounds || 0), 0),
      deps,
      start: rounds[0].createdAt,
      ...(current.status === 'done' && current.doneAt ? { end: current.doneAt } : {}),
    }
  }

  // Columns, from the order things happened (no stage names are assumed): step B comes after step A
  // when some round of A had finished before B's first round was created; otherwise they run side by
  // side. A step's column is one past the furthest step it comes after, so a long-running step that
  // never finishes does not pull later work into its column. 依赖 lines add more "after"s.
  const layout = (steps: Step[]): Step[][] => {
    const ordered = [...steps].sort((a, b) => a.start - b.start || a.name.localeCompare(b.name))
    const firstEnd = new Map(ordered.map((s) => [s, Math.min(...s.rounds.map((r) => r.doneAt ?? Infinity))]))
    const byTask = (id: string) => ordered.find((x) => x.rounds.some((r) => r.id === id))
    const colOf = new Map<Step, number>()
    // Two passes: the second honours a 依赖 on a step created later than the one that names it.
    for (let pass = 0; pass < 2; pass++) {
      for (const s of ordered) {
        let c = 0
        for (const a of ordered) if (a !== s && (firstEnd.get(a) ?? Infinity) <= s.start) c = Math.max(c, (colOf.get(a) ?? 0) + 1)
        for (const d of s.deps) {
          const a = byTask(d)
          if (a && a !== s) c = Math.max(c, (colOf.get(a) ?? 0) + 1)
        }
        colOf.set(s, c)
      }
    }
    const columns: Step[][] = []
    for (const s of ordered) (columns[colOf.get(s) ?? 0] ??= []).push(s)
    return columns.filter(Boolean)
  }

  const buildItem = (d: ItemDraft): Item => {
    const steps = [...d.steps.entries()].map(([name, list]) => buildStep(name, list))
    let health: Health = d.task && d.task.status !== 'done' ? taskHealth(d.task) : 'ok'
    let done = 0
    for (const s of steps) {
      if (s.current.status === 'done') done++
      else health = worst(health, parseProgress(s.current.progress).health ?? taskHealth(s.current))
    }
    const total = steps.length || 1
    if (!steps.length && d.task?.status === 'done') done = 1
    const all = [...(d.task ? [d.task] : []), ...steps.flatMap((s) => s.rounds)]
    return {
      name: d.name,
      ...(d.task ? { task: d.task } : {}),
      steps,
      columns: layout(steps),
      health,
      done,
      total,
      updatedAt: Math.max(0, ...all.map((t) => t.updatedAt)),
    }
  }

  const result: Workstreams = { lines: [], unknown: [], unclassified }
  for (const d of lines.values()) {
    const all = [...d.tasks].sort((a, b) => a.createdAt - b.createdAt)
    if (!d.task) {
      result.unknown.push({ name: d.name, tasks: all })
      continue
    }
    const items = [...d.items.values()].map(buildItem).sort((a, b) => b.updatedAt - a.updatedAt)
    const ids = new Set(all.map((t) => t.id))
    let health = d.task.status !== 'done' ? taskHealth(d.task) : 'ok'
    let open = 0
    let blocked = 0
    for (const it of items) {
      if (it.done < it.total) {
        open++
        health = worst(health, it.health)
        if (it.health === 'blocked') blocked++
      }
    }
    const notes = parseNoteSections(d.task.note)
    const own = parseProgress(d.task.progress)
    const summary = own.text || firstSentence(notes.summary)
    // Milestones: the newest ★ progress event of any task of the line; without events, the task's own.
    let lastMilestone: Milestone | undefined
    for (const t of all) {
      for (const e of eventOf.get(t.id) ?? []) {
        if (e.kind === 'progress' && e.detail && isMilestone(e.detail)) {
          const text = parseProgress(e.detail).text
          if (!lastMilestone || e.at > lastMilestone.at) lastMilestone = { at: e.at, text, taskId: t.id }
        }
      }
    }
    if (!lastMilestone) {
      for (const t of all) {
        if (isMilestone(t.progress)) {
          const at = t.progressAt || t.updatedAt
          if (!lastMilestone || at > lastMilestone.at) lastMilestone = { at, text: parseProgress(t.progress).text, taskId: t.id }
        }
      }
    }
    // Pending decisions: an asked event without a matching answered one (same group, agent, question).
    const answered = new Set(
      events
        .filter((e) => e.kind === 'answered' && e.taskId && ids.has(e.taskId))
        .map((e) => `${e.groupId}|${e.laneId}|${e.title}`),
    )
    const open3 = events
      .filter((e) => e.kind === 'asked' && e.taskId && ids.has(e.taskId) && !answered.has(`${e.groupId}|${e.laneId}|${e.title}`))
      .map((e) => ({ groupId: e.groupId, seq: e.seq ?? 0, at: e.at, title: e.title, actorId: e.actorId, taskId: e.taskId as string }))
    const fresh = items.some((it) => (it.task?.createdAt ?? it.steps[0]?.start ?? 0) >= now - STALE_DAYS * DAY)
    const line: Line = {
      name: d.name,
      task: d.task,
      rest: parsePrefix(d.task.title)?.rest ?? '',
      items,
      health,
      summary,
      // The title says the goal in one line; the 说明 section is shown when the card is opened.
      goal: parsePrefix(d.task.title)?.rest ?? '',
      ...(lastMilestone ? { lastMilestone } : {}),
      counts: { open, blocked, needsDecision: open3.length },
      updatedAt: Math.max(0, ...all.map((t) => t.updatedAt)),
      staleGoal: fresh && now - d.task.updatedAt > STALE_DAYS * DAY,
      decisions: open3.sort((a, b) => b.at - a.at),
    }
    result.lines.push(line)
  }
  // Pinned first: blocked, then at risk, then by the newest change.
  result.lines.sort((a, b) => HEALTH_RANK[b.health] - HEALTH_RANK[a.health] || b.updatedAt - a.updatedAt || a.name.localeCompare(b.name))
  result.unknown.sort((a, b) => a.name.localeCompare(b.name))
  result.unclassified.sort((a, b) => b.updatedAt - a.updatedAt)
  return result
}

/** The step an item is stopped at: the first unfinished one in column order, else the last. */
export function currentStep(item: Item): Step | undefined {
  for (const col of item.columns) for (const s of col) if (s.current.status !== 'done') return s
  return item.columns.at(-1)?.at(-1)
}

/** One line about where an item is: its current step's progress, else the item task's summary. */
export function itemLine(item: Item): string {
  const s = currentStep(item)
  const p = s ? parseProgress(s.current.progress) : null
  if (p?.text) return p.text
  return item.task ? firstSentence(parseNoteSections(item.task.note).summary) : ''
}

/** Hours (or days) a step has been running, from its first round to its current round's end or now. */
export function elapsed(step: Step, now = Date.now()): string {
  const ms = Math.max(0, (step.end ?? now) - step.start)
  const h = Math.round(ms / 3_600_000)
  return h < 48 ? `${h}h` : `${Math.round(h / 24)}d`
}

/** The label of one timeline event, e.g. 新建 / 开工 / 打回第 2 轮 / ★里程碑. */
export function eventLabel(e: TimelineEvent, rejects = 0): string {
  switch (e.kind) {
    case 'created':
      return t('新建')
    case 'status':
      if (e.status === 'done') return t('完成')
      if (e.status === 'doing') return t('开工')
      if (e.status === 'blocked') return t('卡住')
      return t('改状态')
    case 'assigned':
      return t('换负责人')
    case 'rejected':
      return rejects > 1 ? t('打回第 {n} 轮', { n: rejects }) : t('打回')
    case 'passed':
      return t('通过')
    case 'deleted':
      return t('已删除')
    case 'asked':
      return t('审批申请')
    case 'answered':
      return t('批复')
    case 'progress': {
      const p = parseProgress(e.detail ?? '')
      if (p.milestone) return t('★里程碑')
      if (p.goalChange) return t('◆目标变更')
      return p.action ? t(ACTION_LABEL[p.action]) : t('进展')
    }
    default:
      return e.kind
  }
}

const STATUS_KEYS: Record<string, string> = { todo: '待办', doing: '进行中', blocked: '受阻', done: '已完成' } // i18n-ignore: keys of lib/tasks

/** The body of one timeline event (progress lines lose their tags, which the label already shows). */
export function eventText(e: TimelineEvent): string {
  if (e.kind === 'progress') return parseProgress(e.detail ?? '').text
  if (e.kind === 'status') return e.status ? t(STATUS_KEYS[e.status] ?? e.status) : ''
  return e.detail ?? e.title
}
