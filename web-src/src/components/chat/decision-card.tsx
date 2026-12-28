import { useState, type ReactNode } from 'react'
import { Check, CircleAlert, LoaderCircle, Pencil, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { decisionBrief } from '@/lib/decision-brief'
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

type DecisionCardProps = {
  d: Decision
  canAnswer: boolean
  source?: ReactNode
  original?: ReactNode
}

export function DecisionCard({ d, canAnswer, source, original }: DecisionCardProps) {
  const [busy, setBusy] = useState<number | 'text' | null>(null)
  const [note, setNote] = useState('')
  const [writing, setWriting] = useState(false)
  const meId = useStore((s) => s.me?.id)
  const myAgent = useStore((s) => (s.agents ?? []).some((a) => a.id === d.agent?.id))
  const open = d.status === 'open'
  const mayAnswer = canAnswer && (!d.taskApproval || d.askTo.id === meId)
  const canDrop = open && (d.askTo.id === meId || myAgent)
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

  const recipient = d.askTo.id === meId ? t('问你') : t('问 {name}', { name: d.askTo.name })
  if (!open) return <ClosedDecision d={d} recipient={recipient} />

  const brief = decisionBrief(d)
  const effects = approvalEffects(d)
  const high = d.taskApproval === 'pending'
  const tag = (
    <span className={cn('rounded-chip px-1.5 py-px text-[11.5px] leading-4 font-medium whitespace-nowrap', high ? 'bg-destructive/10 text-destructive' : 'bg-tag text-brand')}>
      {high ? t('高风险任务') : d.changes?.length ? t('修改设置') : d.askTo.id === meId ? t('请你选择') : t('待决定')}
    </span>
  )
  return (
    <article className={cn('@container w-full min-w-0 rounded-card border border-border bg-card text-[13px] leading-5 text-body [overflow-wrap:anywhere]', !source && 'max-w-xl')}>
      <div className="space-y-2 p-2 @min-[270px]:px-3 @min-[480px]:px-4 @min-[480px]:py-3">
        {source && (
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
            {tag}
            <span>{d.agent.name}</span>
            <span className="font-mono tabular-nums">{fmtTime(d.createdAt)}</span>
            {source}
          </div>
        )}
        <div className="space-y-1">
          <h3 className="text-sm leading-[21px] font-semibold text-foreground">
            {!source && <span className="mr-1.5">{tag}</span>}
            {!source && d.askTo.id !== meId && <span className="mr-1.5 text-xs font-normal text-muted-foreground">{recipient}</span>}
            {brief.title}
          </h3>
          {brief.context && <p className="whitespace-pre-wrap">{brief.context}</p>}
        </div>
        {brief.risk ? (
          <div className="flex items-start gap-1.5 rounded-control bg-warning/10 px-2 py-1.5 text-foreground">
            <CircleAlert className="mt-0.5 size-3.5 shrink-0 text-warning" />
            <div className="min-w-0">
              <span className="mr-2 font-medium text-mention-me">{t('风险和影响')}</span>
              <span className="whitespace-pre-wrap">{brief.risk}</span>
            </div>
          </div>
        ) : effects && <p className="text-[13px] text-muted-foreground">{t('没有单独列出风险，请核对原文。')}</p>}
        {brief.advice && (
          <p className="whitespace-pre-wrap">
            <span className="mr-2 font-medium text-brand">{t('申请人建议')}</span>{brief.advice}
          </p>
        )}
        {!!d.changes?.length && <Changes changes={d.changes} />}
        <div className="border-y border-border pt-2">
          <div className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1">
            <h4 className="font-medium text-foreground">{t('每个选项会怎样')}</h4>
            {mayAnswer && <span className="text-xs text-muted-foreground">{t('点击按钮，立即发送答复。')}</span>}
          </div>
          {high && <p className="mt-1 text-xs text-muted-foreground">{t('只有 {name} 可以批准。只写补充说明不算批准。', { name: d.askTo.name })}</p>}
          <ol className="divide-y divide-border">
            {brief.choices.map(({ title, detail, explanation }, i) => (
              <li key={i} className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-0.5 py-1.5 @min-[480px]:gap-x-4 @min-[480px]:py-2">
                <div className="contents @min-[480px]:block">
                  <div className="flex items-baseline gap-2">
                    <span className="shrink-0 font-mono text-xs text-muted-foreground">{i + 1}</span>
                    <strong className="font-semibold text-foreground">{title}</strong>
                  </div>
                  <div className="col-span-full space-y-0.5 empty:hidden @min-[480px]:mt-0.5 @min-[480px]:pl-4">
                    {detail && <p>{detail}</p>}
                    {explanation && <p>{explanation}</p>}
                    {effects?.[i] && <p className="text-[12.5px] text-muted-foreground">{effects[i]}</p>}
                  </div>
                </div>
                {mayAnswer && (
                  <Button type="button" size="sm" variant="outline"
                    className="col-start-2 row-start-1 h-auto min-h-8 max-w-[max(7rem,42cqw)] min-w-28 rounded-control px-2 py-1 text-foreground whitespace-normal pointer-coarse:min-h-10"
                    disabled={busy !== null} onClick={() => pick(i)}>
                    {busy === i && <LoaderCircle className="animate-spin" />}
                    {effects ? d.options[i] :
                      title.length <= 12 && brief.choices.filter(c => c.title === title).length === 1
                        ? t('回复「{choice}」', { choice: title })
                        : t('选第 {n} 项', { n: i + 1 })}
                  </Button>
                )}
              </li>
            ))}
          </ol>
        </div>
        {mayAnswer && writing && (
          <form className="flex gap-1.5" onSubmit={e => {
            e.preventDefault()
            if (!d.taskApproval) pick(null)
          }}>
            <Input autoFocus value={note} onChange={e => setNote(e.target.value)} aria-label={t('补充说明')} placeholder={t('补充说明（可选）')} className="md:text-[13px]" maxLength={1000} />
            {!d.taskApproval && <Button type="submit" size="sm" variant="ghost" className="h-8" disabled={!note.trim() || busy !== null}>
              {busy === 'text' ? <LoaderCircle className="animate-spin" /> : t('只发文字')}
            </Button>}
          </form>
        )}
        <div className="flow-root text-xs text-muted-foreground">
          <div className="float-right flex max-w-full flex-wrap justify-end gap-x-1">
            {/* A note that will be sent with an option must stay visible. */}
            {mayAnswer && !note && (
              <Button type="button" size="xs" variant="ghost" className="px-1.5 pointer-coarse:h-8 @max-[270px]:px-1"
                aria-expanded={writing} onClick={() => setWriting(v => !v)}>
                <Pencil className="@max-[270px]:hidden" />{writing ? t('收起说明') : t('补充说明')}
              </Button>
            )}
            {canDrop && (
              <Button type="button" size="xs" variant="ghost" className="px-1.5 pointer-coarse:h-8 @max-[270px]:px-1" disabled={busy !== null} onClick={drop} title={t('已经不需要决定了：撤掉它，不会通知 agent')}>
                <X className="@max-[270px]:hidden" />{t('不需要了')}
              </Button>
            )}
          </div>
          <details>
            <summary className="w-max max-w-full cursor-pointer overflow-hidden leading-6 hover:text-foreground pointer-coarse:leading-8">{original ? t('查看原消息') : t('查看原申请')}</summary>
            <div className="mt-3 text-[13px] leading-relaxed text-body">
              {original ?? <>
                <p className="whitespace-pre-wrap">{d.question}</p>
                <ol className="mt-2 list-decimal pl-4">{d.options.map((o, i) => <li key={i}>{o}</li>)}</ol>
              </>}
            </div>
          </details>
        </div>
      </div>
    </article>
  )
}

function ClosedDecision({ d, recipient }: { d: Decision; recipient: string }) {
  return (
    <div className="flex w-full max-w-md flex-col gap-2 rounded-card border border-border bg-card p-3">
      <div className="flex items-center gap-2 text-xs text-muted-foreground">
        <span className="rounded-chip bg-accent px-1.5 py-px text-[11.5px] font-medium text-foreground">
          {d.status === 'answered' ? t('已决定') : t('已取消')}
        </span>
        <span>{recipient} · {fmtTime(d.createdAt)}</span>
      </div>
      {d.changes && d.changes.length > 0 && <Changes changes={d.changes} />}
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
              disabled
              className="h-auto min-h-8 justify-start py-1.5 text-left whitespace-normal"
            >
              {chosen ? <Check /> : <span className="w-4 text-center tabular-nums opacity-60">{i + 1}</span>}
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                {o}
              </span>
            </Button>
          )
        })}
      </div>
      {d.status === 'answered' && d.answer && (
        <p className="text-[12.5px] text-body">
          {t('回复：{answer}', { answer: d.answer })}
          {d.answeredAt ? <span className="ml-1.5 text-muted-foreground tabular-nums">{fmtTime(d.answeredAt)}</span> : null}
        </p>
      )}
    </div>
  )
}
