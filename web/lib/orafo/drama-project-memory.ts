import { captureSessionOperation, sessionOperationHttp } from './session-operation';
import { teamRecipeSelectionSchema, teamRecipeQuery, type TeamRecipeSelection } from './team-recipe-selection';
import { z } from "zod";
import { api, OrafoApiError, type Http } from "./http";
import type { DramaScope } from "./drama-production";
import { requireProjectContextTask, type ProjectContextTaskType } from './drama-context-task';

const uuid = z.string().uuid(), sha = z.string().regex(/^[a-f0-9]{64}$/);
const array = <T extends z.ZodTypeAny>(schema: T) => z.array(schema).nullable().transform(value => value ?? []);
export const projectMemoryPolicySchema = z.object({ mode: z.enum(["disabled", "confirmed_project"]), maxEntries: z.number().int().min(1).max(20).optional(), maxCharacters: z.number().int().min(1).max(8000).optional() }).strict();
export type ProjectMemoryPolicy = z.infer<typeof projectMemoryPolicySchema>;
export const projectMemoryPinSchema = z.object({ id: uuid, digest: sha }).strict();
export const projectMemorySelectionSchema = z.object({ schemaVersion: z.literal(1), pin: projectMemoryPinSchema, scopeDigest: sha, entries: array(z.object({ memoryId: uuid, revision: z.number().int().positive(), valueSHA256: sha }).strict()), inherited: z.boolean() }).strict();
export type ProjectMemorySelection = z.infer<typeof projectMemorySelectionSchema>;
const contextSchema = z.object({ schemaVersion: z.literal(1), branchId: uuid.nullable(), entityIds: array(uuid), role: z.string(), sourcePins: array(z.record(z.string(), z.unknown())), overrides: array(z.string()), storyScope: z.unknown().nullable(), validUntil: z.string().nullable() });
const entrySchema = z.object({ id: uuid, workspaceId: uuid, projectId: uuid, actorId: uuid, kind: z.string(), predicate: z.string(), value: z.string(), source: z.string(), status: z.string(), revision: z.number().int().positive(), context: contextSchema.nullable().optional(), createdAt: z.string() }).passthrough();
export type ProjectMemoryEntry = z.infer<typeof entrySchema>;
const decisionSchema = z.object({ memoryId: uuid, revision: z.number().int().positive(), decision: z.string(), code: z.string(), role: z.string(), score: z.number(), valueSHA256: sha.optional(), sourcePins: array(z.record(z.string(), z.unknown())).optional() }).passthrough();
const retrievalSchema = z.object({ id: uuid, schemaVersion: z.literal(1), kind: z.string(), scope: z.object({ workspaceId: uuid, projectId: uuid, branchId: uuid, actorId: uuid, entityIds: array(uuid) }).passthrough(), request: z.object({ query: z.string() }).passthrough().nullable(), digest: sha, scopeDigest: z.string().optional(), state: z.string(), selected: array(entrySchema), decisions: array(decisionSchema), blockingCodes: array(z.string()), filteredCounts: z.record(z.string(), z.number()).nullable(), payloadDeleted: z.boolean() }).passthrough();
export type ProjectMemoryRetrieval = z.infer<typeof retrievalSchema>;
const previewSchema = z.object({ projectId: uuid, branchId: uuid, targetObjectId: uuid, taskType: z.string(), queryDigest: sha, usable: z.boolean(), selection: projectMemorySelectionSchema.optional(), retrieval: retrievalSchema, blockingCodes: array(z.string()) });
export type ProjectMemoryPreview = z.infer<typeof previewSchema>;
const actionSchema = z.enum(["create", "confirm", "disable", "contested", "forget"]);
export type ProjectMemoryAction = z.infer<typeof actionSchema>;
const receiptSchema = z.object({ commandId: uuid, projectId: uuid, branchId: uuid, targetObjectId: uuid, action: actionSchema, memoryId: uuid, revision: z.number().int().positive(), status: z.string(), createdAt: z.string() }).strict();
export type ProjectMemoryReceipt = z.infer<typeof receiptSchema>;
const operationSchema = z.object({ teamRecipeSelection:teamRecipeSelectionSchema.optional(), id: uuid, kind: z.enum(["command", "preview"]), state: z.enum(["pending", "accepted", "rejected"]), requestDigest: sha, createdAt: z.string(), action: actionSchema.optional(), memoryId: uuid.optional(), expectedRevision: z.number().int().nonnegative().optional(), expectedStatus: z.string().optional(), taskType: z.string().optional(), queryDigest: sha.optional(), receipt: receiptSchema.optional() }).strict();
export type ProjectMemoryOperation = z.infer<typeof operationSchema>;
const journalSchema = z.object({ version: z.literal(1), scope: z.string(), operations: z.array(operationSchema).max(200) }).strict();
export type NewProjectMemory = { kind: "preference" | "lesson"; predicate: string; value: string; source: string; status: "candidate" | "confirmed"; validUntil?: string };
const usageSchema = z.object({ planId: uuid, taskId: uuid, generation: z.number().int().positive(), runId: uuid, memorySelections: array(projectMemorySelectionSchema), memoryInvalidated: z.boolean(), memoryPayloadDeleted: z.boolean(), usages: array(z.object({ operationId: z.string().min(1), step: z.number().int().nonnegative(), attemptStatus: z.string(), usageCertainty: z.string(), pins: array(projectMemoryPinSchema.extend({ inherited: z.boolean() })), memoryIds: array(uuid) }).strict()) }).strict();
export type ProjectMemoryUsage = z.infer<typeof usageSchema>;
export class ProjectMemoryError extends Error {
  constructor(readonly code: "invalid" | "scope" | "journal" | "pending", message: string) { super(message); this.name = "ProjectMemoryError"; }
}
const invalid = () => new ProjectMemoryError("invalid", "制作记忆原回执无法核对，请保留原操作身份继续查询。");
const scopeError = () => new ProjectMemoryError("scope", "制作记忆工程、分支、作者或原文稿不匹配，内容已停止显示。");
const journalError = () => new ProjectMemoryError("journal", "无法可靠保存制作记忆原操作身份，没有发送新请求。");
export const projectMemoryAccessDenied = (error: unknown) => error instanceof OrafoApiError && [401, 403, 404].includes(error.status) || error instanceof ProjectMemoryError && error.code === "scope";
const definite = (error: unknown) => error instanceof OrafoApiError && error.code !== 'auth_scope_changed' && error.status >= 400 && error.status < 500 && ![408, 425, 429].includes(error.status);
export async function projectMemoryDigest(value: string): Promise<string> { return Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(value))), byte => byte.toString(16).padStart(2, "0")).join(""); }
export function projectMemoryGoalKey(taskType: string, goal: string): string { return JSON.stringify([taskType, goal]); }
export function projectMemoryFrameKey(scope: DramaScope, taskType: string, goal: string, basisKey: string): string { return JSON.stringify([scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId, taskType, goal, basisKey]); }
function validText(value: string, max: number) { return !!value.trim() && Array.from(value.trim()).length <= max && !value.includes("\0") && !/[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/u.test(value); }
/** Journals contain immutable request identities and hashes only. No entry or retrieval body is cached. */
export class DramaProjectMemoryClient {
  private readonly http: Pick<Http, "request">;
  private readonly storage: Pick<Storage, "getItem" | "setItem"> | undefined;
  private readonly identity: string;
  private readonly slot: string;
  private busy = false;
  private operationGuard: (() => void) | null = null;
  private readonly enforceSession: boolean;
  constructor(readonly scope: DramaScope, deps: { http?: Pick<Http, "request">; storage?: Pick<Storage, "getItem" | "setItem"> } = {}) {
    if (Object.values(scope).some(value => !uuid.safeParse(value).success)) throw scopeError();
    this.enforceSession = !deps.http; this.http = deps.http ?? sessionOperationHttp(scope,()=>this.operationGuard);
    try { this.storage = deps.storage ?? (typeof localStorage === "undefined" ? undefined : localStorage); } catch { this.storage = undefined; }
    this.identity = [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId].join(":");
    this.slot = `orafo:drama-project-memory:v1:${this.identity}`;
  }
  private query() { return new URLSearchParams({ projectId: this.scope.projectId, branchId: this.scope.branchId, targetObjectId: this.scope.targetId }).toString(); }
  operations(): ProjectMemoryOperation[] {
    try { if (!this.storage) throw journalError(); const raw = this.storage.getItem(this.slot); if (raw === null) return []; const parsed = journalSchema.parse(JSON.parse(raw)); if (parsed.scope !== this.identity) throw journalError(); return parsed.operations; } catch { throw journalError(); }
  }
  private save(operation: ProjectMemoryOperation) {
    this.operationGuard?.();
    const before = this.operations(), old = before.find(value => value.id === operation.id);
    if (old && (old.kind !== operation.kind || old.requestDigest !== operation.requestDigest)) throw scopeError();
    const operations = [...before.filter(value => value.id !== operation.id), operationSchema.parse(operation)];
    while (operations.length > 200) { const index = operations.findIndex(value => value.state !== "pending"); if (index < 0) throw journalError(); operations.splice(index, 1); }
    const raw = JSON.stringify({ version: 1, scope: this.identity, operations });
    try { if (!this.storage) throw journalError(); this.storage.setItem(this.slot, raw); if (this.storage.getItem(this.slot) !== raw) throw journalError(); } catch { throw journalError(); }
  }
  private async exclusive<T>(fn: () => Promise<T>): Promise<T> { if (this.busy || this.operations().some(value => value.state === "pending")) throw new ProjectMemoryError("pending", "原制作记忆操作结果待核对，请查询原 ID，不能重新发送。"); const guard=captureSessionOperation(this.scope,this.enforceSession); guard(); this.operationGuard=guard; this.busy = true; try { return await fn(); } finally { this.busy = false; this.operationGuard=null; } }
  private checkEntry(entry: ProjectMemoryEntry) {
    const context = entry.context;
    if (entry.workspaceId !== this.scope.workspaceId || entry.projectId !== this.scope.projectId || !["preference", "lesson"].includes(entry.kind) || !context || context.branchId !== this.scope.branchId || context.entityIds.length !== 1 || context.entityIds[0] !== this.scope.targetId || context.role !== entry.kind || context.sourcePins.length || context.overrides.length || context.storyScope != null) throw scopeError();
    if (entry.status === "deleted" && (entry.value !== "" || entry.source !== "[deleted]")) throw invalid();
    return entry;
  }
  async list(after = "") { const raw = await this.http.request<unknown>("GET", `/runtime/drama-agents/v1/memories?${this.query()}&limit=30${after ? `&after=${encodeURIComponent(after)}` : ""}`); const parsed = z.object({ items: array(entrySchema), nextCursor: z.string(), hasMore: z.boolean() }).safeParse(raw); if (!parsed.success) throw invalid(); parsed.data.items.forEach(value => this.checkEntry(value)); return parsed.data; }
  private checkReceipt(raw: unknown, op: ProjectMemoryOperation) {
    const result = receiptSchema.safeParse(raw); if (!result.success) throw invalid(); const value = result.data;
    if (value.commandId !== op.id || value.projectId !== this.scope.projectId || value.branchId !== this.scope.branchId || value.targetObjectId !== this.scope.targetId || value.action !== op.action || value.memoryId !== op.memoryId || value.revision !== (op.expectedRevision ?? -1) + 1) throw scopeError();
    const expected = { confirm: "confirmed", disable: "disabled", contested: "contested", forget: "deleted" }[value.action as "confirm"];
    if (op.expectedStatus && value.status !== op.expectedStatus || expected && value.status !== expected) throw invalid();
    return value;
  }
  async command(action: ProjectMemoryAction, entry: NewProjectMemory | ProjectMemoryEntry) {
    return this.exclusive(async () => {
      const creating = action === "create";
      if (creating) { const draft = entry as NewProjectMemory; if (!["preference", "lesson"].includes(draft.kind) || !["candidate", "confirmed"].includes(draft.status) || !validText(draft.predicate, 200) || !validText(draft.value, 4000) || !validText(draft.source, 500) || draft.validUntil && (!Number.isFinite(Date.parse(draft.validUntil)) || Date.parse(draft.validUntil) <= Date.now())) throw new ProjectMemoryError("invalid", "请填写有效的偏好或经验、内容及来源；有效期须在未来。"); }
      else this.checkEntry(entry as ProjectMemoryEntry);
      const request = { commandId: crypto.randomUUID(), projectId: this.scope.projectId, branchId: this.scope.branchId, targetObjectId: this.scope.targetId, action, memoryId: creating ? crypto.randomUUID() : (entry as ProjectMemoryEntry).id, expectedRevision: creating ? 0 : (entry as ProjectMemoryEntry).revision, ...(creating ? { entry } : {}) };
      const op: ProjectMemoryOperation = { id: request.commandId, kind: "command", state: "pending", requestDigest: await projectMemoryDigest(JSON.stringify(request)), action, memoryId: request.memoryId, expectedRevision: request.expectedRevision, expectedStatus: creating ? (entry as NewProjectMemory).status : ({ confirm: "confirmed", disable: "disabled", contested: "contested", forget: "deleted" } as Record<string, string>)[action], createdAt: new Date().toISOString() };
      this.save(op);
      try { const receipt = this.checkReceipt(await this.http.request("POST", "/runtime/drama-agents/v1/memory-commands", request), op); this.save({ ...op, state: "accepted", receipt }); return receipt; }
      catch (error) { if (definite(error)) this.save({ ...op, state: "rejected" }); throw error; }
    });
  }
  private async checkPreview(raw: unknown, op: ProjectMemoryOperation) {
    const parsed = previewSchema.safeParse(raw); if (!parsed.success) throw invalid(); const value = parsed.data, retrieval = value.retrieval;
    if (value.projectId !== this.scope.projectId || value.branchId !== this.scope.branchId || value.targetObjectId !== this.scope.targetId || value.taskType !== op.taskType || value.queryDigest !== op.queryDigest || retrieval.id !== op.id || retrieval.scope.workspaceId !== this.scope.workspaceId || retrieval.scope.projectId !== this.scope.projectId || retrieval.scope.branchId !== this.scope.branchId || retrieval.scope.actorId !== this.scope.userId || retrieval.scope.entityIds.length !== 1 || retrieval.scope.entityIds[0] !== this.scope.targetId || !retrieval.payloadDeleted && (!retrieval.request || await projectMemoryDigest(retrieval.request.query) !== op.queryDigest)) throw scopeError();
    if (value.selection && (value.selection.pin.id !== retrieval.id || value.selection.pin.digest !== retrieval.digest || value.selection.scopeDigest !== retrieval.scopeDigest)) throw scopeError();
    if (value.usable && (!value.selection || retrieval.payloadDeleted || value.blockingCodes.length || retrieval.blockingCodes.length || retrieval.selected.some(entry => entry.workspaceId !== this.scope.workspaceId || entry.projectId !== this.scope.projectId || entry.status !== "confirmed" || !["preference", "lesson"].includes(entry.kind) || entry.context && (entry.context.sourcePins.length || entry.context.role !== entry.kind)) || value.selection.entries.length !== retrieval.selected.length || value.selection.entries.some(ref => !retrieval.selected.some(entry => entry.id === ref.memoryId && entry.revision === ref.revision)))) throw invalid();
    if (value.usable && value.selection) for (const ref of value.selection.entries) { const entry = retrieval.selected.find(entry => entry.id === ref.memoryId)!; if (await projectMemoryDigest(entry.value) !== ref.valueSHA256) throw invalid(); }
    return value;
  }
  async preview(taskType: ProjectContextTaskType, goal: string, selection?: TeamRecipeSelection) {
    requireProjectContextTask(taskType);
    return this.exclusive(async () => {
      // This ordinary editor is limited to 4,000 scalars; no truncated query is substituted.
      if (!validText(goal, 4000) || Array.from(goal).length > 4000) throw invalid();
      const selected=selection?teamRecipeSelectionSchema.parse(selection):undefined;
      const request = { ...(selected?{teamRecipeSelection:selected}:{}), id: crypto.randomUUID(), projectId: this.scope.projectId, branchId: this.scope.branchId, targetObjectId: this.scope.targetId, taskType, goal };
      const op: ProjectMemoryOperation = { ...(selected?{teamRecipeSelection:selected}:{}), id: request.id, kind: "preview", state: "pending", requestDigest: await projectMemoryDigest(JSON.stringify(request)), taskType, queryDigest: await projectMemoryDigest(goal), createdAt: new Date().toISOString() };
      this.save(op);
      try { const result = await this.checkPreview(await this.http.request("POST", "/runtime/drama-agents/v1/memory-preview", request), op); this.save({ ...op, state: "accepted" }); return result; }
      catch (error) { if (definite(error)) this.save({ ...op, state: "rejected" }); throw error; }
    });
  }
  async recover(operation: ProjectMemoryOperation): Promise<{ receipt?: ProjectMemoryReceipt; preview?: ProjectMemoryPreview }> {
    const guard=captureSessionOperation(this.scope,this.enforceSession); guard();
    const original = this.operations().find(value => value.id === operation.id); if (!original || original.requestDigest !== operation.requestDigest || original.kind !== operation.kind) throw scopeError();
    try {
      if (original.kind === "command") { const receipt = this.checkReceipt(await this.http.request("GET", `/runtime/drama-agents/v1/memory-commands/${original.id}?${this.query()}`), original); guard(); this.save({ ...original, state: "accepted", receipt }); return { receipt }; }
      const preview = await this.checkPreview(await this.http.request("GET", `/runtime/drama-agents/v1/memory-previews/${original.id}?${this.query()}&taskType=${encodeURIComponent(original.taskType!)}&queryDigest=${original.queryDigest}${teamRecipeQuery(original.teamRecipeSelection)}`), original); guard(); this.save({ ...original, state: "accepted" }); return { preview };
    } catch (error) { if (error instanceof OrafoApiError && error.status === 404) throw new ProjectMemoryError("pending", `${error.message}。这不能证明原请求未受理；保留原 ID 与未发草稿，只查询原操作。`); throw error; }
  }
  async usage(planId: string, taskId: string, generation: number, runId: string) {
    if (![planId, taskId, runId].every(value => uuid.safeParse(value).success) || !Number.isInteger(generation) || generation < 1) throw scopeError();
    const parsed = usageSchema.safeParse(await this.http.request("GET", `/runtime/drama-agents/v1/plans/${planId}/tasks/${taskId}/generations/${generation}/memory-usage?projectId=${this.scope.projectId}&branchId=${this.scope.branchId}`));
    if (!parsed.success) throw invalid(); const value = parsed.data;
    if (value.planId !== planId || value.taskId !== taskId || value.generation !== generation || value.runId !== runId) throw scopeError();
    return value;
  }
  async originalRetrieval(pin: { id: string; digest: string }): Promise<ProjectMemoryRetrieval> {
    if (!projectMemoryPinSchema.safeParse(pin).success) throw scopeError();
    const parsed = retrievalSchema.safeParse(await this.http.request("GET", `/runtime/memory-retrievals/${pin.id}?projectId=${this.scope.projectId}&branchId=${this.scope.branchId}`));
    if (!parsed.success) throw invalid(); const value = parsed.data;
    if (value.id !== pin.id || value.digest !== pin.digest || value.scope.workspaceId !== this.scope.workspaceId || value.scope.projectId !== this.scope.projectId || value.scope.branchId !== this.scope.branchId || value.scope.actorId !== this.scope.userId || value.scope.entityIds.length !== 1 || value.scope.entityIds[0] !== this.scope.targetId) throw scopeError();
    if (value.payloadDeleted && (value.selected.length || value.request || value.decisions.length)) throw invalid();
    return value;
  }
}

/** Why 制作记忆 controls are grey while an original operation is pending (null when usable). */
export function dramaProjectMemoryPendingBlockedReason(pending: boolean): string | null {
  if (!pending) return null;
  return "原制作记忆操作结果待核对，请先在下方「查询此原操作」；在此之前新增、确认、检索与遗忘均不可用。";
}
