import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { Listener } from './pichat-listen.mjs';

test('a work check never enters the model with a commander run token', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'pl-check-'));
  try {
    const config = { agentId: 'a_me', agent: 'claude', maxTier: 'project', sessionScope: 'group', server: 'http://127.0.0.1:9' };
    const l = new Listener({ dir, config, token: 'agent-token' });
    const calls = [];
    let run, mcpText;
    l.log = () => {};
    l.refreshModels = () => {};
    l.reportRuntime = () => {};
    l.mcpAvailable = async () => true;
    l.call = async (method, p, body, token) => {
      calls.push({ method, p, body, token });
      if (p === '/run-tokens') {
        return body.maxTier === 'restricted'
          ? { token: 'restricted-token', tier: 'restricted', commander: true, pilotPlanning: true, authorityVersion: 1, effects: [], expiresAt: Date.now() + 3600e3 }
          : { token: 'project-token', tier: 'project', commander: true, pilotPlanning: true, authorityVersion: 1, effects: [], expiresAt: Date.now() + 3600e3 };
      }
      if (p === '/groups/g') {
        return { group: { id: 'g', kind: 'group', members: [{ id: 'a_me', lastReadSeq: 0 }], compactTools: ['work_status'] } };
      }
      if (p.startsWith('/groups/g/messages')) {
        return { messages: [
          { seq: 19, kind: 'text', text: 'ordinary owner context', new: true,
            author: { id: 'owner', kind: 'human', canCommandYou: true }, mentions: [] },
          { seq: 20, kind: 'text', text: 'check only existing evidence', new: true, mentions: ['a_me'],
            author: { id: 'pm', kind: 'agent', canCommandYou: false },
            meta: { type: 'work_check', agentId: 'a_me', taskId: 't_check' } },
        ] };
      }
      if (p === '/me') return { lang: 'en', displayName: 'Worker' };
      return {};
    };
    l.runWithSession = async (args) => {
      run = args;
      mcpText = args.mcp?.file ? fs.readFileSync(args.mcp.file, 'utf8') : '';
      return { ok: true, text: '[SILENT]' };
    };

    await l.runJob({ groupId: 'g', lastSeq: 20, wake: { groupId: 'g', seq: 20, wakeId: 'w_check', commander: true } });

    assert.equal(run.tier, 'restricted');
    assert.equal(run.env.PICHAT_TOKEN, undefined);
    assert.match(mcpText, /Bearer restricted-token/);
    assert.ok(!mcpText.includes('project-token'));
    assert.ok(calls.some(c => c.method === 'POST' && c.p === '/run-tokens' && c.body.maxTier === 'restricted'));
    assert.ok(calls.some(c => c.method === 'DELETE' && c.p === '/run-tokens' && c.token === 'project-token'));
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('compact read-only tools do not force an interrupted turn to pause', async () => {
  const mod = await import('./pichat-listen.mjs');
  assert.equal(typeof mod.mayWrite, 'function');
  const { mayWrite } = mod;
  for (const [name, input] of [
    ['work_status', {}],
    ['mcp__pichat__work_status', { action: 'tasks' }],
    ['lookup', { action: 'messages', query: 'evidence' }],
    ['mcp__pichat__lookup', { action: 'attachment', fileId: 'f_1' }],
    ['web', { action: 'fetch', url: 'https://example.com' }],
    ['mcp__pichat__web', { action: 'search', query: 'docs' }],
    ['recall', { action: 'personal' }],
    ['mcp__pichat__recall', { action: 'project' }],
    ['wake_me', {}],
    ['mcp__pichat__wake_me', { action: 'list' }],
    ['swarm', { action: 'status' }],
    ['list_files', {}],
  ]) assert.equal(mayWrite(name, input), false, `${name} ${JSON.stringify(input)}`);

  for (const [name, input] of [
    ['task', { action: 'create', title: 'work' }],
    ['mcp__pichat__task', { action: 'update', taskId: 't_1' }],
    ['message', { action: 'send', text: 'hello' }],
    ['remember', { action: 'project', content: 'evidence' }],
    ['forget', { action: 'personal', memoryId: 'm_1' }],
    ['wake_me', { action: 'set', inMinutes: 10 }],
    ['wake_me', { action: 'cancel', cancel: 'a_1' }],
    ['wake_me', { action: 'list', cancel: 'a_1' }],
    ['wake_me', { action: 'list', inMinutes: 10 }],
    ['mcp__pichat__wake_me', { action: 'set', note: 'check' }],
    ['swarm', { action: 'start' }],
    ['other__web', { action: 'fetch' }],
    ['mcp__other__work_status', {}],
  ]) assert.equal(mayWrite(name, input), true, `${name} ${JSON.stringify(input)}`);
});

test('wake list becomes read-only only when the server confirms action semantics', async () => {
  const { mayWrite } = await import('./pichat-listen.mjs');
  const autoFilled = { action: 'list', at: '', cancel: '', groupId: 'g', inMinutes: 10, note: '', taskId: '' };
  assert.equal(mayWrite('wake_me', autoFilled), true, 'old servers may act on populated fields');
  assert.equal(mayWrite('mcp__pichat__wake_me', autoFilled, { wakeListReadOnly: true }), false);
  assert.equal(mayWrite('mcp__pichat__wake_me', { ...autoFilled, cancel: 'al_1' }, { wakeListReadOnly: true }), false);
  for (const value of [undefined, null, 'bad', '[]', {Action: 'set', InMinutes: 10},
    {action:'list',Action:'set',inMinutes:10}, {action:'list',inMinutes:'garbage'}]) {
    assert.equal(mayWrite('wake_me', value, {wakeListReadOnly:true}),true);
  }
  for (const action of ['set', 'cancel', 'unknown']) {
    assert.equal(mayWrite('wake_me', { action, inMinutes: 10 }, { wakeListReadOnly: true }), true, action);
  }
  assert.equal(mayWrite('wake_me', { inMinutes: 10 }, { wakeListReadOnly: true }), true);
});

test('every CLI parser carries the server-confirmed wake list policy', async () => {
  const { outputParser } = await import('./pichat-listen.mjs');
  const args = { action: 'list', at: '', cancel: '', groupId: 'g', inMinutes: 10, note: '', taskId: '' };
  const cases = {
    agy: { event: 'step_update', step_update: { step_type: 'tool', tool_info: { name: 'mcp__pichat__wake_me', parameters: args } } },
    codex: { type: 'item.started', item: { id: 'wake', type: 'mcp_tool_call', server: 'pichat', tool: 'mcp__pichat__wake_me', arguments: args } },
    claude: { type: 'assistant', uuid: 'wake-call', message: { content: [{ type: 'tool_use', name: 'mcp__pichat__wake_me', input: args }] } },
    pi: { type: 'tool_execution_start', toolName: 'mcp__pichat__wake_me', args },
  };
  for (const [agent, event] of Object.entries(cases)) {
    for (const confirmed of [true, false]) {
      let marked = 0;
      const parser = outputParser(agent, () => marked++, confirmed ? { wakeListReadOnly: true } : {});
      parser.line(JSON.stringify(event));
      assert.equal(marked, confirmed ? 0 : 1, `${agent} confirmed=${confirmed}`);
    }
  }
});
