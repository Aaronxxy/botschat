import { Component } from 'preact'
import { useState } from 'preact/hooks'
import { FollowUp, Icon } from './components.jsx'
import { tr } from './shared.js'
import { checkProps } from './checks.js'
import { contracts } from './catalog.js'

// Only the field and a fixed explanation go into the draft. Never interpolate
// exceptions, values or local state, even for a failed custom renderer.
export function Issue({ name, field = '', why, label }) {
  const title = typeof label === 'string' && label.trim() ? label.trim().slice(0, 80) : ''
  const path = name + (field ? '.' + field : '')
  const safe = /^[A-Za-z][\w.]*(?:\[\d+\][\w.]*)*$/.test(path) && path.length <= 96
  const location = safe ? path : name.slice(0, 96)
  const prompt = tr(
    '请修复这条交互视图中的 ' + location + '。' + why + ' 请保留其它正常内容，缺少数据时说明缺口。',
    'Please fix ' + location + ' in this interactive view. ' + why + ' Preserve the working parts and flag any missing data.')
  const common = {
    Metric: tr('这项指标', 'This metric'), GeoMap: tr('地图', 'Map'), Table: tr('明细表', 'Table'),
    Slider: tr('滑块', 'Slider'), NumberInput: tr('数值输入框', 'Number input'),
    Select: tr('选项', 'Selection'), Segmented: tr('选项', 'Selection'),
  }
  const subject = title || (Object.hasOwn(common, name) ? common[name] : tr('这一项', 'This item'))
  const reason = name === 'Table' && /^columns\[\d+\](\.key)?$/.test(field)
    ? tr('表头和原始数据对不上，无法确认这一列该显示什么。', 'The columns do not match the source records.')
    : name === 'Metric' && field === 'value'
    ? tr('没有可核实的数值，不能把它当作零。', 'The value is unknown. It cannot be treated as zero.')
    : why
  return <aside class="ui-issue">
    <div role="status"><Icon name="circle-alert" size={16}/><div>
      <strong dir="auto">{subject}{tr('暂无法显示', ' unavailable')}</strong>
      <span>{reason}</span>
    </div></div>
    <details>
      <summary>{tr('查看原因和处理方式', 'Details and options')}</summary>
      <div class="ui-issue-actions"><code dir="ltr">{location}</code>
      <FollowUp variant="ghost" title={tr('修复交互视图', 'Repair view')} prompt={prompt}>
        {tr('请 Agent 修复', 'Ask for a fix')}
      </FollowUp>
      </div>
    </details>
  </aside>
}

// Surface a renderer's field, never its exception or row data.
class RenderFailure extends Error {}
const renderer = (field, fn) => (...args) => {
  try { return fn(...args) } catch { throw new RenderFailure(field) }
}

// Retry on new parent props, not in a loop on the same failing render.
class Boundary extends Component {
  componentDidCatch(e) {
    this.setState({ failed: this.props.children, field: e instanceof RenderFailure ? e.message : '' })
  }
  render({ name, children }, { failed, field }) {
    return failed === children
      ? <Issue name={name} field={field} why={tr('这一项未能显示，请检查数据和计算。', 'This item could not be displayed. Check its data and calculation.')}/>
      : children
  }
}

function Checked({ name, View, props }) {
  const [failure, fail] = useState(null)
  const label = props.label ?? props.caption
  const problem = checkProps(name, props)
  if (problem) return <Issue name={name} field={problem[0]} why={problem[1]} label={label}/>
  if (failure) return <Issue name={name} field={failure} label={label}
    why={tr('这次操作未能完成，请检查联动函数。', 'This action failed. Check the interaction handler.')}/>

  // Event callbacks run outside Preact's render boundaries. Consume both a
  // thrown error and a rejected promise locally without exposing their text.
  const handlers = {}
  for (const key of ['onChange', 'onSelect']) {
    const handle = props[key]
    if (!handle) continue
    handlers[key] = (...args) => {
      try {
        const result = handle(...args)
        if (result?.then) Promise.resolve(result).catch(() => fail(key))
      } catch { fail(key) }
    }
  }
  if (name === 'Table' && props.columns) {
    handlers.columns = props.columns.map((col, i) => col.render
      ? { ...col, render: renderer(`columns[${i}].render`, col.render) } : col)
  }
  if (name === 'GeoMap') {
    handlers.checked = true
    if (typeof props.color === 'function') handlers.color = renderer('color', props.color)
  }
  return <View {...props} {...handlers}/>
}

export function protect(api, checked) {
  // Define each wrapper once, outside the user's render loop, so siblings
  // keep focus, sort order and map position when a value becomes invalid.
  for (const name of Object.keys(contracts)) {
    const View = api[name]
    api[name] = props => <Boundary name={name}>
      {checked ? <Checked {...{ name, View, props }}/> : <View {...props}/>}
    </Boundary>
  }
}

export const unknown = name => ({ label, title }) =>
  <Issue name={name} label={label ?? title} why={tr('请核对组件名称。', 'Check the component name.')}/>
