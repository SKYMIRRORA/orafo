import { existsSync, readFileSync } from "node:fs";
import { afterEach, expect, it, vi } from "vitest";
import { createProject } from "../studio";
import { rebuildFilmPlanAfterPreDispatchFailure } from "./film-run";
import { filmPlanJobs, type FilmPlanJob } from "./film-plan-journal";
import type { RunRow } from "./runtime";

const receiptFile = new URL("../../../evidence/continuity-chain-20261018/live/pre-dispatch-memory-failure.json", import.meta.url);
afterEach(() => vi.unstubAllGlobals());
// The generic contract suite is independent of this optional historical receipt.
it.skipIf(!existsSync(receiptFile))("accepts the exact retained real pre-provider failure with fake storage and zero real HTTP calls", async () => {
  const evidence = JSON.parse(readFileSync(receiptFile, "utf8"));
  const original = evidence.run as RunRow & { scope: RunRow["scope"] & { actorId: string; workspaceId: string } };
  const project = { ...createProject({ title: "离线原回执检查", prompt: "一句话创作要求", kind: "agent", style: "二维手绘", ratio: "16:9", duration: 30 }), id: original.scope.projectId };
  const session = { user: { id: original.scope.actorId, name: "offline", role: "owner" }, workspace: { id: original.scope.workspaceId, name: "offline", role: "owner" } };
  const ctx = { session, projectId: project.id, branchId: original.scope.branchId! };
  const source: FilmPlanJob = { version: 1, runId: original.id, userId: session.user.id, workspaceId: session.workspace.id, projectId: project.id, branchId: ctx.branchId, state: "rejected", applied: false, createdAt: original.createdAt, updatedAt: original.updatedAt, goal: original.goal, source: project };
  const key = `orafo:film-plan-jobs:v1:${session.workspace.id}:${session.user.id}:${project.id}:${ctx.branchId}`;
  const storage = new Map([[key, JSON.stringify([source])]]);
  vi.stubGlobal("localStorage", { getItem: (name: string) => storage.get(name) ?? null, setItem: (name: string, value: string) => storage.set(name, value) });
  const reads: string[] = [], getRun = vi.fn(async (id: string) => { reads.push("run"); expect(id).toBe(original.id); return structuredClone(original); });
  const getAttempts = vi.fn(async (id: string) => { reads.push("attempts"); expect(id).toBe(original.id); expect(evidence.attempts.attempts).toEqual([]); return []; });
  const createRun = vi.fn(async (request: { id: string; goal: string; maxOutputTokens?: number; text?: { thinking: "disabled" } }) => {
    expect(request.id).not.toBe(original.id); expect(request.goal).toBe(original.goal); expect(request).toMatchObject({ maxOutputTokens: 16384, text: { thinking: "disabled" } });
    expect(filmPlanJobs(ctx)[0]).toMatchObject({ runId: request.id, state: "prepared", replacesRunId: original.id, preDispatchReview: { originalRunId: original.id, step: 0, attemptCount: 0 } });
    return { ...structuredClone(original), id: request.id, goal: request.goal, state: "queued", result: null };
  });
  let tick = 0;
  const outcome = await rebuildFilmPlanAfterPreDispatchFailure({ session, project, branchId: ctx.branchId, originalRunId: original.id, confirmNewPlan: true, capabilities: [{ id: "text.generate", available: true, model: "MiniMax-M3", parameters: { thinking: { options: ["disabled"] } } }], getRun, getAttempts, createRun, clock: () => tick += 61_000 });
  expect(createRun).toHaveBeenCalledOnce(); expect(reads).toEqual(["run", "attempts", "run"]);
  expect(outcome.job).toMatchObject({ state: "waiting", preDispatchReview: { code: "MEMORY_NEW_RUN_REQUIRED", cause: "MEMORY_INPUT_INVALID" } });
  expect(filmPlanJobs(ctx).find(job => job.runId === original.id)).toMatchObject({ preDispatchFailure: { originalRunId: original.id }, replacedByRunId: outcome.runId });
});
