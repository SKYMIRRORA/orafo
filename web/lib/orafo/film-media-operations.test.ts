import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ids } from "./fixtures";
import { api, OrafoApiError } from "./http";
import { continueAnchorMediaRetrieval, continueUnsentMediaRun, inspectAnchorOperation, listAnchorOperations, prepareAnchorOperation, settleAnchorOperation, type AnchorContext, type AnchorOperation } from "./workspace-anchors";

vi.mock("./http", async original => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn(), requestBlob: vi.fn() } }));
const ctx: AnchorContext = { session: { role: "owner", csrfToken: "test", user: { id: ids.char1, name: "测试", role: "owner" }, workspace: { id: ids.char2, name: "测试", role: "owner" } }, projectId: ids.project, branchId: ids.branch };
const request = vi.mocked(api.request);
function media(modality = "video", id = ids.run) {
  return prepareAnchorOperation(ctx, { id, targetId: ids.shot3, type: "film.production", kind: "media-run", request: { id, modality, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.shot3, goal: "第三镜走慢些" } });
}
function receipt(operation: AnchorOperation, patch: Record<string, unknown> = {}) {
  return { id: operation.id, modality: operation.request.modality, state: "succeeded", scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.shot3] }, ...patch };
}
beforeEach(() => {
  const values = new Map<string, string>();
  vi.stubGlobal("localStorage", { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => values.set(key, value) });
  request.mockReset();
});
afterEach(() => vi.unstubAllGlobals());

function pendingReceipt(operation: AnchorOperation, patch: Record<string, unknown> = {}) {
  return receipt(operation, { state: "waiting_input", step: 1, planRevision: 1, reason: "PROVIDER_RETRIEVAL_PENDING: original receipt retained", ...patch });
}
function acceptedAttempt(operation: AnchorOperation) {
  return { operationId: `${operation.id}-step-0001`, runId: operation.id, step: 1, status: "accepted_pending", request: { operationId: `${operation.id}-step-0001`, modality: operation.request.modality }, result: { providerJob: { id: "original-ticket", kind: operation.request.modality === "speech" ? "dashscope-tts" : "minimax-video-v2" } }, error: { code: "PROVIDER_RETRIEVAL_PENDING", certainty: "accepted_pending" } };
}

describe("explicit retrieval of an accepted original provider receipt", () => {
  it.each(["video", "speech"])("continues only the original %s receipt with a pre-persisted input id", async modality => {
    const operation = media(modality);
    request.mockResolvedValueOnce(pendingReceipt(operation)).mockResolvedValueOnce({ attempts: [acceptedAttempt(operation)] }).mockImplementationOnce(async (method, path, body) => {
      const input = body as { messageId: string; expectedPlanRevision: number };
      expect(listAnchorOperations(ctx)[0].retrieval).toMatchObject({ messageId: input.messageId, state: "submitting" });
      expect(method).toBe("POST"); expect(path).toBe(`/runtime/runs/${operation.id}/inputs`);
      return { ...input, runId: operation.id, kind: "resume", receipt: "received" };
    });
    expect(await continueAnchorMediaRetrieval(ctx, operation)).toContain("没有新建生成运行");
    expect(request.mock.calls.map(call => call[1])).toEqual([`/runtime/runs/${operation.id}`, `/runtime/runs/${operation.id}/attempts`, `/runtime/runs/${operation.id}/inputs`]);
    expect(listAnchorOperations(ctx)[0].retrieval?.state).toBe("accepted");
    expect(request.mock.calls.some(call => call[0] === "POST" && call[1] === "/runtime/runs")).toBe(false);
  });

  it.each([
    { state: "waiting_input", reason: "missing facts" },
    { state: "waiting_external" }, { state: "paused" },
    { scope: { projectId: ids.project, branchId: ids.char1, objectIds: [ids.shot3] } },
    { modality: "speech" }, { planRevision: 0 },
  ])("does not turn arbitrary waiting or foreign runs into retries: $state $reason", async patch => {
    const operation = media(); request.mockResolvedValueOnce(pendingReceipt(operation, patch));
    await expect(continueAnchorMediaRetrieval(ctx, operation)).rejects.toThrow();
    expect(request.mock.calls.every(call => call[0] === "GET")).toBe(true);
    expect(listAnchorOperations(ctx)[0].retrieval).toBeUndefined();
  });

  it.each(["unknown_outcome", "failed", "wrong-step", "foreign-run", "wrong-operation", "missing-job", "wrong-job-kind", "duplicate-latest"])("rejects an unproven receipt: %s", async variant => {
    const operation = media(); const attempt = acceptedAttempt(operation);
    if (variant === "unknown_outcome" || variant === "failed") attempt.status = variant;
    if (variant === "wrong-step") attempt.step = 2;
    if (variant === "foreign-run") attempt.runId = ids.runNew;
    if (variant === "wrong-operation") attempt.request.operationId = ids.runNew;
    if (variant === "missing-job") attempt.result.providerJob.id = "";
    if (variant === "wrong-job-kind") attempt.result.providerJob.kind = "dashscope-tts";
    request.mockResolvedValueOnce(pendingReceipt(operation)).mockResolvedValueOnce({ attempts: variant === "duplicate-latest" ? [attempt, attempt] : [attempt] });
    await expect(continueAnchorMediaRetrieval(ctx, operation)).rejects.toThrow();
    expect(request.mock.calls.every(call => call[0] === "GET")).toBe(true);
  });

  it("keeps a lost resume response unknown and only queries that exact input thereafter", async () => {
    const operation = media();
    request.mockResolvedValueOnce(pendingReceipt(operation)).mockResolvedValueOnce({ attempts: [acceptedAttempt(operation)] }).mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "lost" }));
    await expect(continueAnchorMediaRetrieval(ctx, operation)).rejects.toThrow("原输入身份");
    const messageId = listAnchorOperations(ctx)[0].retrieval!.messageId;
    request.mockResolvedValueOnce({ inputs: [] });
    expect(await continueAnchorMediaRetrieval(ctx, operation)).toContain("没有重新提交");
    request.mockResolvedValueOnce({ inputs: [{ messageId, runId: operation.id, kind: "resume", expectedPlanRevision: 1, receipt: "applied" }] });
    expect(await continueAnchorMediaRetrieval(ctx, operation)).toContain("已执行");
    expect(request.mock.calls.filter(call => call[0] === "POST")).toHaveLength(1);
    expect(request.mock.calls.slice(-2)).toEqual([["GET", `/runtime/runs/${operation.id}/inputs`], ["GET", `/runtime/runs/${operation.id}/inputs`]]);
    expect(listAnchorOperations(ctx)[0].retrieval).toMatchObject({ messageId, state: "applied" });
  });

  it("refuses a foreign input receipt while retaining the original unknown identity", async () => {
    const operation = media(); const retrieval = { messageId: ids.runNew, expectedPlanRevision: 1, state: "unknown" as const };
    settleAnchorOperation(ctx, { ...operation, retrieval }, "running");
    request.mockResolvedValueOnce({ inputs: [{ messageId: retrieval.messageId, runId: ids.runNew, kind: "resume", expectedPlanRevision: 1, receipt: "applied" }] });
    await expect(continueAnchorMediaRetrieval(ctx, operation)).rejects.toThrow("回执无法核对");
    expect(listAnchorOperations(ctx)[0].retrieval).toEqual(retrieval);
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${operation.id}/inputs`]]);
  });

  it("a concurrent stale status refresh cannot erase the pre-persisted retrieval identity", async () => {
    const operation = media();
    let finishRefresh!: (value: unknown) => void;
    request.mockImplementationOnce(() => new Promise(resolve => { finishRefresh = resolve; }));
    const inspection = inspectAnchorOperation(ctx, operation);
    request.mockResolvedValueOnce(pendingReceipt(operation)).mockResolvedValueOnce({ attempts: [acceptedAttempt(operation)] }).mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "lost" }));
    await expect(continueAnchorMediaRetrieval(ctx, operation)).rejects.toThrow();
    const identity = listAnchorOperations(ctx)[0].retrieval;
    finishRefresh(pendingReceipt(operation));
    await inspection;
    expect(listAnchorOperations(ctx)[0].retrieval).toEqual(identity);
    expect(identity?.state).toBe("unknown");
  });
});

describe("explicit continuation after a local input-control repair", () => {
  it("resumes the original speech Run only after proving that no attempt was dispatched", async () => {
    const operation = media("speech");
    request.mockResolvedValueOnce(pendingReceipt(operation, { reason: "CONTROL_UNSUPPORTED: fixed input adapter" })).mockResolvedValueOnce({ attempts: [] }).mockImplementationOnce(async (_, path, body) => {
      const input = body as { messageId: string; expectedPlanRevision: number };
      expect(listAnchorOperations(ctx)[0].retrieval).toMatchObject({ messageId: input.messageId, state: "submitting" });
      expect(path).toBe(`/runtime/runs/${operation.id}/inputs`);
      return { ...input, runId: operation.id, kind: "resume", receipt: "received" };
    });
    expect(await continueUnsentMediaRun(ctx, operation)).toContain("输入修复后继续原任务");
    expect(request.mock.calls.filter(call => call[0] === "POST")).toHaveLength(1);
    expect(request.mock.calls[2][2]).toMatchObject({ kind: "resume", expectedPlanRevision: 1 });
  });

  it.each(["accepted_pending", "unknown_outcome", "dispatching", "failed", "succeeded"])("never treats an existing %s attempt as unsent", async status => {
    const operation = media("speech");
    request.mockResolvedValueOnce(pendingReceipt(operation, { reason: "CONTROL_UNSUPPORTED: stopped" })).mockResolvedValueOnce({ attempts: [{ ...acceptedAttempt(operation), status }] });
    await expect(continueUnsentMediaRun(ctx, operation)).rejects.toThrow("存在发送记录");
    expect(request.mock.calls.every(call => call[0] === "GET")).toBe(true);
  });

  it.each(["PROVIDER_RETRIEVAL_PENDING: retained", "BRIEF_REVISION_CONFLICT: changed", "MEMORY_INPUT_INVALID: changed"])("does not repurpose a different waiting cause: %s", async reason => {
    const operation = media("speech"); request.mockResolvedValueOnce(pendingReceipt(operation, { reason }));
    await expect(continueUnsentMediaRun(ctx, operation)).rejects.toThrow();
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${operation.id}`]]);
  });

  it("does not create another input after an unknown continuation response", async () => {
    const operation = media("speech");
    request.mockResolvedValueOnce(pendingReceipt(operation, { reason: "CONTROL_UNSUPPORTED: stopped" })).mockResolvedValueOnce({ attempts: [] }).mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "lost" }));
    await expect(continueUnsentMediaRun(ctx, operation)).rejects.toThrow("原输入身份");
    request.mockResolvedValueOnce({ inputs: [] });
    expect(await continueUnsentMediaRun(ctx, operation)).toContain("没有重新提交");
    expect(request.mock.calls.filter(call => call[0] === "POST")).toHaveLength(1);
    expect(request.mock.calls.at(-1)).toEqual(["GET", `/runtime/runs/${operation.id}/inputs`]);
  });
});

describe("recovering an original film media operation", () => {
  it.each(["video", "speech"])("synchronously fences a second %s entry with a different id or edited payload before any POST", modality => {
    const operation = media(modality);
    expect(listAnchorOperations(ctx)[0]).toMatchObject({ id: operation.id, state: "submitting" });
    expect(() => prepareAnchorOperation(ctx, { id: ids.runNew, targetId: ids.shot3, type: "film.production", kind: "media-run", request: { ...operation.request, id: ids.runNew, goal: "用户改过描述但原结果仍未知" } })).toThrow();
    expect(listAnchorOperations(ctx).map(item => item.id)).toEqual([operation.id]);
    expect(request).not.toHaveBeenCalled();
    settleAnchorOperation(ctx, operation, "unknown");
    expect(() => media(modality, ids.runNew)).toThrow();
    expect(listAnchorOperations(ctx)[0].id).toBe(operation.id);
    expect(request).not.toHaveBeenCalled();
  });

  it.each(["image", "video", "speech"])("queries the exact original %s Run without posting or adopting anything", async modality => {
    const operation = media(modality);
    settleAnchorOperation(ctx, operation, "unknown");
    request.mockResolvedValueOnce(receipt(operation));
    expect(await inspectAnchorOperation(ctx, listAnchorOperations(ctx)[0])).toContain("没有重新生成");
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${ids.run}`]]);
    expect(listAnchorOperations(ctx)[0].state).toBe("confirmed");
  });

  it.each([
    { id: ids.runNew },
    { modality: "speech" },
    { scope: { projectId: ids.char1, branchId: ids.branch, objectIds: [ids.shot3] } },
    { scope: { projectId: ids.project, branchId: ids.char1, objectIds: [ids.shot3] } },
    { scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.shot1] } },
    { scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.shot3, ids.shot1] } },
    { scope: undefined },
  ])("rejects an unrelated or malformed receipt $id $modality $scope", async patch => {
    const operation = media();
    settleAnchorOperation(ctx, operation, "unknown");
    request.mockResolvedValueOnce(receipt(operation, patch));
    await expect(inspectAnchorOperation(ctx, operation)).rejects.toThrow("来源无法核对");
    expect(listAnchorOperations(ctx)[0].state).toBe("unknown");
    expect(request.mock.calls.every(call => call[0] === "GET")).toBe(true);
  });

  it("keeps a failed GET/404 unknown and blocks replacement, instead of dispatching a new id", async () => {
    const operation = media();
    settleAnchorOperation(ctx, operation, "unknown");
    request.mockRejectedValueOnce(new OrafoApiError(404, { code: "not_found", message: "not-yet-visible" }));
    expect(await inspectAnchorOperation(ctx, operation)).toContain("不会重新提交");
    expect(listAnchorOperations(ctx)[0].state).toBe("unknown");
    expect(() => media("video", ids.runNew)).toThrow("查询原操作");
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${ids.run}`]]);
  });

  it("keeps accepted/running media identities pending until their original Run is terminal", async () => {
    const operation = media();
    settleAnchorOperation(ctx, operation, "accepted");
    expect(() => media("video", ids.runNew)).toThrow("原运行尚未核对完成");
    request.mockResolvedValueOnce(receipt(operation, { state: "queued" }));
    await inspectAnchorOperation(ctx, operation);
    expect(listAnchorOperations(ctx)[0].state).toBe("running");
    expect(() => media("video", ids.runNew)).toThrow("原运行尚未核对完成");
    request.mockResolvedValueOnce(receipt(operation, { state: "failed" }));
    await inspectAnchorOperation(ctx, listAnchorOperations(ctx)[0]);
    expect(listAnchorOperations(ctx)[0].state).toBe("rejected");
    expect(() => media("video", ids.runNew)).not.toThrow();
    expect(request.mock.calls).toHaveLength(2);
  });

  it("retains a pending accepted media identity when completed command history is pruned", () => {
    const operation = media();
    settleAnchorOperation(ctx, operation, "accepted");
    for (let i = 0; i < 70; i++) {
      const completed = prepareAnchorOperation(ctx, { id: crypto.randomUUID(), targetId: crypto.randomUUID(), kind: "command", type: "entity.update", request: {} });
      settleAnchorOperation(ctx, completed, "accepted");
    }
    expect(listAnchorOperations(ctx)).toHaveLength(60);
    expect(listAnchorOperations(ctx).find(entry => entry.id === operation.id)?.state).toBe("accepted");
  });

  it("preserves legacy voice-run recovery, while refusing to reinterpret it as video", async () => {
    const operation = prepareAnchorOperation(ctx, { id: ids.run, targetId: ids.shot3, type: "voice.audition", kind: "voice-run", request: {} });
    request.mockResolvedValueOnce({ id: ids.run, modality: "speech", state: "succeeded", scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.shot3] } });
    expect(await inspectAnchorOperation(ctx, operation)).toContain("试听已完成");
    request.mockResolvedValueOnce({ id: ids.run, modality: "video", state: "succeeded", scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.shot3] } });
    await expect(inspectAnchorOperation(ctx, operation)).rejects.toThrow("来源无法核对");
    expect(request.mock.calls.every(call => call[0] === "GET")).toBe(true);
  });

  it("refuses an incomplete or foreign request identity before querying or saving a media operation", async () => {
    expect(() => prepareAnchorOperation(ctx, { id: ids.run, targetId: ids.shot3, type: "film.production", kind: "media-run", request: { id: ids.run, modality: "video" } })).toThrow("本次没有提交");
    expect(listAnchorOperations(ctx)).toEqual([]);
    const operation = media();
    await expect(inspectAnchorOperation({ ...ctx, branchId: ids.char1 }, operation)).rejects.toThrow("不属于");
    await expect(inspectAnchorOperation(ctx, { ...operation, request: { ...operation.request, id: ids.runNew } })).rejects.toThrow("类型或范围无法核对");
    expect(request).not.toHaveBeenCalled();
  });
});
