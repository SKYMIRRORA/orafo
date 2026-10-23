import { z } from "zod";
import type { Project } from "@/lib/studio";
import { api, OrafoApiError } from "./http";
import { getCapabilities, type RunRow } from "./runtime";
import { buildCreationSkillGoal, creationSkillFingerprint, parseCreationSkillProposal, type CreationSkillId, type CreationSkillProposal } from "./creation-skills";

const uuid = z.string().uuid();
const skill = z.enum(["script-rewrite", "cast-sheet", "shot-prompt"]);
const state = z.enum(["prepared", "pending", "succeeded", "failed", "applied", "dismissed"]);
const jobSchema = z.object({
  runId: uuid, projectId: uuid, branchId: uuid, targetObjectId: uuid, skillId: skill,
  instruction: z.string().trim().min(1).max(4000), sourceHash: z.string().regex(/^[a-f0-9]{64}$/),
  state, createdAt: z.string().datetime(),
}).strict();
export type CreationSkillJob = z.infer<typeof jobSchema>;
export type CreationSkillJobState = CreationSkillJob["state"];

const messages = {
  scope: "当前账号、工作室或工程范围不完整，请重新打开工程后继续。",
  journal: "原创作任务记录无法安全保存或读取，没有发送新的生成请求。请恢复浏览器存储后再试。",
  busy: "这项技能正在查询原任务，请等待当前查询结束。",
  unavailable: "文字模型还没有配置，请先在模型设置中启用文字模型。",
  mismatch: "原任务的账号、分支或创作内容已经变化，已保留原任务和当前稿件，没有重新生成。",
  pending: "原任务结果待核对，可能已经计费。请查询原任务，没有重新发送生成请求。",
  failed: "原文字任务已明确失败，当前稿件未改动。核对原任务后可再次明确生成新候选。",
  invalid: "原任务已返回，但结果格式无法核对，当前稿件未改动。请核对原运行记录。",
  rejected: "这次生成请求已明确被拒绝，当前稿件未改动。请核对账号、配置或输入后再试。",
  reference: "当前技能仅处理文字，工程绑定了当前文字通道尚不支持的参考控制。已有素材已保留，请选择可由文字完成的工程；本次未创建任务或调用模型。",
  material: "工程缺少本次创作必需的事实或来源，请先补全需求材料。原稿和素材已保留；本次未创建任务或调用模型。",
  exhausted: "已达单步上限，未返回可采用方案；原运行及费用记录保留，新候选需要再次明确生成并单独计费。",
  aborted: "已停止等待。原任务身份已保留，稍后可继续查询；没有取消或重新发送生成请求。",
  input: "请填写本次创作要求，控制在 4000 字以内。",
  size: "本次完整创作材料超过文字请求范围，请缩小任务范围后再试；原稿没有被截短。",
} as const;
export class CreationSkillRunError extends Error {
  constructor(readonly code: keyof typeof messages) { super(messages[code]); this.name = "CreationSkillRunError"; }
}
const error = (code: keyof typeof messages) => new CreationSkillRunError(code);
const BUDGET = { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 8192, maxDurationSeconds: 900 } as const;
const WAIT_MS = 300_000;
const active = new Set<string>();

/** Scope is workspace UUID + ':' + user UUID. Its order matches existing project journals. */
function scopeParts(scope: string): [string, string] {
  if (typeof scope !== "string") throw error("scope");
  const parts = scope.split(":");
  if (parts.length !== 2 || parts.some(value => !uuid.safeParse(value).success)) throw error("scope");
  return parts as [string, string];
}
function key(scope: string, projectId: string, skillId: CreationSkillId): string {
  scopeParts(scope);
  if (!uuid.safeParse(projectId).success || !skill.safeParse(skillId).success) throw error("scope");
  return `orafo:creation-skill:v1:${scope}:${projectId}:${skillId}`;
}
function storage(): Storage {
  try { if (typeof localStorage !== "undefined") return localStorage; } catch { /* Deny writes without a durable original identity. */ }
  throw error("journal");
}
const envelopeSchema = z.object({ schemaVersion: z.literal(1), scope: z.string(), goalHash: z.string().regex(/^[a-f0-9]{64}$/), job: jobSchema }).strict();
function readEnvelope(scope: string, projectId: string, skillId: CreationSkillId): z.infer<typeof envelopeSchema> | null {
  const slot = key(scope, projectId, skillId);
  try {
    const raw = storage().getItem(slot);
    if (raw === null) return null;
    const envelope = envelopeSchema.parse(JSON.parse(raw));
    if (envelope.scope !== scope || envelope.job.projectId !== projectId || envelope.job.skillId !== skillId) throw error("journal");
    return envelope;
  } catch { throw error("journal"); }
}
export function readCreationSkillJob(scope: string, projectId: string, skillId: CreationSkillId): CreationSkillJob | null {
  return readEnvelope(scope, projectId, skillId)?.job ?? null;
}
function identity(job: CreationSkillJob): string { const { state: _state, ...fixed } = jobSchema.parse(job); return JSON.stringify(fixed); }
function unresolved(job: CreationSkillJob): boolean { return job.state === "prepared" || job.state === "pending"; }
export function writeCreationSkillJob(scope: string, job: CreationSkillJob, goalHash?: string): CreationSkillJob {
  const parsed = jobSchema.safeParse(job);
  if (!parsed.success) throw error("journal");
  const slot = key(scope, job.projectId, job.skillId);
  const saved = readEnvelope(scope, job.projectId, job.skillId);
  const current = saved?.job;
  if (current && (current.runId === job.runId && identity(current) !== identity(job) || current.runId !== job.runId && unresolved(current))) throw error("mismatch");
  const expectedGoalHash = current?.runId === job.runId ? saved!.goalHash : goalHash;
  if (!expectedGoalHash || !/^[a-f0-9]{64}$/.test(expectedGoalHash) || current?.runId === job.runId && goalHash && goalHash !== expectedGoalHash) throw error("journal");
  const raw = JSON.stringify({ schemaVersion: 1, scope, goalHash: expectedGoalHash, job: parsed.data });
  try { const target = storage(); target.setItem(slot, raw); if (target.getItem(slot) !== raw) throw error("journal"); }
  catch { throw error("journal"); }
  return parsed.data;
}
export function markCreationSkillJob(scope: string, job: CreationSkillJob, next: CreationSkillJobState): CreationSkillJob {
  if (!state.safeParse(next).success) throw error("journal");
  const current = readCreationSkillJob(scope, job.projectId, job.skillId);
  if (!current || identity(current) !== identity(job)) throw error("mismatch");
  if (next === "dismissed") {
    if (current.state === "dismissed") return current;
    if (current.state !== "succeeded" && current.state !== "applied") throw error("mismatch");
    return writeCreationSkillJob(scope, { ...current, state: next });
  }
  // A late observer cannot undo an applied result or revive a completed task.
  if (current.state === "applied" || current.state === "dismissed" || current.state === "succeeded" && next === "pending" || current.state === "failed" && (next === "pending" || next === "prepared")) return current;
  if (next === "applied" && current.state !== "succeeded") throw error("mismatch");
  return writeCreationSkillJob(scope, { ...current, state: next });
}

async function hash(text: string): Promise<string> {
  try { const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text)); return Array.from(new Uint8Array(digest), value => value.toString(16).padStart(2, "0")).join(""); }
  catch { throw error("journal"); }
}
function notify(callback: ((job: CreationSkillJob) => void) | undefined, job: CreationSkillJob): void {
  try { void Promise.resolve(callback?.({ ...job })).catch(() => undefined); } catch { /* A UI callback cannot abandon an admitted Run. */ }
}
function checkAbort(signal?: AbortSignal): void { if (signal?.aborted) throw error("aborted"); }
function bounded<T>(promise: Promise<T>, signal: AbortSignal | undefined, deadline: number): Promise<T> {
  if (signal?.aborted) { void promise.catch(() => undefined); return Promise.reject(error("aborted")); }
  return new Promise((resolve, reject) => {
    const finish = (action: () => void) => { clearTimeout(timer); signal?.removeEventListener("abort", abort); action(); };
    const abort = () => finish(() => reject(error("aborted")));
    const timer = setTimeout(() => finish(() => reject(error("pending"))), Math.max(0, deadline - Date.now()));
    signal?.addEventListener("abort", abort, { once: true });
    promise.then(value => finish(() => resolve(value)), reason => finish(() => reject(reason)));
  });
}
async function pause(signal: AbortSignal | undefined, deadline: number): Promise<void> {
  await bounded(new Promise<void>(resolve => setTimeout(resolve, 500)), signal, deadline);
}
async function exclusive<T>(slot: string, operation: () => Promise<T>): Promise<T> {
  if (active.has(slot)) throw error("busy");
  active.add(slot);
  try {
    if (typeof navigator !== "undefined" && navigator.locks) return await navigator.locks.request(slot, { mode: "exclusive", ifAvailable: true }, lock => {
      if (!lock) throw error("busy");
      return operation();
    });
    if (typeof window !== "undefined") throw error("journal");
    return await operation(); // Node tests have one event loop; browsers require the cross-tab lock above.
  } finally { active.delete(slot); }
}
type Input = {
  project: Project; branchId: string; skillId: CreationSkillId; instruction: string; scope: string;
  signal?: AbortSignal; resume?: CreationSkillJob; onJob?: (job: CreationSkillJob) => void;
};
type BoundRun = Omit<RunRow, "result"> & {
  sessionId?: string; mode?: string; skillRef?: string; method?: unknown; budget?: typeof BUDGET; canvasAgent?: unknown;
  result?: (NonNullable<RunRow["result"]> & { outcome?: unknown; usageCertainty?: unknown; inputTokens?: unknown; outputTokens?: unknown }) | null;
};
function confirmedSingleStepWithoutProposal(run: BoundRun): boolean {
  const receipt = run.result;
  // This confirms only a completed provider response with no candidate and no
  // remaining step budget. It never asserts or changes billing settlement.
  return run.state === "paused" && run.reason === "MAX_STEPS_REACHED: existing outputs are preserved" && run.step === 1 && run.budget?.maxSteps === 1
    && receipt !== null && receipt !== undefined && receipt.outcome === "confirmed_succeeded" && receipt.usageCertainty === "reported"
    && typeof receipt.inputTokens === "number" && Number.isSafeInteger(receipt.inputTokens) && receipt.inputTokens >= 0
    && typeof receipt.outputTokens === "number" && Number.isSafeInteger(receipt.outputTokens) && receipt.outputTokens > 0
    && (receipt.text === undefined || receipt.text === "");
}
async function verifyRun(run: BoundRun, job: CreationSkillJob, goalHash: string, scope: string): Promise<void> {
  const [workspaceId, actorId] = scopeParts(scope);
  const actual = run?.scope as (RunRow["scope"] & { workspaceId?: string; actorId?: string }) | undefined;
  if (!run || run.id !== job.runId || run.sessionId !== job.runId || run.modality !== "text" || run.mode !== "delegate" || typeof run.goal !== "string" || await hash(run.goal) !== goalHash || !actual || actual.workspaceId !== workspaceId || actual.actorId !== actorId || actual.projectId !== job.projectId || actual.branchId !== job.branchId || actual.objectIds?.length !== 1 || actual.objectIds[0] !== job.targetObjectId || run.skillRef || run.method != null || run.canvasAgent != null || !run.budget || Object.entries(BUDGET).some(([name, value]) => run.budget?.[name as keyof typeof BUDGET] !== value)) throw error("mismatch");
}

export async function requestCreationSkill(input: Input): Promise<{ proposal: CreationSkillProposal; job: CreationSkillJob }> {
  const { project, branchId, skillId, scope, signal, onJob } = input;
  const slot = key(scope, project.id, skillId);
  if (!uuid.safeParse(branchId).success || !uuid.safeParse(project.script.id).success) throw error("scope");
  return exclusive(slot, async () => {
    checkAbort(signal);
    const envelope = readEnvelope(scope, project.id, skillId);
    const saved = envelope?.job;
    if (input.resume && (!saved || identity(saved) !== identity(input.resume))) throw error("mismatch");
    // A second click also recovers a ready result. Only an explicit dismissal
    // or a confirmed failure makes this slot eligible for a new admission.
    const original = input.resume ? saved! : saved && !["failed", "dismissed"].includes(saved.state) ? saved : null;
    const instruction = original?.instruction ?? input.instruction.trim();
    if (!instruction || instruction.length > 4000) throw error("input");
    const sourceHash = await hash(creationSkillFingerprint(project));
    if (original && (original.branchId !== branchId || original.targetObjectId !== project.script.id || original.skillId !== skillId)) throw error("mismatch");
    let goal = "";
    if (!original) {
      try { goal = buildCreationSkillGoal(project, skillId, instruction); } catch { throw error("size"); }
      if (typeof goal !== "string" || !goal.trim() || new TextEncoder().encode(goal).length > 32_000) throw error("size");
    }
    const goalHash = original ? envelope!.goalHash : await hash(goal);
    const deadline = Date.now() + WAIT_MS;
    let job: CreationSkillJob;
    let current: BoundRun;
    if (original) {
      job = original;
      try { current = await bounded(api.request<BoundRun>("GET", `/runtime/runs/${encodeURIComponent(job.runId)}`), signal, deadline); }
      catch (cause) { if (cause instanceof CreationSkillRunError) throw cause; throw error("pending"); }
    } else {
      let capabilities;
      try { capabilities = await bounded(getCapabilities(), signal, deadline); } catch (cause) { if (cause instanceof CreationSkillRunError) throw cause; throw error("unavailable"); }
      if (!capabilities.some(capability => capability.id === "text.generate" && capability.available)) throw error("unavailable");
      checkAbort(signal);
      job = writeCreationSkillJob(scope, { runId: crypto.randomUUID(), projectId: project.id, branchId, targetObjectId: project.script.id, skillId, instruction, sourceHash, state: "prepared", createdAt: new Date().toISOString() }, goalHash);
      notify(onJob, job);
      checkAbort(signal);
      job = markCreationSkillJob(scope, job, "pending");
      notify(onJob, job);
      try {
        current = await bounded(api.request<BoundRun>("POST", "/runtime/runs", { id: job.runId, sessionId: job.runId, projectId: project.id, branchId, targetObjectId: project.script.id, goal, modality: "text", mode: "delegate", budget: { ...BUDGET } }), signal, deadline);
      } catch (cause) {
        if (cause instanceof OrafoApiError && [400, 401, 403, 404, 422].includes(cause.status)) {
          job = markCreationSkillJob(scope, job, "failed"); notify(onJob, job);
          if (cause.code === "CREATION_SKILL_REFERENCE_UNSUPPORTED") throw error("reference");
          if (cause.code === "CREATION_SKILL_MATERIAL_REQUIRED") throw error("material");
          throw error("rejected");
        }
        if (cause instanceof CreationSkillRunError) throw cause;
        throw error("pending"); // Includes 409: another admission may already own this exact original identity.
      }
    }
    for (;;) {
      checkAbort(signal);
      await verifyRun(current, job, goalHash, scope);
      checkAbort(signal);
      if (current.state === "succeeded") {
        job = markCreationSkillJob(scope, job, "succeeded");
        notify(onJob, job);
        if (job.sourceHash !== sourceHash) throw error("mismatch");
        let proposal: CreationSkillProposal;
        try { proposal = parseCreationSkillProposal(current.result?.text ?? "", skillId, project); }
        catch { throw error("invalid"); }
        return { proposal, job };
      }
      if (current.state === "failed" && !/UNKNOWN|RECONCILE|unknown/i.test(current.reason ?? "")) {
        job = markCreationSkillJob(scope, job, "failed"); notify(onJob, job); throw error("failed");
      }
      job = markCreationSkillJob(scope, job, "pending");
      if (confirmedSingleStepWithoutProposal(current)) {
        // Local candidate failure only: the original server Run stays paused,
        // and its operation/usage/ledger are retained. No new POST occurs here.
        job = markCreationSkillJob(scope, job, "failed"); notify(onJob, job);
        throw error("exhausted");
      }
      if (["waiting_external", "cancelled", "interrupted", "paused", "requires_input"].includes(current.state)) throw error("pending");
      await pause(signal, deadline);
      checkAbort(signal);
      try { current = await bounded(api.request<BoundRun>("GET", `/runtime/runs/${encodeURIComponent(job.runId)}`), signal, deadline); }
      catch (cause) { if (cause instanceof CreationSkillRunError) throw cause; throw error("pending"); }
    }
  });
}
