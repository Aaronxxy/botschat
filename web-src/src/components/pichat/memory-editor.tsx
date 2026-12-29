import { useEffect, useRef, useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { api } from '@/lib/api'
import { fmtTime } from '@/lib/format'
import { t } from '@/lib/t'
import { fail, notify } from '@/lib/store'

export interface MemoryItem {
  id: string
  content: string
  source: string
  updatedAt: number
}

interface Props {
  endpoint: string
  itemEndpoint: string
  humanLabel: string
  placeholder: string
  emptyText: string
  addText: string
  maxLength: number
}

/** Shared CRUD for agent memory and project memory; the two have different endpoints and copy. */
export function MemoryEditor({ endpoint, itemEndpoint, humanLabel, placeholder, emptyText, addText, maxLength }: Props) {
  const [list, setList] = useState<MemoryItem[] | null>(null)
  const [draft, setDraft] = useState('')
  const [editing, setEditing] = useState<{ id: string; text: string } | null>(null)
  const currentEndpoint = useRef(endpoint)
  currentEndpoint.current = endpoint
  const load = () => {
    const requested = endpoint
    return api<{ memories: MemoryItem[] }>('GET', requested).then(
      (r) => {
        if (currentEndpoint.current === requested) setList(r.memories ?? [])
      },
      () => {
        if (currentEndpoint.current === requested) setList([])
      },
    )
  }
  useEffect(() => {
    setList(null)
    setEditing(null)
    load()
  }, [endpoint])
  const run = async (f: () => Promise<unknown>, ok: string) => {
    try {
      await f()
      notify(ok)
      await load()
      return true
    } catch (e) {
      fail(e)
      return false
    }
  }
  return (
    <>
      {list && list.length > 0 && (
        <ul className="flex max-h-72 flex-col gap-1 overflow-y-auto rounded-control border border-border bg-background p-1.5">
          {list.map((m) => (
            <li key={m.id} className="group/mem flex items-start gap-2 rounded-chip px-1.5 py-1 hover:bg-accent/50">
              {editing?.id === m.id ? (
                <form
                  className="flex flex-1 flex-col gap-1.5"
                  onSubmit={async (e) => {
                    e.preventDefault()
                    if (await run(() => api('PATCH', `${itemEndpoint}/${m.id}`, { content: editing.text }), t('已修改'))) setEditing(null)
                  }}
                >
                  <Textarea rows={2} maxLength={maxLength} value={editing.text} onChange={(e) => setEditing({ id: m.id, text: e.target.value })} className="bg-card text-[12.5px]" />
                  <div className="flex gap-1.5">
                    <Button type="submit" size="sm" disabled={!editing.text.trim()}>
                      {t('保存')}
                    </Button>
                    <Button type="button" size="sm" variant="ghost" onClick={() => setEditing(null)}>
                      {t('取消')}
                    </Button>
                  </div>
                </form>
              ) : (
                <>
                  <button type="button" onClick={() => setEditing({ id: m.id, text: m.content })} className="min-w-0 flex-1 text-left text-[12.5px] whitespace-pre-wrap text-body" title={t('点一下修改')}>
                    {m.content}
                    <span className="ml-1.5 text-[11px] text-muted-foreground">
                      {m.source === 'agent' ? t('agent 记的') : humanLabel} · {fmtTime(m.updatedAt)}
                    </span>
                  </button>
                  <button
                    type="button"
                    aria-label={t('删除这条记忆')}
                    onClick={() => run(() => api('DELETE', `${itemEndpoint}/${m.id}`), t('已删除'))}
                    className="grid size-6 shrink-0 place-items-center rounded-chip text-muted-foreground opacity-0 group-hover/mem:opacity-100 hover:text-destructive focus-visible:opacity-100 pointer-coarse:opacity-100 [&_svg]:size-3.5"
                  >
                    <Trash2 />
                  </button>
                </>
              )}
            </li>
          ))}
        </ul>
      )}
      {list && list.length === 0 && <p className="text-[12.5px] text-muted-foreground">{emptyText}</p>}
      <form
        className="flex gap-1.5"
        onSubmit={async (e) => {
          e.preventDefault()
          if (draft.trim() && await run(() => api('POST', endpoint, { content: draft.trim() }), t('已记下'))) setDraft('')
        }}
      >
        <input
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          maxLength={maxLength}
          placeholder={placeholder}
          aria-label={addText}
          className="h-8 min-w-0 flex-1 rounded-control border border-input bg-background px-2.5 text-[13px] outline-none focus-visible:border-ring"
        />
        <Button type="submit" size="sm" variant="outline" className="h-8" disabled={!draft.trim()}>
          <Plus />
          {addText}
        </Button>
      </form>
    </>
  )
}
