import { api, type Http } from '../http';

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const DECIMAL = /^(0|[1-9][0-9]*)$/;
export type CacheIdentity = { workspaceId: string; userId: string };
export type CacheScope = { schemaVersion: 1; authorityId: string; dataEpoch: string; workspaceId: string; actorId: string; accessEpoch: string; serverTime: string };

export function requireCacheId(value: unknown): string {
  if (typeof value !== 'string' || !UUID.test(value) || value === '00000000-0000-0000-0000-000000000000') throw new Error('缓存来源身份无法核对，请重新读取。');
  return value;
}
export function requireCacheRevision(value: unknown): string {
  if (typeof value !== 'string' || !DECIMAL.test(value)) throw new Error('草稿修订无法核对，请重新读取。');
  return value;
}
export function compareCacheRevision(a: string, b: string) { return a.length - b.length || (a < b ? -1 : a > b ? 1 : 0); }
export function cacheScopeKey(scope: CacheScope): string {
  return JSON.stringify([scope.authorityId, scope.dataEpoch, scope.workspaceId, scope.actorId, scope.accessEpoch]);
}
/** Stable original-operation namespace; membership changes still reauthorize reads. */
export function cacheScopeNamespace(scope: CacheScope): string {
  return [scope.authorityId, scope.dataEpoch, scope.workspaceId, scope.actorId].join(':');
}
export function parseCacheScope(value: unknown, identity: CacheIdentity): CacheScope {
  if (!value || typeof value !== 'object') throw new Error('无法核对当前数据服务。');
  const scope = value as CacheScope;
  if (scope.schemaVersion !== 1 || scope.workspaceId !== identity.workspaceId || scope.actorId !== identity.userId || typeof scope.serverTime !== 'string' || !Number.isFinite(Date.parse(scope.serverTime))) throw new Error('返回的数据服务不属于当前账号或工作室。');
  requireCacheId(scope.authorityId); requireCacheId(scope.workspaceId); requireCacheId(scope.actorId);
  requireCacheRevision(scope.dataEpoch); requireCacheRevision(scope.accessEpoch);
  if (scope.dataEpoch === '0') throw new Error('数据服务代际无法核对，请重新读取。');
  return { schemaVersion: 1, authorityId: scope.authorityId, dataEpoch: scope.dataEpoch, workspaceId: scope.workspaceId, actorId: scope.actorId, accessEpoch: scope.accessEpoch, serverTime: scope.serverTime };
}
export async function readCacheScope(identity: CacheIdentity, http: Pick<Http, 'request'> = api): Promise<CacheScope> {
  return parseCacheScope(await http.request('GET', '/cache/bootstrap'), identity);
}
