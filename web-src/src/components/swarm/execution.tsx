import { useState } from 'react'
import { ArrowUpRight, GitBranch, Plus, UsersRound, X } from 'lucide-react'
import { useConfirm } from '@/components/pichat/confirm'
import { t } from '@/lib/t'
import { cn } from '@/lib/utils'
import { terminal, type HelperSpace, type SwarmHelper, type SwarmStep, type SwarmViewData } from '@/lib/swarm'
import { button, card, input, names, primary, stateLabel, sub, timestamp } from './common'
import type { Details } from './overview'
import { Plan } from './plan'

type Scope = Details & { step: SwarmStep }

export function RunBrief({ data }: { data: SwarmViewData }) {
  const { run, children, facts } = data
  const summary = run.narrative
  const name = names(data)
  const gate = run.steps.find(s => s.key === facts?.gate)
  const lost = data.helpers?.filter(h => h.state === 'unknown') || []
  if (!summary && !run.narrator && !run.stalled && !gate && !children?.length && !lost.length) return null
  return <section className={cn(card, 'min-w-0 space-y-2.5 p-3.5 text-[13px]')}>
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
      <h3 className="font-semibold">{t('进度摘要')}</h3>
      {run.narrator && <span className={sub}>{name(run.narrator)} · {summary ? timestamp(summary.at) : t('等待首次更新')}</span>}
      {summary && summary.through !== run.pulse && <span className={sub}>{t('此后已有变化')}</span>}
    </div>
    {run.stalled && <p className="rounded-control bg-amber-500/10 px-2.5 py-2">{t('整轮缺少新进展，请核对阻塞、作业退出状态和下一位负责人。')}</p>}
    {!!lost.length && <p className="text-amber-700 dark:text-amber-400">{t('失联待核实')} · {lost.map(h => h.step + ' / ' + h.name).join(' · ')}</p>}
    {summary && <p className="whitespace-pre-wrap leading-relaxed">{summary.text}</p>}
    {facts?.report && (!summary || summary.through !== run.pulse) &&
      <p><span className={sub}>{t('成员自报')} · {facts.report.step} · {timestamp(facts.report.at)} </span>{facts.report.text}</p>}
    {gate && <p className="leading-relaxed">{t('{n} 个步骤等待 {key} 的交付', {n:facts!.waitingOnGate, key:gate.key})} · {gate.title} · {name(gate.worker)}</p>}
    {children?.map(c => <a key={c.step} className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 border-t pt-2 hover:text-brand" href={c.id ? '#/tasks/swarm/' + encodeURIComponent(c.id) : undefined}>
      <GitBranch className="size-3.5" />
      <span className="font-medium">{t('子协作')} · {c.step} · {name(run.steps.find(s=>s.key===c.step)?.worker)}</span>
      <span className={sub}>{stateLabel(c.state)} {c.blocked > 0 && ' · ' + t('受阻') + ' ' + c.blocked} {c.skipped > 0 && ' · ' + t('已跳过') + ' ' + c.skipped}</span>
      <span className="ml-auto flex items-center gap-1.5 tabular-nums">{c.done} / {c.total}<ArrowUpRight className="size-3.5" /></span>
      {!!c.workers?.length && <span className="basis-full [overflow-wrap:anywhere]">{c.state === 'cancelled'
        ? t('原负责人 {names}', { names: c.workers.join(' · ') })
        : t('已分派给 {names}', { names: c.workers.join(' · ') })}</span>}
      {c.state === 'running' && c.queued !== undefined && <span className={cn(sub, 'basis-full')}>
        {t('待接单 {queued} · 执行中 {doing} · 待审核 {review}', { queued: c.queued, doing: c.doing ?? 0, review: c.review ?? 0 })}
      </span>}
    </a>)}
  </section>
}

function HelperRow({ helper: h, step, busy, control, data }: Scope & { helper: SwarmHelper }) {
  const { ask, dialog } = useConfirm()
  const label = {
    queued:t('排队中'), running:t('执行中'), stopping:t('等待退出'), cancelled:t('已取消'), done:t('已返回'),
    failed:t('执行失败'), unknown:t('失联待核实'),
  }[h.state]
  const release = async () => {
    const unknown = h.state === 'unknown'
    if (await ask({title:unknown ? t('已在原主机确认进程退出？') : t('停止临时执行者？'),
      description:unknown ? t('仍在运行时释放名额可能导致重复写入。仅在确认停止后继续。') : t('排队中的分工将取消。已启动的进程要等 Listener 确认退出。'),
      destructive:true, confirmText:unknown ? t('确认已退出') : t('请求停止')})) {
      await control({action:'release',taskId:h.taskId,step:h.step,helper:h.id})
    }
  }
  return <div className="min-w-0 space-y-1.5 border-t py-2.5">
    <div className="flex min-w-0 flex-wrap items-center gap-2">
      <strong className="font-medium">{h.name}</strong>
      <span className={cn(sub, (h.state === 'failed' || h.state === 'unknown') && 'text-amber-700 dark:text-amber-400')}>{label} · {timestamp(h.updatedAt)}</span>
      {h.taskId !== step.taskId && <span className={sub}>{t('旧任务')} · {names(data)(h.agentId)}</span>}
      {['running','queued','unknown'].includes(h.state) &&
        <button disabled={busy} className={cn(button,'ml-auto text-xs')} onClick={release}>{h.state === 'unknown' ? t('核实退出') : t('请求停止')}</button>}
    </div>
    <p className={sub}>{h.workspace}{h.model && ' · ' + h.model}{h.fork && ' · ' + t('继承自 {key}',{key:h.fork})} · <code>{h.id}</code></p>
    {h.branch && <code className="block text-xs">{h.branch}</code>}
    {(h.result || h.brief) && <details className="space-y-1.5">
      <summary className="cursor-pointer text-brand">{t('分工与结果')}</summary>
      {h.brief && <p className={cn(sub,'whitespace-pre-wrap')}>{h.brief}</p>}
      {h.result && <p className="whitespace-pre-wrap rounded-control bg-muted p-2">{h.result}</p>}
    </details>}
    {dialog}
  </div>
}

function NewHelpers({ data, step, busy, control, close }: Scope & { close: () => void }) {
  const [workspace, setWorkspace] = useState<HelperSpace>('empty')
  const [fork, setFork] = useState('')
  const [pieces,setPieces] = useState([{name:'',brief:''}])
  const patch = (i: number, value: Partial<typeof pieces[number]>) => setPieces(pieces.map((p,j)=>i===j ? {...p,...value} : p))
  const limit = Math.min(8,32 - (data.helpers?.length ?? 0))
  return <form className="min-w-0 space-y-3 rounded-control bg-muted/40 p-3" onSubmit={async e => {
    e.preventDefault()
    if (await control({ action:'spawn',step:step.key,taskId:step.taskId,pieces,workspace,fork })) close()
  }}>
    <p className={sub}>{t('临时执行者在负责人的主机上独立运行，占用协作名额和模型额度。结果交还负责人核验，不加入组织。')}</p>
    <div className="grid min-w-0 gap-2 overflow-clip @min-[560px]:grid-cols-2">
      <label className="min-w-0 space-y-1"><span>{t('工作目录')}</span>
        <select className={input} value={workspace} onChange={e => setWorkspace(e.target.value as HelperSpace)}>
          <option value="empty">{t('独立空目录')}</option>
          <option value="worktree">{t('Git worktree（独立分支）')}</option>
          <option value="clone">{t('Git clone（独立仓库）')}</option>
        </select>
      </label>
      <label className="min-w-0 space-y-1"><span>{t('上下文快照')}</span>
        <select className={input} value={fork} onChange={e => setFork(e.target.value)}>
          <option value="">{t('不附加上下文')}</option>
          {[step.key,...step.needs].map(key => <option key={key} value={key}>{key} · {data.run.steps.find(s => s.key===key)?.title}</option>)}
        </select>
      </label>
    </div>
    {workspace !== 'empty' && <p className={sub}>{t('从本机已提交的 HEAD 创建。独立目录保留供验收，不会自动合并、推送或删除。')}</p>}
    {pieces.map((p,i) => <fieldset className="min-w-0 space-y-2" key={i}>
      <div className="flex min-w-0 items-center gap-2">
        <input className={input} aria-label={t('执行者短名')} placeholder={t('英文短名，例如 parser')} required maxLength={32} pattern={'[A-Za-z0-9][A-Za-z0-9_\\-]{0,31}'} value={p.name} onChange={e=>patch(i,{name:e.target.value})} />
        {pieces.length>1 && <button type="button" aria-label={t('移除此分工')} onClick={()=>setPieces(pieces.filter((_,j)=>i!==j))} className={button}><X className="size-4" /></button>}
      </div>
      <textarea className={input} rows={2} aria-label={t('临时分工')} placeholder={t('范围、禁改项、数据截止日和验收标准')} value={p.brief} maxLength={1500} required onChange={e=>patch(i,{brief:e.target.value})}/>
    </fieldset>)}
    <div className="flex flex-wrap items-center gap-2">
      <button className={button} type="button" disabled={pieces.length>=limit} onClick={()=>setPieces([...pieces,{name:'',brief:''}])}><Plus className="size-3.5"/>{t('添加分工')}</button>
      <button className={cn(button,'ml-auto')} type="button" onClick={close}>{t('取消')}</button>
      <button className={primary} disabled={busy || pieces.length>limit || pieces.some(p=>!p.brief.trim())}>{t('派出临时执行者')}</button>
    </div>
  </form>
}

export function Execution(props: Scope) {
  const { data, step, teams, busy, control } = props
  const [mode,set] = useState<'branch' | 'spawn' | ''>('')
  const helpers = (data.helpers || []).filter(h=>h.step===step.key)
  const branch = step.taskId && data.models?.[step.worker]?.branches?.[step.taskId]
  const child = data.children?.find(c=>c.step===step.key)
  const liveHelpers = helpers.some(h => ['queued','running','stopping','unknown'].includes(h.state))
  const canSplit = data.run.state === 'running' && !data.directionPending && !!step.taskId && step.state === 'doing' &&
    !step.deliverySeq && (!child || terminal(child.state)) && !data.jobs.some(j => j.taskId === step.taskId && ['queued','running'].includes(j.state))
  const team = teams.filter(t=>t.lead===step.worker)
  const mustDelegate = step.team && (!child || child.state === 'cancelled')
  const canBranch = team.length > 0 && (!child || child.state === 'cancelled') && !liveHelpers && (data.run.parent?.depth ?? 0) < 6
  return <>
    {(branch || step.fork || (step.workspace && step.workspace !== 'inherit')) &&
      <p className={sub}>{step.fork && t('继承自 {key}',{key:step.fork})} {step.workspace && step.workspace !== 'inherit' && 'Git ' + step.workspace} {branch && <code>{branch}</code>}</p>}
    {!!helpers.length && <div>
      <h4 className="py-1 font-medium">{t('临时执行者')} · {helpers.length}</h4>
      {helpers.map(h=><HelperRow key={h.id} {...props} helper={h} />)}
    </div>}
    {canSplit && <div className="min-w-0 space-y-2">
      <div className="flex flex-wrap gap-2">
        {canBranch && <button className={button} disabled={busy} aria-expanded={mode==='branch'} onClick={()=>set(mode==='branch'?'':'branch')}><GitBranch className="size-3.5"/>{t('拆给直属团队')}</button>}
        {!mustDelegate && <button disabled={busy || (data.helpers?.length || 0) >= 32} className={button} aria-expanded={mode==='spawn'} onClick={()=>set(mode==='spawn'?'':'spawn')}><UsersRound className="size-3.5"/>{t('临时分工')}</button>}
      </div>
      {mode==='branch' && canBranch && <Plan teams={team} busy={busy} control={control} parent={step} close={()=>set('')}/>}
      {mode==='spawn' && !mustDelegate && <NewHelpers {...props} close={()=>set('')}/>}
    </div>}
  </>
}
