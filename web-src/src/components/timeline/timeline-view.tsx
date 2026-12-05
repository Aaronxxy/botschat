import { useEffect, useMemo, useState } from 'react'
import { GanttChart, LoaderCircle } from 'lucide-react'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { api, errorText } from '@/lib/api'
import { navigate } from '@/lib/router'
import { setState, useStore } from '@/lib/store'
import { STATUS_LABEL, type TaskStatus } from '@/lib/tasks'
import {
  active,
  cells,
  dayLabel,
  isDone,
  KIND_LABEL,
  laneBlocks,
  normalizeTimeline,
  segments,
  TIMELINE_DAYS,
  type Cell,
  type Lane,
  type TimelineData,
  type TimelineEvent,
} from '@/lib/timeline'
import { cn } from '@/lib/utils'

const LANE_PX = 92
const DAY_PX = 36

function DaysSwitch({ value, onChange }: { value: number; onChange: (n: number) => void }) {
  return (
    <ToggleGroup
      type="single"
      spacing={0}
      value={String(value)}
      aria-label="显示天数"
      onValueChange={(v) => v && onChange(Number(v))}
      className="h-7 w-fit gap-0.5 rounded-control bg-accent p-0.5"
    >
      {TIMELINE_DAYS.map((n) => (
        <ToggleGroupItem
          key={n}
          value={String(n)}
          className="h-6 rounded-[5px]! px-2.5 text-[12px] font-normal text-muted-foreground hover:bg-transparent hover:text-foreground data-[state=on]:bg-card data-[state=on]:text-foreground data-[state=on]:shadow-hairline"
        >
          {n} 天
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  )
}

function CellMark({ c, selected, onClick, label }: { c: Cell; selected: boolean; onClick: () => void; label: string }) {
  const n = c.events.length
  const tone = c.rejected ? 'bg-destructive/15 text-destructive border-destructive/40' : c.done ? 'bg-success/15 text-success border-success/40' : n ? 'bg-brand-light text-brand border-brand/40' : 'bg-card text-muted-foreground border-border'
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={label}
      aria-pressed={selected}
      title={label}
      className={cn(
        'relative z-10 grid h-7 w-8 place-items-center rounded-[6px] border text-[11.5px] font-medium tabular-nums transition-shadow',
        tone,
        selected && 'ring-2 ring-foreground/60',
      )}
    >
      {n || <span className="text-[10px] font-normal">{c.runs}次</span>}
      {c.fail > 0 && <span className="absolute -top-1 -right-1 size-2 rounded-full bg-destructive" aria-hidden="true" />}
    </button>
  )
}

function cellLabel(name: string, day: string, c: Cell) {
  const parts = [
    c.created && `新建 ${c.created}`,
    c.done && `完成 ${c.done}`,
    c.rejected && `打回 ${c.rejected}`,
    c.other && `其他变化 ${c.other}`,
    c.runs && `运行 ${c.runs} 次${c.fail ? `（失败 ${c.fail}）` : ''}`,
  ].filter(Boolean)
  return `${name} ${day}：${parts.join('，')}`
}

function LaneRow({ lane, row, d, sel, onPick }: { lane: Lane; row: Cell[]; d: TimelineData; sel: Sel; onPick: (s: Sel) => void }) {
  const segs = segments(row)
  return (
    <div className="flex items-center" style={{ height: 36 }}>
      <div
        className="sticky left-0 z-20 flex h-full shrink-0 items-center bg-card pr-1.5 text-[12.5px] text-body"
        style={{ width: LANE_PX, paddingLeft: 4 + lane.depth * 10 }}
        title={lane.title ? `${lane.name}（${lane.title}）` : lane.name}
      >
        <span className="min-w-0 truncate">{lane.name}</span>
      </div>
      <div className="relative flex h-full" style={{ width: d.days * DAY_PX }}>
        {segs.map(([a, b]) => (
          <span
            key={a}
            aria-hidden="true"
            className="absolute top-1/2 h-0.5 -translate-y-1/2 rounded-full bg-brand/35"
            style={{ left: a * DAY_PX + DAY_PX / 2, width: (b - a) * DAY_PX }}
          />
        ))}
        {row.map((c, i) => (
          <div key={i} className="grid shrink-0 place-items-center" style={{ width: DAY_PX }}>
            {active(c) && (
              <CellMark
                c={c}
                selected={sel?.lane === lane.id && sel.day === i}
                onClick={() => onPick(sel?.lane === lane.id && sel.day === i ? null : { lane: lane.id, day: i })}
                label={cellLabel(lane.name, dayLabel(d.dayStarts[i]).date, c)}
              />
            )}
          </div>
        ))}
      </div>
    </div>
  )
}

type Sel = { lane: string; day: number } | null

function eventText(e: TimelineEvent, d: TimelineData) {
  const who = d.people[e.actorId]?.name || ''
  switch (e.kind) {
    case 'status':
      return `${who} 改成「${STATUS_LABEL[e.status as TaskStatus] ?? e.status}」`
    case 'assigned':
      return e.detail || `${who} 改了负责人`
    case 'rejected':
      return `${who} 打回`
    case 'passed':
      return `${who} 审核通过`
    case 'answered':
      return `${who} 选了「${e.detail ?? ''}」`
    default:
      return who
  }
}

function Details({ d, sel, row, showGroup, onJump }: { d: TimelineData; sel: NonNullable<Sel>; row: Cell[]; showGroup: boolean; onJump: (e: TimelineEvent) => void }) {
  const c = row[sel.day]
  const { date, week } = dayLabel(d.dayStarts[sel.day])
  const name = d.people[sel.lane]?.name || sel.lane
  return (
    <div className="flex flex-col gap-1 rounded-control border border-border bg-background p-2">
      <div className="flex items-baseline gap-2 px-1 text-[12.5px]">
        <span className="font-medium text-foreground">{name}</span>
        <span className="text-muted-foreground">
          {date} {week}
        </span>
        {c.runs > 0 && (
          <span className="ml-auto text-muted-foreground tabular-nums">
            运行 {c.runs} 次{c.fail ? `，失败 ${c.fail}` : ''}
          </span>
        )}
      </div>
      {!c.events.length ? (
        <p className="px-1 py-1 text-[12.5px] text-muted-foreground">这天只有运行，没有任务和待决定的变化。</p>
      ) : (
        <ul className="flex flex-col">
          {c.events.map((e, i) => (
            <li key={i}>
              <button
                type="button"
                disabled={!e.seq}
                onClick={() => onJump(e)}
                className="flex w-full flex-col gap-0.5 rounded-[6px] px-1.5 py-1.5 text-left enabled:hover:bg-accent disabled:cursor-default"
              >
                <span className="flex min-w-0 items-baseline gap-2 text-[12px]">
                  <span className="shrink-0 text-muted-foreground tabular-nums">
                    {new Date(e.at).toTimeString().slice(0, 5)}
                    {e.approx ? '≈' : ''}
                  </span>
                  <span
                    className={cn(
                      'shrink-0 font-medium',
                      e.kind === 'rejected' ? 'text-destructive' : isDone(e) ? 'text-success' : e.kind === 'asked' || e.kind === 'answered' ? 'text-warning' : 'text-brand',
                    )}
                  >
                    {isDone(e) ? '完成' : KIND_LABEL[e.kind] ?? e.kind}
                  </span>
                  <span className="min-w-0 truncate text-muted-foreground">{eventText(e, d)}</span>
                  {showGroup && <span className="ml-auto max-w-[40%] shrink-0 truncate text-muted-foreground">{d.groups[e.groupId]}</span>}
                </span>
                <span className={cn('line-clamp-2 text-[13px] break-words text-body', e.kind === 'deleted' && 'line-through')}>{e.title}</span>
                {e.kind === 'rejected' && e.detail && <span className="line-clamp-2 text-[12px] text-muted-foreground">{e.detail}</span>}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

/**
 * v1.1.0: one lane per person or agent, one column per day. A box is a day with task changes,
 * decisions or runs (green: something finished, red: something sent back); a line joins active
 * days and breaks after two empty ones. Click a box for what happened.
 */
export function TimelineView({ groupId, className }: { groupId?: string; className?: string }) {
  const [days, setDays] = useState(7)
  const [data, setData] = useState<TimelineData | null>(null)
  const [err, setErr] = useState('')
  const [sel, setSel] = useState<Sel>(null)
  const tick = useStore((s) => s.taskTick)

  useEffect(() => {
    const ac = new AbortController()
    const q = new URLSearchParams({ days: String(days) })
    if (groupId) q.set('groupId', groupId)
    api<Record<string, unknown>>('GET', `/timeline?${q}`, undefined, { signal: ac.signal }).then(
      (r) => {
        setData(normalizeTimeline(r))
        setErr('')
      },
      (e) => !ac.signal.aborted && setErr(errorText(e)),
    )
    return () => ac.abort()
  }, [days, groupId, tick])
  useEffect(() => setSel(null), [days, groupId])

  const grid = useMemo(() => (data ? cells(data) : new Map<string, Cell[]>()), [data])
  const blocks = useMemo(() => (data ? laneBlocks(data, grid) : []), [data, grid])
  const today = data ? data.days - 1 : -1

  const jump = (e: TimelineEvent) => {
    if (!e.seq) return
    setState({ focus: { gid: e.groupId, seq: e.seq } })
    if (!groupId) navigate(`#/g/${encodeURIComponent(e.groupId)}`)
  }

  return (
    <div className={cn('flex min-w-0 flex-col gap-2', className)}>
      <div className="flex items-center gap-2">
        <DaysSwitch value={days} onChange={setDays} />
        <span className="ml-auto text-[11.5px] text-muted-foreground">绿：有完成 · 红：被打回 · 数字：变化数</span>
      </div>
      {err && !data ? (
        <p className="py-6 text-center text-[13px] text-destructive">{err}</p>
      ) : !data ? (
        <div className="grid place-items-center py-8">
          <LoaderCircle className="size-4 animate-spin text-muted-foreground" aria-label="加载中" />
        </div>
      ) : !blocks.length ? (
        <div className="flex flex-col items-center gap-2 px-4 py-8 text-center">
          <GanttChart className="size-5 text-muted-foreground" />
          <p className="text-[13px] text-muted-foreground">最近 {data.days} 天没有任务变化、待决定和运行。</p>
        </div>
      ) : (
        <>
          <div className="overflow-x-auto rounded-control border border-border bg-card pb-1">
            <div style={{ width: LANE_PX + data.days * DAY_PX }}>
              <div className="sticky top-0 flex border-b border-border">
                <div className="sticky left-0 z-20 shrink-0 bg-card" style={{ width: LANE_PX }} />
                {data.dayStarts.map((ms, i) => {
                  const { date, week } = dayLabel(ms)
                  return (
                    <div key={ms} className={cn('flex shrink-0 flex-col items-center py-1 text-[10.5px] leading-tight text-muted-foreground tabular-nums', i === today && 'font-medium text-foreground')} style={{ width: DAY_PX }}>
                      <span>{date}</span>
                      <span>{i === today ? '今天' : week}</span>
                    </div>
                  )
                })}
              </div>
              {blocks.map((b) => (
                <div key={b.key} className="flex flex-col">
                  {b.name && (
                    <div className="sticky left-0 w-fit px-1 pt-2 pb-0.5 text-[11.5px] font-medium text-muted-foreground">{b.name}</div>
                  )}
                  {b.lanes.map((l) => (
                    <LaneRow key={l.id} lane={l} row={grid.get(l.id) ?? Array.from({ length: data.days }, () => ({ events: [], created: 0, done: 0, rejected: 0, other: 0, runs: 0, fail: 0 }))} d={data} sel={sel} onPick={setSel} />
                  ))}
                </div>
              ))}
            </div>
          </div>
          {sel && grid.get(sel.lane) ? (
            <Details d={data} sel={sel} row={grid.get(sel.lane)!} showGroup={!groupId} onJump={jump} />
          ) : (
            <p className="text-[12px] text-muted-foreground">点一个方块，看那天做了什么；点任务能跳到它来源的消息。≈ 是 v1.1.0 之前的任务，只知道新建和完成的时间。</p>
          )}
        </>
      )}
    </div>
  )
}
