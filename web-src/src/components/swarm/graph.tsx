import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react'
import { ChevronLeft, ChevronRight, Pause, Play, Radio, SkipBack } from 'lucide-react'
import { t } from '@/lib/t'
import { cn } from '@/lib/utils'
import { isInteraction, mentionEdges, stepLayers, type SwarmEvent, type SwarmStep } from '@/lib/swarm'
import { button, card, input, names, Status, sub, timestamp } from './common'
import { EventRow } from './board'
import { StepDetail, type Details } from './overview'

type Wire = { path: string; from: string; to: string; valid: boolean }

function Dependencies(props: Details) {
  const { data } = props
  const { steps } = data.run
  const box = useRef<HTMLDivElement>(null)
  const [selected, select] = useState('')
  const [wires, setWires] = useState<Wire[]>([])
  const [batch, setBatch] = useState('')
  const active = steps.find(v => v.key === selected)
  const allBatches = steps.filter(v => v.deliverySeq)
  const source = allBatches.find(s => s.key === batch)
  const affected = (v: SwarmStep) => !source || source.key === v.key || v.inputs?.some(i =>
    i.taskId === source.taskId && i.scopeVersion === source.scopeVersion && i.deliverySeq === source.deliverySeq)
  const desc = names(data)
  const arrow = useId()
  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    function draw() {
      if (!el) return
      const nodes = new Map(Array.from(el.querySelectorAll<HTMLElement>('[data-node]'), n => [n.dataset.node, n.getBoundingClientRect()]))
      const rect = el.getBoundingClientRect()
      const out: Wire[] = []
      for (const v of steps) {
        const dest = nodes.get(v.key)
        if (!dest) continue
        for (const key of v.needs) {
          const src = nodes.get(key)
          if (!src) continue
          const x = src.left + src.width / 2 - rect.left, y = src.bottom - rect.top
          const u = dest.left + dest.width / 2 - rect.left, z = dest.top - rect.top
          const mid = (y + z) / 2
          const path = z - y < 72 ? `M${x},${y} C${x},${mid} ${u},${mid} ${u},${z-3}`
            : `M${x},${y} V${y+10} H8 V${z-10} H${u} V${z-3}`
          out.push({ path, from:key, to:v.key, valid: steps.some(s => s.key === key && s.state === 'done') })
        }
      }
      setWires(out)
    }
    const observer = new ResizeObserver(draw)
    observer.observe(el)
    el.querySelectorAll('[data-node]').forEach(n => observer.observe(n))
    draw()
    return () => observer.disconnect()
  }, [steps])
  return <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <span className={sub}>{t('实线表示前置已通过，虚线表示仍在等待。')}</span>
      {allBatches.length > 0 && <select className={cn(input,'w-auto max-w-full py-1 text-[13px]')} value={source?.key || ''} aria-label={t('筛选交付批次')} onChange={e => { setBatch(e.target.value); select(e.target.value) }}>
        <option value="">{t('全部交付批次')}</option>
        {allBatches.map(x => <option value={x.key} key={x.key}>{x.key} · v{x.scopeVersion} · #{x.deliverySeq}</option>)}
      </select>}
    </div>
    <div ref={box} className={cn(card,'relative flex flex-col gap-10 bg-muted/25 p-4')}>
      <svg className="pointer-events-none absolute inset-0 size-full" aria-hidden>
        <defs><marker id={arrow} orient="auto" markerWidth="6" markerHeight="6" refX="5" refY="3"><path d="M0 0 6 3 0 6Z" fill="currentColor" /></marker></defs>
        {wires.map(w => <path key={w.from + ':' + w.to} d={w.path} fill="none" stroke="currentColor" markerEnd={`url(#${arrow})`} strokeDasharray={w.valid ? undefined : '4 4'} strokeWidth={selected && [w.from, w.to].includes(selected) ? 2 : 1.25}
          className={cn(w.valid ? 'text-emerald-600' : 'text-muted-foreground', selected && ![w.from,w.to].includes(selected) && 'opacity-25')} />)}
      </svg>
      {stepLayers(steps).map(row => <div className="relative flex flex-wrap justify-center gap-1.5 sm:gap-2.5" key={row[0].key}>
        {row.map(v => <button key={v.key} data-node={v.key} aria-pressed={selected === v.key} className={cn(card, 'flex min-w-0 flex-[1_1_80px] flex-col items-start gap-1 px-1.5 py-2 text-left text-[13px] shadow-xs @min-[520px]:basis-32 @min-[520px]:px-2.5 hover:border-muted-foreground', row.length > 1 ? 'max-w-56' : 'max-w-72', selected === v.key && 'ring-2 ring-sky-500/75', !affected(v) && 'opacity-40')} onClick={() => select(selected === v.key ? '' : v.key)}>
          <span className={cn(sub,'w-full truncate')}>{v.key} · {t('阶段 {n}', { n: v.stage })}</span>
          <span className="line-clamp-2 w-full font-medium [overflow-wrap:anywhere]">{v.title}</span>
          <span className={cn(sub,'w-full truncate')}>@{desc(v.worker)}</span>
          <Status step={v} />
          {v.needs.length > 0 && <span className={cn(sub,'w-full truncate')} title={v.needs.join(', ')}>← {v.needs.join(', ')}</span>}
        </button>)}
      </div>)}
    </div>
    {active ? <div className={cn(card,'p-4')}>
      <h3 className="mb-3 text-sm font-semibold [overflow-wrap:anywhere]">{active.key} · {active.title}</h3>
      <StepDetail {...props} step={active} />
    </div> : <p className={sub}>{t('选择步骤查看交付、输入版本和回执。相同阶段可以并行。')}</p>}
  </div>
}

function Replay({ data, jump, older, loading }: Details & { older: () => void; loading: boolean }) {
  const [cursor, setCursor] = useState<number | null>(null)
  const [playing, setPlaying] = useState(false)
  const [speed, setSpeed] = useState(1)
  const [hide, setHide] = useState(false)
  const [expand, setExpand] = useState(false)
  const [focus, setFocus] = useState('')
  const arrow = useId()
  const name = names(data)
  const events = data.events.filter(isInteraction)
  const idx = cursor == null ? events.length - 1 : Math.max(0, events.findIndex(e => e.id === cursor))
  const event = events[idx]
  const shown = events.slice(0, idx + 1)
  const members = [data.run.lead, ...data.members.map(m => m.id).filter(id => id !== data.run.lead)]
  const extras = [...new Set(shown.flatMap(e => [e.from, e.to]).filter((id): id is string => !!id && !members.includes(id)))]
  const ids = members.concat(extras)
  const { active, broadcasts, links } = mentionEdges(shown, ids, expand)
  const actors = hide ? ids.filter(id => active.has(id)) : ids
  const height = Math.max(300, Math.ceil(actors.length / 2) * 72 + 64)
  const coords = actors.map((id,i) => {
    const side = i % 2 ? -1 : 1
    const pos = Math.ceil(i / 2)
    const angle = pos / Math.ceil(actors.length / 2) * Math.PI
    const x = i === 0 ? 270 : 270 + side * (140 + Math.sin(angle) * 56)
    const y = i === 0 ? 30 : 32 + pos * ((height - 74) / Math.max(1, Math.floor(actors.length / 2)))
    return { id, x, y }
  })
  const coord = new Map(coords.map(p => [p.id,p]))
  const current = actors.includes(focus) ? focus : ''
  const interactions = current ? shown.filter(e => e.from === current || e.to === current) : []
  const seek = (e?: SwarmEvent) => { setPlaying(false); setCursor(e?.id ?? null) }
  const next = events[idx + 1]?.id
  useEffect(() => {
    if (!playing) return
    const timer = window.setTimeout(() => {
      if (next) setCursor(next)
      else { setCursor(null); setPlaying(false) }
    }, 1100 / speed)
    return () => clearTimeout(timer)
  }, [playing, speed, next, cursor])
  if (!event) return <div className={cn(card, 'space-y-3 p-5 text-center text-sm')}>
    <p>{t('还没有已送达的派工、点名或广播。')}</p>
    {data.more && <button className={button} disabled={loading} onClick={older}>{t('加载较早记录')}</button>}
  </div>
  const control = cn(button, 'size-8 px-0')
  return <div className="min-w-0 space-y-3">
    {data.more && <button className={cn(button,'w-full')} disabled={loading} onClick={older}>{t('仅回放已加载记录，加载更早一页')}</button>}
    <div className="flex flex-wrap items-center gap-1.5">
      <button className={control} aria-label={t('回到开始')} onClick={() => seek(events[0])}><SkipBack className="size-3.5" /></button>
      <button className={control} aria-label={t('上一条')} disabled={idx === 0} onClick={() => seek(events[idx-1])}><ChevronLeft className="size-4" /></button>
      <button className={control} aria-label={playing ? t('暂停') : t('播放')} onClick={() => {
        if (!playing && idx === events.length - 1) setCursor(events[0].id)
        setPlaying(!playing)
      }}>{playing ? <Pause className="size-4" /> : <Play className="size-4" />}</button>
      <button className={control} aria-label={t('下一条')} disabled={idx === events.length-1} onClick={() => seek(events[idx+1])}><ChevronRight className="size-4" /></button>
      <input className="min-w-16 flex-1 accent-sky-600" type="range" aria-label={t('点名回放')} min={0} max={events.length-1} value={idx} onChange={e => seek(events[Number(e.target.value)])} />
      <button className={cn(button,'px-2',cursor == null && 'text-emerald-700 dark:text-emerald-400')} aria-pressed={cursor == null} onClick={() => { setFocus(''); seek() }}><Radio className="size-3.5" />Live</button>
    </div>
    <div className={cn(sub,'flex flex-wrap items-center gap-x-4 gap-y-2')}>
      <span className={cn('mr-auto tabular-nums',cursor !== null && 'text-amber-700 dark:text-amber-400')}>{cursor !== null && t('历史') + ' · '}{idx+1} / {events.length} · {timestamp(event.at)}</span>
      <select className={cn(input,'w-auto px-1 py-0.5 text-xs')} value={speed} aria-label={t('回放速度')} onChange={e => setSpeed(Number(e.target.value))}>
        {[0.5,1,2,4].map(s => <option key={s} value={s}>{s}×</option>)}
      </select>
      <label className="inline-flex items-center gap-1"><input type="checkbox" checked={hide} onChange={e => setHide(e.target.checked)} />{t('隐藏未互动成员')}</label>
      <label className="inline-flex items-center gap-1"><input type="checkbox" checked={expand} onChange={e => setExpand(e.target.checked)} />{t('展开广播')}</label>
    </div>
    <div className={cn(card,'space-y-2 overflow-hidden p-2')}>
      <svg viewBox={`0 0 540 ${height}`} className="block w-full" role="group" aria-label={t('点名关系图')}>
        <defs><marker id={arrow} orient="auto" markerWidth="6" markerHeight="6" refX="5" refY="3"><path d="M0 0 6 3 0 6Z" fill="currentColor" /></marker></defs>
        {links.map(l => {
          const a = coord.get(l.from), b = coord.get(l.to)
          if (!a || !b) return null
          const dx = b.x-a.x, dy = b.y-a.y
          const off = Math.min(70 / Math.abs(dx), 18 / Math.abs(dy))
          const bend = a.x === b.x ? 30 : 0
          const hot = event.id === l.event.id
          return <g key={l.from + l.to + String(l.broadcast)} className={cn(hot ? 'text-sky-600' : 'text-muted-foreground', current && current !== a.id && current !== b.id ? 'opacity-10' : hot ? 'opacity-100' : 'opacity-60')}>
            <title>{name(a.id)} → {name(b.id)} · {l.count}</title>
            <path d={`M${a.x},${a.y} Q${(a.x+b.x)/2+bend} ${(a.y+b.y)/2} ${b.x-dx*off} ${b.y-dy*off}`} stroke="currentColor" strokeWidth={Math.min(4,1+Math.log2(l.count+1))} fill="none" strokeDasharray={l.broadcast ? '4 5' : undefined} markerEnd={`url(#${arrow})`} />
            {l.count > 1 && <text x={(a.x+b.x)/2+bend/2+5} y={(a.y+b.y)/2-4} className="fill-current text-[14px]">{l.count}</text>}
          </g>
        })}
        {coords.map(p => {
          const title = name(p.id)
          const text = Array.from(title)
          const size = /[^\x00-\x7f]/.test(title) ? 7 : 12
          return <g key={p.id} tabIndex={0} role="button" aria-label={title} aria-pressed={current === p.id} transform={`translate(${p.x},${p.y})`} className="cursor-pointer" onClick={() => setFocus(current === p.id ? '' : p.id)} onKeyDown={e => { if(e.key === 'Enter' || e.key === ' ') { e.preventDefault(); setFocus(current === p.id ? '' : p.id) } }}>
            <title>{title}</title>
            <rect x="-69" y="-17" width="138" height="34" rx="16" className={cn('fill-card stroke-muted-foreground', current === p.id ? 'stroke-sky-500 stroke-2' : p.id === data.run.lead ? 'stroke-foreground' : 'stroke-muted-foreground')} strokeDasharray={active.has(p.id) ? undefined : '4 3'} />
            <text y="5" textAnchor="middle" className={cn('text-[15px] font-medium',active.has(p.id) ? 'fill-foreground' : 'fill-muted-foreground')}>{text.slice(0,size).join('')}{text.length > size ? '…' : ''}</text>
          </g>
        })}
      </svg>
      <p className={cn(sub, 'px-1')}>{t('实线为点名，虚线为广播。共 {n} 条广播，展开不增加派工次数。', { n: broadcasts })}</p>
    </div>
    {current && <div className="flex flex-wrap items-center gap-2 text-[13px]">
      <button className={button} onClick={() => setFocus('')}>{name(current)} ×</button>
      {interactions.slice(-10).map(e => <button key={e.id} className="text-brand hover:underline" onClick={() => seek(e)}>#{e.seq || 'E' + e.id}</button>)}
    </div>}
    <div className={card}><EventRow data={data} event={event} jump={jump} /></div>
  </div>
}

export function Graph(props: Details & { older: () => void; loading: boolean }) {
  const [history, setHistory] = useState(false)
  return <div className="space-y-3">
    <div className="inline-flex max-w-full gap-1 rounded-control bg-muted p-1">
      {[t('交付依赖'), t('点名回放')].map((label,i) => <button key={label} className={cn('rounded-md px-3 py-1 text-[13px]', history === !!i ? 'bg-card shadow-xs' : 'text-muted-foreground')} onClick={() => setHistory(!!i)} aria-pressed={history === !!i}>{label}</button>)}
    </div>
    {history ? <Replay {...props} /> : <Dependencies {...props} />}
  </div>
}
