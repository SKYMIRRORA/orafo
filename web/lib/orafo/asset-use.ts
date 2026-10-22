import { api } from './http';
import type { Session } from './types';

export type AssetUseValues = {
  schemaVersion: 1; sourceName: string; sourceUrl: string; creator: string; sourceNotes: string;
  proofs: { id: string; title: string; text: string; url: string }[];
  purposes: { mode: 'unspecified' | 'unrestricted' | 'only'; values: ('internal_review' | 'client_delivery' | 'public_distribution')[] };
  commercialUse: 'unspecified' | 'allowed' | 'forbidden'; originalDistribution: 'unspecified' | 'allowed' | 'forbidden';
  validFrom: string; expiry: { mode: 'unspecified' | 'none' | 'at'; at: string }; timeZone: string; restrictionsText: string;
};
export type AssetUseRecord = {
  id: string; workspaceId: string; projectId: string; assetId: string; sha256: string; size: number; revision: number;
  values: AssetUseValues; valuesDigest: string; registeredBy: string; registeredAt: string; updatedAt: string;
  importedPending: boolean; sourceAudit: unknown[];
};
export type AssetUseScope = { workspaceId: string; userId: string; projectId: string; branchId: string; assetId: string };
export type AssetUseIntent = AssetUseScope & { commandId: string };
const obj = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);
const str = (value: unknown): value is string => typeof value === 'string';
const choice = (value: unknown, options: string[]) => str(value) && options.includes(value);
const id = (value: string) => { if (!value || value.length > 128) throw new Error('素材使用记录范围无效'); return encodeURIComponent(value); };
const base = (project: string, asset: string) => `/projects/${id(project)}/assets/${id(asset)}/use-record`;
export function isAssetUseValues(value: unknown): value is AssetUseValues {
  if (!obj(value) || value.schemaVersion !== 1 || !['sourceName', 'sourceUrl', 'creator', 'sourceNotes', 'validFrom', 'timeZone', 'restrictionsText'].every(key => str(value[key])) || !Array.isArray(value.proofs) || value.proofs.length > 10 || !value.proofs.every(proof => obj(proof) && ['id', 'title', 'text', 'url'].every(key => str(proof[key])))) return false;
  return obj(value.purposes) && choice(value.purposes.mode, ['unspecified', 'unrestricted', 'only']) && Array.isArray(value.purposes.values) && value.purposes.values.every(purpose => choice(purpose, ['internal_review', 'client_delivery', 'public_distribution'])) && choice(value.commercialUse, ['unspecified', 'allowed', 'forbidden']) && choice(value.originalDistribution, ['unspecified', 'allowed', 'forbidden']) && obj(value.expiry) && choice(value.expiry.mode, ['unspecified', 'none', 'at']) && str(value.expiry.at);
}
export function unknownAssetUseValues(): AssetUseValues {
  return { schemaVersion: 1, sourceName: '', sourceUrl: '', creator: '', sourceNotes: '', proofs: [], purposes: { mode: 'unspecified', values: [] }, commercialUse: 'unspecified', originalDistribution: 'unspecified', validFrom: '', expiry: { mode: 'unspecified', at: '' }, timeZone: '', restrictionsText: '' };
}
export async function readAssetUse(scope: AssetUseScope): Promise<AssetUseRecord> {
  const value = await api.request<unknown>('GET', `${base(scope.projectId, scope.assetId)}?${new URLSearchParams({ branchId: scope.branchId })}`);
  const row = obj(value) ? value.record : null;
  if (!obj(row) || !str(row.id) || row.workspaceId !== scope.workspaceId || row.projectId !== scope.projectId || row.assetId !== scope.assetId || !Number.isSafeInteger(row.revision) || Number(row.revision) < 1 || !isAssetUseValues(row.values) || !Array.isArray(row.sourceAudit) || typeof row.importedPending !== 'boolean') throw new Error('素材使用记录响应无效，未载入其他范围的记录');
  return row as AssetUseRecord;
}
export function assetUseCommand(scope: AssetUseScope, record: AssetUseRecord, values: AssetUseValues, reason: string, confirmImported: boolean, commandId: string, correlationId: string) {
  if (record.workspaceId !== scope.workspaceId || record.projectId !== scope.projectId || record.assetId !== scope.assetId || !reason.trim() || [...reason.trim()].length > 1000 || !isAssetUseValues(values)) throw new Error('请核对当前素材并填写本次修改原因');
  return { commandId, type: 'assetUse.save' as const, schemaVersion: 1, workspaceId: scope.workspaceId, projectId: scope.projectId, branchId: scope.branchId, actor: { kind: 'user', id: scope.userId }, scope: { assetIds: [scope.assetId], entityIds: [] }, expectedRevisions: { [record.id]: record.revision }, payload: { assetId: scope.assetId, values, reason: reason.trim(), confirmImported }, correlationId };
}
export async function saveAssetUse(scope: AssetUseScope, command: ReturnType<typeof assetUseCommand>) {
  if (command.projectId !== scope.projectId || command.branchId !== scope.branchId || command.workspaceId !== scope.workspaceId || command.actor.id !== scope.userId || command.payload.assetId !== scope.assetId) throw new Error('使用条件保存范围已变化');
  const value = await api.request<{ commandId: string }>('POST', `${base(scope.projectId, scope.assetId)}/commands`, command);
  if (value.commandId !== command.commandId) throw new Error('原保存回执身份不符，请核对');
  return value;
}
export async function readAssetUseReceipt(intent: AssetUseIntent) {
  const value = await api.request<unknown>('GET', `${base(intent.projectId, intent.assetId)}/commands/${id(intent.commandId)}?${new URLSearchParams({ branchId: intent.branchId })}`);
  if (!obj(value) || value.commandId !== intent.commandId || value.actorId !== intent.userId || value.branchId !== intent.branchId || value.assetId !== intent.assetId || value.type !== 'assetUse.save') throw new Error('原保存回执范围不符，请继续核对');
  return value;
}
export function assetUseScope(session: Session, projectId: string, branchId: string, assetId: string): AssetUseScope { return { workspaceId: session.workspace.id, userId: session.user.id, projectId, branchId, assetId }; }
export const assetUseIntentKey = (scope: AssetUseScope) => `orafo.assetUse.pending.${scope.workspaceId}:${scope.userId}:${scope.projectId}:${scope.branchId}:${scope.assetId}`;
export function readAssetUseIntent(value: string | null, scope: AssetUseScope): AssetUseIntent | null {
  if (!value || value.length > 2000) return null;
  try { const parsed = JSON.parse(value); return obj(parsed) && /^[0-9a-f-]{36}$/i.test(String(parsed.commandId)) && Object.entries(scope).every(([key, item]) => parsed[key] === item) ? { ...scope, commandId: String(parsed.commandId) } : null; } catch { return null; }
}

function zoneParts(date: Date, zone: string) {
  const parts = new Intl.DateTimeFormat('en-CA', { timeZone: zone, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' }).formatToParts(date);
  const get = (type: string) => parts.find(part => part.type === type)?.value ?? '';
  return `${get('year')}-${get('month')}-${get('day')}T${get('hour')}:${get('minute')}:${get('second')}`;
}
/** Keeps a chosen instant while presenting the exact offset for its selected IANA zone. */
export function displayAssetUseInstant(instant: string, zone: string) { if (!instant) return ''; return zoneParts(new Date(instant), zone).slice(0, 16); }
export function assetUseInstant(local: string, zone: string): string {
  if (!local) return '';
  if (!/^\d{4}-\d\d-\d\dT\d\d:\d\d$/.test(local)) throw new Error('请选择完整日期与时间');
  const wall = `${local}:00`, guess = Date.parse(`${wall}Z`), offsets = new Set<number>();
  if (!Number.isFinite(guess)) throw new Error('日期时间无效');
  for (let hours = -36; hours <= 36; hours += 6) { const sample = new Date(guess + hours * 3600000); offsets.add(Date.parse(`${zoneParts(sample, zone)}Z`) - sample.getTime()); }
  const matches = [...offsets].map(offset => ({ offset, instant: new Date(guess - offset) })).filter(value => zoneParts(value.instant, zone) === wall);
  if (matches.length !== 1) throw new Error('这个时刻处在夏令时切换区间，请选择明确的其他时刻');
  const minutes = matches[0].offset / 60000, sign = minutes < 0 ? '-' : '+';
  return `${wall}${sign}${String(Math.floor(Math.abs(minutes) / 60)).padStart(2, '0')}:${String(Math.abs(minutes) % 60).padStart(2, '0')}`;
}
