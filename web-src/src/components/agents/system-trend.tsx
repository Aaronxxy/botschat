import { useMemo, useState } from 'react'
import { trendStrokes, type Point } from '@/lib/system-check'
import { locale, t } from '@/lib/t'
import type { Agent } from '@/lib/types'

const pct = (n?: number) => n == null ? '—' : n.toFixed(1) + '%'
const lines = [
  { key: 'cpu', color: 'var(--brand)' },
  { key: 'memory', color: 'var(--success)' },
  { key: 'disk', color: 'var(--warning)' },
] as const

export function SystemTrend({ points, step, agents, start, end }: { points: Point[]; step: number; agents: Agent[]; start: number; end: number }) {
  const [cursor, setCursor] = useState<number>()
  const first = points[0]
  const last = points.at(-1)!
  const selected = points.find(p => p.at === cursor) ?? last
  const changed = points.some(p => p.source !== first.source)
  const source = agents.find(a => a.id === selected.source)?.displayName
  const width = end - start || 1
  const long = step > 0 || width > 86400000
  const format = useMemo(() => new Intl.DateTimeFormat(locale(), {
    ...(long ? { month: 'numeric', day: 'numeric' } : { second: '2-digit' }),
    hour: '2-digit', minute: '2-digit', hour12: false,
  }), [long])
  const labels = { cpu: 'CPU', memory: t('内存'), disk: t('工作盘') }
  const paths = useMemo(() => lines.map(({ key, color }) => ({
    key, color, ...trendStrokes(points, key, 600, 100, start, end),
    peak: points.reduce<Point | undefined>((best, p) => (p[key] ?? -1) > (best?.[key] ?? -1) ? p : best, undefined),
  })), [points, start, end])
  const move = (e: React.PointerEvent<SVGSVGElement>) => {
    const box = e.currentTarget.getBoundingClientRect()
    const at = start + width * (e.clientX - box.left) / box.width
    setCursor(points.reduce((a, b) => Math.abs(b.at - at) < Math.abs(a.at - at) ? b : a).at)
  }
  return (
    <figure className="min-w-0 space-y-2 text-xs text-muted-foreground tabular-nums">
      <figcaption className="flex items-center justify-between gap-1.5">
        <span className="min-w-0 truncate" title={format.format(selected.from ?? selected.at) + ' – ' + format.format(selected.at)}>{format.format(selected.from ?? selected.at)}
          {selected.from != null && selected.from !== selected.at && ' – ' + format.format(selected.at)}</span>
        <span className="shrink-0">{step === 1800000 ? t('每 30 分钟峰值') : step === 300000 ? t('每 5 分钟峰值') : t('实际采样值')}</span>
      </figcaption>
      <div className="grid grid-cols-3 gap-2">
        {paths.map(({ key, color, peak }) => (
          <div key={key} className="min-w-0">
            <div className="flex flex-col items-start gap-0.5">
              <span className="inline-flex items-center gap-1"><span className="size-2 rounded-full" style={{ backgroundColor: color }} />{labels[key]}</span>
              <strong className="text-[13px] font-medium text-foreground">{pct(selected[key])}</strong>
            </div>
            <button type="button" disabled={!peak} onClick={() => setCursor(peak?.at)}
              className="mt-0.5 block max-w-full truncate text-left text-[11px] enabled:underline enabled:decoration-dotted enabled:underline-offset-2 enabled:hover:text-brand"
              title={peak ? format.format(peak.at) : undefined}>
              {t('区间最高 {value}', { value: pct(peak?.[key]) })}
            </button>
          </div>
        ))}
      </div>
      <div className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 gap-y-1 text-[11px]">
        <div className="flex flex-col justify-between text-right leading-none"><span>100%</span><span>50%</span><span>0%</span></div>
        <svg className="my-1 h-28 min-w-0 w-full touch-pan-y overflow-visible" viewBox="0 0 600 100" preserveAspectRatio="none"
          role="img" aria-label={t('CPU、内存和工作盘使用率趋势')} tabIndex={0}
          onPointerLeave={e => { if (e.pointerType === 'mouse') setCursor(undefined) }}
          onBlur={() => setCursor(undefined)}
          onKeyDown={e => {
            if (e.key === 'Escape') setCursor(undefined)
            if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
            e.preventDefault()
            const i = points.indexOf(selected) + (e.key === 'ArrowLeft' ? -1 : 1)
            setCursor(points[Math.max(0, Math.min(i, points.length - 1))].at)
          }}
          onPointerMove={move} onPointerDown={move}>
          {[0, 50, 100].map(y => <path key={y} d={`M0 ${y}H600`} stroke="var(--border)" strokeDasharray={y === 50 ? '4 4' : ''} />)}
          {paths.map(({ key, color, path, solid }) => (
            <g key={key} fill="none" stroke={color} strokeWidth="2" strokeLinejoin="round" strokeLinecap="round">
              <path d={path} strokeOpacity={solid ? 0.5 : 1} vectorEffect="non-scaling-stroke" />
              {solid && <path d={solid} vectorEffect="non-scaling-stroke" />}
            </g>
          ))}
          {cursor != null && <path d={`M${600 * (selected.at - start) / width} 0V100`} stroke="currentColor" strokeDasharray="3 2" />}
          {paths.map(({ key, color }) => selected[key] != null && <circle key={key} cx={600 * (selected.at - start) / width} cy={100 - selected[key]} r="3" fill={color} />)}
        </svg>
        <div className="col-start-2 flex justify-between">
          <span>{format.format(start)}</span>
          {start !== end && <span>{format.format(end)}</span>}
        </div>
      </div>
      {paths.some(p => p.solid) && <p>{t('浅色线跨过缺测时段或工作盘容量变化，仅连接前后读数。')}</p>}
      {changed && <p className="break-words">{t('同机采集端发生过切换。所选时段由 {name} 采集。', { name: source ?? t('历史来源') })}</p>}
      {points.length === 1 && <p>{t('已记录第一个数据点，等待下一次采样。')}</p>}
    </figure>
  )
}
