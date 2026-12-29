import { useCallback, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react'
import { CircleAlert, CodeXml, Copy, Download, Expand, Minimize2, RotateCcw, Shapes, X } from 'lucide-react'
import { useStickToBottomContext } from 'use-stick-to-bottom'
import { fileUrl } from '@/lib/api'
import { t } from '@/lib/t'
import { copy } from '@/lib/format'
import { localStore, tabStore } from '@/lib/storage'
import type { Message, MessageVisual } from '@/lib/types'
import { visualAttachment, visualPreference } from '@/lib/visuals'
import { mountFrame, readAttachment, type Draft } from './frame'
import './visual.css'

function onResize(update: () => void) {
  window.addEventListener('resize', update)
  return () => window.removeEventListener('resize', update)
}

// Reserve room for the surrounding conversation and composer. The iframe
// remains scrollable, and expanding it keeps the same document and controls.
const inlineLimit = () => Math.max(180, Math.min(640, Math.floor(window.innerHeight * .62)))

interface Props {
  message: Message
  visual: MessageVisual
  meId: string
  selecting?: boolean
  onReply: (m: Message, draft?: string) => boolean
}

function Tool({ label, children, pressed, action }: {
  label: string; children: ReactNode; pressed?: boolean; action: () => void
}) {
  return <button type="button" title={label} aria-label={label} aria-pressed={pressed} onClick={action}
    className="grid size-8 place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-accent hover:text-foreground aria-pressed:bg-accent aria-pressed:text-foreground pointer-coarse:size-11 [&_svg]:size-4">
    {children}
  </button>
}

export default function Visual({ message, visual, meId, selecting, onReply }: Props) {
  const { groupId, files, seq, createdAt } = message
  const stateKey = ['visual', meId, groupId, seq, createdAt, visual.marker].join(':')
  const title = visual.title || t('交互视图')
  const dialog = useRef<HTMLDialogElement>(null)
  const slot = useRef<HTMLDivElement>(null)
  const frame = useRef<HTMLIFrameElement>(null)
  const { stopScroll } = useStickToBottomContext()
  const [active, setActive] = useState(false)
  const [allowed, setAllowed] = useState(() => localStore.getItem(visualPreference(meId)) !== 'off')
  const [ready, setReady] = useState(false)
  const jsx = visual.jsx !== undefined
  const [html, setHtml] = useState(visual.jsx ?? visual.html ?? '')
  const [original, setOriginal] = useState(false)
  const sourceText = original && visual.originalJsx ? visual.originalJsx : html
  const recovered = useRef(false)
  const [error, setError] = useState('')
  // Retry a transient load once on this device. Preserve saved controls.
  // Script failures, unavailable files and blocked resources remain final.
  const fail = useCallback((reason: string, transient = false) => {
    if (transient && !recovered.current) {
      recovered.current = true
      setGeneration(n => n + 1)
      return
    }
    setDraft(null)
    setError(reason)
  }, [])
  const [warning, setWarning] = useState<'closed' | 'open' | null>(null)
  const [height, setHeight] = useState(176)
  const [generation, setGeneration] = useState(0)
  const [expanded, setExpanded] = useState(false)
  const limit = useSyncExternalStore(onResize, inlineLimit)
  const constrained = !expanded && height > limit
  const [source, setSource] = useState(false)
  const [draft, setDraft] = useState<Draft | null>(null)
  const file = visual.file ? visualAttachment(files, visual.file) : null
  const fileId = file?.id
  const fileSize = file?.size

  // Promote the existing document into the top layer, without moving the
  // iframe between DOM parents or discarding its in-memory controls.
  const expand = useCallback((yes: boolean) => {
    const el = dialog.current
    const container = slot.current
    if (!el || !container || el.matches(':modal') === yes) return
    if (yes) container.style.minHeight = container.offsetHeight + 'px'
    el.close()
    if (yes) el.showModal()
    else el.show()
    setExpanded(yes)
  }, [])

  // Keep the inline space through close()/show() and the first render
  // back in the message. Otherwise the chat briefly shrinks to the empty
  // slot. Opening details in the modal can also increase the inline height
  // and move the toolbar under the pointer as the chat follows the bottom.
  useLayoutEffect(() => {
    const container = slot.current
    if (expanded || !container?.style.minHeight) return
    const reserved = parseFloat(container.style.minHeight)
    container.style.minHeight = ''
    if (container.offsetHeight > reserved + 1) stopScroll()
  }, [expanded, stopScroll])

  useEffect(() => {
    if (active) return
    if (!slot.current || typeof IntersectionObserver === 'undefined') { setActive(true); return }
    const observer = new IntersectionObserver(entries => {
      // A resize followed by a scroll can queue both hidden and visible
      // records before a single callback. Do not lose the visible record.
      if (entries.some(entry => entry.isIntersecting)) setActive(true)
    }, { rootMargin: '480px' })
    observer.observe(slot.current)
    return () => observer.disconnect()
  }, [active])
  useEffect(() => {
    if (!active || html || (!allowed && !source)) return
    if (!fileId || !fileSize || !visual.file) { setError(t('交互视图文件缺失、重名或超过 1 MiB')); return }
    const abort = new AbortController()
    const timeout = setTimeout(() => abort.abort(), 15000)
    let disposed = false
    readAttachment(groupId, { id: fileId, size: fileSize }, abort.signal)
      .then(text => {
        if (!disposed && text.trim()) setHtml(text)
        else if (!disposed) setError(t('交互视图没有可显示的内容'))
      })
      .catch(() => { if (!disposed) fail(t('无法读取这条消息的交互视图文件'), abort.signal.aborted) })
      .finally(() => clearTimeout(timeout))
    return () => { disposed = true; clearTimeout(timeout); abort.abort() }
  }, [active, allowed, source, html, fileId, fileSize, visual.file, groupId, generation, fail])
  useEffect(() => {
    if (!active || !allowed || !html || error || !frame.current) return
    const el = frame.current
    return mountFrame(el, html, stateKey, {
      jsx, checked: visual.checked,
      warning: () => setWarning('closed'),
      ready: () => setReady(true), offer: setDraft, escape: () => expand(false),
      error: fail,
      height: next => {
        // Expanding a filter or an evidence row should not scroll the
        // clicked control out from under the user's finger.
        if (document.activeElement === el && !el.hasAttribute('data-pending') &&
          !dialog.current?.matches(':modal') && Math.min(inlineLimit(), next) > el.clientHeight) stopScroll()
        setHeight(next)
      },
    })
  }, [active, allowed, html, jsx, visual.checked, error, generation, stateKey, expand, stopScroll, fail])

  const restart = () => {
    recovered.current = false
    tabStore.removeItem(stateKey)
    setSource(false)
    setDraft(null)
    setReady(false)
    setWarning(null)
    setError('')
    setGeneration(n => n + 1)
  }
  const label = source ? t('返回交互视图') : t('查看源代码')
  return (
    <div className="visual-slot" ref={slot} data-wide={visual.mode === 'wide' || undefined} inert={selecting}
      onFocusCapture={active ? undefined : () => setActive(true)}
      onPointerDownCapture={active ? undefined : () => setActive(true)}>
      <dialog ref={dialog} open aria-label={title} data-expanded={expanded || undefined} className="visual-surface"
        onCancel={e => { e.preventDefault(); expand(false) }}>
        <div className="visual-bar">
          <span className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
            <Shapes className="size-3.5 shrink-0" aria-hidden />
            <span dir="auto" className="truncate" title={title}>{title}</span>
          </span>
          <div className="flex items-center">
            {ready && warning && !source && !error && (
              <Tool label={t('查看运行提示')} pressed={warning === 'open'} action={() => setWarning(warning === 'open' ? 'closed' : 'open')}>
                <CircleAlert />
              </Tool>
            )}
            {file && (source || error) && (
              <a href={fileUrl(file.id)} download={file.name} title={file.name} aria-label={t('下载') + ' ' + file.name}
                className="grid size-8 place-items-center rounded-lg text-muted-foreground hover:bg-accent pointer-coarse:size-11"><Download className="size-4" /></a>
            )}
            {source && <Tool label={t('复制源代码')} action={() => void copy(sourceText)}><Copy /></Tool>}
            {(html || file) && <Tool label={label} pressed={source} action={() => setSource(!source)}><CodeXml /></Tool>}
            {html && allowed && !source && <Tool label={t('重置交互视图')} action={restart}><RotateCcw /></Tool>}
            <Tool label={expanded ? t('退出大图') : t('展开交互视图')} action={() => expand(!expanded)}>
              {expanded ? <Minimize2 /> : <Expand />}
            </Tool>
          </div>
        </div>
        <div className="visual-content" aria-busy={allowed && !ready && !error}>
          {ready && warning === 'open' && !source && !error && (
            <div role="status" className="mb-2 flex items-center gap-2 rounded-xl bg-muted/60 px-3 py-2 text-[13px]">
              <span>{t('浏览器未提供异常详情。若显示或交互有问题，可以重试。')}</span>
              <button type="button" className="shrink-0 rounded-lg border bg-card px-3 py-2 hover:bg-accent" onClick={restart}>{t('重试')}</button>
            </div>
          )}
          {source && html && <>
            {visual.originalJsx && <div className="mb-2 flex flex-wrap items-center justify-between gap-1 text-xs text-muted-foreground">
              <span>{original ? t('修复前的源码') : t('已自动修复显示问题')}</span>
              <button type="button" className="min-h-8 rounded-lg border bg-card px-2 text-foreground hover:bg-accent"
                onClick={() => setOriginal(x => !x)}>{original ? t('查看修复后的源码') : t('查看原始源码')}</button>
            </div>}
            <pre className="visual-source" dir="ltr"><code>{sourceText}</code></pre>
          </>}
          {source && !html && !error && <div className="visual-loading" role="status">{t('正在加载交互视图…')}</div>}
          {error && (!source || !html) && (
            <div role="alert" className="flex min-h-28 flex-wrap items-center justify-center gap-3 rounded-xl bg-muted/60 px-4 py-5 text-[13px]">
              <span className="min-w-0 wrap-anywhere">{error}</span>
              {html && <button className="shrink-0 rounded-lg border bg-card px-3 py-1.5 hover:bg-accent" type="button"
                onClick={() => setDraft({
                  title: t('修复交互视图'),
                  prompt: visual.marker + ' ' + t('请修复这条消息中无法正常显示的交互视图，保留原始数据、结论和限制。'),
                })}>{t('请 Agent 修复')}</button>}
              <button className="shrink-0 rounded-lg border bg-card px-3 py-1.5 hover:bg-accent" type="button" onClick={restart}>{t('重试')}</button>
            </div>
          )}
          {!source && !ready && !error && (
            <div className="visual-loading" role="status" style={{ minHeight: Math.max(176, Math.min(height, limit)) }}>
              {allowed ? t('正在加载交互视图…') :
                <button className="rounded-full border bg-card px-4 py-2 text-sm text-foreground hover:bg-accent" type="button" onClick={() => setAllowed(true)}>{t('运行此视图')}</button>}
            </div>
          )}
          {active && allowed && html && !error && (
            <iframe key={generation} ref={frame} className="visual-frame" title={title} sandbox="allow-scripts" referrerPolicy="no-referrer"
              style={{ height: constrained ? limit : height }} data-pending={(!ready || source) || undefined} inert={!ready || source || selecting} />
          )}
          {constrained && ready && !source && !error && (
            <button type="button" className="mt-1 flex min-h-9 w-full items-center justify-center gap-1.5 rounded-lg text-[13px] font-medium text-muted-foreground hover:bg-accent hover:text-foreground pointer-coarse:min-h-11"
              onClick={() => expand(true)}>
              <Expand className="size-3.5" aria-hidden />{t('展开完整视图')}
            </button>
          )}
          {draft && !source && (
            <div className="mt-2 grid gap-2 rounded-xl border bg-card p-3 text-[13px]" role="region" aria-label={t('追问草稿')}>
              <div className="flex items-center justify-between gap-2 font-medium">
                <span className="wrap-anywhere">{draft.title || t('追问草稿')}</span>
                <Tool label={t('取消')} action={() => setDraft(null)}><X /></Tool>
              </div>
              <div dir="auto" className="max-h-44 overflow-auto wrap-anywhere whitespace-pre-wrap">{draft.prompt}</div>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs text-muted-foreground">{t('未发送。请在输入框确认内容和 @ 对象。')}</span>
                <button className="rounded-full bg-primary px-3.5 py-2 text-primary-foreground" type="button" onClick={() => {
                  expand(false)
                  if (onReply(message, draft.prompt)) setDraft(null)
                }}>{t('填入输入框')}</button>
              </div>
            </div>
          )}
        </div>
      </dialog>
    </div>
  )
}
