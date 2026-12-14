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
    get blocked() { return blocked },
  }
}

export const localStore = safeStorage('localStorage')
export const tabStore = safeStorage('sessionStorage')
