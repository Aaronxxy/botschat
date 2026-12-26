import { useMemo, useState } from 'react'
import { Activity, Clock3, Cpu, HardDrive, MemoryStick, Monitor } from 'lucide-react'
import { Empty, Section } from '@/components/pichat/page'
import { Switch } from '@/components/ui/switch'
import type { MachineGroup } from '@/lib/agent-groups'
import { useStore } from '@/lib/store'
import { localStore } from '@/lib/storage'
import { chartWindow, ranges, usedPercent, type HistoryRange, type Metric } from '@/lib/system-check'
import { locale, t, tp } from '@/lib/t'
import type { Agent } from '@/lib/types'
import { cn } from '@/lib/utils'
import { SystemRangeTrend } from './system-range-trend'
import { SystemTrend } from './system-trend'
import { useSystemHosts, type HostSample } from './use-system-hosts'

function bytes(n: number) {
  const unit = n >= 2 ** 40 ? 4 : n >= 2 ** 30 ? 3 : 2
  return (n / 1024 ** unit).toFixed(unit === 2 ? 0 : 1) + ' ' + ['B', 'KiB', 'MiB', 'GiB', 'TiB'][unit]
}

function Meter({ icon: Icon, label, value, detail, color }: { icon: typeof Cpu; label: string; value?: number; detail?: string; color: string }) {
  return (
    <div className="min-w-0 space-y-1">
      <div className="flex min-w-0 items-center gap-1.5 text-xs text-body">
        <Icon className="size-3.5 shrink-0 text-muted-foreground" />
        <span className="shrink-0">{label}</span>
        <span className="ml-auto truncate text-[11px] text-muted-foreground" title={detail}>{detail || t('暂无读数')}</span>
        <strong className={cn('min-w-12 text-right font-medium tabular-nums', value != null && value >= 90 && 'text-destructive')}>{pct(value)}</strong>
      </div>
      <div className="h-1 w-full overflow-hidden rounded-full bg-muted">
        {value != null && <div className={cn('h-full rounded-full', color)} style={{ width: value + '%' }} />}
      </div>
    </div>
  )
}

function capacity(total?: number, available = 0) {
  if (!total) return {}
  return { value: usedPercent(total, available), detail: t('可用 {free} / {total}', { free: bytes(available), total: bytes(total) }) }
}

const pct = (value?: number) => value == null ? '—' : value.toFixed(1) + '%'
const seconds = (ms: number) => t('{n} 秒', { n: +(ms / 1000).toFixed(1) })

function Limits({ s }: { s: HostSample }) {
  const hasEvents = s.pidsDenied != null || s.oomKills != null || s.throttledPct != null
  const hasPSI = s.psiCpu != null || s.psiMemory != null || s.psiIO != null
  const count = (n: number) => n.toLocaleString(locale())
  return (
    <div className="flex flex-col gap-2 border-t border-border pt-3 text-xs text-muted-foreground tabular-nums">
      <div className="flex flex-wrap gap-x-5 gap-y-1.5">
        {s.pidsCurrent != null && <span>
          {t('进程与线程')} <strong className={cn('font-medium text-foreground', s.pidsMax != null && s.pidsCurrent >= 0.9 * s.pidsMax && 'text-warning')}>
            {count(s.pidsCurrent)}{s.pidsMax != null && ' / ' + count(s.pidsMax)}
          </strong>
        </span>}
        {!!s.inodeTotal && s.inodeFree != null && <span className={s.inodeFree / s.inodeTotal < 0.1 ? 'text-warning' : undefined}>
          {t('可用 inode {n}', { n: count(s.inodeFree) })} · {pct(100 * s.inodeFree / s.inodeTotal)}
        </span>}
      </div>
      {hasEvents && s.eventWindowMs != null && (
        <div className="flex flex-wrap gap-x-4 gap-y-1.5">
          <span className="text-body">{t('过去 {time}', { time: seconds(s.eventWindowMs) })}</span>
          {s.throttledPct != null && <span>{t('CPU 限流周期')} {pct(s.throttledPct)}</span>}
          {s.pidsDenied != null && <span className={s.pidsDenied > 0 ? 'text-destructive' : undefined}>{t('创建被拒 {n} 次', { n: s.pidsDenied })}</span>}
          {s.oomKills != null && <span className={s.oomKills > 0 ? 'text-destructive' : undefined}>{t('OOM 终止 {n} 次', { n: s.oomKills })}</span>}
        </div>
      )}
      {hasPSI && (
        <div className="flex flex-wrap gap-x-4 gap-y-1.5">
          <span className="text-body">{s.psiGroup ? t('控制组等待 · 60 秒') : t('主机等待 · 60 秒')}</span>
          <span>CPU {pct(s.psiCpu)}</span><span>{t('内存')} {pct(s.psiMemory)}</span><span>I/O {pct(s.psiIO)}</span>
        </div>
      )}
      {s.uptime != null && <span>{t('系统运行 {days} 天 {hours} 小时', { days: Math.floor(s.uptime / 86400), hours: Math.floor(s.uptime / 3600) % 24 })}</span>}
    </div>
  )
}

function HostMetrics({ sample: s }: { sample: HostSample }) {
  return (
    <div className="flex min-h-24 flex-col gap-2.5">
      <Meter color="bg-brand" label="CPU" icon={Cpu} value={s.cpuPct} detail={s.cpuCores ? [
        s.quota ? t('配额 {n} 核', { n: s.cpuCores }) : t('{n} 个逻辑核', { n: s.cpuCores }),
        s.cpuWindowMs ? seconds(s.cpuWindowMs) : '',
      ].filter(Boolean).join(' · ') : undefined} />
      <Meter color="bg-success" label={t('内存估算')} icon={MemoryStick} {...capacity(s.memTotal, s.memAvailable)} />
      <Meter color="bg-warning" label={t('工作盘')} icon={HardDrive} {...capacity(s.diskTotal, s.diskAvailable)} />
    </div>
  )
}

type Dashboard = ReturnType<typeof useSystemHosts>

type View = Metric | 'overview'

function MachineCheck({ view, range, machine, result, history, start, end, failed, historyFailed }: {
  view: View
  range: HistoryRange
  machine: MachineGroup<Agent>
  result?: Dashboard['live'][string]
  history?: Dashboard['histories'][string]
  start: number
  end: number
  failed: boolean
  historyFailed: boolean
}) {
  const online = !!machine.online && result?.status !== 'offline'
  const reading = online && result?.status === 'ok' ? result : undefined
  const source = machine.agents.find(a => a.id === reading?.source)
  const dirs = source?.runtime?.dirs
  const directory = dirs?.main || dirs?.default
  const points = useMemo(() => {
    const saved = history?.points ?? []
    if (saved.length && saved[0].at < start) return saved.filter(p => p.at >= start)
    return saved
  }, [history?.points, start])
  const stamp = reading?.sampledAt ?? points.at(-1)?.at
  const sampled = stamp && new Date(stamp)
  return (
    <Section className="min-w-0" title={
      <span className="flex min-w-0 items-center gap-2">
        <Monitor className="size-4 shrink-0 text-brand" />
        <span className="truncate" title={machine.label}>{machine.label}</span>
        <span className={cn('ml-auto inline-flex shrink-0 items-center gap-1.5 text-xs font-normal', online ? 'text-success' : 'text-muted-foreground')}>
          <span className="size-1.5 rounded-full bg-current" />
          {online ? t('在线') : t('离线')}
        </span>
      </span>
    }>
      <div className="flex min-w-0 flex-wrap items-center justify-between gap-1 text-[11px] tabular-nums text-muted-foreground">
        <span>{tp('{online}/{n} 个 agent 在线', machine.agents.length, { online: machine.online })}</span>
        {sampled && <span title={sampled.toLocaleString(locale())}>{t('采样于 {time}', { time: reading ? sampled.toLocaleTimeString(locale()) : sampled.toLocaleString(locale(), { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' }) })}</span>}
      </div>
      {machine.unknown && <p className="text-xs text-muted-foreground">{t('尚未上报主机名，仅显示此连接的读数。')}</p>}
      {reading ? <HostMetrics sample={reading.sample} /> :
        <div className="flex min-h-24 items-center justify-center rounded-control bg-muted/40 px-3 text-center text-xs text-muted-foreground">
          {!online ? t('这台机器的 listener 已离线。') : failed ? t('网络连接失败') :
            result?.status === 'busy' ? t('检测请求较多，稍后自动重试。') :
              result?.status === 'timeout' ? t('检测超时。请检查连接，或更新这台机器的 listener 后再刷新。') : t('检测中…')}
        </div>}
      <div className="min-w-0 border-t border-border pt-3">
        {points.length > 0 ? (
          view === 'overview' ? <SystemTrend points={points} step={history?.stepMs ?? 0} agents={machine.agents} start={start} end={end} /> :
            <SystemRangeTrend key={range + view} metric={view} points={points} step={range === '1h' ? 300000 : history?.stepMs ?? 0}
              agents={machine.agents} start={start} end={end} />
        ) :
          <p className="flex min-h-48 items-center justify-center text-center text-xs text-muted-foreground">
            {historyFailed ? t('历史读取失败') : history ? t('这段时间没有采样记录') : t('加载中…')}
          </p>}
        {history?.truncated && <p className="text-xs text-muted-foreground">{t('来源或连接变化较多，仅显示最近 1000 个点。')}</p>}
      </div>
      {reading && <>
        <Limits s={reading.sample} />
        <details className="text-xs leading-relaxed text-muted-foreground">
          <summary className="cursor-pointer hover:text-foreground">{t('采集说明')}</summary>
          <p>{t('CPU 和内存按主机或容器的可见资源计算。工作盘取采集端工作目录所在的盘。')}</p>
          {source && <p className="break-all">{t('当前采集端 {name}', { name: source.displayName })}</p>}
          {directory && <p className="break-all">{t('工作目录 {dir}', { dir: directory })}</p>}
        </details>
      </>}
    </Section>
  )
}

export function SystemCheck({ machines, revision }: { machines: MachineGroup<Agent>[]; revision: number }) {
  const account = useStore(s => s.me?.id)
  const storageKey = 'pichat.systemRange.' + account
  const [range, setRange] = useState<HistoryRange>(() => {
    const saved = localStore.getItem(storageKey)
    return saved && Object.hasOwn(ranges, saved) ? saved as HistoryRange : '1h'
  })
  const [view, setView] = useState<View>('overview')
  const views = { overview: t('总览'), cpu: 'CPU', memory: t('内存'), disk: t('工作盘') }
  const [fast, setFast] = useState(false)
  const groups = machines.flatMap(m => m.unknown ? m.agents.map(a => ({
    ...m, key: 'agent:' + a.id, label: m.label + ' · ' + a.displayName, agents: [a], online: Number(a.online),
  })) : [m]).sort((a, b) => Number(!!b.online) - Number(!!a.online))
  // A representative can move between machines without changing agent ID.
  // Stable ordering keeps renames and online reordering from restarting a poll.
  const roster = JSON.stringify(groups.map(m => [m.agents[0].id, m.key]).sort(([a], [b]) => a.localeCompare(b)))
  const onlineIds = groups.filter(m => m.online).map(m => m.agents[0].id).sort().join(',')
  const data = useSystemHosts(roster, onlineIds, range, fast, revision)
  const window = chartWindow(groups.map(m => data.histories[m.key]?.points ?? []), range, data.now)
  const labels = { '5m': t('5 分钟'), '1h': t('1 小时'), '24h': t('24 小时'), '7d': t('7 天') }
  const named = groups.filter(m => !m.unknown)
  const visible = groups.filter(m => !m.unknown || m.online)
  const unidentified = groups.filter(m => m.unknown && !m.online)
  const grid = (items: MachineGroup<Agent>[]) => (
    <div className={cn('grid min-w-0 items-start gap-3', items.length === 1 ? 'mx-auto max-w-[760px]' : 'grid-cols-[repeat(auto-fit,minmax(min(100%,296px),1fr))]')}>
      {items.map(m => <MachineCheck key={m.key} view={view} range={range} machine={m}
        result={data.live[m.key]} history={data.histories[m.key]} {...window}
        failed={data.failed} historyFailed={data.historyFailed} />)}
    </div>
  )
  if (!groups.length) return <Empty>{t('先在「管理 agent」中配对一台机器。')}</Empty>
  return (
    <div className="min-w-0 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <Activity className="size-4 text-brand" />
          <h2 className="text-[15px] font-medium">{t('主机趋势')}</h2>
          {named.length > 0 && <span className="text-xs text-muted-foreground">{t('主机在线 {online}/{total}', { online: named.filter(m => m.online).length, total: named.length })}</span>}
        </div>
        <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <div className="flex gap-0.5 rounded-control bg-muted p-0.5" role="group" aria-label={t('趋势指标')}>
            {(Object.keys(views) as View[]).map(k => (
              <button type="button" key={k} aria-pressed={k === view} onClick={() => setView(k)}
                className={cn('rounded-chip px-2.5 py-1.5', k === view ? 'bg-card font-medium text-foreground shadow-sm' : 'hover:text-foreground')}>{views[k]}</button>
            ))}
          </div>
          <div className="flex gap-0.5 rounded-control bg-muted p-0.5" role="group" aria-label={t('趋势时间范围')}>
            {(Object.keys(ranges) as HistoryRange[]).map(k => (
              <button type="button" key={k} aria-pressed={k === range}
                onClick={() => { setRange(k); localStore.setItem(storageKey, k) }}
                className={cn('rounded-chip px-2 py-1.5', k === range ? 'bg-card font-medium text-foreground shadow-sm' : 'hover:text-foreground')}>{labels[k]}</button>
            ))}
          </div>
          <label className="inline-flex items-center gap-1.5 rounded-control border border-border bg-card px-2 py-1.5">
            <Clock3 className="size-3.5" />
            <select aria-label={t('刷新间隔')} value={fast ? '15' : '60'} className="cursor-pointer bg-card text-xs" onChange={e => setFast(e.target.value === '15')}>
              <option value="60">{t('每分钟刷新')}</option>
              <option value="15">{t('每 15 秒刷新')}</option>
            </select>
          </label>
        </div>
      </div>
      {(data.failed || data.historyFailed) && <p className="text-xs text-warning">
        {data.failed ? t('主机刷新失败，显示上次读数。') : t('历史读取失败')} <button className="underline" onClick={data.retry}>{t('重试')}</button>
      </p>}
      {visible.length > 0 && grid(visible)}
      {unidentified.length > 0 && <details className="space-y-3">
        <summary className="cursor-pointer text-xs text-muted-foreground hover:text-foreground">
          {t('未上报主机名的离线连接（{n}）', { n: unidentified.length })}
        </summary>
        {grid(unidentified)}
      </details>}
      {data.enabled != null && <label className="flex cursor-pointer items-center gap-3 rounded-card border border-border bg-card p-3 text-xs text-muted-foreground">
        <span className="flex-1 leading-relaxed">{data.enabled ? t('后台记录已开启 · 我的每台在线主机每分钟一次，保留 7 天。') : t('后台记录已关闭。开启后每分钟记录我的各台在线主机，保留 7 天。')}</span>
        <Switch size="sm" checked={data.enabled} disabled={data.saving} onCheckedChange={data.toggle} aria-label={t('后台记录所有主机')} />
      </label>}
      {data.settingFailed && <p className="text-xs text-warning">{t('后台记录设置失败')}</p>}
    </div>
  )
}
