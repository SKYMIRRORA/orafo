import assert from 'node:assert/strict';
import test from 'node:test';
import { PassThrough, Writable } from 'node:stream';
import { setTimeout as delay } from 'node:timers/promises';
import { CliError, createClient } from '../src/client.mjs';
import { collectOperationSchemas, findOperation, operations, schemaRegistry } from '../src/catalog.mjs';
import { mcpTools, serveMcp } from '../src/mcp.mjs';

const ids = {
  project: '00000000-0000-4000-8000-000000000001', branch: '00000000-0000-4000-8000-000000000002',
  entity: '00000000-0000-4000-8000-000000000003', take: '00000000-0000-4000-8000-000000000004',
  oldTake: '00000000-0000-4000-8000-000000000005', run: '00000000-0000-4000-8000-000000000006',
  command: '00000000-0000-4000-8000-000000000007', message: '00000000-0000-4000-8000-000000000008',
  workspace: '00000000-0000-4000-8000-000000000009', actor: '00000000-0000-4000-8000-000000000010',
};
const initialization = { jsonrpc: '2.0', id: 0, method: 'initialize', params: { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'workflow-test', version: '1' } } };
const call = (id, name, args) => ({ jsonrpc: '2.0', id, method: 'tools/call', params: { name, arguments: args } });
const snapshot = {
  project: { id: ids.project, branchId: ids.branch },
  entities: [{ id: ids.entity, type: 'shot', revision: 9, properties: { notes: 'keep original notes' } }],
  takes: [{ id: ids.take, entityId: ids.entity, assetId: 'image', revision: 2, selected: false }, { id: ids.oldTake, entityId: ids.entity, assetId: 'image', revision: 3, selected: true }],
  assets: [{ id: 'image', mimeType: 'image/png' }, { id: 'audio', mimeType: 'audio/wav' }],
};
const runtime = { id: ids.run, state: 'queued', planRevision: 1, scope: { projectId: ids.project, branchId: ids.branch } };
const identity = { 'command-id': ids.command, 'correlation-id': ids.command };

function fixture(respond) {
  const calls = [];
  return { calls, client: { async request(method, path, request = {}) {
    const row = { method, path, ...request }; calls.push(row);
    if (respond) { const value = await respond(row); if (value !== undefined) return value; }
    if (path === `/projects/${ids.project}`) return structuredClone(snapshot);
    if (path === '/auth/session') return { workspace: { id: ids.workspace }, user: { id: ids.actor } };
    if (path === '/runtime/capabilities') return { capabilities: [{ id: 'image.generate', available: true }, { id: 'text.generate', available: true }] };
    if (path === '/runtime/runs' && method === 'POST') return request.dryRun ? { dryRun: true, request: { method, path, body: request.body } } : { ...runtime, ...request.body, scope: { projectId: request.body.projectId, branchId: request.body.branchId, ...(request.body.targetObjectId ? { objectIds: [request.body.targetObjectId] } : {}) } };
    if (path === `/runtime/runs/${ids.run}`) return structuredClone(runtime);
    return { accepted: true };
  } } };
}

async function session(client, action) {
  const input = new PassThrough();
  const waiting = new Map();
  const replies = [];
  const output = new Writable({ write(chunk, _encoding, done) {
    const reply = JSON.parse(chunk.toString()); replies.push(reply);
    const resolve = waiting.get(reply.id); waiting.delete(reply.id); resolve?.(reply); done();
  } });
  const serving = serveMcp({ client, input, output });
  const send = request => new Promise(resolve => { waiting.set(request.id, resolve); input.write(JSON.stringify(request) + '\n'); });
  const notify = (method, params) => input.write(JSON.stringify({ jsonrpc: '2.0', method, params }) + '\n');
  try {
    await send(initialization); notify('notifications/initialized');
    return await action(send, notify, replies);
  } finally { input.end(); await serving; }
}

test('MCP advertises nine exact tools and separates readonly workflow discovery from mutations', async () => {
  assert.deepEqual(mcpTools.map(tool => tool.name), ['orafo_operations', 'orafo_operation_schema', 'orafo_read', 'orafo_call', 'orafo_request', 'orafo_schema', 'orafo_workflows', 'orafo_workflow_read', 'orafo_workflow_write']);
  assert.equal(mcpTools.find(tool => tool.name === 'orafo_workflow_read').annotations.readOnlyHint, true);
  assert.equal(mcpTools.find(tool => tool.name === 'orafo_workflow_write').annotations.destructiveHint, true);
  assert.ok(!mcpTools.find(tool => tool.name === 'orafo_workflow_read').inputSchema.properties.command.enum.includes('generate image'));
  assert.ok(!mcpTools.find(tool => tool.name === 'orafo_workflow_write').inputSchema.properties.command.enum.includes('runtime wait'));
  await session({ request() { assert.fail('Offline workflow discovery made HTTP'); } }, async send => {
    const all = [];
    for (let offset = 0; offset !== null;) {
      const result = (await send(call(1, 'orafo_workflows', { limit: 7, offset }))).result.structuredContent;
      all.push(...result.commands); offset = result.nextOffset;
    }
    assert.equal(new Set(all.map(item => item.command)).size, all.length);
    assert.ok(all.some(item => item.command === 'runtime wait' && item.tool === 'orafo_workflow_read'));
    assert.ok(all.some(item => item.command === 'generate prepare' && item.tool === 'orafo_workflow_read'));
    assert.ok(all.every(item => !/^(?:auth|api|mcp|operations|schema)\b/.test(item.command)));
    const create = all.find(item => item.command === 'entities create');
    assert.deepEqual(create.requiredIdentity.map(item => item.name), ['commandId', 'correlationId', 'entityId']);
    assert.equal(create.options.find(item => item.name === 'properties').type, 'object');
    const writes = (await send(call(2, 'orafo_workflows', { mode: 'write', search: 'generate image' }))).result.structuredContent;
    assert.deepEqual(writes.commands.map(item => item.command), ['generate image']);
    assert.equal(writes.commands[0].options.find(item => item.name === 'wait').type, 'boolean');
  });
});

test('MCP can filter exact operation tags and inspect compact references then one schema offline', async () => {
  const operation = findOperation('post.projects.by-projectID.story-method.steps');
  const expected = collectOperationSchemas(operation);
  await session({ request() { assert.fail('Schema discovery made HTTP'); } }, async send => {
    const tag = operation.tags[0];
    const tagged = (await send(call(1, 'orafo_operations', { tag, limit: 200 }))).result.structuredContent;
    assert.ok(tagged.operations.length > 0);
    assert.equal(tagged.total, operations.filter(item => item.tags.some(value => value.toLowerCase() === tag.toLowerCase())).length);
    assert.ok(tagged.operations.every(item => item.tags.includes(tag)));
    const full = (await send(call(2, 'orafo_operation_schema', { operationId: operation.operationId }))).result.structuredContent;
    assert.deepEqual(full.schemas, expected);
    const compact = (await send(call(3, 'orafo_operation_schema', { operationId: operation.operationId, view: 'compact' }))).result.structuredContent;
    assert.equal(compact.operation.path, operation.path); assert.equal(compact.schemas, undefined);
    assert.ok(Buffer.byteLength(JSON.stringify(compact)) < Buffer.byteLength(JSON.stringify(full)) / 3);
    const refs = (await send(call(4, 'orafo_operation_schema', { operationId: operation.operationId, view: 'references' }))).result.structuredContent;
    assert.deepEqual(refs.references.map(item => item.name).sort(), Object.keys(expected).sort());
    const name = refs.references[0].name;
    const one = (await send(call(5, 'orafo_schema', { name }))).result.structuredContent;
    assert.deepEqual(one.schema, schemaRegistry[name]);
    for (const [tool, args] of [['orafo_schema', { name: '__proto__' }], ['orafo_operation_schema', { operationId: operation.operationId, view: 'guess' }], ['orafo_operations', { tag: 1 }], ['orafo_workflows', { mode: 'admin' }]]) assert.equal((await send(call(6, tool, args))).result.isError, true);
  });
});

test('MCP workflow generation shares CLI scope resolution and dispatches only the stable candidate Run', async () => {
  const { client, calls } = fixture();
  await session(client, async send => {
    const reply = await send(call(1, 'orafo_workflow_write', { command: 'generate image', options: { project: ids.project, entity: ids.entity, 'run-id': ids.run, prompt: 'The authorized scene' } }));
    assert.equal(reply.result.isError, undefined, JSON.stringify(reply.result.structuredContent)); assert.equal(reply.result.structuredContent.id, ids.run);
    const posts = calls.filter(row => row.method === 'POST'); assert.equal(posts.length, 1);
    assert.equal(posts[0].path, '/runtime/runs'); assert.equal(posts[0].body.id, ids.run);
    assert.equal(posts[0].body.branchId, ids.branch); assert.equal(posts[0].body.targetObjectId, ids.entity);
    assert.ok(calls.every(row => row.signal instanceof AbortSignal));
    assert.equal(calls.some(row => row.path.endsWith('/commands')), false, 'Generation must not adopt');
  });
});

test('MCP accepts complete JSON generation bodies without file indirection and requires their original Run ID', async () => {
  const { client, calls } = fixture();
  const body = { id: ids.run, projectId: ids.project, branchId: ids.branch, goal: 'Exact caller text', modality: 'text', mode: 'delegate', budget: { maxSteps: 1 } };
  await session(client, async send => {
    const reply = await send(call(1, 'orafo_workflow_write', { command: 'runtime run', options: { data: body } }));
    assert.equal(reply.result.isError, undefined);
    assert.deepEqual(calls.find(row => row.method === 'POST').body, body);
    assert.deepEqual(body, { id: ids.run, projectId: ids.project, branchId: ids.branch, goal: 'Exact caller text', modality: 'text', mode: 'delegate', budget: { maxSteps: 1 } });
  });
});

test('MCP preparation quotes one reviewed output and submits the exact Run only through a later write', async () => {
  const model = 'image-01-live';
  const { client, calls } = fixture(row => {
    if (row.path === '/runtime/capabilities') return { capabilities: [{ id: 'image.generate', available: true, modality: 'image', model }] };
    if (row.path === '/billing/quote') return { version: 'fixture-price-v1', credits: 25, estimate: false, lines: [{ sku: 'fixture-image', model, calls: 1, perCall: 25, credits: 25 }] };
  });
  await session(client, async send => {
    const preparation = await send(call(1, 'orafo_workflow_read', { command: 'generate prepare', arguments: ['image'], options: { project: ids.project, branch: ids.branch, entity: ids.entity, 'run-id': ids.run, prompt: 'Reviewed scene' } }));
    assert.equal(preparation.result.isError, undefined, JSON.stringify(preparation.result.structuredContent));
    const plan = preparation.result.structuredContent;
    assert.equal(plan.quote.status, 'quoted'); assert.equal(plan.quote.preview.credits, 25);
    assert.equal(plan.quoteBinding, 'preview-only'); assert.equal(plan.execution.localIntentPersisted, false);
    assert.deepEqual(plan.effects, { runCreated: false, creditsReserved: false, candidateAdopted: false });
    assert.deepEqual(calls.filter(row => row.method === 'POST').map(row => row.path), ['/billing/quote']);
    assert.equal(plan.next.stdin.id, ids.run); assert.equal(plan.next.stdin.branchId, ids.branch);
    const submission = await send(call(2, 'orafo_workflow_write', { command: 'runtime run', options: { data: plan.next.stdin } }));
    assert.equal(submission.result.isError, undefined, JSON.stringify(submission.result.structuredContent));
    assert.deepEqual(calls.find(row => row.path === '/runtime/runs' && row.method === 'POST').body, plan.next.stdin);
    assert.equal(calls.filter(row => row.path === '/runtime/runs' && row.method === 'POST').length, 1);
    assert.equal(calls.some(row => row.path.endsWith('/commands')), false);
  });
});

test('MCP runtime history preserves opaque cursor pages or explicitly completes the original scoped history', async () => {
  const { client, calls } = fixture(row => {
    if (row.path === '/runtime/runs') return row.query.cursor ? { runs: [{ ...runtime, id: ids.command }] } : { runs: [runtime], nextCursor: 'opaque-page-2' };
  });
  await session(client, async send => {
    const page = await send(call(1, 'orafo_workflow_read', { command: 'runtime list', options: { project: ids.project, branch: ids.branch, limit: 1 } }));
    assert.equal(page.result.isError, undefined); assert.equal(page.result.structuredContent.nextCursor, 'opaque-page-2');
    assert.equal(calls[0].query.limit, 1);
    const all = await send(call(2, 'orafo_workflow_read', { command: 'runtime list', options: { project: ids.project, branch: ids.branch, all: true } }));
    assert.equal(all.result.isError, undefined); assert.equal(all.result.structuredContent.complete, true);
    assert.deepEqual(all.result.structuredContent.runs.map(row => row.id), [ids.run, ids.command]);
    assert.equal(all.result.structuredContent.pagesRead, 2);
    assert.ok(calls.every(row => row.method === 'GET' && row.query.projectId === ids.project && row.query.branchId === ids.branch));
  });
});

test('MCP workflow safety checks reject wrong mode, process flags, files and unstable identities before all HTTP', async () => {
  const cases = [
    ['orafo_workflow_read', { command: 'generate image', options: {} }],
    ['orafo_workflow_write', { command: 'projects list' }],
    ...['auth login', 'api call', 'mcp', 'runtime get --pretty'].map(command => ['orafo_workflow_write', { command }]),
    ['orafo_workflow_read', { command: 'projects list', options: { 'base-url': 'https://other.invalid' } }],
    ['orafo_workflow_read', { command: 'projects list', options: { 'session-file': 'private.json' } }],
    ['orafo_workflow_write', { command: 'runtime run', options: { data: '@private.json' } }],
    ['orafo_workflow_write', { command: 'runtime run', options: { data: '-' } }],
    ['orafo_workflow_write', { command: 'runtime run', options: { data: [] } }],
    ['orafo_workflow_write', { command: 'generate image', options: { project: ids.project, prompt: 'x', 'run-id': ids.run, wait: 'true' } }],
    ['orafo_workflow_read', { command: 'runtime wait', arguments: [ids.run], options: { 'wait-timeout': '1' } }],
    ['orafo_workflow_write', { command: 'projects create', options: { name: 'Missing original ID' } }],
    ['orafo_workflow_write', { command: 'generate image', options: { project: ids.project, prompt: 'Missing original ID' } }],
    ['orafo_workflow_write', { command: 'runtime run', options: { id: ids.command, data: { id: ids.run } } }],
    ['orafo_workflow_write', { command: 'runtime cancel', arguments: [ids.run], options: {} }],
    ['orafo_workflow_write', { command: 'entities create', options: { project: ids.project, ...identity } }],
    ['orafo_workflow_write', { command: 'entities create', options: { project: ids.project, id: ids.entity, 'command-id': ids.command } }],
    ['orafo_workflow_write', { command: 'candidates select', arguments: [ids.take], options: { project: ids.project } }],
    ['orafo_workflow_read', { command: 'runtime get', arguments: [ids.run, 'unexpected'] }],
    ['orafo_workflow_read', { command: 'projects list', environment: {} }],
  ];
  await session({ request() { assert.fail('Invalid workflow reached HTTP'); } }, async send => {
    for (const [name, args] of cases) {
      const reply = await send(call(1, name, args));
      assert.equal(reply.result.isError, true, JSON.stringify(args));
      assert.notEqual(reply.result.structuredContent.code, 'internal_error', JSON.stringify(args));
    }
  });
});

test('MCP explicit adoption keeps CLI revision and cross-media replacement guards', async () => {
  const { client, calls } = fixture(row => {
    if (row.path === `/projects/${ids.project}`) { const saved = structuredClone(snapshot); saved.takes[0].assetId = 'audio'; return saved; }
  });
  await session(client, async send => {
    const args = { command: 'candidates select', arguments: [ids.take], options: { project: ids.project, branch: ids.branch, ...identity } };
    const guarded = await send(call(1, 'orafo_workflow_write', args));
    assert.equal(guarded.result.structuredContent.code, 'SELECTION_REPLACEMENT_REQUIRED');
    assert.deepEqual(guarded.result.structuredContent.details.replacedTakeIds, [ids.oldTake]);
    assert.equal(calls.filter(row => row.method === 'POST').length, 0);
    const adopted = await send(call(2, 'orafo_workflow_write', { ...args, options: { ...args.options, 'replace-selected': true } }));
    assert.equal(adopted.result.isError, undefined);
    const post = calls.find(row => row.method === 'POST');
    assert.equal(post.body.type, 'take.select'); assert.equal(post.body.commandId, ids.command);
    assert.equal(post.body.correlationId, ids.command); assert.equal(post.body.expectedRevisions[ids.entity], 9);
    assert.equal(post.body.expectedRevisions[ids.take], 2);
  });
});

test('MCP scoped Run errors and pending/failed waiting preserve typed recovery details', async () => {
  for (const state of ['failed', 'running', 'foreign']) {
    const { client, calls } = fixture(row => row.path === `/runtime/runs/${ids.run}` ? { ...runtime, state: state === 'foreign' ? 'succeeded' : state, scope: { ...runtime.scope, ...(state === 'foreign' ? { projectId: ids.command } : {}) } } : undefined);
    await session(client, async send => {
      const reply = await send(call(1, 'orafo_workflow_read', { command: 'runtime wait', arguments: [ids.run], options: { project: ids.project, branch: ids.branch, 'wait-timeout': 0 } }));
      assert.equal(reply.result.isError, true);
      assert.equal(reply.result.structuredContent.code, state === 'failed' ? 'RUN_FAILED' : state === 'running' ? 'RUN_WAIT_TIMEOUT' : 'SCOPE_MISMATCH');
      assert.equal(reply.result.structuredContent.exitCode, 1);
      assert.equal(reply.result.structuredContent.details.runId, ids.run);
      assert.match(reply.result.structuredContent.details.resumeCommand, new RegExp(ids.run));
      assert.ok(calls.every(row => row.method === 'GET'));
    });
  }
});

test('MCP workflow unknown outcomes retain stable IDs and never retry a mutation', async () => {
  const { client, calls } = fixture(row => {
    if (row.path === '/runtime/runs' && row.method === 'POST') throw new CliError('unknown_outcome', 'Inspect the original Run.', { exitCode: 3, outcome: 'unknown', details: { runId: ids.run } });
  });
  await session(client, async send => {
    const reply = await send(call(1, 'orafo_workflow_write', { command: 'generate image', options: { project: ids.project, branch: ids.branch, 'run-id': ids.run, prompt: 'Authorized request' } }));
    const result = reply.result.structuredContent;
    assert.equal(result.code, 'unknown_outcome'); assert.equal(result.outcome, 'unknown'); assert.equal(result.exitCode, 3);
    assert.equal(result.details.runId, ids.run); assert.match(result.details.resumeCommand, new RegExp(ids.run));
    assert.equal(calls.filter(row => row.method === 'POST').length, 1);
  });
});

test('MCP never reports a malformed or different generation receipt as the caller Run', async () => {
  for (const response of [{ ...runtime, id: ids.command }, { state: 'queued' }]) {
    const { client, calls } = fixture(row => row.path === '/runtime/runs' && row.method === 'POST' ? response : undefined);
    await session(client, async send => {
      const reply = await send(call(1, 'orafo_workflow_write', { command: 'generate image', options: { project: ids.project, branch: ids.branch, 'run-id': ids.run, prompt: 'Original authorized request' } }));
      assert.equal(reply.result.isError, true);
      assert.equal(reply.result.structuredContent.code, 'unknown_outcome');
      assert.equal(reply.result.structuredContent.outcome, 'unknown');
      assert.equal(reply.result.structuredContent.exitCode, 3);
      assert.equal(reply.result.structuredContent.details.runId, ids.run);
      assert.equal(calls.filter(row => row.method === 'POST').length, 1);
    });
  }
});

test('MCP workflow failure details redact account credentials echoed inside the original Run', async () => {
  const secret = 'account-private-credential';
  const client = createClient({ token: secret, fetchImpl: async () => new Response(JSON.stringify({ ...runtime, state: 'failed', goal: secret, result: { text: secret } }), { headers: { 'content-type': 'application/json' } }) });
  await session(client, async send => {
    const reply = await send(call(1, 'orafo_workflow_read', { command: 'runtime wait', arguments: [ids.run] }));
    assert.equal(reply.result.structuredContent.code, 'RUN_FAILED');
    assert.equal(reply.result.structuredContent.details.run.goal, '[REDACTED]');
    assert.equal(reply.result.structuredContent.details.run.result.text, '[REDACTED]');
    assert.ok(!JSON.stringify(reply).includes(secret));
  });
});

test('MCP workflow dry-run performs live reads but not the final mutation', async () => {
  const { client, calls } = fixture();
  await session(client, async send => {
    const reply = await send(call(1, 'orafo_workflow_write', { command: 'generate image', options: { project: ids.project, 'run-id': ids.run, prompt: 'Preview only', 'dry-run': true } }));
    assert.equal(reply.result.structuredContent.dryRun, true);
    assert.ok(calls.some(row => row.method === 'GET'));
    assert.equal(calls.filter(row => row.method === 'POST' && !row.dryRun).length, 0);
    assert.equal(calls.find(row => row.method === 'POST').body.id, ids.run);
  });
});

test('MCP cancellation interrupts shared Run polling without cancelling or resubmitting the platform Run', { timeout: 2500 }, async () => {
  const { client, calls } = fixture();
  await session(client, async (send, notify, replies) => {
    void send(call(1, 'orafo_workflow_read', { command: 'runtime wait', arguments: [ids.run], options: { 'wait-timeout': 60000, 'poll-interval': 30000 } }));
    while (!calls.length) await delay(1);
    notify('notifications/cancelled', { requestId: 1 });
    const ping = await send({ jsonrpc: '2.0', id: 2, method: 'ping' });
    assert.deepEqual(ping.result, {});
    await delay(20);
    assert.equal(calls.length, 1); assert.equal(calls[0].signal.aborted, true);
    assert.equal(calls.filter(row => row.method !== 'GET').length, 0);
    assert.equal(replies.some(reply => reply.id === 1), false);
  });
});
