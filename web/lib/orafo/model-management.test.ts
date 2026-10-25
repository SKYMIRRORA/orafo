import { describe, expect, it } from 'vitest';
import { OrafoApiError } from './http';
import { editableModel, modelManagementError, modelSaveKey, modelSaveRejectedBeforeWrite, parsePendingModelSave, type ModelMetadataSave } from './model-management';
import type { ManagedModel } from './model-catalog';

const request: ModelMetadataSave = { commandId: 'd694399e-a0e2-49a9-978f-f73c6ad040fa', expectedRevision: 3, statusOnly: false, metadata: { id: 'image-01', revision: 3, name: '保留名称', summary: '保留说明', tags: '人物', modality: 'image', vendor: 'minimax', status: 0, endpoint: '', upstream: '' } };
const failure = (status: number) => new OrafoApiError(status, { code: 'fixture', message: 'upstream http://private.test?apiKey=never-display' });

describe('model management durable command identity', () => {
  it('round-trips the exact request and separates workspace and actor journals', () => {
    expect(parsePendingModelSave(JSON.stringify(request))).toEqual(request);
    expect(modelSaveKey('a', 'u')).not.toBe(modelSaveKey('b', 'u'));
    expect(modelSaveKey('a', 'u')).not.toBe(modelSaveKey('a', 'v'));
  });
  it('refuses malformed command IDs, mismatched revisions and incomplete old storage', () => {
    expect(parsePendingModelSave('{')).toBeNull();
    for (const value of [{ ...request, commandId: '-'.repeat(36) }, { ...request, expectedRevision: 4 }, { ...request, metadata: { ...request.metadata, tags: null } }, { ...request, metadata: { ...request.metadata, status: 7 } }]) expect(parsePendingModelSave(JSON.stringify(value))).toBeNull();
  });
  it('only clears a fresh explicitly rejected command; retries and unknown writes retain the original ID', () => {
    for (const status of [400, 401, 403, 409]) {
      expect(modelSaveRejectedBeforeWrite('save', failure(status))).toBe(true);
      expect(modelSaveRejectedBeforeWrite('retry', failure(status))).toBe(false);
      expect(modelSaveRejectedBeforeWrite('recover', failure(status))).toBe(false);
    }
    for (const status of [0, 408, 429, 500, 503]) expect(modelSaveRejectedBeforeWrite('save', failure(status))).toBe(false);
    expect(modelSaveRejectedBeforeWrite('save', new Error('unknown'))).toBe(false);
  });
  it('does not surface credentials, URLs or raw transport errors in management failures', () => {
    for (const error of [failure(400), failure(403), failure(409), failure(404), failure(503), new Error('secret')]) {
      expect(modelManagementError(error)).not.toMatch(/private\.test|apiKey|secret|upstream/);
    }
  });
  it('edits official presentation without creating a route and pins a custom upstream exactly', () => {
    const official = { id: 'image-01', revision: 2, modality: 'image', name: '名称', summary: '说明', tags: 'tag', status: 1, vendor: 'minimax', endpoints: ['image.generate'], patterns: ['image-01'] } as ManagedModel;
    expect(editableModel(official)).toMatchObject({ id: 'image-01', revision: 2, endpoint: '', upstream: '' });
    expect(editableModel({ ...official, id: 'custom', vendor: 'custom', patterns: ['studio-image'] })).toMatchObject({ endpoint: 'image.generate', upstream: 'studio-image' });
  });
});
