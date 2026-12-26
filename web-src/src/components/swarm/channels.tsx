import { useState } from 'react'
import { Hash, Settings2 } from 'lucide-react'
import { useConfirm } from '@/components/pichat/confirm'
import { terminal, type SwarmControl, type SwarmViewData } from '@/lib/swarm'
import { t } from '@/lib/t'
import { cn } from '@/lib/utils'
import { button, card, input, primary, sub } from './common'

interface Props {
  data: SwarmViewData
  selected: string
  select: (channel:string) => void
  busy: boolean
  control: SwarmControl
}
export function Channels({ data, selected, select, busy, control }: Props) {
  const channels = data.run.channels || {}
  const [open,setOpen] = useState(false)
  const [name,setName] = useState('')
  const [topic,setTopic] = useState('')
  const [pending, setPending] = useState<{ member:string; checked:boolean }>()
  const changeMember = async (member:string, checked:boolean) => {
    setPending({ member, checked })
    try {
      await control({action:'channel',op:checked?'subscribe':'unsubscribe',channel:selected,to:member})
    } finally { setPending(undefined) }
  }
  const { ask, dialog } = useConfirm()
  const current = Object.hasOwn(channels, selected) ? channels[selected] : undefined
  const archive = async () => {
    if (await ask({title:t('归档频道？'), description:t('归档后保留历史记录，停止接收新留言。'), confirmText:t('归档频道')})) {
      if (await control({action:'channel',op:'archive',channel:selected})) setOpen(false)
    }
  }
  return <div className="min-w-0 space-y-2">
    <div className="flex min-w-0 items-center gap-2 overflow-clip">
      <Hash className="size-4 shrink-0 text-muted-foreground" />
      <select className={cn(input,'min-w-0 flex-1 py-1.5')} aria-label={t('选择频道')} value={selected} disabled={busy} onChange={e=>select(e.target.value)}>
        <option value="">{t('全部频道')}</option>
        <option value="main">{t('主频道')}</option>
        {Object.entries(channels).map(([k,c])=><option key={k} value={k}>#{k}{c.archived && ' · ' + t('已归档')}</option>)}
      </select>
      {!terminal(data.run.state) && <button type="button" className={button} onClick={()=>setOpen(!open)} aria-expanded={open}>
        <Settings2 className="size-3.5"/>{t('管理频道')}
      </button>}
    </div>
    {current && <p className={sub}>{current.topic && current.topic + ' · '}{t('订阅成员 {n} 人',{n:Object.keys(current.members).length})}{current.archived && ' · ' + t('已归档')}</p>}
    {open && !terminal(data.run.state) && <div className={cn(card,'space-y-3 p-3 text-[13px]')}>
      {current && !current.archived && <section className="space-y-2 border-b pb-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h4 className="font-semibold">#{selected} · {t('频道成员')}</h4>
          <button disabled={busy} className={button} onClick={archive}>{t('归档频道')}</button>
        </div>
        <p className={sub}>{t('主管和 owner 可查看全部频道。新增成员仅从加入时开始接收频道记录。')}</p>
        <div className="grid min-w-0 grid-cols-1 gap-x-3 @min-[520px]:grid-cols-2">
          {data.members.filter(m=>m.id!==data.run.lead).map(m=><label className="flex min-w-0 items-start gap-1.5 py-1.5" key={m.id}>
            <input type="checkbox" className="mt-0.5" disabled={busy || !!pending} checked={pending?.member===m.id ? pending.checked : Object.hasOwn(current.members,m.id)}
              onChange={e=>changeMember(m.id,e.target.checked)} />
            <span>{m.name}</span>
          </label>)}
        </div>
      </section>}
      <form className="space-y-2" onSubmit={async e=>{
        e.preventDefault()
        if (await control({action:'channel',op:'create',channel:name,text:topic.trim()})) {
          select(name)
          setName('')
          setTopic('')
        }
      }}>
        <h4 className="font-semibold">{t('创建频道')}</h4>
        <input className={input} value={name} onChange={e=>setName(e.target.value)} maxLength={32} pattern={'[A-Za-z0-9][A-Za-z0-9_\\-]{0,31}'} required
          aria-label={t('频道名称')} placeholder={t('英文短名，例如 parser')} />
        <input className={input} value={topic} onChange={e=>setTopic(e.target.value)} maxLength={160} aria-label={t('频道主题')} placeholder={t('频道主题（可选）')}/>
        <button className={primary} disabled={busy || !name || Object.keys(channels).length>=16}>{t('创建并选择')}</button>
      </form>
    </div>}
    {dialog}
  </div>
}
