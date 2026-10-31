import { api, OrafoApiError } from './http';
import type { Snapshot } from './types';

export type ProcessStep = {
  id: string; kind: 'command' | 'run' | 'event' | 'attempt'; sourceId: string;
  runId?: string; sequence?: number; time: string; title: string; state: string;
  objectIds: string[]; artifactIds: string[]; operation?: string; step?: number; detail?: string;
  /** A22-N04: original-receipt actor when proven. Omit/empty => unknown; never borrow viewer. */
  actorId?: string;
};
export type ProcessCoverage = {
  asOf: string; projectRevision: number; commandCount: number; runCount: number;
  eventCount: number; attemptCount: number; privateScope: 'current-author'; complete: boolean;
  omissions: string[]; runSequences: Record<string, number>;
};
export type ProcessPage = { items: ProcessStep[]; nextCursor?: string; watermark: ProcessCoverage };
export type CreationVersion = {
  id: string; name: string; branchId: string; projectRevision: number; digest: string;
  createdAt: string; coverage: ProcessCoverage; entryCount: number; assetCount: number;
};
export type CreationVersionDetail = {
  version: CreationVersion; items: ProcessStep[];
  objects: { id: string; kind: string; title: string; revision: number }[];
  assets: { id: string; name: string; mimeType: string; size: number; sha256: string }[];
};
export type CreationComparison = { leftId: string; rightId: string; added: string[]; removed: string[]; changed: string[]; processAdded: number };
export type CreationShareMode = 'result' | 'process';
export type PublicProcessManifest = {
  schemaVersion: 1; title: string; mode: CreationShareMode; versionDigest: string; createdAt: string;
  steps: ProcessStep[];
  media: { id: string; name: string; mimeType: string; size: number; sha256: string; path: string }[];
  omissions: string[];
};
export type CreationShare = {
  id: string; versionId: string; mode: CreationShareMode; state: 'prepared' | 'published' | 'revoked' | 'expired';
  digest: string; expiresAt: string; createdAt: string; manifest: PublicProcessManifest; url?: string;
};
export type SaveCreationVersion = { operationId: string; name: string; branchId: string; expectedRevision: number };
export type PrepareCreationShare = { operationId: string; versionId: string; mode: CreationShareMode; assetIds: string[]; expiresAt: string };

/** A known API refusal allows a new basis; a lost response retains the original intent. */
export function isDefinitiveCreationRefusal(error: unknown): boolean {
  return error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && error.status !== 408;
}

const record = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);
const strings = (value: unknown): value is string[] => Array.isArray(value) && value.every(item => typeof item === 'string');
const text = (value: unknown): value is string => typeof value === 'string';
const count = (value: unknown): value is number => Number.isSafeInteger(value) && Number(value) >= 0;
const bad = () => new Error('创作记录响应无效，请刷新核对。');
const part = (id: string) => { if (!id || id.length > 128) throw new Error('创作记录范围无效。'); return encodeURIComponent(id); };
const base = (projectId: string) => `/projects/${part(projectId)}`;
function isStep(value: unknown): value is ProcessStep {
  if (!(record(value) && text(value.id) && !!value.id && ['command', 'run', 'event', 'attempt'].includes(String(value.kind)) && text(value.sourceId) && text(value.time) && text(value.title) && text(value.state) && strings(value.objectIds) && strings(value.artifactIds))) return false;
  // A22-N04: optional actorId from original receipt only; absence stays valid (unknown, not viewer).
  if (value.actorId !== undefined && !text(value.actorId)) return false;
  return true;
}
function isCoverage(value: unknown): value is ProcessCoverage {
  return record(value) && text(value.asOf) && count(value.projectRevision) && value.privateScope === 'current-author' && typeof value.complete === 'boolean' && strings(value.omissions) && ['commandCount', 'runCount', 'eventCount', 'attemptCount'].every(key => count(value[key])) && record(value.runSequences);
}
function isVersion(value: unknown): value is CreationVersion {
  return record(value) && text(value.id) && text(value.name) && text(value.branchId) && count(value.projectRevision) && text(value.digest) && text(value.createdAt) && count(value.entryCount) && count(value.assetCount) && isCoverage(value.coverage);
}
function isShare(value: unknown): value is CreationShare {
  if (!record(value) || !text(value.id) || !text(value.versionId) || !['result', 'process'].includes(String(value.mode)) || !['prepared', 'published', 'revoked', 'expired'].includes(String(value.state)) || !text(value.digest) || !text(value.expiresAt) || !text(value.createdAt)) return false;
  const m = value.manifest;
  return record(m) && m.schemaVersion === 1 && m.mode === value.mode && text(m.title) && text(m.versionDigest) && text(m.createdAt) && Array.isArray(m.steps) && m.steps.every(isStep) && strings(m.omissions) && Array.isArray(m.media) && m.media.every(media => record(media) && text(media.id) && text(media.name) && text(media.mimeType) && count(media.size) && text(media.sha256) && text(media.path));
}

export async function getCreationProcess(projectId: string, branchId: string, options: { cursor?: string; versionId?: string; limit?: number } = {}): Promise<ProcessPage> {
  if (!branchId || options.cursor && options.cursor.length > 4096 || options.limit !== undefined && (!Number.isInteger(options.limit) || options.limit < 1 || options.limit > 100)) throw new Error('创作记录分页参数无效。');
  const params = new URLSearchParams({ branchId, limit: String(options.limit ?? 50) });
  if (options.cursor) params.set('cursor', options.cursor);
  if (options.versionId) params.set('versionId', options.versionId);
  const value = await api.request<unknown>('GET', `${base(projectId)}/creation-process?${params}`);
  if (!record(value) || !Array.isArray(value.items) || !value.items.every(isStep) || !isCoverage(value.watermark) || value.nextCursor !== undefined && !text(value.nextCursor)) throw bad();
  return value as ProcessPage;
}

/** Pages belong to one frozen read. A stale cursor must never silently mix two histories. */
export function appendCreationProcess(current: ProcessPage, next: ProcessPage): ProcessPage {
  if (current.watermark.asOf !== next.watermark.asOf || current.watermark.projectRevision !== next.watermark.projectRevision) throw new Error('记录范围已变化，请刷新后继续读取。');
  if (next.nextCursor && next.nextCursor === current.nextCursor) throw new Error('记录分页没有推进，请刷新核对。');
  const identities = new Set(current.items.map(item => item.id));
  for (const item of next.items) { if (identities.has(item.id)) throw new Error('记录分页出现重复身份，请刷新核对。'); identities.add(item.id); }
  return { ...next, items: [...current.items, ...next.items] };
}

export async function listCreationVersions(projectId: string, branchId: string): Promise<CreationVersion[]> {
  const value = await api.request<unknown>('GET', `${base(projectId)}/creation-versions?${new URLSearchParams({ branchId })}`);
  if (!record(value) || !Array.isArray(value.items) || !value.items.every(row => isVersion(row) && row.branchId === branchId)) throw bad();
  return value.items as CreationVersion[];
}

/** The callback flushes edits and GETs the server snapshot. Cached UI state is never accepted. */
export async function prepareCreationVersionSave(projectId: string, branchId: string, name: string, operationId: string, save: () => Promise<Snapshot>, isCurrent: () => boolean): Promise<SaveCreationVersion> {
  if (!name.trim() || [...name.trim()].length > 80) throw new Error('版本名称请填写 1–80 字。');
  const snapshot = await save();
  if (!isCurrent()) throw new Error('项目已切换，本次没有保存版本。');
  if (snapshot.project.id !== projectId || snapshot.project.branchId !== branchId || !count(snapshot.project.revision)) throw new Error('保存范围不匹配，请刷新项目。');
  return { operationId, name: name.trim(), branchId, expectedRevision: snapshot.project.revision };
}
export async function saveCreationVersion(projectId: string, request: SaveCreationVersion): Promise<CreationVersion> {
  const value = await api.request<unknown>('POST', `${base(projectId)}/creation-versions`, request);
  if (!isVersion(value) || value.branchId !== request.branchId || value.projectRevision !== request.expectedRevision) throw bad();
  return value;
}
export async function getCreationVersion(projectId: string, versionId: string, branchId: string): Promise<CreationVersionDetail> {
  const value = await api.request<unknown>('GET', `${base(projectId)}/creation-versions/${part(versionId)}`);
  if (!record(value) || !isVersion(value.version) || value.version.id !== versionId || value.version.branchId !== branchId || !Array.isArray(value.items) || !value.items.every(isStep) || !Array.isArray(value.objects) || !Array.isArray(value.assets)) throw bad();
  if (!value.objects.every(row => record(row) && text(row.id) && text(row.kind) && text(row.title) && count(row.revision)) || !value.assets.every(row => record(row) && text(row.id) && text(row.name) && text(row.mimeType) && count(row.size) && text(row.sha256))) throw bad();
  return value as CreationVersionDetail;
}
export async function compareCreationVersions(projectId: string, left: string, right: string): Promise<CreationComparison> {
  const value = await api.request<unknown>('GET', `${base(projectId)}/creation-versions/compare?${new URLSearchParams({ left, right })}`);
  if (!record(value) || value.leftId !== left || value.rightId !== right || !strings(value.added) || !strings(value.removed) || !strings(value.changed) || !count(value.processAdded)) throw bad();
  return value as CreationComparison;
}

export async function listCreationShares(projectId: string, branchId: string): Promise<CreationShare[]> {
  const value = await api.request<unknown>('GET', `${base(projectId)}/creation-shares?${new URLSearchParams({ branchId })}`);
  if (!record(value) || !Array.isArray(value.items) || !value.items.every(isShare)) throw bad();
  return value.items as CreationShare[];
}
export async function prepareCreationShare(projectId: string, request: PrepareCreationShare): Promise<CreationShare> {
  if (!['result', 'process'].includes(request.mode) || !Number.isFinite(Date.parse(request.expiresAt)) || !strings(request.assetIds)) throw new Error('分享设置无效。');
  const value = await api.request<unknown>('POST', `${base(projectId)}/creation-shares/prepare`, request);
  if (!isShare(value) || value.versionId !== request.versionId || value.mode !== request.mode || value.state !== 'prepared' || value.manifest.media.some(row => !request.assetIds.includes(row.id))) throw bad();
  return value;
}
export async function publishCreationShare(projectId: string, shareId: string, digest: string, operationId: string): Promise<CreationShare> {
  const value = await api.request<unknown>('POST', `${base(projectId)}/creation-shares/${part(shareId)}/publish`, { operationId, digest });
  if (!isShare(value) || value.id !== shareId || value.digest !== digest || value.state !== 'published') throw bad();
  return value;
}
export async function revokeCreationShare(projectId: string, shareId: string, operationId: string): Promise<CreationShare> {
  const value = await api.request<unknown>('POST', `${base(projectId)}/creation-shares/${part(shareId)}/revoke`, { operationId });
  if (!isShare(value) || value.id !== shareId || value.state !== 'revoked') throw bad();
  return value;
}
export function downloadCreationSharePackage(projectId: string, shareId: string) {
  return api.requestBlob('GET', `${base(projectId)}/creation-shares/${part(shareId)}/package`);
}
export function downloadCreationVersionArchive(projectId: string, versionId: string) {
  return api.requestBlob('GET', `${base(projectId)}/creation-versions/${part(versionId)}/archive`);
}
export async function copyCreationVersion(projectId: string, versionId: string, name: string, operationId: string): Promise<{ project: { id: string; branchId: string }; idMap: Record<string, string>; replayed: boolean; warnings: string[] }> {
  const value = await api.request<unknown>('POST', `${base(projectId)}/creation-versions/${part(versionId)}/copy`, { operationId, name });
  if (!record(value) || !record(value.project) || !text(value.project.id) || value.project.id === projectId || !text(value.project.branchId) || !record(value.idMap) || typeof value.replayed !== 'boolean' || !strings(value.warnings)) throw bad();
  return value as { project: { id: string; branchId: string }; idMap: Record<string, string>; replayed: boolean; warnings: string[] };
}

/** Only these fields are rendered in the public preview. No raw request or prompt dump. */
export function publicCreationPreview(manifest: PublicProcessManifest) {
  return {
    title: manifest.title, mode: manifest.mode,
    steps: manifest.mode === 'process' ? manifest.steps.map(step => ({ id: step.id, title: step.title, state: step.state, time: step.time, operation: step.operation, kind: step.kind })) : [],
    media: manifest.media.map(media => ({ id: media.id, name: media.name, mimeType: media.mimeType, size: media.size })),
    omissions: manifest.omissions,
  };
}

export function creationShareUrl(url: string | undefined): string | null {
  if (!url) return null;
  // The API returns a same-origin bearer link. No external redirects or script URLs.
  if (/^\/api\/v1\/creation-shares\/[A-Za-z0-9_-]+$/.test(url)) return url;
  return null;
}
