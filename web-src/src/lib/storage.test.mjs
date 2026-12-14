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
