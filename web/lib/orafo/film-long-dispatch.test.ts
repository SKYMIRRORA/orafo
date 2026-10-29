import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createProject, type Project } from "@/lib/studio";
import { applyFilmPlanObjects, type FilmPlan } from "./film";
import { parseFilmContinuity, type FilmShotContinuity } from "./film-continuity";
import { createLongFilmFreshGuard, fillLongFilm, longFilmProgress } from "./film-long";
import { claimFilmPlanLocalNotDispatched, filmPlanJobs, markFilmPlanApplied, prepareFilmPlanJob, recordFilmPlanFailure, recordFilmPlanLocalNotDispatched, recordFilmPlanResult, updateFilmPlanJob, type FilmPlanJournalContext } from "./film-plan-journal";
import { rebuildFilmPlanAfterPreDispatchFailure, repairInvalidFilmPlan, retryFilmPlanAfterConfirmedFailure, type FilmFillInput } from "./film-run";
import type { RunRow } from "./runtime";
import { OrafoApiError } from "./http";
import { ids } from "./fixtures";

// Exercise the actual film-run/journal path; only the external transport is a spy.
const session = { user: { id: ids.char1, name: "offline", role: "owner" }, workspace: { id: ids.char2, name: "offline", role: "owner" } };
const capabilities = [{ id: "text.generate", available: true }];
const style = "二维手绘";
let current: Project, ctx: FilmPlanJournalContext, storage: Map<string, string>;
function plan(): FilmPlan {
  const frame = { actors: [{ actorId: "阿禾", position: "门左", pose: "站立", facing: "向右" }], fixtures: [] };
  return { schemaVersion: 2, visualStyle: style, title: "等待", synopsis: "等家人回家。",
    outline: Array.from({ length: 10 }, (_, i) => ({ start: i * 6, count: 6, summary: `第${i + 1}段等待` })),
    characters: [{ name: "阿禾", prompt: "蓝衣青年", filmContinuity: { schemaVersion: 1, kind: "character", visualStyle: style, identity: "青年阿禾", silhouette: "纤细", face: "圆脸", palette: "蓝灰", clothing: "蓝衣", distinctiveFeatures: [] } }],
    scenes: [{ name: "门口", prompt: "木门", filmContinuity: { schemaVersion: 1, kind: "scene", visualStyle: style, layout: "门左河右", lighting: "柔光", landmarks: [], fixtures: [] } }],
    shots: Array.from({ length: 6 }, (_, i) => ({ title: `S${i + 1}`, prompt: "在门左等待", duration: 10, line: "", speaker: "旁白", characters: ["阿禾"], scenes: ["门口"], filmContinuity: { schemaVersion: 1, kind: "shot", visualStyle: style, sceneId: "门口", startState: structuredClone(frame), endState: structuredClone(frame), action: { actorId: "阿禾", verb: "等待", hand: "none", phase: "hold" }, camera: { framing: "中景", movement: "固定" }, screenDirection: "向右", timeJump: false } })),
  };
}
async function acknowledged() {
  const range = longFilmProgress(current, []).next!, frozen = plan();
  const { job } = await prepareFilmPlanJob(ctx, current, "first segment", undefined, range);
  recordFilmPlanResult(ctx, job.runId, frozen);
  current = applyFilmPlanObjects(current, frozen, { source: current, shotIds: range.shotIds }).project;
  markFilmPlanApplied(ctx, job.runId);
  return JSON.stringify(filmPlanJobs(ctx).find(row => row.runId === job.runId));
}
const design = () => current.shots[5].filmContinuity as FilmShotContinuity;
function position(value: string) {
  for (const frame of [design().startState, design().endState]) frame.actors[0].position = value;
  expect(() => parseFilmContinuity(design(), "shot")).not.toThrow();
}
function input() {
  return { project: current, latest: () => current, branchId: ids.branch, journal: { session }, persist: vi.fn(async (project: Project) => { current = project; }) };
}
async function stoppedDuringCapabilities() {
  await acknowledged();
  const result = await fillLongFilm({ ...input(), loadCapabilities: async () => { await Promise.resolve(); position("门右"); return capabilities; }, createRun: vi.fn(async () => { throw new Error("must not call"); }) });
  expect(result.job).toMatchObject({ state: "prepared", localNotDispatched: { code: "LONG_FILM_SOURCE_CHANGED" } });
  return result.job!;
}
type Replacement = "truncated" | "invalid" | "predispatch";
async function replacementFixture(kind: Replacement) {
  const appliedBefore = await acknowledged(), range = longFilmProgress(current, filmPlanJobs(ctx)).next!;
  const { job: parent } = await prepareFilmPlanJob(ctx, current, "original second segment goal", undefined, range);
  updateFilmPlanJob(ctx, parent.runId, "rejected");
  const base = { id: parent.runId, goal: parent.goal, modality: "text", state: "failed", planRevision: 1, scope: { projectId: current.id, branchId: ids.branch }, createdAt: parent.createdAt, updatedAt: parent.updatedAt } as RunRow;
  let original: RunRow;
  const failure = { checkedAt: parent.createdAt, runId: parent.runId, code: "OUTPUT_INCOMPLETE" as const, certainty: "confirmed_failed" as const, providerRequestId: "original-failed-ticket", finishReason: "length" as const };
  if (kind === "truncated") {
    recordFilmPlanFailure(ctx, parent.runId, failure);
    original = { ...base, step: 1, reason: "OUTPUT_INCOMPLETE: stopped at length", result: { outcome: "confirmed_incomplete", finishReason: "length", providerRequestId: failure.providerRequestId } } as RunRow;
  } else if (kind === "invalid") original = { ...base, state: "succeeded", result: { text: '{"status":"input_missing"}', providerRequestId: "original-invalid-ticket" } };
  else original = { ...base, revision: 3, step: 0, mode: "delegate", reason: "MEMORY_NEW_RUN_REQUIRED: 保留原运行；原因：MEMORY_INPUT_INVALID: Query超过上限", scope: { ...base.scope, workspaceId: session.workspace.id, actorId: session.user.id, objectIds: [], allowedTools: ["memory.search", "skill.load"], allowGeneration: true }, result: { inputTokens: 0, outputTokens: 0 }, text: { thinking: "disabled" }, budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 16384, maxDurationSeconds: 900 } } as RunRow;
  const getRun = vi.fn(async (id: string) => id === parent.runId ? structuredClone(original) : { ...base, id, goal: filmPlanJobs(ctx).find(job => job.runId === id)!.goal, state: "queued" as const, result: undefined });
  const getAttempts = vi.fn(async (id: string) => kind === "truncated" ? [{ runId: id, operationId: `${id}-step-0001`, step: 1, status: "failed", request: { operationId: `${id}-step-0001`, modality: "text" }, error: { code: "OUTPUT_INCOMPLETE", certainty: "confirmed_failed" }, result: { outcome: "confirmed_incomplete", finishReason: "length", providerRequestId: failure.providerRequestId } }] : []);
  const call = (overrides: Partial<FilmFillInput> = {}) => {
    const common = { ...input(), session, range, confirmNewPlan: true as const, capabilities: [{ id: "text.generate", available: true, parameters: { thinking: { options: ["disabled"] } } }], getRun, getAttempts, ...overrides,
      assertFreshBeforeCreate: createLongFilmFreshGuard(input(), range) };
    if (kind === "truncated") return retryFilmPlanAfterConfirmedFailure({ ...common, failedRunId: parent.runId });
    if (kind === "invalid") return repairInvalidFilmPlan({ ...common, originalRunId: parent.runId });
    return rebuildFilmPlanAfterPreDispatchFailure({ ...common, originalRunId: parent.runId });
  };
  return { parent, appliedBefore, getRun, getAttempts, call };
}
beforeEach(() => {
  storage = new Map(); vi.stubGlobal("localStorage", { getItem: (key: string) => storage.get(key) ?? null, setItem: (key: string, value: string) => storage.set(key, value) });
  vi.stubGlobal("fetch", vi.fn(() => { throw new Error("No real HTTP is allowed"); }));
  const base = createProject({ title: "十分钟", prompt: "一个人等家人回家", kind: "agent", style, ratio: "16:9", duration: 30 });
  current = { ...base, id: ids.project, shots: Array.from({ length: 60 }, (_, i) => ({ ...base.shots[0], id: `d0000000-0000-4000-8000-${String(i + 1).padStart(12, "0")}`, prompt: "", duration: 10, characters: [], scenes: [] })) };
  ctx = { session, projectId: current.id, branchId: ids.branch };
});
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("long-film fresh boundary at the actual createRun call", () => {
  it.each(["capabilities", "journal-lock"] as const)("rejects a boundary changed while awaiting %s before invoking createRun", async delay => {
    const original = await acknowledged();
    const mutate = () => position("门右");
    if (delay === "journal-lock") vi.stubGlobal("navigator", { locks: { request: async (key: string, run: () => unknown) => { if (key.startsWith("orafo:film-plan-jobs:")) { await Promise.resolve(); mutate(); } return run(); } } });
    const createRun = vi.fn(async () => { throw new Error("transport must not be invoked"); }), getRun = vi.fn();
    const result = await fillLongFilm({ ...input(), loadCapabilities: async () => { await Promise.resolve(); if (delay === "capabilities") mutate(); return capabilities; }, createRun, getRun });
    expect(createRun).not.toHaveBeenCalled(); expect(getRun).not.toHaveBeenCalled();
    expect(result).toMatchObject({ wrote: false, job: { state: "prepared", localNotDispatched: { code: "LONG_FILM_SOURCE_CHANGED" } } });
    expect(result.notice).toContain("没有发送");
    expect(JSON.stringify(filmPlanJobs(ctx).find(job => job.applied))).toBe(original);
    expect(design().endState.actors[0].position).toBe("门右");
    expect(fetch).not.toHaveBeenCalled();
  });
  it("still invokes one original createRun after only camera changes during capability loading", async () => {
    await acknowledged();
    const createRun = vi.fn(async () => { throw new Error("lost response after invocation"); });
    const result = await fillLongFilm({ ...input(), loadCapabilities: async () => { await Promise.resolve(); design().camera.movement = "缓慢横移"; return capabilities; }, createRun });
    expect(createRun).toHaveBeenCalledOnce(); expect(result.job?.state).toBe("unknown"); expect(fetch).not.toHaveBeenCalled();
  });
  it("retains a local stop through read-only recovery, then uses the same original intent exactly once and GETs after a lost response", async () => {
    const original = await stoppedDuringCapabilities();
    position("门左");
    const before = JSON.stringify(filmPlanJobs(ctx)), getRun = vi.fn(), createRun = vi.fn(async (request: { id: string; goal: string }) => {
      expect(request.id).toBe(original.runId); expect(request.goal).toBe(original.goal);
      expect(filmPlanJobs(ctx).find(job => job.runId === original.runId)).toMatchObject({ state: "prepared", source: original.source, range: original.range, shotIds: original.shotIds });
      expect(filmPlanJobs(ctx).find(job => job.runId === original.runId)?.localNotDispatched).toBeUndefined();
      throw new Error("lost transport response");
    });
    const onlyRead = await fillLongFilm({ ...input(), recoveryOnly: true, capabilities, createRun, getRun });
    expect(onlyRead.notice).toContain("没有发送"); expect(getRun).not.toHaveBeenCalled(); expect(createRun).not.toHaveBeenCalled(); expect(JSON.stringify(filmPlanJobs(ctx))).toBe(before);
    const sent = await fillLongFilm({ ...input(), capabilities, createRun, getRun });
    expect(sent.runId).toBe(original.runId); expect(sent.job?.state).toBe("unknown"); expect(sent.job?.localNotDispatched).toBeUndefined(); expect(createRun).toHaveBeenCalledOnce(); expect(filmPlanJobs(ctx)).toHaveLength(2);
    getRun.mockImplementation(async (id: string) => ({ id, goal: original.goal, modality: "text", state: "queued", planRevision: 1, scope: { projectId: current.id, branchId: ids.branch }, createdAt: original.createdAt, updatedAt: original.updatedAt }));
    const recovered = await fillLongFilm({ ...input(), recoveryOnly: true, capabilities, createRun, getRun });
    expect(recovered.runId).toBe(original.runId); expect(getRun).toHaveBeenCalledExactlyOnceWith(original.runId); expect(createRun).toHaveBeenCalledOnce(); expect(recovered.job?.localNotDispatched).toBeUndefined();
    expect(fetch).not.toHaveBeenCalled();
  });
  it("fresh-checks again after the original local-stop claim waits for the journal lock", async () => {
    const original = await stoppedDuringCapabilities(); position("门左");
    let journalLocks = 0;
    vi.stubGlobal("navigator", { locks: { request: async (key: string, run: () => unknown) => { if (key.startsWith("orafo:film-plan-jobs:") && ++journalLocks === 2) { await Promise.resolve(); position("门右"); } return run(); } } });
    const createRun = vi.fn(), getRun = vi.fn();
    const result = await fillLongFilm({ ...input(), capabilities, createRun, getRun });
    expect(journalLocks).toBe(2); expect(createRun).not.toHaveBeenCalled(); expect(getRun).not.toHaveBeenCalled();
    expect(result.job).toMatchObject({ runId: original.runId, goal: original.goal, state: "prepared", localNotDispatched: { code: "LONG_FILM_SOURCE_CHANGED" } });
  });
  it("never turns a legacy prepared intent or GET 404 into permission to POST", async () => {
    await acknowledged(); const range = longFilmProgress(current, filmPlanJobs(ctx)).next!;
    const { job } = await prepareFilmPlanJob(ctx, current, "legacy prepared intent", undefined, range);
    const createRun = vi.fn(), getRun = vi.fn(async () => { throw new OrafoApiError(404, { code: "not_found", message: "not found" }); });
    const result = await fillLongFilm({ ...input(), capabilities, createRun, getRun });
    expect(createRun).not.toHaveBeenCalled(); expect(getRun).toHaveBeenCalledExactlyOnceWith(job.runId);
    expect(result.job).toMatchObject({ runId: job.runId, goal: job.goal, state: "unknown" }); expect(result.job?.localNotDispatched).toBeUndefined();
  });
  it("consumes the local no-call permit once, matching the original goal and range", async () => {
    const original = await stoppedDuringCapabilities();
    expect(await claimFilmPlanLocalNotDispatched(ctx, { ...original, goal: original.goal + "different" })).toBeUndefined();
    expect(await claimFilmPlanLocalNotDispatched(ctx, { ...original, range: { ...original.range!, start: 12 } })).toBeUndefined();
    const claimed = await Promise.all([claimFilmPlanLocalNotDispatched(ctx, original), claimFilmPlanLocalNotDispatched(ctx, original)]);
    expect(claimed.filter(Boolean)).toHaveLength(1); expect(claimed.find(Boolean)?.localNotDispatched).toBeUndefined();
    expect(() => recordFilmPlanLocalNotDispatched(ctx, filmPlanJobs(ctx).find(job => job.applied)!.runId)).toThrow();
    updateFilmPlanJob(ctx, original.runId, "unknown");
    expect(() => recordFilmPlanLocalNotDispatched(ctx, original.runId)).toThrow();
  });
  it.each(["unknown", "applied", "result", "missing-range", "bad-code", "extra-field", "bad-time"] as const)("rejects malformed or unsafe local no-call evidence: %s", async variation => {
    const original = await stoppedDuringCapabilities(), key = [...storage.keys()][0], jobs = JSON.parse(storage.get(key)!) as Record<string, any>[];
    const job = jobs.find(job => job.runId === original.runId)!;
    if (variation === "unknown") job.state = "unknown";
    if (variation === "applied") job.applied = true;
    if (variation === "result") job.plan = plan();
    if (variation === "missing-range") { delete job.range; delete job.shotIds; }
    if (variation === "bad-code") job.localNotDispatched.code = "GET_404";
    if (variation === "extra-field") job.localNotDispatched.allowRetry = true;
    if (variation === "bad-time") job.localNotDispatched.checkedAt = "not a time";
    storage.set(key, JSON.stringify(jobs)); expect(() => filmPlanJobs(ctx)).toThrow();
  });
  it.each((["truncated", "invalid", "predispatch"] as const).flatMap(kind => (["capabilities", "original-get", "journal-lock"] as const).map(delay => ({ kind, delay }))))("stops explicit $kind replacement after $delay changes the applied boundary and resumes only its saved child", async ({ kind, delay }) => {
    const f = await replacementFixture(kind), createRun = vi.fn(async () => { throw new Error("must not invoke transport"); });
    const overrides: Partial<FilmFillInput> = { createRun };
    if (delay === "capabilities") { overrides.capabilities = undefined; overrides.loadCapabilities = async () => { await Promise.resolve(); position("门右"); return [{ id: "text.generate", available: true, parameters: { thinking: { options: ["disabled"] } } }]; }; }
    if (delay === "original-get") overrides.getRun = async id => { await Promise.resolve(); const original = await f.getRun(id); position("门右"); return original; };
    if (delay === "journal-lock") vi.stubGlobal("navigator", { locks: { request: async (key: string, run: () => unknown) => { if (key.startsWith("orafo:film-plan-jobs:")) { await Promise.resolve(); position("门右"); } return run(); } } });
    const stopped = await f.call(overrides);
    expect(createRun).not.toHaveBeenCalled(); expect(stopped.job).toMatchObject({ state: "prepared", replacesRunId: f.parent.runId, localNotDispatched: { code: "LONG_FILM_SOURCE_CHANGED" } });
    const child = stopped.job!; expect(child.runId).not.toBe(f.parent.runId); expect(filmPlanJobs(ctx)).toHaveLength(3);
    expect(filmPlanJobs(ctx).find(job => job.runId === f.parent.runId)).toMatchObject({ runId: f.parent.runId, goal: f.parent.goal, source: f.parent.source, state: "rejected", replacedByRunId: child.runId });
    expect(() => recordFilmPlanLocalNotDispatched(ctx, f.parent.runId)).toThrow();
    expect(JSON.stringify(filmPlanJobs(ctx).find(job => job.applied))).toBe(f.appliedBefore);
    vi.unstubAllGlobals();
    vi.stubGlobal("localStorage", { getItem: (key: string) => storage.get(key) ?? null, setItem: (key: string, value: string) => storage.set(key, value) });
    vi.stubGlobal("fetch", vi.fn(() => { throw new Error("No real HTTP"); }));
    position("门左");
    const post = vi.fn(async (request: { id: string; goal: string }) => {
      expect(request.id).toBe(child.runId); expect(request.goal).toBe(child.goal);
      expect(filmPlanJobs(ctx).find(job => job.runId === child.runId)?.localNotDispatched).toBeUndefined();
      throw new Error("lost child response");
    });
    const resumed = await f.call({ createRun: post });
    expect(post).toHaveBeenCalledOnce(); expect(resumed.job).toMatchObject({ runId: child.runId, state: "unknown" }); expect(resumed.job?.localNotDispatched).toBeUndefined();
    const reads = f.getRun.mock.calls.length;
    await f.call({ createRun: post }); expect(post).toHaveBeenCalledOnce(); expect(f.getRun.mock.calls.slice(reads)).toEqual([[child.runId]]); expect(filmPlanJobs(ctx)).toHaveLength(3); expect(fetch).not.toHaveBeenCalled();
  });
  it.each(["truncated", "invalid", "predispatch"] as const)("permits camera-only edits through explicit %s replacement and never re-POSTs an unproven child", async kind => {
    const f = await replacementFixture(kind), post = vi.fn(async () => { throw new Error("lost new child response"); });
    const result = await f.call({ capabilities: undefined, loadCapabilities: async () => { await Promise.resolve(); design().camera.movement = "缓慢横移"; return [{ id: "text.generate", available: true, parameters: { thinking: { options: ["disabled"] } } }]; }, createRun: post });
    expect(post).toHaveBeenCalledOnce(); expect(result.job).toMatchObject({ state: "unknown", replacesRunId: f.parent.runId }); expect(result.job?.localNotDispatched).toBeUndefined();
    expect(result.job!.replacementParent!.source).not.toEqual(result.job!.source);
    await f.call({ createRun: post }); expect(post).toHaveBeenCalledOnce(); expect(f.getRun).toHaveBeenLastCalledWith(result.runId);
  });
  it.each(["truncated", "invalid", "predispatch"] as const)("continues a locally stopped %s child through the normal long-film controller with its exact frozen goal", async kind => {
    const f = await replacementFixture(kind), post = vi.fn(async (request: { id: string; goal: string }) => { expect(request.id).toBe(stopped.runId); expect(request.goal).toBe(stopped.job!.goal); throw new Error("lost original child response"); });
    const stopped = await f.call({ capabilities: undefined, loadCapabilities: async () => { position("门右"); return [{ id: "text.generate", available: true, parameters: { thinking: { options: ["disabled"] } } }]; }, createRun: post });
    expect(post).not.toHaveBeenCalled(); position("门左");
    const result = await fillLongFilm({ ...input(), capabilities: [{ id: "text.generate", available: true, parameters: { thinking: { options: ["disabled"] } } }], createRun: post });
    expect(post).toHaveBeenCalledOnce(); expect(result.runId).toBe(stopped.runId); expect(result.job?.state).toBe("unknown"); expect(filmPlanJobs(ctx)).toHaveLength(3);
  });
  it.each((["truncated", "invalid", "predispatch"] as const).flatMap(kind => (["parent-link", "source-prompt", "range", "shotIds", "goal"] as const).map(field => ({ kind, field }))))("rechecks the $kind parent $field after the local claim await and preserves zero-call safety", async ({ kind, field }) => {
    const f = await replacementFixture(kind);
    const stopped = await f.call({ capabilities: undefined, loadCapabilities: async () => { position("门右"); return [{ id: "text.generate", available: true, parameters: { thinking: { options: ["disabled"] } } }]; }, createRun: vi.fn() });
    position("门左");
    vi.stubGlobal("navigator", { locks: { request: async (_key: string, run: () => unknown) => {
      const value = await run();
      const key = [...storage.keys()][0], jobs = JSON.parse(storage.get(key)!) as Record<string, any>[];
      const parent = jobs.find(job => job.runId === f.parent.runId)!;
      if (field === "parent-link") parent.replacedByRunId = ids.take;
      if (field === "source-prompt") parent.source.prompt += " changed after claim";
      if (field === "range") parent.range.start = 12;
      if (field === "shotIds") parent.shotIds = [...f.parent.shotIds!].reverse();
      if (field === "goal") parent.goal += " changed after claim";
      storage.set(key, JSON.stringify(jobs)); return value;
    } } });
    const post = vi.fn(), result = await f.call({ createRun: post });
    expect(post).not.toHaveBeenCalled(); expect(result.runId).toBe(stopped.runId); expect(result.job?.localNotDispatched).toBeUndefined();
    expect(filmPlanJobs(ctx).find(job => job.runId === stopped.runId)?.state).toBe("prepared");
  });
  it.each(["parent-link", "parent-scope", "parent-review", "child-review"] as const)("refuses local replacement permission after %s tampering", async variation => {
    const f = await replacementFixture("invalid"), post = vi.fn();
    const stopped = await f.call({ capabilities: undefined, loadCapabilities: async () => { position("门右"); return capabilities; }, createRun: post });
    expect(stopped.job?.localNotDispatched).toBeDefined(); position("门左");
    const key = [...storage.keys()][0], jobs = JSON.parse(storage.get(key)!) as Record<string, any>[], parent = jobs.find(job => job.runId === f.parent.runId)!, child = jobs.find(job => job.runId === stopped.runId)!;
    if (variation === "parent-link") parent.replacedByRunId = ids.take;
    if (variation === "parent-scope") parent.workspaceId = ids.project;
    if (variation === "parent-review") parent.invalidResult.resultSHA256 = "e".repeat(64);
    if (variation === "child-review") child.invalidReview.originalRunId = ids.run;
    storage.set(key, JSON.stringify(jobs)); await expect(async () => f.call({ createRun: post })).rejects.toThrow(); expect(post).not.toHaveBeenCalled();
  });
  it.each((["truncated", "invalid", "predispatch"] as const).flatMap(kind => (["source-prompt", "range", "shotIds", "goal"] as const).flatMap(field => (["original-get", "prepare-lock"] as const).map(delay => ({ kind, field, delay })))))("refuses a $kind child when parent $field changes during $delay before preparation", async ({ kind, field, delay }) => {
    const f = await replacementFixture(kind), post = vi.fn();
    const mutate = () => {
      const key = [...storage.keys()][0], jobs = JSON.parse(storage.get(key)!) as Record<string, any>[], parent = jobs.find(job => job.runId === f.parent.runId)!;
      if (field === "source-prompt") parent.source.prompt += " drifted before prepare";
      if (field === "range") parent.range.start = 12;
      if (field === "shotIds") parent.shotIds = [...f.parent.shotIds!].reverse();
      if (field === "goal") parent.goal += " drifted before prepare";
      storage.set(key, JSON.stringify(jobs));
    };
    const overrides: Partial<FilmFillInput> = { createRun: post };
    if (delay === "prepare-lock") vi.stubGlobal("navigator", { locks: { request: async (_key: string, run: () => unknown) => { await Promise.resolve(); mutate(); return run(); } } });
    else overrides.getRun = async id => { const original = await f.getRun(id); mutate(); return original; };
    const result = await f.call(overrides);
    expect(post).not.toHaveBeenCalled(); expect(result.runId).toBeUndefined(); expect(filmPlanJobs(ctx)).toHaveLength(2);
    expect(filmPlanJobs(ctx).find(job => job.runId === f.parent.runId)?.replacedByRunId).toBeUndefined();
  });
  it.each(["missing-snapshot", "missing-range-and-ids"] as const)("does not infer parent-input equality from %s", async variation => {
    const f = await replacementFixture("invalid"), post = vi.fn();
    const stopped = await f.call({ capabilities: undefined, loadCapabilities: async () => { position("门右"); return capabilities; }, createRun: post });
    position("门左");
    const key = [...storage.keys()][0], jobs = JSON.parse(storage.get(key)!) as Record<string, any>[], parent = jobs.find(job => job.runId === f.parent.runId)!, child = jobs.find(job => job.runId === stopped.runId)!;
    if (variation === "missing-snapshot") delete child.replacementParent;
    else { delete parent.range; delete parent.shotIds; delete child.replacementParent.range; delete child.replacementParent.shotIds; }
    storage.set(key, JSON.stringify(jobs));
    if (variation === "missing-snapshot") {
      const result = await f.call({ createRun: post });
      expect(result.runId).toBe(stopped.runId); expect(f.getRun).toHaveBeenLastCalledWith(stopped.runId);
      expect(result.job?.localNotDispatched).toBeUndefined(); expect(result.job?.replacementParent).toBeUndefined();
    } else await expect(async () => f.call({ createRun: post })).rejects.toThrow();
    expect(post).not.toHaveBeenCalled();
  });
});
