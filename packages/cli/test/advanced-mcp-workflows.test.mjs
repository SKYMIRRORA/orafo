import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdtemp, readFile, readdir, rm, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { PassThrough, Writable } from 'node:stream';
import test from 'node:test';
import { createClient } from '../src/client.mjs';
import { serveMcp } from '../src/mcp.mjs';
import { mediaRequestDigest } from '../src/media-workflows.mjs';

const ids = Array.from({ length: 10 }, (_, i) => `20000000-0000-4000-8000-${String(i + 1).padStart(12, '0')}`);
const [project, branch, target, batchId, runId, secondRunId, commandId, assetId, takeId, uploadId] = ids;
const scope = { project, branch };
const prefix = '/runtime/developer-agent-media/v1';
const sha = value => createHash('sha256').update(value).digest('hex');
const batch = () => ({ schemaVersion: 1, batchId, projectId: project, branchId: branch, targetObjectId: target, items: [runId, secondRunId].map(id => ({ id, projectId: project, branchId: branch, targetObjectId: target, modality: 'image', mode: 'delegate', budget: { maxSteps: 1, maxImages: 1 }, goal: 'An original rain-lit street', size: '1024x1024' })) });
const intent = () => ({ schemaVersion: 1, kind: 'agent_media/v1', commandId, runId, personaId: 'art', projectId: project, branchId: branch, targetObjectId: target, expectedRevision: 7, modality: 'image', goal: 'Draw an original character.', size: '1024x1024' });

function preparation(body) {
  return { schemaVersion: 1, kind: 'agent_media/v1', commandId: body.commandId, runId: body.runId, personaId: body.personaId, inputDigest: 'a'.repeat(64), quoteDigest: 'b'.repeat(64), sourceDigest: 'c'.repeat(64), configurationId: 'd'.repeat(64), definitionRef: { kind: 'definition', id: 'art', revision: 1, digest: 'e'.repeat(64) }, model: 'image-01', quote: { version: 'api-cost-2026-10-19', sku: 'image.01', model: 'image-01', credits: 25 }, request: { id: body.runId, sessionId: body.commandId, projectId: body.projectId, branchId: body.branchId, targetObjectId: body.targetObjectId, modality: body.modality, mode: 'delegate', goal: `Frozen professional role and source\n${body.goal}`, size: body.size, budget: { maxSteps: 1, maxImages: 1, maxAudio: 0, maxVideos: 0, maxOutputTokens: 1, maxDurationSeconds: 60 } }, recordedAt: '2026-10-26T00:00:00Z' };
}

// The SDK uses its real HTTP transport. Unexpected generic Run/adoption routes
// fail rather than accepting a shortcut around either domain admission chain.
async function platform(t) {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-advanced-mcp-'));
  const calls = [], serverErrors = [];
  const state = { price: 25, developer: true, held: [] };
  const server = createServer(async (request, response) => {
    try {
      const chunks = []; for await (const chunk of request) chunks.push(chunk);
      const bytes = Buffer.concat(chunks), url = new URL(request.url, 'http://127.0.0.1');
      const path = url.pathname.replace(/^\/api\/v1/, '');
      const body = request.headers['content-type']?.startsWith('application/json') && bytes.length ? JSON.parse(bytes) : undefined;
      const call = { method: request.method, path, query: Object.fromEntries(url.searchParams), body, bytes, headers: request.headers };
      calls.push(call);
      assert.equal(request.headers.authorization, 'Bearer fixture-mcp-token');
      const send = (value, status = 200) => { response.writeHead(status, { 'content-type': 'application/json' }); response.end(JSON.stringify(value)); };
      if (path.startsWith(prefix) && !state.developer) return send({ error: { code: 'DEVELOPER_REQUIRED', message: 'Current developer permission is required.' } }, 403);
      if (path === `/projects/${project}`) return send({ project: { id: project, branchId: branch }, entities: [{ id: target, revision: 7 }] });
      if (path === '/runtime/capabilities') return send({ capabilities: [{ id: 'image.generate', modality: 'image', available: true, model: 'image-01' }] });
      if (path === '/billing/quote') {
        assert.equal(body.items.length, 1); assert.equal(body.items[0].model, 'image-01');
        const count = body.items[0].calls;
        return send({ version: 'api-cost-2026-10-19', credits: count * state.price, estimate: false, lines: [{ sku: 'image.01', model: 'image-01', calls: count, perCall: state.price, credits: count * state.price }] });
      }
      if (path === '/runtime/image-batches' && request.method === 'POST') {
        if (body.expectedQuote.credits !== body.items.length * state.price) return send({ error: { code: 'IMAGE_BATCH_QUOTE_CONFLICT', message: 'The original expected quote is stale.' } }, 409);
        state.batch = { schemaVersion: 1, batchId: body.batchId, requestDigest: mediaRequestDigest(body), state: 'accepted', request: body, quote: body.expectedQuote, children: body.items.map((item, ordinal) => ({ ordinal, runId: item.id, operationId: `${item.id}-step-0001` })) };
        if (state.holdBatch) { state.held.push(response); state.batchAccepted?.(); return; }
        if (state.dropBatch) { request.socket.destroy(); return; }
        return send(state.batch, 202);
      }
      if (path === `/runtime/image-batches/${batchId}`) {
        assert.deepEqual(call.query, { projectId: project, branchId: branch });
        return state.batch ? send(state.batch) : send({ error: { code: 'NOT_FOUND', message: 'Read the original identity.' } }, 404);
      }
      if (path === `${prefix}/policy`) return send({ personaId: 'art', enabled: true, limits: { maxImages: 1, maxSpeechCharacters: 0, maxVideoSeconds: 0, maxDurationSeconds: 60 }, capabilities: [{ modality: 'image', enabled: true, configured: true, model: 'image-01', operationId: 'drama.media.image.create', parameters: {} }] });
      if (path === `${prefix}/prepare` && request.method === 'POST') {
        state.prepared = preparation(body);
        if (state.dropPrepare) { request.socket.destroy(); return; }
        return send(state.prepared, 201);
      }
      if (path === `${prefix}/prepares/${commandId}`) {
        assert.deepEqual(call.query, { projectId: project, branchId: branch });
        return state.prepared ? send(state.prepared) : send({ error: { code: 'NOT_FOUND', message: 'Original preparation not found.' } }, 404);
      }
      if (path === `${prefix}/admit` && request.method === 'POST') {
        assert.deepEqual(call.query, { projectId: project, branchId: branch });
        assert.deepEqual(body, { prepareCommandId: commandId, inputDigest: state.prepared.inputDigest, quoteDigest: state.prepared.quoteDigest });
        state.run = { id: runId, state: 'queued', scope: { projectId: project, branchId: branch, objectIds: [target] }, agentMedia: { kind: 'agent_media/v1', prepareCommandId: commandId, inputDigest: state.prepared.inputDigest, quoteDigest: state.prepared.quoteDigest }, result: { artifactRefs: [] } };
        if (state.dropAdmit) { request.socket.destroy(); return; }
        return send({ run: state.run }, 202);
      }
      if (path === `${prefix}/runs/${runId}`) return send({ run: state.run, files: state.files ?? [], retrievalAvailable: false });
      if (path === '/uploads' && request.method === 'POST') {
        state.upload = { ...body, state: 'uploading', chunkSize: 8388608, receivedBytes: 0, parts: [] };
        return send(state.upload, 201);
      }
      if (path === `/uploads/${uploadId}/parts/0` && request.method === 'PUT') {
        assert.equal(bytes.length, state.upload.size); assert.equal(sha(bytes), state.upload.sha256);
        assert.equal(call.query.sha256, sha(bytes)); assert.equal(request.headers['content-type'], 'application/octet-stream');
        state.upload.parts = [{ part: 0, size: bytes.length, sha256: sha(bytes) }]; state.upload.receivedBytes = bytes.length;
        return send(state.upload);
      }
      if (path === `/uploads/${uploadId}/complete` && request.method === 'POST') {
        assert.equal(bytes.length, 0);
        state.upload = { ...state.upload, state: 'completed', result: { asset: { id: assetId, projectId: project, sha256: state.upload.sha256, size: state.upload.size }, take: { id: takeId, assetId, entityId: target, projectId: project, branchId: branch, selected: false } } };
        return send(state.upload);
      }
      if (path === `/projects/${project}/export`) {
        assert.equal(request.method, 'GET'); assert.deepEqual(call.query, { format: 'zip', branchId: branch });
        response.writeHead(200, { 'content-type': 'application/zip' }); response.end(Buffer.from('PK\x03\x04fixture-project-archive')); return;
      }
      assert.fail(`Unexpected platform route ${request.method} ${path}`);
    } catch (error) {
      serverErrors.push(error);
      if (!response.headersSent) { response.writeHead(500, { 'content-type': 'application/json' }); response.end(JSON.stringify({ error: { code: 'FIXTURE_FAILURE', message: error.message } })); }
      else response.destroy();
    }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(async () => {
    state.held.forEach(response => response.destroy()); server.closeAllConnections();
    await new Promise(resolve => server.close(resolve));
    await rm(directory, { force: true, recursive: true });
    assert.deepEqual(serverErrors, [], 'Real HTTP fixture assertions must pass.');
    assert.equal(calls.some(call => call.path === '/runtime/runs' || call.path.includes('/commands') || call.path.endsWith('/cancel')), false, 'No generic Run, adoption, or implicit platform cancellation is allowed.');
  });
  return { directory, state, calls, client: createClient({ baseUrl: `http://127.0.0.1:${server.address().port}`, token: 'fixture-mcp-token', timeoutMs: 5000 }) };
}

const initialize = { jsonrpc: '2.0', id: 1, method: 'initialize', params: { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'advanced-contract-test', version: '1' } } };
const rpc = (id, method, params) => ({ jsonrpc: '2.0', id, method, ...(params === undefined ? {} : { params }) });
async function session(t, client) {
  const input = new PassThrough(), replies = [], waiters = new Map();
  const output = new Writable({ write(chunk, _encoding, done) {
    const reply = JSON.parse(chunk.toString()); replies.push(reply);
    const waiting = waiters.get(reply.id); if (waiting) { clearTimeout(waiting.timer); waiters.delete(reply.id); waiting.resolve(reply); }
    done();
  } });
  const completion = serveMcp({ client, input, output });
  const notify = message => input.write(JSON.stringify(message) + '\n');
  const response = id => {
    const existing = replies.find(reply => reply.id === id); if (existing) return Promise.resolve(existing);
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => { waiters.delete(id); reject(new Error(`MCP response ${id} did not arrive.`)); }, 7000);
      waiters.set(id, { resolve, timer });
    });
  };
  const send = message => { const pending = response(message.id); notify(message); return pending; };
  let sequence = 1;
  const tool = (name, args) => send(rpc(++sequence, 'tools/call', { name, arguments: args }));
  const workflow = (command, options = {}, writing = false, args = []) => tool(writing ? 'orafo_workflow_write' : 'orafo_workflow_read', { command, options, arguments: args });
  t.after(async () => { input.end(); await completion; for (const waiting of waiters.values()) clearTimeout(waiting.timer); });
  await send(initialize); notify({ jsonrpc: '2.0', method: 'notifications/initialized' });
  return { send, notify, response, replies, tool, workflow };
}

const data = reply => { assert.equal(reply.error, undefined); assert.notEqual(reply.result?.isError, true, JSON.stringify(reply)); return reply.result.structuredContent; };
const error = (reply, code) => { assert.equal(reply.error, undefined); assert.equal(reply.result?.isError, true); assert.equal(reply.result.structuredContent.code, code, JSON.stringify(reply)); return reply.result.structuredContent; };
const posts = (f, path) => f.calls.filter(call => call.method === 'POST' && call.path === path);

test('actual stdio MCP prepares, explicitly submits, and reads the original multi-image batch through formal HTTP contracts', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  const plan = data(await mcp.workflow('image-batches prepare', { data: batch() }));
  assert.equal(plan.kind, 'orafo-image-batch-plan'); assert.equal(plan.request.expectedQuote.credits, 50);
  assert.equal(posts(f, '/runtime/image-batches').length, 0);
  const accepted = data(await mcp.workflow('image-batches submit', { data: plan }, true));
  assert.equal(accepted.admitted, true); assert.equal(accepted.providerDispatchConfirmed, false);
  assert.deepEqual(posts(f, '/runtime/image-batches').map(call => call.body), [plan.request]);
  const original = data(await mcp.workflow('image-batches get', scope, false, [batchId]));
  assert.deepEqual(original.children.map(child => child.runId), [runId, secondRunId]);
  assert.equal(original.requestDigest, plan.requestDigest);
  assert.equal(posts(f, '/runtime/image-batches').length, 1);
});

test('stdio MCP preserves an exact prepared quote when admission rejects a changed actual price', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  const plan = data(await mcp.workflow('image-batches prepare', { data: batch() }));
  const quotes = posts(f, '/billing/quote').length; f.state.price = 30;
  error(await mcp.workflow('image-batches submit', { data: plan }, true), 'IMAGE_BATCH_QUOTE_CONFLICT');
  assert.equal(posts(f, '/billing/quote').length, quotes, 'Submission cannot silently reprice approval.');
  assert.equal(posts(f, '/runtime/image-batches')[0].body.expectedQuote.credits, 50);
  assert.equal(f.state.batch, undefined);
});

test('stdio MCP freezes sequential-v1 with the approved total and recovers the same batch after a lost submit acknowledgement', async t => {
  const f = await platform(t), mcp = await session(t, f.client), input = { ...batch(), executionPolicy: 'sequential-v1' };
  const plan = data(await mcp.workflow('image-batches prepare', { data: input }));
  assert.equal(plan.request.executionPolicy, 'sequential-v1');
  assert.equal(plan.request.expectedQuote.credits, 50);
  assert.equal(posts(f, '/runtime/image-batches').length, 0);
  f.state.dropBatch = true;
  error(await mcp.workflow('image-batches submit', { data: plan }, true), 'unknown_outcome');
  const original = data(await mcp.workflow('image-batches get', scope, false, [batchId]));
  assert.equal(original.request.executionPolicy, 'sequential-v1');
  assert.equal(original.requestDigest, plan.requestDigest);
  assert.deepEqual(original.children.map(child => child.runId), [runId, secondRunId]);
  assert.deepEqual(posts(f, '/runtime/image-batches').map(call => call.body), [plan.request]);
});

test('stdio MCP rejects unknown/null scheduling policies without any provider or runtime write', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  for (const executionPolicy of [null, 'parallel-v2', 'sequential-v1 ', true]) {
    error(await mcp.workflow('image-batches prepare', { data: { ...batch(), executionPolicy } }), 'invalid_argument');
  }
  assert.equal(posts(f, '/runtime/image-batches').length, 0);
});

test('stdio MCP recovers lost professional preparation through its original command ID before exact admission and original Run/file reads', async t => {
  const f = await platform(t), mcp = await session(t, f.client); f.state.dropPrepare = true;
  const unknown = error(await mcp.workflow('developer-media prepare', { data: intent() }, true), 'unknown_outcome');
  assert.equal(unknown.exitCode, 3); assert.equal(unknown.details.commandId, commandId); assert.equal(unknown.details.runId, runId);
  const plan = data(await mcp.workflow('developer-media get', scope, false, [commandId]));
  assert.equal(plan.preparationRecorded, true); assert.equal(plan.runCreated, false);
  assert.equal(plan.prepared.request.goal, `Frozen professional role and source\n${intent().goal}`);
  assert.equal(posts(f, `${prefix}/prepare`).length, 1); assert.equal(posts(f, `${prefix}/admit`).length, 0);
  const admitted = data(await mcp.workflow('developer-media admit', { data: plan }, true));
  assert.equal(admitted.run.id, runId); assert.equal(admitted.run.state, 'queued');
  f.state.run.state = 'succeeded'; f.state.run.result.artifactRefs = [`take:${takeId}`];
  f.state.files = [{ assetId, takeId, mimeType: 'image/png', sha256: 'f'.repeat(64), size: 32, url: `/api/v1/assets/${assetId}/file` }];
  const finished = data(await mcp.workflow('developer-media run', scope, false, [runId]));
  assert.equal(finished.complete, true); assert.equal(finished.candidateAdopted, false); assert.equal(finished.files[0].takeId, takeId);
  assert.equal(posts(f, `${prefix}/admit`).length, 1); assert.equal(posts(f, `${prefix}/prepare`).length, 1);
});

test('professional preparation remains a developer-gated write and invalid formal request bodies fail before HTTP', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  error(await mcp.workflow('developer-media prepare', { data: intent() }), 'workflow_mode_mismatch');
  assert.equal(f.calls.length, 0);
  const rejected = error(await mcp.workflow('developer-media prepare', { data: { ...intent(), schemaVersion: 2 } }, true), 'contract_violation');
  assert.equal(rejected.details.location, 'request body');
  assert.ok(rejected.details.issues.some(issue => issue.path === '/schemaVersion' && issue.keyword === 'const'));
  assert.equal(f.calls.length, 0, 'Formal Ajv refusal precedes policy or preparation requests.');
  f.state.developer = false;
  error(await mcp.workflow('developer-media prepare', { data: intent() }, true), 'DEVELOPER_REQUIRED');
  assert.equal(posts(f, `${prefix}/prepare`).length, 0);
});

test('stdio MCP requires caller batch, every child, and both professional IDs before HTTP', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  const inputs = [
    ['image-batches submit', { data: { request: { batchId, items: [{ id: runId }, { id: 'not-a-uuid' }] } } }],
    ['image-batches submit', { data: { request: { items: [{ id: runId }, { id: secondRunId }] } } }],
    ['image-batches submit', { data: { request: { batchId, items: [] } } }],
    ['developer-media prepare', { data: { ...intent(), commandId: undefined } }],
    ['developer-media prepare', { data: { ...intent(), runId: 'not-a-uuid' } }],
    ['developer-media admit', { data: { prepared: { commandId } } }],
    ['uploads upload', { ...scope, kind: 'image', 'content-type': 'image/png', 'source-file': 'must-never-be-read.png' }],
  ];
  for (const [command, options] of inputs) error(await mcp.workflow(command, options, true), 'stable_identity_required');
  assert.equal(f.calls.length, 0);
});

test('workflow MCP refuses tool-supplied local intent paths, authentication, and transport overrides before HTTP', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  for (const key of ['intent-dir', 'base-url', 'session-file', 'token', 'api-token', 'allow-insecure-http']) {
    error(await mcp.workflow('image-batches prepare', { data: batch(), [key]: key === 'allow-insecure-http' ? true : 'never-use-tool-credentials' }), 'invalid_argument');
  }
  for (const data of ['@private-file.json', '-']) error(await mcp.workflow('image-batches prepare', { data }), 'invalid_argument');
  assert.equal(f.calls.length, 0);
});

test('MCP discovery and actual source upload/export enforce file effects as writes, including local-only dry runs', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  const commands = data(await mcp.tool('orafo_workflows', { limit: 200 })).commands;
  for (const [command, effects] of [['uploads upload', ['local-file-read', 'platform-upload']], ['exports project', ['local-file-write']], ['assets download', ['local-file-write']]]) {
    const entry = commands.find(item => item.command === command); assert.equal(entry?.tool, 'orafo_workflow_write'); assert.deepEqual(entry.effects, effects);
  }
  const source = join(f.directory, 'source.png'), destination = join(f.directory, 'project.zip');
  const bytes = Buffer.from('private fixture source bytes'); await writeFile(source, bytes);
  const uploadOptions = { ...scope, 'upload-id': uploadId, entity: target, kind: 'image', 'content-type': 'image/png', 'source-file': source };
  error(await mcp.workflow('uploads upload', uploadOptions), 'workflow_mode_mismatch');
  error(await mcp.workflow('exports project', { ...scope, format: 'zip', output: destination }), 'workflow_mode_mismatch');
  const preview = data(await mcp.workflow('uploads upload', { ...uploadOptions, 'dry-run': true }, true));
  assert.equal(preview.dryRun, true); assert.equal(preview.input.sha256, sha(bytes)); assert.equal(preview.input.size, bytes.length);
  assert.equal(f.calls.length, 0);
  const uploaded = data(await mcp.workflow('uploads upload', uploadOptions, true));
  assert.equal(uploaded.state, 'completed'); assert.equal(uploaded.result.take.selected, false);
  assert.equal(posts(f, '/uploads').length, 1); assert.equal(posts(f, `/uploads/${uploadId}/complete`).length, 1);
  const saved = data(await mcp.workflow('exports project', { ...scope, format: 'zip', output: destination }, true));
  assert.equal(saved.file, destination); assert.equal(saved.snapshot, 'current-at-download');
  assert.deepEqual(await readFile(destination), Buffer.from('PK\x03\x04fixture-project-archive'));
  assert.deepEqual((await readdir(f.directory)).sort(), ['project.zip', 'source.png']);
});

test('a lost batch admission is unknown with original IDs and recovery only reads that original batch', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  const plan = data(await mcp.workflow('image-batches prepare', { data: batch() })); f.state.dropBatch = true;
  const unknown = error(await mcp.workflow('image-batches submit', { data: plan }, true), 'unknown_outcome');
  assert.equal(unknown.exitCode, 3); assert.equal(unknown.details.batchId, batchId); assert.deepEqual(unknown.details.runIds, [runId, secondRunId]);
  const original = data(await mcp.workflow('image-batches get', scope, false, [batchId]));
  assert.equal(original.batchId, batchId); assert.deepEqual(original.children.map(item => item.runId), [runId, secondRunId]);
  assert.equal(posts(f, '/runtime/image-batches').length, 1);
});

test('lost professional admission reports the same frozen command/Run and recovery reads without repeating admission', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  const plan = data(await mcp.workflow('developer-media prepare', { data: intent() }, true)); f.state.dropAdmit = true;
  const unknown = error(await mcp.workflow('developer-media admit', { data: plan }, true), 'unknown_outcome');
  assert.equal(unknown.exitCode, 3); assert.equal(unknown.details.commandId, commandId); assert.equal(unknown.details.runId, runId);
  const original = data(await mcp.workflow('developer-media run', scope, false, [runId]));
  assert.equal(original.run.id, runId); assert.equal(original.run.agentMedia.prepareCommandId, commandId);
  assert.equal(original.complete, false); assert.deepEqual(original.files, []);
  assert.equal(posts(f, `${prefix}/prepare`).length, 1); assert.equal(posts(f, `${prefix}/admit`).length, 1);
});

test('public MCP dry runs compute no fake batch quote and do not persist professional preparation or admission', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  const preview = data(await mcp.workflow('image-batches prepare', { data: batch(), 'dry-run': true }));
  assert.equal(preview.ready, false); assert.equal(preview.quote.status, 'not-requested');
  assert.equal(posts(f, '/billing/quote').length, 0); assert.equal(posts(f, '/runtime/image-batches').length, 0);
  const professional = data(await mcp.workflow('developer-media prepare', { data: intent(), 'dry-run': true }, true));
  assert.equal(professional.preparationRecorded, false); assert.equal(professional.runCreated, false);
  assert.equal(posts(f, `${prefix}/prepare`).length, 0);
  const plan = data(await mcp.workflow('developer-media prepare', { data: intent() }, true));
  const admission = data(await mcp.workflow('developer-media admit', { data: plan, 'dry-run': true }, true));
  assert.equal(admission.dryRun, true); assert.equal(admission.request.body.prepareCommandId, commandId);
  assert.equal(posts(f, `${prefix}/admit`).length, 0);
});

test('MCP cancellation after server admission stops waiting and retains the original batch/child IDs without platform cancellation', async t => {
  const f = await platform(t), mcp = await session(t, f.client);
  const plan = data(await mcp.workflow('image-batches prepare', { data: batch() }));
  const accepted = new Promise(resolve => { f.state.batchAccepted = resolve; }); f.state.holdBatch = true;
  mcp.notify(rpc(900, 'tools/call', { name: 'orafo_workflow_write', arguments: { command: 'image-batches submit', options: { data: plan } } }));
  await accepted;
  mcp.notify({ jsonrpc: '2.0', method: 'notifications/cancelled', params: { requestId: 900, reason: 'Stop waiting, preserve original admission.' } });
  assert.deepEqual((await mcp.send(rpc(901, 'ping'))).result, {});
  const original = data(await mcp.workflow('image-batches get', scope, false, [batchId]));
  assert.equal(original.batchId, batchId); assert.deepEqual(original.children.map(item => item.runId), [runId, secondRunId]);
  assert.equal(posts(f, '/runtime/image-batches').length, 1);
  assert.equal(mcp.replies.some(reply => reply.id === 900), false, 'MCP cancellation has no tool response or retry.');
});
