// v1.4.1: the "what it is doing now" line comes from the listener in Chinese (describeTool in
// pichat-listen.mjs, also from listeners that have not updated). Shown in the viewer's language:
// the known shapes are matched here and the rest is shown as it came.
import { t, tk } from './t.ts'

// i18n-ignore
const PREFIXED: [RegExp, string][] = [
  [/^运行：([\s\S]*)$/, tk('运行：{x}')], // i18n-ignore
  [/^派子 agent：([\s\S]*)$/, tk('派子 agent：{x}')], // i18n-ignore
  [/^搜索网页 ([\s\S]*)$/, tk('搜索网页 {x}')], // i18n-ignore
  [/^搜索 ([\s\S]*)$/, tk('搜索 {x}')], // i18n-ignore
  [/^用工具 ([\s\S]*)$/, tk('用工具 {x}')], // i18n-ignore
  [/^改 ([\s\S]*)$/, tk('改 {x}')], // i18n-ignore
  [/^读 ([\s\S]*)$/, tk('读 {x}')], // i18n-ignore
]

/** The activity text in the current language. */
export function activityText(s: string | null | undefined): string {
  const a = String(s ?? '')
  if (!a) return ''
  switch (a) {
    // The bare forms the listener sends when there is no file name or query.
    case '改 文件': // i18n-ignore
      return t('改文件')
    case '读 文件': // i18n-ignore
      return t('读文件')
    case '读网页': // i18n-ignore
      return t('读网页')
    case '在终端里处理': // i18n-ignore
      return t('在终端里处理')
    case '派活给手下': // i18n-ignore
      return t('派活给手下')
    case '发消息': // i18n-ignore
      return t('发消息')
    case '记忆': // i18n-ignore
      return t('写记忆')
    case '看记忆': // i18n-ignore
      return t('看记忆')
    case '删记忆': // i18n-ignore
      return t('删记忆')
    case '建任务': // i18n-ignore
      return t('建任务')
    case '更新任务': // i18n-ignore
      return t('更新任务')
    case '设定时': // i18n-ignore
      return t('设定时')
    case '请人决定': // i18n-ignore
      return t('请人决定#activity')
    case '看附件': // i18n-ignore
      return t('看附件')
    case '搜聊天记录': // i18n-ignore
      return t('搜聊天记录')
  }
  for (const [re, key] of PREFIXED) {
    const m = re.exec(a)
    if (m) return t(key, { x: m[1] })
  }
  return a
}
