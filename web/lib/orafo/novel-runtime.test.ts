import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, OrafoApiError } from "./http";
import { loadNovelJobs, runNovelText, resumeNovelText, cancelNovelText, type NovelTextJob } from "./novel-runtime";
import { loadNovelRecords, saveNovelRecord, type NovelScope } from "./novel-store";
import { snapshotFixture, ids } from "./fixtures";
import type { Snapshot } from "./types";
import type { RunRow } from "./runtime";

vi.mock("./http", async (original) => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn(), setCsrf: vi.fn() } }));
const request = vi.mocked(api.request);
const session = { role: "owner", user: { id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", role: "owner", name: "作者" }, workspace: { id: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", role: "owner", name: "工作室" }, csrfToken: "test" };
let snap: Snapshot;
let scope: NovelScope;
let runs: Map<string, RunRow>;
let inputs: { messageId: string; runId: string; kind: string; expectedPlanRevision: number }[];
const input = { key: "analysis:chapter-1:a", goal: "只分析这一章，返回JSON。", sourceHash: "a".repeat(64) };
const signal = () => new AbortController().signal;
const originalRun = (id: string, goal = input.goal): RunRow => ({ id, modality: "text", state: "succeeded", planRevision: 1, goal, scope: { projectId: scope.projectId, branchId: scope.branchId, objectIds: [scope.scriptId] }, result: { text: '{"events":["来信"]}' }, createdAt: "2026-10-20T00:00:00Z", updatedAt: "2026-10-20T00:00:00Z" });
beforeEach(() => {
  snap = snapshotFixture();
  scope = { projectId: snap.project.id, branchId: ids.branch, scriptId: ids.story };
  runs = new Map();
  inputs = [];
  request.mockReset();
  request.mockImplementation(async (method, path, body) => {
    if (path === "/auth/session") return session as never;
    if (method === "GET" && path.startsWith(`/projects/${scope.projectId}?`)) return structuredClone(snap) as never;
    if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true, model: "MiniMax-M3", parameters: { thinking: { options: ["disabled"] } } }] } as never;
    if (method === "POST" && path.endsWith("/commands")) {
      const command = body as { type: string; expectedRevisions: Record<string, number>; payload: Record<string, unknown> };
      const p = command.payload;
      if (command.type === "entity.create") {
        if (snap.entities.some((entity) => entity.id === p.id)) throw new OrafoApiError(409, { code: "already_exists", message: "exists" });
        snap.entities.push({ id: p.id as string, type: p.type as string, title: p.title as string, content: p.content, properties: p.properties as Record<string, unknown>, revision: 1 });
        snap.boardItems.push({ id: `board-${p.id}`, entityId: p.id as string, x: 0, y: 0, revision: 1 });
      } else if (command.type === "entity.update") {
        const entity = snap.entities.find((entry) => entry.id === p.id)!;
        if (command.expectedRevisions[entity.id] !== entity.revision) throw new OrafoApiError(409, { code: "revision_conflict", message: "conflict" });
        Object.assign(entity, { content: p.content, title: p.title, revision: entity.revision + 1 });
      } else if (command.type === "board.item.delete") snap.boardItems = snap.boardItems.filter((item) => item.id !== p.id);
      return {} as never;
    }
    if (method === "POST" && path === "/runtime/runs") {
      // The run UUID and frozen body are already persisted before dispatch.
      const sent = body as { id: string; goal: string };
      expect(snap.entities.some((entity) => typeof entity.content === "string" && entity.content.includes(sent.id) && entity.content.includes('"state":"submitted"'))).toBe(true);
      const run = originalRun(sent.id, sent.goal); runs.set(run.id, run); return structuredClone(run) as never;
    }
    if (method === "GET" && path.startsWith("/runtime/runs/") && !path.endsWith("/inputs")) {
      const run = runs.get(path.split("/").at(-1)!);
      if (!run) throw new OrafoApiError(404, { code: "not_found", message: "not found" });
      return structuredClone(run) as never;
    }
    if (method === "POST" && path.endsWith("/inputs")) { inputs.push({ ...(body as typeof inputs[number]), runId: path.split("/")[3] }); return {} as never; }
    if (method === "GET" && path.endsWith("/inputs")) return { inputs: structuredClone(inputs) } as never;
    throw new Error(`unexpected ${method} ${path}`);
  });
});

describe("novel text journal never creates a replacement paid request", () => {
  it("persists original UUID before one text-only dispatch and returns raw result without adopting", async () => {
    const body = snap.entities.find((entity) => entity.id === scope.scriptId)!.content;
    const result = await runNovelText(scope, input, signal());
    expect(result.text).toBe('{"events":["来信"]}');
    expect((await loadNovelJobs(scope))[0]).toMatchObject({ key: input.key, runId: result.runId, state: "succeeded", sourceHash: input.sourceHash });
    const submits = request.mock.calls.filter(([method, path]) => method === "POST" && path === "/runtime/runs");
    expect(submits).toHaveLength(1);
    expect(submits[0][2]).toMatchObject({ id: result.runId, targetObjectId: scope.scriptId, modality: "text", text: { thinking: "disabled" }, budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0 } });
    expect(snap.entities.find((entity) => entity.id === scope.scriptId)!.content).toEqual(body);
    await runNovelText(scope, input, signal());
    await resumeNovelText(scope, input.key, signal());
    expect(request.mock.calls.filter(([method, path]) => method === "POST" && path === "/runtime/runs")).toHaveLength(1);
  });
  it("retains an unknown acknowledgement and only reads the original even when it is 404", async () => {
    const implementation = request.getMockImplementation()!;
    request.mockImplementation(async (method, path, body, ...rest) => {
      if (method === "POST" && path === "/runtime/runs") throw new OrafoApiError(0, { code: "network", message: "lost" });
      return implementation(method, path, body, ...rest);
    });
    await expect(runNovelText(scope, input, signal())).rejects.toMatchObject({ code: "submit_unconfirmed" });
    expect((await loadNovelJobs(scope))[0].state).toBe("unknown");
    await expect(runNovelText(scope, input, signal())).rejects.toMatchObject({ code: "run_not_visible" });
    await expect(resumeNovelText(scope, input.key, signal())).rejects.toMatchObject({ code: "run_not_visible" });
    expect(request.mock.calls.filter(([method, path]) => method === "POST" && path === "/runtime/runs")).toHaveLength(1);
  });
  it("does not dispatch a reloaded prepared journal or reuse a key with changed input", async () => {
    const now = new Date().toISOString();
    const job: NovelTextJob = { version: 1, ...input, runId: crypto.randomUUID(), maxOutputTokens: 12000, actorId: session.user.id, workspaceId: session.workspace.id, state: "prepared", thinkingDisabled: true, createdAt: now, updatedAt: now };
    await saveNovelRecord(scope, "runtime", input.key, job, null);
    await expect(runNovelText(scope, input, signal())).rejects.toMatchObject({ code: "run_not_visible" });
    await expect(runNovelText(scope, { ...input, goal: "改过的要求" }, signal())).rejects.toMatchObject({ code: "job_identity_conflict" });
    expect(request.mock.calls.some(([method, path]) => method === "POST" && path === "/runtime/runs")).toBe(false);
  });
  it("blocks oversized UTF-8 input and an aborted caller before journal or model writes", async () => {
    await expect(runNovelText(scope, { ...input, goal: "中".repeat(11000) }, signal())).rejects.toMatchObject({ code: "input_invalid" });
    const controller = new AbortController(); controller.abort();
    await expect(runNovelText(scope, input, controller.signal)).rejects.toMatchObject({ name: "AbortError" });
    expect(request.mock.calls.some(([method]) => method === "POST")).toBe(false);
  });
  it("rejects an accepted run with a different goal or object", async () => {
    const implementation = request.getMockImplementation()!;
    request.mockImplementation(async (method, path, body, ...rest) => {
      if (method === "POST" && path === "/runtime/runs") return originalRun((body as { id: string }).id, "错误输入") as never;
      return implementation(method, path, body, ...rest);
    });
    await expect(runNovelText(scope, input, signal())).rejects.toMatchObject({ code: "run_mismatch" });
  });
  it("journals cancellation before sending and never repeats an uncertain cancel input", async () => {
    const completed = await runNovelText(scope, input, signal());
    runs.get(completed.runId)!.state = "running";
    await cancelNovelText(scope, input.key);
    const record = (await loadNovelRecords<NovelTextJob>(scope)).find((entry) => entry.kind === "runtime")!;
    expect(record.value.cancelInput?.messageId).toBeTruthy();
    await cancelNovelText(scope, input.key);
    const cancels = request.mock.calls.filter(([method, path]) => method === "POST" && path.endsWith("/inputs"));
    expect(cancels).toHaveLength(1);
    expect(request.mock.calls.some(([method, path]) => method === "GET" && path.endsWith(`/runs/${completed.runId}/inputs`))).toBe(true);
    inputs = [];
    await expect(cancelNovelText(scope, input.key)).rejects.toMatchObject({ code: "cancel_unconfirmed" });
    expect(request.mock.calls.filter(([method, path]) => method === "POST" && path.endsWith("/inputs"))).toHaveLength(1);
  });
});
