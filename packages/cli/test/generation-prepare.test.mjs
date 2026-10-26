import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import test from 'node:test';
import { createClient } from '../src/client.mjs';
import { matchOperation, validateOperationRequest } from '../src/contracts.mjs';
import { prepareGenerationPlan } from '../src/generation-prepare.mjs';

const project = '10000000-0000-4000-8000-000000000001';
const branch = '10000000-0000-4000-8000-000000000002';
const entity = '10000000-0000-4000-8000-000000000003';
const run = '10000000-0000-4000-8000-000000000004';
const binding = '10000000-0000-4000-8000-000000000005';
const digest = 'a'.repeat(64);
const capRows = [
  { id: 'text.generate', modality: 'text', available: true, model: 'MiniMax-M3' },
  { id: 'image.generate', modality: 'image', available: true, model: 'image-01' },
  { id: 'image.reference', modality: 'image', available: true, model: 'image-01' },
  { id: 'image.multireference', modality: 'image', available: true, model: 'doubao-seedream-5-0-pro-260628' },
  { id: 'image.edit', modality: 'image', available: true, model: 'doubao-seedream-5-0-pro-260628' },
  { id: 'image.qwen-pro', modality: 'image', available: true, model: 'qwen-image-3.0-pro' },
  { id: 'audio.tts', modality: 'speech', available: true, model: 'qwen3-tts-flash', parameters: { text: { maxLength: 600 }, voice: { default: 'Cherry' }, language: { options: ['Chinese', 'English'] } } },
  { id: 'video.generate', modality: 'video', available: true, model: 'MiniMax-H3', parameters: { durationSeconds: { minimum: 4, maximum: 15, default: 4 }, resolution: { options: ['768P'], default: '768P' }, ratio: { options: ['16:9'], default: '16:9' } } },
  { id: 'video.first_frame', modality: 'video', available: true, model: 'MiniMax-H3', parameters: { durationSeconds: { minimum: 4, maximum: 15 }, resolution: { options: ['768P'] }, ratio: { options: ['adaptive'], default: 'adaptive' } } },
];

async function fixture(t, options = {}, { quoteContract = true } = {}) {
  const calls = [];
  const state = {
    price: 300,
    quoteContractChecks: [],
    capabilities: { capabilities: structuredClone(capRows), durableExecutionAvailable: false, models: [{ id: 'qwen-image-3.0-pro', modality: 'image', ready: true, capability: 'image.qwen-pro', configuredModel: 'qwen-image-3.0-pro' }] },
    snapshot: { project: { id: project, branchId: branch }, entities: [{ id: entity, revision: 8 }], assets: [], takes: [] },
    reference: { projectId: project, branchId: branch, targetObjectId: entity, ready: true, references: [{ selection: { bindingId: binding, expectedRevision: 7 } }], unsupported: [], briefDigest: digest, briefRevision: 12, capability: structuredClone(capRows.find(row => row.id === 'video.first_frame')) },
  };
  const server = createServer(async (req, res) => {
    const parts = []; for await (const part of req) parts.push(part);
    const url = new URL(req.url, 'http://127.0.0.1');
    const body = parts.length ? JSON.parse(Buffer.concat(parts).toString('utf8')) : undefined;
    calls.push({ method: req.method, path: url.pathname, query: Object.fromEntries(url.searchParams), ...(body ? { body } : {}) });
    res.setHeader('Content-Type', 'application/json');
    if (url.pathname === '/api/v1/runtime/capabilities' && req.method === 'GET') return res.end(JSON.stringify(state.capabilities));
    if (url.pathname === `/api/v1/projects/${project}` && req.method === 'GET') return res.end(JSON.stringify(state.snapshot));
    if (url.pathname === '/api/v1/runtime/reference-inputs' && req.method === 'GET') return res.end(JSON.stringify(state.reference));
    if (url.pathname === '/api/v1/billing/quote' && req.method === 'POST') {
      if (state.dropQuote) { req.socket.destroy(); return; }
      if (state.quoteStatus) { res.statusCode = state.quoteStatus; return res.end(JSON.stringify({ error: { code: 'PRICE_UNAVAILABLE', message: 'Fixture price unavailable' } })); }
      const model = body.items[0].model ?? state.capabilities.capabilities.find(row => row.id === 'image.edit').model;
      const quote = { version: 'test-price-v1', credits: state.price, estimate: body.items[0].modality === 'speech', lines: [{ sku: 'test-sku', model, calls: 1, perCall: state.price, credits: state.price }] };
      return res.end(JSON.stringify(state.quote ? state.quote(quote) : quote));
    }
    res.statusCode = 400;
    res.end(JSON.stringify({ error: { code: 'UNEXPECTED_WRITE', message: 'No Run, candidate, reservation or provider route belongs in preparation.' } }));
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise(resolve => { server.closeAllConnections(); server.close(resolve); }));
  t.after(() => assert.deepEqual(calls.filter(call => !['GET', 'HEAD', 'OPTIONS'].includes(call.method) && call.path !== '/api/v1/billing/quote'), [], 'Preparation must never dispatch a Run, adopt a candidate, reserve credits or invoke a provider.'));
  const transport = createClient({ baseUrl: `http://127.0.0.1:${server.address().port}`, token: '' });
  const client = { request: async (method, path, input) => {
    if (quoteContract && method === 'POST' && path === '/billing/quote') {
      state.quoteContractChecks.push(structuredClone(input.body));
      validateOperationRequest(matchOperation(method, path).operation, input);
    }
    return transport.request(method, path, input);
  } };
  return { calls, state, context: { client, options, readJSON: async value => typeof value === 'string' ? JSON.parse(value) : structuredClone(value) } };
}

const basic = { project, branch, entity, id: run, prompt: '保留窗框，画一张雨夜街景', size: '1536x864' };
const imageRequest = () => ({ id: run, projectId: project, targetObjectId: entity, goal: 'Same original image', modality: 'image', mode: 'delegate', budget: { maxSteps: 1, maxImages: 1 }, size: '1024x1024' });
const quoteCalls = f => f.calls.filter(call => call.path === '/api/v1/billing/quote');

test('image preparation traverses real HTTP read/quote routes and retains the original scoped request without generation', async t => {
  const f = await fixture(t, basic);
  const plan = await prepareGenerationPlan(f.context, 'image');
  assert.equal(plan.runId, run);
  assert.deepEqual(plan.scope, { projectId: project, branchId: branch, targetObjectId: entity });
  assert.equal(plan.snapshot.targetRevision, 8);
  assert.equal(plan.quoteBinding, 'preview-only');
  assert.equal(plan.quote.status, 'quoted');
  assert.equal(plan.quote.preview.credits, 300);
  assert.deepEqual(quoteCalls(f).map(call => call.body), [{ items: [{ modality: 'image', calls: 1, model: 'image-01', size: '1536x864' }] }]);
  assert.deepEqual(plan.effects, { runCreated: false, creditsReserved: false, candidateAdopted: false });
  assert.deepEqual(plan.next.stdin, plan.request);
  assert.match(plan.next.note, /does not bind this preview price/);
  assert.equal(plan.execution.localIntentPersisted, false);
  assert.equal(plan.execution.durableExecutionAvailable, false);
  assert.ok(plan.resumeCommands.every(command => command.includes(run) && command.includes(branch)));
});

test('repeat preparation reads the current rate and never treats an earlier preview as an approval', async t => {
  const f = await fixture(t, basic);
  const before = await prepareGenerationPlan(f.context, 'image');
  f.state.price = 450;
  const after = await prepareGenerationPlan(f.context, 'image');
  assert.deepEqual(after.request, before.request);
  assert.equal(before.quote.preview.credits, 300);
  assert.equal(after.quote.preview.credits, 450);
  assert.equal(after.quoteBinding, 'preview-only');
  assert.equal(quoteCalls(f).length, 2);
});

test('raw data pins the default branch, validates a fresh multi-reference capability with zero inputs and preserves input bytes', async t => {
  const request = { ...imageRequest(), imageCapabilityId: 'image.multireference', referenceAssetIds: [] };
  const original = structuredClone(request);
  const f = await fixture(t, { data: request });
  const plan = await prepareGenerationPlan(f.context);
  assert.deepEqual(request, original);
  assert.deepEqual(plan.request, { ...original, branchId: branch });
  assert.equal(plan.capability.id, 'image.multireference');
  assert.deepEqual(quoteCalls(f)[0].body.items, [{ modality: 'image', calls: 1, size: '1024x1024', model: 'doubao-seedream-5-0-pro-260628' }]);
  assert.equal(f.calls.filter(call => call.path === '/api/v1/runtime/capabilities').length, 1);
});

test('data-only text preparation reports unsupported pricing instead of a free or approved quote', async t => {
  const request = { id: run, projectId: project, goal: '写一个夜景开场。' };
  const f = await fixture(t, { data: request });
  const plan = await prepareGenerationPlan(f.context);
  assert.equal(plan.runId, run);
  assert.equal(plan.request.modality, undefined);
  assert.equal(plan.quote.status, 'unsupported');
  assert.match(plan.quote.reason, /can still incur usage charges/);
  assert.equal(plan.quote.preview, undefined);
  assert.equal(quoteCalls(f).length, 0);
});

test('speech alias quotes exact Unicode scalar count and retains the untrimmed utterance', async t => {
  const text = '  你好🎬  ';
  const f = await fixture(t, { project, branch, id: run, text });
  const plan = await prepareGenerationPlan(f.context, 'audio');
  assert.equal(plan.request.speech.text, text);
  assert.equal(plan.quote.preview.estimate, true);
  assert.deepEqual(quoteCalls(f)[0].body.items, [{ modality: 'speech', calls: 1, model: 'qwen3-tts-flash', characters: 7 }]);
});

test('a pinned video rechecks original references and quotes its actual first-frame controls', async t => {
  const f = await fixture(t, { ...basic, ...{ size: undefined, ratio: 'adaptive', 'duration-seconds': 4, 'reference-inputs': [{ bindingId: binding, expectedRevision: 7 }], 'expected-reference-model': 'MiniMax-H3', 'expected-brief-digest': digest } });
  const plan = await prepareGenerationPlan(f.context, 'video');
  assert.equal(plan.referenceReview.briefDigest, digest);
  const review = f.calls.find(call => call.path === '/api/v1/runtime/reference-inputs');
  assert.deepEqual(review.query, { projectId: project, branchId: branch, targetObjectId: entity, modality: 'video' });
  assert.deepEqual(quoteCalls(f)[0].body.items, [{ modality: 'video', calls: 1, model: 'MiniMax-H3', durationSeconds: 4, resolution: '768P', firstFrame: true }]);
});

test('changed reference review is rejected before requesting a price', async t => {
  const request = { ...imageRequest(), modality: 'video', size: undefined, budget: { maxSteps: 1, maxVideos: 1 }, video: { durationSeconds: 4, resolution: '768P', ratio: 'adaptive' }, referenceInputs: [{ bindingId: binding, expectedRevision: 7 }], expectedReferenceModel: 'MiniMax-H3', expectedBriefDigest: digest };
  delete request.size;
  const f = await fixture(t, { data: request });
  f.state.reference.briefDigest = 'b'.repeat(64);
  await assert.rejects(prepareGenerationPlan(f.context), error => error.code === 'reference_review_changed' && error.details.runId === run && error.details.generationSubmitted === false);
  assert.equal(quoteCalls(f).length, 0);
});

test('raw data does not bypass capability or request-contract checks', async t => {
  for (const scenario of ['disabled', 'missing-model', 'unknown-field']) await t.test(scenario, async child => {
    const request = imageRequest();
    if (scenario === 'unknown-field') request.providerConfigurationSecret = 'forged';
    const f = await fixture(child, { data: request });
    const row = f.state.capabilities.capabilities.find(capability => capability.id === 'image.generate');
    if (scenario === 'disabled') row.available = false;
    if (scenario === 'missing-model') delete row.model;
    await assert.rejects(prepareGenerationPlan(f.context), error => ['capability_unavailable', 'capabilities_unavailable', 'contract_violation'].includes(error.code));
    assert.equal(quoteCalls(f).length, 0);
  });
});

test('scope mismatch, multi-step media and specialized methods never produce a guessed quote', async t => {
  for (const scenario of ['scope', 'steps', 'method']) await t.test(scenario, async child => {
    const request = imageRequest();
    if (scenario === 'steps') request.budget.maxSteps = 2;
    if (scenario === 'method') request.skillRef = 'orafo.example@1.0.0';
    const f = await fixture(child, { data: request });
    if (scenario === 'scope') f.state.snapshot.project.id = branch;
    await assert.rejects(prepareGenerationPlan(f.context), error => ['scope_mismatch', 'generation_preparation_unsupported'].includes(error.code));
    assert.equal(quoteCalls(f).length, 0);
  });
});

test('quote responses require a consistent full one-output amount and actual model', async t => {
  const invalid = [
    value => ({ ...value, credits: 0 }),
    value => ({ ...value, lines: [] }),
    value => ({ ...value, credits: value.credits + 1 }),
    value => ({ ...value, credits: 3.5 }),
    value => ({ ...value, lines: [{ ...value.lines[0], model: 'different-model' }] }),
    value => ({ ...value, version: '' }),
    value => ({ ...value, estimate: undefined }),
    value => ({ ...value, lines: [{ ...value.lines[0], calls: 2 }] }),
  ];
  for (let index = 0; index < invalid.length; index++) await t.test(String(index), async child => {
    const f = await fixture(child, basic); f.state.quote = invalid[index];
    await assert.rejects(prepareGenerationPlan(f.context, 'image'), error => error.code === 'quote_invalid' && error.details.runId === run && error.details.generationSubmitted === false);
    assert.equal(quoteCalls(f).length, 1);
  });
});

test('failed or lost quote responses preserve identity without retrying or submitting generation', async t => {
  for (const scenario of ['503', 'network']) await t.test(scenario, async child => {
    const f = await fixture(child, basic);
    if (scenario === '503') f.state.quoteStatus = 503; else f.state.dropQuote = true;
    await assert.rejects(prepareGenerationPlan(f.context, 'image'), error => error.code === 'quote_unavailable' && error.details.runId === run && error.details.localIntentPersisted === false && error.details.generationSubmitted === false);
    assert.equal(quoteCalls(f).length, 1);
  });
});

test('dry-run explicitly leaves the quote unrequested and cannot accept a transport preview as a price', async t => {
  const f = await fixture(t, { ...basic, 'dry-run': true });
  const plan = await prepareGenerationPlan(f.context, 'image');
  assert.equal(plan.quote.status, 'not-requested');
  assert.equal(plan.quote.preview, undefined);
  assert.equal(quoteCalls(f).length, 0);
});

test('named image providers use their actual ready menu binding and the quote routing identifier', async t => {
  const f = await fixture(t, { data: { ...imageRequest(), imageProvider: 'qwen-image-3.0-pro' } });
  const plan = await prepareGenerationPlan(f.context);
  assert.equal(plan.capability.id, 'image.qwen-pro');
  assert.equal(quoteCalls(f)[0].body.items[0].model, 'qwen-image-3.0-pro');
  f.state.capabilities.models[0].ready = false;
  await assert.rejects(prepareGenerationPlan(f.context), error => error.code === 'capability_unavailable');
  assert.equal(quoteCalls(f).length, 1);
});

test('generated identities are returned before submission and supplied modality conflicts fail without a quote', async t => {
  const f = await fixture(t, { project, branch, prompt: 'Write one line.' });
  const plan = await prepareGenerationPlan(f.context, 'text');
  assert.match(plan.runId, /^[a-f0-9-]{36}$/);
  assert.equal(plan.next.stdin.id, plan.runId);
  const conflict = await fixture(t, { data: { ...imageRequest(), modality: 'image' } });
  await assert.rejects(prepareGenerationPlan(conflict.context, 'video'), /disagree/);
  assert.equal(quoteCalls(conflict).length, 0);
});

// These are actual adapter model identities from gateway/gateway.go and
// gateway/media_provider.go, not values chosen to fit an obsolete image-only
// QuoteItem enum. Binding to the published quote contract is intentional.
for (const modality of ['image', 'speech', 'video']) test(`published billing contract accepts the real default ${modality} adapter through preparation`, async t => {
  const options = modality === 'speech' ? { project, branch, entity, id: run, text: '你好，世界。' }
    : modality === 'video' ? { project, branch, entity, id: run, prompt: 'Move slowly', 'duration-seconds': 4, resolution: '768P', ratio: '16:9' }
    : basic;
  const f = await fixture(t, options, { quoteContract: true });
  const plan = await prepareGenerationPlan(f.context, modality);
  const expected = { image: 'image-01', speech: 'qwen3-tts-flash', video: 'MiniMax-H3' }[modality];
  assert.equal(plan.capability.model, expected);
  assert.equal(plan.quote.preview.lines[0].model, expected);
  assert.equal(f.state.quoteContractChecks.length, 1);
  assert.equal(quoteCalls(f).length, 1);
});

test('published billing contract accepts the implemented Wan 3.0 duration and resolution', async t => {
  const f = await fixture(t, { project, branch, entity, id: run, prompt: 'A continuous movement', 'duration-seconds': 20, resolution: '1080P', ratio: '16:9' }, { quoteContract: true });
  const cap = f.state.capabilities.capabilities.find(row => row.id === 'video.generate');
  cap.model = 'wan3.0-video';
  cap.parameters.durationSeconds = { minimum: 2, maximum: 30, default: 2 };
  cap.parameters.resolution = { options: ['480P', '720P', '1080P'], default: '720P' };
  const plan = await prepareGenerationPlan(f.context, 'video');
  assert.equal(plan.quote.preview.lines[0].model, 'wan3.0-video');
  assert.deepEqual(f.state.quoteContractChecks[0], { items: [{ modality: 'video', calls: 1, model: 'wan3.0-video', durationSeconds: 20, resolution: '1080P' }] });
  assert.equal(quoteCalls(f).length, 1);
});

test('pinned image-01 Reference keeps the ordinary image quote route instead of the Seedream multi-image route', async t => {
  const request = { ...imageRequest(), referenceInputs: [{ bindingId: binding, expectedRevision: 7 }], expectedReferenceModel: 'image-01', expectedBriefDigest: digest };
  const f = await fixture(t, { data: request });
  f.state.reference.capability = structuredClone(capRows.find(row => row.id === 'image.reference'));
  const plan = await prepareGenerationPlan(f.context);
  assert.equal(plan.capability.id, 'image.reference');
  assert.deepEqual(quoteCalls(f)[0].body.items, [{ modality: 'image', calls: 1, model: 'image-01', size: '1024x1024' }]);
  assert.equal(plan.quote.items[0].referenceImages, undefined);
  assert.equal(plan.request.referenceInputs[0].bindingId, binding);
});

test('Seedream referenceAssetIds still count actual declared images and cannot become a pinned image-01 price', async t => {
  const ids = ['10000000-0000-4000-8000-000000000006', '10000000-0000-4000-8000-000000000007'];
  const f = await fixture(t, { data: { ...imageRequest(), imageCapabilityId: 'image.multireference', referenceAssetIds: ids } });
  const plan = await prepareGenerationPlan(f.context);
  assert.equal(plan.capability.id, 'image.multireference');
  assert.deepEqual(quoteCalls(f)[0].body.items, [{ modality: 'image', calls: 1, model: 'doubao-seedream-5-0-pro-260628', size: '1024x1024', referenceImages: 2 }]);
  assert.deepEqual(plan.request.referenceAssetIds, ids);
});
