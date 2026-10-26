import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createServer } from 'node:http';
import test from 'node:test';
import { createClient } from '../src/client.mjs';
import { createWorkflowClient } from '../src/workflow-client.mjs';
import { runCli } from '../src/main.mjs';
import { canonicalMediaJSON, handleMediaWorkflow, mediaRequestDigest } from '../src/media-workflows.mjs';

const ids = Array.from({ length: 10 }, (_, index) => `10000000-0000-4000-8000-${String(index + 1).padStart(12, '0')}`);
const [project, branch, target, batch, run1, run2, command, asset, take] = ids;
const prefix = '/runtime/developer-agent-media/v1';
const scopeOptions = { project, branch };
const intent = () => ({ schemaVersion: 1, kind: 'agent_media/v1', commandId: command, runId: run1, personaId: 'art', projectId: project, branchId: branch, targetObjectId: target, expectedRevision: 7, modality: 'image', goal: 'Draw the original character.', size: '1024x1024' });
const batchInput = () => ({ schemaVersion: 1, batchId: batch, projectId: project, branchId: branch, targetObjectId: target, items: [run1, run2].map(id => ({ id, projectId: project, branchId: branch, targetObjectId: target, modality: 'image', mode: 'delegate', budget: { maxSteps: 1, maxImages: 1 }, goal: 'The same rain-lit street', size: '1024x1024' })) });

async function fixture(t) {
  const calls = [];
  const state = { price: 25, developer: true, enabled: true, limit: 1 };
  function prepared(body) {
    return { schemaVersion: 1, kind: 'agent_media/v1', commandId: body.commandId, runId: body.runId, personaId: body.personaId, inputDigest: 'a'.repeat(64), quoteDigest: 'b'.repeat(64), sourceDigest: 'c'.repeat(64), configurationId: 'd'.repeat(64), definitionRef: { kind: 'definition', id: 'art', revision: 1, digest: 'e'.repeat(64) }, model: 'image-01', quote: { version: 'api-cost-2026-10-19', sku: 'image.01', model: 'image-01', credits: 25 }, request: { id: body.runId, sessionId: body.commandId, projectId: body.projectId, branchId: body.branchId, targetObjectId: body.targetObjectId, modality: body.modality, mode: 'delegate', goal: `Frozen role/source rules\n${body.goal}`, size: body.size, budget: { maxSteps: 1, maxImages: 1, maxAudio: 0, maxVideos: 0, maxOutputTokens: 1, maxDurationSeconds: 60 } }, recordedAt: '2026-10-26T00:00:00Z' };
  }
  const server = createServer(async (req, res) => {
    const parts = []; for await (const part of req) parts.push(part);
    const url = new URL(req.url, 'http://127.0.0.1');
    const path = url.pathname.replace(/^\/api\/v1/, '');
    const body = parts.length ? JSON.parse(Buffer.concat(parts).toString('utf8')) : undefined;
    calls.push({ method: req.method, path, query: Object.fromEntries(url.searchParams), body });
    const send = (value, status = 200) => { res.writeHead(status, { 'Content-Type': 'application/json' }); res.end(JSON.stringify(value)); };
    if (path.startsWith(prefix) && !state.developer) return send({ error: { code: 'AUTH_REVOKED', message: 'A real developer session is required' } }, 403);
    if (path === `/projects/${project}`) return send({ project: { id: project, branchId: branch }, entities: [{ id: target, revision: 7 }] });
    if (path === '/runtime/capabilities') return send({ capabilities: [{ id: 'image.generate', modality: 'image', available: true, model: 'image-01' }], durableExecutionAvailable: true });
    if (path === '/billing/quote') { const count = body.items[0].calls; return send({ version: 'api-cost-2026-10-19', credits: count * state.price, estimate: false, lines: [{ sku: 'image.01', model: 'image-01', calls: count, perCall: state.price, credits: count * state.price }] }); }
    if (path === '/runtime/image-batches' && req.method === 'POST') {
      if (body.expectedQuote.credits !== body.items.length * state.price) return send({ error: { code: 'IMAGE_BATCH_QUOTE_CONFLICT', message: 'The original expected price changed' } }, 409);
      state.batch = { schemaVersion: 1, batchId: body.batchId, requestDigest: mediaRequestDigest(body), state: 'accepted', request: body, quote: body.expectedQuote, children: body.items.map((item, ordinal) => ({ ordinal, runId: item.id, operationId: `${item.id}-step-0001` })) };
      if (state.dropBatch) { req.socket.destroy(); return; }
      return send(state.badBatch ? { ...state.batch, requestDigest: '0'.repeat(64) } : state.batch, 202);
    }
    if (path === `/runtime/image-batches/${batch}`) return state.batch ? send(state.batch) : send({ error: { code: 'NOT_FOUND', message: 'Preserve the original identity' } }, 404);
    if (path === `${prefix}/policy`) return send({ personaId: 'art', enabled: state.enabled, limits: { maxImages: state.limit, maxSpeechCharacters: 0, maxVideoSeconds: 0, maxDurationSeconds: 60 }, capabilities: [{ modality: 'image', enabled: state.enabled, configured: true, model: 'image-01', operationId: 'drama.media.image.create', parameters: {} }] });
    if (path === `${prefix}/prepare` && req.method === 'POST') {
      state.prepared = prepared(body);
      if (state.dropPrepare) { req.socket.destroy(); return; }
      return send(state.badPrepared ? { ...state.prepared, runId: run2 } : state.prepared, 201);
    }
    if (path === `${prefix}/prepares/${command}`) return state.prepared ? send(state.prepared) : send({ error: { code: 'NOT_FOUND', message: 'Original not found, not a dispatch decision' } }, 404);
    if (path === `${prefix}/admit` && req.method === 'POST') {
      if (body.inputDigest !== state.prepared.inputDigest || body.quoteDigest !== state.prepared.quoteDigest) return send({ error: { code: 'QUOTE_CONFLICT', message: 'Original immutable preparation only' } }, 409);
      state.run = { id: run1, state: 'queued', scope: { projectId: project, branchId: branch, objectIds: [target] }, agentMedia: { kind: 'agent_media/v1', prepareCommandId: command, inputDigest: state.prepared.inputDigest, quoteDigest: state.prepared.quoteDigest }, result: { artifactRefs: [] } };
      if (state.badRunMissingState) delete state.run.state;
      if (state.badRunTarget) state.run.scope.objectIds = [project];
      if (state.dropAdmit) { req.socket.destroy(); return; }
      return send({ run: state.badRun ? { ...state.run, id: run2 } : state.run }, 202);
    }
    if (path === `${prefix}/runs/${run1}`) return send({ run: state.run, files: state.files ?? [], retrievalAvailable: false });
    return send({ error: { code: 'UNEXPECTED_ROUTE', message: 'No generic Run or adoption is allowed in this domain workflow fixture' } }, 400);
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise(resolve => { server.closeAllConnections(); server.close(resolve); }));
  t.after(() => assert.equal(calls.some(call => call.path === '/runtime/runs' || call.path.includes('/commands')), false));
  const baseUrl = `http://127.0.0.1:${server.address().port}`;
  const client = createWorkflowClient(createClient({ baseUrl, token: '' }));
  const invoke = async (args, options = {}) => (await handleMediaWorkflow(args, { client, options, readJSON: async value => typeof value === 'string' ? JSON.parse(value) : structuredClone(value) })).data;
  return { calls, state, invoke, baseUrl };
}
const posts = (f, path) => f.calls.filter(call => call.method === 'POST' && call.path === path);

test('canonical batch identity matches the published Go UTF-16/HTML/astral goldens', () => {
  for (const [input, expected] of [
    [{ z: null, text: '<>& 中英😀\u2028\u2029', n: 1, a: [null, 0, 'x'] }, '{"a":[null,0,"x"],"n":1,"text":"<>& 中英😀\u2028\u2029","z":null}'],
    [{ '\ue000': 'BMP', '\ud800\udc00': 'astral', empty: '', present: null, items: [{ b: 2, a: 1 }] }, '{"empty":"","items":[{"a":1,"b":2}],"present":null,"𐀀":"astral","":"BMP"}'],
  ]) { assert.equal(canonicalMediaJSON(input), expected); assert.equal(mediaRequestDigest(input), createHash('sha256').update(expected).digest('hex')); }
  for (const value of [{ n: 1.5 }, { n: Number.MAX_SAFE_INTEGER + 1 }, { s: '\ud800' }, { s: '\udc00' }, { missing: undefined }]) assert.throws(() => canonicalMediaJSON(value));
});

test('a real contract-bound batch prepares an exact aggregate quote, explicitly admits once and reads original child identities', async t => {
  const f = await fixture(t);
  const plan = await f.invoke(['image-batches', 'prepare'], { data: batchInput() });
  assert.equal(plan.request.expectedQuote.credits, 50);
  assert.equal(plan.requestDigest, mediaRequestDigest(plan.request));
  assert.equal(posts(f, '/runtime/image-batches').length, 0);
  const receipt = await f.invoke(['image-batches', 'submit'], { data: plan });
  assert.deepEqual(posts(f, '/runtime/image-batches')[0].body, plan.request);
  assert.equal(receipt.admitted, true); assert.equal(receipt.providerDispatchConfirmed, false);
  assert.deepEqual(receipt.recovery.runIds, [run1, run2]);
  const original = await f.invoke(['image-batches', 'get', batch], scopeOptions);
  assert.deepEqual(original.children, receipt.children);
  assert.equal(posts(f, '/runtime/image-batches').length, 1);
});

test('the actual CLI string-only JSON reader can prepare an aggregate batch from --data', async t => {
  const f = await fixture(t); let stdout = '', stderr = '';
  const exit = await runCli(['image-batches', 'prepare', '--data', JSON.stringify(batchInput())], { env: { ORAFO_BASE_URL: f.baseUrl, ORAFO_API_TOKEN: 'local-fixture-token' }, stdout: { write: text => { stdout += text; } }, stderr: { write: text => { stderr += text; } } });
  assert.equal(exit, 0, stdout + stderr);
  const reply = JSON.parse(stdout);
  assert.equal(reply.data.kind, 'orafo-image-batch-plan');
  assert.equal(reply.data.request.expectedQuote.credits, 50);
  assert.equal(posts(f, '/runtime/image-batches').length, 0);
});

test('a changed live price is refused by exact ExpectedQuote, never silently refreshed on submit', async t => {
  const f = await fixture(t); const plan = await f.invoke(['image-batches', 'prepare'], { data: batchInput() });
  f.state.price = 40;
  await assert.rejects(f.invoke(['image-batches', 'submit'], { data: plan }), error => error.status === 409 && error.details.batchId === batch);
  assert.equal(posts(f, '/runtime/image-batches').length, 1); assert.equal(f.state.batch, undefined);
  assert.equal(posts(f, '/billing/quote').length, 2);
});

test('changed child intent, duplicate ids, one image and cross-branch batches stop before HTTP', async t => {
  for (const scenario of ['goal', 'duplicate', 'single', 'scope']) await t.test(scenario, async child => {
    const f = await fixture(child); const input = batchInput();
    if (scenario === 'goal') input.items[1].goal = 'Another request';
    if (scenario === 'duplicate') input.items[1].id = run1;
    if (scenario === 'single') input.items.pop();
    if (scenario === 'scope') input.items[1].branchId = project;
    await assert.rejects(f.invoke(['image-batches', 'prepare'], { data: input }), error => error.code === 'invalid_argument');
    assert.equal(f.calls.length, 0);
  });
});

test('tampered prepared batch and dry-run submission cannot send a batch', async t => {
  const f = await fixture(t); const plan = await f.invoke(['image-batches', 'prepare'], { data: batchInput() });
  const changed = structuredClone(plan); changed.request.items.forEach(item => { item.goal = 'Changed after review'; });
  await assert.rejects(f.invoke(['image-batches', 'submit'], { data: changed }), /digest/);
  assert.equal((await f.invoke(['image-batches', 'submit'], { data: plan, 'dry-run': true })).dryRun, true);
  assert.equal(posts(f, '/runtime/image-batches').length, 0);
});

test('lost batch response retains one accepted original and recovery is GET only', async t => {
  const f = await fixture(t); const plan = await f.invoke(['image-batches', 'prepare'], { data: batchInput() });
  f.state.dropBatch = true;
  await assert.rejects(f.invoke(['image-batches', 'submit'], { data: plan }), error => error.code === 'unknown_outcome' && error.details.batchId === batch && error.details.runIds.length === 2);
  const receipt = await f.invoke(['image-batches', 'get', batch], scopeOptions);
  assert.equal(receipt.requestDigest, plan.requestDigest);
  assert.equal(posts(f, '/runtime/image-batches').length, 1);
});

test('bad accepted batch membership is uncertain and never creates substitute children', async t => {
  const f = await fixture(t); const plan = await f.invoke(['image-batches', 'prepare'], { data: batchInput() }); f.state.badBatch = true;
  await assert.rejects(f.invoke(['image-batches', 'submit'], { data: plan }), error => error.code === 'unknown_outcome' && error.details.resumeCommand.includes(batch));
  assert.equal(posts(f, '/runtime/image-batches').length, 1);
});

test('professional prepare persists the original only, admission rereads it and sends exactly three confirmed fields', async t => {
  const f = await fixture(t); const plan = await f.invoke(['developer-media', 'prepare'], { data: intent() });
  assert.equal(plan.preparationRecorded, true); assert.equal(plan.runCreated, false);
  assert.equal(posts(f, prefix + '/admit').length, 0);
  const reply = await f.invoke(['developer-media', 'admit'], { data: plan });
  assert.equal(reply.run.id, run1);
  assert.deepEqual(posts(f, prefix + '/admit')[0], { method: 'POST', path: prefix + '/admit', query: { projectId: project, branchId: branch }, body: { prepareCommandId: command, inputDigest: 'a'.repeat(64), quoteDigest: 'b'.repeat(64) } });
  assert.equal(posts(f, prefix + '/admit').length, 1);
});

test('developer access, disabled role and its independent saved limit cannot be bypassed by generic generation', async t => {
  for (const scenario of ['authority', 'disabled', 'limit']) await t.test(scenario, async child => {
    const f = await fixture(child);
    if (scenario === 'authority') f.state.developer = false;
    if (scenario === 'disabled') f.state.enabled = false;
    if (scenario === 'limit') f.state.limit = 0;
    await assert.rejects(f.invoke(['developer-media', 'prepare'], { data: intent() }));
    assert.equal(posts(f, prefix + '/prepare').length, 0);
  });
});

test('lost preparation is recovered by its original GET and the recovered plan can be explicitly admitted', async t => {
  const f = await fixture(t); f.state.dropPrepare = true;
  await assert.rejects(f.invoke(['developer-media', 'prepare'], { data: intent() }), error => error.code === 'unknown_outcome' && error.details.commandId === command && error.details.runId === run1);
  const original = await f.invoke(['developer-media', 'get', command], scopeOptions);
  assert.equal(original.prepared.runId, run1);
  await f.invoke(['developer-media', 'admit'], { data: original });
  assert.equal(posts(f, prefix + '/prepare').length, 1); assert.equal(posts(f, prefix + '/admit').length, 1);
});

test('changed prepared price/input or revoked authority stops before admission', async t => {
  const f = await fixture(t); const plan = await f.invoke(['developer-media', 'prepare'], { data: intent() });
  const changed = structuredClone(plan); changed.prepared.quoteDigest = 'f'.repeat(64);
  await assert.rejects(f.invoke(['developer-media', 'admit'], { data: changed }), /exact original/);
  f.state.developer = false;
  await assert.rejects(f.invoke(['developer-media', 'admit'], { data: plan }), error => error.status === 403);
  assert.equal(posts(f, prefix + '/admit').length, 0);
});

test('lost admission exposes the original Run without a replacement POST', async t => {
  const f = await fixture(t); const plan = await f.invoke(['developer-media', 'prepare'], { data: intent() }); f.state.dropAdmit = true;
  await assert.rejects(f.invoke(['developer-media', 'admit'], { data: plan }), error => error.code === 'unknown_outcome' && error.details.runId === run1);
  const read = await f.invoke(['developer-media', 'run', run1], scopeOptions);
  assert.equal(read.run.id, run1); assert.equal(read.complete, false);
  assert.equal(posts(f, prefix + '/admit').length, 1);
});

test('missing professional state or a wrong target in the admission acknowledgement remains uncertain', async t => {
  for (const scenario of ['state', 'target']) await t.test(scenario, async child => {
    const f = await fixture(child); const plan = await f.invoke(['developer-media', 'prepare'], { data: intent() });
    if (scenario === 'state') f.state.badRunMissingState = true; else f.state.badRunTarget = true;
    await assert.rejects(f.invoke(['developer-media', 'admit'], { data: plan }), error => error.code === 'unknown_outcome' && error.details.runId === run1);
    assert.equal(posts(f, prefix + '/admit').length, 1);
  });
});

test('actual retained file metadata is bound to the original Take, asset and Run', async t => {
  const f = await fixture(t); const plan = await f.invoke(['developer-media', 'prepare'], { data: intent() });
  await f.invoke(['developer-media', 'admit'], { data: plan });
  f.state.run.state = 'succeeded'; f.state.run.result.artifactRefs = [`take:${take}`];
  f.state.files = [{ assetId: asset, takeId: take, mimeType: 'image/png', sha256: 'a'.repeat(64), size: 1024, width: 32, height: 32, durationMs: 0, url: `/api/v1/assets/${asset}/file` }];
  assert.equal((await f.invoke(['developer-media', 'run', run1], scopeOptions)).complete, true);
  f.state.files[0].url = 'https://untrusted.example/file';
  await assert.rejects(f.invoke(['developer-media', 'run', run1], scopeOptions), error => error.code === 'invalid_response');
});

test('professional dry-run preparation and admission do not persist or dispatch', async t => {
  const f = await fixture(t);
  assert.equal((await f.invoke(['developer-media', 'prepare'], { data: intent(), 'dry-run': true })).preparationRecorded, false);
  assert.equal(posts(f, prefix + '/prepare').length, 0);
  const plan = await f.invoke(['developer-media', 'prepare'], { data: intent() });
  assert.equal((await f.invoke(['developer-media', 'admit'], { data: plan, 'dry-run': true })).dryRun, true);
  assert.equal(posts(f, prefix + '/admit').length, 0);
});
