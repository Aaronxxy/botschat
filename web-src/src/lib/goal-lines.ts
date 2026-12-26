import type { TaskStatus } from './tasks.ts'

export interface GoalSource {
  parentTaskId?: string
  id: string
  title: string
  groupId: string
  relation: 'primary' | 'subtask' | 'delegate' | 'reviewOf' | 'reworkOf'
  who: string
  status: TaskStatus
  createdAt: number
  updatedAt: number
  doneAt?: number
  progress: string
  progressAt: number
  sourceSeq?: number
  deliverySeq?: number
}
export interface GoalUpdate {
  kind: 'progress' | 'started' | 'passed' | 'completed' | 'resumed' | 'delivered' | 'blocked' | 'rejected' | 'pending' | 'frozen' | 'unfrozen' | 'withdrawn'
  taskId: string
  at: number
  who: string
  text: string
}

export interface Goal extends GoalSource {
  tracking?: 'paused' | 'taken_over'
  trackingAt?: number
  execution?: GoalUpdate
  milestone?: GoalUpdate
  flow?: { completed?: string; current: string; next?: string; concern?: string }
  progressOutdated?: boolean
  goal: string
  checkpoint: string
  checkpointAt: number
  checkpointOutdated?: boolean
  activityAt: number
  statusAt: number
  checkAt?: number
  sourceCount: number
  notice?: { kind: 'blocked' | 'risk' | 'delivered' | 'frozen' | 'rejected'; text: string; at: number; who: string; taskId: string }
  sources?: GoalSource[]
  history?: { taskId: string; kind: string; at: number; status: TaskStatus; title: string; detail: string; who: string }[]
}

export interface GoalPage {
  goals?: Goal[]
  pending?: { id: string; goalId: string; groupId: string; question: string; seq: number }[]
  truncated?: boolean
}

export const isHeld = (g: Goal) => g.status !== 'done' && (g.tracking === 'paused' || g.tracking === 'taken_over')

// Older servers omit the summaries. Never revive evidence from a prior
// scope or an earlier cycle when switching views or resuming tracking.
export function latestExecution(g: Goal) {
  const since = Math.max(g.createdAt || 0, g.statusAt || 0, g.progressAt || 0, g.trackingAt || 0)
  if (g.status === 'done' || isHeld(g) || !g.execution || g.execution.at <= since) return
  return g.execution
}

export function staleCheck(g: Goal) {
  const update = latestExecution(g)
  return !isHeld(g) && g.status !== 'done' && !!g.checkpoint &&
    (g.checkpointOutdated === true || (!!update && update.at > (g.checkpointAt || 0)))
}

const updated = (g: Goal) => Math.max(g.progressAt || g.createdAt || 0, g.statusAt || 0, g.trackingAt || 0, latestExecution(g)?.at || 0, g.notice?.at || 0)

// Local, per-person read markers only. Never persist task text, private
// source IDs, questions or task counts. Changes to notes don't create news.
export type ReadMarkers = Record<string, { report: string; notice: number; execution?: number }>
export const readKey = (user: string) => `pichat:goals:read:${user}`
function revision(g: Goal) {
  const report = [g.status, g.statusAt, g.progressAt, g.checkpointAt, g.checkAt, g.deliverySeq].join('/')
  return report + (g.trackingAt ? '/' + g.trackingAt : '')
}

// Revalidate an open detail only for a change on that readable path.
export const detailVersion = (g: Goal) => [g.activityAt, g.sourceCount, revision(g), g.tracking, g.notice?.at, latestExecution(g)?.at, g.milestone?.at, g.checkpointOutdated].join('/')

export function restoreRead(raw?: string | null): ReadMarkers {
  try {
    const data = JSON.parse(raw || '{}')
    const result: ReadMarkers = {}
    for (const [id, v] of Object.entries(data)) {
      if (v && typeof v === 'object' && 'report' in v && typeof v.report === 'string' &&
          'notice' in v && typeof v.notice === 'number') {
        result[id] = { report: v.report, notice: v.notice }
        if ('execution' in v && typeof v.execution === 'number') result[id].execution = v.execution
      }
    }
    return result
  } catch {
    return {}
  }
}

export function markRead(read: ReadMarkers, g: Goal): ReadMarkers {
  const marker: ReadMarkers[string] = { report: revision(g), notice: g.notice?.at ?? 0 }
  const update = latestExecution(g)
  if (update) marker.execution = update.at
  return { ...read, [g.id]: marker }
}

export function trimRead(read: ReadMarkers, visible: Goal[]): ReadMarkers {
  const next: ReadMarkers = {}
  for (const g of visible) {
    const old = read[g.id]
    if (!old) continue
    next[g.id] = { report: old.report, notice: g.notice ? old.notice : 0 }
    if (old.execution && latestExecution(g)) next[g.id].execution = old.execution
  }
  return next
}

export function goalBoard(data: GoalPage, read: ReadMarkers, onlyUpdates: boolean) {
  const active: Goal[] = [], archived: Goal[] = [], held: Goal[] = []
  const ids = new Set<string>(), fresh = new Set<string>()
  for (const g of data.goals ?? []) {
    if (g.status === 'done') {
      archived.push(g)
      continue
    }
    if (isHeld(g)) {
      held.push(g)
      continue
    }
    ids.add(g.id)
    active.push(g)
    const seen = read[g.id]
    const update = latestExecution(g)
    if (seen?.report !== revision(g) || (g.notice && seen.notice !== g.notice.at) ||
        (update && (seen.execution ?? 0) < update.at)) fresh.add(g.id)
  }
  active.sort((a, b) => updated(b) - updated(a))
  const visible = onlyUpdates ? active.filter(g => fresh.has(g.id)) : active
  const pending = (data.pending ?? []).filter(q => ids.has(q.goalId))
  return { active, held, archived, visible, pending, fresh }
}
