import type { Decision } from './types'

type Request = Pick<Decision, 'question' | 'options' | 'changes' | 'taskApproval' | 'taskId'>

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

export function decisionBrief(d: Request) {
  const fixed = d.taskApproval === 'pending' || !!d.changes?.length
  const choices = d.options.map(choice)
  const prefix = taskPrefix(d)
  const source = prefix ? d.question.slice(prefix[0].length) : d.question
  const lines = source.trim().split(/\r?\n/).map(line => line.trim()).filter(Boolean)
  const first = lines.shift() || d.question
  const title = first.match(/^.*?(?:[？。！]|[?!](?=\s|$))/)?.[0] || first
  const rest = first.slice(title.length).trim()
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
  return { title, task: prefix?.[2], context: context.join('\n'), risk: risks.join('\n'), advice: advice.join('\n'), choices }
}
