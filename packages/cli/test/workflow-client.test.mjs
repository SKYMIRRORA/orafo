import test from 'node:test';
import assert from 'node:assert/strict';
import { createClient } from '../src/client.mjs';
import { createWorkflowClient, executeCreativeWorkflow } from '../src/workflow-client.mjs';
import { runCli } from '../src/main.mjs';

const id = '00000000-0000-4000-8000-000000000001';
const projectId = '00000000-0000-4000-8000-000000000002';
const branchId = '00000000-0000-4000-8000-000000000003';
const request = { id, projectId, branchId, modality: 'text', goal: '原请求保持不变' };
const context = (client, options) => ({ client, options, readJSON: async value => JSON.parse(value) });

test('preparation help with its modality needs neither a server nor credentials', async () => {
  let output = '';
  const exit = await runCli(['generate', 'prepare', 'image', '--help'], { stdout: { write: value => { output += value; } }, stderr: { write: assert.fail }, fetchImpl: async () => { assert.fail('Help dispatched HTTP'); }, env: {} });
  assert.equal(exit, 0);
  assert.equal(JSON.parse(output).data.command, 'generate prepare');
});

test('the public shared executor applies the platform contract even with a raw SDK client', async () => {
  const sent = [];
  const client = createClient({ token: '', baseUrl: 'http://127.0.0.1:8791', fetchImpl: async (url, init) => {
    sent.push({ path: new URL(String(url)).pathname, method: init.method, body: JSON.parse(init.body) });
    return new Response(JSON.stringify({ id, state: 'queued', scope: { projectId, branchId } }), { headers: { 'content-type': 'application/json' } });
  } });
  const result = await executeCreativeWorkflow(['runtime', 'run'], context(client, { data: JSON.stringify(request) }));
  assert.equal(result.data.id, id);
  assert.deepEqual(sent, [{ path: '/api/v1/runtime/runs', method: 'POST', body: request }]);
  await assert.rejects(executeCreativeWorkflow(['runtime', 'run'], context(client, { data: JSON.stringify({ ...request, inventedControl: true }) })), error => error.code === 'contract_violation' && error.exitCode === 2);
  assert.equal(sent.length, 1, 'A request outside the shared contract must never reach HTTP');
});

test('SDK workflow dry-run returns the exact original request with no HTTP or generated Run', async () => {
  const client = createClient({ token: '', baseUrl: 'http://127.0.0.1:8791', fetchImpl: async () => { assert.fail('Dry-run dispatched HTTP'); } });
  const result = await executeCreativeWorkflow(['runtime', 'run'], context(client, { data: JSON.stringify(request), 'dry-run': true }));
  assert.equal(result.data.dryRun, true);
  assert.deepEqual(result.data.request.body, request);
});

test('SDK workflows accept structured JSON without a custom parser and reject unsafe or indirect input before HTTP', async () => {
  const client = createClient({ token: '', baseUrl: 'http://127.0.0.1:8791', fetchImpl: assert.fail });
  for (const data of [request, JSON.stringify(request)]) {
    const result = await executeCreativeWorkflow(['runtime', 'run'], { client, options: { data, 'dry-run': true } });
    assert.equal(result.data.dryRun, true);
    assert.deepEqual(result.data.request.body, request);
  }
  await assert.rejects(executeCreativeWorkflow(['runtime', 'run'], { client, options: { data: '@private.json', 'dry-run': true } }), error => error.code === 'invalid_json');
  await assert.rejects(executeCreativeWorkflow(['runtime', 'run'], { client, options: { data: { ...request, unsafe: Number.MAX_SAFE_INTEGER + 1 }, 'dry-run': true } }), error => error.code === 'unsafe_number');
});

test('reusing and nesting SDK adapters cannot downgrade either caller dry-run or parent cancellation', async () => {
  const raw = createClient({ token: '', baseUrl: 'http://127.0.0.1:8791', fetchImpl: async () => { assert.fail('A reused adapter downgraded dry-run'); } });
  const ordinary = createWorkflowClient(raw);
  const inheritedPreview = createWorkflowClient(raw, { dryRun: true });
  for (const [client, options] of [[ordinary, { 'dry-run': true }], [inheritedPreview, {}], [createWorkflowClient(inheritedPreview), {}], [createWorkflowClient(createWorkflowClient(ordinary)), { 'dry-run': true }]]) {
    const result = await executeCreativeWorkflow(['runtime', 'run'], context(client, { data: JSON.stringify(request), ...options }));
    assert.equal(result.data.dryRun, true);
    assert.deepEqual(result.data.request.body, request);
  }
  await assert.rejects(executeCreativeWorkflow(['runtime', 'run'], context(inheritedPreview, { data: JSON.stringify(request), wait: true })), error => error.code === 'invalid_argument');
  const parent = new AbortController(), child = new AbortController();
  const wrapped = createWorkflowClient(createWorkflowClient(raw, { signal: parent.signal }), { signal: child.signal });
  parent.abort();
  await assert.rejects(executeCreativeWorkflow(['runtime', 'wait', id], context(wrapped, {})), error => error.code === 'request_cancelled');
});

test('shared adapter merges caller cancellation with the individual read and never cancels a platform Run', async () => {
  const parent = new AbortController(), local = new AbortController(), calls = [];
  let observed;
  const adapter = createWorkflowClient({ async request(method, path, options) { calls.push([method, path]); observed = options.signal; return {}; } }, { signal: parent.signal });
  await adapter.request('GET', `/runtime/runs/${id}`, { signal: local.signal });
  assert.notEqual(observed, parent.signal); assert.notEqual(observed, local.signal);
  local.abort(); assert.equal(observed.aborted, true);
  assert.deepEqual(calls, [['GET', `/runtime/runs/${id}`]]);
});

test('a preview-only SDK adapter still permits original read workflows without inventing unsupported flags', async () => {
  const sent = [];
  const raw = createClient({ token: '', baseUrl: 'http://127.0.0.1:8791', fetchImpl: async (url, init) => {
    sent.push(init.method);
    const value = new URL(String(url)).pathname.endsWith('/projects') ? [] : { id, state: 'succeeded', scope: { projectId, branchId } };
    return new Response(JSON.stringify(value), { headers: { 'content-type': 'application/json' } });
  } });
  const client = createWorkflowClient(raw, { dryRun: true });
  const listed = await executeCreativeWorkflow(['projects', 'list'], context(client, {}));
  assert.deepEqual(listed.data, []);
  const waited = await executeCreativeWorkflow(['runtime', 'wait', id], context(client, {}));
  assert.equal(waited.data.complete, true);
  assert.deepEqual(sent, ['GET', 'GET']);
});

test('quote computation validates the real request and cannot be mistaken for a dry-run quote envelope', async () => {
  const calls = [];
  const preview = { version: 'fixture', credits: 25, estimate: false, lines: [] };
  const adapter = createWorkflowClient({ async request(method, path, options) { calls.push({ method, path, options }); return preview; } }, { dryRun: true });
  const body = { items: [{ modality: 'image', calls: 1, size: '1024x1024' }] };
  assert.equal(await adapter.request('POST', '/billing/quote', { body }), preview);
  assert.equal(calls[0].options.dryRun, false);
  assert.deepEqual(calls[0].options.body, body);
  assert.equal(calls.filter(call => call.path === '/runtime/runs').length, 0);
  await assert.rejects(adapter.request('POST', '/billing/quote', { body: { items: 'invented' } }));
  await assert.rejects(adapter.request('POST', '/not-a-platform-workflow', { body: {} }), error => error.code === 'operation_not_found');
  assert.equal(calls.length, 1);
});
