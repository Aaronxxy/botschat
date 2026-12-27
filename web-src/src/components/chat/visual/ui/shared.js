export const english = globalThis.document?.documentElement.lang === 'en'
export const tr = (zh, en) => english ? en : zh
export const locale = english ? 'en-US' : 'zh-CN'
export const clamp = (value, low, high) => Math.max(low, Math.min(high, value))
export const present = value => value !== null && value !== undefined && value !== ''
export const finite = v => typeof v === 'number' && Number.isFinite(v)
export const labelOf = v => present(v) && (typeof v !== 'number' || finite(v)) ? v : '—'

export function format(value, opts = {}) {
  if (!finite(value)) return '—'
  if (typeof opts === 'number') opts = { minimumFractionDigits: opts, maximumFractionDigits: opts }
  return value.toLocaleString(locale, opts)
}

export function palette(color, i = 0) {
  return color || 'var(--viz-series-' + (i % 6 + 1) + ')'
}
