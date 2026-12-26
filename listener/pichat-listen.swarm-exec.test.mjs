import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { setTimeout as after } from 'node:timers/promises';
import { Listener, swarmSessionKey, swarmDirectory } from './pichat-listen.mjs';

function lab(t) {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'pichat swarm '));
  t.after(() => fs.rmSync(tmp, {recursive:true, force:true}));
  const dir = path.join(tmp, 'listener'), base = path.join(tmp, 'project');
  fs.mkdirSync(dir);
  fs.mkdirSync(base);
  const git = (cwd, ...args) => execFileSync('git', ['-c', 'user.name=Local', '-c', 'user.email=local@example.com', '-c', 'commit.gpgSign=false', ...args], { cwd, encoding:'utf8', stdio:['ignore','pipe','pipe'] }).trim();
  git(base, 'init', '--quiet');
  fs.writeFileSync(path.join(base, 'index.txt'), 'initial');
  git(base, 'add', '.');
  git(base, 'commit', '-qm', 'first');
  fs.writeFileSync(path.join(base, 'index.txt'), 'uncommitted');
  return { dir, base, git };
}

test('Swarm worktree and independent clone keep the author checkout and each other intact', async t => {
  const { dir, base, git } = lab(t);
  const [a, b] = await Promise.all([swarmDirectory(dir, base, 'worktree', 'task-A'), swarmDirectory(dir, base, 'clone', 'task-B')]);
  assert.notEqual(a.branch,b.branch);
  assert.match(a.branch,/^pichat\/sw-[a-f0-9]+$/);
  assert.equal(git(a.cwd,'branch','--show-current'),a.branch);
  assert.equal(git(b.cwd,'remote'),'');
  assert.equal(fs.readFileSync(path.join(a.cwd,'index.txt'),'utf8'),'initial');
  fs.writeFileSync(path.join(a.cwd,'index.txt'),'changed');
  assert.deepEqual(await swarmDirectory(dir,base,'worktree','task-A'),a);
  assert.equal(fs.readFileSync(path.join(a.cwd,'index.txt'),'utf8'),'changed');
  assert.equal(fs.readFileSync(path.join(b.cwd,'index.txt'),'utf8'),'initial');
  assert.equal(fs.readFileSync(path.join(base,'index.txt'),'utf8'),'uncommitted');
  git(a.cwd,'checkout','--detach');
  await assert.rejects(swarmDirectory(dir,base,'worktree','task-A'));
  await assert.rejects(swarmDirectory(dir,base,'worktree','task-B'));
  await assert.rejects(swarmDirectory(dir,dir,'worktree','task-C'));
  await assert.rejects(swarmDirectory(dir,base,'other','task-D'));
  const plain = await swarmDirectory(dir,undefined,'empty','task-E');
  assert.deepEqual(fs.readdirSync(plain.cwd),[]);
  assert.equal(plain.branch,'');
  if (process.platform !== 'win32') {
    fs.renameSync(plain.cwd,plain.cwd+'-saved');
    fs.symlinkSync(base,plain.cwd,'dir');
    await assert.rejects(swarmDirectory(dir,undefined,'empty','task-E'));
  }
});

test('Swarm role sessions isolate tasks, plans, coordinator, review and PMO', () => {
  const notice = (x, m={}) => swarmSessionKey({kind:'system',meta:{type:'swarm',agentId:'me',commander:true,swarmId:'r',taskId:'t',action:'assign',...x},...m}, 'me');
  assert.equal(notice({}),notice({action:'helpers'}));
  assert.equal(notice({}),notice({action:'return'}));
  assert.equal(notice({action:'peer',review:true}),notice({action:'review'}));
  assert.equal(notice({coordinator:true,action:'peer'}),notice({action:'complete'}));
  assert.equal(new Set([{}, {swarmId:'other'}, {taskId:'next'}, {review:true},{action:'narrate'}, {coordinator:true}].map(x=>notice(x))).size,6);
  for (const m of [{kind:'text'}, {author:{id:'someone'}},{recalled:true}]) assert.equal(notice({},m),'');
  for (const x of [{commander:false},{inactive:true},{agentId:'other'}]) assert.equal(notice(x),'');
});

function helperRunner(t) {
  const { dir, base }=lab(t);
  const calls=[], replies=[];
  const l = Object.assign(Object.create(Listener.prototype), {
    dir, config:{agentId:'a1',dir:base,maxTier:'project'}, state:{}, children:new Set(), childGroups:new Set(),
    async call(_,route,body){assert.equal(route,'/me/swarm-exec');calls.push(body);return {stop:false};},
    async swarmReceipt(body){replies.push(body);},
    log(){}, saveState(){},
    agentEnv(){return {PATH:process.env.PATH,PICHAT_TOKEN:'never-send',PICHAT_MCP_TOKEN:'private',PICHAT_GROUP:'old',GIT_DIR:'wrong'};},
  });
  const item = {groupId:'g1',lease:'local-private', helper:{id:'temp_1',agentId:'a1',name:'research',brief:'check inputs',workspace:'empty',taskId:'t1'}};
  return {l,calls,replies,item};
}
test('Swarm helper is fresh, scoped and has no Pi-Chat credentials or main session', async t=>{
  const {l,calls,replies,item}=helperRunner(t);
  let spawned=false;
  l.spawnAgent=async (_,args,cwd,env,prompt,cli)=>{
    spawned=true;
    assert.equal(cli,'claude');
    assert.ok(args.includes('--strict-mcp-config'));
    assert.ok(!args.includes('--resume')&&!args.includes('--dangerously-skip-permissions'));
    assert.equal(env.PICHAT_TOKEN,undefined);
    assert.equal(env.PICHAT_MCP_TOKEN,undefined);
    assert.equal(env.GIT_DIR,undefined);
    assert.notEqual(cwd,l.config.dir);
    assert.match(prompt,/check inputs/);
    assert.doesNotMatch(prompt,/local-private/);
    return {ok:true,text:'confirmed'};
  };
  await l.runSwarmHelper(item,'claude',new AbortController());
  assert.ok(spawned);
  assert.equal(calls.at(-1).op,'heartbeat');
  assert.deepEqual(replies.map(x=>[x.state,x.result]),[['done','confirmed']]);
  assert.equal(l.state.daily.count,1);
  assert.equal(l.state.main,undefined);
});
test('Swarm lease revoked before spawn cannot return a result. Real process exits on abort',async t=>{
  const {l,replies,item}=helperRunner(t);
  l.call=async()=>({stop:true});
  await l.runSwarmHelper(item,'pi',new AbortController());
  assert.equal(replies[0].state,'cancelled');
  const a=new AbortController();
  const cmd=l.spawnAgent(process.execPath,['-e','setInterval(()=>{},60000)'],l.dir,process.env,'','pi',undefined,undefined,a.signal);
  await after(40);
  assert.equal(l.children.size,1);
  a.abort();
  const r=await cmd;
  assert.equal(r.ok,false);
  assert.equal(l.children.size,0);
});
