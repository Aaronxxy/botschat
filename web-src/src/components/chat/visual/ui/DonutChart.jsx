import { useState } from 'preact/hooks'
import { Note } from './components.jsx'
import { shares } from './data.js'
import { clamp, finite, format, labelOf, palette, tr } from './shared.js'

export function DonutChart({ data = [], x = 'label', y = 'value', label, unit = '',
  selected, onSelect, valueFormat }) {
  const [index, set] = useState(0)
  const sectors = shares(data, y)
  if (!sectors) return <Note>{tr('占比需要完整的非负数值，合计须大于零。', 'Shares need non-negative values with a positive total.')}</Note>
  const pick = clamp(Math.round(finite(selected) ? selected : index), 0, data.length - 1)
  const choose = i => { set(i); onSelect?.(i, data[i]) }
  const name = i => String(labelOf(data[i][x]))
  const percent = i => format(sectors[i].fraction, {style:'percent', maximumFractionDigits:1})
  const value = i => valueFormat ? valueFormat(data[i][y], data[i], y) : format(data[i][y]) + unit
  const ink = i => palette(data[i].color, i)
  const length = 2 * Math.PI * 39
  return <figure class="ui-donut">
    <div class="ui-donut-ring">
      <svg viewBox="0 0 100 100" role="img" aria-label={name(pick) + ' ' + percent(pick)}>
        <g fill="none" transform="rotate(-90 50 50)">
          {sectors.map(({ start, fraction }, i) => fraction > 0 &&
            <circle key={i} cx="50" cy="50" r="39" stroke={ink(i)} strokeWidth={pick === i ? 15 : 11}
              opacity={pick === i ? 1 : .58} strokeDasharray={fraction * length + ' ' + length}
              strokeDashoffset={-start * length} onClick={() => choose(i)}>
              <title>{name(i)} · {value(i)} · {percent(i)}</title>
            </circle>)}
        </g>
      </svg>
      <strong>{percent(pick)}</strong>
    </div>
    <figcaption role="group" aria-label={label ?? tr('选择类别', 'Choose category')}>
      {data.map((_, i) => <button key={i} type="button" onClick={() => choose(i)}
        aria-pressed={i === pick} aria-label={name(i) + ' · ' + value(i) + ' · ' + percent(i)}>
        <i style={{background:ink(i)}}/><span>{name(i)}</span><b>{value(i)}</b>
      </button>)}
    </figcaption>
  </figure>
}
