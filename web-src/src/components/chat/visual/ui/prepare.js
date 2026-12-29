// Sucrase is already in the inner frame. Use its pinned JSX tokenizer to
// distinguish actual tag/prop positions from strings, comments and templates.
import { parse } from 'sucrase/dist/esm/parser/index.js'
import { TokenType as T } from 'sucrase/dist/esm/parser/tokenizer/types.js'
import { contracts } from './catalog.js'
import { unknown } from './issues.jsx'

// A missing JSX tag or a throwing prop expression would otherwise abort App
// *before* Preact could mount a boundary. Only wrap props on registered tags
// in checked mode. Never split a partial program or catch a syntax error.
export function prepare(src, api, checked) {
  const { tokens } = parse(src, true, false, false)
  const inserts = []
  const tags = [], braces = []
  const text = t => src.slice(t.start, t.end)
  let suspend = -1
  for (const [i, t] of tokens.entries()) {
    if (t.type === T.jsxTagStart) {
      const next = tokens[i + 1]
      const name = next?.type === T.jsxName && tokens[i + 2]?.type !== T.dot ? text(next) : ''
      tags.push(name)
      // The user's own helpers still shadow these outer bindings. Only bare
      // non-keyword identifiers can enter the generated destructuring list.
      if (/^[A-Z][A-Za-z0-9_$]*$/.test(name) && !(name in api) && !(name in globalThis))
        api[name] = unknown(name)
    } else if (t.type === T.jsxTagEnd) {
      tags.pop()
    } else if (checked) {
      // Preserve async/generator semantics. A suspended expression cannot
      // be moved into a synchronous arrow function.
      if (t.type === T._yield || (t.type === T.name && text(t) === 'await')) suspend = t.start
      if (t.type === T.braceL || t.type === T.dollarBraceL) {
        const prop = tokens[i - 1]?.type === T.eq && tokens[i - 2]?.type === T.jsxName
        braces.push(prop && Object.hasOwn(contracts, tags.at(-1)) ? t.end : -1)
      } else if (t.type === T.braceR) {
        const start = braces.pop()
        if (start > suspend) {
          inserts.push([start, '__pcValue(()=>('], [t.start, '))'])
        }
      }
    }
  }
  if (!inserts.length) return src
  let from = 0, out = ''
  for (const [at, part] of inserts.sort((a, b) => a[0] - b[0])) {
    out += src.slice(from, at) + part
    from = at
  }
  return out + src.slice(from)
}
