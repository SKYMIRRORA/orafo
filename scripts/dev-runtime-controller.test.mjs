import test from 'node:test';
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { copyFileSync, existsSync, lstatSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, renameSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { readDevRuntimeController, controllerEnvironment, startDevRuntimeController } from './dev-runtime-controller.mjs';

const hash = bytes => createHash('sha256').update(bytes).digest('hex');
const invalid = error => error instanceof Error && /^固定运行版本配置无效：.*已停止启动，不会改用旧源码。$/.test(error.message);
function fixture(t) {
  const temporary = realpathSync(os.tmpdir());
  const root = mkdtempSync(path.join(temporary, 'orafo-controller-'));
  const relative = path.relative(temporary, root);
  assert.ok(relative.startsWith('orafo-controller-') && !relative.includes(path.sep) && !path.isAbsolute(relative));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const local = path.join(root, '.local');
  const release = path.join(root, 'reviewed release');
  mkdirSync(local);
  mkdirSync(release);
  const entrypoint = path.join(release, 'supervisor.mjs');
  const plan = path.join(release, 'control-plan-test-v1.json');
  const configPath = path.join(local, 'dev-runtime-controller.json');
  // This file must never execute: every startup below supplies a fake spawn.
  writeFileSync(entrypoint, 'throw new Error("fixture supervisor must never execute");\n');
  writeFileSync(plan, '{"fixture":true}\n');
  const value = { version: 1, entrypoint, entrypointSHA256: hash(readFileSync(entrypoint)), plan, planSHA256: hash(readFileSync(plan)) };
  const write = config => writeFileSync(configPath, JSON.stringify(config, null, 2) + '\n');
  write(value);
  return { root, local, release, entrypoint, plan, configPath, value, write, read: options => readDevRuntimeController({ root, ...options }) };
}

function fakeSpawn() {
  const calls = [];
  const child = new EventEmitter();
  child.pid = 424242;
  child.kill = () => assert.fail('a stop request must not signal or kill a real process');
  const spawnImpl = (...args) => { calls.push(args); return child; };
  return { calls, child, spawnImpl };
}
function start(f, options = {}) {
  const fake = fakeSpawn();
  return { ...fake, control: startDevRuntimeController(f.read(options.readOptions), { spawnImpl: fake.spawnImpl, environment: options.environment ?? {} }) };
}

test('only an absent dev configuration falls back, including --no-web', t => {
  const f = fixture(t);
  rmSync(f.configPath);
  assert.equal(f.read(), null);
  assert.equal(f.read({ noWeb: true }), null);
});

test('other profiles never load a local dev configuration', t => {
  const f = fixture(t);
  writeFileSync(f.configPath, '{broken');
  for (const profile of ['test', 'production', 'ci']) {
    assert.equal(f.read({ profile }), null);
    assert.equal(readDevRuntimeController({ root: null, profile, noWeb: true }), null);
  }
});

test('valid --no-web dev configuration still delegates to the fixed supervisor', t => {
  const f = fixture(t);
  const controller = f.read({ noWeb: true });
  assert.ok(Object.isFrozen(controller));
  const fake = fakeSpawn();
  const control = startDevRuntimeController(controller, { spawnImpl: fake.spawnImpl, environment: {} });
  assert.equal(fake.calls.length, 1);
  assert.equal(fake.calls[0][0], process.execPath);
  assert.equal(fake.calls[0][1][0], f.entrypoint);
  fake.child.emit('exit', 0, null);
  return control.closed;
});

test('invalid --no-web dev configuration cannot fall back to old source', t => {
  const f = fixture(t);
  writeFileSync(f.configPath, '{broken');
  assert.throws(() => f.read({ noWeb: true }), invalid);
});

test('valid pins are normalized and the returned identity is immutable', t => {
  const f = fixture(t);
  f.write({ ...f.value, entrypointSHA256: f.value.entrypointSHA256.toUpperCase(), planSHA256: f.value.planSHA256.toUpperCase() });
  const controller = f.read();
  assert.equal(controller.entrypointSHA256, f.value.entrypointSHA256);
  assert.equal(controller.planSHA256, f.value.planSHA256);
  assert.equal(controller.configSHA256, hash(readFileSync(f.configPath)));
  assert.equal(controller.directory, f.release);
  assert.throws(() => { controller.plan = '/unreviewed-plan'; }, TypeError);
});

for (const [name, mutate] of [
  ['malformed JSON', f => writeFileSync(f.configPath, '{broken')],
  ['null value', f => f.write(null)],
  ['array value', f => f.write([])],
  ['unknown field', f => f.write({ ...f.value, command: 'unreviewed' })],
  ['missing field', f => { const v = { ...f.value }; delete v.planSHA256; f.write(v); }],
  ['unsupported version', f => f.write({ ...f.value, version: 2 })],
  ['malformed entrypoint hash', f => f.write({ ...f.value, entrypointSHA256: 'not-a-hash' })],
  ['malformed plan hash', f => f.write({ ...f.value, planSHA256: null })],
  ['entrypoint hash mismatch', f => f.write({ ...f.value, entrypointSHA256: '0'.repeat(64) })],
  ['plan hash mismatch', f => f.write({ ...f.value, planSHA256: '0'.repeat(64) })],
  ['relative entrypoint', f => f.write({ ...f.value, entrypoint: 'supervisor.mjs' })],
  ['relative plan', f => f.write({ ...f.value, plan: 'control-plan-test-v1.json' })],
  ['NUL in path', f => f.write({ ...f.value, entrypoint: f.entrypoint + '\0' })],
  ['missing pinned file', f => rmSync(f.plan)],
  ['directory as pinned file', f => f.write({ ...f.value, entrypoint: f.release })],
  ['directory as configuration', f => { rmSync(f.configPath); mkdirSync(f.configPath); }],
  ['oversized configuration', f => writeFileSync(f.configPath, JSON.stringify(f.value).padEnd(16 * 1024 + 1, ' '))],
  ['oversized supervisor', f => { const bytes = Buffer.alloc(1024 * 1024 + 1); writeFileSync(f.entrypoint, bytes); f.write({ ...f.value, entrypointSHA256: hash(bytes) }); }],
  ['oversized plan', f => { const bytes = Buffer.alloc(16 * 1024 * 1024 + 1); writeFileSync(f.plan, bytes); f.write({ ...f.value, planSHA256: hash(bytes) }); }],
  ['wrong supervisor basename', f => { const target = path.join(f.release, 'other.mjs'); renameSync(f.entrypoint, target); f.write({ ...f.value, entrypoint: target }); }],
  ['wrong plan basename', f => { const target = path.join(f.release, 'other.json'); renameSync(f.plan, target); f.write({ ...f.value, plan: target }); }],
  ['different release directories', f => { const target = path.join(f.root, 'control-plan-other.json'); renameSync(f.plan, target); f.write({ ...f.value, plan: target }); }],
]) test('bad local configuration fails closed: ' + name, t => {
  const f = fixture(t);
  mutate(f);
  assert.throws(() => f.read(), invalid);
  assert.throws(() => f.read({ noWeb: true }), invalid);
});

test('a real symlink or Windows junction ancestor cannot alias the pinned release', t => {
  const f = fixture(t);
  const alias = path.join(f.root, 'linked release');
  symlinkSync(f.release, alias, process.platform === 'win32' ? 'junction' : 'dir');
  assert.ok(lstatSync(alias).isSymbolicLink());
  f.write({ ...f.value, entrypoint: path.join(alias, 'supervisor.mjs'), plan: path.join(alias, 'control-plan-test-v1.json') });
  assert.throws(() => f.read(), invalid);
});

for (const name of ['configuration bytes', 'supervisor bytes', 'plan bytes']) test('startup rechecks ' + name + ' before spawning', t => {
  const f = fixture(t);
  const controller = f.read();
  if (name === 'configuration bytes') writeFileSync(f.configPath, readFileSync(f.configPath) + '\n');
  if (name === 'supervisor bytes') writeFileSync(f.entrypoint, 'changed reviewed entrypoint\n');
  if (name === 'plan bytes') writeFileSync(f.plan, 'changed reviewed plan\n');
  const fake = fakeSpawn();
  assert.throws(() => startDevRuntimeController(controller, { spawnImpl: fake.spawnImpl }), invalid);
  assert.equal(fake.calls.length, 0);
});

test('controller environment keeps only OS strings and removes credentials, Node hooks and npm injection', () => {
  const environment = Object.freeze({
    PATH: '/fixed/bin', Path: 'C:\\fixed', SystemRoot: 'C:\\Windows', TEMP: '/temporary', USERPROFILE: 'C:\\user',
    TMP: 123, OS: undefined, OPENAI_API_KEY: 'synthetic-key', DATABASE_URL: 'synthetic-db',
    ORAFO_TEXT_API_KEY: 'synthetic-provider', ORAFO_BACKEND_SERVICE_TOKEN: 'synthetic-token',
    NODE_OPTIONS: '--import=unreviewed', Node_Options: '--require=unreviewed', NODE_PATH: '/unreviewed',
    npm_config_node_options: '--import=unreviewed', npm_execpath: '/unreviewed-npm', npm_node_execpath: '/unreviewed-node',
    NPM_CONFIG_USERCONFIG: '/unreviewed-config', DOCKER_HOST: 'unreviewed-engine', HTTP_PROXY: 'unreviewed-proxy', HOME: '/private-home',
  });
  assert.deepEqual(controllerEnvironment(environment), { PATH: '/fixed/bin', Path: 'C:\\fixed', SystemRoot: 'C:\\Windows', TEMP: '/temporary', USERPROFILE: 'C:\\user' });
  assert.equal(environment.OPENAI_API_KEY, 'synthetic-key');
});

test('spawn receives only the pinned supervisor argv, directory and filtered environment', async t => {
  const f = fixture(t);
  const { calls, child, control } = start(f, { environment: { PATH: '/fixed/bin', NODE_OPTIONS: '--import=bad', ORAFO_TEXT_API_KEY: 'synthetic-secret' } });
  assert.equal(control.child, child);
  assert.deepEqual(calls, [[process.execPath, [f.entrypoint, 'run', '--plan', f.plan, '--plan-sha', f.value.planSHA256, '--release', 'candidate'], { cwd: f.release, env: { PATH: '/fixed/bin' }, windowsHide: true, shell: false, stdio: 'inherit' }]]);
  child.emit('exit', 0, null);
  assert.deepEqual(await control.closed, { code: 0, signal: null });
});

test('one stop marker is created and never rewritten or resent', async t => {
  const f = fixture(t);
  const { child, control, calls } = start(f);
  const stop = path.join(f.release, 'supervisor-stop.json');
  assert.equal(control.requestStop('SIGTERM'), true);
  const raw = readFileSync(stop);
  const marker = JSON.parse(raw);
  assert.deepEqual(Object.keys(marker).sort(), ['requestedAt', 'signal', 'supervisorPid', 'version']);
  assert.equal(marker.version, 1);
  assert.equal(marker.signal, 'SIGTERM');
  assert.equal(marker.supervisorPid, child.pid);
  assert.ok(Number.isFinite(Date.parse(marker.requestedAt)));
  assert.equal(control.requestStop('SIGINT'), false);
  assert.deepEqual(readFileSync(stop), raw);
  assert.equal(calls.length, 1);
  child.emit('exit', 0, null);
  await control.closed;
  assert.equal(control.requestStop('SIGTERM'), false);
});

test('invalid stop signals are rejected without creating a marker', async t => {
  const f = fixture(t);
  const { child, control } = start(f);
  for (const signal of ['SIGKILL', '', undefined, 15]) assert.throws(() => control.requestStop(signal), /只接受 SIGINT 或 SIGTERM/);
  assert.equal(existsSync(path.join(f.release, 'supervisor-stop.json')), false);
  child.emit('exit', 0, null);
  await control.closed;
});

test('an existing ordinary marker is not overwritten and is not an exit confirmation', async t => {
  const f = fixture(t);
  const stop = path.join(f.release, 'supervisor-stop.json');
  writeFileSync(stop, 'retained previous request\n');
  const { child, control } = start(f);
  let closed = false;
  control.closed.then(() => { closed = true; });
  assert.equal(control.requestStop('SIGINT'), true);
  assert.equal(readFileSync(stop, 'utf8'), 'retained previous request\n');
  await Promise.resolve();
  assert.equal(closed, false);
  assert.equal(control.requestStop('SIGTERM'), false);
  child.emit('exit', 0, null);
  await control.closed;
});

test('a non-file stop marker fails closed', async t => {
  const f = fixture(t);
  mkdirSync(path.join(f.release, 'supervisor-stop.json'));
  const { child, control } = start(f);
  assert.throws(() => control.requestStop('SIGINT'), invalid);
  child.emit('exit', 0, null);
  await control.closed;
});

test('closed preserves signal exit and prevents a later stop request', async t => {
  const f = fixture(t);
  const { child, control } = start(f);
  child.emit('exit', null, 'SIGTERM');
  assert.deepEqual(await control.closed, { code: 1, signal: 'SIGTERM' });
  assert.equal(control.requestStop('SIGINT'), false);
  assert.equal(existsSync(path.join(f.release, 'supervisor-stop.json')), false);
});

test('child spawn errors reject closed and never manufacture a stop request', async t => {
  const f = fixture(t);
  const { child, control } = start(f);
  const error = new Error('synthetic spawn failure');
  const rejected = assert.rejects(control.closed, value => value === error);
  child.emit('error', error);
  await rejected;
  assert.equal(control.requestStop('SIGTERM'), false);
  assert.equal(existsSync(path.join(f.release, 'supervisor-stop.json')), false);
});

function cliFixture(t) {
  const f = fixture(t);
  const scripts = path.join(f.root, 'scripts');
  mkdirSync(scripts);
  mkdirSync(path.join(scripts, 'lib'));
  copyFileSync(fileURLToPath(new URL('./dev.mjs', import.meta.url)), path.join(scripts, 'dev.mjs'));
  copyFileSync(fileURLToPath(new URL('./dev-runtime-controller.mjs', import.meta.url)), path.join(scripts, 'dev-runtime-controller.mjs'));
  for (const name of ['contact-auth-config.mjs', 'env-file.mjs']) {
    copyFileSync(fileURLToPath(new URL('./lib/' + name, import.meta.url)), path.join(scripts, 'lib', name));
  }
  writeFileSync(path.join(scripts, 'check-deploy.mjs'), 'export function checkDeploy(){throw Error("legacy deploy must not execute");}\n');
  writeFileSync(path.join(scripts, 'init-local-env.mjs'), 'export const envPath="synthetic-env"; export function initLocalEnv(){throw Error("env write forbidden");} export function readLocalEnv(){throw Error("env read forbidden");}\n');
  writeFileSync(path.join(scripts, 'mock-providers.mjs'), 'export function startMockProviders(){throw Error("mock server forbidden");}\n');
  const log = path.join(f.root, 'commands.jsonl');
  const preload = path.join(f.root, 'fake-processes.mjs');
  // Patch only this separate CLI fixture process. No Go, Docker, supervisor,
  // backend or network process can escape the EventEmitter/recorder boundary.
  writeFileSync(preload, [
    'import cp from "node:child_process";',
    'import {syncBuiltinESMExports} from "node:module";',
    'import {EventEmitter} from "node:events";',
    'import {appendFileSync} from "node:fs";',
    'const record=value=>appendFileSync(' + JSON.stringify(log) + ',JSON.stringify(value)+"\\n");',
    'cp.spawnSync=(command,args)=>{record({kind:"spawnSync",command,args});return {status:127,stdout:"",stderr:""};};',
    'cp.spawn=(command,args,options)=>{record({kind:"spawn",command,args,cwd:options.cwd,env:options.env,shell:options.shell});const child=new EventEmitter();child.pid=424242;queueMicrotask(()=>child.emit("exit",0,null));return child;};',
    'syncBuiltinESMExports();',
  ].join('\n'));
  return { ...f, invoke(args) {
    const result = spawnSync(process.execPath, ['--import', pathToFileURL(preload).href, path.join(scripts, 'dev.mjs'), ...args], { cwd: f.root, env: controllerEnvironment(process.env), encoding: 'utf8', windowsHide: true, timeout: 5000 });
    assert.equal(result.error, undefined);
    assert.equal(result.signal, null);
    const calls = existsSync(log) ? readFileSync(log, 'utf8').trim().split(/\r?\n/).map(line => JSON.parse(line)) : [];
    return { ...result, calls, text: result.stdout + result.stderr };
  } };
}

for (const args of [
  ['--profile', 'staging'], ['--profile', 'production'], ['--profile', 'ci'],
  ['--profile'], ['--profile', ''], ['--profile', '--no-web'],
  ['--profile=dev'], ['--profile=arbitrary'],
]) test('CLI rejects unsupported or incomplete profile before any delegation: ' + JSON.stringify(args), t => {
  const f = cliFixture(t);
  writeFileSync(f.configPath, '{broken dev configuration must not be loaded');
  const result = f.invoke(args);
  assert.equal(result.status, 1);
  assert.match(result.text, /仅支持|请使用 --profile/);
  assert.deepEqual(result.calls, []);
});

for (const args of [[], ['--no-web'], ['--profile', 'dev'], ['--profile', 'dev', '--no-web']]) test('CLI documented dev delegates only to the fixed fake supervisor: ' + JSON.stringify(args), t => {
  const f = cliFixture(t);
  const result = f.invoke(args);
  assert.equal(result.status, 0);
  assert.equal(result.calls.length, 1);
  assert.deepEqual(result.calls[0], { kind: 'spawn', command: process.execPath, args: [f.entrypoint, 'run', '--plan', f.plan, '--plan-sha', f.value.planSHA256, '--release', 'candidate'], cwd: f.release, env: controllerEnvironment(process.env), shell: false });
});

for (const args of [['--profile', 'test'], ['--profile', 'test', '--no-web']]) test('CLI documented test stays independent of a malformed dev configuration: ' + JSON.stringify(args), t => {
  const f = cliFixture(t);
  writeFileSync(f.configPath, '{broken dev configuration');
  const result = f.invoke(args);
  assert.equal(result.status, 1);
  assert.match(result.text, /没有找到 Go/);
  assert.deepEqual(result.calls, [{ kind: 'spawnSync', command: 'go', args: ['version'] }]);
});

for (const args of [[], ['--no-web']]) test('CLI missing dev configuration retains the ordinary development path: ' + JSON.stringify(args), t => {
  const f = cliFixture(t);
  rmSync(f.configPath);
  const result = f.invoke(args);
  assert.equal(result.status, 1);
  assert.match(result.text, /没有找到 Go/);
  assert.deepEqual(result.calls, [{ kind: 'spawnSync', command: 'go', args: ['version'] }]);
});
