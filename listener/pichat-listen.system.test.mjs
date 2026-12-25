import test from 'node:test';
import assert from 'node:assert/strict';
import { Listener, systemSample, cpuReading, cpuPercent } from './pichat-listen.mjs';

test('CPU measurements use the same scope and a counter delta', async () => {
  const files = { 'cpu.max': '150000 100000', 'cpu.stat': 'usage_usec 1250000\nuser_usec 1200000' };
  const read = async key => files[key] || '';
  const a = await cpuReading(read);
  assert.equal(a.cores, 1.5);
  assert.equal(a.quota, true);
  assert.equal(a.used, 1.25);
  assert.equal(cpuPercent(a, { ...a, total: a.total + 1.5, used: 2 }), 50);
  assert.equal(cpuPercent(a, a), undefined);
  delete files['cpu.max'];
  Object.assign(files, {'cpu/cpu.cfs_quota_us':'600000', 'cpu/cpu.cfs_period_us':'100000', 'cpuacct/cpuacct.usage':'3000000000'});
  const b = await cpuReading(read);
  assert.equal(b.cores, 6);
  assert.equal(b.used, 3);
  assert.equal(cpuPercent(a,b), undefined);
  assert.equal(cpuPercent(b,{...b,used:2,total:b.total+1}), undefined);
});

test('missing disk still returns a bounded sample', async () => {
  const v = await systemSample('/nonexistent-pichat-test-syscheck');
  assert.ok(v.memTotal > 0 && v.memAvailable >= 0 && v.memAvailable <= v.memTotal);
  assert.equal('listenerRSS' in v, false);
  assert.ok(v.cpuPct >= 0 && v.cpuPct <= 100);
  assert.equal(v.diskTotal, undefined);
});

test('one fixed local probe, no caller-supplied path or wake', async () => {
  const calls = [];
  const l = Object.assign(Object.create(Listener.prototype), {
    config: { dir: process.cwd() }, state: {}, call: async (...args) => calls.push(args),
  });
  const raw = JSON.stringify({ id: 'sc_abc1', dir: '/nonexistent-pichat-test-syscheck' });
  l.onEvent('system_check', JSON.stringify({ id: 'sc_cancelled' }));
  l.onEvent('system_check', raw);
  l.onEvent('system_check', raw);
  await l.systemCheck;
  assert.equal(calls.length, 1);
  const [method, url, { id, sample }] = calls[0];
  assert.deepEqual([method, url, id], ['PUT', '/me/system-check', 'sc_abc1']);
  if (process.versions.node.split('.')[0] >= 20) assert.ok(sample.diskTotal > 0);
  assert.ok(Object.values(sample).every(x => x === undefined || typeof x === 'boolean' || Number.isFinite(x)));
});

test('two samples reuse this listener’s counters and never present historic kills as current', async () => {
  const files = {
    'cpu.max': '200000 100000', 'cpu.stat': 'usage_usec 4000000\nnr_periods 130\nnr_throttled 30',
    'pids.current': '610', 'pids.max': '1024', 'pids.events': 'max 45',
    'memory.events': 'oom 7\noom_kill 4', 'cpu.pressure': 'some avg10=11.10 avg60=4.23 avg300=0.11 total=450',
    'io.pressure': 'some avg10=0 avg60=0.00 avg300=0 total=0',
  };
  const read = async file => files[file] || '';
  const state = {};
  const a = await systemSample(process.cwd(), state, read);
  assert.equal(a.pidsCurrent, 610);
  assert.equal(a.pidsMax, 1024);
  assert.equal(a.oomKills, undefined);
  assert.equal(a.pidsDenied, undefined);
  assert.equal(a.throttledPct, undefined);
  assert.equal(a.psiCpu, 4.23);
  assert.equal(a.psiIO, 0);
  assert.equal(a.psiMemory, undefined);
  assert.ok(a.psiGroup);
  assert.ok(a.cpuWindowMs >= 400);
  if (process.platform === 'linux' && a.inodeTotal) assert.ok(a.inodeFree <= a.inodeTotal);
  state.at -= 15000;
  state.cpu.total -= 30;
  files['cpu.stat'] = 'usage_usec 19000000\nnr_periods 230\nnr_throttled 34';
  files['memory.events'] = 'oom 10\noom_kill 5';
  const b = await systemSample(process.cwd(), state, read);
  assert.ok(b.cpuWindowMs >= 15000);
  assert.ok(b.cpuPct > 45 && b.cpuPct <= 50);
  assert.equal(b.throttledPct, 4);
  assert.equal(b.oomKills, 1);
  assert.equal(b.pidsDenied, 0);
  assert.equal(b.eventWindowMs, b.cpuWindowMs);
  state.at -= 15000;
  files['cpu.stat'] = 'usage_usec 5000\nnr_periods 10\nnr_throttled 0';
  files['memory.events'] = 'oom_kill 0';
  const reset = await systemSample(process.cwd(), state, read);
  assert.equal(reset.oomKills, undefined);
  assert.equal(reset.throttledPct, undefined);
  assert.ok(reset.cpuWindowMs < 10000);
});

test('v1 limit events, missing files and an expired baseline stay distinct', async () => {
  const files = { 'cpu/cpu.cfs_quota_us': '600000', 'cpu/cpu.cfs_period_us': '100000',
    'cpuacct/cpuacct.usage': '5000000', 'cpu/cpu.stat': 'nr_periods 95\nnr_throttled 5',
    'memory/memory.oom_control': 'under_oom 0\noom_kill 8', 'pids/pids.current': '32',
    'pids/pids.max': 'max', 'pids/pids.events': 'max 616', '/proc/pressure/memory': 'some avg10=0 avg60=1.20 avg300=0 total=2' };
  const state = {};
  const read = async f => files[f] || '';
  const a = await systemSample('.', state, read);
  assert.equal(a.pidsCurrent, 32);
  assert.equal(a.pidsMax, undefined);
  assert.equal(a.psiMemory, 1.2);
  assert.ok(!a.psiGroup);
  state.at -= 15000;
  files['pids/pids.events'] = 'max 621';
  const b = await systemSample('.', state, read);
  assert.equal(b.throttledPct, undefined); // no elapsed periods
  assert.equal(b.oomKills, 0);
  assert.equal(b.pidsDenied, 5);
  state.at -= 60000;
  const minute = await systemSample('.', state, read);
  assert.ok(minute.cpuWindowMs >= 60000 && minute.eventWindowMs >= 60000);
  state.at -= 90000;
  const c = await systemSample('.', state, read);
  assert.equal(c.eventWindowMs, undefined);
  assert.equal(c.oomKills, undefined);
  assert.equal(c.pidsDenied, undefined);
});

test('Linux without quota uses aggregate CPU ticks, not the root container usage', async () => {
  const a = await cpuReading(async f => f === 'cpu.max' ? 'max 100000'
    : f === '/proc/stat' ? 'cpu  2 1 7 80 5 1 1 3 1 0\ncpu0 1\ncpu1 2\n' : '');
  assert.equal(a.cores, 2);
  assert.equal(a.total, 100);
  assert.equal(a.used, 15);
  assert.equal(a.quota, false);
});
