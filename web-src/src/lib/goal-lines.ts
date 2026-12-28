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
  /** Overview only. Shared branches can each have a local follow-up. */
  sharedWith?: string
  displayWith?: string
  displayTitle?: string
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
  const all = new Set<string>(), following = new Map<string, Goal>()
  const unread = new Set<string>(), fresh = new Set<string>()
  const related = new Map<string, Goal[]>(), rowFor = new Map<string, Goal>()
  const branches = new Map<string, Goal[]>(), latest = new Map<string, number>()
  for (const g of data.goals ?? []) {
    if (all.has(g.id)) continue
    all.add(g.id)
    if (g.status === 'done') {
      archived.push(g)
      continue
    }
    if (isHeld(g)) {
      held.push(g)
      continue
    }
    following.set(g.id, g)
    const seen = read[g.id]
    const update = latestExecution(g)
    if (seen?.report !== revision(g) || (g.notice && seen.notice !== g.notice.at) ||
        (update && (seen.execution ?? 0) < update.at)) unread.add(g.id)
  }
  // A follow-up stays within its own chat. Only a shared assignment can
  // span chats. Never follow a chain of assignments or a missing reference.
  for (const g of following.values()) {
    const target = g.displayWith && !g.sharedWith ? following.get(g.displayWith) : undefined
    const branch = target && !target.displayWith && target.groupId === g.groupId ? target : g
    const shared = branch.sharedWith ? following.get(branch.sharedWith) : undefined
    const row = shared && !shared.sharedWith && !shared.displayWith ? shared : branch
    rowFor.set(g.id, row)
    if (row === g) active.push(g)
    else if (g === branch) {
      if (!branches.has(row.id)) branches.set(row.id, [row])
      branches.get(row.id)!.push(g)
    } else {
      if (!related.has(branch.id)) related.set(branch.id, [])
      related.get(branch.id)!.push(g)
    }
    if (unread.has(g.id)) fresh.add(row.id)
    latest.set(row.id, Math.max(latest.get(row.id) ?? 0, updated(g)))
  }
  active.sort((a, b) => latest.get(b.id)! - latest.get(a.id)!)
  for (const list of branches.values()) list.sort((a, b) => Number(!!a.sharedWith) - Number(!!b.sharedWith) || a.createdAt - b.createdAt || a.id.localeCompare(b.id))
  for (const list of related.values()) list.sort((a, b) => updated(b) - updated(a))
  const visible = onlyUpdates ? active.filter(g => fresh.has(g.id)) : active
  const pending = (data.pending ?? []).filter(q => following.has(q.goalId))
  return { active, held, archived, visible, pending, fresh, unread, related, branches, rowFor, latest }
}
