import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { spawn } from 'node:child_process';
import { mkdtemp, mkdir, readFile, realpath, rm, symlink, writeFile } from 'node:fs/promises';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { parseArguments } from './frontend-delivery.mjs';
import { acquirePublicationLock, apiOrigin, createDeliveryServer, deliveryStatus, prepareRelease, publishRelease } from './lib/frontend-delivery.mjs';

const apiIdentity = () => ({ release: '0.4.0', commit: '2041f1a5f3b4', dirty: true, migration: 'available', migrationHead: '136_project_collaboration.sql', commandSchema: 1, apiPrefix: '/api/v1', priceCatalog: 'api-cost-2026-10-19' });
const api = 'http://127.0.0.1:8790';
const hash = value => createHash('sha256').update(value).digest('hex');
const hasCode = code => error => error?.code === code;

async function fixture(t) {
  const temporary = await realpath(os.tmpdir());
  const base = await mkdtemp(path.join(temporary, 'orafo-frontend-delivery-'));
  assert.ok(path.basename(base).startsWith('orafo-frontend-delivery-'));
  t.after(() => rm(base, { recursive: true, force: true }));
  const root = path.join(base, 'store');
  const state = { identity: apiIdentity(), count: 0 };
  const fetchImpl = async url => {
    assert.equal(url, api + '/health/version');
    state.count += 1;
    return new Response(JSON.stringify(state.identity), { status: 200, headers: { 'Content-Type': 'application/json' } });
  };
  async function dist(name, asset = name + '.js', content = 'window.version = "' + name + '";') {
    const directory = path.join(base, name);
    await mkdir(path.join(directory, 'assets'), { recursive: true });
    await writeFile(path.join(directory, 'index.html'), '<!doctype html><html><title>' + name + '</title><script src="/assets/' + asset + '"></script><body>' + name + '</body></html>');
    await writeFile(path.join(directory, 'assets', asset), content);
    return directory;
  }
  async function prepare(name, asset, content) {
    return prepareRelease({ root, dist: await dist(name, asset, content), api, source: name, fetchImpl });
  }
  async function publish(release, expected = 'none') { return publishRelease({ root, release, expected, api, fetchImpl }); }
  return { base, root, state, fetchImpl, dist, prepare, publish, status: () => deliveryStatus({ root, api, fetchImpl }) };
}

async function listen(t, server) {
  await new Promise((resolve, reject) => { server.once('error', reject); server.listen(0, '127.0.0.1', resolve); });
  t.after(() => new Promise(resolve => { server.closeAllConnections(); server.close(resolve); }));
  return 'http://127.0.0.1:' + server.address().port;
}

function rawRequest(origin, target, { method = 'GET', headers = {}, body } = {}) {
  return new Promise((resolve, reject) => {
    const request = http.request(origin + '/', { method, path: target, headers }, response => {
      const chunks = [];
      response.on('data', chunk => chunks.push(chunk));
      response.on('end', () => resolve({ status: response.statusCode, headers: response.headers, body: Buffer.concat(chunks).toString('utf8') }));
    });
    request.once('error', reject);
    if (body) request.write(body);
    request.end();
  });
}

test('a built frontend retains public image attribution as plain text', async t => {
  const f = await fixture(t);
  const dist = await f.dist('attribution');
  await mkdir(path.join(dist, 'images'));
  await writeFile(path.join(dist, 'images', 'SOURCES.md'), '# Image sources\nPublic image attribution.\n');
  const prepared = await prepareRelease({ root: f.root, dist, api, source: 'attribution', fetchImpl: f.fetchImpl });
  await f.publish(prepared.release);
  const origin = await listen(t, await createDeliveryServer({ root: f.root, api, fetchImpl: f.fetchImpl }));
  const response = await fetch(origin + '/images/SOURCES.md');
  assert.equal(response.status, 200);
  assert.equal(response.headers.get('content-type'), 'text/plain; charset=utf-8');
  assert.match(await response.text(), /Public image attribution/);
});

for (const [name, markup] of [
  ['unquoted external script', '<script src=https://example.invalid/main.js></script>'],
  ['duplicate script source', '<script src=https://example.invalid/main.js src="/assets/main.js"></script>'],
  ['external document base', '<base href="https://example.invalid/"><script src="/assets/main.js"></script>'],
  ['ambiguous entity source', '<script src="https&#58;//example.invalid/main.js"></script>'],
]) test('release rejects ' + name + ' before storing or publishing a pointer', async t => {
  const f = await fixture(t), dist = await f.dist('index-source-' + name.replaceAll(' ', '-'), 'main.js');
  await writeFile(path.join(dist, 'index.html'), '<!doctype html><html><head>' + markup + '</head><body>fixture</body></html>');
  await assert.rejects(prepareRelease({ root: f.root, dist, api, source: 'index-source-review', fetchImpl: f.fetchImpl }), hasCode('INVALID_DIST'));
  await assert.rejects(readFile(path.join(f.root, 'current.json')), { code: 'ENOENT' });
});

test('release accepts unquoted local script and quoted stylesheet references present in the exact inventory', async t => {
  const f = await fixture(t), dist = await f.dist('local-index-source', 'main.js');
  await writeFile(path.join(dist, 'assets', 'style.css'), 'body{color:black}');
  await writeFile(path.join(dist, 'index.html'), '<!doctype html><html><head><link rel="stylesheet" href="/assets/style.css"><script type=module crossorigin src=/assets/main.js></script></head><body>fixture</body></html>');
  const prepared = await prepareRelease({ root: f.root, dist, api, source: 'local-index-source', fetchImpl: f.fetchImpl });
  assert.equal(prepared.fileCount, 3);
  assert.equal((await f.status()).currentDigest, 'none');
});

test('status is read-only and distinguishes an unpublished frontend from a prepared release', async t => {
  const f = await fixture(t);
  const before = await f.status();
  assert.equal(before.currentDigest, 'none');
  assert.equal(before.published, false);
  await assert.rejects(readFile(path.join(f.root, 'current.json')), { code: 'ENOENT' });
  const prepared = await f.prepare('first');
  assert.equal(prepared.published, false);
  assert.equal(prepared.fileCount, 2);
  assert.equal((await f.status()).currentDigest, 'none');
  const published = await f.publish(prepared.release);
  assert.equal(published.published, true);
  const current = await f.status();
  assert.equal(current.currentDigest, published.currentDigest);
  assert.equal(current.source, 'first');
  assert.equal(current.apiMatches, true);
  assert.equal(current.lock, null);
  assert.equal(hash(await readFile(path.join(f.root, 'current.json'))), published.currentDigest);
});

test('a second release preserves historical content-hashed assets and current pointer history', async t => {
  const f = await fixture(t);
  const first = await f.prepare('first');
  const one = await f.publish(first.release);
  const oldPointer = await readFile(path.join(f.root, 'current.json'));
  const second = await f.prepare('second');
  const two = await f.publish(second.release, one.currentDigest);
  assert.equal(two.retainedAssetCount, 2);
  assert.deepEqual(await readFile(path.join(f.root, 'history', one.currentDigest + '.json')), oldPointer);
  const server = await createDeliveryServer({ root: f.root, api, fetchImpl: f.fetchImpl });
  const origin = await listen(t, server);
  const oldAsset = await fetch(origin + '/assets/first.js');
  assert.equal(oldAsset.status, 200);
  assert.equal(await oldAsset.text(), 'window.version = "first";');
  assert.match(oldAsset.headers.get('Cache-Control'), /immutable/);
  const html = await fetch(origin + '/');
  assert.equal(html.status, 200);
  assert.match(await html.text(), /<title>second<\/title>/);
  assert.equal(html.headers.get('Cache-Control'), 'no-store');
  const status = await (await fetch(origin + '/__orafo/frontend-delivery')).json();
  assert.equal(status.currentDigest, two.currentDigest);
  assert.equal(Object.hasOwn(status, 'root'), false);
  assert.equal(Object.hasOwn(status, 'credentialPath'), false);
});

test('publish uses an exclusive lock, never steals it, and releases only its own lock', async t => {
  const f = await fixture(t);
  const prepared = await f.prepare('first');
  const unlock = await acquirePublicationLock(f.root);
  assert.equal((await f.status()).lock.state, 'held');
  await assert.rejects(f.publish(prepared.release), hasCode('DELIVERY_LOCKED'));
  assert.equal((await f.status()).currentDigest, 'none');
  await unlock();
  await unlock();
  assert.equal((await f.publish(prepared.release)).published, true);
});

test('two publishers with the same baseline cannot both commit', async t => {
  const f = await fixture(t);
  const a = await f.prepare('first');
  const b = await f.prepare('second');
  const results = await Promise.allSettled([f.publish(a.release), f.publish(b.release)]);
  assert.equal(results.filter(result => result.status === 'fulfilled').length, 1);
  const rejected = results.find(result => result.status === 'rejected').reason;
  assert.ok(['DELIVERY_LOCKED', 'STALE_CURRENT'].includes(rejected.code));
  assert.equal((await f.status()).published, true);
  assert.equal((await f.status()).lock, null);
});

test('stale or missing compare-and-swap tokens leave the current frontend unchanged', async t => {
  const f = await fixture(t);
  const a = await f.prepare('first');
  const published = await f.publish(a.release);
  const currentBytes = await readFile(path.join(f.root, 'current.json'));
  const b = await f.prepare('second');
  await assert.rejects(f.publish(b.release), hasCode('STALE_CURRENT'));
  await assert.rejects(publishRelease({ root: f.root, release: b.release, api, fetchImpl: f.fetchImpl }), hasCode('EXPECTED_REQUIRED'));
  assert.deepEqual(await readFile(path.join(f.root, 'current.json')), currentBytes);
  assert.equal((await f.status()).currentDigest, published.currentDigest);
});

test('changed prepared files are rejected before the current pointer changes', async t => {
  const f = await fixture(t);
  const first = await f.prepare('first');
  const one = await f.publish(first.release);
  const second = await f.prepare('second');
  await writeFile(path.join(f.root, 'releases', second.release, 'files', 'assets', 'second.js'), 'changed bytes');
  await assert.rejects(f.publish(second.release, one.currentDigest), hasCode('RELEASE_CHANGED'));
  assert.equal((await f.status()).release, first.release);
  assert.equal((await f.status()).currentDigest, one.currentDigest);
});

test('an asset-name collision and a corrupted retained object cannot discard old assets', async t => {
  const f = await fixture(t);
  const first = await f.prepare('first', 'fixed.js', 'first bytes');
  const one = await f.publish(first.release);
  const collision = await f.prepare('collision', 'fixed.js', 'different bytes');
  await assert.rejects(f.publish(collision.release, one.currentDigest), hasCode('ASSET_COLLISION'));
  assert.equal((await f.status()).currentDigest, one.currentDigest);
  const next = await f.prepare('second');
  const pointer = JSON.parse(await readFile(path.join(f.root, 'current.json'), 'utf8'));
  await writeFile(path.join(f.root, 'objects', pointer.assets['assets/fixed.js']), 'corruption');
  await assert.rejects(f.publish(next.release, one.currentDigest), hasCode('CORRUPT_OBJECT'));
  assert.equal((await f.status()).currentDigest, one.currentDigest);
});

test('API identity drift fails publication and is checked again immediately before pointer commit', async t => {
  const f = await fixture(t);
  const first = await f.prepare('first');
  const one = await f.publish(first.release);
  const second = await f.prepare('second');
  f.state.identity = { ...f.state.identity, commit: 'aaaaaaaaaaaa' };
  await assert.rejects(f.publish(second.release, one.currentDigest), hasCode('API_IDENTITY_CHANGED'));
  assert.equal((await f.status()).currentDigest, one.currentDigest);
  f.state.identity = apiIdentity();
  let calls = 0;
  const changingFetch = async () => {
    calls += 1;
    return new Response(JSON.stringify({ ...apiIdentity(), ...(calls === 2 ? { migrationHead: '137_changed.sql' } : {}) }));
  };
  await assert.rejects(publishRelease({ root: f.root, release: second.release, expected: one.currentDigest, api, fetchImpl: changingFetch }), hasCode('API_IDENTITY_CHANGED'));
  assert.equal((await f.status()).currentDigest, one.currentDigest);
  assert.equal((await f.status()).lock, null);
});

test('prepare refuses unsafe dist files, missing index references, and filesystem links', async t => {
  const f = await fixture(t);
  const directory = await f.dist('unsafe');
  await writeFile(path.join(directory, '.env'), 'must never become public');
  await assert.rejects(prepareRelease({ root: f.root, dist: directory, api, source: 'unsafe', fetchImpl: f.fetchImpl }), hasCode('UNSAFE_DIST'));
  const missing = await f.dist('missing');
  await writeFile(path.join(missing, 'index.html'), '<script src="/assets/not-present.js"></script>');
  await assert.rejects(prepareRelease({ root: f.root, dist: missing, api, source: 'missing', fetchImpl: f.fetchImpl }), hasCode('INVALID_DIST'));
  const external = await f.dist('external');
  await writeFile(path.join(external, 'index.html'), '<script src="https://example.test/private.js"></script>');
  await assert.rejects(prepareRelease({ root: f.root, dist: external, api, source: 'external', fetchImpl: f.fetchImpl }), hasCode('INVALID_DIST'));
  const linked = await f.dist('linked');
  const other = await f.dist('other');
  try { await symlink(other, path.join(linked, 'linked-assets'), process.platform === 'win32' ? 'junction' : 'dir'); }
  catch (error) { if (['EPERM', 'EACCES'].includes(error.code)) { t.diagnostic('OS denied creating the link fixture; ordinary path and unsafe dist assertions already passed'); return; } throw error; }
  await assert.rejects(prepareRelease({ root: f.root, dist: linked, api, source: 'linked', fetchImpl: f.fetchImpl }), hasCode('UNSAFE_DIST'));
});

test('delivery roots and API bindings cannot point to relative paths, remote hosts, or URL credentials', async t => {
  const f = await fixture(t);
  await assert.rejects(deliveryStatus({ root: '.' }), hasCode('INVALID_PATH'));
  await assert.rejects(deliveryStatus({ root: path.parse(f.root).root }), hasCode('INVALID_PATH'));
  for (const value of ['https://127.0.0.1:8790', 'http://example.com:8790', 'http://user:secret@127.0.0.1:8790', 'http://127.0.0.1:8790/api', 'http://127.0.0.1:8790/?token=secret']) assert.throws(() => apiOrigin(value), hasCode('INVALID_API'));
  assert.equal(apiOrigin('http://localhost:8790'), 'http://localhost:8790');
  assert.equal(apiOrigin('http://[::1]:8790'), 'http://[::1]:8790');
});

test('preparation never creates runtime state inside the read-only compiled frontend', async t => {
  const f = await fixture(t);
  const dist = await f.dist('readonly-dist');
  for (const root of [dist, path.join(dist, 'runtime-store')]) {
    await assert.rejects(prepareRelease({ root, dist, api, source: 'overlap', fetchImpl: f.fetchImpl }), hasCode('OVERLAPPING_PATHS'));
  }
  await assert.rejects(readFile(path.join(dist, 'releases', 'manifest.json')), { code: 'ENOENT' });
  await assert.rejects(readFile(path.join(dist, 'runtime-store', 'current.json')), { code: 'ENOENT' });
  assert.equal(f.state.count, 0);
});

test('static server limits paths, methods, host and origin while keeping SPA routes and HEAD working', async t => {
  const f = await fixture(t);
  await f.publish((await f.prepare('first')).release);
  const server = await createDeliveryServer({ root: f.root, api, fetchImpl: f.fetchImpl });
  const origin = await listen(t, server);
  for (const target of ['/.env', '/.git/config', '/assets/../current.json', '/assets/%2e%2e/current.json', '/assets/%5c..%5ccurrent.json', '/%00secret']) {
    const response = await rawRequest(origin, target, { headers: { Accept: 'text/html' } });
    assert.equal(response.status, 403, target);
    assert.doesNotMatch(response.body, /must never become public|C:\\|credential/i);
  }
  assert.equal((await rawRequest(origin, '/current.json')).status, 404);
  assert.equal((await rawRequest(origin, '/receipts/private.json')).status, 404);
  assert.equal((await rawRequest(origin, '/assets/missing.js')).status, 404);
  assert.equal((await rawRequest(origin, '/settings', { headers: { Accept: 'text/html' } })).status, 200);
  assert.equal((await rawRequest(origin, '/', { method: 'HEAD' })).body, '');
  assert.equal((await rawRequest(origin, '/', { method: 'POST' })).status, 405);
  assert.equal((await rawRequest(origin, '/', { headers: { Host: 'attacker.example:' + server.address().port } })).status, 403);
  assert.equal((await rawRequest(origin, '/api/v1/projects', { method: 'POST', headers: { Origin: 'https://attacker.example' } })).status, 403);
  await assert.rejects(createDeliveryServer({ root: f.root, api, host: '0.0.0.0', fetchImpl: f.fetchImpl }), hasCode('LOCAL_ONLY'));
});

test('proxy preserves method, raw body, same-origin checks, Cookie and multiple Set-Cookie headers', async t => {
  const f = await fixture(t);
  const seen = [];
  const upstream = http.createServer((req, res) => {
    if (req.url === '/health/version') { res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(apiIdentity())); return; }
    const chunks = [];
    req.on('data', chunk => chunks.push(chunk));
    req.on('end', () => {
      seen.push({ method: req.method, url: req.url, headers: req.headers, body: Buffer.concat(chunks).toString('utf8') });
      res.writeHead(201, { 'Content-Type': 'application/json', 'Set-Cookie': ['orafo_session=preserved; HttpOnly; Path=/', 'other=kept; HttpOnly; Path=/'], 'X-Upstream': 'kept' });
      res.end('{"accepted":true}');
    });
  });
  const target = await listen(t, upstream);
  const directory = await f.dist('proxy');
  const candidate = await prepareRelease({ root: f.root, dist: directory, api: target, source: 'proxy' });
  await publishRelease({ root: f.root, release: candidate.release, expected: 'none', api: target });
  const frontend = await createDeliveryServer({ root: f.root, api: target, identityCacheMs: 0 });
  const origin = await listen(t, frontend);
  const body = '{"message":"原始正文","expectedRevision":4}';
  const response = await rawRequest(origin, '/api/v1/notes?original=1', { method: 'POST', headers: { Origin: origin, Cookie: 'orafo_session=original', 'Content-Type': 'application/json', 'X-CSRF-Token': 'original-csrf', 'X-Forwarded-Host': 'forged.example', 'X-Forwarded-For': '203.0.113.4' }, body });
  assert.equal(response.status, 201);
  assert.deepEqual(response.headers['set-cookie'], ['orafo_session=preserved; HttpOnly; Path=/', 'other=kept; HttpOnly; Path=/']);
  assert.equal(response.headers['x-upstream'], 'kept');
  assert.equal(seen.length, 1);
  assert.equal(seen[0].method, 'POST');
  assert.equal(seen[0].url, '/api/v1/notes?original=1');
  assert.equal(seen[0].headers.cookie, 'orafo_session=original');
  assert.equal(seen[0].headers.origin, origin);
  assert.equal(seen[0].headers.host, new URL(origin).host);
  assert.equal(seen[0].headers['x-csrf-token'], 'original-csrf');
  assert.equal(seen[0].headers['x-forwarded-host'], undefined);
  assert.equal(seen[0].headers['x-forwarded-for'], undefined);
  assert.equal(seen[0].body, body);
});

test('default identity cache never authorizes a mutation after API identity changes or becomes unavailable', async t => {
  const f = await fixture(t);
  let currentIdentity = apiIdentity(), unavailable = false, observations = 0;
  const writes = [];
  const upstream = http.createServer((req, res) => {
    if (req.url === '/health/version') {
      observations += 1;
      res.writeHead(unavailable ? 503 : 200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify(currentIdentity));
      return;
    }
    const chunks = [];
    req.on('data', chunk => chunks.push(chunk));
    req.on('end', () => {
      writes.push({ method: req.method, url: req.url, body: Buffer.concat(chunks).toString('utf8') });
      res.writeHead(201, { 'Content-Type': 'application/json' });
      res.end('{"accepted":true}');
    });
  });
  const target = await listen(t, upstream);
  const candidate = await prepareRelease({ root: f.root, dist: await f.dist('fresh-mutation'), api: target, source: 'fresh-mutation' });
  await publishRelease({ root: f.root, release: candidate.release, expected: 'none', api: target });
  // Freeze only Date.now so this is deterministically inside the production
  // default's cache window; HTTP, timeouts and the upstream are real.
  const now = Date.now();
  t.mock.method(Date, 'now', () => now);
  const origin = await listen(t, await createDeliveryServer({ root: f.root, api: target }));
  const before = observations;
  assert.equal((await rawRequest(origin, '/')).status, 200);
  assert.equal(observations, before, 'read-only requests retain the bounded identity cache');
  const body = '{"commandId":"11111111-1111-4111-8111-111111111111","expectedRevision":4}';
  const post = () => rawRequest(origin, '/api/v1/commands', { method: 'POST', headers: { Origin: origin, 'Content-Type': 'application/json' }, body });
  currentIdentity = { ...apiIdentity(), migrationHead: '137_changed.sql' };
  const changed = await post();
  assert.equal(changed.status, 503);
  assert.equal(JSON.parse(changed.body).code, 'API_IDENTITY_CHANGED');
  assert.deepEqual(writes, [], 'identity drift must stop the original POST before forwarding');
  currentIdentity = apiIdentity(); unavailable = true;
  const failed = await post();
  assert.equal(failed.status, 503);
  assert.equal(JSON.parse(failed.body).code, 'API_UNAVAILABLE');
  assert.deepEqual(writes, [], 'an unavailable identity cannot reuse the successful cached observation');
  unavailable = false;
  assert.equal((await post()).status, 201); // explicit caller action, never an automatic replay
  assert.deepEqual(writes, [{ method: 'POST', url: '/api/v1/commands', body }]);
  assert.equal(observations, before + 3);
});

test('a mutation does not borrow an older in-flight read identity check', { timeout: 5000 }, async t => {
  const f = await fixture(t);
  let currentIdentity = apiIdentity(), now = Date.now(), holdNext = false, releaseRead;
  let reached;
  const readWaiting = new Promise(resolve => { reached = resolve; });
  let mutations = 0;
  t.after(() => releaseRead?.());
  const upstream = http.createServer((req, res) => {
    if (req.url === '/health/version') {
      const observed = JSON.stringify(currentIdentity);
      res.setHeader('Content-Type', 'application/json');
      if (holdNext) { holdNext = false; releaseRead = () => res.end(observed); reached(); return; }
      res.end(observed); return;
    }
    if (req.method !== 'GET' && req.method !== 'HEAD') mutations += 1;
    res.setHeader('Content-Type', 'application/json'); res.end('{"ok":true}');
  });
  const target = await listen(t, upstream);
  const candidate = await prepareRelease({ root: f.root, dist: await f.dist('in-flight'), api: target, source: 'in-flight' });
  await publishRelease({ root: f.root, release: candidate.release, expected: 'none', api: target });
  t.mock.method(Date, 'now', () => now);
  const origin = await listen(t, await createDeliveryServer({ root: f.root, api: target }));
  now += 1001; holdNext = true;
  const reading = rawRequest(origin, '/api/v1/status').catch(error => ({ error }));
  await readWaiting;
  currentIdentity = { ...apiIdentity(), migrationHead: '137_changed.sql' };
  try {
    const response = await rawRequest(origin, '/api/v1/commands', { method: 'POST', headers: { Origin: origin }, body: '{"commandId":"original-id"}' });
    assert.equal(response.status, 503);
    assert.equal(JSON.parse(response.body).code, 'API_IDENTITY_CHANGED');
    assert.equal(mutations, 0);
  } finally { releaseRead(); }
  assert.equal((await reading).status, 200);
});

test('a lost proxied mutation response is never replayed and its original ID can be read explicitly', async t => {
  const f = await fixture(t);
  const body = '{"commandId":"22222222-2222-4222-8222-222222222222","text":"保留原请求"}';
  const writes = [];
  const upstream = http.createServer((req, res) => {
    if (req.url === '/health/version') { res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(apiIdentity())); return; }
    if (req.method === 'GET' && req.url === '/api/v1/commands/22222222-2222-4222-8222-222222222222') {
      res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify({ original: writes[0] })); return;
    }
    const chunks = [];
    req.on('data', chunk => chunks.push(chunk));
    req.on('end', () => {
      writes.push({ method: req.method, url: req.url, requestId: req.headers['x-request-id'], body: Buffer.concat(chunks).toString('utf8') });
      res.destroy(); // the upstream committed, then its response was lost
    });
  });
  const target = await listen(t, upstream);
  const candidate = await prepareRelease({ root: f.root, dist: await f.dist('original-id'), api: target, source: 'original-id' });
  await publishRelease({ root: f.root, release: candidate.release, expected: 'none', api: target });
  const origin = await listen(t, await createDeliveryServer({ root: f.root, api: target }));
  const response = await rawRequest(origin, '/api/v1/commands', { method: 'POST', headers: { Origin: origin, 'Content-Type': 'application/json', 'X-Request-ID': 'original-request-id' }, body });
  assert.equal(response.status, 502);
  assert.equal(JSON.parse(response.body).code, 'API_PROXY_UNAVAILABLE');
  const original = { method: 'POST', url: '/api/v1/commands', requestId: 'original-request-id', body };
  assert.deepEqual(writes, [original]);
  const recovered = await rawRequest(origin, '/api/v1/commands/22222222-2222-4222-8222-222222222222');
  assert.equal(recovered.status, 200);
  assert.deepEqual(JSON.parse(recovered.body), { original });
  assert.deepEqual(writes, [original], 'manual GET recovery must not create a second mutation');
});

test('server refuses an API identity change without serving a different backend silently', async t => {
  const f = await fixture(t);
  await f.publish((await f.prepare('first')).release);
  const server = await createDeliveryServer({ root: f.root, api, fetchImpl: f.fetchImpl, identityCacheMs: 0 });
  const origin = await listen(t, server);
  assert.equal((await fetch(origin + '/')).status, 200);
  f.state.identity = { ...apiIdentity(), migrationHead: '137_changed.sql' };
  const response = await fetch(origin + '/');
  assert.equal(response.status, 503);
  assert.equal((await response.json()).code, 'API_IDENTITY_CHANGED');
  assert.equal((await f.status()).apiMatches, false);
  await assert.rejects(createDeliveryServer({ root: f.root, api, fetchImpl: f.fetchImpl }), hasCode('API_IDENTITY_CHANGED'));
});

test('CLI requires explicit roots, API, port and publication baseline and cannot run arbitrary hooks', () => {
  assert.throws(() => parseArguments(['publish', '--root', path.resolve('store'), '--release', 'a'.repeat(64), '--api', api]), hasCode('USAGE'));
  assert.throws(() => parseArguments(['serve', '--root', path.resolve('store'), '--api', api]), hasCode('USAGE'));
  assert.throws(() => parseArguments(['serve', '--root', path.resolve('store'), '--api', api, '--port', '0']), hasCode('INVALID_PORT'));
  assert.throws(() => parseArguments(['prepare', '--root', path.resolve('store'), '--dist', path.resolve('dist'), '--api', api, '--source', 'test', '--hook', 'arbitrary-command']), hasCode('USAGE'));
  assert.throws(() => parseArguments(['status', '--root', path.resolve('store'), '--root', path.resolve('other')]), hasCode('USAGE'));
  const parsed = parseArguments(['serve', '--root', path.resolve('store'), '--api', api, '--port', '5173']);
  assert.equal(parsed.options.port, 5173);
  assert.equal(parsed.options.root, path.resolve('store'));
  assert.equal(parseArguments(['serve', '--root', path.resolve('store'), '--api', api, '--port', '5173', '--host', '[::1]']).options.host, '::1');
});

test('a CLI serve startup failure exits and does not leave its port occupied', async t => {
  const f = await fixture(t);
  let calls = 0;
  let failAfter = Infinity;
  const upstream = http.createServer((_req, res) => {
    calls += 1;
    res.writeHead(calls > failAfter ? 503 : 200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify(apiIdentity()));
  });
  const target = await listen(t, upstream);
  const candidate = await prepareRelease({ root: f.root, dist: await f.dist('startup'), api: target, source: 'startup' });
  await publishRelease({ root: f.root, release: candidate.release, expected: 'none', api: target });
  calls = 0;
  failAfter = 1;
  const probe = http.createServer();
  await new Promise(resolve => probe.listen(0, '127.0.0.1', resolve));
  const port = probe.address().port;
  await new Promise(resolve => probe.close(resolve));
  const cli = fileURLToPath(new URL('./frontend-delivery.mjs', import.meta.url));
  const child = spawn(process.execPath, [cli, 'serve', '--root', f.root, '--port', String(port), '--api', target], { windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
  const errors = [];
  child.stderr.on('data', chunk => errors.push(chunk));
  child.stdout.resume();
  let timedOut = false;
  const timeout = setTimeout(() => { timedOut = true; child.kill(); }, 4000);
  const code = await new Promise((resolve, reject) => { child.once('error', reject); child.once('exit', resolve); });
  clearTimeout(timeout);
  assert.equal(timedOut, false, 'failed startup must terminate without an orphan frontend server');
  assert.equal(code, 1);
  assert.match(Buffer.concat(errors).toString('utf8'), /API_UNAVAILABLE/);
  const replacement = http.createServer();
  await new Promise((resolve, reject) => { replacement.once('error', reject); replacement.listen(port, '127.0.0.1', resolve); });
  await new Promise(resolve => replacement.close(resolve));
});
