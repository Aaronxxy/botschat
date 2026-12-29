import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createServer } from 'node:http';
import crypto from 'node:crypto';
import { once } from 'node:events';
import { transferRoot, openProjectFile, projectTransfers, startFileBridge, Listener, agentCommand } from './pichat-listen.mjs';

function project(t) {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'pichat-transfer-')));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  return root;
}
const hash = b => crypto.createHash('sha256').update(b).digest('hex');
const fileId = 'f_abcdefghijklmnop';
const base = { server: 'https://example.org', gid: 'g_one', token: 'run-secret', executionId: 'example-execution', send: true, read: true };

test('project roots reject unrelated paths, credentials, links and stale bindings', async t => {
  const root = project(t), other = project(t);
  fs.writeFileSync(path.join(other, 'test'), 'private');
  fs.writeFileSync(path.join(root, '配对.csv'), 'ok');
  fs.writeFileSync(path.join(root, '.env'), 'no');
  fs.symlinkSync(other, path.join(root, 'link'), 'dir');
  fs.symlinkSync(path.join(other, 'test'), path.join(root, 'copy'));
  fs.linkSync(path.join(other, 'test'), path.join(root, 'hard'));
  for (const p of ['.env', '.git/config', '../test', 'link/test', 'copy', 'hard', 'CON.txt', 'a:b', '\\\\server\\share', path.join(other, 'test')]) {
    await assert.rejects(openProjectFile(root, p), p);
  }
  assert.throws(() => transferRoot({ binds: { g_one: path.join(other, 'gone') } }, 'g_one', root));
  assert.throws(() => transferRoot({}, 'g_one', os.homedir()));
  assert.equal(transferRoot({ binds: { g_one: root } }, 'g_one', other), root);
  const f = await openProjectFile(root, '配对.csv');
  try { assert.equal(await f.readFile('utf8'), 'ok'); } finally { await f.close(); }
});

test('only an authenticated local MCP client can use advertised file tools', async t => {
  const root = project(t);
  const bridge = await startFileBridge({ ...base, root, send: false });
  t.after(() => bridge.close());
  const rpc = (method, params, headers = {}) => fetch(bridge.url, {
    method: 'POST', headers: { Authorization: 'Bearer ' + bridge.key, ...headers },
    body: JSON.stringify({ id: 1, jsonrpc: '2.0', method, params }),
  });
  assert.equal((await rpc('tools/list', {}, { Authorization: 'Bearer wrong' })).status, 403);
  assert.equal((await rpc('tools/list', {}, { Origin: 'https://example.org' })).status, 403);
  const list = (await (await rpc('tools/list')).json()).result.tools;
  assert.deepEqual(list.map(x => x.name), ['list_files', 'download_file', 'mark_file_used']);
  for (const [name, args] of [['send_file', {}], ['list_files', { groupId: 'other' }], ['download_file', { fileId, path: '../bad' }]]) {
    assert.equal((await (await rpc('tools/call', { name, arguments: args })).json()).error.code, -32602);
  }
  assert.ok(!bridge.note('en').includes('send_file'));
  const l = Object.assign(Object.create(Listener.prototype), { dir: root, config: { server: 'https://example.org' } });
  const cfg = l.writeMcpFile('test', 'project', 'codex', bridge);
  const { args } = agentCommand({ agent: 'codex' }, 'project', { started: false }, [], null, cfg);
  assert.ok(args.some(a => a.includes('mcp_servers.pichat_files.url')));
  assert.ok(!args.join(' ').includes(bridge.key));
  assert.ok(args.includes('sandbox_workspace_write.network_access=false'));
  assert.equal(l.writeMcpFile('test', 'restricted', 'codex', bridge).filesURL, undefined);
  for (const cli of ['pi', 'claude']) {
    const cfg = l.writeMcpFile('test', 'project', cli, bridge);
    assert.ok(fs.readFileSync(cfg.file, 'utf8').includes('pichat_files'));
    const limited = l.writeMcpFile('test', 'restricted', cli, bridge);
    assert.ok(!fs.readFileSync(limited.file, 'utf8').includes('pichat_files'));
  }
});

test('a download resumes, checks the full file and never overwrites a modified original', async t => {
  const root = project(t), bytes = Buffer.from('完整内容\r\n'), sum = hash(bytes), events = [], ranges = [];
  let corrupt = false;
  const service = createServer(async (req, res) => {
    assert.equal(req.headers.authorization, 'Bearer ' + base.token);
    if (req.url.endsWith('/receipts')) {
      let data = '';
      for await (const part of req) data += part;
      events.push(JSON.parse(data).state);
      res.end('{}');
    } else if (req.url.endsWith('/content')) {
      ranges.push(req.headers.range);
      const start = Number(req.headers.range.slice(6).split('-')[0]);
      const chunk = bytes.subarray(start);
      res.writeHead(206, { 'content-range': 'bytes ' + start + '-' + (bytes.length - 1) + '/' + bytes.length });
      res.end(corrupt ? Buffer.alloc(chunk.length) : chunk);
    } else res.end(JSON.stringify({ file: { id: fileId, name: 'report.csv', size: bytes.length, sha256: sum } }));
  });
  service.listen(0, '127.0.0.1');
  await once(service, 'listening');
  t.after(() => service.close());
  const exec = projectTransfers({ ...base, root, server: 'http://127.0.0.1:' + service.address().port });
  const dir = path.join(root, 'pichat-received', fileId);
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, 'partial-' + sum), bytes.subarray(0, 5));
  const first = await exec('download_file', { fileId });
  assert.equal(ranges[0], 'bytes=5-' + (bytes.length - 1));
  assert.deepEqual(fs.readFileSync(first.path), bytes);
  assert.deepEqual(events, ['downloaded', 'verified']);
  await exec('mark_file_used', { fileId });
  assert.equal(events.at(-1), 'used');
  fs.writeFileSync(first.path, 'edited');
  await assert.rejects(exec('download_file', { fileId }));
  await assert.rejects(exec('mark_file_used', { fileId }));
  assert.equal(fs.readFileSync(first.path, 'utf8'), 'edited');
  fs.unlinkSync(first.path);
  corrupt = true;
  await assert.rejects(exec('download_file', { fileId }), /SHA-256/);
  assert.equal(events.at(-1), 'downloaded');
  assert.ok(!fs.existsSync(first.path));
});
test('send_file resumes a lost PUT response and publishes only a confirmed original', async t => {
  const root = project(t), bytes = Buffer.from('一,二\r\n3,4\r\n'), sum = hash(bytes);
  fs.writeFileSync(path.join(root, 'report.csv'), bytes);
  fs.mkdirSync(path.join(root, 'other'));
  const uploadId = 'up_abcdefghijklmnop', puts = [], posts = [];
  let offset = 0, bad = false;
  const service = createServer(async (req, res) => {
    assert.equal(req.headers.authorization, 'Bearer ' + base.token);
    const chunks = [];
    for await (const part of req) chunks.push(part);
    const body = Buffer.concat(chunks);
    const end = v => res.end(JSON.stringify(v));
    if (req.method === 'PUT') {
      assert.equal(req.url, '/api/v1/file-uploads/' + uploadId + '?offset=' + offset);
      assert.equal(req.headers['x-pichat-chunk'], hash(body));
      assert.deepEqual(body, bytes.subarray(offset, offset + 5));
      puts.push(offset);
      offset += body.length;
      if (puts.length === 1) return res.destroy();
      return end({ offset, fileId: offset === bytes.length ? fileId : '', sha256: sum });
    }
    const input = JSON.parse(body);
    if (req.url === '/api/v1/groups/g_one/file-uploads') {
      assert.deepEqual(input, { name: 'report.csv', size: bytes.length, sha256: sum });
      return end({ uploadId, chunkBytes: 5, offset, fileId: offset === bytes.length ? fileId : '', sha256: bad ? '0'.repeat(64) : sum });
    }
    assert.equal(req.url, '/api/v1/groups/g_one/messages');
    assert.deepEqual(input.files, [fileId]);
    assert.equal(input.fileTaskId, 't_data');
    assert.equal(input.replyTo, 4);
    assert.equal(input.fileSeries, 'quarterly');
    posts.push(input.opKey);
    end({ message: { seq: 9, files: [{ id: fileId, name: 'report.csv', size: bytes.length }] } });
  });
  service.listen(0, '127.0.0.1');
  await once(service, 'listening');
  t.after(() => service.close());
  const exec = projectTransfers({ ...base, root, server: 'http://127.0.0.1:' + service.address().port });
  const args = { paths: ['report.csv'], text: '交付', taskId: 't_data', replyTo: 4, series: 'quarterly' };
  await assert.rejects(exec('send_file', { ...args, series: undefined, paths: [...args.paths, 'other/report.csv'] }), /same-name/);
  await assert.rejects(exec('send_file', args));
  assert.equal(posts.length, 0);
  const result = await exec('send_file', args);
  assert.equal(result.seq, 9);
  assert.equal(result.files[0].sha256, sum);
  await exec('send_file', args);
  assert.deepEqual(puts, [0, 5, 10]);
  assert.equal(posts[0], posts[1]);
  bad = true;
  await assert.rejects(exec('send_file', args), /checksum/);
  assert.equal(posts.length, 2);
});

test('compact MCP is explicit, scoped to project turns and never inherited by restricted runs', t => {
  const l = Object.assign(Object.create(Listener.prototype), { dir:project(t), config:{ server:'https://example.org' } });
  const url = (tier,enabled) => l.writeMcpFile('test',tier,'codex',undefined,enabled).url;
  assert.equal(url('project',true),'https://example.org/mcp?profile=compact');
  assert.equal(url('project',false),'https://example.org/mcp');
  assert.equal(url('restricted',true),'https://example.org/mcp');
  for (const cli of ['pi','claude']) {
    const cfg=l.writeMcpFile('test','project',cli,undefined,true);
    assert.match(fs.readFileSync(cfg.file,'utf8'),/mcp\?profile=compact/);
  }
});

test('parallel file operations queue locally, survive a failed request, and run one at a time', async t => {
  let active=0,peak=0;
  const service=createServer(async(req,res)=>{
    const q = new URL(req.url,'http://localhost').searchParams.get('q');
    active++;peak=Math.max(peak,active);
    await new Promise(resolve=>setTimeout(resolve,50));
    active--;
    if(q==='bad')res.statusCode=400;
    res.end(JSON.stringify({q}));
  });
  service.listen(0,'127.0.0.1');await once(service,'listening');
  t.after(()=>service.close());
  const bridge=await startFileBridge({...base,root:project(t),server:'http://127.0.0.1:'+service.address().port});
  t.after(()=>bridge.close());
  const call=async q=>(await (await fetch(bridge.url,{method:'POST',headers:{Authorization:'Bearer '+bridge.key},
    body:JSON.stringify({jsonrpc:'2.0',id:q,method:'tools/call',params:{name:'list_files',arguments:{q}}})})).json()).result;
  const results=await Promise.all(['first','bad','last'].map(call));
  assert.deepEqual(results.map(r=>r.isError),[false,true,false]);
  assert.equal(peak,1);
  assert.equal(JSON.parse(results[2].content[0].text).q,'last');
});
