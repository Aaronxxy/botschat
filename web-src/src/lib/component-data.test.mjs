import { test } from 'node:test'
import assert from 'node:assert/strict'
import { axis, sortedRows, formatCell, shares } from '../components/chat/visual/ui/data.js'
import { projectGeoJSON, viewport } from '../components/chat/visual/ui/geography.js'

test('plot axes cover the data, preserve a zero baseline for bars, and distinguish narrow ranges', () => {
  for (const values of [[0], [-3, -3], [-15, -11], [1, 2, 3], [0.000001, 0.0000011],
    [50000, 50123], [100000, 100001], [100000000000, 100000000001], [-2, 0, 5]]) {
    for (const bars of [true, false]) {
      const scale = axis(values.concat([NaN, undefined, null]), bars)
      assert(scale.low < scale.high && scale.low <= Math.min(...values) && scale.high >= Math.max(...values))
      if (bars) assert(scale.low <= 0 && scale.high >= 0)
      assert.equal(new Set(scale.labels).size, scale.labels.length, String(scale.labels))
      assert(!scale.labels.some(s => /NaN|Infinity/.test(s)))
    }
  }
  const relative = axis([100000000000, 100000000001], false)
  assert.equal(relative.offset, 100000000000)
  assert.equal(relative.labels[0], '0')
  assert.equal(relative.labels.at(-1), '1')
  assert.equal(axis([null, undefined, '3', NaN], false), null)
})

test('share charts use one denominator, keep zeroes and reject unknown or negative data', () => {
  const parts = numbers => shares(numbers.map(n => ({ trips: n })), 'trips')
  assert.deepEqual(parts([0, 10, 30]), [{start:0,fraction:0}, {start:0,fraction:.25}, {start:.25,fraction:.75}])
  assert.equal(parts([276, 180, 96])[0].fraction, .5)
  for (const data of [[], [0, 0], [null, 12], [2, -1], [12, NaN], [1, Infinity]]) assert.equal(parts(data), null)
})

test('sorting a table does not reorder chart data or turn missing numbers into zero', () => {
  const rows = [2, 10, null, 0, -1].map(cost => ({ cost }))
  const sorted = dir => sortedRows(rows, 'cost', dir).map(d => d.cost)
  assert.deepEqual(sorted('asc'), [-1, 0, 2, 10, null])
  assert.deepEqual(sorted('desc'), [10, 2, 0, -1, null])
  assert.equal(rows[0].cost, 2)
  assert.equal(formatCell(0), 0)
  assert.equal(formatCell(null), '—')
  assert.equal(formatCell(false), 'false')
})

const geometry = (type, coordinates) => ({ type, coordinates })
const ring = [[0,0],[.03,0],[.03,.03],[0,.03],[0,0]]
const hole = [[.01,.01],[.02,.01],[.02,.02],[.01,.01]]
const island = [[.04,0],[.045,0],[.045,.01],[.04,0]]
const feature = (id, geometry, properties) => ({type:'Feature', id, geometry, properties})

test('fit a polygon with a hole and disconnected islands, using one scale without mutating the source', () => {
  const data = {type:'FeatureCollection',features:[feature('A',geometry('MultiPolygon', [[ring,hole],[island]]))]}
  const previous = JSON.stringify(data)
  const { features, bounds, hasAreas } = projectGeoJSON(data)
  assert.equal(hasAreas, true)
  assert.equal(features[0].id, 'A')
  assert.deepEqual(features[0].parts.map(p => p.rows.length), [2, 1])
  for (const [width, height] of [[180,210],[320,240],[900,300]]) {
    const { X, Y, pixels, metres } = viewport(bounds, width, height)
    assert(pixels > 0 && metres > 0)
    for (const {rows} of features[0].parts) for (const [x,y] of rows.flat()) {
      assert(X(x) >= 20 && X(x) <= width-20)
      assert(Y(y) >= 20 && Y(y) <= height-20)
    }
    assert(Y(-1) < Y(0))
    assert(Math.abs((Y(1000) - Y(0)) - (X(1000) - X(0))) < 1e-6)
  }
  assert.equal(JSON.stringify(data), previous)
})

test('zoomed and panned map keeps the same geographic centre across viewport changes', () => {
  const { bounds } = projectGeoJSON(geometry('Polygon', [ring]))
  const mobile = viewport(bounds, 210, 170, 4, 480, -600)
  const expanded = viewport(bounds, 850, 236, 4, 480, -600)
  assert.notEqual(mobile.scale, expanded.scale)
  assert.equal(mobile.lat, expanded.lat)
  assert.equal(mobile.lng, expanded.lng)
  assert.equal(expanded.X(bounds.x - 480), 425)
  assert.equal(mobile.Y(bounds.y + 600), 85)
})

test('map scale respects latitude, short antimeridian paths stay short and points are never invented fences', () => {
  const point = geometry('Point', [179.999,60])
  const only = projectGeoJSON(point)
  assert.equal(only.hasAreas, false)
  assert.equal(only.features[0].parts[0].kind, 'point')
  const view = viewport(only.bounds, 240, 200)
  assert.equal(view.X(only.bounds.x), 120)
  assert(Math.abs(view.lat - 60) < 1e-7)
  assert(Math.abs(view.metres / view.pixels * view.scale - .5) < 1e-7)
  const radius = projectGeoJSON(feature(0, point, {radiusMeters:500}))
  assert.equal(radius.hasAreas, true)
  assert(Math.abs(radius.bounds.w - 2000) < 1)
  assert(Math.abs(radius.bounds.h - 2000) < 1)
  const line = projectGeoJSON(geometry('LineString', [[179.99,0],[-179.99,0]]))
  assert(line.bounds.w > 2220 && line.bounds.w < 2230)
  assert.equal(line.hasAreas, false)
  assert.equal(line.features[0].parts[0].kind, 'line')
})

test('invalid, unsupported, missing and ambiguous geographies fail as a whole', () => {
  const p = geometry('Point',[0,0])
  for (const data of [null, {}, [], {type:'FeatureCollection',features:[]}, {type:'Point'}, 42,
    { ...p, crs:'GCJ-02' }, { ...p, crs:{properties:{name:'EPSG:3857'}} }, geometry('Point',[0,114]),
    geometry('Point',[0,NaN]), geometry('Point',['0',30]), geometry('Point',[185,3]),
    feature(1,p,{radiusMeters:-1}), feature(2,p,{radiusMeters:0}), [feature(0,p),feature(0,p)],
    geometry('Polygon',[]), geometry('Polygon',[ring.slice(1)]), geometry('Polygon',[Array(5).fill([3,1])]),
    geometry('LineString',[[3,1]]), geometry('MultiPolygon', [[ring],[hole.slice(1)]])]) {
    assert.throws(() => projectGeoJSON(data), JSON.stringify(data))
  }
})
