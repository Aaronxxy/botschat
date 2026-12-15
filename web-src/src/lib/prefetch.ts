// After login, fetch what the other pages will ask for, so opening them for the first
// time shows data at once (over a slow link each request is a full round trip).
import { getAndKeep } from './api'
import { getState, loadAgents, prefetchChat } from './store'
import { parseRoute } from './router'
import { boardQuery } from './tasks'

export type TaskView = 'org' | 'list' | 'timeline' | 'lines' | 'files'
export const TASK_VIEW_KEY = 'pichat:tasks-view'
const TASK_VIEWS: TaskView[] = ['org', 'list', 'timeline', 'lines', 'files']
const OPEN_TASKS = `/tasks?${boardQuery({ status: 'open' })}`
const TASK_PATHS: Record<TaskView, string[]> = {
  org: [OPEN_TASKS, '/orgs/chart'],
  list: [OPEN_TASKS],
  timeline: ['/timeline?days=7'],
  lines: ['/tasks?prefixed=1&status=all', '/workstream'],
  files: [],
}

export function initialTaskView(): TaskView {
  try {
    const view = globalThis.localStorage?.getItem(TASK_VIEW_KEY) as TaskView | null
    if (view && TASK_VIEWS.includes(view)) return view
  } catch {
    /* storage blocked */
  }
  return 'org'
}

const RECENT_CHATS = 5
let done = false
let session = 0

/** Start the visible tab immediately, then warm the other tabs one request at a time. */
export async function prefetchTaskPage() {
  const currentSession = session
  const revision = getState().taskTick
  const primary = TASK_PATHS[initialTaskView()]
  await Promise.allSettled(primary.map((path) => getAndKeep(path, { share: revision })))
  const remaining = new Set(Object.values(TASK_PATHS).flat().filter((path) => !primary.includes(path)))
  for (const path of remaining) {
    if (currentSession !== session || parseRoute().name !== 'tasks' || !getState().me) return
    await getAndKeep(path, { share: getState().taskTick }).catch(() => {})
  }
}
export function prefetchAfterLogin() {
  if (done) return
  done = true
  const run = async () => {
    const me = getState().me
    if (!me || parseRoute().name === 'tasks') return
    // Same paths as the pages use, so lastGet finds them.
    const paths = ['/agents/overview', '/orgs', '/agent-groups', '/usage?days=7&scope=mine']
    if (me.isAdmin) paths.push('/admin/users')
    const revision = getState().taskTick
    const taskPaths = new Set(Object.values(TASK_PATHS).flat())
    await Promise.allSettled([
      loadAgents(),
      ...paths.map((p) => getAndKeep(p)),
      ...[...taskPaths].map((p) => getAndKeep(p, { share: revision })),
    ])
    if (parseRoute().name === 'tasks' || getState().me !== me) return
    const recent = [...getState().groups]
      .sort((a, b) => (b.lastMessage?.createdAt ?? 0) - (a.lastMessage?.createdAt ?? 0))
      .slice(0, RECENT_CHATS)
    await Promise.all(recent.map((g) => prefetchChat(g.id).catch(() => {})))
  }
  if ('requestIdleCallback' in window) requestIdleCallback(() => void run(), { timeout: 2000 })
  else setTimeout(() => void run(), 1000)
}

/** A new login (another user, or after logout) prefetches again. */
export function resetPrefetch() {
  done = false
  session++
}
