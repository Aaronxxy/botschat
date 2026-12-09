// v1.5.0 static demo (GitHub Pages). Built with VITE_DEMO=1, the web app talks to no server: api()
// answers from src/demo/<lang>.json, made-up data recorded from a demo instance (people, agents and
// messages are invented; agent replies are scripted below). Changes live in memory and are gone on reload.
import zh from '../demo/zh.json'
import en from '../demo/en.json'
import type { Decision, Message } from './types'

type Rec = { status: number; body: Record<string, unknown> }
type Data = { seed: { group: string; agents: Record<string, { id: string; name: string }> }; rec: Record<string, Rec>; messages: Record<string, Message[]> }

let data: Data | null = null
let lang: 'zh' | 'en' = 'zh'

function load(l: 'zh' | 'en') {
  if (data && lang === l) return data
  lang = l
  data = structuredClone((l === 'en' ? en : zh) as unknown as Data)
  markOnline(data)
  return data
}

const clone = <T>(v: T): T => structuredClone(v)

// The recording ran without listeners, so every agent came back offline; in the demo they are online and idle.
function markOnline(v: unknown) {
  if (Array.isArray(v)) return v.forEach(markOnline)
  if (!v || typeof v !== 'object') return
  const o = v as Record<string, unknown>
  if (o.online === false) o.online = true
  if (o.state === 'offline') o.state = 'idle'
  Object.values(o).forEach(markOnline)
}
const err = (status: number, code: string, message: string) => ({ status, body: { error: { code, message } } })

function me(d: Data) {
  return d.rec['/me']?.body as { id: string; displayName: string }
}

function groupInfo(d: Data, gid: string) {
  return d.rec[`/groups/${gid}`]?.body.group as { lastSeq: number; members: { id: string; nick: string; kind: string; lastReadSeq?: number }[] } | undefined
}

/** Scripted replies: whom a message @s, and what that agent answers. */
const REPLY = {
  zh: (name: string) => `（演示）这是写好的回复，不是真的 agent 在回答。部署好 Pi-Chat 并接入你自己的 agent 后，@${name} 会叫醒它在你的机器上干活，做完把结果发回群里。`, // i18n-ignore: the demo carries both languages itself
  en: (name: string) => `(Demo) This is a scripted reply, not a real agent answering. Once you deploy Pi-Chat and connect your own agent, @${name} wakes it to work on your machine and post the result back here.`,
}

let pushMessage: ((m: Message) => void) | null = null
/** The app registers how a new message reaches the open chat (the demo has no event stream). */
export function onDemoMessage(f: (m: Message) => void) {
  pushMessage = f
}

function post(d: Data, gid: string, author: Message['author'], text: string, extra: Partial<Message> = {}): Message {
  const g = groupInfo(d, gid)
  const list = (d.messages[gid] ||= [])
  const seq = Math.max(g?.lastSeq ?? 0, list.at(-1)?.seq ?? 0) + 1
  if (g) g.lastSeq = seq
  const m: Message = { seq, groupId: gid, kind: 'text', author, text, files: [], createdAt: Date.now(), recalled: false, mentions: [], replyTo: null, ...extra }
  list.push(m)
  const summary = (d.rec['/groups']?.body.groups as { id: string; lastSeq: number; lastMessage: unknown }[] | undefined)?.find((x) => x.id === gid)
  if (summary) {
    summary.lastSeq = seq
    summary.lastMessage = { seq, authorName: author?.name || '', text, createdAt: m.createdAt }
  }
  return m
}

function scriptReplies(d: Data, gid: string, text: string) {
  const g = groupInfo(d, gid)
  if (!g) return
  for (const mem of g.members) {
    if (mem.kind !== 'agent' || !text.includes('@' + mem.nick)) continue
    setTimeout(() => {
      const m = post(d, gid, { id: mem.id, kind: 'agent', name: mem.nick }, REPLY[lang](mem.nick))
      pushMessage?.(m)
    }, 1500)
  }
}

function page(list: Message[], q: URLSearchParams) {
  const limit = Number(q.get('limit') || 50)
  let out = list
  if (q.has('before')) out = list.filter((m) => m.seq < Number(q.get('before'))).slice(-limit)
  else if (q.has('after')) out = list.filter((m) => m.seq > Number(q.get('after'))).slice(0, limit)
  else if (q.has('until')) out = list.filter((m) => m.seq <= Number(q.get('until'))).slice(-limit)
  return out
}

/** Answers one API call of the web app. Unknown reads come back empty; writes the demo can't do say so. */
export function demoApi(method: string, path: string, body: unknown, l: 'zh' | 'en'): Rec {
  const d = load(l)
  const u = new URL(path, 'http://demo')
  const p = u.pathname
  const b = (body ?? {}) as Record<string, unknown>
  const meU = me(d)
  const author = { id: meU.id, kind: 'human' as const, name: meU.displayName }

  if (method === 'GET') {
    const msgs = p.match(/^\/groups\/([^/]+)\/messages$/)
    if (msgs) {
      const list = d.messages[msgs[1]] || []
      return { status: 200, body: { messages: clone(page(list, u.searchParams)), lastSeq: list.at(-1)?.seq ?? 0, skipped: 0 } }
    }
    const hit = d.rec[p + u.search] ?? d.rec[p]
    if (hit) return clone(hit)
    if (p === '' || p === '/') return { status: 200, body: { name: 'pichat', version: 'demo' } }
    return { status: 200, body: {} }
  }

  const send = p.match(/^\/groups\/([^/]+)\/messages$/)
  if (method === 'POST' && send) {
    const text = String(b.text || '').trim()
    if (!text) return err(400, 'bad_request', lang === 'en' ? 'Message is empty' : '消息内容 1 到 10000 字') // i18n-ignore: the demo carries both languages itself
    const m = post(d, send[1], author, text, { replyTo: (b.replyTo as number) ?? null })
    scriptReplies(d, send[1], text)
    return { status: 200, body: { message: clone(m), mentioned: [], woken: [], notWoken: [] } }
  }
  if (method === 'POST' && p === '/forward') {
    const from = String(b.fromGroupId), to = String(b.toGroupId)
    const seqs = new Set((b.seqs as number[]) || [])
    const items = (d.messages[from] || []).filter((m) => seqs.has(m.seq)).map((m) => ({ seq: m.seq, kind: m.kind, author: m.author ? { id: m.author.id, kind: m.author.kind, name: m.author.name } : null, text: m.text, createdAt: m.createdAt, files: m.files }))
    const fromName = (d.rec[`/groups/${from}`]?.body.group as { name?: string } | undefined)?.name || ''
    const text = String(b.text || '')
    const m = post(d, to, author, text, { meta: { type: 'forward', fromGroupId: from, fromGroupName: fromName, items } })
    scriptReplies(d, to, text)
    return { status: 200, body: { message: clone(m), mentioned: [], woken: [], notWoken: [] } }
  }
  const answer = p.match(/^\/decisions\/([^/]+)\/answer$/)
  if (method === 'POST' && answer) {
    const list = (d.rec['/decisions']?.body.decisions as Decision[] | undefined) || []
    const dec = list.find((x) => x.id === answer[1])
    if (!dec) return err(404, 'not_found', 'Not found')
    const chosen = typeof b.option === 'number' ? dec.options[b.option] : String(b.text || '')
    const reply = post(d, dec.groupId, author, (lang === 'en' ? 'Decision: ' : '决定：') + chosen, { replyTo: dec.seq }) // i18n-ignore: the demo carries both languages itself
    Object.assign(dec, { status: 'answered', answer: chosen, answeredBy: meU.id, answerSeq: reply.seq, answeredAt: Date.now() })
    const msg = d.messages[dec.groupId]?.find((m) => m.seq === dec.seq)
    if (msg) msg.decision = clone(dec)
    pushMessage?.(clone(reply))
    return { status: 200, body: { decision: clone(dec) } }
  }
  const rating = p.match(/^\/groups\/([^/]+)\/messages\/(\d+)\/rating$/)
  if (method === 'PUT' && rating) {
    const v = Number(b.value) || 0
    return { status: 200, body: { rating: { up: v > 0 ? 1 : 0, down: v < 0 ? 1 : 0, mine: v } } }
  }
  if (method === 'POST' && /^\/groups\/[^/]+\/read$/.test(p)) return { status: 200, body: {} }
  if (method === 'PATCH' && p === '/me') return { status: 200, body: { me: { ...meU, lang: b.lang ?? '' } } }
  if (method === 'POST' && p === '/auth/logout') return { status: 200, body: {} }
  return err(403, 'demo', lang === 'en' ? 'This is a demo: deploy Pi-Chat to do this.' : '这是演示版：部署 Pi-Chat 后才能这样操作。') // i18n-ignore: the demo carries both languages itself
}
