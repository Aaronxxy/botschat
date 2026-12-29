import { useMemo } from 'react'
import { fmtTime } from '@/lib/format'
import { t, tp } from '@/lib/t'
import type { Message } from '@/lib/types'
import { attention, closed, executionSummary, goalPath, planPath, sourcePath, type WorkGoal } from '@/lib/work-goals'
import { cn } from '@/lib/utils'
import { progressPath, useWork } from './use-work'

function linked(goals: WorkGoal[], gid: string) {
  const bySource = new Map<number, WorkGoal[]>()
  for (const g of goals) {
    const seqs = new Set<number>()
    for (const p of g.plans) if (p.origin === gid && p.sourceSeq) seqs.add(p.sourceSeq)
    for (const card of g.tasks) {
      if (card.groupId === gid && card.sourceSeq) seqs.add(card.sourceSeq)
      if (card.origin?.groupId === gid) seqs.add(card.origin.seq)
    }
    for (const seq of seqs) bySource.set(seq, [...(bySource.get(seq) ?? []), g])
  }
  return bySource
}

export function useMessageWork(gid: string, messages: Message[]) {
  const sources = messages
    .filter((m) => m.seq > 0 && !m.recalled && m.author?.kind === 'human')
    .slice(-200)
    .map((m) => m.seq)
  const { goals, error } = useWork(sources.length ? progressPath(gid, sources) : '', true)
  return useMemo(() => (error ? new Map<number, WorkGoal[]>() : linked(goals, gid)), [goals, error, gid])
}

function OneGoal({ goal: g, multiple }: { goal: WorkGoal; multiple: boolean }) {
  const results = closed(g.phase) ? g.tasks.filter((x) => x.deliverySeq && !x.freezeReason) : []
  return (
    <div className="flex max-w-full flex-wrap items-baseline gap-x-2 text-xs leading-5 [overflow-wrap:anywhere]">
      <a
        className={cn('line-clamp-2 min-w-0 hover:underline', attention(g.phase) ? 'text-mention-me' : 'text-brand')}
        href={goalPath(g.id)}
      >
        {multiple && <span className="font-medium">{g.title} · </span>}
        {g.summary}
        {!!g.check && <> · {t('下次检查 {time}', { time: fmtTime(g.check) })}</>} ↗
      </a>
      {results.length === 1 && (
        <a className="text-brand hover:underline" href={sourcePath(results[0].groupId, results[0].deliverySeq!)}>
          {t('查看交付')} ↗
        </a>
      )}
    </div>
  )
}

export function MessageProgress({ goals }: { goals: WorkGoal[] }) {
  return (
    <div data-work-progress className="max-w-full">
      <OneGoal goal={goals[0]} multiple={goals.length > 1} />
      {goals.length > 1 && (
        <details>
          <summary className="cursor-pointer text-xs leading-5 text-muted-foreground">
            {tp('另有 {n} 个关联目标', goals.length - 1)}
          </summary>
          {goals.slice(1).map((g) => (
            <OneGoal key={g.id} goal={g} multiple />
          ))}
        </details>
      )}
    </div>
  )
}

export function useRecallWork(gid: string, seq?: number) {
  return useWork(!__PICHAT_DEMO__ && seq ? progressPath(gid, [seq]) : '')
}

export function RecallImpact({ goals, error, loading }: { goals: WorkGoal[]; error?: string; loading: boolean }) {
  if (error) return <span className="block">{t('暂时无法核对关联任务。撤回消息不能保证已开始的工作停止。')}</span>
  if (loading) return <span className="block">{t('正在核对关联任务…')}</span>
  if (!goals.length) return null
  const jobs = executionSummary(goals.flatMap((g) => g.plans))
  return (
    <span className="mt-2 block space-y-2">
      <span className="block font-medium text-foreground">{t('只撤回消息，保留关联任务。已开始的工作不会因此自动停止。')}</span>
      <span className="block">{jobs || t('外部作业是否停止，需另行核实。')}</span>
      <span className="block max-h-[28dvh] space-y-1 overflow-y-auto">
        {goals.map((g) => (
          <span key={g.id} className="block">
            <a className="block text-brand hover:underline" href={goalPath(g.id)}>
              {t('查看任务')} · {g.title} ↗
            </a>
            {g.roots
              .filter((p) => p.state === 'running')
              .map((p) => (
                <a className="block text-brand hover:underline" key={p.id} href={planPath(p.id)}>
                  {t('查看协作，可暂停后续派工')} ↗
                </a>
              ))}
          </span>
        ))}
      </span>
    </span>
  )
}
