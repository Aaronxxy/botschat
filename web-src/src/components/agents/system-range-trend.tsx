import { useId, useMemo, useState } from 'react'
import { ChevronLeft, ChevronRight } from 'lucide-react'
import { intervalPaths, metricIntervals, type Metric, type Point } from '@/lib/system-check'
import { locale, t } from '@/lib/t'
import type { Agent } from '@/lib/types'
import { cn } from '@/lib/utils'

const width = 600
const pct = (value: number) => value.toFixed(1) + '%'
const nav = 'grid size-6 place-items-center rounded-chip bg-muted enabled:hover:text-foreground disabled:opacity-40'

export function SystemRangeTrend({ metric, points, step, agents, start, end }: {
  metric: Metric; points: Point[]; step: number; agents: Agent[]; start: number; end: number
}) {
  const hatch = useId()
  const [pin, setPin] = useState<number>()
  const [hover, setHover] = useState<number>()
  const data = useMemo(() => metricIntervals(points, metric, step), [points, metric, step])
  const paths = useMemo(() => intervalPaths(data, start, end, width, !!step), [data, start, end, step])
  const long = end - start > 86400000
  const format = useMemo(() => new Intl.DateTimeFormat(locale(), {
    ...(long ? { month: 'numeric', day: 'numeric' } : !step ? { second: '2-digit' } : {}),
    hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }), [step, long])
  const label = { cpu: 'CPU', memory: t('内存'), disk: t('工作盘') }[metric]
  if (!data.length) return <p className="flex min-h-48 items-center justify-center text-xs text-muted-foreground">{label} · {t('暂无读数')}</p>

  const pinned = pin != null && pin >= data[0].from && pin <= data[data.length - 1].at
  const cursor = pinned ? pin : hover
  const found = cursor == null ? -1 : data.findIndex(p => p.from <= cursor && p.at >= cursor)
  const i = found < 0 ? data.length - 1 : found
  const p = data[i]
  const { left, right } = paths.spans[i]
  const cx = (left + right) / 2
  const highest = data.reduce((a, b) => a.peak >= b.peak ? a : b)
  const gapIndex = data.findLastIndex(d => d.gap)
  const changed = data.some(d => d.source !== data[0].source)
  const source = agents.find(a => a.id === p.source)?.displayName
  const select = (at?: number) => { setHover(undefined); setPin(at) }
  const hit = (e: React.PointerEvent<SVGSVGElement>) => {
    const box = e.currentTarget.getBoundingClientRect()
    const x = width * (e.clientX - box.left) / box.width
    const index = paths.spans.findIndex((span, j, spans) => !spans[j + 1] || x < (span.right + spans[j + 1].left) / 2)
    return data[index].from
  }
  const first = format.format(p.from)
  const last = format.format(p.at)
  return (
    <figure className="min-w-0 space-y-2 text-xs tabular-nums text-muted-foreground">
      <figcaption className="flex items-center justify-between gap-1">
        <span className="font-medium text-body">{label} · {step === 1800000 ? t('每 30 分钟') : step ? t('每 5 分钟') : t('实际采样值')}</span>
        <button type="button" className="underline decoration-dotted underline-offset-2 hover:text-brand" onClick={() => select(highest.from)}>
          {t('区间最高 {value}', { value: pct(highest.peak) })}
        </button>
      </figcaption>
      <div className="flex items-center justify-between gap-1">
        <button type="button" className={nav} disabled={!i} aria-label={t('上一时段')} onClick={() => select(data[i - 1].from)}><ChevronLeft className="size-4" /></button>
        <button type="button" className="min-w-0 truncate font-medium text-foreground" onClick={() => select()} title={t('返回最新')}>
          {first}{first !== last && ' – ' + last}{pinned && <span className="ml-1 text-brand">↩</span>}
        </button>
        <button type="button" className={nav} disabled={i === data.length - 1} aria-label={t('下一时段')} onClick={() => select(data[i + 1].from)}><ChevronRight className="size-4" /></button>
      </div>
      <div className="flex items-end justify-between gap-1">
        <span className="flex items-baseline gap-1.5"><strong className="text-[23px] font-semibold leading-tight text-teal-700 dark:text-teal-300">{pct(p.mean)}</strong>
          {step ? t('均值') : t('使用率')}</span>
        {step !== 0 && <span className="text-right text-orange-700 dark:text-orange-300">{t('峰值')} <strong className="text-[15px] font-medium">{pct(p.peak)}</strong></span>}
      </div>
      {!!step && <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px]">
        <span><i className="mr-1 inline-block w-3.5 align-middle border-t-2 border-teal-600 dark:border-teal-300" />{t('均值')}</span>
        <span><i className="mr-1 inline-block w-3.5 align-middle border-t-2 border-dashed border-orange-600 dark:border-orange-300" />{t('峰值')}</span>
        <span><i className="mr-1 inline-block h-2.5 w-3.5 align-middle bg-teal-500/30" />{t('最低至最高')}</span>
      </div>}
      <div className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 gap-y-1 text-[11px]">
        <div className="flex flex-col justify-between text-right leading-none">{[100, 75, 50, 25, 0].map(n => <span key={n}>{n}%</span>)}</div>
        <svg className="my-1 h-32 w-full min-w-0 cursor-crosshair touch-pan-y overflow-visible" viewBox="0 0 600 100" preserveAspectRatio="none"
          role="img" aria-label={t('{metric} 使用率趋势', { metric: label })} tabIndex={0}
          onPointerMove={e => { if (e.pointerType === 'mouse' && !pinned) setHover(hit(e)) }}
          onPointerLeave={() => setHover(undefined)}
          onPointerDown={e => { const at = hit(e); select(at === pin ? undefined : at) }}
          onKeyDown={e => {
            if (e.key === 'Escape') select()
            if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
            e.preventDefault()
            select(data[Math.max(0, Math.min(data.length - 1, i + (e.key === 'ArrowLeft' ? -1 : 1)))].from)
          }}>
          <defs>
            <pattern id={hatch} width="12" height="6" patternUnits="userSpaceOnUse">
              <path d="M0 6L12 0" stroke="var(--warning)" strokeOpacity=".55" vectorEffect="non-scaling-stroke" />
            </pattern>
          </defs>
          {[0, 25, 50, 75, 100].map(y => <path key={y} d={'M0 ' + y + 'H600'} stroke="var(--border)" />)}
          <rect x={left} width={right - left} height="100" fill="currentColor" opacity=".09" />
          {paths.gaps.map((gap, j) => <rect key={j} {...gap} height="100" fill={'url(#' + hatch + ')'} />)}
          <path d={paths.band} className="fill-teal-500/25" />
          <path d={paths.bridge} fill="none" stroke="currentColor" strokeOpacity=".6" vectorEffect="non-scaling-stroke" />
          <g fill="none" strokeLinejoin="round" strokeLinecap="round">
            <path d={paths.mean} className="stroke-teal-600 dark:stroke-teal-300" strokeWidth="2" vectorEffect="non-scaling-stroke" />
            {!!step && <path d={paths.peak} className="stroke-orange-600 dark:stroke-orange-300" strokeDasharray="4 4" strokeWidth="1.4" vectorEffect="non-scaling-stroke" />}
          </g>
          <path d={'M' + cx + ' 0V100'} stroke="currentColor" strokeDasharray="3 3" vectorEffect="non-scaling-stroke" />
          {p.peak !== p.mean && <ellipse cx={cx} cy={100 - p.peak} rx="7" ry="3.2" className="fill-orange-600 stroke-card dark:fill-orange-300" />}
          <ellipse cx={cx} cy={100 - p.mean} rx="7" ry="3.2" className="fill-teal-600 stroke-card dark:fill-teal-300" />
        </svg>
        <div className="col-start-2 flex justify-between">
          <span>{format.format(start)}</span>
          {!long && start !== end && <span>{format.format((start + end) / 2)}</span>}
          {start !== end && <span>{format.format(end)}</span>}
        </div>
      </div>
      {!!step && <div className="flex justify-between gap-1 text-[11px]">
        <span>{t('实测 {n} 次', { n: p.n })}</span><span>{pct(p.min)} – {pct(p.peak)}</span>
      </div>}
      {!!step && !!p.samples.length && <div className="flex gap-1.5 overflow-x-auto pb-0.5">
        {p.samples.map(s => <div key={s.at} className="min-w-11 flex-1 text-center text-[10px]" title={new Date(s.at).toLocaleTimeString(locale())}>
          {format.format(s.at)}
          <div className="my-1 h-1 overflow-hidden rounded-full bg-muted"><div className={cn('h-full rounded-full', s[metric] === p.peak ? 'bg-orange-600' : 'bg-teal-600')} style={{ width: pct(s[metric]!) }} /></div>
          <span className="text-[11px] font-medium text-body">{pct(s[metric]!)}</span>
        </div>)}
      </div>}
      {gapIndex > 0 && <div className="text-[11px]">
        <p>{t('斜纹标出 {n} 段缺测，浅色连线不计入统计。', { n: paths.gaps.length })}</p>
        <button type="button" className="underline decoration-dotted underline-offset-2 hover:text-brand" onClick={() => select(data[gapIndex].from)}>
          {t('最近缺测')} · {format.format(data[gapIndex - 1].at)} – {format.format(data[gapIndex].from)}
        </button>
      </div>}
      {data.some(d => d.resized) && <p className="text-[11px]">{t('浅色线跨过工作盘容量变化。')}</p>}
      {changed && <p className="break-words text-[11px]">{t('同机采集端发生过切换。所选时段由 {name} 采集。', { name: source ?? t('历史来源') })}</p>}
      {points.length === 1 && <p>{t('已记录第一个数据点，等待下一次采样。')}</p>}
    </figure>
  )
}
