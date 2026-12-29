import { useState, useEffect } from 'react'
import { useStore } from '@/lib/store'
import { draftKey,readDraft,writeDraft } from '@/lib/storage'
import { ArrowDown, ArrowRight, AtSign, MessageSquare, Search, Send } from 'lucide-react'
import { t } from '@/lib/t'
import { cn } from '@/lib/utils'
import { closedStep, memberStep, stepOwner, type SwarmEvent, type SwarmJump, type SwarmMember, type SwarmViewData } from '@/lib/swarm'
import { button, card, dispatchLabel, eventLabel, Files, input, Jobs, names, primary, Status, sub, timestamp } from './common'
import type { Details } from './overview'
import { Channels } from './channels'
import { ModelPolicy } from './models'

const groups: Record<string, string[]> = {
  dispatch: ['adopt', 'assign', 'accepted', 'review', 'rework', 'continue', 'reassign', 'retry', 'branch', 'return', 'peer', 'helpers'],
  progress: ['progress', 'check', 'job_queued', 'job_started', 'job_done', 'job_skipped', 'summary', 'helper_started', 'helper_done', 'helper_queued'],
  evidence: ['delivery', 'done', 'reject', 'invalidated', 'complete'],
  alert: ['blocked', 'attention', 'invalidated', 'authority', 'reject', 'job_lost', 'job_failed', 'quota', 'stall', 'helper_failed', 'helper_unknown'],
  post: ['post'],
}

export function EventRow({ data, event: e, jump }: { data: SwarmViewData; event: SwarmEvent; jump: SwarmJump }) {
  const name = names(data)
  const files = e.kind === 'delivery' ? data.files.filter(f => f.seq === e.seq && f.taskId === e.taskId) : []
  const past = e.taskId && e.step && !data.run.steps.some(s => s.taskId === e.taskId)
  return <div className="min-w-0 space-y-2 p-3.5 text-[13px] [overflow-wrap:anywhere]" data-event={e.id}>
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
      <span className="font-medium">{name(e.from)}</span>
      {(e.to || e.kind === 'post') && <><ArrowRight className="size-3.5 shrink-0 text-muted-foreground" /> <span className="text-muted-foreground">@{e.to ? name(e.to) : e.channel ? '#' + e.channel : 'all'}</span></>}
      <span className={cn('rounded-md bg-muted px-1.5 py-0.5 text-xs', groups.alert.includes(e.kind) && 'bg-amber-500/10 text-amber-700 dark:text-amber-400', e.kind === 'done' && 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400')}>{eventLabel(e.kind)}{e.step && ' · ' + e.step}</span>
      {e.channel && <span className="text-xs text-brand">#{e.channel}</span>}
      <span className={sub}>{t('事件')} #{e.id}{e.ref ? ' → #' + e.ref : ''}</span>
      {past && <span className={sub}>{t('旧任务')}</span>}
      <span className={cn(sub, 'ml-auto tabular-nums')}>{timestamp(e.at)}</span>
      {!!e.seq && <button className="text-brand tabular-nums hover:underline" onClick={() => jump(data.run.groupId, e.seq!)}>#{e.seq} ↗</button>}
    </div>
    {e.text && (e.dispatch && e.kind !== 'attention' ? (
      <details className="text-body"><summary className="cursor-pointer text-xs text-muted-foreground hover:text-foreground">{t('通知原文')}</summary><div className="mt-1 whitespace-pre-wrap">{e.text}</div></details>
    ) : <div className="max-h-56 overflow-y-auto whitespace-pre-wrap text-body">{e.text}</div>)}
    {e.dispatch && <div className={cn(sub, e.dispatch === 'held' && 'text-amber-700 dark:text-amber-400')}>{dispatchLabel(e)}</div>}
    <Files files={files} data={data} jump={jump} />
  </div>
}

export function Board({ data, busy, control, jump, step, setStep, before, older, loading }: Details & {
  step: string; setStep: (s: string) => void; before: boolean; older: () => void; loading: boolean
}) {
  const me = useStore(s => s.me?.id || '')
  const key = draftKey(me, data.run.groupId) + ':board:' + data.run.id
  type Entry = { text?: string; to?: string; step?: string }
  const [saved] = useState(() => readDraft<{ channel?: string; drafts?: Record<string, Entry> }>(key, {}))
  const [active, choose] = useState(saved.channel || '')
  const channel = active && data.run.channels?.[active] ? active : ''
  const [wake, setWake] = useState(false)
  const [drafts, setDrafts] = useState(saved.drafts ?? {})
  const target = channel || 'main'
  const entry = Object.hasOwn(drafts, target) ? drafts[target] : {}
  const text = entry.text || ''
  const to = entry.to || ''
  const change = (patch: Entry) => setDrafts(old => ({ ...old, [target]: { ...old[target], ...patch } }))
  const setText = (text: string) => change({ text })
  const setTo = (to: string) => change({ to })
  const current = data.run.channels?.[channel]
  const select = (next: string) => {
    choose(next)
    setWake(false)
    setStep(drafts[next || 'main']?.step ?? '')
  }
  useEffect(() => {
    if (!step && entry.step && data.run.steps.some(v => v.key === entry.step)) setStep(entry.step)
  }, [])
  useEffect(() => {
    writeDraft(key, Object.values(drafts).some(v => v.text || v.to) ? { channel, drafts } : null)
  }, [drafts, channel, key])
  const recipients = data.members.filter(m=>m.id!==data.run.narrator && (!current || m.id===data.run.lead || Object.hasOwn(current.members,m.id)))
  const chosen = data.run.steps.find(v=>v.key===step)
  const canWake = !!chosen && ['queued','doing','review'].includes(chosen.state) && data.run.state==='running'
    && (to===data.run.lead || to===stepOwner(chosen)) && !data.directionPending
  const [find, setFind] = useState('')
  const [kind, setKind] = useState('')
  const [person, setPerson] = useState('')
  const [reverse, setReverse] = useState(true)
  const name = names(data)
  const needle = find.trim().toLocaleLowerCase()
  const filtered = data.events.filter(e => (!channel || (e.channel || 'main')===channel) && (!step || e.step === step) && (!person || e.from === person || e.to === person)
    && (!kind || groups[kind].includes(e.kind))
    && (!needle || ['#' + e.id, e.channel, e.text, e.step, e.taskId, eventLabel(e.kind), name(e.from), e.to && name(e.to), e.seq && '#' + e.seq,
      ...data.files.filter(f => f.seq === e.seq).map(f => f.name)].join(' ').toLocaleLowerCase().includes(needle)))
  if (reverse) filtered.reverse()
  const more = before && <button disabled={loading} className={cn(button, 'w-full')} onClick={older}>{t('加载较早记录')}</button>
  return <div className="min-w-0 space-y-3">
    <Channels data={data} control={control} busy={busy} selected={channel} select={select} />
    {data.run.state !== 'cancelled' && !current?.archived && <form className={cn(card, 'space-y-2 p-3')} onSubmit={async e => {
      e.preventDefault()
      if (text.trim() && await control({ action:'post', text:text.trim(), step, to, channel:target, wake:canWake && wake })) {
        setDrafts(old => ({ ...old, [target]: {} }))
        setWake(false)
      }
    }}>
      <div className={sub}>{t('发布到')} · {current ? '#' + channel : t('主频道')}</div>
      <textarea aria-label={t('协作留言')} disabled={busy} rows={2} value={text} onChange={e => setText(e.target.value)} maxLength={2000}
        className={cn(input, 'block resize-y border-0 bg-transparent px-1 py-1 shadow-none focus:ring-0')} placeholder={t('记录发现、问题或交接说明…')} />
      <div className="flex flex-wrap items-center gap-2">
        <div className="flex min-w-0 flex-1 items-center gap-1">
          <AtSign className="size-4 shrink-0 text-muted-foreground" />
          <select className={cn(input, 'max-w-44 py-1.5 text-[13px]')} aria-label={t('知会成员')} value={to} onChange={e => {setTo(e.target.value); setWake(false)}}>
            <option value="">{t('全体成员')}</option>
            {recipients.map(m => <option key={m.id} value={m.id}>{m.name}</option>)}
          </select>
        </div>
        <button className={primary} type="submit" disabled={busy || !text.trim() || !!to && !recipients.some(m=>m.id===to)}><Send className="size-3.5" />{canWake && wake ? t('留言并提醒') : t('留言')}</button>
      </div>
      {to && data.run.state==='running' && <label className="flex min-w-0 items-start gap-2 py-1 text-[13px]">
        <input type="checkbox" disabled={!canWake} className="mt-0.5" checked={canWake && wake} onChange={e=>setWake(e.target.checked)} />
        {canWake ? t('提醒对方处理该步骤（会消耗一次唤醒额度）') : t('先在下方选择对方正在处理的步骤，才能提醒。')}
      </label>}
      <p className={sub}>{step && step + ' · '}{t('默认只留言。正文里的 @ 和 @all 不会唤醒成员。')}</p>
    </form>}
    {/* WebKit can include the intrinsic popup width of long native options in
        the parent's scroll extent even after the select has shrunk. */}
    <div className="-m-0.5 grid min-w-0 grid-cols-2 gap-2 overflow-clip p-0.5 @min-[600px]:grid-cols-[minmax(0,1.5fr)_repeat(3,minmax(0,1fr))]">
      <label className="relative flex min-w-0 items-center">
        <Search className="absolute left-2 size-4 text-muted-foreground" />
        <input type="search" className={cn(input, 'pl-8')} placeholder={t('搜索协作记录')} aria-label={t('搜索协作记录')} value={find} onChange={e => setFind(e.target.value)} />
      </label>
      <select className={input} aria-label={t('筛选步骤')} value={step} onChange={e => {setStep(e.target.value); change({step:e.target.value}); setWake(false)}}>
        <option value="">{t('全部步骤')}</option>
        {data.run.steps.map(v => <option key={v.key} value={v.key}>{v.key} · {v.title}</option>)}
      </select>
      <select className={input} aria-label={t('筛选成员')} value={person} onChange={e => setPerson(e.target.value)}>
        <option value="">{t('全体成员')}</option>
        {data.members.map(m => <option key={m.id} value={m.id}>{m.name}</option>)}
      </select>
      <select className={input} aria-label={t('事件类型')} value={kind} onChange={e => setKind(e.target.value)}>
        <option value="">{t('全部事件')}</option>
        <option value="dispatch">{t('派工与接单')}</option><option value="progress">{t('进展与作业')}</option>
        <option value="evidence">{t('交付与审核')}</option><option value="alert">{t('异常')}</option><option value="post">{t('留言')}</option>
      </select>
    </div>
    <div className={cn(sub, 'flex flex-wrap items-center justify-between gap-1')}>
      <span>{t('已加载 {n} / {total} 条，匹配 {hits}', { n: data.events.length, total: data.total, hits: filtered.length })}</span>
      <button className="inline-flex items-center gap-1 py-1 hover:text-foreground" onClick={() => setReverse(!reverse)}>
        {reverse ? t('最新在前') : t('最早在前')}<ArrowDown className={cn('size-3', reverse && 'rotate-180')} />
      </button>
    </div>
    {!reverse && more}
    <section className={cn(card, 'divide-y')}>
      {filtered.map(e => <EventRow key={e.id} data={data} event={e} jump={jump} />)}
      {!filtered.length && <p className="p-5 text-center text-sm text-muted-foreground">{t('没有匹配的记录')}</p>}
    </section>
    {reverse && more}
  </div>
}

export function Members({ data, board, jump, control, busy }: Details) {
  const [needle, setNeedle] = useState('')
  const match = data.members.filter(m => [m.name, m.host, m.id].join(' ').toLocaleLowerCase().includes(needle.trim().toLocaleLowerCase()))
  const role = (m: SwarmMember) => {
    if (m.id === data.run.lead) return 'lead'
    if (m.id === data.run.narrator) return 'narrator'
    const open = data.run.steps.filter(v => !closedStep(v) && (v.worker === m.id || v.reviewer === m.id))
    if (!open.length) return 'past'
    return open.some(v => stepOwner(v) === m.id && ['doing','review','queued'].includes(v.state)) ? 'assigned' : 'waiting'
  }
  return <div className="space-y-4">
    <input type="search" className={input} aria-label={t('搜索成员或主机')} placeholder={t('搜索成员或主机')} value={needle} onChange={e => setNeedle(e.target.value)} />
    {[
      ['lead', t('主管')], ['narrator', t('进度协调人')], ['assigned', t('已派工')], ['waiting', t('待命与受阻')], ['past', t('本轮分工已结束')],
    ].map(([id, title]) => {
      const members = match.filter(m => role(m) === id)
      if (!members.length) return null
      return <section key={id}>
        <h3 className="mb-2 text-[13px] font-medium">{title} <span className="text-muted-foreground">{members.length}</span></h3>
        <div className={cn(card, 'divide-y')}>
          {members.map(m => {
            const recent = data.events.findLast(e => e.from === m.id && e.seq)
            const jobs = data.jobs.filter(j => j.agentId === m.id)
            return <div key={m.id} className="flex min-w-0 gap-3 p-3.5 text-[13px] [overflow-wrap:anywhere]">
              <div className="relative grid size-9 shrink-0 place-items-center rounded-xl bg-accent text-sm font-medium">
                {Array.from(m.name)[0]?.toLocaleUpperCase()}
                <span className={cn('absolute -right-0.5 -bottom-0.5 size-2.5 rounded-full ring-2 ring-card', m.online ? 'bg-emerald-500' : 'bg-muted-foreground/60')} />
              </div>
              <div className="min-w-0 flex-1 space-y-1.5">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <strong className="text-sm font-medium">{m.name}</strong>
                  <span className={sub}>{m.disabled ? t('已停用') : m.online ? t('在线') : t('离线')}</span>
                  {m.active && <span className="text-xs text-sky-700 dark:text-sky-400">{t('工作区会话处理中')}</span>}
                  {recent?.seq && <button className="ml-auto inline-flex items-center gap-1 text-xs text-brand" onClick={() => jump(data.run.groupId,recent.seq!)}><MessageSquare className="size-3.5" />#{recent.seq}</button>}
                </div>
                {data.models?.[m.id] && <ModelPolicy info={data.models[m.id]} agent={m.id} editable={!data.directionPending && (data.run.state==='running' || (data.run.state==='completed' && !!data.models[m.id].policy.awaiting))} busy={busy} control={control} />}
                {m.host && <div className={sub}>{t('主机')} · {m.host}</div>}
                {m.activity && <p className={sub}>{timestamp(m.activityAt)} · {m.activity}</p>}
                {data.run.steps.filter(v => v.worker === m.id || v.reviewer === m.id).sort((a,b) => Number(stepOwner(b) === m.id && !closedStep(b)) - Number(stepOwner(a) === m.id && !closedStep(a))).map(v => <button key={v.key} className="flex w-full flex-wrap items-center justify-between gap-1 py-0.5 text-left hover:text-brand" onClick={() => board(v.key)}>
                  <span>{v.key} · {v.title} {m.id === v.reviewer && ' · ' + t('独审')}</span><Status step={memberStep(v, m.id)} />
                </button>)}
                <Jobs jobs={jobs} />
              </div>
            </div>
          })}
        </div>
      </section>
    })}
    {!match.length && <p className={sub}>{t('没有匹配的成员')}</p>}
    <p className={sub}>{t('在线表示连接状态。会话处理中可能在等待模型或工具，实际计算请核对作业和交付记录。')}</p>
  </div>
}
