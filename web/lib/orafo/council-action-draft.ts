import type { ActionStatus } from './council';
import { ACTION_STATES } from './council';
import { cacheScopeKey, parseCacheScope, type CacheScope } from './cache/scope';
import { getSessionScope } from './session-scope';

export type CouncilActionDraft = { reportId: string; actionId: string; baseRevision: number; version: string; verification?: string; status?: ActionStatus };
export type CouncilActionDraftReference = Pick<CouncilActionDraft, 'reportId' | 'actionId' | 'baseRevision' | 'version'>;
const drafts = new Map<string, CouncilActionDraft>();
const NONE: CouncilActionDraftReference[] = [];
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Document-lifetime RAM only. Store fields solely from explicit user edits,
 * never a report body, initial server verification, approval or execution. */
export class CouncilActionDraftSession {
 private listeners = new Set<() => void>();
 private readonly generation = getSessionScope().generation;
 readonly scopeKey: string | null;
 private snapshot: CouncilActionDraftReference[];
 constructor(readonly namespace: string, scope: CacheScope | null, private readonly liveScope: () => CacheScope | null) {
  this.scopeKey = this.checkedKey(scope); this.snapshot = this.records();
 }
 private checkedKey(scope: CacheScope | null) {
  if (!scope || `${scope.workspaceId}:${scope.actorId}` !== this.namespace) return null;
  try { return cacheScopeKey(parseCacheScope(scope, { workspaceId: scope.workspaceId, userId: scope.actorId })); } catch { return null; }
 }
 isCurrent = () => this.scopeKey !== null && this.checkedKey(this.liveScope()) === this.scopeKey && getSessionScope().phase === 'active' && getSessionScope().identity === this.namespace && getSessionScope().generation === this.generation;
 private key(reportId: string, actionId: string) { return JSON.stringify([this.scopeKey, reportId, actionId]); }
 private records() { return this.scopeKey ? [...drafts].filter(([key]) => JSON.parse(key)[0] === this.scopeKey).map(([, {reportId,actionId,baseRevision,version}]) => ({reportId,actionId,baseRevision,version})) : NONE; }
 getSnapshot = () => this.isCurrent() ? this.snapshot : NONE;
 subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
 private changed() { this.snapshot = this.records(); this.listeners.forEach(listener => listener()); }
 read = (reportId: string, actionId: string) => this.isCurrent() ? drafts.get(this.key(reportId, actionId)) : undefined;
 edit = (reportId: string, actionId: string, baseRevision: number, patch: { verification?: string; status?: ActionStatus }) => {
  if (!this.isCurrent() || !UUID.test(reportId) || !UUID.test(actionId) || !Number.isSafeInteger(baseRevision) || baseRevision < 1) return;
  if (patch.status !== undefined && !ACTION_STATES.includes(patch.status)) return;
  if (patch.verification !== undefined && (typeof patch.verification !== 'string' || patch.verification.length > 4000)) return;
  const key = this.key(reportId, actionId), previous = drafts.get(key);
  drafts.set(key, { reportId, actionId, baseRevision: previous?.baseRevision ?? baseRevision, ...previous, ...(patch.verification===undefined?{}:{verification:patch.verification}), ...(patch.status===undefined?{}:{status:patch.status}), version: crypto.randomUUID() }); this.changed();
 };
 clear = (reportId: string, actionId: string, version?: string) => {
  if (!this.isCurrent()) return;
  const key = this.key(reportId, actionId), previous = drafts.get(key);
  if (previous && (version === undefined || previous.version === version)) { drafts.delete(key); this.changed(); }
 };
}
