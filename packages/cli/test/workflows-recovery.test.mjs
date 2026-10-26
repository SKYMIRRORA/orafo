import assert from 'node:assert/strict';
import test from 'node:test';
import { CliError } from '../src/client.mjs';
import { handleWorkflow, waitForRun, prepareGeneration, MAX_RUN_LIST_PAGES, MAX_RUN_LIST_BYTES } from '../src/workflows.mjs';

const id = '10000000-0000-4000-8000-000000000001';
const projectId = '10000000-0000-4000-8000-000000000002';
const branchId = '10000000-0000-4000-8000-000000000003';
const targetObjectId = '10000000-0000-4000-8000-000000000004';
const scope = { projectId, branchId };
const original = { id, projectId, branchId, targetObjectId, goal: 'Keep this exact text.', modality: 'text', budget: { maxSteps: 1 } };
const receipt = (extra = {}) => ({ id, scope: { ...scope, objectIds: [targetObjectId] }, state: 'queued', planRevision: 1, ...extra });
const row = index => ({ id: `run-${index}`, state: 'queued', scope: { ...scope } });

function context(options, respond) {
  const calls = [];
  return { options, calls, readJSON: async input => typeof input === 'string' ? JSON.parse(input) : input, client: { request: async (method, path, input = {}) => {
    const call = { method, path, ...input }; calls.push(call); return respond(call, calls);
  } } };
}

test('original GET and wait reject missing identities or unrecognised states rather than synthesising success', async () => {
  for (const returned of [null, [], {}, { state: 'succeeded' }, { id: 'another', state: 'succeeded' }, { id, state: 'new-unrecognised-state' }, { id }]) {
    for (const action of ['get', 'wait']) {
      const ctx = context({}, () => returned);
      await assert.rejects(handleWorkflow(['runtime', action, id], ctx), error => error instanceof CliError && ['RUN_RECEIPT_INVALID', 'SCOPE_MISMATCH'].includes(error.code) && error.details.runId === id);
      assert.deepEqual(ctx.calls.map(call => [call.method, call.path]), [['GET', `/runtime/runs/${id}`]]);
    }
  }
});

test('a malformed or cross-scope write receipt preserves the exact submitted identity as unknown without retry', async () => {
  const badReceipts = [
    { state: 'succeeded' },
    receipt({ id: 'another' }),
    receipt({ scope: { ...scope, projectId: 'foreign' } }),
    receipt({ scope: { ...scope, branchId: 'foreign' } }),
    receipt({ scope: { ...scope, objectIds: ['foreign'] } }),
    receipt({ state: 'unrecognised' }),
  ];
  for (const returned of badReceipts) {
    const ctx = context({ data: JSON.stringify(original) }, () => returned);
    await assert.rejects(handleWorkflow(['runtime', 'run'], ctx), error => error instanceof CliError && error.code === 'unknown_outcome' && error.exitCode === 3 && error.outcome === 'unknown' && error.details.runId === id && error.details.projectId === projectId && error.details.branchId === branchId && error.details.targetObjectId === targetObjectId && error.details.resumeCommand === `orafo runtime wait ${id}`);
    assert.equal(ctx.calls.length, 1); assert.equal(ctx.calls[0].method, 'POST');
    assert.deepEqual(ctx.calls[0].body, original);
  }
});

test('data-based generation retains its original scope throughout later GET-only waiting', async () => {
  const ctx = context({ data: JSON.stringify(original), wait: true, 'poll-interval': '1' }, call => call.method === 'POST' ? receipt() : receipt({ state: 'succeeded', scope: { ...scope, branchId: 'foreign', objectIds: [targetObjectId] } }));
  await assert.rejects(handleWorkflow(['runtime', 'run'], ctx), error => error.code === 'SCOPE_MISMATCH' && error.details.runId === id);
  assert.deepEqual(ctx.calls.map(call => [call.method, call.path]), [['POST', '/runtime/runs'], ['GET', `/runtime/runs/${id}`]]);
});

test('valid wrapped admission receipts remain intact and dry-run previews are not mistaken for accepted Runs', async () => {
  const accepted = { run: receipt(), delivery: 'accepted' };
  const ctx = context({ data: JSON.stringify(original) }, () => accepted);
  assert.deepEqual((await handleWorkflow(['runtime', 'run'], ctx)).data, accepted);
  const preview = { dryRun: true, request: { method: 'POST', path: '/api/v1/runtime/runs', body: original } };
  const dry = context({ data: JSON.stringify(original), 'dry-run': true }, () => preview);
  assert.deepEqual((await handleWorkflow(['runtime', 'run'], dry)).data, preview);
  assert.equal(dry.calls.length, 1);
});

test('generation preparation exposes the canonical request and actual selected capability with no write', async () => {
  const capability = { id: 'image.generate', model: 'configured-image', available: true, parameters: {} };
  const ctx = context({ project: projectId, entity: targetObjectId, id, prompt: '  exact author text  ' }, call => {
    assert.equal(call.method, 'GET');
    if (call.path === `/projects/${projectId}`) return { project: { id: projectId, branchId } };
    if (call.path === '/runtime/capabilities') return { capabilities: [capability] };
    assert.fail('Unexpected preparation request');
  });
  const prepared = await prepareGeneration(ctx, 'image');
  assert.deepEqual(prepared.capability, capability);
  assert.deepEqual(prepared.request, { id, projectId, branchId, targetObjectId, goal: '  exact author text  ', modality: 'image', mode: 'delegate', budget: { maxSteps: 1, maxImages: 1 }, size: '1024x1024' });
  assert.deepEqual(ctx.calls.map(call => call.path), [`/projects/${projectId}`, '/runtime/capabilities']);
});

test('full data preparation preserves backend fields without guessed capabilities, quote requests or generation', async () => {
  const body = { ...original, text: { thinking: 'disabled' }, promptSelection: { id: 'original-method' } };
  const ctx = context({ data: body }, () => assert.fail('Full-data preparation must perform no request'));
  const prepared = await prepareGeneration(ctx);
  assert.deepEqual(prepared, { request: body });
  assert.deepEqual(body, { ...original, text: { thinking: 'disabled' }, promptSelection: { id: 'original-method' } });
});

test('a pre-cancelled wait never reads or cancels a platform Run', async () => {
  const controller = new AbortController(); controller.abort();
  const ctx = context({}, () => assert.fail('No request should be sent')); ctx.signal = controller.signal;
  await assert.rejects(waitForRun(ctx, id), error => error.code === 'request_cancelled' && error.details.runId === id);
  assert.equal(ctx.calls.length, 0);
});

test('cancelling between polls interrupts the delay and preserves the accepted platform Run', { timeout: 1500 }, async t => {
  const controller = new AbortController(); t.after(() => controller.abort());
  const ctx = context({ 'poll-interval': '5000', 'wait-timeout': '10000' }, call => {
    assert.equal(call.signal, controller.signal);
    setTimeout(() => controller.abort(), 10);
    return receipt({ state: 'running' });
  }); ctx.signal = controller.signal;
  await assert.rejects(waitForRun(ctx, id), error => error.code === 'request_cancelled' && error.details.runId === id);
  assert.deepEqual(ctx.calls.map(call => call.method), ['GET']);
});

test('in-flight GET cancellation receives the caller signal and retains original recovery information', async () => {
  const controller = new AbortController();
  const ctx = context({}, call => new Promise((resolve, reject) => {
    assert.equal(call.signal, controller.signal);
    call.signal.addEventListener('abort', () => reject(new CliError('request_cancelled', 'Read was cancelled.')), { once: true });
    queueMicrotask(() => controller.abort());
  })); ctx.signal = controller.signal;
  await assert.rejects(waitForRun(ctx, id), error => error.code === 'request_cancelled' && error.details.runId === id);
  assert.deepEqual(ctx.calls.map(call => call.method), ['GET']);
});

test('run history reads the 101st Run through cursor pages with the branch pinned once', async () => {
  const first = Array.from({ length: 100 }, (_, index) => row(index));
  const ctx = context({ project: projectId, all: true }, call => {
    assert.equal(call.method, 'GET');
    if (call.path === `/projects/${projectId}`) return { project: { id: projectId, branchId } };
    return call.query.cursor ? { runs: [row(100)] } : { runs: first, nextCursor: 'opaque-next' };
  });
  const out = await handleWorkflow(['runtime', 'list'], ctx);
  assert.equal(out.data.complete, true); assert.equal(out.data.pagesRead, 2);
  assert.equal(out.data.runs.length, 101); assert.equal(out.data.runs[100].id, 'run-100');
  assert.deepEqual(out.data.scope, scope);
  assert.deepEqual(ctx.calls.map(call => [call.path, call.query]), [
    [`/projects/${projectId}`, {}],
    ['/runtime/runs', { projectId, branchId }],
    ['/runtime/runs', { projectId, branchId, cursor: 'opaque-next' }],
  ]);
});

test('single-page history forwards explicit opaque cursor and size without implying all history was fetched', async () => {
  const returned = { runs: [row(9)], nextCursor: 'next-original-cursor' };
  const ctx = context({ project: projectId, branch: branchId, cursor: 'original-cursor', limit: '2' }, () => returned);
  assert.deepEqual((await handleWorkflow(['runtime', 'list'], ctx)).data, returned);
  assert.deepEqual(ctx.calls, [{ method: 'GET', path: '/runtime/runs', query: { projectId, branchId, limit: 2, cursor: 'original-cursor' } }]);
});

test('invalid paging controls fail before resolving a branch or sending HTTP', async () => {
  for (const options of [{ limit: '0' }, { limit: '101' }, { limit: 'x' }, { cursor: '' }, { cursor: 'a b' }, { cursor: '\u0000' }, { cursor: '界'.repeat(342) }, { all: 'yes' }]) {
    const ctx = context({ project: projectId, ...options }, () => assert.fail('Invalid controls must not read HTTP'));
    await assert.rejects(handleWorkflow(['runtime', 'list'], ctx), error => error.code === 'INVALID_ARGUMENT');
    assert.equal(ctx.calls.length, 0);
  }
});

test('history rejects malformed pages, excess rows, duplicate IDs and foreign project/branch data', async () => {
  const bad = [null, [], {}, { runs: {} }, { runs: [row(1), row(2)] }, { runs: [row(1), row(1)] }, { runs: [{ ...row(1), id: undefined }] }, { runs: [{ ...row(1), scope: { ...scope, projectId: 'foreign' } }] }, { runs: [{ ...row(1), scope: { ...scope, branchId: 'foreign' } }] }, { runs: [row(1)], nextCursor: '界'.repeat(342) }, { runs: [], nextCursor: 'nonempty' }];
  for (const returned of bad) {
    const ctx = context({ project: projectId, branch: branchId, limit: '1', all: true }, () => returned);
    await assert.rejects(handleWorkflow(['runtime', 'list'], ctx), error => error.code === 'RUN_PAGE_INVALID' && error.details.projectId === projectId && error.details.branchId === branchId);
    assert.equal(ctx.calls.length, 1); assert.equal(ctx.calls[0].method, 'GET');
  }
});

test('repeated cursor and duplicate Run across pages reject incomplete history without another write', async () => {
  for (const duplicateRun of [false, true]) {
    const ctx = context({ project: projectId, branch: branchId, all: true }, (call, calls) => calls.length === 1 ? { runs: [row(1)], nextCursor: 'page-2' } : { runs: [row(duplicateRun ? 1 : 2)], nextCursor: 'page-2' });
    await assert.rejects(handleWorkflow(['runtime', 'list'], ctx), error => error.code === 'RUN_PAGE_INVALID');
    assert.equal(ctx.calls.length, 2); assert.ok(ctx.calls.every(call => call.method === 'GET'));
  }
  const nonAdvancing = context({ project: projectId, branch: branchId, cursor: 'original' }, () => ({ runs: [row(1)], nextCursor: 'original' }));
  await assert.rejects(handleWorkflow(['runtime', 'list'], nonAdvancing), error => error.code === 'RUN_PAGE_INVALID');
  assert.equal(nonAdvancing.calls.length, 1);
});

test('all-pages history is bounded and exposes the next original cursor without claiming completeness', async () => {
  const ctx = context({ project: projectId, branch: branchId, all: true }, (call, calls) => ({ runs: [row(calls.length)], nextCursor: `page-${calls.length + 1}` }));
  await assert.rejects(handleWorkflow(['runtime', 'list'], ctx), error => error.code === 'RUN_LIST_LIMIT' && error.details.pagesRead === MAX_RUN_LIST_PAGES && error.details.nextCursor === `page-${MAX_RUN_LIST_PAGES + 1}`);
  assert.equal(ctx.calls.length, MAX_RUN_LIST_PAGES); assert.ok(ctx.calls.every(call => call.method === 'GET'));
});

test('failure on a later history page rejects the whole read and never yields a complete partial list', async () => {
  const failure = new CliError('network_error', 'Second page unavailable.');
  const ctx = context({ project: projectId, branch: branchId, all: true }, (call, calls) => { if (calls.length === 1) return { runs: [row(1)], nextCursor: 'next' }; throw failure; });
  await assert.rejects(handleWorkflow(['runtime', 'list'], ctx), error => error === failure);
  assert.equal(ctx.calls.length, 2); assert.ok(ctx.calls.every(call => call.method === 'GET'));
});

test('all-pages aggregation limits total bytes rather than multiplying the per-response memory cap', async () => {
  const text = 'x'.repeat(90000);
  const ctx = context({ project: projectId, branch: branchId, all: true }, (call, calls) => ({ runs: Array.from({ length: 100 }, (_, index) => ({ ...row((calls.length - 1) * 100 + index), result: { text } })), nextCursor: `page-${calls.length + 1}` }));
  await assert.rejects(handleWorkflow(['runtime', 'list'], ctx), error => error.code === 'RUN_LIST_LIMIT' && error.details.maxBytes === MAX_RUN_LIST_BYTES && error.details.pageCursor === 'page-2' && error.details.pagesRead === 1 && error.details.itemsRead === 100);
  assert.equal(ctx.calls.length, 2); assert.ok(ctx.calls.every(call => call.method === 'GET'));
});

test('cancelled history does not resolve a default branch or submit any request', async () => {
  const controller = new AbortController(); controller.abort();
  const ctx = context({ project: projectId, all: true }, () => assert.fail('Cancelled listing must not send HTTP')); ctx.signal = controller.signal;
  await assert.rejects(handleWorkflow(['runtime', 'list'], ctx), error => error.code === 'request_cancelled');
  assert.equal(ctx.calls.length, 0);
});
