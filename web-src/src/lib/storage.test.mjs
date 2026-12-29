import { test } from 'node:test'
import assert from 'node:assert/strict'
import { safeStorage } from './storage.ts'

for (const name of ['localStorage', 'sessionStorage']) {
  test(name + ' falls back to memory when access is blocked', t => {
    const previous = Object.getOwnPropertyDescriptor(globalThis, name)
    t.after(() => previous ? Object.defineProperty(globalThis, name, previous) : delete globalThis[name])
    const fail = () => { throw new DOMException('Blocked', 'SecurityError') }
    Object.defineProperty(globalThis, name, { configurable: true, get: fail })
    const store = safeStorage(name)
    assert.equal(store.getItem('draft'), null)
    store.setItem('draft', 'kept')
    assert.equal(store.getItem('draft'), 'kept')
    store.removeItem('draft')
    assert.equal(store.getItem('draft'), null)
    assert.equal(store.blocked, true)
    Object.defineProperty(globalThis, name, {
      configurable: true, value: { getItem: () => 'old', setItem: fail, removeItem: fail },
    })
    store.setItem('user', 'new')
    assert.equal(store.getItem('user'), 'new')
    store.removeItem('user')
    assert.equal(store.getItem('user'), null)
  })
}

test('removing access clears only that account and conversation, including drafts held in memory', t => {
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'sessionStorage')
  t.after(() => (previous ? Object.defineProperty(globalThis, 'sessionStorage', previous) : delete globalThis.sessionStorage))
  const data = new Map()
  const storage = {
    get length() {
      return data.size
    },
    key: i => [...data.keys()][i],
    getItem: k => data.get(k) ?? null,
    setItem: (k, v) => data.set(k, v),
    removeItem: k => data.delete(k),
  }
  Object.defineProperty(globalThis, 'sessionStorage', { configurable: true, value: storage })
  const store = safeStorage('sessionStorage')
  for (const k of ['draft:x:g:board', 'draft:x:g2:reply', 'draft:y:g:outbox', 'lang']) store.setItem(k, 'ok')
  storage.setItem = () => {
    throw new Error('Quota exceeded')
  }
  store.setItem('draft:x:g:files', 'private')
  store.clearPrefix('draft:x:g:')
  assert.equal(store.getItem('draft:x:g:board'), null)
  assert.equal(store.getItem('draft:x:g:files'), null)
  assert.equal(store.getItem('draft:x:g2:reply'), 'ok')
  store.clearPrefix('draft:x:')
  assert.equal(store.getItem('draft:x:g2:reply'), null)
  assert.equal(store.getItem('draft:y:g:outbox'), 'ok')
  assert.equal(store.getItem('lang'), 'ok')
})
