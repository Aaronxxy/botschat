// Built as a single IIFE and inserted only into the inner sandbox. No
// generated code, JSX transform or component runs on the chat page.
import { createElement as h, render, Fragment } from 'preact/compat'
import { useState, useEffect, useRef, useMemo, useCallback, useReducer, useId } from 'preact/hooks'
import { transform } from 'sucrase'
import { prepare } from './prepare.js'
import { readValue } from './checks.js'
import { protect } from './issues.jsx'
import * as components from './components.jsx'
import * as controls from './controls.jsx'
import { format, tr } from './shared.js'
import { DonutChart } from './DonutChart.jsx'
import { GeoMap } from './GeoMap.jsx'
import { Table } from './Table.jsx'
import * as charts from './Chart.jsx'
import { useSavedState } from './state.js'

const React = { createElement: h, Fragment, useState, useEffect, useRef, useMemo, useCallback, useReducer, useId }
const api = { ...React, React, h, useSavedState, format, tr, Table, GeoMap, DonutChart, ...components, ...controls, ...charts }
const source = document.getElementById('ui-source')
const input = JSON.parse(source.textContent).trim()
const checked = source.hasAttribute('data-checked')
source.remove()

// Accept a complete component, a component body, or a JSX expression.
// Static imports have no module resolver. The existing CSP blocks remote
// resources and dynamic evaluation. Inline scripts get text, never HTML.
function program(code) {
  const src = code.replace(/^export\s+default\s+(?=function\s+App\b)/m, '')
  if (/^(?:\(\s*)?</.test(src)) return 'function App(){return ' + src + '\n}'
  if (/^\s*(?:function\s+App\s*\(|(?:const|let|var)\s+App\s*=)/m.test(src)) return src
  return 'function App(){\n' + src + '\n}'
}

try {
  protect(api, checked)
  const src = prepare(program(input), api, checked)
  const { code } = transform(src, {
    transforms: ['jsx'], production: true, jsxPragma: '__jsx', jsxFragmentPragma: '__fragment',
  })
  const script = document.createElement('script')
  const names = Object.keys(api).join(',')
  const root = document.getElementById('ui-root')
  window.__pichatUI = { ...api, readValue, mount: App => render(h(App), root) }
  script.textContent = '(()=>{"use strict";const {' + names + ',mount:__mount,readValue:__pcValue,createElement:__jsx,Fragment:__fragment} = window.__pichatUI;\n' +
    'delete window.__pichatUI;\n__mount((()=>{\n' + code + '\nreturn App})())})()'
  document.body.append(script)
  script.remove()
} catch (e) {
  // Surface compiler errors inside the existing source/retry UI. Never
  // attempt to run a rejected component as an HTML fallback.
  dispatchEvent(new ErrorEvent('error', { error: e, message: 'JSX · ' + e.message }))
} finally {
  delete window.__pichatUI
}
