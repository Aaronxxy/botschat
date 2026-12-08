import { useState } from 'react'
import { ThumbsDown, ThumbsUp } from 'lucide-react'
import { api } from '@/lib/api'
import { fail } from '@/lib/store'
import type { Message } from '@/lib/types'
import { t } from '@/lib/t'
import { cn } from '@/lib/utils'

type R = NonNullable<Message['rating']>

/**
 * v1.0.0: 👍 / 👎 on an agent's message. Each rating goes to the run that posted it, so the owner
 * can see how answer quality changes with the session's size.
 */
export function Rating({ m }: { m: Message }) {
  const [r, setR] = useState<R>(m.rating ?? { up: 0, down: 0, mine: 0 })
  const [busy, setBusy] = useState(false)
  if (m.seq <= 0) return null
  const set = async (v: 1 | -1) => {
    if (busy) return
    const value = r.mine === v ? 0 : v
    setBusy(true)
    try {
      const res = await api<{ rating: R }>('PUT', `/groups/${m.groupId}/messages/${m.seq}/rating`, { value })
      setR(res.rating)
    } catch (e) {
      fail(e)
    } finally {
      setBusy(false)
    }
  }
  const btn = (v: 1 | -1, n: number, Icon: typeof ThumbsUp, label: string) => (
    <button
      type="button"
      onClick={() => set(v)}
      disabled={busy}
      aria-pressed={r.mine === v}
      aria-label={label}
      title={label}
      className={cn(
        'inline-flex h-6 items-center gap-1 rounded-chip px-1.5 text-[11.5px] tabular-nums transition-colors',
        r.mine === v ? 'bg-tag text-brand' : 'text-muted-foreground hover:bg-accent hover:text-foreground',
      )}
    >
      <Icon className="size-3.5" />
      {n > 0 && n}
    </button>
  )
  return (
    <span className="flex items-center gap-0.5">
      {btn(1, r.up, ThumbsUp, t('答得好'))}
      {btn(-1, r.down, ThumbsDown, t('答得不好'))}
    </span>
  )
}
