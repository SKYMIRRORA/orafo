import type { Project } from "@/lib/studio";
import { parseFilmPlan, filmPlanBibleIssues, filmPlanRequirements, type FilmPlan, type FilmPlanRange } from "./film";
import { filmPlanRanges, type FilmContinuityBoundary } from "./film-continuity";
import { filmPlanJobs, markFilmPlanApplied, type FilmPlanJournalContext, type FilmPlanJob } from "./film-plan-journal";
import { fillFilmPlan, recoverFilmPlan, type FilmFillInput, type FilmFillOutcome } from "./film-run";

export const LONG_FILM_SECONDS = 600;
export function isLongFilm(project: Project) {
  const shots = project.shots.filter(shot => shot.kind !== "poster");
  return project.kind === "agent" && shots.length === 60 && shots.every(shot => shot.duration === 10);
}
export type LongFilmProgress = { completed: number; total: 10; pending?: FilmPlanJob; next?: FilmPlanRange };
function savedSegmentDialogue(project: Project, job: FilmPlanJob, plan: FilmPlan): number {
  let count = 0;
  const requirements = filmPlanRequirements(project.prompt);
  for (const [index, row] of plan.shots.entries()) {
    const shot = project.shots.find(shot => shot.id === job.shotIds?.[index]);
    const actual = shot?.notes?.trim() ?? "", expected = row.line.trim();
    if (!shot || actual !== expected) throw new Error("已完成分段的台词已增加、删除或修改；请先核对原方案，没有继续付费规划。");
    if (!actual) continue;
    if (requirements.allowNarration === false && shot.dialogueSpeakerId === null) throw new Error("已完成分段出现旁白，与无旁白要求不符；没有继续付费规划。");
    const speakers = row.speaker === "旁白" ? [] : project.characters.filter(character => character.title === row.speaker);
    const expectedSpeaker = row.speaker === "旁白" ? null : speakers.length === 1 ? speakers[0].id : undefined;
    if (expectedSpeaker === undefined || shot.dialogueSpeakerId !== expectedSpeaker) throw new Error("已完成分段的说话人已变化或缺失；请先核对原方案，没有继续付费规划。");
    if (expectedSpeaker !== null) count++;
  }
  return count;
}
/** Read durable per-segment receipts, preserving the original 60 object identities. */
export function longFilmProgress(project: Project, jobs: readonly FilmPlanJob[]): LongFilmProgress {
  if (!isLongFilm(project)) throw new Error("十分钟作品需要60个10秒镜头。");
  const segments = jobs.filter(job => job.range && !job.replacedByRunId && !job.admissionRejection);
  const pending = segments.filter(job => !job.applied);
  if (pending.length > 1) throw new Error("发现多个未核对分段，请先核对原运行。");
  const applied = segments.filter(job => job.applied).sort((a, b) => a.range!.start - b.range!.start);
  const first = applied[0];
  if ((first ?? pending[0]) && (first ?? pending[0]).source.prompt !== project.prompt) throw new Error("作品原始创作要求已改变，请核对后重新规划；没有继续旧分段。");
  const originalIds = (first?.source ?? pending[0]?.source ?? project).shots.filter(shot => shot.kind !== "poster").map(shot => shot.id);
  if (originalIds.length !== 60 || originalIds.some(id => !project.shots.some(shot => shot.id === id))) throw new Error("长片原镜头范围已改变，请核对后继续。");
  let bible: FilmPlanRange["bible"], previousState: FilmPlanRange["previousState"];
  let previousStates: FilmContinuityBoundary[] | undefined;
  const sceneStates = new Map<string, FilmContinuityBoundary>();
  let priorDialogueCount = 0;
  for (let index = 0; index < applied.length; index++) {
    const job = applied[index], range = job.range!;
    if (range.priorDialogueCount !== priorDialogueCount) throw new Error("分段对白预算已改变，请核对原方案。");
    if (range.start !== index * 6 || range.count !== 6 || range.total !== 60 || range.seconds !== 10 || JSON.stringify(job.shotIds) !== JSON.stringify(originalIds.slice(range.start, range.start + 6)) || !job.plan) throw new Error("分段结果有缺口或镜头身份变化，请核对原方案。");
    if (index > 0 && (JSON.stringify(range.bible) !== JSON.stringify(bible) || JSON.stringify(range.previousState) !== JSON.stringify(previousState) || JSON.stringify(range.previousStates) !== JSON.stringify(previousStates))) throw new Error("分段设定或前段结束状态已改变，请核对原方案。");
    const plan = parseFilmPlan(JSON.stringify(job.plan), { count: 6, seconds: 10 }, range, filmPlanRequirements(project.prompt));
    priorDialogueCount += savedSegmentDialogue(project, job, plan);
    if (index === 0) {
      if (plan.schemaVersion !== 2 || plan.outline?.length !== 10 || !plan.visualStyle) throw new Error("第一段缺少整剧设定与十段大纲。");
      bible = { visualStyle: plan.visualStyle, characters: plan.characters, scenes: plan.scenes, outline: plan.outline };
    }
    const last = plan.shots.at(-1)?.filmContinuity;
    if (!last || last.kind !== "shot") throw new Error("上一段缺少可衔接的结束状态。");
    previousState = { sceneId: last.sceneId, state: last.endState, afterShot: range.start + range.count };
    for (const [offset, shot] of plan.shots.entries()) {
      const design = shot.filmContinuity!;
      sceneStates.set(design.sceneId, { sceneId: design.sceneId, state: design.endState, afterShot: range.start + offset + 1 });
    }
    previousStates = [...sceneStates.values()].sort((a, b) => a.sceneId < b.sceneId ? -1 : a.sceneId > b.sceneId ? 1 : 0);
  }
  const completed = applied.length;
  if (bible) {
    const issues = filmPlanBibleIssues(project, bible);
    if (issues.length) throw new Error(issues.join("；"));
  }
  if (completed > 10 || pending[0]?.range?.start !== undefined && pending[0].range.start !== completed * 6) throw new Error("分段运行顺序不一致，请核对原任务。");
  if (pending.length) {
    const job = pending[0], range = job.range!;
    if (range.priorDialogueCount !== priorDialogueCount) throw new Error("待核对分段的对白预算已改变。");
    if (range.count !== 6 || range.total !== 60 || range.seconds !== 10 || JSON.stringify(job.shotIds) !== JSON.stringify(originalIds.slice(range.start, range.start + 6)) || JSON.stringify(range.bible) !== JSON.stringify(bible) || JSON.stringify(range.previousState) !== JSON.stringify(previousState) || JSON.stringify(range.previousStates) !== JSON.stringify(previousStates)) throw new Error("待核对分段的范围、设定或衔接状态已改变。");
    return { completed, total: 10, pending: job };
  }
  if (completed === 10) return { completed, total: 10 };
  const range = filmPlanRanges(60, 10)[completed];
  return { completed, total: 10, next: { ...range, priorDialogueCount, shotIds: originalIds.slice(range.start, range.start + range.count), ...(bible ? { bible } : {}), ...(previousState ? { previousState } : {}), ...(previousStates ? { previousStates } : {}) } };
}

/** Every segment is flushed before acknowledgement. Unknown work is only read by its original ID. */
type LongFilmInput = FilmFillInput & { journal: NonNullable<FilmFillInput["journal"]>; persist: (project: Project) => Promise<void>; onSegment?: (completed: number) => void; recoveryOnly?: boolean };
const active = new Map<string, Promise<FilmFillOutcome>>();
export function fillLongFilm(input: LongFilmInput): Promise<FilmFillOutcome> {
  const key = `orafo:long-film:${input.journal.session.workspace.id}:${input.journal.session.user.id}:${input.project.id}:${input.branchId}`;
  if (active.has(key)) return active.get(key)!;
  const pending = (async () => typeof navigator !== "undefined" && navigator.locks ? await navigator.locks.request(key, async () => executeLongFilm(input)) : executeLongFilm(input))().finally(() => active.delete(key));
  active.set(key, pending); return pending;
}
async function executeLongFilm(input: LongFilmInput): Promise<FilmFillOutcome> {
  let current = input.latest?.() ?? input.project;
  const ctx: FilmPlanJournalContext = { session: input.journal.session, projectId: current.id, branchId: input.branchId };
  let outcome: FilmFillOutcome = { project: current, notice: null, wrote: false };
  for (let step = 0; step < 11; step++) {
    const progress = longFilmProgress(current, filmPlanJobs(ctx));
    if (!progress.pending && !progress.next) return { ...outcome, project: current, notice: null };
    if (input.recoveryOnly && !progress.pending) return { ...outcome, project: current, notice: "没有待核对的原分段；未提交新方案。" };
    outcome = progress.pending
      ? await recoverFilmPlan({ ...input, project: current, session: input.journal.session, job: progress.pending })
      : await fillFilmPlan({ ...input, project: current, range: progress.next });
    if (!outcome.runId || outcome.job?.state !== "ready" || outcome.notice || outcome.conflicts?.length) {
      if (outcome.wrote) await input.persist(outcome.project);
      return outcome;
    }
    // Even an idempotent replay can match optimistic local data after a prior
    // failed flush. Only a new successful persistence acknowledgement is proof.
    await input.persist(outcome.project); current = input.latest?.() ?? outcome.project;
    // A flush failure throws before this acknowledgement, retaining the original
    // ready job for read-and-apply recovery without another generation request.
    markFilmPlanApplied(ctx, outcome.runId); input.onSegment?.(progress.completed + 1);
    if (input.recoveryOnly) return { ...outcome, project: current, notice: null };
  }
  throw new Error("分段数量超过十分钟作品范围。");
}
