import { useEffect, useMemo, useState } from 'react'
import { ChevronRight, Clock, ListTodo, LoaderCircle, TriangleAlert, Workflow } from 'lucide-react'
import { AgentStateChip } from '@/components/pichat/agent-state'
import { PrincipalAvatar } from '@/components/pichat/avatar'
import { Section } from '@/components/pichat/page'
import { api } from '@/lib/api'
import { fmtTime } from '@/lib/format'
import { useStore } from '@/lib/store'
import type { AgentState } from '@/lib/types'
import { cn } from '@/lib/utils'

interface Run {
  groupId: string
  groupName: string
  ok: boolean
  start: number
  end: number
  detail: string
}
interface OverviewAgent {
  id: string
  name: string
  platform: string
  state: AgentState
  model: string
  terminalOffline: boolean
  contextMax?: number
  contextTokens?: number
  forward?: string
  working: { groupId: string; groupName: string; startedAt: number; activity?: string | null; activityAt?: number | null }[]
  runs: Run[]
  tokensToday: number
  lastFailure: Run | null
  tasks: { id: string; title: string; status: string; groupName: string }[]
  jobs: { id: string; label: string; groupName: string; startedAt: number }[]
  alarms: { id: string; fireAt: number; note: string; groupName: string }[]
}
interface Overview {
  agents: OverviewAgent[]
  dayStart: number
  now: number
}

const num = (n: number) => (n >= 1e8 ? `${(n / 1e8).toFixed(1)} 亿` : n >= 1e4 ? `${(n / 1e4).toFixed(1)} 万` : String(n))
const mins = (ms: number) => {
  const m = Math.max(0, Math.round(ms / 60000))
  return m < 60 ? `${m} 分钟` : `${Math.floor(m / 60)} 小时 ${m % 60} 分`
}

/** Live "12 分钟" since t, ticking every 20 s. */
function useNow(every = 20000) {
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), every)
    return () => clearInterval(t)
  }, [every])
  return now
}

/** What the agent is doing right now, in one line. */
function Doing({ a, now }: { a: OverviewAgent; now: number }) {
  if (a.state === 'offline') {
    const last = a.runs.at(-1)
    return <span className="text-muted-foreground">listener 没有连上服务器{last ? `，上次运行 ${fmtTime(last.end)}` : ''}</span>
  }
  if (a.terminalOffline) return <span className="text-warning">终端模式，但终端没有在监听，@ 会排队</span>
  if (a.working.length) {
    const w = a.working[0]
    const stale = !!w.activityAt && now - w.activityAt > 10 * 60000
    return (
      <span className={stale ? 'text-warning' : 'text-brand'}>
        在「{w.groupName}」处理中 · {mins(now - w.startedAt)}
        {a.working.length > 1 && `（还有 ${a.working.length - 1} 个群）`}
        {w.activity && (stale ? ` · ${mins(now - w.activityAt!)}没有新动作，可能卡住了` : ` · ${w.activity}`)}
      </span>
    )
  }
  if (a.jobs.length) return <span>后台任务「{a.jobs[0].label}」运行中 · {mins(now - a.jobs[0].startedAt)}</span>
  const last = a.runs.at(-1)
  return <span className="text-muted-foreground">空闲{last ? `，上次运行 ${fmtTime(last.end)}` : '，今天还没运行过'}</span>
}

function AgentRow({ a, now }: { a: OverviewAgent; now: number }) {
  const [open, setOpen] = useState(false)
  const next = a.tasks.find((t) => t.status === 'todo')
  const doing = a.tasks.find((t) => t.status === 'doing' || t.status === 'blocked')
  const failed = a.runs.filter((r) => !r.ok).length
  return (
    <li className="border-t border-border first:border-t-0">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        className="flex w-full items-start gap-3 px-1 py-2.5 text-left transition-colors hover:bg-accent/50"
      >
        <PrincipalAvatar id={a.id} name={a.name} kind="agent" platform={a.platform} size="md" working={a.working.length > 0} />
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
            <span className="min-w-0 truncate text-[13.5px] font-medium text-foreground">{a.name}</span>
            <AgentStateChip state={a.working.length ? 'running' : a.state} terminal={a.state === 'attached'} terminalOffline={a.terminalOffline} />
            {a.forward && <span className="shrink-0 rounded-chip bg-accent px-1.5 py-px text-[11px] text-foreground">{a.forward === 'orca' ? 'Orca bot' : '外部 bot'}</span>}
            <span className="shrink-0 text-[11.5px] text-muted-foreground tabular-nums max-sm:basis-full sm:ml-auto">
              今天 {a.runs.length} 次{failed ? `，失败 ${failed}` : ''} · {num(a.tokensToday)} token
              {!a.forward && !!a.contextTokens && (
                <span className={a.contextMax && a.contextMax > 0 && a.contextTokens >= a.contextMax * 0.8 ? 'text-warning' : ''}>
                  {' '}· 上下文 {Math.round(a.contextTokens / 1000)}K{a.contextMax && a.contextMax > 0 ? `/${Math.round(a.contextMax / 1000)}K` : ''}
                </span>
              )}
            </span>
          </div>
          <div className="truncate text-[12.5px]">
            <Doing a={a} now={now} />
          </div>
          <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5 text-[12px] text-muted-foreground">
            {doing && (
              <span className="flex min-w-0 items-center gap-1">
                <Workflow className="size-3 shrink-0" />
                <span className="truncate">{doing.status === 'blocked' ? '受阻：' : '进行中：'}{doing.title}</span>
              </span>
            )}
            {next && (
              <span className="flex min-w-0 items-center gap-1">
                <ListTodo className="size-3 shrink-0" />
                <span className="truncate">下一步：{next.title}</span>
              </span>
            )}
            {a.alarms[0] && (
              <span className="flex items-center gap-1">
                <Clock className="size-3 shrink-0" />
                {fmtTime(a.alarms[0].fireAt)} 定时
              </span>
            )}
            {a.lastFailure && (
              <span className="flex min-w-0 items-center gap-1 text-destructive">
                <TriangleAlert className="size-3 shrink-0" />
                <span className="truncate">{fmtTime(a.lastFailure.end)} 失败</span>
              </span>
            )}
          </div>
        </div>
        <ChevronRight className={cn('mt-1 size-4 shrink-0 text-muted-foreground transition-transform', open && 'rotate-90')} />
      </button>
      {open && (
        <div className="flex flex-col gap-1.5 pb-3 pl-12 text-[12.5px]">
          {a.model && <div className="text-muted-foreground">模型：{a.model}</div>}
          {a.tasks.length > 0 && (
            <div className="flex flex-col gap-0.5">
              <div className="text-muted-foreground">任务</div>
              {a.tasks.map((t) => (
                <div key={t.id} className="truncate text-body">
                  [{{ doing: '进行中', blocked: '受阻', todo: '待办' }[t.status] ?? t.status}] {t.title}
                  <span className="text-muted-foreground"> · {t.groupName}</span>
                </div>
              ))}
            </div>
          )}
          {a.jobs.map((j) => (
            <div key={j.id} className="text-body">
              后台任务「{j.label}」· {j.groupName} · 已跑 {mins(now - j.startedAt)}
            </div>
          ))}
          {a.alarms.map((x) => (
            <div key={x.id} className="truncate text-body">
              定时 {fmtTime(x.fireAt)} · {x.groupName}
              {x.note ? `：${x.note}` : ''}
            </div>
          ))}
          <div className="text-muted-foreground">今天最近的运行</div>
          {a.runs.length === 0 && <div className="text-muted-foreground">还没有</div>}
          {a.runs
            .slice(-5)
            .reverse()
            .map((r, i) => (
              <div key={i} className={cn('truncate', r.ok ? 'text-body' : 'text-destructive')}>
                {fmtTime(r.start)}–{fmtTime(r.end)} · {r.groupName || '（无群）'} · {r.detail}
              </div>
            ))}
        </div>
      )}
    </li>
  )
}

/** One lane per agent across today: runs as blocks (red when failed), "now" as a line. */
function Timeline({ o, now }: { o: Overview; now: number }) {
  const t0 = o.dayStart
  // Show from the first activity of the day (at least 6 hours back) to now.
  const first = Math.min(...o.agents.flatMap((a) => a.runs.map((r) => r.start)), now)
  const from = Math.max(t0, Math.min(first, now - 6 * 3600e3))
  const span = Math.max(now - from, 3600e3)
  const pct = (t: number) => `${Math.min(100, Math.max(0, ((t - from) / span) * 100))}%`
  const hours: number[] = []
  for (let h = Math.ceil(from / 3600e3) * 3600e3; h <= now; h += 3600e3) hours.push(h)
  const step = Math.max(1, Math.ceil(hours.length / 8))
  return (
    <div className="flex flex-col gap-1.5" role="img" aria-label="今天每个 agent 的运行时间线">
      {o.agents.map((a) => (
        <div key={a.id} className="flex items-center gap-2">
          <span className="w-24 shrink-0 truncate text-[12px] text-body">{a.name}</span>
          <div className="relative h-4 min-w-0 flex-1 rounded-[3px] bg-accent/60">
            {a.runs.map((r, i) => (
              <span
                key={i}
                title={`${fmtTime(r.start)}–${fmtTime(r.end)} ${r.groupName} ${r.ok ? '' : '失败'}\n${r.detail}`}
                className={cn('absolute inset-y-0 min-w-[2px] rounded-[2px]', r.ok ? 'bg-brand/70' : 'bg-destructive')}
                style={{ left: pct(r.start), width: `calc(${pct(r.end)} - ${pct(r.start)})` }}
              />
            ))}
            {a.working.map((w) => (
              <span
                key={w.groupId}
                title={`在「${w.groupName}」处理中`}
                className="absolute inset-y-0 min-w-[2px] rounded-[2px] bg-brand motion-safe:animate-pulse"
                style={{ left: pct(w.startedAt), width: `calc(100% - ${pct(w.startedAt)})` }}
              />
            ))}
            {a.alarms
              .filter((x) => x.fireAt <= now + span)
              .map((x) => (
                <span key={x.id} title={`定时 ${fmtTime(x.fireAt)}`} className="absolute -top-0.5 h-5 w-px bg-warning" style={{ left: pct(x.fireAt) }} />
              ))}
          </div>
        </div>
      ))}
      <div className="ml-26 flex justify-between pl-0.5 text-[10.5px] text-muted-foreground tabular-nums">
        {hours
          .filter((_, i) => i % step === 0)
          .map((h) => (
            <span key={h}>{new Date(h).getHours()}:00</span>
          ))}
        <span>现在</span>
      </div>
    </div>
  )
}

/** Each bot with its helpers as a small tree, every card saying what it is doing now (v0.7.0). */
function BotTree({ o, now }: { o: Overview; now: number }) {
  const agents = useStore((s) => s.agents) ?? []
  const byId = new Map(o.agents.map((a) => [a.id, a]))
  const bots = agents.filter((a) => (a.helpers ?? []).length > 0)
  if (!bots.length) return null
  const Card = ({ id, lead }: { id: string; lead?: boolean }) => {
    const a = byId.get(id)
    if (!a) return null
    return (
      <div className={cn('flex min-w-0 items-center gap-2 rounded-control border bg-card px-2.5 py-1.5', lead ? 'border-brand/40' : 'border-border')}>
        <PrincipalAvatar id={a.id} name={a.name} kind="agent" platform={a.platform} size="sm" working={a.working.length > 0} />
        <div className="flex min-w-0 flex-col">
          <span className="truncate text-[12.5px] font-medium text-foreground">
            {a.name}
            {lead && <span className="ml-1.5 text-[11px] font-normal text-brand">bot</span>}
          </span>
          <span className="truncate text-[11.5px]">
            <Doing a={a} now={now} />
          </span>
        </div>
      </div>
    )
  }
  return (
    <Section title="派活关系">
      <div className="mt-2 flex flex-col gap-4">
        {bots.map((b) => (
          <div key={b.id} className="flex flex-col gap-1.5">
            <Card id={b.id} lead />
            <div className="ml-4 flex flex-col gap-1.5 border-l border-border pl-4">
              {(b.helpers ?? []).map((h) => (
                <div key={h.id} className="relative before:absolute before:top-1/2 before:-left-4 before:h-px before:w-3.5 before:bg-border">
                  <Card id={h.id} />
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>
      <p className="mt-2 text-[11.5px] text-muted-foreground">bot 用 delegate 派活，手下在 bot 的工作区里干活，不进群。在下面展开某个 agent 设置手下。</p>
    </Section>
  )
}

// v0.8.9: with many agents the list got very long. Agents that need a look (working, stuck,
// failed today, terminal offline, running a job) stay on top; idle and offline ones fold into one line.
function needsLook(a: OverviewAgent, now: number) {
  if (a.working.length || a.jobs.length || a.terminalOffline) return true
  const lf = a.lastFailure
  return !!lf && now - lf.end < 6 * 3600e3
}

function NowSection({ o, now }: { o: Overview; now: number }) {
  const [showRest, setShowRest] = useState(false)
  const busy = o.agents.filter((a) => needsLook(a, now))
  const rest = o.agents.filter((a) => !needsLook(a, now))
  const offline = rest.filter((a) => a.state === 'offline').length
  return (
    <Section title={`现在在做什么${busy.length ? `（${busy.length} 个在忙或要看一下）` : ''}`}>
      {busy.length > 0 ? (
        <ul className="mt-1 flex flex-col">
          {busy.map((a) => (
            <AgentRow key={a.id} a={a} now={now} />
          ))}
        </ul>
      ) : (
        <p className="mt-1 text-[12.5px] text-muted-foreground">现在没有 agent 在干活，也没有卡住或失败的。</p>
      )}
      {rest.length > 0 && (
        <div className="mt-1">
          <button
            type="button"
            onClick={() => setShowRest((v) => !v)}
            aria-expanded={showRest}
            className="flex items-center gap-1 rounded-chip px-1 py-1 text-[12.5px] text-muted-foreground hover:text-foreground"
          >
            <ChevronRight className={cn('size-3.5 transition-transform', showRest && 'rotate-90')} />
            {rest.length} 个空闲{offline ? `（其中 ${offline} 个离线）` : ''}：{rest.slice(0, 6).map((a) => a.name).join('、')}
            {rest.length > 6 ? ' …' : ''}
          </button>
          {showRest && (
            <ul className="flex flex-col">
              {rest.map((a) => (
                <AgentRow key={a.id} a={a} now={now} />
              ))}
            </ul>
          )}
        </div>
      )}
    </Section>
  )
}

/** Top of 「我的 agent」: what every agent is doing now, and today's runs as a timeline (v0.6.0). */
export function AgentOverview() {
  const [o, setO] = useState<Overview | null>(null)
  const [err, setErr] = useState(false)
  const now = useNow()
  // Refetch when a run starts or ends anywhere, or an agent's state changes.
  const working = useStore((s) => s.working)
  const agents = useStore((s) => s.agents)
  const sig = useMemo(() => JSON.stringify([working, agents?.map((a) => [a.id, a.online, a.runtime?.state])]), [working, agents])
  useEffect(() => {
    const t = setTimeout(() => {
      api<Overview>('GET', '/agents/overview').then(
        (r) => {
          setO(r)
          setErr(false)
        },
        () => setErr(true),
      )
    }, 300)
    return () => clearTimeout(t)
  }, [sig])
  useEffect(() => {
    const t = setInterval(() => api<Overview>('GET', '/agents/overview').then(setO, () => {}), 60000)
    return () => clearInterval(t)
  }, [])
  if (err && !o) return null
  if (!o)
    return (
      <Section>
        <LoaderCircle className="size-4 animate-spin text-muted-foreground" />
      </Section>
    )
  if (!o.agents.length) return null
  return (
    <>
      <NowSection o={o} now={now} />
      <BotTree o={o} now={now} />
      <Section title="今天的时间线">
        <div className="mt-2">
          <Timeline o={o} now={now} />
        </div>
        <p className="mt-2 text-[11.5px] text-muted-foreground">蓝色是一次运行，红色是失败，闪动的是正在运行，黄线是定时。终端模式下在终端里处理的消息不会画在这里。</p>
      </Section>
    </>
  )
}
