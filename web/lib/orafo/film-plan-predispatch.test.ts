import { createHash } from "node:crypto";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createProject } from "../studio";
import { ids } from "./fixtures";
import { filmPlanJobs, type FilmPlanJob } from "./film-plan-journal";
import { FILM_PLAN_PRE_DISPATCH_UNVERIFIED, rebuildFilmPlanAfterPreDispatchFailure, type FilmFillInput } from "./film-run";
import type { RunRow } from "./runtime";

const digest = (text: string) => createHash("sha256").update(text).digest("hex");
const session = { user: { id: "10000000-0000-4000-8000-000000000001", name: "专用离线用户", role: "owner" }, workspace: { id: "20000000-0000-4000-8000-000000000001", name: "专用离线工作室", role: "owner" } };
type RawRun = Omit<RunRow, "scope" | "result" | "reason"> & Record<string, any> & {
  reason: string;
  scope: { projectId: string; branchId: string; workspaceId: string; actorId: string; objectIds: string[]; allowedTools: string[]; allowGeneration: boolean };
  result: Record<string, any>;
};
let storage: Map<string, string>;
beforeEach(() => { storage = new Map(); vi.stubGlobal("localStorage", { getItem: (key: string) => storage.get(key) ?? null, setItem: (key: string, value: string) => storage.set(key, value) }); });
afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

function setup(mutate?: (run: RawRun) => void) {
  const project = { ...createProject({ title: "原故事", prompt: "送女孩回家", kind: "agent", style: "手绘", ratio: "16:9", duration: 30 }), id: ids.project };
  const goal = "[[film-plan:story:6]]\n逐项诊断保持全文\n<original-plan>\n" + "原始人物场景与动作，".repeat(600) + "\n</original-plan>\n只修格式。";
  const original = { id: ids.run, state: "failed", revision: 3, step: 0, planRevision: 1, modality: "text", mode: "delegate", goal, scope: { workspaceId: session.workspace.id, actorId: session.user.id, projectId: project.id, branchId: ids.branch, objectIds: [], allowGeneration: true, allowedTools: ["memory.search", "skill.load"] }, reason: "MEMORY_NEW_RUN_REQUIRED: 保留原运行；原因：MEMORY_INPUT_INVALID: Query超过上限", result: { inputTokens: 0, outputTokens: 0 }, text: { thinking: "disabled" }, budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 16384, maxDurationSeconds: 900 }, createdAt: "2026-10-18T09:00:00Z", updatedAt: "2026-10-18T09:00:01Z" } as RawRun;
  mutate?.(original);
  const ctx = { session, projectId: project.id, branchId: ids.branch };
  const source: FilmPlanJob = { version: 1, runId: original.id, userId: session.user.id, workspaceId: session.workspace.id, projectId: project.id, branchId: ids.branch, state: "rejected", applied: false, createdAt: original.createdAt, updatedAt: original.updatedAt, goal, source: project };
  const key = `orafo:film-plan-jobs:v1:${session.workspace.id}:${session.user.id}:${project.id}:${ids.branch}`;
  storage.set(key, JSON.stringify([source]));
  const calls: string[] = [], created: { id: string; goal: string }[] = [];
  const getRun = vi.fn(async (id: string) => { calls.push(`GET:${id}`); return id === original.id ? structuredClone(original) : { ...structuredClone(original), id, state: "queued", reason: "", result: null }; });
  const getAttempts = vi.fn(async (id: string) => { calls.push(`ATTEMPTS:${id}`); return []; });
  const createRun = vi.fn(async (request: { id: string; goal: string }) => { calls.push(`CREATE:${request.id}`); created.push(request); expect(filmPlanJobs(ctx).find(job => job.runId === request.id)).toMatchObject({ state: "prepared", replacesRunId: original.id, preDispatchReview: { originalRunId: original.id, step: 0, attemptCount: 0 } }); return { ...structuredClone(original), id: request.id, state: "queued", reason: "", goal: request.goal, result: null } as RunRow; });
  let tick = 0;
  const input = { session, project, branchId: ids.branch, originalRunId: original.id, confirmNewPlan: true as const, capabilities: [{ id: "text.generate", available: true, model: "MiniMax-M3", parameters: { thinking: { options: ["disabled"] } } }], getRun, getAttempts, createRun, clock: () => tick += 61_000 };
  return { ctx, original, goal, calls, created, input, getRun, getAttempts, createRun };
}

describe("explicit rebuild after the exact pre-provider memory failure", () => {
  it("does GET/attempts/GET before persisting one fresh identity and preserves the complete repair goal", async () => {
    const f = setup(), result = await rebuildFilmPlanAfterPreDispatchFailure(f.input);
    expect(f.calls.slice(0, 3)).toEqual([`GET:${ids.run}`, `ATTEMPTS:${ids.run}`, `GET:${ids.run}`]);
    expect(f.createRun).toHaveBeenCalledOnce();
    expect(f.created[0].id).not.toBe(ids.run); expect(f.created[0].goal).toBe(f.goal); expect(f.goal.length).toBeGreaterThan(4000);
    expect(f.createRun.mock.calls[0][0]).toMatchObject({ projectId: ids.project, branchId: ids.branch, maxOutputTokens: 16384, text: { thinking: "disabled" } });
    expect(result.job?.preDispatchReview).toMatchObject({ code: "MEMORY_NEW_RUN_REQUIRED", cause: "MEMORY_INPUT_INVALID", originalRunId: ids.run, step: 0, attemptCount: 0, runRevision: 3, goalSHA256: digest(f.goal), reasonSHA256: digest(f.original.reason) });
    expect(filmPlanJobs(f.ctx).find(job => job.runId === ids.run)).toMatchObject({ goal: f.goal, preDispatchFailure: { goalSHA256: digest(f.goal) }, replacedByRunId: result.runId });
    expect(result.wrote).toBe(false); expect(result.project).toEqual(f.input.project);
  });

  const invalid: [string, (run: RawRun) => void][] = [
    ["nonterminal", r => { r.state = "running"; }], ["step1", r => { r.step = 1; }], ["missing revision", r => { delete r.revision; }], ["fractional revision", r => { r.revision = 1.5; }],
    ["foreign workspace", r => { r.scope.workspaceId = crypto.randomUUID(); }], ["foreign actor", r => { r.scope.actorId = crypto.randomUUID(); }], ["foreign project", r => { r.scope.projectId = crypto.randomUUID(); }], ["foreign branch", r => { r.scope.branchId = crypto.randomUUID(); }],
    ["targeted object", r => { r.scope.objectIds = [ids.shot1]; }], ["extra tool", r => { r.scope.allowedTools.push("generate.video"); }], ["scope generation false", r => { r.scope.allowGeneration = false; }],
    ["other reason", r => { r.reason = "CONTROL_UNSUPPORTED: no attempt"; }], ["same prefix wrong cause", r => { r.reason = "MEMORY_NEW_RUN_REQUIRED: 原因：MEMORY_SOURCE_DELETED:"; }], ["cause without exact prefix", r => { r.reason = "X MEMORY_NEW_RUN_REQUIRED: 原因：MEMORY_INPUT_INVALID:"; }],
    ["media budget", r => { r.budget.maxVideos = 1; }], ["extra steps", r => { r.budget.maxSteps = 2; }], ["extended deadline", r => { r.budget.maxDurationSeconds = 901; }], ["thinking not fixed", r => { r.text = {}; }], ["typed method", r => { r.method = { id: "ordinary-looking" }; }], ["bound prompt", r => { r.prompt = { id: "bound" }; }],
    ["provider ticket", r => { r.result.providerJob = { id: "original" }; }], ["provider request", r => { r.result.providerRequestId = "receipt"; }], ["tokens", r => { r.result.outputTokens = 1; }], ["candidate", r => { r.result.artifactRefs = ["take:x"]; }], ["text output", r => { r.result.text = "partial"; }], ["unknown outcome", r => { r.result.outcome = "unknown_outcome"; }], ["different full goal", r => { r.goal += "changed"; }],
  ];
  it.each(invalid)("rejects %s without creating any identity or changing the project", async (_name, mutate) => {
    const f = setup(mutate), result = await rebuildFilmPlanAfterPreDispatchFailure(f.input);
    expect(result.notice).toBe(FILM_PLAN_PRE_DISPATCH_UNVERIFIED); expect(f.createRun).not.toHaveBeenCalled(); expect(filmPlanJobs(f.ctx)).toHaveLength(1); expect(result.project).toEqual(f.input.project);
  });

  it.each(["revision", "planRevision", "scope", "result"])("rejects a changed second GET %s even with zero attempts", async field => {
    const f = setup(); let reads = 0;
    f.getRun.mockImplementation(async () => { const r = structuredClone(f.original); if (++reads === 2) { if (field === "revision") r.revision++; if (field === "planRevision") r.planRevision++; if (field === "scope") r.scope.allowedTools.reverse(); if (field === "result") r.result = {}; } return r; });
    const result = await rebuildFilmPlanAfterPreDispatchFailure(f.input); expect(result.notice).toBe(FILM_PLAN_PRE_DISPATCH_UNVERIFIED); expect(f.createRun).not.toHaveBeenCalled();
  });
  it("rejects any original durable attempt instead of interpreting an empty result as unsent", async () => {
    const f = setup(); f.getAttempts.mockResolvedValue([{ operationId: `${ids.run}-step-0001`, runId: ids.run, step: 1, status: "dispatching" }] as never);
    const result = await rebuildFilmPlanAfterPreDispatchFailure(f.input); expect(result.notice).toBe(FILM_PLAN_PRE_DISPATCH_UNVERIFIED); expect(f.createRun).not.toHaveBeenCalled(); expect(f.getRun).toHaveBeenCalledOnce();
  });
  it("serializes concurrent confirmations into one new UUID and one local create call", async () => {
    const f = setup(); const results = await Promise.all([rebuildFilmPlanAfterPreDispatchFailure(f.input), rebuildFilmPlanAfterPreDispatchFailure(f.input)]);
    expect(f.createRun).toHaveBeenCalledOnce(); expect(new Set(results.map(result => result.runId)).size).toBe(1); expect(filmPlanJobs(f.ctx)).toHaveLength(2);
  });
  it("keeps an unknown new submission and checks only that saved identity on the next confirmation", async () => {
    const f = setup(); f.createRun.mockImplementation(async request => { f.created.push(request); throw new Error("lost HTTP response"); });
    const first = await rebuildFilmPlanAfterPreDispatchFailure(f.input); expect(first.job?.state).toBe("unknown"); expect(first.runId).toBe(f.created[0].id);
    const count = f.calls.length; const second = await rebuildFilmPlanAfterPreDispatchFailure(f.input);
    expect(f.createRun).toHaveBeenCalledOnce(); expect(second.runId).toBe(first.runId); expect(f.calls.slice(count)).toEqual([`GET:${first.runId}`]);
  });
});
