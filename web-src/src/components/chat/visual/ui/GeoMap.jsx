import { useMemo, useRef, useState } from 'preact/hooks'
import { Icon, Note } from './components.jsx'
import { Issue } from './issues.jsx'
import { projectGeoJSON, viewport } from './geography.js'
import { useWidth } from './measure.js'
import { clamp, format, palette, tr } from './shared.js'

const errors = {
  crs: tr('请先把坐标转换为 WGS84 经纬度。', 'Convert the source coordinates to WGS84 first.'),
  geometry: tr('需要 GeoJSON 面、线或点数据。', 'Provide GeoJSON areas, lines or points.'),
  radius: tr('请用正数指定圆形围栏半径，单位为米。', 'Provide a valid fence radius in metres.'),
  id: tr('每个要素需有唯一的编号。', 'Use distinct string or numeric IDs.'),
  ring: tr('围栏每个环需要至少三个不同的顶点，且首尾坐标相同。', 'Close each ring and supply at least three distinct vertices.'),
  empty: tr('缺少地理数据。请提供边界坐标或圆心与半径。', 'Supply boundaries or a centre and radius.'),
  coordinates: tr('检查 WGS84 经度、纬度及顺序。此图支持南北纬 85° 以内的位置。', 'Check WGS84 longitude, latitude and their order. Supported up to 85° north or south.'),
}
const home = { zoom: 1, offsetX: 0, offsetY: 0 }
const nameOf = f => String(f.feature.properties?.name ?? f.id)
const icon = (name, label, handler, disabled = false) =>
  <button type="button" aria-label={label} title={label} onClick={handler} disabled={disabled}><Icon name={name}/></button>

export function GeoMap({ data, geojson, value, onChange, onSelect, height, label, color, checked }) {
  const source = data ?? geojson
  const result = useMemo(() => {
    try { return projectGeoJSON(source) } catch (e) {
      return { error: errors[e.message] ?? errors.coordinates, path: e.path || '' }
    }
  }, [source])
  if (result.error) return <Issue name="GeoMap" label={label} field={(data != null || geojson == null ? 'data' : 'geojson') + result.path} why={result.error}/>
  if (checked && value != null && !result.features.some(f => f.id === value))
    return <Issue name="GeoMap" field="value" label={label}
      why={tr('选中的区域编号不在地图数据中。', 'The selected ID is not present in this map.')}/>
  // Preserve pan/zoom across ordinary re-renders, refit for new extents.
  return <MapCanvas key={JSON.stringify(result.bounds)} {...result}
    {...{ value, onChange, onSelect, height, label, color }}/>
}

function MapCanvas({ features, bounds, hasAreas, value, onChange, onSelect, height, label, color }) {
  const [ref, width] = useWidth()
  const H = clamp(height || width * .54, 168, 236)
  const [camera, setCamera] = useState(home)
  const [selected, set] = useState(null)
  const drag = useRef(null)
  const { zoom, offsetX, offsetY } = camera
  const { X, Y, pixels, metres, lat, lng, scale } = viewport(bounds, width, H, zoom, offsetX, offsetY)
  const dx = offsetX * scale, dy = offsetY * scale
  const active = Math.max(0, features.findIndex(f => f.id === (value ?? selected)))
  const current = features[active]
  const choose = f => {
    set(f.id)
    onChange?.(f.id, f.feature)
    onSelect?.(f.id, f.feature)
  }
  const move = (z, x, y) => {
    const units = zoom / (scale * z)
    const mx = Math.min(bounds.w, (z - 1) * width * units) / 2
    const my = Math.min(bounds.h, (z - 1) * H * units) / 2
    setCamera({ zoom: z, offsetX: clamp(x * units, -mx, mx), offsetY: clamp(y * units, -my, my) })
  }
  const changeZoom = z => {
    if (z === 1) return setCamera(home)
    // First zoom targets the selected feature. Further zoom keeps the centre.
    const x = zoom === 1 ? width / 2 - X(current.bounds.x) : dx
    const y = zoom === 1 ? H / 2 - Y(current.bounds.y) : dy
    move(z, x * z / zoom, y * z / zoom)
  }
  const control = e => {
    const arrows = { ArrowRight: [-32, 0], ArrowLeft: [32, 0], ArrowDown: [0, -32], ArrowUp: [0, 32] }
    if (!Object.hasOwn(arrows, e.key) || zoom === 1) return
    e.preventDefault()
    const [x, y] = arrows[e.key]
    move(zoom, dx + x, dy + y)
  }
  const start = e => {
    if (e.button !== 0 || !e.isPrimary) return
    drag.current = { id: e.pointerId, x: e.clientX, y: e.clientY, dx, dy, moved: false }
  }
  const pan = e => {
    const p = drag.current
    if (!p || p.id !== e.pointerId || zoom === 1) return
    const x = e.clientX - p.x, y = e.clientY - p.y
    if (Math.abs(x) + Math.abs(y) < 4 && !p.moved) return
    if (!p.moved) e.currentTarget.setPointerCapture(e.pointerId)
    p.moved = true
    move(zoom, p.dx + x, p.dy + y)
  }
  const paint = (f, i) => typeof color === 'function' ? color(f.feature, i)
    : palette(color || f.feature.properties?.color, i)
  const path = (rows, close) => rows.map(row =>
    'M' + row.map(([x, y]) => X(x).toFixed(2) + ',' + Y(y).toFixed(2)).join('L') + (close ? 'Z' : '')).join('')
  const scaleText = metres >= 1000 ? format(metres / 1000) + ' km' : format(metres, { maximumSignificantDigits: 3 }) + ' m'
  return <figure class="ui-map" ref={ref}>
    <div class="ui-map-plane">
      <svg role="img" aria-label={label ?? tr('离线地理图', 'Offline map')} tabindex="0" onKeyDown={control}
        style={{ touchAction: zoom > 1 ? 'none' : 'pan-y', cursor: zoom > 1 ? 'grab' : undefined }}
        width="100%" height={H} viewBox={`0 0 ${width} ${H}`}
        onPointerDown={start} onPointerMove={pan} onPointerUp={() => { drag.current = null }}
        onPointerCancel={() => { drag.current = null }}>
        <title>{nameOf(current)}</title>
        {features.map((f, i) => {
          const ink = paint(f, i), hot = i === active
          return <g key={i} stroke={ink} fill={ink} strokeWidth={hot ? 2.6 : 1.6} strokeLinejoin="round"
            onClick={() => choose(f)} data-active={String(hot)} class="ui-map-feature">
            <title>{nameOf(f)}</title>
            {f.parts.map(({ rows, kind }, k) => {
              if (kind === 'point') {
                const [x, y] = rows[0][0]
                return <circle key={k} cx={X(x)} cy={Y(y)} r={hot ? 6 : 4.5} stroke="var(--card)" strokeWidth="1.5"/>
              }
              return <path key={k} d={path(rows, kind === 'area')} fillRule="evenodd"
                fill={kind === 'area' ? ink : 'none'} fillOpacity={hot ? .36 : .15}/>
            })}
          </g>
        })}
      </svg>
      <div class="ui-map-north" aria-hidden="true">N<svg width="14" height="16" viewBox="0 0 14 16">
        <path fill="currentColor" d="M7,0L14,16L7,12L0,16Z"/></svg>
      </div>
      <div class="ui-map-tools">
        <div class="ui-map-scale">{scaleText}<i style={{width: pixels}}/></div>
        <div class="ui-map-buttons">
          {icon('plus', tr('放大地图', 'Zoom in'), () => changeZoom(zoom * 2), zoom >= 16)}
          {icon('minus', tr('缩小地图', 'Zoom out'), () => changeZoom(zoom / 2), zoom <= 1)}
          {icon('rotate-ccw', tr('显示全图', 'Fit map'), () => setCamera(home), zoom === 1)}
        </div>
      </div>
    </div>
    <figcaption>
      <div class="ui-map-key">
        <i style={{background: paint(current, active)}}/>
        <select aria-label={tr('选择地理要素', 'Choose feature')} value={active}
          onChange={e => choose(features[e.currentTarget.selectedIndex])}>
          {features.map((f, i) => <option key={i} value={i}>{nameOf(f)}</option>)}
        </select>
        <span>{active + 1} / {features.length}</span>
      </div>
      <div class="ui-map-info" title={tr("中心纬度与经度", "Centre latitude and longitude")}><span>{tr('离线 · 无底图', 'Offline · No basemap')}</span>
        <span>{Math.abs(lat).toFixed(4)}°{lat < 0 ? 'S' : 'N'} · {Math.abs(lng).toFixed(4)}°{lng < 0 ? 'W' : 'E'}</span>
      </div>
      {!hasAreas && <Note>{tr('仅有点或线，未提供围栏边界。', 'Points or lines only. No fence boundary supplied.')}</Note>}
    </figcaption>
  </figure>
}
