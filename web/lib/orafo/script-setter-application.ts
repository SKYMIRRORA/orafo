import { z } from "zod";
import { cacheScopeNamespace, type CacheScope } from "./cache/scope";
import { api, OrafoApiError, type Http } from "./http";
import { applyScriptSetterDocument, readScriptSetterApplication, isScriptSetterDefiniteRejection, ScriptSetterProtocolError, type ScriptSetterApplication, type ScriptSetterApplyInput } from "./script-setter-client";
import type { ScriptSetterBriefRef, ScriptSetterScope } from "./script-setter-v2";

const uuid = z.string().uuid();
const requestSchema = z.object({ commandId: uuid, projectId: uuid, branchId: uuid, scriptEntityId: uuid, runId: uuid, briefRef: z.object({ id: uuid, revision: z.number().int().positive(), digest: z.string().regex(/^[a-f0-9]{64}$/) }).strict() }).strict();
const recordSchema = z.object({ schemaVersion: z.literal(1), namespace: z.string(), request: requestSchema, state: z.enum(["pending", "applied", "refused", "retryable_refusal"]), rejectionStatus: z.union([z.literal(401), z.literal(403), z.literal(429)]).optional() }).strict().refine(record => record.state === "retryable_refusal" ? record.rejectionStatus !== undefined : record.rejectionStatus === undefined);
type ApplicationRecord = z.infer<typeof recordSchema>;
type StorageLike = Pick<Storage, "getItem" | "setItem">;
type LockLike = { request<T>(name: string, callback: () => Promise<T>): Promise<T> };
type Options = { storage?: StorageLike | null; locks?: LockLike | null; http?: Pick<Http, "request">; uuid?: () => string; assertCurrent?: () => void };
function storageDefault(): StorageLike | null { try { return typeof localStorage === "undefined" ? null : localStorage; } catch { return null; } }

/** A result write is its own durable operation, independent of provider state.
 * No text is copied here and no original Run can be recreated by this journal. */
export class ScriptSetterApplicationJournal {
  readonly namespace: string;
  readonly key: string;
  private readonly storage: StorageLike | null;
  private readonly locks: LockLike | null;
  private readonly http: Pick<Http, "request">;
  private readonly uuid: () => string;
  private readonly assertCurrent: (() => void) | undefined;
  constructor(private readonly cache: CacheScope, private readonly scope: ScriptSetterScope, private readonly runId: string, options: Options = {}) {
    this.namespace = JSON.stringify([cacheScopeNamespace(cache), scope.projectId, scope.branchId, scope.scriptEntityId, runId]);
    this.key = `orafo:script-setter-application:v2:${this.namespace}`;
    this.storage = options.storage === undefined ? storageDefault() : options.storage;
    this.locks = options.locks === undefined ? typeof navigator === "undefined" ? null : navigator.locks ?? null : options.locks;
    this.http = options.http ?? api; this.uuid = options.uuid ?? (() => crypto.randomUUID());
    this.assertCurrent = options.assertCurrent;
  }
  read(): ApplicationRecord | null {
    if (!this.storage) throw new ScriptSetterProtocolError("本机写回记录无法读取，生成结果仍在原任务中；没有覆盖正文。");
    try {
      const raw = this.storage.getItem(this.key); if (raw === null) return null;
      const record = recordSchema.parse(JSON.parse(raw));
      if (record.namespace !== this.namespace || record.request.runId !== this.runId || record.request.projectId !== this.scope.projectId || record.request.branchId !== this.scope.branchId || record.request.scriptEntityId !== this.scope.scriptEntityId) throw new Error("scope");
      return record;
    } catch { throw new ScriptSetterProtocolError("原写回记录需要核对，结果仍在原任务中；没有创建新写回请求。"); }
  }
  private write(record: ApplicationRecord) {
    if (!this.storage || !recordSchema.safeParse(record).success) throw new ScriptSetterProtocolError("写回记录尚未保存，生成结果仍在原任务中；没有覆盖正文。");
    const raw = JSON.stringify(record);
    try { this.storage.setItem(this.key, raw); if (this.storage.getItem(this.key) !== raw) throw new Error("unconfirmed"); }
    catch { throw new ScriptSetterProtocolError("写回记录尚未保存，生成结果仍在原任务中；没有覆盖正文。"); }
  }
  private complete(record: ApplicationRecord, receipt: ScriptSetterApplication): ScriptSetterApplication {
    // A server ACK is historical fact even if the user edited while it was in
    // flight. Persist it before rejecting this stale consumer; recovery must
    // query the original command, while the caller must not refresh new text.
    this.write({ ...record, state: "applied", rejectionStatus: undefined });
    this.assertCurrent?.();
    return receipt;
  }
  async apply(briefRef: ScriptSetterBriefRef): Promise<ScriptSetterApplication> {
    if (!this.locks) throw new ScriptSetterProtocolError("当前浏览器无法核对跨窗口写回，生成结果仍在原任务中；没有覆盖正文。");
    return this.locks.request(`orafo:script-setter-application:${this.namespace}`, async () => {
      this.assertCurrent?.();
      let record = this.read();
      let newOperation = !record;
      if (!record) {
        const request: ScriptSetterApplyInput = { ...this.scope, commandId: this.uuid(), runId: this.runId, briefRef };
        record = { schemaVersion: 1, namespace: this.namespace, request, state: "pending" }; this.write(record);
      }
      if (record.request.briefRef.id !== briefRef.id || record.request.briefRef.revision !== briefRef.revision || record.request.briefRef.digest !== briefRef.digest) throw new ScriptSetterProtocolError();
      if (record.state === "refused" || record.state === "retryable_refusal") {
        let receipt: ScriptSetterApplication | undefined;
        try {
          receipt = await readScriptSetterApplication(record.request, this.cache.actorId, this.http);
        } catch (error) {
          // Only a recorded, definite temporary refusal plus an explicit 404
          // permits this user action to retry the exact same operation. Lost
          // writes, old refusals, and uncertain GETs can never re-POST.
          if (record.state !== "retryable_refusal" || !(error instanceof OrafoApiError) || error.status !== 404) throw error;
        }
        if (receipt) return this.complete(record, receipt);
        this.assertCurrent?.();
        record = { ...record, state: "pending", rejectionStatus: undefined };
        this.write(record);
        newOperation = true;
      }
      let receipt: ScriptSetterApplication;
      try {
        receipt = newOperation
          ? await applyScriptSetterDocument(record.request, this.cache.actorId, this.http, this.assertCurrent)
          : await readScriptSetterApplication(record.request, this.cache.actorId, this.http);
      } catch (error) {
        if (newOperation && isScriptSetterDefiniteRejection(error)) {
          const rejectionStatus = [401, 403, 429].includes(error.status) ? error.status as 401 | 403 | 429 : undefined;
          this.write({ ...record, state: rejectionStatus ? "retryable_refusal" : "refused", rejectionStatus });
        }
        throw error;
      }
      return this.complete(record, receipt);
    });
  }
}
