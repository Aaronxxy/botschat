function App() {
  const zones = [
    ["W", tr("西区 · 中央留空","West · exclusion"), 38, 276, "Polygon", [
      [[114.251,30.561],[114.259,30.565],[114.267,30.558],[114.270,30.546],[114.258,30.542],[114.249,30.550],[114.251,30.561]],
      [[114.254,30.554],[114.260,30.558],[114.264,30.552],[114.258,30.549],[114.254,30.554]]
    ]],
    ["E", tr("东区 · 两个片区","East · two areas"), 32, 180, "MultiPolygon", [
      [[[114.264,30.567],[114.278,30.568],[114.289,30.562],[114.277,30.555],[114.269,30.560],[114.264,30.567]]],
      [[[114.279,30.552],[114.286,30.556],[114.290,30.549],[114.282,30.545],[114.279,30.552]]]
    ]],
    ["S", tr("南区 · 半径 350 米","South · 350 m radius"), 14, 96, "Point", [114.275,30.543]]
  ]
  const [id, pick] = useState("W")
  const [measure, change] = useState("trips")
  const item = zones.find(zone => zone[0] === id)
  const data = zones.map(([id, name, trips, km, type, coordinates], i) => ({
    type: "Feature", id, geometry: {type, coordinates},
    properties: {name, radiusMeters: i === 2 ? 350 : undefined, color:["var(--blue)", "var(--green)", "var(--orange)"][i]}
  }))
  const rows = zones.map(([id, name, trips, km], i) => ({
    id, label:name.split(" · ")[0], trips, km, color:data[i].properties.color
  }))
  return <Stack gap={12}>
    <Heading icon="map-pin" title={tr("围栏覆盖", "Service zones")}
      subtitle={tr("点选围栏 · WGS84", "Select a zone for totals · WGS84")}
      aside={<Badge>{tr("模拟数据", "Sample")}</Badge>}/>
    <GeoMap data={data} value={id} onChange={pick}/>
    <Grid min={78}>
      <Metric label={tr("行程数", "Trips")} value={item[2]} unit={tr("次","")}/>
      <Metric label={tr("累计里程", "Distance")} value={item[3]} unit="km"/>
    </Grid>
    <Details title={tr("比较分区占比","Compare shares")}>
      <Segmented label={tr("比较指标","Compare by")} value={measure} onChange={change} options={[
        {value:"trips",label:tr("行程数","Trips")},{value:"km",label:tr("里程","Distance")}
      ]}/>
      <DonutChart data={rows} y={measure} selected={zones.indexOf(item)}
        onSelect={(index, row) => pick(row.id)} unit={measure === "trips" ? tr(" 次", " trips") : " km"}/>
    </Details>
  </Stack>
}
