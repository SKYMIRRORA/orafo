import assert from 'node:assert/strict';
import test from 'node:test';
import { handleWorkflow, workflowOptions, workflowBooleanOptions } from '../src/workflows.mjs';

const run = 'd7ec4af5-fb1f-4faa-b058-a2b744decd9d';
const project = '00000000-0000-4000-8000-000000000001';
const branch = '00000000-0000-4000-8000-000000000002';
const entity = '00000000-0000-4000-8000-000000000003';
const take = '00000000-0000-4000-8000-000000000004';
const oldTake = '00000000-0000-4000-8000-000000000005';
const referenceReview = { 'expected-reference-model': 'MiniMax-H3', 'expected-brief-digest': 'a'.repeat(64) };
const snapshot = {
  project: { id: project, branchId: branch },
  entities: [{ id: entity, revision: 9, type: 'shot', properties: { notes: 'keep the line', duration: 4 } }],
  takes: [{ id: take, entityId: entity, assetId: 'asset', revision: 3, selected: false }, { id: oldTake, entityId: entity, assetId: 'asset', revision: 5, selected: true }],
  assets: [{ id: 'asset', mimeType: 'image/png' }],
};
const capabilities = { capabilities: [
  { id: 'text.generate', available: true },
  { id: 'image.generate', available: true },
  { id: 'image.multireference', available: true },
  { id: 'image.edit', available: true },
  { id: 'video.generate', model: 'MiniMax-H3', available: true, parameters: { durationSeconds: { minimum: 4, maximum: 15, default: 4 }, ratio: { default: '16:9', options: ['16:9', '9:16'] }, resolution: { options: ['768P', '2K'] } } },
  { id: 'video.first_frame', model: 'MiniMax-H3', available: true, parameters: { ratio: { default: 'adaptive', options: ['adaptive'] } } },
  { id: 'audio.tts', available: true, parameters: { voice: { default: 'Live voice' } } },
] };

function fixture(options = {}, respond) {
  const calls = [];
  return {
    calls,
    options,
    readJSON: async value => typeof value === 'string' ? JSON.parse(value) : value,
    client: { request: async (method, path, input = {}) => {
      const call = { method, path, ...input };
      calls.push(call);
      if (respond) return respond(call, calls);
      if (path === '/runtime/capabilities') return capabilities;
      if (path === `/projects/${project}`) return structuredClone(snapshot);
      if (path === '/auth/session') return { workspace: { id: 'workspace' }, user: { id: 'actor' } };
      if (path === '/runtime/runs' && method === 'POST') return { ...input.body, scope: { projectId: input.body.projectId, branchId: input.body.branchId, ...(input.body.targetObjectId ? { objectIds: [input.body.targetObjectId] } : {}) }, state: 'queued', planRevision: 1 };
      if (path === '/runtime/runs' && method === 'GET') return { runs: [] };
      return { recorded: true };
    } },
  };
}

test('projects use the actual endpoints and stable create operation identity', async () => {
  const context = fixture({ name: 'Agent film', 'operation-id': run });
  assert.equal((await handleWorkflow(['projects', 'create'], context)).handled, true);
  assert.deepEqual(context.calls[0], { method: 'POST', path: '/projects', body: { name: 'Agent film', kind: 'narrative', description: '' }, headers: { 'Idempotency-Key': run } });
  await handleWorkflow(['projects', 'get', project], context);
  await handleWorkflow(['projects', 'receipt', run], context);
  assert.equal(context.calls[1].path, `/projects/${project}`);
  assert.equal(context.calls[2].path, `/project-creation-requests/${run}`);
});

test('image shortcut creates one candidate run with exact scope, refs and budget', async () => {
  const context = fixture({ project, branch, entity, id: run, prompt: 'Rain on a quiet street', size: '1536x864', 'reference-asset-ids': '["a","b"]' });
  const out = await handleWorkflow(['generate', 'image'], context);
  assert.equal(out.data.id, run);
  const posts = context.calls.filter(call => call.method === 'POST');
  assert.equal(posts.length, 1);
  assert.deepEqual(posts[0].body, { id: run, projectId: project, branchId: branch, targetObjectId: entity, goal: 'Rain on a quiet street', modality: 'image', mode: 'delegate', budget: { maxSteps: 1, maxImages: 1 }, size: '1536x864', referenceAssetIds: ['a', 'b'] });
  assert.equal(context.calls.some(call => call.path.includes('/commands')), false);
});

test('runtime raw data preserves all backend fields and bypasses guessed capability recipes', async () => {
  const body = { id: run, projectId: project, goal: 'Write', modality: 'text', promptSelection: { id: 'existing-pin' }, budget: { maxSteps: 1 } };
  const context = fixture({ data: JSON.stringify(body) });
  await handleWorkflow(['runtime', 'run'], context);
  assert.equal(context.calls.length, 1);
  assert.deepEqual(context.calls[0].body, body);
});

test('lost generation response is never resent and exposes the original recovery id', async () => {
  const lost = Object.assign(new Error('connection lost'), { code: 'NETWORK_ERROR' });
  const context = fixture({ data: JSON.stringify({ projectId: project, goal: 'Write', id: run }) }, () => { throw lost; });
  await assert.rejects(handleWorkflow(['runtime', 'run'], context), error => error === lost && error.details.runId === run && error.details.resumeCommand.includes(run));
  assert.equal(context.calls.length, 1);
});

test('speech uses the live voice and exact text without adopting it', async () => {
  const context = fixture({ project, entity, text: '  你好，世界。  ', id: run });
  await handleWorkflow(['generate', 'audio'], context);
  const body = context.calls.find(call => call.method === 'POST').body;
  assert.equal(body.modality, 'speech');
  assert.deepEqual(body.speech, { text: '  你好，世界。  ', voice: 'Live voice', language: 'Chinese' });
  assert.deepEqual(body.budget, { maxSteps: 1, maxAudio: 1 });
  assert.equal(context.calls.filter(call => call.method === 'POST').length, 1);
});

test('speech cannot invent a default voice or truncate a long line', async () => {
  const context = fixture({ project, branch, text: 'hello' }, call => call.path === '/runtime/capabilities' ? { capabilities: [{ id: 'audio.tts', available: true }] } : {});
  await assert.rejects(handleWorkflow(['generate', 'speech'], context), /voice/);
  assert.equal(context.calls.some(call => call.method === 'POST'), false);
  await assert.rejects(handleWorkflow(['generate', 'speech'], fixture({ project, text: '😀'.repeat(601) })), /600/);
});

test('video preserves supplied controls and refuses adaptive without a pinned first frame', async () => {
  const context = fixture({ project, prompt: 'Move slowly', ratio: '9:16', duration: '6' });
  await handleWorkflow(['generate', 'video'], context);
  assert.deepEqual(context.calls.find(call => call.method === 'POST').body.video, { durationSeconds: 6, resolution: '768P', ratio: '9:16' });
  const blocked = fixture({ project, prompt: 'Move slowly', ratio: 'adaptive' });
  await assert.rejects(handleWorkflow(['generate', 'video'], blocked), /existing pinned referenceInputs/);
  assert.equal(blocked.calls.some(call => call.method === 'POST'), false);
  const invalid = fixture({ project, prompt: 'Move slowly', duration: '2' });
  await assert.rejects(handleWorkflow(['generate', 'video'], invalid), /range/);
});

test('first-frame video forwards existing binding revisions and uses its live ratio default', async () => {
  const context = fixture({ project, entity, prompt: 'Move slowly', ...referenceReview, 'reference-inputs': `[{"bindingId":"${take}","expectedRevision":7}]` });
  await handleWorkflow(['generate', 'video'], context);
  const body = context.calls.find(call => call.method === 'POST').body;
  assert.equal(body.video.ratio, 'adaptive');
  assert.deepEqual(body.referenceInputs, [{ bindingId: take, expectedRevision: 7 }]);
  assert.equal(body.targetObjectId, entity);
  assert.equal(body.expectedReferenceModel, 'MiniMax-H3');
  assert.equal(body.expectedBriefDigest, 'a'.repeat(64));
  assert.equal(context.calls.some(call => call.path.includes('/commands')), false);
});

test('pinned reference shortcuts require the exact caller-reviewed Go admission fields', async () => {
  // freezeReferenceRun in Go rejects missing target/model/digest before creating
  // a run. Reading live capability defaults alone cannot replace that review.
  const baseOptions = { project, branch, entity, prompt: 'Move', 'reference-inputs': `[{"bindingId":"${take}","expectedRevision":7}]`, ...referenceReview };
  for (const missing of ['entity', 'expected-reference-model', 'expected-brief-digest']) {
    const options = { ...baseOptions };
    delete options[missing];
    const context = fixture(options);
    await assert.rejects(handleWorkflow(['generate', 'video'], context), error => error.code === 'INVALID_ARGUMENT');
    assert.equal(context.calls.some(call => call.method === 'POST'), false);
    assert.equal(context.calls.some(call => call.path === '/runtime/reference-inputs'), false, 'The CLI must not silently refresh the reviewed source');
  }
  for (const changes of [
    { 'expected-brief-digest': 'bad-digest' }, { 'expected-reference-model': ' ' },
    { 'reference-inputs': '[]' }, { 'max-steps': '2' }, { mode: 'discuss' },
  ]) {
    const context = fixture({ ...baseOptions, ...changes });
    await assert.rejects(handleWorkflow(['generate', 'video'], context), error => error.code === 'INVALID_ARGUMENT');
    assert.equal(context.calls.some(call => call.method === 'POST'), false);
  }
  const changedModel = fixture({ ...baseOptions, 'expected-reference-model': 'stale-model' });
  await assert.rejects(handleWorkflow(['generate', 'video'], changedModel), error => error.code === 'REFERENCE_MODEL_CONFLICT');
  assert.equal(changedModel.calls.some(call => call.method === 'POST'), false);
});

test('reference review flags are refused when there is no matching pinned input', async () => {
  for (const modality of ['image', 'video']) {
    const context = fixture({ project, branch, entity, prompt: 'Draw', ...referenceReview });
    await assert.rejects(handleWorkflow(['generate', modality], context), /require nonempty --reference-inputs/);
    assert.equal(context.calls.some(call => call.method === 'POST'), false);
  }
});

test('raw pinned reference runs preserve the complete caller-reviewed admission body', async () => {
  const body = { id: run, projectId: project, branchId: branch, targetObjectId: entity, goal: 'Move', modality: 'video', mode: 'delegate', referenceInputs: [{ bindingId: take, expectedRevision: 7 }], expectedReferenceModel: 'MiniMax-H3', expectedBriefDigest: 'a'.repeat(64), budget: { maxSteps: 1, maxVideos: 1 }, video: { durationSeconds: 4, resolution: '768P', ratio: 'adaptive' } };
  const context = fixture({ data: JSON.stringify(body) });
  await handleWorkflow(['runtime', 'run'], context);
  assert.deepEqual(context.calls, [{ method: 'POST', path: '/runtime/runs', body }]);
});

test('image edit uses the protected closed recipe and unwraps no unrelated receipt fields', async () => {
  const context = fixture({ project, entity, prompt: 'Paint this corner', id: run, 'image-edit': '{"sourceAssetId":"a","sourceTakeId":"t","maskAssetId":"m"}' });
  await handleWorkflow(['generate', 'image'], context);
  const body = context.calls.find(call => call.method === 'POST').body;
  assert.equal(body.admissionVersion, 1);
  assert.match(body.sessionId, /^[0-9a-f-]{36}$/);
  assert.equal(body.sessionId, run);
  assert.deepEqual(body.budget, { maxSteps: 1, maxImages: 1, maxAudio: 0, maxVideos: 0, maxOutputTokens: 500, maxDurationSeconds: 900 });
  assert.equal(body.referenceAssetIds, undefined);
  assert.deepEqual(body.imageEdit, { sourceAssetId: 'a', sourceTakeId: 't', maskAssetId: 'm' });
});

test('wait polls GET only and returns the original run with text and artifacts', async () => {
  let reads = 0;
  const context = fixture({ 'wait-timeout': '100', 'poll-interval': '1' }, () => ({ id: run, state: ++reads === 1 ? 'queued' : 'succeeded', result: { text: 'Draft', artifactRefs: ['take:original'] } }));
  const out = await handleWorkflow(['runtime', 'wait', run], context);
  assert.equal(out.data.complete, true);
  assert.equal(out.data.run.result.text, 'Draft');
  assert.deepEqual(out.data.run.result.artifactRefs, ['take:original']);
  assert.ok(context.calls.every(call => call.method === 'GET' && call.path === `/runtime/runs/${run}`));
});

test('timer-overflow wait controls reject before any original Run request', async () => {
  for (const settings of [{ 'wait-timeout': 2147483648 }, { 'poll-interval': 2147483648 }, { 'wait-timeout': Number.MAX_SAFE_INTEGER, 'poll-interval': Number.MAX_SAFE_INTEGER }]) {
    const context = fixture(settings, () => ({ id: run, state: 'succeeded' }));
    await assert.rejects(handleWorkflow(['runtime', 'wait', run], context), error => error.code === 'INVALID_ARGUMENT');
    assert.equal(context.calls.length, 0);
  }
});

test('largest timer-safe wait controls preserve the exact original Run', async () => {
  const context = fixture({ 'wait-timeout': 2147483647, 'poll-interval': 2147483647 }, () => ({ id: run, state: 'succeeded' }));
  const out = await handleWorkflow(['runtime', 'wait', run], context);
  assert.equal(out.data.complete, true);
  assert.equal(out.data.run.id, run);
  assert.deepEqual(context.calls.map(({ method, path }) => ({ method, path })), [{ method: 'GET', path: `/runtime/runs/${run}` }]);
});

test('wait timeout and unknown external outcome remain recoverable without writes', async () => {
  const context = fixture({ 'wait-timeout': '0' }, () => ({ id: run, state: 'running' }));
  await assert.rejects(handleWorkflow(['runtime', 'wait', run], context), error => error.code === 'RUN_WAIT_TIMEOUT' && error.details.runId === run);
  assert.equal(context.calls.length, 1);
  const unknown = fixture({}, () => ({ id: run, state: 'waiting_external', reason: 'PROVIDER_OUTCOME_UNKNOWN' }));
  const out = await handleWorkflow(['runtime', 'wait', run], unknown);
  assert.equal(out.data.needsAttention, true);
  assert.equal(out.data.complete, false);
  assert.equal(unknown.calls.length, 1);
});

test('cancel fetches current plan revision and writes one stable input', async () => {
  const context = fixture({ 'message-id': run }, call => call.method === 'GET' ? { id: run, state: 'running', planRevision: 12 } : { accepted: true });
  await handleWorkflow(['runtime', 'cancel', run], context);
  assert.deepEqual(context.calls[1].body, { messageId: run, kind: 'cancel', expectedPlanRevision: 12 });
  assert.equal(context.calls[1].path, `/runtime/runs/${run}/inputs`);
});

test('explicit input plan revision is retained to preserve stale-write refusal', async () => {
  const context = fixture({ data: '{"kind":"resume","expectedPlanRevision":2,"messageId":"original"}' });
  await handleWorkflow(['runtime', 'input', run], context);
  assert.equal(context.calls.length, 1);
  assert.equal(context.calls[0].body.expectedPlanRevision, 2);
});

test('candidate adoption uses live take and entity revisions and the real user identity', async () => {
  const context = fixture({ project, 'command-id': run });
  await handleWorkflow(['candidates', 'select', take], context);
  const body = context.calls.find(call => call.method === 'POST').body;
  assert.equal(body.type, 'take.select');
  assert.equal(body.branchId, branch);
  assert.deepEqual(body.actor, { kind: 'user', id: 'actor' });
  assert.deepEqual(body.scope, { entityIds: [entity] });
  assert.deepEqual(body.expectedRevisions, { [entity]: 9, [take]: 3 });
  assert.deepEqual(body.payload, { id: take });
});

test('unadoption includes the revisions of every selected take', async () => {
  const context = fixture({ project, entity });
  await handleWorkflow(['candidates', 'clear'], context);
  const body = context.calls.find(call => call.method === 'POST').body;
  assert.equal(body.type, 'take.clear');
  assert.deepEqual(body.expectedRevisions, { [entity]: 9, [oldTake]: 5 });
});

test('entity properties patch preserves unrelated shot properties', async () => {
  const context = fixture({ project, entity, properties: '{"duration":8}', title: 'Changed' });
  await handleWorkflow(['entities', 'update'], context);
  const body = context.calls.find(call => call.method === 'POST').body;
  assert.deepEqual(body.payload.properties, { notes: 'keep the line', duration: 8 });
  assert.deepEqual(body.expectedRevisions, { [entity]: 9 });
});

test('raw commands preserve explicit branch, actor, scope, revisions and lease proofs', async () => {
  const body = { type: 'timeline.edit', commandId: run, correlationId: run, schemaVersion: 1, projectId: project, branchId: branch, workspaceId: 'workspace', actor: { kind: 'user', id: 'actor' }, scope: { entityIds: [], usageIds: ['clip'] }, expectedRevisions: { clip: 3 }, payload: { changes: [] }, editLeases: [{ token: 'proof' }] };
  const context = fixture({ data: JSON.stringify(body) });
  await handleWorkflow(['commands', 'send'], context);
  assert.equal(context.calls.length, 1);
  assert.deepEqual(context.calls[0].body, body);
});

test('unknown groups and actions are not swallowed and flag metadata includes booleans', async () => {
  const context = fixture();
  assert.deepEqual(await handleWorkflow(['unrelated', 'list'], context), { handled: false });
  assert.deepEqual(await handleWorkflow(['runtime', 'unrelated'], context), { handled: false });
  assert.ok(workflowOptions.includes('reference-inputs'));
  assert.deepEqual(workflowBooleanOptions, ['wait', 'replace-selected']);
});

test('default run listing resolves and pins the project branch instead of querying every branch', async () => {
  const context = fixture({ project });
  await handleWorkflow(['runtime', 'list'], context);
  assert.deepEqual(context.calls.map(call => [call.path, call.query]), [
    [`/projects/${project}`, {}], ['/runtime/runs', { projectId: project, branchId: branch }],
  ]);
  const explicit = fixture({ project, branch });
  await handleWorkflow(['runtime', 'list'], explicit);
  assert.deepEqual(explicit.calls, [{ method: 'GET', path: '/runtime/runs', query: { projectId: project, branchId: branch } }]);
});

test('generation without a branch pins the branch that was read before submission', async () => {
  const context = fixture({ project, prompt: 'Draft a scene', id: run });
  await handleWorkflow(['generate', 'text'], context);
  assert.equal(context.calls[0].path, `/projects/${project}`);
  assert.equal(context.calls.find(call => call.method === 'POST').body.branchId, branch);
});

test('snapshot scope mismatches cannot turn entity editing into a write on another branch', async () => {
  const context = fixture({ project, branch, entity, title: 'Changed' }, () => ({ ...structuredClone(snapshot), project: { id: project, branchId: 'another-branch' } }));
  await assert.rejects(handleWorkflow(['entities', 'update'], context), error => error.code === 'SCOPE_MISMATCH');
  assert.equal(context.calls.some(call => call.method === 'POST'), false);
});

test('a supplied project or branch constrains original run reads, events and control inputs', async () => {
  for (const action of ['get', 'inspect', 'wait', 'events', 'inputs', 'attempts', 'input', 'cancel']) {
    const context = fixture({ project, branch, kind: 'resume' }, () => ({ id: run, scope: { projectId: project, branchId: 'another-branch' }, state: 'succeeded', planRevision: 5 }));
    await assert.rejects(handleWorkflow(['runtime', action, run], context), error => error.code === 'SCOPE_MISMATCH' && error.details.runId === run);
    assert.deepEqual(context.calls.map(call => [call.method, call.path]), [['GET', `/runtime/runs/${run}`]]);
  }
});

test('failed and cancelled waits exit with errors while retaining the completed original run', async () => {
  for (const [state, code] of [['failed', 'RUN_FAILED'], ['cancelled', 'RUN_CANCELLED']]) {
    const context = fixture({}, () => ({ id: run, state, result: { text: 'partial output' } }));
    await assert.rejects(handleWorkflow(['runtime', 'wait', run], context), error => error.code === code && error.exitCode === 1 && error.details.complete === true && error.details.run.result.text === 'partial output' && error.details.runId === run);
    assert.equal(context.calls.length, 1);
  }
});

test('a failed generate --wait returns failure without creating a replacement run', async () => {
  const context = fixture({ project, branch, prompt: 'Draft a scene', id: run, wait: true }, call => call.method === 'POST' ? { id: run, scope: { projectId: project, branchId: branch }, state: 'failed' } : capabilities);
  await assert.rejects(handleWorkflow(['generate', 'text'], context), error => error.code === 'RUN_FAILED' && error.details.runId === run);
  assert.equal(context.calls.filter(call => call.method === 'POST').length, 1);
});

test('an interrupted wait lookup retains its original run recovery identity', async () => {
  const failure = Object.assign(new Error('network down'), { code: 'NETWORK_ERROR' });
  const context = fixture({}, () => { throw failure; });
  await assert.rejects(handleWorkflow(['runtime', 'wait', run], context), error => error === failure && error.details.runId === run && error.details.resumeCommand.includes(run));
  assert.equal(context.calls.length, 1);
});

test('entity --data properties use the same patch semantics as --properties', async () => {
  const context = fixture({ project, entity, data: '{"properties":{"duration":8}}' });
  await handleWorkflow(['entities', 'update'], context);
  assert.deepEqual(context.calls.find(call => call.method === 'POST').body.payload.properties, { notes: 'keep the line', duration: 8 });
});

test('entity payloads preserve caller ids and reject readonly fields, id mismatches and empty updates', async () => {
  const createdId = '00000000-0000-4000-8000-000000000006';
  const context = fixture({ project, data: JSON.stringify({ id: createdId, title: 'Stable create', type: 'shot' }) });
  await handleWorkflow(['entities', 'create'], context);
  const command = context.calls.find(call => call.method === 'POST').body;
  assert.equal(command.payload.id, createdId);
  assert.deepEqual(command.scope.entityIds, [createdId]);
  for (const options of [
    { data: '{"id":"another","title":"Oops"}' }, { data: '{"revision":99,"title":"Oops"}' },
    { data: '{"type":"text"}' }, { type: 'text' }, { data: '{}' }, { data: '{"properties":null}' },
  ]) {
    const invalid = fixture({ project, entity, ...options });
    await assert.rejects(handleWorkflow(['entities', 'update'], invalid), error => error.code === 'INVALID_ARGUMENT');
    assert.equal(invalid.calls.some(call => call.method === 'POST'), false);
  }
});

test('duplicate data fields and conflicting identities never silently choose a write value', async () => {
  for (const [args, options] of [
    [['projects', 'create'], { data: '{"name":"From JSON"}', name: 'From flag' }],
    [['entities', 'update'], { project, entity, data: '{"title":"From JSON"}', title: 'From flag' }],
    [['runtime', 'input', run], { data: '{"kind":"resume","expectedPlanRevision":2}', 'expected-plan-revision': '3' }],
    [['runtime', 'run'], { data: JSON.stringify({ id: run, projectId: project, goal: 'Write' }), id: 'another' }],
    [['commands', 'send'], { data: JSON.stringify({ projectId: project, branchId: branch, type: 'entity.update' }), project, branch: 'another' }],
    [['runtime', 'get', run], { id: 'another' }],
    [['entities', 'get', entity], { project, entity: 'another' }],
  ]) {
    const context = fixture(options);
    await assert.rejects(handleWorkflow(args, context), error => error.code === 'INVALID_ARGUMENT');
    assert.equal(context.calls.some(call => call.method === 'POST'), false);
  }
});

test('adopting speech cannot silently clear the existing picture selection', async () => {
  const respond = call => {
    if (call.path === `/projects/${project}`) {
      const saved = structuredClone(snapshot);
      saved.assets.push({ id: 'speech-asset', mimeType: 'audio/mpeg' });
      saved.takes[0].assetId = 'speech-asset';
      return saved;
    }
    return call.path === '/auth/session' ? { workspace: { id: 'workspace' }, user: { id: 'actor' } } : { recorded: true };
  };
  const protectedContext = fixture({ project }, respond);
  await assert.rejects(handleWorkflow(['candidates', 'select', take], protectedContext), error => error.code === 'SELECTION_REPLACEMENT_REQUIRED' && error.details.replacedTakeIds.includes(oldTake));
  assert.equal(protectedContext.calls.some(call => call.method === 'POST'), false);
  const explicit = fixture({ project, 'replace-selected': true }, respond);
  await handleWorkflow(['candidates', 'select', take], explicit);
  const posts = explicit.calls.filter(call => call.method === 'POST');
  assert.equal(posts.length, 1);
  assert.equal(posts[0].body.type, 'take.select');
});

test('a concurrent entity revision conflict is returned with the original command id and no retry', async () => {
  const conflict = Object.assign(new Error('revision changed'), { code: 'conflict' });
  const context = fixture({ project, entity, title: 'Draft edit', 'command-id': run }, call => {
    if (call.path === `/projects/${project}`) return structuredClone(snapshot);
    if (call.path === '/auth/session') return { workspace: { id: 'workspace' }, user: { id: 'actor' } };
    throw conflict;
  });
  await assert.rejects(handleWorkflow(['entities', 'update'], context), error => error === conflict && error.details.commandId === run && error.details.branchId === branch);
  const posts = context.calls.filter(call => call.method === 'POST');
  assert.equal(posts.length, 1);
  assert.deepEqual(posts[0].body.expectedRevisions, { [entity]: 9 });
});

test('image edit keeps its recovery recipe stable and refuses ignored custom budgets', async () => {
  const options = { project, branch, entity, id: run, prompt: 'Edit here', 'image-edit': '{"sourceAssetId":"a","sourceTakeId":"t","maskAssetId":"m"}' };
  const first = fixture(options), second = fixture(options);
  await handleWorkflow(['generate', 'image'], first);
  await handleWorkflow(['generate', 'image'], second);
  assert.deepEqual(first.calls.find(call => call.method === 'POST').body, second.calls.find(call => call.method === 'POST').body);
  const custom = fixture({ ...options, 'max-images': '3' });
  await assert.rejects(handleWorkflow(['generate', 'image'], custom), /fixed verified budget/);
  assert.equal(custom.calls.some(call => call.method === 'POST'), false);
});

test('invalid wait settings fail before generation can create a paid run', async () => {
  for (const settings of [{ 'wait-timeout': '-1' }, { 'poll-interval': '0' }, { 'wait-timeout': 'forever' }, { 'wait-timeout': '2147483648' }, { 'poll-interval': '2147483648' }]) {
    const context = fixture({ project, branch, prompt: 'Draft', wait: true, ...settings });
    await assert.rejects(handleWorkflow(['generate', 'text'], context), error => error.code === 'INVALID_ARGUMENT');
    assert.equal(context.calls.length, 0);
  }
});

test('empty target or branch options cannot silently broaden generation scope', async () => {
  for (const options of [{ entity: '' }, { entity: '   ' }, { branch: '' }, { branch: '   ' }]) {
    const context = fixture({ project, prompt: 'Draft', ...options });
    await assert.rejects(handleWorkflow(['generate', 'text'], context), error => error.code === 'INVALID_ARGUMENT');
    assert.equal(context.calls.some(call => call.method === 'POST'), false);
  }
});
