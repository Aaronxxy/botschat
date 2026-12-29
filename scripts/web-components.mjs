// Run with the same arguments as scripts/web-perf.mjs (optionally a screenshot directory last).
// Uses a real embedded web build and a disposable loopback instance. No model or external account.
import assert from 'node:assert/strict'
import { runViews } from './visual-test.mjs'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

await runViews(async ({
  engine, browser, name, value, output, page, base, gid, api, route, post, runFixture,
  input, row, shell, waitView, settled, aligned, screenshot, messages, network, desktop,
}) => {
  const ask = await api(route, { text: '@研究助手 做一个曲奇义卖的计数器，每块 2 元。' })
  const ui = (jsx, title = '', checked) => '```pichat-ui ' + JSON.stringify({ title, checked }) + '\n' + jsx + '\n```'
  const basic = `function App() {
    const [n, setN] = useSavedState('qty', 13)
    const [price, setPrice] = useState(2)
    return <Stack>
      <Heading icon="cookie" title="曲奇义卖" subtitle="本场目标 100 元" aside={<Badge tone="positive">进行中</Badge>}/>
      <Grid>
        <Metric label="已筹金额" value={n * price} prefix="¥" digits={2} tone="positive"/>
        <Metric label="已售出" value={n} unit="块"/>
      </Grid>
      <Progress label="目标进度" value={n * price} />
      <Slider label="单价" value={price} onChange={setPrice} min={1} max={5} unit=" 元"/>
      <Row>
        <Button icon="plus" onClick={() => setN(n + 1)}>卖出一块</Button>
        <Button variant="secondary" onClick={() => setN(Math.max(0, n - 1))}>撤销</Button>
      </Row>
    </Stack>
  }`
  const item = await post('每卖出一块，金额和目标进度同步更新。\n\n' + ui(basic, '义卖试算'), {replyTo:ask.message.seq})

  const bar = row(item.seq)
  const view = shell(item.seq)
  await page.goto(base + '/#/g/' + gid)
  await waitView(item.seq)
  await view.getByText('¥26.00').waitFor()
  await view.getByRole('button', {name:'卖出一块'}).click()
  await view.getByText('¥28.00').waitFor()
  await aligned(item.seq)
  await screenshot('cookies')
  await page.setViewportSize({ width:390,height:844 })
  await settled(item.seq)
  await aligned(item.seq)
  await bar.locator('.visual-slot').evaluate(el => el.scrollIntoView({ block: 'center' }))
  await settled(item.seq)
  await screenshot('cookies-mobile')
  await view.getByRole('slider').press('ArrowRight')
  await view.getByText('¥42.00').waitFor()
  await view.getByRole('button', {name:'撤销'}).click()
  await view.getByText('¥39.00').waitFor()
  await view.getByRole('button', {name:'卖出一块'}).click()
  await view.getByText('¥42.00').waitFor()
  await page.waitForFunction(() => Object.values(sessionStorage).some(v => v.includes('"qty":14')))
  await page.reload()
  await waitView(item.seq)
  await view.getByText('¥28.00').waitFor()
  await bar.getByRole('button', { name: '查看源代码' }).click()
  assert.equal(await bar.locator('.visual-source code').innerText(), basic)
  await bar.getByRole('button', { name: '返回交互视图' }).click()
  console.log(engine + ' PASS sale, local click and responsive layout')

  const demo = name => readFileSync(new URL('../web-src/src/demo/' + name + '.jsx', import.meta.url), 'utf8')
  const report = await post('四日试算，可在本地切换费率。\n\n' + ui(demo('fees'), '单边成本', true))
  assert.equal(report.meta.visuals[0].checked, true)
  const costs = shell(report.seq)
  const toolbar = row(report.seq)
  const button = (target, name) => target.getByRole('button', { name, exact: true })
  const snap = async (seq, name) => {
    await row(seq).locator('.visual-slot').evaluate(el => el.scrollIntoView({ block: 'center' }))
    await settled(seq)
    await aligned(seq)
    const bounds = await shell(seq).locator('body').evaluate(n => [n.scrollWidth, n.clientWidth])
    assert(bounds[0] <= bounds[1]+1, name + ' overflow ' + bounds)
    if (output) await row(seq).locator('.visual-slot').screenshot({path:join(output, name + '.png')})
  }
  await waitView(report.seq)
  await costs.locator('.ui-metric').getByText('¥101,197.97').waitFor()
  await costs.locator('.ui-metric').getByText('0.64%').waitFor()
  for (const width of [320, 390, 768, 1440]) {
    await page.setViewportSize({width,height:930})
    await snap(report.seq, 'costs-' + width)
  }
  await costs.getByRole('slider', {name:'费率'}).press('ArrowRight')
  await costs.getByText('11 bp').waitFor()
  const chart = costs.getByRole('slider', { name:'选择数据点' })
  assert.equal(await chart.locator('text').first().getAttribute('text-anchor'), 'end')
  assert.equal(await chart.locator('path').first().getAttribute('stroke-width'), '2.4')
  await chart.press('Home')
  assert.match(await chart.getAttribute('aria-valuetext'), /D0 .*100,000/)
  const reset = button(toolbar,'重置交互视图')
  const resetTop = () => reset.evaluate(el => el.getBoundingClientRect().top)
  const anchor = await resetTop()
  const previous = await toolbar.locator('iframe.visual-frame').elementHandle()
  await button(toolbar,'展开交互视图').click()
  await costs.locator('summary').click()
  const principal = costs.getByRole('spinbutton')
  await principal.fill('0')
  await principal.blur()
  assert.equal(await principal.inputValue(), '1')
  await principal.fill('200000')
  await costs.getByText('¥202,395.94').first().waitFor()
  await settled(report.seq)
  await button(costs,'追问回撤原因').click()
  await toolbar.getByText('按当前本金 200000 元、费率 11 bp 解释第二日回撤。').waitFor()
  assert.equal(await input.inputValue(), '')
  await button(toolbar,'取消').click()
  await button(toolbar,'退出大图').click()
  await settled(report.seq)
  const top = await resetTop()
  assert(Math.abs(top - anchor) < 3, 'Toolbar moved after expanding details: ' + [anchor, top])
  await reset.click()
  await page.waitForFunction(el => !el.isConnected, previous)
  await previous.dispose()
  await waitView(report.seq)
  await costs.locator('.ui-metric').getByText('¥101,197.97').waitFor()
  await costs.getByText('10 bp', { exact:true }).waitFor()
  assert.equal(await costs.locator('details[open]').count(), 0)
  console.log(engine + ' PASS saved and transient state, chart, calculator, table, draft, reset')

  const request = (await api(route,{text:'@研究助手 看一下各个围栏的行程。',ignoreNew:true})).message
  const map = await runFixture(gid, request, item.author.id, prompt => {
    assert.match(prompt, /```pichat-ui/)
    assert.match(prompt, /GeoMap data=/)
    assert.doesNotMatch(prompt, /用户选了 Visualize|selected Visualize/)
    return '围栏覆盖使用模拟坐标。\n\n' + ui(demo('boundaries'), '围栏边界', true)
  })
  assert.equal(map.meta.visuals[0].jsx, demo('boundaries'))
  assert.equal(map.meta.visuals[0].checked, true)
  assert(!map.text.includes('GeoMap'))
  await waitView(map.seq)
  const geo = shell(map.seq)
  const features = geo.locator('.ui-map-feature')
  const zone = geo.getByRole('combobox', { name:'选择地理要素' })
  await zone.waitFor()
  assert.equal(await features.count(), 3)
  const west = features.first().locator('path')
  assert.equal(await west.getAttribute('fill-rule'), 'evenodd')
  assert.equal((await west.getAttribute('d')).split('M').length - 1, 2)
  assert.equal(await features.nth(1).locator('path').count(), 2)
  await geo.getByText('276km').waitFor()
  assert.equal(await geo.locator('.ui-issue').count(), 0)
  for (const width of [1440, 768, 390, 320]) {
    await page.setViewportSize({width,height:930})
    await snap(map.seq, 'map-' + width)
    const mapBottom = await geo.getByRole('img', { name:'离线地理图' }).evaluate(el => el.getBoundingClientRect().bottom)
    const buttonTop = await button(geo,'放大地图').evaluate(el => el.getBoundingClientRect().top)
    assert(buttonTop >= mapBottom - 1, 'Zoom buttons cover map data at ' + width)
  }
  await zone.selectOption('1')
  await geo.getByText('180km').waitFor()
  const before = await west.getAttribute('d')
  await button(geo,'放大地图').click()
  assert.notEqual(await west.getAttribute('d'), before)
  await geo.getByRole('img', { name:'离线地理图' }).press('ArrowLeft')
  const centre = () => geo.locator('.ui-map-info span').last().textContent()
  const location = await centre()
  await page.setViewportSize(desktop)
  await snap(map.seq, 'map-panned')
  assert.equal(await centre(), location)
  await page.setViewportSize({width:320,height:930})
  await settled(map.seq)
  await button(geo,'显示全图').click()
  assert.equal(await west.getAttribute('d'), before)
  await page.setViewportSize(desktop)
  await settled(map.seq)
  await features.nth(2).locator('path').click()
  await geo.getByText('96km').waitFor()
  assert.equal(await zone.inputValue(),'2')
  await page.emulateMedia({colorScheme:'dark'})
  await snap(map.seq,'map-night')
  await page.emulateMedia({colorScheme:'light'})
  await button(row(map.seq),'展开交互视图').click()
  await settled(map.seq)
  await geo.locator('summary').click()
  await geo.locator('.ui-donut-ring strong').getByText('16.7%').waitFor()
  // Opening the comparison grows the outer frame and recentres the dialog.
  await settled(map.seq)
  await button(geo,'里程').click()
  await geo.locator('.ui-donut-ring strong').getByText('17.4%').waitFor()
  await settled(map.seq)
  await geo.getByRole('button',{name:/东区 · 180 km/}).click()
  await geo.locator('.ui-donut-ring strong').getByText('32.6%').waitFor()
  assert.equal(await zone.inputValue(),'1')
  await geo.getByText('180km').waitFor()
  await zone.selectOption('0')
  await geo.locator('.ui-donut-ring strong').getByText('50%').waitFor()
  if (output) await geo.locator('#ui-root').screenshot({path:join(output,'map-linked.png')})
  await button(row(map.seq),'退出大图').click()
  console.log(engine + ' PASS linked map and category shares')
  console.log(engine + ' PASS responsive map with exclusions, islands, radius, pan, zoom, linked figures')

  if (engine !== 'firefox') {
    await api('/me', {lang: 'en'}, false, 'PATCH')
    const mobile = await browser.newContext({
      locale:'en-US',hasTouch:true,isMobile:true,colorScheme:'dark',viewport:{width:375,height:850},
    })
    await mobile.addCookies([{url:base,name,value,httpOnly:true}])
    const phone = await mobile.newPage()
    phone.setDefaultTimeout(15000)
    await phone.addInitScript(() => {
      if (self === top) {
        localStorage.setItem('pichat:session', '1')
        localStorage.setItem('pichat:lang', 'en')
      }
    })
    await phone.goto(base + '/#/g/' + gid)
    const mobileMap = phone.locator('main [data-seq="' + map.seq + '"]')
    const target = mobileMap.frameLocator('iframe.visual-frame').frameLocator('iframe')
    await mobileMap.locator('.visual-slot').scrollIntoViewIfNeeded()
    await target.getByText('Service zones').waitFor()
    await target.locator('.ui-map-feature').last().locator('path').tap()
    await target.getByText('96km').waitFor()
    await button(target,'Zoom in').tap()
    await button(target,'Fit map').tap()
    assert.equal(await target.locator('html').evaluate(el => el.scrollWidth <= el.clientWidth), true)
    if (output) await mobileMap.locator('.visual-slot').screenshot({path:join(output,'touch-map.png')})
    await mobile.close()
    await api('/me', {lang: 'zh'}, false, 'PATCH')
    console.log(engine + ' PASS English, dark, touch, tap, zoom and fit')
  }

  const panel = await post('切换指标。\n\n' + ui(`export default function App() {
    const h=42
    const [key,pick]=useState('A')
    const [all,toggle]=useState(false)
    const [query,search]=useState('')
    const items=[{id:'甲', A:-1, B:4},{id:'乙', A:3, B:0},{id:'丙', A:2, B:9}]
    const data=all ? items.filter(row=>row.id.includes(query)) : []
    return <Stack>
      <Heading title="比较" aside={<Badge>{h}</Badge>}/>
      <Segmented label="字段" options={["A","B"]} value={key} onChange={pick}/>
      <Toggle label="显示记录" value={all} onChange={toggle}/>
      <Select label="选择字段" value={key} onChange={pick} options={["A","B"]}/>
      <Input label="筛选" value={query} onChange={search}/>
      <Tabs items={[{label:"柱形",content:<BarChart x="id" y={key} data={data}/>},
        {label:"面积",content:<AreaChart x="id" y={key} data={data}/>}]} />
      <Table data={data} columns={["id",key]} limit={2}/>
    </Stack>
  }`))
  await waitView(panel.seq)
  const panes = shell(panel.seq)
  await panes.getByText('暂无可展示的记录').waitFor()
  await panes.getByRole('switch').click()
  await panes.locator('.ui-chart rect').first().waitFor()
  assert.equal(await panes.locator('.ui-chart rect').count(), 3)
  const table = panes.locator('tbody tr')
  assert.equal(await table.count(), 2)
  await panes.locator('th button').nth(1).click()
  assert.equal(await table.first().locator('td').first().innerText(),'甲')
  await panes.locator('th button').nth(1).click()
  assert.equal(await table.first().locator('td').first().innerText(),'乙')
  await panes.getByRole('button',{name:/查看全部/}).click()
  assert.equal(await table.count(), 3)
  const field = panes.getByRole('combobox', { name:'选择字段' })
  const segments = panes.getByRole('group', { name:'字段', exact:true })
  await field.selectOption('1')
  assert.equal(await button(segments,'B').getAttribute('aria-pressed'), 'true')
  await button(segments,'A').click()
  assert.equal(await field.inputValue(), '0')
  await button(segments,'B').click()
  await button(panes,'面积').click()
  await panes.locator('.ui-chart linearGradient').waitFor({state:'attached'})
  await panes.getByRole('textbox').fill('丙')
  assert.match(await panes.getByRole('slider').getAttribute('aria-valuetext'), /丙 · B 9/)
  assert.equal(await table.count(),1)
  const axisWidth = await panes.locator('.ui-chart svg').evaluate(svg => [svg.viewBox.baseVal.width,svg.parentElement.clientWidth])
  assert(Math.abs(axisWidth[0]-axisWidth[1])<1)
  console.log(engine + ' PASS initially empty data, filter, linked table, tabs, bar and area')

  const noGeometry = await post('边界资料缺失。\n' + ui('<Stack><GeoMap data={[]}/><GeoMap data={{type:"Point",coordinates:[114,30]}}/></Stack>'))
  await waitView(noGeometry.seq)
  await shell(noGeometry.seq).getByText(/缺少地理数据/).waitFor()
  await shell(noGeometry.seq).getByText(/仅有点或线/).waitFor()
  assert.equal(await shell(noGeometry.seq).locator('.ui-map-feature path').count(),0)

  const literal = '</script><b>@all</b>'
  const quoted = await post('内容作为纯文字显示。\n' + ui('return <Text>{' + JSON.stringify(literal) + '}</Text>'))
  await waitView(quoted.seq)
  await shell(quoted.seq).getByText(literal).waitFor()
  assert.equal(await shell(quoted.seq).locator('b').count(), 0)
  assert(!quoted.mentions?.length)
  assert.equal(await page.evaluate(() => typeof window.__pichatUI),'undefined')
  const isolation = await shell(quoted.seq).locator('body').evaluate(() => {
    const denied = fn => { try { fn(); return false } catch { return true } }
    return [self.origin, denied(()=>top.document), denied(()=>localStorage.length), typeof window.__pichatUI]
  })
  assert.deepEqual(isolation,['null',true,true,'undefined'])
  assert(!messages.some(m => m !== 'Script error.'), messages.join(', '))
  const human = (await api(route, {text:ui('<Text>普通示例</Text>'),ignoreNew:true})).message
  await row(human.seq).getByText(/普通示例/).waitFor()
  assert.equal(await row(human.seq).locator('iframe').count(),0)
  const blocked = await post('需要离线数据。\n' + ui('function App(){ useEffect(()=>{fetch("' + base + '/visual-test-denied").catch(()=>{})},[]); return <Text>静态说明</Text>}'))
  await row(blocked.seq).locator('.visual-slot').scrollIntoViewIfNeeded()
  await row(blocked.seq).getByText(/被禁止的外部资源/).waitFor()
  assert(!network.some(u => u.endsWith('/visual-test-denied') || (/^https?:/.test(u) && !u.startsWith(base+'/'))))
  const invalid = await post('正文保留。\n' + ui('function App(){return <Text>broken'))
  const bad = row(invalid.seq)
  await bad.locator('.visual-slot').scrollIntoViewIfNeeded()
  await bad.getByText(/交互脚本运行出错/).waitFor()
  await button(bad,'重试').click()
  await bad.getByText(/交互脚本运行出错/).waitFor()
  await bad.getByText(/正文保留/).waitFor()
  await button(bad,'查看源代码').click()
  assert.match(await bad.locator('pre').innerText(),/broken/)
  console.log(engine + ' PASS missing geometry, escaped source, isolated frame, human code, denied network, error and retry')

  await page.goto(base + '/#/me')
  await page.getByRole('switch', { name:'自动运行交互视图' }).click()
  await page.goto(base + '/#/g/' + gid)
  await toolbar.locator('.visual-slot').scrollIntoViewIfNeeded()
  await button(toolbar,'运行此视图').waitFor()
  assert.equal(await page.locator('main iframe.visual-frame').count(),0)
  await button(toolbar,'查看源代码').click()
  assert.match(await toolbar.locator('pre').innerText(), /LineChart/)
  assert.equal(await page.locator('main iframe.visual-frame').count(),0)
  await button(toolbar,'返回交互视图').click()
  await button(toolbar,'运行此视图').click()
  await waitView(report.seq)
  await costs.getByText('费率敏感性').waitFor()
  console.log(engine + ' PASS inspect before running and manual opt-in')
})
