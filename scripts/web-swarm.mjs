// Cold-start a real Swarm deep link and deliver a chat update while a confirmation is open.
// Same arguments and PICHAT_TEST_BROWSER override as scripts/web-visuals.mjs.
import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { once } from 'node:events'
import { mkdtempSync, rmSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { pathToFileURL } from 'node:url'

const [binary, playwright, executable] = process.argv.slice(2)
assert(binary && playwright && executable, 'node scripts/web-swarm.mjs ./pichat /path/to/playwright-core/index.mjs /path/to/chrome')
const engines = await import(pathToFileURL(resolve(playwright)))
const engine = process.env.PICHAT_TEST_BROWSER || 'chromium'
const socket = createServer().listen(0, '127.0.0.1')
await once(socket, 'listening')
const host = '127.0.0.1:' + socket.address().port
await new Promise(done => socket.close(done))
const base = 'http://' + host
const dir = mkdtempSync(join(tmpdir(), 'pichat-swarm-'))
const env = { PATH: process.env.PATH, HOME: dir, TMPDIR: dir, LANG: 'C.UTF-8' }
const args = ['--data', dir, '--listen', host, '--public-url', base, '--update', 'off']
let server, browser, cookie = ''

async function api(path, body, method = 'POST', token) {
  const r = await fetch(base + '/api/v1' + path, {
    method,
    headers: {
      'Content-Type': 'application/json',
      ...(token ? { Authorization: 'Bearer ' + token } : { Origin: base, Cookie: cookie }),
    },
    body: JSON.stringify(body),
  })
  if (!token && r.headers.has('set-cookie')) cookie = r.headers.get('set-cookie').split(';')[0]
  if (!r.ok) throw Error(path + ' ' + r.status + ' ' + await r.text())
  return r.json()
}

try {
  const code = execFileSync(resolve(binary), ['admin-link', ...args], { env, encoding: 'utf8' }).trim().split('/').at(-1)
  server = spawn(resolve(binary), ['serve', ...args], { env, stdio: 'ignore' })
  for (let i = 0; i < 100; i++) {
    if (await fetch(base + '/healthz').then(r => r.ok, () => false)) break
    await sleep(100)
  }
  await api('/auth/redeem', { code, name: 'tester', displayName: '研究员', password: 'local-test-only123', lang: 'zh' })
  const gid = (await api('/groups', { name: '策略研究' })).group.id
  async function pair(name, groupId) {
    const invite = await api('/pairing-codes', { groupId })
    return api('/pair', { code: invite.code, name, platform: 'codex' })
  }
  const lead = await pair('Coordinator', gid)
  const worker = await pair('Auditor')
  // Populate the sidebar before opening a deep link.
  for (const name of ['Factors', 'Costs', 'Horizon', 'Risk', 'PMO']) await pair(name)
  await api('/agents/' + lead.agent.id + '/helpers', { helperIds: [worker.agent.id] }, 'PUT')
  const { run } = await api('/swarms', {
    action: 'start', goal: '核验交易成本', lead: lead.agent.id,
    steps: [{ key: 'A', title: '复核费率', worker: worker.agent.id, needs: [] }],
  })
  browser = await engines[engine].launch({ executablePath: resolve(executable), env })
  const ctx = await browser.newContext({ locale: 'zh-CN', viewport: { width: 1380, height: 970 } })
  const [name, value] = cookie.split('=')
  await ctx.addCookies([{ url: base, name, value, httpOnly: true }])
  const page = await ctx.newPage()
  page.setDefaultTimeout(12000)
  await page.addInitScript(() => {
    localStorage.setItem('pichat:session', '1')
    localStorage.setItem('pichat:lang', 'zh')
  })
  await page.goto(base + '/#/tasks/swarm/' + run.id, { waitUntil: 'domcontentloaded' })
  const button = name => page.getByRole('button', { name, exact: true })
  const field = name => page.getByLabel(name, { exact: true })
  await page.getByRole('heading', { name: run.goal }).waitFor()
  await page.setViewportSize({ width: 390, height: 850 })
  await page.locator('[data-swarm]').getByRole('button', { name: /^协作板/ }).click()
  await button('管理频道').click()
  await field('频道名称').fill('research')
  await button('创建并选择').click()
  const channel = field('选择频道')
  await button('归档频道').waitFor()
  assert.equal(await channel.inputValue(), 'research')
  const draft = field('协作留言')
  await draft.fill('只留在本轮频道的草稿')
  await button('归档频道').click()
  const modal = page.getByRole('alertdialog')
  await modal.waitFor()
  await page.waitForFunction(() => document.title.includes('('))
  const title = await page.title()
  await api('/groups/' + gid + '/messages', { text: '收到一条进度更新', ignoreNew: true }, 'POST', lead.token)
  await page.waitForFunction(previous => document.title !== previous && document.title.includes('('), title)
  assert(await modal.isVisible(), 'the unread update closed the confirmation')
  await modal.getByRole('button', { name: '取消' }).click()
  await modal.waitFor({ state: 'hidden' })
  assert.equal(await channel.inputValue(), 'research')
  assert.equal(await draft.inputValue(), '只留在本轮频道的草稿')
  console.log(engine + ' PASS unread badge changed without losing the Swarm confirmation, channel or draft')

  // A real change in group membership must still invalidate the old task snapshot.
  await button('归档频道').click()
  await modal.waitFor()
  await api('/groups', { name: '额外工作组' })
  await page.evaluate(() => window.dispatchEvent(new Event('online')))
  await modal.waitFor({ state: 'hidden' })
  await page.getByRole('heading', { name: run.goal }).waitFor()
  await page.locator('[data-swarm]').getByRole('button', { name: /^协作板/ }).click()
  await channel.selectOption('research')
  assert.equal(await draft.inputValue(), '')
  console.log(engine + ' PASS membership change clears the modal and prior channel draft')
} finally {
  await browser?.close()
  if (server && server.exitCode === null && server.signalCode === null) {
    server.kill('SIGTERM')
    await once(server, 'exit')
  }
  rmSync(dir, { recursive: true, force: true })
}
