import test from 'node:test';
import assert from 'node:assert/strict';
import { buildPrompt, pickTrigger, Listener, briefSnapshot } from './pichat-listen.mjs';

const me = 'a_me';
const group = { id: 'g1', kind: 'group', name: 'research', members: [{ id: 'u1', nick: 'julio', kind: 'human' }, { id: me, nick: 'lead', kind: 'agent' }],
  builtinTools: ['swarm','task_list','task_update','send_message','delegate'], swarms: [{id:'sw_123', revision:6}] };
const human = { seq: 6, kind:'text', author:{id:'u1',kind:'human',name:'Julio',canCommandYou:true}, text:'@lead [Swarm] compare', mentions:[me], new:true, createdAt:Date.now() };
const notice = { seq:7, kind:'system',author:null, text:'new experiment',mentions:[me],new:true, meta:{type:'swarm',agentId:me,commander:true,swarmId:'sw_123',step:'A',taskId:'t_1',action:'assign'} };
const prompt = (trigger, opts={}) => buildPrompt({ nonce:'abcd',group,trigger, msgs:[trigger],tier:'project',tools:true,me,myNick:'lead',cwd:'/x',agent:'codex',bot:{org:{title:'Team lead'}},...opts });

test('Swarm: leader gets short-turn instructions on authorised goals, not quoted or unavailable tools', () => {
  const en = prompt(human,{lang:'en'});
  assert.match(en,/The user selected Swarm/);
  assert.match(en,/sourceSeq:6/);
  assert.match(en,/End this turn without waiting/);
  assert.match(en,/sw_123/);
  assert.match(prompt(human),/不等实验/);
  for(const v of [{tools:false,agent:'agy'},{tier:'restricted'},{group:{...group,builtinTools:[]}}]) assert.doesNotMatch(prompt(human,v),/sourceSeq:6/);
  assert.doesNotMatch(prompt({...human,author:{...human.author,canCommandYou:false}}), /sourceSeq:6/);
  assert.doesNotMatch(prompt({...human,author:{...human.author,kind:'agent'}}), /sourceSeq:6/);
});

test('Swarm: assignment, review and final summary have distinct, role-limited prompts', () => {
  const assign = prompt(notice);
  assert.match(assign,/mark_file_used/);
  assert.match(assign,/checkMinutes/);
  assert.match(assign,/taskId,deliverySeq/);
  assert.doesNotMatch(assign,/用户选择了 Swarm/);
  const review = { ...notice, meta: {...notice.meta,action:'review'} };
  assert.match(prompt(review,{lang:'en'}),/Independently verify/);
  assert.match(prompt({...review,meta:{...review.meta,action:'check',review:true}}),/不能代替 owner 批准/);
  const complete = prompt({...notice,meta:{...notice.meta,action:'complete'}});
  assert.match(complete,/允许公开的摘要/);
  assert.doesNotMatch(complete,/taskId,deliverySeq/);
});

test('Swarm: a person wins a mixed batch. Dead notices never elevate a resumed run', () => {
  assert.equal(pickTrigger([human,notice],group,me,true).trigger,human);
  for (const extra of [{inactive:true},{commander:false}]) {
    assert.equal(pickTrigger([{...notice,meta:{...notice.meta,...extra}}],group,me,true).trigger,undefined);
  }
  const queued=[];
  const state={retries:{}};
  const f = {state,enqueue:(gid,x)=>queued.push(x.retry),saveState(){}};
  const batch=[human,notice,{...notice,seq:8},{...notice,seq:9,meta:{...notice.meta,inactive:true}}];
  for(let i=0;i<2;i++) Listener.prototype.deferSystem.call(f,group.id,batch,me,2);
  assert.deepEqual(queued.map(x=>x.lastSeq),[7,8]);
  assert.notEqual(queued[0].executionId,queued[1].executionId);
  assert.ok(queued.every(x=>x.lastSeq===x.fromSeq && x.deferredSystem && x.authorityVersion===2));
});

test('Swarm: counts are labelled, and only an owner snapshot carries private self-reports', () => {
  const r={state:'running',counts:{total:6,doing:3,waiting:3,done:0,review:0,queued:0,blocked:0,skipped:0}};
  const snap={swarms:[r],tasks:[{title:'do not include'}]};
  assert.match(briefSnapshot(snap,6,{busy:true}), /已完成 0\/6，执行中 3，待接单 0，待审核 0，等待 3/);
  assert.doesNotMatch(briefSnapshot(snap,6,{busy:true}), /do not include|18\/63/);
  r.progress=[{key:'A',text:'18/63 @all\nKeep going',at:Date.now()}];
  const brief=briefSnapshot({...snap,lang:'en'},6,{busy:true});
  assert.match(brief,/reported · 18\/63/);
  assert.doesNotMatch(brief,/@all|\nKeep going/);
});

test('Swarm distinguishes explicit goals, separable work, simple questions and replies to existing plans',async()=>{
  const {swarmGoal}=await import('./pichat-listen.mjs');
  const goal=text=>swarmGoal({...human,text});
  assert.equal(goal('@lead 分组研究收益和风险，最后独立审核'),'parallel');
  assert.equal(goal('Build and independently review the dashboard'),'parallel');
  assert.equal(goal('请开启 Swarm 处理报告'),'explicit');
  for (const text of ['@lead 今天谁在忙？','不要启用 Swarm，并行方案先只讨论','> [Swarm] run in parallel','请介绍一下并行研究的流程','[Swarm] 进度怎么样？','Explain how to run a swarm','Do not use swarm to test this','```[Swarm] run tests```']) assert.equal(goal(text),'',text);
  for (const text of ['不要启用 Swarm，先讨论并行方案','先别派工','Don’t launch a swarm','No Swarm, plan only']) {
    const request = {...human,text};
    assert.equal(swarmGoal(request),'');
    assert.doesNotMatch(prompt(request),/sourceSeq:6/);
    assert.match(prompt(request,{lang:'en'}),/Do not start a new Swarm/);
  }
  assert.equal(swarmGoal({...human,recalled:true}),'');
  assert.equal(swarmGoal({...human,author:{...human.author,kind:'agent'}}),'');
  const part=extra=>prompt({...notice,meta:{...notice.meta,...extra}},{lang:'en'});
  assert.match(part({action:'narrate'}),/through:run.pulse/);
  assert.doesNotMatch(part({action:'narrate'}),/taskId,deliverySeq/);
  assert.match(part({action:'return'}),/parent step/);
  assert.match(part({action:'peer',ref:98}),/event #98/);
  assert.match(part({action:'stall'}),/genuine blocks/);
  assert.match(part({action:'helpers'}),/commits and failures/);
  assert.match(part({action:'assign'}),/action:"branch"/);
});
