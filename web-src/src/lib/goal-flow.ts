import { isHeld, latestExecution, staleCheck, type Goal, type GoalSource, type GoalUpdate } from './goal-lines.ts'
import { parseProgress } from './progress-tags.ts'

type Stage = { kind: 'completed' | 'current' | 'next'; body: string; update?: GoalUpdate }
type Issue = { kind: 'blocked' | 'frozen' | 'rejected' | 'concern'; text: string; who: string; at: number }

function excerpt(s: string, limit = 54) {
  const chars = Array.from(s.trim())
  if (chars.length <= limit) return chars.join('')
  const take = chars.slice(0, limit).join('')
  const cut = Math.max(...['。', '，', '；', '; ', ', ', '. '].map(p => take.lastIndexOf(p))) // i18n-ignore: punctuation in source reports
  return (cut >= limit / 2 ? take.slice(0, cut) : take).trimEnd() + '…'
}

// An unstructured report is evidence, never a plan. Only interpret existing
// explicit progress tags. Do not infer phases or approval from wording, dates,
// numbers, older reports or the task's approval risk classification.
function legacyReport(progress: string) {
  const marked = progress.split(/(?:[。；;]|\.\s+)\s*(?=【|\[)/u).at(-1) ?? progress
  const parsed = parseProgress(marked)
  if (parsed.health === 'risk' || parsed.health === 'blocked') {
    // An unfamiliar prefix before a colon can be the subject of the risk.
    const text = !parsed.action && parsed.label ? marked.slice(marked.indexOf(parsed.label)) : parsed.text
    const concern = text.split(/[；;]/u, 1)[0].trim()
    return { quote: parsed.action ? parsed.label : '', concern: excerpt(concern, 80), blocked: parsed.health === 'blocked' }
  }
  return { quote: excerpt(progress), concern: '' }
}

// Keep measurements and estimates in the short excerpt. The original
// report with message references and job IDs stays in task details.
export function executionText(u: GoalUpdate) {
  const clean = u.text.replace(/^#\d+\s+/, '').replace(/\bj_[a-z0-9]{16}\b/g, '').trim()
  const parsed = parseProgress(clean)
  const summary = parsed.health === 'ok' ? clean.replace(/^(?:【正常】|\[On track\])\s*★?\s*/i, '') : clean // i18n-ignore: report tags
  const text = parsed.action && parsed.text && parsed.health !== 'blocked' && parsed.health !== 'risk' ? parsed.text : summary
  // Only the old reason belongs next to the recovery, never the stale fallback plan.
  if (u.kind === 'resumed') return excerpt(text.split(/[。；;]/u, 1)[0] || u.text, 36)
  const sentence = text.match(/^.{32,76}?[。!?！？]/u)?.[0]
  return sentence || excerpt(text || u.text, 78)
}

export function progressPath(g: Goal) {
  const stages: Stage[] = []
  const closed = g.status === 'done' || isHeld(g)
  const latest = latestExecution(g)
  const flow = !closed && !latest && !g.progressOutdated ? g.flow : undefined
  const report = !isHeld(g) && !latest && !g.progressOutdated && g.progress ? g.progress : ''
  const legacy = !closed && !flow?.concern ? legacyReport(latest?.kind === 'progress' ? latest.text : report) : undefined
  if (latest) {
    if (g.milestone) stages.push({ kind: 'completed', body: executionText(g.milestone), update: g.milestone })
    stages.push({ kind: 'current', body: executionText(latest), update: latest })
  } else if (flow) {
    if (flow.completed) stages.push({ kind: 'completed', body: flow.completed })
    stages.push({ kind: 'current', body: flow.current })
    if (flow.next) stages.push({ kind: 'next', body: flow.next })
  }
  let issue: Issue | undefined
  const n = !closed ? g.notice : undefined
  const concern = flow?.concern || legacy?.concern
  if (n && (n.kind === 'blocked' || n.kind === 'frozen' || n.kind === 'rejected')) {
    issue = { kind: n.kind, text: n.taskId === g.id && n.text === g.title ? concern || '' : n.text, who: n.who, at: n.at }
  } else if (concern) {
    issue = { kind: legacy?.blocked ? 'blocked' : 'concern', text: concern, who: latest?.who ?? g.who, at: latest?.at ?? g.progressAt }
  }
  const outdated = staleCheck(g)
  return {
    stages, issue, excerpt: closed ? excerpt(report) : flow ? '' : legacy?.quote ?? '',
    staleCheck: outdated, check: closed || outdated ? '' : g.checkpoint, delivery: n?.kind === 'delivered' && n.taskId === g.id,
  }
}

export type Branch = { source: GoalSource; children: Branch[]; more: boolean }

// Bound the rendered tree to two levels below the focus and four leaves.
// Every collapsed fork can become the focus, even in a very long chain.
export function taskBranches(g: Goal, focus = g.id, page = 0) {
  const byParent = new Map<string, GoalSource[]>()
  const byId = new Map<string, GoalSource>([[g.id, g]])
  for (const s of g.sources ?? []) {
    if (!s.parentTaskId || byId.has(s.id)) continue
    byId.set(s.id, s)
    const list = byParent.get(s.parentTaskId) ?? []
    list.push(s)
    byParent.set(s.parentTaskId, list)
  }
  let active = byId.get(focus) ?? g
  const seen = new Set<string>()
  for (let s: GoalSource | undefined = active; s?.id !== g.id; s = byId.get(s.parentTaskId!)) {
    if (!s?.parentTaskId || seen.has(s.id)) {
      active = g
      break
    }
    seen.add(s.id)
  }
  const siblings = byParent.get(active.id) ?? []
  const pages = Math.max(1, Math.ceil(siblings.length / 4))
  const index = Math.min(Math.max(0, page), pages - 1)
  const visible = siblings.slice(index * 4, index * 4 + 4)
  const expand = visible.reduce((n, s) => n + (byParent.get(s.id)?.length || 1), 0) <= 4
  const leaf = (source: GoalSource): Branch => ({ source, more: byParent.has(source.id), children: [] })
  const children = visible.map(source => expand
    ? { source, more: false, children: (byParent.get(source.id) ?? []).map(leaf) }
    : leaf(source))
  const root: Branch = { source: active, more: false, children }
  return { root, parent: byId.get(active.parentTaskId ?? ''), pages, index }
}
