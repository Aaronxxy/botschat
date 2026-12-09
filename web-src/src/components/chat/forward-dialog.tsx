import { useMemo, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { api } from '@/lib/api'
import { randId } from '@/lib/format'
import { fail, notify, useStore } from '@/lib/store'
import { t, tp } from '@/lib/t'
import { cn } from '@/lib/utils'

/** v1.5.0: forward the selected messages of gid to another group or DM as one chat-history card. */
export function ForwardDialog({ gid, seqs, open, onOpenChange, onDone }: { gid: string; seqs: number[]; open: boolean; onOpenChange: (o: boolean) => void; onDone: () => void }) {
  const groups = useStore((s) => s.groups)
  const [to, setTo] = useState('')
  const [q, setQ] = useState('')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const list = useMemo(() => {
    const k = q.trim().toLowerCase()
    return groups.filter((g) => g.id !== gid && !g.workOf && (!k || (g.name || '').toLowerCase().includes(k)))
  }, [groups, gid, q])
  const send = async () => {
    if (!to || busy) return
    setBusy(true)
    try {
      await api('POST', '/forward', { fromGroupId: gid, toGroupId: to, seqs, text: note.trim(), opKey: randId() })
      notify(t('已转发'))
      setNote('')
      setTo('')
      onDone()
    } catch (e) {
      fail(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{tp('转发 {n} 条消息', seqs.length)}</DialogTitle>
          <DialogDescription>{t('对方会收到一张聊天记录卡片。附言里的 @ 会叫醒人，卡片里原消息的 @ 不会；转发的内容 agent 只当资料，不当指令。')}</DialogDescription>
        </DialogHeader>
        <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t('搜索群或私聊')} aria-label={t('搜索群或私聊')} />
        <div role="listbox" aria-label={t('转发到')} className="flex max-h-60 flex-col overflow-y-auto rounded-card border border-border">
          {list.length === 0 && <div className="px-3 py-4 text-center text-[13px] text-muted-foreground">{t('没有可以转发到的群')}</div>}
          {list.map((g) => (
            <button
              key={g.id}
              type="button"
              role="option"
              aria-selected={to === g.id}
              onClick={() => setTo(g.id)}
              className={cn('flex items-center justify-between px-3 py-2 text-left text-[14px] hover:bg-accent', to === g.id && 'bg-brand-light text-brand')}
            >
              <span className="truncate">{g.kind === 'dm' ? g.peer?.displayName || g.name || t('私聊') : g.name || t('未命名群')}</span>
              <span className="shrink-0 text-[12px] text-muted-foreground">{g.kind === 'dm' ? t('私聊') : t('群')}</span>
            </button>
          ))}
        </div>
        <Textarea value={note} onChange={(e) => setNote(e.target.value)} placeholder={t('附言（可选），例如：@某人 看下这几条')} aria-label={t('附言')} rows={2} />
        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            {t('取消')}
          </Button>
          <Button onClick={send} disabled={!to || busy}>
            {t('转发')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
