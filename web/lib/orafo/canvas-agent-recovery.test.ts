import { afterEach, describe, expect, it, vi } from "vitest";
import { canvasAgentActionsFromRun, type CanvasImageGenerationAction } from "./canvas-agent-actions";
import { readCanvasGeneration, type CanvasGenerationResult, type CanvasGenerationRun } from "./canvas-agent-generation";
import { mergeCanvasTaskHistory, recoverCanvasGenerationReceipt, recoverCanvasNodeHistory, sameCanvasRecoveryStamp } from "./canvas-agent-recovery";
import { OrafoApiError, type Http } from "./http";
import type { RunRow } from "./runtime";
import type { TextTaskRecord } from "./text-task-history";

const id = (value: number) => `11111111-1111-4111-8111-${String(value).padStart(12, "0")}`;
const scope = { projectId: id(1), branchId: id(2), targetObjectId: id(3) };
const runScope = { projectId: scope.projectId, branchId: scope.branchId, objectIds: [scope.targetObjectId] };
const firstParentId = id(4), childId = id(5), proposalId = id(7);
type ParentRun = RunRow & {
  mode?: string;
  canvasAgent?: { schemaVersion: number; mode: "general" | "screenwriter" | "director"; task?: "original" | "adaptation" };
  canvasActions?: unknown[];
};

const imageFixture = {
  schemaVersion: 1, id: proposalId, kind: "image_generation", parentRunId: firstParentId,
  toolCallId: "original-image-proposal", projectId: scope.projectId, branchId: scope.branchId,
  targetObjectId: scope.targetObjectId, targetRevision: 2, briefRevision: 3,
  state: "awaiting_confirmation", requiresConfirmation: true, written: false,
  generationStarted: false, referencesConsumed: false, prompt: "雨夜的安静街角，路灯映在湿润路面上。",
  model: "qwen-image-3.0-pro", size: "1536x864", childRunId: childId,
  quoteToken: "a".repeat(64), modelConfigurationId: "b".repeat(64),
  quote: { version: "api-cost-2026-10-19", credits: 25, estimate: false,
    lines: [{ sku: "image.qwen-pro", model: "qwen-image-3.0-pro", calls: 1, perCall: 25, credits: 25 }] },
  request: {
    id: childId, sessionId: childId, projectId: scope.projectId, branchId: scope.branchId,
    targetObjectId: scope.targetObjectId, goal: "雨夜的安静街角，路灯映在湿润路面上。",
    modality: "image", mode: "delegate", size: "1536x864", imageProvider: "qwen-image-3.0-pro",
    budget: { maxSteps: 1, maxImages: 1, maxAudio: 0, maxVideos: 0, maxOutputTokens: 4000, maxDurationSeconds: 900 },
  },
};

function parent(patch: Partial<ParentRun> = {}): ParentRun {
  return {
    id: firstParentId, state: "succeeded", planRevision: 1, modality: "text", mode: "discuss",
    goal: "只读核对这个节点的原任务和候选，不生成、不修改、不采用。",
    scope: runScope, canvasAgent: { schemaVersion: 2, mode: "general" },
    targetSnapshot: { schemaVersion: 1, entityId: scope.targetObjectId, revision: 2 },
    canvasActions: [], result: { text: JSON.stringify({ reply: "原任务已核对。", proposal: null, issues: [] }) },
    createdAt: "2026-10-20T10:00:00Z", updatedAt: "2026-10-20T10:01:00Z", ...patch,
  };
}

const imageParent = () => parent({ canvasActions: [structuredClone(imageFixture)] });
const imageAction = canvasAgentActionsFromRun(imageParent())[0] as CanvasImageGenerationAction;
const generationBinding = {
  schemaVersion: 1 as const, parentRunId: firstParentId, proposalId,
  quoteToken: imageAction.quoteToken, targetRevision: imageAction.targetRevision,
  briefRevision: imageAction.briefRevision, modelConfigurationId: imageAction.modelConfigurationId,
};
const child = (patch: Partial<CanvasGenerationRun> = {}): CanvasGenerationRun => ({
  id: childId, state: "succeeded", modality: "image", planRevision: 1, scope: runScope,
  goal: imageAction.prompt, canvasGeneration: generationBinding,
  createdAt: "2026-10-20T10:01:00Z", updatedAt: "2026-10-20T10:02:00Z", ...patch,
});

function dependencies(listed: ParentRun[], originals: ParentRun[] = listed) {
  const byId = new Map(originals.map(run => [run.id, run]));
  return {
    listRuns: vi.fn(async () => listed),
    getRun: vi.fn(async (runId: string) => {
      const run = byId.get(runId);
      if (!run) throw new OrafoApiError(404, { code: "NOT_FOUND", message: "not visible" });
      return run;
    }),
    readGeneration: vi.fn(async (action: CanvasImageGenerationAction): Promise<CanvasGenerationResult> => ({ state: "submitted", runId: action.childRunId, run: child() })),
  };
}

afterEach(() => { vi.unstubAllGlobals(); });

describe("server-derived Canvas node history", () => {
  it("recovers an old generation card alongside newer read-only and failed parents on a fresh origin", async () => {
    const old = imageParent();
    const failed = parent({ id: id(8), state: "failed", reason: "CANVAS_AGENT_REPLY_INVALID", createdAt: "2026-10-20T11:00:00Z" });
    const newer = parent({ id: id(9), createdAt: "2026-10-21T10:00:00Z", goal: "再次只读检查同一候选。" });
    const deps = dependencies([newer, failed, old]);
    const result = await recoverCanvasNodeHistory(scope, deps);
    expect(result.records.map(record => record.runId)).toEqual(expect.arrayContaining([firstParentId, failed.id, newer.id]));
    expect(result.records).toHaveLength(3);
    expect(result.records.find(record => record.runId === failed.id)).toMatchObject({ state: "failed", recoveredFromServer: true, kind: "node", instruction: failed.goal });
    expect(result.records.every(record => record.sourceHash === undefined && record.recoveredFromServer === true)).toBe(true);
    expect(result.actions).toEqual([imageAction]);
    expect(result.receipts).toMatchObject({ [proposalId]: { state: "submitted", runId: childId } });
    expect(deps.getRun.mock.calls.map(([runId]) => runId)).toEqual(expect.arrayContaining([firstParentId, failed.id, newer.id]));
    expect(deps.readGeneration).toHaveBeenCalledExactlyOnceWith(imageAction);
  });

  it("does not depend on the browser task index or write project/session data", async () => {
    const getItem = vi.fn(() => { throw new Error("no browser storage"); });
    const setItem = vi.fn(() => { throw new Error("storage unavailable"); });
    vi.stubGlobal("localStorage", { getItem, setItem });
    const deps = dependencies([parent()]);
    const result = await recoverCanvasNodeHistory(scope, deps);
    expect(result.records).toHaveLength(1);
    expect(getItem).not.toHaveBeenCalled();
    expect(setItem).not.toHaveBeenCalled();
    expect(deps.readGeneration).not.toHaveBeenCalled();
  });

  it.each([
    ["another project", { scope: { ...runScope, projectId: id(20) } }],
    ["another branch", { scope: { ...runScope, branchId: id(20) } }],
    ["another target", { scope: { ...runScope, objectIds: [id(20)] } }],
    ["multiple targets", { scope: { ...runScope, objectIds: [scope.targetObjectId, id(20)] } }],
    ["ordinary text Run", { canvasAgent: undefined }],
    ["ordinary image Run", { modality: "image" }],
    ["non-discussion Run", { mode: "delegate" }],
    ["unknown Canvas version", { canvasAgent: { schemaVersion: 3, mode: "general" } }],
  ] as const)("excludes %s before reading any parent detail", async (_label, patch) => {
    const deps = dependencies([parent(patch as Partial<ParentRun>)]);
    const result = await recoverCanvasNodeHistory(scope, deps);
    expect(result.records).toEqual([]);
    expect(result.actions).toEqual([]);
    expect(deps.getRun).not.toHaveBeenCalled();
    expect(deps.readGeneration).not.toHaveBeenCalled();
  });

  it("does not grant a generation action from a list-row payload", async () => {
    const deps = dependencies([imageParent()], [parent({ canvasActions: [] })]);
    const result = await recoverCanvasNodeHistory(scope, deps);
    expect(deps.getRun).toHaveBeenCalledExactlyOnceWith(firstParentId);
    expect(result.actions).toEqual([]);
    expect(result.receipts).toEqual({});
    expect(deps.readGeneration).not.toHaveBeenCalled();
  });

  it.each([
    ["Run identity", { id: id(20) }],
    ["project", { scope: { ...runScope, projectId: id(20) } }],
    ["branch", { scope: { ...runScope, branchId: id(20) } }],
    ["target", { scope: { ...runScope, objectIds: [id(20)] } }],
    ["Canvas version", { canvasAgent: { schemaVersion: 1, mode: "general" } }],
    ["creative mode", { canvasAgent: { schemaVersion: 2, mode: "director" } }],
  ] as const)("fails closed when the parent GET changes its %s", async (_label, patch) => {
    const deps = dependencies([imageParent()], [parent({ ...patch, canvasActions: [structuredClone(imageFixture)] } as Partial<ParentRun>)]);
    await expect(recoverCanvasNodeHistory(scope, deps)).rejects.toThrow();
    expect(deps.readGeneration).not.toHaveBeenCalled();
  });

  it.each([401, 404, 503])("rejects the whole discovery when one parent GET returns HTTP %s", async status => {
    const newer = parent({ id: id(8), createdAt: "2026-10-21T10:00:00Z" });
    const deps = dependencies([newer, parent()]);
    deps.getRun.mockImplementation(async runId => {
      if (runId === firstParentId) throw new OrafoApiError(status, { code: "PARENT_UNAVAILABLE", message: "private detail" });
      return newer;
    });
    await expect(recoverCanvasNodeHistory(scope, deps)).rejects.toThrow();
    expect(deps.getRun).toHaveBeenCalledWith(firstParentId);
    expect(deps.readGeneration).not.toHaveBeenCalled();
  });

  it("keeps V1 history readable without consuming V2 actions attached to it", async () => {
    const old = parent({ canvasAgent: { schemaVersion: 1, mode: "general" }, canvasActions: [structuredClone(imageFixture)] });
    const deps = dependencies([old]);
    const result = await recoverCanvasNodeHistory(scope, deps);
    expect(result.records).toHaveLength(1);
    expect(result.records[0]).toMatchObject({ runId: firstParentId, recoveredFromServer: true });
    expect(result.actions).toEqual([]);
    expect(deps.readGeneration).not.toHaveBeenCalled();
  });

  it("propagates an incomplete list rather than presenting partial discovery as complete", async () => {
    const deps = dependencies([imageParent()]);
    deps.listRuns.mockRejectedValueOnce(new Error("cursor did not advance"));
    await expect(recoverCanvasNodeHistory(scope, deps)).rejects.toThrow();
    expect(deps.getRun).not.toHaveBeenCalled();
    expect(deps.readGeneration).not.toHaveBeenCalled();
  });

  it.each([401, 404, 503])("keeps child HTTP %s unresolved at its original identity", async status => {
    const deps = dependencies([imageParent()]);
    deps.readGeneration.mockRejectedValueOnce(new OrafoApiError(status, { code: "NOT_VISIBLE", message: "private endpoint secret" }));
    const result = await recoverCanvasNodeHistory(scope, deps);
    expect(result.actions).toEqual([imageAction]);
    expect(result.receipts).toMatchObject({ [proposalId]: { state: "unknown", runId: childId } });
    expect(JSON.stringify(result)).not.toContain("private endpoint secret");
  });

  it("does not trust an injected child recovery result with a replacement Run ID", async () => {
    const deps = dependencies([imageParent()]);
    deps.readGeneration.mockResolvedValueOnce({ state: "submitted", runId: id(20), run: child({ id: id(20) }) });
    const result = await recoverCanvasNodeHistory(scope, deps);
    expect(result.receipts).toMatchObject({ [proposalId]: { state: "unknown", runId: childId } });
  });
});

describe("fixed-child receipt verification during server recovery", () => {
  it.each([
    ["success", {}],
    ["child identity", { id: id(20) }],
    ["project", { scope: { ...runScope, projectId: id(20) } }],
    ["branch", { scope: { ...runScope, branchId: id(20) } }],
    ["target", { scope: { ...runScope, objectIds: [id(20)] } }],
    ["parent", { canvasGeneration: { ...generationBinding, parentRunId: id(20) } }],
    ["proposal", { canvasGeneration: { ...generationBinding, proposalId: id(20) } }],
    ["quote", { canvasGeneration: { ...generationBinding, quoteToken: "c".repeat(64) } }],
    ["target revision", { canvasGeneration: { ...generationBinding, targetRevision: 9 } }],
    ["brief revision", { canvasGeneration: { ...generationBinding, briefRevision: 9 } }],
    ["model configuration", { canvasGeneration: { ...generationBinding, modelConfigurationId: "c".repeat(64) } }],
  ] as const)("uses only GET and checks %s without browser confirmation history", async (label, patch) => {
    vi.stubGlobal("localStorage", { getItem: () => { throw new Error("no local history"); }, setItem: () => { throw new Error("no local history"); } });
    vi.stubGlobal("navigator", {});
    const request = vi.fn<(...args: Parameters<Http["request"]>) => Promise<unknown>>().mockResolvedValue(child(patch as Partial<CanvasGenerationRun>));
    const deps = dependencies([imageParent()]);
    deps.readGeneration.mockImplementation(action => readCanvasGeneration(action, { request: request as Http["request"] }));
    const result = await recoverCanvasNodeHistory(scope, deps);
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${childId}`]]);
    expect(result.receipts).toMatchObject({ [proposalId]: { state: label === "success" ? "submitted" : "unknown", runId: childId } });
  });
});

describe("merging server history without manufacturing old adoption authority", () => {
  const recovered = () => ({
    runId: firstParentId, projectId: scope.projectId, cardId: scope.targetObjectId, kind: "node" as const,
    instruction: parent().goal, mode: "general" as const, createdAt: Date.parse(parent().createdAt),
    state: "succeeded", recoveredFromServer: true as const, serverUpdatedAt: 100,
  });
  const originalLocal = (): TextTaskRecord => ({
    runId: firstParentId, projectId: scope.projectId, cardId: scope.targetObjectId, kind: "node",
    instruction: parent().goal, mode: "general", sourceHash: "d".repeat(64),
    createdAt: Date.parse(parent().createdAt), state: "queued",
  });

  it("leaves new-origin records without an adoption fingerprint", () => {
    const result = mergeCanvasTaskHistory([], [recovered()]);
    expect(result).toHaveLength(1);
    expect(result[0]).toMatchObject({ state: "succeeded", recoveredFromServer: true });
    expect(result[0].sourceHash).toBeUndefined();
  });

  it("uses server state while retaining a matching original browser fingerprint", () => {
    const result = mergeCanvasTaskHistory([originalLocal()], [recovered()]);
    expect(result).toHaveLength(1);
    expect(result[0]).toMatchObject({ state: "succeeded", instruction: recovered().instruction, sourceHash: "d".repeat(64) });
  });

  it.each([
    ["project", { projectId: id(20) }], ["target", { cardId: id(20) }],
    ["kind", { kind: "script" }], ["mode", { mode: "director" }],
    ["original instruction", { instruction: "旧的不同改稿指令" }], ["invalid hash", { sourceHash: "invalid" }],
  ] as const)("does not preserve a local adoption fingerprint with a different %s", (_label, patch) => {
    const result = mergeCanvasTaskHistory([{ ...originalLocal(), ...patch } as ReturnType<typeof originalLocal>], [recovered()]);
    const restored = result.find(record => record.runId === firstParentId && record.projectId === scope.projectId && record.cardId === scope.targetObjectId);
    expect(restored).toMatchObject({ state: "succeeded", instruction: recovered().instruction, recoveredFromServer: true });
    expect(restored?.sourceHash).toBeUndefined();
  });

  it("never turns an original failed server Run into cached success", () => {
    const result = mergeCanvasTaskHistory([{ ...originalLocal(), state: "succeeded", reply: "缓存中的成功" }], [{ ...recovered(), state: "failed" }]);
    expect(result.find(record => record.runId === firstParentId)).toMatchObject({ state: "failed" });
  });

  it("advances an old server running row with a newer verified GET observation", () => {
    const observation = { runId: firstParentId, projectId: scope.projectId, cardId: scope.targetObjectId,
      state: "succeeded", serverUpdatedAt: 200, reply: "后来GET核实的成功回复" };
    const result = mergeCanvasTaskHistory([], [{ ...recovered(), state: "running" }], [observation]);
    expect(result[0]).toMatchObject({ state: "succeeded", reply: observation.reply, serverUpdatedAt: 200, recoveredFromServer: true });
    expect(result[0].sourceHash).toBeUndefined();
  });

  it("does not let an unverified local cached success override a server running row", () => {
    const result = mergeCanvasTaskHistory([{ ...originalLocal(), state: "succeeded", reply: "本机缓存中的成功" }], [{ ...recovered(), state: "running" }], []);
    expect(result[0]).toMatchObject({ state: "running" });
    expect(result[0].reply).not.toBe("本机缓存中的成功");
  });

  it("lets a newer server failed row correct an older verified successful observation", () => {
    const observation = { runId: firstParentId, projectId: scope.projectId, cardId: scope.targetObjectId,
      state: "succeeded", serverUpdatedAt: 200, reply: "旧GET中的成功" };
    const result = mergeCanvasTaskHistory([], [{ ...recovered(), state: "failed", serverUpdatedAt: 300 }], [observation]);
    expect(result[0]).toMatchObject({ state: "failed", serverUpdatedAt: 300 });
    expect(result[0].reply).not.toBe(observation.reply);
  });

  it.each([{ projectId: id(20) }, { cardId: id(20) }, { runId: id(20) }])("ignores a newer GET observation for another identity", patch => {
    const observation = { runId: firstParentId, projectId: scope.projectId, cardId: scope.targetObjectId,
      state: "succeeded", serverUpdatedAt: 200, reply: "其他身份", ...patch };
    const result = mergeCanvasTaskHistory([], [{ ...recovered(), state: "running" }], [observation]);
    expect(result[0]).toMatchObject({ state: "running", serverUpdatedAt: 100 });
  });
});

describe("recovery epoch and target races", () => {
  const stamp = () => ({ ...scope, epoch: 1 });

  it("only accepts the same project, branch, target and recovery epoch", () => {
    const expected = stamp();
    expect(sameCanvasRecoveryStamp(expected, { ...expected })).toBe(true);
    for (const patch of [{ projectId: id(20) }, { branchId: id(20) }, { targetObjectId: id(20) }, { epoch: 2 }, { branchId: undefined }]) {
      expect(sameCanvasRecoveryStamp(expected, { ...expected, ...patch })).toBe(false);
    }
  });

  it("does not issue even a GET when the recovery guard is already stale", async () => {
    const readGeneration = vi.fn(async (): Promise<CanvasGenerationResult> => ({ state: "submitted", runId: childId, run: child() }));
    await expect(recoverCanvasGenerationReceipt(imageAction, readGeneration, () => false)).resolves.toBeNull();
    expect(readGeneration).not.toHaveBeenCalled();
  });

  it.each([
    ["epoch", { epoch: 2 }], ["project", { projectId: id(20) }],
    ["target", { targetObjectId: id(20) }], ["branch", { branchId: id(20) }],
  ] as const)("drops a child GET receipt if the %s changes while it is in flight", async (_label, patch) => {
    const expected = stamp();
    let actual = stamp();
    let complete!: (result: CanvasGenerationResult) => void;
    const readGeneration = vi.fn(() => new Promise<CanvasGenerationResult>(resolve => { complete = resolve; }));
    const pending = recoverCanvasGenerationReceipt(imageAction, readGeneration, () => sameCanvasRecoveryStamp(expected, actual));
    await vi.waitFor(() => expect(readGeneration).toHaveBeenCalledOnce());
    actual = { ...actual, ...patch };
    complete({ state: "submitted", runId: childId, run: child() });
    await expect(pending).resolves.toBeNull();
  });
});
