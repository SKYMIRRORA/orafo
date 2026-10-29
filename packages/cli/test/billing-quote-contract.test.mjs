import assert from 'node:assert/strict';
import test from 'node:test';
import { prepareOperationRequest } from '../src/contracts.mjs';

test('billing quote contracts admit configured models and complete handler bounds without claiming availability', () => {
  for (const item of [
    { modality: 'image', calls: 1, model: 'image-01', size: '1024x1024' },
    { modality: 'image', calls: 1, model: 'doubao-seedream-5-0-pro-250415', referenceImages: 3, size: '1536x864' },
    { modality: 'speech', calls: 1, model: 'qwen3-tts-flash', characters: 600 },
    { modality: 'speech', calls: 1, model: 'seed-audio-1.0', characters: 2000 },
    { modality: 'video', calls: 1, model: 'MiniMax-H3-Max', durationSeconds: 30, resolution: '480P' },
    { modality: 'video', calls: 1, model: 'doubao-seedance-2-5-260628', durationSeconds: 30, resolution: '1080p' },
  ]) {
    const body = { items: [item] };
    const request = prepareOperationRequest('post.billing.quote', { body });
    assert.equal(request.method, 'POST');
    assert.equal(request.path, '/api/v1/billing/quote');
    assert.deepEqual(body.items[0], item, 'Contract validation must not rewrite the proposed quote');
  }
  // These are structural acceptance cases, not a claim that every model has a
  // price, that long default speech is valid, or that generation is authorized.
  assert.doesNotThrow(() => prepareOperationRequest('post.billing.quote', { body: { items: [{ modality: 'image', calls: 1, model: 'not-priced' }] } }));
});

test('billing quote contract still rejects invalid types, references and outer structural limits', () => {
  for (const item of [
    { modality: 'speech', calls: 1, characters: 2001 },
    { modality: 'video', calls: 1, durationSeconds: 31, resolution: '768P' },
    { modality: 'video', calls: 1, durationSeconds: 5, resolution: 'arbitrary' },
    { modality: 'image', calls: 1, model: 12 },
    { modality: 'image', calls: 1, referenceImages: 4 },
    { modality: 'image', calls: 9 },
  ]) assert.throws(() => prepareOperationRequest('post.billing.quote', { body: { items: [item] } }), error => error.code === 'contract_violation');
});
