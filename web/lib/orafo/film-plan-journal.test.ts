import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createHash } from "node:crypto";
import { createProject, type Project } from "@/lib/studio";
import { ids } from "./fixtures";
import { fillFilmPlan, filmPlanJobs, markFilmPlanApplied, recoverFilmPlan, repairInvalidFilmPlan, retryFilmPlanAfterConfirmedFailure, type FilmPlanJournalContext } from "./film-run";
import type { RunRow } from "./runtime";
import { prepareFilmPlanJob } from "./film-plan-journal";
import { readFilmDialogueRepairContext } from "./film-dialogue";

const session = { user: { id: ids.char1, name: "fixture", role: "owner" }, workspace: { id: ids.char2, name: "fixture", role: "owner" } };
let project: Project, ctx: FilmPlanJournalContext, values: Map<string, string>;
const capabilities = [{ id: "text.generate", available: true }];
function plan() {
  const visualStyle = "二维平涂";
  const characters = [{ name: "机器人", prompt: "蓝白机器人" }, { name: "女孩", prompt: "黄雨衣" }].map(card => ({ ...card, filmContinuity: { schemaVersion: 1, kind: "character", visualStyle, identity: card.prompt, silhouette: "固定轮廓", face: "固定脸型", palette: "固定颜色", clothing: "固定穿着", distinctiveFeatures: [] } }));
  const scenes = [{ name: "老街", prompt: "雨夜空镜" }, { name: "门廊", prompt: "家门空镜" }].map(card => ({ ...card, filmContinuity: { schemaVersion: 1, kind: "scene", visualStyle, layout: card.prompt, lighting: "冷光", landmarks: [], fixtures: [] } }));
  const state = { actors: characters.map(card => ({ actorId: card.name, position: "街边", pose: "站立", facing: "向右" })), fixtures: [] };
  return { schemaVersion: 2, title: "点灯", synopsis: "雨夜机器人送女孩回家。", visualStyle, outline: [{ start: 0, count: 6, summary: "回家" }], characters, scenes, shots: project.shots.map((_, i) => ({ title: `第${i + 1}镜`, prompt: `画面${i + 1}`, characters: ["机器人", "女孩"], scenes: [i < 3 ? "老街" : "门廊"], line: "", speaker: "机器人", duration: 5, filmContinuity: { schemaVersion: 1, kind: "shot", visualStyle, sceneId: i < 3 ? "老街" : "门廊", startState: state, endState: state, action: { actorId: "机器人", verb: "继续前进", hand: "none", phase: "perform" }, camera: { framing: "中景", movement: "跟随" }, screenDirection: "向右", timeJump: false } })) };
}
function original(id: string, goal: string, patch: Partial<RunRow> = {}): RunRow {
  return { id, state: "succeeded", modality: "text", goal, planRevision: 1, scope: { projectId: project.id, branchId: ids.branch }, result: { text: JSON.stringify(plan()) }, createdAt: "2026-10-18T00:00:00Z", updatedAt: "2026-10-18T00:00:00Z", ...patch };
}
beforeEach(() => {
  values = new Map(); vi.stubGlobal("localStorage", { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => values.set(key, value) });
  project = { ...createProject({ title: "点灯", prompt: "雨夜机器人送女孩回家", kind: "agent", style: "手绘漫剧", ratio: "16:9", duration: 30 }), id: ids.project };
  ctx = { session, projectId: project.id, branchId: ids.branch };
});
afterEach(() => vi.unstubAllGlobals());
function incomplete(id: string, goal: string): RunRow {
  return { ...original(id, goal), state: "failed", step: 1, reason: "OUTPUT_INCOMPLETE: stopped at length", result: { outcome: "confirmed_incomplete", finishReason: "length", providerRequestId: "original-provider-receipt", inputTokens: 930, outputTokens: 4096 } } as RunRow;
}
const failureAttempts = (id: string) => [{ runId: id, operationId: `${id}-step-0001`, step: 1, status: "failed", request: { operationId: `${id}-step-0001`, modality: "text" }, error: { code: "OUTPUT_INCOMPLETE", certainty: "confirmed_failed" }, result: { outcome: "confirmed_incomplete", finishReason: "length", providerRequestId: "original-provider-receipt" } }];

describe("persistent original Film Plan", () => {
  it("reports deterministic successful-output errors on fill and read-only recovery without classifying supplier failure", async () => {
    project = { ...project, prompt: "无旁白，仅三句对白" };
    const invalid = plan(); invalid.shots.forEach((shot, index) => { shot.line = index < 4 ? `原句${index}` : ""; });
    const text = JSON.stringify(invalid), providerRequestId = "completed-text-receipt";
    const createRun = vi.fn(async ({ id, goal }: { id: string; goal: string }) => original(id, goal, { result: { text, providerRequestId } }));
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun });
    expect(first).toMatchObject({ wrote: false, job: { state: "rejected", applied: false, invalidResult: { originalRunId: first.runId, resultSHA256: createHash("sha256").update(text).digest("hex"), providerRequestId, diagnostics: expect.arrayContaining([expect.stringContaining("实际4句")]) } } });
    expect(first.notice).toContain("方案未通过校验"); expect(first.notice).toContain("实际4句"); expect(first.notice).not.toContain("供应商失败");
    const getRun = vi.fn(async (id: string) => original(id, first.job!.goal, { result: { text, providerRequestId } }));
    const next = await recoverFilmPlan({ session, project, branchId: ids.branch, job: first.job!, getRun, createRun });
    expect(next.job?.state).toBe("rejected"); expect(next.job?.invalidResult?.resultSHA256).toBe(first.job?.invalidResult?.resultSHA256);
    expect(next.project).toEqual(project); expect(getRun).toHaveBeenCalledExactlyOnceWith(first.runId); expect(createRun).toHaveBeenCalledOnce();
  });
  it("recovers an unknown dialogue-patch POST only by its saved ID and retains exact patch bytes", async () => {
    project = { ...project, prompt: "无旁白，仅三句对白" };
    const invalid = plan(); invalid.shots.forEach((shot, index) => { shot.line = index < 4 ? `原句${index}` : ""; });
    const text = JSON.stringify(invalid), patchText = '\n {"schemaVersion":1,"dialogueEdits":[{"shotIndex":3,"line":""}]}\n';
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async ({ id, goal }) => original(id, goal, { result: { text } }) });
    const createRun = vi.fn(async () => { throw new Error("POST response unknown"); });
    const getRun = vi.fn(async (id: string) => original(id, filmPlanJobs(ctx).find(job => job.runId === id)!.goal, { result: { text: id === first.runId ? text : patchText } }));
    const input = { session, project, branchId: ids.branch, originalRunId: first.runId!, confirmNewPlan: true as const, capabilities, createRun, getRun };
    const pending = await repairInvalidFilmPlan(input);
    expect(pending.job?.state).toBe("unknown"); expect(pending.job?.goal).toContain("[[film-plan-dialogue-repair:v1]]");
    const recovered = await repairInvalidFilmPlan(input);
    expect(recovered).toMatchObject({ wrote: true, runId: pending.runId, job: { state: "ready", dialoguePatch: { parentRunId: first.runId, patchText, patchSHA256: createHash("sha256").update(patchText).digest("hex"), changedShotIndexes: [3] } } });
    expect(recovered.plan?.shots.filter(shot => shot.line)).toHaveLength(3); expect(createRun).toHaveBeenCalledOnce(); expect(getRun).toHaveBeenLastCalledWith(pending.runId);
  });
  it("keeps an invalid returned patch and its parent for inspection without an automatic replacement", async () => {
    project = { ...project, prompt: "无旁白，仅三句对白" };
    const invalid = plan(); invalid.shots.forEach((shot, index) => { shot.line = index < 4 ? `原句${index}` : ""; });
    const text = JSON.stringify(invalid), patchText = '{"schemaVersion":1,"dialogueEdits":[{"shotIndex":3,"line":"","prompt":"越权改画面"}]}';
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async ({ id, goal }) => original(id, goal, { result: { text } }) });
    const createRun = vi.fn(async ({ id, goal }: { id: string; goal: string }) => original(id, goal, { result: { text: patchText } }));
    const getRun = vi.fn(async (id: string) => original(id, filmPlanJobs(ctx).find(job => job.runId === id)!.goal, { result: { text: id === first.runId ? text : patchText } }));
    const patched = await repairInvalidFilmPlan({ session, project, branchId: ids.branch, originalRunId: first.runId!, confirmNewPlan: true, capabilities, createRun, getRun });
    expect(patched).toMatchObject({ wrote: false, job: { state: "rejected", invalidResult: { resultSHA256: createHash("sha256").update(patchText).digest("hex") } } });
    expect(patched.notice).toContain("父方案与原补丁均保留"); expect(patched.job?.plan).toBeUndefined();
    expect(readFilmDialogueRepairContext(patched.job!.goal)?.originalText).toBe(text);
    const recovered = await recoverFilmPlan({ session, project, branchId: ids.branch, job: patched.job!, getRun, createRun });
    expect(recovered.job?.state).toBe("rejected"); expect(recovered.project).toEqual(project); expect(createRun).toHaveBeenCalledOnce(); expect(filmPlanJobs(ctx)).toHaveLength(2);
  });
  it("repairs the latest invalid candidate with its complete output and deterministic feedback, preserving the chain", async () => {
    project = { ...project, prompt: "做30秒二维漫剧，无旁白，仅三句对白" };
    const incompleteText = '{"status":"input_missing"}', invalid = plan();
    invalid.shots.forEach((shot, index) => { shot.line = index < 4 ? `对白${index + 1}` : ""; });
    const invalidText = JSON.stringify(invalid), repaired = structuredClone(invalid); repaired.shots[3].line = "";
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async ({ id, goal }) => original(id, goal, { result: { text: incompleteText } }) });
    let dispatches = 0;
    const createRun = vi.fn(async ({ id, goal }: { id: string; goal: string }) => {
      dispatches++;
      if (dispatches === 2) { expect(goal).toMatch(/^\[\[film-plan:story:6\]\]\n\[\[film-continuity:v2\]\]\n\[\[film-plan-dialogue-repair:v1\]\]/); expect(readFilmDialogueRepairContext(goal)?.originalText).toBe(invalidText); expect(goal).toContain("当前本段有4个"); expect(goal).toContain("只能改现有镜头的line和speaker"); }
      return original(id, goal, { result: { text: dispatches === 1 ? invalidText : JSON.stringify({ schemaVersion: 1, dialogueEdits: [{ shotIndex: 3, line: "" }] }) } });
    });
    const getRun = async (id: string) => original(id, filmPlanJobs(ctx).find(job => job.runId === id)!.goal, { result: { text: id === first.runId ? incompleteText : invalidText } });
    const second = await repairInvalidFilmPlan({ session, project, branchId: ids.branch, originalRunId: first.runId!, confirmNewPlan: true, capabilities, createRun, getRun });
    expect(second.wrote).toBe(false); expect(second.job?.state).toBe("rejected");
    const third = await repairInvalidFilmPlan({ session, project, branchId: ids.branch, originalRunId: second.runId!, confirmNewPlan: true, capabilities, createRun, getRun });
    expect(third.wrote).toBe(true); expect(createRun).toHaveBeenCalledTimes(2); expect(filmPlanJobs(ctx)).toHaveLength(3);
    expect(third.job?.dialoguePatch).toMatchObject({ parentRunId: second.runId, changedShotIndexes: [3] });
    expect(third.plan).toEqual(repaired);
    expect(third.job).toMatchObject({ replacesRunId: second.runId, invalidReview: { diagnostics: expect.arrayContaining([expect.stringContaining("实际4句")]) } });
    expect(filmPlanJobs(ctx).find(job => job.runId === second.runId)?.replacedByRunId).toBe(third.runId);
    expect(filmPlanJobs(ctx).find(job => job.runId === first.runId)?.replacedByRunId).toBe(second.runId);
  });
  it("refuses a repair that would require truncating the original output beyond the 32000-character goal bound", async () => {
    const text = '{"status":"input_missing"}' + " ".repeat(32_000);
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async ({ id, goal }) => original(id, goal, { result: { text } }) });
    const createRun = vi.fn();
    await repairInvalidFilmPlan({ session, project, branchId: ids.branch, originalRunId: first.runId!, confirmNewPlan: true, capabilities, createRun, getRun: async id => original(id, first.job!.goal, { result: { text } }) });
    expect(createRun).not.toHaveBeenCalled(); expect(filmPlanJobs(ctx)).toHaveLength(1); expect(filmPlanJobs(ctx)[0].invalidResult).toBeDefined();
  });
  it("repairs a GET-confirmed invalid successful plan once and preserves the exact original-result fingerprint", async () => {
    const text = JSON.stringify({ status: "input_missing", reason: "请提供方案字段" }), providerRequestId = "original-successful-text-receipt";
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async ({ id, goal }) => original(id, goal, { result: { text, providerRequestId } }) });
    expect(first).toMatchObject({ wrote: false, job: { state: "rejected" } });
    await recoverFilmPlan({ session, project, branchId: ids.branch, job: first.job!, getRun: async id => original(id, first.job!.goal, { result: { text, providerRequestId } }) });
    expect(filmPlanJobs(ctx)[0].state).toBe("rejected");
    const hash = createHash("sha256").update(text).digest("hex");
    const controls = [{ id: "text.generate", available: true, parameters: { thinking: { options: ["disabled"] } } }];
    const createRun = vi.fn(async (request: { id: string; goal: string; maxOutputTokens?: number; text?: { thinking: "disabled" } }) => {
      expect(request).toMatchObject({ maxOutputTokens: 16384, text: { thinking: "disabled" } });
      expect(request.id).not.toBe(first.runId);
      expect(filmPlanJobs(ctx)[0]).toMatchObject({ runId: request.id, state: "prepared", replacesRunId: first.runId, invalidReview: { originalRunId: first.runId, resultSHA256: hash, providerRequestId } });
      return original(request.id, request.goal);
    });
    const getRun = vi.fn(async (id: string) => id === first.runId ? original(id, first.job!.goal, { result: { text, providerRequestId } }) : original(id, filmPlanJobs(ctx).find(job => job.runId === id)!.goal));
    const input = { session, project, branchId: ids.branch, originalRunId: first.runId!, confirmNewPlan: true as const, capabilities: controls, createRun, getRun };
    const next = await repairInvalidFilmPlan(input);
    expect(next).toMatchObject({ wrote: true, job: { state: "ready", applied: false } });
    expect(next.job?.failedReview).toBeUndefined();
    expect(filmPlanJobs(ctx).find(job => job.runId === first.runId)).toMatchObject({ goal: first.job!.goal, state: "rejected", replacedByRunId: next.runId, invalidResult: { originalRunId: first.runId, resultSHA256: hash, providerRequestId } });
    await repairInvalidFilmPlan(input); expect(createRun).toHaveBeenCalledOnce(); expect(getRun).toHaveBeenLastCalledWith(next.runId);
  });
  it("only reads the persisted repair ID after a lost POST response, including simultaneous confirmation", async () => {
    const text = '{"status":"input_missing"}';
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async ({ id, goal }) => original(id, goal, { result: { text } }) });
    const createRun = vi.fn(async () => { throw new Error("network response unknown"); });
    const getRun = vi.fn(async (id: string) => id === first.runId ? original(id, first.job!.goal, { result: { text } }) : original(id, filmPlanJobs(ctx).find(job => job.runId === id)!.goal));
    const input = { session, project, branchId: ids.branch, originalRunId: first.runId!, confirmNewPlan: true as const, capabilities, createRun, getRun };
    await Promise.all([repairInvalidFilmPlan(input), repairInvalidFilmPlan(input)]);
    expect(createRun).toHaveBeenCalledOnce(); expect(filmPlanJobs(ctx)).toHaveLength(2);
    const replacement = filmPlanJobs(ctx).find(job => job.replacesRunId === first.runId)!;
    const restored = await repairInvalidFilmPlan(input);
    expect(restored).toMatchObject({ wrote: true, runId: replacement.runId }); expect(createRun).toHaveBeenCalledOnce(); expect(getRun).toHaveBeenLastCalledWith(replacement.runId);
  });
  it("keeps the original six-shot long-film range when repairing without caller range parameters", async () => {
    project = { ...createProject({ title: "长片", prompt: "一句话长故事", kind: "agent", style: "二维平涂", ratio: "16:9", duration: 600 }), id: ids.project };
    const range = { start: 0, count: 6, total: 60, seconds: 10, shotIds: project.shots.slice(0, 6).map(shot => shot.id) }, text = '{"status":"input_missing"}';
    const first = await fillFilmPlan({ project, range, branchId: ids.branch, journal: { session }, capabilities, createRun: async ({ id, goal }) => original(id, goal, { result: { text } }) });
    const revised = plan(); revised.shots = revised.shots.slice(0, 6).map(shot => ({ ...shot, duration: 10 })); revised.outline = Array.from({ length: 10 }, (_, index) => ({ start: index * 6, count: 6, summary: "本段故事" }));
    const createRun = vi.fn(async ({ id, goal }: { id: string; goal: string }) => {
      expect(filmPlanJobs(ctx)[0].range).toEqual(first.job!.range); expect(filmPlanJobs(ctx)[0].shotIds).toEqual(range.shotIds);
      expect(goal).toContain("全片60镜，本次仅第1至6镜，每镜10秒");
      return original(id, goal, { result: { text: JSON.stringify(revised) } });
    });
    const fixed = await repairInvalidFilmPlan({ session, project, branchId: ids.branch, originalRunId: first.runId!, confirmNewPlan: true, capabilities, createRun, getRun: async id => original(id, first.job!.goal, { result: { text } }) });
    expect(fixed.wrote).toBe(true); expect(createRun).toHaveBeenCalledOnce(); expect(fixed.project.shots.slice(6)).toEqual(project.shots.slice(6));
  });
  it.each(["valid-plan", "foreign-project", "foreign-branch", "wrong-goal", "queued", "waiting_external", "failed", "media-output", "missing-text", "read-unknown", "changed-brief", "not-confirmed"])("does not repair an unproven invalid result: %s", async mode => {
    const text = '{"status":"input_missing"}';
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async ({ id, goal }) => original(id, goal, { result: { text } }) });
    const old = original(first.runId!, first.job!.goal, { result: { text } });
    if (mode === "valid-plan") old.result = { text: JSON.stringify(plan()) };
    if (mode === "foreign-project") old.scope.projectId = ids.char1;
    if (mode === "foreign-branch") old.scope.branchId = ids.char1;
    if (mode === "wrong-goal") old.goal += "changed";
    if (["queued", "waiting_external", "failed"].includes(mode)) old.state = mode;
    if (mode === "media-output") old.result = { text, artifactRefs: [`take:${ids.take}`] };
    if (mode === "missing-text") old.result = null;
    const createRun = vi.fn();
    const result = await repairInvalidFilmPlan({ session, project: mode === "changed-brief" ? { ...project, prompt: "另一个故事" } : project, branchId: ids.branch, originalRunId: first.runId!, confirmNewPlan: (mode !== "not-confirmed") as true, capabilities, createRun, getRun: async () => { if (mode === "read-unknown") throw new Error("GET unknown"); return old; } });
    expect(result.wrote).toBe(false); expect(createRun).not.toHaveBeenCalled(); expect(filmPlanJobs(ctx)).toHaveLength(1); expect(filmPlanJobs(ctx)[0].invalidResult).toEqual(first.job?.invalidResult);
  });
  it("reads and applies a historical legacy original job without requiring a replacement v2 Run", async () => {
    const goal = "[[film-plan:story:6]] 历史六镜方案，只返回原格式JSON";
    const { job } = await prepareFilmPlanJob(ctx, project, goal);
    const legacy = plan();
    const text = JSON.stringify({ title: legacy.title, synopsis: legacy.synopsis, characters: legacy.characters.map(({ name, prompt }) => ({ name, prompt })), scenes: legacy.scenes.map(({ name, prompt }) => ({ name, prompt })), shots: legacy.shots.map(({ filmContinuity: _design, ...shot }) => shot) });
    const createRun = vi.fn(), getRun = vi.fn(async (id: string) => original(id, goal, { result: { text } }));
    const recovered = await recoverFilmPlan({ session, project, branchId: ids.branch, job, createRun, getRun });
    expect(recovered).toMatchObject({ wrote: true, runId: job.runId, job: { state: "ready", applied: false } });
    expect(recovered.project.shots[0].filmContinuity).toBeUndefined(); expect(getRun).toHaveBeenCalledExactlyOnceWith(job.runId); expect(createRun).not.toHaveBeenCalled();
  });
  it("records verified truncation, then persists exactly one explicit new ID with bounded film controls", async () => {
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async ({ id, goal }) => incomplete(id, goal), getAttempts: async id => failureAttempts(id) });
    expect(first).toMatchObject({ wrote: false, job: { state: "rejected", failure: { runId: first.runId, code: "OUTPUT_INCOMPLETE", certainty: "confirmed_failed", finishReason: "length", providerRequestId: "original-provider-receipt" } } });
    const controls = [{ id: "text.generate", available: true, parameters: { thinking: { options: ["disabled"] } } }];
    const createRun = vi.fn(async (request: { id: string; goal: string; maxOutputTokens?: number; text?: { thinking: "disabled" } }) => {
      expect(request).toMatchObject({ maxOutputTokens: 16384, text: { thinking: "disabled" } });
      expect(request.id).not.toBe(first.runId); expect(filmPlanJobs(ctx)[0]).toMatchObject({ runId: request.id, state: "prepared", replacesRunId: first.runId, applied: false });
      return original(request.id, request.goal);
    });
    const input = { session, project, branchId: ids.branch, failedRunId: first.runId!, confirmNewPlan: true as const, capabilities: controls, createRun, getRun: async (id: string) => id === first.runId ? incomplete(id, first.job!.goal) : original(id, filmPlanJobs(ctx).find(job => job.runId === id)!.goal), getAttempts: async (id: string) => failureAttempts(id) };
    const next = await retryFilmPlanAfterConfirmedFailure(input); expect(next.wrote).toBe(true); expect(createRun).toHaveBeenCalledOnce();
    expect(filmPlanJobs(ctx).find(job => job.runId === first.runId)).toMatchObject({ state: "rejected", applied: false, replacedByRunId: next.runId, goal: first.job!.goal, failure: first.job!.failure });
    await retryFilmPlanAfterConfirmedFailure(input); expect(createRun).toHaveBeenCalledOnce();
  });
  it("reconciles the same new ID after its POST is unknown and never creates a third candidate", async () => {
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async ({ id, goal }) => incomplete(id, goal), getAttempts: async id => failureAttempts(id) });
    const createRun = vi.fn(async () => { throw new Error("response lost"); });
    const read = vi.fn(async (id: string) => id === first.runId ? incomplete(id, first.job!.goal) : original(id, filmPlanJobs(ctx).find(job => job.runId === id)!.goal));
    const input = { session, project, branchId: ids.branch, failedRunId: first.runId!, confirmNewPlan: true as const, capabilities, createRun, getRun: read, getAttempts: async (id: string) => failureAttempts(id) };
    const next = await retryFilmPlanAfterConfirmedFailure(input); expect(next.job?.state).toBe("unknown");
    const restored = await retryFilmPlanAfterConfirmedFailure(input); expect(restored).toMatchObject({ wrote: true, runId: next.runId }); expect(createRun).toHaveBeenCalledOnce(); expect(read).toHaveBeenLastCalledWith(next.runId);
  });
  it.each(["unknown", "stale-step", "wrong-provider", "already-has-artifact", "foreign-scope"])("does not replace unverified failure %s", async mode => {
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async () => { throw new Error("unknown"); } });
    const old = incomplete(first.runId!, first.job!.goal), attempts = failureAttempts(first.runId!);
    if (mode === "unknown") attempts[0].error.certainty = "unknown";
    if (mode === "stale-step") attempts[0].step = 2;
    if (mode === "wrong-provider") attempts[0].result.providerRequestId = "different-receipt";
    if (mode === "already-has-artifact") old.result = { ...old.result, artifactRefs: [`take:${ids.take}`] };
    if (mode === "foreign-scope") old.scope = { ...old.scope, projectId: ids.char2 };
    const createRun = vi.fn();
    const result = await retryFilmPlanAfterConfirmedFailure({ session, project, branchId: ids.branch, failedRunId: first.runId!, confirmNewPlan: true, capabilities, createRun, getRun: async () => old, getAttempts: async () => attempts });
    expect(result.wrote).toBe(false); expect(createRun).not.toHaveBeenCalled(); expect(filmPlanJobs(ctx)).toHaveLength(1); expect(filmPlanJobs(ctx)[0].failure).toBeUndefined();
  });
  it("persists identity/source before POST, retains ready until an explicit post-flush acknowledgement", async () => {
    const createRun = vi.fn(async ({ id, goal }: { id: string; goal: string }) => {
      const [saved] = filmPlanJobs(ctx); expect(saved).toMatchObject({ runId: id, state: "prepared", applied: false, goal }); expect(saved.source).toEqual(project);
      return original(id, goal);
    });
    const result = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun });
    expect(createRun).toHaveBeenCalledOnce(); expect(result).toMatchObject({ wrote: true, job: { state: "ready", applied: false } });
    expect(filmPlanJobs(ctx)[0].applied).toBe(false); markFilmPlanApplied(ctx, result.runId!);
    expect(filmPlanJobs(ctx)[0]).toMatchObject({ applied: true, state: "ready", appliedAt: expect.any(String) });
    const getRun = vi.fn(); const replay = await recoverFilmPlan({ session, project: result.project, branchId: ids.branch, job: result.job!, getRun });
    expect(replay.wrote).toBe(false); expect(getRun).not.toHaveBeenCalled();
  });
  it("does not dispatch if the original identity cannot be stored", async () => {
    vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => { throw new Error("quota"); } });
    const createRun = vi.fn(); const result = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun });
    expect(result.wrote).toBe(false); expect(createRun).not.toHaveBeenCalled();
  });
  it("reads the original ID after an unknown POST instead of posting again", async () => {
    const createRun = vi.fn(async () => { throw new Error("network"); });
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun });
    expect(first.job).toMatchObject({ runId: first.runId, state: "unknown", applied: false });
    const getRun = vi.fn(async (id: string) => original(id, first.job!.goal));
    const restored = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun, getRun });
    expect(createRun).toHaveBeenCalledOnce(); expect(getRun).toHaveBeenCalledWith(first.runId); expect(restored).toMatchObject({ wrote: true, runId: first.runId, job: { state: "ready", applied: false } });
  });
  it("retains accepted ID after the wait deadline, then restores its completed plan", async () => {
    let tick = 0;
    const createRun = vi.fn(async ({ id, goal }: { id: string; goal: string }) => original(id, goal, { state: "queued", result: null }));
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun, clock: () => { tick += 61_000; return tick; } });
    expect(first.job?.state).toBe("waiting"); expect(first.wrote).toBe(false);
    const restored = await recoverFilmPlan({ session, project, branchId: ids.branch, job: first.job!, getRun: async id => original(id, first.job!.goal) });
    expect(restored.wrote).toBe(true); expect(createRun).toHaveBeenCalledOnce();
  });
  it("keeps concurrent human edits and leaves conflicts unapplied", async () => {
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async () => { throw new Error("unknown"); } });
    const current = { ...project, shots: project.shots.map((shot, i) => i ? shot : { ...shot, prompt: "作者新写的开场", notes: "人工台词" }) };
    const restored = await recoverFilmPlan({ session, project, latest: () => current, branchId: ids.branch, job: first.job!, getRun: async id => original(id, first.job!.goal) });
    expect(restored.project.shots[0]).toMatchObject({ prompt: "作者新写的开场", notes: "人工台词" }); expect(restored.conflicts?.length).toBeGreaterThan(0); expect(filmPlanJobs(ctx)[0].applied).toBe(false);
  });
  it.each(["waiting_external", "failed", "cancelled", "interrupted"])("reads %s without a replacement and refuses premature acknowledgement", async state => {
    const createRun = vi.fn(async () => { throw new Error("unknown"); });
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun });
    const restored = await recoverFilmPlan({ session, project, branchId: ids.branch, job: first.job!, getRun: async id => original(id, first.job!.goal, { state, result: null }) });
    expect(restored.wrote).toBe(false); expect(restored.job?.state).toBe(state === "waiting_external" ? "unknown" : "rejected"); expect(createRun).toHaveBeenCalledOnce(); expect(() => markFilmPlanApplied(ctx, first.runId!)).toThrow();
  });
  it("rejects a foreign Run scope and invalid plan without a ready acknowledgement", async () => {
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async () => { throw new Error("unknown"); } });
    const foreign = await recoverFilmPlan({ session, project, branchId: ids.branch, job: first.job!, getRun: async id => original(id, first.job!.goal, { scope: { projectId: ids.char2, branchId: ids.branch } }) });
    expect(foreign).toMatchObject({ wrote: false, job: { state: "unknown" } });
    const invalid = await recoverFilmPlan({ session, project, branchId: ids.branch, job: first.job!, getRun: async id => original(id, first.job!.goal, { result: { text: "untrusted invalid model output" } }) });
    expect(invalid.wrote).toBe(false); expect(invalid.job?.state).not.toBe("ready"); expect(() => markFilmPlanApplied(ctx, first.runId!)).toThrow();
  });
  it("isolates user/workspace/branch and never trusts a passed-in replacement source", async () => {
    const first = await fillFilmPlan({ project, branchId: ids.branch, journal: { session }, capabilities, createRun: async () => { throw new Error("unknown"); } });
    for (const other of [{ ...ctx, session: { ...session, user: { ...session.user, id: ids.shot1 } } }, { ...ctx, session: { ...session, workspace: { ...session.workspace, id: ids.shot1 } } }, { ...ctx, branchId: ids.shot1 }]) expect(filmPlanJobs(other)).toEqual([]);
    const getRun = vi.fn(); await recoverFilmPlan({ session: { ...session, user: { ...session.user, id: ids.shot1 } }, project, branchId: ids.branch, job: first.job!, getRun }); expect(getRun).not.toHaveBeenCalled();
    const altered = { ...first.job!, source: { ...project, shots: [] } };
    const restored = await recoverFilmPlan({ session, project, branchId: ids.branch, job: altered, getRun: async id => original(id, first.job!.goal) }); expect(restored.project.shots).toHaveLength(6); expect(restored.wrote).toBe(true);
  });
  it("coalesces simultaneous intent creation and fails closed on corrupt storage", async () => {
    const createRun = vi.fn(async ({ id, goal }: { id: string; goal: string }) => original(id, goal));
    const input = { project, branchId: ids.branch, journal: { session }, capabilities, createRun, getRun: async (id: string) => original(id, filmPlanJobs(ctx)[0].goal) };
    await Promise.all([fillFilmPlan(input), fillFilmPlan(input)]); expect(createRun).toHaveBeenCalledOnce();
    for (const key of values.keys()) values.set(key, "{bad JSON");
    await fillFilmPlan(input); expect(createRun).toHaveBeenCalledOnce();
  });
});
