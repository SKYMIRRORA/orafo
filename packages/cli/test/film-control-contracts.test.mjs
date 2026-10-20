import test from 'node:test';
import assert from 'node:assert/strict';
import { findOperation } from '../src/catalog.mjs';
import { prepareOperationRequest } from '../src/contracts.mjs';

test('film fixture control topology is typed without rewriting the user command', () => {
  const id = '11111111-1111-4111-8111-111111111111';
  const projectId = '22222222-2222-4222-8222-222222222222';
  const branchId = '33333333-3333-4333-8333-333333333333';
  const actorId = '44444444-4444-4444-8444-444444444444';
  const workspaceId = '55555555-5555-4555-8555-555555555555';
  const operation = findOperation('POST /projects/{projectID}/commands');
  const lamp = { id: 'lamp', description: '固定门灯', placement: '门正上方', movable: false, initialState: 'off', allowedStates: ['off', 'on'] };
  const controller = { id: 'switch', description: '独立开关', placement: '门内右侧门框', movable: false, initialState: 'released', allowedStates: ['released', 'pressed'], controlsFixtureId: 'lamp' };
  const design = { schemaVersion: 1, kind: 'scene', visualStyle: '二维手绘', layout: '门向内敞开', lighting: '雨夜蓝色环境光', landmarks: [], fixtures: [lamp, controller] };
  const body = { commandId: id, correlationId: id, schemaVersion: 1, type: 'entity.update', workspaceId, projectId, branchId, actor: { kind: 'user', id: actorId }, scope: { entityIds: [id] }, expectedRevisions: { [id]: 1 }, payload: { id, properties: { filmContinuity: design } } };
  const original = structuredClone(body);
  assert.doesNotThrow(() => prepareOperationRequest(operation.operationId, { pathParameters: { projectID: projectId }, body }));
  assert.deepEqual(body, original);
  const legacy = structuredClone(body); delete legacy.payload.properties.filmContinuity.fixtures[1].controlsFixtureId;
  assert.doesNotThrow(() => prepareOperationRequest(operation.operationId, { pathParameters: { projectID: projectId }, body: legacy }));
  for (const value of [null, 1, '', 'a space', {}]) {
    const invalid = structuredClone(body); invalid.payload.properties.filmContinuity.fixtures[1].controlsFixtureId = value;
    assert.throws(() => prepareOperationRequest(operation.operationId, { pathParameters: { projectID: projectId }, body: invalid }), error => error.code === 'contract_violation');
  }
  // Same-scene existence, self/cycle and direct-controller action semantics
  // are server domain fences, verified by real PG/HTTP tests, not inferred by
  // this offline JSON schema contract.
});
