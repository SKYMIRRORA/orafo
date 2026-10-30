import { DIRECTOR_BOXES_KEY, type Stage } from './director-stage';
import { cacheScopeNamespace, type CacheScope } from './cache/scope';
import { parseDirectorEnvironment, parseDirectorMesh } from './director-imports';

type StorageLike = Pick<Storage, 'getItem' | 'setItem'>;
export type DirectorLocks = { request<T>(name: string, callback: () => T | Promise<T>): Promise<T> };
export type DirectorRead = { kind: 'ready' | 'missing'; boxes: Stage[]; raw: string | null } | { kind: 'blocked'; boxes: Stage[]; raw: string | null; message: string };
type Envelope = { version: 2; namespace: string; revision: string; boxes: Stage[] };
export class DirectorStoreError extends Error {
 constructor(readonly reason: 'read' | 'format' | 'write' | 'conflict' | 'lock' | 'scope', message: string) { super(message); }
}

const stageKeys = ['id', 'name', 'actors', 'groups', 'path', 'pathHeight', 'ratio', 'activeCameraId', 'orbit', 'updatedAt'];
const actorKeys = ['id', 'name', 'kind', 'color', 'position', 'rotationY', 'scale', 'size', 'pose', 'hidden', 'groupId', 'fov', 'aim', 'crowd'];
const record = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v);
const exact = (v: unknown, keys: string[]): v is Record<string, unknown> => record(v) && Object.keys(v).length === keys.length && keys.every(key => Object.hasOwn(v, key));
const exactOptional = (v: unknown, required: string[], optional: string[]): v is Record<string, unknown> => record(v) && required.every(key => Object.hasOwn(v, key)) && Object.keys(v).every(key => required.includes(key) || optional.includes(key));
const text = (v: unknown): v is string => typeof v === 'string';
const id = (v: unknown): v is string => text(v) && !!v;
const finite = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);
const nullableId = (v: unknown) => v === null || id(v);
const vector = (v: unknown) => exact(v, ['x', 'y', 'z']) && finite(v.x) && finite(v.y) && finite(v.z);
const unique = (rows: unknown[]) => new Set(rows.map(row => (row as { id: string }).id)).size === rows.length;
const mesh = (v: unknown) => exactOptional(v, ['schemaVersion', 'sourceName', 'vertices', 'faces'], ['sourceSha256']) && parseDirectorMesh(v) !== null && Array.isArray(v.vertices) && v.vertices.every(vector);
const environment = (v: unknown) => exact(v, ['dataUrl', 'name', 'width', 'height', 'yaw']) && parseDirectorEnvironment(v) !== null;

/** Validate without normalizing, dropping fields, truncating text or reordering rows. */
export function isDirectorBoxes(value: unknown): value is Stage[] {
 if (!Array.isArray(value)) return false;
 const valid = value.every(stage => {
  if (!exactOptional(stage, stageKeys, ['environment']) || !id(stage.id) || !text(stage.name) || !finite(stage.updatedAt) || !finite(stage.pathHeight) || !nullableId(stage.activeCameraId) || stage.environment !== undefined && !environment(stage.environment)) return false;
  if (!['16:9', '9:16', '1:1', '2.35:1'].includes(stage.ratio as string)) return false;
  if (!exact(stage.orbit, ['yaw', 'pitch', 'distance', 'target']) || !finite(stage.orbit.yaw) || !finite(stage.orbit.pitch) || !finite(stage.orbit.distance) || !vector(stage.orbit.target)) return false;
  if (!Array.isArray(stage.path) || !stage.path.every(vector) || !Array.isArray(stage.groups) || !stage.groups.every(group => exact(group, ['id', 'name', 'hidden']) && id(group.id) && text(group.name) && typeof group.hidden === 'boolean') || !unique(stage.groups)) return false;
  if (!Array.isArray(stage.actors) || !stage.actors.every(actor => exactOptional(actor, actorKeys, ['mesh']) && (actor.mesh === undefined || mesh(actor.mesh)) && id(actor.id) && text(actor.name) && ['figure', 'box', 'cylinder', 'camera', 'crowd'].includes(actor.kind as string) && text(actor.color) && /^#[0-9a-fA-F]{6}$/.test(actor.color) && vector(actor.position) && finite(actor.rotationY) && finite(actor.scale) && vector(actor.size) && ['stand', 'crouch', 'face', 'lookback', 'walk', 'watch', 'sit', 'kneel'].includes(actor.pose as string) && typeof actor.hidden === 'boolean' && nullableId(actor.groupId) && finite(actor.fov) && vector(actor.aim) && finite(actor.crowd)) || !unique(stage.actors)) return false;
  if (stage.actors.reduce((total, actor) => total + ((actor as {mesh?: {faces: unknown[]}}).mesh?.faces.length ?? 0), 0) > 4000) return false;
  return true; // An intentionally empty actor list is a valid local draft.
 });
 return valid && unique(value);
}

export function directorStorageKey(scope: CacheScope) { return 'orafo.director.boxes.v2:' + cacheScopeNamespace(scope); }
export function decodeDirectorStore(raw: string, namespace: string): Envelope {
 let value: unknown;
 try { value = JSON.parse(raw); } catch { throw new DirectorStoreError('format', '片场存档无法解析。原件已保留，请先备份原存档。'); }
 if (!exact(value, ['version', 'namespace', 'revision', 'boxes']) || value.version !== 2 || value.namespace !== namespace || !text(value.revision) || !/^[1-9][0-9]*$/.test(value.revision) || !isDirectorBoxes(value.boxes)) throw new DirectorStoreError('format', '片场存档版本、范围或内容无法完整核对。原件已保留，不会自动修整或覆盖。');
 return value as Envelope;
}

function browserStorage(): StorageLike | null { try { return typeof localStorage === 'undefined' ? null : localStorage; } catch { return null; } }
function browserLocks(): DirectorLocks | null { return typeof navigator !== 'undefined' && globalThis.isSecureContext && navigator.locks ? navigator.locks : null; }

/** One original namespace, with exact-byte CAS under a short native lock. No HTTP. */
export class DirectorStore {
 readonly namespace: string;
 readonly key: string;
 originalRaw: string | null = null;
 legacyRaw: string | null = null;
 private expectedRaw: string | null = null;
 private attemptedRaw: string | null = null;
 private revision = '0';
 private writable = false;
 private intent = 0;
 private queue: Promise<unknown> = Promise.resolve();
 constructor(scope: CacheScope, private storage: StorageLike | null = browserStorage(), private locks: DirectorLocks | null = browserLocks()) {
  this.namespace = cacheScopeNamespace(scope); this.key = directorStorageKey(scope);
 }
 read(assertCurrent: () => void): DirectorRead {
  try {
   assertCurrent();
   if (!this.storage) throw new DirectorStoreError('read', '浏览器不允许读取片场存档。本页新修改不会自动保存，请导出备份。');
   this.originalRaw = this.storage.getItem(this.key);
   assertCurrent();
   // Legacy bytes have no owner. They are only offered as an explicit raw backup.
   this.legacyRaw = this.storage.getItem(DIRECTOR_BOXES_KEY);
   assertCurrent();
   const saved = this.originalRaw === null ? null : decodeDirectorStore(this.originalRaw, this.namespace);
   this.expectedRaw = this.originalRaw; this.revision = saved?.revision ?? '0'; this.writable = true;
   return { kind: saved ? 'ready' : 'missing', boxes: saved?.boxes ?? [], raw: this.originalRaw };
  } catch (error) {
   this.writable = false;
   return { kind: 'blocked', boxes: [], raw: this.originalRaw, message: error instanceof DirectorStoreError ? error.message : '无法读取片场存档。原件不会覆盖，本页修改请先导出备份。' };
  }
 }
 exportCurrent(boxes: Stage[]): string {
  if (!isDirectorBoxes(boxes)) throw new DirectorStoreError('format', '本页片场内容无法完整核对，未改动原存档。');
  return JSON.stringify({ version: 2, namespace: this.namespace, revision: this.revision === '0' ? '1' : this.revision, boxes });
 }
 save(boxes: Stage[], assertCurrent: () => void): Promise<'saved' | 'superseded'> {
  const intent = ++this.intent;
  // Snapshot before waiting: later edits cannot change an earlier save's body.
  const snapshot = JSON.parse(this.exportCurrent(boxes)) as Envelope;
  const operation = this.queue.catch(() => {}).then(async () => {
   assertCurrent();
   if (!this.writable || !this.storage) throw new DirectorStoreError('read', '原存档尚未完整读取，不能覆盖。本页修改请导出备份后重新打开。');
   if (!this.locks) throw new DirectorStoreError('lock', '浏览器不支持安全保存片场。本页修改尚未保存，请导出备份。');
   return this.locks.request('orafo:director-store:' + this.namespace, () => {
    assertCurrent();
    if (intent !== this.intent) return 'superseded' as const;
    let actual: string | null;
    try { actual = this.storage!.getItem(this.key); } catch { throw new DirectorStoreError('read', '无法核对原存档，本页修改尚未保存。请保留页面并重试，或导出本页片场。'); }
    assertCurrent();
    if (actual === this.attemptedRaw && this.attemptedRaw !== null) {
     // A previous write's readback failed. Only our exact attempted bytes can recover it.
     const saved = decodeDirectorStore(this.attemptedRaw, this.namespace);
     this.expectedRaw = actual; this.revision = saved.revision; this.attemptedRaw = null;
    }
    if (actual !== this.expectedRaw) throw new DirectorStoreError('conflict', '其他窗口已更新片场存档。本页修改已保留，请导出后重新打开比对，未覆盖其他窗口。');
    const raw = JSON.stringify({ ...snapshot, revision: String(BigInt(this.revision) + BigInt(1)) });
    assertCurrent();
    this.attemptedRaw = raw;
    try { this.storage!.setItem(this.key, raw); } catch { throw new DirectorStoreError('write', '片场保存失败，可能空间不足或存储被禁用。本页修改已保留，请重试或导出。'); }
    let readback: string | null;
    try { readback = this.storage!.getItem(this.key); } catch { throw new DirectorStoreError('read', '片场写入后的回读失败，尚不能确认已保存。本页修改已保留，请重试或导出。'); }
    assertCurrent();
    if (readback !== raw) throw new DirectorStoreError('conflict', '片场写入后内容发生变化，尚不能确认已保存。本页修改已保留，请导出后比对。');
    this.expectedRaw = raw; this.revision = String(BigInt(this.revision) + BigInt(1)); this.attemptedRaw = null;
    return 'saved' as const;
   });
  });
  this.queue = operation;
  return operation;
 }
}
