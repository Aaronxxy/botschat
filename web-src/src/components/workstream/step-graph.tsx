import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { edgeState, type EdgeState, type Item, type Step } from '@/lib/workstream'
import { cn } from '@/lib/utils'
import { t, tk } from '@/lib/t'

// An item's steps as columns, joined by lines (what comes after what). The colour of a
// line says how the later step stands towards the earlier one; a solid line is a written 依赖, a
// dashed one is inferred from the order things finished.

export const EDGE_STYLE: Record<EdgeState, { stroke: string; fill: string; text: string; label: string }> = {
  sequence: { stroke: 'stroke-muted-foreground/55', fill: 'fill-muted-foreground/55', text: 'text-muted-foreground', label: tk('按时间推断') },
  past: { stroke: 'stroke-muted-foreground/60', fill: 'fill-muted-foreground/60', text: 'text-muted-foreground', label: tk('后一步已完成') },
  handed: { stroke: 'stroke-brand', fill: 'fill-brand', text: 'text-brand', label: tk('前一步已完成') },
  waiting: { stroke: 'stroke-warning', fill: 'fill-warning', text: 'text-warning', label: tk('在等前一步') },
  stuck: { stroke: 'stroke-destructive', fill: 'fill-destructive', text: 'text-destructive', label: tk('前一步卡住了') },
}

interface Path {
  key: string
  d: string
  head: string
  state: EdgeState
  declared: boolean
  near: boolean
  /** Where a rework link's label goes. */
  label?: { x: number; y: number }
}

/** The edges of an item with their state, for both the graph and the phone list. */
export function itemEdges(item: Item): { from: Step; to: Step; state: EdgeState; declared: boolean; back: boolean }[] {
  const by = new Map(item.steps.map((s) => [s.name, s]))
  const out = []
  for (const e of item.edges) {
    const from = by.get(e.from)
    const to = by.get(e.to)
    if (from && to) out.push({ from, to, state: edgeState(from, to, e.declared), declared: e.declared, back: !!e.back })
  }
  return out
}

export function StepGraph({ item, selected, node }: { item: Item; selected?: string; node: (s: Step) => ReactNode }) {
  const box = useRef<HTMLDivElement>(null)
  const [paths, setPaths] = useState<Path[]>([])
  const [size, setSize] = useState({ w: 0, h: 0, scrollable: false })
  const edges = itemEdges(item)
  const sig = edges.map((e) => `${e.from.name}>${e.to.name}:${e.state}:${e.declared}:${e.back}`).join('|') + `#${selected ?? ''}`

  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    const draw = () => {
      const base = el.getBoundingClientRect()
      const rect = new Map<string, DOMRect>()
      for (const n of el.querySelectorAll<HTMLElement>('[data-step]')) rect.set(n.dataset.step!, n.getBoundingClientRect())
      // Ignore the previous SVG's dimensions when the viewport shrinks.
      let w = el.clientWidth
      let h = el.clientHeight
      for (const r of rect.values()) w = Math.max(w, r.right - base.left)
      const out: Path[] = []
      for (const e of edges) {
        const a = rect.get(e.from.name)
        const b = rect.get(e.to.name)
        if (!a || !b) continue
        const near = !!selected && (e.from.name === selected || e.to.name === selected)
        if (e.back) {
          // Rework: from under the later card back to under the earlier one, arrow pointing up.
          const bx1 = a.left + a.width / 2 - base.left
          const by1 = a.bottom - base.top
          const bx2 = b.left + b.width / 2 - base.left
          const by2 = b.bottom - base.top
          const dip = Math.max(by1, by2) + 28
          out.push({
            key: `${e.from.name}>${e.to.name}`,
            d: `M${bx1},${by1} C${bx1},${dip} ${bx2},${dip} ${bx2},${by2 + 7}`,
            head: `M${bx2},${by2} L${bx2 - 4},${by2 + 7} L${bx2 + 4},${by2 + 7} Z`,
            state: e.state,
            declared: true,
            near,
            label: { x: (bx1 + bx2) / 2, y: dip - 4 },
          })
          h = Math.max(h, dip + 4)
          continue
        }
        const x1 = a.right - base.left
        const y1 = a.top + a.height / 2 - base.top
        const x2 = b.left - base.left
        const y2 = b.top + Math.min(b.height / 2, 20) - base.top
        const dx = Math.max(16, (x2 - x1) / 2)
        out.push({
          key: `${e.from.name}>${e.to.name}`,
          d: `M${x1},${y1} C${x1 + dx},${y1} ${x2 - 6 - dx},${y2} ${x2 - 6},${y2}`,
          head: `M${x2},${y2} L${x2 - 7},${y2 - 4} L${x2 - 7},${y2 + 4} Z`,
          state: e.state,
          declared: e.declared,
          near,
        })
        w = Math.max(w, x2)
        h = Math.max(h, y1, y2)
      }
      setPaths(out)
      setSize({ w, h, scrollable: w > base.width + 1 })
    }
    draw()
    const ro = new ResizeObserver(draw)
    ro.observe(el)
    for (const n of el.querySelectorAll('[data-step]')) ro.observe(n)
    return () => ro.disconnect()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sig, item])

  const used = new Set(edges.map((e) => e.state))
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-2">
      <div className="min-w-0 overflow-x-auto pt-2 pb-1">
        <div ref={box} className={cn('relative flex min-w-full items-start gap-10', edges.some((e) => e.back) && 'pb-8')}>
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
            <div key={ci} className="relative flex min-w-[150px] flex-1 flex-col gap-3">
              {col.map((s) => (
                <div key={s.name} data-step={s.name}>
                  {node(s)}
                </div>
              ))}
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
  const order: EdgeState[] = ['stuck', 'waiting', 'handed', 'past', 'sequence']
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
      {dashed && <li>{t('虚线：按完成先后推断')}</li>}
    </ul>
  )
}
