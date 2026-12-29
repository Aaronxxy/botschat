import { test } from 'node:test'
import assert from 'node:assert/strict'
import { MAX_STATE_BYTES, MAX_VISUAL_BYTES, validSnapshot, visualAttachment, visualParts } from './visuals.ts'

const first = { marker: '[Interactive view 1]', html: '<button>A</button>' }
const last = { marker: '[Interactive view 2]', file: 'plot.html', mode: 'wide', title: 'Chart' }
const message = {
  author: { kind: 'agent' }, seq: 22, kind: 'text', recalled: false,
  text: 'Before\n' + first.marker + '\nBetween\n' + last.marker + '\nAfter',
  meta: { type: 'visual', visuals: [first,last] },
}

test('inline and file views preserve Markdown order and consume only their marker', () => {
  assert.deepEqual(visualParts(message), ['Before\n', first, '\nBetween\n', last, '\nAfter'])
  assert.deepEqual(visualParts({ ...message, text:first.marker + '\n\n' + last.marker }), [first,last])
})

test('raw text, old messages, other card types, human posts and unconfirmed messages stay inert', () => {
  for (const changes of [
    { author: { kind: 'human' } }, { author: null }, { recalled: true }, { seq: 0 }, { seq: -1 },
    { kind: 'system' }, { meta: null }, { meta: { ...message.meta, type: 'forward' } },
    { text:'```pichat-visualize\n<b>ab</b>\n```' }, { text:message.text + '\n' + first.marker },
    { text:last.marker + '\n' + first.marker }, { text:'> ' + first.marker + '\n' + last.marker },
  ]) assert.equal(visualParts({ ...message, ...changes }), null)
  for (const invalid of [null, {}, { ...first, mode:'hidden' }, { ...first, file:'x.html' }, { ...first, html:47 },
    { ...first, title: {} }, { ...first, marker:'Before\n' + first.marker }, { ...first, marker: '' }]) {
    assert.equal(visualParts({ ...message, meta:{type:'visual', visuals:[invalid]} }), null)
  }
})

test('a file view needs a single exact, readable, bounded attachment in the same message', () => {
  const f = { id:'f_abcdefghijklmnop', name:'图表.html', size:MAX_VISUAL_BYTES }
  assert.equal(visualAttachment([f],f.name), f)
  assert.equal(visualAttachment([f,f],f.name), null)
  assert.equal(visualAttachment(undefined,f.name), null)
  assert.equal(visualAttachment([f],'other.html'), null)
  for (const patch of [{ id:'../x' },{ name:'test.htm' },{ name:'../view.html' },{ name:'a\\b.html' },
    { unavailable:true },{ size:0 },{ size:-1 },{ size:NaN },{ size:MAX_VISUAL_BYTES+1 }]) {
    const file = { ...f, ...patch }
    assert.equal(visualAttachment([file],file.name), null)
  }
})

test('interaction state is bounded by UTF-8 bytes and cannot select host actions', () => {
  const state = (privateContent) => JSON.stringify({ privateContent, modelContent:{ limit:5 } })
  const n = MAX_STATE_BYTES - state('').length
  assert(validSnapshot(state('a'.repeat(n))))
  assert(validSnapshot(state([true, 2, null])))
  for (const bad of [state('a'.repeat(n+1)), state('中'.repeat(n/2)), null, 5, '0', 'null', '[]', '{', '{"action":"send"}', '{"__proto__":{}}']) {
    assert.equal(validSnapshot(bad), false)
  }
})

test('component source is explicit and mutually exclusive with HTML and file references', () => {
  const view = { marker: first.marker, jsx: '<Stack><Button>Test</Button></Stack>' }
  const parts = v => visualParts({ ...message, meta: { type: 'visual', visuals: [v, last] } })
  assert.deepEqual(parts(view), ['Before\n', view, '\nBetween\n', last, '\nAfter'])
  const checked = { ...view, checked: true }
  assert.equal(parts(checked)[1], checked)
  assert.equal(parts({ ...first, checked: true }), null)
  for (const bad of [{ checked: 'true' }, { checked: 1 }, { html: '<b>x</b>' }, { file: 'x.html' }, { jsx: {} }, { jsx: '' }, { jsx: '  ' }, { jsx: 'x'.repeat(20001) }]) {
    assert.equal(parts({ ...view, ...bad }), null)
  }
})
