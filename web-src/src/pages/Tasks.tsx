import { lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react'
import { ListChecks, LoaderCircle } from 'lucide-react'
import { useConfirm } from '@/components/pichat/confirm'
import { Empty, Page } from '@/components/pichat/page'
import { canDeleteTask } from '@/components/tasks/task-panel'
import { TaskDialog, type TaskDraft } from '@/components/tasks/task-dialog'
import { TaskRow } from '@/components/tasks/task-row'
import { TimelineView } from '@/components/timeline/timeline-view'
import { GoalLines } from '@/components/workstream/goal-lines'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Segmented } from '@/components/pichat/segmented'
import { errorText, getAndKeep, lastGet } from '@/lib/api'
import { initialTaskView, TASK_VIEW_KEY, type TaskView } from '@/lib/prefetch'
import { navigate } from '@/lib/router'
import { deleteTask, fail, getState, loadInfo, setState, useStore } from '@/lib/store'
import { boardQuery, matchesBoard, normalizeTasks, removeTask, sortTasks, upsertTask, type Task, type TaskPerson } from '@/lib/tasks'
import { orgSections, type ChartAgent } from '@/lib/timeline'
import { locale, t, tp } from '@/lib/t'

const ProjectFiles = lazy(() => import('@/components/tasks/project-files').then(m => ({ default: m.ProjectFiles })))
const SwarmView = lazy(() => import('@/components/swarm/swarm-view').then((m) => ({ default: m.SwarmView })))

type Scope = 'me' | 'all'
type View = TaskView | 'swarm'
const ANYONE = '__all'

/** #/tasks: tasks across all my groups. */
export function Tasks() {
  const me = useStore((s) => s.me)
  const meId = me?.id ?? ''
  const info = useStore((s) => s.info)
  const lastEvent = useStore((s) => s.lastTaskEvent)
  const tick = useStore((s) => s.taskTick)
  // A membership change may arrive without a task event. Discard the whole
  // workstream snapshot (including open details) even if the next fetch fails.
  const membershipRevision = useStore(s => s.membershipRevision)
  const membership = useStore((s) => s.groupsLoaded ? s.groups.map((g) => g.id).sort().join(',') : null)
  const groupIds = useMemo(() => membership === null ? null : new Set(membership.split(',')), [membership])
  const [scope, setScope] = useState<Scope>('all')
  const [person, setPerson] = useState(ANYONE)
  const [status, setStatus] = useState<'open' | 'all'>('open')
  const [received, setTasks] = useState<Task[] | null>(null)
  const tasks = useMemo(() => groupIds && received ? received.filter(t => groupIds.has(t.groupId)) : received, [groupIds, received])
  const [err, setErr] = useState('')
  const [people, setPeople] = useState<Map<string, TaskPerson>>(() => new Map())
  const [draft, setDraft] = useState<TaskDraft | null>(null)
  const [reload, setReload] = useState(0)
  const swarm = useStore(s => s.route.name === 'tasks' ? s.route.swarm : undefined)
  const [normalView, setViewState] = useState<TaskView>(initialTaskView)
  const view: View = !__PICHAT_DEMO__ && swarm !== undefined ? 'swarm' : normalView
  const isBoard = view === 'org' || view === 'list'
  const [chart, setChart] = useState<{ orgs: { id: string; name: string }[]; chart: ChartAgent[] } | null>(null)
  const { ask, dialog } = useConfirm()

  useEffect(() => {
    if (view !== 'org') return
    const ac = new AbortController()
    type Chart = { orgs?: { id: string; name: string }[]; chart?: ChartAgent[] }
    const kept = lastGet<Chart>('/orgs/chart')
    if (kept) setChart({ orgs: kept.orgs ?? [], chart: kept.chart ?? [] })
    getAndKeep<Chart>('/orgs/chart', { signal: ac.signal, share: getState().taskTick }).then(
      (r) => setChart({ orgs: r.orgs ?? [], chart: r.chart ?? [] }),
      () => { if (!ac.signal.aborted) setChart((chart) => chart ?? { orgs: [], chart: [] }) },
    )
    return () => ac.abort()
  }, [view])

  const assignee = scope === 'me' ? 'me' : person === ANYONE ? undefined : person
  const filter = useMemo(() => ({ assignee, status }), [assignee, status])

  useEffect(() => {
    if (!isBoard) return
    const ac = new AbortController()
    setErr('')
    const path = `/tasks?${boardQuery(filter)}`
    const kept = lastGet<{ tasks?: unknown[] }>(path)
    if (kept) setTasks(normalizeTasks(kept.tasks))
    getAndKeep<{ tasks?: unknown[] }>(path, { signal: ac.signal, share: getState().taskTick }).then(
      (r) => setTasks(normalizeTasks(r.tasks)),
      (e) => {
        if (!ac.signal.aborted) setErr(errorText(e))
      },
    )
    return () => ac.abort()
  }, [filter, isBoard, reload])

  // Live: apply 'task' events that match the filters; a resync (no event) refetches.
  const seenTick = useRef(tick)
  useEffect(() => {
    if (tick === seenTick.current) return
    seenTick.current = tick
    if (!lastEvent) {
      setReload((n) => n + 1)
      return
    }
    setTasks((list) => {
      if (!list) return list
      const t = lastEvent.task
      if (t && matchesBoard(t, filter, meId)) {
        const prev = list.find((x) => x.id === t.id)
        // SSE task JSON may omit groupName; keep the one we had.
        return upsertTask(list, prev && !t.groupName ? { ...t, groupName: prev.groupName } : t)
      }
      return removeTask(list, lastEvent.taskId)
    })
  }, [tick]) // only on new events; filter/lastEvent are read at that moment

  // Everyone seen as an assignee stays in the person select, whatever the current filter.
  useEffect(() => {
    if (!tasks?.length) return
    setPeople((p) => {
      let changed = false
      const n = new Map(p)
      for (const t of tasks)
        if (t.assignee && !n.has(t.assignee.id)) {
          n.set(t.assignee.id, t.assignee)
          changed = true
        }
      return changed ? n : p
    })
  }, [tasks])
  const personList = useMemo(() => [...people.values()].sort((a, b) => a.name.localeCompare(b.name, locale())), [people])

  const sorted = useMemo(() => (tasks ? sortTasks(tasks) : []), [tasks])
  const sections = useMemo(() => (chart ? orgSections(sorted, chart.orgs, chart.chart, meId) : []), [sorted, chart, meId])
  const ensureInfo = (t: Task) => {
    if (!info[t.groupId]) loadInfo(t.groupId).catch(() => {})
  }
  const toGroup = (t: Task) => navigate(`#/g/${encodeURIComponent(t.groupId)}?tasks`)
  const jumpTo = (gid: string, seq: number) => {
    setState({ focus: { gid, seq } })
    navigate(`#/g/${encodeURIComponent(gid)}`)
  }
  const jump = (t: Task) => {
    if (t.sourceSeq) jumpTo(t.groupId, t.sourceSeq)
  }
  const setView = (v: TaskView) => {
    setViewState(v)
    try {
      globalThis.localStorage?.setItem(TASK_VIEW_KEY, v)
    } catch {
      /* storage blocked */
    }
  }
  const remove = async (task: Task) => {
    if (!(await ask({ title: t('删除这个任务？'), description: t('「{title}」会从任务列表里删除，不能恢复。', { title: task.title }), confirmText: t('删除'), destructive: true }))) return
    deleteTask(task).catch(fail)
  }
  const edit = (t: Task) => {
    ensureInfo(t)
    setDraft({ mode: 'edit', task: t })
  }
  const draftGid = draft?.mode === 'edit' ? draft.task.groupId : draft?.gid
  useEffect(() => {
    if (draftGid && groupIds && !groupIds.has(draftGid)) setDraft(null)
  }, [draftGid, groupIds])
  const row = (t: Task) => {
    const g = info[t.groupId]
    return (
      <TaskRow
        key={t.id}
        task={t}
        meId={meId}
        members={g?.members}
        canDelete={canDeleteTask(t, meId, g?.myRole)}
        showGroup
        onJump={jump}
        onEdit={edit}
        onDelete={remove}
        onGroup={toGroup}
        onMenu={ensureInfo}
      />
    )
  }

  return (
    <Page title={t('任务')} back="#/" className={view === 'swarm' ? 'max-w-[1080px] gap-3 py-3' : 'gap-3'}>
      <div className="max-w-full shrink-0 overflow-x-auto">
        <Segmented
          label={t('显示方式')}
          value={view}
          onValueChange={(v) => {
            if (v === 'swarm') navigate('#/tasks/swarm')
            else {
              setView(v as TaskView)
              if (swarm !== undefined) navigate('#/tasks')
            }
          }}
          options={[
            { value: 'org', label: t('按组织') },
            { value: 'list', label: t('列表') },
            { value: 'timeline', label: t('时间线') },
            { value: 'lines', label: t('主线') },
            ...(__PICHAT_DEMO__ ? [] : [{ value: 'swarm', label: 'Swarm' }, { value: 'files', label: t('项目文件') }]),
          ]}
        />
      </div>
      {view === 'swarm' ? (
        <Suspense fallback={<LoaderCircle className="size-4 animate-spin self-center" aria-label={t('加载中')} />}>
          {membership !== null && <SwarmView key={`${meId}:${membership}`} runId={swarm || ''} onJump={jumpTo} />}
        </Suspense>
      ) : view === 'files' ? (
        <Suspense fallback={<LoaderCircle className="size-4 animate-spin self-center" aria-label={t('加载中')} />}>
          <ProjectFiles key={`${meId}:${membership}`} jump={jumpTo} />
        </Suspense>
      ) : view === 'timeline' ? (
        <TimelineView />
      ) : view === 'lines' ? (
        <>
          {!__PICHAT_DEMO__ && <a href="#/tasks/swarm" className="w-fit text-[13px] font-medium text-brand hover:underline">{t('查看本次协作')} · Swarm ↗</a>}
          <GoalLines meId={meId} key={`${meId}:${membershipRevision}`} onJump={jumpTo} />
        </>
      ) : (
      <>
      <div className="flex flex-wrap items-center gap-2">
        <Segmented
          label={t('范围')}
          value={scope}
          onValueChange={(v) => setScope(v as Scope)}
          options={[
            { value: 'me', label: t('我的') },
            { value: 'all', label: t('全部') },
          ]}
        />
        {scope === 'all' && (
          <Select value={person} onValueChange={setPerson}>
            <SelectTrigger size="sm" className="w-40 bg-background" aria-label={t('负责人')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent position="popper">
              <SelectItem value={ANYONE}>{t('所有人')}</SelectItem>
              {personList.map((p) => (
                <SelectItem key={p.id} value={p.id}>
                  {p.name}
                  {p.id === meId ? t('（我）') : ''}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
        <span className="ml-auto" />
        <Segmented
          label={t('状态')}
          value={status}
          onValueChange={(v) => setStatus(v as 'open' | 'all')}
          options={[
            { value: 'open', label: t('未完成') },
            { value: 'all', label: t('全部') },
          ]}
        />
      </div>
      {err && !tasks ? (
        <Empty>{err}</Empty>
      ) : !tasks ? (
        <div className="grid place-items-center py-10">
          <LoaderCircle className="size-4 animate-spin text-muted-foreground" aria-label={t('加载中')} />
        </div>
      ) : !sorted.length ? (
        <Empty icon={<ListChecks />} title={t('没有任务')}>
          {status === 'open' ? t('这里没有未完成的任务。') : t('这里还没有任务。')}
          {t('在群聊里点「任务」新建，或者在消息上选「转为任务」。')}
        </Empty>
      ) : view === 'org' && chart ? (
        <div className="flex flex-col gap-3">
          {sections.map((sec) => (
            <section key={sec.key} className="flex flex-col gap-1.5">
              <h2 className="flex items-baseline gap-2 px-1 text-[13px] font-medium text-foreground">
                {sec.name}
                <span className="font-normal text-muted-foreground tabular-nums">{tp('{n} 个任务', sec.count)}</span>
              </h2>
              <div className="flex flex-col gap-2 rounded-card border border-border bg-card p-1.5">
                {sec.people.map((p) => (
                  <div key={p.key} className="flex flex-col gap-0.5">
                    <h3 className="flex h-7 items-center gap-1.5 px-2 text-[12.5px] font-medium text-body" style={{ paddingLeft: 8 + p.depth * 14 }}>
                      <span className="min-w-0 truncate">{p.name}</span>
                      {p.title && <span className="min-w-0 truncate font-normal text-muted-foreground">{p.title}</span>}
                      <span className="ml-auto font-normal text-muted-foreground tabular-nums">{p.tasks.length}</span>
                    </h3>
                    <ul className="flex flex-col">{p.tasks.map(row)}</ul>
                  </div>
                ))}
              </div>
            </section>
          ))}
        </div>
      ) : (
        <ul className="flex flex-col gap-0.5 rounded-card border border-border bg-card p-1.5">
          {sorted.map((t) => {
            const g = info[t.groupId]
            return (
              <TaskRow
                key={t.id}
                task={t}
                meId={meId}
                members={g?.members}
                canDelete={canDeleteTask(t, meId, g?.myRole)}
                showGroup
                onJump={jump}
                onEdit={edit}
                onDelete={remove}
                onGroup={toGroup}
                onMenu={ensureInfo}
              />
            )
          })}
        </ul>
      )}
      </>
      )}
      <TaskDialog draft={draft} onClose={() => setDraft(null)} members={draftGid ? info[draftGid]?.members : undefined} tasks={draftGid ? tasks?.filter((x) => x.groupId === draftGid) : undefined} meId={meId} />
      {dialog}
    </Page>
  )
}
