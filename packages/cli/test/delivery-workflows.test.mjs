import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { createHash } from 'node:crypto';
import { mkdtemp, writeFile, readFile, readdir, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createClient } from '../src/client.mjs';
import { createWorkflowClient } from '../src/workflow-client.mjs';
import { handleDeliveryWorkflow } from '../src/delivery-workflows.mjs';
import { runCli } from '../src/main.mjs';

const project = '00000000-0000-4000-8000-000000000001';
const branch = '00000000-0000-4000-8000-000000000002';
const uploadId = '00000000-0000-4000-8000-000000000003';
const assetId = '00000000-0000-4000-8000-000000000004';
const takeId = '00000000-0000-4000-8000-000000000005';
const actor = '00000000-0000-4000-8000-000000000006';
const workspace = '00000000-0000-4000-8000-000000000007';
const other = '00000000-0000-4000-8000-000000000008';
const exportId = '00000000-0000-4000-8000-000000000009';
const planDigest = 'a'.repeat(64);
const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const send = (res, body, status = 200) => { res.writeHead(status, { 'content-type': 'application/json' }); res.end(JSON.stringify(body)); };
const baseOptions = { project, branch };
const renderOptions = { ...baseOptions, 'schema-version': 5, 'expected-plan-digest': planDigest };
const state = (input, parts = [], status = 'uploading') => ({ ...input, state: status, chunkSize: 8388608, receivedBytes: parts.reduce((n, p) => n + p.size, 0), parts });
const completed = session => ({ ...session, state: 'completed', result: { asset: { id: assetId, projectId: project, workspaceId: workspace, size: session.size, sha256: session.sha256 }, take: { id: takeId, assetId, entityId: other, selected: false } } });
const receipt = (version = 5, status = 'queued') => ({ id: exportId, branchId: branch, status, planDigest, snapshotRevision: 7, ...(version >= 5 ? { schemaVersion: version, projectId: project, actorId: actor, workspaceId: workspace } : {}), ...(status === 'succeeded' ? { assetId, url: 'https://untrusted.test/never-follow' } : {}) });

async function fixture(t, handler, options = {}) {
  const dir = await mkdtemp(join(tmpdir(), 'orafo-delivery-test-'));
  const calls = [];
  const serverErrors = [];
  const server = createServer(async (req, res) => {
    try {
      const pieces = []; for await (const piece of req) pieces.push(piece);
      const bytes = Buffer.concat(pieces);
      const call = { method: req.method, url: new URL(req.url, 'http://localhost'), headers: req.headers, bytes, body: req.headers['content-type']?.startsWith('application/json') && bytes.length ? JSON.parse(bytes) : undefined };
      calls.push(call);
      await handler(call, res, calls);
    } catch (error) { serverErrors.push(error); if (!res.headersSent) send(res, { code: 'fixture_failure' }, 500); else res.destroy(); }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(async () => {
    server.closeAllConnections();
    await new Promise(resolve => server.close(resolve));
    await rm(dir, { force: true, recursive: true });
    assert.deepEqual(serverErrors, [], 'HTTP assertions must pass');
  });
  const baseUrl = `http://127.0.0.1:${server.address().port}`;
  const client = createWorkflowClient(createClient({ baseUrl, token: 'test-token' }));
  return { dir, calls, baseUrl, context: { client, options: { ...baseOptions, ...options } } };
}

test('upload uses real HTTP, formal write contracts, fixed chunk hashes, and a candidate receipt', async t => {
  const bytes = Buffer.alloc(8388608 + 93, 78);
  let session;
  const f = await fixture(t, (call, res) => {
    if (call.url.pathname === '/api/v1/uploads') {
      assert.equal(call.method, 'POST');
      assert.equal(call.body.sha256, sha(bytes));
      assert.equal(call.body.id, uploadId);
      assert.equal(call.body.mimeType, 'video/mp4');
      session = state(call.body);
    } else if (call.url.pathname.includes('/parts/')) {
      assert.equal(call.method, 'PUT');
      assert.equal(call.headers['content-type'], 'application/octet-stream');
      const part = Number(call.url.pathname.split('/').at(-1));
      assert.deepEqual(call.bytes, bytes.subarray(part * 8388608, (part + 1) * 8388608));
      assert.equal(call.url.searchParams.get('sha256'), sha(call.bytes));
      session = state(session, [...session.parts, { part, size: call.bytes.length, sha256: sha(call.bytes) }]);
    } else {
      assert.equal(call.url.pathname, `/api/v1/uploads/${uploadId}/complete`);
      assert.equal(call.method, 'POST');
      assert.equal(call.bytes.length, 0);
      session = completed(session);
    }
    send(res, session);
  }, { 'upload-id': uploadId, kind: 'video', 'content-type': 'video/mp4' });
  f.context.options['source-file'] = join(f.dir, 'video.mp4');
  await writeFile(f.context.options['source-file'], bytes);
  const out = await handleDeliveryWorkflow(['uploads', 'upload'], f.context);
  assert.equal(out.data.result.take.selected, false);
  assert.equal(out.data.state, 'completed');
  assert.deepEqual(f.calls.map(call => call.method), ['POST', 'PUT', 'PUT', 'POST']);
  assert.equal(f.calls.some(call => /commands|runtime/.test(call.url.pathname)), false);
});

test('resume verifies the same original file and skips only matching stored parts', async t => {
  const bytes = Buffer.alloc(8388608 + 21, 42);
  let session = state({ id: uploadId, projectId: project, branchId: branch, name: 'source.bin', kind: 'video', mimeType: 'video/mp4', size: bytes.length, sha256: sha(bytes) }, [{ part: 0, size: 8388608, sha256: sha(bytes.subarray(0, 8388608)) }]);
  const f = await fixture(t, (call, res) => {
    if (call.method === 'GET') send(res, session);
    else if (call.method === 'PUT') {
      assert.ok(call.url.pathname.endsWith('/parts/1'));
      session = state(session, [...session.parts, { part: 1, size: 21, sha256: sha(call.bytes) }]); send(res, session);
    } else send(res, completed(session));
  }, { 'upload-id': uploadId, kind: 'video', 'content-type': 'video/mp4' });
  f.context.options['source-file'] = join(f.dir, 'source.bin'); await writeFile(f.context.options['source-file'], bytes);
  assert.equal((await handleDeliveryWorkflow(['uploads', 'resume'], f.context)).data.state, 'completed');
  assert.deepEqual(f.calls.map(call => call.method), ['GET', 'PUT', 'POST']);
});

test('uncertain completion preserves the original upload and read recovery never repeats writes', async t => {
  let session;
  const f = await fixture(t, (call, res) => {
    if (call.method === 'GET') return send(res, completed(session));
    if (call.url.pathname === '/api/v1/uploads') session = state(call.body);
    else if (call.method === 'PUT') session = state(session, [{ part: 0, size: call.bytes.length, sha256: sha(call.bytes) }]);
    else { session = completed(session); return res.destroy(); }
    send(res, session);
  }, { 'upload-id': uploadId, kind: 'text', 'content-type': 'text/plain' });
  f.context.options['source-file'] = join(f.dir, 'source.txt'); await writeFile(f.context.options['source-file'], 'original');
  await assert.rejects(handleDeliveryWorkflow(['uploads', 'upload'], f.context), error => error.code === 'unknown_outcome' && error.exitCode === 3 && error.details.uploadId === uploadId && error.recovery.command[1] === 'get');
  assert.equal((await handleDeliveryWorkflow(['uploads', 'get', uploadId], f.context)).data.state, 'completed');
  assert.equal(f.calls.filter(call => call.url.pathname.endsWith('/complete')).length, 1);
});

test('bad upload acknowledgement is unknown and stops before part or completion dispatch', async t => {
  const f = await fixture(t, (call, res) => send(res, { ...state(call.body), id: other }), { 'upload-id': uploadId, kind: 'image', 'content-type': 'image/png' });
  f.context.options['source-file'] = join(f.dir, 'source.png'); await writeFile(f.context.options['source-file'], 'pngbytes');
  await assert.rejects(handleDeliveryWorkflow(['uploads', 'upload'], f.context), error => error.code === 'unknown_outcome' && error.details.uploadId === uploadId);
  assert.equal(f.calls.length, 1);
});

for (const reason of ['scope', 'hash', 'checking', 'failed']) test(`resume handles ${reason} without an extra write`, async t => {
  const f = await fixture(t, (call, res) => send(res, state({ id: uploadId, projectId: reason === 'scope' ? other : project, branchId: branch, name: 'file.txt', kind: 'text', mimeType: 'text/plain', size: 5, sha256: reason === 'hash' ? 'b'.repeat(64) : sha('hello') }, [], reason === 'checking' ? 'checking' : reason === 'failed' ? 'failed' : 'uploading')), { 'upload-id': uploadId, kind: 'text', 'content-type': 'text/plain' });
  f.context.options['source-file'] = join(f.dir, 'file.txt'); await writeFile(f.context.options['source-file'], 'hello');
  if (reason === 'checking') assert.equal((await handleDeliveryWorkflow(['uploads', 'resume'], f.context)).data.state, 'checking');
  else await assert.rejects(handleDeliveryWorkflow(['uploads', 'resume'], f.context));
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0].method, 'GET');
});

test('source mutation after the accepted part prevents completion', async t => {
  let session;
  let source;
  const f = await fixture(t, async (call, res) => {
    if (call.method === 'POST') session = state(call.body);
    else { session = state(session, [{ part: 0, size: call.bytes.length, sha256: sha(call.bytes) }]); await writeFile(source, 'CHANGED'); }
    send(res, session);
  }, { 'upload-id': uploadId, kind: 'text', 'content-type': 'text/plain' });
  source = join(f.dir, 'source.txt'); f.context.options['source-file'] = source; await writeFile(source, 'original');
  await assert.rejects(handleDeliveryWorkflow(['uploads', 'upload'], f.context), error => error.code === 'source_changed');
  assert.equal(f.calls.length, 2);
});

test('dry upload hashes a real brand-svg file and emits no HTTP or output side effect', async t => {
  const f = await fixture(t, () => assert.fail('dry run must not send'), { 'upload-id': uploadId, kind: 'brand-svg', 'content-type': 'image/svg+xml', 'dry-run': true });
  f.context.options['source-file'] = join(f.dir, 'brand.svg'); await writeFile(f.context.options['source-file'], '<svg/>');
  const out = await handleDeliveryWorkflow(['uploads', 'upload'], f.context);
  assert.equal(out.data.input.sha256, sha('<svg/>'));
  assert.equal(out.data.input.kind, 'brand-svg');
  assert.equal(f.calls.length, 0);
  assert.deepEqual(await readdir(f.dir), ['brand.svg']);
});

test('uploads reject missing caller identity, indirect source aliases, directories, and path names before HTTP', async t => {
  const f = await fixture(t, () => assert.fail('invalid invocation must not send'), { kind: 'text', 'content-type': 'text/plain' });
  await assert.rejects(handleDeliveryWorkflow(['uploads', 'upload'], f.context), error => error.code === 'invalid_argument');
  f.context.options['upload-id'] = uploadId; f.context.options.source = 'no-alias';
  await assert.rejects(handleDeliveryWorkflow(['uploads', 'upload'], f.context), /source-file only/);
  delete f.context.options.source; f.context.options['source-file'] = f.dir;
  await assert.rejects(handleDeliveryWorkflow(['uploads', 'upload'], f.context), /regular file/);
  const path = join(f.dir, 'plain.txt'); await writeFile(path, 'hello'); f.context.options['source-file'] = path; f.context.options.name = '../escape';
  await assert.rejects(handleDeliveryWorkflow(['uploads', 'upload'], f.context), /filename/);
  assert.equal(f.calls.length, 0);
});

test('upload list reports its real 200-item history boundary and rejects foreign sessions', async t => {
  let foreign = false;
  const f = await fixture(t, (call, res) => { assert.equal(call.url.searchParams.get('projectId'), project); send(res, { items: foreign ? [state({ id: uploadId, projectId: other, branchId: branch, size: 5, sha256: sha('hello') })] : [], quota: {} }); });
  assert.equal((await handleDeliveryWorkflow(['uploads', 'list'], f.context)).data.coverage.completeHistory, false);
  foreign = true; await assert.rejects(handleDeliveryWorkflow(['uploads', 'list'], f.context), error => error.code === 'scope_mismatch');
});

test('asset download derives its canonical path and verifies actual output bytes without overwrite', async t => {
  const bytes = Buffer.from('immutable media bytes');
  const f = await fixture(t, (call, res) => {
    if (call.url.pathname === `/api/v1/projects/${project}`) return send(res, { project: { id: project, branchId: branch }, assets: [{ id: assetId, projectId: project, size: bytes.length, sha256: sha(bytes), url: 'https://untrusted.test/do-not-follow' }] });
    assert.equal(call.url.pathname, `/api/v1/assets/${assetId}/file`);
    res.writeHead(200, { 'content-type': 'application/octet-stream' }); res.end(bytes);
  });
  f.context.options.output = join(f.dir, 'asset.bin');
  const out = await handleDeliveryWorkflow(['assets', 'download', assetId], f.context);
  assert.equal(out.data.verified, true); assert.equal(out.data.sha256, sha(bytes));
  assert.deepEqual(await readFile(out.data.file), bytes);
  await assert.rejects(handleDeliveryWorkflow(['assets', 'download', assetId], f.context), error => error.code === 'EEXIST');
  assert.equal(f.calls.filter(call => call.url.pathname.includes('/assets/')).length, 1);
  assert.deepEqual(await readdir(f.dir), ['asset.bin']);
});

test('download refuses a cross-scope snapshot and flags corrupt bytes without claiming verification', async t => {
  let foreign = true;
  const f = await fixture(t, (call, res) => {
    if (call.url.pathname.includes('/projects/')) send(res, { project: { id: project, branchId: foreign ? other : branch }, assets: [{ id: assetId, projectId: project, size: 5, sha256: sha('hello') }] });
    else { res.writeHead(200, { 'content-type': 'application/octet-stream' }); res.end('wrong'); }
  });
  f.context.options.output = join(f.dir, 'corrupt.bin');
  await assert.rejects(handleDeliveryWorkflow(['assets', 'download', assetId], f.context), error => error.code === 'scope_mismatch');
  assert.equal(f.calls.length, 1);
  foreign = false;
  await assert.rejects(handleDeliveryWorkflow(['assets', 'download', assetId], f.context), error => error.code === 'checksum_mismatch' && error.details.file === f.context.options.output);
  assert.equal(await readFile(f.context.options.output, 'utf8'), 'wrong');
});

for (const version of [2, 3, 4, 5, 6]) test(`render V${version} follows the real versioned plan, acceptance, original read and cancellation contracts`, async t => {
  const f = await fixture(t, (call, res) => {
    if (call.url.pathname.includes('/render-plan')) {
      assert.equal(call.url.pathname, `/api/v1/projects/${project}/render-plan${version === 2 ? '' : `/v${version}`}`);
      assert.equal(call.url.searchParams.get('mode'), 'animatic');
      return send(res, { plan: { schemaVersion: version, scope: { projectId: project, branchId: branch, projectRevision: 7 }, planDigest, output: { mode: 'animatic', width: 640, height: 360 } } });
    }
    if (call.method === 'GET') return send(res, receipt(version));
    if (call.url.pathname.endsWith('/cancel')) {
      assert.equal(call.url.pathname, `/api/v1/projects/${project}/${version < 5 ? 'render-legacy' : version === 5 ? 'render' : 'render-v6'}/${exportId}/cancel`);
      assert.deepEqual(call.body, { ...(version < 5 ? { schemaVersion: version } : {}), actorId: actor, workspaceId: workspace, branchId: branch, expectedPlanDigest: planDigest });
      return send(res, receipt(version, 'cancelled'));
    }
    assert.deepEqual(call.body, { id: exportId, branchId: branch, schemaVersion: version, expectedPlanDigest: planDigest, mode: 'animatic', width: 640, height: 360 });
    send(res, receipt(version), 202);
  }, { ...renderOptions, 'schema-version': version, mode: 'animatic', width: 640, height: 360, 'expected-project-revision': 7 });
  assert.equal((await handleDeliveryWorkflow(['exports', 'plan'], f.context)).data.plan.schemaVersion, version);
  delete f.context.options['expected-project-revision'];
  assert.equal((await handleDeliveryWorkflow(['exports', 'create', exportId], f.context)).data.id, exportId);
  f.context.options.actor = actor; f.context.options.workspace = workspace;
  assert.equal((await handleDeliveryWorkflow(['exports', 'cancel', exportId], f.context)).data.status, 'cancelled');
  assert.deepEqual(f.calls.map(call => call.method), ['GET', 'POST', 'GET', 'POST']);
});

test('render unknown, mismatched plan, and V6 subtitle boundaries never resubmit or fall back', async t => {
  let mismatch = false;
  const f = await fixture(t, (call, res) => {
    if (call.method === 'POST') return res.destroy();
    send(res, { ...receipt(), planDigest: mismatch ? 'b'.repeat(64) : planDigest });
  }, renderOptions);
  await assert.rejects(handleDeliveryWorkflow(['exports', 'create', exportId], f.context), error => error.code === 'unknown_outcome' && error.details.exportId === exportId && error.recovery.command[1] === 'get');
  mismatch = true;
  await assert.rejects(handleDeliveryWorkflow(['exports', 'download', exportId], f.context), error => error.code === 'scope_mismatch');
  f.context.options['schema-version'] = 6;
  await assert.rejects(handleDeliveryWorkflow(['exports', 'subtitles', exportId], f.context), /no equivalent endpoint/);
  assert.equal(f.calls.length, 2);
});

test('project JSON attachment preserves real file bytes and states its current snapshot boundary', async t => {
  const bytes = Buffer.from('{ "project": {"title":"中文"}, "bearer":"not-auth" }\n');
  const f = await fixture(t, (call, res) => {
    assert.equal(call.method, 'GET'); assert.equal(call.url.pathname, `/api/v1/projects/${project}/export`);
    assert.equal(call.url.searchParams.get('branchId'), branch); assert.equal(call.url.searchParams.get('format'), 'json');
    res.writeHead(200, { 'content-type': 'application/json', 'content-disposition': 'attachment; filename="project.json"' }); res.end(bytes);
  }, { format: 'json' });
  f.context.options.output = join(f.dir, 'project.json');
  const out = await handleDeliveryWorkflow(['exports', 'project'], f.context);
  assert.equal(out.data.snapshot, 'current-at-download'); assert.deepEqual(await readFile(out.data.file), bytes);
});

test('fixed subtitles use the original export endpoint and digest; export file dry runs do not write', async t => {
  const f = await fixture(t, (call, res) => {
    if (call.url.pathname.endsWith('/subtitles')) {
      assert.equal(call.url.searchParams.get('expectedPlanDigest'), planDigest);
      res.writeHead(200, { 'content-type': 'text/plain', 'content-disposition': 'attachment; filename="subtitles.srt"' }); return res.end('1\n00:00:00,000 --> 00:00:01,000\n原字幕\n');
    }
    send(res, receipt());
  }, renderOptions);
  f.context.options.output = join(f.dir, 'original.srt');
  await handleDeliveryWorkflow(['exports', 'subtitles', exportId], f.context);
  assert.match(await readFile(f.context.options.output, 'utf8'), /原字幕/);
  f.context.options['dry-run'] = true;
  f.context.options.output = join(f.dir, 'not-written.srt');
  await handleDeliveryWorkflow(['exports', 'subtitles', exportId], f.context);
  f.context.options.format = 'zip'; await handleDeliveryWorkflow(['exports', 'project'], f.context);
  assert.deepEqual(await readdir(f.dir), ['original.srt']);
  assert.equal(f.calls.length, 3);
});

test('HTTP cancellation stops upload dispatch before a session is created', async t => {
  const f = await fixture(t, () => assert.fail('aborted operation must not send'), { 'upload-id': uploadId, kind: 'text', 'content-type': 'text/plain' });
  f.context.options['source-file'] = join(f.dir, 'source.txt'); await writeFile(f.context.options['source-file'], 'hello');
  f.context.signal = AbortSignal.abort();
  await assert.rejects(handleDeliveryWorkflow(['uploads', 'upload'], f.context), error => error.code === 'cancelled');
  assert.equal(f.calls.length, 0);
});

for (const step of ['part', 'complete']) test(`real CLI ${step} ambiguity emits original upload recovery in public JSON`, async t => {
  let session;
  const f = await fixture(t, (call, res) => {
    if (call.url.pathname === '/api/v1/uploads') session = state(call.body);
    else if (call.method === 'PUT') {
      if (step === 'part') return res.destroy();
      session = state(session, [{ part: 0, size: call.bytes.length, sha256: sha(call.bytes) }]);
    } else return res.destroy();
    send(res, session);
  });
  const source = join(f.dir, 'source.txt'); await writeFile(source, 'hello');
  let out = '';
  const exit = await runCli(['uploads', 'upload', '--project', project, '--branch', branch, '--upload-id', uploadId, '--source-file', source, '--kind', 'text', '--content-type', 'text/plain'], {
    env: { ORAFO_BASE_URL: f.baseUrl, ORAFO_API_TOKEN: 'test-token', ORAFO_SESSION_FILE: join(f.dir, 'none.json'), ORAFO_INTENT_DIR: join(f.dir, 'intents') },
    stdout: { write: value => { out += value; } }, stderr: { write: () => {} },
  });
  const body = JSON.parse(out);
  assert.equal(exit, 3, out); assert.equal(body.error.outcome, 'unknown');
  assert.equal(body.error.details.uploadId, uploadId);
  assert.deepEqual(body.error.details.recovery.command, ['uploads', 'get', uploadId]);
  assert.equal(body.error.details.recovery.options.branch, branch);
  assert.equal(f.calls.filter(call => call.method === 'PUT').length, 1);
  assert.equal(f.calls.filter(call => call.url.pathname.endsWith('/complete')).length, step === 'part' ? 0 : 1);
});

test('real brand SVG upload passes the regenerated exact UploadInput contract', async t => {
  let session;
  const f = await fixture(t, (call, res) => {
    if (call.url.pathname === '/api/v1/uploads') { assert.equal(call.body.kind, 'brand-svg'); session = state(call.body); }
    else if (call.method === 'PUT') session = state(session, [{ part: 0, size: call.bytes.length, sha256: sha(call.bytes) }]);
    else session = completed(session);
    send(res, session);
  }, { 'upload-id': uploadId, kind: 'brand-svg', 'content-type': 'image/svg+xml' });
  f.context.options['source-file'] = join(f.dir, 'brand.svg'); await writeFile(f.context.options['source-file'], '<svg/>');
  assert.equal((await handleDeliveryWorkflow(['uploads', 'upload'], f.context)).data.state, 'completed');
  assert.equal(f.calls.length, 3);
});

test('upload cancellation checks original scope before an explicit bodyless platform cancel', async t => {
  const session = state({ id: uploadId, projectId: project, branchId: branch, size: 5, sha256: sha('hello') });
  const f = await fixture(t, (call, res) => {
    if (call.method === 'GET') return send(res, session);
    assert.equal(call.method, 'POST'); assert.equal(call.url.pathname, `/api/v1/uploads/${uploadId}/cancel`); assert.equal(call.bytes.length, 0);
    send(res, { ...session, state: 'cancelled' });
  });
  assert.equal((await handleDeliveryWorkflow(['uploads', 'cancel', uploadId], f.context)).data.state, 'cancelled');
});

test('successful original render downloads only its immutable asset after receipt and scope verification', async t => {
  const bytes = Buffer.from('fixed render bytes');
  const f = await fixture(t, (call, res) => {
    if (call.url.pathname.endsWith(`/render/${exportId}`)) return send(res, receipt(5, 'succeeded'));
    if (call.url.pathname === `/api/v1/projects/${project}`) return send(res, { project: { id: project, branchId: branch }, assets: [{ id: assetId, projectId: project, size: bytes.length, sha256: sha(bytes) }] });
    assert.equal(call.url.pathname, `/api/v1/assets/${assetId}/file`); res.writeHead(200, { 'content-type': 'video/mp4' }); res.end(bytes);
  }, renderOptions);
  f.context.options.output = join(f.dir, 'render.mp4');
  const out = await handleDeliveryWorkflow(['exports', 'download', exportId], f.context);
  assert.equal(out.data.exportId, exportId); assert.equal(out.data.verified, true); assert.equal(out.data.planDigest, planDigest);
  assert.deepEqual(await readFile(out.data.file), bytes);
  assert.deepEqual(f.calls.map(call => call.method), ['GET', 'GET', 'GET']);
});
