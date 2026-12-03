import { useEffect, useState } from 'react'
import { Play, Plus, Trash2, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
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

interface Schedule {
  id: string
  groupId: string
  groupName: string
  name: string
  prompt: string
  at: string | null
  everyMin: number | null
  enabled: boolean
  nextAt: number
  lastAt: number | null
  /** v0.9.0: the model this schedule's firing runs on ('' = the agent's own). */
  model?: string
}

const OWN_MODEL = '__own'

interface Preset {
  name: string
  at?: string
  every?: number
  prompt: string
  /** Where it runs: '' = the bot's workspace or the owner DM, 'owner-dm' = always the owner DM. */
  place?: string
}

// v0.9.0: the CEO's two routines. The report reads the team through team_report, not the chat.
const PRESETS: Preset[] = [
  {
    name: '每日汇报',
    at: '21:00',
    place: 'owner-dm',
    prompt:
      '给 owner 写今天的日报。先用 team_report 看你和下属今天的运行、token 和任务（不要去翻群聊），再按这个格式回复，每部分最多 5 条：\n1. 今天完成了什么（写结果，不写过程）\n2. 主线进展到哪一步，离目标还差什么\n3. 卡住的事和原因，需要谁做什么\n4. 明天的计划，各条线分给谁\n5. 需要 owner 拍板的事（没有就写「无」）\n最后一行写今天全队用了多少 token。',
  },
  {
    name: '主线检查',
    every: 120,
    prompt:
      '检查主线进度。用 team_report（hours 填 2）看最近 2 小时各条线的任务：有卡住的，用 delegate 或在工作区给对应主管一句明确的指示；方向偏了就纠正；没有需要你决定的事就输出 [SILENT]。不要过问技术细节，细节交给主管验收。',
  },
]

const TIDY: Preset = {
  name: '整理记忆',
  at: '02:00',
  prompt:
    '整理你的长期记忆：用 memory_list 看一遍全部记忆，把过时的、重复的、记错的用 memory_forget 删掉；几条说同一件事的，合并成一条新的（memory_write）再删掉旧的；今天新学到的偏好和约定补记下来。做完只回复一句：删了几条、合并了几条、新记了几条。',
}

/** Recurring tasks the owner sets for the agent (v0.8.2): daily at HH:MM or every N minutes. */
function Schedules({ a }: { a: Agent }) {
  // Where it can run: its owner DM, its groups and workspaces (from the server, v0.8.5).
  const places = a.scheduleGroups ?? [{ id: 'owner-dm', name: '和 owner 的私聊', kind: 'dm' as const }]
  const [list, setList] = useState<Schedule[] | null>(null)
  const [draft, setDraft] = useState<{ name: string; prompt: string; mode: 'at' | 'every'; at: string; every: number; groupId: string; model: string } | null>(null)
  const models = a.models ?? []
  const load = () => api<{ schedules: Schedule[] }>('GET', `/agents/${a.id}/schedules`).then((r) => setList(r.schedules ?? []), () => setList([]))
  useEffect(() => {
    load()
  }, [a.id])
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
  const startNew = (preset?: Preset) =>
    setDraft({
      name: preset?.name ?? '',
      prompt: preset?.prompt ?? '',
      mode: preset?.every ? 'every' : 'at',
      at: preset?.at ?? '09:00',
      every: preset?.every ?? 60,
      groupId: preset?.place || a.workspaceId || 'owner-dm',
      model: '',
    })
  const save = async () => {
    if (!draft) return
    const body = { name: draft.name, prompt: draft.prompt, groupId: draft.groupId, model: draft.model, ...(draft.mode === 'at' ? { at: draft.at } : { everyMin: draft.every }) }
    if (await run(() => api('POST', `/agents/${a.id}/schedules`, body), '已添加定时任务')) setDraft(null)
  }
  const when = (x: Schedule) => (x.at ? `每天 ${x.at}` : `每 ${x.everyMin! >= 60 ? `${x.everyMin! / 60} 小时` : `${x.everyMin} 分钟`}`)
  return (
    <Block label="定时任务" hint="到点时在选定的地方给它发一条任务并叫醒它，相当于你亲自派活。最短间隔 30 分钟。每个 agent 默认都有「整理记忆」（每天 02:00，在和你的私聊里，只整理 pichat 群里发生的事；那天没干活就跳过，不花 token），不需要可以暂停或删掉。">
      {list && list.length > 0 && (
        <ul className="flex flex-col gap-1.5">
          {list.map((x) => (
            <li key={x.id} className="flex flex-col gap-1 rounded-control border border-border bg-background px-2.5 py-1.5 text-[13px]">
              <div className="flex items-center gap-2">
                <span className="font-medium text-foreground">{x.name}</span>
                <span className="text-muted-foreground">
                  {when(x)} · 在「{x.groupName}」{x.model ? ` · 用 ${x.model.replace('::', ' · ')}` : ''}
                </span>
                <span className="ml-auto flex items-center gap-1">
                  <Button size="icon-sm" variant="ghost" aria-label={`现在运行 ${x.name}`} title="现在运行一次" onClick={() => run(() => api('POST', `/schedules/${x.id}/run`), '已发出，agent 马上会被叫醒')}>
                    <Play />
                  </Button>
                  <Switch checked={x.enabled} onCheckedChange={(on) => run(() => api('PATCH', `/schedules/${x.id}`, { enabled: on }), on ? '已开启' : '已暂停')} aria-label={`开启 ${x.name}`} />
                  <Button size="icon-sm" variant="ghost" aria-label={`删除 ${x.name}`} onClick={() => run(() => api('DELETE', `/schedules/${x.id}`), '已删除')}>
                    <Trash2 />
                  </Button>
                </span>
              </div>
              <p className="line-clamp-2 text-[12px] text-muted-foreground">{x.prompt}</p>
              <p className="text-[11.5px] text-muted-foreground">
                {x.enabled ? `下次 ${fmtTime(x.nextAt)}` : '已暂停'}
                {x.lastAt ? ` · 上次 ${fmtTime(x.lastAt)}` : ''}
              </p>
            </li>
          ))}
        </ul>
      )}
      {!draft ? (
        <div className="flex flex-wrap gap-1.5">
          <Button size="sm" variant="outline" className="h-7" onClick={() => startNew()}>
            <Plus />
            添加定时任务
          </Button>
          {PRESETS.filter((p) => !list?.some((x) => x.name === p.name)).map((p) => (
            <Button key={p.name} size="sm" variant="ghost" className="h-7" onClick={() => startNew(p)}>
              {p.name}
            </Button>
          ))}
          {!list?.some((x) => x.name === TIDY.name) && (
            <Button size="sm" variant="ghost" className="h-7" onClick={() => startNew(TIDY)}>
              每晚整理记忆
            </Button>
          )}
        </div>
      ) : (
        <div className="flex flex-col gap-2 rounded-control border border-border bg-background p-2.5 animate-fade-in">
          <input
            value={draft.name}
            onChange={(e) => setDraft({ ...draft, name: e.target.value })}
            maxLength={40}
            placeholder="名字，例如 整理记忆、早盘检查"
            aria-label="定时任务名字"
            className="h-8 rounded-control border border-input bg-card px-2.5 text-[13px] outline-none focus-visible:border-ring"
          />
          <Textarea rows={3} maxLength={2000} value={draft.prompt} onChange={(e) => setDraft({ ...draft, prompt: e.target.value })} placeholder="到点时要它做什么，写清楚要求和怎么汇报" className="bg-card text-[13px]" />
          <div className="flex flex-wrap items-center gap-2 text-[13px]">
            <Select value={draft.mode} onValueChange={(v) => setDraft({ ...draft, mode: v as 'at' | 'every' })}>
              <SelectTrigger className="h-8 w-28" aria-label="频率">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="at">每天</SelectItem>
                <SelectItem value="every">每隔</SelectItem>
              </SelectContent>
            </Select>
            {draft.mode === 'at' ? (
              <input type="time" value={draft.at} onChange={(e) => setDraft({ ...draft, at: e.target.value })} aria-label="时间" className="h-8 rounded-control border border-input bg-card px-2 text-[13px]" />
            ) : (
              <Select value={String(draft.every)} onValueChange={(v) => setDraft({ ...draft, every: Number(v) })}>
                <SelectTrigger className="h-8 w-28" aria-label="间隔">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {[30, 60, 120, 240, 360, 720].map((m) => (
                    <SelectItem key={m} value={String(m)}>
                      {m < 60 ? `${m} 分钟` : `${m / 60} 小时`}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
            <span className="text-muted-foreground">在</span>
            <Select value={draft.groupId} onValueChange={(v) => setDraft({ ...draft, groupId: v })}>
              <SelectTrigger className="h-8 w-44" aria-label="在哪个群">
                <SelectValue placeholder="选一个群" />
              </SelectTrigger>
              <SelectContent>
                {places.map((g) => (
                  <SelectItem key={g.id} value={g.id}>
                    {g.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          {models.length > 0 && (
            <div className="flex flex-wrap items-center gap-2 text-[13px]">
              <span className="text-muted-foreground">用</span>
              <Select value={draft.model || OWN_MODEL} onValueChange={(v) => setDraft({ ...draft, model: v === OWN_MODEL ? '' : v })}>
                <SelectTrigger className="h-8 w-72 font-mono text-[12.5px]" aria-label="这个定时任务用的模型">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="max-h-80">
                  <SelectItem value={OWN_MODEL} className="font-sans">
                    agent 自己的模型
                  </SelectItem>
                  {models.map((m) => (
                    <SelectItem key={m} value={m} className="font-mono text-[12.5px]">
                      {m.replace('::', ' · ')}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <span className="text-[11.5px] text-muted-foreground">只用于这个定时任务，比如平时用便宜的模型，早上定计划时用 opus。</span>
            </div>
          )}
          <p className="text-[11.5px] text-muted-foreground">任务消息和它的回复都会出现在选的地方。只在工作区干活、不在群里的手下，选「和 owner 的私聊」。整理记忆这类后台活也建议放在私聊或工作区。</p>
          <div className="flex gap-1.5">
            <Button size="sm" onClick={save} disabled={!draft.name.trim() || !draft.prompt.trim() || !draft.groupId}>
              保存
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setDraft(null)}>
              取消
            </Button>
          </div>
        </div>
      )}
    </Block>
  )
}

/** v0.7.0: soul, memories and helpers in the agent card. */
export function BotSettings({ a, onSaveSoul }: { a: Agent; onSaveSoul: (soul: string) => Promise<boolean> }) {
  return (
    <>
      <SoulEditor a={a} onSave={onSaveSoul} />
      <Memories a={a} />
      <Schedules a={a} />
      <Helpers a={a} />
    </>
  )
}
