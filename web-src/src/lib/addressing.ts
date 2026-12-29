import type { Group, Member } from './types.ts'

// Removing blank lines must not turn the first indented code example into
// an instruction. Preserve indentation in the body actually sent over HTTP.
export function outgoingText(text: string) {
  const body = text.replace(/^(?:[ \t]*\r?\n)+/, '')
  return /^(?:    | {0,3}\t)/.test(body) ? body.trimEnd() : body.trim()
}

// Mirror addressableText in the server. This is for the preview only.
// A changed recipient set is rejected before a new message is stored.
export function prose(text: string): string {
  let fence = ''
  let inline = 0
  return text
    .replace(/^\[Visualize\] /, '')
    .replace(/^\[Swarm\] /, '')
    .replace(/\r\n?/g, '\n')
    .split('\n')
    .map((line) => {
      const trimmed = line.replace(/^[ \t]+/, '')
      if (fence) {
        if (
          trimmed.startsWith(fence) &&
          !trimmed
            .slice(fence.length)
            .replace(new RegExp('^' + fence[0] + '+'), '')
            .trim()
        )
          fence = ''
        return ''
      }
      if (/^(?:    | {0,3}\t)/.test(line) || trimmed.startsWith('>')) return ''
      const start = /^(`{3,}|~{3,})/.exec(trimmed)
      if (start) {
        fence = start[0]
        inline = 0
        return ''
      }
      if (!trimmed) inline = 0
      const chars = line.split('')
      for (let i = 0; i < chars.length; i++) {
        if (!inline && chars[i] === '\\' && i + 1 < chars.length) {
          if (chars[++i] === '@') chars[i] = ' '
        } else if (chars[i] === '`') {
          let end = i + 1
          while (chars[end] === '`') end++
          if (!inline || inline === end - i) inline = inline ? 0 : end - i
          i = end - 1
        } else if (inline && chars[i] === '@') {
          chars[i] = ' '
        }
      }
      return chars.join('')
    })
    .join('\n')
}

export function recipients(text: string, members: Member[]) {
  const body = prose(text)
  const sorted = members.filter((m) => m.nick).sort((a, b) => b.nick.length - a.nick.length)
  const ids = new Set<string>()
  let all = false
  let unknown = false
  for (let i = body.indexOf('@'); i >= 0; i = body.indexOf('@', i + 1)) {
    if (i && /[A-Za-z0-9]/.test(body[i - 1])) continue
    const match = (nick: string) =>
      body.slice(i + 1, i + 1 + nick.length).toLowerCase() === nick.toLowerCase() &&
      /^(?:$|[\s\p{P}\p{S}])/u.test(body.slice(i + 1 + nick.length))
    const who = sorted.find((m) => match(m.nick))
    if (who) ids.add(who.id)
    else if (match('all')) all = true
    else if (/^[^\s\p{P}\p{S}]/u.test(body.slice(i + 1))) unknown = true
  }
  return { ids, all, unknown }
}

export function previewRoute(group: Group, me: string, text: string, replyId?: string, lead?: string, visual?: string) {
  const { ids, all, unknown } = recipients(text, group.members)
  const broadcast = all && group.kind === 'group' && (group.myRole === 'owner' || group.myRole === 'admin')
  const agents = group.members.filter((m) => m.kind === 'agent')
  const routed = agents.filter((m) => broadcast || ids.has(m.id) || m.id === replyId || group.kind === 'dm' || m.id === lead)
  const eligible = agents.filter((m) => group.visualRecipients?.includes(m.id))
  // A misspelled @ must not silently route a request to a different member.
  const choose = visual !== undefined && !lead && !routed.length && group.kind === 'group'
  const target = choose
    ? (eligible.find((m) => m.id === visual) ??
      (!visual && !unknown && !all && !ids.size && eligible.length === 1 ? eligible[0] : undefined))
    : undefined
  const addressed = target ? [target] : routed
  const notify = group.members.filter((m) => m.id !== me && (addressed.includes(m) || ids.has(m.id) || m.id === replyId))
  return { ids, all, unknown, choose, eligible, target, addressed, notify }
}
