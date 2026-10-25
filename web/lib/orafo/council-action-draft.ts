import type { ActionStatus } from './council';
import { ACTION_STATES } from './council';
import { cacheScopeKey, parseCacheScope, type CacheScope } from './cache/scope';
import { getSessionScope } from './session-scope';

export type CouncilActionDraft = { reportId: string; actionId: string; baseRevision: number; version: string; verification?: string; status?: ActionStatus };
export type CouncilActionDraftReference = Pick<CouncilActionDraft, 'reportId' | 'actionId' | 'baseRevision' | 'version'>;
const drafts = new Map<string, CouncilActionDraft>();
const NONE: CouncilActionDraftReference[] = [];
type Journal = { snapshot: CouncilActionDraftReference[]; listeners: Set<() => void> };
const journals = new Map<string, Journal>();
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Document-lifetime RAM only. Store fields solely from explicit user edits,
 * never a report body, initial server verification, approval or execution. */
export class CouncilActionDraftSession {
 private readonly journal: Journal | null;
 private readonly ownedVersions = new Map<string, string>();
 private readonly generation = getSessionScope().generation;
 readonly scopeKey: string | null;
 constructor(readonly namespace: string, scope: CacheScope | null, private readonly liveScope: () => CacheScope | null) {
  this.scopeKey = this.checkedKey(scope);
  this.journal = this.scopeKey ? journals.get(this.scopeKey) ?? { snapshot: this.records(), listeners: new Set() } : null;
  if (this.scopeKey && this.journal) journals.set(this.scopeKey, this.journal);
 }
 private checkedKey(scope: CacheScope | null) {
  if (!scope || `${scope.workspaceId}:${scope.actorId}` !== this.namespace) return null;
  try { return cacheScopeKey(parseCacheScope(scope, { workspaceId: scope.workspaceId, userId: scope.actorId })); } catch { return null; }
 }
 isCurrent = () => this.scopeKey !== null && this.checkedKey(this.liveScope()) === this.scopeKey && getSessionScope().phase === 'active' && getSessionScope().identity === this.namespace && getSessionScope().generation === this.generation;
 private key(reportId: string, actionId: string) { return JSON.stringify([this.scopeKey, reportId, actionId]); }
 private records() { return this.scopeKey ? [...drafts].filter(([key]) => JSON.parse(key)[0] === this.scopeKey).map(([, {reportId,actionId,baseRevision,version}]) => ({reportId,actionId,baseRevision,version})) : NONE; }
 getSnapshot = () => this.isCurrent() ? this.journal?.snapshot ?? NONE : NONE;
 subscribe = (listener: () => void) => { this.journal?.listeners.add(listener); return () => { this.journal?.listeners.delete(listener); }; };
 private changed() { if (this.journal) { this.journal.snapshot = this.records(); this.journal.listeners.forEach(listener => listener()); } }
 begin = (reportId: string, actionId: string) => {
  if (!this.isCurrent() || drafts.has(this.key(reportId, actionId))) return false;
  this.ownedVersions.delete(this.key(reportId, actionId)); return true;
 };
 canEdit = (reportId: string, actionId: string) => this.isCurrent() && this.ownedVersions.get(this.key(reportId, actionId)) === drafts.get(this.key(reportId, actionId))?.version;
 ownedVersion = (reportId: string, actionId: string) => this.canEdit(reportId, actionId) ? this.ownedVersions.get(this.key(reportId, actionId)) : undefined;
 /** UI calls this only after an explicit, fresh authorized original-report GET.
  * Shared metadata notification alone never grants edit/cancel ownership. */
 read = (reportId: string, actionId: string) => {
  if (!this.isCurrent()) return;
  const key = this.key(reportId, actionId), draft = drafts.get(key);
  if (draft) this.ownedVersions.set(key, draft.version);
  return draft;
 };
 edit = (reportId: string, actionId: string, baseRevision: number, patch: { verification?: string; status?: ActionStatus }) => {
  if (!this.canEdit(reportId, actionId) || !UUID.test(reportId) || !UUID.test(actionId) || !Number.isSafeInteger(baseRevision) || baseRevision < 1) return false;
  if (patch.status !== undefined && !ACTION_STATES.includes(patch.status)) return false;
  if (patch.verification !== undefined && (typeof patch.verification !== 'string' || patch.verification.length > 4000)) return false;
  const key = this.key(reportId, actionId), previous = drafts.get(key);
  const version = crypto.randomUUID();
  drafts.set(key, { reportId, actionId, baseRevision: previous?.baseRevision ?? baseRevision, ...previous, ...(patch.verification===undefined?{}:{verification:patch.verification}), ...(patch.status===undefined?{}:{status:patch.status}), version });
  this.ownedVersions.set(key, version); this.changed(); return true;
 };
 clear = (reportId: string, actionId: string, version?: string) => {
  if (!this.isCurrent()) return;
  const key = this.key(reportId, actionId), previous = drafts.get(key), expected = version ?? this.ownedVersions.get(key);
  if (expected && previous?.version === expected && this.ownedVersions.get(key) === expected) { drafts.delete(key); this.ownedVersions.delete(key); this.changed(); }
 };
}
