export type Health = 'ok' | 'risk' | 'blocked'
export type ActionKind = 'start' | 'submit' | 'fix' | 'review' | 'test' | 'approve' | 'merge' | 'blocked' | 'done'

export interface Progress {
  /** 【正常】/【有风险】/【卡住】 or [On track]/[At risk]/[Blocked]; null when there is no tag. */
  health: Health | null
  milestone: boolean
  goalChange: boolean
  /** Normalised action, or null when the text has no action from the vocabulary. */
  action: ActionKind | null
  /** The action word as written ('' when there is none). */
  label: string
  /** What is left: the text after "action:" , or the whole line without its tags. */
  text: string
}

const HEALTH_TAGS: [string, Health][] = [
  ['【正常】', 'ok'], // i18n-ignore: matched input
  ['【完成】', 'ok'], // i18n-ignore: matched input (a finished step; read as done below)
  ['【有风险】', 'risk'], // i18n-ignore: matched input
  ['【卡住】', 'blocked'], // i18n-ignore: matched input
  ['[On track]', 'ok'],
  ['[At risk]', 'risk'],
  ['[Blocked]', 'blocked'],
  ['[Done]', 'ok'],
]
const DONE_TAGS = ['【完成】', '[done]'] // i18n-ignore: matched input

const ACTION_WORDS: Record<string, ActionKind> = {
  开工: 'start', // i18n-ignore: accepted input
  提交: 'submit', // i18n-ignore: accepted input
  修复: 'fix', // i18n-ignore: accepted input
  审核: 'review', // i18n-ignore: accepted input
  审计: 'review', // i18n-ignore: accepted input
  测试: 'test', // i18n-ignore: accepted input
  审批: 'approve', // i18n-ignore: accepted input
  合入: 'merge', // i18n-ignore: accepted input
  卡住: 'blocked', // i18n-ignore: accepted input
  完成: 'done', // i18n-ignore: accepted input
  start: 'start',
  started: 'start',
  submit: 'submit',
  submitted: 'submit',
  fix: 'fix',
  fixed: 'fix',
  review: 'review',
  reviewed: 'review',
  audit: 'review',
  test: 'test',
  tested: 'test',
  approve: 'approve',
  approved: 'approve',
  merge: 'merge',
  merged: 'merge',
  block: 'blocked',
  blocked: 'blocked',
  done: 'done',
  finish: 'done',
  finished: 'done',
  complete: 'done',
  completed: 'done',
}

/** The action of a progress line: "submit: …", "提交：…". */
export function parseAction(s: string): { action: ActionKind | null; label: string; text: string } {
  const m = s.match(/^([^\s:：]{1,12})\s*[:：]\s*([\s\S]*)$/)
  // "14:40 …" or "20:01:17 …" starts with a clock time, not an action word.
  if (!m || /^[\d０-９]{1,2}$/.test(m[1])) return { action: null, label: '', text: s }
  const key = m[1].toLowerCase()
  return { action: ACTION_WORDS[key] ?? ACTION_WORDS[m[1]] ?? null, label: m[1], text: m[2].trim() }
}

/**
 * One progress line: optional health tag, optional ★ (milestone) or ◆ (goal changed), then
 * "action: text". Everything the convention does not recognise is kept in text, untranslated.
 */
export function parseProgress(input: string): Progress {
  let s = String(input ?? '').trim()
  const out: Progress = { health: null, milestone: false, goalChange: false, action: null, label: '', text: s }
  let doneTag = false
  // Tags may come in any order, at the front only.
  for (let i = 0; i < 4; i++) {
    const tag = HEALTH_TAGS.find(([t]) => s.toLowerCase().startsWith(t.toLowerCase()))
    if (tag) {
      out.health ??= tag[1]
      if (DONE_TAGS.includes(tag[0].toLowerCase())) doneTag = true
      s = s.slice(tag[0].length).trim()
      continue
    }
    if (s.startsWith('★')) {
      out.milestone = true
      s = s.slice(1).trim()
      continue
    }
    if (s.startsWith('◆')) {
      out.goalChange = true
      s = s.slice(1).trim()
      continue
    }
    break
  }
  const a = parseAction(s)
  out.action = a.action ?? (doneTag ? 'done' : null)
  out.label = a.label
  out.text = a.text
  return out
}
