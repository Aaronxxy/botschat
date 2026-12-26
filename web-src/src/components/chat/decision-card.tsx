import { useState } from 'react'
import { Check, LoaderCircle, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { fmtTime } from '@/lib/format'
import { answerDecision, cancelDecision, fail, notify, useStore } from '@/lib/store'
import type { Decision } from '@/lib/types'
import { t, tk } from '@/lib/t'
import { cn } from '@/lib/utils'

const FIELD: Record<string, string> = { title: tk('职位'), duty: tk('职责'), soul: tk('灵魂'), ownerNotes: tk('长期说明') }

/** v0.9.6: what an approval would change, per agent, each field folded until opened. */
function Changes({ changes }: { changes: NonNullable<Decision['changes']> }) {
  const agents = useStore((s) => s.agents) ?? []
  return (
    <div className="flex flex-col gap-1 rounded-control border border-border bg-background p-2 text-[12.5px]">
      <span className="text-muted-foreground">{t('批准后会改这些设置：')}</span>
      {changes.map((c) => (
        <div key={c.agentId} className="flex flex-col gap-0.5">
          <span className="font-medium text-foreground">{agents.find((a) => a.id === c.agentId)?.displayName ?? c.agentId}</span>
          {(['title', 'duty', 'soul', 'ownerNotes'] as const)
            .filter((k) => c[k] !== undefined)
            .map((k) => (
              <details key={k} className="pl-2">
                <summary className="cursor-pointer text-body">
                  {c[k] === '' ? t('{field}：清空', { field: t(FIELD[k]) }) : t(FIELD[k])}
                </summary>
                {c[k] && <p className="mt-0.5 whitespace-pre-line text-muted-foreground">{c[k]}</p>}
              </details>
            ))}
          {(c.schedules ?? []).map((sc) => (
            <details key={sc.name} className="pl-2">
              <summary className="cursor-pointer text-body">{t('定时任务「{name}」的要求', { name: sc.name })}</summary>
              <p className="mt-0.5 whitespace-pre-line text-muted-foreground">{sc.prompt}</p>
            </details>
          ))}
        </div>
      ))}
    </div>
  )
}

// Only these two kinds of request have a fixed option order on the server.
function approvalEffects(d: Decision) {
  if (d.status !== 'open') return
  if (d.taskApproval === 'pending') {
    return [t('记录你对这项任务的批准。任务不会自动完成。'), t('这次申请不通过。已经做的事不会自动撤销。')]
  }
  if (d.changes?.length) {
    return [t('上面列出的改动会立刻一起生效。'), t('这次不修改设置，原来的设置继续生效。')]
  }
}

/**
 * A decision an agent asked (v0.4.0): option buttons for the person asked (or a group manager),
 * the answer once given. The question text itself is the message above it.
 */
export function DecisionCard({ d, canAnswer, className }: { d: Decision; canAnswer: boolean; className?: string }) {
  const [busy, setBusy] = useState<number | 'text' | null>(null)
  const [note, setNote] = useState('')
  const meId = useStore((s) => s.me?.id)
  const myAgent = useStore((s) => (s.agents ?? []).some((a) => a.id === d.agent?.id))
  const open = d.status === 'open'
  const mayAnswer = canAnswer && (!d.taskApproval || d.askTo.id === meId)
  const canDrop = open && (d.askTo.id === meId || myAgent)
  const effects = approvalEffects(d)
  const drop = async () => {
    if (busy !== null) return
    setBusy('text')
    try {
      await cancelDecision(d)
      notify(t('已撤掉这个决定'))
    } catch (e) {
      fail(e)
    } finally {
      setBusy(null)
    }
  }

  const pick = async (i: number | null) => {
    if (busy !== null) return
    if (i === null && !note.trim()) return
    setBusy(i ?? 'text')
    try {
      await answerDecision(d, i, note.trim())
      setNote('')
    } catch (e) {
      fail(e)
    } finally {
      setBusy(null)
    }
  }

  return (
    <div className={cn('flex w-full max-w-md flex-col gap-2 rounded-[12px] border border-border bg-card p-3', className)}>
      <div className="flex items-center gap-2 text-[12px] text-muted-foreground">
        <span
          className={cn(
            'rounded-chip px-1.5 py-px text-[11.5px] font-medium',
            open ? 'bg-brand/10 text-brand' : d.status === 'answered' ? 'bg-accent text-foreground' : 'bg-accent text-muted-foreground',
          )}
        >
          {open ? t('待决定') : d.status === 'answered' ? t('已决定') : t('已取消')}
        </span>
        <span>
          {d.askTo.id === meId ? t('问你') : t('问 {name}', { name: d.askTo.name })} · {fmtTime(d.createdAt)}
        </span>
        {canDrop && (
          <Button type="button" size="xs" variant="ghost" className="ml-auto text-muted-foreground" disabled={busy !== null} onClick={drop} title={t('已经不需要决定了：撤掉它，不会通知 agent')}>
            <X />
            {t('不需要了')}
          </Button>
        )}
      </div>
      {d.taskApproval === 'pending' && open && (
        <p className="text-xs text-muted-foreground">{t('只有 {name} 可以批准。只写补充说明不算批准。', { name: d.askTo.name })}</p>
      )}
      {d.changes && d.changes.length > 0 && <Changes changes={d.changes} />}
      {open && mayAnswer && <p className="text-xs text-muted-foreground">{t('点击选项会立即发送答复。')}</p>}
      <div className="flex flex-col gap-1.5">
        {d.options.map((o, i) => {
          // The server appends the note after a full stop in the instance language ('。' or '. ').
          const chosen = d.taskApproval
            ? (i === 0 && d.taskApproval === 'approved') || (i === 1 && d.taskApproval === 'declined')
            // i18n-ignore: punctuation added by older servers
            : d.status === 'answered' && !!d.answer && (d.answer === o || d.answer.startsWith(o + '。') || d.answer.startsWith(o + '. '))
          return (
            <Button
              key={i}
              type="button"
              variant={chosen ? 'default' : 'outline'}
              size="sm"
              disabled={!open || !mayAnswer || busy !== null}
              onClick={() => pick(i)}
              className="h-auto min-h-8 justify-start py-1.5 text-left whitespace-normal"
            >
              {busy === i ? <LoaderCircle className="animate-spin" /> : chosen ? <Check /> : <span className="w-4 text-center tabular-nums opacity-60">{i + 1}</span>}
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                {o}
                {effects?.[i] && <span className="mt-0.5 block text-xs font-normal text-muted-foreground">{effects[i]}</span>}
              </span>
            </Button>
          )
        })}
      </div>
      {open && mayAnswer && (
        <form
          className="flex gap-1.5"
          onSubmit={(e) => {
            e.preventDefault()
            if (!d.taskApproval) pick(null)
          }}
        >
          <Input
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder={t('补充说明（可选）')}
            className="h-8 text-[13px]"
            maxLength={1000}
          />
          {!d.taskApproval && <Button type="submit" size="sm" variant="ghost" disabled={!note.trim() || busy !== null}>
            {busy === 'text' ? <LoaderCircle className="animate-spin" /> : t('回复')}
          </Button>}
        </form>
      )}
      {d.status === 'answered' && d.answer && (
        <p className="text-[12.5px] text-body">
          {t('回复：{answer}', { answer: d.answer })}
          {d.answeredAt ? <span className="ml-1.5 text-muted-foreground tabular-nums">{fmtTime(d.answeredAt)}</span> : null}
        </p>
      )}
    </div>
  )
}
