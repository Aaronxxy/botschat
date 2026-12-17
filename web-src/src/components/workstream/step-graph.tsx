import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { edgeState, type EdgeState, type Item, type Step } from '@/lib/workstream'
import { routeGraphEdges, type GraphRect, type GraphRoute } from '@/lib/graph-route'
import { cn } from '@/lib/utils'
import { t, tk } from '@/lib/t'

// An item's steps as columns, joined by lines (what comes after what). The colour of a
// line says how the later step stands towards the earlier one; a solid line is a written 依赖, a
// dashed one is inferred from the order things finished.

export const EDGE_STYLE: Record<EdgeState, { stroke: string; fill: string; text: string; label: string }> = {
  sequence: { stroke: 'stroke-muted-foreground/55', fill: 'fill-muted-foreground/55', text: 'text-muted-foreground', label: tk('按时间或交付推断') },
  past: { stroke: 'stroke-muted-foreground/60', fill: 'fill-muted-foreground/60', text: 'text-muted-foreground', label: tk('后一步已完成') },
  handed: { stroke: 'stroke-brand', fill: 'fill-brand', text: 'text-brand', label: tk('前一步已完成') },
  waiting: { stroke: 'stroke-warning', fill: 'fill-warning', text: 'text-warning', label: tk('在等前一步') },
  stuck: { stroke: 'stroke-destructive', fill: 'fill-destructive', text: 'text-destructive', label: tk('前一步卡住了') },
  linked: { stroke: 'stroke-brand/70', fill: 'fill-brand/70', text: 'text-brand', label: tk('按交付衔接') },
}

interface Path extends GraphRoute {
  state: EdgeState
  near: boolean
}

/** The edges of an item with their state, for both the graph and the phone list. */
export function itemEdges(item: Item): { from: Step; to: Step; state: EdgeState; declared: boolean; back: boolean }[] {
  const by = new Map(item.steps.map((s) => [s.key, s]))
  const out = []
  for (const e of item.edges) {
    const from = by.get(e.from)
    const to = by.get(e.to)
    if (from && to) out.push({ from, to, state: edgeState(from, to, e.declared, !!e.relaxed), declared: e.declared, back: !!e.back })
  }
  return out
}

export function StepGraph({ item, selected, node }: { item: Item; selected?: string; node: (s: Step) => ReactNode }) {
  const box = useRef<HTMLDivElement>(null)
  const [paths, setPaths] = useState<Path[]>([])
  const [size, setSize] = useState({ w: 0, h: 0, scrollable: false })
  const edges = itemEdges(item)
  const hasEdges = edges.length > 0
  const colOf = new Map<string, number>()
  item.columns.forEach((col, ci) => col.forEach((s) => colOf.set(s.key, ci)))
  const geometry = edges.map((e, i) => ({ key: `${e.from.key}>${e.to.key}#${i}`, from: e.from.key, to: e.to.key, declared: e.declared, back: e.back }))
  const meta = new Map(geometry.map((g, i) => [g.key, edges[i]]))
  const sig =
    item.columns.map((col) => col.map((s) => s.key).join(',')).join('|') +
    '|' +
    geometry.map((g) => `${g.from}>${g.to}:${g.declared}:${g.back}`).join('|') +
    `#${selected ?? ''}`
  // Any edge means the columns are stages: parallel nodes stack vertically so columns stay narrow
  // and cross-column lines can route around them. Without edges, parallel nodes stay side by side.
  const needsBottom = edges.some((e) => {
    const fc = colOf.get(e.from.key) ?? 0
    const tc = colOf.get(e.to.key) ?? 0
    return e.back || tc <= fc || tc > fc + 1
  })

  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    const draw = () => {
      const base = el.getBoundingClientRect()
      const rect = new Map<string, GraphRect>()
      for (const n of el.querySelectorAll<HTMLElement>('[data-step]')) {
        const r = n.getBoundingClientRect()
        rect.set(n.dataset.step!, { left: r.left - base.left, top: r.top - base.top, right: r.right - base.left, bottom: r.bottom - base.top })
      }
      const colRects: GraphRect[] = []
      for (const n of el.querySelectorAll<HTMLElement>('[data-column]')) {
        const ci = Number(n.dataset.column)
        const r = n.getBoundingClientRect()
        colRects[ci] = { left: r.left - base.left, top: r.top - base.top, right: r.right - base.left, bottom: r.bottom - base.top }
      }
      const routes = routeGraphEdges(geometry, rect, colOf, colRects)
      // Ignore the previous SVG's dimensions when the viewport shrinks.
      let w = el.clientWidth
      let h = el.clientHeight
      for (const r of rect.values()) {
        w = Math.max(w, r.right)
        h = Math.max(h, r.bottom)
      }
      for (const r of routes) {
        w = Math.max(w, r.maxX)
        h = Math.max(h, r.maxY)
      }
      const out: Path[] = []
      for (const r of routes) {
        const e = meta.get(r.key)
        if (!e) continue
        out.push({
          ...r,
          state: e.state,
          near: !!selected && (e.from.key === selected || e.to.key === selected),
        })
      }
      setPaths(out)
      setSize({ w, h, scrollable: w > base.width + 1 })
    }
    draw()
    const ro = new ResizeObserver(draw)
    ro.observe(el)
    for (const n of el.querySelectorAll('[data-step], [data-column]')) ro.observe(n)
    return () => ro.disconnect()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sig, item])

  const used = new Set(edges.map((e) => e.state))
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-2">
      <div className="min-w-0 overflow-x-auto pt-2 pb-1">
        <div ref={box} className={cn('relative flex min-w-full items-start gap-10', hasEdges && 'pt-4', needsBottom && 'pb-10')}>
          <svg className="pointer-events-none absolute top-0 left-0 overflow-visible" width={size.w} height={size.h} aria-hidden="true">
            {paths.map((p) => (
              <g key={p.key}>
                <path d={p.d} fill="none" className={EDGE_STYLE[p.state].stroke} strokeWidth={p.near ? 2.5 : 1.75} strokeDasharray={p.declared ? undefined : '5 4'} />
                <path d={p.head} className={EDGE_STYLE[p.state].fill} />
                {p.label && (
                  <text x={p.label.x} y={p.label.y} textAnchor="middle" className="fill-muted-foreground text-[10.5px]">
                    {t('返工')}
                  </text>
                )}
              </g>
            ))}
          </svg>
          {item.columns.map((col, ci) => (
            <div key={ci} data-column={ci} className="relative flex min-w-[150px] flex-1 shrink-0 flex-col gap-1">
              {col.length > 1 && <span className="px-0.5 text-[10.5px] text-muted-foreground">{t('同列展示')}</span>}
              <div className={cn('flex min-w-0 items-start gap-3', hasEdges ? 'flex-col' : 'flex-row')}>
                {col.map((s) => (
                  <div key={s.key} data-step={s.key} className={cn('min-w-[150px]', hasEdges ? 'w-full' : 'flex-1')}>
                    {node(s)}
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </div>
      {size.scrollable && <p className="text-[11.5px] text-muted-foreground">{t('左右滑动查看后续步骤')}</p>}
      {edges.length > 0 && <EdgeLegend states={used} dashed={edges.some((e) => !e.declared)} solid={edges.some((e) => e.declared)} />}
    </div>
  )
}

/** What the colours and the dashes mean, for those in use. */
export function EdgeLegend({ states, dashed, solid }: { states: Set<EdgeState>; dashed: boolean; solid: boolean }) {
  const order: EdgeState[] = ['stuck', 'waiting', 'linked', 'handed', 'past', 'sequence']
  return (
    <ul className="flex flex-wrap gap-x-3 gap-y-0.5 text-[11px] text-muted-foreground">
      {order
        .filter((s) => states.has(s))
        .map((s) => (
          <li key={s} className="flex items-center gap-1">
            <svg width="18" height="6" aria-hidden="true">
              <line x1="0" y1="3" x2="18" y2="3" className={EDGE_STYLE[s].stroke} strokeWidth="2" />
            </svg>
            {t(EDGE_STYLE[s].label)}
          </li>
        ))}
      {solid && <li>{t('实线：写明的依赖')}</li>}
      {dashed && <li>{t('虚线：按完成先后或交付消息推断')}</li>}
    </ul>
  )
}
