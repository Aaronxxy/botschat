import { useEffect, useState } from 'react'
import { Plus, Trash2, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Textarea } from '@/components/ui/textarea'
import { api } from '@/lib/api'
import { fmtTime } from '@/lib/format'
import { navigate } from '@/lib/router'
import { fail, loadAgents, notify, useStore } from '@/lib/store'
import type { Agent } from '@/lib/types'

interface Memory {
  id: string
  content: string
  source: 'agent' | 'owner'
  updatedAt: number
}

function Block({ label, hint, children }: { label: string; hint?: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-2">
      <div className="text-[13px] font-medium text-foreground">{label}</div>
      {children}
      {hint && <p className="text-[12px] text-muted-foreground">{hint}</p>}
    </div>
  )
}

/** The bot's soul: persona text that goes into every prompt (v0.7.0). */
function SoulEditor({ a, onSave }: { a: Agent; onSave: (soul: string) => Promise<boolean> }) {
  const [soul, setSoul] = useState(a.soul || '')
  const [busy, setBusy] = useState(false)
  useEffect(() => setSoul(a.soul || ''), [a.soul])
  const dirty = soul !== (a.soul || '')
  return (
    <Block label="灵魂（角色设定）" hint="它是谁、负责什么、怎么做事、说话风格。每次运行都放进提示词，换机器、重置会话也不变。">
      <div className="relative">
        <Textarea
          rows={4}
          maxLength={4000}
          value={soul}
          onChange={(e) => setSoul(e.target.value)}
          placeholder="例如：你是 stock 项目的研究主管。先想清楚再派活，派给手下的活要写明验收标准；群里只汇报结论，不刷过程。"
          className="bg-background pb-6"
        />
        <span className="pointer-events-none absolute right-2.5 bottom-1.5 font-mono text-[11px] text-muted-foreground tabular-nums">{soul.length}/4000</span>
      </div>
      {dirty && (
        <div className="flex gap-2 animate-fade-in">
          <Button
            size="sm"
            disabled={busy}
            onClick={async () => {
              setBusy(true)
              await onSave(soul)
              setBusy(false)
            }}
          >
            保存灵魂
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setSoul(a.soul || '')}>
            还原
          </Button>
        </div>
      )}
    </Block>
  )
}

/** Long-term memories kept on the server: the bot writes them with memory_write, the owner can edit. */
function Memories({ a }: { a: Agent }) {
  const [list, setList] = useState<Memory[] | null>(null)
  const [draft, setDraft] = useState('')
  const [editing, setEditing] = useState<{ id: string; text: string } | null>(null)
  const load = () =>
    api<{ memories: Memory[] }>('GET', `/agents/${a.id}/memories`).then(
      (r) => setList(r.memories ?? []),
      () => setList([]),
    )
  useEffect(() => {
    load()
  }, [a.id])
  const run = async (f: () => Promise<unknown>, ok: string) => {
    try {
      await f()
      notify(ok)
      await load()
    } catch (e) {
      fail(e)
    }
  }
  return (
    <Block label={`长期记忆${list ? `（${list.length}）` : ''}`} hint="agent 用 memory_write 记下以后用得上的事，最近 50 条每次运行都会放进提示词。你可以在这里加、改、删。">
      {list && list.length > 0 && (
        <ul className="flex max-h-72 flex-col gap-1 overflow-y-auto rounded-control border border-border bg-background p-1.5">
          {list.map((m) => (
            <li key={m.id} className="group/mem flex items-start gap-2 rounded-chip px-1.5 py-1 hover:bg-accent/50">
              {editing?.id === m.id ? (
                <form
                  className="flex flex-1 flex-col gap-1.5"
                  onSubmit={(e) => {
                    e.preventDefault()
                    run(() => api('PATCH', `/memories/${m.id}`, { content: editing.text }), '已修改').then(() => setEditing(null))
                  }}
                >
                  <Textarea rows={2} maxLength={1000} value={editing.text} onChange={(e) => setEditing({ id: m.id, text: e.target.value })} className="bg-card text-[12.5px]" />
                  <div className="flex gap-1.5">
                    <Button type="submit" size="sm" disabled={!editing.text.trim()}>
                      保存
                    </Button>
                    <Button type="button" size="sm" variant="ghost" onClick={() => setEditing(null)}>
                      取消
                    </Button>
                  </div>
                </form>
              ) : (
                <>
                  <button type="button" onClick={() => setEditing({ id: m.id, text: m.content })} className="min-w-0 flex-1 text-left text-[12.5px] whitespace-pre-wrap text-body" title="点一下修改">
                    {m.content}
                    <span className="ml-1.5 text-[11px] text-muted-foreground">
                      {m.source === 'owner' ? '你写的' : 'agent 记的'} · {fmtTime(m.updatedAt)}
                    </span>
                  </button>
                  <button
                    type="button"
                    aria-label="删除这条记忆"
                    onClick={() => run(() => api('DELETE', `/memories/${m.id}`), '已删除')}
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
      {list && list.length === 0 && <p className="text-[12.5px] text-muted-foreground">还没有记忆。</p>}
      <form
        className="flex gap-1.5"
        onSubmit={(e) => {
          e.preventDefault()
          if (draft.trim()) run(() => api('POST', `/agents/${a.id}/memories`, { content: draft.trim() }), '已记下').then(() => setDraft(''))
        }}
      >
        <input
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          maxLength={1000}
          placeholder="替它记一条，例如：julio 喜欢先看结论再看细节"
          aria-label="新记忆"
          className="h-8 min-w-0 flex-1 rounded-control border border-input bg-background px-2.5 text-[13px] outline-none focus-visible:border-ring"
        />
        <Button type="submit" size="sm" variant="outline" className="h-8" disabled={!draft.trim()}>
          <Plus />
          记下
        </Button>
      </form>
    </Block>
  )
}

/** The bot's helpers: the owner's other agents that work in the bot's private workspace (v0.7.0). */
function Helpers({ a }: { a: Agent }) {
  const all = useStore((s) => s.agents) ?? []
  const current = new Set((a.helpers ?? []).map((h) => h.id))
  const [picking, setPicking] = useState(false)
  const [sel, setSel] = useState<Set<string>>(current)
  useEffect(() => setSel(new Set((a.helpers ?? []).map((h) => h.id))), [a.helpers])
  // An agent can't be a helper of its own helper (no cycles).
  const candidates = all.filter((x) => x.id !== a.id && !(x.helpers ?? []).some((h) => h.id === a.id))
  const save = async () => {
    try {
      await api('PUT', `/agents/${a.id}/helpers`, { helperIds: [...sel] })
      notify(sel.size ? '已设置手下' : '已取消全部手下')
      setPicking(false)
      await loadAgents()
    } catch (e) {
      fail(e)
    }
  }
  return (
    <Block
      label="手下"
      hint="设了手下，它就是一个 bot：大活用 delegate 派给手下，手下在 bot 的私下工作区里干活，不进群；bot 验收后只把结论发回群里。"
    >
      <div className="flex flex-wrap items-center gap-1.5">
        {(a.helpers ?? []).map((h) => (
          <span key={h.id} className="inline-flex h-7 items-center rounded-chip bg-accent px-2 text-[12.5px] text-body">
            {h.name}
          </span>
        ))}
        {!a.helpers?.length && !picking && <span className="text-[12.5px] text-muted-foreground">还没有手下</span>}
        {!picking && (
          <Button size="sm" variant="outline" className="h-7" onClick={() => setPicking(true)}>
            {a.helpers?.length ? '修改' : '设置手下'}
          </Button>
        )}
        {a.workspaceId && (
          <Button size="sm" variant="ghost" className="h-7" onClick={() => navigate(`#/g/${a.workspaceId}`)}>
            打开工作区
          </Button>
        )}
      </div>
      {picking && (
        <div className="flex flex-col gap-1.5 rounded-control border border-border bg-background p-2 animate-fade-in">
          {candidates.length === 0 && <p className="text-[12.5px] text-muted-foreground">没有可选的 agent，先接入别的 agent。</p>}
          {candidates.map((x) => (
            <label key={x.id} className="flex items-center gap-2 text-[13px] text-body">
              <Checkbox
                checked={sel.has(x.id)}
                onCheckedChange={(on) =>
                  setSel((s) => {
                    const n = new Set(s)
                    if (on) n.add(x.id)
                    else n.delete(x.id)
                    return n
                  })
                }
              />
              {x.displayName}
              {x.bots?.length ? <span className="text-[11.5px] text-muted-foreground">（已是 {x.bots.map((b) => b.name).join('、')} 的手下）</span> : null}
            </label>
          ))}
          <div className="flex gap-1.5 pt-1">
            <Button size="sm" onClick={save}>
              保存
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setPicking(false)}>
              <X />
              取消
            </Button>
          </div>
        </div>
      )}
      {a.bots?.length ? <p className="text-[12.5px] text-muted-foreground">它是 {a.bots.map((b) => b.name).join('、')} 的手下。</p> : null}
    </Block>
  )
}

/** v0.7.0: soul, memories and helpers in the agent card. */
export function BotSettings({ a, onSaveSoul }: { a: Agent; onSaveSoul: (soul: string) => Promise<boolean> }) {
  return (
    <>
      <SoulEditor a={a} onSave={onSaveSoul} />
      <Memories a={a} />
      <Helpers a={a} />
    </>
  )
}
