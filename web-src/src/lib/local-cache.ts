// Optional per-device cache (botschat): the last groups, chats and page data are kept in this
// browser's IndexedDB, so a reload shows them at once and refreshes them in the background.
// Off unless turned on in 我的账号; cleared on logout and when turned off.
import { allGets, keepGets } from './api'
import { getState, setState, subscribeState } from './store'
import type { ChatState, State } from './store'
import type { Message } from './types'

const FLAG = 'pichat:local-cache'
const DB = 'pichat-cache'
const KEY = 'snapshot'
const MAX_CHATS = 30
const MAX_MSGS = 50
const MAX_AGE = 7 * 24 * 3600e3

type Snapshot = {
  v: 1
  at: number
  state: Pick<State, 'me' | 'groups' | 'info' | 'agents' | 'decisions' | 'tasks'> & {
    chats: Record<string, { msgs: Message[]; hasMore: boolean }>
  }
  gets: [string, unknown][]
}

export const localCacheOn = () => {
  try {
    return localStorage.getItem(FLAG) === '1'
  } catch {
    return false
  }
}

let dbp: Promise<IDBDatabase> | undefined
function db(): Promise<IDBDatabase> {
  dbp ??= new Promise((resolve, reject) => {
    const r = indexedDB.open(DB, 1)
    r.onupgradeneeded = () => r.result.createObjectStore('kv')
    r.onsuccess = () => resolve(r.result)
    r.onerror = () => reject(r.error)
  })
  dbp.catch(() => (dbp = undefined))
  return dbp
}

async function kv<T>(mode: IDBTransactionMode, f: (s: IDBObjectStore) => IDBRequest): Promise<T> {
  const d = await db()
  return new Promise((resolve, reject) => {
    const r = f(d.transaction('kv', mode).objectStore('kv'))
    r.onsuccess = () => resolve(r.result as T)
    r.onerror = () => reject(r.error)
  })
}

/** Load the snapshot into the store before /me answers. True when something was shown. */
export async function hydrateFromLocalCache(): Promise<boolean> {
  if (!localCacheOn() || typeof indexedDB === 'undefined') return false
  const s = await kv<Snapshot | undefined>('readonly', (o) => o.get(KEY)).catch(() => undefined)
  if (!s || s.v !== 1 || !s.state.me || Date.now() - s.at > MAX_AGE) return false
  if (getState().me) return false // /me was faster; its data is fresher
  keepGets(s.gets)
  const chats: Record<string, ChatState> = {}
  for (const [id, c] of Object.entries(s.state.chats))
    chats[id] = { msgs: c.msgs, hasMore: c.hasMore, loaded: true, loading: false, firstUnread: null, quotes: {} }
  setState({
    me: s.state.me,
    groups: s.state.groups,
    groupsLoaded: true,
    info: s.state.info,
    agents: s.state.agents,
    decisions: s.state.decisions,
    tasks: s.state.tasks,
    chats,
  })
  return true
}

function snapshot(): Snapshot {
  const s = getState()
  const chats: Snapshot['state']['chats'] = {}
  const order = s.groups.map((g) => g.id).filter((id) => s.chats[id]?.loaded)
  for (const id of order.slice(0, MAX_CHATS)) {
    const c = s.chats[id]
    chats[id] = { msgs: c.msgs.slice(-MAX_MSGS), hasMore: c.hasMore || c.msgs.length > MAX_MSGS }
  }
  const info: State['info'] = {}
  for (const id of Object.keys(chats)) if (s.info[id]) info[id] = s.info[id]
  return {
    v: 1,
    at: Date.now(),
    state: { me: s.me, groups: s.groups, info, agents: s.agents, decisions: s.decisions, tasks: s.tasks, chats },
    gets: allGets(),
  }
}

let timer: ReturnType<typeof setTimeout> | undefined
function flush() {
  clearTimeout(timer)
  timer = undefined
  if (!localCacheOn() || !getState().me || typeof indexedDB === 'undefined') return
  let snap: Snapshot
  try {
    snap = snapshot()
  } catch {
    return
  }
  kv('readwrite', (o) => o.put(snap, KEY)).catch(() => {})
}

let started = false
/** Keep the snapshot up to date (at most every 3 s, and when the page is hidden). */
export function startLocalCache() {
  if (started) return
  started = true
  subscribeState(() => {
    if (timer || !localCacheOn() || !getState().me) return
    timer = setTimeout(flush, 3000)
  })
  window.addEventListener('pagehide', flush)
  document.addEventListener('visibilitychange', () => document.visibilityState === 'hidden' && flush())
}

export function clearLocalCache() {
  clearTimeout(timer)
  timer = undefined
  if (typeof indexedDB === 'undefined') return
  kv('readwrite', (o) => o.delete(KEY)).catch(() => {})
}

export function setLocalCache(on: boolean) {
  try {
    if (on) localStorage.setItem(FLAG, '1')
    else localStorage.removeItem(FLAG)
  } catch {
    /* private mode */
  }
  if (on) flush()
  else clearLocalCache()
}
