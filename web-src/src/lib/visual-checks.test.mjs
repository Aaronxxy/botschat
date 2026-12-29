import test from 'node:test'
import assert from 'node:assert/strict'
import { transform } from 'sucrase'
import { checkProps } from '../components/chat/visual/ui/checks.js'
import { contracts, recipes, visualGuides } from '../components/chat/visual/ui/catalog.js'
import { projectGeoJSON } from '../components/chat/visual/ui/geography.js'

const valid = (name, props) => assert.equal(checkProps(name, props), undefined)
const issue = (name, props, path) => {
  const result = checkProps(name, props)
  assert.equal(result?.[0], path)
  assert.equal(typeof result?.[1], 'string')
}
const onChange = () => {}
const sample = {
  Metric: { label: 'Distance', value: 0, unit:'km', digits:2 },
  GeoMap: { data: { type:'Point', coordinates:[114,30] } },
  Slider: { label:'Price', value:0.3, min:0, max:1, step:0.1, onChange },
  NumberInput: { label:'Basis', value:-1, step:'any', onChange },
  Select: { label:'Zone', options:[{label:'West',value:0},1], value:0, onChange },
  Segmented: { label:'Limit', options:[false, true], value:false, onChange },
  Table: { data:[{km:null},{km:0}], columns:[{key:'km',label:'Distance (km)'}] },
}

test('each checked component is documented with the same required fields and a compilable example', () => {
  const guides = visualGuides()
  assert.deepEqual(new Set(Object.values(recipes).flatMap(r => r.components)), new Set(Object.keys(contracts)))
  for (const [name, props] of Object.entries(sample)) {
    valid(name, props)
    const keys = Object.keys(contracts[name].required)
    assert(Object.values(guides).some(g => g.fields.includes(name+'('+keys.join(',')+')')))
    for (const field of keys) issue(name, { ...props, [field]:undefined }, field)
  }
  for (const { zh, en, example } of Object.values(guides)) {
    assert(zh && en && example.length < 280)
    transform('function App(){' + (example.startsWith('<') ? 'return ' : '') + example + '}', { transforms:['jsx'] })
  }
})

test('checked metric values and control limits are finite, explicit and consistent', () => {
  for (const value of ['123 km', '0', null, [], {}, NaN, Infinity, false]) issue('Metric',{ ...sample.Metric, value },'value')
  for (const digits of [-1, 0.5, 101]) issue('Metric', { ...sample.Metric, digits }, 'digits')
  issue('Metric', { ...sample.Metric, uni:'km' }, 'uni')
  issue('Metric', { ...sample.Metric, unit:5 }, 'unit')
  issue('Metric', { ...sample.Metric, label:' ' }, 'label')
  for (const step of [0, -1, 2, 0.2]) issue('Slider',{...sample.Slider, step},'step')
  issue('Slider',{...sample.Slider, min:1},'max')
  issue('Slider',{...sample.Slider, max:0.2},'value')
  issue('NumberInput',{...sample.NumberInput, min:0},'value')
  issue('NumberInput',{...sample.NumberInput, step:0},'step')
  issue('NumberInput',{...sample.NumberInput, onChange:'call me'},'onChange')
  valid('NumberInput',{...sample.NumberInput, value:0, max:0})
})

test('checked tables distinguish empty data, absent keys, null and zero', () => {
  valid('Table', { data:[] })
  valid('Table', { data:[], columns:['name'] })
  issue('Table', { data:'empty' },'data')
  issue('Table', { data:[{}, null] },'data[1]')
  issue('Table', { data:[{km:0}], columns:['km','km'] },'columns[1]')
  issue('Table', { data:[{km:0}], columns:[{ key:'missing' }] },'columns[0].key')
  issue('Table', { data:[{}], columns:['constructor'] },'columns[0]')
  issue('Table', { data:[{km:0}], columns:[{key:'km',render:true}] },'columns[0].render')
  issue('Select',{...sample.Select,options:[]},'options')
  issue('Select',{...sample.Select,options:[0,0]},'options[1]')
  issue('Select',{...sample.Select,options:[{value:0}]},'options[0].label')
  issue('Segmented',{...sample.Segmented,value:1},'value')
})

test('offline map errors identify the affected field without emitting coordinates', () => {
  const feature = geometry => ({type:'Feature', geometry})
  const point = (x,y) => ({type:'Point',coordinates:[x,y]})
  const ok = feature(point(114,30))
  const bad = feature(point(30,114))
  const expect = (data, path) => assert.throws(() => projectGeoJSON(data), e => e.path === path)
  expect({type:'FeatureCollection',features:[ok,bad]}, '.features[1].geometry.coordinates')
  expect([ok, { ...ok, properties:{radiusMeters:0} }], '[1].properties.radiusMeters')
  expect([ok, { ...bad, crs:'GCJ-02' }], '[1].crs')
  expect({ ...bad, crs:'EPSG:3857' }, '.crs')
  expect([{...ok,id:'1'},{...ok,id:'1'}], '[1].id')
  expect(feature({type:'Polygon',coordinates:[[[12,1],[12,2],[13,2],[13,1]]]}), '.geometry.coordinates')
  assert.equal(projectGeoJSON(ok).hasAreas,false)
})
