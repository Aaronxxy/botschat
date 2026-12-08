import { SquareTerminal } from 'lucide-react'
import type { AgentState } from '@/lib/types'
import { t, tk } from '@/lib/t'
import { cn } from '@/lib/utils'

// 'attached' is a mode, not a load state: the main session is open in a terminal, which takes the
// group's @s itself. It shows as 空闲 (or 运行中 while working) plus a separate 终端模式 tag.
export const AGENT_STATE: Record<AgentState, string> = {
  offline: tk('离线'),
  idle: tk('空闲'),
  running: tk('运行中'),
  attached: tk('空闲'),
}

export const TERMINAL_MODE = tk('终端模式')

const DOT: Record<AgentState, string> = {
  offline: 'bg-border',
  idle: 'bg-online',
  running: 'bg-brand motion-safe:animate-pulse',
  attached: 'bg-online',
}

const TEXT: Record<AgentState, string> = {
  offline: 'text-muted-foreground',
  idle: 'text-muted-foreground',
  running: 'text-brand',
  attached: 'text-muted-foreground',
}

/** Tooltip/label text: "空闲", "运行中 · 终端模式", ... */
export function agentStateText(state: AgentState, terminal = false) {
  return terminal && state !== 'offline' ? `${t(AGENT_STATE[state])} · ${t(TERMINAL_MODE)}` : t(AGENT_STATE[state])
}

/** Small "终端模式" tag shown next to the state, not instead of it; "终端离线" when no `watch` listens there. */
export function TerminalModeTag({ className, offline }: { className?: string; offline?: boolean }) {
  return (
    <span
      title={offline ? t('主会话开在终端里，但终端现在没有在监听（没有运行 watch），群里的 @ 只会排队') : t('主会话开在终端里，群里的 @ 由终端处理；终端退出后由后台处理')}
      className={cn(
        'inline-flex h-4 shrink-0 items-center gap-0.5 rounded-[4px] px-1 text-[10.5px] leading-none font-medium',
        offline ? 'bg-warning/15 text-warning' : 'bg-tag text-brand',
        className,
      )}
    >
      <SquareTerminal className="size-2.5" />
      {offline ? t('终端离线') : t(TERMINAL_MODE)}
    </span>
  )
}

/** Small dot + label for an agent's listener state, plus the 终端模式 tag when the terminal holds the session. */
export function AgentStateChip({ state, terminal, terminalOffline, className }: { state: AgentState; terminal?: boolean; terminalOffline?: boolean; className?: string }) {
  return (
    <span className={cn('inline-flex shrink-0 items-center gap-1.5', className)}>
      <span className={cn('inline-flex items-center gap-1 text-[12px]', TEXT[state], className)}>
        <span className={cn('size-1.5 rounded-full', DOT[state])} />
        {t(AGENT_STATE[state])}
      </span>
      {terminal && state !== 'offline' && <TerminalModeTag offline={terminalOffline} />}
    </span>
  )
}
