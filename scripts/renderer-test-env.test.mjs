import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createBackendTestSnapshot, graphicProfileEnvironment, prepareEnvironment, storageEnvironment, storageProfileFromOptions } from './renderer-test-env.mjs';

const sourceRepository = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const rootFixtures = ['VERSION', 'scripts/lib/release-display-cases.json', 'scripts/check-product-sources.mjs', ...['common.schema.json', 'fixtures.json', 'operations.json', 'rework.json', 'roles.json', 'roles.schema.json', 'tasks.json'].map(name => `docs/design/2026-10-21-drama-agent-spec/contracts/${name}`)];
const digest = body => createHash('sha256').update(body).digest('hex');

async function sourceFixture(t) {
  const root = await mkdtemp(path.join(tmpdir(), 'orafo-renderer-source-'));
  t.after(async () => {
    assert.equal(path.dirname(path.resolve(root)), path.resolve(tmpdir()));
    assert.ok(path.basename(root).startsWith('orafo-renderer-source-'));
    await rm(root, { recursive: true, force: true });
  });
  const source = path.join(root, 'repository');
  const put = async (file, body) => { const full = path.join(source, file); await mkdir(path.dirname(full), { recursive: true }); await writeFile(full, body); };
  for (const file of rootFixtures) await put(file, await readFile(path.join(sourceRepository, file)));
  await put('backend/go.mod', 'module snapshot-fixture\n\ngo 1.26.4\n');
  await put('backend/main.go', 'package main\n');
  for (const file of ['backend/.env', 'backend/.local/private.json', 'backend/node_modules/unrelated/index.js', '.git/config', '.env', '.local/private.json', 'docs/other.txt', 'scripts/other.mjs', 'docs/design/2026-10-21-drama-agent-spec/contracts/extra.json']) await put(file, 'must not copy');
  const capture = name => createBackendTestSnapshot(source, path.join(root, name), { dependencyRepository: sourceRepository });
  return { root, source, put, capture };
}

test('snapshot freezes the backend plus exact root contracts and checker runtime without unrelated trees', async t => {
  const { capture } = await sourceFixture(t);
  const index = await capture('snapshot');
  assert.equal(index.layout, 'repository-root-v1');
  assert.equal(index.moduleRoot, path.join(index.sourceRoot, 'backend'));
  const paths = index.files.map(file => file.path);
  for (const file of ['backend/go.mod', 'backend/main.go', ...rootFixtures]) assert.ok(paths.includes(file), file);
  assert.deepEqual(paths.filter(file => !file.startsWith('backend/') && !file.startsWith('node_modules/')).sort(), [...rootFixtures].sort());
  assert.deepEqual(paths.filter(file => file.startsWith('backend/')), ['backend/go.mod', 'backend/main.go']);
  assert.deepEqual(index.checkerPackages.map(item => item.name).sort(), ['nanoid', 'picocolors', 'postcss', 'source-map-js', 'typescript']);
  assert.equal(paths.some(file => file.split('/').some(part => part.startsWith('.') || part === 'extra.json' || part === 'unrelated')), false);
  for (const file of index.files) assert.equal(digest(await readFile(path.join(index.sourceRoot, file.path))), file.sha256, file.path);
  assert.equal(digest(JSON.stringify(index.files)), index.digest);
});

test('root dependency bytes participate in the same reproducible frozen identity as backend bytes', async t => {
  const { capture, put } = await sourceFixture(t);
  const first = await capture('first'), same = await capture('same');
  assert.equal(first.digest, same.digest);
  await put('VERSION', 'changed-root-fixture\n');
  const changed = await capture('changed');
  assert.notEqual(first.digest, changed.digest);
  assert.equal(first.files.find(file => file.path === 'backend/main.go').sha256, changed.files.find(file => file.path === 'backend/main.go').sha256);
});

test('missing required root fixtures fail rather than publishing a backend-only snapshot', async t => {
  const { source, capture } = await sourceFixture(t);
  await rm(path.join(source, 'VERSION'));
  await assert.rejects(capture('missing'), error => error.code === 'ENOENT' && path.basename(error.path) === 'VERSION');
});

test('the frozen source checker independently parses valid and invalid TypeScript and CSS fixtures', async t => {
  const { root, capture } = await sourceFixture(t);
  const index = await capture('snapshot'), checkout = path.join(root, 'checked');
  await mkdir(path.join(checkout, 'web'), { recursive: true });
  const git = (...args) => {
    const result = spawnSync('git', ['-C', checkout, ...args], { encoding: 'utf8', windowsHide: true });
    assert.equal(result.status, 0, result.stderr);
  };
  await writeFile(path.join(checkout, 'web', 'app.ts'), 'export const value = 1;\n');
  await writeFile(path.join(checkout, 'web', 'app.css'), 'a {color: red}\n');
  git('init', '-q'); git('add', 'web');
  git('-c', 'user.name=Snapshot Fixture', '-c', 'user.email=snapshot@example.invalid', '-c', 'core.hooksPath=', 'commit', '-qm', 'fixture');
  const check = () => spawnSync(process.execPath, [path.join(index.sourceRoot, 'scripts/check-product-sources.mjs')], { cwd: checkout, env: { PATH: process.env.PATH, SystemRoot: process.env.SystemRoot }, encoding: 'utf8', windowsHide: true });
  await writeFile(path.join(checkout, 'web', 'app.ts'), 'export const value = 2;\n');
  await writeFile(path.join(checkout, 'web', 'app.css'), 'a {color: blue}\n');
  const valid = check(); assert.equal(valid.status, 0, valid.stderr);
  assert.match(valid.stdout, /PASS source-syntax web\/app\.ts/); assert.match(valid.stdout, /PASS source-syntax web\/app\.css/);
  await writeFile(path.join(checkout, 'web', 'app.ts'), 'export const = ;\n');
  await writeFile(path.join(checkout, 'web', 'app.css'), 'a {\n');
  const invalid = check(); assert.equal(invalid.status, 1, invalid.stdout);
  assert.match(invalid.stderr, /FAIL source-syntax web\/app\.ts/); assert.match(invalid.stderr, /FAIL source-syntax web\/app\.css/);
});

const helperURL = new URL('./renderer-test-env.mjs', import.meta.url).href;
const contenderSource = `
  import { writeFile } from 'node:fs/promises';
  const { withEnvironmentLock } = await import(process.argv[1]);
  try {
    await withEnvironmentLock(process.argv[2], async () => {
      await writeFile(process.argv[3], 'dispatched');
      process.stdout.write('acquired');
    });
  } catch (error) {
    process.stderr.write(error.message);
    process.exitCode = error.message.startsWith('Environment is busy:') ? 23 : 24;
  }
`;

async function preparationFixture(t) {
  const root = await mkdtemp(path.join(tmpdir(), 'orafo-renderer-prepare-'));
  t.after(async () => {
    assert.equal(path.dirname(path.resolve(root)), path.resolve(tmpdir()));
    assert.ok(path.basename(root).startsWith('orafo-renderer-prepare-'));
    await rm(root, { recursive: true, force: true });
  });
  const manifest = { owner: 'orafo-cli-mcp-canvas-tests-20261018', id: 'unit-preparation', directory: path.join(root, 'environment'), evidence: path.join(root, 'evidence'), phase: 'preparing', runs: [] };
  const file = path.join(manifest.directory, 'manifest.json');
  const marker = path.join(root, 'contender-dispatched');
  const contend = () => spawnSync(process.execPath, ['--input-type=module', '-e', contenderSource, helperURL, file, marker], { encoding: 'utf8', timeout: 10000, windowsHide: true });
  return { manifest, file, marker, contend };
}

test('preparation rejects competing mutations throughout assembly and the final ready announcement', async t => {
  const { manifest, file, marker, contend } = await preparationFixture(t);
  const privateFile = path.join(manifest.directory, 'environment', 'private.json');
  const observed = [];
  async function assertBusy(stage) {
    const before = await readFile(file);
    const privateBefore = await readFile(privateFile);
    const child = contend();
    assert.equal(child.error, undefined);
    assert.equal(child.status, 23, child.stderr);
    assert.match(child.stderr, /^Environment is busy:/);
    assert.equal(child.stdout, '');
    assert.deepEqual(await readFile(file), before);
    assert.deepEqual(await readFile(privateFile), privateBefore);
    await assert.rejects(readFile(marker), { code: 'ENOENT' });
    observed.push(stage);
  }
  const prepared = await prepareEnvironment(manifest, async () => {
    assert.equal(JSON.parse(await readFile(file, 'utf8')).phase, 'preparing');
    await writeFile(privateFile, '{"fixture":"unchanged"}\n');
    await assertBusy('preparing');
    manifest.phase = 'assembling';
    await writeFile(file, JSON.stringify(manifest));
    await assertBusy('assembling');
  }, async () => {
    const published = JSON.parse(await readFile(file, 'utf8'));
    assert.equal(published.phase, 'ready');
    assert.ok(published.readyAt);
    await assertBusy('ready-before-return');
  });
  assert.equal(prepared, manifest);
  assert.deepEqual(observed, ['preparing', 'assembling', 'ready-before-return']);
  await assert.rejects(readFile(path.join(manifest.directory, 'environment.lock')), { code: 'ENOENT' });
  const after = contend();
  assert.equal(after.status, 0, after.stderr);
  assert.equal(after.stdout, 'acquired');
  assert.equal(await readFile(marker, 'utf8'), 'dispatched');
});

test('failed assembly or ready announcement records failure and releases preparation ownership', async t => {
  for (const stage of ['assembly', 'announcement']) {
    const { manifest, file, contend } = await preparationFixture(t);
    const failure = new Error(`injected ${stage} failure`);
    await assert.rejects(prepareEnvironment(manifest, async () => {
      if (stage === 'assembly') throw failure;
    }, async () => { throw failure; }), error => error === failure);
    const failed = JSON.parse(await readFile(file, 'utf8'));
    assert.equal(failed.phase, 'failed');
    assert.equal(failed.failure, failure.message);
    assert.equal(failed.readyAt, undefined);
    await assert.rejects(readFile(path.join(manifest.directory, 'environment.lock')), { code: 'ENOENT' });
    const after = contend();
    assert.equal(after.status, 0, after.stderr);
    assert.equal(after.stdout, 'acquired');
  }
});

test('preparation requires a new exclusive directory and never overwrites an existing environment', async t => {
  const { manifest, file } = await preparationFixture(t);
  await mkdir(manifest.directory);
  await writeFile(file, 'existing environment');
  let assembled = false;
  await assert.rejects(prepareEnvironment(manifest, async () => { assembled = true; }), { code: 'EEXIST' });
  assert.equal(assembled, false);
  assert.equal(await readFile(file, 'utf8'), 'existing environment');
  await assert.rejects(readFile(path.join(manifest.directory, 'environment.lock')), { code: 'ENOENT' });
});

const fixture = Object.freeze({
  PATH: process.env.PATH,
  ORAFO_TEST_DATABASE_URL: 'postgres://fixture.invalid/test',
  ORAFO_TEST_TEMPORAL_ADDRESS: '127.0.0.1:7233',
  ORAFO_ARTBOARD_RENDERER_DIR: '/isolated/renderer',
  ORAFO_TEST_S3: '1',
  ORAFO_TEST_S3_RESTART: '1',
  ORAFO_S3_ENDPOINT: 'http://127.0.0.1:8333',
  ORAFO_S3_ACCESS_KEY: 'fixture-access',
  ORAFO_S3_SECRET_KEY: 'fixture-secret',
  ORAFO_S3_BUCKET: 'fixture-bucket',
  ORAFO_S3_REGION: 'us-east-1',
  ORAFO_S3_CREDENTIALS_FILE: '/private/fixture.json',
  ORAFO_S3_FUTURE_OPTION: 'must-be-removed-for-local',
});

test('default local profile removes all ways FromEnv could activate remote recovery', () => {
  const environment = storageEnvironment(fixture);
  assert.deepEqual(Object.keys(environment).filter(key => key.startsWith('ORAFO_S3_') || key.startsWith('ORAFO_TEST_S3')), []);
  assert.equal(environment.ORAFO_TEST_DATABASE_URL, fixture.ORAFO_TEST_DATABASE_URL);
  assert.equal(environment.ORAFO_TEST_TEMPORAL_ADDRESS, fixture.ORAFO_TEST_TEMPORAL_ADDRESS);
  assert.equal(environment.ORAFO_ARTBOARD_RENDERER_DIR, fixture.ORAFO_ARTBOARD_RENDERER_DIR);
  assert.equal(fixture.ORAFO_S3_ENDPOINT, 'http://127.0.0.1:8333');
  assert.equal(fixture.ORAFO_TEST_S3_RESTART, '1');
});

test('explicit s3 profile preserves dedicated storage but never the unrelated restart gate', () => {
  const environment = storageEnvironment(fixture, 's3');
  assert.equal(environment.ORAFO_TEST_S3, '1');
  for (const [key, value] of Object.entries(fixture)) {
    if (key.startsWith('ORAFO_S3_')) assert.equal(environment[key], value);
  }
  assert.equal(environment.ORAFO_TEST_S3_RESTART, undefined);
  assert.equal(fixture.ORAFO_TEST_S3_RESTART, '1');
});

test('s3 profile rejects missing prerequisites rather than silently skipping storage contracts', () => {
  for (const key of ['ORAFO_TEST_S3', 'ORAFO_S3_ENDPOINT', 'ORAFO_S3_ACCESS_KEY', 'ORAFO_S3_SECRET_KEY', 'ORAFO_S3_BUCKET', 'ORAFO_S3_REGION']) {
    const incomplete = { ...fixture };
    delete incomplete[key];
    assert.throws(() => storageEnvironment(incomplete, 's3'), /requires the dedicated storage configuration/);
  }
  assert.throws(() => storageEnvironment({ ...fixture, ORAFO_TEST_S3: '0' }, 's3'), /requires/);
  for (const invalid of ['', 'remote', 'S3', null]) assert.throws(() => storageEnvironment(fixture, invalid), /must be local or s3/);
});

test('profile options never silently downgrade missing, duplicate or invalid explicit choices', () => {
  assert.equal(storageProfileFromOptions([]), 'local');
  assert.equal(storageProfileFromOptions(['--storage-profile', 's3']), 's3');
  assert.equal(storageProfileFromOptions(['--storage-profile=s3']), 's3');
  assert.equal(storageProfileFromOptions(['--storage-profile=local']), 'local');
  for (const options of [['--storage-profile'], ['--storage-profile', '--label'], ['--storage-profile='], ['--storage-profile=remote']]) assert.throws(() => storageProfileFromOptions(options), /must be local or s3/);
  for (const options of [['--storage-profile=s3', '--storage-profile=local'], ['--storage-profile', 'local', '--storage-profile', 's3']]) assert.throws(() => storageProfileFromOptions(options), /once/);
});

test('a spawned process receives a fixed local or s3 environment without altering private config', () => {
  for (const profile of ['local', 's3']) {
    const environment = Object.freeze(storageEnvironment(fixture, profile));
    const child = spawnSync(process.execPath, ['-e', 'process.stdout.write(JSON.stringify({endpoint:process.env.ORAFO_S3_ENDPOINT??null,gate:process.env.ORAFO_TEST_S3??null,restart:process.env.ORAFO_TEST_S3_RESTART??null,database:process.env.ORAFO_TEST_DATABASE_URL}))'], { env: environment, encoding: 'utf8' });
    assert.equal(child.status, 0, child.stderr);
    const observed = JSON.parse(child.stdout);
    assert.equal(observed.endpoint, profile === 'local' ? null : fixture.ORAFO_S3_ENDPOINT);
    assert.equal(observed.gate, profile === 'local' ? null : '1');
    assert.equal(observed.restart, null);
    assert.equal(observed.database, fixture.ORAFO_TEST_DATABASE_URL);
  }
  assert.equal(fixture.ORAFO_TEST_S3, '1');
  assert.equal(fixture.ORAFO_S3_SECRET_KEY, 'fixture-secret');
});

const graphicEnvironment = Object.freeze({
  ...fixture,
  ORAFO_GRAPHIC_RENDERER_DIR: '/opt/orafo-renderer-test/graphic',
  ORAFO_GRAPHIC_RENDERER_V2_DIR: '/opt/orafo-renderer-test/graphic-v2',
  ORAFO_GRAPHIC_RENDERER_PROFILE_DIGEST: 'stale-pin-to-repair',
  ORAFO_GRAPHIC_RENDERER_DEFAULT_VERSION: 'v1',
});
const graphicProfiles = [1, 2].map(version => ({
  directory: `/opt/orafo-renderer-test/${version === 1 ? 'graphic' : 'graphic-v2'}`,
  profileFileSHA256: String(version).repeat(64),
  profile: {
    schemaVersion: 1,
    rendererVersion: `orafo-graphic-canvas-v${version}`,
    digest: String(version).repeat(64),
    baseProfileDigest: 'a'.repeat(64),
    moduleSHA256: 'b'.repeat(64),
    nodeVersion: 'v24.16.0',
    browserVersion: '153.0.8010.12',
    fonts: [{ id: 'noto-sans-sc-v1', sha256: 'c'.repeat(64) }, { id: 'noto-serif-sc-v1', sha256: 'd'.repeat(64) }],
  },
}));

test('Graphic v1 and v2 receive their own verified pins while all other private fields survive', () => {
  const originalProfiles = structuredClone(graphicProfiles);
  const updated = graphicProfileEnvironment(graphicEnvironment, [...graphicProfiles].reverse());
  assert.deepEqual(updated, { ...graphicEnvironment, ORAFO_GRAPHIC_RENDERER_PROFILE_DIGEST: '1'.repeat(64), ORAFO_GRAPHIC_RENDERER_V2_PROFILE_DIGEST: '2'.repeat(64) });
  assert.equal(graphicEnvironment.ORAFO_GRAPHIC_RENDERER_PROFILE_DIGEST, 'stale-pin-to-repair');
  assert.equal(graphicEnvironment.ORAFO_GRAPHIC_RENDERER_V2_PROFILE_DIGEST, undefined);
  assert.equal(updated.ORAFO_S3_SECRET_KEY, fixture.ORAFO_S3_SECRET_KEY);
  assert.deepEqual(graphicProfiles, originalProfiles);
});

test('Graphic pins reject absent, invalid, mismatched or base-profile digest values', () => {
  for (const digest of [undefined, '', 'wrong', 'f'.repeat(64), 'a'.repeat(64)]) {
    const profiles = structuredClone(graphicProfiles);
    profiles[1].profile.digest = digest;
    assert.throws(() => graphicProfileEnvironment(graphicEnvironment, profiles), /profile digest must match/);
  }
  const baseAsPin = structuredClone(graphicProfiles);
  baseAsPin[0].profile.digest = baseAsPin[0].profileFileSHA256 = baseAsPin[0].profile.baseProfileDigest;
  assert.throws(() => graphicProfileEnvironment(graphicEnvironment, baseAsPin), /base digests are not pins/);
  for (const profiles of [undefined, [], [graphicProfiles[0]]]) assert.throws(() => graphicProfileEnvironment(graphicEnvironment, profiles), /Two independently verified/);
});

test('Graphic profiles cannot exchange versions/directories or reuse one pin for both versions', () => {
  const wrongDirectory = structuredClone(graphicProfiles);
  [wrongDirectory[0].directory, wrongDirectory[1].directory] = [wrongDirectory[1].directory, wrongDirectory[0].directory];
  assert.throws(() => graphicProfileEnvironment(graphicEnvironment, wrongDirectory), /separate fixed directories/);
  const sameVersion = structuredClone(graphicProfiles);
  sameVersion[1].profile.rendererVersion = sameVersion[0].profile.rendererVersion;
  assert.throws(() => graphicProfileEnvironment(graphicEnvironment, sameVersion), /each Graphic renderer version/i);
  const samePin = structuredClone(graphicProfiles);
  samePin[1].profile.digest = samePin[1].profileFileSHA256 = samePin[0].profile.digest;
  assert.throws(() => graphicProfileEnvironment(graphicEnvironment, samePin), /distinct pins/);
  const otherBase = structuredClone(graphicProfiles);
  otherBase[1].profile.baseProfileDigest = 'e'.repeat(64);
  assert.throws(() => graphicProfileEnvironment(graphicEnvironment, otherBase), /same verified base runtime/);
});
