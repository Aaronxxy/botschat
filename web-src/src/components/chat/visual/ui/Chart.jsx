import { useId, useState } from 'preact/hooks'
import { Note } from './components.jsx'
import { axis, asColumn } from './data.js'
import { clamp, finite, format, labelOf, palette, tr } from './shared.js'
import { useWidth } from './measure.js'

export const LineChart = props => <Chart {...props} type="line" />
export const AreaChart = props => <Chart {...props} type="area" />
export const BarChart = props => <Chart {...props} type="bar" />

// Break a line at a missing observation. Never interpolate missing values
// or quietly turn them into zeroes.
function paths(rows, key, x, y) {
  const lines = []
  let points = []
  for (const [i, row] of rows.entries()) {
    if (finite(row[key])) points.push([x(i), y(row[key])])
    else if (points.length) { lines.push(points); points = [] }
  }
  if (points.length) lines.push(points)
  return lines
}

export function Chart({ type = 'line', data = [], x, y, series, label, unit = '', height,
  selected, onSelect, valueFormat, zero, color }) {
  const [line, width] = useWidth()
  const [index, set] = useState(null)
  const id = useId()
  const bars = type === 'bar', area = type === 'area'
  const list = series ?? (Array.isArray(y) ? y : [y])
  const keys = (Array.isArray(list) ? list : [list]).filter(Boolean).map(asColumn)
  const values = keys.flatMap(({ key }) => data.map(d => d[key])).filter(finite)
  const scale = axis(values, bars || !!zero)
  if (!values.length || !scale) return <Note>{tr('缺少可绘制的数值，请检查数据字段。', 'Check the numeric series and data keys.')}</Note>

  const last = data.length - 1
  const pick = clamp(Math.round((finite(selected) ? selected : index) ?? last), 0, last)
  const choose = i => {
    const next = clamp(i, 0, last)
    set(next)
    if (pick !== next) onSelect?.(next, data[next])
  }
  const xLabel = i => x ? String(labelOf(data[i][x])) : String(i + 1)
  const pointLabel = (i, key) => {
    const value = data[i][key]
    if (!finite(value)) return '—'
    return valueFormat ? valueFormat(value, data[i], key) : format(value, { maximumFractionDigits: 5 }) + unit
  }
  const ink = i => palette(keys[i].color || (i === 0 && color), i)
  const H = clamp(height || width * .46, 155, 205)
  const T = 14, B = H - 28, R = width - 9
  const labelWidth = s => [...s].reduce((n, c) => n + (c.charCodeAt(0) > 255 ? 12 : 7), 0)
  const L = Math.min(Math.max(...scale.labels.map(labelWidth)) + 10, width * .43)
  const W = Math.max(R - L, 1)
  const numerical = !bars && x && last && data.every((d, i) => finite(d[x]) && (!i || d[x] > data[i - 1][x]))
  const X = i => L + W * (bars ? (i + .5) / data.length : !last ? .5 : numerical
    ? (data[i][x] - data[0][x]) / (data[last][x] - data[0][x]) : i / last)
  const Y = v => B - (B - T) * (v - scale.low) / (scale.high - scale.low)
  const labels = data.map((_, i) => xLabel(i))
  const tickWidth = labels.reduce((size, s) => Math.max(size, labelWidth(s.slice(0, 12)) + 16), 38)
  const ticks = [0]
  for (let i = 1; i < last; i++) {
    if (X(i) - X(ticks.at(-1)) >= tickWidth && X(last) - X(i) >= tickWidth) ticks.push(i)
  }
  if (last) ticks.push(last)
  const fromPointer = e => {
    const mouse = e.clientX - e.currentTarget.getBoundingClientRect().left
    let best = 0
    for (let i = 1; i <= last; i++) if (Math.abs(X(i) - mouse) < Math.abs(X(best) - mouse)) best = i
    choose(best)
  }
  const band = Math.min(W * .74 / data.length, keys.length * 48)
  const barWidth = band / keys.length
  const keydown = e => {
    const i = { ArrowLeft: pick - 1, ArrowDown: pick - 1, ArrowRight: pick + 1, ArrowUp: pick + 1, Home: 0, End: last }[e.key]
    if (finite(i)) { e.preventDefault(); choose(i) }
  }
  const valueText = [labels[pick], ...keys.map(s => s.label + ' ' + pointLabel(pick, s.key))].join(' · ')
  return <figure class="ui-chart" ref={line}>
    {!!scale.offset && <small>{tr('纵轴为相对以下基准的差值 ', 'Y axis shows change from ')}
      {format(scale.offset, { maximumSignificantDigits: 17 })}{unit}</small>}
    <svg role="slider" aria-label={label || tr('选择数据点', 'Select data point')} tabindex="0"
      aria-valuemin={0} aria-valuemax={last} aria-valuenow={pick} aria-valuetext={valueText}
      width="100%" height={H} viewBox={`0 0 ${width} ${H}`}
      onKeyDown={keydown} onPointerDown={fromPointer} onPointerMove={e => {
        if (e.pointerType === 'mouse' || e.buttons) fromPointer(e)
      }}>
      {scale.ticks.map((v, i) => <g key={i}>
        <line x1={L} y1={Y(v)} x2={R} y2={Y(v)} stroke={v === 0 ? 'var(--input)' : 'var(--border)'}
          strokeDasharray={v === 0 ? undefined : '3 4'} />
        <text x={L - 8} y={Y(v) + 4} textAnchor="end">{scale.labels[i]}</text>
      </g>)}
      {ticks.map(i => {
        const max = Math.max(12, W / ticks.length - 4)
        let title = labels[i]
        if (labelWidth(title) > max) {
          const glyphs = [...title].slice(0, Math.ceil(max / 7))
          while (glyphs.length && labelWidth(glyphs.join('')) + 12 > max) glyphs.pop()
          title = glyphs.join('') + '…'
        }
        const half = labelWidth(title) / 2
        return <text key={i} x={clamp(X(i), L + half - 5, R - half + 5)} y={H - 6} textAnchor="middle">
          {title}
        </text>
      })}
      {!bars && <line x1={X(pick)} y1={T} x2={X(pick)} y2={B} stroke="var(--input)" strokeDasharray="3 3" />}
      {keys.map(({ key }, j) => {
        const paint = ink(j)
        if (bars) return <g key={key}>{data.map((d, i) => finite(d[key]) && <rect key={i}
          x={X(i) - band / 2 + j * barWidth} y={Y(Math.max(0, d[key]))}
          width={Math.max(.3, barWidth * .92)} height={Math.abs(Y(0) - Y(d[key]))}
          rx={Math.min(3, barWidth / 5)} fill={paint} opacity={i === pick ? 1 : .64} />)}</g>
        const gradient = id + '-' + j
        return <g key={key} fill={paint}>
          {area && <defs><linearGradient id={gradient} x2="0%" y2="100%">
            <stop stopColor={paint} stopOpacity=".18"/><stop offset="100%" stopColor={paint} stopOpacity=".012"/>
          </linearGradient></defs>}
          {paths(data, key, X, Y).map((line, k) => {
            const d = 'M' + line.join('L')
            return <g key={k}>
              {area && <path fill={'url(#' + gradient + ')'} d={d + 'V' + B + 'H' + line[0][0] + 'Z'} />}
              <path d={d} fill="none" stroke={paint} strokeWidth="2.4" strokeLinejoin="round" strokeLinecap="round" />
              {(data.length < 14 || line.length === 1) && line.map(([cx, cy], l) =>
                <circle key={l} cx={cx} cy={cy} r="3.3" stroke="var(--card)" strokeWidth="1.3"/>)}
            </g>
          })}
          {finite(data[pick][key]) && <circle cx={X(pick)} cy={Y(data[pick][key])} r="5" stroke="var(--card)" strokeWidth="2"/>}
        </g>
      })}
    </svg>
    <figcaption><b>{labels[pick]}</b>{keys.map(({ label, key }, i) =>
      <span key={key}><i style={{ backgroundColor: ink(i) }} />{label} <strong>{pointLabel(pick, key)}</strong></span>
    )}</figcaption>
  </figure>
}
