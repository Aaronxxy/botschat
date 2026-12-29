function App() {
  const [bp, setBP] = useSavedState("bp", 10)
  const [capital, setCapital] = useSavedState("capital", 100000)
  const sample = [[1, 80], [-0.6, 40], [0.3, 120], [0.8, 60]]
  const calc = fee => {
    let cash = capital, peak = cash, dd = 0
    const curve = [cash]
    for (const [gross, turnover] of sample) {
      cash *= 1 + gross / 100 - turnover * fee / 1000000
      peak = Math.max(peak, cash)
      dd = Math.max(dd, 1 - cash / peak)
      curve.push(cash)
    }
    return { fee, cash, dd, curve }
  }
  const gross = calc(0), net = calc(bp)
  const money = n => '¥' + format(n, 2)
  const rows = net.curve.map((x, i) => ({ day: 'D' + i, gross: gross.curve[i], net: x }))
  return <Stack>
    <Heading icon="chart-line" title={tr("费率敏感性", "Trading costs")}
      subtitle={tr("四日复利 · 单边费率", "Four-day compounding · one-way fees")}
      aside={<Badge>{tr("模拟", "Example")}</Badge>} />
    <Grid min={112}>
      <Metric label={tr("期末资产", "Ending balance")} value={net.cash} prefix="¥" digits={2} tone="positive"/>
      <Metric label={tr("最大回撤", "Max drawdown")} value={net.dd * 100} unit="%" digits={2}/>
    </Grid>
    <LineChart data={rows} x="day" valueFormat={money}
      series={[{key:"gross", label:tr("扣费前", "Gross")}, {key:"net", label:tr("扣费后", "Net"), color:"var(--green)"}]} />
    <Divider/>
    <Slider label={tr("费率", "Fee")} min={0} max={40} step={1} value={bp} unit=" bp" onChange={setBP} />
    <Details title={tr("调整本金与对比场景", "Capital and scenarios")}>
      <NumberInput label={tr("初始资金", "Starting balance")} value={capital} min={1} max={1e9} unit="CNY" onChange={setCapital} />
      <Table data={[5,10,20].map(calc)} columns={[
        {key:"fee",label:"bp"}, {key:"cash",label:tr("期末资产","Balance"),render:money},
        {key:"dd",label:tr("回撤","Drawdown"),render:v=>format(v*100,2)+"%"}]} />
      <FollowUp prompt={tr("按当前本金 " + capital + " 元、费率 " + bp + " bp 解释第二日回撤。",
        "Explain the day-two drawdown for CNY " + capital + " at " + bp + " bp.")}>
        {tr("追问回撤原因", "Ask about the drawdown")}
      </FollowUp>
    </Details>
  </Stack>
}
