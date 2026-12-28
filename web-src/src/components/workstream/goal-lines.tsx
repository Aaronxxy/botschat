import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { ArrowLeft, ArrowUpRight, Check, ChevronRight, CircleAlert, CircleHelp, Clock3, GitBranch, LoaderCircle, MessageCircleQuestion, Target } from 'lucide-react'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { api, errorText, getAndKeep, lastGet } from '@/lib/api'
import { fmtTime } from '@/lib/format'
import { executionText } from '@/lib/goal-flow'
import { trackingLabel, updateLabel } from './goal-labels'
import { detailVersion, goalBoard, isHeld, latestExecution, staleCheck, markRead, readKey, restoreRead, trimRead, type Goal, type GoalPage, type GoalSource, type ReadMarkers } from '@/lib/goal-lines'
import { getState, useStore } from '@/lib/store'
import { STATUS_LABEL } from '@/lib/tasks'
import { navigate } from '@/lib/router'
import { t } from '@/lib/t'
import { cn } from '@/lib/utils'

const loadFlow = () => import('./goal-flow')
const GoalFlow = lazy(() => loadFlow().then(m => ({ default: m.GoalFlow })))
const LinesView = lazy(() => import('./lines-view').then(m => ({ default: m.LinesView })))
type Jump = (groupId: string, seq: number) => void
const path = '/workstream/goals'
const muted = 'inline-flex items-center justify-center gap-1 rounded-md px-2 py-1.5 text-xs text-muted-foreground hover:bg-accent hover:text-foreground'
const link = 'inline-flex items-center gap-1 text-xs font-medium text-brand hover:underline'
const spinner = () => <LoaderCircle aria-label={t('加载中')} className="mx-auto my-8 size-4 animate-spin text-muted-foreground" />

// Coalesce live updates, including those received on a slow connection.
// Finish the current read before starting one for the latest revision.
// A membership or account change still unmounts the entire overview.
function useOverview() {
  const tick = useStore(s => s.taskTick)
  const [revision, setRevision] = useState(tick)
  const overview = useGoals(revision)
  const pending = overview.pending
  const dirty = tick !== revision
  useEffect(() => {
    if (!dirty) return
    let active = true
    const timer = setTimeout(async () => {
      await pending.current
      if (active) setRevision(getState().taskTick)
    }, 1200)
    return () => { active = false; clearTimeout(timer) }
  }, [dirty, revision, pending])
  return overview
}

function useGoals(revision: number | string, id?: string) {
  // Same-session overview only. Still revalidate in the background and
  // always load the selected task from its own authorized detail endpoint.
  const [data, setData] = useState<GoalPage | null>(() =>
    id === undefined && typeof revision === 'number'
      ? lastGet<GoalPage>(path, { share: revision, maxAgeMs: 60_000 }) ?? null
      : null)
  const [error, setError] = useState('')
  const [attempt, setAttempt] = useState(0)
  const pending = useRef<Promise<void> | null>(null)
  useEffect(() => {
    if (id === '') {
      setData(null)
      setError('')
      return
    }
    const ac = new AbortController()
    const signal = ac.signal
    setError('')
    const request = id
      ? api<GoalPage>('GET', path + '?id=' + encodeURIComponent(id), undefined, { signal })
      : getAndKeep<GoalPage>(path, { signal, share: typeof revision === 'number' ? revision : undefined })
    pending.current = request.then(result => {
      if (!signal.aborted) setData(result)
    }, e => {
      if (signal.aborted) return
      setData(null)
      setError(errorText(e))
    })
    return () => ac.abort()
  }, [id, revision, attempt])
  const fallback = error ? (
    <div role="alert" className="p-5 text-center text-sm text-muted-foreground">
      {error} <button className={link} onClick={() => setAttempt(n => n + 1)}>{t('重试')}</button>
    </div>
  ) : spinner()
  return { data: id && data?.goals?.[0]?.id !== id ? null : data, fallback, pending }
}

function checkpoint(g: Goal) {
  if (isHeld(g)) return ''
  if (staleCheck(g)) return t('验收安排待更新')
  return [g.checkpoint && t('下次验收') + ' · ' + g.checkpoint, g.checkAt && t('提醒时间') + ' · ' + fmtTime(g.checkAt)].filter(Boolean).join(' · ')
}

function noticeLabel(kind: NonNullable<Goal['notice']>['kind']) {
  const labels = { blocked: t('受阻'), frozen: t('已冻结'), risk: t('高风险'), rejected: t('审核未通过'), delivered: t('已提交交付') }
  return labels[kind]
}

function Notice({ notice: n, goal }: { notice: NonNullable<Goal['notice']>; goal: Goal }) {
  if (isHeld(goal) || (n.kind === 'delivered' && n.taskId !== goal.id && n.at <= (latestExecution(goal)?.at ?? goal.progressAt))) return null
  const ok = n.kind === 'delivered'
  const Icon = ok ? Check : CircleAlert
  return (
    <span className={cn('flex items-start gap-1.5 text-xs leading-5', ok ? 'text-emerald-700 dark:text-emerald-400' : 'text-amber-700 dark:text-amber-400')}>
      <Icon className="mt-0.5 size-3.5 shrink-0" />
      <span className="line-clamp-2 [overflow-wrap:anywhere]">{[fmtTime(n.at), n.who, noticeLabel(n.kind), n.taskId !== goal.id || n.text !== goal.title ? n.text : ''].filter(Boolean).join(' · ')}</span>
    </span>
  )
}

function GoalRow({ g, fresh, open }: { g: Goal; fresh: boolean; open: () => void }) {
  const latest = latestExecution(g)
  const check = checkpoint(g)
  return (
    <button onClick={open} className="group relative flex w-full items-center gap-3 py-4 pr-3 pl-5 text-left transition-colors hover:bg-muted/50 sm:py-5 sm:pr-4 sm:pl-6">
      {fresh && <span aria-label={t('有新进展')} className="absolute top-[25px] left-2 size-1.5 rounded-full bg-brand sm:top-[29px] sm:left-2.5" />}
      <span className="min-w-0 flex-1 space-y-1.5">
        <span className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          {g.who && <span className="max-w-40 truncate rounded-md bg-brand/10 px-2 py-1 font-medium text-brand">{g.who}</span>}
          <span>{t(STATUS_LABEL[g.status])}</span>
          <span className="ml-auto whitespace-nowrap">
            {latest ? [fmtTime(latest.at), updateLabel(latest.kind)].join(' · ') :
              <>{fmtTime(g.progressOutdated ? g.statusAt : g.progress ? g.progressAt : g.createdAt)} {g.progressOutdated ? t('目标调整') : g.progress ? t('汇报') : t('创建')}</>}
          </span>
        </span>
        <strong className="line-clamp-2 text-[15px] font-semibold leading-6 [overflow-wrap:anywhere]">{g.title}</strong>
        {latest ? <>
          <span className="line-clamp-3 text-sm leading-relaxed [overflow-wrap:anywhere]">
            {latest.who && <span className="font-medium text-brand">{latest.who} · </span>}{executionText(latest)}
          </span>
          {g.milestone && <span className="line-clamp-2 text-xs leading-5 text-muted-foreground [overflow-wrap:anywhere]">
            {[fmtTime(g.milestone.at), g.milestone.who, updateLabel(g.milestone.kind), executionText(g.milestone)].filter(Boolean).join(' · ')}
          </span>}
        </> : <span className="line-clamp-2 text-sm leading-relaxed [overflow-wrap:anywhere]">{g.progressOutdated ? g.goal : g.progress || g.goal}</span>}
        {g.notice && <Notice notice={g.notice} goal={g} />}
        {check && <span className="flex items-center gap-1.5 text-xs leading-5 text-muted-foreground">
          <Clock3 className="size-3.5 shrink-0" /><span className="line-clamp-2 [overflow-wrap:anywhere]">{check}</span>
        </span>}
      </span>
      <ChevronRight className="size-4 shrink-0 text-muted-foreground/60 group-hover:text-foreground" />
    </button>
  )
}

function RelatedGoal({ g, fresh, open }: { g: Goal; fresh: boolean; open: () => void }) {
  const issue = g.notice
  const warning = issue && issue.kind !== 'delivered'
  const state = warning ? noticeLabel(issue.kind) : t(STATUS_LABEL[g.status])
  return (
    <button onClick={open} className="relative flex w-full items-center gap-2 border-t border-dashed bg-muted/20 py-2.5 pr-3 pl-5 text-left text-xs hover:bg-muted/60 sm:pr-4 sm:pl-6">
      {fresh && <span aria-label={t('有新进展')} className="absolute left-2 size-1.5 rounded-full bg-brand sm:left-2.5" />}
      <span className="shrink-0 text-muted-foreground">{t('关联工作')}</span>
      <span className="min-w-0 flex-1 truncate text-[13px]">{g.title}</span>
      <span className={cn('shrink-0', warning || g.status === 'blocked' ? 'font-medium text-amber-700 dark:text-amber-400' : 'text-muted-foreground')}>{state}</span>
      <ChevronRight className="size-4 shrink-0 text-muted-foreground/60" />
    </button>
  )
}

function WorkstreamRow({ goal, board, open }: { goal: Goal; board: ReturnType<typeof goalBoard>; open: (id: string) => void }) {
  const { branches, related, fresh, unread, latest } = board
  const branch = (g: Goal) => (
    <div key={g.id}>
      <GoalRow g={g} fresh={unread.has(g.id)} open={() => open(g.id)} />
      {related.get(g.id)?.map(part => (
        <RelatedGoal key={part.id} g={part} fresh={unread.has(part.id)} open={() => open(part.id)} />
      ))}
    </div>
  )
  const parts = branches.get(goal.id)
  if (!parts) return branch(goal)
  const at = latest.get(goal.id)
  return (
    <details className="group/line">
      <summary className="relative cursor-pointer list-none space-y-2 py-4 pr-3 pl-5 hover:bg-muted/50 sm:pr-4 sm:pl-6 [&::-webkit-details-marker]:hidden">
        {fresh.has(goal.id) && <span aria-label={t('有新进展')} className="absolute top-[25px] left-2 size-1.5 rounded-full bg-brand sm:left-2.5" />}
        <span className="flex items-baseline justify-between gap-3">
          <strong className="min-w-0 text-base leading-6 font-semibold [overflow-wrap:anywhere]">{goal.displayTitle || goal.title}</strong>
          {!!at && <span className="shrink-0 text-xs text-muted-foreground">{fmtTime(at)}</span>}
        </span>
        <span className="flex items-center justify-between gap-2">
          <span className="flex min-w-0 flex-wrap items-center gap-1.5">
            {parts.map(g => {
              const tasks = [g, ...(related.get(g.id) ?? [])]
              const blocked = tasks.some(task => task.status === 'blocked' || task.notice?.kind === 'blocked')
              const warning = tasks.find(task => task.notice && task.notice.kind !== 'delivered')?.notice
              const state = blocked ? t('受阻') : warning ? noticeLabel(warning.kind) : t(STATUS_LABEL[g.status])
              return (
                <span key={g.id} className={cn('max-w-full truncate rounded-md px-2 py-1 text-xs', blocked || warning ? 'bg-amber-500/10 text-amber-800 dark:text-amber-300' : 'bg-muted text-muted-foreground')}>
                  {[g.who, state].filter(Boolean).join(' · ')}
                </span>
              )
            })}
          </span>
          <span className="flex shrink-0 items-center gap-1 text-xs text-brand">
            <span className="group-open/line:hidden">{t('展开进度')}</span>
            <span className="hidden group-open/line:inline">{t('收起进度')}</span>
            <ChevronRight className="size-4 group-open/line:rotate-90" />
          </span>
        </span>
      </summary>
      <div className="divide-y border-t bg-muted/10">{parts.map(branch)}</div>
    </details>
  )
}

function SourceLink({ source, onJump }: { source: GoalSource; onJump: Jump }) {
  const go = () => source.sourceSeq ? onJump(source.groupId, source.sourceSeq) : navigate('#/g/' + encodeURIComponent(source.groupId) + '?tasks')
  return (
    <div className="flex flex-wrap items-center gap-3">
      <button className={link} onClick={go}>{source.sourceSeq ? t('查看来源') : t('打开群任务')}<ArrowUpRight className="size-3.5" /></button>
      {source.deliverySeq && <button className={link} onClick={() => onJump(source.groupId, source.deliverySeq!)}>{t('查看交付')}<ArrowUpRight className="size-3.5" /></button>}
    </div>
  )
}

function Source({ source: s, name, onJump }: { source: GoalSource; name: string; onJump: Jump }) {
  const relation = { primary: t('主任务'), subtask: t('子任务'), delegate: t('派工'), reviewOf: t('审核'), reworkOf: t('返工') }
  return (
    <details className="group/source">
      <summary className="flex cursor-pointer list-none items-center gap-2 px-3 py-3 hover:bg-muted/50">
        <ChevronRight className="size-3.5 shrink-0 text-muted-foreground transition-transform group-open/source:rotate-90" />
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-medium">{s.title}</span>
          <span className="block truncate text-xs text-muted-foreground">{[name, s.who, fmtTime(s.updatedAt)].filter(Boolean).join(' · ')}</span>
        </span>
        <span className="rounded bg-muted px-1.5 py-0.5 text-xs">{relation[s.relation]}</span>
      </summary>
      <div className="space-y-2 px-4 pb-3 pl-8">
        <p>{s.title}</p><p className="text-muted-foreground">{[t(STATUS_LABEL[s.status]), s.progress].filter(Boolean).join(' · ')}</p>
        <SourceLink source={s} onJump={onJump} />
      </div>
    </details>
  )
}

function History({ goal: g }: { goal: Goal }) {
  const labels: Record<string, string> = {
    created: t('创建'), assigned: t('调整负责人'), delivered: t('已提交交付'), passed: t('审核通过'), rejected: t('审核未通过'),
    scope: t('目标调整'), frozen: t('已冻结'), unfrozen: t('解除冻结'), withdrawn: t('撤回交付'),
    progress: t('汇报'), checkpoint: t('下次验收'), risk: t('风险变化'), blocked: t('受阻'),
  }
  const history = g.history?.filter(e => !(e.taskId === g.id && e.kind === 'progress' && e.detail === g.progress))
  if (!history?.length) return null
  return (
    <section>
      <h3 className="mb-3 text-sm font-medium">{t('最近变化')}</h3>
      <ol className="ml-1 space-y-4 border-l pl-4">
        {history.map((e, i) => (
          <li key={i} className="relative">
            <span className="absolute top-1 -left-[19.5px] size-1.5 rounded-full bg-muted-foreground/50" />
            <div className="mb-1 text-xs text-muted-foreground">{[fmtTime(e.at), e.kind === 'tracking' ? trackingLabel(e.detail) : labels[e.kind] || t(STATUS_LABEL[e.status]), e.who].filter(Boolean).join(' · ')}</div>
            <p>{e.kind === 'delivered' || e.kind === 'tracking' ? e.title : e.detail || e.title}</p>
          </li>
        ))}
      </ol>
    </section>
  )
}

function GoalContent({ detail, onJump, onRead, graph, showGraph, children }: {
  detail: ReturnType<typeof useGoals>; onJump: Jump; onRead: (g: Goal) => void; graph: boolean; showGraph: (id: string) => void
  children?: ReactNode
}) {
  const { data, fallback } = detail
  const g = data?.goals?.[0]
  const latest = g && latestExecution(g)
  const groups = useStore(s => s.groups)
  const names = useMemo(() => new Map(groups.map(x => [x.id, x.name])), [groups])
  useEffect(() => { if (g && !graph) onRead(g) }, [g, graph, onRead])
  if (graph) return !g ? fallback : (
    <Suspense fallback={spinner()}>
      <GoalFlow goal={g} links={s => <SourceLink source={s} onJump={onJump} />} />
      {data?.truncated && <p className="mt-2 text-xs text-muted-foreground">{t('仅显示部分来源任务')}</p>}
    </Suspense>
  )
  return (
    <SheetContent className="gap-0 data-[side=right]:w-full data-[side=right]:sm:max-w-[520px]">
      <SheetHeader className="border-b px-5 pr-14">
        <div className="flex items-center justify-between">
          <SheetTitle className="text-sm">{t('主线详情')}</SheetTitle>
          {g && <button className={link} onClick={() => showGraph(g.id)}><GitBranch className="size-3.5" />{t('流程图')}</button>}
        </div>
        <SheetDescription className="sr-only">{t('目标、进展和来源任务')}</SheetDescription>
        {children}
      </SheetHeader>
      {!g ? fallback : (
        <div className="min-h-0 flex-1 space-y-6 overflow-y-auto overscroll-contain p-5 pb-12 leading-relaxed [overflow-wrap:anywhere] sm:p-6">
          <div><h2 className="text-lg font-semibold">{g.title}</h2><p className="mt-1 text-muted-foreground">{g.goal}</p></div>
          {isHeld(g) && <p className="rounded-lg bg-muted p-3 font-medium">{trackingLabel(g.tracking)} · {fmtTime(g.trackingAt)}</p>}
          {latest && <section className="space-y-2">
            <h3 className="font-medium">{t('关联任务新进展')}</h3>
            {[latest, g.milestone].map(u => u && (
              <div key={u.kind + u.at} className="space-y-1 rounded-xl border px-4 py-3">
                <p className="text-xs text-muted-foreground">{[updateLabel(u.kind), u.who, fmtTime(u.at)].filter(Boolean).join(' · ')}</p>
                <p>{u.text}</p>
              </div>
            ))}
            {staleCheck(g) && <p className="text-xs text-muted-foreground">{t('验收安排待更新')}</p>}
          </section>}
          <section>
            <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
              <h3 className="font-medium">{g.progressOutdated ? t('目标调整前的汇报') : g.status === 'done' ? t('交付结果') : latest || isHeld(g) ? t('上次主任务汇报') : t('最新进展')}</h3>
              <SourceLink source={g} onJump={onJump} />
            </div>
            <div className="space-y-2 rounded-xl bg-muted/60 p-4">
              <p className="text-xs text-muted-foreground">{[g.who, names.get(g.groupId), g.progress && fmtTime(g.progressAt)].filter(Boolean).join(' · ')}</p>
              <p>{g.progress || t('暂无进展汇报')}</p>
              {g.notice && <Notice notice={g.notice} goal={g} />}
              {staleCheck(g) ? <details className="text-xs text-muted-foreground">
                <summary className="cursor-pointer">{t('原验收安排')} · {fmtTime(g.checkpointAt)}</summary>
                <p className="mt-2">{g.checkpoint}</p>
              </details> : (g.status === 'done' || checkpoint(g)) && <p className="text-xs text-muted-foreground">{g.status === 'done' ? t('已完成') + ' · ' + fmtTime(g.doneAt) : checkpoint(g)}</p>}
            </div>
          </section>
          <section>
            <h3 className="mb-2 font-medium">{t('来源任务')} <span className="text-xs text-muted-foreground">{g.sourceCount}</span></h3>
            <div className="divide-y overflow-hidden rounded-xl border">
              {g.sources?.map(s => <Source key={s.id} source={s} name={names.get(s.groupId) ?? ''} onJump={onJump} />)}
            </div>
            {data?.truncated && <p className="mt-2 text-xs text-muted-foreground">{t('仅显示部分来源任务')}</p>}
          </section>
          <History goal={g} />
        </div>
      )}
    </SheetContent>
  )
}

export function GoalLines({ meId, onJump }: { meId: string; onJump: Jump }) {
  const [graph, setGraph] = useState('')
  const [legacy, setLegacy] = useState(false)
  const { data, fallback } = useOverview()
  const [selected, setSelected] = useState('')
  const [updates, setUpdates] = useState(false)
  const [rules, setRules] = useState(false)
  const [read, setRead] = useState<ReadMarkers>(() => {
    try { return restoreRead(localStorage.getItem(readKey(meId))) } catch { return {} }
  })
  const onRead = useCallback((g: Goal) => setRead(old => markRead(old, g)), [])
  useEffect(() => {
    if (!data) return
    const visible = data.goals ?? []
    setRead(old => trimRead(old, visible))
    setSelected(id => visible.some(g => g.id === id) ? id : '')
    setGraph(id => visible.some(g => g.id === id) ? id : '')
    if (!visible.some(g => g.status !== 'done' && !isHeld(g))) setUpdates(false)
  }, [data])
  useEffect(() => {
    if (!data) return
    try { localStorage.setItem(readKey(meId), JSON.stringify(trimRead(read, data.goals ?? []))) } catch { /* private browsing */ }
  }, [read, data, meId])

  const current = selected ? data?.goals?.find(g => g.id === selected) : undefined
  const board = useMemo(() => goalBoard(data ?? {}, read, updates), [data, read, updates])
  const { active, held, archived, fresh, visible, pending, related, branches, rowFor } = board
  const first = visible[0] ?? active[0] ?? held[0] ?? archived[0]
  const target = graph ? data?.goals?.find(g => g.id === graph) : undefined
  // Drawer and diagram share the same authorized detail. A switch to
  // another goal clears the old content before the next request resolves.
  const focus = target ?? current
  const detail = useGoals(focus ? detailVersion(focus) : '', focus?.id ?? '')
  const showGraph = (id: string) => {
    // Start the diagram module and the detail request together.
    void loadFlow().catch(() => {})
    setSelected('')
    setGraph(id)
  }
  const row = focus && (rowFor.get(focus.id) ?? focus)
  const work = row ? (branches.get(row.id) ?? [row]).flatMap(g => [g, ...(related.get(g.id) ?? [])]) : []
  const switchTask = work.length > 1 && (
    <label className="flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
      <span className="shrink-0">{t('查看任务')}</span>
      <select className="min-w-0 flex-1 truncate rounded-lg border bg-card p-2 text-[13px] text-foreground" value={focus?.id}
        onChange={e => (target ? setGraph : setSelected)(e.target.value)}>
        {work.map(item => <option key={item.id} value={item.id}>{[item.who, item.title].filter(Boolean).join(' · ')}</option>)}
      </select>
    </label>
  )
  if (legacy || target) return (
    <div className="min-w-0 space-y-4">
      <div className="flex items-center justify-between gap-2">
        <button className={cn(muted, '-ml-2 shrink-0')} onClick={() => { setLegacy(false); setGraph('') }}>
          <ArrowLeft className="size-3.5" />{t('返回主线')}
        </button>
        {target && <button className={link} onClick={() => { setGraph(''); setSelected(target.id) }}>{t('主线详情')}<ChevronRight className="size-3.5" /></button>}
      </div>
      {target ? <>
        <select aria-label={t('切换主线')} className="w-full min-w-0 truncate rounded-xl border bg-card px-3 py-3 pr-7 text-sm font-semibold"
          value={row?.id} onChange={e => setGraph(e.target.value)}>
          {[...active, ...held, ...archived].map(g => <option key={g.id} value={g.id}>{branches.has(g.id) ? g.displayTitle || g.title : [g.status === 'done' && t('已归档'), isHeld(g) && trackingLabel(g.tracking), g.who, g.title].filter(Boolean).join(' · ')}</option>)}
        </select>
        {switchTask}
        <GoalContent key={target.id} detail={detail} graph onJump={onJump} onRead={onRead} showGraph={showGraph} />
      </> : <Suspense fallback={spinner()}><LinesView onJump={onJump} /></Suspense>}
    </div>
  )
  return (
    <div className="space-y-3">
      {!!pending.length && (
        <div className="divide-y divide-brand/15 overflow-hidden rounded-xl border border-brand/20 bg-brand/5">
          {pending.map(q => (
            <button key={q.id} onClick={() => onJump(q.groupId, q.seq)} className="flex w-full items-center gap-2 px-3 py-3 text-left text-sm hover:bg-brand/5 sm:gap-3 sm:px-4">
              <MessageCircleQuestion className="size-4 shrink-0 text-brand" />
              <span className="shrink-0 font-medium text-brand">{t('待你决定')}</span>
              <span className="line-clamp-2 min-w-0 flex-1 [overflow-wrap:anywhere]">{q.question}</span>
              <ChevronRight className="size-4 shrink-0 text-brand" />
            </button>
          ))}
        </div>
      )}
      <div className="flex flex-wrap items-center justify-between gap-1 pt-1">
        <h2 className="flex items-center gap-2 text-sm font-medium">
          {t('正在跟进')}
          {data && <span className="rounded-full bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">{active.length}</span>}
        </h2>
        <div className="-mr-1 flex flex-wrap items-center gap-0.5">
          {(fresh.size > 0 || updates) && (
            <button aria-pressed={updates} className={cn(muted, updates && 'bg-brand/10 text-brand')} onClick={() => setUpdates(v => !v)}>
              <span className="size-1.5 rounded-full bg-brand" />{t('仅看更新')} {fresh.size}
            </button>
          )}
          <button aria-expanded={rules} className={muted} onClick={() => setRules(v => !v)}>
            <CircleHelp className="size-3.5" />{t('跟进规则')}
          </button>
          {first && <button className={muted} onClick={() => showGraph(first.id)}><GitBranch className="size-3.5" />{t('流程图')}</button>}
        </div>
      </div>
      {rules && (
        <div className="space-y-1.5 rounded-xl bg-muted/60 p-4 text-sm leading-relaxed text-muted-foreground">
          <p>{t('你交办或参与的交付目标，有明确的下次验收条件，或在进行中、受阻时有相隔至少 24 小时的不同进展汇报，就会自动出现。定时提醒只显示时间。')}</p>
          <p>{t('只汇总你能查看的子任务、派工、审核与返工。标题相同的任务各自跟进。主任务完成后归档，重开后恢复。')}</p>
          <p>{t('一次交办给多人，首页只算一条主线。你在不同会话里几乎同时发出的同一份计划，也会放在一起。展开后可以分别看进度和卡点。')}</p>
          <p>{t('同一会话里，同一人负责、备注互相写明任务编号的两项工作可以一起展示。每项工作仍单独验收、审批和标记已读。')}</p>
          <p>{t('关联任务有更新时优先展示执行进展，原验收安排保留在详情中。暂停或人工接管的目标单独列出。')}</p>
          <p>{t('打开详情会标记已读。待你决定的问题需要在原会话答复。')}</p>
          <button className={link} onClick={() => setLegacy(true)}>{t('查看旧版标题分组')}<ChevronRight className="size-3.5" /></button>
        </div>
      )}
      {!data ? fallback : (
        <>
          {data.truncated && <p className="text-xs text-muted-foreground">{t('数据较多，仅显示部分主线和来源任务。')}</p>}
          {visible.length ? (
            <div className="divide-y overflow-hidden rounded-xl border bg-card">
              {visible.map(g => <WorkstreamRow key={g.id} goal={g} board={board} open={setSelected} />)}
            </div>
          ) : updates && active.length ? (
            <div className="space-y-3 rounded-xl border py-12 text-center text-sm">
              <p>{t('已看完所有更新')}</p>
              <button className={link} onClick={() => setUpdates(false)}>{t('查看全部主线')}</button>
            </div>
          ) : held.length ? null : !archived.length ? (
            <div className="space-y-2 rounded-xl border px-5 py-14 text-center text-sm">
              <Target className="mx-auto mb-3 size-6 text-muted-foreground" />
              <p className="font-medium">{t('暂无持续跟进的目标')}</p>
              <p className="mx-auto max-w-xs leading-relaxed text-muted-foreground">{t('在会话中交办持续目标后，主任务的验收安排或持续汇报会让它自动出现在这里。')}</p>
            </div>
          ) : <p className="py-2 text-sm text-muted-foreground">{t('已完成全部目标')}</p>}
          {!!held.length && !updates && (
            <details key={'held-' + !active.length} className="group/held space-y-2 pt-3" open={!active.length}>
              <summary className="flex w-fit cursor-pointer list-none items-center gap-1 py-1 text-sm text-muted-foreground">
                <ChevronRight className="size-3.5 transition-transform group-open/held:rotate-90" />{t('暂停跟进')} {held.length}
              </summary>
              <div className="divide-y overflow-hidden rounded-xl border">
                {held.map(g => (
                  <button key={g.id} onClick={() => setSelected(g.id)} className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm hover:bg-muted/50">
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-medium">{g.title}</span>
                      <span className="block text-xs text-muted-foreground">{[g.who, fmtTime(g.trackingAt)].filter(Boolean).join(' · ')}</span>
                    </span>
                    <span className="rounded-md bg-muted px-2 py-1 text-xs">{trackingLabel(g.tracking)}</span>
                    <ChevronRight className="size-4 text-muted-foreground" />
                  </button>
                ))}
              </div>
            </details>
          )}
          {!!archived.length && (
            <details key={String(!active.length)} className="group/archive pt-2" open={!active.length && !held.length}>
              <summary className="flex w-fit cursor-pointer list-none items-center gap-1 py-1 text-sm text-muted-foreground hover:text-foreground">
                <ChevronRight className="size-3.5 transition-transform group-open/archive:rotate-90" />{t('已归档')} {archived.length}
              </summary>
              <div className="mt-2 divide-y overflow-hidden rounded-xl border">
                {archived.map(g => (
                  <button key={g.id} onClick={() => setSelected(g.id)} className="flex w-full items-center gap-2 px-4 py-3 text-left text-sm hover:bg-muted/50">
                    <span className="min-w-0 flex-1"><span className="block truncate">{g.title}</span><span className="block truncate text-xs text-muted-foreground">{g.progressOutdated ? g.goal : g.progress || g.goal}</span></span>
                    <span className="text-xs text-muted-foreground">{fmtTime(g.doneAt)} {t('完成')}</span><ChevronRight className="size-4 text-muted-foreground" />
                  </button>
                ))}
              </div>
            </details>
          )}
          <Sheet open={!!current} onOpenChange={open => { if (!open) setSelected('') }}>
            {current && <GoalContent detail={detail} graph={false} onRead={onRead} onJump={onJump} showGraph={showGraph}>{switchTask}</GoalContent>}
          </Sheet>
        </>
      )}
    </div>
  )
}
