import { clamp, finite, labelOf, locale } from './shared.js'

export const asColumn = item => typeof item === 'string' ? { key: item, label: item }
  : { ...item, label: item.label ?? item.key }

export function sortedRows(data, key, direction) {
  if (!key) return data
  const collate = new Intl.Collator(locale, { numeric: true })
  return [...data].sort((a, b) => {
    const x = a[key], y = b[key]
    if (x == null || y == null) return Number(x == null) - Number(y == null)
    const diff = finite(x) && finite(y) ? x - y : collate.compare(String(x), String(y))
    return direction === 'desc' ? -diff : diff
  })
}

// Nice, finite tick marks. A bar chart includes the zero line. A trend
// keeps a useful range even for tightly clustered values or a flat series.
export function axis(values, zero) {
  let low = zero ? 0 : Infinity, high = zero ? 0 : -Infinity
  for (const value of values) {
    if (!finite(value)) continue
    low = Math.min(low, value)
    high = Math.max(high, value)
  }
  if (low === high) {
    const margin = Math.abs(high / 20) || 1
    low -= margin
    high += margin
  }
  const rough = (high - low) / 4
  if (!finite(rough) || rough <= 0) return null
  const base = Math.pow(10, Math.floor(Math.log10(rough)))
  const step = base * ([1, 2, 2.5, 5, 10].find(n => n * base >= rough) || 10)
  const start = Math.floor(low / step), end = Math.ceil(high / step)
  if (!finite(start) || !finite(end) || end <= start || end - start > 12) return null
  const ticks = Array.from({ length: end - start + 1 }, (_, i) => (i + start) * step)
  if (ticks.some((t, i) => !finite(t) || i && t <= ticks[i-1])) return null
  // A large common offset should never give adjacent ticks identical
  // labels. Keep the plotted values and readouts absolute.
  const offset = Math.abs(start) > 100000 ? ticks[0] : 0
  const maxValue = offset ? (ticks.length - 1) * step : Math.max(Math.abs(high), Math.abs(low))
  const digits = clamp(Math.ceil(Math.log10(maxValue / step)) + 2, 2, 12)
  const labels = ticks.map((value, i) => {
    const t = offset ? i * step : value
    if (!t) return '0'
    if (Math.abs(t) < .0001 || maxValue >= 1e12) return Number(t.toPrecision(digits)).toExponential()
    return t.toLocaleString(locale, { notation: maxValue >= 10000 ? 'compact' : 'standard', maximumSignificantDigits: digits })
  })
  return { low: ticks[0], high: ticks.at(-1), ticks, labels, offset }
}

export function formatCell(value) {
  return typeof value === 'boolean' ? String(value) : typeof value === 'object' && value !== null
    ? JSON.stringify(value) : labelOf(value)
}

// A share chart needs a known, positive denominator. Refuse missing or
// negative observations rather than presenting a misleading composition.
export function shares(data, key) {
  const values = data.map(d => d[key])
  if (!values.every(n => finite(n) && n >= 0)) return null
  const total = values.reduce((a, b) => a + b, 0)
  if (!total || !finite(total)) return null
  let start = 0
  return values.map(value => {
    const fraction = value / total
    const segment = { start, fraction }
    start += fraction
    return segment
  })
}
