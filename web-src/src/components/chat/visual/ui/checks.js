import { contracts } from './catalog.js'
import { finite, tr } from './shared.js'

const text = x => typeof x === 'string' && x.trim().length > 0
const record = x => x != null && typeof x === 'object' && !Array.isArray(x)
const positive = x => finite(x) && x > 0
const choice = x => finite(x) || typeof x === 'string' || typeof x === 'boolean'
const handler = x => typeof x === 'function'
const checks = {
  text: [text, tr('需要填写名称。', 'Supply a non-empty label.')],
  string: [x => typeof x === 'string', tr('这里需要文字。', 'Use text here.')],
  number: [finite, tr('需要有效数字，单位请单独填写。', 'Use a finite number and specify the unit separately.')],
  positive: [positive, tr('需要大于零的数字。', 'Use a positive number.')],
  step: [x => x === 'any' || positive(x), tr('步长需要大于零。', 'Use a positive step.')],
  digits: [x => Number.isInteger(x) && x >= 0 && x <= 20, tr('小数位数应为 0 到 20 的整数。', 'Use 0 to 20 decimal places.')],
  limit: [x => Number.isSafeInteger(x) && x > 0, tr('行数应为正整数。', 'Specify a positive whole number of rows.')],
  handler: [handler, tr('没有可用的联动函数。', 'Provide a function for this interaction.')],
  boolean: [x => typeof x === 'boolean', tr('需要 true 或 false。', 'Use true or false.')],
  id: [x => text(x) || finite(x), tr('需要要素编号。', 'Supply a feature ID.')],
  color: [x => text(x) || handler(x), tr('需要颜色或配色函数。', 'Specify a colour or a colour function.')],
  geo: [x => record(x) || Array.isArray(x), tr('需要 GeoJSON 地理数据。', 'Supply GeoJSON data.')],
  rows: [Array.isArray, tr('需要由记录组成的数组。', 'Supply an array of records.')],
  columns: [x => Array.isArray(x) && x.length, tr('需要列名或列定义数组。', 'Supply column names or definitions.')],
  choices: [x => Array.isArray(x) && x.length, tr('缺少可选项。', 'Provide at least one option.')],
  choice: [choice, tr('选项值应是文字、数字或布尔值。', 'Use a string, number or boolean option value.')],
}

function table({ data, columns }) {
  const bad = data.findIndex(row => !record(row))
  if (bad !== -1) return ['data[' + bad + ']', tr('这一行缺少有效记录。', 'Expected a row object.')]
  if (!columns) return
  const keys = new Set()
  for (const [i, col] of columns.entries()) {
    const field = 'columns[' + i + ']'
    const key = record(col) ? col.key : col
    if (!text(key) || keys.has(key) || (data.length && !data.some(row => Object.hasOwn(row, key))))
      return [field + (record(col) ? '.key' : ''), tr('请使用数据中存在且不重复的列名。', 'Use an existing, distinct column key.')]
    keys.add(key)
    if (!record(col)) continue
    if (col.label !== undefined && !text(col.label)) return [field + '.label', checks.text[1]]
    if (col.render !== undefined && !handler(col.render)) return [field + '.render', checks.handler[1]]
    if (col.sortable !== undefined && typeof col.sortable !== 'boolean') return [field + '.sortable', checks.boolean[1]]
    if (col.align !== undefined && !['left', 'center', 'right'].includes(col.align))
      return [field + '.align', tr('请使用 left、center 或 right。', 'Use left, center or right.')]
  }
}

function options({ options, value }) {
  const values = new Set()
  for (const [i, item] of options.entries()) {
    const field = 'options[' + i + ']'
    if (record(item) && !text(item.label)) return [field + '.label', checks.text[1]]
    const key = record(item) ? item.value : item
    if (!choice(key) || values.has(key))
      return [field + (record(item) ? '.value' : ''), tr('请为每个选项提供不同的值。', 'Give each option a distinct value.')]
    values.add(key)
  }
  if (!values.has(value)) return ['value', tr('当前值不在选项中。', 'The selected value is not an available option.')]
}

function range({ min, max, value, step }, slider) {
  if (min >= max) return ['max', tr('上限需要大于下限。', 'The upper bound must exceed the lower bound.')]
  if (value < min || value > max) return ['value', tr('当前值超出了可选范围。', 'The current value is outside the allowed range.')]
  if (!slider) return
  if (!finite(max - min) || (step ?? 1) > max - min)
    return ['step', tr('步长需要在滑块范围内。', 'Choose a step within the slider range.')]
  // A native slider silently snaps a mismatched value, which can make its
  // displayed position disagree with the number used in a calculation.
  const n = (value - min) / (step ?? 1)
  if (!finite(n) || Math.abs(n - Math.round(n)) > 1e-8)
    return ['step', tr('请调整步长，使滑块能选中当前值。', 'Choose a step that can represent the current value.')]
}

const unreadable = Symbol('unreadable')
export function readValue(read) {
  try { return read() } catch { return unreadable }
}

export function checkProps(name, props) {
  if (!Object.hasOwn(contracts, name)) return
  const { required, optional } = contracts[name]
  for (const key of Object.keys(props)) {
    if (props[key] === unreadable)
      return [key, tr('这一项计算失败，请核对数据和公式。', 'This calculation failed. Check the input and formula.')]
  }
  for (const [key, type] of Object.entries(required)) {
    if (props[key] == null && name === 'GeoMap' && key === 'data')
      return [key, tr('缺少可用的坐标。画围栏需要边界，或圆心和半径。', 'No usable coordinates. A fence needs a boundary, or a centre and radius.')]
    if (props[key] == null) return [key, tr('缺少必填数据，请核对来源。', 'Required data is missing. Check the source.')]
    const [valid, why] = checks[type]
    if (!valid(props[key])) return [key, why]
  }
  for (const key of Object.keys(props)) {
    if (Object.hasOwn(required, key) || props[key] === undefined) continue
    if (!Object.hasOwn(optional, key)) return [key, tr('组件不支持这个参数。', 'Unsupported property.')]
    const [valid, why] = checks[optional[key]]
    if (!valid(props[key])) return [key, why]
  }
  switch (name) {
    case 'Slider': case 'NumberInput': return range(props, name === 'Slider')
    case 'Table': return table(props)
    case 'Select': case 'Segmented': return options(props)
  }
}
