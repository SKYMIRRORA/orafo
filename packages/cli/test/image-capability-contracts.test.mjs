import test from 'node:test';
import assert from 'node:assert/strict';
import { findOperation, schemaRegistry } from '../src/catalog.mjs';
import { prepareOperationRequest } from '../src/contracts.mjs';

test('explicit ordinary image capability freezes only a selector and keeps the provider plan server owned', () => {
  const operation = findOperation('POST /runtime/runs');
  const base = { id: '11111111-1111-4111-8111-111111111111', projectId: '22222222-2222-4222-8222-222222222222', branchId: '33333333-3333-4333-8333-333333333333', targetObjectId: '44444444-4444-4444-8444-444444444444', goal: '角色正面参考', modality: 'image', mode: 'delegate', size: '864x1152', budget: { maxSteps: 1, maxImages: 1 }, imageCapabilityId: 'image.multireference' };
  for (const referenceAssetIds of [undefined, [], [base.id, base.projectId, base.branchId]]) {
    const body = { ...base, ...(referenceAssetIds ? { referenceAssetIds } : {}) };
    const before = structuredClone(body);
    assert.equal(prepareOperationRequest(operation.operationId, { body }).path, '/api/v1/runtime/runs');
    assert.deepEqual(body, before);
  }
  const legacy = { ...base }; delete legacy.imageCapabilityId;
  assert.doesNotThrow(() => prepareOperationRequest(operation.operationId, { body: legacy }));
  assert.doesNotThrow(() => prepareOperationRequest(operation.operationId, { body: { ...base, imageCapabilityId: 'image.generate' } }));
  for (const changes of [
    { imageCapabilityId: '' }, { imageCapabilityId: null }, { imageCapabilityId: 'image.edit' }, { imageCapabilityId: 1 },
    { modality: 'text' }, { mode: 'discuss' }, { budget: { maxImages: 2 } },
    { referenceAssetIds: [base.id, base.projectId, base.branchId, base.targetObjectId] },
    { imageCapabilityId: 'image.generate', referenceAssetIds: [base.id] },
    { imageEdit: {} }, { methodSelection: {} }, { text: { thinking: 'disabled' } },
    { imageReferencePlan: {} }, { imageCapabilityModel: 'injected' }, { imageCapabilityConfigurationId: 'a'.repeat(64) },
  ]) assert.throws(() => prepareOperationRequest(operation.operationId, { body: { ...base, ...changes } }), error => error.code === 'contract_violation');
  assert.deepEqual(schemaRegistry.RuntimeCreateRun.properties.imageCapabilityId.enum, ['image.generate', 'image.multireference']);
  for (const name of ['imageReferencePlan', 'imageCapabilityModel', 'imageCapabilityConfigurationId']) {
    assert.equal(schemaRegistry.RuntimeCreateRun.properties[name], undefined);
    assert.equal(schemaRegistry.RuntimeRun.properties[name].readOnly, true);
  }
});
