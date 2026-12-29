import type { Decision } from './types'

type Request = Pick<Decision, 'question' | 'options' | 'changes' | 'taskApproval' | 'taskId' | 'brief' | 'scope'>

// Presentation only. Keep the original option indices, never infer a system
// approval or a recommendation from free text, and preserve the full source.
function choice(text: string) {
  const parts = /^([^:：\n]{1,18})(?:：\s*|:\s+)(.+)$/.exec(text)
  return { title: parts?.[1].trim() || text, detail: parts?.[2] ?? '', explanation: '' }
}

// Only join an explanation to a unique, explicitly named option. The two
// approval types with server-defined buttons have a guaranteed order.
function attachExplanation(line: string, choices: ReturnType<typeof choice>[], fixed: boolean) {
  const match = /^(批准|不批准|同意|不同意|approve|decline|if approved|if declined)(后|或未回复)?[：:,，]\s*(.+)$/i.exec(line)
  if (!match) return false
  const approve = /^(批准|同意|approve|if approved)$/i.test(match[1])
  const label = match[1].toLowerCase().replace(/^if (approve|decline)d$/, '$1')
  const targets = fixed ? [choices[approve ? 0 : 1]] : choices.filter(c => c.title.toLowerCase() === label)
  const target = targets[0]
  if (targets.length !== 1 || !target || target.explanation) return false
  // Keep the qualification when the outcome also covers no response.
  const effect = match[2]?.startsWith('或') ? line : match[3] // i18n-ignore: input syntax
  if (target.detail !== effect) target.explanation = effect
  return true
}

// createDecision puts the task reference before the actual question. Only
// separate it when it matches the server's pending approval and task ID.
function taskPrefix(d: Request) {
  if (d.taskApproval !== 'pending' || !d.taskId) return
  const match = /^高风险任务 (\S+?)「([^」\n]+)」申请批准。/.exec(d.question)
    ?? /^Approval requested for high-risk task (\S+) “([^”\n]+)”\. /.exec(d.question)
  if (match && match[1] === d.taskId) return match
}

const caution = /可能|未确认|还不知道|尚不清楚|无法确认|\b(?:risk|might|could|unknown|unverified)\b/i

// Some older requests start with a long history and end with one
// explicit request. Keep the wording intact and leave conditional or
// quoted statements where they were. Never invent a shorter question.
function lead(line: string, legacy: boolean) {
  const first = line.match(/^.*?(?:[？。！]|[?!](?=\s|$))/)?.[0] || line
  if (legacy && first.length > 72 && !/[？?]/.test(first)) {
    const ask = /[。！；，]\s*(请[你您]?(?:单点|单独|明确)?(?:确认|选择|决定|选定)[^。！？“”「」]{2,96}[。！？]?)$/.exec(line)
    if (ask && !/请[你您]?(?:单点|单独|明确)?(?:确认|选择|决定|选定)/.test(line.slice(0, ask.index))) {
      const before = line.slice(0, ask.index + 1)
      const clause = before.split(/[。！；]/).at(-1) ?? ''
      if (!/(?:如果|若|除非|仅当|只有|待.*后|先.*再|条件|例如|[“「])/.test(clause))
        return { title: ask[1], rest: before.replace(/，$/, '。') } // i18n-ignore: original Chinese sentence punctuation
    }
  }
  return { title: first, rest: line.slice(first.length).trim() }
}

export function decisionBrief(d: Request) {
  const fixed = d.taskApproval === 'pending' || !!d.changes?.length
  const choices = d.options.map(choice)
  const prefix = !d.scope && taskPrefix(d)
  const source = d.scope?.question ?? (prefix ? d.question.slice(prefix[0].length) : d.question)
  const lines = source.trim().split(/\r?\n/).map(line => line.trim()).filter(Boolean)
  const first = lines.shift() || d.question
  const { title, rest } = lead(first, !d.brief && !d.scope)
  if (rest) lines.unshift(rest)
  const context: string[] = [], risks: string[] = [], advice: string[] = []
  for (const line of lines) {
    if (attachExplanation(line, choices, fixed)) continue
    if (fixed && /^(业务目标 |交付 #|Business goal |Delivery #)/.test(line)) {
      context.push(line)
      continue
    }
    const risk = /^(?:主要风险|最大风险|风险和影响|风险|risks?|main risk)[：:]\s*(.+)$/i.exec(line)
    const tip = /^(?:建议|我的建议|推荐|recommendation|advice)[：:]\s*(.+)$/i.exec(line)
    if (risk) risks.push(risk[1])
    else if (tip) advice.push(tip[1])
    else {
      // Earlier requests often put everything in one paragraph.
      const background: string[] = []
      for (const part of line.split(/(?<=[。！？])|(?<=[.!?])\s+/)) {
        const sentence = part.trim()
        if (!sentence) continue
        const suggested = /^(?:我?建议(?!书)|I recommend\s+|I suggest\s+)(.+)$/i.exec(sentence)
        if (suggested) advice.push(suggested[1])
        else if (caution.test(sentence)) risks.push(sentence)
        else background.push(sentence)
      }
      if (background.length) context.push(background.join(/[\u3400-\u9fff]/.test(line) ? '' : ' '))
    }
  }
  const extra = d.brief
  // Keep negatives and qualifications. Remove only a redundant field
  // heading or introductory “I recommend” under the same card heading.
  const risk = extra?.risk?.replace(/^(?:风险(?:和限制)?|risks?)\s*[：:]\s*(?=\S)/i, '')
  const suggestion = extra?.recommendation?.replace(/^(?:我?建议(?!书)(?:和理由)?[：:]?\s*|(?:recommendation\s*:|I recommend\b)\s*)(?=\S)/i, '')
  if (risk && !risks.includes(risk)) risks.push(risk)
  if (suggestion && !advice.includes(suggestion)) advice.push(suggestion)
  // Only server-defined actions have a known order. A custom first option
  // may mean "no", and prefix matching must never stand in for a click.
  if (fixed && extra) {
    for (const [i, text] of [extra.impact, extra.alternative].entries()) {
      const c = choices[i]
      if (c && text && text !== c.explanation && text !== c.detail)
        c.explanation = [c.explanation, text].filter(Boolean).join('\n')
    }
  }
  return { title, task: d.scope?.title ?? (prefix ? prefix[2] : undefined), context: context.join('\n'), risk: risks.join('\n'), advice: advice.join('\n'), choices }
}
