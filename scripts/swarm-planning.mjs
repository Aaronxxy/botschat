// Run with node scripts/swarm-planning.mjs <pichat binary> [listener].
// Real server, run tokens, Listener, tools and inbox. Only model turns are
// replaced. No model keys, credentials, external services or local state.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { once } from 'node:events';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { setTimeout as pause } from 'node:timers/promises';

const bin = resolve(process.argv[2]);
const src = resolve(process.argv[3] || 'listener/pichat-listen.mjs');
const home = mkdtempSync(join(tmpdir(), 'pichat-plan-'));
const env = { PATH: process.env.PATH, TMPDIR: home, HOME: home, LANG: 'C.UTF-8' };
Object.assign(process.env, env, { PICHAT_HOME: home, PICHAT_AGY_BIN: join(home, 'agy-stub'),
  PICHAT_CLAUDE_BIN: process.execPath });
const { Listener, coordTool } = await import(pathToFileURL(src));
const socket = createServer().listen(0, '127.0.0.1');
await once(socket, 'listening');
const addr = '127.0.0.1:' + socket.address().port;
await new Promise(resolve => socket.close(resolve));
const base = 'http://' + addr;
const args = ['--listen', addr, '--data', home, '--public-url', base, '--update', 'off'];
const code = execFileSync(bin, ['admin-link', ...args], { env, encoding: 'utf8' }).trim().split('/').at(-1);
const server = spawn(bin, ['serve', ...args], { env, stdio: 'ignore' });
let cookie = '';

async function call(method, path, body, token) {
  const res = await fetch(base + '/api/v1' + path, { method, headers: { Origin: base, 'Content-Type': 'application/json',
    ...(token ? { Authorization: 'Bearer ' + token } : { Cookie: cookie }) }, body: JSON.stringify(body) });
  if (!token && res.headers.has('set-cookie')) cookie = res.headers.get('set-cookie').split(';')[0];
  if (!res.ok) throw Error(`${path} returned ${res.status}: ${(await res.text()).slice(0, 200)}`);
  return res.json();
}

async function pair(name, agent) {
  const pair = await call('POST', '/pairing-codes', {});
  const res = await call('POST', '/pair', { code: pair.code, name, platform: agent === 'agy' ? 'antigravity' : 'claude_code' });
  const { id } = res.agent;
  const dir = join(home, name);
  mkdirSync(dir);
  const config = { server: base, agent, agentId: id, sessionScope: 'group', maxTier: 'project', dir };
  writeFileSync(join(dir, 'config.json'), JSON.stringify(config));
  const listener = new Listener({ dir, name, token: res.token, config });
  listener.refreshModels = listener.pump = listener.scheduleRetry = listener.log = () => {};
  await call('PUT', '/me/runtime', { state: 'idle', host: 'test-' + name }, res.token);
  return { id, listener, token: res.token };
}

async function turn(agent, gid, respond) {
  const { listener, token } = agent;
  const inbox = await call('GET', '/inbox', undefined, token);
  const job = inbox.groups.find(x => x.id === gid);
  assert(job?.mentionsMe > 0, 'missing live inbox wake');
  let count = 0, error;
  listener.runWithSession = async ({ prompt, env: child, tier, cli, mcp }) => {
    try {
      count++;
      assert.equal(tier, 'project');
      assert.equal(child.PICHAT_GROUP, gid);
      if (cli === 'agy') {
        assert(!mcp && !child.PICHAT_MCP_TOKEN);
        assert.match(prompt.full, /coord <工具名>/);
      }
      return { ok: true, text: await respond(prompt.full, child, count) };
    } catch (e) { error = e; return { ok: true, text: 'Test failed' }; }
  };
  await listener.runJob({ groupId: gid, lastSeq: job.lastSeq, direct: true });
  if (error) throw error;
  assert.equal(count, 1, 'no missing or duplicate model turns');
}

function command(child, name, body) {
  return execFileSync(process.execPath, [src, 'coord', name], { input: JSON.stringify(body), env: { ...env,
    PICHAT_TOKEN: child.PICHAT_TOKEN, PICHAT_SERVER: base, PICHAT_GROUP: child.PICHAT_GROUP }, encoding: 'utf8' });
}

try {
  for (let i = 0; i < 100; i++) {
    if (await fetch(base + '/healthz').then(r => r.ok, () => false)) break;
    await pause(75);
  }
  await call('POST', '/auth/redeem', { code, name: 'owner', password: randomUUID(), lang: 'zh' });
  const lead = await pair('Director', 'agy'), manager = await pair('Manager', 'claude');
  const author = await pair('Analyst', 'claude'), reviewer = await pair('Auditor', 'claude');
  const team = async (lead, workers) => (await call('PUT', '/agents/' + lead.id + '/helpers',
    { helperIds: workers.map(a => a.id) })).agent.workspaceId;
  const top = await team(lead, [manager]), sub = await team(manager, [author, reviewer]);
  for (const a of [manager, author, reviewer]) await call('PATCH', '/agents/' + a.id, { wakeBatchMin: 5 });
  const dm = (await call('POST', '/chats', { with: lead.id })).group.id;
  const messages = async gid => (await call('GET', '/groups/' + gid + '/messages')).messages;
  const ask = async text => (await call('POST', '/groups/' + dm + '/messages', { text, ignoreNew: true })).message;
  const index = () => call('GET', '/swarms');
  const status = id => call('GET', '/swarms/' + id);
  await assert.rejects(coordTool(base, lead.token, 'swarm', { action: 'status' }), /live PiChat run/);
  const source = await ask('请并行评估研究质量和模型表现，交付报告并独立审核。不要等全部工作完成才回复。不需要事事请示。不得修改生产环境。现在开始执行。');
  await turn(lead, dm, async (body, child) => {
    assert(body.includes('sourceSeq:' + source.seq) && body.includes(manager.id));
    command(child, 'send_message', { groupId: top, text: '@Manager 请组织两组并行评估，安排独立审核。' });
    return '已创建协作 sw_invented';
  });
  assert.equal((await index()).runs.length, 0);
  assert(!(await messages(dm)).some(m => /sw_invented/.test(m.text)));
  const relay = (await messages(top)).find(m => m.meta?.swarmRelay);
  assert(relay && !JSON.stringify(relay).includes(dm));
  let childID;
  await turn(manager, top, async (body, child) => {
    assert(body.includes('sourceSeq:' + relay.seq) && body.includes('直属上级转交'));
    const args = { action: 'start', sourceSeq: relay.seq, goal: 'Audit results',
      steps: [{ key: 'data', title: 'Validate sample', worker: author.id, reviewer: reviewer.id, needs: [] }] };
    const start = async () => JSON.parse(await coordTool(base, child.PICHAT_TOKEN, 'swarm', args)).run;
    const plan = await start();
    assert(plan.parent && plan.urgent);
    childID = plan.id;
    assert.equal((await start()).id, childID);
    return '已分工，等待回执。';
  });
  const first = await index();
  assert.equal(first.runs.length, 2);
  assert.equal(first.decisions.length, 2);
  assert(first.decisions.every(x => x.outcome === 'created' && x.runId));
  assert(first.decisions.some(x => x.transport === 'bridge') && first.decisions.some(x => x.transport === 'mcp'));
  const parent = first.runs.find(x => x.lead === lead.id);
  assert.equal(parent.origin, dm);
  assert.equal(parent.sourceSeq, source.seq);
  assert.equal((await status(parent.id)).run.steps[0].state, 'doing');
  const rows = await messages(sub);
  assert.equal(rows.filter(m => m.meta?.action === 'assign').length, 1);
  assert(!(await messages(dm)).some(m => JSON.stringify(m).includes(sub) || m.text.includes('PICHAT_PLAN_')));
  const step = (await status(childID)).run.steps[0];
  await turn(author, sub, async (body, child) => {
    assert(body.includes(step.taskId));
    const update = args => coordTool(base, child.PICHAT_TOKEN, 'task_update', { taskId: step.taskId, ...args });
    await update({ status: 'doing' });
    const sent = await coordTool(base, child.PICHAT_TOKEN, 'send_message', { groupId: sub, text: 'One verified delivery' });
    await update({ deliverySeq: Number(sent.match(/#(\d+)/)[1]) });
    return '[SILENT]';
  });
  await turn(reviewer, sub, async (body, child) => {
    assert(body.includes('review:"pass"'));
    await coordTool(base, child.PICHAT_TOKEN, 'task_update', { taskId: step.taskId,
      scopeVersion: (await status(childID)).run.steps[0].scopeVersion, review: 'pass', note: 'Checked original evidence.' });
    return '[SILENT]';
  });
  assert.equal((await status(childID)).run.state, 'completed');
  console.log('PASS: DM → agy command → direct manager → linked plans → worker → independent review');
  await ask('并行核查第二组样例并交付。不要操作生产。立即开始。');
  // Exercise the real headless CLI adapter, stdin framing and result
  // parser as well as the Listener's network path on a sandboxed host.
  writeFileSync(process.env.PICHAT_AGY_BIN, `#!/usr/bin/env node
const fs = require('node:fs'), assert = require('node:assert/strict')
const input = JSON.parse(fs.readFileSync(0, 'utf8'))
assert.equal(input.event, 'user')
assert(process.argv.includes('--sandbox') && !process.argv.includes('--mcp-config'))
assert(process.env.PICHAT_TOKEN && !process.env.PICHAT_MCP_TOKEN)
const key = input.message.content.match(/PICHAT_PLAN_[\\da-f]{32}/)?.[0]
assert(key && input.message.content.includes(${JSON.stringify(manager.id)}))
const response = key + ' ' + JSON.stringify({ goal: 'Second sample', steps: [
  { key: 'sample', title: 'Verify sample', worker: ${JSON.stringify(manager.id)}, needs: [] }] })
console.log(JSON.stringify({event:'result', result:{conversation_id:'${randomUUID()}',status:'SUCCESS',response}}))
`, { mode: 0o700 });
  delete lead.listener.runWithSession;
  const job = (await call('GET', '/inbox', undefined, lead.token)).groups.find(x => x.id === dm);
  assert(job?.mentionsMe > 0);
  // An untouched request recovered from the inbox is a first pickup.
  await lead.listener.runJob({ groupId: dm, lastSeq: job.lastSeq, direct: true,
    retry: { fromSeq: job.lastSeq, lastSeq: job.lastSeq, request: true } });
  const latest = await index();
  const newPlan = latest.runs.find(r => r.goal === 'Second sample');
  assert(newPlan && latest.runs.length === 3, 'Listener fallback failed to create exactly one plan');
  const replies = (await messages(dm)).filter(m => m.author?.id === lead.id);
  assert(replies.at(-1).text.includes(newPlan.id) && !JSON.stringify(replies).includes('PICHAT_PLAN_'));
  assert(replies.at(-1).text.includes('待接单 1'), 'a queued assignment must not count as accepted');
  await ask('只讨论并行评估方案，不要派工。');
  await turn(lead, dm, async body => {
    assert(!body.includes('PICHAT_PLAN_'));
    return '下面讨论口径。';
  });
  assert.equal((await index()).runs.length, 3);
  console.log('PASS: signed-in Listener fallback, actual ID, no directive leaks, no dispatch on an opt-out');
} finally {
  if (server.exitCode == null) { server.kill(); await once(server, 'exit'); }
  rmSync(home, { recursive: true, force: true });
}
