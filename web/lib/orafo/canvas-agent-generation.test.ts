import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { canvasAgentActionsFromRun, type CanvasImageGenerationAction } from "./canvas-agent-actions";
import { canvasGenerationJournal, confirmCanvasGeneration, readCanvasGeneration, type CanvasGenerationRun } from "./canvas-agent-generation";
import { OrafoApiError, type Http } from "./http";

const id = (value: number) => `11111111-1111-4111-8111-${String(value).padStart(12, "0")}`;
const scope = { projectId: id(1), branchId: id(2), objectIds: [id(3)] };
const parentRunId = id(4), childRunId = id(5);
const fixture = {
  schemaVersion: 1, id: id(7), kind: "image_generation", parentRunId, toolCallId: "call-image", projectId: scope.projectId,
  branchId: scope.branchId, targetObjectId: scope.objectIds[0], targetRevision: 2, briefRevision: 3,
  state: "awaiting_confirmation", requiresConfirmation: true, written: false, generationStarted: false, referencesConsumed: false,
  prompt: "雨夜的修复室，林岚查看信封。", model: "qwen-image-3.0-pro", size: "1536x864",
  quote: { version: "api-cost-2026-10-19", credits: 25, estimate: false, lines: [{ sku: "image.qwen-pro", model: "qwen-image-3.0-pro", calls: 1, perCall: 25, credits: 25 }] },
  quoteToken: "a".repeat(64), childRunId, modelConfigurationId: "b".repeat(64),
  request: {
    id: childRunId, sessionId: childRunId, projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.objectIds[0],
    goal: "雨夜的修复室，林岚查看信封。", modality: "image", mode: "delegate",
    budget: { maxSteps: 1, maxImages: 1, maxAudio: 0, maxVideos: 0, maxOutputTokens: 4000, maxDurationSeconds: 900 },
    size: "1536x864", imageProvider: "qwen-image-3.0-pro",
  },
};
const action = canvasAgentActionsFromRun({ id: parentRunId, modality: "text", canvasAgent: { schemaVersion: 2, mode: "general" }, scope, canvasActions: [fixture] })[0] as CanvasImageGenerationAction;
const binding = { schemaVersion: 1 as const, parentRunId, proposalId: action.id, quoteToken: action.quoteToken, targetRevision: action.targetRevision, briefRevision: action.briefRevision, modelConfigurationId: action.modelConfigurationId };
const run = (patch: Partial<CanvasGenerationRun> = {}): CanvasGenerationRun => ({ id: childRunId, modality: "image", state: "queued", planRevision: 1, scope, goal: action.prompt, canvasGeneration: binding, createdAt: "2026-10-20T00:00:00Z", updatedAt: "2026-10-20T00:00:00Z", ...patch });
const request = vi.fn<(...args: Parameters<Http["request"]>) => Promise<unknown>>();
const http = { request: request as Http["request"] };
let saved: Map<string, string>;
let storage: Pick<Storage, "getItem" | "setItem">;

beforeEach(() => {
  saved = new Map();
  storage = { getItem: key => saved.get(key) ?? null, setItem: (key, value) => { saved.set(key, value); } };
  vi.stubGlobal("localStorage", storage);
  vi.stubGlobal("navigator", {});
  request.mockReset();
  request.mockResolvedValue(run());
});
afterEach(() => { vi.unstubAllGlobals(); });

describe("confirmCanvasGeneration", () => {
  it("durably records the stable child before the only POST and sends only the four admission fields", async () => {
    request.mockImplementationOnce(async () => {
      expect(canvasGenerationJournal(action)).toMatchObject({ state: "submitting", childRunId });
      return run();
    });
    await expect(confirmCanvasGeneration(action, http)).resolves.toMatchObject({ state: "submitted", runId: childRunId, run: { id: childRunId } });
    expect(request.mock.calls).toEqual([["POST", `/runtime/canvas-agent/runs/${parentRunId}/confirm`, { id: childRunId, projectId: action.projectId, proposalId: action.id, quoteToken: action.quoteToken }]]);
    expect(canvasGenerationJournal(action)).toMatchObject({ state: "submitted", childRunId });
    expect([...saved.keys()][0]).toContain("orafo:private:canvas-generation:v1:");
    expect([...saved.values()].join("")).not.toContain(action.prompt);
    expect([...saved.values()].join("")).not.toContain(action.model);
  });

  it.each(["write denied", "readback mismatch"])("does not dispatch if the journal cannot be durably read back: %s", async failure => {
    if (failure === "write denied") storage.setItem = () => { throw new Error("quota"); };
    else storage.setItem = () => undefined;
    await expect(confirmCanvasGeneration(action, http)).resolves.toMatchObject({ state: "not_sent", runId: childRunId });
    expect(request).not.toHaveBeenCalled();
  });

  it.each([
    [0, "network"], [500, "UPSTREAM_ERROR"], [502, "UPSTREAM_ERROR"], [503, "UPSTREAM_ERROR"],
    [200, "bad_response"], [408, "TIMEOUT"], [409, "CANVAS_GENERATION_OUTCOME_UNKNOWN"],
  ] as const)("retains uncertainty and never repeats an ambiguous HTTP %s/%s confirmation", async (status, code) => {
    request.mockRejectedValueOnce(new OrafoApiError(status, { code, message: "http://private.example/key=secret" }));
    const result = await confirmCanvasGeneration(action, http);
    expect(result).toMatchObject({ state: "unknown", runId: childRunId });
    expect(JSON.stringify(result)).not.toContain("secret");
    expect(canvasGenerationJournal(action)).toMatchObject({ state: "unknown", childRunId });
    expect(request).toHaveBeenCalledOnce();
  });

  it.each([400, 401, 403, 404, 409, 422, 429])("keeps a definite HTTP %s refusal without resending it", async status => {
    request.mockRejectedValueOnce(new OrafoApiError(status, { code: "CONFIRM_REJECTED", message: "private detail" }));
    await expect(confirmCanvasGeneration(action, http)).resolves.toMatchObject({ state: "rejected", runId: childRunId, code: "CONFIRM_REJECTED" });
    await expect(confirmCanvasGeneration(action, http)).resolves.toMatchObject({ state: "rejected", runId: childRunId });
    expect(request).toHaveBeenCalledOnce();
  });

  it.each([
    { id: id(20) }, { modality: "video" },
    { scope: { ...scope, projectId: id(20) } }, { scope: { ...scope, branchId: id(20) } },
    { scope: { ...scope, objectIds: [id(20)] } }, { scope: { ...scope, objectIds: [scope.objectIds[0], id(20)] } },
    { scope: { ...scope, objectIds: { 0: scope.objectIds[0], length: 1 } } },
    { canvasGeneration: undefined },
    { canvasGeneration: { ...binding, schemaVersion: 2 } },
    { canvasGeneration: { ...binding, parentRunId: id(20) } },
    { canvasGeneration: { ...binding, proposalId: id(20) } },
    { canvasGeneration: { ...binding, quoteToken: "c".repeat(64) } },
    { canvasGeneration: { ...binding, targetRevision: 20 } },
    { canvasGeneration: { ...binding, briefRevision: 20 } },
    { canvasGeneration: { ...binding, modelConfigurationId: "c".repeat(64) } },
  ])("keeps a mismatched child scope or generation binding unresolved", async patch => {
    request.mockResolvedValueOnce({ ...run(), ...patch });
    await expect(confirmCanvasGeneration(action, http)).resolves.toMatchObject({ state: "unknown", runId: childRunId, code: "CANVAS_GENERATION_RECEIPT_MISMATCH" });
    expect(request).toHaveBeenCalledOnce();
  });

  it("serializes two confirmations so only the first can dispatch", async () => {
    let resolve!: (value: CanvasGenerationRun) => void;
    request.mockImplementationOnce(() => new Promise<CanvasGenerationRun>(done => { resolve = done; }));
    const first = confirmCanvasGeneration(action, http);
    const second = confirmCanvasGeneration(action, http);
    await vi.waitFor(() => expect(request).toHaveBeenCalledOnce());
    resolve(run());
    await expect(first).resolves.toMatchObject({ state: "submitted" });
    await expect(second).resolves.toMatchObject({ state: "submitted" });
    expect(request.mock.calls.map(([method]) => method)).toEqual(["POST", "GET"]);
    expect(request.mock.calls[1][1]).toBe(`/runtime/runs/${childRunId}`);
  });

  it("refuses a replacement child under the same scoped proposal journal", async () => {
    await confirmCanvasGeneration(action, http);
    const changed = { ...action, childRunId: id(20), request: { ...action.request, id: id(20), sessionId: id(20) } };
    await expect(confirmCanvasGeneration(changed, http)).resolves.toMatchObject({ state: "unknown", runId: id(20) });
    expect(request).toHaveBeenCalledOnce();
  });
});

describe("original canvas generation recovery", () => {
  it("uses only GET after a lost confirmation and preserves the original ID even when GET returns 404", async () => {
    request.mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "lost" }));
    await confirmCanvasGeneration(action, http);
    request.mockRejectedValueOnce(new OrafoApiError(404, { code: "NOT_FOUND", message: "not visible" }));
    await expect(confirmCanvasGeneration(action, http)).resolves.toMatchObject({ state: "unknown", runId: childRunId });
    expect(request.mock.calls.map(([method]) => method)).toEqual(["POST", "GET"]);
    expect(canvasGenerationJournal(action)).toMatchObject({ state: "unknown", childRunId });
  });

  it("reads the original child through a fresh module after reload without dispatching another task", async () => {
    request.mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "lost" }));
    await confirmCanvasGeneration(action, http);
    vi.resetModules();
    const fresh = await import("./canvas-agent-generation");
    expect(fresh.canvasGenerationJournal(action)).toMatchObject({ state: "unknown" });
    await expect(fresh.confirmCanvasGeneration(action, http)).resolves.toMatchObject({ state: "submitted", runId: childRunId });
    expect(request.mock.calls.map(([method]) => method)).toEqual(["POST", "GET"]);
  });

  it("keeps an observed waiting_external child unknown and never turns its status into a retry", async () => {
    request.mockResolvedValueOnce(run({ state: "waiting_external" }));
    await expect(readCanvasGeneration(action, http)).resolves.toMatchObject({ state: "unknown", runId: childRunId });
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${childRunId}`]]);
  });

  it("validates original GET receipts against the same full binding", async () => {
    request.mockResolvedValueOnce(run({ canvasGeneration: { ...binding, proposalId: id(20) } }));
    await expect(readCanvasGeneration(action, http)).resolves.toMatchObject({ state: "unknown", runId: childRunId });
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${childRunId}`]]);
  });

  it("fails closed on a corrupt private journal rather than assuming confirmation was never sent", async () => {
    await confirmCanvasGeneration(action, http);
    saved.set([...saved.keys()][0], "{broken");
    expect(() => canvasGenerationJournal(action)).toThrow("原确认记录暂时无法核对");
    await expect(confirmCanvasGeneration(action, http)).resolves.toMatchObject({ state: "unknown", runId: childRunId });
    expect(request).toHaveBeenCalledOnce();
    await expect(readCanvasGeneration(action, http)).resolves.toMatchObject({ state: "submitted", runId: childRunId });
    expect(request.mock.calls.map(([method]) => method)).toEqual(["POST", "GET"]);
    expect(canvasGenerationJournal(action)).toMatchObject({ state: "submitted", childRunId });
  });
});
