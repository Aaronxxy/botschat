import { useEffect, useMemo, useState } from 'react'
import { Network } from 'lucide-react'
import { AgentStateChip } from '@/components/pichat/agent-state'
import { PrincipalAvatar } from '@/components/pichat/avatar'
import { Empty, Page, Section } from '@/components/pichat/page'
import { api } from '@/lib/api'
import { fail } from '@/lib/store'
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
  wakeBatchMin: number
  wakeFrom: string
  runs: { ok: boolean }[]
  tokensToday: number
  working: unknown[]
}

const num = (n: number) => (n >= 1e8 ? `${(n / 1e8).toFixed(1)} 亿` : n >= 1e4 ? `${(n / 1e4).toFixed(1)} 万` : String(n))

function Node({ a, byId, depth, seen }: { a: OrgAgent; byId: Map<string, OrgAgent>; depth: number; seen: Set<string> }) {
  const kids = a.helperIds.map((id) => byId.get(id)).filter((x): x is OrgAgent => !!x && !seen.has(x.id))
  const next = new Set([...seen, a.id])
  const failed = a.runs.filter((r) => !r.ok).length
  return (
    <li className="flex flex-col gap-1.5">
      <a
        href={`#/agents/${a.id}`}
        className={cn('flex flex-wrap items-center gap-2 rounded-control border border-border bg-card px-3 py-2 text-[13px] transition-colors hover:bg-accent', depth === 0 && 'border-brand/40')}
      >
        <PrincipalAvatar id={a.id} name={a.name} kind="agent" platform={a.platform} size="sm" working={a.working.length > 0} />
        <span className="font-medium text-foreground">{a.name}</span>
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
        </span>
      </a>
      {kids.length > 0 && (
        <ul className="ml-5 flex flex-col gap-1.5 border-l border-border pl-4">
          {kids.map((k) => (
            <Node key={k.id} a={k} byId={byId} depth={depth + 1} seen={next} />
          ))}
        </ul>
      )}
    </li>
  )
}

/** #/org: my agents as a reporting tree (a bot over its helpers), with model, runs and tokens today (v0.9.0). */
export function Org() {
  const [list, setList] = useState<OrgAgent[] | null>(null)
  useEffect(() => {
    const load = () => api<{ agents: OrgAgent[] }>('GET', '/agents/overview').then((r) => setList(r.agents ?? []), fail)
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
          description={`上级是 bot，下面是它的手下（在「我的 agent」里给 bot 设手下）。今天全部 agent 一共用了 ${num(total)} token。点一个 agent 去改它的模型和唤醒规则。`}
        >
          <ul className="flex flex-col gap-3">
            {roots.map((a) => (
              <Node key={a.id} a={a} byId={byId} depth={0} seen={new Set()} />
            ))}
          </ul>
        </Section>
      )}
      {alone.length > 0 && (
        <Section title="没有上下级的 agent">
          <ul className="flex flex-col gap-1.5">
            {alone.map((a) => (
              <Node key={a.id} a={a} byId={byId} depth={1} seen={new Set()} />
            ))}
          </ul>
        </Section>
      )}
    </Page>
  )
}
