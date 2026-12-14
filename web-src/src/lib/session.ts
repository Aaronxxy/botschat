import { api, jsonHeaders, parseBody } from './api.ts'
import type { Me } from './types'

// The cookie is HttpOnly. This hint only avoids a pointless 401 when logged out.
export const SESSION_HINT = 'pichat:session'

// This module also runs as an independent entry while the UI downloads. Don't
// consume a response after a suspended navigation or a login change in another tab.
const started = Date.now()
let initial: Promise<{ response: Response; text: string } | null> | undefined
const hint = localStorage.getItem(SESSION_HINT)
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
  const current = localStorage.getItem(SESSION_HINT)
  const valid = initial && current === hint && Date.now() - started < 5000
  initial = undefined
  window.removeEventListener('storage', invalidate)
  if (!current) return null
  return valid && early ? parseBody<Me>(early.response, '/me', early.text) : api<Me>('GET', '/me')
}

let pending: Promise<Me | null> | undefined
export function probeSession() {
  return pending ??= consume().finally(() => { pending = undefined })
}
