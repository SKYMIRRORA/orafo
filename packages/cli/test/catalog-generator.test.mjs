import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, mkdir, readdir, rm, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { tmpdir } from 'node:os';
import { setTimeout as delay } from 'node:timers/promises';
import { canonicalCatalogText, catalogTextSha256, replaceCatalogBundle } from '../../../scripts/lib/cli-catalog-text.mjs';
import { inspectRegisteredGoRoutes, runRouteProcess } from '../../../scripts/lib/cli-route-probe.mjs';

async function routeFixture(t) {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-route-generator-'));
  assert.equal(dirname(directory), resolve(tmpdir()));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const backend = join(directory, 'backend');
  const temporaryRoot = join(directory, 'executables');
  await mkdir(join(backend, 'cmd/cli-routes'), { recursive: true });
  await mkdir(join(backend, 'internal/harness'), { recursive: true });
  await mkdir(temporaryRoot);
  await writeFile(join(backend, 'go.mod'), 'module fixture\n\ngo 1.26.4\n');
  await writeFile(join(backend, 'go.sum'), '');
  await writeFile(join(backend, 'openapi.json'), '{"paths":{}}');
  await writeFile(join(backend, 'cmd/cli-routes/main.go'), 'package main\n');
  await writeFile(join(backend, 'internal/harness/routes.go'), 'package harness\n');
  return { backend, temporaryRoot };
}

async function preparedBinary(args) {
  const binary = args[args.indexOf('-o') + 1];
  await writeFile(binary, 'fresh route inspector');
  return binary;
}

test('Git LF and CRLF source checkouts have the same catalog fingerprint', () => {
  const spec = '{\n  "paths": {"/创作": {"get": {}}}\n}\n';
  const runtime = 'runtime.go\nfunc route() {\n  r.Get("/runs", s.listRuns)\n}\n';
  for (const text of [spec, runtime]) {
    const checkout = text.replaceAll('\n', '\r\n');
    assert.equal(canonicalCatalogText(checkout), text);
    assert.equal(catalogTextSha256(checkout), catalogTextSha256(text));
  }
  assert.notEqual(catalogTextSha256(runtime.replace('/runs', '/new-runs')), catalogTextSha256(runtime));
  assert.notEqual(catalogTextSha256(spec.replace('"get"', '"post"')), catalogTextSha256(spec));
  assert.notEqual(catalogTextSha256('a\rb'), catalogTextSha256('a\nb'));
});

test('a CRLF checkout passes only when its generated bundle still matches', () => {
  const bundle = '// BEGIN GENERATED CATALOG\nconst payload = "original";\n// END GENERATED CATALOG';
  const source = `export const title = '目录';\n${bundle}\n`;
  const checkout = source.replaceAll('\n', '\r\n');
  assert.equal(replaceCatalogBundle(checkout, bundle), canonicalCatalogText(checkout));
  assert.notEqual(replaceCatalogBundle(checkout, bundle.replace('original', 'changed')), canonicalCatalogText(checkout));
  assert.throws(() => replaceCatalogBundle('export const catalog = {};\r\n', bundle), /markers are missing/);
});

test('a failed cold compilation never runs its partial binary or reuses an earlier binary', async t => {
  const fixture = await routeFixture(t);
  const binaries = [];
  for (let attempt = 0; attempt < 2; attempt++) {
    let calls = 0;
    await assert.rejects(inspectRegisteredGoRoutes({ ...fixture, run: async (_command, args) => {
      assert.equal(++calls, 1, 'no enumeration is allowed after a compiler failure');
      binaries.push(await preparedBinary(args));
      return { error: Object.assign(new Error('cold compilation budget exceeded'), { code: 'ETIMEDOUT' }), status: null };
    } }), /Cannot compile.*cold compilation budget/);
    assert.deepEqual(await readdir(fixture.temporaryRoot), []);
  }
  assert.equal(new Set(binaries).size, 2);
});

test('successful compilation precedes the separately bounded real route executable', async t => {
  const fixture = await routeFixture(t);
  const stages = [];
  let binary;
  const routes = [{ method: 'GET', path: '/api/v1/projects' }];
  const result = await inspectRegisteredGoRoutes({ ...fixture, onStage: stage => stages.push(stage), run: async (command, args, options) => {
    if (!binary) {
      assert.ok(options.timeout <= 600_000 && options.timeout > 120_000);
      binary = await preparedBinary(args);
      return { status: 0 };
    }
    assert.equal(command, binary);
    assert.deepEqual(args, []);
    assert.equal(options.timeout, 120_000, 'the original enumeration budget must not be raised');
    return { status: 0, stdout: JSON.stringify(routes) };
  } });
  assert.deepEqual(stages, ['compile', 'probe']);
  assert.deepEqual(result.registeredRoutes, routes);
  assert.match(result.sourceFingerprint, /^[a-f0-9]{64}$/);
  assert.deepEqual(await readdir(fixture.temporaryRoot), []);
});

test('enumeration timeout is reported separately and cleans its fresh binary', async t => {
  const fixture = await routeFixture(t);
  let built = false;
  await assert.rejects(inspectRegisteredGoRoutes({ ...fixture, run: async (_command, args) => {
    if (!built) { built = true; await preparedBinary(args); return { status: 0 }; }
    return { error: Object.assign(new Error('enumeration budget exceeded'), { code: 'ETIMEDOUT' }), status: null };
  } }), /Cannot execute.*enumeration budget/);
  assert.deepEqual(await readdir(fixture.temporaryRoot), []);
});

test('a router source change during compilation prevents enumeration', async t => {
  const fixture = await routeFixture(t);
  let calls = 0;
  await assert.rejects(inspectRegisteredGoRoutes({ ...fixture, run: async (_command, args) => {
    assert.equal(++calls, 1);
    await preparedBinary(args);
    await writeFile(join(fixture.backend, 'internal/harness/routes.go'), 'package harness\n// changed actual registration\n');
    return { status: 0 };
  } }), /sources changed during compilation/);
  assert.deepEqual(await readdir(fixture.temporaryRoot), []);
});

test('a contract change during enumeration cannot be combined with an older binary', async t => {
  const fixture = await routeFixture(t);
  let built = false;
  await assert.rejects(inspectRegisteredGoRoutes({ ...fixture, run: async (_command, args) => {
    if (!built) { built = true; await preparedBinary(args); return { status: 0 }; }
    await writeFile(join(fixture.backend, 'openapi.json'), '{"paths":{"/changed":{}}}');
    return { status: 0, stdout: '[]' };
  } }), /sources changed during enumeration/);
  assert.deepEqual(await readdir(fixture.temporaryRoot), []);
});

test('invalid route receipts are rejected after a successful compiler exit', async t => {
  const fixture = await routeFixture(t);
  for (const stdout of ['{broken', '{}', '[{"method":false,"path":"/api/v1/projects"}]']) {
    let built = false;
    await assert.rejects(inspectRegisteredGoRoutes({ ...fixture, run: async (_command, args) => {
      if (!built) { built = true; await preparedBinary(args); return { status: 0 }; }
      return { status: 0, stdout };
    } }), /Cannot execute Go route inspection/);
    assert.deepEqual(await readdir(fixture.temporaryRoot), []);
  }
});

test('a timed-out preparation terminates its owned process tree', async t => {
  const source = `
    const { spawn } = require('node:child_process');
    const child = spawn(process.execPath, ['-e', 'setInterval(() => {}, 1000)'], { stdio: 'ignore' });
    process.stdout.write(JSON.stringify({ parent: process.pid, child: child.pid }));
    setInterval(() => {}, 1000);
  `;
  const result = await runRouteProcess(process.execPath, ['-e', source], { cwd: process.cwd(), env: process.env, timeout: 5000, maxBuffer: 4096 });
  assert.equal(result.error?.code, 'ETIMEDOUT');
  const owned = JSON.parse(result.stdout);
  assert.notEqual(owned.parent, process.pid);
  const gone = pid => { try { process.kill(pid, 0); return false; } catch (error) { return error.code === 'ESRCH'; } };
  const deadline = Date.now() + 2000;
  while ((!gone(owned.parent) || !gone(owned.child)) && Date.now() < deadline) await delay(20);
  assert.ok(gone(owned.parent), 'the timed-out driver must be stopped');
  assert.ok(gone(owned.child), 'the timed-out driver must not leave its compiler child running');
  t.diagnostic(`Stopped owned driver ${owned.parent} and child ${owned.child}.`);
});
