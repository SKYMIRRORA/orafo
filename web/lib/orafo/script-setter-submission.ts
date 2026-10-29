import { z } from "zod";
import { cacheScopeNamespace, type CacheScope } from "./cache/scope";
import { ScriptSetterProtocolError } from "./script-setter-client";
import type { ScriptSetterScope } from "./script-setter-v2";

const sha = z.string().regex(/^[a-f0-9]{64}$/);
const uuid = z.string().uuid();
const recordSchema = z.object({
  schemaVersion: z.literal(1), scopeKey: z.string(),
  commandId: uuid, selectionDigest: sha, previewDigest: sha,
  expectedRevision: z.number().int().min(0).max(Number.MAX_SAFE_INTEGER),
  expectedId: uuid.optional(),
  briefRef: z.object({ id: uuid, revision: z.number().int().positive(), digest: sha }).strict().optional(),
  runId: uuid.optional(), sourceHash: sha.optional(),
  state: z.enum(["saving", "ready", "submitting", "accepted", "resolved", "refused"]),
  updatedAt: z.number().int().positive(),
}).strict();
export type ScriptSetterSubmission = z.infer<typeof recordSchema>;
type StorageLike = Pick<Storage, "getItem" | "setItem">;
type LocksLike = { request<T>(name: string, callback: () => Promise<T>): Promise<T> };
function browserStorage(): StorageLike | null { try { return typeof localStorage === "undefined" ? null : localStorage; } catch { return null; } }

/** Only recovery metadata lives here. Author text belongs to the dedicated draft,
 * and task results/usage remain on the original server Run. */
export class ScriptSetterSubmissionJournal {
  readonly scopeKey: string;
  readonly storageKey: string;
  constructor(cache: CacheScope, scope: ScriptSetterScope, private readonly storage: StorageLike | null = browserStorage(), private readonly locks: LocksLike | null = typeof navigator !== "undefined" ? navigator.locks ?? null : null) {
    this.scopeKey = JSON.stringify([cacheScopeNamespace(cache), scope.projectId, scope.branchId, scope.scriptEntityId]);
    this.storageKey = `orafo:script-setter-submission:v2:${this.scopeKey}`;
  }
  read(): ScriptSetterSubmission | null {
    if (!this.storage) throw new ScriptSetterProtocolError("本机提交记录无法保存，请保留当前输入；本次尚未发送生成。");
    let raw: string | null;
    try { raw = this.storage.getItem(this.storageKey); } catch { throw new ScriptSetterProtocolError("本机提交记录无法读取，输入仍保留；本次尚未发送生成。"); }
    if (raw === null) return null;
    try {
      const value = recordSchema.parse(JSON.parse(raw));
      if (value.scopeKey !== this.scopeKey || value.runId && (!value.briefRef || !value.sourceHash) || ["submitting", "accepted"].includes(value.state) && !value.runId || value.state === "ready" && !value.briefRef) throw new Error("scope");
      return value;
    } catch { throw new ScriptSetterProtocolError("原提交记录需要核对，已保留记录和输入；没有创建新任务。"); }
  }
  write(record: ScriptSetterSubmission): ScriptSetterSubmission {
    const parsed = recordSchema.safeParse(record);
    if (!parsed.success || parsed.data.scopeKey !== this.scopeKey || record.runId && (!record.briefRef || !record.sourceHash) || ["submitting", "accepted"].includes(record.state) && !record.runId || record.state === "ready" && !record.briefRef || !this.storage) throw new ScriptSetterProtocolError("提交记录尚未保存，输入仍保留；本次没有发送生成。");
    const raw = JSON.stringify(parsed.data);
    try {
      this.storage.setItem(this.storageKey, raw);
      if (this.storage.getItem(this.storageKey) !== raw) throw new Error("unconfirmed");
    } catch { throw new ScriptSetterProtocolError("提交记录尚未保存，输入仍保留；本次没有发送生成。"); }
    return parsed.data;
  }
  patch(expected: ScriptSetterSubmission, change: Partial<ScriptSetterSubmission>): ScriptSetterSubmission | null {
    const current = this.read();
    if (!current || current.commandId !== expected.commandId || current.selectionDigest !== expected.selectionDigest || expected.runId && current.runId !== expected.runId) return null;
    return this.write({ ...current, ...change, schemaVersion: 1, scopeKey: this.scopeKey, commandId: current.commandId, selectionDigest: current.selectionDigest, updatedAt: Date.now() });
  }
  async withLock<T>(work: () => Promise<T>): Promise<T> {
    if (!this.locks) throw new ScriptSetterProtocolError("当前浏览器无法建立跨窗口提交锁，设定仍可保存；本次没有发送生成。");
    return this.locks.request(`orafo:script-setter-submit:${this.scopeKey}`, work);
  }
}

export async function scriptSetterTextDigest(text: string): Promise<string> {
  const result = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return Array.from(new Uint8Array(result), value => value.toString(16).padStart(2, "0")).join("");
}
