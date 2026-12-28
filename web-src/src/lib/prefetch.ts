// After login, fetch what the other pages will ask for, so opening them for the first
// time shows data at once (over a slow link each request is a full round trip).
import { getAndKeep } from './api.ts'
import { getState, loadAgents, prefetchChat } from './store.ts'
import { parseRoute } from './router.ts'
import { boardQuery } from './tasks.ts'

export type TaskView = 'org' | 'list' | 'timeline' | 'lines' | 'files'
export const TASK_VIEW_KEY = 'pichat:tasks-view'
const TASK_VIEWS: TaskView[] = ['org', 'list', 'timeline', 'lines', 'files']
const OPEN_TASKS = `/tasks?${boardQuery({ status: 'open' })}`
const TASK_PATHS: Record<TaskView, string[]> = {
  org: [OPEN_TASKS, '/orgs/chart'],
  list: [OPEN_TASKS],
  timeline: ['/timeline?days=7'],
  lines: ['/workstream/goals'],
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

// The overview is small. Start it alongside the selected tab so a large
// timeline cannot delay it. Leave other boards and task details on demand.
export function prefetchTaskPage() {
  const revision = getState().taskTick
  const paths = new Set([...TASK_PATHS[initialTaskView()], ...TASK_PATHS.lines])
  return Promise.allSettled([...paths].map(path => getAndKeep(path, { share: revision })))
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
    await Promise.allSettled([
      prefetchTaskPage(),
      loadAgents(),
      ...paths.map((p) => getAndKeep(p)),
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
}
