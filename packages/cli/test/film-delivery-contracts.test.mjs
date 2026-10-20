import test from 'node:test';
import assert from 'node:assert/strict';
import { findOperation, schemaRegistry } from '../src/catalog.mjs';
import { prepareOperationRequest, requiresFileOutput } from '../src/contracts.mjs';

const projectID = '11111111-1111-4111-8111-111111111111';
const exportID = '22222222-2222-4222-8222-222222222222';
const actorId = '33333333-3333-4333-8333-333333333333';
const workspaceId = '44444444-4444-4444-8444-444444444444';
const branchId = '55555555-5555-4555-8555-555555555555';
const expectedPlanDigest = 'a'.repeat(64);
const paths = { projectID, exportID };
const rejects = fn => assert.throws(fn, error => error.code === 'contract_violation' && error.exitCode === 2);

test('fixed render cancellation is discovered and preserves the V2/V3/V4 wire identity', () => {
  const operation = findOperation('POST /projects/{projectID}/render-legacy/{exportID}/cancel');
  assert.ok(operation?.registeredRoute);
  assert.equal(operation.source, 'openapi');
  for (const schemaVersion of [2, 3, 4]) {
    const body = { schemaVersion, actorId, workspaceId, branchId, expectedPlanDigest };
    const original = structuredClone(body);
    const request = prepareOperationRequest(operation.operationId, { pathParameters: paths, body });
    assert.equal(request.path, `/api/v1/projects/${projectID}/render-legacy/${exportID}/cancel`);
    assert.deepEqual(body, original);
    for (const key of Object.keys(body)) {
      const missing = { ...body }; delete missing[key];
      rejects(() => prepareOperationRequest(operation.operationId, { pathParameters: paths, body: missing }));
    }
  }
  for (const schemaVersion of [0, 1, 5, 6]) rejects(() => prepareOperationRequest(operation.operationId, { pathParameters: paths, body: { schemaVersion, actorId, workspaceId, branchId, expectedPlanDigest } }));
  rejects(() => prepareOperationRequest(operation.operationId, { pathParameters: paths, body: { schemaVersion: 2, actorId, workspaceId, branchId, expectedPlanDigest, cancelAll: true } }));
  for (const changes of [{ expectedPlanDigest: 'short' }, { expectedPlanDigest: 'A'.repeat(64) }, { actorId: 'not-a-uuid' }, { workspaceId: 'not-a-uuid' }, { branchId: 'not-a-uuid' }]) rejects(() => prepareOperationRequest(operation.operationId, { pathParameters: paths, body: { schemaVersion: 2, actorId, workspaceId, branchId, expectedPlanDigest, ...changes } }));
});

test('existing V5 cancellation keeps its four-field request instead of accepting legacy version fields', () => {
  const operation = findOperation('POST /projects/{projectID}/render/{exportID}/cancel');
  assert.ok(operation?.registeredRoute);
  const body = { actorId, workspaceId, branchId, expectedPlanDigest };
  assert.doesNotThrow(() => prepareOperationRequest(operation.operationId, { pathParameters: paths, body }));
  rejects(() => prepareOperationRequest(operation.operationId, { pathParameters: paths, body: { ...body, schemaVersion: 5 } }));
  rejects(() => prepareOperationRequest(operation.operationId, { pathParameters: paths, body: { ...body, expectedPlanDigest: 'short' } }));
});

test('fixed SRT is an original-export download with required branch and digest, not a current export request', () => {
  const operation = findOperation('GET /projects/{projectID}/render/{exportID}/subtitles');
  assert.ok(operation?.registeredRoute);
  assert.equal(requiresFileOutput(operation), true);
  assert.equal(operation.requestBody, null);
  const query = { branchId, expectedPlanDigest };
  const original = structuredClone(query);
  const request = prepareOperationRequest(operation.operationId, { pathParameters: paths, query, output: 'fixed.srt' });
  assert.equal(request.path, `/api/v1/projects/${projectID}/render/${exportID}/subtitles`);
  assert.deepEqual(query, original);
  assert.equal(request.method, 'GET');
  assert.throws(() => prepareOperationRequest(operation.operationId, { pathParameters: paths, query }), error => error.code === 'output_required' && error.exitCode === 2);
  for (const invalid of [{ branchId }, { expectedPlanDigest }, { ...query, expectedPlanDigest: 'short' }, { ...query, format: 'srt' }]) rejects(() => prepareOperationRequest(operation.operationId, { pathParameters: paths, query: invalid, output: 'fixed.srt' }));
});

test('fixed plan/render discovery retains all existing schema arms without mixing their plans', () => {
  for (const suffix of ['', '/v3', '/v4', '/v5', '/v6']) {
    const operation = findOperation(`GET /projects/{projectID}/render-plan${suffix}`);
    assert.ok(operation?.registeredRoute, suffix || 'v2');
    assert.doesNotThrow(() => prepareOperationRequest(operation.operationId, { pathParameters: { projectID }, query: { branchId, mode: 'final', width: 1920, height: 1080 } }));
  }
  const operation = findOperation('POST /projects/{projectID}/render');
  for (const schemaVersion of [2, 3, 4, 5, 6]) {
    const body = { id: exportID, schemaVersion, branchId, expectedPlanDigest, mode: 'final', width: 1920, height: 1080 };
    const original = structuredClone(body);
    assert.doesNotThrow(() => prepareOperationRequest(operation.operationId, { pathParameters: { projectID }, body }));
    assert.deepEqual(body, original);
    rejects(() => prepareOperationRequest(operation.operationId, { pathParameters: { projectID }, body: { ...body, renderPlan: {} } }));
  }
});

test('shot speaker UUID/null is published in the actual entity command schema', () => {
  const arm = schemaRegistry.Command.oneOf.find(schema => schema.properties?.type?.const === 'entity.update');
  const speaker = arm?.properties?.payload?.properties?.properties?.properties?.dialogueSpeakerId;
  assert.deepEqual(speaker, { anyOf: [{ type: 'string', format: 'uuid' }, { type: 'null' }] });
  const operation = findOperation('POST /projects/{projectID}/commands');
  const body = {
    commandId: exportID, type: 'entity.update', schemaVersion: 1, workspaceId, projectId: projectID, branchId,
    actor: { kind: 'user', id: actorId }, scope: { entityIds: [exportID] }, expectedRevisions: { [exportID]: 1 },
    payload: { id: exportID, properties: { durationSeconds: 5, notes: '跟着我。', dialogueSpeakerId: actorId } }, correlationId: exportID,
  };
  for (const dialogueSpeakerId of [actorId, null]) assert.doesNotThrow(() => prepareOperationRequest(operation.operationId, { pathParameters: { projectID }, body: { ...body, payload: { ...body.payload, properties: { ...body.payload.properties, dialogueSpeakerId } } } }));
  for (const dialogueSpeakerId of ['speaker', 12, {}]) rejects(() => prepareOperationRequest(operation.operationId, { pathParameters: { projectID }, body: { ...body, payload: { ...body.payload, properties: { ...body.payload.properties, dialogueSpeakerId } } } }));
});

test('frozen Brief text sections expose typed source boundaries without changing reference authority', () => {
  const brief = schemaRegistry.BriefInputSnapshot;
  assert.ok(brief.properties.references);
  assert.ok(brief.properties.revisions);
  assert.ok(!brief.required.includes('textSections'));
  const section = brief.properties.textSections.items;
  assert.equal(section.additionalProperties, false);
  assert.deepEqual(section.required, ['kind', 'text']);
  assert.deepEqual(Object.keys(section.properties).sort(), ['bindingId', 'kind', 'referenceSummary', 'text']);
  const reflected = schemaRegistry.RuntimeWorkflowSource_orafo_internal_domain_BriefTextSection;
  assert.deepEqual(reflected, section);
});

test('ordinary M3 text override is typed, optional and rejects undeclared controls before dispatch', () => {
  const operation = findOperation('POST /runtime/runs');
  const original = { id: exportID, projectId: projectID, branchId, goal: 'Film plan', modality: 'text', mode: 'delegate', budget: { maxSteps: 1, maxOutputTokens: 16384 }, text: { thinking: 'disabled' } };
  const request = prepareOperationRequest(operation.operationId, { body: original });
	assert.equal(request.path, '/api/v1/runtime/runs');
  assert.deepEqual(original.text, { thinking: 'disabled' });
  const legacy = { ...original }; delete legacy.text;
  assert.doesNotThrow(() => prepareOperationRequest(operation.operationId, { body: legacy }));
  for (const text of [{}, { thinking: 'adaptive' }, { thinking: 'enabled' }, { thinking: 1 }, { thinking: 'disabled', temperature: 0 }]) rejects(() => prepareOperationRequest(operation.operationId, { body: { ...original, text } }));
  for (const modality of ['image', 'speech', 'video']) rejects(() => prepareOperationRequest(operation.operationId, { body: { ...original, modality } }));
});
