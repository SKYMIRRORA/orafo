import type { ManagedModel, ModelDesk } from './model-catalog';
import { OrafoApiError } from './http';

export type ModelMetadata = { id: string; revision: number; modality: string; name: string; summary: string; tags: string; status: number; vendor: string; endpoint: string; upstream: string };
export type ModelManagementView = { desk: ModelDesk; missingMetadata: ModelMetadata[] };
export type ModelMetadataSave = { commandId: string; expectedRevision: number; statusOnly: boolean; metadata: ModelMetadata };

export function parseModelMetadataDraft(value: unknown): ModelMetadata | null {
  if (!value || typeof value !== 'object') return null;
  const row = value as ModelMetadata;
  if (!['id', 'modality', 'name', 'summary', 'tags', 'vendor', 'endpoint', 'upstream'].every(key => typeof row[key as keyof ModelMetadata] === 'string') || !row.id || !Number.isSafeInteger(row.revision) || row.revision < 0 || ![0, 1].includes(row.status)) return null;
  if (row.name.length > 120 || row.summary.length > 2000 || row.tags.length > 300) return null;
  return { id: row.id, revision: row.revision, modality: row.modality, name: row.name, summary: row.summary, tags: row.tags, status: row.status, vendor: row.vendor, endpoint: row.endpoint, upstream: row.upstream };
}

export function editableModel(row: ManagedModel): ModelMetadata {
  const custom = row.vendor === 'custom';
  return { id: row.id, revision: row.revision ?? 0, modality: row.modality, name: row.name, summary: row.summary, tags: row.tags, status: row.status, vendor: row.vendor, endpoint: custom ? row.endpoints[0] ?? '' : '', upstream: custom ? row.patterns?.[0] ?? row.upstream ?? '' : '' };
}

export function modelSaveKey(workspace: string, actor: string) { return `orafo:model-metadata-pending:v1:${workspace}:${actor}`; }

export function parsePendingModelSave(raw: string | null): ModelMetadataSave | null {
  if (!raw) return null;
  try {
    const value = JSON.parse(raw) as ModelMetadataSave;
    if (typeof value.commandId !== 'string' || !/^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(value.commandId) || !Number.isSafeInteger(value.expectedRevision) || value.expectedRevision < 0 || typeof value.statusOnly !== 'boolean' || !value.metadata || value.metadata.revision !== value.expectedRevision) return null;
    const row = value.metadata;
    if (!['id', 'name', 'summary', 'tags', 'vendor', 'endpoint', 'upstream'].every(field => typeof row[field as keyof ModelMetadata] === 'string') || !row.id || !row.name || !['image', 'video', 'audio', 'text', 'dictation', 'transcription', 'decision'].includes(row.modality) || ![0, 1].includes(row.status)) return null;
    return value;
  } catch { return null; }
}

// Only a fresh command's explicit rejection establishes that this newly chosen
// ID did not save. A retry or query can never discard an earlier unknown write.
export function modelSaveRejectedBeforeWrite(action: 'save' | 'recover' | 'retry', error: unknown): boolean {
  return action === 'save' && error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && ![408, 429].includes(error.status);
}

export function modelManagementError(error: unknown): string {
  if (error instanceof OrafoApiError) {
    if (error.status === 409) return '模型资料或原保存命令有变化，请刷新核对原请求与当前版本。';
    if (error.status === 401 || error.status === 403) return '当前开发者权限暂不可用，请先核对登录身份；未确认的原请求继续按原ID查询。';
    if (error.status === 400) return '模型资料不完整或版本无效，请核对后再保存。';
    if (error.status === 404) return '原保存结果暂未找到，请保留原ID查询，或明确使用同一ID重新提交。';
  }
  return '模型资料暂时无法确认，请保留原保存ID核对。';
}
