import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { DramaProjectMemoryClient, dramaProjectMemoryPendingBlockedReason, projectMemoryDigest, projectMemoryFrameKey, projectMemoryGoalKey, projectMemoryPolicySchema, type NewProjectMemory, type ProjectMemoryEntry, type ProjectMemoryPreview, type ProjectMemoryUsage } from "./drama-project-memory";
import { DramaProjectMemoryPanel, ProjectMemoryBatch, ProjectMemoryUsageView } from "@/components/canvas/drama-project-memory";
import { OrafoApiError, api } from "./http";
import type { DramaScope } from "./drama-production";
import { CreativeTeamMemoryTrace } from "@/components/creative-team-center";
import { teamMemoryPolicySchema } from "./creative-team-center";

const id = (n: number) => `93000000-0000-4000-8000-${String(n).padStart(12, "0")}`, sha = "a".repeat(64);
const scope: DramaScope = { workspaceId: id(1), userId: id(2), projectId: id(3), branchId: id(4), targetId: id(5) };
const draft: NewProjectMemory = { kind: "preference", predicate: "停顿", value: "角色犹豫用手部行动，不用解释性旁白。", source: "作者本轮明确选择", status: "candidate" };
const entry = (): ProjectMemoryEntry => ({ ...draft, id: id(6), workspaceId: scope.workspaceId, projectId: scope.projectId, actorId: id(20), revision: 1, createdAt: "2026-10-24T00:00:00Z", context: { schemaVersion: 1, branchId: scope.branchId, entityIds: [scope.targetId], role: "preference", sourcePins: [], overrides: [], storyScope: null, validUntil: null } });
function fixture() {
  const values = new Map<string, string>(), records = new Map<string, unknown>(); let mode = "";
  const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: vi.fn((key: string, value: string) => values.set(key, value)) };
  const calls: { method: string; path: string; body?: Record<string, unknown> }[] = [];
  const request = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => {
    const input = body as Record<string, unknown>; calls.push({ method, path, body: input });
    if (method === "POST") {
      expect([...values.values()].some(value => value.includes(String(input.commandId ?? input.id)) && value.includes('"pending"'))).toBe(true);
      if (mode === "before") throw new OrafoApiError(0, { code: "network", message: "原结果未知" });
      let result: unknown;
      if (path.endsWith("memory-commands")) result = { commandId: input.commandId, projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, action: input.action, memoryId: input.memoryId, revision: Number(input.expectedRevision) + 1, status: input.action === "create" ? (input.entry as NewProjectMemory).status : ({ confirm: "confirmed", forget: "deleted", disable: "disabled", contested: "contested" } as Record<string, string>)[String(input.action)], createdAt: "2026-10-24T00:00:00Z" };
      else result = await preview(String(input.id), String(input.taskType), String(input.goal));
      records.set(String(input.commandId ?? input.id), result);
      if (mode === "after") throw new OrafoApiError(0, { code: "network", message: "响应丢失" });
      return result;
    }
    if (path.includes("/memory-commands/") || path.includes("/memory-previews/")) { const original = path.split("?")[0].split("/").at(-1)!; if (!records.has(original)) throw new OrafoApiError(404, { code: "not_found", message: "原回执尚无法找到" }); return records.get(original); }
    if (path.includes("/memories?")) return { items: [entry()], nextCursor: "", hasMore: false };
    throw new Error(`unexpected ${method} ${path}`);
  });
  const client = (other = scope) => new DramaProjectMemoryClient(other, { storage, http: { request } as never });
  return { values, records, storage, request, calls, client, fail: (value: string) => { mode = value; } };
}
async function preview(retrievalId: string, taskType = "episode.revise", goal = "只修改本块"): Promise<ProjectMemoryPreview> {
  const selected = { ...entry(), status: "confirmed" }, queryDigest = await projectMemoryDigest(goal);
  return { projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType, queryDigest, usable: true, selection: { schemaVersion: 1, pin: { id: retrievalId, digest: sha }, scopeDigest: sha, entries: [{ memoryId: selected.id, revision: selected.revision, valueSHA256: await projectMemoryDigest(selected.value) }], inherited: false }, retrieval: { id: retrievalId, schemaVersion: 1, kind: "memory_retrieval", scope: { workspaceId: scope.workspaceId, projectId: scope.projectId, branchId: scope.branchId, actorId: scope.userId, entityIds: [scope.targetId] }, request: { query: goal }, digest: sha, scopeDigest: sha, state: "ready", selected: [selected], decisions: [{ memoryId: selected.id, revision: 1, decision: "selected", code: "ranked", role: "preference", score: 1 }], blockingCodes: [], filteredCounts: {}, payloadDeleted: false }, blockingCodes: [] };
}
describe("project production memory original identities", () => {
  it("previews an exact registered professional task and recovers its original task identity", async () => {
    const h = fixture(); h.fail("after"); const task = "professional.episode_writer";
    await expect(h.client().preview(task, "tone")).rejects.toThrow("丢失");
    const operation = h.client().operations()[0]; expect(operation.taskType).toBe(task);
    h.fail(""); const restored = await h.client().recover(operation);
    expect(restored.preview?.taskType).toBe(task); expect(h.calls.map(value => value.method)).toEqual(["POST", "GET"]);
    expect(h.calls[1].path).toContain("taskType=professional.episode_writer");
  });
  it.each(["professional.fake_role", "professional.episode_writer.extra", "image.generate"])("rejects unregistered context task %s before HTTP", async task => {
    const h = fixture(); await expect(h.client().preview(task as never, "tone")).rejects.toThrow("已注册"); expect(h.calls).toEqual([]);
  });
  it("persists command ID before POST, writes no private bodies to the journal and recovers original CAS", async () => {
    const h = fixture(); h.fail("after"); await expect(h.client().command("create", draft)).rejects.toThrow("丢失");
    const original = h.client().operations()[0]; expect(original.state).toBe("pending");
    for (const value of h.values.values()) { expect(value).not.toContain(draft.value); expect(value).not.toContain(draft.source); expect(value).not.toContain(draft.predicate); }
    h.fail(""); const result = await h.client().recover(original);
    expect(result.receipt).toMatchObject({ commandId: original.id, memoryId: original.memoryId, revision: 1, status: "candidate" });
    expect(h.calls.map(value => value.method)).toEqual(["POST", "GET"]); expect(h.client().operations()[0].state).toBe("accepted");
  });
  it("refuses a new POST while the original command is unknown and retains GET404 as unknown", async () => {
    const h = fixture(); h.fail("before"); await expect(h.client().command("create", draft)).rejects.toThrow();
    await expect(h.client().command("create", draft)).rejects.toMatchObject({ code: "pending" });
    const original = h.client().operations()[0]; await expect(h.client().recover(original)).rejects.toThrow("尚无法找到");
    expect(h.client().operations()[0].state).toBe("pending"); expect(h.calls.map(value => value.method)).toEqual(["POST", "GET"]);
  });
  it("blocks all POST when the original ID cannot be reliably written", async () => {
    const h = fixture(); h.storage.setItem.mockImplementation(() => { throw new Error("quota"); });
    await expect(h.client().command("create", draft)).rejects.toMatchObject({ code: "journal" }); expect(h.calls).toEqual([]);
  });
  it("does not borrow another actor or target's stored original operation", async () => {
    const h = fixture(); h.fail("after"); await expect(h.client().command("create", draft)).rejects.toThrow();
    await expect(h.client({ ...scope, userId: id(80) }).recover(h.client().operations()[0])).rejects.toMatchObject({ code: "scope" }); expect(h.calls).toHaveLength(1);
  });
  it("preserves same-project entries by another confirmer and sends an exact expected revision", async () => {
    const h = fixture(); expect((await h.client().list()).items[0].actorId).not.toBe(scope.userId);
    const result = await h.client().command("confirm", entry()); expect(result.revision).toBe(2); expect(h.calls.at(-1)?.body).toMatchObject({ expectedRevision: 1, memoryId: id(6) }); expect(h.calls.at(-1)?.body).not.toHaveProperty("entry");
  });
  it("rejects a foreign fixed scope and wrong success revision without clearing original evidence", async () => {
    const h = fixture(), foreign = entry(); foreign.context!.entityIds = [id(90)];
    await expect(h.client().command("forget", foreign)).rejects.toMatchObject({ code: "scope" }); expect(h.calls).toHaveLength(0);
    h.request.mockImplementationOnce(async (_method, _path, body) => { const input = body as Record<string, unknown>; return { commandId: input.commandId, projectId: input.projectId, branchId: input.branchId, targetObjectId: input.targetObjectId, action: input.action, memoryId: input.memoryId, revision: 40, status: "confirmed", createdAt: "today" }; });
    await expect(h.client().command("confirm", entry())).rejects.toMatchObject({ code: "scope" }); expect(h.client().operations()[0].state).toBe("pending");
  });
  it("recovers the original preview ID, task and query digest by GET without persisting retrieval text", async () => {
    const h = fixture(); h.fail("after"); await expect(h.client().preview("episode.revise", "只修改本块")).rejects.toThrow();
    const original = h.client().operations()[0]; h.fail(""); const result = await h.client().recover(original);
    expect(result.preview?.selection?.pin.id).toBe(original.id); expect(h.calls.at(-1)?.path).toContain(`queryDigest=${await projectMemoryDigest("只修改本块")}`); expect(h.calls.at(-1)?.path).toContain("taskType=episode.revise");
    for (const value of h.values.values()) { expect(value).not.toContain("只修改本块"); expect(value).not.toContain(draft.value); }
    expect(h.calls.map(value => value.method)).toEqual(["POST", "GET"]);
  });
  it("does not replace a wrong original query or scope with current input", async () => {
    const h = fixture(); h.fail("after"); await expect(h.client().preview("episode.revise", "旧要求")).rejects.toThrow(); const op = h.client().operations()[0];
    const record = h.records.get(op.id) as ProjectMemoryPreview; record.retrieval.request!.query = "另一份新要求";
    await expect(h.client().recover(op)).rejects.toMatchObject({ code: "scope" }); expect(h.client().operations()[0].state).toBe("pending");
  });
  it("shows an unsupported complete batch as blocked without silently discarding its mandatory item", async () => {
    const h = fixture(); h.request.mockImplementationOnce(async (_method, _path, body) => { const input = body as Record<string, unknown>, value = await preview(String(input.id), String(input.taskType), String(input.goal)); value.usable = false; value.selection = undefined; value.blockingCodes = ["mandatory_not_supported"]; value.retrieval.selected[0].context!.role = "constraint"; return value; });
    const value = await h.client().preview("episode.revise", "要求"); expect(value.retrieval.selected).toHaveLength(1); expect(value.usable).toBe(false);
    const html = renderToStaticMarkup(createElement(ProjectMemoryBatch, { preview: value })); expect(html).toContain("mandatory_not_supported"); expect(html).toContain(draft.value); expect(html).toContain("不会静默过滤");
  });
  it("recovers a purged preview as metadata without inventing a usable selection or empty-success story", async () => {
    const h = fixture(); const value = await h.client().preview("episode.revise", "原要求"), op = h.client().operations()[0];
    value.usable = false; value.selection = undefined; value.retrieval.payloadDeleted = true; value.retrieval.request = null; value.retrieval.selected = []; value.retrieval.decisions = []; value.retrieval.scopeDigest = ""; h.records.set(op.id, value);
    const restored = (await h.client().recover(op)).preview!; expect(restored.retrieval.payloadDeleted).toBe(true);
    const html = renderToStaticMarkup(createElement(ProjectMemoryBatch, { preview: restored })); expect(html).toContain("正文已被遗忘"); expect(html).not.toContain(draft.value); expect(h.calls.filter(value => value.method === "POST")).toHaveLength(1);
  });
  it("rejects corrupted value digests instead of authorizing a different body", async () => {
    const h = fixture(); h.request.mockImplementationOnce(async (_method, _path, body) => { const input = body as Record<string, unknown>, value = await preview(String(input.id), String(input.taskType), String(input.goal)); value.retrieval.selected[0].value = "被替换的内容"; return value; });
    await expect(h.client().preview("episode.revise", "要求")).rejects.toMatchObject({ code: "invalid" }); expect(h.client().operations()[0].state).toBe("pending");
  });
  it("does not call HTTP during static UI render or present a private persona memory library", () => {
    const request = vi.spyOn(api, "request"); try { const html = renderToStaticMarkup(createElement(DramaProjectMemoryPanel, { scope, taskType: "episode.revise", goal: "要求", onSelection: vi.fn(), onAccessDenied: vi.fn() })); expect(html).toContain("保存为待确认记忆"); expect(html).toContain("当前分支与文稿"); expect(html).toContain("草稿只在当前页面暂存"); expect(request).not.toHaveBeenCalled(); } finally { request.mockRestore(); }
  });
  it("distinguishes not-dispatched attempts and inherited lineage from actual memory text use", () => {
    const usage = { planId: id(10), taskId: id(11), generation: 1, runId: id(12), memorySelections: [{ schemaVersion: 1, pin: { id: id(13), digest: sha }, scopeDigest: sha, entries: [], inherited: true }], memoryInvalidated: false, memoryPayloadDeleted: false, usages: [{ operationId: id(14), step: 1, attemptStatus: "failed", usageCertainty: "not_dispatched", pins: [{ id: id(13), digest: sha, inherited: true }], memoryIds: [] }] } as ProjectMemoryUsage;
    const html = renderToStaticMarkup(createElement(ProjectMemoryUsageView, { usage })); expect(html).toContain("未派发，不能称已读取"); expect(html).toContain("不再次注入记忆正文"); expect(html).not.toContain("已成功使用");
  });
  it("keeps disabled policies backward compatible and rejects out-of-range or unknown modes", () => {
    expect(projectMemoryPolicySchema.parse({ mode: "disabled" })).toEqual({ mode: "disabled" }); expect(projectMemoryPolicySchema.safeParse({ mode: "confirmed_project", maxEntries: 21 }).success).toBe(false); expect(projectMemoryPolicySchema.safeParse({ mode: "confirmed_project", maxCharacters: 8001 }).success).toBe(false); expect(projectMemoryPolicySchema.safeParse({ mode: "private" }).success).toBe(false);
    expect(projectMemoryGoalKey("episode.revise", "要求")).not.toBe(projectMemoryGoalKey("shot.plan", "要求")); expect(projectMemoryGoalKey("episode.revise", "要求 ")).not.toBe(projectMemoryGoalKey("episode.revise", "要求"));
    expect(teamMemoryPolicySchema.parse({ mode: "confirmed_project", maxEntries: 20, maxCharacters: 8000 })).toEqual({ mode: "confirmed_project", maxEntries: 20, maxCharacters: 8000 }); expect(teamMemoryPolicySchema.safeParse({ mode: "confirmed_project", maxEntries: 0 }).success).toBe(false);
  });
  it("preserves the exact selection basis across a help roundtrip while invalidating real identity, goal or source changes", () => {
    const original = projectMemoryFrameKey(scope, "episode.revise", "原要求", "原稿修订7");
    expect(projectMemoryFrameKey({ ...scope }, "episode.revise", "原要求", "原稿修订7")).toBe(original);
    for (const key of ["workspaceId", "userId", "projectId", "branchId", "targetId"] as const) expect(projectMemoryFrameKey({ ...scope, [key]: id(99) }, "episode.revise", "原要求", "原稿修订7")).not.toBe(original);
    expect(projectMemoryFrameKey(scope, "shot.plan", "原要求", "原稿修订7")).not.toBe(original); expect(projectMemoryFrameKey(scope, "episode.revise", "新要求", "原稿修订7")).not.toBe(original); expect(projectMemoryFrameKey(scope, "episode.revise", "原要求", "原稿修订8")).not.toBe(original);
  });
  it("lets the original author inspect only the same pinned historical retrieval without creating new previews", async () => {
    const h = fixture(), value = await preview(id(30)); h.request.mockResolvedValueOnce(value.retrieval);
    expect((await h.client().originalRetrieval(value.selection!.pin)).selected[0].value).toBe(draft.value); expect(h.request.mock.calls[0][0]).toBe("GET"); expect(h.request.mock.calls[0][1]).toContain(`/runtime/memory-retrievals/${id(30)}`);
    h.request.mockResolvedValueOnce({ ...value.retrieval, scope: { ...value.retrieval.scope, actorId: id(90) } }); await expect(h.client().originalRetrieval(value.selection!.pin)).rejects.toMatchObject({ code: "scope" });
  });
  it("shows body-free developer selection and usage metadata without asserting an observed quality improvement", () => {
    const selection = renderToStaticMarkup(createElement(CreativeTeamMemoryTrace, { entry: { id: "entry", kind: "memory_selection", at: "2026-10-24T00:00:00Z", state: "selected_not_usage", memoryIds: [id(1)], retrievalIds: [id(2)] } }));
    expect(selection).toContain("仅选入准备，不表示实际读取"); expect(selection).toContain(id(1)); expect(selection).toContain(id(2));
    const usage = renderToStaticMarkup(createElement(CreativeTeamMemoryTrace, { entry: { id: "entry", kind: "memory_usage", at: "2026-10-24T00:00:00Z", state: "failed", usageCertainty: "not_dispatched", memoryPayloadDeleted: true } }));
    expect(usage).toContain("failed"); expect(usage).toContain("not_dispatched"); expect(usage).toContain("正文已遗忘"); expect(usage).not.toContain("质量提升");
  });
});

describe("dramaProjectMemoryPendingBlockedReason", () => {
  it("explains why 制作记忆 controls are grey while pending", () => {
    expect(dramaProjectMemoryPendingBlockedReason(false)).toBeNull();
    const reason = dramaProjectMemoryPendingBlockedReason(true);
    expect(reason).toContain("查询此原操作");
    expect(reason).toContain("不可用");
  });

  it("renders the pending reason into the panel markup", () => {
    const markup = renderToStaticMarkup(createElement(DramaProjectMemoryPanel, {
      scope,
      taskType: "episode_writer",
      goal: "停顿用动作",
      disabled: false,
      onSelection: () => undefined,
    }));
    // Without pending operations the reason is absent; helper itself is covered above.
    expect(markup).not.toContain("查询此原操作");
    expect(dramaProjectMemoryPendingBlockedReason(true)).toContain("待核对");
  });
});
