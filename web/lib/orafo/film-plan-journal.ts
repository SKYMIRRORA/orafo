import type { Project } from "@/lib/studio";
import type { Session } from "./types";
import type { FilmPlan, FilmPlanRange } from "./film";
import type { FilmDialoguePatchAudit } from "./film-dialogue";
import { FILM_GOAL_MAX_BYTES, FILM_GOAL_TOO_LARGE, filmGoalBytes } from './film-plan-admission';

export type FilmPlanJournalContext = { session: Pick<Session, "user" | "workspace">; projectId: string; branchId: string };
export type FilmInvalidPlanReview = { originalRunId: string; resultSHA256: string; checkedAt: string; providerRequestId?: string; diagnostics?: string[] };
export type FilmPreDispatchFailureReview = { originalRunId: string; code: "MEMORY_NEW_RUN_REQUIRED"; cause: "MEMORY_INPUT_INVALID"; step: 0; attemptCount: 0; runRevision: number; goalSHA256: string; reasonSHA256: string; maxOutputTokens: number; checkedAt: string };
export type FilmAdmissionRejection = { code: 'GOAL_UTF8_TOO_LARGE'; goalSHA256: string; goalBytes: number; limitBytes: 32000; notFoundStatus: 404; checkedAt: string };
export type FilmLocalNotDispatched = { code: "LONG_FILM_SOURCE_CHANGED"; checkedAt: string };
export type FilmPlanParentIntent = { runId: string; goal: string; source: Project; range?: FilmPlanRange; shotIds?: string[] };
export type FilmPlanJob = {
  version: 1; runId: string; workspaceId: string; userId: string; projectId: string; branchId: string;
  state: "prepared" | "waiting" | "unknown" | "ready" | "rejected";
  applied: boolean; appliedAt?: string; createdAt: string; updatedAt: string; goal: string; source: Project;
  replacesRunId?: string; replacedByRunId?: string;
  failedReview?: { checkedAt: string; runId: string; code: "OUTPUT_INCOMPLETE"; certainty: "confirmed_failed"; providerRequestId: string; finishReason: "length" };
  failure?: NonNullable<FilmPlanJob["failedReview"]>;
  invalidReview?: FilmInvalidPlanReview;
  invalidResult?: FilmInvalidPlanReview;
  preDispatchReview?: FilmPreDispatchFailureReview;
  preDispatchFailure?: FilmPreDispatchFailureReview;
  admissionRejection?: FilmAdmissionRejection;
  localNotDispatched?: FilmLocalNotDispatched;
  replacementParent?: FilmPlanParentIntent;
  range?: FilmPlanRange;
  shotIds?: string[];
  plan?: FilmPlan;
  dialoguePatch?: FilmDialoguePatchAudit;
};
const UUID = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const states = new Set(["prepared", "waiting", "unknown", "ready", "rejected"]);
function validRange(range: FilmPlanRange | undefined, ids?: string[]) {
  return range === undefined ? ids === undefined : Number.isSafeInteger(range.start) && range.start >= 0 && Number.isSafeInteger(range.count) && range.count > 0 && range.count <= 6 && Number.isSafeInteger(range.total) && range.total === 60 && range.seconds === 10 && range.start + range.count <= range.total && (range.priorDialogueCount === undefined || Number.isSafeInteger(range.priorDialogueCount) && range.priorDialogueCount >= 0 && range.priorDialogueCount <= 360) && Array.isArray(ids) && ids.length === range.count && new Set(ids).size === ids.length && ids.every(id => typeof id === "string" && id.length > 0 && id.length <= 100);
}
function validFailure(value: NonNullable<FilmPlanJob["failure"]> | undefined) {
  return !!value && UUID.test(value.runId) && value.code === "OUTPUT_INCOMPLETE" && value.certainty === "confirmed_failed" && value.finishReason === "length" && typeof value.providerRequestId === "string" && !!value.providerRequestId.trim() && value.providerRequestId.length <= 200 && Number.isFinite(Date.parse(value.checkedAt));
}
function validInvalid(value: FilmInvalidPlanReview | undefined) {
  return !!value && UUID.test(value.originalRunId) && /^[a-f0-9]{64}$/.test(value.resultSHA256) && Number.isFinite(Date.parse(value.checkedAt)) && (value.providerRequestId === undefined || typeof value.providerRequestId === "string" && !!value.providerRequestId.trim() && value.providerRequestId.length <= 200) && (value.diagnostics === undefined || Array.isArray(value.diagnostics) && value.diagnostics.length > 0 && value.diagnostics.length <= 360 && value.diagnostics.every(issue => typeof issue === "string" && issue.length > 0 && issue.length <= 500));
}
function validPreDispatch(value: FilmPreDispatchFailureReview | undefined) {
  return !!value && UUID.test(value.originalRunId) && value.code === "MEMORY_NEW_RUN_REQUIRED" && value.cause === "MEMORY_INPUT_INVALID" && value.step === 0 && value.attemptCount === 0 && Number.isSafeInteger(value.runRevision) && value.runRevision > 0 && /^[a-f0-9]{64}$/.test(value.goalSHA256) && /^[a-f0-9]{64}$/.test(value.reasonSHA256) && Number.isSafeInteger(value.maxOutputTokens) && value.maxOutputTokens > 0 && value.maxOutputTokens <= 16384 && Number.isFinite(Date.parse(value.checkedAt));
}
function validDialoguePatch(value: FilmDialoguePatchAudit) {
  return !!value && UUID.test(value.parentRunId) && [value.parentResultSHA256, value.patchSHA256, value.mergedPlanSHA256].every(hash => typeof hash === "string" && /^[a-f0-9]{64}$/.test(hash)) && typeof value.patchText === "string" && value.patchText.length <= 128000 && typeof value.mergedPlanText === "string" && value.mergedPlanText.length <= 128000 && Array.isArray(value.changedShotIndexes) && value.changedShotIndexes.length > 0 && new Set(value.changedShotIndexes).size === value.changedShotIndexes.length && value.changedShotIndexes.every(index => Number.isSafeInteger(index) && index >= 0 && index < 360);
}
function validReplacement(job: FilmPlanJob) {
  if ([job.failure, job.invalidResult, job.preDispatchFailure].filter(Boolean).length > 1) return false;
  const reviews = [job.failedReview, job.invalidReview, job.preDispatchReview].filter(Boolean);
  if (job.replacesRunId === undefined) return reviews.length === 0 && job.replacementParent === undefined;
  if (!UUID.test(job.replacesRunId) || job.replacesRunId === job.runId || reviews.length !== 1) return false;
  const frozen = job.replacementParent;
  if (frozen !== undefined && (!frozen || frozen.runId !== job.replacesRunId || typeof frozen.goal !== "string" || frozen.goal.length > 32_000 || !frozen.source || frozen.source.id !== job.projectId || typeof frozen.source.prompt !== "string" || !Array.isArray(frozen.source.shots) || !Array.isArray(frozen.source.characters) || !Array.isArray(frozen.source.scenes) || !validRange(frozen.range, frozen.shotIds))) return false;
  return job.failedReview ? validFailure(job.failedReview) && job.failedReview.runId === job.replacesRunId : job.invalidReview ? validInvalid(job.invalidReview) && job.invalidReview.originalRunId === job.replacesRunId : validPreDispatch(job.preDispatchReview) && job.preDispatchReview!.originalRunId === job.replacesRunId;
}
function validAdmissionRejection(job: FilmPlanJob) {
 const proof=job.admissionRejection;
 return !proof || !!job.invalidReview && !job.applied && job.state==='rejected' && proof.code==='GOAL_UTF8_TOO_LARGE' && proof.limitBytes===FILM_GOAL_MAX_BYTES && proof.notFoundStatus===404 && proof.goalBytes===filmGoalBytes(job.goal) && proof.goalBytes>FILM_GOAL_MAX_BYTES && /^[a-f0-9]{64}$/.test(proof.goalSHA256) && Number.isFinite(Date.parse(proof.checkedAt));
}
function validLocalNotDispatched(job: FilmPlanJob, jobs: readonly FilmPlanJob[]) {
  const proof = job.localNotDispatched;
  if (proof === undefined) return true;
  return !!proof && Object.keys(proof).length === 2 && proof.code === "LONG_FILM_SOURCE_CHANGED" && typeof proof.checkedAt === "string" && Number.isFinite(Date.parse(proof.checkedAt)) && validLocalCandidate(job, jobs, false);
}
function validLocalCandidate(job: FilmPlanJob, jobs: readonly FilmPlanJob[], requireFrozenParent = true) {
  if (!job.range || job.state !== "prepared" || job.applied || job.plan || job.failure || job.invalidResult || job.preDispatchFailure || job.admissionRejection || job.replacedByRunId || !validReplacement(job)) return false;
  if (!job.replacesRunId) return true;
  const parent = jobs.find(entry => entry.runId === job.replacesRunId);
  if (!parent || parent.applied || parent.state !== "rejected" || parent.replacedByRunId !== job.runId || parent.localNotDispatched || ["workspaceId", "userId", "projectId", "branchId"].some(key => parent[key as keyof FilmPlanJob] !== job[key as keyof FilmPlanJob])) return false;
  const frozen = job.replacementParent;
  if (!frozen && requireFrozenParent || frozen && (!frozen.range || !Array.isArray(frozen.shotIds) || JSON.stringify(frozen.range) !== JSON.stringify(job.range) || JSON.stringify(frozen.shotIds) !== JSON.stringify(job.shotIds) || !sameParentIntent(parent, frozen))) return false;
  if (job.invalidReview) return parent.invalidResult?.resultSHA256 === job.invalidReview.resultSHA256;
  if (job.preDispatchReview) return parent.preDispatchFailure?.goalSHA256 === job.preDispatchReview.goalSHA256 && parent.preDispatchFailure.reasonSHA256 === job.preDispatchReview.reasonSHA256 && parent.preDispatchFailure.runRevision === job.preDispatchReview.runRevision && parent.goal === job.goal;
  return !!job.failedReview && (!parent.failure || parent.failure.providerRequestId === job.failedReview.providerRequestId);
}
function sameLocalIntent(actual: FilmPlanJob, expected: FilmPlanJob) {
  return actual.goal === expected.goal && JSON.stringify(actual.range) === JSON.stringify(expected.range) && JSON.stringify(actual.shotIds) === JSON.stringify(expected.shotIds) && JSON.stringify(actual.source) === JSON.stringify(expected.source) && actual.replacesRunId === expected.replacesRunId && JSON.stringify(actual.replacementParent) === JSON.stringify(expected.replacementParent) && JSON.stringify([actual.failedReview, actual.invalidReview, actual.preDispatchReview]) === JSON.stringify([expected.failedReview, expected.invalidReview, expected.preDispatchReview]);
}
function sameParentIntent(actual: FilmPlanJob, expected: FilmPlanParentIntent) {
  return actual.runId === expected.runId && actual.goal === expected.goal && JSON.stringify(actual.source) === JSON.stringify(expected.source) && JSON.stringify(actual.range) === JSON.stringify(expected.range) && JSON.stringify(actual.shotIds) === JSON.stringify(expected.shotIds);
}
/** Capture before any original-Run/attempt reads or intent-lock waits. Status,
 * timestamps and the legitimate replacedBy link are deliberately not inputs. */
export function freezeFilmPlanParentIntent(job: FilmPlanJob): FilmPlanParentIntent {
  return JSON.parse(JSON.stringify({ runId: job.runId, goal: job.goal, source: job.source, ...(job.range ? { range: job.range, shotIds: job.shotIds } : {}) })) as FilmPlanParentIntent;
}
export function isActiveFilmPlanJob(job: FilmPlanJob): boolean { return !job.applied && !job.replacedByRunId && !job.admissionRejection; }
function key(ctx: FilmPlanJournalContext) {
  if (![ctx.session.user.id, ctx.session.workspace.id, ctx.projectId, ctx.branchId].every(id => UUID.test(id))) throw new Error("原文字方案的账户、项目或方案身份不完整；没有提交新请求。");
  return `orafo:film-plan-jobs:v1:${ctx.session.workspace.id}:${ctx.session.user.id}:${ctx.projectId}:${ctx.branchId}`;
}
export function filmPlanJobBelongsTo(ctx: FilmPlanJournalContext, job: FilmPlanJob) {
  return job.workspaceId === ctx.session.workspace.id && job.userId === ctx.session.user.id && job.projectId === ctx.projectId && job.branchId === ctx.branchId;
}
export function filmPlanJobs(ctx: FilmPlanJournalContext): FilmPlanJob[] {
  const storageKey = key(ctx);
  let value: unknown;
  try { value = JSON.parse(localStorage.getItem(storageKey) ?? "[]"); } catch { throw new Error("原文字方案记录暂不可读；请保留原运行身份核对，没有重新生成。"); }
  if (!Array.isArray(value) || value.length > 32 || value.some(job => !job || job.version !== 1 || !UUID.test(job.runId) || !filmPlanJobBelongsTo(ctx, job) || !states.has(job.state) || typeof job.applied !== "boolean" || typeof job.goal !== "string" || job.goal.length > 32_000 || !validRange(job.range, job.shotIds) || !validReplacement(job) || job.replacedByRunId !== undefined && (!UUID.test(job.replacedByRunId) || job.replacedByRunId === job.runId) || job.failure !== undefined && (!validFailure(job.failure) || job.failure.runId !== job.runId) || job.invalidResult !== undefined && (!validInvalid(job.invalidResult) || job.invalidResult.originalRunId !== job.runId) || job.preDispatchFailure !== undefined && (!validPreDispatch(job.preDispatchFailure) || job.preDispatchFailure.originalRunId !== job.runId) || job.dialoguePatch !== undefined && (!job.plan || !validDialoguePatch(job.dialoguePatch)) || !job.source || job.source.id !== ctx.projectId || !Array.isArray(job.source.shots) || !Array.isArray(job.source.characters) || !Array.isArray(job.source.scenes))) throw new Error("原文字方案记录不完整；请核对原任务，没有重新生成。");
  if ((value as FilmPlanJob[]).some(job=>!validAdmissionRejection(job))) throw new Error('原文字方案未受理证明不完整；保留原编号，未重新生成。');
  if ((value as FilmPlanJob[]).some(job => !validLocalNotDispatched(job, value as FilmPlanJob[]))) throw new Error("原文字方案的本地未发送记录不完整；保留原编号，没有重新生成。");
  return value as FilmPlanJob[];
}
function write(ctx: FilmPlanJournalContext, jobs: FilmPlanJob[]) {
  const raw = JSON.stringify(jobs);
  if (new TextEncoder().encode(raw).length > 4_000_000) throw new Error("原文字方案记录已达到本机保存上限；没有提交新请求。");
  try { localStorage.setItem(key(ctx), raw); } catch { throw new Error("浏览器无法保存原文字运行身份；本次没有提交新请求。"); }
}
const preparing = new Map<string, Promise<{ job: FilmPlanJob; created: boolean }>>();
/** The original source is immutable. The lock only protects local intent/ID creation. */
export async function prepareFilmPlanJob(ctx: FilmPlanJournalContext, source: Project, goal: string, failedReview?: NonNullable<FilmPlanJob["failedReview"]>, range?: FilmPlanRange, invalidReview?: FilmInvalidPlanReview, preDispatchReview?: FilmPreDispatchFailureReview, replacementParent?: FilmPlanParentIntent): Promise<{ job: FilmPlanJob; created: boolean }> {
  const storageKey = key(ctx);
  if (preparing.has(storageKey)) return preparing.get(storageKey)!.then(value => ({ ...value, created: false }));
  const create = () => {
    const jobs = filmPlanJobs(ctx), prior = jobs.find(isActiveFilmPlanJob);
    const shotIds = range ? [...(range.shotIds ?? source.shots.filter(shot => shot.kind !== "poster").slice(range.start, range.start + range.count).map(shot => shot.id))] : undefined;
    if (filmGoalBytes(goal)>FILM_GOAL_MAX_BYTES) throw new Error(FILM_GOAL_TOO_LARGE);
    if (!validRange(range, shotIds)) throw new Error("分段方案范围或文字预算无效；没有提交新请求。");
    if ([failedReview, invalidReview, preDispatchReview].filter(Boolean).length > 1) throw new Error("截断失败、格式无效与派发前失败的核对类型不能混用。");
    const replacingId = failedReview?.runId ?? invalidReview?.originalRunId ?? preDispatchReview?.originalRunId;
    if (replacementParent && (!replacingId || !jobs.some(parent => parent.runId === replacingId && sameParentIntent(parent, replacementParent)))) throw new Error("原父方案的内容或范围已变化，没有创建新候选。");
    if (replacingId) {
      const replacement = jobs.find(job => job.replacesRunId === replacingId && !job.admissionRejection);
      if (replacement) return { job: replacement, created: false };
      if (!prior || prior.runId !== replacingId || prior.applied || failedReview && !validFailure(failedReview) || invalidReview && (!validInvalid(invalidReview) || prior.invalidResult?.resultSHA256 !== invalidReview.resultSHA256)) throw new Error("当前原方案尚无对应的明确核对回执；没有提交新的文字方案。");
      if (preDispatchReview && (!validPreDispatch(preDispatchReview) || prior.preDispatchFailure?.goalSHA256 !== preDispatchReview.goalSHA256 || prior.preDispatchFailure.reasonSHA256 !== preDispatchReview.reasonSHA256 || prior.preDispatchFailure.runRevision !== preDispatchReview.runRevision || goal !== prior.goal)) throw new Error("派发前失败回执或原完整输入不一致；没有提交新运行。");
    }
    if (prior && !replacingId) return { job: prior, created: false };
    if (jobs.length >= 32) throw new Error("本项目原方案记录已满；保留全部运行身份，没有提交新请求。");
    const now = new Date().toISOString();
    const job: FilmPlanJob = { version: 1, runId: crypto.randomUUID(), workspaceId: ctx.session.workspace.id, userId: ctx.session.user.id, projectId: ctx.projectId, branchId: ctx.branchId, state: "prepared", applied: false, createdAt: now, updatedAt: now, goal, source: JSON.parse(JSON.stringify(source)) as Project };
    if (range) { job.range = JSON.parse(JSON.stringify(range)); job.shotIds = [...shotIds!]; }
    if (replacingId) {
      job.replacesRunId = replacingId;
      if (replacementParent) job.replacementParent = JSON.parse(JSON.stringify(replacementParent));
      if (failedReview) job.failedReview = { ...failedReview };
      if (invalidReview) job.invalidReview = { ...invalidReview };
      if (preDispatchReview) job.preDispatchReview = { ...preDispatchReview };
      // Keep old ID/source/goal and its failure visible. This is a new explicit
      // candidate, never an alteration/resume/replay of the failed backend Run.
      prior!.state = "rejected"; prior!.replacedByRunId = job.runId; prior!.updatedAt = now;
    }
    write(ctx, [job, ...jobs]); return { job, created: true };
  };
  // Keep an async callback: Node's Web Locks implementation can retain a lock
  // after a synchronous callback under a Vitest worker. Await also flattens the
  // DOM callback's nested Promise type without changing browser semantics.
  const pending = (async () => typeof navigator !== "undefined" && navigator.locks ? await navigator.locks.request(storageKey, async () => create()) : create())().finally(() => preparing.delete(storageKey));
  preparing.set(storageKey, pending); return pending;
}

/** Only the synchronous fresh check immediately before createRun may record this.
 * It is local evidence of zero invocation, never a conclusion from a GET 404. */
export function recordFilmPlanLocalNotDispatched(ctx: FilmPlanJournalContext, runId: string): FilmPlanJob {
  const jobs = filmPlanJobs(ctx), job = jobs.find(entry => entry.runId === runId);
  if (!job) throw new Error("原文字方案身份不存在。");
  const checkedAt = new Date().toISOString(), stopped = { ...job, localNotDispatched: { code: "LONG_FILM_SOURCE_CHANGED" as const, checkedAt } };
  if (!validLocalCandidate(stopped, jobs) || !validLocalNotDispatched(stopped, jobs)) throw new Error("当前原运行不能记为本地未发送。");
  Object.assign(job, stopped); job.updatedAt = checkedAt; write(ctx, jobs); return job;
}
/** Consume zero-POST permission durably before the same original intent can make
 * its first call. Losing a response afterwards must use GET, never this path. */
export async function claimFilmPlanLocalNotDispatched(ctx: FilmPlanJournalContext, expected: FilmPlanJob): Promise<FilmPlanJob | undefined> {
  const claim = () => {
    const jobs = filmPlanJobs(ctx), job = jobs.find(entry => entry.runId === expected.runId);
    if (!filmPlanJobBelongsTo(ctx, expected) || !job?.localNotDispatched || !sameLocalIntent(job, expected) || !validLocalCandidate(job, jobs)) return undefined;
    delete job.localNotDispatched; job.updatedAt = new Date().toISOString(); write(ctx, jobs); return job;
  };
  return typeof navigator !== "undefined" && navigator.locks ? await navigator.locks.request(key(ctx), async () => claim()) : claim();
}
/** Recheck after the claim's await; a cleared local permit must not hide a changed
 * child source or replacement parent link in the final synchronous dispatch gap. */
export function assertFilmPlanDispatchIntent(ctx: FilmPlanJournalContext, expected: FilmPlanJob): void {
  const jobs = filmPlanJobs(ctx), job = jobs.find(entry => entry.runId === expected.runId);
  if (!filmPlanJobBelongsTo(ctx, expected) || !job || job.localNotDispatched || !sameLocalIntent(job, expected) || !validLocalCandidate(job, jobs)) throw new Error("原分段意图或父候选链已变化，没有发送新请求。");
}

/** Only after live scope/original-result verification and two scoped GET 404s.
 * Retain the impossible request's UUID, full goal and source as a tombstone;
 * release the parent solely for a later, explicit new-candidate confirmation. */
export function recordFilmPlanAdmissionRejection(ctx:FilmPlanJournalContext,runId:string,proof:FilmAdmissionRejection):FilmPlanJob {
 const jobs=filmPlanJobs(ctx),job=jobs.find(entry=>entry.runId===runId),parent=jobs.find(entry=>entry.runId===job?.replacesRunId);
 if(!job||!parent||job.applied||job.plan||job.failure||job.invalidResult||job.preDispatchFailure||!job.invalidReview||parent.applied||parent.replacedByRunId!==job.runId||parent.invalidResult?.resultSHA256!==job.invalidReview.resultSHA256||proof.goalBytes!==filmGoalBytes(job.goal)||proof.goalBytes<=FILM_GOAL_MAX_BYTES)throw new Error('尚不能证实修复请求未受理，原编号保留。');
 const rejected={...job,state:'rejected' as const,admissionRejection:{...proof}};
 if(!validAdmissionRejection(rejected))throw new Error('未受理证明无效，原编号保留。');
 Object.assign(job,rejected);job.updatedAt=proof.checkedAt;
 delete parent.replacedByRunId;parent.state='rejected';parent.updatedAt=proof.checkedAt;
 write(ctx,jobs);return parent;
}
export function updateFilmPlanJob(ctx: FilmPlanJournalContext, runId: string, state: FilmPlanJob["state"]): FilmPlanJob {
  const jobs = filmPlanJobs(ctx), job = jobs.find(job => job.runId === runId);
  if (!job) throw new Error("原文字方案身份不存在；没有创建替代运行。");
  if(job.admissionRejection)return job;
  job.state = state; if (state !== "prepared") delete job.localNotDispatched;
  job.updatedAt = new Date().toISOString(); write(ctx, jobs); return job;
}
export function recordFilmPlanFailure(ctx: FilmPlanJournalContext, runId: string, failure: NonNullable<FilmPlanJob["failure"]>): FilmPlanJob {
  const jobs = filmPlanJobs(ctx), job = jobs.find(job => job.runId === runId);
  if (!job || job.applied || job.invalidResult || job.preDispatchFailure || failure.runId !== runId || !validFailure(failure)) throw new Error("原文字方案截断失败尚未核对。");
  job.failure = { ...failure }; job.state = "rejected"; job.updatedAt = new Date().toISOString(); write(ctx, jobs); return job;
}
export function recordFilmPlanInvalidResult(ctx: FilmPlanJournalContext, runId: string, review: FilmInvalidPlanReview): FilmPlanJob {
  const jobs = filmPlanJobs(ctx), job = jobs.find(job => job.runId === runId);
  if (!job || job.applied || job.failure || job.preDispatchFailure || review.originalRunId !== runId || !validInvalid(review)) throw new Error("原文字方案尚未核实为格式无效的成功结果。");
  if (job.invalidResult && (job.invalidResult.resultSHA256 !== review.resultSHA256 || job.invalidResult.providerRequestId !== review.providerRequestId)) throw new Error("原成功结果的指纹或供应商回执已变化；没有覆盖原核对记录。");
  job.invalidResult = { ...review }; job.state = "rejected"; job.updatedAt = new Date().toISOString(); write(ctx, jobs); return job;
}
export function recordFilmPlanPreDispatchFailure(ctx: FilmPlanJournalContext, runId: string, review: FilmPreDispatchFailureReview): FilmPlanJob {
  const jobs = filmPlanJobs(ctx), job = jobs.find(job => job.runId === runId);
  if (!job || job.applied || job.failure || job.invalidResult || review.originalRunId !== runId || !validPreDispatch(review)) throw new Error("原方案尚未证实为供应商派发前失败。");
  if (job.preDispatchFailure && (job.preDispatchFailure.goalSHA256 !== review.goalSHA256 || job.preDispatchFailure.reasonSHA256 !== review.reasonSHA256 || job.preDispatchFailure.runRevision !== review.runRevision)) throw new Error("原派发前失败记录已经变化；没有覆盖证据。");
  job.preDispatchFailure = { ...review }; job.state = "rejected"; job.updatedAt = new Date().toISOString(); write(ctx, jobs); return job;
}
/** Persist the parsed plan before acknowledging writes, so a long film can resume after refresh. */
export function recordFilmPlanResult(ctx: FilmPlanJournalContext, runId: string, plan: FilmPlan, dialoguePatch?: FilmDialoguePatchAudit): FilmPlanJob {
  const jobs = filmPlanJobs(ctx), job = jobs.find(job => job.runId === runId);
  if (!job || job.applied || !Array.isArray(plan.shots) || plan.shots.length !== (job.range?.count ?? job.source.shots.filter(shot => shot.kind !== "poster").length)) throw new Error("原方案结果和固定镜头范围不符。");
  if (dialoguePatch) {
    const parent = jobs.find(entry => entry.runId === dialoguePatch.parentRunId);
    let ancestor = job.replacesRunId, linked = false;
    for (let i = 0; ancestor && i < jobs.length; i++) { if (ancestor === dialoguePatch.parentRunId) { linked = true; break; } ancestor = jobs.find(entry => entry.runId === ancestor)?.replacesRunId; }
    if (!validDialoguePatch(dialoguePatch) || !linked || parent?.invalidResult?.resultSHA256 !== dialoguePatch.parentResultSHA256) throw new Error("对白补丁的父方案或指纹不在原修复链中，未保存合并结果。");
    job.dialoguePatch = JSON.parse(JSON.stringify(dialoguePatch));
  }
  job.plan = JSON.parse(JSON.stringify(plan)); job.state = "ready"; job.updatedAt = new Date().toISOString(); write(ctx, jobs); return job;
}
/** Call only after the domain writes and store.flush/flushAll actually succeed. */
export function markFilmPlanApplied(ctx: FilmPlanJournalContext, runId: string): void {
  const jobs = filmPlanJobs(ctx), job = jobs.find(job => job.runId === runId);
  if (!job || job.state !== "ready") throw new Error("原文字方案尚无可核对的成功结果，不能标为已应用。");
  job.applied = true; job.appliedAt = new Date().toISOString(); job.updatedAt = job.appliedAt; write(ctx, jobs);
}
