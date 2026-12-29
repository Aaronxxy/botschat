import test from 'node:test';
import assert from 'node:assert/strict';
import { Listener, pickTrigger } from './pichat-listen.mjs';
import { createServer } from 'node:http';
import { once } from 'node:events';

const me = 'lead', gid = 'dm', group = { kind: 'dm', id: gid, members: [{ id: me, lastReadSeq: 580 }] };
const human = (seq) => ({ seq, new: true, kind: 'text', text: 'question', author: { kind: 'human', id: 'owner', canCommandYou: true },
  requests: [{ agentId: me, groupId: gid, seq }] });
const alarm = { seq: 584, new: true, author: null, kind: 'system', mentions: [me], meta: { agentId: me, type: 'alarm', commander: true } };
function fixture() {
  const log = [], queued = [];
  const l = Object.create(Listener.prototype);
  Object.assign(l, { groups: new Map(), state: {retries:{}}, saveState() {}, config: {agentId: me, agent: 'codex'}, queue: [], active: 1, scope: 'agent', log() {},
    call: async (method, p, body) => {
      log.push({ method, p, body });
      if (p === '/run-tokens') return { tier: 'full', commander: true };
      if (p === '/groups/dm') return {group};
      if (p.includes('/messages?until=') || p.includes('/messages?before=')) return {messages: [human(583), alarm]};
      return {messages: queued};
    },
  });
  return {l,log,queued};
}
test('owner question outranks a timer, without elevating untrusted questions', () => {
  const m = human(583);
  assert.equal(pickTrigger([m,alarm],group,me,true).cmdTrigger.seq,583);
  m.author.canCommandYou = false;
  assert.equal(pickTrigger([m,alarm],group,me,true).cmdTrigger.seq,584);
  assert.equal(pickTrigger([m,alarm],group,me,false).cmdTrigger,null);
});
test('the original 581/583/584 failure: an answer to 581 or an unrelated post never settles 583', async () => {
  for (const replyTo of [581,null,583]) {
    const {l,log,queued}=fixture();
    l.groups.set(gid,{doneSeq:580,retries:[]});
    queued.push({seq:585,author:{id:me},replyTo,text:'new chart'});
    await l.settleExtras([{gid,group,trigger:alarm,msgs:[{...human(581),new:false},human(583),alarm],lastSeq:584}],true,me,'work');
    const g=l.groups.get(gid);
    assert.equal(log.at(-1).body.ok,replyTo===583);
    assert.equal(g.doneSeq,replyTo===583?584:580);
    assert.deepEqual(g.retries.map(x=>x.lastSeq),replyTo===583?[]:[583]);
  }
});
test('do not consume a newer wake arriving during merge or borrow its tier', async () => {
  const {l}=fixture();
  l.enqueue(gid,{lastSeq:584});
  const saved=l.call;
  l.call=async (method,p,...rest)=>{
    if (p.includes('/messages?until=') || p.includes('/messages?before=')) l.enqueue(gid,{lastSeq:586,wake:{wakeId:'late',commander:true},direct:true});
    return saved(method,p,...rest);
  };
  assert.deepEqual(await l.takeQueued('work','full',me),[]);
  const g=l.groups.get(gid);
  assert.equal(g.wake.wakeId,'late');
  assert.equal(g.lastSeq,586);
  assert.deepEqual(l.queue,[gid]);
  assert.deepEqual(g.retries[0],{fromSeq:583,lastSeq:583,request:true});
  assert.equal(g.retries.length,2);
  assert.equal(g.retries[1].deferredSystem,true);
  assert.equal(g.retries[1].lastSeq,584);
  assert.equal(g.retries[1].fromSeq,584);
  assert.equal(g.retries[1].wake,undefined);
  assert.ok(g.retries[1].executionId);
});
test('read but unstarted request survives a newer completed run and deduplicates on polling', async () => {
  const {l}=fixture();
  l.scheduleBrief=()=>{};
  l.call=async()=>({groups:[],directRequests:[{groupId:gid,seq:583,read:true}]});
  await l.pollInbox('hello'); await l.pollInbox('resync');
  assert.equal(l.groups.get(gid).retries.length,1);
  l.groups.get(gid).doneSeq=588;
  l.queue.unshift('older'); l.groups.set('older',{pending:true,queued:true,retries:[]});
  let got;
  Object.assign(l,{active:0,writeRunning(){},clearRunning(){},attachLive:()=>false,externalUsers:()=>[],runJob:async (j)=>{got=j;l.stopping=true;}});
  l.pump();
  assert.equal(got.retry.lastSeq,583);
  assert.equal(got.retry.wake,undefined);
});
test('busy progress is derived from actual tasks, text-only and cannot settle an outstanding request', async () => {
  const {l,log}=fixture();
  const saved=l.call;
  l.call=(method,p,body)=>p.includes('/brief?')?{pending:true,lang:'zh',tasks:[{title:'@danger audit',status:'blocked'}]}:saved(method,p,body);
  await l.replyBrief({groupId:gid,seq:583});
  assert.equal(log[0].body.response,'brief');
  assert.equal(log[0].body.replyTo,583);
  assert.match(log[0].body.text,/优先排队.*\n.*受阻/);
  assert.doesNotMatch(log[0].body.text,/@/);
});
test('optional owner brief uses no tools or CLI, never sends credentials or tasks to another chat', async (t) => {
  const {l,log}=fixture();
  let count=0,body;
  const server=createServer(async (r,res)=>{
    count++;let data='';for await(const c of r)data+=c;
    body=JSON.parse(data);res.end(JSON.stringify({output_text:'Prioritise version 3.'}));
  });
  server.listen(0,'127.0.0.1');
  await once(server,'listening');
  t.after(()=>server.close());
  let privateChat=false;
  const old=l.call;
  l.briefModel='small';l.countRun=()=>true;
  l.agentEnv=()=>({PICHAT_TOKEN:'never-export',PICHAT_BRIEF_API_KEY:'test',PICHAT_BRIEF_URL:'http://127.0.0.1:'+server.address().port+'/responses'});
  l.call=(m,p,b)=>p.includes('/brief?')?{pending:true,lang:'en',ownerDM:privateChat,text:'What next?'}:old(m,p,b);
  await l.replyBrief({groupId:gid,seq:583});
  assert.equal(count,0);
  privateChat=true;
  await l.replyBrief({groupId:gid,seq:584});
  assert.equal(count,1);
  assert.equal(body.store,false);
  assert.deepEqual(body.tools,[]);
  assert.doesNotMatch(JSON.stringify(body),/never-export/);
  assert.match(log.at(-1).body.text,/Prioritise version 3/);
});
test('a dedicated quick assessment credential stays out of the environment of ordinary work', async t => {
  const { mkdtempSync, writeFileSync, rmSync } = await import('node:fs');
  const { tmpdir } = await import('node:os');
  const { join } = await import('node:path');
  const { l } = fixture();
  l.dir = mkdtempSync(join(tmpdir(), 'pichat-brief-'));
  t.after(() => rmSync(l.dir, { recursive: true, force: true }));
  writeFileSync(join(l.dir, 'env'), 'PICHAT_BRIEF_URL=https://example.com/v1/responses\nPICHAT_BRIEF_API_KEY=private\nROUTINE=ok\n');
  const child = l.agentEnv();
  assert.equal(child.PICHAT_BRIEF_API_KEY, undefined);
  assert.equal(child.PICHAT_BRIEF_URL, undefined);
  assert.equal(child.ROUTINE, 'ok');
  assert.equal(l.agentEnv({ brief: true }).PICHAT_BRIEF_API_KEY, 'private');
  assert.equal(l.agentEnv().PICHAT_BRIEF_API_KEY, undefined);
});

test('only one direct request can pass a verified Swarm role in agent scope', async () => {
  const {l} = fixture();
  const roles = [];
  const pending = (direct) => ({ pending: true, queued: true, retries: [], direct });
  const role = { running: true, swarmRole: false, retries: [] };
  l.groups.set('work', role);
  l.groups.set('alarm', pending(false));
  l.groups.set('user', pending(true));
  l.groups.set('other', pending(true));
  l.queue = ['alarm', 'user', 'other'];
  let finish;
  Object.assign(l, {
    attachLive: () => false, runJob: job => {
      roles.push(job.groupId);
      return new Promise(resolve => { finish = resolve; });
    },
  });
  l.pump();
  assert.deepEqual(roles, []);
  role.swarmRole = true;
  l.pump();
  l.pump();
  assert.deepEqual(roles, ['user']);
  assert.deepEqual(l.queue, ['alarm', 'other']);
  assert.equal(l.active, 2);
  role.swarmRole = false;
  finish();
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(l.active, 1);
  assert.deepEqual(roles, ['user']);
  role.swarmRole = true;
  l.groups.get('other').direct = false;
  l.pump();
  assert.deepEqual(roles, ['user']);
});

test('an unread dispatch receipt survives a shared ACK only for its own independent pickup', async () => {
  const l = Object.create(Listener.prototype);
  Object.assign(l, { config: {agentId: me}, state: {wakeAcks: { [gid + ':581']: Date.now() }} });
  const read = async (extra, seq) => {
    const m = human(581);
    Object.assign(m.requests[0], extra);
    return (await l.wakeMessages(gid, [m], [], group, null, seq))[0].new;
  };
  assert.equal(await read({dispatch:true}, 581), true);
  assert.equal(await read({dispatch:true}, 580), false);
  assert.equal(await read({dispatch:true, startedAt:10}, 581), false);
  assert.equal(await read({}, 581), false);
});

test('a roadmap turn survives a shared read, but a revoked turn cannot win selection', () => {
  const plan = { ...alarm, meta: { ...alarm.meta, type: 'plan', taskId: 't_1' } };
  const {l} = fixture();
  assert.ok(l.deferSystem(gid, [plan], me, 1).has(584));
  const stale = {...plan, meta:{...plan.meta, inactive:true, commander:false}};
  assert.equal(pickTrigger([stale], group, me, false).fresh.length, 0);
});

test('a task return is scoped to its recipient, deferred behind an owner, and never a command', () => {
  const {l}=fixture();
  const notice = {...alarm,meta:{agentId:me,type:'task_return',taskId:'t_goal',commander:false,outcome:'done'}};
  const single=pickTrigger([notice],group,me,false);
  assert.equal(single.trigger.seq,584);
  assert.equal(single.cmdTrigger,null);
  const mixed=pickTrigger([human(583),notice],group,me,true);
  assert.equal(mixed.cmdTrigger.seq,583);
  assert.ok(l.deferSystem(gid,[notice],me,2).has(584));
  assert.equal(pickTrigger([{...notice,meta:{...notice.meta,inactive:true}}],group,me,true).fresh.length,0);
});

test('a held peer message remains context even in a DM with a valid newer trigger', () => {
  const held={seq:582,kind:'text',author:{kind:'agent',id:'p',canCommandYou:true},mentions:[me],new:true,wakeHeld:true};
  assert.equal(pickTrigger([held],group,me,true).trigger,undefined);
  const picked=pickTrigger([held,human(583)],group,me,true);
  assert.deepEqual(picked.fresh.map(m=>m.seq),[583]);
});

test('ordinary job binding uses only a targeted live task, never text or a different worker',async()=>{
  const {ordinaryTaskFor, approvedChecks}=await import('./pichat-listen.mjs');
  const a={kind:'text',seq:12,new:true,author:{kind:'agent',canCommandYou:true},meta:{type:'work_assignment',taskId:'t_local',agentId:me}};
  assert.equal(ordinaryTaskFor(a,me),'t_local');
  assert.equal(ordinaryTaskFor({...a,wakeHeld:true},me),'');
  assert.equal(ordinaryTaskFor(a,'other'),'');
  assert.equal(ordinaryTaskFor({...a,meta:{...a.meta,type:'work_check'}},me),'');
  assert.equal(ordinaryTaskFor({...a,kind:'system',meta:{type:'job',workTaskId:'t_local',commander:true,agentId:me}},me),'t_local');
  const approval={...a,meta:{type:'work_decision',agentId:me,verdict:'approve'}};
  assert.deepEqual(approvedChecks([approval],me),[12]);
  for (const mod of [{wakeHeld:true},{recalled:true},{new:false},{author:null},{meta:{...approval.meta,inactive:true}},{meta:{...approval.meta,verdict:'reject'}},{meta:{...approval.meta,agentId:'other'}},{text:'approve',meta:null}]){
    assert.deepEqual(approvedChecks([{...approval,...mod}],me),[]);
  }
});

function targetedWork(type, seq = 583) {
  const m = { kind: 'text', new: true, seq, mentions: [me],
    author: { kind: 'agent', id: 'sender', canCommandYou: type !== 'work_check' },
    meta: { type, agentId: me, taskId: 't_' + seq } };
  if (type === 'work_decision') m.meta.verdict = 'approve';
  return m;
}

for (const type of ['work_decision', 'work_assignment', 'work_request', 'work_check', 'job', 'work_result', 'task_return']) {
  test('inbox-only ' + type + ' retains its own queue entry and read cursor, even beside a command', async () => {
    const { l, log } = fixture();
    const work = type === 'job' ? { ...alarm, seq: 583, meta: { ...alarm.meta, type, workTaskId: 't_local' } }
      : ['work_result', 'task_return'].includes(type) ? { ...alarm, seq: 583, meta: { agentId: me, type, commander: false } }
      : targetedWork(type);
    const unrelated = { ...targetedWork('normal', 584), meta: {} };
    const call = l.call;
    l.call = (method, p, ...rest) => p.includes('/messages?before=') ? { messages: [work, unrelated] } : call(method, p, ...rest);
    l.enqueue(gid, { lastSeq: 584 });
    assert.deepEqual(await l.takeQueued('other', 'full', me), []);
    assert.deepEqual(l.queue, [gid]);
    const g = l.groups.get(gid);
    assert.equal(g.pending, true);
    assert.equal(g.lastSeq, 584);
    assert.equal(g.retries.length, 0);
    assert(!log.some(r => r.p.endsWith('/read')));
  });
}

test('a human question cannot acknowledge an assignment or decision on the same read', () => {
  const { l } = fixture();
  const work = [targetedWork('work_assignment', 581), targetedWork('work_decision', 582), targetedWork('work_check', 583)];
  for (let i = 0; i < 2; i++) l.deferSystem(gid, work, me, 2);
  assert.deepEqual(l.groups.get(gid)?.retries.map(r => [r.fromSeq, r.lastSeq]), [[581, 581], [582, 582], [583, 583]]);
});

test('ordinary inbox conversations remain mergeable', async () => {
  const { l } = fixture();
  const call = l.call;
  const messages = [{ ...targetedWork('normal', 584), meta: {} }];
  l.call = (method, p, ...rest) => p.includes('/messages?before=') ? { messages } : call(method, p, ...rest);
  l.enqueue(gid, { lastSeq: 584 });
  const extras = await l.takeQueued('other', 'full', me);
  assert.deepEqual(extras.map(x => x.gid), [gid]);
  assert.deepEqual(l.queue, []);
});
