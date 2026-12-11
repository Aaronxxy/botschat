import type { ComponentProps, ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** Claude Code mark: orange starburst. */
export function ClaudeGlyph({ className, ...props }: ComponentProps<'svg'>) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" className={className} {...props}>
      <g fill="currentColor">
        {Array.from({ length: 12 }, (_, i) => (
          <rect key={i} x="11.1" y="1.6" width="1.8" height="9" rx="0.9" transform={`rotate(${i * 30} 12 12)`} />
        ))}
      </g>
    </svg>
  )
}

/** Gemini-style four-point sparkle (a generic shape, not the vendor's logo). */
function SparkGlyph({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" className={className}>
      <path fill="currentColor" d="M12 2c.6 5.2 4.8 9.4 10 10-5.2.6-9.4 4.8-10 10-.6-5.2-4.8-9.4-10-10 5.2-.6 9.4-4.8 10-10Z" />
    </svg>
  )
}

/** A pointer arrow, for Cursor. */
function PointerGlyph({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" className={className}>
      <path fill="currentColor" d="M5 3l14 8.2-6.1 1.4L10 19 5 3Z" />
    </svg>
  )
}

/** An upward arrow leaving a box, for Antigravity (a generic mark, not the vendor's logo). */
function LiftGlyph({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" className={className}>
      <path fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" d="M12 15V3m-4 4 4-4 4 4M4 13v6a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-6" />
    </svg>
  )
}

/** A crescent moon, for Kimi (Moonshot). */
function MoonGlyph({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" className={className}>
      <path fill="currentColor" d="M15.5 3.2A9 9 0 1 0 20.8 15 7.2 7.2 0 0 1 15.5 3.2Z" />
    </svg>
  )
}

/** A dorsal fin over a wave, for Orca. */
function FinGlyph({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" className={className}>
      <path fill="currentColor" d="M13.5 3c-3 3.4-5.2 7.6-6 12h9.2c-1.6-2.9-2.6-7.2-3.2-12Z" />
      <path fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" d="M3 18.5c1.5 0 1.5 1.5 3 1.5s1.5-1.5 3-1.5 1.5 1.5 3 1.5 1.5-1.5 3-1.5 1.5 1.5 3 1.5 1.5-1.5 3-1.5" />
    </svg>
  )
}

const box = 'grid place-items-center'
const text = (t: string, cls = 'font-semibold') => <span className={cn('-mt-px leading-none', cls)}>{t}</span>

// v1.5.3: one face per agent kind the listener reports (what the agent really runs). These are
// simple marks drawn here, not the vendors' logos. A kind without an entry shows the name's first
// letter; "unknown" (a forwarded bot that didn't say what it is) shows "?", never the Claude mark.
const FACES: Record<string, { bg: string; face: (props: { className?: string }) => ReactNode }> = {
  claude_code: { bg: 'bg-[#f6e6dc] text-claude dark:bg-[#3b2a22]', face: () => <ClaudeGlyph className="size-[62%]" /> },
  // Neutral terminal prompt (not the OpenAI mark) on a dark rounded square.
  codex: { bg: 'bg-[#1f2328] font-mono text-[#e6edf3] dark:bg-[#e6edf3] dark:text-[#1f2328]', face: () => text('>_', 'font-semibold text-[0.92em] tracking-[-0.06em]') },
  pi: { bg: 'bg-foreground font-serif text-background italic', face: () => text('π', 'text-[1.15em]') },
  // v1.6.0: the Antigravity CLI (agy); its platform name the listener reports is "antigravity".
  antigravity: { bg: 'bg-[#e3edf6] text-[#2a6aa0] dark:bg-[#202b38] dark:text-[#8fc3e8]', face: () => <LiftGlyph className="size-[58%]" /> },
  kiro: { bg: 'bg-[#efe7fb] text-[#6d3fd1] dark:bg-[#2e2440] dark:text-[#c4a8f5]', face: () => text('K', 'font-bold') },
  gemini: { bg: 'bg-[#e4edfd] text-[#3a6fd8] dark:bg-[#1f2a40] dark:text-[#8fb2f5]', face: () => <SparkGlyph className="size-[62%]" /> },
  opencode: { bg: 'bg-[#1f2328] font-mono text-[#e6edf3] dark:bg-[#e6edf3] dark:text-[#1f2328]', face: () => text('{}', 'font-semibold text-[0.9em]') },
  cursor: { bg: 'bg-[#141414] text-white dark:bg-[#ececec] dark:text-[#141414]', face: () => <PointerGlyph className="size-[58%]" /> },
  kimi: { bg: 'bg-[#e7ebf2] text-[#1f2a3c] dark:bg-[#232a36] dark:text-[#d5dcea]', face: () => <MoonGlyph className="size-[58%]" /> },
  orca: { bg: 'bg-[#16212e] text-[#e9eef5] dark:bg-[#e9eef5] dark:text-[#16212e]', face: () => <FinGlyph className="size-[66%]" /> },
  unknown: { bg: 'bg-agent-light text-agent', face: () => text('?', 'font-medium') },
}

const HUES = [
  'bg-[#e8e3d9] text-[#6b5d43] dark:bg-[#3a352b] dark:text-[#d9cdb2]',
  'bg-[#dfe7ec] text-[#4e6a7e] dark:bg-[#26313a] dark:text-[#9cb6c8]',
  'bg-[#e3e9df] text-[#56704a] dark:bg-[#2b3527] dark:text-[#b2cfa4]',
  'bg-[#ece0dc] text-[#81574a] dark:bg-[#3a2b26] dark:text-[#e0b4a6]',
  'bg-[#e6e1ee] text-[#65558a] dark:bg-[#302a3c] dark:text-[#c3b5e6]',
]

function hue(id: string) {
  let h = 0
  for (let i = 0; i < id.length; i++) h = (h * 31 + id.charCodeAt(i)) >>> 0
  return HUES[h % HUES.length]
}

const SIZE = {
  xs: 'size-5 text-[10px] rounded-[6px]',
  sm: 'size-6 text-[11px] rounded-[7px]',
  md: 'size-8 text-[13px] rounded-[9px]',
  lg: 'size-10 text-[15px] rounded-[11px]',
}

export interface PrincipalAvatarProps {
  id: string
  name: string
  kind: 'human' | 'agent'
  platform?: string | null
  size?: keyof typeof SIZE
  /** Show a small pulsing brand dot while the agent is running. */
  working?: boolean
  /** Show an online dot (agents only). */
  online?: boolean
  className?: string
}

export function PrincipalAvatar({ id, name, kind, platform, size = 'md', working, online, className }: PrincipalAvatarProps) {
  let face
  const f = kind === 'agent' ? FACES[platform ?? ''] : undefined
  if (f) {
    face = <span className={cn(box, f.bg, SIZE[size])}>{f.face({})}</span>
  } else {
    const ch = Array.from(name.trim())[0]?.toUpperCase() ?? '?'
    face = (
      <span
        className={cn(
          'grid place-items-center font-medium',
          kind === 'agent' ? 'bg-agent-light text-agent' : hue(id),
          kind === 'human' ? 'rounded-full' : '',
          SIZE[size],
        )}
      >
        {ch}
      </span>
    )
  }
  return (
    <span className={cn('relative inline-flex shrink-0 select-none', className)} aria-hidden="true">
      {face}
      {working ? (
        <span className="absolute -right-0.5 -bottom-0.5 z-10 grid size-[7px] place-items-center">
          <span className="absolute inset-0 rounded-full bg-brand opacity-60 motion-safe:animate-ping" />
          <span className="relative size-[7px] rounded-full bg-brand ring-[1.5px] ring-background" />
        </span>
      ) : online ? (
        <span className="absolute -right-0.5 -bottom-0.5 size-2 rounded-full bg-online ring-2 ring-background" />
      ) : null}
    </span>
  )
}

export function AgentTag({ className }: { className?: string }) {
  return (
    <span
      className={cn(
        'inline-flex h-4 items-center rounded-[4px] bg-agent-light px-1 text-[10.5px] leading-none font-medium text-agent',
        className,
      )}
    >
      agent
    </span>
  )
}
