// Runs only inside the inner, opaque srcdoc. The private port is handed off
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
    const redacted = !e.error && !e.filename && !e.lineno && !e.colno && /^Script error\.?$/i.test(e.message)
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
