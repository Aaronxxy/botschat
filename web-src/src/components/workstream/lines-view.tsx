import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { ChevronDown, GitBranch, LoaderCircle } from 'lucide-react'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { Empty } from '@/components/pichat/page'
import { Segmented } from '@/components/pichat/segmented'
import { ItemGraph, ItemProgress, ItemStatus, StepNode, refName, type WorkstreamContext } from '@/components/workstream/item-graph'
import { StepGraph } from '@/components/workstream/step-graph'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { errorText, getAndKeep, lastGet } from '@/lib/api'
import { useSettled } from '@/lib/settled'
import { useStore } from '@/lib/store'
import { normalizeTasks, STATUS_LABEL, type Task, type TaskStatus } from '@/lib/tasks'
import { dayLabel, type TimelineEvent, type TimelinePerson } from '@/lib/timeline'
import {
  buildWorkstreams,
  defaultGraphItem,
  eventLabel,
  etaLabel,
  eventText,
  ITEM_STATUS_LABEL,
  normalizeWorkstream,
  overdueHours,
  parseNoteSections,
  parsePrefix,
  sharedDoing,
  visibleWorking,
  stalledOf,
  alertOf,
  statusMismatch,
  stepsDoneItemOpen,
  quietText,
  HEALTH_LABEL,
  type Health,
  type ItemState,
  type Item,
  type ItemRef,
  type Line,
  type WsJob,
  type WsWorking,
} from '@/lib/workstream'
import { cn } from '@/lib/utils'
import { t, tp } from '@/lib/t'

// The workstreams view of the tasks page. Lines (tasks titled 【line】) as cards, the
// items under each, and the events of the whole line as a detail list. Nothing here knows about a
// team's roles or stages: the shape comes from the titles and the progress lines alone.

const HEALTH_DOT: Record<Health, string> = { ok: 'bg-success', risk: 'bg-warning', blocked: 'bg-destructive' }
const STATUS_DOT: Record<TaskStatus, string> = { doing: 'bg-brand', blocked: 'bg-warning', todo: 'bg-muted-foreground/50', done: 'bg-success' }
const COUNT_ORDER: ItemState[] = ['doing', 'waiting', 'risk', 'blocked', 'todo', 'done']

const hhmm = (ms: number) => new Date(ms).toTimeString().slice(0, 5)
/** The one-line summary: at most 40 characters; the full text stays in the tooltip. */
const shortText = (s: string) => (Array.from(s).length > 40 ? Array.from(s).slice(0, 40).join('') + '…' : s) // i18n-ignore: ellipsis

function Dot({ health }: { health: Health }) {
  return <span className={cn('size-2 shrink-0 rounded-full', HEALTH_DOT[health])} title={t(HEALTH_LABEL[health])} aria-label={t(HEALTH_LABEL[health])} />
}

/** A plain task row, for the lines that are not complete (unknown line, no prefix). */
function TaskLine({ task }: { task: Task }) {
  return (
    <li className="flex min-w-0 items-baseline gap-2 rounded-[6px] px-1.5 py-1 text-[12.5px]">
      <span className={cn('size-1.5 shrink-0 rounded-full', STATUS_DOT[task.status])} aria-hidden="true" />
      <span className="min-w-0 truncate text-foreground">{task.title}</span>
      <span className="ml-auto shrink-0 text-[11.5px] text-muted-foreground">
        {t(STATUS_LABEL[task.status])} · {task.assignee?.name ?? t('未指派')} · {dayLabel(task.updatedAt).date}
      </span>
    </li>
  )
}

/** Small flags on an item row: stalled, ETA / overdue, something running for it right now. */
function ItemFlags({ item }: { item: Item }) {
  const stalled = stalledOf(item)
  const held = alertOf(item)
  const late = item.eta ? overdueHours(item.eta, item.done < item.total) : 0
  const mismatch = [item.task, ...item.steps.map((s) => s.current)].some((x) => x && statusMismatch(x))
  const stepsDone = stepsDoneItemOpen(item)
  return (
    <>
      {stalled > 0 && <span className="shrink-0 text-[11.5px] text-warning">{t('停滞 {n} 小时', { n: stalled })}</span>}
      {held && (
        <span className={cn('min-w-0 truncate rounded-chip px-1.5 text-[11px]', held.alert.level === 'bad' ? 'bg-destructive/10 text-destructive' : 'bg-warning/10 text-warning')}>
          {held.alert.kind === 'blocked'
            ? t('{step} 累计受阻 {n} 小时', { step: held.step.name, n: held.alert.hours })
            : t('{step} 可开工，已等 {n} 小时', { step: held.step.name, n: held.alert.hours })}
          {quietText(held.alert)}
        </span>
      )}
      {mismatch && <span className="shrink-0 rounded-chip bg-warning/10 px-1.5 text-[11px] text-warning">{t('状态与进展标记不符')}</span>}
      {stepsDone && <span className="shrink-0 text-[11.5px] text-muted-foreground">{t('步骤已全部完成，事项仍进行中')}</span>}
      {late > 0 ? (
        <span className="shrink-0 text-[11.5px] text-destructive">{t('已超期 {n} 小时', { n: late })}</span>
      ) : item.eta && item.done < item.total ? (
        <span className="shrink-0 text-[11.5px] text-muted-foreground">{t('预计 {time}', { time: etaLabel(item.eta) })}</span>
      ) : null}
    </>
  )
}

/** "Waits for" / "holds up" links under an item row; each opens the other item. */
function ItemRefs({ item, onOpen }: { item: Item; onOpen: (r: ItemRef) => void }) {
  if (!item.blockedBy.length && !item.blocks.length) return null
  return (
    <span className="flex min-w-0 flex-wrap gap-x-3 pl-5 text-[11.5px]">
      {item.blockedBy.map((r) => (
        <button key={`b-${refName(r)}`} type="button" onClick={() => onOpen(r)} className="min-w-0 truncate text-warning hover:underline">
          {t('被 {ref} 卡住', { ref: refName(r, item.line) })}
        </button>
      ))}
      {item.blocks.map((r) => (
        <button key={`h-${refName(r)}`} type="button" onClick={() => onOpen(r)} className="min-w-0 truncate text-muted-foreground hover:text-foreground hover:underline">
          {t('卡住了 {ref}', { ref: refName(r, item.line) })}
        </button>
      ))}
    </span>
  )
}

/** The line's own 说明 / 重点 / 产物, at the top of an opened card. */
function LineNotes({ note }: { note: string }) {
  const n = parseNoteSections(note)
  const rows: [string, string, boolean][] = [
    [t('说明'), n.context, false],
    [t('重点'), n.highlights, false],
    [t('产物'), n.artifacts, true],
  ]
  if (!rows.some(([, body]) => body)) return null
  return (
    <dl className="flex flex-col gap-1 rounded-control bg-muted/40 px-2 py-1.5">
      {rows.map(([label, body, mono]) =>
        body ? (
          <div key={label} className="flex min-w-0 gap-2 text-[12.5px]">
            <dt className="shrink-0 font-medium text-muted-foreground">{label}</dt>
            <dd className={cn('min-w-0 break-words whitespace-pre-wrap text-body', mono && 'font-mono text-[12px]')}>{body}</dd>
          </div>
        ) : null,
      )}
    </dl>
  )
}

function Group({ title, count, note, open, onOpenChange, children }: { title: string; count: number; note?: string; open: boolean; onOpenChange: (v: boolean) => void; children: ReactNode }) {
  return (
    <Collapsible open={open} onOpenChange={onOpenChange}>
      <div className="rounded-card border border-border bg-card">
        <CollapsibleTrigger className="flex w-full items-center gap-1.5 px-2.5 py-2 text-left text-[12.5px] font-medium text-muted-foreground hover:text-foreground">
          <ChevronDown className={cn('size-3.5 transition-transform', !open && '-rotate-90')} />
          {title}
          <span className="font-normal tabular-nums">{count}</span>
          {note && <span className="font-normal text-warning">{note}</span>}
        </CollapsibleTrigger>
        <CollapsibleContent>
          <ul className="flex flex-col border-t border-border p-1">{children}</ul>
        </CollapsibleContent>
      </div>
    </Collapsible>
  )
}

/** One line's events, newest first; a row opens up to its full text. */
function Details({ line, tasks, events, people }: { line: Line; tasks: Task[]; events: TimelineEvent[]; people: Record<string, TimelinePerson> }) {
  const ids = new Set(tasks.map((x) => x.id))
  const evs = events.filter((e) => e.taskId && ids.has(e.taskId)).sort((a, b) => b.at - a.at)
  const [open, setOpen] = useState('')
  if (!evs.length) return <p className="px-1.5 py-2 text-[12px] text-muted-foreground">{t('还没有事件。')}</p>
  return (
    <ul className="flex flex-col">
      {evs.slice(0, 80).map((e, i) => {
        const key = `${e.taskId}-${e.at}-${i}`
        const rejected = evs.filter((x) => x.taskId === e.taskId && x.at <= e.at && x.kind === 'rejected').length
        return (
          <li key={key} className="border-b border-border/60 last:border-b-0">
            <button type="button" onClick={() => setOpen(open === key ? '' : key)} aria-expanded={open === key} className="flex w-full min-w-0 items-baseline gap-2 px-1.5 py-1 text-left text-[12px] hover:bg-accent">
              <span className="shrink-0 text-muted-foreground tabular-nums">
                {dayLabel(e.at).date} {hhmm(e.at)}
              </span>
              <span className={cn('shrink-0 font-medium', e.kind === 'rejected' ? 'text-destructive' : 'text-brand')}>{eventLabel(e, rejected)}</span>
              <span className={cn('min-w-0 flex-1 text-body', open !== key && 'truncate')}>{eventText(e)}</span>
              <span className="ml-auto shrink-0 text-muted-foreground">{people[e.actorId]?.name ?? ''}</span>
            </button>
            {open === key && e.title && <p className="px-1.5 pb-1 text-[11.5px] break-words text-muted-foreground">{line.name} · {e.title}</p>}
          </li>
        )
      })}
    </ul>
  )
}

function LineGraph({ line, ctx, onOpen }: { line: Line; ctx: WorkstreamContext; onOpen: (ref: ItemRef) => void }) {
  const [choice, setChoice] = useState(() => defaultGraphItem([line])?.name)
  const items = line.items.filter((it) => it.steps.length)
  const item = items.find((it) => it.name === choice) ?? defaultGraphItem([line])
  if (!item) {
    return (
      <p className="px-1.5 py-1 text-[12px] text-muted-foreground">
        {t('还没有步骤。把任务标题改为【{line}·{item}·步骤名】开头，步骤名写在括号内。', { line: line.name, item: line.items[0]?.name ?? t('事项') })}
      </p>
    )
  }
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <div className="flex items-center gap-2">
        {items.length > 1 ? (
          <Select value={item.name} onValueChange={setChoice}>
            <SelectTrigger size="sm" className="min-w-0 max-w-[60%]" aria-label={t('事项')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent position="popper">
              {items.map((it) => <SelectItem key={it.name} value={it.name}>{it.name}</SelectItem>)}
            </SelectContent>
          </Select>
        ) : <span className="truncate text-[13px] font-medium">{item.name}</span>}
        <ItemStatus item={item} />
        <button type="button" className="ml-auto shrink-0 text-xs text-brand hover:underline" onClick={() => onOpen({ line: line.name, item: item.name })}>
          {t('事项详情')}
        </button>
      </div>
      <ItemRefs item={item} onOpen={onOpen} />
      <StepGraph key={item.name} item={item} node={(step) => (
        <StepNode step={step} selected={false} onSelect={(s) => onOpen({ line: line.name, item: item.name, step: s.name })} ctx={ctx} />
      )} />
    </div>
  )
}

/**
 * The workstreams view: a pinned bar of decisions waiting for the reader, then one card per line
 * (health, goal, one-line summary, newest milestone, counts), each opening to its items and detail
 * list; unfinished lines (no 1-segment task) and tasks without a prefix come last, collapsed.
 */
// Fork-local: the membership the kept answers were fetched under. Once it is known and has changed
// (a group left or joined), the kept answers are not shown and the next request goes out.
let keptScope: string | undefined

export function LinesView({ onJump, className, scope = '' }: { onJump: (gid: string, seq: number) => void; className?: string; scope?: string }) {
  const tick = useSettled(useStore((s) => s.taskTick))
  const [tasks, setTasks] = useState<Task[] | null>(null)
  const [events, setEvents] = useState<TimelineEvent[]>([])
  const [people, setPeople] = useState<Record<string, TimelinePerson>>({})
  const [err, setErr] = useState('')
  const [truncated, setTruncated] = useState(false)
  const [omittedSteps, setOmittedSteps] = useState(0)
  const [openLine, setOpenLine] = useState<string>()
  const [tab, setTab] = useState<'graph' | 'items' | 'detail'>('graph')
  const [picked, setPicked] = useState<ItemRef | null>(null)
  const [unknownOpen, setUnknownOpen] = useState(false)
  const [unknownTouched, setUnknownTouched] = useState(false)
  const [looseOpen, setLooseOpen] = useState(false)
  const [jobs, setJobs] = useState<WsJob[]>([])
  const [snapshot, setSnapshot] = useState<WsWorking[]>([])
  const liveWorking = useStore((s) => s.working)
  const liveInfo = useStore((s) => s.workingInfo)
  const groups = useStore((s) => s.groups)

  useEffect(() => {
    const ac = new AbortController()
    setErr('')
    // Fork-local: the task page prefetches these two paths (prefetch.ts); show the kept answers at
    // once and share an in-flight prefetch of the same task revision instead of asking again.
    const TASKS = '/tasks?prefixed=1&status=all'
    const HISTORY = '/workstream'
    type Board = { tasks?: unknown[]; truncated?: boolean; omittedSteps?: number }
    const show = (board: Board, history: Record<string, unknown>) => {
      const data = normalizeWorkstream(history)
      setTasks(normalizeTasks(board.tasks))
      setEvents(data.events)
      setPeople(data.people)
      setJobs(data.jobs)
      setSnapshot(data.working)
      setTruncated(Boolean(board.truncated || history.truncated))
      setOmittedSteps(Number(board.omittedSteps) || 0)
    }
    // A different user: logout cleared the kept answers, and what is kept now is this user's.
    const sameUser = keptScope?.split(':')[0] === scope.split(':')[0]
    const reuse = keptScope === undefined || !scope || !sameUser || keptScope === scope
    const keptBoard = reuse ? lastGet<Board>(TASKS) : undefined
    const keptHistory = reuse ? lastGet<Record<string, unknown>>(HISTORY) : undefined
    if (keptBoard && keptHistory) show(keptBoard, keptHistory)
    // Without share, getAndKeep always asks the server (no in-flight or recent-answer reuse).
    const opts = { signal: ac.signal, ...(reuse ? { share: tick } : {}) }
    Promise.all([getAndKeep<Board>(TASKS, opts), getAndKeep<Record<string, unknown>>(HISTORY, opts)]).then(
      ([board, history]) => {
        if (ac.signal.aborted) return
        if (scope) keptScope = scope
        show(board, history)
      },
      (e) => {
        if (!ac.signal.aborted) setErr(errorText(e))
      },
    )
    return () => ac.abort()
  }, [tick])

  // Agents at work in a group right now (running, or a background job there): their steps there
  // are not stalled. Keyed as a string so the tree is rebuilt only when the set changes.
  const shared = useMemo(() => sharedDoing(tasks ?? []), [tasks])
  const ctx = useMemo<WorkstreamContext>(() => {
    const names = new Map(groups.map((g) => [g.id, g.name]))
    const working = visibleWorking(names, liveWorking, liveInfo, snapshot)
    return { working, jobs: jobs.filter((job) => names.has(job.groupId)), shared, groupName: (gid: string) => names.get(gid) ?? '' }
  }, [liveWorking, liveInfo, snapshot, jobs, groups, shared])
  // Background jobs can stay "running" after an unreported failure; they don't suppress stalls.
  const busyKey = useMemo(() => Object.entries(ctx.working)
    .flatMap(([gid, agents]) => Object.keys(agents).map((id) => `${gid}/${id}`))
    .sort().join('\n'), [ctx.working])
  const ws = useMemo(() => buildWorkstreams(tasks ?? [], events, Date.now(), new Set(busyKey ? busyKey.split('\n') : [])), [tasks, events, busyKey])
  const perLine = useMemo(() => {
    const m = new Map<string, Task[]>()
    for (const x of tasks ?? []) {
      const p = parsePrefix(x.title)
      if (!p) continue
      const list = m.get(p.segs[0])
      if (list) list.push(x)
      else m.set(p.segs[0], [x])
    }
    return m
  }, [tasks])
  // An explicit collapse ('') must survive background refreshes.
  const expanded = openLine ?? defaultGraphItem(ws.lines)?.line ?? ws.lines[0]?.name
  const pickedLine = ws.lines.find((line) => line.name === picked?.line)
  const pickedItem = pickedLine?.items.find((item) => item.name === picked?.item)
  const openRef = (r: ItemRef) => {
    const l = ws.lines.find((x) => x.name === r.line)
    const it = l?.items.find((x) => x.name === r.item)
    if (l && it) setPicked(r)
  }
  const pinned = useMemo(() => ws.lines.flatMap((l) => l.decisions.map((d) => ({ ...d, line: l.name }))).sort((a, b) => b.at - a.at), [ws])

  if (err) return <Empty>{err}</Empty>
  if (!tasks)
    return (
      <div className={cn('grid place-items-center py-10', className)}>
        <LoaderCircle className="size-4 animate-spin text-muted-foreground" aria-label={t('加载中')} />
      </div>
    )
  const empty = !ws.lines.length && !ws.unknown.length && !ws.unclassified.length
  // An unknown line with unfinished work opens on its own (until the reader collapses it).
  const unknownHasOpen = ws.unknown.some((u) => u.tasks.some((x) => x.status !== 'done'))
  const unknownExpanded = unknownTouched ? unknownOpen : unknownHasOpen
  if (empty && !truncated)
    return (
      <Empty icon={<GitBranch />} title={t('还没有主线任务')}>
        {t('任务标题以【主线】【主线·事项】【主线·事项·步骤】开头时，就会按主线分到这里。')}
      </Empty>
    )

  return (
    <div className={cn('flex flex-col gap-2', className)}>
      {truncated && <p role="status" className="text-xs text-warning">{t('仅显示最近的记录，较早的任务或进展可能缺失。')}</p>}
      {omittedSteps > 0 && <p role="status" className="text-xs text-muted-foreground">{t('较早的 {n} 个已完成步骤未显示。', { n: omittedSteps })}</p>}
      {pinned.length > 0 && (
        <section className="flex flex-col gap-1 rounded-card border border-border bg-card p-2">
          <h2 className="px-0.5 text-[12.5px] font-medium text-foreground">{t('待你决定')}</h2>
          <ul className="flex flex-col">
            {pinned.map((d) => (
              <li key={`${d.groupId}-${d.seq}-${d.at}`}>
                <button type="button" onClick={() => d.seq && onJump(d.groupId, d.seq)} className="flex w-full min-w-0 items-baseline gap-2 rounded-[6px] px-1.5 py-1 text-left text-[12.5px] hover:bg-accent">
                  <span className="min-w-0 flex-1 truncate text-foreground">{d.title}</span>
                  <span className="shrink-0 text-[11.5px] text-muted-foreground">{d.line}</span>
                  <span className="shrink-0 text-[11.5px] text-muted-foreground tabular-nums">{dayLabel(d.at).date}</span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}

      {ws.lines.map((line) => {
        const lineTasks = perLine.get(line.name) ?? []
        const open = expanded === line.name
        return (
          <section key={line.name} className="rounded-card border border-border bg-card">
            <button
              type="button"
              onClick={() => setOpenLine(open ? '' : line.name)}
              aria-expanded={open}
              className="flex w-full flex-col gap-1 px-2.5 py-2 text-left hover:bg-accent/40"
            >
              <span className="flex min-w-0 items-baseline gap-2">
                <Dot health={line.health} />
                <span className="min-w-0 truncate text-[13px] font-medium text-foreground">{line.name}</span>
                <span className="shrink-0 text-[11.5px] text-muted-foreground">{t(HEALTH_LABEL[line.health])}</span>
                {line.staleGoal && (
                  <span className="shrink-0 rounded-chip bg-warning/10 px-1.5 text-[11px] text-warning">{t('目标可能过期')}</span>
                )}
                <ChevronDown className={cn('ml-auto size-3.5 shrink-0 text-muted-foreground transition-transform', !open && '-rotate-90')} />
              </span>
              {line.goal && (
                <span className="line-clamp-1 text-[12px] text-muted-foreground">{t('目标：{goal}', { goal: line.goal })}</span>
              )}
              <span className="line-clamp-1 text-[12.5px] text-body" title={line.summary}>
                {line.summary ? [t('主线记录'), line.task?.progressAt ? `${dayLabel(line.task.progressAt).date} ${hhmm(line.task.progressAt)}` : '', shortText(line.summary)].filter(Boolean).join(' · ') : t('还没有写总结')}
              </span>
              <span className="flex flex-wrap gap-x-3 text-[11.5px] text-muted-foreground">
                {line.lastMilestone && (
                  <span className="min-w-0 truncate">
                    ★ {dayLabel(line.lastMilestone.at).date} {line.lastMilestone.text}
                  </span>
                )}
                {COUNT_ORDER.filter((state) => line.counts.items[state] > 0).map((state) => (
                  <span key={state}>{tp('{n} 个事项 · {state}', line.counts.items[state], { state: t(ITEM_STATUS_LABEL[state]) })}</span>
                ))}
                {line.counts.needsDecision > 0 && <span>{tp('{n} 件待你决定', line.counts.needsDecision)}</span>}
                {line.counts.stalled > 0 && <span className="text-warning">{tp('{n} 个步骤停滞', line.counts.stalled)}</span>}
                {line.eta && line.task?.status !== 'done' ? (
                  overdueHours(line.eta, true) > 0 ? (
                    <span className="text-destructive">{t('已超期 {n} 小时', { n: overdueHours(line.eta, true) })}</span>
                  ) : (
                    <span>{t('预计 {time}', { time: etaLabel(line.eta) })}</span>
                  )
                ) : null}
              </span>
            </button>
            {open && (
              <div className="flex flex-col gap-1.5 border-t border-border px-2.5 py-2">
                <Segmented
                  label={t('显示方式')}
                  value={tab}
                  onValueChange={(v) => { setOpenLine(line.name); setTab(v as typeof tab) }}
                  options={[
                    { value: 'graph', label: t('流程图') },
                    { value: 'items', label: t('事项') },
                    { value: 'detail', label: t('明细') },
                  ]}
                />
                {tab === 'graph' && <LineGraph line={line} ctx={ctx} onOpen={openRef} />}
                {line.task && <LineNotes note={line.task.note} />}
                {tab === 'items' && (
                  line.items.length ? (
                    <ul className="flex flex-col">
                      {line.items.map((it) => (
                        <li key={it.name}>
                          <button
                            type="button"
                            onClick={() => setPicked({ line: line.name, item: it.name })}
                            className="flex w-full min-w-0 flex-col gap-0.5 rounded-[6px] px-1.5 py-1 text-left hover:bg-accent"
                          >
                            <span className="flex w-full min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
                              <span className="min-w-0 shrink truncate text-[12.5px] font-medium text-foreground">{it.name}</span>
                              <ItemStatus item={it} />
                              <span className="shrink-0 text-[11.5px] text-muted-foreground tabular-nums">
                                {it.steps.length ? `${it.done}/${it.total}` : t('未拆步骤')}
                              </span>
                              <ItemFlags item={it} />
                            </span>
                            <ItemProgress item={it} />
                          </button>
                          <ItemRefs item={it} onOpen={openRef} />
                        </li>
                      ))}
                    </ul>
                  ) : (
                    <p className="px-1.5 py-1 text-[12px] text-muted-foreground">{t('这条主线还没有事项')}</p>
                  )
                )}
                {tab === 'detail' && <Details line={line} tasks={lineTasks} events={events} people={people} />}
              </div>
            )}
          </section>
        )
      })}

      {ws.unknown.length > 0 && (
        <Group
          title={t('未知主线')}
          count={ws.unknown.length}
          {...(unknownHasOpen ? { note: t('{n} 组有未完成的任务', { n: ws.unknown.filter((u) => u.tasks.some((x) => x.status !== 'done')).length }) } : {})}
          open={unknownExpanded}
          onOpenChange={(v) => { setUnknownTouched(true); setUnknownOpen(v) }}
        >
          {ws.unknown.map((u) => (
            <li key={u.name} className="flex flex-col">
              <span className="px-1.5 pt-1 text-[12px] font-medium text-body">{u.name}</span>
              <ul>
                {u.tasks.map((x) => (
                  <TaskLine key={x.id} task={x} />
                ))}
              </ul>
            </li>
          ))}
        </Group>
      )}
      {ws.unclassified.length > 0 && (
        <Group title={t('未归类')} count={ws.unclassified.length} open={looseOpen} onOpenChange={setLooseOpen}>
          {ws.unclassified.map((x) => (
            <TaskLine key={x.id} task={x} />
          ))}
        </Group>
      )}

      {pickedLine && pickedItem && (
        <ItemGraph key={JSON.stringify([pickedLine.name, pickedItem.name, picked?.step])} line={pickedLine} item={pickedItem} initialStep={picked?.step} events={events} people={people} ctx={ctx} onOpenItem={openRef} onClose={() => setPicked(null)} onJump={onJump} />
      )}
    </div>
  )
}
