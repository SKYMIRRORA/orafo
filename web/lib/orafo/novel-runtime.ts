import { z } from "zod";
import { currentSession } from "./auth";
import { api, OrafoApiError } from "./http";
import { getCapabilities, getRun, TERMINAL_STATES, type RunRow } from "./runtime";
import { loadNovelRecords, saveNovelRecord, NovelStoreError, type NovelRecord, type NovelScope } from "./novel-store";

const jobSchema = z.object({
  version: z.literal(1), key: z.string().min(1).max(300), runId: z.string().uuid(),
  goal: z.string().min(1), sourceHash: z.string().regex(/^[a-f0-9]{64}$/), maxOutputTokens: z.number().int().min(1).max(16384),
  actorId: z.string().uuid(), workspaceId: z.string().uuid(),
  state: z.enum(["prepared", "submitted", "unknown", "waiting", "succeeded", "failed", "cancel_requested", "cancelled", "interrupted"]),
  thinkingDisabled: z.boolean(), createdAt: z.string().datetime(), updatedAt: z.string().datetime(),
  text: z.string().optional(), reason: z.string().optional(),
  cancelInput: z.object({ messageId: z.string().uuid(), expectedPlanRevision: z.number().int().positive() }).strict().optional(),
}).strict();
export type NovelTextJob = z.infer<typeof jobSchema>;
export type NovelTextInput = { key: string; goal: string; sourceHash: string; maxOutputTokens?: number };
export type NovelTextResult = { runId: string; text: string };
type Journal = NovelRecord<NovelTextJob>;
const KIND = "runtime";
const stopped = () => new DOMException("已停止等待，可稍后查询原文字任务。", "AbortError");

async function actor() {
  const session = await currentSession();
  if (!session) throw new NovelStoreError("登录已过期，请重新登录后查询原任务。", "unauthenticated");
  return session;
}
function parse(record: NovelRecord): Journal {
  const job = jobSchema.safeParse(record.value);
  if (!job.success || job.data.key !== record.key || new TextEncoder().encode(job.data.goal).length > 32000) throw new NovelStoreError("原文字任务记录无法核对，请保留原编号。", "job_invalid");
  return { ...record, value: job.data };
}
export async function loadNovelJobs(scope: NovelScope): Promise<NovelTextJob[]> {
  const session = await actor();
  const records = await loadNovelRecords(scope);
  return records.filter((record) => record.kind === KIND).map(parse).filter((record) => record.value.actorId === session.user.id && record.value.workspaceId === session.workspace.id).map((record) => record.value);
}
async function journal(scope: NovelScope, key: string): Promise<Journal | undefined> {
  const session = await actor();
  const record = (await loadNovelRecords(scope)).find((item) => item.kind === KIND && item.key === key);
  if (!record) return undefined;
  const value = parse(record);
  if (value.value.actorId !== session.user.id || value.value.workspaceId !== session.workspace.id) throw new NovelStoreError("这份原任务由其他账户提交，请由原作者查询。", "job_actor_mismatch");
  return value;
}
async function update(scope: NovelScope, record: Journal, patch: Partial<NovelTextJob>): Promise<Journal> {
  return saveNovelRecord(scope, KIND, record.key, { ...record.value, ...patch, updatedAt: new Date().toISOString() }, record.revision);
}
function check(run: RunRow, scope: NovelScope, job: NovelTextJob) {
  if (run.id !== job.runId || run.modality !== "text" || run.goal !== job.goal || run.scope?.projectId !== scope.projectId || run.scope.branchId !== scope.branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== scope.scriptId) throw new NovelStoreError("原文字任务的输入或对象身份不一致，没有继续处理。", "run_mismatch");
}
async function delay(signal: AbortSignal) {
  if (signal.aborted) throw stopped();
  await new Promise<void>((resolve, reject) => {
    const onAbort = () => { clearTimeout(timer); signal.removeEventListener("abort", onAbort); reject(stopped()); };
    const timer = setTimeout(() => { signal.removeEventListener("abort", onAbort); resolve(); }, 800);
    signal.addEventListener("abort", onAbort, { once: true });
  });
}
async function readOriginal(scope: NovelScope, record: Journal): Promise<RunRow> {
  try {
    const run = await getRun(record.value.runId);
    check(run, scope, record.value);
    return run;
  } catch (error) {
    if (error instanceof OrafoApiError && error.status === 404) throw new NovelStoreError(`暂未查到原任务 ${record.value.runId}；未确认是否受理，请保留记录，不会重新提交。`, "run_not_visible");
    throw error;
  }
}
async function observe(scope: NovelScope, record: Journal, signal: AbortSignal, initial?: RunRow): Promise<NovelTextResult> {
  let run = initial ?? await readOriginal(scope, record);
  const began = Date.now();
  while (true) {
    check(run, scope, record.value);
    if (signal.aborted) throw stopped();
    if (TERMINAL_STATES.includes(run.state)) {
      const fresh = await journal(scope, record.key);
      if (!fresh || fresh.value.runId !== record.value.runId) throw new NovelStoreError("原任务记录已变化，请重新读取。", "job_changed");
      const state = run.state as "succeeded" | "failed" | "cancelled" | "interrupted";
      if (fresh.value.state !== state || fresh.value.text !== run.result?.text) await update(scope, fresh, { state, ...(run.result?.text === undefined ? {} : { text: run.result.text }), reason: run.reason });
      if (state !== "succeeded") throw new NovelStoreError(`原文字任务${state === "cancelled" ? "已取消" : state === "interrupted" ? "已中断" : "未成功"}，保留原编号，没有重新生成。`, `run_${state}`);
      if (typeof run.result?.text !== "string" || !run.result.text.trim()) throw new NovelStoreError("原任务没有可读取的文字结果，没有采用。", "result_missing");
      return { runId: run.id, text: run.result.text };
    }
    if (["waiting_external", "waiting_input", "waiting_approval", "paused"].includes(run.state) || Date.now() - began > 300_000) throw new NovelStoreError(`原任务 ${run.id} 尚未完成，请稍后查询原任务。`, "run_waiting");
    await delay(signal);
    run = await readOriginal(scope, record);
  }
}

// Only the invocation that created and read back this journal may dispatch.
// An existing key, including a prepared record, is read-only recovery forever.
export async function runNovelText(scope: NovelScope, input: NovelTextInput, signal: AbortSignal): Promise<NovelTextResult> {
  if (signal.aborted) throw stopped();
  const maxOutputTokens = input.maxOutputTokens ?? 12000;
  if (!input.goal.trim() || new TextEncoder().encode(input.goal).length > 32000 || !/^[a-f0-9]{64}$/.test(input.sourceHash) || !Number.isSafeInteger(maxOutputTokens) || maxOutputTokens < 1 || maxOutputTokens > 16384) throw new NovelStoreError("文字输入超过 32,000 字节或预算、来源摘要无效，没有提交模型。", "input_invalid");
  const old = await journal(scope, input.key);
  if (old) {
    if (old.value.goal !== input.goal || old.value.sourceHash !== input.sourceHash || old.value.maxOutputTokens !== maxOutputTokens) throw new NovelStoreError("此任务标识已经固定另一份输入，请先核对原任务。", "job_identity_conflict");
    return observe(scope, old, signal);
  }
  const session = await actor();
  const capabilities = await getCapabilities();
  const capability = capabilities.find((item) => item.id === "text.generate" && item.available);
  if (!capability) throw new NovelStoreError("文字模型尚未配置，请先检查文字能力。", "text_unavailable");
  if (signal.aborted) throw stopped();
  const now = new Date().toISOString();
  let record = await saveNovelRecord<NovelTextJob>(scope, KIND, input.key, { version: 1, key: input.key, runId: crypto.randomUUID(), goal: input.goal, sourceHash: input.sourceHash, maxOutputTokens, actorId: session.user.id, workspaceId: session.workspace.id, state: "prepared", thinkingDisabled: capability.model === "MiniMax-M3" && capability.parameters?.thinking?.options?.includes("disabled") === true, createdAt: now, updatedAt: now }, null);
  if (signal.aborted) throw stopped();
  record = await update(scope, record, { state: "submitted" });
  if (signal.aborted) throw stopped();
  let accepted: RunRow;
  try {
    accepted = await api.request<RunRow>("POST", "/runtime/runs", { id: record.value.runId, projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.scriptId, goal: record.value.goal, modality: "text", mode: "delegate", budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens, maxDurationSeconds: 300 }, ...(record.value.thinkingDisabled ? { text: { thinking: "disabled" } } : {}) });
  } catch (error) {
    // A lost write acknowledgement is not a failed generation. Even a 404 on
    // later reads cannot grant another submission for this persisted key.
    try { await update(scope, record, { state: error instanceof OrafoApiError && error.status >= 400 && error.status < 500 ? "failed" : "unknown", reason: "原提交回执未确认，请按原编号查询。" }); } catch { /* The submitted journal remains the recovery authority. */ }
    throw new NovelStoreError(`文字提交回执未确认，请查询原任务 ${record.value.runId}，不会重新提交。`, "submit_unconfirmed");
  }
  return observe(scope, record, signal, accepted);
}
export async function resumeNovelText(scope: NovelScope, key: string, signal: AbortSignal): Promise<NovelTextResult> {
  if (signal.aborted) throw stopped();
  const record = await journal(scope, key);
  if (!record) throw new NovelStoreError("没有找到这份原文字任务记录。", "job_not_found");
  return observe(scope, record, signal);
}
export async function cancelNovelText(scope: NovelScope, key: string): Promise<boolean> {
  let record = await journal(scope, key);
  if (!record) throw new NovelStoreError("没有找到这份原文字任务记录。", "job_not_found");
  const run = await readOriginal(scope, record);
  if (TERMINAL_STATES.includes(run.state)) return false;
  if (record.value.cancelInput) {
    // A previously sent cancel is queried by its original message id only.
    const identity = record.value.cancelInput;
    const response = await api.request<{ inputs: { messageId: string; runId: string; kind: string; expectedPlanRevision: number }[] }>("GET", `/runtime/runs/${run.id}/inputs`);
    if (!response.inputs?.some((input) => input.messageId === identity.messageId && input.runId === run.id && input.kind === "cancel" && input.expectedPlanRevision === identity.expectedPlanRevision)) throw new NovelStoreError("原取消尚未查到，请保留原消息编号继续查询，不会重复发送。", "cancel_unconfirmed");
    return true;
  }
  const input = { messageId: crypto.randomUUID(), expectedPlanRevision: run.planRevision };
  record = await update(scope, record, { state: "cancel_requested", cancelInput: input });
  await api.request("POST", `/runtime/runs/${run.id}/inputs`, { ...input, kind: "cancel" });
  return true;
}
