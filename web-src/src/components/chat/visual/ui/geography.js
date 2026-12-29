import { finite } from './shared.js'

// WGS84 positions in longitude, latitude order. Project in metres so both
// axes always use the same scale, including on narrow phones.
const R = 6378137
const RAD = Math.PI / 180
const MAX_LAT = 85.05112878
const requireGeo = (ok, code = 'coordinates') => { if (!ok) throw new Error(code) }
const list = (a, min = 1) => { requireGeo(Array.isArray(a) && a.length >= min); return a }
const lat = y => Math.atan(Math.sinh(-y / R)) / RAD

function checkCRS(obj) {
  if (!obj?.crs) return
  const name = obj.crs?.properties?.name ?? obj.crs
  requireGeo(typeof name === 'string' && /^(?:EPSG:4326|WGS[ -]?84|CRS84|urn:ogc:def:crs:(?:OGC:1\.3:CRS84|EPSG::4326))$/i.test(name), 'crs')
}

function checkPosition(p) {
  requireGeo(Array.isArray(p) && finite(p[0]) && Math.abs(p[0]) <= 180 && finite(p[1]) && Math.abs(p[1]) <= MAX_LAT)
  return [p[0], p[1]]
}

// Only an explicit radius makes a point a circular fence. Generate its
// geodesic perimeter before projection, including at the antimeridian.
function circle([x, y], metres) {
  requireGeo(finite(metres) && metres > 0 && metres / R < Math.PI / 2 - Math.abs(y * RAD), 'radius')
  const delta = metres / R
  const phi = y * RAD
  const ring = Array.from({ length: 96 }, (_, i) => {
    const angle = i * 2 * Math.PI / 96
    const p = Math.asin(Math.sin(phi) * Math.cos(delta) + Math.cos(phi) * Math.sin(delta) * Math.cos(angle))
    const lambda = Math.atan2(Math.sin(angle) * Math.sin(delta) * Math.cos(phi), Math.cos(delta) - Math.sin(phi) * Math.sin(p))
    return [(x + lambda / RAD + 540) % 360 - 180, p / RAD]
  })
  return [...ring, ring[0]]
}

function parts(geometry, radius) {
  checkCRS(geometry)
  const { type, coordinates: c } = geometry || {}
  const point = p => ({ kind: 'point', rows: [[checkPosition(p)]] })
  const line = row => ({ kind: 'line', rows: [list(row, 2).map(checkPosition)] })
  const polygon = rings => ({ kind: 'area', rows: list(rings).map(row => {
    const vertices = list(row, 4).map(checkPosition)
    const [x, y] = vertices[0], end = vertices.at(-1)
    requireGeo(x === end[0] && y === end[1] && new Set(vertices.map(String)).size >= 3, 'ring')
    return vertices
  }) })
  switch (type) {
    case 'Point': return [radius == null ? point(c) : polygon([circle(checkPosition(c), radius)])]
    case 'MultiPoint': return list(c).map(point)
    case 'LineString': return [line(c)]
    case 'MultiLineString': return list(c).map(line)
    case 'Polygon': return [polygon(c)]
    case 'MultiPolygon': return list(c).map(polygon)
    default: throw new Error('geometry')
  }
}

function bounds(points) {
  let left = Infinity, top = Infinity, right = -Infinity, bottom = -Infinity
  for (const [x, y] of points) {
    left = Math.min(left, x)
    right = Math.max(right, x)
    top = Math.min(top, y)
    bottom = Math.max(bottom, y)
  }
  return { x: (left + right) / 2, y: (top + bottom) / 2, w: right - left, h: bottom - top }
}

export function projectGeoJSON(data) {
  try { checkCRS(data) } catch (error) { error.path = '.crs'; throw error }
  const entries = Array.isArray(data) ? data : data?.type === 'FeatureCollection' ? data.features : data ? [data] : []
  if (!Array.isArray(entries) || !entries.length) {
    const error = new Error('empty')
    if (data?.type === 'FeatureCollection') error.path = '.features'
    throw error
  }
  const ids = new Set()
  const features = entries.map((source, i) => {
    const isFeature = source?.type === 'Feature'
    const feature = isFeature ? source : { type: 'Feature', properties: {}, geometry: source }
    const id = feature.id ?? feature.properties?.id ?? i
    try {
      checkCRS(source)
      requireGeo((typeof id === 'string' || finite(id)) && !ids.has(id), 'id')
      ids.add(id)
      return { id, feature, parts: parts(feature.geometry, feature.properties?.radiusMeters) }
    } catch (error) {
      const base = Array.isArray(data) ? `[${i}]` : data?.type === 'FeatureCollection' ? `.features[${i}]` : ''
      const geometry = isFeature ? '.geometry' : ''
      const field = {
        id: feature.id == null ? '.properties.id' : '.id',
        crs: (source?.crs ? '' : geometry) + '.crs',
        geometry, radius: '.properties.radiusMeters',
      }[error.message] ?? (geometry + '.coordinates')
      error.path = base + field
      throw error
    }
  })
  // Put the wrap seam in the widest empty longitude gap. Nearby points
  // on opposite sides of 180° must remain neighbours after projection.
  const positions = f => f.parts.flatMap(p => p.rows.flat())
  const points = features.flatMap(positions)
  const xs = points.map(p => p[0]).sort((a, b) => a - b)
  let start = xs[0], gap = xs[0] + 360 - xs.at(-1)
  for (let i = 1; i < xs.length; i++) {
    if (xs[i] - xs[i-1] > gap) { gap = xs[i] - xs[i-1]; start = xs[i] }
  }
  for (const p of points) {
    p[0] = R * (p[0] < start ? p[0] + 360 : p[0]) * RAD
    p[1] = -R * Math.asinh(Math.tan(p[1] * RAD))
  }
  for (const f of features) f.bounds = bounds(positions(f))
  return { features, bounds: bounds(points), hasAreas: features.some(f => f.parts.some(p => p.kind === 'area')) }
}

// Store the offset in projected metres so a phone rotation or expansion
// changes the scale without moving the geographic centre.
export function viewport(bounds, width, height, zoom = 1, offsetX = 0, offsetY = 0) {
  const pad = 22
  const scale = zoom * Math.min(
    Math.max(1, width - 2 * pad) / (bounds.w || (bounds.h ? 1e-6 : 1000)),
    Math.max(1, height - 2 * pad) / (bounds.h || (bounds.w ? 1e-6 : 1000)))
  const cx = bounds.x - offsetX, cy = bounds.y - offsetY
  const X = x => width / 2 + (x - cx) * scale
  const Y = y => height / 2 + (y - cy) * scale
  const atLat = lat(cy)
  const atLng = (cx / R / RAD + 540) % 360 - 180
  const metresPerPixel = Math.cos(atLat * RAD) / scale
  const target = Math.max(12, Math.min(width - 151, 84)) * metresPerPixel
  const unit = Math.pow(10, Math.floor(Math.log10(target)))
  const metres = ([5, 2, 1].find(n => n * unit <= target) || 1) * unit
  return { X, Y, lat: atLat, lng: atLng, scale, metres, pixels: metres / metresPerPixel }
}
