import { currentSession } from "./auth";
import { api, OrafoApiError } from "./http";
import type { EntityRow, Session, Snapshot } from "./types";

export type NovelScope = { projectId: string; branchId: string; scriptId: string };
export type NovelRecord<T = unknown> = { id: string; kind: string; key: string; value: T; revision: number };
/** Optional source-save ownership fence. It never aborts an in-flight write. */
export type NovelWriteGuard = (resolvedSession?: Session) => void;
export const NOVEL_RECORD_TAG = "orafo:novel:v1";
export const NOVEL_RECORD_MAX_BYTES = 900_000;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const KIND = /^[A-Za-z][A-Za-z0-9_-]{0,47}$/;
const bytes = (value: string) => new TextEncoder().encode(value).length;

export class NovelStoreError extends Error {
  constructor(message: string, public readonly code = "novel_store_invalid") { super(message); this.name = "NovelStoreError"; }
}

export function assertNovelScope(scope: NovelScope) {
  if (!scope || ![scope.projectId, scope.branchId, scope.scriptId].every((id) => typeof id === "string" && UUID.test(id))) throw new NovelStoreError("小说工作区身份不完整，请先保存当前剧本。");
}
function identity(kind: string, key: string) {
  if (!KIND.test(kind) || typeof key !== "string" || !key.trim() || key.length > 300 || /[\u0000-\u001f\u007f]/.test(key)) throw new NovelStoreError("小说记录的类型或标识无效。");
}
export async function novelStoreHash(value: string): Promise<string> {
  return [...new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(value)))].map((n) => n.toString(16).padStart(2, "0")).join("");
}
export async function novelRecordId(scope: NovelScope, kind: string, key: string): Promise<string> {
  assertNovelScope(scope); identity(kind, key);
  const hex = (await novelStoreHash(JSON.stringify([NOVEL_RECORD_TAG, scope.projectId, scope.branchId, scope.scriptId, kind, key]))).slice(0, 32).split("");
  hex[12] = "5"; hex[16] = ((parseInt(hex[16], 16) & 3) | 8).toString(16);
  const id = hex.join("");
  return `${id.slice(0, 8)}-${id.slice(8, 12)}-${id.slice(12, 16)}-${id.slice(16, 20)}-${id.slice(20)}`;
}
async function account(): Promise<Session> {
  const value = await currentSession();
  if (!value) throw new NovelStoreError("登录已过期，请重新登录后读取小说工作区。", "unauthenticated");
  return value;
}
export async function novelSnapshot(scope: NovelScope): Promise<Snapshot> {
  assertNovelScope(scope);
  const snap = await api.request<Snapshot>("GET", `/projects/${encodeURIComponent(scope.projectId)}?branchId=${encodeURIComponent(scope.branchId)}`);
  if (snap.project.id !== scope.projectId || snap.project.branchId !== scope.branchId || !snap.entities.some((entity) => entity.id === scope.scriptId && ["script", "text"].includes(entity.type))) throw new NovelStoreError("原剧本或分支已经变化，请重新打开小说工作区。", "scope_mismatch");
  return snap;
}
function tagged(entity: EntityRow) { return entity.type === "note" && Array.isArray(entity.properties?.tags) && entity.properties.tags.includes(NOVEL_RECORD_TAG); }
async function decode<T>(entity: EntityRow, scope: NovelScope): Promise<NovelRecord<T> | null> {
  if (!tagged(entity) || typeof entity.content !== "string") return null;
  let value: { format?: string; scope?: NovelScope; kind?: string; key?: string; value?: T };
  try { value = JSON.parse(entity.content); } catch { throw new NovelStoreError("已保存的小说记录损坏，请保留原记录核对。"); }
  if (!value || value.format !== NOVEL_RECORD_TAG || !value.scope || value.scope.projectId !== scope.projectId || value.scope.branchId !== scope.branchId || value.scope.scriptId !== scope.scriptId) return null;
  identity(value.kind ?? "", value.key ?? "");
  if (entity.id !== await novelRecordId(scope, value.kind!, value.key!) || !Object.prototype.hasOwnProperty.call(value, "value") || !Number.isSafeInteger(entity.revision) || entity.revision < 1) throw new NovelStoreError("小说记录的身份或版本无法核对。");
  return { id: entity.id, kind: value.kind!, key: value.key!, value: value.value as T, revision: entity.revision };
}
export async function loadNovelRecords<T = unknown>(scope: NovelScope): Promise<NovelRecord<T>[]> {
  const snap = await novelSnapshot(scope);
  const values = await Promise.all(snap.entities.map((entity) => decode<T>(entity, scope)));
  return values.filter((value): value is NovelRecord<T> => value !== null);
}
function serialize(scope: NovelScope, kind: string, key: string, value: unknown) {
  let content: string;
  try {
    content = JSON.stringify({ format: NOVEL_RECORD_TAG, scope, kind, key, value });
    if (!Object.prototype.hasOwnProperty.call(JSON.parse(content), "value")) throw new Error("missing");
  } catch { throw new NovelStoreError("小说记录必须是可保存的 JSON 数据。"); }
  if (bytes(content) > NOVEL_RECORD_MAX_BYTES) throw new NovelStoreError("这条小说记录超过 900,000 字节，请按章节拆分保存。", "record_too_large");
  return content;
}
async function send(scope: NovelScope, session: Session, type: string, payload: Record<string, unknown>, entityId: string, expected: Record<string, number>, commandId = crypto.randomUUID(), assertCurrent?: NovelWriteGuard) {
  const body = { schemaVersion: 1, commandId, correlationId: commandId, type, workspaceId: session.workspace.id, projectId: scope.projectId, branchId: scope.branchId, actor: { kind: "user", id: session.user.id }, scope: { entityIds: [entityId] }, expectedRevisions: expected, payload };
  if (bytes(JSON.stringify(body)) >= 2 * 1024 * 1024) throw new NovelStoreError("保存请求超过服务允许的字节数，请拆分记录。", "request_too_large");
  assertCurrent?.(session);
  // No AbortSignal is passed: a stop must not turn an already accepted command
  // into an artificial lost ACK. The fence applies before the next new write.
  await api.request("POST", `/projects/${scope.projectId}/commands`, body);
}

// Only an explicit guarded source save calls this recovery path. A confirmed
// note is never rewritten merely to finish its separately accepted projection.
export async function confirmNovelRecordProjection<T>(scope: NovelScope, expected: NovelRecord<T>, assertCurrent: NovelWriteGuard): Promise<NovelRecord<T>> {
  assertCurrent(); assertNovelScope(scope); identity(expected.kind, expected.key);
  if (!Number.isSafeInteger(expected.revision) || expected.revision < 1 || expected.id !== await novelRecordId(scope, expected.kind, expected.key)) throw new NovelStoreError("原小说记录的身份或版本无法核对。", "identity_conflict");
  assertCurrent();
  const content = serialize(scope, expected.kind, expected.key, expected.value), session = await account();
  assertCurrent(session);
  const verify = async (snapshot: Snapshot) => {
    const entity = snapshot.entities.find(row => row.id === expected.id), actual = entity ? await decode<T>(entity, scope) : null;
    assertCurrent(session);
    if (!actual || actual.id !== expected.id || actual.revision !== expected.revision || entity?.content !== content) throw new NovelStoreError("原小说记录已变化，没有继续清理画布或保存后续内容。", "revision_conflict");
    return actual;
  };
  let snapshot = await novelSnapshot(scope);
  assertCurrent(session);
  let actual = await verify(snapshot);
  const placements = snapshot.boardItems.filter(item => item.entityId === expected.id);
  if (!placements.length) return actual;
  for (const [index, item] of placements.entries()) {
    if (index > 0) {
      snapshot = await novelSnapshot(scope);
      assertCurrent(session); await verify(snapshot);
    }
    const current = snapshot.boardItems.find(row => row.id === item.id);
    if (!current) continue;
    if (current.entityId !== expected.id || current.revision !== item.revision) throw new NovelStoreError("原小说记录的画布位置已变化，请重新读取核对。", "revision_conflict");
    try {
      await send(scope, session, "board.item.delete", { id: item.id }, expected.id, { [expected.id]: expected.revision, [item.id]: item.revision }, undefined, assertCurrent);
    } catch (error) {
      if (error instanceof OrafoApiError && (error.status === 0 || error.status >= 500)) throw new NovelStoreError("原记录已保留，画布隐藏回执暂未确认；请明确重新保存后核对原记录。", "save_unknown");
      throw error;
    }
    assertCurrent(session);
  }
  snapshot = await novelSnapshot(scope);
  assertCurrent(session); actual = await verify(snapshot);
  if (snapshot.boardItems.some(item => item.entityId === expected.id)) throw new NovelStoreError("原记录已保留，画布隐藏尚未确认，请重新读取。", "save_unconfirmed");
  return actual;
}

// Original sources and plans are ordinary versioned project notes. A failed
// acknowledgement never grants a caller permission to dispatch a model request.
export async function saveNovelRecord<T>(scope: NovelScope, kind: string, key: string, value: T, expectedRevision: number | null, assertCurrent?: NovelWriteGuard): Promise<NovelRecord<T>> {
  assertCurrent?.();
  assertNovelScope(scope); identity(kind, key);
  if (expectedRevision !== null && (!Number.isSafeInteger(expectedRevision) || expectedRevision < 1)) throw new NovelStoreError("保存小说记录需要明确的原版本。");
  const content = serialize(scope, kind, key, value);
  const id = await novelRecordId(scope, kind, key);
  assertCurrent?.();
  const session = await account();
  assertCurrent?.(session);
  let snap = await novelSnapshot(scope);
  assertCurrent?.(session);
  const old = snap.entities.find((entity) => entity.id === id);
  const previous = old ? await decode<T>(old, scope) : null;
  assertCurrent?.(session);
  if (old && !previous) throw new NovelStoreError("小说记录身份已被其他对象占用，没有覆盖。", "identity_conflict");
  if (expectedRevision === null ? !!old : previous?.revision !== expectedRevision) throw new NovelStoreError("小说记录已由其他操作更新，请重新读取后核对。", "revision_conflict");
  try {
    await send(scope, session, old ? "entity.update" : "entity.create", { id, ...(old ? {} : { type: "note", x: -100000, y: -100000, properties: { tags: [NOVEL_RECORD_TAG] } }), title: `小说 · ${kind} · ${key}`.slice(0, 120), content }, id, old ? { [id]: old.revision } : {}, undefined, assertCurrent);
  } catch (error) {
    if (error instanceof OrafoApiError && (error.status === 0 || error.status >= 500)) throw new NovelStoreError("保存回执暂未确认，请重新读取原记录；没有继续提交模型。", "save_unknown");
    throw error;
  }
  assertCurrent?.(session);
  snap = await novelSnapshot(scope);
  assertCurrent?.(session);
  const written = snap.entities.find((entity) => entity.id === id);
  if (!written || written.content !== content || written.revision !== (old?.revision ?? 0) + 1) throw new NovelStoreError("保存后的小说记录与提交内容不一致，请重新读取核对。", "save_unconfirmed");
  // Hiding a note only removes its board projection. Its source bytes and
  // revision remain in the project snapshot and editable archive.
  for (const item of snap.boardItems.filter((entry) => entry.entityId === id)) {
    await send(scope, session, "board.item.delete", { id: item.id }, id, { ...(assertCurrent ? { [id]: written.revision } : {}), [item.id]: item.revision }, undefined, assertCurrent);
    assertCurrent?.(session);
  }
  const checked = await novelSnapshot(scope);
  assertCurrent?.(session);
  const actual = checked.entities.find((entity) => entity.id === id);
  if (!actual || actual.content !== content || actual.revision !== written.revision || checked.boardItems.some((item) => item.entityId === id)) throw new NovelStoreError("记录已写入，但最终版本或画布隐藏尚未确认，请重新读取。", "save_unconfirmed");
  const result = (await decode<T>(actual, scope))!;
  assertCurrent?.(session);
  return result;
}
