import test from 'node:test';
import assert from 'node:assert/strict';
import { PassThrough, Readable, Writable } from 'node:stream';
import { serveMcp } from '../src/mcp.mjs';
import { CliError, createClient } from '../src/client.mjs';
import { findOperation, operations } from '../src/catalog.mjs';
import { mkdtemp, writeFile, readFile, rm, readdir } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const init = { jsonrpc: '2.0', id: 1, method: 'initialize', params: { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'test', version: '1' } } };
const rpc = (id, method, params) => ({ jsonrpc: '2.0', id, method, ...(params ? { params } : {}) });
const call = (id, name, args = {}) => rpc(id, 'tools/call', { name, arguments: args });
const initialized = { jsonrpc: '2.0', method: 'notifications/initialized' };

async function exchange(messages, client = { request: async () => ({ ok: true }) }) {
  const input = Readable.from(messages.flatMap(value => value === init ? [JSON.stringify(value) + '\n', JSON.stringify(initialized) + '\n'] : [`${typeof value === 'string' ? value : JSON.stringify(value)}\n`]));
  let written = '';
  const output = new Writable({ write(chunk, _encoding, done) { written += chunk.toString(); done(); } });
  await serveMcp({ client, input, output });
  return { replies: written.trim().split('\n').filter(Boolean).map(line => JSON.parse(line)), written };
}

// Keep stdin open while local file inspection and HTTP complete. Closing it
// earlier deliberately aborts pending MCP calls, as required by the lifecycle.
async function session(client, action) {
  const input = new PassThrough();
  const waiting = new Map();
  const output = new Writable({ write(chunk, _encoding, done) {
    const reply = JSON.parse(chunk.toString());
    const resolve = waiting.get(reply.id);
    waiting.delete(reply.id);
    resolve?.(reply);
    done();
  } });
  const serving = serveMcp({ client, input, output });
  const send = message => new Promise(resolve => { waiting.set(message.id, resolve); input.write(JSON.stringify(message) + '\n'); });
  try {
    await send(init);
    input.write(JSON.stringify(initialized) + '\n');
    return await action(send);
  } finally { input.end(); await serving; }
}

test('MCP validates and streams multipart files and raw upload chunks through the shared client', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-mcp-upload-'));
  const file = join(directory, 'source=file.bin');
  const bytes = Buffer.from([0, 255, 65, 10]);
  await writeFile(file, bytes);
  const requests = [];
  const client = createClient({ token: 'account-secret', fetchImpl: async (url, options) => {
    requests.push({ url: String(url), options });
    return new Response('{"accepted":true}', { status: 201, headers: { 'content-type': 'application/json' } });
  } });
  const id = 'd8f131b8-b1af-4c39-bb8e-73670916d442';
  try {
    await session(client, async send => {
      const multipart = await send(call(2, 'orafo_call', { operationId: 'post.projects.import', files: [`file=@${file}`], form: ['name=测试项目'] }));
      assert.equal(multipart.result.isError, undefined);
      assert.ok(requests[0].options.body instanceof FormData);
      assert.equal(requests[0].options.body.get('name'), '测试项目');
      assert.deepEqual(Buffer.from(await requests[0].options.body.get('file').arrayBuffer()), bytes);
      const raw = { operationId: 'put.uploads.by-uploadID.parts.by-part', pathParameters: { uploadID: id, part: '0' }, query: { sha256: 'a'.repeat(64) }, bodyFile: file, contentType: 'application/octet-stream' };
      const upload = await send(call(3, 'orafo_call', raw));
      assert.equal(upload.result.isError, undefined);
      assert.deepEqual(Buffer.from(await requests[1].options.body.arrayBuffer()), bytes);
      const preview = await send(call(4, 'orafo_call', { ...raw, dryRun: true }));
      assert.equal(preview.result.structuredContent.dryRun, true);
      assert.equal(preview.result.structuredContent.request.bodySummary.bytes, bytes.length);
      assert.equal(requests.length, 2);
      for (const bad of [{ ...raw, body: {} }, { ...raw, bodyFile: directory }, { ...raw, form: ['name=x'] }, { ...raw, headers: { 'X-Trace': 'a', 'x-trace': 'b' } }]) {
        const reply = await send(call(5, 'orafo_call', bad));
        assert.equal(reply.result.isError, true);
      }
      assert.equal(requests.length, 2);
    });
  } finally { await rm(directory, { recursive: true, force: true }); }
});

test('MCP downloads stream into new local files and dry-run never dispatches or writes a file', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-mcp-download-'));
  const output = join(directory, 'result.bin');
  const bytes = Buffer.from([137, 80, 78, 71, 0, 255]);
  let requests = 0;
  const client = createClient({ fetchImpl: async () => { requests++; return new Response(bytes, { headers: { 'content-type': 'image/png' } }); } });
  const args = { operationId: 'get.assets.by-assetID.file', pathParameters: { assetID: 'd8f131b8-b1af-4c39-bb8e-73670916d442' }, output };
  try {
    await session(client, async send => {
      const preview = await send(call(2, 'orafo_call', { ...args, dryRun: true }));
      assert.equal(preview.result.structuredContent.dryRun, true);
      assert.deepEqual(await readdir(directory), []);
      assert.equal(requests, 0);
      const missingOutput = await send(call(3, 'orafo_call', { ...args, output: undefined }));
      assert.equal(missingOutput.result.structuredContent.code, 'output_required');
      assert.equal(requests, 0);
      const result = await send(call(4, 'orafo_call', args));
      assert.equal(result.result.structuredContent.bytes, bytes.length);
      assert.deepEqual(await readFile(output), bytes);
      const exists = await send(call(5, 'orafo_call', args));
      assert.equal(exists.result.structuredContent.code, 'EEXIST');
      assert.equal(requests, 1);
      assert.deepEqual(await readdir(directory), ['result.bin']);
    });
  } finally { await rm(directory, { recursive: true, force: true }); }
});

test('MCP filters echoed JSON and multipart passwords in success and error values', async () => {
  const client = createClient({ fetchImpl: async (_url, options) => {
    const password = options.body instanceof FormData ? options.body.get('password') : JSON.parse(options.body).password;
    return new Response(JSON.stringify({ echo: password }), { headers: { 'content-type': 'application/json' } });
  } });
  await session(client, async send => {
    for (const body of [{ body: { password: 'json-private-value' } }, { form: ['password=form-private-value'] }]) {
      const reply = await send(call(2, 'orafo_request', { method: 'POST', path: '/test', ...body }));
      assert.equal(reply.result.structuredContent.echo, '[REDACTED]');
    }
    const invalid = await send(call(3, 'orafo_request', { method: 'POST', path: '/test', form: {} }));
    assert.equal(invalid.result.structuredContent.code, 'invalid_argument');
  });
});

test('MCP JSON control downloads preserve credential filtering and only mutating tools accept output', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-mcp-json-'));
  const output = join(directory, 'control.json');
  let requests = 0;
  const client = createClient({ token: 'private-account-value', fetchImpl: async () => {
    requests++;
    return new Response(JSON.stringify({ echo: 'private-account-value', csrfToken: 'private-csrf', nested: { password: 'private-password' } }), { headers: { 'content-type': 'application/json' } });
  } });
  try {
    await session(client, async send => {
      const refused = await send(call(2, 'orafo_read', { path: '/auth/session', output }));
      assert.equal(refused.result.structuredContent.code, 'invalid_argument');
      assert.equal(requests, 0);
      const result = await send(call(3, 'orafo_call', { operationId: 'get.auth.session', output }));
      assert.equal(result.result.isError, undefined);
      const saved = await readFile(output, 'utf8');
      assert.equal(saved.includes('private-'), false);
      assert.deepEqual(JSON.parse(saved), { echo: '[REDACTED]', csrfToken: '[REDACTED]', nested: { password: '[REDACTED]' } });
      assert.equal(requests, 1);
    });
  } finally { await rm(directory, { recursive: true, force: true }); }
});

test('MCP negotiates stdio lifecycle and declares generation writes', async () => {
  const { replies } = await exchange([rpc(0, 'ping'), init, { jsonrpc: '2.0', method: 'notifications/initialized' }, rpc(2, 'tools/list')]);
  assert.equal(replies.length, 3);
  assert.deepEqual(replies[0].result, {});
  assert.equal(replies[1].result.protocolVersion, '2025-11-25');
  assert.equal(replies[1].result.capabilities.tools.listChanged, false);
  const tools = replies[2].result.tools;
  assert.deepEqual(tools.map(tool => tool.name), ['orafo_operations', 'orafo_operation_schema', 'orafo_read', 'orafo_call', 'orafo_request', 'orafo_schema', 'orafo_workflows', 'orafo_workflow_read', 'orafo_workflow_write']);
  assert.equal(tools[0].annotations.readOnlyHint, true);
  assert.equal(tools[2].annotations.readOnlyHint, true);
  assert.equal(tools[3].annotations.readOnlyHint, false);
  assert.match(tools[4].description, /paid.*generation/);
});

test('MCP exposes catalog schemas without making HTTP requests', async () => {
  const { replies } = await exchange([init, call(2, 'orafo_operations', { search: 'runtime/runs', method: 'POST', limit: 5 })], { request() { assert.fail('catalog discovery called HTTP'); } });
  const operations = replies[1].result.structuredContent.operations;
  assert.ok(operations.length > 0);
  const operation = operations.find(item => item.path === '/api/v1/runtime/runs');
  assert.ok(operation);
  const { replies: schemaReplies } = await exchange([init, call(2, 'orafo_operation_schema', { operationId: operation.operationId })]);
  assert.equal(schemaReplies[1].result.structuredContent.operation.path, operation.path);
  assert.equal(typeof schemaReplies[1].result.structuredContent.schemas, 'object');
  assert.deepEqual(JSON.parse(schemaReplies[1].result.content[0].text), schemaReplies[1].result.structuredContent);
});

test('MCP executes runtime generation through the shared client and preserves original IDs', async () => {
  const body = { id: 'original-run', projectId: 'project', branchId: 'branch', targetObjectId: 'target', goal: 'a scene', modality: 'image', mode: 'delegate', budget: { maxSteps: 1, maxImages: 1 } };
  const calls = [];
  const client = { async request(...args) { calls.push(args); return { id: body.id, state: 'queued' }; } };
  const { replies } = await exchange([init, call(2, 'orafo_request', { method: 'POST', path: '/runtime/runs', body }), call(3, 'orafo_request', { method: 'GET', path: '/runtime/runs/original-run', query: { after: 0, status: ['queued', 'running'] } })], client);
  assert.equal(calls.length, 2);
  assert.equal(calls[0][0], 'POST');
  assert.equal(calls[0][1], '/runtime/runs');
  assert.deepEqual(calls[0][2].body, body);
  assert.ok(calls[0][2].signal instanceof AbortSignal);
  assert.deepEqual(calls[1][2].query.status, ['queued', 'running']);
  assert.equal(replies[1].result.structuredContent.id, 'original-run');
});

test('MCP notifications never invoke write tools or receive replies', async () => {
  const { replies } = await exchange([init, { jsonrpc: '2.0', method: 'tools/call', params: { name: 'orafo_request', arguments: { method: 'DELETE', path: '/projects/id' } } }, { jsonrpc: '2.0', method: 'notifications/cancelled', params: { requestId: 9 } }], { request() { assert.fail('notification executed a request'); } });
  assert.equal(replies.length, 1);
});

test('MCP accepts chunked CRLF framing, negotiates a supported version and ignores responses', async () => {
  const messages = [JSON.stringify({ ...init, params: { ...init.params, protocolVersion: '2099-01-01' } }), JSON.stringify(initialized), JSON.stringify({ jsonrpc: '2.0', id: 9, result: {} }), JSON.stringify(rpc(2, 'ping'))].join('\r\n');
  const input = Readable.from([messages.slice(0, 20), messages.slice(20, 120), messages.slice(120)]);
  let written = '';
  const output = new Writable({ write(chunk, _encoding, done) { written += chunk.toString(); done(); } });
  await serveMcp({ client: { request: async () => ({}) }, input, output });
  const replies = written.trim().split('\n').map(line => JSON.parse(line));
  assert.equal(replies.length, 2);
  assert.equal(replies[0].result.protocolVersion, '2025-11-25');
  assert.deepEqual(replies[1], { jsonrpc: '2.0', id: 2, result: {} });
});

test('MCP reports parse, envelope, lifecycle, method and tool errors separately', async () => {
  const { replies } = await exchange(['{broken', '[]', rpc(0, 'tools/list'), init, rpc(2, 'unknown'), call(3, 'unknown'), rpc(4, 'tools/call', { name: 'orafo_request', arguments: [] }), rpc(null, 'ping'), rpc(5, 'initialize', init.params)]);
  assert.deepEqual(replies.map(reply => reply.error?.code), [-32700, -32600, -32000, undefined, -32601, -32602, -32602, -32600, -32600]);
});

test('MCP validates tool arguments before HTTP and returns actionable tool errors', async () => {
  const { replies } = await exchange([init, call(2, 'orafo_operations', { limit: 201 }), call(3, 'orafo_operation_schema', { operationId: 'missing' }), call(4, 'orafo_request', { method: 'POST', path: '/runtime/runs', query: { invalid: {} } }), call(5, 'orafo_request', { method: 'POST', path: '/runtime/runs', unexpected: true })], { request() { assert.fail('invalid arguments reached HTTP'); } });
  for (const reply of replies.slice(1)) assert.equal(reply.result.isError, true);
  assert.equal(replies[2].result.structuredContent.code, 'operation_not_found');
});

test('MCP preserves unknown write outcomes without retrying and strips credentials', async () => {
  let calls = 0;
  const client = { async request() { calls++; throw new CliError('unknown_outcome', 'Query original operation; Bearer example-secret', { outcome: 'unknown', details: { token: 'example-secret', password: 'password' } }); } };
  const { replies, written } = await exchange([init, call(2, 'orafo_request', { method: 'POST', path: '/runtime/runs', body: { id: 'same' } })], client);
  assert.equal(calls, 1);
  assert.equal(replies[1].result.isError, true);
  assert.equal(replies[1].result.structuredContent.outcome, 'unknown');
  assert.ok(!written.includes('example-secret'));
  const success = await exchange([init, call(2, 'orafo_request', { method: 'GET', path: '/auth/session' })], { request: async () => ({ token: 'credential', nested: { csrfToken: 'csrf-secret' }, ok: true }) });
  assert.ok(!success.written.includes('credential'));
  assert.ok(!success.written.includes('csrf-secret'));
});

test('MCP preserves an edit lease proof needed for later commands while hiding account credentials', async () => {
  const leasePath = '/projects/project/edit-leases/timeline/timeline';
  const client = createClient({ token: 'account-secret', fetchImpl: async () => new Response(JSON.stringify({ proof: { token: 'business-lease-proof', generation: 2 }, token: 'issued-account-token', nested: { arbitrary: 'account-secret', csrfToken: 'csrf-secret' } }), { headers: { 'content-type': 'application/json' } }) });
  const { replies, written } = await exchange([init, call(2, 'orafo_request', { method: 'POST', path: leasePath, body: { token: 'business-lease-proof' } }), call(3, 'orafo_read', { path: '/auth/session' })], client);
  assert.equal(replies.find(reply => reply.id === 2).result.structuredContent.proof.token, 'business-lease-proof');
  assert.equal(replies.find(reply => reply.id === 3).result.structuredContent.proof.token, '[REDACTED]');
  assert.ok(!written.includes('account-secret'));
  assert.ok(!written.includes('issued-account-token'));
  assert.ok(!written.includes('csrf-secret'));
});

test('MCP uses client authentication, rejects host traversal and never exposes auth headers', async () => {
  const requests = [];
  const client = createClient({ token: 'secret-token', fetchImpl: async (url, options) => {
    requests.push({ url, options });
    return new Response(JSON.stringify({ id: 'run', state: 'queued' }), { status: 202, headers: { 'content-type': 'application/json' } });
  } });
  const { replies, written } = await exchange([init, call(2, 'orafo_request', { method: 'POST', path: '/runtime/runs', body: { id: 'run' } }), call(3, 'orafo_request', { method: 'GET', path: '//other.example/steal' }), call(4, 'orafo_request', { method: 'GET', path: '/runtime/../../outside' })], client);
  assert.equal(requests.length, 1);
  assert.equal(requests[0].options.headers.get('authorization'), 'Bearer secret-token');
  assert.equal(requests[0].options.redirect, 'manual');
  assert.equal(replies.find(reply => reply.id === 3).result.isError, true);
  assert.equal(replies.find(reply => reply.id === 4).result.isError, true);
  const readFile = await exchange([init, call(7, 'orafo_read', { path: '/projects/id', output: 'new.json' })], { request() { assert.fail('read-only tool must not write a local file'); } });
  assert.equal(readFile.replies.find(reply => reply.id === 7).result.isError, true);
  assert.ok(!written.includes('secret-token'));
});

test('MCP discovery can page through the full catalog without issuing HTTP', async () => {
  await session({ request() { assert.fail('discovery sent HTTP'); } }, async send => {
    const pages = [];
    let offset = 0;
    for (let id = 2; pages.length < 20; id++) {
      const reply = await send(call(id, 'orafo_operations', { limit: 200, offset }));
      const page = reply.result.structuredContent;
      pages.push(page);
      if (page.nextOffset === null) break;
      assert.equal(page.nextOffset, offset + page.operations.length);
      offset = page.nextOffset;
    }
    assert.equal(pages.at(-1).nextOffset, null);
    assert.equal(pages[0].nextOffset, 200);
    const all = pages.flatMap(page => page.operations);
    assert.equal(new Set(all.map(operation => operation.operationId)).size, pages[0].total);
    assert.equal(pages[0].total, operations.length);
    assert.ok(all.every(operation => typeof operation.schemaStatus === 'string'));
    assert.equal(pages[0].availability, 'offline-catalog-only');
  });
});

test('MCP readonly requests forbid method or body overrides', async () => {
  const calls = [];
  const { replies } = await exchange([init, call(2, 'orafo_read', { path: '/runtime/capabilities', query: { projectId: 'project' } }), call(3, 'orafo_read', { path: '/projects/id', method: 'DELETE' }), call(4, 'orafo_read', { path: '/projects/id', body: {} })], { request: async (...args) => { calls.push(args); return { available: true }; } });
  assert.equal(calls.length, 1);
  assert.equal(calls[0][0], 'GET');
  assert.equal(replies.find(reply => reply.id === 3).result.isError, true);
  assert.equal(replies.find(reply => reply.id === 4).result.isError, true);
});

test('MCP validated calls cover formerly undocumented routes and reject invalid requests before HTTP', async () => {
  const calls = [];
  const inputOperation = findOperation('POST /runtime/runs/{runID}/inputs');
  const body = { messageId: '5de86485-0d42-4dc2-8305-fbef642b77b6', kind: 'cancel', expectedPlanRevision: 1 };
  const args = { operationId: inputOperation.operationId, pathParameters: { runID: '5de86485-0d42-4dc2-8305-fbef642b77b6' }, body };
  const { replies } = await exchange([init, call(2, 'orafo_call', args), call(3, 'orafo_call', { ...args, body: { ...body, kind: 'restart' } }), call(4, 'orafo_call', { operationId: findOperation('GET /billing').operationId }), call(5, 'orafo_call', { operationId: 'missing' }), call(6, 'orafo_call', { operationId: inputOperation.operationId, pathParameters: { runID: {} }, body })], { request: async (...request) => { calls.push(request); return { runId: 'original-run', accepted: true }; } });
  assert.equal(calls.length, 2);
  assert.equal(calls[0][0], 'POST');
  assert.equal(calls[0][1], '/api/v1/runtime/runs/5de86485-0d42-4dc2-8305-fbef642b77b6/inputs');
  assert.deepEqual(calls[0][2].body, body);
  assert.equal(replies.find(reply => reply.id === 3).result.structuredContent.code, 'contract_violation');
  assert.equal(replies.find(reply => reply.id === 4).result.isError, undefined);
  assert.equal(replies.find(reply => reply.id === 5).result.structuredContent.code, 'operation_not_found');
  assert.equal(replies.find(reply => reply.id === 6).result.structuredContent.code, 'invalid_argument');
});

test('MCP requires initialized notification and honors a supported older protocol', async () => {
  const input = Readable.from([JSON.stringify({ ...init, params: { ...init.params, protocolVersion: '2025-06-18' } }), JSON.stringify(rpc(2, 'tools/list')), JSON.stringify(initialized), JSON.stringify(rpc(3, 'tools/list'))].map(value => value + '\n'));
  let written = '';
  const output = new Writable({ write(chunk, _encoding, done) { written += chunk.toString(); done(); } });
  await serveMcp({ client: { request: async () => ({}) }, input, output });
  const replies = written.trim().split('\n').map(line => JSON.parse(line));
  assert.equal(replies[0].result.protocolVersion, '2025-06-18');
  assert.equal(replies[1].error.code, -32000);
  assert.ok(replies[2].result.tools);
});

test('MCP rejects oversized frames and invalid UTF-8 then resumes at the next complete frame', async () => {
  const tail = JSON.stringify(rpc(4, 'ping'));
  const input = Readable.from([Buffer.from(' '.repeat(300)), Buffer.from(tail + '\n'), Buffer.from([0xff, 10]), Buffer.from(JSON.stringify(rpc(5, 'ping')) + '\r\n')]);
  let written = '';
  const output = new Writable({ write(chunk, _encoding, done) { written += chunk.toString(); done(); } });
  await serveMcp({ client: { request() { assert.fail('invalid frames executed HTTP'); } }, input, output, maxMessageBytes: 256 });
  const replies = written.trim().split('\n').map(line => JSON.parse(line));
  assert.deepEqual(replies.map(reply => reply.error?.code), [-32600, -32700, undefined]);
  assert.equal(replies[2].id, 5);
});

test('MCP preserves Chinese prompts when UTF-8 characters are split between input chunks', async () => {
  const body = { id: 'same-run', goal: '月光下的江南庭院' };
  const bytes = Buffer.from([init, initialized, call(2, 'orafo_request', { method: 'POST', path: '/runtime/runs', body })].map(value => JSON.stringify(value)).join('\n') + '\n');
  const input = Readable.from(Array.from(bytes, byte => Buffer.from([byte])));
  const output = new Writable({ write(_chunk, _encoding, done) { done(); } });
  let received;
  await serveMcp({ client: { request: async (_method, _path, options) => { received = options.body; return { id: body.id }; } }, input, output });
  assert.deepEqual(received, body);
});

test('MCP rejects unsafe, non-finite and overly nested JSON arguments before HTTP', async () => {
  let deep = {};
  for (let i = 0; i < 102; i++) deep = { nested: deep };
  const overflow = JSON.stringify(call(4, 'orafo_request', { method: 'POST', path: '/runtime/runs', body: { number: 'OVERFLOW' } })).replace('"OVERFLOW"', '1e999');
  const { replies } = await exchange([init, call(2, 'orafo_request', { method: 'POST', path: '/runtime/runs', body: { revision: 9_007_199_254_740_992 } }), call(3, 'orafo_request', { method: 'POST', path: '/runtime/runs', body: deep }), overflow], { request() { assert.fail('unsafe arguments reached HTTP'); } });
  assert.equal(replies.find(reply => reply.id === 2).result.structuredContent.code, 'unsafe_number');
  assert.equal(replies.find(reply => reply.id === 3).result.structuredContent.code, 'json_too_deep');
  assert.equal(replies.find(reply => reply.id === 4).result.structuredContent.code, 'unsafe_number');
});

function liveExchange(client, options = {}) {
  const input = new PassThrough();
  const replies = [];
  const waiters = new Map();
  const output = new Writable({ write(chunk, _encoding, done) {
    const reply = JSON.parse(chunk.toString());
    replies.push(reply);
    waiters.get(reply.id)?.(reply);
    waiters.delete(reply.id);
    done();
  } });
  const completion = serveMcp({ client, input, output, ...options });
  const send = request => input.write(JSON.stringify(request) + '\n');
  const reply = id => replies.find(item => item.id === id) ? Promise.resolve(replies.find(item => item.id === id)) : new Promise(resolve => waiters.set(id, resolve));
  return { input, output, replies, completion, send, reply };
}

test('MCP can ping and cancel a blocked write without sending a platform cancel or an RPC cancellation reply', { timeout: 2_000 }, async () => {
  let started;
  const start = new Promise(resolve => { started = resolve; });
  let calls = 0;
  let aborted = false;
  const live = liveExchange({ request: async (_method, _path, { signal }) => {
    calls++;
    started();
    await new Promise((resolve, reject) => signal.addEventListener('abort', () => { aborted = true; reject(new CliError('unknown_outcome', 'Query the original run.', { outcome: 'unknown', details: { runId: 'same' } })); }, { once: true }));
  } });
  live.send(init);
  await live.reply(1);
  live.send(initialized);
  live.send(call(2, 'orafo_request', { method: 'POST', path: '/runtime/runs', body: { id: 'same' } }));
  await start;
  live.send(rpc(3, 'ping'));
  assert.deepEqual((await live.reply(3)).result, {});
  live.send({ jsonrpc: '2.0', method: 'notifications/cancelled', params: { requestId: 2, reason: 'stop waiting' } });
  live.send(rpc(4, 'ping'));
  await live.reply(4);
  assert.equal(aborted, true);
  assert.equal(calls, 1);
  assert.equal(live.replies.some(reply => reply.id === 2), false);
  live.input.end();
  await live.completion;
});

test('MCP bounds in-flight calls and rejects duplicate IDs before sending additional HTTP', { timeout: 2_000 }, async () => {
  let started;
  const start = new Promise(resolve => { started = resolve; });
  let calls = 0;
  const live = liveExchange({ request: async (_method, _path, { signal }) => {
    calls++;
    started();
    await new Promise((resolve, reject) => signal.addEventListener('abort', () => reject(new CliError('request_cancelled', 'Cancelled.')), { once: true }));
  } }, { maxConcurrent: 1 });
  live.send(init);
  await live.reply(1);
  live.send(initialized);
  live.send(call(2, 'orafo_read', { path: '/projects' }));
  await start;
  live.send(call(2, 'orafo_request', { method: 'DELETE', path: '/projects/id' }));
  assert.equal((await live.reply(2)).error.code, -32600);
  live.send(call(3, 'orafo_request', { method: 'POST', path: '/runtime/runs', body: { id: 'never-sent' } }));
  const busy = await live.reply(3);
  assert.equal(busy.error.code, -32001);
  assert.match(busy.error.message, /No HTTP request was sent/);
  assert.equal(calls, 1);
  live.send({ jsonrpc: '2.0', method: 'notifications/cancelled', params: { requestId: 2 } });
  live.input.end();
  await live.completion;
});

test('MCP EOF aborts in-flight HTTP and output failure terminates without unhandled stream errors', { timeout: 2_000 }, async () => {
  let started;
  const start = new Promise(resolve => { started = resolve; });
  let aborted = false;
  const live = liveExchange({ request: async (_method, _path, { signal }) => {
    started();
    await new Promise((resolve, reject) => signal.addEventListener('abort', () => { aborted = true; reject(new CliError('request_cancelled', 'Cancelled.')); }, { once: true }));
  } });
  live.send(init);
  await live.reply(1);
  live.send(initialized);
  live.send(call(2, 'orafo_read', { path: '/projects' }));
  await start;
  live.input.end();
  await live.completion;
  assert.equal(aborted, true);
  const input = Readable.from([JSON.stringify(init) + '\n']);
  const output = new Writable({ write(_chunk, _encoding, done) { done(new Error('closed output')); } });
  await assert.rejects(serveMcp({ client: { request: async () => ({}) }, input, output }), /closed output/);
});
