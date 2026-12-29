// Run with node scripts/mcp-compact.mjs <pichat binary> [listener].
// Real server, run tokens, Listener, tools and inbox. Only model turns are
// replaced. No model keys, credentials, external services or local state.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { once } from 'node:events';
import { mkdtempSync, readFileSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { setTimeout as pause } from 'node:timers/promises';

const buildEnv = { ...process.env };
const bin = resolve(process.argv[2]);
const src = resolve(process.argv[3] || 'listener/pichat-listen.mjs');
const home = mkdtempSync(join(tmpdir(), 'pichat-plan-'));
const env = { PATH: process.env.PATH, TMPDIR: home, HOME: home, LANG: 'C.UTF-8' };
Object.assign(process.env, env, { PICHAT_HOME: home,
  PICHAT_CLAUDE_BIN: process.execPath });
const { Listener } = await import(pathToFileURL(src));
const socket = createServer().listen(0, '127.0.0.1');
await once(socket, 'listening');
const addr = '127.0.0.1:' + socket.address().port;
await new Promise(resolve => socket.close(resolve));
const base = 'http://' + addr;
const args = ['--listen', addr, '--data', home, '--public-url', base, '--update', 'off'];
const code = execFileSync(bin, ['admin-link', ...args], { env, encoding: 'utf8' }).trim().split('/').at(-1);
let server = spawn(bin, ['serve', ...args], { env, stdio: 'ignore' });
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

async function ready() {
  for (let i = 0; i < 100; i++) {
    if (await fetch(base + '/healthz').then(r => r.ok, () => false)) return;
    await pause(75);
  }
  throw Error('Test service unavailable');
}

try {
  await ready();
  await call('POST', '/auth/redeem', { code, name: 'owner', password: randomUUID(), lang: 'zh' });
  const lead = await pair('Manager', 'claude'), worker = await pair('Worker', 'claude'), reviewer = await pair('Approver', 'claude');
  const main = (await call('PUT', '/agents/' + lead.id + '/helpers', { helperIds: [worker.id] })).agent.workspaceId;
  const coord = (await call('POST', '/groups', { name: 'coordination' })).group.id;
  for (const id of [lead.id, reviewer.id]) await call('POST', '/groups/' + coord + '/members', { agentId: id });

  // Only synthetic bootstrap identities enter this pilot build.
  server.kill();
  await once(server, 'exit');
  const pilot = join(home, 'pilot');
  execFileSync('go', ['build', '-trimpath', '-ldflags', '-X pichat/internal/server.repairPairs=' + lead.id + '=' + worker.id,
    '-o', pilot, './cmd/pichat'], { env: buildEnv });
  server = spawn(pilot, ['serve', ...args], { env, stdio: 'ignore' });
  await ready();

  const ask = async (gid, text) => (await call('POST', '/groups/' + gid + '/messages', { text, ignoreNew: true })).message.seq;
  const n = await ask(main, '@Manager 核对本群既有结果');
  const root = (await call('POST', '/groups/' + main + '/tasks', {
    title: 'original', goal: 'confirm evidence', checkpoint: 'on return', sourceSeq: n, assigneeId: lead.id, status: 'doing', dependsOn: [],
  })).task;
  await call('PATCH', '/tasks/' + root.id, { status: 'blocked', blockedBy: 'old cache' });
  await call('POST', '/groups/' + main + '/read', { seq: n }, lead.token);
  const trigger = await ask(coord, '@Manager 核实隔离测试');
  let childId, error;
  const turns = [];
  lead.listener.runWithSession = async ({ tier, prompt, mcp }) => {
    try {
      const content = typeof prompt === 'string' ? prompt : prompt.full;
      turns.push(tier);
      const cfg = JSON.parse(readFileSync(mcp.file, 'utf8')).mcpServers.pichat;
      assert.equal(cfg.url, base + (tier === 'project' ? '/mcp?profile=compact' : '/mcp'));
      const rpc = async (method, params) => {
        const r = await fetch(cfg.url, { method: 'POST', headers: { ...cfg.headers, 'Content-Type': 'application/json' },
          body: JSON.stringify({ jsonrpc: '2.0', id: 1, method, params }) });
        const out = await r.json();
        assert(!out.error && out.result.isError !== true, JSON.stringify(out));
        return out.result;
      };
      const tool = (name, args) => rpc('tools/call', { name, arguments: args });
      const names = (await rpc('tools/list', {})).tools.map(x => x.name);
      if (tier === 'project') {
        assert(content.includes('work_status'));
        assert.equal(names.length, 12);
        assert(names.includes('work_status') && !names.includes('task_list'));
        await tool('work_status', {});
        const args = { action: 'create', title: 'remote check', sourceSeq: trigger, returnTaskId: root.id, reviewerId: reviewer.id, dependsOn: [] };
        const created = (await tool('task', args)).structuredContent;
        childId = created.taskId;
        assert.equal((await tool('task', args)).structuredContent.taskId, childId);
        const delivery = { action: 'deliver', taskId: childId, scopeVersion: created.scopeVersion, text: 'sensitive evidence for the local reviewer' };
        const receipt = (await tool('task', delivery)).structuredContent;
        assert.equal(receipt.seq, receipt.deliverySeq);
        assert((await tool('task', delivery)).structuredContent.duplicate);
      } else {
        assert(!names.includes('delegate') && !names.includes('message'));
        const seq = Number(content.match(/returnSeq=(\d+)/)?.[1]);
        assert(seq);
        assert(content.includes(root.id) && !content.includes('sensitive evidence') && !content.includes(childId));
        await tool('task_update', { taskId: root.id, returnSeq: seq, progress: 'Reconciled the return. Hold remains.' });
      }
    } catch (e) { error ??= e; }
    return { ok: true, text: tier === 'project' ? 'Checked.' : '[SILENT]' };
  };
  await lead.listener.runJob({ groupId: coord, lastSeq: trigger, direct: true });
  if (error) throw error;
  assert(childId, 'model turn skipped');
  const review = await ask(coord, '@Approver 请独审');
  const r = await call('POST', '/run-tokens', { groupId: coord, fromSeq: review, untilSeq: review, throughSeq: review, executionId: randomUUID() }, reviewer.token);
  await call('PATCH', '/tasks/' + childId, { review: 'pass' }, r.token);
  const inbox = (await call('GET', '/inbox', undefined, lead.token)).groups.find(x => x.id === main);
  assert.equal(inbox.mentionsMe, 1);
  await lead.listener.runJob({ groupId: main, lastSeq: inbox.lastSeq, direct: true });
  if (error) throw error;
  assert.deepEqual(turns, ['project', 'restricted']);
  const check = (await call('GET', '/groups/' + main + '/tasks?status=all')).tasks.find(t => t.id === root.id);
  assert.equal(check.status, 'blocked');
  assert.equal(check.progress, 'Reconciled the return. Hold remains.');
  console.log('PASS: compact discovery, snapshot, idempotent creation + delivery, independent review, one restricted return, explicit acknowledgment, original hold preserved');
} finally {
  if (server.exitCode == null) { server.kill(); await once(server, 'exit'); }
  rmSync(home, { recursive: true, force: true });
}
