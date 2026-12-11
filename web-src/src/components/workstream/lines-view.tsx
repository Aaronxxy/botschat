import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { ChevronDown, GitBranch, LoaderCircle } from 'lucide-react'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { Empty } from '@/components/pichat/page'
import { Segmented } from '@/components/pichat/segmented'
import { ItemGraph } from '@/components/workstream/item-graph'
import { errorText, getAndKeep, lastGet } from '@/lib/api'
import { useStore } from '@/lib/store'
import { normalizeTasks, STATUS_LABEL, type Task, type TaskStatus } from '@/lib/tasks'
import { dayLabel, normalizeTimeline, type TimelineEvent, type TimelinePerson } from '@/lib/timeline'
import {
  buildWorkstreams,
  currentStep,
  eventLabel,
  eventText,
  HEALTH_LABEL,
  itemLine,
  parseNoteSections,
  parsePrefix,
  type Health,
  type Item,
  type Line,
} from '@/lib/workstream'
import { cn } from '@/lib/utils'
import { t, tp } from '@/lib/t'

// Fork-local: the "workstreams" view of the tasks page. Lines (tasks titled 【line】) as cards, the
// items under each, and the events of the whole line as a detail list. Nothing here knows about a
// team's roles or stages: the shape comes from the titles and the progress lines alone.

const HEALTH_DOT: Record<Health, string> = { ok: 'bg-success', risk: 'bg-warning', blocked: 'bg-destructive' }
const STATUS_DOT: Record<TaskStatus, string> = { doing: 'bg-brand', blocked: 'bg-warning', todo: 'bg-muted-foreground/50', done: 'bg-success' }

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

function Group({ title, count, open, onOpenChange, children }: { title: string; count: number; open: boolean; onOpenChange: (v: boolean) => void; children: ReactNode }) {
  return (
    <Collapsible open={open} onOpenChange={onOpenChange}>
      <div className="rounded-card border border-border bg-card">
        <CollapsibleTrigger className="flex w-full items-center gap-1.5 px-2.5 py-2 text-left text-[12.5px] font-medium text-muted-foreground hover:text-foreground">
          <ChevronDown className={cn('size-3.5 transition-transform', !open && '-rotate-90')} />
          {title}
          <span className="font-normal tabular-nums">{count}</span>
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

/**
 * The workstreams view: a pinned bar of decisions waiting for the reader, then one card per line
 * (health, goal, one-line summary, newest milestone, counts), each opening to its items and detail
 * list; unfinished lines (no 1-segment task) and tasks without a prefix come last, collapsed.
 */
export function LinesView({ onJump, className }: { onJump: (gid: string, seq: number) => void; className?: string }) {
  const tick = useStore((s) => s.taskTick)
  const [tasks, setTasks] = useState<Task[] | null>(null)
  const [events, setEvents] = useState<TimelineEvent[]>([])
  const [people, setPeople] = useState<Record<string, TimelinePerson>>({})
  const [err, setErr] = useState('')
  const [openLine, setOpenLine] = useState('')
  const [tab, setTab] = useState<'items' | 'detail'>('items')
  const [picked, setPicked] = useState<{ line: Line; item: Item } | null>(null)
  const [unknownOpen, setUnknownOpen] = useState(false)
  const [looseOpen, setLooseOpen] = useState(false)

  useEffect(() => {
    const ac = new AbortController()
    setErr('')
    const tp = '/tasks?prefixed=1&status=all'
    const kept = lastGet<{ tasks?: unknown[] }>(tp)
    if (kept) setTasks(normalizeTasks(kept.tasks))
    getAndKeep<{ tasks?: unknown[] }>(tp, { signal: ac.signal }).then(
      (r) => setTasks(normalizeTasks(r.tasks)),
      (e) => {
        if (!ac.signal.aborted) setErr(errorText(e))
      },
    )
    const tl = '/timeline?days=30'
    const put = (raw: Record<string, unknown> | undefined) => {
      if (!raw) return
      const d = normalizeTimeline(raw)
      setEvents(d.events)
      setPeople(d.people)
    }
    put(lastGet<Record<string, unknown>>(tl))
    getAndKeep<Record<string, unknown>>(tl, { signal: ac.signal }).then(put, () => {})
    return () => ac.abort()
  }, [tick])

  const ws = useMemo(() => buildWorkstreams(tasks ?? [], events), [tasks, events])
  const perLine = useMemo(() => {
    const m = new Map<string, Task[]>()
    for (const x of tasks ?? []) {
      const p = parsePrefix(x.title)
      if (!p) continue
      m.set(p.segs[0], [...(m.get(p.segs[0]) ?? []), x])
    }
    return m
  }, [tasks])
  const pinned = useMemo(() => ws.lines.flatMap((l) => l.decisions.map((d) => ({ ...d, line: l.name }))).sort((a, b) => b.at - a.at), [ws])

  if (err && !tasks) return <Empty>{err}</Empty>
  if (!tasks)
    return (
      <div className={cn('grid place-items-center py-10', className)}>
        <LoaderCircle className="size-4 animate-spin text-muted-foreground" aria-label={t('加载中')} />
      </div>
    )
  const empty = !ws.lines.length && !ws.unknown.length && !ws.unclassified.length
  if (empty)
    return (
      <Empty icon={<GitBranch />} title={t('还没有主线任务')}>
        {t('任务标题以【主线】【主线·事项】【主线·事项·步骤】开头时，就会按主线分到这里。')}
      </Empty>
    )

  return (
    <div className={cn('flex flex-col gap-2', className)}>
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
        const open = openLine === line.name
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
                {line.summary ? shortText(line.summary) : t('还没有写总结')}
              </span>
              <span className="flex flex-wrap gap-x-3 text-[11.5px] text-muted-foreground">
                {line.lastMilestone && (
                  <span className="min-w-0 truncate">
                    ★ {dayLabel(line.lastMilestone.at).date} {line.lastMilestone.text}
                  </span>
                )}
                <span>{tp('{n} 个事项进行中', line.counts.open)}</span>
                <span>{tp('{n} 个卡住', line.counts.blocked)}</span>
                <span>{tp('{n} 件待你决定', line.counts.needsDecision)}</span>
              </span>
            </button>
            {open && (
              <div className="flex flex-col gap-1.5 border-t border-border px-2.5 py-2">
                {line.task && <LineNotes note={line.task.note} />}
                <Segmented
                  label={t('显示方式')}
                  value={tab}
                  onValueChange={(v) => setTab(v as 'items' | 'detail')}
                  options={[
                    { value: 'items', label: t('事项') },
                    { value: 'detail', label: t('明细') },
                  ]}
                />
                {tab === 'items' ? (
                  line.items.length ? (
                    <ul className="flex flex-col">
                      {line.items.map((it) => {
                        const step = currentStep(it)
                        return (
                          <li key={it.name}>
                            <button
                              type="button"
                              onClick={() => setPicked({ line, item: it })}
                              className="flex w-full min-w-0 items-baseline gap-2 rounded-[6px] px-1.5 py-1 text-left hover:bg-accent"
                            >
                              <Dot health={it.health} />
                              <span className="min-w-0 shrink truncate text-[12.5px] font-medium text-foreground">{it.name}</span>
                              <span className="shrink-0 text-[11.5px] text-muted-foreground tabular-nums">
                                {it.done}/{it.total}
                              </span>
                              {step && <span className="shrink-0 text-[11.5px] text-muted-foreground">{t('停在 {step}', { step: step.name })}</span>}
                              <span className="min-w-0 flex-1 truncate text-[12px] text-muted-foreground">{itemLine(it)}</span>
                            </button>
                          </li>
                        )
                      })}
                    </ul>
                  ) : (
                    <p className="px-1.5 py-1 text-[12px] text-muted-foreground">{t('这条主线还没有事项')}</p>
                  )
                ) : (
                  <Details line={line} tasks={lineTasks} events={events} people={people} />
                )}
              </div>
            )}
          </section>
        )
      })}

      {ws.unknown.length > 0 && (
        <Group title={t('未知主线')} count={ws.unknown.length} open={unknownOpen} onOpenChange={setUnknownOpen}>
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

      {picked && (
        <ItemGraph line={picked.line} item={picked.item} events={events} people={people} onClose={() => setPicked(null)} onJump={onJump} />
      )}
    </div>
  )
}
