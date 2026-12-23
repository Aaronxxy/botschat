import{r as e}from"./rolldown-runtime-XKyaHtl9.js";import{lt as t,ot as n,st as r}from"./store-DvvV7z8T.js";import{Ct as i,D as a,E as o,J as s,O as c,dt as l,lt as u}from"./index-Cqqvy9KO.js";import{t as ee}from"./copy-Dm8h07WW.js";import{t as te}from"./download-B3QVKsny.js";import{t as ne}from"./x-CAbapA5F.js";import{S as d,f,i as p,v as m,x as h}from"./session-B8FeqcZH.js";import{i as g}from"./format-D7kbvnvH.js";var _={name:`code-xml`,size:24,node:[[`path`,{d:`m18 16 4-4-4-4`,key:`1inbqp`}],[`path`,{d:`m6 8-4 4 4 4`,key:`15zrgr`}],[`path`,{d:`m14.5 4-5 16`,key:`e7oirm`}]],aliases:[`code-2`]};_.node;var v=n(_),y={name:`expand`,size:24,node:[[`path`,{d:`m15 15 6 6`,key:`1s409w`}],[`path`,{d:`m15 9 6-6`,key:`ko1vev`}],[`path`,{d:`M21 16v5h-5`,key:`1ck2sf`}],[`path`,{d:`M21 8V3h-5`,key:`1qoq8a`}],[`path`,{d:`M3 16v5h5`,key:`1t08am`}],[`path`,{d:`m3 21 6-6`,key:`wwnumi`}],[`path`,{d:`M3 8V3h5`,key:`1ln10m`}],[`path`,{d:`M9 9 3 3`,key:`v551iv`}]]};y.node;var b=n(y),x={name:`minimize-2`,size:24,node:[[`path`,{d:`m14 10 7-7`,key:`oa77jy`}],[`path`,{d:`M20 10h-6V4`,key:`mjg0md`}],[`path`,{d:`m3 21 7-7`,key:`tjx5ai`}],[`path`,{d:`M4 14h6v6`,key:`rmj7iw`}]]};x.node;var re=n(x),S=e(t(),1),C=`/* The document is opaque. It has no access to the host stylesheet or fonts. */
:root {
  color-scheme: light dark;
  --font-size-base: 14px;
  --background: #fff;
  --foreground: #242422;
  --card: #fff;
  --card-foreground: var(--foreground);
  --popover: var(--card);
  --popover-foreground: var(--foreground);
  --primary: #262623;
  --primary-foreground: #fff;
  --secondary: #f4f4f1;
  --secondary-foreground: var(--foreground);
  --muted: #f5f5f3;
  --muted-foreground: #696965;
  --accent: #eaeae7;
  --accent-foreground: var(--foreground);
  --destructive: #bd3834;
  --border: #e3e3df;
  --input: #d7d7d2;
  --ring: #5187cb;
  --blue: #2369c0;
  --orange: #c56313;
  --green: #087d65;
  --red: #ca443d;
  --purple: #8058c0;
  --yellow: #ae8300;
  --viz-series-1: var(--blue);
  --viz-series-2: var(--orange);
  --viz-series-3: var(--green);
  --viz-series-4: var(--purple);
  --viz-series-5: var(--red);
  --viz-series-6: var(--yellow);
}
@media (prefers-color-scheme: dark) {
  :root {
    --foreground: #f2f2ef;
    --background: #20201f;
    --card: #282827;
    --primary: #f6f6f4;
    --primary-foreground: #212120;
    --secondary: #343432;
    --muted: #30302f;
    --muted-foreground: #b2b2ac;
    --accent: #40403e;
    --destructive: #ff918b;
    --border: #434341;
    --input: #545450;
    --blue: #76b3ff;
    --orange: #f6a553;
    --green: #56ccaa;
    --red: #ff897d;
    --purple: #bca2fd;
    --yellow: #dfbc4e;
  }
}
*, *::before, *::after { box-sizing: border-box }
html { background: transparent; font: var(--font-size-base)/1.5 system-ui, sans-serif; color: var(--foreground); overflow-wrap: anywhere }
body { margin: 0; display: flow-root; padding: 2px; min-width: 0 }
[hidden] { display: none !important }
svg, img, canvas { max-width: 100% }
h1, h2, h3, p, figure { margin: 0 }
h1, h2, h3 { font-weight: 600; line-height: 1.35; text-wrap: balance }
h1 { font-size: 1.4rem }
h2 { font-size: 1.18rem }
h3 { font-size: 1.04rem }
hr { border: 0; border-top: 1px solid var(--border); margin: 1rem 0 }
a { color: var(--blue) }
input, select, textarea, button { color: inherit; font: inherit; max-width: 100%; min-width: 0; accent-color: var(--primary) }
button, select, label:has(input), input[type=range], .cursor-interaction { cursor: pointer }
:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px }
:disabled, [aria-disabled="true"] { opacity: .55; cursor: not-allowed }
.card { border-radius: 16px; border: 1px solid var(--border); background: var(--card); color: var(--card-foreground); padding: 1rem }
.viz-grid { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(100%, 13rem),1fr)); gap: .8rem }
.viz-row, .viz-controls, .form-check, .nav { display: flex; flex-wrap: wrap; align-items: center; gap: .65rem }
.viz-controls > .form-label { flex: 1 1 min(100%, max(14rem, 46%)) }
.viz-stat { display: grid; gap: .25rem }
.viz-stat-value { font-weight: 550; font-variant-numeric: tabular-nums; font-size: 1.65rem }
.viz-badge { display: inline-flex; background: var(--muted); font-size: .86rem; padding: .18rem .55rem; border-radius: 999px }
.viz-row.viz-legend { gap: .25rem; margin-block: .3rem }
.viz-legend .btn { color:var(--foreground); padding: .3rem .6rem; font-size: .92rem; display:inline-flex; align-items:center; gap:.45rem; text-align:start }
.viz-legend .btn[aria-pressed=true] { background:var(--muted); border-color:transparent; color:var(--foreground) }
.viz-legend .btn[aria-pressed=false] { text-decoration:line-through; color:var(--muted-foreground) }
.viz-legend .btn span { display:inline-block; width:.8em; height:.8em; border-radius:3px; flex:none }
.btn, .nav-link { padding: .45rem .82rem; border-radius: .7rem; background: var(--background); border: 1px solid var(--input); line-height: 1.35; font-weight: 500; color: var(--foreground); text-decoration: none }
.btn:hover, .nav-link:hover { background: var(--secondary) }
.btn-primary, .btn[aria-pressed=true], .btn[aria-selected=true], .btn.is-selected { color: var(--primary-foreground); background: var(--primary); border-color: var(--primary) }
.btn-ghost, .nav-link { background: transparent; border-color: transparent }
.btn-block, .viz-tile { width: 100% }
.nav-pills { padding: 3px; gap: 2px; border-radius: .9rem; background: var(--muted); width: fit-content; max-width: 100% }
.nav-link { color: var(--muted-foreground); font-size: .93rem }
.nav-link.active, .nav-link[aria-selected=true] { background: var(--card); color: var(--foreground); box-shadow: 0 1px 3px #0002 }
.nav-justified { width: 100% }
.nav-justified .nav-link { flex: 1 }
.visualize-controls, dash-filters, dash-date-range, .dashboard-dropdown {
  display: flex; flex-wrap: wrap; min-width: 0; align-items: center; gap: .5rem;
}
.dashboard-dropdown, dash-date-range { max-width: 100%; font-size: .93rem }
dash-tabs[variant=underline] { background: transparent; border-radius: 0; border-bottom: 1px solid var(--border) }
dash-tabs[variant=underline] .active { background: transparent; border-radius: 0; box-shadow: 0 2px 0 var(--primary) }
.viz-tile[aria-pressed=true] { outline: 2px solid var(--ring); outline-offset: 2px }
.form-label { display: grid; min-width: 0; gap: .35rem }
.form-select, .form-control { padding: .48rem .7rem; background: var(--card); border: 1px solid var(--input); border-radius: .65rem }
.form-control-color { padding: .15rem; width: 3rem; height: 2.4rem }
.form-range { margin: 0; width: 100% }
.form-check { gap: .5rem; flex-wrap: nowrap }
.form-check-input { margin: 0; width: 1.12rem; height: 1.12rem; flex: none }
.form-switch .form-check-input { appearance: none; border-radius: 999px; padding: 2px; width: 2.35rem; height: 1.4rem; background: var(--input) }
.form-switch .form-check-input:checked { background: var(--primary) }
.form-switch .form-check-input::before { content: ""; display: block; height: 100%; aspect-ratio: 1; border-radius: 50%; background: var(--card) }
.form-switch .form-check-input:checked::before { margin-left: auto }
.progress { height: .65rem; background: var(--muted); border-radius: 999px; overflow: hidden }
.progress-bar { height: 100%; background: var(--viz-series-1) }
.table-responsive { max-width: 100%; overflow-x: auto }
.table { border-spacing: 0; width: 100%; text-align: start }
.table th, .table td { padding: .65rem; text-align: inherit; border-bottom: 1px solid var(--border); font-variant-numeric: tabular-nums }
.table th { font-weight: 550 }
.table-sm :is(th, td) { padding: .35rem }
.tabular-nums { font-variant-numeric: tabular-nums }
.text-small { font-size: .857rem }
.text-muted { color: var(--muted-foreground) }
.text-destructive { color: var(--destructive) }
.text-end, .table .text-end { text-align: end }
.text-center, .table .text-center { text-align: center }
.text-nowrap { white-space: nowrap }
.sr-only { position: absolute; width: 1px; height: 1px; clip-path: inset(50%); overflow: hidden }
.tooltip { position: fixed; z-index: 100; padding: .4rem .7rem; background: var(--primary); color: var(--primary-foreground); border-radius: .6rem; font-size: .86rem; pointer-events: none; max-width: min(94%, 23rem) }
@media (pointer: coarse) {
  .nav-link, .btn, .form-control, .form-select, .form-check, .form-range { min-height: 44px }
  .form-control, .form-select, input, textarea { font-size: max(16px, 1rem) }
}
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { animation-duration: .01ms !important; animation-iteration-count: 1 !important; transition-duration: .01ms !important; scroll-behavior: auto !important }
}
`,w=`// Runs only inside the inner, opaque srcdoc. The private port is handed off
// before any generated HTML is parsed. No ambient window message is trusted.
;(() => {
  'use strict'
  const { port1, port2 } = new MessageChannel()
  const send = port1.postMessage.bind(port1)
  parent.postMessage('visual-ready', '*', [port2])
  const settings = document.getElementById('visual-settings')
  let state = JSON.parse(settings.textContent)
  settings.remove()
  const dark = matchMedia('(prefers-color-scheme: dark)')
  const globals = () => ({ widgetState: state, theme: dark.matches ? 'dark' : 'light' })
  const announce = () => dispatchEvent(new CustomEvent('openai:set_globals', { detail: { globals: globals() } }))
  const encodedSize = (str) => new TextEncoder().encode(str).length
  let pendingSave
  const flush = () => {
    if (!pendingSave) return
    send({ type: 'state', value: pendingSave })
    pendingSave = null
  }
  const api = Object.freeze({
    get widgetState() { return state },
    get theme() { return globals().theme },
    async setWidgetState(next) {
      const value = JSON.stringify({ modelContent: next?.modelContent ?? null, privateContent: next?.privateContent ?? null })
      if (encodedSize(value) > 16384) throw new RangeError('Widget state exceeds 16 KiB')
      state = JSON.parse(value)
      if (!pendingSave) requestAnimationFrame(flush)
      pendingSave = value
    },
    // A request can only offer a draft. The human reviews and sends it via
    // Pi-Chat's normal composer. No method exposes credentials or chat tools.
    async sendFollowUpMessage({ prompt, title }) {
      if (!navigator.userActivation?.isActive || typeof prompt !== 'string' || !prompt.trim() || prompt.length > 4000) {
        throw new Error('A user action and a short follow-up question are required')
      }
      send({ type: 'draft', prompt: prompt.trim(), title: typeof title === 'string' ? title.slice(0, 250) : '' })
    },
  })
  Object.defineProperty(window, 'openai', { value: api })

  // CSP handles resource and frame requests. Disable non-resource channels
  // and links that could otherwise replace the local view or open a picker.
  for (const name of ['RTCPeerConnection','webkitRTCPeerConnection','mozRTCPeerConnection','WebTransport','BroadcastChannel','PresentationRequest']) {
    if (name in window) Object.defineProperty(window, name, { value: undefined })
  }
  addEventListener('click', (e) => {
    if (e.target.closest?.('a,area,input[type=file]')) e.preventDefault()
  }, true)
  addEventListener('submit', (e) => e.preventDefault(), true)
  addEventListener('pagehide', flush)
  addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && e.isTrusted) send({ type: 'escape' })
  })

  let failed = false, reported = false
  const fail = (kind, message) => {
    if (failed) return
    failed = true
    send({ type: 'error', kind, message: String(message || '').slice(0, 250) })
  }
  addEventListener('error', (e) => {
    if (!(e instanceof ErrorEvent) || failed) return
    // A browser can defer resize notifications to the next paint during
    // rotation or expansion. This is not a failure of the user script.
    if (!e.error && /^ResizeObserver loop (?:limit exceeded|completed with undelivered notifications)/.test(e.message)) return
    // In an opaque WebKit frame the *same* notification can be redacted to
    // "Script error." with no source, position or exception. A real error
    // during inline script evaluation still has document.currentScript.
    // Keep a rendered view alive when the browser cannot tell us the cause.
    const redacted = !e.error && !e.filename && !e.lineno && !e.colno && /^Script error\\.?$/i.test(e.message)
    if (redacted && !document.currentScript) {
      if (!reported) send({ type: 'warning' })
      reported = true
      return
    }
    fail('script', redacted ? '' : e.message)
  })
  addEventListener('unhandledrejection', (e) => fail('script', e.reason?.message))
  addEventListener('securitypolicyviolation', () => fail('blocked'))
  let height, raf
  const measureNow = () => {
    raf = 0
    const next = Math.ceil(document.body.getBoundingClientRect().height)
    if (next !== height) {
      height = next
      send({ type: 'size', height })
    }
  }
  const measure = () => {
    if (!raf) raf = requestAnimationFrame(measureNow)
  }
  // Native buttons and keyboard navigation for the standard tab markup.
  function selectTab(tab, list) {
    for (const button of list.querySelectorAll('[role=tab]')) {
      if (button.closest('[role=tablist]') !== list) continue
      const selected = button === tab
      button.classList.toggle('active', selected)
      button.setAttribute('aria-selected', String(selected))
      button.tabIndex = selected ? 0 : -1
      const id = button.getAttribute('aria-controls')
      const panel = id && document.getElementById(id)
      if (panel?.getAttribute('role') === 'tabpanel') panel.hidden = id !== tab.getAttribute('aria-controls')
    }
  }
  const tabs = (list) => Array.from(list.querySelectorAll('[role=tab]:not(:disabled):not([aria-disabled=true])'))
    .filter((tab) => tab.closest('[role=tablist]') === list)
  addEventListener('click', (e) => {
    const tab = e.target.closest?.('[role=tab]')
    const list = tab?.closest('[role=tablist]')
    if (list && tabs(list).includes(tab)) selectTab(tab, list)
  }, true)
  addEventListener('keydown', (e) => {
    const list = e.target.closest?.('[role=tablist]')
    if (!list || !['ArrowLeft','ArrowRight','Home','End'].includes(e.key)) return
    const all = tabs(list)
    const i = all.indexOf(e.target)
    if (i < 0) return
    e.preventDefault()
    const next = all[e.key === 'Home' ? 0 : e.key === 'End' ? all.length-1 :
      (i + (e.key === 'ArrowLeft' ? -1 : 1) + all.length) % all.length]
    next.focus()
    next.click()
  })

  let tip
  const hide = () => { tip?.remove(); tip = null }
  const show = (e) => {
    const anchor = e.target.closest?.('[data-tooltip]')
    hide()
    if (!anchor?.dataset.tooltip) return
    tip = document.createElement('span')
    tip.className = 'tooltip'
    tip.setAttribute('role', 'tooltip')
    tip.textContent = anchor.dataset.tooltip
    document.body.appendChild(tip)
    const r = anchor.getBoundingClientRect()
    const below = anchor.dataset.tooltipPlacement === 'bottom' || r.top < tip.offsetHeight + 8
    tip.style.left = Math.max(2, Math.min(innerWidth - tip.offsetWidth - 2, r.left + (r.width - tip.offsetWidth)/2)) + 'px'
    tip.style.top = Math.max(2, Math.min(innerHeight - tip.offsetHeight - 2, below ? r.bottom + 5 : r.top - tip.offsetHeight - 5)) + 'px'
  }
  for (const event of ['pointerover', 'focusin', 'pointerdown']) addEventListener(event, show)
  for (const event of ['pointerout', 'focusout', 'scroll']) addEventListener(event, hide, true)


  dark.addEventListener('change', announce)
  document.addEventListener('DOMContentLoaded', () => {
    for (const list of document.querySelectorAll('[role=tablist]')) {
      const all = tabs(list)
      if (all.length) selectTab(all.find(t => t.getAttribute('aria-selected') === 'true') || all[0], list)
    }
    window.lucide?.createIcons({ attrs: { width: 16, height: 16 } })
    const observer = new ResizeObserver(measure)
    observer.observe(document.body)
    // Browsers may suspend animation frames while the host is still sizing
    // this iframe. Initial paint must not depend on a visible document.
    measureNow()
    send({ type: 'ready' })
    setTimeout(() => {
      if (!document.body.innerText.trim() && !document.querySelector('svg,canvas,img,input,button,select,textarea,video') && document.body.offsetHeight < 10) fail(reported ? 'script' : 'blank')
    }, 1500)
  }, { once: true })
})()
`,T=()=>s(()=>import(`./plot.umd.min-CnjvlF-P.js`),[]),E=()=>s(()=>import(`./plot-BTlM8c8R.js`),[]),D=()=>s(()=>import(`./charts-CWFZXW8a.js`),[]),O=()=>s(()=>import(`./d3.min-gARQNSsE.js`),[]),k=()=>s(()=>import(`./lucide.min-fxxmnnnv.js`),[]),A=()=>s(()=>import(`./controls-BihAVtXH.js`),[]),j=e=>`<script>`+e.replace(/<\/script/gi,`<\\/script`)+`
<\/script>`;async function M(e,t){let n=o(t)?t.replaceAll(`<`,`\\u003c`):`null`,r=/\bPlot\s*\.|\bimport\s+\*\s+as\s+Plot\b/.test(e),i=await Promise.all([r||/\bd3\s*\./.test(e)?O():null,r?T():null,r?E():null,/\bPlot\s*\.\s*(?:waterfall|funnel|box|pie|sankey)\b/.test(e)?D():null,/\bdata-lucide\b|\blucide\s*\./.test(e)?k():null,/<dash-(?:filters|date-range|tabs)\b|\/controls\.js/.test(e)?A():null]),a=e.replace(/(<script\b[^>]*>|^|;)[ \t]*import\s+\*\s+as\s+Plot\s+from\s+["']https:\/\/persistent\.oaistatic\.com\/plugins\/visualize\/charts\/\d+\.\d+\.\d+\/plot\.js["'][ \t]*;?/gim,`$1`).replace(/(<script\b[^>]*>|^|;)[ \t]*import\s*["']https:\/\/persistent\.oaistatic\.com\/plugins\/visualize\/charts\/\d+\.\d+\.\d+\/controls\.js["'][ \t]*;?/gim,`$1`);return`<!doctype html><html lang="`+f()+`"><head><meta charset="utf-8"><meta name="referrer" content="no-referrer"><meta name="viewport" content="width=device-width,initial-scale=1"><style>`+C+`</style><script type="application/json" id="visual-settings">`+n+`<\/script>`+i.map(e=>e?j(e.default):``).join(``)+j(w)+`</head><body>`+a+`</body></html>`}async function N(e,t,n){let r=await fetch(`/api/v1/groups/`+encodeURIComponent(e)+`/files/`+t.id+`/content`,{signal:n,credentials:`same-origin`,redirect:`error`,cache:`no-store`});if(!r.ok||!r.body||Number(r.headers.get(`content-length`))>1048576)throw await r.body?.cancel(),Error(`Unavailable`);let i=r.body.getReader(),a=new Uint8Array(t.size),o=0;for(;;){let{value:e,done:n}=await i.read();if(n)break;if(o+e.length>t.size)throw await i.cancel(),Error(`Size mismatch`);a.set(e,o),o+=e.length}if(o!==t.size)throw Error(`Incomplete`);return new TextDecoder(`utf-8`,{fatal:!0}).decode(a)}function P(e,t,n,r){let i=new MessageChannel,a,s=!1,c=window.setTimeout(()=>r.error(m(`交互视图加载超时`)),15e3),l=({data:e})=>{if(!s&&e&&typeof e==`object`)switch(e.type){case`ready`:clearTimeout(c),r.ready();break;case`size`:Number.isFinite(e.height)&&r.height(Math.min(2400,Math.max(44,Math.ceil(e.height))));break;case`state`:o(e.value)&&d.setItem(n,e.value);break;case`draft`:typeof e.prompt==`string`&&e.prompt.trim()&&e.prompt.length<=4e3&&typeof e.title==`string`&&e.title.length<=250&&r.offer({prompt:e.prompt,title:e.title});break;case`escape`:r.escape();break;case`warning`:r.warning();break;case`error`:clearTimeout(c),r.error(e.kind===`blocked`?m(`交互视图包含被禁止的外部资源或操作`):e.kind===`blank`?m(`交互视图没有可显示的内容`):m(`交互脚本运行出错`)+(typeof e.message==`string`&&e.message?` · `+e.message.slice(0,250):``))}};return i.port1.onmessage=e=>{s||a||e.data!==`visual-ready`||e.ports.length!==1||(a=e.ports[0],a.onmessage=l,i.port1.close())},M(t,d.getItem(n)).then(t=>{s||(e.onload=()=>{s||(e.onload=null,e.contentWindow?.postMessage(t,`*`,[i.port2]))},e.src=`/static/visualize.html`)}).catch(()=>{s||r.error(m(`无法加载交互视图`))}),()=>{s=!0,e.onload=null,clearTimeout(c),i.port1.close(),i.port2.close(),a?.close()}}var F=r();function I({label:e,children:t,pressed:n,action:r}){return(0,F.jsx)(`button`,{type:`button`,title:e,"aria-label":e,"aria-pressed":n,onClick:r,className:`grid size-8 place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-accent hover:text-foreground aria-pressed:bg-accent aria-pressed:text-foreground pointer-coarse:size-11 [&_svg]:size-4`,children:t})}function L({message:e,visual:t,meId:n,selecting:r,onReply:o}){let{groupId:s,files:f,seq:_,createdAt:y}=e,x=[`visual`,n,s,_,y,t.marker].join(`:`),C=t.title||m(`交互视图`),w=(0,S.useRef)(null),T=(0,S.useRef)(null),E=(0,S.useRef)(null),[D,O]=(0,S.useState)(!1),[k,A]=(0,S.useState)(()=>h.getItem(c(n))!==`off`),[j,M]=(0,S.useState)(!1),[L,R]=(0,S.useState)(t.html||``),[z,B]=(0,S.useState)(``),[V,H]=(0,S.useState)(null),[ie,ae]=(0,S.useState)(176),[U,oe]=(0,S.useState)(0),[W,se]=(0,S.useState)(!1),[G,K]=(0,S.useState)(!1),[q,J]=(0,S.useState)(null),Y=t.file?a(f,t.file):null,X=Y?.id,Z=Y?.size,Q=(0,S.useCallback)(e=>{let t=w.current,n=T.current;t&&n&&t.matches(`:modal`)!==e&&(n.style.minHeight=e?n.offsetHeight+`px`:``,t.close(),e?t.showModal():t.show(),se(e))},[]);(0,S.useEffect)(()=>{if(D)return;if(!T.current||typeof IntersectionObserver>`u`){O(!0);return}let e=new IntersectionObserver(e=>{e.some(e=>e.isIntersecting)&&O(!0)},{rootMargin:`480px`});return e.observe(T.current),()=>e.disconnect()},[D]),(0,S.useEffect)(()=>{if(!D||L||!k&&!G)return;if(!X||!Z||!t.file){B(m(`交互视图文件缺失、重名或超过 1 MiB`));return}let e=new AbortController,n=setTimeout(()=>e.abort(),15e3),r=!1;return N(s,{id:X,size:Z},e.signal).then(e=>{!r&&e.trim()?R(e):r||B(m(`交互视图没有可显示的内容`))}).catch(()=>{r||B(m(`无法读取这条消息的交互视图文件`))}).finally(()=>clearTimeout(n)),()=>{r=!0,clearTimeout(n),e.abort()}},[D,k,G,L,X,Z,t.file,s,U]),(0,S.useEffect)(()=>{if(D&&k&&L&&!z&&E.current)return P(E.current,L,x,{warning:()=>H(`closed`),ready:()=>M(!0),height:ae,error:B,offer:J,escape:()=>Q(!1)})},[D,k,L,z,U,x,Q]);let $=()=>{d.removeItem(x),K(!1),J(null),M(!1),H(null),B(``),oe(e=>e+1)},ce=m(G?`返回交互视图`:`查看源代码`);return(0,F.jsx)(`div`,{className:`visual-slot`,ref:T,"data-wide":t.mode===`wide`||void 0,inert:r,onFocusCapture:D?void 0:()=>O(!0),onPointerDownCapture:D?void 0:()=>O(!0),children:(0,F.jsxs)(`dialog`,{ref:w,open:!0,"aria-label":C,className:`visual-surface`,onCancel:e=>{e.preventDefault(),Q(!1)},children:[(0,F.jsxs)(`div`,{className:`visual-bar`,children:[(0,F.jsxs)(`span`,{className:`flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground`,children:[(0,F.jsx)(u,{className:`size-3.5 shrink-0`,"aria-hidden":!0}),(0,F.jsx)(`span`,{dir:`auto`,className:`truncate`,title:C,children:C})]}),(0,F.jsxs)(`div`,{className:`flex items-center`,children:[j&&V&&!G&&!z&&(0,F.jsx)(I,{label:m(`查看运行提示`),pressed:V===`open`,action:()=>H(V===`open`?`closed`:`open`),children:(0,F.jsx)(i,{})}),Y&&(G||z)&&(0,F.jsx)(`a`,{href:p(Y.id),download:Y.name,title:Y.name,"aria-label":m(`下载`)+` `+Y.name,className:`grid size-8 place-items-center rounded-lg text-muted-foreground hover:bg-accent pointer-coarse:size-11`,children:(0,F.jsx)(te,{className:`size-4`})}),G&&(0,F.jsx)(I,{label:m(`复制源代码`),action:()=>void g(L),children:(0,F.jsx)(ee,{})}),(L||Y)&&(0,F.jsx)(I,{label:ce,pressed:G,action:()=>K(!G),children:(0,F.jsx)(v,{})}),L&&k&&!G&&(0,F.jsx)(I,{label:m(`重置交互视图`),action:$,children:(0,F.jsx)(l,{})}),(0,F.jsx)(I,{label:m(W?`退出大图`:`展开交互视图`),action:()=>Q(!W),children:W?(0,F.jsx)(re,{}):(0,F.jsx)(b,{})})]})]}),(0,F.jsxs)(`div`,{className:`visual-content`,"aria-busy":k&&!j&&!z,children:[j&&V===`open`&&!G&&!z&&(0,F.jsxs)(`div`,{role:`status`,className:`mb-2 flex items-center gap-2 rounded-xl bg-muted/60 px-3 py-2 text-[13px]`,children:[(0,F.jsx)(`span`,{children:m(`浏览器未提供异常详情。若显示或交互有问题，可以重试。`)}),(0,F.jsx)(`button`,{type:`button`,className:`shrink-0 rounded-lg border bg-card px-3 py-2 hover:bg-accent`,onClick:$,children:m(`重试`)})]}),G&&L&&(0,F.jsx)(`pre`,{className:`visual-source`,dir:`ltr`,children:(0,F.jsx)(`code`,{children:L})}),G&&!L&&!z&&(0,F.jsx)(`div`,{className:`visual-loading`,role:`status`,children:m(`正在加载交互视图…`)}),z&&(!G||!L)&&(0,F.jsxs)(`div`,{role:`alert`,className:`flex min-h-28 flex-wrap items-center justify-center gap-3 rounded-xl bg-muted/60 px-4 py-5 text-[13px]`,children:[(0,F.jsx)(`span`,{className:`min-w-0 wrap-anywhere`,children:z}),(0,F.jsx)(`button`,{className:`shrink-0 rounded-lg border bg-card px-3 py-1.5 hover:bg-accent`,type:`button`,onClick:$,children:m(`重试`)})]}),!G&&!j&&!z&&(0,F.jsx)(`div`,{className:`visual-loading`,role:`status`,children:k?m(`正在加载交互视图…`):(0,F.jsx)(`button`,{className:`rounded-full border bg-card px-4 py-2 text-sm text-foreground hover:bg-accent`,type:`button`,onClick:()=>A(!0),children:m(`运行此视图`)})}),D&&k&&L&&!z&&(0,F.jsx)(`iframe`,{ref:E,className:`visual-frame`,title:C,sandbox:`allow-scripts`,referrerPolicy:`no-referrer`,style:{height:ie},"data-pending":!j||G||void 0,inert:!j||G||r},U),q&&!G&&!z&&(0,F.jsxs)(`div`,{className:`mt-2 grid gap-2 rounded-xl border bg-card p-3 text-[13px]`,role:`region`,"aria-label":m(`追问草稿`),children:[(0,F.jsxs)(`div`,{className:`flex items-center justify-between gap-2 font-medium`,children:[(0,F.jsx)(`span`,{className:`wrap-anywhere`,children:q.title||m(`追问草稿`)}),(0,F.jsx)(I,{label:m(`取消`),action:()=>J(null),children:(0,F.jsx)(ne,{})})]}),(0,F.jsx)(`div`,{dir:`auto`,className:`max-h-44 overflow-auto wrap-anywhere whitespace-pre-wrap`,children:q.prompt}),(0,F.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2`,children:[(0,F.jsx)(`span`,{className:`text-xs text-muted-foreground`,children:m(`未发送。请在输入框确认内容和 @ 对象。`)}),(0,F.jsx)(`button`,{className:`rounded-full bg-primary px-3.5 py-2 text-primary-foreground`,type:`button`,onClick:()=>{Q(!1),o(e,q.prompt)&&J(null)},children:m(`填入输入框`)})]})]})]})]})})}export{L as default};