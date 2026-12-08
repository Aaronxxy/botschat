import { useEffect, useState } from 'react'
import { SquareTerminal } from 'lucide-react'
import { motion, useReducedMotion } from 'motion/react'
import LoadingState from '@/components/beautiful/loading-state'
import { EASE_OUT } from '@/lib/ease'
import { t, tp } from '@/lib/t'
import { activityText } from '@/lib/activity'
import { PrincipalAvatar } from './avatar'

export interface WorkingAgent {
  id: string
  name: string
  platform?: string | null
  startedAt: number
  /** Owner is using the agent's main session in a terminal; wakes wait until it detaches. */
  attached?: boolean
  /** ...and no `watch` listens in that terminal, so nothing will pick the @ up (v0.6.0). */
  terminalOffline?: boolean
  /** What it is doing now and since when (v0.8.3 heartbeats). */
  activity?: string | null
  activityAt?: number | null
  /** A helper working for this group's bot in the bot's workspace. */
  viaBot?: string
}

// No new activity for this long while "running": probably stuck (or thinking very long).
const STALE_MS = 10 * 60 * 1000

/** Bottom-of-conversation row: avatar, pixel grid, "CC 正在处理…" and a live timer per running agent. */
export function WorkingIndicator({ agents, layoutKey }: { agents: WorkingAgent[]; /** Changes when rows above change, so the row slides to its new spot. */ layoutKey?: number }) {
  const reduce = useReducedMotion()
  if (!agents.length) return null
  return (
    <div className="flex flex-col gap-2" aria-live="polite">
      {agents.map((a) => (
        <motion.div
          key={a.id}
          layout={reduce ? false : 'position'}
          layoutDependency={layoutKey}
          initial={reduce ? false : { opacity: 0, y: 8, filter: 'blur(1px)' }}
          animate={{ opacity: 1, y: 0, filter: 'blur(0px)' }}
          transition={{ duration: 0.3, ease: EASE_OUT, layout: { duration: 0.3, ease: EASE_OUT } }}
          className="flex items-center gap-3"
        >
          <PrincipalAvatar id={a.id} name={a.name} kind="agent" platform={a.platform} size="md" />
          {a.attached ? (
            <span className="flex items-center gap-1.5 text-[13px] text-muted-foreground">
              <SquareTerminal className="size-3.5 text-warning" />
              {a.terminalOffline ? t('{name} 的终端没有在监听，消息已排队', { name: a.name }) : t('{name} 在终端模式，等终端处理', { name: a.name })}
            </span>
          ) : (
            <div className="flex min-w-0 flex-col gap-0.5">
              <LoadingState label={a.viaBot ? t('{boss} 的手下 {name} 正在处理…', { boss: a.viaBot, name: a.name }) : t('{name} 正在处理…', { name: a.name })} startedAt={a.startedAt} />
              {a.activity && <Activity a={a} />}
            </div>
          )}
        </motion.div>
      ))}
    </div>
  )
}

function Activity({ a }: { a: WorkingAgent }) {
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 30000)
    return () => clearInterval(timer)
  }, [])
  const stale = !!a.activityAt && now - a.activityAt > STALE_MS
  const mins = a.activityAt ? Math.round((now - a.activityAt) / 60000) : 0
  return (
    <span className={`truncate text-[12px] ${stale ? 'text-warning' : 'text-muted-foreground'}`} title={activityText(a.activity)}>
      {stale ? tp('{n} 分钟没有新动作，可能卡住了 · 最后：{activity}', mins, { activity: activityText(a.activity) }) : activityText(a.activity)}
    </span>
  )
}
