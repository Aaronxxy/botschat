import { useState } from 'preact/hooks'
import { Icon, Note } from './components.jsx'
import { asColumn, formatCell, sortedRows } from './data.js'
import { finite, tr } from './shared.js'

export function Table({ data = [], columns, caption, sortable = true, limit = 8, onSelect }) {
  const [sort, setSort] = useState({})
  const [more, expand] = useState(false)
  const cols = (columns || Object.keys(data[0] || {})).map(asColumn).map(col => ({
    ...col,
    align: col.align || (finite(data.find(r => r[col.key] != null)?.[col.key]) ? 'right' : 'left'),
  }))
  if (!data.length || !cols.length) return <Note>{tr('暂无可展示的记录', 'No records to display')}</Note>
  const pageSize = Math.max(1, Math.floor(limit))
  const rows = sortedRows(data, sort.key, sort.direction)
  const visible = more ? rows : rows.slice(0, pageSize)
  const toggle = key => setSort({ key, direction: key === sort.key && sort.direction === 'asc' ? 'desc' : 'asc' })
  return <div>
    <div class="ui-table" role="region" aria-label={caption || tr('数据表', 'Data table')} tabIndex={0}>
      <table>
        {caption && <caption>{caption}</caption>}
        <thead><tr>{cols.map(col => {
          const active = sort.key === col.key
          return <th scope="col" key={col.key} style={{ textAlign: col.align }}
            aria-sort={active ? (sort.direction === 'asc' ? 'ascending' : 'descending') : undefined}>
            {sortable && col.sortable !== false
              ? <button type="button" onClick={() => toggle(col.key)}>{col.label}
                <span aria-hidden="true">{active ? sort.direction === 'asc' ? '↑' : '↓' : '↕'}</span>
              </button> : col.label}
          </th>
        })}{onSelect && <th scope="col"/>}</tr></thead>
        <tbody>{visible.map((item, i) => <tr key={item.id ?? i}>
          {cols.map(col => <td key={col.key} style={{ textAlign: col.align }}>
            {col.render ? col.render(item[col.key], item) : formatCell(item[col.key])}
          </td>)}
          {onSelect && <td><button type="button" onClick={() => onSelect(item)}
            aria-label={tr('查看 ', 'View ') + item[cols[0].key]}><Icon name="chevron-right" /></button></td>}
        </tr>)}</tbody>
      </table>
    </div>
    {rows.length > pageSize && <button type="button" aria-expanded={more} class="ui-more" onClick={() => expand(!more)}>
      {more ? tr('收起', 'Show less') : tr('查看全部 ', 'Show all ') + rows.length + tr(' 条', ' rows')}
    </button>}
  </div>
}
