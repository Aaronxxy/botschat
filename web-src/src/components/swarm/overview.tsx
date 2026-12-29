import { useState } from 'react'
import { ArrowRight, ChevronDown, CircleAlert, GitBranch, Timer, UsersRound } from 'lucide-react'
import { useConfirm } from '@/components/pichat/confirm'
import { errorText } from '@/lib/api'
import { updateTask } from '@/lib/store'
import { t } from '@/lib/t'
import { cn } from '@/lib/utils'
import {
  closedStep, dependants, handoffStage, inputFiles, needsAttention, stepCounts, stepOwner, terminal,
  type SwarmControl, type SwarmJump, type SwarmStep, type SwarmTeam, type SwarmViewData,
} from '@/lib/swarm'
import { button, card, clock, dispatchLabel, Files, input, Jobs, names, reason, Status, sub, timestamp } from './common'

import { Execution, RunBrief } from './execution'

export interface Details {
  data: SwarmViewData
  teams: SwarmTeam[]
  control: SwarmControl
  busy: boolean
  jump: SwarmJump
  board: (step: string) => void
}

function FreezeStep({ data, step, busy }: Pick<Details, 'data' | 'busy'> & { step: SwarmStep }) {
  const { ask, dialog } = useConfirm()
  const [message, setMessage] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  if (!step.taskId || data.run.state === 'cancelled' || step.state === 'skipped') return null
  const frozen = step.state === 'frozen'
  const title = frozen ? t('核对后解除冻结') : t('冻结任务')
  const submit = async () => {
    if (!step.taskId || !await ask({ title: title + ' · ' + step.key, confirmText: title, destructive: !frozen,
      description: frozen ? t('解除后仍需重新派工和核验。') : t('相关下游结果将标记为待重验。请另行确认外部作业是否停止。') })) return
    setSaving(true)
    setError('')
    try {
      await updateTask({ id: step.taskId, groupId: data.run.groupId, scopeVersion: step.scopeVersion }, { freezeReason: frozen ? '' : message.trim() })
      setMessage('')
      window.dispatchEvent(new CustomEvent('pichat:swarm', { detail: data.run.id }))
    } catch (e) {
      setError(errorText(e))
    } finally {
      setSaving(false)
    }
  }
  return <div className="flex min-w-0 flex-wrap gap-2">
    {!frozen && <input className={cn(input, 'min-w-0 flex-1 basis-36 py-1')} value={message} onChange={e => setMessage(e.target.value)}
      aria-label={t('冻结原因')} placeholder={t('冻结原因')} maxLength={300} />}
    <button className={button} disabled={busy || saving || (!frozen && !message.trim())} onClick={submit}>{title}</button>
    {error && <div role="alert" className="w-full text-destructive">{error}</div>}
    {dialog}
  </div>
}

function StepActions({ step, data, teams, control, busy }: Details & { step: SwarmStep }) {
  const { ask, dialog } = useConfirm()
  const [worker, setWorker] = useState('')
  const { run } = data
  if (closedStep(step) || terminal(run.state)) return null
  const others = teams.filter(m => m.lead === run.lead && m.worker !== step.worker && m.worker !== step.reviewer)
  const runAction = async (action: string, title: string, replaceReviewer = false) => {
    const dropped = action === 'skip' ? [step, ...dependants(run.steps, step.key)].filter(s => !closedStep(s)).map(s => s.key) : []
    const description = [
      dropped.length ? t('一并跳过以下步骤：{keys}', { keys: dropped.join(', ') }) : '',
      action === 'reassign' ? t('旧任务会归档，由新执行者重新接单。') : '',
      t('请先核实已有作业。正在运行的外部进程不会自动停止。'),
    ].filter(Boolean).join('\n')
    if (await ask({ title: title + ' · ' + step.key, description, confirmText: title, destructive: action === 'skip' })) {
      await control({ action, step: step.key, worker: action === 'reassign' && !replaceReviewer ? worker : undefined, reviewer: replaceReviewer ? worker : undefined })
    }
  }
  const retry = ['queued', 'review', 'stale', 'blocked'].includes(step.state) && run.state === 'running'
  const retryLabel = ['queued', 'review'].includes(step.state) ? t('重发通知') : t('重新派工')
  return <div className="flex flex-wrap gap-2 border-t pt-3">
    {step.state !== 'frozen' && !!others.length && <div className="flex min-w-0 flex-wrap gap-2">
      <select className={cn(input, 'w-auto max-w-48 py-1 text-[13px]')} disabled={busy} value={worker} onChange={e => setWorker(e.target.value)} aria-label={t('替换成员')}>
        <option value="">{t('替换成员')}</option>
        {others.map(o => <option value={o.worker} key={o.worker}>{o.workerName}</option>)}
      </select>
      <button className={button} disabled={busy || !worker} onClick={() => runAction('reassign', t('改派'))}>{t('改派')}</button>
      {step.reviewer && <button className={button} disabled={busy || !worker} onClick={() => runAction('reassign', t('更换审核人'), true)}>{t('更换审核人')}</button>}
    </div>}
    {retry && <button className={button} disabled={busy} onClick={() => runAction('retry', retryLabel)}>{retryLabel}</button>}
    <button className={cn(button, 'text-destructive')} disabled={busy} onClick={() => runAction('skip', t('跳过分支'))}>{t('跳过分支')}</button>
    {dialog}
  </div>
}

export function StepDetail(props: Details & { step: SwarmStep }) {
  const { step: v, data, jump, board } = props
  const { run } = data
  const name = names(data)
  const files = data.files.filter(f => f.taskId === v.taskId && f.seq === v.deliverySeq)
  const inputs = inputFiles(data, v)
  const jobs = data.jobs.filter(j => j.taskId === v.taskId)
  const notice = data.notices.concat(data.events.filter(e => e.dispatch === 'closed' && closedStep(v))).findLast(e => e.step === v.key && e.taskId === v.taskId && ['assign', 'review', 'rework', 'continue'].includes(e.kind))
  return <div className="flex min-w-0 flex-col gap-2.5 text-[13px] [overflow-wrap:anywhere]">
    {v.brief && <p className="whitespace-pre-wrap text-body">{v.brief}</p>}
    <div className="flex flex-wrap gap-x-4 gap-y-1">
      <span>{t('执行者')} · {name(v.worker)}</span>
      {v.reviewer && <span>{t('独审')} · {name(v.reviewer)}</span>}
      {v.risk === 'high' && <strong className="text-amber-700 dark:text-amber-400">{t('高风险')}</strong>}
      {v.scopeVersion && <span>v{v.scopeVersion} · {v.imported ? t('接管已有任务') : t('第 {n} 次派工', { n: v.attempt })}</span>}
    </div>
    {v.taskId && <div className={cn(sub, 'flex flex-wrap items-center gap-x-3')}>
      <span className="font-mono">{v.taskId}</span>
      {notice && <span>{dispatchLabel(notice)}</span>}
      {notice?.seq && <button className="text-brand hover:underline" onClick={() => jump(run.groupId, notice.seq!)}>{t('查看通知')} #{notice.seq}</button>}
      {v.deliverySeq && <button className="text-brand hover:underline" onClick={() => jump(run.groupId, v.deliverySeq!)}>{t('交付原文')} #{v.deliverySeq}</button>}
    </div>}
    {v.needs.length > 0 && <div className="space-y-1.5">
      <div className={sub}>{t('前置交付')}</div>
      {v.needs.map((k, i) => {
        const up = run.steps.find(x => x.key === k)
        const bound = v.inputs?.[i]
        return <div key={k} className="flex flex-wrap items-center gap-2">
          <span>{k} · {up?.title}</span>
          {up && <Status step={up} />}
          {bound && <button className="text-brand hover:underline" onClick={() => jump(run.groupId, bound.deliverySeq)}>
            {t('绑定版本')} v{bound.scopeVersion} · #{bound.deliverySeq}
          </button>}
        </div>
      })}
      <Files data={data} files={inputs} jump={jump} />
    </div>}
    {!!v.outputs?.length && <div className={sub}>{t('同批次交付')} · {v.outputs.join(' + ')}</div>}
    <Files data={data} files={files} jump={jump} />
    <Jobs jobs={jobs} />
    <div className="flex flex-wrap items-center justify-between gap-2">
      <button type="button" className="inline-flex items-center gap-1 py-1 text-brand hover:underline" onClick={() => board(v.key)}>{t('查看步骤记录')} <ArrowRight className="size-3.5" /></button>
      {v.due && run.state === 'running' ? <span className={sub}>{t('下次检查')} · {timestamp(v.due)}</span> : null}
    </div>
    <Execution {...props} key={v.taskId || v.key} />
    <StepActions {...props} />
    <FreezeStep {...props} />
  </div>
}

export function Overview(props: Details) {
  const { data, board } = props
  const { run, events } = data
  const name = names(data)
  const counts = stepCounts(run.steps)
  const children = new Map(data.children?.map(c => [c.step, c]))
  const stagesByKey = new Map(run.steps.map(v => [v.key, handoffStage(v, data.notices, children.get(v.key))]))
  const inStage = (stage: string) => run.steps.filter(v => stagesByKey.get(v.key) === stage && !needsAttention(v)).length
  const delayed = inStage('pending'), onHold = inStage('held'), split = inStage('split')
  const delegated = inStage('delegated'), returned = inStage('returned'), reassign = inStage('reassign'), paused = inStage('paused')
  const labels = {
    pending: t('等待通知'), held: t('未唤醒'), supervisor: t('待主管接单'), split: t('已接单，待拆分'),
    delegated: t('已向下派工'), returned: t('待主管汇总'), reassign: t('待重新分派'), paused: t('子协作已暂停'),
  }
  const stages = [...new Set(run.steps.map(v => v.stage))].sort((a, b) => a - b)
  const latest = events.findLast(e => e.kind === 'done' && run.steps.some(v => e.taskId === v.taskId && e.seq === v.deliverySeq && v.state === 'done'))
  const upcoming = run.steps.filter(v => v.due && ['doing', 'queued', 'review'].includes(v.state)).sort((a, b) => a.due! - b.due!)[0]
  const affected = (s: SwarmStep) => run.steps.filter(v => v.state === 'waiting' && v.needs.includes(s.key))
  const blockers = run.steps.filter(needsAttention)
  // Move actionable work to the top without changing the dependency order in the plan.
  const priority = (v: SwarmStep) => needsAttention(v) ? 0 : ['doing', 'review'].includes(v.state) ? 1 : v.state === 'queued' ? 2 : closedStep(v) ? 4 : 3
  const outside = data.jobs.filter(j => ['queued', 'running', 'lost'].includes(j.state) && !run.steps.some(v => v.taskId === j.taskId && !closedStep(v) && !needsAttention(v)))
  const held = data.notices.filter(e => e.dispatch === 'held' || (e.dispatch === 'pending' && !!e.reason))
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})
  return <div className="space-y-4">
    <div className={cn(card, 'space-y-3 p-4')}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-baseline gap-2">
          <span className="text-[25px] font-semibold leading-tight tracking-tight tabular-nums">{counts.done}<span className="text-lg font-normal text-muted-foreground"> / {run.steps.length}</span></span>
          <span className={sub}>{t('步骤已完成')}</span>
        </div>
        <span className={cn(sub, 'inline-flex items-center gap-1.5')}><UsersRound className="size-3.5" />{t('主管')} · {name(run.lead)}</span>
      </div>
      <div className="h-1.5 overflow-hidden rounded-full bg-muted-foreground/20" role="progressbar" aria-label={t('步骤已完成')} aria-valuemin={0} aria-valuemax={run.steps.length} aria-valuenow={counts.done}>
        <div className="h-full rounded-full bg-emerald-500" style={{width: `${run.steps.length ? 100 * counts.done / run.steps.length : 0}%`}} />
      </div>
      <div className="flex flex-wrap gap-x-4 gap-y-2 text-[13px]">
        {[[t('执行中'), counts.doing - split - delegated - returned - reassign - paused], [t('待接单'), counts.queued - delayed - onHold], [t('等待中'), counts.waiting], [t('待独审'), counts.review], [t('需处理'), counts.blocked + onHold], [t('待拆分'), split], [labels.delegated, delegated], [labels.returned, returned], [labels.reassign, reassign], [labels.paused, paused], [labels.pending, delayed], [t('已跳过'), counts.skipped]].map(([label, n], i) =>
          i < 3 || n ? <span key={label} className={cn('text-muted-foreground', i === 4 && 'text-amber-700 dark:text-amber-400')}>{label} <b className="font-semibold text-foreground tabular-nums">{n}</b></span> : null)}
      </div>
      {(latest || (run.state === 'running' && upcoming)) && <div className="space-y-1.5 border-t pt-3 text-[13px]">
        {run.state === 'running' && upcoming && <div className="flex items-start gap-2"><Timer className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
          <span>{t('下次检查')} <strong>{timestamp(upcoming.due)}</strong> · {upcoming.key}</span>
        </div>}
        {latest && <button className="flex flex-wrap gap-x-2 text-left hover:underline" onClick={() => board(latest.step!)}>
          <span className="text-emerald-700 dark:text-emerald-400">{t('最近验收')}</span>
          <span>{latest.step} · {run.steps.find(v => v.key === latest.step)?.title} · #{latest.seq}</span>
        </button>}
      </div>}
    </div>
    <RunBrief data={data} />
    {(blockers.length > 0 || held.length > 0 || outside.length > 0) && <div className="space-y-2 rounded-card border border-amber-500/30 bg-amber-500/5 p-3 text-[13px]">
      <div className="flex items-center gap-2 font-medium"><CircleAlert className="size-4" />{t('需处理')}</div>
      {blockers.map(v => <button key={v.key} className="block text-left hover:underline" onClick={() => board(v.key)}>{v.key} · {v.title} · {v.state === 'stale' ? t('请重新核对上游版本') : reason(v.reason) || v.progress || t('跟进后暂无新证据')}</button>)}
      {held.map(e => <p key={e.id}>{e.step} · {dispatchLabel(e)}</p>)}
      {!!outside.length && <><p>{t('以下作业尚未确认停止，请核对执行端。')}</p><Jobs jobs={outside} /></>}
    </div>}
    {stages.map(stage => <section key={stage}>
      <h3 className="mb-2 flex items-center gap-2 text-[14px] font-semibold">
        <GitBranch className="size-4" />{stages.length > 1 ? t('阶段 {n}', { n: stage }) : t('工作线')}
      </h3>
      <div className={cn(card, 'divide-y')}>
        {run.steps.filter(v => v.stage === stage).sort((a,b) => priority(a)-priority(b)).map(v => {
          const pending = v.needs.filter(k => run.steps.find(s => s.key === k)?.state !== 'done')
          const waiting = !closedStep(v) ? affected(v) : []
          const phase = stagesByKey.get(v.key)
          const pendingNotice = phase === 'pending' && data.notices.findLast(e => e.step === v.key && e.taskId === v.taskId && e.dispatch === 'pending' && ['assign', 'continue'].includes(e.kind))
          return <details key={v.key} className="group/step min-w-0" onToggle={e => {
            if (e.target !== e.currentTarget) return
            const open = e.currentTarget.open
            setExpanded(prev => prev[v.key] === open ? prev : { ...prev, [v.key]: open })
          }}>
            <summary className="flex cursor-pointer list-none items-start gap-2.5 p-3.5 hover:bg-accent/35">
              <span className="mt-0.5 min-w-7 max-w-[24%] rounded-md bg-muted px-1.5 py-1 text-center font-mono text-xs font-semibold [overflow-wrap:anywhere]">{v.key}</span>
              <div className="min-w-0 flex-1 space-y-1 [overflow-wrap:anywhere]">
                <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
                  <span className="text-[14px] font-medium">{v.title}</span><Status step={v} label={phase ? labels[phase] : undefined} />
                </div>
                <div className={cn(sub, 'flex flex-wrap gap-x-3')}>
                  <span>@{name(stepOwner(v))}</span>
                  {pendingNotice && <span>{dispatchLabel(pendingNotice)}</span>}
                  {v.team && !v.child && v.state === 'queued' && <span>{t('接单后由主管分派给直属成员')}</span>}
                  {v.reason && <span>{reason(v.reason)}{v.reason === 'inputs' ? ' · ' + pending.join(', ') : ''}</span>}
                  {waiting.length > 0 && <span>{t('{keys} 等待此步骤', { keys: waiting.map(x => x.key).join(', ') })}</span>}
                  {v.deliverySeq ? <span>#{v.deliverySeq} · v{v.scopeVersion}</span> : null}
                </div>
                {v.progress && <p className="text-[13px] leading-5 text-body"><span className={sub}>{clock(v.progressAt)} · {v.state === 'doing' && t('自报')} </span>{v.progress}</p>}
              </div>
              <ChevronDown className="mt-1 size-4 shrink-0 text-muted-foreground group-open/step:rotate-180" />
            </summary>
            {expanded[v.key] && <div className="px-3.5 pb-3.5"><StepDetail {...props} step={v} /></div>}
          </details>
        })}
      </div>
    </section>)}
  </div>
}
