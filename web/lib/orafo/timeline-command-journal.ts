import { z } from "zod";
import { api, type Http } from "./http";
import type { PlannedCommand } from "./diff";
import type { SyncIndex } from "./mapping";
import { isPreparedCommandNotDispatched, prepareLeasedCommand, sendPreparedLeasedCommand, type PreparedLeasedCommand, type PreparedLeasedCommandGuards } from "./projects";
import type { CommandResult } from "./types";

const uuid = z.string().uuid();
const scopeSchema = z.object({ workspaceId: uuid, actorId: uuid, projectId: uuid, branchId: uuid }).strict();
const commandKinds = ["timeline.edit", "clip.upsert", "clip.replaceTake", "clip.audio.fades.set", "caption.upsert", "caption.delete", "track.update", "command.undo"] as const;
const requestSchema = z.object({ schemaVersion: z.literal(1), commandId: uuid, correlationId: uuid, type: z.enum(commandKinds), workspaceId: uuid, projectId: uuid, branchId: uuid, actor: z.object({ kind: z.literal("user"), id: uuid }).strict(), scope: z.object({ entityIds: z.array(uuid), usageIds: z.array(uuid).optional() }).strict(), expectedRevisions: z.record(z.string(), z.number().int().nonnegative()), payload: z.record(z.string(), z.unknown()) }).strict();
const operationSchema = z.object({ schemaVersion: z.literal(1), id: uuid, scope: scopeSchema, request: requestSchema, state: z.enum(["pending", "accepted", "rejected", "not_sent"]), createdAt: z.number().finite(), result: z.record(z.string(), z.unknown()).optional(), code: z.string().optional(), undoneBy: uuid.optional() }).strict();
export type TimelineCommandScope = z.infer<typeof scopeSchema>;
export type TimelineCommandOperation = z.infer<typeof operationSchema>;
type JournalStorage = Pick<Storage, "getItem" | "setItem" | "removeItem" | "key" | "length">;
export const TIMELINE_HISTORY_LIMIT = 250;
const MAX_PENDING = 100;
const sending = new Set<string>();
const record = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
function canonical(v: unknown): unknown { return Array.isArray(v) ? v.map(canonical) : record(v) ? Object.fromEntries(Object.keys(v).sort().map(k => [k, canonical(v[k])])) : v; }
const same = (a: unknown, b: unknown) => JSON.stringify(canonical(a)) === JSON.stringify(canonical(b));
export class TimelineCommandError extends Error { constructor(readonly kind: "journal" | "unknown" | "invalid" | "stale", message: string) { super(message); } }
const storageFailure = () => new TimelineCommandError("journal", "本机未完整保存原剪辑身份，没有发送新修改。请保留输入并检查浏览器存储。");
const pendingFailure = () => new TimelineCommandError("unknown", "原剪辑操作仍待核对；请查询原操作，不要换身份再次提交。");
const invalidReceipt = () => new TimelineCommandError("invalid", "原剪辑回执与本次身份或完整请求不符，没有确认保存。");

/** Uses the original receipt's real changed rows, never a reconstructed snapshot. */
export function timelineUndoCommand(op: TimelineCommandOperation): PlannedCommand | null {
  if (op.state !== "accepted" || op.undoneBy || !commandKinds.includes(op.request.type) || op.request.type === "command.undo" || !op.result || !record(op.result.revisions) || !Array.isArray(op.result.changes) || !op.result.changes.length) return null;
  const entities = new Set(op.request.scope.entityIds), usages = new Set(op.request.scope.usageIds ?? []);
  for (const change of op.result.changes) {
    if (!record(change) || typeof change.resourceType !== "string" || !uuid.safeParse(change.resourceId).success) return null;
    if (change.resourceType !== "clip") continue;
    usages.add(String(change.resourceId));
    for (const row of [change.before, change.after]) { if (!record(row) || row.entity_id == null) continue; if (!uuid.safeParse(row.entity_id).success) return null; entities.add(String(row.entity_id)); }
  }
  if (Object.values(op.result.revisions).some(n => !Number.isSafeInteger(n) || Number(n) < 0)) return null;
  return { type: "command.undo", payload: { commandId: op.id }, entityIds: [...entities], ...(usages.size ? { usageIds: [...usages] } : {}), expected: { ...op.result.revisions } as Record<string, number>, refetchAfter: true };
}

/** Local recovery pointers only. Server commands and persisted usages remain authoritative. */
export class TimelineCommandJournal {
  private readonly prefix: string;
  private readonly storage?: JournalStorage;
  private readonly http: Pick<Http, "request">;
  private readonly send: typeof sendPreparedLeasedCommand;
  constructor(readonly scope: TimelineCommandScope, deps: { storage?: JournalStorage; http?: Pick<Http, "request">; sendPrepared?: typeof sendPreparedLeasedCommand } = {}) {
    scopeSchema.parse(scope);
    this.prefix = `orafo:timeline-command:v1:${scope.workspaceId}:${scope.actorId}:${scope.projectId}:${scope.branchId}:`;
    this.http = deps.http ?? api; this.send = deps.sendPrepared ?? sendPreparedLeasedCommand;
    try { this.storage = deps.storage ?? (typeof localStorage === "undefined" ? undefined : localStorage); } catch { this.storage = undefined; }
  }
  private validate(op: TimelineCommandOperation) {
    const request = op.request;
    if (!same(op.scope, this.scope) || request.commandId !== op.id || request.workspaceId !== this.scope.workspaceId || request.projectId !== this.scope.projectId || request.branchId !== this.scope.branchId || request.actor.id !== this.scope.actorId) throw storageFailure();
    if (op.state === "accepted") this.result(op, op.result);
    if (op.state === "rejected" && (!op.code || op.result !== undefined)) throw storageFailure();
    if (op.state === "not_sent" && (op.code !== "LOCAL_NOT_DISPATCHED" || op.result !== undefined)) throw storageFailure();
  }
  entries(): TimelineCommandOperation[] {
    try {
      if (!this.storage) throw storageFailure();
      const rows: TimelineCommandOperation[] = [], keys = new Set<string>();
      for (let i = 0; i < this.storage.length; i++) { const key = this.storage.key(i); if (key?.startsWith(this.prefix)) keys.add(key); }
      for (const key of keys) { const raw = this.storage.getItem(key); if (raw === null) continue; const op = operationSchema.parse(JSON.parse(raw)); this.validate(op); if (key !== this.prefix + op.id) throw storageFailure(); rows.push(op); }
      // A durable successful undo ACK is also an original command result. Its
      // exact target remains hidden from repeat undo while the GET is refreshed.
      for (const undo of rows.filter(row => row.state === "accepted" && row.request.type === "command.undo")) { const original = rows.find(row => row.id === undo.request.payload.commandId && row.state === "accepted"); if (original && !original.undoneBy) original.undoneBy = undo.id; }
      return rows.sort((a, b) => Number(b.state === "pending") - Number(a.state === "pending") || b.createdAt - a.createdAt || b.id.localeCompare(a.id));
    } catch { throw storageFailure(); }
  }
  page({ cursor, limit = 20 }: { cursor?: string; limit?: number } = {}) {
    if (!Number.isSafeInteger(limit) || limit < 1 || limit > 50) throw new TimelineCommandError("invalid", "剪辑历史分页范围无效。");
    const all = this.entries(), at = cursor ? all.findIndex(row => row.id === cursor) : -1;
    if (cursor && at < 0) throw new TimelineCommandError("stale", "本机历史范围已变化，请从第一页重新读取。");
    const operations = all.slice(at + 1, at + 1 + limit), hasMore = at + 1 + operations.length < all.length;
    return { operations, hasMore, nextCursor: hasMore ? operations.at(-1)?.id : undefined, pendingCount: all.filter(row => row.state === "pending").length };
  }
  private persist(op: TimelineCommandOperation) {
    try {
      const checked = operationSchema.parse(op); this.validate(checked);
      if (!this.storage) throw storageFailure();
      const previous = this.storage.getItem(this.prefix + op.id);
      if (previous !== null) { const old = operationSchema.parse(JSON.parse(previous)); this.validate(old); if (!same(old.request, op.request) || old.createdAt !== op.createdAt || old.state !== "pending" && old.state !== op.state) throw storageFailure(); }
      const raw = JSON.stringify(checked);
      this.storage.setItem(this.prefix + op.id, raw);
      if (this.storage.getItem(this.prefix + op.id) !== raw) throw storageFailure();
      try { if (typeof window !== "undefined") window.dispatchEvent(new Event("orafo:timeline-command")); } catch { /* Notification does not establish durability. */ }
    } catch { throw storageFailure(); }
  }
  private original(op: TimelineCommandOperation) {
    const rows = this.entries(), stored = rows.find(row => row.id === op.id);
    if (!stored || stored.state !== "pending" || !same(stored, op) || rows.some(row => row.id !== op.id && row.state === "pending")) throw pendingFailure();
  }
  private settled(op: TimelineCommandOperation) {
    try { this.persist(op); } catch { throw pendingFailure(); }
    // A failed cleanup never removes pending records or changes a confirmed result.
    try { for (const old of this.entries().filter(row => row.state !== "pending").slice(TIMELINE_HISTORY_LIMIT)) this.storage?.removeItem(this.prefix + old.id); } catch { /* Keep more history when storage refuses cleanup. */ }
    return op;
  }
  private result(op: TimelineCommandOperation, value: unknown): CommandResult {
    if (!record(value) || value.commandId !== op.id || value.branchId !== this.scope.branchId || !Number.isSafeInteger(value.projectRevision) || Number(value.projectRevision) < 1 || !Number.isSafeInteger(value.eventId) || Number(value.eventId) < 1 || !record(value.revisions) || Object.values(value.revisions).some(n => !Number.isSafeInteger(n) || Number(n) < 0) || !Array.isArray(value.changes)) throw invalidReceipt();
    return value as unknown as CommandResult;
  }
  async execute(index: Pick<SyncIndex, "projectId" | "branchId">, command: PlannedCommand, isCurrent = () => true): Promise<CommandResult> {
    if (!isCurrent()) throw new TimelineCommandError("stale", "已离开原剪辑，没有发送新修改。");
    if (index.projectId !== this.scope.projectId || index.branchId !== this.scope.branchId) throw invalidReceipt();
    const rows = this.entries();
    if (sending.has(this.prefix) || rows.some(row => row.state === "pending") || rows.filter(row => row.state === "pending").length >= MAX_PENDING) throw pendingFailure();
    const request = requestSchema.parse(prepareLeasedCommand(this.scope, index, command));
    const op: TimelineCommandOperation = { schemaVersion: 1, id: request.commandId, scope: this.scope, request, state: "pending", createdAt: Date.now() };
    sending.add(this.prefix);
    let durable = false;
    try {
      this.persist(op); durable = true; this.original(op);
      const result = await this.send(request as PreparedLeasedCommand, { isCurrent, beforePost: () => { this.original(op); } } satisfies PreparedLeasedCommandGuards);
      const verified = this.result(op, result);
      this.settled({ ...op, state: "accepted", result: result as unknown as Record<string, unknown> });
      return verified;
    } catch (error) {
      if (!durable) throw error;
      if (isPreparedCommandNotDispatched(error)) { this.settled({ ...op, state: "not_sent", code: "LOCAL_NOT_DISPATCHED" }); throw new TimelineCommandError("stale", "本次尚未派发剪辑命令。请核对当前工程与租约后明确重新操作；原身份不重用。"); }
      throw pendingFailure();
    }
    finally { sending.delete(this.prefix); }
  }
  async recover(id: string, isCurrent = () => true): Promise<TimelineCommandOperation> {
    uuid.parse(id);
    const op = this.entries().find(row => row.id === id);
    if (!op) throw storageFailure();
    if (op.state === "not_sent") return op;
    if (!isCurrent()) throw new TimelineCommandError("stale", "已离开原剪辑，没有继续查询。");
    const value = await this.http.request<Record<string, unknown>>("GET", `/projects/${this.scope.projectId}/commands/${id}/receipt?branchId=${this.scope.branchId}`);
    if (!isCurrent()) throw new TimelineCommandError("stale", "已离开原剪辑，没有更新其他工程。");
    if (value.kind !== "command-receipt" || value.schemaVersion !== 1 || !same(value.identity, { workspaceId: this.scope.workspaceId, projectId: this.scope.projectId, branchId: this.scope.branchId, commandId: id })) throw invalidReceipt();
    if (value.state === "not_found" || value.state === "legacy_unverifiable") throw pendingFailure();
    if (!same(value.request, op.request) || typeof value.canonicalRequest !== "string" || !/^[a-f0-9]{64}$/.test(String(value.requestHash))) throw invalidReceipt();
    let parsed: unknown; try { parsed = JSON.parse(value.canonicalRequest); } catch { throw invalidReceipt(); }
    if (!same(parsed, op.request)) throw invalidReceipt();
    const bytes = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(value.canonicalRequest)), digest = Array.from(new Uint8Array(bytes), n => n.toString(16).padStart(2, "0")).join("");
    if (digest !== value.requestHash) throw invalidReceipt();
    if (!isCurrent()) throw new TimelineCommandError("stale", "已离开原剪辑，没有更新其他工程。");
    if (value.state === "accepted") { this.result(op, value.result); if (value.undoneBy != null && !uuid.safeParse(value.undoneBy).success) throw invalidReceipt(); return this.settled({ ...op, state: "accepted", result: value.result as Record<string, unknown>, ...(value.undoneBy ? { undoneBy: String(value.undoneBy) } : {}) }); }
    if (value.state === "rejected" && value.result == null && typeof value.code === "string" && value.code) return this.settled({ ...op, state: "rejected", code: value.code });
    throw invalidReceipt();
  }
  async recoverPending(isCurrent = () => true): Promise<TimelineCommandOperation[]> {
    for (const op of this.entries().filter(row => row.state === "pending")) {
      if (!isCurrent()) break;
      try { await this.recover(op.id, isCurrent); } catch { /* Unknown/denied receipts remain pending under the same ID. */ }
    }
    return this.entries();
  }
}
