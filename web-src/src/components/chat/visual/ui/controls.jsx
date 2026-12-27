import { useId, useState } from 'preact/hooks'
import { clamp, finite, format, tr } from './shared.js'

const choices = options => (options || []).map(o =>
  o && typeof o === 'object' ? o : { label: String(o), value: o })

export function Slider({ label, value, min = 0, max = 100, step = 1, onChange, unit = '', display, disabled }) {
  const id = useId()
  const pct = max > min ? clamp((value - min) / (max - min), 0, 1) * 100 : 0
  const text = display ?? (format(value, { maximumFractionDigits: 8 }) + unit)
  return <label class="ui-field ui-slider">
    <span><span>{label}</span><output for={id}>{text}</output></span>
    <input id={id} type="range" {...{ min, max, step, value, disabled }}
      aria-label={label} aria-valuetext={String(text)} style={{ '--ui-fill': pct + '%' }}
      onInput={e => onChange(e.currentTarget.valueAsNumber)} />
  </label>
}

export function NumberInput({ label, value, onChange, min, max, step = 'any', unit, disabled }) {
  // Keep intermediate values ("-", "0.", clearing a field) local while
  // typing. Only pass valid numbers into calculations.
  const [draft, setDraft] = useState(null)
  const commit = node => {
    if (finite(node.valueAsNumber)) onChange(clamp(node.valueAsNumber, min ?? -Infinity, max ?? Infinity))
    setDraft(null)
  }
  return <label class="ui-field">
    {label}<div class="ui-input">
      <input aria-label={label} type="number" inputMode="decimal" value={draft ?? value}
        {...{ min, max, step, disabled }}
        onInput={e => {
          const node = e.currentTarget
          setDraft(node.value)
          if (finite(node.valueAsNumber) && !node.validity.rangeUnderflow && !node.validity.rangeOverflow)
            onChange(node.valueAsNumber)
        }}
        onKeyDown={e => { if (e.key === 'Enter') e.currentTarget.blur() }}
        onBlur={e => commit(e.currentTarget)} />
      {unit && <span>{unit}</span>}
    </div>
  </label>
}
export const Input = ({ label, value, onChange, ...props }) =>
  <label class="ui-field">{label}<input class="ui-input" aria-label={label} value={value} {...props}
    onInput={e => onChange(e.currentTarget.value)} /></label>
export const Toggle = ({ label, value, checked, onChange, disabled }) =>
  <label class="ui-toggle">{label}
    <input type="checkbox" role="switch" checked={checked ?? value} disabled={disabled}
      onChange={e => onChange(e.currentTarget.checked)} />
  </label>

export function Select({ label, value, options, onChange, disabled }) {
  const list = choices(options)
  return <label class="ui-field">{label}
    <select class="ui-input" aria-label={label} disabled={disabled} value={list.findIndex(o => o.value === value)}
      onChange={e => onChange(list[e.currentTarget.selectedIndex].value)}>
      {list.map(({ label, disabled }, i) => <option key={i} value={i} disabled={disabled}>{label}</option>)}
    </select>
  </label>
}

export function Segmented({ label, options, value, onChange }) {
  const list = choices(options)
  return <div class="ui-segments" role="group" aria-label={label || tr('选择', 'Choose')}>
    {list.map(({ label, value: key, disabled }, i) =>
      <button key={i} type="button" aria-pressed={key === value} disabled={disabled}
        onClick={() => onChange(key)}>{label}</button>)}
  </div>
}

export function Tabs({ items, label, value, onChange }) {
  const [selected, select] = useState(0)
  const list = items || []
  const index = value === undefined ? Math.min(selected, list.length - 1)
    : Math.max(0, list.findIndex((item, i) => (item.value ?? i) === value))
  if (!list.length) return null
  return <div class="ui-stack">
    <Segmented label={label} options={list.map((item, i) => ({ label: item.label, value: i }))}
      value={index} onChange={i => { select(i); onChange?.(list[i].value ?? i) }} />
    {list[index]?.content}
  </div>
}
