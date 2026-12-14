import { localStore } from './storage.ts'
import { api, jsonHeaders, parseBody } from './api.ts'
import type { Me } from './types'

// The cookie is HttpOnly. A hint lets us start early, but missing storage
// cannot tell us whether a cookie is still valid.
export const SESSION_HINT = 'pichat:session'

// This module also runs as an independent entry while the UI downloads. Don't
// consume a response after a suspended navigation or a login change in another tab.
const started = Date.now()
let initial: Promise<{ response: Response; text: string } | null> | undefined
const hint = localStore.getItem(SESSION_HINT)
if (!__PICHAT_DEMO__ && hint) {
  initial = fetch('/api/v1/me', { method: 'GET', credentials: 'same-origin', headers: jsonHeaders() })
    // Wait for the body too. A stale 401 must not log out a newer session.
    .then(async response => ({ response, text: await response.text() }))
    .catch(() => null)
  window.addEventListener('storage', invalidate)
}

function invalidate(event: StorageEvent) {
  if (event.key === SESSION_HINT || event.key === null) initial = undefined
}

// App installs the 401 handler before consuming the response. Concurrent mounts
// share this work, but a later remount always checks the session again.
async function consume() {
  const early = await initial
  const current = localStore.getItem(SESSION_HINT)
  const valid = initial && current === hint && Date.now() - started < 5000
  initial = undefined
  window.removeEventListener('storage', invalidate)
  if (!current && !__PICHAT_DEMO__) {
    // A valid cookie can outlive local storage. Ignore a guest's 401 and
    // a delayed response if a different tab has since logged in.
    const response = await fetch('/api/v1/me', { credentials: 'same-origin', headers: jsonHeaders() })
    const text = await response.text()
    if (localStore.getItem(SESSION_HINT) !== current) return api<Me>('GET', '/me')
    if (response.status === 401) return null
    return parseBody<Me>(response, '/me', text)
  }
  return valid && early ? parseBody<Me>(early.response, '/me', early.text) : api<Me>('GET', '/me')
}

let pending: Promise<Me | null> | undefined
export function probeSession() {
  return pending ??= consume().finally(() => { pending = undefined })
}
