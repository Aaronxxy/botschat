// Run: node --test src/lib/i18n-coverage.test.mjs
// Every Chinese text in the web app must go through t('…') / tIn(lang, '…') / tk('…') with a
// literal key, and every key needs an English version in src/locales/en. A line (or the line
// before it) with the comment `i18n-ignore` is skipped: use it for text that must stay Chinese,
// such as patterns that match Chinese in messages.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parse } from '@babel/parser'
import { en, parts } from '../locales/en/index.ts'

const SRC = fileURLToPath(new URL('..', import.meta.url))
const CJK = /[㐀-鿿！-～　-〿]/
// Chinese locale data for third-party components stays Chinese.
const SKIP = new Set(['lib/beui-zh.ts'])

function files(dir) {
  const out = []
  for (const name of readdirSync(dir)) {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) {
      if (name !== 'locales') out.push(...files(p))
    } else if (/\.(ts|tsx)$/.test(name) && !name.endsWith('.d.ts')) out.push(p)
  }
  return out
}

const FN = new Set(['FunctionDeclaration', 'FunctionExpression', 'ArrowFunctionExpression', 'ObjectMethod', 'ClassMethod', 'ClassPrivateMethod'])
const KEY_ARG = { t: 0, tk: 0, tIn: 1, tp: 0 }

function scan(file) {
  const rel = relative(SRC, file).replaceAll('\\', '/')
  const text = readFileSync(file, 'utf8')
  const ast = parse(text, { sourceType: 'module', plugins: file.endsWith('.tsx') ? ['typescript', 'jsx'] : ['typescript'], errorRecovery: true })
  const lines = text.split('\n')
  const ignored = (n) => {
    const l = n.loc.start.line - 1
    return /i18n-ignore/.test(lines[l] ?? '') || /i18n-ignore/.test(lines[l - 1] ?? '')
  }
  const where = (n) => `${rel}:${n.loc.start.line}`
  const keys = [], untranslated = [], problems = []
  // Only t / tk / tIn imported from lib/t count (beUI components have their own local t).
  const own = {}
  for (const d of ast.program.body)
    if (d.type === 'ImportDeclaration' && /(^|\/)t(\.ts)?$/.test(d.source.value))
      for (const sp of d.specifiers) if (sp.type === 'ImportSpecifier' && sp.imported.name in KEY_ARG) own[sp.local.name] = KEY_ARG[sp.imported.name]
  if (rel === 'lib/t.ts') Object.assign(own, KEY_ARG)
  const literal = (n) => (n.type === 'StringLiteral' ? n.value : n.type === 'TemplateLiteral' && n.expressions.length === 0 ? n.quasis[0].value.cooked : null)
  const visit = (n, inFn) => {
    if (!n || typeof n.type !== 'string') return
    if (n.type === 'CallExpression' && n.callee.type === 'Identifier' && n.callee.name in own) {
      const i = own[n.callee.name]
      const a = n.arguments[i]
      if (a) {
        const s = literal(a)
        if (s !== null) {
          keys.push({ key: s, at: where(a) })
          if (n.callee.name !== 'tk' && !inFn) problems.push(`${where(n)} t() at module level runs before the language is known; use tk() there and t() at render time`)
        } else if (CJK.test(text.slice(a.start, a.end))) {
          problems.push(`${where(a)} t() key must be a literal string; use {name} placeholders instead of \${…}`)
        }
        n.arguments.forEach((x, j) => j !== i && visit(x, inFn))
        return
      }
    }
    if (n.type === 'StringLiteral' || n.type === 'JSXText') {
      if (CJK.test(n.value) && !ignored(n)) untranslated.push(`${where(n)} ${n.value.trim().slice(0, 60)}`)
    } else if (n.type === 'TemplateLiteral') {
      for (const q of n.quasis) if (CJK.test(q.value.raw) && !ignored(n)) untranslated.push(`${where(n)} \`${q.value.raw.trim().slice(0, 60)}\``)
    } else if (n.type === 'JSXAttribute' && n.value?.type === 'StringLiteral') {
      if (CJK.test(n.value.value) && !ignored(n)) untranslated.push(`${where(n)} ${n.value.value.trim().slice(0, 60)}`)
      return
    }
    const fn = inFn || FN.has(n.type)
    for (const k of Object.keys(n)) {
      if (k === 'loc' || k === 'leadingComments' || k === 'trailingComments' || k === 'innerComments' || k === 'extra') continue
      const v = n[k]
      if (Array.isArray(v)) v.forEach((x) => visit(x, fn))
      else if (v && typeof v === 'object') visit(v, fn)
    }
  }
  visit(ast.program, false)
  return { keys, untranslated, problems }
}

const results = files(SRC).filter((f) => !/\.test\./.test(f) && !SKIP.has(relative(SRC, f).replaceAll('\\', '/'))).map(scan)

test('no Chinese text outside t()', () => {
  const u = results.flatMap((r) => r.untranslated)
  assert.equal(u.length, 0, `${u.length} untranslated:\n${u.join('\n')}`)
})

test('t() keys are literals called at render time', () => {
  const p = results.flatMap((r) => r.problems)
  assert.equal(p.length, 0, p.join('\n'))
})

test('every key has an English version', () => {
  const missing = [...new Map(results.flatMap((r) => r.keys).filter((k) => !(k.key in en)).map((k) => [k.key, k.at])).entries()]
  assert.equal(missing.length, 0, `${missing.length} missing:\n${missing.map(([k, at]) => `${at} ${k}`).join('\n')}`)
})

test('English versions keep the placeholders', () => {
  const bad = []
  for (const [zh, e] of Object.entries(en)) {
    if (/#[a-z-]+$/.test(zh) && e.includes('#')) bad.push(`${zh} → ${e} (context suffix leaked)`)
    const ph = (s) => [...new Set([...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]))].sort().join(',')
    // A "singular|plural" pair may drop {n} in the singular ("one message|{n} messages").
    const forms = e.split('|')
    if (forms.length === 2 ? ![ph(zh), ph(zh).replace(/(^|,)n(,|$)/, '$1').replace(/,$/, '')].includes(ph(forms[0])) || ph(forms[1]) !== ph(zh) : ph(zh) !== ph(e))
      bad.push(`${zh} → ${e}`)
    if (!e.trim()) bad.push(`${zh} → (empty)`)
    if (CJK.test(e)) bad.push(`${zh} → ${e} (still Chinese)`)
  }
  assert.equal(bad.length, 0, bad.join('\n'))
})

test('a key shared by two files has the same English', () => {
  const seen = new Map(), bad = []
  for (const [file, m] of Object.entries(parts))
    for (const [zh, e] of Object.entries(m)) {
      const prev = seen.get(zh)
      if (prev && prev.e !== e) bad.push(`${zh}: ${prev.file} "${prev.e}" vs ${file} "${e}"`)
      else seen.set(zh, { file, e })
    }
  assert.equal(bad.length, 0, bad.join('\n'))
})
