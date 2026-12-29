// Run with node scripts/mcp-compact.mjs <pichat binary> [listener].
// Real server, run tokens, Listener, tools and inbox. Only model turns are
// replaced. No model keys, credentials, external services or local state.
import assert from 'node:assert/strict';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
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
        // Exercise clients that materialize every property advertised by
        // a read tool, even filters belonging to a different operation.
        const filters = { groupId: coord, status: 'open', mine: false, hours: 24, exceptionsOnly: false };
        const view = await tool('work_status', { ...filters, action: 'snapshot' });
        assert.equal(view.structuredContent.groupId, coord);
        const cards = await tool('work_status', { ...filters, action: 'tasks', mine: true });
        assert(JSON.stringify(cards).includes(childId));
        await tool('work_status', { ...filters, action: 'alarms', hours: 1, mine: true });
        const found = await tool('lookup', { action: 'messages', groupId: coord, fileId: '', from: '',
          query: '隔离测试', before: 99999, after: 0, limit: 10 });
        assert(JSON.stringify(found).includes('隔离测试'));
        await tool('task', { action: 'update', groupId: coord, taskId: childId, scopeVersion: created.scopeVersion, progress: 'checked' });
        console.log('PASS: populated read filters, empty file reference, and redundant local room on a versioned progress report');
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
  async function turn(agent, groupId, lastSeq, expectedTier, act, retry) {
    let called = false, failed;
    agent.listener.runWithSession = async ({ tier, prompt, mcp, env: child }) => {
      try {
        assert.equal(tier, expectedTier);
        assert(!called, 'duplicate model turn');
        called = true;
        const cfg = JSON.parse(readFileSync(mcp.file, 'utf8')).mcpServers.pichat;
        const tool = async (name, args, textOnly = false) => {
          const r = await fetch(cfg.url, { method: 'POST', headers: { ...cfg.headers, 'Content-Type': 'application/json' },
            body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } }) });
          const reply = await r.json();
          assert(!reply.error && reply.result.isError === false, JSON.stringify(reply));
          return textOnly ? reply.result.content.map(p => p.text).join('\n') : reply.result.structuredContent;
        };
        await act(tool, child, typeof prompt === 'string' ? prompt : prompt.full, cfg.headers);
      } catch (e) { failed ??= e; }
      return { ok: true, text: 'Checked.' };
    };
    await agent.listener.runJob({ groupId, lastSeq, retry });
    if (failed) throw failed;
    assert(called, 'no model turn');
  }
  // Reproduce catch-up without SSE. Give another active room the
  // opportunity to take this page, then run the retained group itself.
  async function inboxTurn(agent, groupId, seq, act) {
    const { listener, token, id } = agent;
    const pending = (await call('GET', '/inbox', undefined, token)).groups.find(g => g.id === groupId);
    assert(pending?.mentionsMe && pending.lastSeq >= seq);
    listener.enqueue(groupId, { lastSeq: pending.lastSeq });
    const merged = await listener.takeQueued('other-room', 'project', id);
    assert(!merged.some(x => x.gid === groupId), 'typed handoff wrongly merged as secondary group');
    assert(listener.queue.includes(groupId));
    const queued = listener.groups.get(groupId);
    assert(queued.pending && !queued.wake && !queued.direct);
    const lastSeq = queued.lastSeq;
    listener.queue.splice(listener.queue.indexOf(groupId), 1);
    queued.pending = queued.queued = false;
    queued.lastSeq = undefined;
    await turn(agent, groupId, lastSeq, 'project', act);
    assert(listener.state.wakeAcks[groupId + ':' + seq], 'handoff was not acknowledged in its own room');
  }
  const evidence = (await call('POST', '/groups/' + main + '/messages',
    { text: 'Synthetic reference for comparison', ignoreNew: true }, lead.token)).message.seq;
  const taskSeq = await ask(coord, '@Manager 核实已有证据');
  let request, decision, parent;
  await turn(lead, coord, taskSeq, 'project', async tool => {
    parent = await tool('task', { action: 'create', title: 'Evidence review', sourceSeq: taskSeq, risk: 'medium',
      goal: 'Verify existing receipts only', dependsOn: [] });
  });
  // DMs between creation and a fresh proposal turn do not retire the
  // card. Test both participants before the same application.
  const leadDM = (await call('POST', '/chats', { with: lead.id })).group.id;
  const reviewerDM = (await call('POST', '/chats', { with: reviewer.id })).group.id;
  await ask(leadDM, '顺便把周报整理一下');
  await ask(reviewerDM, '请核对会议清单');
  const resumeSeq = await ask(coord, '@Manager 进度怎么样了？');
  await turn(lead, coord, resumeSeq, 'project', async tool => {
    request = await tool('task', { action: 'propose', taskId: parent.taskId, scopeVersion: parent.scopeVersion, evidenceSeq: evidence });
  });
  await turn(reviewer, coord, request.seq, 'project', async tool => {
    decision = await tool('task', { action: 'decide', requestSeq: request.seq, verdict: 'approve' });
  });
  await inboxTurn(lead, coord, decision.seq, async (tool, child, content) => {
    const snap = await tool('work_status', {});
    assert(snap.rulings.some(x => x.taskId === parent.taskId && x.state === 'dispatched'));
    assert(content.includes('decisionSeq'));
  });
  const delegated = (await call('GET', '/groups/' + main + '/tasks?status=all')).tasks.filter(x => x.assignee?.id === worker.id);
  assert.equal(delegated.length, 1);
  // The owner shares a page with an outstanding read-only check. The
  // worker must redeem each message separately with its real authority.
  const ownerQuestion = await ask(main, '@Worker 进度怎么样了？');
  const checkSeq = delegated[0].sourceSeq;
  const checkKey = main + ':' + checkSeq;
  await turn(worker, main, ownerQuestion, 'project', async (tool, child, content) => {
    assert(child.PICHAT_TOKEN && !child.PICHAT_TASK_ID);
    assert(!content.includes(delegated[0].title), 'read-only check entered the owner turn');
  });
  const checkRetry = worker.listener.state.retries[checkKey];
  assert(checkRetry && !worker.listener.state.wakeAcks[checkKey]);
  await turn(worker, main, checkSeq, 'restricted', async (tool, child, content, headers) => {
    assert(!child.PICHAT_TASK_ID && !child.PICHAT_TOKEN && !child.PICHAT_TASK_IDS);
    const denied = await fetch(base + '/api/v1/jobs', { method: 'POST', headers: { ...headers, 'Content-Type': 'application/json' },
      body: JSON.stringify({ groupId: main, label: 'must-not-launch' }) });
    assert.equal(denied.status, 403, 'restricted model received a job-capable token');
    await tool('task_update', { taskId: delegated[0].id, status: 'done', progress: 'Existing evidence reviewed.' });
  }, checkRetry);
  assert(worker.listener.state.wakeAcks[checkKey]);
  console.log('PASS: mixed owner message and check use separate tokens, only the owner message gets project access');
  const returned = (await call('GET', '/groups/' + coord + '/messages?after=' + decision.seq)).messages
    .filter(m => m.meta?.type === 'work_result' && m.meta.taskId === parent.taskId);
  assert.equal(returned.length, 1);
  assert.equal(returned[0].meta.outcome, 'check_done');
  assert.equal(returned[0].meta.commander, false);
  console.log('PASS: scoped proposal, designated arbiter, inbox-only approval dispatched by PM in its own room, restricted worker');

  const workSeq = await ask(coord, '@Manager 准备核查关联作业');
  let assignment;
  await turn(lead, coord, workSeq, 'project', async tool => {
    parent = await tool('task', { action: 'create', title: 'Isolated job', sourceSeq: workSeq,
      returnTaskId: root.id, goal: 'Check job receipt', dependsOn: [] });
    assignment = await tool('delegate', { helper: 'Worker', task: 'Run a synthetic job in the test directory',
      parentTaskId: parent.taskId, sourceSeq: workSeq, dependsOn: [] });
  });
  await inboxTurn(worker, main, assignment.seq, async (tool, child) => {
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
    await ask(main, '@Worker 进度怎么样了？');
    const start = await call('POST', '/jobs/' + post.job.id + '/started', { secret: post.secret });
    assert.equal(start.start, true);
    await ask(leadDM, '整理本周其它工作记录');
    await call('POST', '/jobs/' + post.job.id + '/done', { secret: post.secret, exitCode: 0, tail: 'private-output' });
  });
  const result = (await call('GET', '/groups/' + main + '/messages?after=' + assignment.seq)).messages
    .find(m => m.meta?.type === 'task_return' && m.meta.taskId === root.id);
  assert.equal((await call('GET', '/groups/' + main + '/messages?after=' + assignment.seq)).messages
    .filter(m => m.meta?.type === 'task_return' && m.meta.taskId === root.id).length, 1);
  assert(result && result.meta.outcome === 'job_done' && !result.meta.commander);
  assert(!JSON.stringify(result).includes('private-label') && !JSON.stringify(result).includes('private-output'));
  assert(!JSON.stringify(result).includes('其它工作记录'));
  await turn(lead, main, result.seq, 'restricted', async (tool, child, content) => {
    assert(content.includes('returnSeq=' + result.seq));
    await tool('task_update', { taskId: root.id, returnSeq: result.seq, progress: 'Acknowledged result without release' });
  });
  const held = (await call('GET', '/groups/' + main + '/tasks?status=all')).tasks.find(t => t.id === root.id);
  assert.equal(held.status, 'blocked');
  assert.equal(held.progress, 'Acknowledged result without release');
  console.log('PASS: inbox-only assignment keeps its binding and delivers one restricted, acknowledged result despite an owner DM');

  // Clear earlier callbacks, then present two simultaneous assignments as
  // one unread page. A missing/foreign ID must fail before registration.
  const last = (await call('GET', '/groups/' + main + '/messages?after=' + assignment.seq)).messages.at(-1);
  await call('POST', '/groups/' + main + '/read', { seq: last.seq }, worker.token);
  const pairSeq = await ask(coord, '@Manager 分派两个单独作业');
  const cards = [];
  await turn(lead, coord, pairSeq, 'project', async tool => {
    const item = await tool('task', { action: 'create', title: 'Two jobs', sourceSeq: pairSeq, goal: 'Check both bindings', dependsOn: [] });
    for (const label of ['alpha', 'beta']) cards.push(await tool('delegate', { helper: 'Worker', task: 'Verify ' + label,
      parentTaskId: item.taskId, sourceSeq: pairSeq, dependsOn: [] }));
  });
  await turn(worker, main, cards[1].seq, 'project', async (tool, child, content) => {
    assert(!child.PICHAT_TASK_ID, 'ambiguous turn defaulted to one card');
    for (const card of cards) assert(content.includes(card.taskId));
    assert(content.includes('--task-id'));
    const launch = (label, ...opts) => spawnSync(process.execPath, [src, 'job', '--label', label, ...opts, '--', process.execPath, '-e',
      'if (process.env.PICHAT_TASK_ID || process.env.PICHAT_TASK_IDS || process.env.PICHAT_TOKEN) process.exit(8)'],
      { cwd: home, env: { ...env, PICHAT_HOME: home, PICHAT_TOKEN: child.PICHAT_TOKEN, PICHAT_GROUP: main, PICHAT_SERVER: base,
        PICHAT_TASK_IDS: child.PICHAT_TASK_IDS }, encoding: 'utf8', timeout: 15000 });
    for (const args of [[], ['--task-id', assignment.taskId]]) {
      const failed = launch('must-not-run', ...args);
      assert.notEqual(failed.status, 0);
      assert.match(failed.stderr, /--task-id/);
    }
    assert(!(await call('GET', '/jobs', undefined, child.PICHAT_TOKEN)).jobs.some(j => j.label === 'must-not-run'));
    for (const card of cards) {
      const started = launch('multi-' + card.seq, '--task-id', card.taskId);
      assert.equal(started.status, 0, started.stderr);
      const id = started.stdout.match(/j_[a-z0-9]+/)?.[0];
      assert(id);
      let receipt;
      for (let i = 0; i < 100; i++) {
        receipt = (await call('GET', '/groups/' + main + '/messages?after=' + cards[1].seq)).messages.find(m => m.meta?.jobId === id);
        if (receipt) break;
        await pause(75);
      }
      assert.equal(receipt?.meta?.status, 'done');
      assert.equal(receipt.meta.workTaskId, card.taskId);
    }
  });
  console.log('PASS: simultaneous assignments require an explicit local ID and both CLI processes return on the selected card');

  // A status question sharing the same page must get its answer without
  // consuming the approval. An actual stop still wins at dispatch.
  for (const stop of [false, true]) {
    const seq = await ask(coord, '@Manager 核实这批证据');
    let target, proposal, approval;
    await turn(lead, coord, seq, 'project', async tool => {
      target = await tool('task', { action: 'create', title: 'Pending handoff', sourceSeq: seq, risk: 'medium',
        goal: 'Check only prior receipts', dependsOn: [] });
      proposal = await tool('task', { action: 'propose', taskId: target.taskId, scopeVersion: target.scopeVersion, evidenceSeq: evidence });
    });
    await turn(reviewer, coord, proposal.seq, 'project', async tool => {
      approval = await tool('task', { action: 'decide', requestSeq: proposal.seq, verdict: 'approve' });
    });
    const question = await ask(coord, stop ? '@Manager 进度怎么样了？先暂停' : '@Manager 进度怎么样了？');
    const state = async tool => (await tool('work_status', {})).rulings.find(x => x.taskId === target.taskId)?.state;
    await turn(lead, coord, question, 'project', async tool => {
      assert.notEqual(await state(tool), 'dispatched');
    });
    const key = coord + ':' + approval.seq;
    const retry = lead.listener.state.retries[key];
    assert(retry && !lead.listener.state.wakeAcks[key], 'approval was consumed by the human response');
    await turn(lead, coord, approval.seq, 'project', async tool => {
      assert.equal(await state(tool), stop ? 'inactive' : 'dispatched');
    }, retry);
    assert(lead.listener.state.wakeAcks[key]);
  }
  console.log('PASS: an approval survives a shared status question, a real hold still prevents pickup');

  // Off restores the legacy catalog and stops automatic pickup. The
  // server-side verdict remains available to a later compact turn.
  const offSeq = await ask(coord, '@Manager 请检查回退开关');
  let offParent, offRequest, offDecision;
  await turn(lead, coord, offSeq, 'project', async tool => {
    offParent = await tool('task', { action: 'create', title: 'Check fallback', sourceSeq: offSeq, risk: 'medium',
      goal: 'Review the existing reference', dependsOn: [] });
    offRequest = await tool('task', { action: 'propose', taskId: offParent.taskId, scopeVersion: offParent.scopeVersion, evidenceSeq: evidence });
  });
  await turn(reviewer, coord, offRequest.seq, 'project', async tool => {
    offDecision = await tool('task', { action: 'decide', requestSeq: offRequest.seq, verdict: 'approve' });
  });
  const originalMode = process.env.PICHAT_COMPACT_MCP;
  process.env.PICHAT_COMPACT_MCP = 'off';
  try {
    let catalog;
    lead.listener.runWithSession = async ({ mcp }) => {
      const cfg = JSON.parse(readFileSync(mcp.file, 'utf8')).mcpServers.pichat;
      const response = await fetch(cfg.url, { method: 'POST', headers: { ...cfg.headers, 'Content-Type': 'application/json' },
        body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/list', params: {} }) });
      catalog = (await response.json()).result.tools.map(t => t.name);
      return { ok: true, text: '[SILENT]' };
    };
    await lead.listener.runJob({ groupId: coord, lastSeq: offDecision.seq });
    assert(catalog?.includes('task_update') && !catalog.includes('work_status') && !catalog.includes('task'));
  } finally {
    if (originalMode === undefined) delete process.env.PICHAT_COMPACT_MCP;
    else process.env.PICHAT_COMPACT_MCP = originalMode;
  }
  const afterOff = await ask(coord, '@Manager 进度怎么样了？');
  await turn(lead, coord, afterOff, 'project', async tool => {
    const view = await tool('work_status', {});
    assert.equal(view.rulings.find(x => x.taskId === offParent.taskId)?.state, 'approve');
  });
  console.log('PASS: compact off removes compact actions and stops automatic pickup while preserving the approval');

  // The engineer and the auditor can both receive assignments, but only
  // the engineer has the extra repair capability. Exercise native MCP
  // with the placeholder pair seen in a real parallel audit.
  await call('PUT', '/agents/' + lead.id + '/helpers', { helperIds: [worker.id, reviewer.id] });
  const audit = await ask(coord, '@Manager 请并行审计已有记录，安排独立复核');
  await turn(lead, coord, audit, 'project', async (tool, child, content) => {
    assert(content.includes('worker=' + worker.id));
    assert(!content.includes('worker=' + reviewer.id));
    const placeholder = { label: 'not-authorised', verifyLabel: 'not-authorised', exitCode: 76, brief: '仅静态底稿，不重跑' };
    const plan = { action: 'start', sourceSeq: audit, goal: 'Parallel audit', steps: [
      { key: 'evidence', title: 'Verify evidence', worker: worker.id, reviewer: reviewer.id, risk: 'high', needs: [], repair: placeholder },
      { key: 'independent', title: 'Independent audit', worker: reviewer.id, risk: 'medium', needs: [], repair: placeholder },
    ] };
    await tool('swarm', plan);
    await tool('swarm', plan);
  });
  const audits = (await call('GET', '/swarms')).runs.filter(x => x.goal === 'Parallel audit');
  assert.equal(audits.length, 1);
  const { run } = await call('GET', '/swarms/' + audits[0].id);
  assert.deepEqual(run.steps.map(x => x.worker), [worker.id, reviewer.id]);
  assert.equal(run.steps[0].reviewer, reviewer.id);
  assert(run.steps.every(x => x.state === 'queued' && !Object.hasOwn(x, 'repair')));
  console.log('PASS: parallel audit preserves independent review and omits inert repair settings on both steps');

  // Each agent has a single global quota. All five slots can belong to
  // other rooms while the current work_status view is empty.
  const alarms = (await call('GET', '/alarms', undefined, lead.token)).alarms;
  for (const x of alarms) await call('DELETE', '/alarms/' + x.id, undefined, lead.token);
  const outside = [];
  for (let i = 0; i < 5; i++) {
    const item = await call('POST', '/alarms', { groupId: leadDM, inMinutes: 30, note: 'private-reminder-' + i }, lead.token);
    outside.push(item.alarm.id);
  }
  const alarmSeq = await ask(coord, '@Manager 请核对当前提醒');
  await turn(lead, coord, alarmSeq, 'project', async tool => {
    for (const action of ['snapshot', 'alarms']) {
      const local = await tool('work_status', { action }, true);
      assert(!local.includes('private-reminder') && outside.every(id => !local.includes(id)));
    }
    const all = await tool('wake_me', { action: 'list', at: '', cancel: '', groupId: coord, inMinutes: 10, note: '', taskId: '' }, true);
    assert(outside.every(id => all.includes(id)));
    await tool('wake_me', { action: 'cancel', cancel: outside[0] });
    const target = new Date(Date.now() + 30 * 60e3);
    const matchingMinutes = 30;
    await tool('wake_me', { action: 'set', at: target.toISOString(), cancel: '', groupId: coord, inMinutes: matchingMinutes, note: 'local-check', taskId: '' });
    const local = await tool('work_status', { action: 'alarms' }, true);
    assert(local.includes('local-check') && !local.includes('private-reminder'));
  });
  console.log('PASS: work_status stays local, wake_me can reclaim a global slot when all five reminders are elsewhere');
} finally {
  if (server.exitCode == null) { server.kill(); await once(server, 'exit'); }
  rmSync(home, { recursive: true, force: true });
}
