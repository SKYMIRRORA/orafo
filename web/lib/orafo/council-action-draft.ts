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
const STORAGE_PREFIX = "orafo:council-action-drafts:";

type DraftStorage = { getItem(key: string): string | null; setItem(key: string, value: string): void; removeItem?(key: string): void };
let draftStorage: DraftStorage | null | undefined;
/** Tests inject storage. Production leaves it unset and uses sessionStorage, so
 * drafts survive a refresh in the same tab session but never cross tabs or
 * reach the server. */
export function useCouncilDraftStorage(next: DraftStorage | null) { draftStorage = next; }
function storage(): DraftStorage | null {
  if (draftStorage !== undefined) return draftStorage;
  try {
    const session = globalThis.sessionStorage;
    draftStorage = session ?? null;
  } catch {
    draftStorage = null;
  }
  return draftStorage;
}
function parsePersistedDraft(value: unknown): CouncilActionDraft | null {
  if (!value || typeof value !== 'object') return null;
  const record = value as Record<string, unknown>;
  if (typeof record.reportId !== 'string' || !UUID.test(record.reportId)) return null;
  if (typeof record.actionId !== 'string' || !UUID.test(record.actionId)) return null;
  if (!Number.isSafeInteger(record.baseRevision) || (record.baseRevision as number) < 1) return null;
  if (typeof record.version !== 'string' || !record.version) return null;
  if (record.verification !== undefined && (typeof record.verification !== 'string' || record.verification.length > 4000)) return null;
  if (record.status !== undefined && !ACTION_STATES.includes(record.status as ActionStatus)) return null;
  return {
    reportId: record.reportId,
    actionId: record.actionId,
    baseRevision: record.baseRevision as number,
    version: record.version,
    ...(record.verification === undefined ? {} : { verification: record.verification }),
    ...(record.status === undefined ? {} : { status: record.status as ActionStatus }),
  };
}

/** Session-lifetime drafts keyed by the same verified scope. Store fields
 * solely from explicit user edits, never a report body, initial server
 * verification, approval or execution. Production persists to sessionStorage
 * so a refresh keeps the draft in the same tab session; it never crosses tabs
 * or reaches the server. */
export class CouncilActionDraftSession {
 private readonly journal: Journal | null;
 private readonly ownedVersions = new Map<string, string>();
 private readonly generation = getSessionScope().generation;
 readonly scopeKey: string | null;
 constructor(readonly namespace: string, scope: CacheScope | null, private readonly liveScope: () => CacheScope | null) {
  this.scopeKey = this.checkedKey(scope);
  this.journal = this.scopeKey ? journals.get(this.scopeKey) ?? { snapshot: this.records(), listeners: new Set() } : null;
  if (this.scopeKey && this.journal) {
   journals.set(this.scopeKey, this.journal);
   this.hydrate();
   this.journal.snapshot = this.records();
  }
 }
 private hydrate() {
  if (!this.scopeKey) return;
  const store = storage();
  if (!store) return;
  try {
   const raw = store.getItem(STORAGE_PREFIX + this.scopeKey);
   if (!raw) return;
   const parsed: unknown = JSON.parse(raw);
   if (!Array.isArray(parsed)) return;
   for (const entry of parsed) {
    const draft = parsePersistedDraft(entry);
    if (!draft) continue;
    const existing = drafts.get(this.key(draft.reportId, draft.actionId));
    if (existing && existing.version === draft.version) continue;
    drafts.set(this.key(draft.reportId, draft.actionId), draft);
   }
  } catch { /* Corrupt or blocked storage never blocks the session RAM store. */ }
 }
 private persist() {
  if (!this.scopeKey) return;
  const store = storage();
  if (!store) return;
  try {
   const values = [...drafts].filter(([key]) => JSON.parse(key)[0] === this.scopeKey).map(([, value]) => value);
   if (values.length) store.setItem(STORAGE_PREFIX + this.scopeKey, JSON.stringify(values));
   else if (store.removeItem) store.removeItem(STORAGE_PREFIX + this.scopeKey);
  } catch { /* Blocked storage keeps the RAM copy. */ }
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
  this.ownedVersions.set(key, version); this.changed(); this.persist(); return true;
 };
 clear = (reportId: string, actionId: string, version?: string) => {
  if (!this.isCurrent()) return;
  const key = this.key(reportId, actionId), previous = drafts.get(key), expected = version ?? this.ownedVersions.get(key);
  if (expected && previous?.version === expected && this.ownedVersions.get(key) === expected) { drafts.delete(key); this.ownedVersions.delete(key); this.changed(); this.persist(); }
 };
}
