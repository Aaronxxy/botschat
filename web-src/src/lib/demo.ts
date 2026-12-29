// v1.5.0 static demo (GitHub Pages). Built with VITE_DEMO=1, the web app talks to no server: api()
// answers from src/demo/<lang>.json, made-up data recorded from a demo instance (people, agents and
// messages are invented; agent replies are scripted below). Changes live in memory and are gone on reload.
import { recipients, outgoingText } from './addressing'
import type { Task } from './tasks'
import type { Decision, Message, Member } from './types'
import holdingPeriod from '../demo/holding-period.html?raw'
import compoundGrowth from '../demo/compound-growth.html?raw'
import releaseReview from '../demo/release-review.html?raw'
import trips from '../demo/trips.html?raw'
import geofences from '../demo/geofences.html?raw'
import boundaries from '../demo/boundaries.jsx?raw'
import fees from '../demo/fees.jsx?raw'

type Rec = { status: number; body: Record<string, unknown> }
type Data = { seed: { group: string; agents: Record<string, { id: string; name: string }> }; rec: Record<string, Rec>; messages: Record<string, Message[]> }

let data: Data | null = null
let lang: 'zh' | 'en' = 'zh'

function load(l: 'zh' | 'en', recording: unknown) {
  if (data && lang === l) return data
  lang = l
  data = structuredClone(recording as Data)
  markOnline(data)
  for (const entry of Object.values(data.rec)) {
    const g = entry.body.group as { members: Member[]; visualRecipients?: string[] } | undefined
    if (Array.isArray(g?.members)) g.visualRecipients = g.members.filter(m => m.kind === 'agent').map(m => m.id)
  }
  addVisualExamples(data)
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

/** A readymade conversation for the offline demo. No model or file API. */
function addVisualExamples(d: Data) {
  const id = 'g_visualizeexample'
  const meU = me(d)
  const tr = (zh: string, en: string) => lang === 'zh' ? zh : en
  // i18n-ignore: bilingual demo
  const name = tr('交互视图体验', 'Interactive examples')
  const human = { id: meU.id, name: meU.displayName, kind: 'human' as const }
  // i18n-ignore
  const agent = { id: 'a_visualizeexample', kind: 'agent' as const, name: tr('研究助手', 'Research') }
  const members = [human, agent].map(m => ({
    id:m.id, kind:m.kind, nick:m.name, displayName:m.name, lastReadSeq:0,
    ...(m.kind === 'agent' ? { role:'member', ownerId:human.id, ownerName:human.name, platform:'codex', online:true } : { role:'owner' }),
  }))
  const room = { id, name, kind:'group', ownerId:human.id, topic:'', lastSeq:0, working:[] }
  d.rec['/groups/' + id] = { status:200, body:{ group:{...room, myRole:'owner', members} } }
  const list = d.rec['/groups'].body.groups as unknown[]
  list.push({...room, unread:0, mentionsMe:0})
  // i18n-ignore
  const marker = tr('[交互视图 1]', '[Interactive view 1]')
  const example = (question: string, summary: string, title: string, source: string | { jsx: string }, after = '') => {
    const body = typeof source === 'string' ? { html: source } : { ...source, checked: true }
    const ask = post(d, id, human, '@' + agent.name + ' ' + question)
    post(d, id, agent, summary + '\n\n' + marker + after, { replyTo: ask.seq, meta: {type:'visual',visuals:[{ marker,title,...body }]} })
  }
  // i18n-ignore
  example(tr('年费对长期复利有多大影响？','How much do fees affect long-term growth?'),
    // i18n-ignore
    tr('按初始假设，本金 10 万元、年收益率 7%，每年扣 1% 费用，20 年后比不扣费少约 6.63 万元。','With ¥100,000 at 7% a year, a 1% annual fee reduces the balance by about ¥66,255 after 20 years.'),
    // i18n-ignore
    tr('复利试算','Compound growth'), compoundGrowth)
  // i18n-ignore
  example(tr('比较不同持有期的收益和交易成本。','Compare returns and trading costs by holding period.'),
    // i18n-ignore
    tr('模拟数据中，扣费后持有 20 天的收益率最高。点选其他周期可以比较差异。','The 20-day period has the highest net return in this example. Select any row to compare.'),
    // i18n-ignore
    tr('持有期与交易成本','Holding periods and trading costs'), holdingPeriod)
  // i18n-ignore
  example(tr('哪个区域行程最多？今天数据全了吗？','Which zone has the most trips? Is today’s data complete?'),
    // i18n-ignore
    tr('模拟数据中，南区行程最多，东区里程最长。北区只有部分时段，先单列。','In this sample, South leads in trips and East in distance. North only has partial coverage.'),
    // i18n-ignore
    tr('区域汇总','Zone totals'), trips)
  // i18n-ignore
  example(tr('核对一下 v1.12.0 比上版多了什么。','What changed in v1.12.0 compared to the previous release?'),
    // i18n-ignore
    tr('从 v1.11.2 到 v1.12.0 共 2 条提交，主要变化是可以直接在消息中操作图表。','Two commits separate v1.11.2 from v1.12.0. The main change is that you can interact with charts in chat.'),
    // i18n-ignore
    tr('版本核验','Release check'), releaseReview,
    // i18n-ignore
    tr('\n\n**v1.12.0 核心功能**\n\n| 功能 | 用途 |\n| --- | --- |\n| @Visualize | 明确要求生成交互视图 |\n| 滑块和筛选器 | 调整假设，立即比较结果 |\n| 追问草稿 | 把选中的参数带回输入框 |\n| 查看源码 | 检查数据和计算过程 |',
      '\n\n**Highlights of v1.12.0**\n\n| Feature | What you can do |\n| --- | --- |\n| @Visualize | Request a view explicitly |\n| Sliders and filters | Compare scenarios instantly |\n| Follow-up drafts | Bring selections into the composer |\n| Source view | Inspect the data and calculations |'))
  // i18n-ignore
  example(tr('可视化一下沿江片区的围栏。','Show me the riverside geofences.'),
    // i18n-ignore
    tr('这组模拟数据有 4 个围栏。西岸中间有一块排除区，双桥包含两块独立区域。点选地图可以查看各自面积。','Of these four simulated geofences, West has a hole and Bridges has two separate parts. Select a boundary to inspect its area.'),
    // i18n-ignore
    tr('围栏地图','Geofence map'), geofences)
  // i18n-ignore
  example(tr('同一组收益，费率提高后还剩多少钱？', 'How do different fees change the ending balance?'),
    // i18n-ignore
    tr('模拟本金 10 万元，按单边 10 个基点逐日扣费后剩 101,197.97 元。拖动费率，或展开比较三组情景。', 'With a simulated ¥100,000 balance, a 10 bp one-way fee leaves ¥101,197.97. Adjust the fee or expand the comparison.'),
    // i18n-ignore
    tr('四日试算', 'Four-day example'), { jsx: fees })
  // i18n-ignore
  example(tr('按实际边界看各区行程。', 'Show trips by service boundary.'),
    // i18n-ignore
    tr('这三组围栏使用模拟坐标。选中不同区域查看行程和里程，西区的空白是排除区。', 'These three zones use synthetic coordinates. Select any area for trip and distance totals. The hole in West is excluded.'),
    // i18n-ignore
    tr('分区行程', 'Trips by zone'), { jsx: boundaries })
  for (const member of members) member.lastReadSeq = groupInfo(d,id)?.lastSeq ?? 0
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

function scriptReplies(d: Data, gid: string, text: string, expected?:string[]) {
  const g = groupInfo(d, gid)
  if (!g) return
  const { ids, all } = recipients(text, g.members as Member[])
  for (const mem of g.members) {
    if (mem.kind !== 'agent' || !(expected ? expected.includes(mem.id) : all || ids.has(mem.id))) continue
    setTimeout(() => {
      // i18n-ignore
      const compound = /复利|年费|compound|annual fee/i.test(text)
      // i18n-ignore
      const release = /版本核验|版本对比|v1\.12\.0|release check|compare versions/i.test(text)
      // i18n-ignore
      const map = /围栏|地图|geofenc|\bmap\b/i.test(text)
      // i18n-ignore
      const zones = /分区|行程|里程|\b(?:zones?|trips?)\b/i.test(text)
      // i18n-ignore
      const chart = /交互图|持有期|visualize|interactive chart|holding period/i.test(text)
      // i18n-ignore
      const jsx = map ? boundaries : /费率|交易费|basis points|trading fees/i.test(text) ? fees : null
      const html = compound ? compoundGrowth : release ? releaseReview : zones ? trips : chart ? holdingPeriod : null
      const author = { id: mem.id, kind: 'agent' as const, name: mem.nick }
      // i18n-ignore
      const marker = lang === 'zh' ? '[交互视图 1]' : '[Interactive view 1]'
      const source = jsx ? { jsx, checked: true } : html ? { html } : null
      const m = source
        ? post(d, gid, author, marker, { meta: { type: 'visual', visuals: [{ marker, ...source }] } })
        : post(d, gid, author, REPLY[lang](mem.nick))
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
export function demoApi(method: string, path: string, body: unknown, l: 'zh' | 'en', recording: unknown): Rec {
  const d = load(l, recording)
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
    if (p === '/decisions') {
      const cards = (d.rec[p]?.body.decisions as Decision[] | undefined) ?? []
      return { status: 200, body: { decisions: clone(cards.filter(c => c.status === 'open')) } }
    }
    if (p === '/work-overview' || p === '/workstream') {
      const gid = u.searchParams.get('groupId')
      const seqs = new Set((u.searchParams.get('seqs') ?? '').split(',').map(Number))
      const tasks = Object.entries(d.rec).flatMap(([path, record]) =>
        /^\/groups\/[^/]+\/tasks$/.test(path) ? (record.body.tasks as Task[]) : [],
      )
      return {
        status: 200,
        body: { tasks: clone(tasks.filter(t => !gid || (t.groupId === gid && !!t.sourceSeq && seqs.has(t.sourceSeq)))) },
      }
    }
    if (p === '/timeline' && !d.rec[p + u.search] && d.rec['/timeline?days=7']) return clone(d.rec['/timeline?days=7'])
    const hit = d.rec[p + u.search] ?? d.rec[p]
    if (hit) return clone(hit)
    if (p === '' || p === '/') return { status: 200, body: { name: 'pichat', version: 'demo' } }
    return { status: 200, body: {} }
  }

  const send = p.match(/^\/groups\/([^/]+)\/messages$/)
  if (method === 'POST' && send) {
    const text = outgoingText(String(b.text || ''))
    if (!text) return err(400, 'bad_request', lang === 'en' ? 'Message is empty' : '消息内容 1 到 10000 字') // i18n-ignore: the demo carries both languages itself
    const m = post(d, send[1], author, text, { replyTo: (b.replyTo as number) ?? null })
    scriptReplies(d, send[1], text, b.expectedAgents as string[] | undefined)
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
  const clarify = p.match(/^\/decisions\/([^/]+)\/clarify$/)
  if (method === 'POST' && clarify) {
    const list = (d.rec['/decisions']?.body.decisions as Decision[] | undefined) || []
    const dec = list.find(x => x.id === clarify[1] && x.status === 'open')
    if (!dec) return err(404, 'not_found', 'Not found')
    // i18n-ignore: the recording has one decision, on when to publish.
    const text = String(b.text || (lang === 'en' ? 'What would each option mean?' : '两个选项有什么区别？'))
    const q = post(d, dec.groupId, author, text, { replyTo: dec.seq, meta: { type: 'clarification' } })
    const help =
      lang === 'en'
        ? '(Demo) Publish tonight for earlier access or tomorrow so the daytime team can assist. You still decide.'
        : '（演示）今晚发可以提前使用，明早发有白班同事协助。仍等你决定。' // i18n-ignore: paired scripted demo response above.
    const reply = post(d, dec.groupId, { id: dec.agent.id, kind: 'agent', name: dec.agent.name }, help, { replyTo: q.seq })
    dec.clarification = { seq: q.seq, question: q.text, replySeq: reply.seq, reply: help }
    const original = d.messages[dec.groupId]?.find(m => m.seq === dec.seq)
    if (original) original.decision = clone(dec)
    pushMessage?.(clone(q))
    pushMessage?.(clone(reply))
    return { status: 200, body: { decision: clone(dec) } }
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
