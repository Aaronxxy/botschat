import type { FileRef, Message, MessageVisual } from './types.ts'

export const MAX_VISUAL_BYTES = 1024 * 1024
export const MAX_STATE_BYTES = 16 * 1024
// Plain text on the wire. This is a formatting request, never a mention or permission.
export const VISUAL_REQUEST = '[Visualize]'
export const visualPreference = (meId: string) => 'pichat:visuals:' + meId

/** Never interpret raw Markdown, quotes or generic HTML attachments as code.
 * If the payload and its unique standalone markers disagree, show just text. */
export function visualParts(m: Message): (string | MessageVisual)[] | null {
  const views = m.meta?.visuals
  if (m.author?.kind !== 'agent' || m.kind !== 'text' || m.recalled || !Number.isSafeInteger(m.seq) || m.seq <= 0 || m.meta?.type !== 'visual'
    || !Array.isArray(views) || !views.length || views.length > 8) return null
  const parts: (string | MessageVisual)[] = []
  let start = 0
  for (const v of views) {
    if (!v || typeof v.marker !== 'string' || !v.marker || v.marker.length > 100 || /[\r\n]/.test(v.marker)
      || (v.checked !== undefined && (typeof v.checked !== 'boolean' || v.jsx === undefined))
      || ((v.originalJsx !== undefined || v.repairs !== undefined) && (!v.checked || typeof v.originalJsx !== 'string'
        || !v.originalJsx.trim() || v.originalJsx.length > 20000 || (v.repairs !== 1 && v.repairs !== 2)))
      || (v.mode !== undefined && v.mode !== 'wide')
      || (v.title !== undefined && (typeof v.title !== 'string' || /[\r\n\0]/.test(v.title) || Array.from(v.title).length > 120))
      || [v.file, v.html, v.jsx].filter(x => x !== undefined).length !== 1
      || (v.file !== undefined && (typeof v.file !== 'string' || !v.file))
      || [v.html, v.jsx].some(x => x !== undefined && (typeof x !== 'string' || !x.trim() || x.length > 20000))) return null
    const i = m.text.indexOf(v.marker, start)
    const end = i + v.marker.length
    if (i < 0 || (i && m.text[i-1] !== '\n') || (end < m.text.length && m.text[end] !== '\n')
      || m.text.indexOf(v.marker) !== i || m.text.indexOf(v.marker, end) !== -1) return null
    if (m.text.slice(start, i).trim()) parts.push(m.text.slice(start, i))
    parts.push(v)
    start = end
  }
  if (m.text.slice(start).trim()) parts.push(m.text.slice(start))
  return parts
}

export function visualAttachment(files: FileRef[] | undefined, name: string): FileRef | null {
  if (!/^[^/\\\0]+\.html$/i.test(name)) return null
  const matches = files?.filter(f => f.name === name)
  if (matches?.length !== 1) return null
  const [file] = matches
  if (file.unavailable || !/^f_[a-z2-7]{16}$/.test(file.id) || !Number.isSafeInteger(file.size)
    || file.size < 1 || file.size > MAX_VISUAL_BYTES) return null
  return file
}

export function validSnapshot(raw: unknown): raw is string {
  if (typeof raw !== 'string' || raw.length > MAX_STATE_BYTES || new TextEncoder().encode(raw).length > MAX_STATE_BYTES) return false
  try {
    const value = JSON.parse(raw)
    return !!value && typeof value === 'object' && !Array.isArray(value) &&
      Object.keys(value).every(key => key === 'modelContent' || key === 'privateContent')
  } catch { return false }
}
