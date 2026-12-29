// Same arguments as web-components.mjs. Real server, listener and sandbox,
// deterministic stand-in for model output, no production or third-party data.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { runViews } from './visual-test.mjs'
import { visualGuides } from '../web-src/src/components/chat/visual/ui/catalog.js'

await runViews(async ({
  engine, output, page, base, gid, api, route, post, runFixture, input, row, shell,
  waitView, settled, aligned, messages, network,
}) => {
  const checked = (code, title) => '```pichat-ui ' + JSON.stringify({ checked: true, title }) + '\n' + code + '\n```'
  const send = (code, title) => post(title + ' · 模拟数据\n' + checked(code, title))
  async function snap(seq, name) {
    const el = row(seq).locator('.visual-slot')
    await el.scrollIntoViewIfNeeded()
    await settled(seq)
    await aligned(seq)
    const fits = await shell(seq).locator('body').evaluate(n => n.scrollWidth <= n.clientWidth + 1)
    assert(fits, 'content wider than frame: ' + name)
    if (output) await el.screenshot({ path: join(output, name + '.png') })
  }
  const field = (view, key) => ({
    async waitFor() {
      const detail = view.locator('.ui-issue details').filter({ has: view.getByText(key, {exact:true}) }).first()
      await detail.waitFor()
      if (await detail.getAttribute('open') === null) await detail.locator('summary').click()
      await detail.getByText(key,{exact:true}).waitFor()
    },
  })
  const bot = (await post('可以开始。')).author
  const ask = (await api(route, { text: '@研究助手 可视化一下围栏，展示行程、里程。', ignoreNew:true })).message
  const zones = readFileSync(new URL('../web-src/src/demo/boundaries.jsx', import.meta.url), 'utf8')
  const typo = zones.replace(/<Metric label=\{tr\("累计里程"/, '<Metirc label={tr("累计里程"')
  assert.notEqual(typo, zones)
  const map = await runFixture(gid, ask, bot.id, prompt => {
    assert.match(prompt, /```pichat-ui \{"checked":true\}/)
    assert.match(prompt, /properties.radiusMeters/)
    return '三个模拟围栏共 84 次行程。点选区域可查看分区记录。\n' + checked(typo, '围栏覆盖')
  })
  assert.equal(map.meta.visuals[0].checked, true)
  assert.equal(map.meta.visuals[0].jsx, zones)
  assert.equal(map.meta.visuals[0].originalJsx, typo)
  assert.equal(map.meta.visuals[0].repairs, 1)
  // Simulate a successful response that never starts the sandbox. Let the
  // production timeout expire: one device-only restart, no agent invocation.
  let loads=0
  const framePath=base+'/static/visualize.html'
  await page.route(framePath, r=>++loads===1 ? r.fulfill({status:200, contentType:'text/html',body:'<!doctype html><title>idle</title>'}) : r.continue())
  await page.goto(base + '/#/g/' + gid)
  await row(map.seq).locator('.visual-slot').scrollIntoViewIfNeeded()
  await row(map.seq).locator('iframe.visual-frame:not([data-pending])').waitFor({timeout:40000})
  assert.equal(loads,2)
  await page.unroute(framePath)
  assert.equal((await api(route,undefined,false,'GET')).messages.at(-1).seq,map.seq)
  console.log(engine,'PASS transient sandbox timeout recovers on this device once without a new message')
  await waitView(map.seq)
  const geo = shell(map.seq)
  const regions = geo.locator('.ui-map-feature')
  assert.equal(await regions.count(), 3)
  assert.equal(await regions.nth(1).locator('path').count(), 2)
  const select = geo.getByRole('combobox', { name: '选择地理要素' })
  await select.selectOption({ index: 1 })
  await geo.getByText('32次').waitFor()
  await geo.getByText('180km').waitFor()
  assert.equal(await geo.locator('.ui-issue').count(), 0)
  await row(map.seq).getByRole('button',{name:'查看源代码'}).click()
  assert.ok(!(await row(map.seq).locator('pre').innerText()).includes('Metirc'))
  await row(map.seq).getByRole('button',{name:'查看原始源码'}).click()
  assert.ok((await row(map.seq).locator('pre').innerText()).includes('Metirc'))
  await row(map.seq).getByRole('button',{name:'返回交互视图'}).click()
  await geo.getByText('180km').waitFor()
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 940 })
    await snap(map.seq, 'geofence-' + width)
  }
  await select.selectOption({ index: 2 })
  await geo.getByText('14次').waitFor()
  await geo.getByRole('button', { name: '放大地图' }).click()
  await geo.getByRole('button', { name: '显示全图' }).click()
  console.log(engine, 'PASS listener → checked message → 3 working regions, typo fixed in place before publication')
  const calc = await send(`function App() {
    const [cash,set] = useState(10000)
    return <Stack>
      <Heading title="盘后核账" subtitle="示例 · 入金试算，不修改原账单"/>
      <Metric label="账面增加" value={12000} unit="元"/>
      <Slider label="假设净入金" value={cash} min={0} max={12000} step={1000} unit="元" onChange={set}/>
      <Grid>
        <Metric label="试算盈利" value={12000-cash} unit="元"/>
        <Metric label="试算收益率" value={cash===10000 ? "PRIVATE_VALUE" : (12000-cash)/100} unit="%"/>
      </Grid>
      <Note>以期初 1 万元为基准。未核实的入金不能作为实收盈利。</Note>
    </Stack>
  }`, '入金与盈利')
  await waitView(calc.seq)
  const cash = shell(calc.seq)
  await field(cash, 'Metric.value').waitFor()
  await cash.getByText('2,000元', { exact:true }).waitFor()
  await snap(calc.seq, 'estimate-warning')
  await input.fill('已有的草稿')
  const head = async () => (await api(route, undefined, false, 'GET')).messages.at(-1).seq
  await cash.getByRole('button', { name: '请 Agent 修复' }).click()
  const draft = row(calc.seq).getByRole('region', { name: '追问草稿' })
  await draft.waitFor()
  const draftText = await draft.innerText()
  assert.match(draftText, /Metric\.value/)
  assert.doesNotMatch(draftText, /PRIVATE_VALUE|12000|10000|期初|已有的草稿/)
  assert.equal(await head(), calc.seq)
  assert.equal(await input.inputValue(), '已有的草稿')
  await draft.getByRole('button', { name: '取消' }).click()
  await input.fill('')
  await cash.getByRole('slider').press('ArrowRight')
  await cash.getByText('1,000元', { exact:true }).waitFor()
  await cash.getByText('10%', { exact:true }).waitFor()
  assert.equal(await cash.locator('.ui-issue').count(), 0)
  await snap(calc.seq, 'estimate-recovered')
  console.log(engine, 'PASS private repair draft, local calculation, recovery without retry')

  const corrected = await send('<Stack><Metric label="总单数" value={84} unit="单"/><Table data={[{area:"南区",km:158}]} columns={["area","distance"]}/></Stack>', '分区表')
  await waitView(corrected.seq)
  await shell(corrected.seq).getByText('84单').waitFor()
  await shell(corrected.seq).getByRole('cell',{name:'158'}).waitFor()
  assert.equal(await shell(corrected.seq).locator('.ui-issue').count(),0)
  assert.equal(corrected.meta.visuals[0].repairs,1)
  assert.equal(await head(),corrected.seq)
  await snap(corrected.seq,'corrected')
  // Open the same result in three isolated clients. They all see the single
  // saved correction and never issue a repair command when rendering history.
  const cookies=await page.context().cookies()
  const requests=[]
  await Promise.all([360,768,1280].map(async width=>{
    const ctx=await page.context().browser().newContext({viewport:{width,height:900},locale:'zh-CN'})
    try {
      await ctx.addCookies(cookies)
      const client=await ctx.newPage()
      client.setDefaultTimeout(26000)
      await client.addInitScript(()=>{if(self===top){localStorage.setItem('pichat:session','1');localStorage.setItem('pichat:lang','zh')}})
      client.on('request',r=>{if(r.method()==='POST' && (r.url().endsWith('/messages')||r.url().includes('repair')))requests.push(r.url())})
      await client.goto(base+'/#/g/'+gid)
      const here=client.locator('main [data-seq="'+corrected.seq+'"]')
      await here.locator('.visual-slot').scrollIntoViewIfNeeded()
      await here.frameLocator('.visual-frame').frameLocator('iframe').getByRole('cell',{name:'158'}).waitFor()
      await here.getByRole('button',{name:'查看源代码'}).click()
      await here.getByRole('button',{name:'查看原始源码'}).click()
      assert.match(await here.locator('pre').innerText(),/distance/)
    } finally {await ctx.close()}
  }))
  assert.equal(await head(),corrected.seq)
  assert.deepEqual(requests,[])
  console.log(engine, 'PASS three clients read one repaired table at original slot, no chat round trip')

  const records = await send(`<Stack>
    <Table caption="分区里程" data={[{zone:"A",km:2},{zone:"B",km:1}]} columns={["zone",{key:"km",label:"里程 (km)"}]}/>
    <Table data={[{km:8}]} columns={["missing"]}/>
    <Table data={[{km:8}]} columns={[{key:"km", render(){throw Error("secret rendering error")}}]}/>
    <GeoMap data={{type:"FeatureCollection",features:[{type:"Feature",geometry:{type:"Point",coordinates:[30,114]}}]}}/>
    <Metric label="行程数" value={84} unit="次"/>
  </Stack>`, '里程明细')
  await waitView(records.seq)
  const table = shell(records.seq)
  await field(table, 'Table.columns[0]').waitFor()
  await field(table, 'Table.columns[0].render').waitFor()
  await field(table, 'GeoMap.data.features[0].geometry.coordinates').waitFor()
  await table.getByText('84次').waitFor()
  assert.equal(await table.locator('.ui-issue').count(), 3)
  assert.doesNotMatch(await table.locator('body').innerText(), /secret rendering error/)
  await table.getByRole('button', { name:'里程 (km)' }).click()
  assert.equal(await table.locator('tbody tr td').first().innerText(), 'B')
  await snap(records.seq, 'rows')
  console.log(engine, 'PASS field paths, render exception boundary, sibling table sort and totals')

  const interactions = await send(`function App(){
    const [n,set]=useState(3)
    const notHere = null
    return <Stack>
      <Metric label="引用了缺失的字段" value={notHere.distance}/>
      <Slider label="失败的同步操作" min={0} max={10} value={2} onChange={()=>{throw Error("LOCAL_SECRET")}}/>
      <Table data={[{km:1}]} onSelect={async()=>{throw Error("LOCAL_SECRET")}}/>
      <Metric label={\`试算 · \${n}\`} value={n * 2} unit="km"/>
      <Button onClick={()=>set(n+1)}>增加</Button>
    </Stack>
  }`, '操作异常')
  await waitView(interactions.seq)
  const active = shell(interactions.seq)
  await field(active, 'Metric.value').waitFor()
  await active.getByRole('slider').press('ArrowRight')
  await field(active,'Slider.onChange').waitFor()
  await active.getByRole('button', {name:'查看 1'}).click()
  await field(active,'Table.onSelect').waitFor()
  await active.getByRole('button',{name:'增加'}).click()
  await active.getByText('8km').waitFor()
  await active.getByText('试算 · 4').waitFor()
  assert.doesNotMatch(await active.locator('body').innerText(), /LOCAL_SECRET/)
  console.log(engine, 'PASS throwing prop expression, sync and async callbacks, surviving local state')

  const closed = await send('function App() { return <Text>自动闭合', '缺少结束标签')
  await waitView(closed.seq)
  await shell(closed.seq).getByText('自动闭合').waitFor()
  const syntax = await send('function App() { return <Text>broken{missing(', '语法错误')
  const failed = row(syntax.seq)
  // Error views have no ready iframe. Activate the same lazy slot that
  // waitView normally scrolls to before looking for a terminal result.
  await failed.locator('.visual-slot').scrollIntoViewIfNeeded()
  await failed.getByText(/交互脚本运行出错/).waitFor()
  await failed.getByRole('button',{name:'请 Agent 修复'}).click()
  const repair = failed.getByRole('region',{name:'追问草稿'})
  await repair.waitFor()
  assert.match(await repair.innerText(),/请修复这条消息/)
  assert.doesNotMatch(await repair.innerText(),/broken|JSX/)
  assert.equal(await head(),syntax.seq)
  await failed.getByRole('button',{name:'查看源代码'}).click()
  await failed.locator('pre').getByText(/broken/).waitFor()
  console.log(engine, 'PASS syntax error preserves reply and source, offers a review-only draft')

  const legacy = await post('兼容性\n```pichat-ui\n' + `function App(){
    function Local(){return <Text>自定义组件</Text>}
    const literal = "<NotATag/>"
    const Box = { Title: () => <Text>{literal}</Text> }
    return <Stack><Local/><Box.Title/><Metric label="文本金额" value="¥1,000"/><Metirc/></Stack>
  }` + '\n```')
  await waitView(legacy.seq)
  const prior = shell(legacy.seq)
  await prior.getByText('自定义组件').waitFor()
  await prior.getByText('<NotATag/>').waitFor()
  await prior.getByText('¥1,000').waitFor()
  await field(prior, 'Metirc').waitFor()
  const mismatch = await send(`<Stack>
    <GeoMap data={{type:"Point",coordinates:[114,30]}} value={"not-a-feature"}/>
    <Metric label="首行" value={0}/>
  </Stack>`, '核对编号')
  await waitView(mismatch.seq)
  await field(shell(mismatch.seq),'GeoMap.value').waitFor()
  assert.equal(await shell(mismatch.seq).locator('.ui-map-feature').count(),0)
  await shell(mismatch.seq).getByText('0',{exact:true}).waitFor()

  for (const [name, guide] of Object.entries(visualGuides())) {
    const example = await send(guide.example, name)
    await waitView(example.seq)
    const actual = shell(example.seq)
    assert.equal(await actual.locator('.ui-issue').count(),0)
    if (name === 'map') await actual.locator('.ui-map-feature path').waitFor()
    if (name === 'table') assert.equal(await actual.locator('tbody tr').count(),2)
    if (name === 'estimate') {
      await actual.getByRole('slider').press('ArrowRight')
      await actual.getByText('6 CNY').waitFor()
    }
  }
  console.log(engine, 'PASS unmatched map ID, all standalone guide examples in the real sandbox')
  assert(!network.some(x => /^https?:/.test(x) && !x.startsWith(base + '/')))
  assert(!messages.some(m => m !== 'Script error.'), messages.join(', '))
  console.log(engine, 'PASS existing display strings and local helpers, no outbound requests')
})
