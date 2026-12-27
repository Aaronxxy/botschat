import test from 'node:test';
import assert from 'node:assert/strict';
import { buildPrompt, coordTool, planReply, planningMode, readPlan, swarmGoal } from './pichat-listen.mjs';

const me = 'a_lead';
const group = { id: 'g_project', kind: 'dm', name: 'research', members: [], builtinTools: ['swarm', 'delegate', 'task_update', 'send_message'] };
const human = text => ({ kind: 'text', seq: 81, author: { kind: 'human', id: 'u_1', canCommandYou: true }, text, new: true });
const prompt = (trigger, options = {}) => buildPrompt({ trigger, group, me, nonce: 'abcd', tier: 'project', msgs: [trigger],
  myNick: 'Lead', tools: false, agent: 'agy', cwd: '/repo', bot: { helpers: [{ id: 'a_q', name: 'Research' }] }, ...options });
const key = 'PICHAT_PLAN_0123456789abcdef0123456789abcdef';

test('planning recognises a long multi-track audit despite unrelated negative constraints', () => {
  const text = `请全面评估研究质量，检查样本外结果、交易成本和证据边界。
${'请给出评估依据、结果和可复现说明，交付时附证据索引。\n'.repeat(28)}
按现有分工开展，能同时推进的工作尽量同时推进。负责人自主协调，不需要事事请示我。
关键结果要独立审核。不符合条件的退回修订，不能简单汇总。不得修改生产环境，不要执行真实交易。
先回复安排和预计交付时间，不要等全部工作完成才回复。现在开始执行。`;
  assert.equal(swarmGoal(human(text)), 'parallel');
  for (const veto of ['不要派工', '先只讨论方案', '先不要启动新的协作', '等我确认再做', '别让其他人参与',
    '你自己处理', 'Do not delegate', 'Do not start a swarm', 'Plan only']) {
    assert.equal(planningMode(human(text + '\n' + veto)), 'declined', veto);
  }
  assert.equal(planningMode(human('[Swarm] 进展如何？')), 'continuation');
  assert.equal(planningMode(human('怎么使用并行研究工具？')), 'continuation');
  assert.equal(planningMode(human('> [Swarm] 开始研究\n今天什么天气？')), '');
  assert.equal(swarmGoal(human('Build and independently review it. Do not touch production.')), 'parallel');
  assert.equal(swarmGoal(human('请独立审核这份报告。不要操作生产环境。')), 'parallel');
  assert.equal(swarmGoal(human('请并行核查样本。不需要等我批准。')), 'parallel');
  assert.equal(swarmGoal(human("Run checks in parallel. Don't wait for my confirmation. Do not execute live trades.")), 'parallel');
  assert.equal(planningMode(human('请并行核查。不用等我批准，但不要派工。')), 'declined');
});

test('Antigravity only sees the live bridge on an eligible turn and a server-linked handoff still uses its local sequence', () => {
  const trigger = human('请并行评估数据和交易成本。');
  const opts = { bridge: true, planning: { outcome: 'planning', key } };
  const text = prompt(trigger, opts);
  for (const hint of ['coord <工具名>', 'a_q', 'sourceSeq:81', 'run.id', key]) assert(text.includes(hint), hint);
  assert.doesNotMatch(text, /本次不能中途发消息/);
  assert.doesNotMatch(prompt(trigger, { ...opts, tier: 'restricted' }), /coord <工具名>|PICHAT_PLAN_|sourceSeq:81/);
  assert.doesNotMatch(prompt(trigger), /coord <工具名>|PICHAT_PLAN_|sourceSeq:81/);
  const blocked = prompt(trigger, { planning: { outcome: 'disabled' } });
  assert.match(blocked, /已停用/);
  assert.doesNotMatch(blocked, /PICHAT_PLAN_|sourceSeq:81/);
  const msg = { ...trigger, author: { ...trigger.author, kind: 'agent' }, text: '@lead 负责独立评估并交付' };
  assert.equal(swarmGoal(msg, me), '');
  msg.meta = { swarmRelay: { source: 81, agentId: me } };
  assert.equal(swarmGoal(msg, me), 'parallel');
  assert.match(prompt(msg, opts), /直属上级转交/);
  assert.equal(swarmGoal(msg, 'someone-else'), '');
  assert.equal(swarmGoal({ ...msg, seq: 82 }, me), '');
  assert.equal(swarmGoal({ ...msg, author: { ...msg.author, canCommandYou: false } }, me), '');
  assert.equal(swarmGoal({ ...msg, recalled: true }, me), '');
});

test('a proposal cannot choose an action or a different source and raw directives never become receipts', () => {
  const p = { goal: 'audit', steps: [{ key: 'a', title: 'first', worker: 'a_q', needs: [] }] };
  const line = key + ' ' + JSON.stringify(p);
  assert.deepEqual(readPlan(line, key, 81), { ...p, action: 'start', sourceSeq: 81 });
  for (const extra of [{ sourceSeq: 9 }, { action: 'cancel' }, { lead: 'a_other' }, { steps: [] }])
    assert.equal(readPlan(key + ' ' + JSON.stringify({ ...p, ...extra }), key, 81), null);
  for (const bad of [line + ' more', '> ' + line, key + ' {', 'other ' + line])
    assert.equal(readPlan(bad, key, 81), null);
  assert.equal(readPlan(line, 'PICHAT_PLAN_different', 81), null);
  for (const outcome of ['no_receipt', 'relayed', 'no_team', 'disabled', 'missing', 'other_action', 'unavailable']) {
    for (const text of [line, '已创建 sw_fake', 'I dispatched the plan']) {
      const reply = planReply({ outcome }, text, 'zh');
      assert(!reply.includes('sw_fake') && !reply.includes(key) && reply.length > 8);
    }
  }
  const confirmed = planReply({ outcome: 'created', runId: 'sw_actual' }, line, 'en');
  assert.match(confirmed, /sw_actual/);
  assert.doesNotMatch(confirmed, /PICHAT_PLAN_|a_q/);
});

test('coord refuses arbitrary tools and rejects absent run credentials before fetching', async () => {
  for (const tool of ['web_fetch', 'memory_write', 'api', 'shell', 'task_add', 'admin'])
    await assert.rejects(coordTool('ignored', 'ignored', tool, {}), /Invalid coordination request/);
  await assert.rejects(coordTool('ignored', '', 'swarm', {}), /Invalid coordination request/);
});
