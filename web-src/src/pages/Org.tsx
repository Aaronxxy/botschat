import { useEffect, useMemo, useState } from 'react'
import { Network, Pencil } from 'lucide-react'
import { AgentStateChip } from '@/components/pichat/agent-state'
import { PrincipalAvatar } from '@/components/pichat/avatar'
import { Empty, Page, Section } from '@/components/pichat/page'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { api } from '@/lib/api'
import { fail, loadAgents, notify } from '@/lib/store'
import type { AgentState } from '@/lib/types'
import { cn } from '@/lib/utils'

interface OrgAgent {
  id: string
  name: string
  platform: string
  state: AgentState
  model: string
  provider?: string
  helperIds: string[]
  bossId?: string
  orgTitle?: string
  orgDuty?: string
  wakeBatchMin: number
  wakeFrom: string
  runs: { ok: boolean }[]
  tokensToday: number
  working: unknown[]
}

const TOP = '__top'

/** v0.9.1: pick the boss, title and duties of one agent; the boss list leaves out the agent and everyone below it. */
function Editor({ a, all, below, onDone }: { a: OrgAgent; all: OrgAgent[]; below: Set<string>; onDone: () => void }) {
  const [boss, setBoss] = useState(a.bossId || TOP)
  const [title, setTitle] = useState(a.orgTitle ?? '')
  const [duty, setDuty] = useState(a.orgDuty ?? '')
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    try {
      await api('PUT', `/agents/${a.id}/org`, { bossId: boss === TOP ? '' : boss, title, duty })
      notify('已保存')
      await loadAgents().catch(() => {})
      onDone()
    } catch (e) {
      fail(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="flex flex-col gap-2 rounded-control border border-border bg-background p-2.5 text-[13px] animate-fade-in">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-muted-foreground">上级</span>
        <Select value={boss} onValueChange={setBoss}>
          <SelectTrigger className="h-8 w-48" aria-label="上级">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={TOP}>无（直接向我汇报）</SelectItem>
            {all
              .filter((x) => x.id !== a.id && !below.has(x.id))
              .map((x) => (
                <SelectItem key={x.id} value={x.id}>
                  {x.name}
                  {x.orgTitle ? `（${x.orgTitle}）` : ''}
                </SelectItem>
              ))}
          </SelectContent>
        </Select>
        <span className="text-muted-foreground">职位</span>
        <Input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={20} placeholder="例如 开发主管" aria-label="职位" className="h-8 w-40 bg-card" />
      </div>
      <Textarea
        rows={3}
        maxLength={1000}
        value={duty}
        onChange={(e) => setDuty(e.target.value)}
        placeholder="职责：管哪些事、交付标准是什么、什么情况要向上级汇报。会写进它每次运行的提示词。"
        aria-label="职责"
        className="bg-card text-[13px]"
      />
      <div className="flex gap-1.5">
        <Button size="sm" onClick={save} disabled={busy}>
          保存
        </Button>
        <Button size="sm" variant="ghost" onClick={onDone}>
          取消
        </Button>
      </div>
    </div>
  )
}

const num = (n: number) => (n >= 1e8 ? `${(n / 1e8).toFixed(1)} 亿` : n >= 1e4 ? `${(n / 1e4).toFixed(1)} 万` : String(n))

function Node({ a, byId, depth, seen, reload }: { a: OrgAgent; byId: Map<string, OrgAgent>; depth: number; seen: Set<string>; reload: () => void }) {
  const kids = a.helperIds.map((id) => byId.get(id)).filter((x): x is OrgAgent => !!x && !seen.has(x.id))
  const next = new Set([...seen, a.id])
  const failed = a.runs.filter((r) => !r.ok).length
  const [editing, setEditing] = useState(false)
  const below = useMemo(() => {
    const out = new Set<string>()
    const walk = (id: string) => {
      for (const h of byId.get(id)?.helperIds ?? []) if (!out.has(h)) (out.add(h), walk(h))
    }
    walk(a.id)
    return out
  }, [a.id, byId])
  return (
    <li className="flex flex-col gap-1.5">
      <div
        className={cn('flex flex-wrap items-center gap-2 rounded-control border border-border bg-card px-3 py-2 text-[13px]', depth === 0 && 'border-brand/40')}
      >
        <PrincipalAvatar id={a.id} name={a.name} kind="agent" platform={a.platform} size="sm" working={a.working.length > 0} />
        <a href={`#/agents/${a.id}`} className="font-medium text-foreground hover:underline">
          {a.name}
        </a>
        {a.orgTitle && <span className="rounded-chip bg-tag px-1.5 text-[11.5px] leading-5 text-brand">{a.orgTitle}</span>}
        <AgentStateChip state={a.state} />
        <span className="font-mono text-[12px] text-muted-foreground">
          {a.model ? a.model.replace('::', ' · ') : `${a.provider ? `${a.provider} · ` : ''}默认模型`}
        </span>
        <span className="ml-auto flex items-center gap-3 text-[12px] text-muted-foreground tabular-nums">
          {a.wakeFrom === 'chain' && <span>只听上下级</span>}
          {a.wakeBatchMin > 0 && <span>攒 {a.wakeBatchMin} 分钟</span>}
          <span>
            今天 {a.runs.length} 次{failed ? `（失败 ${failed}）` : ''}
          </span>
          <span>{num(a.tokensToday)} token</span>
          <Button size="icon-sm" variant="ghost" aria-label={`编辑 ${a.name} 的上级、职位和职责`} onClick={() => setEditing((v) => !v)}>
            <Pencil />
          </Button>
        </span>
        {a.orgDuty && !editing && <p className="w-full whitespace-pre-line text-[12px] text-muted-foreground">{a.orgDuty}</p>}
      </div>
      {editing && (
        <Editor
          a={a}
          all={[...byId.values()]}
          below={below}
          onDone={() => {
            setEditing(false)
            reload()
          }}
        />
      )}
      {kids.length > 0 && (
        <ul className="ml-5 flex flex-col gap-1.5 border-l border-border pl-4">
          {kids.map((k) => (
            <Node key={k.id} a={k} byId={byId} depth={depth + 1} seen={next} reload={reload} />
          ))}
        </ul>
      )}
    </li>
  )
}

/** #/org: my agents as a reporting tree (a bot over its helpers), with model, runs and tokens today (v0.9.0). */
export function Org() {
  const [list, setList] = useState<OrgAgent[] | null>(null)
  const load = () => api<{ agents: OrgAgent[] }>('GET', '/agents/overview').then((r) => setList(r.agents ?? []), fail)
  useEffect(() => {
    load()
    const t = setInterval(load, 60000)
    return () => clearInterval(t)
  }, [])
  const { roots, byId, alone } = useMemo(() => {
    const byId = new Map((list ?? []).map((a) => [a.id, a]))
    const isHelper = new Set((list ?? []).flatMap((a) => a.helperIds))
    const tops = (list ?? []).filter((a) => !isHelper.has(a.id))
    return { byId, roots: tops.filter((a) => a.helperIds.length > 0), alone: tops.filter((a) => a.helperIds.length === 0) }
  }, [list])
  const total = (list ?? []).reduce((n, a) => n + a.tokensToday, 0)
  return (
    <Page title="组织架构" back="#/">
      {list && list.length === 0 && <Empty icon={<Network />} title="还没有 agent" />}
      {roots.length > 0 && (
        <Section
          title="上下级"
          description={`点铅笔给 agent 选上级、填职位和职责。agent 每次运行都会知道自己的职责、该向谁汇报、能派活给谁。今天全部 agent 一共用了 ${num(total)} token。`}
        >
          <ul className="flex flex-col gap-3">
            {roots.map((a) => (
              <Node key={a.id} a={a} byId={byId} depth={0} seen={new Set()} reload={load} />
            ))}
          </ul>
        </Section>
      )}
      {alone.length > 0 && (
        <Section title="还没放进组织的 agent" description="点铅笔给它选一个上级。">
          <ul className="flex flex-col gap-1.5">
            {alone.map((a) => (
              <Node key={a.id} a={a} byId={byId} depth={1} seen={new Set()} reload={load} />
            ))}
          </ul>
        </Section>
      )}
    </Page>
  )
}
