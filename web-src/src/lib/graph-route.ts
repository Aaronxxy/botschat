/** Pure geometry for the workstream graphs: columns, cards and routed edges (no DOM here). */
export interface GraphRect {
  left: number
  top: number
  right: number
  bottom: number
}

export interface GraphRouteEdge {
  key: string
  from: string
  to: string
  declared: boolean
  back?: boolean
}

export interface GraphPoint {
  x: number
  y: number
}

export interface GraphRoute {
  key: string
  from: string
  to: string
  declared: boolean
  back: boolean
  cross: boolean
  d: string
  head: string
  entry: GraphPoint
  points: GraphPoint[]
  label?: { x: number; y: number }
  maxX: number
  maxY: number
}

const fmt = (n: number) => String(Math.round(n * 100) / 100 || 0)
const centerY = (r: GraphRect) => (r.top + r.bottom) / 2

/** A rounded polyline through the corners; duplicate points are dropped. */
export function roundedPath(points: ReadonlyArray<readonly [number, number]>, radius = 6): string {
  const clean: [number, number][] = []
  for (const [x, y] of points) {
    const prev = clean[clean.length - 1]
    if (prev && Math.abs(prev[0] - x) < 0.001 && Math.abs(prev[1] - y) < 0.001) continue
    clean.push([x, y])
  }
  if (clean.length < 2) return ''
  let d = `M${fmt(clean[0][0])},${fmt(clean[0][1])}`
  for (let i = 1; i < clean.length - 1; i++) {
    const [px, py] = clean[i - 1]
    const [cx, cy] = clean[i]
    const [nx, ny] = clean[i + 1]
    const l1 = Math.hypot(cx - px, cy - py)
    const l2 = Math.hypot(nx - cx, ny - cy)
    if (l1 < 0.001 || l2 < 0.001) continue
    const r = Math.min(radius, l1 / 2, l2 / 2)
    if (r < 0.5) {
      d += ` L${fmt(cx)},${fmt(cy)}`
      continue
    }
    const ax = cx + ((px - cx) / l1) * r
    const ay = cy + ((py - cy) / l1) * r
    const bx = cx + ((nx - cx) / l2) * r
    const by = cy + ((ny - cy) / l2) * r
    d += ` L${fmt(ax)},${fmt(ay)} Q${fmt(cx)},${fmt(cy)} ${fmt(bx)},${fmt(by)}`
  }
  const last = clean[clean.length - 1]
  d += ` L${fmt(last[0])},${fmt(last[1])}`
  return d
}

function assignPorts(
  groups: Map<string, GraphRouteEdge[]>,
  rects: ReadonlyMap<string, GraphRect>,
  other: (e: GraphRouteEdge) => string,
): Map<string, number> {
  const out = new Map<string, number>()
  for (const [id, list] of groups) {
    const r = rects.get(id)
    if (!r) continue
    const h = r.bottom - r.top
    const sorted = [...list].sort((a, b) => {
      const ra = rects.get(other(a))
      const rb = rects.get(other(b))
      return (ra ? centerY(ra) : 0) - (rb ? centerY(rb) : 0) || a.key.localeCompare(b.key)
    })
    if (sorted.length === 1) {
      out.set(sorted[0].key, r.top + Math.min(h / 2, 20))
      continue
    }
    const inset = Math.min(10, h / 4)
    for (let i = 0; i < sorted.length; i++) {
      out.set(sorted[i].key, r.top + inset + ((h - 2 * inset) * i) / (sorted.length - 1))
    }
  }
  return out
}

/**
 * Route every edge. Edges spanning more than one column travel through the gap after the source
 * and before the target, around the intermediate columns (above or below), so they never run
 * behind intermediate cards. Multiple edges enter a card at separate ports on its left edge.
 */
export function routeGraphEdges(
  edges: readonly GraphRouteEdge[],
  rects: ReadonlyMap<string, GraphRect>,
  colOf: ReadonlyMap<string, number>,
  colRects: readonly GraphRect[],
): GraphRoute[] {
  const usable = edges.filter((e) => rects.has(e.from) && rects.has(e.to))
  const forward = usable.filter((e) => {
    if (e.back) return false
    const fromCol = colOf.get(e.from) ?? 0
    const toCol = colOf.get(e.to) ?? 0
    return toCol > fromCol
  })
  const outgoing = new Map<string, GraphRouteEdge[]>()
  const incoming = new Map<string, GraphRouteEdge[]>()
  for (const e of forward) {
    outgoing.set(e.from, [...(outgoing.get(e.from) ?? []), e])
    incoming.set(e.to, [...(incoming.get(e.to) ?? []), e])
  }
  const outY = assignPorts(outgoing, rects, (e) => e.to)
  const inY = assignPorts(incoming, rects, (e) => e.from)
  const forwardSet = new Set(forward.map((e) => e.key))

  const routes: GraphRoute[] = []
  for (const e of usable) {
    const a = rects.get(e.from)!
    const b = rects.get(e.to)!
    const colFrom = colOf.get(e.from) ?? 0
    const colTo = colOf.get(e.to) ?? 0
    if (!forwardSet.has(e.key)) {
      // Rework/cycle/same-column link: arc underneath and point up at the target bottom.
      const bx1 = (a.left + a.right) / 2
      const by1 = a.bottom
      const bx2 = (b.left + b.right) / 2
      const by2 = b.bottom
      const dip = Math.max(by1, by2) + 28
      routes.push({
        key: e.key,
        from: e.from,
        to: e.to,
        declared: e.declared,
        back: true,
        cross: false,
        d: `M${fmt(bx1)},${fmt(by1)} C${fmt(bx1)},${fmt(dip)} ${fmt(bx2)},${fmt(dip)} ${fmt(bx2)},${fmt(by2 + 7)}`,
        head: `M${fmt(bx2)},${fmt(by2)} L${fmt(bx2 - 4)},${fmt(by2 + 7)} L${fmt(bx2 + 4)},${fmt(by2 + 7)} Z`,
        entry: { x: bx2, y: by2 },
        points: [{ x: bx1, y: by1 }, { x: bx2, y: by2 + 7 }],
        label: { x: (bx1 + bx2) / 2, y: dip - 4 },
        maxX: Math.max(a.right, b.right, bx1, bx2),
        maxY: dip + 4,
      })
      continue
    }
    const x1 = a.right
    const y1 = outY.get(e.key) ?? a.top + Math.min((a.bottom - a.top) / 2, 20)
    const x2 = b.left
    const y2 = inY.get(e.key) ?? b.top + Math.min((b.bottom - b.top) / 2, 20)
    const head = `M${fmt(x2)},${fmt(y2)} L${fmt(x2 - 7)},${fmt(y2 - 4)} L${fmt(x2 - 7)},${fmt(y2 + 4)} Z`
    if (colTo - colFrom <= 1) {
      const dx = Math.max(16, (x2 - x1) / 2)
      routes.push({
        key: e.key,
        from: e.from,
        to: e.to,
        declared: e.declared,
        back: false,
        cross: false,
        d: `M${fmt(x1)},${fmt(y1)} C${fmt(x1 + dx)},${fmt(y1)} ${fmt(x2 - 6 - dx)},${fmt(y2)} ${fmt(x2 - 6)},${fmt(y2)}`,
        head,
        entry: { x: x2, y: y2 },
        points: [{ x: x1, y: y1 }, { x: x2 - 6, y: y2 }],
        maxX: Math.max(a.right, b.right, x2),
        maxY: Math.max(y1, y2, a.bottom, b.bottom),
      })
      continue
    }
    // Cross-column edge: go through the gaps around the intermediate columns.
    let gx1 =
      colRects[colFrom] && colRects[colFrom + 1]
        ? (colRects[colFrom].right + colRects[colFrom + 1].left) / 2
        : x1 + Math.max(12, (x2 - x1) / 4)
    let gx2 =
      colRects[colTo - 1] && colRects[colTo]
        ? (colRects[colTo - 1].right + colRects[colTo].left) / 2
        : x2 - Math.max(12, (x2 - x1) / 4)
    if (!(gx1 > x1)) gx1 = x1 + Math.max(8, (x2 - x1) / 4)
    if (!(gx2 < x2)) gx2 = x2 - Math.max(8, (x2 - x1) / 4)
    if (!(gx2 > gx1)) {
      gx1 = x1 + Math.max(6, (x2 - x1) / 6)
      gx2 = x2 - Math.max(6, (x2 - x1) / 6)
    }
    const mids: GraphRect[] = []
    for (let c = colFrom + 1; c < colTo; c++) {
      const cr = colRects[c]
      if (cr) mids.push(cr)
    }
    let trackY: number
    let maxY = Math.max(a.bottom, b.bottom, y1, y2)
    if (mids.length) {
      const minTop = Math.min(...mids.map((r) => r.top))
      const maxBottom = Math.max(...mids.map((r) => r.bottom))
      const topTrack = minTop - 12
      const bottomTrack = maxBottom + 12
      const topOK = topTrack >= 2
      const topCost = Math.abs(y1 - topTrack) + Math.abs(y2 - topTrack)
      const bottomCost = Math.abs(y1 - bottomTrack) + Math.abs(y2 - bottomTrack)
      if (topOK && topCost <= bottomCost) {
        trackY = topTrack
        maxY = Math.max(maxY, trackY)
      } else {
        trackY = bottomTrack
        maxY = Math.max(maxY, trackY + 2)
      }
    } else if (Math.min(y1, y2) - 12 >= 2) {
      trackY = Math.min(y1, y2) - 12
      maxY = Math.max(maxY, trackY)
    } else {
      trackY = Math.max(y1, y2) + 12
      maxY = Math.max(maxY, trackY + 2)
    }
    const pts: GraphPoint[] = [
      { x: x1, y: y1 },
      { x: gx1, y: y1 },
      { x: gx1, y: trackY },
      { x: gx2, y: trackY },
      { x: gx2, y: y2 },
      { x: x2 - 6, y: y2 },
    ]
    routes.push({
      key: e.key,
      from: e.from,
      to: e.to,
      declared: e.declared,
      back: false,
      cross: true,
      d: roundedPath(pts.map((p) => [p.x, p.y] as const), 6),
      head,
      entry: { x: x2, y: y2 },
      points: pts,
      maxX: Math.max(a.right, b.right, x2, gx1, gx2),
      maxY,
    })
  }
  return routes
}
