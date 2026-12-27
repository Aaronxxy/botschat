import { useEffect, useState } from 'react'
import { ArrowUpRight, ChevronDown, ClipboardList, RefreshCw, X } from 'lucide-react'
import { api, errorText } from '@/lib/api'
import { useStore } from '@/lib/store'
import type { PlanDecision, SwarmControl, SwarmJump, SwarmTeam } from '@/lib/swarm'
import { normalizeTasks, STATUS_LABEL, type Task } from '@/lib/tasks'
import { t } from '@/lib/t'
import { cn } from '@/lib/utils'
import { button, card, input, primary, sub, timestamp } from './common'

function decisionLabel(outcome: string) {
  const labels: Record<string, string> = {
    planning: t('正在核对分工'), created: t('已立项'), relayed: t('已转交直属主管，等待下级立项'),
    declined: t('用户限制派工或仅讨论方案'), continuation: t('查询、续办或改向，未新建'),
    restricted: t('运行权限受限，未启用协作'), missing: t('本轮没有可用的协作工具'), disabled: t('协作依赖的工具已停用'),
    no_team: t('缺少可指挥的直属下属'), no_receipt: t('未收到正式计划编号'),
    other_action: t('有其他操作记录，未核实到新计划'),
  }
  return labels[outcome] || t('未核实')
}

export function Decisions({ items, jump, open, disabled }: {
  items: PlanDecision[]; jump: SwarmJump; open: (id: string) => void; disabled: boolean
}) {
  const groups = useStore(s => s.groups)
  if (!items.length) return null
  const modes: Record<string, string> = {
    explicit: t('指定协作'), parallel: t('自动识别'), declined: t('限制派工'), continuation: t('已有工作或讨论'),
  }
  const channel = (v: PlanDecision) => v.transport === 'bridge' ? 'Antigravity · coord' : v.transport === 'mcp' ? 'MCP' : t('工具不可用')
  return <details className={cn(card,'group mb-3 text-[13px]')}>
    <summary className="flex min-h-11 cursor-pointer list-none items-center gap-2 px-3 py-2 [&::-webkit-details-marker]:hidden">
      <ClipboardList className="size-4 shrink-0 text-muted-foreground" />
      <span className="shrink-0 font-medium">{t('立项记录')}</span>
      <span className={cn(sub,'min-w-0 flex-1 truncate')}>{items[0].name} · {decisionLabel(items[0].outcome)}</span>
      <ChevronDown className="size-4 shrink-0 text-muted-foreground group-open:rotate-180" />
    </summary>
    <ul className="max-h-[45dvh] divide-y overflow-y-auto border-t px-3 [overflow-wrap:anywhere]">
      {items.map(v => <li key={v.groupId+':'+v.sourceSeq+':'+v.lead} className="flex flex-wrap items-center gap-x-4 gap-y-1 py-2.5">
        <div className="min-w-0 flex-1 basis-56">
          <p className="font-medium">{v.name} · {decisionLabel(v.outcome)}</p>
          <div className={sub}>{timestamp(v.updatedAt)} · {modes[v.mode]} · {channel(v)}{v.urgent && ' · ' + t('紧急派工')}</div>
          <button className="max-w-full py-0.5 text-left text-xs text-brand hover:underline" onClick={() => jump(v.groupId,v.sourceSeq)}>
            {groups.find(g => g.id === v.groupId)?.name || t('原始指令')} #{v.sourceSeq} ↗
          </button>
        </div>
        {v.runId && <button type="button" className={cn(button,'max-w-full font-mono text-xs')} disabled={disabled} onClick={() => open(v.runId!)}>
          {v.runId}<ArrowUpRight className="size-3.5" />
        </button>}
      </li>)}
    </ul>
  </details>
}

export function Adopt({ teams, busy, control, close }: {
  teams: SwarmTeam[]; busy: boolean; control: SwarmControl; close: () => void
}) {
  const [lead, setLead] = useState(teams[0]?.lead || '')
  const [goal, setGoal] = useState('')
  const [cards, setCards] = useState<Task[]>()
  const [selected, select] = useState<string[]>([])
  const [version, refresh] = useState(0)
  const [error, setError] = useState('')
  const team = teams.filter(v => v.lead === lead)
  const gid = team[0]?.groupId
  useEffect(() => {
    const ac = new AbortController()
    setCards(undefined)
    select([])
    setError('')
    if (!gid) return
    api<{tasks: unknown[]}>('GET', '/groups/' + encodeURIComponent(gid) + '/tasks?status=all', undefined, {signal: ac.signal})
      .then(res => {
        if (!ac.signal.aborted) setCards(normalizeTasks(res.tasks).filter(x => !x.swarmId && x.groupId === gid))
      }, e => { if (!ac.signal.aborted) setError(errorText(e)) })
    return () => ac.abort()
  }, [gid, version])
  const worker = (id?: string) => !!id && team.some(p => p.worker === id)
  const reason = (x: Task) => {
    if (x.freezeReason) return t('任务已冻结')
    if (!worker(x.assignee?.id) || (x.leadId && x.leadId !== lead)) return t('负责人不在当前直属团队')
    if ((x.independentReview || x.risk === 'high') && (!worker(x.reviewerId) || x.reviewerId === x.assignee?.id)) return t('请先指定独立审核人')
    if (x.status === 'done' && (!x.deliverySeq || x.deliveredBy !== x.assignee?.id)) return t('缺少有效交付')
    if (!x.dependsOn || x.dependsOn.some(id => !cards?.some(up => up.id === id && up.status === 'done'))) return t('前置任务未完成或无法核对')
    return ''
  }
  const chosen = cards?.filter(c => c.groupId === gid && selected.includes(c.id)) || []
  const missing = chosen.some(c => c.dependsOn?.some(id => !selected.includes(id)))
  const canSubmit = !busy && !!gid && !!goal.trim() && !!chosen.length && chosen.length <= 32 &&
    chosen.every(c => !reason(c)) && !missing
  async function submit() {
    if (!canSubmit) return
    const tasks = chosen.map(c => ({ id: c.id, scopeVersion: c.scopeVersion!, updatedAt: c.updatedAt }))
    if (await control({ action:'adopt', lead, goal: goal.trim(), tasks })) close()
  }
  return <form className="min-w-0 space-y-3 text-[13px]" onSubmit={e => { e.preventDefault(); void submit() }}>
    <div className="flex items-center justify-between gap-3">
      <h2 className="text-lg font-semibold">{t('接管已有任务')}</h2>
      <button type="button" disabled={busy} className={button} onClick={close} aria-label={t('关闭')}><X className="size-4" /></button>
    </div>
    <p className={sub}>{t('保留原卡、进度和审核要求。接管时不会重新派工或唤醒成员，后续按协作规则跟进。')}</p>
    <div className={cn(card,'space-y-3 p-4')}>
      <label className="block space-y-1.5"><span>{t('协作主管')}</span>
        <select value={lead} disabled={busy} onChange={e => setLead(e.target.value)} className={input}>
          {[...new Map(teams.map(m => [m.lead,m.name])).entries()].map(([id,name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </label>
      <label className="block space-y-1.5"><span>{t('本次目标')}</span>
        <textarea className={input} required rows={2} maxLength={300} value={goal} onChange={e => setGoal(e.target.value)} placeholder={t('写清希望拿到的最终成果')} />
      </label>
    </div>
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h3 className="font-medium">{t('工作区任务 · 已选 {n}/32', { n: chosen.length })}</h3>
      <button type="button" className={button} disabled={busy} onClick={() => refresh(n => n + 1)}><RefreshCw className="size-3.5" />{t('刷新任务')}</button>
    </div>
    {error ? <p role="alert" className="text-destructive">{error}</p> :
      !gid || cards?.length === 0 ? <p className={sub}>{t('这个工作区没有可选的普通任务。')}</p> :
      !cards ? <p className={sub}>{t('加载中')}</p> :
      <div className={cn(card,'max-h-[50dvh] divide-y overflow-y-auto px-3')}>
        {cards.map(c => {
          const disabled = reason(c)
          const picked = selected.includes(c.id)
          return <label key={c.id} className="flex min-w-0 items-start gap-3 py-3 [overflow-wrap:anywhere]">
            <input type="checkbox" className="mt-1 size-4 shrink-0 accent-current" checked={picked}
              disabled={busy || !!disabled || (!picked && selected.length >= 32)}
              onChange={() => select(picked ? selected.filter(id => id !== c.id) : [...selected,c.id])} />
            <span className="min-w-0 flex-1">
              <span className="block font-medium">{c.title}</span>
              <span className={sub}>{c.assignee?.name || t('未指派')} · {t(STATUS_LABEL[c.status])} · {timestamp(c.updatedAt)}</span>
              {!!c.progress && <span className={cn(sub,'block')}>{c.progress}</span>}
              {!!c.dependsOn?.length && <span className={cn(sub,'block')}>{t('前置任务')} · {c.dependsOn.map(id => cards.find(v => v.id === id)?.title || id).join(' / ')}</span>}
              {disabled && <span className="block text-xs text-amber-700 dark:text-amber-400">{disabled}</span>}
            </span>
          </label>
        })}
      </div>}
    {missing && <p role="alert" className="text-destructive">{t('请同时选择已完成的前置任务。')}</p>}
    <button className={primary} type="submit" disabled={!canSubmit}>{t('接管所选任务')}</button>
  </form>
}
