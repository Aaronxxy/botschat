import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { once } from 'node:events';
import { createServer } from 'node:http';
import { createHash } from 'node:crypto';
import * as listener from './pichat-listen.mjs';

const exec = promisify(execFile);
function fixture() {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'pi service 中文 '));
  const dir = path.join(home, 'agents', 'cc');
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, 'token'), 'synthetic');
  const script = path.join(home, 'pichat-listen.mjs');
  fs.copyFileSync(new URL('./pichat-listen.mjs', import.meta.url), script);
  const env = { HOME: home, TMPDIR: home, PICHAT_HOME: home, PATH: home, PICHAT_CLAUDE_BIN: path.join(home, 'fake') };
  const run = (...args) => exec(process.execPath, [script, ...args, '--name', 'cc'], { env });
  return { dir, home, script, run, env };
}

test('Windows has its own manager, not a systemd or launchd unit', () => {
  assert.equal(listener.unitInfo('cc', 'win32').kind, 'windows');
  assert.equal(listener.unitInfo('cc', 'linux').kind, 'systemd');
  assert.equal(listener.unitInfo('cc', 'darwin').kind, 'launchd');
});

test('login shortcut changes are opt-in, idempotent, and never take over a foreign file', () => {
  const { dir, home } = fixture();
  const file = path.join(home, 'PiChat-cc.lnk');
  const toggle = (on) => listener.loginShortcut(dir, file, on, () => Buffer.from('ours'));
  toggle(true);
  assert.ok(fs.existsSync(file));
  toggle(true);
  toggle(false);
  assert.ok(!fs.existsSync(file));
  assert.equal(fs.readFileSync(path.join(dir, 'token'), 'utf8'), 'synthetic');
  fs.writeFileSync(file, 'other');
  for (const on of [false, true]) assert.throws(() => toggle(on));
  assert.equal(fs.readFileSync(file, 'utf8'), 'other');
  fs.unlinkSync(file);
  toggle(true);
  fs.writeFileSync(file, 'changed');
  assert.throws(() => toggle(false));
  assert.equal(fs.readFileSync(file, 'utf8'), 'changed');
});

test('Windows rejects stale markers even with a live PID; stop waits for the run lock', async () => {
  const { dir } = fixture();
  const marker = path.join(dir, 'listener.json'), lock = path.join(dir, 'run.lock');
  const pid = process.pid, start = '134000000000000001';
  const readStart = () => start;
  for (const stale of [{ pid }, { pid, start: '134000000000000000' }, { pid, startedAt: 1000 }]) {
    fs.writeFileSync(marker, JSON.stringify({ ...stale, managed: 'old' }));
    fs.writeFileSync(lock, JSON.stringify(stale));
    assert.equal(listener.requestStop(dir, readStart), false);
    assert.equal(fs.existsSync(path.join(dir, 'stop.json')), false);
    assert.equal(listener.windowsRunBusy(dir, readStart), false);
    assert.equal(fs.existsSync(lock), false);
  }
  fs.writeFileSync(marker, JSON.stringify({ pid, startedAt: 1800000000000 }));
  assert.equal(listener.windowsRunBusy(dir, readStart), true, 'protect older foreground listeners');
  fs.writeFileSync(marker, JSON.stringify({ pid, start, managed: 'current' }));
  fs.writeFileSync(lock, JSON.stringify({ pid, start }));
  assert.throws(() => listener.windowsRunBusy(dir, () => { throw Error('denied'); }), /denied/);
  assert.ok(fs.existsSync(lock));
  const stopping = listener.windowsService({ dir }, false, readStart);
  fs.unlinkSync(marker);
  assert.equal(listener.windowsRunBusy(dir, readStart), true);
  setTimeout(() => fs.unlinkSync(lock), 250);
  await stopping;
  assert.equal(fs.existsSync(lock), false);
});

test('managed Windows start and self-update both detach; uninstall stops before refusing a changed link', { skip: process.platform !== 'linux' }, async () => {
  const { dir, home, script, env } = fixture();
  const stub = path.join(home, 'windows.cjs'), marker = path.join(dir, 'listener.json');
  const file = path.join(home, 'PiChat-cc.lnk');
  fs.writeFileSync(path.join(dir, 'config.json'), JSON.stringify({ autoUpdate: false }));
  // Exercise the real CLI in a subprocess; intercept all process and PowerShell launches.
  fs.writeFileSync(stub, `
    const cp = require('node:child_process'), fs = require('node:fs');
    Object.defineProperty(process, 'platform', { value: 'win32' });
    const marker = process.env.MARKER;
    cp.execFileSync = (exe, args, opts) => {
      if (!exe.endsWith('powershell.exe')) throw Error('unexpected command');
      if (args.at(-1).includes('Startup')) return process.env.HOME;
      if (opts.env.PI_PID !== String(process.pid)) throw Error('wrong pid');
      return '134000000000000001';
    };
    cp.spawn = (exe, args, opts) => {
      console.log(JSON.stringify([opts.detached, opts.windowsHide, opts.stdio]));
      const child = new (require('node:events').EventEmitter)();
      child.pid = process.pid; child.unref = () => {};
      fs.writeFileSync(marker, JSON.stringify({ pid: process.pid, start: '134000000000000001', managed: 'one' }));
      process.nextTick(() => child.emit('spawn'));
      return child;
    };
    require('node:module').syncBuiltinESMExports();
    if (process.argv.includes('uninstall')) {
      fs.writeFileSync(marker, JSON.stringify({ pid: process.pid, start: '134000000000000001', managed: 'one' }));
      setInterval(() => {
        if (fs.existsSync(process.env.STOP)) fs.rmSync(marker, { force: true });
      }, 20).unref();
    }
  `);
  const stop = path.join(dir, 'stop.json');
  fs.mkdirSync(path.join(home, '.pichat'));
  fs.symlinkSync(path.join(home, 'agents'), path.join(home, '.pichat', 'agents'), 'dir');
  const run = (...args) => exec(process.execPath, ['--require', stub, ...args], {
    env: { ...env, PICHAT_HOME: path.join(home, '.pichat'), SystemRoot: home, MARKER: marker, STOP: stop },
  });
  const options = '[true,true,"ignore"]';
  assert.ok((await run(script, 'start', '--name', 'cc')).stdout.includes(options));
  const restart = `import(process.argv[2]).then(({Listener}) => Listener.prototype.restartSelf.call({
    managed:'one', dir:process.argv[3], clearRunning(){}, log(){} }))`;
  assert.ok((await run('-e', restart, 'restart', script, dir)).stdout.includes(options));
  listener.loginShortcut(dir, file, true, () => Buffer.from('ours'));
  fs.writeFileSync(file, 'changed');
  await assert.rejects(run(script, 'uninstall', '--name', 'cc'), /未改动/);
  assert.equal(fs.readFileSync(file, 'utf8'), 'changed');
  assert.equal(JSON.parse(fs.readFileSync(stop)).managed, 'one');
});

test('disabling an already removed login link clears only its own receipt', () => {
  const { dir, home } = fixture();
  const file = path.join(home, 'PiChat-cc.lnk'), receipt = path.join(dir, 'login-shortcut.json');
  listener.loginShortcut(dir, file, true, () => Buffer.from('ours'));
  fs.unlinkSync(file);
  listener.loginShortcut(dir, file + '.other', false);
  assert.ok(fs.existsSync(receipt));
  listener.loginShortcut(dir, file, false);
  assert.ok(!fs.existsSync(receipt));
});

test('stop request addresses just one managed instance, not a foreground listener', () => {
  const { dir } = fixture();
  const file = path.join(dir, 'listener.json');
  const start = '134000000000000001';
  fs.writeFileSync(file, JSON.stringify({ pid: process.pid, start }));
  assert.throws(() => listener.requestStop(dir, () => start));
  fs.writeFileSync(file, JSON.stringify({ pid: process.pid, start, managed: 'one' }));
  listener.requestStop(dir, () => start);
  assert.equal(listener.stopRequested(dir, 'one'), true);
  assert.equal(listener.stopRequested(dir, 'two'), false);
  assert.equal(listener.stopRequested(dir, undefined), false);
});

test('manual update validates the advertised digest before replacing a script, never sends a token', async (t) => {
  const { script, dir, run } = fixture();
  const old = fs.readFileSync(script);
  const body = Buffer.from('// new listener');
  let digest, downloads = 0;
  const server = createServer((req, res) => {
    assert.equal(req.headers.authorization, undefined);
    if (req.url === '/api/v1') res.end(JSON.stringify({ listenerSha256: digest, version: '1.2.3' }));
    else if (req.url === '/pichat-listen.mjs') { downloads++; res.end(body); }
    else res.writeHead(404).end();
  });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  t.after(() => server.close());
  fs.writeFileSync(path.join(dir, 'config.json'), JSON.stringify({ server: `http://127.0.0.1:${server.address().port}`, autoUpdate: false }));
  const mode = fs.statSync(script).mode;
  for (digest of [undefined, 'xyz']) await assert.rejects(run('update'), /sha256/);
  assert.equal(downloads, 0);
  digest = '0'.repeat(64);
  await assert.rejects(run('update'), /sha256/);
  assert.deepEqual(fs.readFileSync(script), old);
  digest = createHash('sha256').update(body).digest('hex');
  await run('update');
  assert.deepEqual(fs.readFileSync(script), body);
  assert.equal(fs.statSync(script).mode, mode);
  assert.deepEqual(JSON.parse(fs.readFileSync(path.join(path.dirname(script), 'listener-version.json'))), { sha256: digest, version: '1.2.3' });
  const checkout = fixture();
  fs.mkdirSync(path.join(checkout.home, '.git'));
  fs.copyFileSync(path.join(dir, 'config.json'), path.join(checkout.dir, 'config.json'));
  await assert.rejects(checkout.run('update'), /Git/);
  assert.deepEqual(fs.readFileSync(checkout.script), old);
});

test('restart relinquishes only the current process lock, never a replacement', () => {
  const { dir } = fixture();
  const lock = path.join(dir, 'run.lock');
  fs.writeFileSync(lock, JSON.stringify({ pid: process.pid }));
  listener.releaseRunLock(dir);
  assert.ok(!fs.existsSync(lock));
  fs.writeFileSync(lock, JSON.stringify({ pid: process.pid + 1 }));
  listener.releaseRunLock(dir);
  assert.ok(fs.existsSync(lock));
});

test('launchd preserves the state root and a second stop does not boot out an unloaded job', { skip: process.platform !== 'linux' }, async () => {
  const { home, dir, script, env } = fixture();
  const stub = path.join(home, 'mac.cjs');
  fs.writeFileSync(stub, `Object.defineProperty(process, 'platform', { value: 'darwin' })`);
  fs.writeFileSync(path.join(dir, 'config.json'), JSON.stringify({ autoUpdate: false }));
  fs.writeFileSync(path.join(home, 'launchctl'), `#!/bin/sh
case "$1" in
  bootstrap) printf loaded > "$HOME/job" ;;
  print) [ -s "$HOME/job" ] || exit 113; printf loaded ;;
  bootout) [ -s "$HOME/job" ] || exit 113; : > "$HOME/job" ;;
  *) exit 1 ;;
esac\n`, { mode: 0o700 });
  const run = (cmd) => exec(process.execPath, ['--require', stub, script, cmd, '--name', 'cc'], { env });
  await run('install');
  await run('stop');
  await run('stop');
  assert.equal(fs.statSync(path.join(home, 'job')).size, 0);
  const plist = fs.readFileSync(path.join(home, 'Library/LaunchAgents/ai.pichat.listen.cc.plist'), 'utf8');
  assert.ok(plist.includes(`<key>PICHAT_HOME</key><string>${home}</string>`));
});

test('background service CLI forwards only the intended systemd action, preserving pairing on uninstall', { skip: process.platform !== 'linux' }, async () => {
  const { home, dir, run } = fixture();
  fs.writeFileSync(path.join(dir, 'config.json'), JSON.stringify({ autoUpdate: false }));
  const log = path.join(home, 'actions');
  fs.writeFileSync(path.join(home, 'systemctl'), '#!/bin/sh\nprintf "%s\\n" "$*" >> "$HOME/actions"\n', { mode: 0o700 });
  await run('install');
  const unit = fs.readFileSync(path.join(home, '.config/systemd/user/pichat-listen-cc.service'), 'utf8');
  assert.ok(unit.includes(`Environment="PICHAT_HOME=${home}"`));
  await run('stop');
  await run('start');
  await run('autostart', 'off');
  await run('autostart', 'on');
  await run('uninstall');
  assert.deepEqual(fs.readFileSync(log, 'utf8').trim().split('\n'), ['daemon-reload', 'enable --now pichat-listen-cc.service', 'stop pichat-listen-cc.service', 'start pichat-listen-cc.service', 'disable pichat-listen-cc.service', 'enable pichat-listen-cc.service', 'disable --now pichat-listen-cc.service', 'daemon-reload'].map(x => '--user ' + x));
  assert.equal(fs.readFileSync(path.join(dir, 'token'), 'utf8'), 'synthetic');
});
