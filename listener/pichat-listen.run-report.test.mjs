import test from 'node:test';
import assert from 'node:assert/strict';
import { Listener } from './pichat-listen.mjs';

const body = {groupId:'g_1',executionId:'execution_12345',ok:true,outputTokens:91};

test('unconfirmed runtime reports recover without retrying a superseded state',async()=>{
  const client=Object.create(Listener.prototype);
  Object.assign(client,{config:{agent:'pi'},state:{},cli:()=>'pi',detectClisSafe:()=>[],log:()=>{}});
  const states=[];
  client.call=async(method,path,data)=>{
    assert.equal(method,'PUT');
    assert.equal(path,'/me/runtime');
    states.push(data.state);
    if (states.length===1 || data.state==='running') throw new TypeError('fetch failed');
    return {};
  };
  await client.reportRuntime('idle');
  assert.deepEqual(states,['idle','idle']);
  const previous=client.reportRuntime('running');
  await client.reportRuntime('idle');
  await previous;
  assert.deepEqual(states,['idle','idle','running','idle']);
});
function fixture(respond) {
  const sent=[];
  const client=Object.create(Listener.prototype);
  client.call=async(method,path,data)=>{
    assert.equal(method,'POST');
    assert.equal(path,'/runs');
    sent.push({...data});
    return respond(sent.length,data);
  };
  return {client,sent};
}

test('a lost acknowledgement retries only the report, with a stable id',async()=>{
  const {client,sent}=fixture((n,data)=>{
    if (n===1) throw new TypeError('fetch failed');
    if (n===2) return '<html>intermediary</html>';
    return {reportId:data.reportId};
  });
  await client.reportCompletedRun(body,true,[0,0]);
  assert.equal(sent.length,3);
  assert.ok(sent[0].reportId);
  assert.deepEqual(sent[1],sent[0]);
  assert.deepEqual(sent[2],sent[0]);
  assert.equal(sent[2].outputTokens,91);
});

test('legacy servers, expired authorization and persistent outages never loop',async()=>{
  for (const [supported,status,count] of [[false,503,1],[true,403,1],[true,503,3]]) {
    const {client,sent}=fixture(()=>{throw Object.assign(new Error('offline'),{status});});
    await assert.rejects(client.reportCompletedRun(body,supported,[0,0]),/offline/);
    assert.equal(sent.length,count);
    if (!supported) assert.deepEqual(sent[0],body);
  }
});
