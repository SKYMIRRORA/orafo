import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { PassThrough, Writable } from 'node:stream';
import { createClient } from '../src/client.mjs';
import { createWorkflowClient } from '../src/workflow-client.mjs';
import { handleEventWorkflow } from '../src/event-workflows.mjs';
import { prepareOperationRequest } from '../src/contracts.mjs';
import { runCli } from '../src/main.mjs';
import { serveMcp } from '../src/mcp.mjs';

const project = '00000000-0000-4000-8000-000000000001';
const branch = '00000000-0000-4000-8000-000000000002';
const other = '00000000-0000-4000-8000-000000000003';
async function fixture(t, body, options = {}) {
  const calls = [];
  const server = createServer((req, res) => { calls.push({ method: req.method, url: req.url, headers: req.headers }); res.writeHead(200, { 'content-type': 'text/event-stream' }); res.end(body); });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise(resolve => { server.closeAllConnections(); server.close(resolve); }));
  const baseUrl = `http://127.0.0.1:${server.address().port}`;
  return { calls, baseUrl, context: { client: createWorkflowClient(createClient({ baseUrl })), options: { project, stream: 'project', ...options } } };
}

test('project events preserve exact int64 resume identity and explicitly bounded coverage', async t => {
  const f = await fixture(t, 'id: 9007199254740993\nevent: change\ndata: {"commandId":"original"}\n\n', { cursor: '9007199254740992', limit: 2, 'duration-ms': 100 });
  const out = await handleEventWorkflow(['events', 'read'], f.context);
  assert.equal(f.calls[0].headers['last-event-id'], '9007199254740992');
  assert.equal(out.data.lastEventId, '9007199254740993');
  assert.equal(out.data.continuation.options.cursor, '9007199254740993');
  assert.equal(out.data.coverage.completeHistory, false); assert.equal(out.data.continuation.automaticReconnect, false);
});

test('collaboration events verify actual top-level project/branch identity without inventing history', async t => {
  const f = await fixture(t, `event: snapshot\ndata: ${JSON.stringify({ projectId: project, branchId: branch, participants: [] })}\n\n`, { stream: 'collaboration', branch });
  const out = await handleEventWorkflow(['events', 'read'], f.context);
  assert.equal(f.calls[0].url, `/api/v1/projects/${project}/collaboration/events?branchId=${branch}`);
  assert.equal(out.data.continuation.options.cursor, undefined);
  assert.match(out.data.continuation.semantics, /no event-history cursor/);
});

for (const event of ['access-revoked', 'unavailable']) test(`${event} is a structured failure and never a successful snapshot`, async t => {
  const f = await fixture(t, `event: ${event}\ndata: {"code":"forbidden","message":"Changed membership"}\n\n`, { stream: 'collaboration', branch });
  await assert.rejects(handleEventWorkflow(['events', 'read'], f.context), error => error.code === 'forbidden' && error.details.permissionRecheckRequired === true);
  assert.equal(f.calls.length, 1);
});

test('foreign collaboration scope, repeated project sequences and unsafe identities are rejected', async t => {
  const foreign = await fixture(t, `event: snapshot\ndata: {"projectId":"${project}","branchId":"${other}"}\n\n`, { stream: 'collaboration', branch });
  await assert.rejects(handleEventWorkflow(['events', 'read'], foreign.context), error => error.code === 'scope_mismatch');
  const duplicate = await fixture(t, 'event: change\nid: 4\ndata: {}\n\nevent: change\nid: 4\ndata: {}\n\n');
  await assert.rejects(handleEventWorkflow(['events', 'read'], duplicate.context), error => error.code === 'invalid_response');
});

test('event workflow rejects invented branch filtering, collaboration cursors and rounded cursor numbers without HTTP', async () => {
  let calls = 0;
  for (const options of [{ project, stream: 'project', branch }, { project, stream: 'collaboration' }, { project, stream: 'collaboration', branch, cursor: '0' }, { project, stream: 'project', cursor: 9007199254740992 }, { project, stream: 'project', cursor: '9223372036854775808' }, { project, stream: 'project', after: '1' }]) await assert.rejects(handleEventWorkflow(['events', 'read'], { options, client: { request: () => { calls++; } } }), error => error.code === 'invalid_argument');
  assert.equal(calls, 0);
});

test('regenerated formal project events contract accepts exact cursor and original Last-Event-ID', () => {
  const prepared = prepareOperationRequest('get.projects.by-projectID.events', { pathParameters: { projectID: project }, query: { cursor: '9223372036854775807' }, headers: { 'Last-Event-ID': '9007199254740993' }, eventStream: { maxEvents: 1, durationMs: 100 } });
  assert.equal(prepared.method, 'GET'); assert.match(prepared.path, /events$/);
});

test('real CLI workflow and generic operation both return finite event windows', async t => {
  const f = await fixture(t, 'event: change\nid: 9007199254740993\ndata: {"kind":"saved"}\n\n');
  for (const args of [['events', 'read', '--project', project, '--stream', 'project', '--cursor', '9007199254740992', '--limit', '1', '--duration-ms', '100'], ['api', 'call', 'get.projects.by-projectID.events', '--path', `projectID=${project}`, '--query', 'cursor=9007199254740992', '--event-limit', '1', '--event-duration-ms', '100']]) {
    let output = '';
    const exit = await runCli(args, { env: { ORAFO_BASE_URL: f.baseUrl, ORAFO_API_TOKEN: 'test-token' }, stdout: { write: text => { output += text; } }, stderr: { write: () => {} } });
    assert.equal(exit, 0, output);
    const body = JSON.parse(output); assert.equal(body.data.lastEventId, '9007199254740993'); assert.equal(body.data.coverage.completeHistory, false);
  }
  assert.equal(f.calls.length, 2);
});

test('real stdio MCP read, validated call, raw request and workflow all share bounded SSE semantics', async t => {
  const f = await fixture(t, 'event: change\nid: 9007199254740993\ndata: {"kind":"saved"}\n\n');
  const input = new PassThrough();
  const waiting = new Map();
  const output = new Writable({ write(bytes, _encoding, done) { const reply = JSON.parse(bytes.toString()); waiting.get(reply.id)?.(reply); waiting.delete(reply.id); done(); } });
  const serving = serveMcp({ client: f.context.client, input, output });
  const send = request => new Promise(resolve => { waiting.set(request.id, resolve); input.write(JSON.stringify(request) + '\n'); });
  try {
    await send({ jsonrpc: '2.0', id: 0, method: 'initialize', params: { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'sse-test', version: '1' } } });
    input.write(JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' }) + '\n');
    const path = `/projects/${project}/events`;
    const eventStream = { maxEvents: 1, durationMs: 100 };
    const calls = [['orafo_read', { path, eventStream }], ['orafo_call', { operationId: 'get.projects.by-projectID.events', pathParameters: { projectID: project }, query: { cursor: '9007199254740992' }, eventStream }], ['orafo_request', { method: 'GET', path, eventStream }], ['orafo_workflow_read', { command: 'events read', options: { project, stream: 'project', cursor: '9007199254740992', limit: 1, 'duration-ms': 100 } }]];
    for (const [at, [name, args]] of calls.entries()) {
      const reply = await send({ jsonrpc: '2.0', id: at + 1, method: 'tools/call', params: { name, arguments: args } });
      assert.equal(reply.result.isError, undefined, JSON.stringify(reply));
      assert.equal(reply.result.structuredContent.lastEventId, '9007199254740993');
      assert.equal(reply.result.structuredContent.coverage.completeHistory, false);
    }
  } finally { input.end(); await serving; }
  assert.deepEqual(f.calls.map(call => call.method), ['GET', 'GET', 'GET', 'GET']);
});

test('project cursor changes outside committed change events are rejected', async t => {
  const f = await fixture(t, 'event: change\nid: 1\ndata: {}\n\nid: 9\n\n');
  await assert.rejects(handleEventWorkflow(['events', 'read'], f.context), error => error.code === 'invalid_response');
});
