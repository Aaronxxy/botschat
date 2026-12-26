import { useState } from 'react'
import { SlidersHorizontal } from 'lucide-react'
import { t } from '@/lib/t'
import { cn } from '@/lib/utils'
import type { SwarmControl, SwarmModel } from '@/lib/swarm'
import { button, input, primary, reason, sub, timestamp } from './common'

interface Props {
  agent: string
  info: SwarmModel
  control: SwarmControl
  editable: boolean
  busy: boolean
}

function Editor({ agent, info, busy, control, close }: Props & {close: () => void}) {
  const choices = info.choices || []
  const [model,setModel] = useState(info.policy.model || '')
  const [cap,setCap] = useState(String(info.policy.maxTurns || 0))
  const [allowed,setAllowed] = useState((info.policy.allowed || []).filter(m=>choices.includes(m)))
  const unavailable = !!model && !choices.includes(model)
  const atLimit = Number(cap) > 0 && info.used >= Number(cap)
  return <form className="min-w-0 space-y-3 rounded-control bg-muted/50 p-3" onSubmit={async e=>{
    e.preventDefault()
    if (!unavailable && await control({action:'model',worker:agent,model,allowed,maxTurns:Number(cap)})) close()
  }}>
    <div className="grid min-w-0 gap-3 overflow-clip @min-[590px]:grid-cols-2">
      <label className="min-w-0 space-y-1"><span>{t('本轮使用的模型')}</span>
        <select className={input} value={model} onChange={e=>setModel(e.target.value)}>
          <option value="">{t('沿用成员设置')}{info.default && ' · ' + info.default}</option>
          {unavailable && <option disabled value={model}>{t('模型不可用')} · {model}</option>}
          {choices.map(m=><option key={m} value={m}>{m}</option>)}
        </select>
      </label>
      <label className="min-w-0 space-y-1"><span>{t('调用上限（0 表示不限）')}</span>
        <input className={input} type="number" min="0" max="500" value={cap} onChange={e=>setCap(e.target.value)} required />
      </label>
    </div>
    {choices.length > 0 ? <fieldset className="min-w-0 space-y-1">
      <legend className="font-medium">{t('允许主管切换到')}</legend>
      <div className="grid max-h-40 grid-cols-1 gap-x-3 overflow-y-auto @min-[590px]:grid-cols-2">
        {choices.map(m=><label className="flex min-w-0 items-start gap-2 py-1" key={m}>
          <input type="checkbox" className="mt-0.5" checked={allowed.includes(m)} disabled={!allowed.includes(m) && allowed.length>=16}
            onChange={e=>setAllowed(e.target.checked ? [...allowed,m] : allowed.filter(x=>x!==m))}/>
          <span className="min-w-0 [overflow-wrap:anywhere]">{m}</span>
        </label>)}
      </div>
    </fieldset> : <p className={sub}>{t('成员尚未上报可选模型。')}</p>}
    <p className={sub}>{t('仅影响当前协作的后续调用。临时执行也计入，重试同一次调用不重复计数。服务商剩余额度未知。')}</p>
    {atLimit && <p className="text-amber-700 dark:text-amber-400">{t('已达到所设上限，继续调用需要提高或取消上限。')}</p>}
    <div className="flex flex-wrap justify-end gap-2">
      <button className={button} type="button" onClick={close}>{t('取消')}</button>
      <button className={primary} disabled={busy || unavailable}>{info.policy.hold && !atLimit ? t('保存并恢复调用') : t('保存本轮设置')}</button>
    </div>
  </form>
}

export function ModelPolicy(props: Props) {
  const { info, editable } = props
  const [open,setOpen] = useState(false)
  const { policy, last, used } = info
  const status: Record<string,string> = { running:t('已开始'), ok:t('已返回'), failed:t('执行失败'), quota:t('额度不足'), stopped:t('已停止') }
  return <div className="min-w-0 space-y-2">
    <div className={cn(sub,'flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1')}>
      <span>{policy.model || info.default || t('沿用成员设置')}</span>
      <span className="tabular-nums">{t('本轮调用')} · {used} / {policy.maxTurns || '∞'}</span>
      {policy.hold && <span className="text-amber-700 dark:text-amber-400">{reason(policy.hold)}</span>}
      {editable && <button className="inline-flex items-center gap-1 py-1 text-brand hover:underline" onClick={()=>setOpen(!open)} aria-expanded={open}>
        <SlidersHorizontal className="size-3.5" />{t('模型与额度')}
      </button>}
    </div>
    {last && <p className={sub}>{t('最近一次回报')} · {timestamp(last.at)} · {status[last.state] || last.state} {last.model}</p>}
    {editable && open && <Editor {...props} close={()=>setOpen(false)} />}
  </div>
}
