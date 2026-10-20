import assert from 'node:assert/strict';
import childProcess from 'node:child_process';
import fs from 'node:fs';
import { syncBuiltinESMExports } from 'node:module';
import test from 'node:test';
import { creationVolume, creationOwnerLabel, creationVolumeOwnerLabel, assertCreationStorage, assertCreationVolume, hasCreationHistory } from './lib/creation-storage-guard.mjs';
import { prepareCreationChainEnvironment } from './creation-chain-env.mjs';
import { prepareContinuity } from './continuity-chain-env.mjs';

const label = Object.fromEntries([creationOwnerLabel, creationVolumeOwnerLabel]);
const volume = () => ({ Name: creationVolume, Labels: { ...label } });
const durable = () => ({ Config: { Image: 'postgres:18.6-alpine', Env: ['PGDATA=/var/lib/postgresql/18/docker'], Labels: { [creationOwnerLabel[0]]: creationOwnerLabel[1] } }, HostConfig: {}, State: { Running: true }, Mounts: [{ Type: 'volume', Name: creationVolume, Destination: '/var/lib/postgresql', RW: true }] });
function stub(t, options = {}) {
  const original = { spawnSync: childProcess.spawnSync, existsSync: fs.existsSync, mkdirSync: fs.mkdirSync, writeFileSync: fs.writeFileSync, readFileSync: fs.readFileSync };
  const calls = [], writes = [];
  let container = options.container === undefined ? durable() : options.container;
  let storedVolume = options.volume === undefined ? volume() : options.volume;
  childProcess.spawnSync = (program, args) => {
    calls.push([program, ...args]);
    assert.equal(program, 'docker', 'tests may not build, start API/worker or dispatch a provider');
    const result = (status, stdout = '', stderr = '') => ({ status, stdout, stderr });
    if (args[0] === 'inspect') return options.inspectError ? result(1, '', 'daemon unavailable') : container ? result(0, JSON.stringify([container])) : result(1, '', 'Error: No such object: fixture');
    if (args[0] === 'volume' && args[1] === 'inspect') return storedVolume ? result(0, JSON.stringify([storedVolume])) : result(1, '', 'Error: No such volume: fixture');
    if (args[0] === 'volume' && args[1] === 'create') { storedVolume = volume(); return result(0, creationVolume); }
    if (args[0] === 'run') { container = durable(); return result(0, 'fixture-container'); }
    if (args.includes('namespace') && args.includes('describe')) return options.namespaceError ? result(1, '', 'connection unavailable') : options.namespace || args[args.indexOf('describe') + 1] === options.namespaceName ? result(0, '{}') : result(1, '', 'Namespace fixture not found');
    if (args.includes('namespace') && args.includes('create')) return result(0, '{}');
    if (args.includes('pg_isready')) return result(0, 'ready');
    if (args.includes('psql')) return result(0, options.databaseOutput ?? (options.database === false ? '' : '1'));
    if (args.includes('createdb')) return result(0);
    throw new Error('Unexpected command in startup test');
  };
  fs.existsSync = file => options.history === true && /(?:prepared|processes|acceptance-checkpoint|runtime-env)\.json$/.test(String(file));
  fs.mkdirSync = (...args) => { writes.push(['mkdir', ...args]); };
  fs.writeFileSync = (...args) => { writes.push(['write', ...args]); };
  fs.readFileSync = (file, ...args) => String(file).endsWith('.env.local') ? '' : original.readFileSync(file, ...args);
  syncBuiltinESMExports();
  t.after(() => { Object.assign(childProcess, { spawnSync: original.spawnSync }); Object.assign(fs, { existsSync: original.existsSync, mkdirSync: original.mkdirSync, writeFileSync: original.writeFileSync, readFileSync: original.readFileSync }); syncBuiltinESMExports(); });
  const noMutation = () => {
    assert.equal(writes.length, 0, 'failed preflight must not overwrite old prepared/env/process metadata');
    assert.equal(calls.some(c => c[1] === 'start' || c[1] === 'run' || c.includes('createdb') || c.includes('create')), false, 'failed preflight made a mutating command');
  };
  return { calls, writes, noMutation };
}

test('volume-only HostConfig safely omits Tmpfs and uses exact owned mount', () => {
  assert.doesNotThrow(() => assertCreationStorage(durable()));
  assert.doesNotThrow(() => assertCreationVolume(volume()));
  for (const changed of [{ ...volume(), Name: 'foreign' }, { ...volume(), Labels: {} }]) assert.throws(() => assertCreationVolume(changed), /ownership/);
});
for (const [name, change] of [
  ['PGDATA outside volume', info => { info.Config.Env = ['PGDATA=/tmp/pgdata']; }],
  ['PGDATA missing', info => { info.Config.Env = []; }],
  ['PGDATA ambiguous', info => { info.Config.Env.push('PGDATA=/var/lib/postgresql/other'); }],
  ['PGDATA relative', info => { info.Config.Env = ['PGDATA=var/lib/postgresql/18/docker']; }],
  ['PGDATA traversal', info => { info.Config.Env = ['PGDATA=/var/lib/postgresql/../tmp/pgdata']; }],
  ['unknown image even with missing PGDATA', info => { info.Config.Image = 'postgres:latest'; info.Config.Env = []; }],
  ['read-only owned volume', info => { info.Mounts[0].RW = false; }],
  ['nested foreign volume', info => { info.Mounts.push({ Type: 'volume', Name: 'foreign', Destination: '/var/lib/postgresql/18', RW: true }); }],
  ['PGDATA descendant mount', info => { info.Mounts.push({ Type: 'bind', Destination: '/var/lib/postgresql/18/docker/pg_wal', RW: true }); }],
  ['PGDATA ancestor tmpfs', info => { info.HostConfig.Tmpfs = { '/var/lib': '' }; }],
  ['root ancestor mount', info => { info.Mounts.push({ Type: 'bind', Destination: '/', RW: true }); }],
  ['PGDATA descendant tmpfs', info => { info.HostConfig.Tmpfs = { '/var/lib/postgresql/18/docker/pg_wal': '' }; }],
]) test(`creation rejects ${name} without inspecting or printing other environment keys`, () => {
  const info = durable(); info.Config.Env.push('PRIVATE_TEST_KEY=must-never-appear'); change(info);
  assert.throws(() => assertCreationStorage(info), error => !error.message.includes('must-never-appear'));
});
test('explicit contained PGDATA may use a different owned subdirectory', () => {
  const info = durable(); info.Config.Env = ['PGDATA=/var/lib/postgresql/18/acceptance'];
  assert.doesNotThrow(() => assertCreationStorage(info));
});
test('frozen-web/build files alone are not historical acceptance metadata', () => {
  assert.equal(hasCreationHistory(['/new'], file => file.endsWith('frozen-web') || file.endsWith('build.log')), false);
  for (const marker of ['prepared.json', 'processes.json', 'acceptance-checkpoint.json', 'runtime-env.json']) assert.equal(hasCreationHistory(['/new'], file => file.endsWith(marker)), true);
});
for (const [name, prepare] of [['creation', prepareCreationChainEnvironment], ['continuity', prepareContinuity]]) {
  test(`${name}: actual-shaped stopped tmpfs refuses before any start/SQL/namespace/write`, async t => {
    const info = durable(); info.State.Running = false; info.HostConfig.Tmpfs = { '/var/lib/postgresql': '' }; info.Mounts = [];
    const f = stub(t, { container: info, history: true, namespace: true });
    await assert.rejects(prepare(), /volatile tmpfs/); f.noMutation(); assert.equal(f.calls.length, 1);
  });
  test(`${name}: stopped durable container also requires explicit owner recovery`, async t => {
    const info = durable(); info.State.Running = false; const f = stub(t, { container: info });
    await assert.rejects(prepare(), /stopped/); f.noMutation();
  });
  test(`${name}: foreign volume is never reused`, async t => {
    const f = stub(t, { volume: { Name: creationVolume, Labels: { unrelated: 'owner' } } });
    await assert.rejects(prepare(), /ownership/); f.noMutation();
  });
  for (const historical of ['metadata', 'namespace']) test(`${name}: missing old DB with ${historical} refuses all writes`, async t => {
    const f = stub(t, { database: false, history: historical === 'metadata', namespace: historical === 'namespace' });
    await assert.rejects(prepare(), /database is missing/); f.noMutation();
  });
  test(`${name}: unavailable namespace inspection cannot mean fresh`, async t => {
    const f = stub(t, { namespaceError: true });
    await assert.rejects(prepare(), /status is unavailable/); f.noMutation();
  });
  test(`${name}: old metadata with a lost namespace cannot create a replacement history`, async t => {
    const f = stub(t, { history: true, namespace: false });
    await assert.rejects(prepare(), /namespace is missing/); f.noMutation();
  });
  test(`${name}: ambiguous successful database output refuses creation`, async t => {
    const f = stub(t, { databaseOutput: 'unexpected' });
    await assert.rejects(prepare(), /ambiguous/); f.noMutation();
  });
}
test('creation: absent container with old metadata cannot recreate even when namespace is absent', async t => {
  const f = stub(t, { container: null, history: true });
  await assert.rejects(prepareCreationChainEnvironment(), /Historical acceptance/); f.noMutation();
});
test('creation: absent container with old namespace cannot recreate', async t => {
  const f = stub(t, { container: null, namespace: true });
  await assert.rejects(prepareCreationChainEnvironment(), /Historical acceptance/); f.noMutation();
});
test('creation: a sibling historical namespace also prevents a new shared PG', async t => {
  const f = stub(t, { container: null, volume: null, namespaceName: 'orafo-continuity-chain-live-20261018' });
  await assert.rejects(prepareCreationChainEnvironment(), /related historical namespace/); f.noMutation();
});
test('creation: Docker inspection failure is not an absent container', async t => {
  const f = stub(t, { inspectError: true });
  await assert.rejects(prepareCreationChainEnvironment(), /inspection failed/); f.noMutation();
});
test('creation: orphan owned volume is retained for explicit recovery, not attached to a fresh database', async t => {
  const f = stub(t, { container: null });
  await assert.rejects(prepareCreationChainEnvironment(), /volume exists without/); f.noMutation();
});
test('creation: truly fresh stub creates labelled durable volume before PG and never uses tmpfs/start', async t => {
  const f = stub(t, { container: null, volume: null });
  await prepareCreationChainEnvironment();
  const run = f.calls.find(c => c[1] === 'run');
  assert.ok(run); assert.ok(run.includes(`type=volume,source=${creationVolume},target=/var/lib/postgresql`));
  assert.equal(run.includes('--tmpfs'), false); assert.equal(f.calls.some(c => c[1] === 'start'), false);
  const create = f.calls.find(c => c[1] === 'volume' && c[2] === 'create');
  assert.ok(create.includes(creationOwnerLabel.join('='))); assert.ok(create.includes(creationVolumeOwnerLabel.join('=')));
  assert.ok(f.calls.indexOf(create) < f.calls.indexOf(run)); assert.ok(f.writes.length > 0);
});
