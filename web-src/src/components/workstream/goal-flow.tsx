import { Fragment, useId, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { ArrowRight, ArrowUpLeft, ChevronLeft, ChevronRight, CircleAlert, CircleCheck, CircleDashed, CircleDot, CircleMinus, Flag, GitFork } from 'lucide-react'
import { fmtTime } from '@/lib/format'
import { progressPath, taskBranches, type Branch } from '@/lib/goal-flow'
import { isHeld, latestExecution, type Goal, type GoalSource } from '@/lib/goal-lines'
import { trackingLabel, updateLabel } from './goal-labels'
import { t } from '@/lib/t'
import { STATUS_LABEL } from '@/lib/tasks'
import { cn } from '@/lib/utils'

const tool = 'inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-brand hover:bg-brand/10 disabled:opacity-40'

// Only a handful of nodes are mounted. Measure their actual bounds so the
// connections follow wrapping, font changes and the switch to a vertical flow.
function Canvas({ children }: { children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null)
  const head = useId()
  const [paths, setPaths] = useState<string[]>([])
  useLayoutEffect(() => {
    const el = box.current!
    const nodes = [...el.querySelectorAll<HTMLElement>('[data-node]')]
    const draw = () => {
      const base = el.getBoundingClientRect()
      const rects = new Map(nodes.map(n => [n.dataset.node, n.getBoundingClientRect()]))
      const lines: string[] = []
      for (const n of nodes) {
        const a = rects.get(n.dataset.from)
        if (!a) continue
        const b = n.getBoundingClientRect()
        if (b.left >= a.right) {
          const x = a.right - base.left, y = (a.top + a.bottom) / 2 - base.top
          const u = b.left - base.left - 4, v = (b.top + b.bottom) / 2 - base.top
          const mid = (x + u) / 2
          lines.push(`M${x},${y} C${mid + 5},${y} ${mid - 5},${v} ${u},${v}`)
        } else {
          const x = a.left - base.left + 12, v = (b.top + b.bottom) / 2 - base.top
          lines.push(`M${x},${a.bottom - base.top} V${v - 8} q0,8 8,8 H${b.left - base.left - 4}`)
        }
      }
      setPaths(lines)
    }
    draw()
    const ro = new ResizeObserver(draw)
    ro.observe(el)
    nodes.forEach(n => ro.observe(n))
    return () => ro.disconnect()
  }, [children])
  return (
    <div ref={box} className="@container relative rounded-2xl border bg-muted/25 px-3 py-5 sm:px-5 sm:py-10"
      style={{ backgroundImage: 'radial-gradient(color-mix(in srgb, var(--color-muted-foreground) 16%, transparent) 0.8px, transparent 1px)', backgroundSize: '16px 16px' }}>
      <svg aria-hidden="true" className="pointer-events-none absolute inset-0 size-full text-brand/80">
        <defs><marker id={head} markerWidth="6" markerHeight="7" refX="5" refY="3.5" orient="auto"><path fill="currentColor" d="M0,0 L6,3.5 L0,7 L1.5,3.5 Z" /></marker></defs>
        {paths.map((d, i) => <path key={i} d={d} fill="none" stroke="currentColor" strokeWidth="1.8" markerEnd={`url(#${head})`} />)}
      </svg>
      {children}
    </div>
  )
}

const card = 'relative flex min-w-0 flex-col justify-center gap-1.5 rounded-xl border bg-card px-3 py-2.5 text-left shadow-sm transition-colors hover:border-brand/70 aria-pressed:border-brand aria-pressed:ring-2 aria-pressed:ring-brand/20 @min-[540px]:py-3'
const copy = 'line-clamp-2 text-[13px] font-medium leading-5 [overflow-wrap:anywhere] @min-[540px]:line-clamp-3'
const row = 'flex min-w-0 flex-col gap-7 @min-[540px]:flex-row @min-[540px]:items-center @min-[540px]:gap-9'

function GoalProgress({ goal: g }: { goal: Goal }) {
  const { stages, issue, excerpt, check, delivery, staleCheck } = progressPath(g)
  const latest = latestExecution(g)
  if (isHeld(g)) return (
    <div className="space-y-2 rounded-2xl border bg-card p-5 [overflow-wrap:anywhere]">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-base font-semibold">{trackingLabel(g.tracking)}</h3>
        <span className="text-xs text-muted-foreground">{[g.who, fmtTime(g.trackingAt)].filter(Boolean).join(' · ')}</span>
      </div>
      <p className="text-sm text-muted-foreground">{t('主线已暂停跟进，历史记录保留在详情中。')}</p>
    </div>
  )
  const complete = g.status === 'done'
  const phase = { completed: t('已完成阶段'), current: t('当前阶段'), next: t('下一步') }
  const linked = issue && g.notice?.kind === issue.kind && g.notice.taskId !== g.id
  const warnings = {
    concern: t('进展风险'), blocked: linked ? t('关联任务受阻') : t('受阻'),
    frozen: linked ? t('关联任务已冻结') : t('已冻结'), rejected: t('审核未通过'),
  }
  const label = latest ? t('关联任务新进展') : complete ? t('交付结果') : g.progressOutdated ? t('目标已调整') : stages.length ? t('目标进度') : t('进展摘录')
  const muted = 'text-[13px] text-muted-foreground'
  return (
    <div className="@container overflow-hidden rounded-2xl border bg-card [overflow-wrap:anywhere]">
      <div className="space-y-3 p-3.5 @min-[530px]:space-y-4 @min-[530px]:p-5">
        <div className="flex flex-wrap items-center gap-2">
          <h3 className="text-sm font-semibold">{label}</h3>
          <span className="rounded-md bg-brand/10 px-1.5 py-0.5 text-xs text-brand">{delivery && !latest ? t('已提交交付') : t(STATUS_LABEL[g.status])}</span>
          <span className="ml-auto text-xs text-muted-foreground">{latest ? g.who : [g.who, fmtTime(complete ? g.doneAt : g.progressOutdated ? g.statusAt : g.progressAt)].filter(Boolean).join(' · ')}</span>
        </div>
        {stages.length ? (
          <ol className="flex flex-col @min-[530px]:flex-row @min-[530px]:items-stretch @min-[530px]:gap-2">
            {stages.map((s, i) => (
              <Fragment key={s.kind}>
                {i > 0 && <li aria-hidden="true" className="ml-3 flex items-center text-brand/70 @min-[530px]:ml-0"><ArrowRight className="size-4 rotate-90 @min-[530px]:size-5 @min-[530px]:rotate-0" /></li>}
                <li data-stage={s.kind} aria-current={s.kind === 'current' ? 'step' : undefined}
                  className={cn('flex min-w-0 flex-1 items-center gap-2 rounded-xl border px-3 py-2.5 @min-[530px]:flex-col @min-[530px]:items-start @min-[530px]:gap-1.5 @min-[530px]:p-3.5',
                    s.kind === 'current' && 'border-brand/40 bg-brand/10 @min-[530px]:flex-[1.25]',
                    s.kind === 'completed' && 'bg-muted/30',
                    s.kind === 'next' && 'border-dashed')}>
                  <div className={cn('flex shrink-0 items-center gap-1.5 text-xs font-medium text-muted-foreground @min-[530px]:w-auto @min-[530px]:gap-2',
                    s.update ? 'w-[96px]' : 'w-[88px]', s.kind === 'current' && 'text-brand')}>
                    {s.kind === 'completed' ? <CircleCheck className="size-4 text-emerald-600" />
                      : s.kind === 'current' ? <CircleDot className="size-4" /> : <CircleDashed className="size-4" />}
                    {s.update ? updateLabel(s.update.kind) : phase[s.kind]}
                  </div>
                  <div className="min-w-0 space-y-1">
                    <p className={cn('text-sm leading-relaxed', s.kind === 'current' && 'font-semibold', !s.update && s.kind === 'current' && 'text-base')}>{s.body}</p>
                    {s.update && <p className="text-xs text-muted-foreground">{[s.update.who, fmtTime(s.update.at)].filter(Boolean).join(' · ')}</p>}
                  </div>
                </li>
              </Fragment>
            ))}
          </ol>
        ) : (
          <p className={cn('border-l-[3px] border-brand/60 pl-3 text-base font-medium leading-relaxed', !excerpt && muted)}>
            {excerpt || (complete ? t('主任务已完成') : g.progressOutdated ? t('等待新目标的首份进展') : issue ? t('暂无阶段说明') : t('暂无进展汇报'))}
          </p>
        )}
      </div>
      {!complete && <div className="divide-y border-t">
        <div className={cn('flex flex-col gap-1 px-3.5 py-3 @min-[440px]:flex-row @min-[440px]:gap-2 @min-[530px]:px-5 @min-[530px]:py-4', issue && 'bg-amber-500/5')}>
          <h4 className={cn('flex shrink-0 items-center gap-2 self-start text-sm font-medium leading-6 @min-[440px]:w-28', issue && 'text-amber-700 dark:text-amber-400')}>
            {issue ? <CircleAlert className="size-4" /> : <CircleMinus className="size-4 text-muted-foreground" />}
            {issue ? warnings[issue.kind] : t('卡点')}
          </h4>
          {issue ? <div className="space-y-1 text-sm leading-6">
            <p>{issue.text || t('暂无原因说明')}</p>
            {(issue.who !== g.who || issue.at !== g.progressAt) &&
              <div className="text-xs text-muted-foreground">{[issue.who, fmtTime(issue.at)].filter(Boolean).join(' · ')}</div>}
          </div> : <p className={cn(muted, 'leading-6')}>{g.milestone?.kind === 'resumed' || latest?.kind === 'resumed' ? t('此前的卡点已解除') : t('暂无受阻记录')}</p>}
        </div>
        <div className="flex flex-col gap-1 px-3.5 py-3 @min-[440px]:flex-row @min-[440px]:gap-2 @min-[530px]:px-5 @min-[530px]:py-4">
          <h4 className="flex shrink-0 items-center gap-2 self-start text-sm font-medium leading-6 @min-[440px]:w-28">
            <Flag className="size-4 text-brand" />{t('下次验收')}
          </h4>
          <div className="space-y-1 text-sm leading-6">
            {staleCheck ? <details className={muted}>
              <summary className="cursor-pointer">{t('验收安排待更新')} · <span className="text-brand">{t('查看原安排')}</span></summary>
              <p className="mt-2 text-xs">{t('原验收安排')} · {fmtTime(g.checkpointAt)}</p>
              <p>{g.checkpoint}</p>
            </details>
              : check ? <p>{check}</p> : <p className={muted}>{t('尚未记录验收条件')}</p>}
            {!staleCheck && !!g.checkAt && <div className="text-xs text-muted-foreground">{t('提醒时间')} · {fmtTime(g.checkAt)}</div>}
          </div>
        </div>
      </div>}
    </div>
  )
}

interface FlowProps { goal: Goal; links: (s: GoalSource) => ReactNode }

export function GoalFlow({ goal: g, links }: FlowProps) {
  const [open, setOpen] = useState(false)
  return (
    <section className="min-w-0 space-y-3">
      <GoalProgress goal={g} />
      <div className="rounded-xl border bg-card">
        <button type="button" aria-expanded={open} onClick={() => setOpen(v => !v)} className="flex w-full items-center gap-2 rounded-xl px-4 py-3 text-sm hover:bg-muted/40">
          <GitFork className="size-4 text-brand" />
          <span className="font-medium">{t('分工与审核')}</span>
          <span className="ml-auto max-w-[50%] truncate text-xs text-muted-foreground">{g.sourceCount > 1 ? t('关联任务 {n}', { n: g.sourceCount - 1 }) : g.who}</span>
          <ChevronRight className={cn('size-4 text-muted-foreground transition-transform', open && 'rotate-90')} />
        </button>
        {open && (g.sourceCount > 1 ? <AssignmentTree goal={g} links={links} /> :
          <div className="space-y-2 border-t p-4 text-sm">
            <div>{[t('主任务'), g.who, isHeld(g) ? trackingLabel(g.tracking) : t(STATUS_LABEL[g.status])].filter(Boolean).join(' · ')}</div>
            <p className="text-xs text-muted-foreground">{t('暂无已关联的子任务、派工或审核。')}</p>
            {links(g)}
          </div>)}
      </div>
    </section>
  )
}

function AssignmentTree({ goal: g, links }: FlowProps) {
  const [focus, setFocus] = useState(g.id)
  const [page, setPage] = useState(0)
  const [picked, pick] = useState('')
  const { root, parent, pages, index } = useMemo(() => taskBranches(g, focus, page), [g, focus, page])
  const selected = [root, ...root.children, ...root.children.flatMap(n => n.children)].find(n => n.source.id === picked) ?? root
  const src = selected.source
  const relation = { primary: t('主任务'), subtask: t('子任务'), delegate: t('派工'), reviewOf: t('审核'), reworkOf: t('返工') }
  const goto = (id: string, next = 0) => { setFocus(id); setPage(next); pick('') }
  const depth = root.children.some(n => n.children.length) ? 3 : 2
  const branch = (node: Branch, from?: string): ReactNode => {
    const s = node.source
    return (
      <div className={row} key={s.id}>
        <button type="button" data-node={s.id} data-from={from} aria-pressed={node === selected}
          className={cn(card, 'shrink-0 @min-[540px]:w-[var(--box)]', s.status === 'blocked' && 'border-amber-500/60')}
          onClick={() => pick(s.id)}>
          <span className="flex w-full flex-wrap justify-between gap-1 text-xs">
            <span className="text-muted-foreground">{relation[s.relation]}</span>
            <span className={cn('font-medium text-brand', s.status === 'done' && 'text-emerald-600', s.status === 'blocked' && 'text-amber-600')}>{s.id === g.id && isHeld(g) ? trackingLabel(g.tracking) : t(STATUS_LABEL[s.status])}</span>
          </span>
          <span className={copy}>{s.title}</span>
          <span className="flex w-full items-center gap-1 text-xs text-muted-foreground">
            <span className="min-w-0 flex-1 truncate">{s.who}</span>
            {node.more && <GitFork aria-label={t('展开分支')} className="size-3.5 text-brand" />}
          </span>
        </button>
        {!!node.children.length && <div className="flex min-w-0 flex-col gap-3 pl-9 @min-[540px]:pl-0">{node.children.map(n => branch(n, s.id))}</div>}
      </div>
    )
  }
  return (
    <section className="space-y-3 border-t p-3">
      <span className="text-xs text-muted-foreground">{t('按任务来源连线')}</span>
      {(parent || pages > 1) && <div className="flex items-center justify-between gap-1">
        {parent && <button className={tool} onClick={() => goto(parent.id)}><ArrowUpLeft className="size-4" />{t('上一级')}</button>}
        {pages > 1 && <div className="ml-auto flex items-center text-xs text-muted-foreground">
          <button aria-label={t('上一页')} disabled={!index} className={tool} onClick={() => goto(focus, index - 1)}><ChevronLeft className="size-4" /></button>
          {index + 1} / {pages}
          <button aria-label={t('下一页')} disabled={index + 1 === pages} className={tool} onClick={() => goto(focus, index + 1)}><ChevronRight className="size-4" /></button>
        </div>}
      </div>}
      <Canvas>
        <div style={{ '--box': `calc((100cqw - ${(depth - 1) * 2.25}rem) / ${depth})` } as CSSProperties}>{branch(root)}</div>
      </Canvas>
      <article className="space-y-2 rounded-xl border bg-card p-4 text-sm leading-relaxed [overflow-wrap:anywhere]">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <strong className="font-medium">{src.title}</strong>
          <span className="text-xs text-muted-foreground">{[src.who, fmtTime(src.progressAt || src.updatedAt)].filter(Boolean).join(' · ')}</span>
          {selected.more && <button className={cn(tool, 'ml-auto')} onClick={() => goto(src.id)}>{t('展开分支')}<ChevronRight className="size-4" /></button>}
        </div>
        {src.id !== g.id && src.progress && <p className="whitespace-pre-wrap">{src.progress}</p>}
        {g.notice?.taskId === src.id && g.notice.kind !== 'delivered' && g.notice.text !== src.title && <p className="text-amber-700 dark:text-amber-400">{g.notice.text}</p>}
        {links(src)}
      </article>
    </section>
  )
}
