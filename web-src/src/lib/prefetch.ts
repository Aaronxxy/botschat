// After login, fetch what the other pages will ask for, so opening them for the first
// time shows data at once (over a slow link each request is a full round trip).
import { getAndKeep } from './api'
import { getState, loadAgents, prefetchChat } from './store'
import { boardQuery } from './tasks'

const RECENT_CHATS = 5

let done = false
export function prefetchAfterLogin() {
  if (done) return
  done = true
  const run = async () => {
    const me = getState().me
    if (!me) return
    // Same paths as the pages use, so lastGet finds them.
    const paths = ['/agents/overview', '/orgs', '/orgs/chart', `/tasks?${boardQuery({ status: 'open' })}`, '/agent-groups', '/usage?days=7&scope=mine']
    if (me.isAdmin) paths.push('/admin/users')
    // Fork-local: the tasks page's timeline (default range) and workstreams views.
    paths.push('/timeline?days=7', '/tasks?prefixed=1&status=all', '/workstream')
    await Promise.all([loadAgents().catch(() => {}), ...paths.map((p) => getAndKeep(p).catch(() => {}))])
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
