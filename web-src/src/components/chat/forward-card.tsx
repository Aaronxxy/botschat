import { useState } from 'react'
import { MessagesSquare } from 'lucide-react'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { fileUrl } from '@/lib/api'
import { fmtSize, fmtTime } from '@/lib/format'
import { plainText } from '@/lib/plain-text'
import { t, tp } from '@/lib/t'
import type { ForwardItem } from '@/lib/types'
import { cn } from '@/lib/utils'

/** v1.5.0: a forwarded chat history inside a message. Shows the source group and the first lines; opens the whole history. */
export function ForwardCard({ from, items, dark }: { from: string; items: ForwardItem[]; dark?: boolean }) {
  const [open, setOpen] = useState(false)
  const title = t('来自「{name}」的聊天记录', { name: from || t('另一个群') })
  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className={cn(
          'flex w-72 max-w-full flex-col gap-1 rounded-card border px-3 py-2 text-left transition-colors',
          dark ? 'border-primary-foreground/25 hover:bg-primary-foreground/10' : 'border-border bg-card hover:bg-accent',
        )}
      >
        <span className="flex items-center gap-1.5 text-[13px] font-medium">
          <MessagesSquare className="size-3.5 shrink-0 opacity-70" />
          <span className="truncate">{title}</span>
        </span>
        {items.slice(0, 3).map((it, i) => (
          <span key={i} className={cn('truncate text-[12px]', dark ? 'text-primary-foreground/75' : 'text-muted-foreground')}>
            {(it.author?.name || t('系统')) + t('：') + (plainText(it.text) || (it.files?.length ? t('[附件]') : ''))}
          </span>
        ))}
        <span className={cn('text-[11.5px]', dark ? 'text-primary-foreground/60' : 'text-muted-foreground')}>{tp('共 {n} 条', items.length)}</span>
      </button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-h-[80vh] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{t('转发时的内容，原群里之后的改动不会同步过来。')}</DialogDescription>
          </DialogHeader>
          <ol className="flex flex-col gap-3">
            {items.map((it, i) => (
              <li key={i} className="flex flex-col gap-0.5">
                <span className="text-[12px] text-muted-foreground">
                  <span className="font-medium text-foreground">{it.author?.name || t('系统')}</span>
                  {it.author?.kind === 'agent' ? ' · agent' : ''} · <span className="tabular-nums">{fmtTime(it.createdAt)}</span>
                </span>
                {it.text && <p className="text-[14px] break-words whitespace-pre-wrap">{it.text}</p>}
                {it.files?.map((f) => (
                  <a key={f.id} href={fileUrl(f.id)} download={f.name} className="text-[13px] text-brand hover:underline">
                    {f.name} · {fmtSize(f.size)}
                  </a>
                ))}
              </li>
            ))}
          </ol>
        </DialogContent>
      </Dialog>
    </>
  )
}
