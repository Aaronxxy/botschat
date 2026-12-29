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

  for (const [agent, sender] of [[lead, reviewer], [reviewer, lead]]) {
    await call('PUT', '/agents/' + agent.id + '/grants', { groupId: coord, userId: sender.id });
  }

  // Only synthetic bootstrap identities enter this pilot build.
  server.kill();
  await once(server, 'exit');
  const pilot = join(home, 'pilot');
  execFileSync('go', ['build', '-trimpath', '-ldflags', '-X pichat/internal/server.repairPairs=' + lead.id + '=' + worker.id +
    ' -X pichat/internal/server.decisionRoute=' + coord + '=' + reviewer.id,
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

  // Use the PM's own token for automatic dispatch. The mock model only
  // proposes and decides. It deliberately never calls dispatch or delegate.
  async function turn(agent, groupId, lastSeq, expectedTier, act) {
    let called = false, failed;
    agent.listener.runWithSession = async ({ tier, prompt, mcp, env: child }) => {
      try {
        assert.equal(tier, expectedTier);
        assert(!called, 'duplicate model turn');
        called = true;
        const cfg = JSON.parse(readFileSync(mcp.file, 'utf8')).mcpServers.pichat;
        const tool = async (name, args) => {
          const r = await fetch(cfg.url, { method: 'POST', headers: { ...cfg.headers, 'Content-Type': 'application/json' },
            body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } }) });
          const reply = await r.json();
          assert(!reply.error && reply.result.isError === false, JSON.stringify(reply));
          return reply.result.structuredContent;
        };
        await act(tool, child, typeof prompt === 'string' ? prompt : prompt.full);
      } catch (e) { failed ??= e; }
      return { ok: true, text: 'Checked.' };
    };
    await agent.listener.runJob({ groupId, lastSeq, direct: true });
    if (failed) throw failed;
    assert(called, 'no model turn');
  }
  const evidence = (await call('POST', '/groups/' + main + '/messages',
    { text: 'Synthetic reference for comparison', ignoreNew: true }, lead.token)).message.seq;
  const taskSeq = await ask(coord, '@Manager 核实已有证据');
  let request, decision, parent;
  await turn(lead, coord, taskSeq, 'project', async tool => {
    parent = await tool('task', { action: 'create', title: 'Evidence review', sourceSeq: taskSeq, risk: 'medium',
      goal: 'Verify existing receipts only', dependsOn: [] });
    request = await tool('task', { action: 'propose', taskId: parent.taskId, scopeVersion: parent.scopeVersion, evidenceSeq: evidence });
  });
  await turn(reviewer, coord, request.seq, 'project', async tool => {
    decision = await tool('task', { action: 'decide', requestSeq: request.seq, verdict: 'approve' });
  });
  await turn(lead, coord, decision.seq, 'project', async (tool, child, content) => {
    const snap = await tool('work_status', {});
    assert(snap.rulings.some(x => x.taskId === parent.taskId && x.state === 'dispatched'));
    assert(content.includes('decisionSeq'));
  });
  const delegated = (await call('GET', '/groups/' + main + '/tasks?status=all')).tasks.filter(x => x.assignee?.id === worker.id);
  assert.equal(delegated.length, 1);
  await turn(worker, main, delegated[0].sourceSeq, 'restricted', async (tool, child) => {
    assert(!child.PICHAT_TASK_ID && !child.PICHAT_TOKEN);
    await tool('task_update', { taskId: delegated[0].id, status: 'done', progress: 'Existing evidence reviewed.' });
  });
  const returned = (await call('GET', '/groups/' + coord + '/messages?after=' + decision.seq)).messages
    .filter(m => m.meta?.type === 'work_result' && m.meta.taskId === parent.taskId);
  assert.equal(returned.length, 1);
  assert.equal(returned[0].meta.outcome, 'check_done');
  assert.equal(returned[0].meta.commander, false);
  console.log('PASS: scoped proposal, designated arbiter, PM Listener automatic handoff, restricted worker');

  const workSeq = await ask(coord, '@Manager 准备核查关联作业');
  let assignment;
  await turn(lead, coord, workSeq, 'project', async tool => {
    parent = await tool('task', { action: 'create', title: 'Isolated job', sourceSeq: workSeq,
      returnTaskId: root.id, goal: 'Check job receipt', dependsOn: [] });
    assignment = await tool('delegate', { helper: 'Worker', task: 'Run a synthetic job in the test directory',
      parentTaskId: parent.taskId, sourceSeq: workSeq, dependsOn: [] });
  });
  await turn(worker, main, assignment.seq, 'project', async (tool, child) => {
    assert.equal(child.PICHAT_TASK_ID, assignment.taskId);
    // Start a real local CLI child while a second synthetic job is queued.
    const post = await call('POST', '/jobs', { taskId: child.PICHAT_TASK_ID, groupId: main, label: 'private-label', queued: true }, child.PICHAT_TOKEN);
    assert.equal(post.job.taskId, assignment.taskId);
    const childEnv = { ...env, PICHAT_HOME: home, PICHAT_SERVER: base, PICHAT_GROUP: main,
      PICHAT_TOKEN: child.PICHAT_TOKEN, PICHAT_TASK_ID: child.PICHAT_TASK_ID };
    const started = execFileSync(process.execPath, [src, 'job', '--label', 'cli-linked-job', '--', process.execPath, '-e',
      'if (process.env.PICHAT_TOKEN || process.env.PICHAT_JOB_SECRET || process.env.PICHAT_TASK_ID) process.exit(9); console.log("synthetic job")'],
      { cwd: home, env: childEnv, encoding: 'utf8', timeout: 15000 });
    const jobId = started.match(/j_[a-z0-9]+/)?.[0];
    assert(jobId);
    for (let i = 0; i < 100; i++) {
      const j = (await call('GET', '/jobs', undefined, child.PICHAT_TOKEN)).jobs.find(j => j.id === jobId);
      if (j?.status === 'done') break;
      if (i === 99 || j?.status === 'failed') throw Error('CLI job did not finish cleanly');
      await pause(75);
    }
    const start = await call('POST', '/jobs/' + post.job.id + '/started', { secret: post.secret });
    assert.equal(start.start, true);
    await call('POST', '/jobs/' + post.job.id + '/done', { secret: post.secret, exitCode: 0, tail: 'private-output' });
  });
  const result = (await call('GET', '/groups/' + main + '/messages?after=' + assignment.seq)).messages
    .find(m => m.meta?.type === 'task_return' && m.meta.taskId === root.id);
  assert.equal((await call('GET', '/groups/' + main + '/messages?after=' + assignment.seq)).messages
    .filter(m => m.meta?.type === 'task_return' && m.meta.taskId === root.id).length, 1);
  assert(result && result.meta.outcome === 'job_done' && !result.meta.commander);
  assert(!JSON.stringify(result).includes('private-label') && !JSON.stringify(result).includes('private-output'));
  console.log('PASS: delegated job inherits the task, revalidates on dequeue, returns a redacted result without closure');
} finally {
  if (server.exitCode == null) { server.kill(); await once(server, 'exit'); }
  rmSync(home, { recursive: true, force: true });
}
