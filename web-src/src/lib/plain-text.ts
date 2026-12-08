import { t } from './t.ts'

/** One-line plain text for reply quotes and previews. */
export function plainText(md: string, max = 80): string {
  const s = md
    .replace(/```[\s\S]*?```/g, ` ${t('[代码]')} `)
    .replace(/(?:^[ \t]*\|.*\|[ \t]*(?:\n|$))+/gm, ` ${t('[表格]')} `)
    .replace(/(?:^.*\|.*\n)?^[ \t]*\|?[ \t]*:?-{3,}:?[ \t]*(?:\|[ \t]*:?-{3,}:?[ \t]*)+\|?[ \t]*(?:\n.*\|.*)*/gm, ` ${t('[表格]')} `)
    .replace(/`([^`]*)`/g, '$1')
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, (_, alt: string) => t('[图片{alt}]', { alt }))
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/^\s{0,3}(#{1,6}|>|[-*+]|\d+\.)\s+/gm, '')
    // v1.2.4: _ and __ only mark emphasis at word edges (as Markdown itself renders them), so
    // dim_rt_trip_fence_hf keeps its underscores; * and ~~ work anywhere.
    .replace(/(\*\*|~~|\*)(.+?)\1/g, '$2')
    .replace(/(^|[^\p{L}\p{N}_])(__|_)(?=\S)(.+?)(?<=\S)\2(?![\p{L}\p{N}_])/gu, '$1$3')
    .replace(/<[^>]+>/g, '')
    .replace(/\s+/g, ' ')
    .trim()
  return s.length > max ? s.slice(0, max) + '…' : s
}
