import { test } from 'node:test';
import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createServer } from 'node:http';
import { once } from 'node:events';
import { prepareVisuals, buildPrompt, repeatsReply } from './pichat-listen.mjs';

const digest = data => crypto.createHash('sha256').update(data).digest('hex');
const ref = (file, extra) => '\ue200visualize\ue202' + JSON.stringify({path:file,...extra}) + '\ue201';
const inline = html => '```pichat-visualize {"title":"Interactive","mode":"wide"}\n' + html + '\n```';
const fileId = 'f_abcdefghijklmnop';
function setup(t) {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'pichat-view-')));
  const dir = path.join(root, 'pichat-visuals', 'a1');
  fs.mkdirSync(dir, { recursive:true });
  t.after(() => fs.rmSync(root, { recursive:true, force:true }));
  return { root, dir, gid:'g_one', freshToken:async () => 'test-only' };
}

test('a native reference can stage a new run-local file once and never publishes the full path', async t => {
  const config = setup(t);
  const file = path.join(config.dir, 'study-1.html');
  const html = '<b>成本比较</b>';
  fs.writeFileSync(file, html);
  const posts = [];
  const service = createServer(async (req, res) => {
    assert.equal(req.headers.authorization, 'Bearer test-only');
    const chunks = [];
    for await (const c of req) chunks.push(c);
    const body = Buffer.concat(chunks);
    if (req.method === 'POST') {
      assert.equal(req.url, '/api/v1/groups/g_one/file-uploads');
      const item = JSON.parse(body.toString());
      posts.push(item);
      res.end(JSON.stringify({uploadId:'up_abcdefghijklmnop',chunkBytes:65536,offset:0}));
    } else {
      assert.equal(req.method,'PUT');
      assert.equal(req.url,'/api/v1/file-uploads/up_abcdefghijklmnop?offset=0');
      assert.equal(body.length,posts.at(-1).size);
      assert.equal(digest(body),posts.at(-1).sha256);
      res.end(JSON.stringify({offset:body.length, fileId, sha256:digest(body)}));
    }
  });
  service.listen(0,'127.0.0.1');
  await once(service,'listening');
  t.after(() => service.close());
  config.server = 'http://127.0.0.1:' + service.address().port;
  const raw = 'before\n' + ref(file,{title:'Widget',mode:'wide'}) + '\n' + ref(file);
  const prepared = await prepareVisuals(raw,config);
  assert.deepEqual(prepared,{text:raw.replaceAll(JSON.stringify(file),'"study-1.html"'),files:[fileId]});
  assert.deepEqual(posts,[{name:'study-1.html',size:Buffer.byteLength(html),sha256:digest(html)}]);
  const large = '<button>' + '测'.repeat(12000) + '</button>';
  const reply = await prepareVisuals('Top\n' + inline(large) + '\nTail',config);
  assert.deepEqual(reply,{text:'Top\n' + ref('visual-' + digest(large).slice(0,16) + '.html',{title:'Interactive',mode:'wide'}) + '\nTail',files:[fileId]});
  assert.equal(posts.length,2);
  assert.equal(posts[1].size,Buffer.byteLength(large));
  assert.deepEqual(fs.readdirSync(config.dir), ['study-1.html']);
});

test('no file bridge, paths outside this run, links, malformed metadata and oversized views fail closed', async t => {
  const config = setup(t);
  const file = path.join(config.dir,'view.html'), parent = path.join(config.root,'other.html');
  fs.writeFileSync(file,'ok');
  fs.writeFileSync(parent,'not an output');
  fs.symlinkSync(parent,path.join(config.dir,'link.html'));
  fs.linkSync(parent,path.join(config.dir,'hard.html'));
  fs.writeFileSync(path.join(config.dir,'big.html'),Buffer.alloc(1024*1024+1));
  let requests = 0;
  const service = createServer((req,res) => { requests++; res.writeHead(400); res.end('{}'); });
  service.listen(0,'127.0.0.1');
  await once(service,'listening');
  t.after(() => service.close());
  config.server = 'http://127.0.0.1:' + service.address().port;
  for (const line of [
    ref(parent),ref('view.html'),ref('https://example.invalid/view.html'),
    ...['link.html','hard.html','big.html','abc.js','missing.html'].map(p=>ref(path.join(config.dir,p))),
    ref(file,{title:'\n'}),ref(file,{mode:'bad'}),ref(file,{title:'a'.repeat(121)}),ref(file,{path:null}),
    inline('x'.repeat(1024*1024+1)),
  ]) {
    const parsed = await prepareVisuals('A\n'+line+'\nB',config,'en');
    assert.deepEqual(parsed.files,[]);
    assert.match(parsed.text,/^A\n\[View unavailable.*\]\nB$/);
  }
  const plain = inline('<button>X</button>');
  assert.deepEqual(await prepareVisuals(plain),{text:plain,files:[]});
  for (const line of [ref(file), inline('x'.repeat(12000)), '```visualize\n' + 'x'.repeat(12000)]) {
    assert.match((await prepareVisuals(line,undefined,'en')).text,/^\[View unavailable.*\]$/);
  }
  for (const text of ['````text\n' + inline('sample') + '\n' + ref(file) + '\n````', '~~~js\n'+ ref(file)+'\n~~~','> '+ref(file)]) {
    assert.deepEqual(await prepareVisuals(text,config),{text,files:[]});
  }
  assert.equal(requests,0);
});

test('visual prompting is server-gated, includes the explicit preference and respects restricted access', () => {
  const user = {id:'u_h',kind:'human',nick:'Human',name:'Human'};
  const trigger = { seq:1, text:'[Visualize] @Bot test',kind:'text',author:user,new:true,createdAt:Date.now() };
  const group = { id:'g_1',name:'Test',kind:'group',members:[user,{id:'a_me',nick:'Bot',kind:'agent'}] };
  const p = { group,trigger,msgs:[trigger],me:'a_me',myNick:'Bot',nonce:'abc',tier:'restricted',cwd:'/project',agent:'codex',lang:'en',visualDir:'/project/pichat-visuals/abc' };
  assert.doesNotMatch(buildPrompt(p),/pichat-visualize|selected Visualize|pichat-visuals/);
  p.inlineVisuals = true;
  const restricted = buildPrompt(p);
  assert.match(restricted,/selected Visualize/);
  assert.match(restricted,/pichat-visualize/);
  assert.doesNotMatch(restricted,/pichat-visuals/);
  assert.match(buildPrompt({...p, tier:'project'}),/pichat-visuals/);
  assert.match(buildPrompt({...p, tier:'full',lang:'zh'}),/用户选了 Visualize/);
  assert.doesNotMatch(buildPrompt({...p,trigger:{...trigger,author:{kind:'agent',id:'a_me'}}}),/selected Visualize/);
});

test('a resumed human turn still chooses views without a tag, without opting commands or bots in', () => {
  const human = {id:'u_h',kind:'human',nick:'Alex',name:'Alex'};
  const bot = {id:'a_me',kind:'agent',nick:'Bot',name:'Bot'};
  const group = {id:'g_1',name:'Team',kind:'group',members:[human,bot]};
  const trigger = {seq:11,text:'Compare the last two releases',kind:'text',author:human,new:true,createdAt:Date.now()};
  for (const lang of ['zh','en']) {
    const args = {group,trigger,msgs:[trigger],me:bot.id,myNick:bot.nick,nonce:'abc',tier:'project',
      cwd:'/project',agent:'codex',inlineVisuals:true,lang,seen:{}};
    const first = buildPrompt(args);
    const lean = buildPrompt(args);
    assert(lean.length < first.length);
    for (const reply of [first,lean]) {
      assert.match(reply,/主动选择展示方式|Choose the format proactively/);
      assert.match(reply,/普通表格|regular table/);
      assert.match(reply,/可展开依据|expandable evidence/);
      assert.match(reply,/自由设计 HTML\/CSS\/JS|custom HTML\/CSS\/JS/);
      assert.doesNotMatch(reply,/MultiPolygon/);
      assert.match(reply,/```pichat-visualize/);
      assert.doesNotMatch(reply,/用户选了 Visualize|selected Visualize/);
    }
    for (const text of ['可视化一下围栏', '[Visualize] Map the geofences', '画一下轨迹']) {
      const request = {...trigger,text};
      const prompt = buildPrompt({...args, trigger:request,msgs:[request]});
      assert.match(prompt,/Polygon\/MultiPolygon/);
      assert.match(prompt,/排列圆点|dot grid/);
      assert.match(prompt,/获准读取|permitted project/);
      assert.doesNotMatch(buildPrompt({...args,trigger:request,inlineVisuals:false}),/MultiPolygon/);
    }
    const follow = {...trigger, replyTo:10, text:'可视化一下'};
    assert.match(buildPrompt({...args,trigger:follow,msgs:[{...trigger,seq:10,text:'围栏数据'},follow]}),/MultiPolygon/);
    for (const author of [bot,undefined]) {
      const other = {...trigger,kind:author?'text':'system',author};
      assert.doesNotMatch(buildPrompt({...args,trigger:other,msgs:[other]}),/主动选择展示方式|Choose the format proactively/);
    }
    assert.doesNotMatch(buildPrompt({...args,inlineVisuals:false}),/pichat-visualize/);
  }
});

test('two different interactive replies with the same visible summary are not conflated', () => {
  const text = 'before\n' + inline('<div>One</div>');
  const meta = {type:'visual',sourceDigest:digest(text)};
  assert(repeatsReply(text+'\n','before\n[Interactive view 1]',meta));
  assert(!repeatsReply(text.replace('One','Two'),'before\n[Interactive view 1]',meta));
});

test('component guidance is negotiated separately, including on a resumed human turn', () => {
  const user = {id:'u_h',kind:'human',nick:'Human',name:'Human'};
  const bot = {id:'a_me',nick:'Bot',kind:'agent'};
  const group = {id:'g_1',name:'Test',kind:'group',members:[user,bot]};
  const trigger = {seq:1,text:'可视化围栏',kind:'text',author:user,new:true,createdAt:Date.now()};
  for (const lang of ['zh','en']) {
    const p = {group,trigger,msgs:[trigger],me:bot.id,myNick:bot.nick,nonce:'abc',tier:'restricted',
      cwd:'/project',agent:'agy',lang,inlineVisuals:true,componentUI:true,seen:{}};
    const first = buildPrompt(p);
    assert.match(first, /function App\(\)/);
    assert.match(first, /<Slider /);
    const resumed = buildPrompt(p);
    assert.doesNotMatch(resumed,/function App\(\)/);
    for (const prompt of [first,resumed]) {
      assert.match(prompt,/```pichat-ui/);
      assert.match(prompt,/```pichat-visualize/);
      assert.match(prompt,/GeoMap data=/);
      assert.match(prompt,/properties\.radiusMeters/);
      assert.match(prompt,/普通表格|regular table/);
      assert.doesNotMatch(prompt,/pichat-visuals\//);
    }
    for (const override of [{componentUI:false},{inlineVisuals:false},{trigger:{...trigger,author:bot}},
      {planning:{outcome:'planning'}},{trigger:{...trigger,text:'给我两组费率对比，只要普通表格。'}},
      {trigger:{...trigger,text:'Please compare fees. Plain text only.'}}]) {
      assert.doesNotMatch(buildPrompt({...p,...override,seen:{}}), /```pichat-ui|<GeoMap /);
    }
  }
});

test('never upload JSX as HTML or cut an overlong component in half', async t => {
  const config = setup(t);
  config.freshToken = () => assert.fail('no file bridge for JSX');
  const ui = body => '```pichat-ui\n' + body + '\n```';
  const small = ui('<Metric label="A" value={1}/>');
  const large = ui('<Text>' + 'z'.repeat(10500) + '</Text>');
  assert.deepEqual(await prepareVisuals(small,config),{text:small,files:[]});
  const mixed = await prepareVisuals('First\n' + small + '\n' + large + '\nLast',config,'en');
  assert.deepEqual(mixed,{text:'First\n' + small + '\n[View unavailable. Regenerate it or use a shorter inline fragment.]\nLast',files:[]});
  assert.deepEqual(await prepareVisuals(large.slice(0,-3),null,'en'),{text:'[View unavailable. Regenerate it or use a shorter inline fragment.]',files:[]});
  const unicode = ui('<Text>' + '😀'.repeat(5200) + '</Text>');
  assert.deepEqual(await prepareVisuals(unicode,config),{text:unicode,files:[]});
  const example = '````md\n' + small + '\n````';
  assert.deepEqual(await prepareVisuals(example,config),{text:example,files:[]});
});

test('standalone visual hints match the same contracts as the sandbox', async () => {
  const { execFileSync } = await import('node:child_process');
  const { fileURLToPath } = await import('node:url');
  execFileSync(process.execPath, [fileURLToPath(new URL('../scripts/visual-guides.mjs', import.meta.url)), '--check']);
});

test('checked JSX selects only relevant guides, including quotes and resumed turns', () => {
  const user = {id:'u_h',kind:'human',nick:'Human',name:'Human'};
  const bot = {id:'a_me',nick:'Bot',kind:'agent'};
  const group = {id:'g_1',name:'Test',kind:'group',members:[user,bot]};
  for (const lang of ['zh','en']) {
    const en = lang === 'en';
    const trigger = {seq:7,text:'hello',kind:'text',author:user,new:true,createdAt:Date.now()};
    const args = {group,me:bot.id,myNick:bot.nick,nonce:'abc',tier:'restricted',cwd:'/project',
      agent:'agy',lang,inlineVisuals:true,componentUI:true,componentChecks:true};
    const quote = {...trigger,seq:6,text:en ? 'geofence' : '围栏'};
    function prompt(text, overrides={}, seen={}) {
      const current = {...trigger,text};
      return buildPrompt({...args,trigger:current,msgs:[quote,current],seen,...overrides});
    }
    const checked = /```pichat-ui \{"checked":true\}/g;
    const seen = {};
    for (let n=0;n<2;n++) {
      const map = prompt(en?'Map the geofences':'画一下围栏',{},seen);
      assert.equal(map.match(checked)?.length,1);
      assert.match(map, /GeoMap\(data\).*Metric\(label,value\)/);
      assert.match(map, /MultiPolygon/);
      assert.match(map, en ? /longitude first/ : /经度在前/);
      assert.match(map, en ? /never draw a dot grid/ : /不画点阵/);
      assert.doesNotMatch(map, /Slider\(|<Slider|<Table/);
    }
    const estimate = prompt(en?'What if I had a smaller deposit?':'为什么多了 1.2 万却只赚了 2,000 元？');
    assert.match(estimate, /<Slider /);
    assert.match(estimate, en ? /zero denominators/ : /分母为零/);
    assert.doesNotMatch(estimate, /GeoMap|MultiPolygon|<Table/);
    const table = prompt(en?'Give me a sortable table':'给一份能排序的明细');
    assert.match(table, /Table\(data\).*Select\(label,options,value,onChange\)/);
    assert.match(table, /<Table data=/);
    assert.doesNotMatch(table, /GeoMap|<Slider/);
    const multi = prompt('',{trigger:{...trigger,text:'filter',replyTo:6}});
    assert.match(multi,/GeoMap\(data\)/);
    assert.match(multi,/Table\(data\)/);
    assert.equal(multi.match(checked)?.length,1);
    for (const change of [{inlineVisuals:false},{componentUI:false},{componentChecks:false},
      {planning:{outcome:'planning'}},{trigger:{...trigger,text:'geofence',author:bot}}])
      assert.doesNotMatch(prompt('geofence',change), /"checked":true|GeoMap\(data\)/);
    for (const simple of ['Hi','只要纯文字，列出围栏','围栏只要普通表格','Show geofences. Just a Markdown table.',
      'Explain deposits in plain text only.', 'Fee table, no interactive views.'])
      assert.doesNotMatch(prompt(simple), /"checked":true|GeoMap\(data\)|<Slider|<Table /);
  }
});
