// Run with the same arguments as scripts/web-perf.mjs (optionally a screenshot directory last).
// Uses a real embedded web build and a disposable loopback instance. No model or external account.
import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { once } from 'node:events'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { pathToFileURL } from 'node:url'

const [binary, playwright, chrome, output] = process.argv.slice(2)
assert(binary && playwright && chrome, 'node scripts/web-visuals.mjs ./pichat /path/to/playwright-core/index.mjs /path/to/chrome [output-dir]')
const engines = await import(pathToFileURL(resolve(playwright)))
const engine = process.env.PICHAT_TEST_BROWSER || 'chromium'
const socket = createServer().listen(0, '127.0.0.1')
await once(socket, 'listening')
const host = '127.0.0.1:' + socket.address().port
await new Promise(done => socket.close(done))
const base = 'http://' + host
const dir = mkdtempSync(join(tmpdir(), 'pichat-visuals-'))
const env = { PATH: process.env.PATH, HOME: dir, TMPDIR: dir, LANG: 'C.UTF-8' }
const args = ['--data', dir, '--listen', host, '--public-url', base, '--update', 'off']
const fence = (html, meta = {}) => '```pichat-visualize ' + JSON.stringify(meta) + '\n' + html + '\n```'
const example = name => readFileSync(new URL('../web-src/src/demo/' + name + '.html', import.meta.url), 'utf8')
const sample = example('holding-period')
const growth = example('compound-growth')
let server, browser, page, cookie, token
async function api(path, body, agent = false, method = 'POST') {
  const multipart = body instanceof FormData
  const r = await fetch(base + '/api/v1' + path, {
    method,
    headers: {
      ...(agent ? { Authorization: 'Bearer ' + token } : { Origin: base, Cookie: cookie || '' }),
      ...(!multipart && body ? { 'Content-Type': 'application/json' } : {}),
    },
    body: multipart ? body : JSON.stringify(body),
  })
  if (r.headers.has('set-cookie') && !agent) cookie = r.headers.get('set-cookie').split(';')[0]
  assert(r.ok, path + ' ' + r.status + (!r.ok ? ' ' + await r.text() : ''))
  return r.json()
}
async function screenshot(name) {
  if (output) await page.screenshot({ path: join(output, name + '.png') })
}
const messages = []

// Exercise real run tokens, skill prompting, transfer, final-answer delivery
// and the server-side parser. Only the model itself is replaced by a fixture.
async function runFixture(gid, msg, agentId, respond) {
  const state = join(dir, 'listener'), root = join(dir, 'working')
  process.env.PICHAT_HOME = state
  process.env.PICHAT_CODEX_BIN = process.execPath
  process.env.CODEX_HOME = join(dir, 'codex')
  const { Listener } = await import('../listener/pichat-listen.mjs')
  const config = { server:base, agentId, agent:'codex', maxTier:'project', dir:root, binds:{[gid]:root} }
  mkdirSync(join(state,'runs'),{recursive:true})
  mkdirSync(root,{recursive:true})
  writeFileSync(join(state,'config.json'),JSON.stringify(config))
  const listener = new Listener({ name:'sample', dir:state, token, config })
  listener.refreshModels = () => {}
  let received
  listener.runWithSession = async ({ prompt }) => {
    received = prompt.full
    assert.match(received,/pichat-visualize/)
    return { ok:true, text:respond(received,root) }
  }
  await listener.runJob({ groupId:gid, lastSeq:msg.seq })
  assert(received,'listener did not start')
  const reply = (await api('/groups/' + gid + '/messages',undefined,false,'GET')).messages.at(-1)
  assert.equal(reply.replyTo,msg.seq)
  assert.equal(reply.meta?.type,'visual')
  assert(!JSON.stringify(reply).includes(root))
  return reply
}
try {
  const code = execFileSync(resolve(binary), ['admin-link', ...args], { env, encoding: 'utf8' }).trim().split('/').at(-1)
  server = spawn(resolve(binary), ['serve', ...args], { env, stdio: 'ignore' })
  for (let i = 0; i < 100; i++) {
    if (await fetch(base + '/healthz').then(r => r.ok, () => false)) break
    await sleep(100)
  }
  await api('/auth/redeem', { code, name: 'tester', displayName: '研究员', password: 'local-test-only123' })
  const gid = (await api('/groups', { name: '策略研究' })).group.id
  const invite = await api('/pairing-codes', { groupId: gid })
  token = (await api('/pair', { code: invite.code, name: '研究助手', platform: 'codex' })).token
  const route = '/groups/' + gid + '/messages'
  const post = async (text, extras = {}) => (await api(route, { text, ignoreNew: true, ...extras }, true)).message
  const ask = await api(route, { text: '@研究助手 对比一下不同持有期的收益，以及交易成本的影响。' })
  const item = await post('扣费后，**20 天**的收益率最高。切换费用口径，点选持有期可以比较差异。\n\n' +
    fence(sample, { title: '持有期与交易成本' }) + '\n\n以上为模拟数据，仅用于展示交互效果。', { replyTo: ask.message.seq })
  assert(item.meta?.visuals?.length === 1 && !item.text.includes('<script>'))

  browser = await engines[engine].launch({ executablePath: resolve(chrome), env,
    args: engine === 'chromium' ? ['--disable-dev-shm-usage', '--disable-background-networking'] : [] })
  const desktop = { width: 1440, height: 1100 }
  const ctx = await browser.newContext({ locale: 'zh-CN', viewport: desktop })
  const [name, value] = cookie.split('=')
  await ctx.addCookies([{ url: base, name, value, httpOnly: true }, { url:base, name:'visible-test', value:'host-only' }])
  page = await ctx.newPage()
  page.setDefaultTimeout(12000)
  page.on('pageerror', e => messages.push(e.message))
  const network = []
  page.on('request', r => network.push(r.url()))
  await page.addInitScript(() => {
    if (self === top) {
      localStorage.setItem('pichat:session','1')
      localStorage.setItem('pichat:lang','zh')
    }
  })
  const row = seq => page.locator('main [data-seq="' + seq + '"]')
  const shell = seq => row(seq).frameLocator('iframe.visual-frame').frameLocator('iframe')
  const input = page.locator('main textarea').first()
  const bar = row(item.seq)
  const view = shell(item.seq)
  const selected = view.locator('button.row[aria-pressed=true]')
  // Playwright checks stability relative to the target's own iframe.
  // The chat may still be following a newly inserted or resized message.
  const settled = seq => row(seq).locator('iframe.visual-frame').first().evaluate(async el => {
    let previous, stable = 0
    for (let i=0;i<120;i++) {
      await new Promise(resolve => requestAnimationFrame(resolve))
      const box = el.getBoundingClientRect()
      const current = [box.x,box.y,box.width,box.height].join(',')
      if (current !== previous) stable = 0
      else if (++stable >= 4) return
      previous = current
    }
    throw new Error('Chat did not finish positioning the view')
  })
  const waitView = async seq => {
    await row(seq).locator('.visual-slot').first().scrollIntoViewIfNeeded()
    await row(seq).locator('iframe.visual-frame:not([data-pending])').first().waitFor()
    await settled(seq)
  }
  const aligned = async seq => {
    const bounds = await row(seq).locator('.visual-slot').evaluate(el => ({
      text:el.parentElement.querySelector('.msg-text').getBoundingClientRect().toJSON(),
      frame:el.querySelector('.visual-frame').getBoundingClientRect().toJSON(),
      // WebKit can report the new window size a frame before relayout.
      height:document.documentElement.clientHeight,
      width:document.documentElement.clientWidth,
      content:document.documentElement.scrollWidth,
    }))
    const {text,frame,height,width,content} = bounds
    assert(Math.abs(frame.left - text.left) < 1 && Math.abs(frame.right - text.right) < 1 &&
      frame.left >= 0 && frame.right <= width && content <= width &&
      frame.height <= Math.max(180,Math.min(640,height*.62)) + 1,
      'Inline frame exceeds its message ' + JSON.stringify(bounds))
  }
  await page.goto(base + '/#/g/' + gid)
  await waitView(item.seq)
  await selected.waitFor()
  await view.locator('summary').click()
  assert.match(await view.locator('#data').innerText(), /20,13\.2,11\.7/)
  await view.locator('summary').click()
  await sleep(350)
  await screenshot('desktop')
  assert.match(await selected.innerText(), /11\.7%/)
  await view.getByRole('button', { name: '扣费前' }).click()
  await view.locator('button.row').first().click()
  assert.match(await selected.innerText(), /14\.8%/)
  assert.match(await view.locator('#result').innerText(), /高 1\.6/)
  await bar.getByRole('button', { name: '展开交互视图' }).click()
  await page.locator('dialog:modal').waitFor()
  assert.match(await selected.innerText(), /14\.8%/)
  await screenshot('expanded')
  await bar.getByRole('button', { name: '退出大图' }).click()
  await bar.getByRole('button', { name: '查看源代码' }).click()
  assert.match(await bar.locator('pre').innerText(), /window\.openai/)
  await bar.getByRole('button', { name: '返回交互视图' }).click()
  await page.reload()
  await waitView(item.seq)
  assert.match(await selected.innerText(), /14\.8%/)
  console.log('PASS: real chat, selection, local state on reload, expand and source')
  await page.setViewportSize({ width: 375, height: 850 })
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' })
  await sleep(550)
  await screenshot('mobile')
  assert.equal(await view.locator('html').evaluate(el => el.scrollWidth <= el.clientWidth), true)
  assert.equal(await view.locator('body').evaluate(el => el.ownerDocument.defaultView.openai.theme), 'dark')
  await input.fill('已有草稿')
  await view.getByRole('button', { name: '追问' }).click()
  await bar.getByRole('button', { name: '填入输入框' }).click()
  assert.equal(await input.inputValue(), '已有草稿')
  await input.fill('')
  await bar.getByRole('button', { name: '填入输入框' }).click()
  assert.match(await input.inputValue(), /扣费前/)
  assert.equal((await api(route, undefined, false, 'GET')).messages.at(-1).seq, item.seq)
  console.log('PASS: mobile dark mode, follow-up draft, no post or draft overwrite')
  if (engine !== 'firefox') {
    const mobile = await browser.newContext({ locale:'zh-CN', hasTouch:true, isMobile:true,
      colorScheme:'dark', viewport:{width:375,height:890} })
    await mobile.addCookies([{ url:base,name,value,httpOnly:true }])
    const phone = await mobile.newPage()
    phone.setDefaultTimeout(12000)
    await phone.addInitScript(() => {
      if (self === top) {
        localStorage.setItem('pichat:session','1')
        localStorage.setItem('pichat:lang','zh')
      }
    })
    await phone.goto(base + '/#/g/' + gid)
    const surface = phone.locator('main [data-seq="' + item.seq + '"]')
    const touch = surface.frameLocator('iframe.visual-frame').frameLocator('iframe')
    await touch.getByRole('button',{name:'扣费前'}).tap()
    await touch.locator('button.row').first().tap()
    await surface.getByRole('button',{name:'展开交互视图'}).tap()
    assert.match(await touch.locator('button.row[aria-pressed=true]').innerText(),/14\.8%/)
    if (output) await phone.screenshot({path:join(output,'touch.png')})
    await surface.getByRole('button',{name:'退出大图'}).tap()
    await phone.getByRole('button',{name:'添加',exact:true}).tap()
    await phone.getByText('Visualize',{exact:true}).tap()
    await phone.getByRole('button',{name:'移除交互视图请求'}).tap()
    assert(await phone.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    await mobile.close()
    console.log('PASS: touch selection, full-screen display, plus menu and removable chip')
  }
  await input.fill('')
  await page.getByRole('button', { name: '取消回复' }).click()
  await bar.getByRole('button', { name: '重置交互视图' }).click()
  await waitView(item.seq)
  assert.match(await selected.innerText(), /11\.7%/)
  await page.setViewportSize(desktop)
  await page.emulateMedia({ colorScheme: 'light' })
  await input.fill('@Visualize')
  await page.getByRole('option', { name: /Visualize/ }).waitFor()
  await input.press('Tab')
  assert.equal(await input.inputValue(), '')
  const remove = page.getByRole('button', { name: '移除交互视图请求' })
  await remove.waitFor()
  await input.fill('@研究助手 模拟一下年费对复利的影响')
  await page.reload()
  await remove.waitFor()
  assert.match(await input.inputValue(), /年费/)
  await screenshot('composer')
  const sent = page.waitForResponse(r => r.url().endsWith(route) && r.request().method() === 'POST')
  await input.press('Enter')
  const msg = (await (await sent).json()).message
  assert.match(msg.text, /^\[Visualize\] @研究助手 /)
  assert.deepEqual(msg.mentions, [item.author.id])
  await remove.waitFor({ state:'hidden' })
  console.log('PASS: @Visualize, keyboard selection, draft reload, normal agent targeting')

  // Simulate a large Codex reference and its ordinary HTML attachment.
  const source = growth.replace('<script type="module">', '<script type="module">\nimport * as Plot from "https://persistent.oaistatic.com/plugins/visualize/charts/1.13.7/plot.js";\n') + '<!--' + 'x'.repeat(20000) + '-->'
  const chart = await runFixture(gid,msg,item.author.id,(received,root) => {
    assert.match(received,/用户选了 Visualize|selected Visualize/)
    const line = received.split('\n').find(s => s.startsWith('\ue200visualize\ue202'))
    assert(line,'listener did not provide the authorized output directory')
    const folder = dirname(JSON.parse(line.slice(line.indexOf('{'),-1)).path)
    assert.equal(dirname(folder),join(root,'pichat-visuals'))
    mkdirSync(folder,{recursive:true})
    const file = join(folder,'growth.html')
    writeFileSync(file,source)
    const reference = '\ue200visualize\ue202' + JSON.stringify({path:file,title:'复利试算',mode:'wide'}) + '\ue201'
    return '拖动年数和费率，比较相同本金下的差距。\n' + reference
  })
  assert.equal(chart.meta.visuals[0].file,'growth.html')
  assert.equal(chart.files?.[0].name,'growth.html')
  console.log('PASS: listener job, native Codex marker, private output path and group delivery')
  const plot = shell(chart.seq)
  await waitView(chart.seq)
  const svg = plot.locator('#growth-chart svg').first()
  await svg.waitFor()
  assert.equal(await plot.locator('#loss').innerText(), '¥66,255')
  await plot.locator('#years').fill('10')
  await plot.locator('#rate').fill('0')
  assert.equal(await plot.locator('#loss').innerText(), '¥0')
  await plot.locator('#rate').fill('2')
  assert.equal(await plot.locator('#lower').innerText(), '¥162,889')
  assert.equal(await plot.locator('#gain').innerText(), '62.9%')
  const principal = plot.locator('#principal')
  await principal.fill('0')
  assert(await plot.locator('#invalid').isVisible())
  assert.equal(await plot.locator('#lower').innerText(), '¥162,889')
  await principal.fill('200000')
  assert.equal(await plot.locator('#lower').innerText(), '¥325,779')
  await principal.fill('100000')
  const cursor = plot.locator('.viz-trend')
  await cursor.press('End')
  assert.match(await cursor.getAttribute('aria-valuetext'),/10 年.*¥196,715.*¥162,889/)
  await cursor.press('ArrowLeft')
  assert.equal(await cursor.getAttribute('aria-valuenow'),'9')
  await row(chart.seq).locator('.visual-slot').scrollIntoViewIfNeeded()
  await sleep(350)
  await screenshot('plot')
  await aligned(chart.seq)
  assert(await svg.evaluate(el => el.clientWidth > 500))
  await row(chart.seq).getByRole('button',{name:'展开交互视图'}).click()
  await settled(chart.seq)
  assert(await svg.evaluate(el => el.clientWidth > 700))
  await row(chart.seq).getByRole('button',{name:'退出大图'}).click()
  for (const width of [375,320]) {
    await page.setViewportSize({ width, height: 890 })
    await settled(chart.seq)
    await aligned(chart.seq)
    assert(await plot.locator('html').evaluate(el => el.scrollWidth <= el.clientWidth))
    assert(await svg.evaluate(el => el.clientWidth <= el.ownerDocument.body.clientWidth))
    for (const key of ['Home','End']) {
      await cursor.press(key)
      assert(await cursor.locator('.viz-trend-tip').evaluate(el => {
        const box = el.getBoundingClientRect()
        return box.left >= 0 && box.right <= el.ownerDocument.documentElement.clientWidth && box.width > 0
      }))
    }
  }
  await row(chart.seq).getByRole('button',{name:'展开完整视图'}).click()
  assert.equal(await plot.locator('#lower').innerText(),'¥162,889')
  await row(chart.seq).getByRole('button',{name:'退出大图'}).click()
  await screenshot('plot-mobile')
  assert.equal(network.some(url => /^https?:/.test(url) && !url.startsWith(base + '/')), false)
  assert.deepEqual(messages, [])
  console.log('PASS: file-backed Plot, d3, responsive chart, controls and offline libraries')
  const audit = await post('版本核验\n' + fence(example('release-review')) +
    '\n\n|功能|数量|\n|---|---:|\n|提交|2|\n\n|一|二|三|四|五|六|\n|---|---|---|---|---|---|\n|a|b|c|d|e|f|')
  await waitView(audit.seq)
  const evidence = shell(audit.seq)
  await aligned(audit.seq)
  await evidence.locator('summary').click()
  await evidence.locator('details[open] li').first().waitFor()
  assert.equal(await evidence.locator('li:visible').count(),2)
  assert.match(await evidence.locator('ol').innerText(),/dcb4f21[\s\S]*a350501/)
  const tables = row(audit.seq).locator('.md-table')
  assert.equal(await tables.count(),2)
  assert(await tables.first().evaluate(el=>el.scrollWidth===el.clientWidth))
  assert.equal(await tables.first().locator('td').last().evaluate(el=>getComputedStyle(el).textAlign),'right')
  assert(await tables.last().evaluate(el=>el.scrollWidth>el.clientWidth && document.documentElement.scrollWidth<=innerWidth))
  await screenshot('release-review')

  const zones = await post('模拟出行\n' + fence(example('trips')))
  await waitView(zones.seq)
  await aligned(zones.seq)
  const trips = shell(zones.seq)
  const visible = trips.locator('tbody tr:visible td:first-child')
  const heading = trips.locator('#runs')
  assert.equal(await trips.locator('#count').innerText(),'241')
  await heading.locator('button').click()
  assert.deepEqual(await visible.allTextContents(),['西区','东区','南区'])
  await heading.locator('button').press('Enter')
  assert.equal(await heading.getAttribute('aria-sort'),'descending')
  await trips.locator('#complete').uncheck()
  assert.equal(await trips.locator('#count').innerText(),'250')
  assert.equal(await trips.locator('#km').innerText(),'792.1')
  assert.deepEqual(await visible.allTextContents(),['南区','东区','西区','北区未全天'])
  await settled(zones.seq)
  await trips.locator('#distance button').click()
  assert.equal(await heading.getAttribute('aria-sort'),null)
  assert.equal(await visible.first().textContent(),'北区未全天')
  await screenshot('trips')
  console.log('PASS: two-column and wide Markdown, evidence disclosure, sortable and filtered data')

  // The map is user-authored SVG and local d3. No host map service, map
  // preset or fixed chart schema. The sample uses a planar grid in metres.
  const request = (await api(route,{text:'@研究助手 可视化一下沿江片区的模拟围栏。',ignoreNew:true})).message
  const mapMessage = await runFixture(gid,request,item.author.id,received => {
    assert.doesNotMatch(received,/用户选了 Visualize|selected Visualize/)
    assert.match(received,/自由设计 HTML|custom HTML/)
    assert.match(received,/Polygon\/MultiPolygon/)
    return '模拟围栏\n' + fence(example('geofences'),{mode:'wide',title:'沿江围栏'})
  })
  assert.match(mapMessage.meta.visuals[0].html,/<svg id="map"/)
  await waitView(mapMessage.seq)
  const geo = shell(mapMessage.seq)
  const shapes = geo.locator('.zones path')
  await shapes.first().waitFor()
  await aligned(mapMessage.seq)
  assert.equal(await shapes.count(),4)
  assert.equal(await geo.locator('#map circle').count(),0)
  assert.equal(await geo.locator('#area').innerText(),'4.59 km²')
  assert(await geo.locator('body').evaluate(el => el.scrollWidth <= el.clientWidth && !el.ownerDocument.defaultView.Plot))
  await shapes.first().press('Enter')
  assert.equal(await geo.locator('#area').innerText(),'1.11 km²')
  assert.equal(await geo.locator('#scale-text').textContent(),'200 m')
  await geo.locator('#zone').selectOption('3')
  assert.equal(await geo.locator('#area').innerText(),'0.62 km²')
  assert.equal(await shapes.last().getAttribute('aria-pressed'),'true')
  assert.equal((await shapes.last().getAttribute('d')).match(/M/g).length,2)
  const plane = geo.locator('#plane')
  const prior = await plane.getAttribute('transform')
  await geo.locator('#in').click()
  assert.notEqual(await plane.getAttribute('transform'),prior)
  await geo.locator('#reset').click()
  assert.equal(await geo.locator('#area').innerText(),'4.59 km²')
  await screenshot('map-mobile')
  await page.setViewportSize(desktop)
  await settled(mapMessage.seq)
  await aligned(mapMessage.seq)
  await shapes.nth(1).click()
  assert.equal(await geo.locator('#area').innerText(),'1.31 km²')
  await geo.locator('#reset').click()
  await screenshot('map-desktop')
  assert(!network.some(url => /^https?:/.test(url) && !url.startsWith(base + '/')))
  console.log('PASS: custom offline SVG map, polygon holes, disjoint polygons, zoom, scale and aligned layout')
  const large = await post('自由布局\n' + fence('<div style="width:1650px;height:3900px">自定义内容<input value="18"></div>'))
  await waitView(large.seq)
  await aligned(large.seq)
  await row(large.seq).getByRole('button',{name:'展开完整视图'}).waitFor()
  const largeDoc = shell(large.seq).locator('html')
  assert(await largeDoc.evaluate(el=>el.scrollHeight>el.clientHeight && el.scrollWidth>el.clientWidth))
  await page.setViewportSize({width:393,height:730})
  await settled(large.seq)
  await aligned(large.seq)
  await page.setViewportSize(desktop)
  await settled(large.seq)
  console.log('PASS: oversized custom HTML scrolls only within the frame')

  const report = await post(fence(readFileSync(new URL('fixtures/visual-charts.html',import.meta.url),'utf8'), {mode:'wide',title:'模拟数据 · 交互图例'}))
  await waitView(report.seq)
  const control = shell(report.seq)
  const grid = control.locator('#report')
  await grid.locator('svg').first().waitFor()
  assert.equal(await grid.locator('svg').count(),6)
  await row(report.seq).getByRole('button', { name:'展开交互视图' }).click()
  await sleep(800)
  assert(await grid.evaluate(el => el.getBoundingClientRect().bottom <= el.ownerDocument.documentElement.clientHeight + 1))
  await screenshot('charts')
  const screen = await grid.innerText()
  assert.match(screen,/70\.0%/)
  assert.equal(await grid.evaluate(el=>el.ownerDocument.defaultView.Plot.waterfall({a:-7,b:12,c:-2,d:3},{beginning:10}).data.at(-1).to),16)
  assert.equal(await grid.locator('#box circle').count(),1)
  assert.equal(await grid.locator('#changes rect').count(),6)
  assert.equal(await grid.locator('#flow path[data-tooltip]').count(),8)
  assert.match(await grid.locator('#funnel rect').last().getAttribute('data-tooltip'),/60\.0%/)
  const east = grid.getByRole('button',{name:'东区'})
  assert.equal(await grid.locator('#sales rect').count(),4)
  await east.click()
  assert.equal(await grid.locator('#sales rect').count(),2)
  await east.click()
  assert.equal(await grid.locator('#sales rect').count(),4)
  await grid.getByRole('button',{name:'线下'}).click()
  assert.match(await grid.locator('#pie').innerText(),/100\.0%/)
  const dates = control.locator('dash-date-range')
  const readDates = () => dates.evaluate(el=>el.value)
  assert.deepEqual(await readDates(),{start:'2026-04-08',end:'2026-04-21'})
  await dates.locator('select').selectOption('custom')
  await dates.locator('input').first().fill('2026-04-04')
  assert.equal((await readDates()).start,'2026-04-08')
  await dates.getByRole('button',{name:'应用'}).click()
  assert.equal((await readDates()).start,'2026-04-04')
  await dates.evaluate(el=>{ el.bounds = {start:'2026-04-01',end:'2026-05-03'} })
  assert.equal((await readDates()).end,'2026-04-21')
  await dates.evaluate(el=>{ el.value = null })
  assert.equal((await readDates()).end,'2026-05-03')
  await control.locator('dash-filters select').selectOption({label:'东区'})
  assert.equal(await control.locator('dash-filters').evaluate(el=>el.value.region),'east')
  await control.getByRole('tab',{name:'扣费后'}).press('ArrowLeft')
  assert.equal(await control.locator('dash-tabs').evaluate(el=>el.value),'gross')
  await control.getByRole('tab',{name:'扣费前'}).press('Escape')
  await page.locator('dialog:modal').waitFor({state:'hidden'})
  assert.deepEqual(messages,[])
  console.log('PASS: six charts, dynamic series, manual and rolling dates, filters, tabs, keyboard Escape')
  const two = await post('A\n' + fence('<button onclick="this.textContent=2">1</button>') +
    '\n**B**\n' + fence('<button>1</button>') + '\nC')
  await waitView(two.seq)
  const pair = row(two.seq).locator('iframe.visual-frame')
  assert.equal(await pair.count(),2)
  const buttonAt = i => pair.nth(i).contentFrame().frameLocator('iframe').locator('button')
  await buttonAt(0).click()
  assert.equal(await buttonAt(0).innerText(),'2')
  assert.equal(await buttonAt(1).innerText(),'1')
  assert.equal(await row(two.seq).locator('strong').innerText(),'B')
  console.log('PASS: Markdown between independent views on the same message')

  // No chart preset or host API. Exercise custom drawing, requestAnimationFrame
  // and native controls across a freshly resized message viewport.
  await page.setViewportSize({ width: 360, height: 780 })
  const animation = await post(fence(`<button type="button">播放</button>
    <canvas width="100" height="24" aria-label="进度"></canvas>
    <script>
      const canvas = document.querySelector('canvas')
      const context = canvas.getContext('2d')
      document.querySelector('button').onclick = () => {
        let step = 0
        function draw() {
          context.fillRect(25 * step++, 0, 25, 24)
          if (step < 4) requestAnimationFrame(draw)
          else canvas.dataset.done = 'true'
        }
        requestAnimationFrame(draw)
      }
    </script>`))
  await page.setViewportSize(desktop)
  await waitView(animation.seq)
  const simulation = shell(animation.seq)
  const lastPixel = el => el.getContext('2d').getImageData(99, 12, 1, 1).data[3]
  assert.equal(await simulation.locator('canvas').evaluate(lastPixel), 0)
  await simulation.getByRole('button', {name:'播放'}).click()
  assert.equal(await simulation.locator('canvas[data-done]').evaluate(lastPixel), 255)
  console.log('PASS: free-form Canvas animation and viewport changes')

  const quoted = '```html\n<script>document.title="example"</script>\n```'
  const codePost = await post(quoted)
  const human = (await api(route, { text:fence('<b>pasted</b>') })).message
  for (const m of [codePost, human]) {
    await row(m.seq).locator('pre').first().waitFor()
    assert.equal(await row(m.seq).locator('iframe').count(),0)
  }
  const tabs = await post(fence(`<div class="nav nav-pills" role="tablist" aria-label="tabs">
    <button class="nav-link" role="tab" id="first" aria-controls="shared">A</button>
    <button class="nav-link" role="tab" id="second" aria-controls="shared">B</button>
    <button class="nav-link" role="tab" id="last" aria-controls="other">C</button>
    </div><div role="tabpanel" id="shared">shared</div><div role="tabpanel" id="other" hidden>only C</div>`))
  await waitView(tabs.seq)
  const tabUI = shell(tabs.seq)
  await tabUI.locator('#shared').waitFor()
  await tabUI.locator('#first').press('ArrowRight')
  assert.equal(await tabUI.locator('#second').getAttribute('aria-selected'),'true')
  await tabUI.locator('#shared').waitFor()
  await tabUI.locator('#second').press('End')
  await tabUI.locator('#other').waitFor()
  assert.equal(await tabUI.locator('#shared').isVisible(),false)
  // The parent and the app are unreadable. No app state or privileged API is injected.
  assert(await page.evaluate(() => document.cookie.includes('visible-test=host-only')))
  const isolated = await tabUI.locator('body').evaluate(async () => {
    const denies = f => { try { f(); return false } catch { return true } }
    // WebKit can return the empty string instead of throwing SecurityError.
    const denied = [denies(() => document.cookie) || document.cookie === '',denies(() => sessionStorage.length),
      denies(() => top.document),denies(() => parent.document)]
    let limited = false
    try { await window.openai.setWidgetState({ modelContent:'字'.repeat(5800) }) } catch { limited = true }
    return { denied, limited, origin:window.origin, keys:Object.keys(window.openai).sort() }
  })
  assert.deepEqual(isolated, { denied:[true,true,true,true], limited:true, origin:'null', keys:['sendFollowUpMessage','setWidgetState','theme','widgetState'] })
  await api(route + '/' + tabs.seq, undefined, true, 'DELETE')
  await row(tabs.seq).locator('iframe').waitFor({ state:'detached' })
  console.log('PASS: inert human/examples, shared tabs, isolated state, recall')

  const blocked = await post(fence('<div>Blocked</div><script>fetch("' + base + '/visual-test-denied").catch(()=>{})</script>'))
  await row(blocked.seq).locator('.visual-slot').scrollIntoViewIfNeeded()
  await row(blocked.seq).getByText(/被禁止的外部资源/).waitFor()
  assert(!network.some(url=>url.endsWith('/visual-test-denied')))
  assert((await page.url()).startsWith(base + '/#/g/'))
  const broken = await post(fence('<div>invalid</div><script>throw Error("Example failure")</script>'))
  const brokenRow = row(broken.seq)
  await brokenRow.locator('.visual-slot').scrollIntoViewIfNeeded()
  await brokenRow.getByText(/交互脚本运行出错/).waitFor()
  await brokenRow.getByRole('button', { name:'重试' }).click()
  await brokenRow.getByText(/交互脚本运行出错/).waitFor()
  await brokenRow.getByRole('button', { name:'查看源代码' }).click()
  assert.match(await brokenRow.locator('pre').innerText(), /throw Error/)
  const missing = await post('\ue200visualize\ue202{"path":"growth.html","title":"复利试算","mode":"wide"}\ue201')
  await row(missing.seq).locator('.visual-slot').scrollIntoViewIfNeeded()
  await row(missing.seq).getByText(/文件缺失/).waitFor()
  assert(!messages.some(m => !m.includes('Example failure') && m !== 'Script error.'), messages.join(', '))
  console.log('PASS: denied network, isolated runtime errors, retry, missing-file recovery')

  await page.goto(base + '/#/me')
  const preference = page.getByRole('switch', { name:'自动运行交互视图' })
  await preference.click()
  assert.equal(await preference.getAttribute('aria-checked'),'false')
  await page.goto(base + '/#/g/' + gid)
  await bar.locator('.visual-slot').scrollIntoViewIfNeeded()
  await bar.getByRole('button', { name:'运行此视图' }).waitFor()
  assert.equal(await page.locator('main iframe.visual-frame').count(),0)
  await bar.getByRole('button', { name:'查看源代码' }).click()
  await bar.locator('pre').waitFor()
  assert.equal(await page.locator('main iframe.visual-frame').count(),0)
  await bar.getByRole('button', { name:'返回交互视图' }).click()
  await bar.getByRole('button', { name:'运行此视图' }).click()
  await waitView(item.seq)
  assert.equal(await page.locator('main iframe.visual-frame').count(),1)
  console.log('PASS: account preference, inspect-only mode and per-view consent')

  // In WebKit a deferred resize and a real exception both reach the sandbox
  // as "Script error." at 0:0. Exercise native layout as well as the exact
  // redacted event on a view with no authored script.
  await page.setViewportSize({width:393, height:730})
  const runMobile = async html => {
    const { seq } = await post(fence(html))
    await row(seq).getByRole('button', {name:'运行此视图'}).click()
    await waitView(seq)
    return { host:row(seq), view:shell(seq) }
  }
  const plain = await runMobile('<section class="card"><h2>季度报表</h2><input aria-label="本金" value="100"></section>')
  const amount = plain.view.getByLabel('本金')
  await amount.fill('250')
  await amount.evaluate(el => {
    const w = el.ownerDocument.defaultView
    for (let i=0;i<5;i++) w.dispatchEvent(new w.ErrorEvent('error', {message:'Script error.'}))
  })
  await plain.host.getByRole('button',{name:'查看运行提示'}).click()
  await plain.host.getByText(/浏览器未提供异常详情/).waitFor()
  assert.equal(await amount.inputValue(),'250')
  assert.equal(await plain.host.getByRole('alert').count(),0)
  await plain.host.getByRole('button',{name:'展开交互视图'}).click()
  await plain.host.getByRole('button',{name:'退出大图'}).click()
  assert.equal(await amount.inputValue(),'250')
  await plain.host.getByRole('button',{name:'重试'}).click()
  await amount.waitFor()
  assert.equal(await amount.inputValue(),'100')
  assert.equal(await plain.host.getByRole('button',{name:'查看运行提示'}).count(),0)
  const observed = await runMobile(`<section class="card" id="panel">
    <button onclick="this.textContent='已选择'">选择</button></section>
    <script>
      const panel = document.getElementById('panel')
      const ro = new ResizeObserver(() => {
        if (!panel.style.padding) panel.style.padding = '2rem'
        else { panel.dataset.drawn = 'true'; ro.disconnect() }
      })
      ro.observe(panel)
    </script>`)
  await observed.view.locator('[data-drawn=true] button').click()
  await observed.view.getByText('已选择').waitFor()
  assert.equal(await observed.host.getByRole('alert').count(),0)
  // A warning must not mask a subsequent security violation.
  await plain.view.locator('body').evaluate(() => {
    dispatchEvent(new ErrorEvent('error',{message:'Script error.'}))
    fetch('/visual-test-denied').catch(()=>{})
  })
  await plain.host.getByText(/被禁止的外部资源/).waitFor()
  assert(!network.some(url=>url.endsWith('/visual-test-denied')))
  const blank = await runMobile(`<script>
    addEventListener('DOMContentLoaded', () => dispatchEvent(new ErrorEvent('error',{message:'Script error.'})))
  </script>`)
  await blank.host.getByText(/交互脚本运行出错/).waitFor()
  console.log('PASS: mobile redacted events, real ResizeObserver, retained controls, blank and blocked views')
} catch (e) {
  if (page && !page.isClosed()) {
    await screenshot('error')
    console.error(messages, await page.locator('iframe').evaluateAll(els=>els.map(e=>e.outerHTML.slice(0,250))))
    for (const f of page.frames().slice(1)) console.error(f.url().slice(0,80),await f.evaluate(()=>[document.readyState,document.visibilityState, document.body?.innerText.slice(0,220),typeof window.openai,typeof window.lucide,document.body?.clientHeight]).catch(()=>null))
    console.error((await page.locator('body').innerText()).slice(-730))
  }
  throw e
} finally {
  await browser?.close()
  if (server && server.exitCode === null && server.signalCode === null) {
    server.kill('SIGTERM')
    await once(server, 'exit')
  }
  rmSync(dir, { recursive: true, force: true })
}
