// This is the source for both the sandbox's checked JSX props and the
// listener's small, per-question hints. Regenerate with node scripts/visual-guides.mjs.
// Required and optional props are separate so a missing field never becomes a zero.
const input = { label: 'text', value: 'number', onChange: 'handler' }
const limits = { min: 'number', max: 'number', step: 'number', unit: 'string', disabled: 'boolean' }
const choice = { label: 'text', options: 'choices', value: 'choice', onChange: 'handler' }

export const contracts = {
  GeoMap: {
    required: { data: 'geo' },
    optional: { label: 'text', value: 'id', onChange: 'handler', onSelect: 'handler', height: 'positive', color: 'color' },
  },
  Metric: {
    required: { label: 'text', value: 'number' },
    optional: { unit: 'string', prefix: 'string', hint: 'string', tone: 'string', digits: 'digits' },
  },
  Slider: {
    required: { ...input, min: 'number', max: 'number' },
    optional: { step: 'positive', unit: 'string', disabled: 'boolean', display: 'string' },
  },
  NumberInput: {
    required: input,
    optional: { ...limits, step: 'step' },
  },
  Table: {
    required: { data: 'rows' },
    optional: { columns: 'columns', caption: 'string', limit: 'limit', sortable: 'boolean', onSelect: 'handler' },
  },
  Select: { required: choice, optional: { disabled: 'boolean' } },
  Segmented: { required: choice, optional: {} },
}

// Only the applicable recipes are injected. Each example is valid JSX using
// deliberately small sample data. Never paste a whole catalogue into a turn.
export const recipes = {
  map: {
    match: /(?:围栏|地理边界|经纬度|轨迹|地图|空间分布|GeoMap|地理位置|geofenc|geojson|\b(?:maps?|polygons?|gps|trajector(?:y|ies))\b)/i,
    components: ['GeoMap', 'Metric'],
    zh: '地图为主，先从授权附件或项目核对坐标系，在代码中定义 geojson。WGS84 经度在前，纬度在后。Polygon/MultiPolygon 保留孔洞和分区，圆形用 Point 和 properties.radiusMeters（米）。仅中心点标为点位，只有数量说明缺边界，不画点阵。轨迹按顺序连线。离线无底图，禁止外传位置。按要素 id 联动明细，数值与单位分开。',
    en: 'Lead with a map. Check authorized files and CRS. Define geojson in the block. WGS84 longitude first. Keep Polygon/MultiPolygon holes and parts. Circles need Point and properties.radiusMeters in metres. Label centres alone as points. For counts alone state what geometry is missing and never draw a dot grid. Keep paths in order. Offline, no basemap or external geolocation. Link details by feature id. Separate units from numbers.',
    example: 'const geojson={type:"Feature",properties:{name:tr("模拟围栏","Sample fence"),radiusMeters:350},geometry:{type:"Point",coordinates:[0,0]}};return <GeoMap data={geojson}/>',
  },
  estimate: {
    match: /(?:试算|测算|调参|滑[块杆]|敏感性分析|模拟收益|入金|复利|回报率|收益率|盈亏|盈利|只赚|费率|利率|NumberInput|Metric\.value|what[- ]if|simulat(?:e|ion)|compound interest|\b(?:sliders?|deposits?|profit|sensitivity|calculators?)\b)/i,
    components: ['Metric', 'Slider', 'NumberInput'],
    zh: '试算与原始数字分开，说明基准、公式和单位。value 传有限数字，单位写在 unit，比例转成百分数时乘 100。缺数、分母为零时用 Note 说明，勿补零。滑块须有上下限和正步长。',
    en: 'Separate estimates from observed amounts. State baseline, formula and units. Use finite numeric value, a separate unit and percentage points for %. For missing data or zero denominators use Note, never zero-fill. Set slider bounds and a positive step.',
    example: 'const [n,set]=useState(2);return <Stack><Slider label={tr("数量","Quantity")} min={1} max={10} step={1} value={n} onChange={set}/><Metric label={tr("试算总价","Estimated total")} value={2*n} unit=" CNY"/></Stack>',
  },
  table: {
    match: /(?:表格|表头|明细|逐项|逐笔|排行|筛选|排序|多列|对照表|对比表|数据表|\b(?:tables?|segmented|leaderboards?|rankings?|sort(?:able|ed|ing)?|filter(?:s|able|ed|ing)?|itemi[sz]ed)\b)/i,
    components: ['Table', 'Select', 'Segmented'],
    zh: '明细或多列比较用可排序表。data 是对象数组，columns 用真实键或 {key,label}，单位放表头，缺失用 null。筛选用 options 数组，联动后区分空结果和零值。',
    en: 'Use a sortable table for records or multi-column comparisons. Supply an array of rows, real keys or {key,label} columns, units in headings and null for missing cells. Filters take options arrays. Distinguish empty results from zero.',
    example: '<Table data={[{id:1,km:3},{id:2,km:1}]} columns={["id",{key:"km",label:tr("里程 (km)","Distance (km)")}]} />',
  },
}

export function visualGuides() {
  const guides = {}
  for (const [name, recipe] of Object.entries(recipes)) {
    const fields = recipe.components.map(key => key + '(' + Object.keys(contracts[key].required).join(',') + ')').join(' ')
    guides[name] = { pattern: recipe.match.source, fields, zh: recipe.zh, en: recipe.en, example: recipe.example }
  }
  return guides
}
