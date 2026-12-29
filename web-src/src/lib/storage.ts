// Both access to the Storage object and individual methods can throw. Keep
// failed writes (including deletions) local to this page without losing drafts.
export function safeStorage(name: 'localStorage' | 'sessionStorage') {
  const memory = new Map<string, string | null>()
  let blocked = false
  function write(key: string, value: string | null) {
    try {
      const storage = globalThis[name]
      if (value === null) storage.removeItem(key)
      else storage.setItem(key, value)
      memory.delete(key)
    } catch {
      blocked = true
      memory.set(key, value)
    }
  }
  return {
    getItem(key: string): string | null {
      if (memory.has(key)) return memory.get(key) ?? null
      try {
        return globalThis[name].getItem(key)
      } catch {
        blocked = true
        return null
      }
    },
    setItem: (key: string, value: string) => write(key, value),
    removeItem: (key: string) => write(key, null),
    clearPrefix(prefix: string) {
      const keys = new Set(memory.keys())
      try {
        const store = globalThis[name]
        for (let i = 0; i < store.length; i++) {
          const key = store.key(i)
          if (key) keys.add(key)
        }
      } catch { /* in-memory fallback */ }
      for (const key of keys) if (key.startsWith(prefix)) write(key, null)
    },
    get blocked() { return blocked },
  }
}

export const localStore = safeStorage('localStorage')
export const tabStore = safeStorage('sessionStorage')

// The base key keeps existing chat drafts. All additional state uses a colon suffix.
export const draftKey = (uid: string, gid = '') => 'draft:' + uid + ':' + gid

export function readDraft<T>(key: string, fallback: T): T {
  try {
    const raw = tabStore.getItem(key)
    if (raw) return JSON.parse(raw) ?? fallback
  } catch { tabStore.removeItem(key) }
  return fallback
}

export function writeDraft(key: string, value: unknown) {
  if (value == null) tabStore.removeItem(key)
  else tabStore.setItem(key, JSON.stringify(value))
}
