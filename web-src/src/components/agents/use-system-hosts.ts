import { useEffect, useMemo, useRef, useState } from 'react'
import { api } from '@/lib/api'
import { appendReading, hostBatches, restoreReadings, trendPoint, type HistoryRange, type Point } from '@/lib/system-check'

export type HostSample = {
  cpuPct?: number
  cpuCores?: number
  quota?: boolean
  memAvailable?: number
  memTotal?: number
  diskAvailable?: number
  diskTotal?: number
  uptime?: number
  cpuWindowMs?: number
  eventWindowMs?: number
  pidsCurrent?: number
  pidsMax?: number
  pidsDenied?: number
  oomKills?: number
  throttledPct?: number
  inodeTotal?: number
  inodeFree?: number
  psiGroup?: boolean
  psiCpu?: number
  psiMemory?: number
  psiIO?: number
}

type Result = { status: 'ok'; sampledAt: number; source: string; sample: HostSample } | { status: 'busy' | 'offline' | 'timeout' }
type History = { stepMs: number; points: Point[]; truncated?: boolean }
type Batch<T> = { hosts: Record<string, T>; enabled: boolean; now: number }
type Series = { range: HistoryRange; hosts: Record<string, History> }

// A single polling loop per dashboard. Never run overlapping ticks or keep
// fetching when the dashboard has been hidden or unmounted.
function poll(load: (signal: AbortSignal) => Promise<number>, reuseOnReturn = 0) {
  let hiddenAt = 0
  let dueAt = 0
  let timer: ReturnType<typeof setTimeout>
  let request: AbortController | undefined
  const stop = () => {
    clearTimeout(timer)
    request?.abort()
  }
  const run = async () => {
    stop()
    if (document.hidden) {
      hiddenAt = Date.now()
      return
    }
    if (Date.now() - hiddenAt < reuseOnReturn && dueAt > Date.now()) {
      timer = setTimeout(run, dueAt - Date.now())
      return
    }
    dueAt = 0
    request = new AbortController()
    const { signal } = request
    const delay = await load(signal)
    if (!signal.aborted) {
      dueAt = Date.now() + delay
      timer = setTimeout(run, delay)
    }
  }
  timer = setTimeout(run, 0)
  document.addEventListener('visibilitychange', run)
  return () => { stop(); document.removeEventListener('visibilitychange', run) }
}

export function useSystemHosts(roster: string, onlineIds: string, range: HistoryRange, fast: boolean, revision: number) {
  // Agent IDs address the API. Cache by machine so that switching samplers
  // preserves the chart, while moving an agent never relabels old readings.
  const { keys, batches } = useMemo(() => {
    const keys = Object.fromEntries<string>(JSON.parse(roster))
    return { keys, batches: hostBatches(Object.keys(keys).join(',')) }
  }, [roster])
  const [live, setLive] = useState<Record<string, Result>>({})
  const [series, setSeries] = useState<Series>({ range, hosts: {} })
  const [now, setNow] = useState(0)
  const [enabled, setEnabled] = useState<boolean>()
  const [saving, setSaving] = useState(false)
  const [settingFailed, setSettingFailed] = useState(false)
  const [failed, setFailed] = useState(false)
  const [historyFailed, setHistoryFailed] = useState(false)
  const [retry, setRetry] = useState(0)
  const settingsVersion = useRef(0)
  const previousRevision = useRef(revision)

  useEffect(() => poll(async signal => {
    const manual = previousRevision.current !== revision
    previousRevision.current = revision
    const version = settingsVersion.current
    let delay = fast ? 15000 : 60000
    try {
      for (const ids of batches) {
        const batch = await api<Batch<Result>>('POST', '/me/system-checks?ids=' + ids + (fast || manual ? '&fast=1' : ''), {}, { signal })
        if (signal.aborted) return delay
        if (settingsVersion.current === version && version % 2 === 0) setEnabled(batch.enabled)
        setNow(t => Math.max(t, batch.now))
        setLive(old => {
          const next = { ...old }
          for (const [id, reading] of Object.entries(batch.hosts)) next[keys[id]] = reading
          return next
        })
        // Align the next read with scheduled samples, even when this page
        // first opens near the end of a sampling interval.
        if (!fast) for (const r of Object.values(batch.hosts)) {
          if (r.status === 'ok') delay = Math.min(delay, Math.max(10000, r.sampledAt + 63000 - batch.now))
        }
      }
      setFailed(false)
    } catch {
      if (!signal.aborted) setFailed(true)
    }
    return delay
  }), [keys, batches, onlineIds, fast, revision, retry])

  // Long ranges are loaded on demand. Live refreshes only merge the latest
  // reading into each chart; a slow history response must not erase it.
  useEffect(() => poll(async signal => {
    try {
      for (const ids of batches) {
        const batch = await api<Batch<History>>('GET', '/me/system-history?ids=' + ids + '&range=' + range, undefined, { signal })
        if (signal.aborted) return 3600000
        setNow(t => Math.max(t, batch.now))
        setSeries(old => {
          const hosts = old.range === range ? { ...old.hosts } : {}
          for (const [id, saved] of Object.entries(batch.hosts)) {
            const key = keys[id]
            const points = restoreReadings(saved.points, hosts[key]?.points ?? [], range, saved.stepMs, batch.now)
            hosts[key] = { ...saved, points }
          }
          return { range, hosts }
        })
      }
      setHistoryFailed(false)
    } catch {
      if (!signal.aborted) setHistoryFailed(true)
    }
    return 3600000
  }, 60000), [keys, batches, range, retry])

  useEffect(() => {
    setSeries(old => {
      const hosts = old.range === range ? { ...old.hosts } : {}
      for (const key of Object.values(keys)) {
        const r = live[key]
        if (r?.status !== 'ok') continue
        const saved = hosts[key] ?? { stepMs: 0, points: [] }
        const point = { ...trendPoint(r.sampledAt, r.sample), source: r.source }
        hosts[key] = { ...saved, points: appendReading(saved.points, point, range, saved.stepMs) }
      }
      return { range, hosts }
    })
  }, [live, keys, range])

  async function toggle(value: boolean) {
    settingsVersion.current++
    setSaving(true)
    try {
      await api('PUT', '/me/system-monitor', { enabled: value })
      setEnabled(value)
      setSettingFailed(false)
    } catch {
      setSettingFailed(true)
    } finally {
      setSaving(false)
      settingsVersion.current++
    }
  }

  return { live, histories: series.range === range ? series.hosts : {}, now, enabled, saving, toggle,
    failed, historyFailed, settingFailed, retry: () => setRetry(n => n + 1) }
}
