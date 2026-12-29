import { previewRoute, prose, outgoingText } from '@/lib/addressing'
import { MAX_ORIGINAL_SIZE, uploadOriginal } from '@/lib/project-files'
import { draftKey, tabStore, readDraft, writeDraft } from '@/lib/storage'
import { forwardRef, useCallback, useEffect, useImperativeHandle, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { AtSign, ChevronDown, ImageIcon, Mic, Paperclip, Shapes, Network, Square, X } from 'lucide-react'
import { PromptInput } from '@/components/agents/prompt-input'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/motion/dropdown-menu'
import { AttachmentUpload, type AttachmentUploadItem } from '@/components/motion/attachment-upload'
import { AgentTag, PrincipalAvatar } from '@/components/pichat/avatar'
import { AgentStateChip } from '@/components/pichat/agent-state'
import { RoleBadge } from '@/components/pichat/role-badge'
import { ProfileTrigger } from '@/components/pichat/profile-card'
import { Button } from '@/components/ui/button'
import { Command, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverAnchor, PopoverContent } from '@/components/ui/popover'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { api, errorText } from '@/lib/api'
import { randId } from '@/lib/format'
import { VISUAL_REQUEST } from '@/lib/visuals'
import { requestLead } from '@/lib/swarm'
import { agentStateOf, terminalModeOf, notify } from '@/lib/store'
import type { FileRef, Group, Member, Message } from '@/lib/types'
import { cn } from '@/lib/utils'
import { t, tp } from '@/lib/t'
import { speechSupported, useSpeech } from '@/lib/hooks/use-speech'
import { isCoarse, MAX_FILE_SIZE, MAX_FILES, memberName, snippet } from './util'

export interface Outgoing {
  text: string
  mentions: string[]
  expectedAgents: string[]
  visualTarget?: string
  replyTo?: number
  files: FileRef[]
}

export interface ComposerHandle {
  addFiles: (files: File[]) => void
  focus: () => void
  offerDraft: (prompt: string) => boolean
}

interface ComposerProps {
  gid: string
  info: Group
  meId: string
  reply: Message | null
  missingReply?: boolean
  onClearReply: () => void
  onSend: (o: Outgoing) => void
  onShowMembers: () => void
  workingIds: Set<string>
}

type Candidate = { id: string; nick: string; all?: boolean; visual?: boolean; swarm?: boolean; member?: Member }
type Pop = { q: string; start: number }

type ComposerDraft = {
  picked?: [string, string][]
  target?: string
  attachments?: { name: string; size?: number; file?: FileRef }[]
}

export const Composer = forwardRef<ComposerHandle, ComposerProps>(function Composer(
  { gid, info, meId, reply, missingReply, onClearReply, onSend, onShowMembers, workingIds },
  ref,
) {
  const key = draftKey(meId, gid)
  const [draft] = useState(() => readDraft<ComposerDraft>(key + ':context', {}))
  const [visualTo, setVisualTo] = useState(draft.target ?? '')
  const [text, setText] = useState(() => tabStore.getItem(key) || '')
  const visualKey = key + ':visualize'
  const [visualize, setVisualize] = useState(() => tabStore.getItem(visualKey) === '1')
  const swarmKey = key + ':swarm'
  const [swarm, setSwarm] = useState(() => tabStore.getItem(swarmKey) || '')
  const leads = useMemo(() => info.members.filter(m => info.swarmLeads?.includes(m.id)), [info.members, info.swarmLeads])
  const chooseSwarm = () => {
    setSwarm(requestLead(leads, prose(text), reply?.author?.id))
  }
  useEffect(() => {
    if (swarm) tabStore.setItem(swarmKey, swarm)
    else tabStore.removeItem(swarmKey)
  }, [swarmKey, swarm])
  const hasAgent = info.members.some(m => m.kind === 'agent')
  const [items, setItems] = useState<AttachmentUploadItem[]>(() =>
    (draft.attachments ?? []).map((x, i) => ({
      id: 'draft-' + i,
      name: x.name,
      kind: 'file',
      size: x.size,
      status: x.file ? 'idle' : 'failed',
      retryable: false,
      error: x.file ? undefined : t('文件未上传完，请删除后重新选择'),
    })),
  )
  const uploaded = useRef(
    new Map<string, FileRef>((draft.attachments ?? []).flatMap((x, i) => (x.file ? [['draft-' + i, x.file] as const] : []))),
  )
  const aborts = useRef(new Map<string, AbortController>())
  const [pop, setPop] = useState<Pop | null>(null)
  const [sel, setSel] = useState('')
  const ta = useRef<HTMLTextAreaElement>(null)
  const fileIn = useRef<HTMLInputElement>(null)
  const imageIn = useRef<HTMLInputElement>(null)
  const picked = useRef(new Map<string, string>(draft.picked))
  const coarse = useMemo(isCoarse, [])
  // Room for the @ list between the top of the visible viewport and the composer: on phones the
  // keyboard shrinks the visual viewport, so a fixed max-height would hide most of the list.
  const anchorRef = useRef<HTMLDivElement>(null)
  const [listRoom, setListRoom] = useState(288)
  useEffect(() => {
    if (!pop) return
    const vv = window.visualViewport
    const measure = () => {
      const top = anchorRef.current?.getBoundingClientRect().top ?? 0
      const viewTop = vv ? vv.offsetTop : 0
      setListRoom(Math.max(120, Math.min(288, Math.floor(top - viewTop - 56))))
    }
    measure()
    vv?.addEventListener('resize', measure)
    vv?.addEventListener('scroll', measure)
    window.addEventListener('resize', measure)
    return () => {
      vv?.removeEventListener('resize', measure)
      vv?.removeEventListener('scroll', measure)
      window.removeEventListener('resize', measure)
    }
  }, [pop])

  useEffect(() => {
    if (text) tabStore.setItem(key, text)
    else tabStore.removeItem(key)
  }, [key, text])
  useEffect(() => {
    if (visualize) tabStore.setItem(visualKey, '1')
    else tabStore.removeItem(visualKey)
  }, [visualKey, visualize])

  useEffect(() => {
    if (!visualize && visualTo) setVisualTo('')
    const entries = [...picked.current].filter(([nick]) => text.includes('@' + nick))
    writeDraft(
      key + ':context',
      entries.length || items.length || (visualize && visualTo)
        ? {
            picked: entries,
            target: visualize ? visualTo : undefined,
            attachments: items.map(it => ({ name: it.name, size: it.size, file: uploaded.current.get(it.id) })),
          }
        : null,
    )
  }, [items, key, text, visualize, visualTo])

  const itemsRef = useRef(items)
  itemsRef.current = items
  useEffect(
    () => () => {
      for (const it of itemsRef.current) if (it.previewUrl) URL.revokeObjectURL(it.previewUrl)
      for (const ac of aborts.current.values()) ac.abort()
      aborts.current.clear()
    },
    [],
  )

  // ---- attachments ----

  const uploadOne = useCallback(async (id: string, file: File) => {
    aborts.current.get(id)?.abort()
    const ac = new AbortController()
    aborts.current.set(id, ac)
    setItems((xs) => xs.map((x) => (x.id === id ? { ...x, status: 'uploading', error: undefined } : x)))
    try {
      let f: FileRef
      if (file.size > MAX_FILE_SIZE) {
        const fileId = await uploadOriginal(file, gid, ac.signal, () => {})
        f = { id: fileId, size: file.size, mime: file.type, name: file.name }
      } else {
        const fd = new FormData()
        fd.append('file', file)
        f = (await api<{ file: FileRef }>('POST', '/files', fd, { signal: ac.signal })).file
      }
      if (ac.signal.aborted) return
      aborts.current.delete(id)
      uploaded.current.set(id, f)
      setItems((xs) => xs.map((x) => (x.id === id ? { ...x, status: 'complete' } : x)))
      setTimeout(() => setItems((xs) => xs.map((x) => (x.id === id && x.status === 'complete' ? { ...x, status: 'idle' } : x))), 1000)
    } catch (e) {
      // Removed by the user (or superseded by a retry): the chip is gone, nothing to report.
      if (ac.signal.aborted) return
      aborts.current.delete(id)
      setItems((xs) => xs.map((x) => (x.id === id ? { ...x, status: 'failed', error: errorText(e) } : x)))
    }
  }, [gid])

  const addFiles = useCallback(
    (files: File[]) => {
      const room = Math.max(0, MAX_FILES - itemsRef.current.length)
      const added: AttachmentUploadItem[] = []
      for (const file of files) {
        const invalid = !file.size || file.size > MAX_ORIGINAL_SIZE
        if (invalid || added.length >= room) {
          added.push({
            id: randId(), name: file.name, size: file.size, kind: 'file', status: 'failed',
            file: invalid ? undefined : file,
            retryable: !invalid,
            error: invalid ? t('文件不能为空，单个原件最大 256 MB') : tp('一条消息最多 {n} 个附件', MAX_FILES),
          })
          continue
        }
        const image = file.type.startsWith('image/')
        added.push({
          id: randId(),
          name: file.name || t('图片.png'),
          kind: image ? 'image' : 'file',
          size: file.size,
          previewUrl: image ? URL.createObjectURL(file) : undefined,
          status: 'uploading',
          file,
        })
      }
      if (!added.length) return
      setItems((xs) => [...xs, ...added])
      for (const it of added) if (it.status === 'uploading') uploadOne(it.id, it.file!)
    },
    [uploadOne],
  )

  const onItemsChange = (next: AttachmentUploadItem[]) => {
    const keep = new Set(next.map((x) => x.id))
    for (const it of items)
      if (!keep.has(it.id)) {
        aborts.current.get(it.id)?.abort()
        aborts.current.delete(it.id)
        uploaded.current.delete(it.id)
        if (it.previewUrl) URL.revokeObjectURL(it.previewUrl)
      }
    setItems(next)
  }

  useImperativeHandle(ref, () => ({
    addFiles,
    focus: () => ta.current?.focus(),
    offerDraft: prompt => {
      const el = ta.current
      if (!el || el.value || itemsRef.current.length || reply || visualize || swarm) {
        notify(t('请先处理输入框中的草稿、回复或附件'))
        return false
      }
      el.value = prompt
      setText(prompt)
      setPop(null)
      return true
    },
  }), [addFiles, reply, visualize, swarm])

  // ---- @ mentions ----

  const canAll = info.kind === 'group' && (info.myRole === 'owner' || info.myRole === 'admin')
  const candidates = useMemo<Candidate[]>(() => {
    if (!pop) return []
    const q = pop.q.toLowerCase()
    const list: Candidate[] = info.members
      .filter((m) => m.id !== meId && ((m.nick || '').toLowerCase().includes(q) || (m.displayName || '').toLowerCase().includes(q)))
      .map((m) => ({ id: m.id, nick: m.nick || m.displayName, member: m }))
    if (canAll && 'all'.startsWith(q)) list.unshift({ id: '*all', nick: 'all', all: true })
    // Keep real people and agents selectable even if their name is Visualize.
    if (hasAgent && !visualize && ('visualize'.startsWith(q) || t('交互视图').toLowerCase().includes(q))) {
      list.push({ id: '*visualize', nick: 'Visualize', visual: true })
    }
    if (leads.length && !swarm && ('swarm'.startsWith(q) || t('多智能体协作').includes(q))) list.push({ id: '*swarm', nick: 'Swarm', swarm: true })
    // All matches: the list scrolls (its height follows the room above the keyboard).
    return list.slice(0, 100)
  }, [pop, info.members, meId, canAll, hasAgent, visualize, leads, swarm])

  useEffect(() => {
    if (candidates.length && !candidates.some((c) => c.id === sel)) setSel(candidates[0].id)
  }, [candidates, sel])

  const detect = (el: HTMLTextAreaElement) => {
    const before = el.value.slice(0, el.selectionStart)
    // @ after start, whitespace or any non-ASCII-word char ("请@"), but not inside an email like a@b.
    const mt = /(?:^|[^A-Za-z0-9_.])@([^\s@]{0,32})$/.exec(before)
    setPop(mt ? { q: mt[1], start: el.selectionStart - mt[1].length - 1 } : null)
  }

  const pick = (c: Candidate) => {
    const el = ta.current
    if (!el || !pop) return
    const end = el.selectionStart
    const ins = c.visual || c.swarm ? '' : `@${c.nick} `
    const v = el.value.slice(0, pop.start) + ins + el.value.slice(end)
    if (c.visual) setVisualize(true)
    else if (c.swarm) chooseSwarm()
    else if (!c.all) picked.current.set(c.nick, c.id)
    // Update the DOM synchronously so keys typed right after picking land after the mention.
    el.value = v
    el.focus()
    el.setSelectionRange(pop.start + ins.length, pop.start + ins.length)
    setText(v)
    setPop(null)
  }

  const insertAt = () => {
    const el = ta.current
    if (!el) return
    const s = el.selectionStart
    const lead = s > 0 && !/\s/.test(el.value[s - 1]) ? ' @' : '@'
    const v = el.value.slice(0, s) + lead + el.value.slice(el.selectionEnd)
    el.value = v
    el.focus()
    el.setSelectionRange(s + lead.length, s + lead.length)
    setText(v)
    detect(el)
  }

  /** Insert "@nick " at the caret, e.g. from the agent chip. */
  const mention = (m: Member) => {
    const el = ta.current
    if (!el) return
    const nick = memberName(m)
    const s = el.selectionStart
    const lead = s > 0 && !/\s/.test(el.value[s - 1]) ? ' ' : ''
    const ins = `${lead}@${nick} `
    const v = el.value.slice(0, s) + ins + el.value.slice(el.selectionEnd)
    picked.current.set(nick, m.id)
    el.value = v
    el.focus()
    el.setSelectionRange(s + ins.length, s + ins.length)
    setText(v)
  }

  const canSpeak = useMemo(speechSupported, [])
  const speech = useSpeech(
    (heard) => {
      const el = ta.current
      const add = heard.trim()
      if (!add) return
      const v = el ? el.value : text
      const s = el ? el.selectionStart : v.length
      const e = el ? el.selectionEnd : v.length
      const ins = (s > 0 && !/\s$/.test(v.slice(0, s)) && /^[A-Za-z0-9]/.test(add) ? ' ' : '') + add
      const nv = v.slice(0, s) + ins + v.slice(e)
      if (el) {
        el.value = nv
        el.setSelectionRange(s + ins.length, s + ins.length)
      }
      setText(nv)
    },
    (msg) => notify(msg, 5000),
  )

  // ---- send ----

  const body = outgoingText(text)
  const route = useMemo(
    () => previewRoute(info, meId, body, reply?.author?.id, swarm, visualize ? visualTo : undefined),
    [info, meId, body, reply, swarm, visualize, visualTo],
  )
  const uploading = items.some((x) => x.status === 'uploading')
  const ready = items.filter((x) => uploaded.current.has(x.id))
  const failed = items.filter((x) => x.status === 'failed').length
  // Failed chips keep the button enabled so a click explains why nothing was sent.
  const canSend = !!text.trim() || ready.length > 0 || failed > 0

  const send = () => {
    if (missingReply) return void notify(t('无法核对原消息，请检查后再发或取消回复'))
    if (uploading) {
      notify(t('附件上传中'))
      return
    }
    if (items.length > MAX_FILES) return void notify(tp('一条消息最多 {n} 个附件', MAX_FILES))
    if (failed || ready.length !== items.length) {
      const missing = items.find(it => it.status === 'failed' && it.retryable === false)
      notify(missing?.error || tp('有 {n} 个附件上传失败：删除或重试后再发送', failed))
      return
    }
    if (!body && !ready.length) return
    for (const [nick, id] of picked.current) {
      if (prose(body).includes('@' + nick) && !info.members.some(m => m.id === id && memberName(m) === nick))
        return void notify(t('成员有变化，请重新点名'))
    }
    if (visualize && (!route.addressed.length || !hasAgent)) return void notify(t('请先选择处理交互视图的成员'))
    const mentions = [...route.ids].filter(id => id !== meId)
    let request = body
    if (swarm) {
      const target = leads.find(m => m.id === swarm)
      if (!target) return void notify(t('请选择本次协作的主管'))
      if (mentions.some(id => id !== swarm) || (reply?.author?.kind === 'agent' && reply.author.id !== swarm) || route.all) {
        return void notify(t('请只点名一名主管，由主管统一派工'))
      }
      const tag = '@' + (target.nick || target.displayName)
      if (info.kind === 'group' && !route.ids.has(swarm))
        request = tag + (/^(?:\s*>|    | {0,3}\t|\s*```|\s*~~~)/.test(body) ? '\n' : ' ') + body
      if (!mentions.includes(swarm)) mentions.push(swarm)
      request = '[Swarm] ' + request
    }
    if (visualize && hasAgent) request = (VISUAL_REQUEST + ' ' + request).trimEnd()
    onSend({
      text: request,
      mentions,
      visualTarget: route.target?.id,
      expectedAgents: route.addressed.map(m => m.id),
      replyTo: reply?.seq,
      files: ready.map(x => uploaded.current.get(x.id)!),
    })
    for (const it of items) if (it.previewUrl) URL.revokeObjectURL(it.previewUrl)
    uploaded.current.clear()
    picked.current.clear()
    setItems([])
    setText('')
    setVisualize(false)
    setSwarm('')
    setPop(null)
    onClearReply()
  }

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (pop && candidates.length) {
      const i = Math.max(0, candidates.findIndex((c) => c.id === sel))
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        const n = candidates.length
        setSel(candidates[(i + (e.key === 'ArrowDown' ? 1 : n - 1)) % n].id)
        return
      }
      if ((e.key === 'Enter' && !e.nativeEvent.isComposing) || e.key === 'Tab') {
        e.preventDefault()
        pick(candidates[i])
        return
      }
      if (e.key === 'Escape') {
        e.preventDefault()
        setPop(null)
        return
      }
    }
    if (e.key === 'Escape' && reply) onClearReply()
    if (e.key === 'Backspace' && !text && !e.nativeEvent.isComposing) {
      if (swarm) setSwarm('')
      else setVisualize(false)
    }
  }

  const agents = info.members.filter((m) => m.kind === 'agent')
  const online = agents.filter((m) => m.online).length

  // The author's name is bold, so the reply line is split around it.
  const replyTo = t('回复 {name}：', { name: '\u0000' }).split('\u0000')
  const header = (
    <>
      {swarm && (
        <div className="mx-1 mb-1 flex items-center gap-2 text-xs">
          <span className="flex min-w-0 items-center gap-1 rounded-full bg-mention-me-light pl-2 text-mention-me">
            <Network className="size-3.5 shrink-0" /> Swarm
            <select aria-label={t('协作主管')} className="max-w-36 min-w-0 bg-transparent py-1" value={leads.some(m => m.id === swarm) ? swarm : '*'} onChange={e => setSwarm(e.target.value)}>
              <option value="*" disabled>{t('选择主管')}</option>
              {leads.map(m => <option key={m.id} value={m.id}>{m.nick || m.displayName}</option>)}
            </select>
            <Button type="button" variant="ghost" size="icon-xs" aria-label={t('移除协作请求')} onClick={() => setSwarm('')}><X /></Button>
          </span>
        </div>
      )}
      {visualize && (
        <div className="mx-1 mb-1 flex items-center gap-2 text-xs">
          <span className="flex shrink-0 items-center gap-1 rounded-full bg-mention-me-light pl-2 text-mention-me">
            <Shapes className="size-3.5" aria-hidden />
            Visualize
            <Button type="button" variant="ghost" size="icon-xs" aria-label={t('移除交互视图请求')} onClick={() => setVisualize(false)}><X /></Button>
          </span>
          {route.choose && (route.eligible.length ?
            <select className="min-w-0 max-w-44 truncate bg-transparent py-1" aria-label={t('交给谁处理')} value={route.target?.id ?? ''} onChange={e=>setVisualTo(e.target.value)}>
              <option disabled value="">{t('选择处理人')}</option>
              {route.eligible.map(m=><option key={m.id} value={m.id}>{memberName(m)}{m.online ? '' : t('（离线）')}</option>)}
            </select> : <button type="button" className="truncate" onClick={insertAt}>{t('选择要回答的 @agent')}</button>)}
        </div>
      )}
      {info.kind==='group' && !route.choose && !swarm && !!(text.trim() || ready.length) && !pop && (
        <div className="mx-1 mb-1 truncate text-[12px] text-muted-foreground">
          {route.unknown ? t('有 @ 没有匹配到成员') + ' · ' : ''}
          {route.notify.length===0 ? t('仅发到群') : route.notify.length===1
            ? t('通知 {name}',{name:memberName(route.notify[0])}) + (route.notify[0].kind==='agent' && !route.notify[0].online ? t('（离线）') : '')
            : tp('通知 {n} 位成员',route.notify.length)}
        </div>
      )}
      {speech.listening && (
        <div className="mx-1 mb-1 flex items-center gap-2 rounded-control bg-destructive/5 py-1 pr-1 pl-2.5 text-[12.5px] text-muted-foreground animate-fade-up" aria-live="polite">
          <span className="size-1.5 shrink-0 rounded-full bg-destructive motion-safe:animate-pulse" />
          <span className="min-w-0 truncate">{speech.interim || t('正在听…说完点停止，文字会填进输入框')}</span>
        </div>
      )}
      {missingReply ? <div className="mx-1 flex items-center gap-1 text-xs text-destructive">
        {t('无法核对原消息，请检查后再发或取消回复')}
        <Button type="button" variant="ghost" size="icon-xs" aria-label={t('取消回复')} onClick={onClearReply}><X /></Button>
      </div> : reply && (
        <div className="mx-1 mb-1 flex items-center gap-2 rounded-control bg-accent/70 py-1 pr-1 pl-2.5 text-[12.5px] text-muted-foreground animate-fade-up">
          <span className="min-w-0 flex-1 truncate">
            {replyTo[0]}
            <b className="font-medium text-body">{reply.author?.name}</b>
            {replyTo[1]}
            {snippet(reply)}
          </span>
          <Button type="button" variant="ghost" size="icon-xs" aria-label={t('取消回复')} onClick={onClearReply}>
            <X />
          </Button>
        </div>
      )}
      {items.length > 0 && (
        <AttachmentUpload
          dropzone={false}
          value={items}
          onValueChange={onItemsChange}
          onRetry={items.length > MAX_FILES ? undefined : it => {
            if (it.file) uploadOne(it.id, it.file)
          }}
          maxFiles={MAX_FILES}
          maxFileSize={MAX_ORIGINAL_SIZE}
          className="mb-1 max-h-48 overflow-y-auto px-1"
          classNames={{ row: 'min-h-11 rounded-control bg-accent/60 p-0.5 [&>div]:rounded-[6px] [&>div]:bg-card' }}
        />
      )}
    </>
  )

  return (
    // Same symmetric scrollbar gutter as the message list, so both columns line up.
    <div className="shrink-0 overflow-y-hidden [scrollbar-gutter:stable_both-edges]">
    <div className="chat-column px-3 pb-3 min-[900px]:px-4 min-[900px]:pb-4">
      <input type="file" multiple hidden ref={fileIn} onChange={(e) => (addFiles([...(e.target.files ?? [])]), (e.target.value = ''))} />
      <input
        type="file"
        accept="image/*"
        multiple
        hidden
        ref={imageIn}
        onChange={(e) => (addFiles([...(e.target.files ?? [])]), (e.target.value = ''))}
      />
      <Popover open={!!pop && candidates.length > 0} onOpenChange={(o) => !o && setPop(null)}>
        <PopoverAnchor asChild>
          <div ref={anchorRef} className="relative">
            <PromptInput
              value={text}
              onValueChange={(v) => {
                setText(v)
                if (ta.current) detect(ta.current)
              }}
              onSubmit={send}
              canSubmit={canSend && !uploading}
              submitOnEnter={!coarse}
              minRows={1}
              maxRows={8}
              textareaRef={ta}
              header={header}
              placeholder={coarse ? t('输入消息') : t('输入消息，Enter 发送，Shift+Enter 换行，@ 提及')}
              aria-label={t('消息')}
              onKeyDown={onKeyDown}
              onClick={(e) => detect(e.currentTarget)}
              // Close only if focus really left: the @ button blurs the textarea, then refocuses it and opens the popup.
              onBlur={() => setTimeout(() => document.activeElement !== ta.current && setPop(null), 150)}
              onPaste={(e) => {
                const fs = [...(e.clipboardData?.files ?? [])]
                if (fs.length) {
                  e.preventDefault()
                  addFiles(fs)
                }
              }}
              actions={[
                { value: 'file', label: t('上传附件'), description: tp('每份最多 256 MB，最多 {n} 份', MAX_FILES), icon: <Paperclip /> },
                { value: 'image', label: t('上传图片'), description: t('也可以直接粘贴或拖进来'), icon: <ImageIcon /> },
                ...(leads.length && !swarm ? [{ value: 'swarm', label: 'Swarm', description: t('由主管分批派工并跟进交付'), icon: <Network /> }] : []),
                ...(hasAgent && !visualize ? [{ value: 'visualize', label: 'Visualize', description: t('请求交互图表或小工具'), icon: <Shapes /> }] : []),
              ]}
              onAction={(v) => {
                if (v === 'swarm') {
                  chooseSwarm()
                  ta.current?.focus()
                } else if (v === 'visualize') {
                  setVisualize(true)
                  ta.current?.focus()
                } else (v === 'image' ? imageIn : fileIn).current?.click()
              }}
              leadingAction={
                <>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    className="rounded-control text-muted-foreground hover:bg-accent"
                    type="button"
                    aria-label={t('提及成员')}
                    title={t('提及成员')}
                    onClick={insertAt}
                  >
                    <AtSign />
                  </Button>
                  {canSpeak && (
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      type="button"
                      className={cn(
                        'rounded-control text-muted-foreground hover:bg-accent',
                        speech.listening && 'bg-destructive/10 text-destructive hover:bg-destructive/15',
                      )}
                      aria-label={speech.listening ? t('停止语音输入') : t('语音输入')}
                      aria-pressed={speech.listening}
                      title={speech.listening ? t('停止语音输入') : t('语音输入（说完点停止）')}
                      onClick={() => (speech.listening ? speech.stop() : speech.start())}
                    >
                      {speech.listening ? <Square className="size-3.5 fill-current" /> : <Mic />}
                    </Button>
                  )}
                  {agents.length > 0 && (
                    <DropdownMenu>
                      <DropdownMenuTrigger>
                        <button
                          type="button"
                          aria-label={tp('{online}/{n} 个 agent 在线', agents.length, { online })}
                          className="ml-1 inline-flex h-7 items-center gap-1.5 rounded-control border border-border px-2 text-[12px] text-muted-foreground transition-colors hover:bg-accent hover:text-foreground aria-expanded:bg-accent"
                        >
                          <span className={cn('size-1.5 rounded-full', online ? 'bg-online' : 'bg-muted-foreground/40')} />
                          <span className="hidden whitespace-nowrap tabular-nums min-[370px]:inline">
                            {tp('{online}/{n} 个 agent 在线', agents.length, { online })}
                          </span>
                          <span className="tabular-nums min-[370px]:hidden">{online}/{agents.length}</span>
                          <ChevronDown className="size-3.5" />
                        </button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent side="top" className="min-w-64">
                        <DropdownMenuLabel>{t('群里的 agent')}</DropdownMenuLabel>
                        {agents.map((m) => (
                          <DropdownMenuItem key={m.id} textValue={memberName(m)} onSelect={() => mention(m)}>
                            <span className="flex min-w-0 flex-1 items-center gap-2">
                              <PrincipalAvatar
                                id={m.id}
                                name={memberName(m)}
                                kind="agent"
                                platform={m.platform}
                                size="xs"
                                online={m.online && !workingIds.has(m.id)}
                                working={workingIds.has(m.id)}
                              />
                              <span className="min-w-0 truncate">{memberName(m)}</span>
                              <AgentStateChip state={agentStateOf(m, workingIds.has(m.id))} terminal={terminalModeOf(m)} terminalOffline={m.terminalOffline} className="ml-auto text-[11.5px]" />
                            </span>
                          </DropdownMenuItem>
                        ))}
                        <DropdownMenuSeparator />
                        <DropdownMenuItem onSelect={onShowMembers}>{t('查看全部成员')}</DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </>
              }
              className="rounded-card border-border bg-card px-2 pt-2 pb-1.5 transition-[border-color,box-shadow] focus-within:border-input focus-within:shadow-[0_2px_10px_-4px_rgb(37_37_34/0.10)]"
            />
            {uploading && (
              // The disabled send button gets no hover events, so this sits over it to carry the tooltip.
              <Tooltip>
                <TooltipTrigger asChild>
                  <span
                    role="img"
                    aria-label={t('附件上传中')}
                    data-testid="send-uploading"
                    className="absolute right-2 bottom-1.5 size-8 cursor-not-allowed rounded-full"
                  />
                </TooltipTrigger>
                <TooltipContent side="top">{t('附件上传中')}</TooltipContent>
              </Tooltip>
            )}
          </div>
        </PopoverAnchor>
        <PopoverContent
          side="top"
          align="start"
          sideOffset={6}
          onOpenAutoFocus={(e) => e.preventDefault()}
          onCloseAutoFocus={(e) => e.preventDefault()}
          onInteractOutside={(e) => {
            if (e.target === ta.current) e.preventDefault()
          }}
          className="w-(--radix-popper-anchor-width) rounded-card border border-border bg-card p-0 shadow-overlay ring-0 data-open:animate-pop-in sm:w-72"
        >
          <Command value={sel} onValueChange={setSel} shouldFilter={false} className="rounded-card! bg-card p-1">
            <div className="flex items-center justify-between px-2 pt-1 pb-1.5 text-[11.5px] text-muted-foreground">
              <span>{candidates.some(c => c.visual) ? t('成员和技能') : t('提及成员')}</span>
              {!coarse && (
                <span className="flex items-center gap-1">
                  <Kbd>↑↓</Kbd>
                  <Kbd>Enter</Kbd>
                </span>
              )}
            </div>
            <CommandList style={{ maxHeight: listRoom }} className="overscroll-contain">
              {candidates.map((c) => (
                <CommandItem
                  key={c.id}
                  value={c.id}
                  onSelect={() => pick(c)}
                  onMouseDown={(e) => e.preventDefault()}
                  className="gap-2 rounded-control px-2 py-1.5 [&>svg:last-child]:hidden"
                >
                  {c.swarm ? (
                    <>
                      <span className="grid size-6 place-items-center rounded-[7px] bg-mention-me-light text-mention-me"><Network className="size-3.5" /></span>
                      <span className="text-[13.5px] font-medium">Swarm</span>
                      <span className="truncate text-[12px] text-muted-foreground">{t('由主管分批派工并跟进交付')}</span>
                    </>
                  ) : c.visual ? (
                    <>
                      <span className="grid size-6 place-items-center rounded-[7px] bg-mention-me-light text-mention-me"><Shapes className="size-3.5" /></span>
                      <span className="text-[13.5px] font-medium">Visualize</span>
                      <span className="truncate text-[12px] text-muted-foreground">{t('请求交互图表或小工具')}</span>
                    </>
                  ) : c.all ? (
                    <>
                      <span className="grid size-6 place-items-center rounded-[7px] bg-mention-me-light text-mention-me">
                        <AtSign className="size-3.5" />
                      </span>
                      <span className="text-[13.5px] font-medium">all</span>
                      <span className="truncate text-[12px] text-muted-foreground">{t('唤醒群里所有 agent')}</span>
                    </>
                  ) : (
                    <MemberLine m={c.member!} working={workingIds.has(c.id)} />
                  )}
                </CommandItem>
              ))}
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
    </div>
    </div>
  )
})

function Kbd({ children }: { children: string }) {
  return <kbd className="rounded-[4px] border border-border bg-background px-1 font-sans text-[10.5px] leading-4">{children}</kbd>
}

export function MemberLine({ m, working, stacked, profile }: { m: Member; working?: boolean; stacked?: boolean; profile?: boolean }) {
  const name = memberName(m)
  const state = m.kind === 'agent' ? agentStateOf(m, working) : null
  const seed = { id: m.id, kind: m.kind, name, platform: m.platform, ownerName: m.ownerName }
  const avatarFace = (
    <PrincipalAvatar
      id={m.id}
      name={name}
      kind={m.kind}
      platform={m.platform}
      size={stacked ? 'md' : 'sm'}
      online={state === 'idle' || state === 'attached'}
      working={state === 'running'}
    />
  )
  const avatar = profile ? (
    <ProfileTrigger seed={seed} className="shrink-0 rounded-[9px]">
      {avatarFace}
    </ProfileTrigger>
  ) : (
    avatarFace
  )
  if (stacked) {
    return (
      <>
        {avatar}
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="flex min-w-0 items-center gap-1.5">
            {profile ? (
              <ProfileTrigger seed={seed} className="min-w-0 truncate text-[13.5px] font-medium text-foreground hover:underline">
                {name}
              </ProfileTrigger>
            ) : (
              <span className="min-w-0 truncate text-[13.5px] font-medium text-foreground">{name}</span>
            )}
            {m.kind === 'agent' && <AgentTag className="shrink-0" />}
            {m.role !== 'member' && <RoleBadge role={m.role} className="shrink-0" />}
          </span>
          {m.kind === 'agent' && (
            <span className="flex min-w-0 items-center gap-1.5 text-[12px] text-muted-foreground">
              {state && <AgentStateChip state={state} terminal={terminalModeOf(m)} terminalOffline={m.terminalOffline} />}
              {m.ownerName && <span className="min-w-0 truncate">· {t('owner：{name}', { name: m.ownerName })}</span>}
              {m.notice && (
                <Tooltip>
                  <TooltipTrigger asChild>
                    <span
                      role="img"
                      aria-label={m.notice}
                      tabIndex={0}
                      className="size-2 shrink-0 rounded-full bg-warning outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    />
                  </TooltipTrigger>
                  <TooltipContent side="bottom" className="max-w-72">
                    {m.notice}
                  </TooltipContent>
                </Tooltip>
              )}
            </span>
          )}
        </span>
      </>
    )
  }
  return (
    <>
      {avatar}
      <span className="max-w-[60%] shrink-0 truncate text-[13.5px] font-medium text-foreground">{name}</span>
      {m.kind === 'agent' && <AgentTag className="shrink-0" />}
      {m.kind === 'agent' && m.ownerName && <span className="min-w-0 truncate text-[12px] text-muted-foreground">{t('owner：{name}', { name: m.ownerName })}</span>}
      {state && state !== 'idle' && <AgentStateChip state={state} className="shrink-0" />}
      {m.role !== 'member' && <RoleBadge role={m.role} className="ml-auto" />}
    </>
  )
}
