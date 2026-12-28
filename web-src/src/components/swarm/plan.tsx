import { useState } from 'react'
import { CirclePause, CirclePlay, Plus, SlidersHorizontal, Square, Trash2, X } from 'lucide-react'
import { useConfirm } from '@/components/pichat/confirm'
import { t } from '@/lib/t'
import { cn } from '@/lib/utils'
import type { SwarmControl, SwarmRun, SwarmSpec, SwarmStep, SwarmTeam } from '@/lib/swarm'
import { button, card, input, primary, sub } from './common'

interface Limits { maxParallel: number; perHost: number }

function Capacity({ value, change }: { value: Limits; change: (l: Limits) => void }) {
  return <div className="flex flex-wrap items-end gap-3 text-[13px]">
    <label className="flex min-w-0 flex-1 flex-col gap-1">{t('并行上限')}
      <select className={input} value={value.maxParallel} onChange={e => change({maxParallel: Number(e.target.value), perHost: Math.min(value.perHost, Number(e.target.value))})}>
        {Array.from({length:10}, (_,i) => <option key={i}>{i+1}</option>)}
      </select>
    </label>
    <label className="flex min-w-0 flex-1 flex-col gap-1">{t('同机上限')}
      <select className={input} value={value.perHost} onChange={e => change({maxParallel:value.maxParallel, perHost:Number(e.target.value)})}>
        {Array.from({length:value.maxParallel}, (_,i) => <option key={i}>{i+1}</option>)}
      </select>
    </label>
  </div>
}

export function Controls({ control, run, busy, enabled }: { control: SwarmControl; run: SwarmRun; busy: boolean; enabled: boolean }) {
  const { ask, dialog } = useConfirm()
  const [settings, setSettings] = useState<Limits | null>(null)
  const paused = run.state === 'paused'
  const stop = async () => {
    if (await ask({ title: t('取消本次协作？'), description: t('未完成的步骤将关闭，保留记录。外部进程需要另行核实停止情况。'), destructive: true, confirmText:t('取消协作') })) {
      await control({action:'cancel'})
    }
  }
  return <div className="space-y-2">
    <div className="flex flex-wrap items-center gap-2">
      <button disabled={busy || !!run.heldByParent || (!enabled && paused)} className={button} onClick={() => control({action:paused ? 'resume' : 'pause'})}>
        {paused ? <CirclePlay className="size-4" /> : <CirclePause className="size-4" />}
        {paused ? t('恢复') : t('暂停')}
      </button>
      <button className={button} aria-expanded={!!settings} onClick={() => setSettings(settings ? null : {maxParallel:run.maxParallel,perHost:run.perHost})}>
        <SlidersHorizontal className="size-3.5" />{t('并行 {n} · 同机 {m}',{ n:run.maxParallel, m:run.perHost })}
      </button>
      <button disabled={busy} className="inline-flex min-h-8 items-center gap-1.5 px-1 text-xs text-muted-foreground hover:text-destructive" onClick={stop}>
        <Square className="size-3" />{t('取消协作')}
      </button>
    </div>
    {settings && <div className={cn(card,'space-y-2 p-3')}>
      <Capacity value={settings} change={setSettings} />
      <p className={sub}>{t('子协作和临时执行者共用上级名额。高负载时推迟新派工，主机未知时按不同成员计数。')}</p>
      <button className={button} disabled={busy || !enabled} onClick={async () => { if (await control({action:'limits',...settings})) setSettings(null) }}>{t('应用上限')}</button>
    </div>}
    {dialog}
  </div>
}

type Draft = SwarmSpec & { files: string }
const initial = (n: number, worker: string, stage = 1): Draft => ({
  key: n < 26 ? String.fromCharCode(65+n) : 'S' + (n+1), title:'', worker, reviewer:'', files:'', needs:[], stage, checkMinutes:30, risk:'low', brief:'',
})

export function Plan({ teams, busy, control, close, parent }: { parent?: SwarmStep; teams: SwarmTeam[]; busy: boolean; control: SwarmControl; close: () => void }) {
  const [lead, setLead] = useState(parent?.worker || teams[0]?.lead || '')
  const [goal, setGoal] = useState(parent?.title || '')
  const [urgent, setUrgent] = useState(false)
  const [narrator, setNarrator] = useState('auto')
  const [limits, setLimits] = useState<Limits>({maxParallel:4,perHost:2})
  const available = teams.filter(m => m.lead === lead)
  const [steps, setSteps] = useState<Draft[]>(() => [initial(0, available[0]?.worker || '')])
  const [next, setNext] = useState(1)
  const [error, setError] = useState('')
  const update = (index: number, delta: Partial<Draft>) => {
    setError('')
    setSteps(steps.map((v,i) => i === index ? {...v,...delta} : v))
  }
  const changeLead = (id: string) => {
    const newTeam = teams.filter(x => x.lead === id)
    setLead(id)
    setNarrator('auto')
    setSteps(steps.map((s,i) => ({...s, team:undefined, worker:newTeam[i % newTeam.length]?.worker || '', reviewer:''})))
  }
  const add = () => {
    setSteps([...steps, initial(next, available[steps.length % available.length]?.worker || '', steps.at(-1)?.stage)])
    setNext(next+1)
  }
  const remove = (i: number) => {
    const key = steps[i].key
    setSteps(steps.filter(v => v.key !== key).map(s => ({...s, needs:s.needs.filter(k => k !== key)})))
  }
  const submit = async () => {
    const plan = steps.map(({files, ...v}) => ({...v, fork: v.fork && v.needs.includes(v.fork) ? v.fork : undefined, outputs: files.split(/[,\n]/).map(f => f.trim()).filter(Boolean)}))
    if (plan.some(s => s.needs.some(k => (plan.find(v => v.key === k)?.stage ?? Infinity) > s.stage))) {
      setError(t('前置步骤不能属于更晚的阶段'))
      return
    }
    if (narrator !== 'auto' && plan.some(v => v.worker === narrator || v.reviewer === narrator)) {
      setError(t('请选择独立的进度协调人'))
      return
    }
    const start = parent ? {action:'branch',step:parent.key,taskId:parent.taskId} : {action:'start',lead,urgent}
    if (await control({...start,narrator,goal:goal.trim(),...limits,steps:plan})) close()
  }
  return <form className="space-y-4 text-[13px]" onSubmit={e => { e.preventDefault(); void submit() }}>
    <div className="flex items-center justify-between">
      <h2 className="text-lg font-semibold">{parent ? t('拆分步骤 {key}',{key:parent.key}) : t('新建协作')}</h2>
      <button type="button" aria-label={t('关闭')} className={button} onClick={close}><X className="size-4" /></button>
    </div>
    {!available.length ? <div className={cn(card,'space-y-3 p-5')}>
      <p>{t('先在 Agent 设置里为主管添加直属下属，并确认工作区和指挥权限。')}</p>
      <a href="#/agents" className="text-brand hover:underline">{t('管理 Agent')} ↗</a>
    </div> : <>
      <div className={cn(card,'space-y-3 p-4')}>
        <label className="block space-y-1.5"><span>{t('本次目标')}</span>
          <textarea className={input} required maxLength={300} rows={2} placeholder={t('写清希望拿到的最终成果')} value={goal} onChange={e => setGoal(e.target.value)} />
        </label>
        <label className="block space-y-1.5"><span>{t('协作主管')}</span>
          <select value={lead} disabled={!!parent} onChange={e => changeLead(e.target.value)} className={input}>
            {[...new Map(teams.map(m => [m.lead,m.name])).entries()].map(([id,name]) => <option key={id} value={id}>{name}</option>)}
          </select>
        </label>
        {!parent && <label className="flex items-start gap-2">
          <input className="mt-1 shrink-0 accent-current" type="checkbox" checked={urgent} onChange={e => setUrgent(e.target.checked)} />
          <span>{t('紧急派工')}<span className={cn(sub,'block')}>{t('跳过消息合并等待，仍遵守权限、额度和并行上限。')}</span></span>
        </label>}
        <label className="block space-y-1.5"><span>{t('进度协调人')}</span>
          <select value={narrator} onChange={e => setNarrator(e.target.value)} className={input}>
            <option value="auto">{t('自动选择独立 PMO')}</option>
            <option value="off">{t('仅用系统统计')}</option>
            {available.map(m => <option value={m.worker} key={m.worker} disabled={steps.some(s => [s.worker,s.reviewer].includes(m.worker))}>{m.workerName}</option>)}
          </select>
        </label>
        <p className={sub}>{t('仅有一名符合条件的 PMO 时自动启用。摘要会使用该成员的模型额度。')}</p>
        <Capacity value={limits} change={setLimits} />
        <p className={sub}>{t('同一阶段按前置交付放行，前一阶段结束后才派下一阶段。文件依赖需要有收发权限的 Listener。')}</p>
      </div>
      {steps.map((v,i) => <fieldset key={v.key} className={cn(card,'min-w-0 space-y-3 p-4')}>
        <div className="flex items-center justify-between gap-3">
          <span className="font-semibold">{t('步骤 {key}',{key:v.key})}</span>
          {steps.length > 1 && <button type="button" className="p-1 text-muted-foreground hover:text-destructive" aria-label={t('移除步骤 {key}',{key:v.key})} onClick={() => remove(i)}><Trash2 className="size-4" /></button>}
        </div>
        <input className={input} aria-label={t('步骤名称')} required maxLength={200} placeholder={t('步骤名称')} value={v.title} onChange={e => update(i,{title:e.target.value})} />
        <textarea className={input} aria-label={t('工作说明')} rows={2} maxLength={2000} placeholder={t('范围、禁改项、数据截止日和验收标准')} value={v.brief} onChange={e => update(i,{brief:e.target.value})} />
        <div className="grid grid-cols-2 gap-3">
          <label className="min-w-0 space-y-1"><span>{t('执行者')}</span>
            <select className={input} value={v.worker} onChange={e => update(i,{worker:e.target.value,team:undefined,reviewer:e.target.value === v.reviewer ? '' : v.reviewer})} required>
              {available.map(m => <option value={m.worker} key={m.worker}>{m.workerName}{!m.online && ' · ' + t('离线')}</option>)}
            </select>
          </label>
          <label className="min-w-0 space-y-1"><span>{t('独审')}</span>
            <select className={input} value={v.reviewer} required={v.risk === 'high'} onChange={e => update(i,{reviewer:e.target.value})}>
              <option value="">{v.risk === 'high' ? t('必须选择') : t('无需独审')}</option>
              {available.filter(m => m.worker !== v.worker).map(m => <option value={m.worker} key={m.worker}>{m.workerName}</option>)}
            </select>
          </label>
          <label className="min-w-0 space-y-1"><span>{t('阶段')}</span>
            <input type="number" min="1" max="32" required value={v.stage || ''} className={input} onChange={e => update(i,{stage:Number(e.target.value)})} />
          </label>
          <label className="min-w-0 space-y-1"><span>{t('检查间隔（分钟）')}</span>
            <input type="number" min="1" max="1440" required value={v.checkMinutes || ''} className={input} onChange={e => update(i,{checkMinutes:Number(e.target.value)})} />
          </label>
        </div>
        {teams.some(m => m.lead === v.worker) && (
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={!!v.team} onChange={e => update(i, { team: e.target.checked })} />
            {t('要求这名主管向直属成员派工并汇总交付')}
          </label>
        )}
        <label className="flex items-center gap-2"><input type="checkbox" checked={v.risk === 'high'} onChange={e => update(i,{risk:e.target.checked ? 'high' : 'low'})} />{t('高风险，需要独立审核')}</label>
        {i > 0 && <div className="space-y-1">
          <p>{t('依赖这些步骤的交付')}</p>
          {steps.slice(0,i).map(p => <label key={p.key} className="flex min-w-0 items-start gap-2 py-1">
            <input className="mt-0.5" type="checkbox" checked={v.needs.includes(p.key)} onChange={e => update(i,{needs:e.target.checked ? [...v.needs,p.key] : v.needs.filter(k=>k!==p.key)})} />
            <span className="[overflow-wrap:anywhere]">{p.key} · {p.title || t('步骤名称')}</span>
          </label>)}
        </div>}
        <details className="min-w-0 space-y-2">
          <summary className="cursor-pointer py-1 text-[13px]">{t('工作目录与上下文')}{v.workspace && v.workspace !== 'inherit' ? ' · Git ' + v.workspace : ''}{v.fork && v.needs.includes(v.fork) && ' · ' + v.fork}</summary>
          <label className="block space-y-1"><span>{t('工作目录')}</span>
            <select className={input} value={v.workspace || 'inherit'} onChange={e => update(i,{workspace:e.target.value as SwarmSpec['workspace']})}>
              <option value="inherit">{t('沿用成员绑定目录')}</option>
              <option value="worktree">{t('Git worktree（独立分支）')}</option>
              <option value="clone">{t('Git clone（独立仓库）')}</option>
            </select>
          </label>
          {v.workspace && v.workspace !== 'inherit' && <p className={sub}>{t('从本机已提交的 HEAD 创建。独立目录保留供验收，不会自动合并、推送或删除。')}</p>}
          <label className="block space-y-1"><span>{t('继承前置步骤')}</span>
            <select className={input} disabled={!v.needs.length} value={v.fork && v.needs.includes(v.fork) ? v.fork : ''} onChange={e => update(i,{fork:e.target.value})}>
              <option value="">{t('不附加上下文')}</option>
              {steps.filter(s => v.needs.includes(s.key)).map(s => <option key={s.key} value={s.key}>{s.key} · {s.title}</option>)}
            </select>
          </label>
          <p className={sub}>{t('只附带所选步骤的进度和有效交付快照，文件仍需单独核验。')}</p>
        </details>
        <label className="block space-y-1"><span>{t('同批次文件名（可选）')}</span>
          <input className={input} placeholder="tier_a_core.npz, tier_b_ext.npz" value={v.files} onChange={e => update(i,{files:e.target.value.replace(/\uFF0C/g,',')})} />
        </label>
      </fieldset>)}
      <button className={cn(button,'w-full border-dashed')} type="button" onClick={add} disabled={steps.length >= 32}><Plus className="size-4" />{t('添加步骤')}</button>
      {error && <p role="alert" className="text-destructive">{error}</p>}
      <div className="flex flex-wrap items-center justify-end gap-3">
        <span className={cn(sub,'mr-auto')}>{t('开始后立即派出满足条件的步骤。')}</span>
        <button className={button} type="button" disabled={busy} onClick={close}>{t('取消')}</button>
        <button className={primary} type="submit" disabled={busy || !goal.trim()}>{parent ? t('开始子协作') : t('开始协作')}</button>
      </div>
    </>}
  </form>
}
