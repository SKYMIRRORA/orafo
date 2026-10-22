import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "@/lib/studio";
import { api, OrafoApiError } from "./http";
import { canvasAssistantFingerprint, canvasToolProgressFromRun, parseCanvasReply, requestCanvasReply, type CanvasAssistantInput, type CanvasAssistantReply, type CanvasToolProgress } from "./canvas-assistant";
import type { RunRow } from "./runtime";
import { readScriptContent, scriptContent } from "./script-content";
import { withWorkspaceSession, workspaceContext, workspaceContextHash, workspaceSession } from "./workspace-sessions";
import { mergeCanvasTaskHistory } from "./canvas-agent-recovery";
import { textTaskHistory } from "./text-task-history";

vi.mock("./http", async (importOriginal) => {
  const original = await importOriginal<typeof import("./http")>();
  return { ...original, api: { ...original.api, request: vi.fn() } };
});

const project: Project = {
  id: "11111111-1111-4111-8111-111111111111", title: "雨夜来信", kind: "agent", style: "电影写实", ratio: "16:9", prompt: "修复师在雨夜收到来信", cover: "", updatedAt: 0, favorite: false,
  script: { id: "44444444-4444-4444-8444-444444444441", title: "故事", prompt: "# 雨夜来信\n\n林岚独自守着修复室，尚未知道寄信者是谁。", image: "" },
  characters: [
    { id: "44444444-4444-4444-8444-444444444442", title: "林岚", prompt: "三十岁的修复师，随身携带放大镜", image: "" },
    { id: "44444444-4444-4444-8444-444444444445", title: "未关联人物", prompt: "不应发给模型的其他人物", image: "" },
  ],
  scenes: [{ id: "44444444-4444-4444-8444-444444444443", title: "修复室", prompt: "旧楼三层，只有一扇窗", image: "" }],
  shots: [{ id: "44444444-4444-4444-8444-444444444444", title: "来信", prompt: "林岚在修复室拆开信封", image: "/api/private-image", takeId: "adopted-take", duration: 5, movement: "固定", characters: ["44444444-4444-4444-8444-444444444442"], scenes: ["44444444-4444-4444-8444-444444444443"], messages: [{ role: "user", text: "保持雨夜氛围" }, { role: "agent", text: "先保持人物与空间一致。" }] }],
};
const answer: CanvasAssistantReply = { reply: "可以先把信封设为这一镜的视觉重点。", proposal: null, issues: [] };
const proposal: CanvasAssistantReply = { reply: "可以把这一镜改为从信封推向人物。请先审阅描述。", proposal: { title: "雨夜来信", prompt: "近景，从桌上的信封缓缓推向林岚；她握住放大镜，窗外仍在下雨。" }, issues: [] };
const request = vi.mocked(api.request);
let acceptedId = "";
type BoundRun = RunRow & { canvasAgent?: { schemaVersion: number; mode: string; task?: string }; canvasToolProgress?: unknown; canvasActions?: unknown; canvasMediaObservations?: unknown };
const observedTools: CanvasToolProgress = {
  calls: [{ step: 1, name: "canvas.objects.list", label: "读取画布节点", outcome: "succeeded" }],
  completedSteps: 1, visionAvailable: false,
};
const row = (patch: Partial<BoundRun> = {}): BoundRun => {
  const body = [...request.mock.calls].reverse().find(([method, path]) => method === "POST" && path === "/runtime/canvas-agent/runs")?.[2] as { branchId?: string; targetObjectId?: string; mode?: string; task?: string } | undefined;
  return { id: acceptedId, state: "succeeded", planRevision: 3, modality: "text", goal: "", scope: { projectId: project.id, ...(body?.branchId ? { branchId: body.branchId } : {}), objectIds: [body?.targetObjectId ?? project.shots[0].id] }, canvasAgent: { schemaVersion: 2, mode: body?.mode ?? "general", ...(body?.task ? { task: body.task } : {}) }, result: { text: JSON.stringify(answer) }, createdAt: "2026-10-15T00:00:00Z", updatedAt: "2026-10-15T00:00:00Z", ...patch };
};
const admit = (patch: Partial<BoundRun> = {}): typeof api.request => (async (_method, _path, body) => { acceptedId = (body as { id: string }).id; return row(patch); }) as typeof api.request;
const input = (patch: Partial<CanvasAssistantInput> = {}): CanvasAssistantInput => ({ project, cardId: project.shots[0].id, instruction: "先聊聊这一镜的视觉重点", mode: "general", signal: new AbortController().signal, ...patch });
const postCalls = () => request.mock.calls.filter(([method, path]) => method === "POST" && path === "/runtime/canvas-agent/runs");
const resumedId = "55555555-5555-4555-8555-555555555551";

beforeEach(() => {
  acceptedId = "";
  request.mockReset();
  request.mockImplementation((async (method: string, path: string, body?: unknown) => {
    if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
    if (method === "POST" && path === "/runtime/canvas-agent/runs") acceptedId = (body as { id: string }).id;
    return row();
  }) as typeof api.request);
});

afterEach(() => vi.useRealTimers());

describe("verified completion observations", () => {
  it.each(["2026-10-15T00:00:00Z", "2026-10-15T00:00:01Z"])("holds a verified completion when an older or tied running poll arrives late: %s", async (pollTime) => {
    vi.useFakeTimers();
    const branchId = "66666666-6666-4666-8666-666666666666";
    const instruction = "只读核对当前节点的原任务。";
    const oldTime = "2026-10-15T00:00:00Z", newTime = "2026-10-15T00:00:01Z";
    let finishPoll!: (run: RunRow) => void;
    const delayedPoll = new Promise<RunRow>(resolve => { finishPoll = resolve; });
    let getCount = 0;
    request.mockImplementation((async (method: string, route: string, body?: unknown) => {
      if (route === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST") {
        acceptedId = (body as { id: string }).id;
        return row({ state: "queued", goal: instruction, updatedAt: oldTime, result: null });
      }
      if (++getCount === 1) return delayedPoll;
      return row({ state: "succeeded", goal: instruction, updatedAt: newTime });
    }) as typeof api.request);
    const completed = requestCanvasReply(input({ branchId, instruction,
      onRunPrepared: runId => textTaskHistory.put({ runId, projectId: project.id, cardId: project.shots[0].id, kind: "node", instruction, mode: "general", sourceHash: "b".repeat(64), createdAt: Date.parse(oldTime), state: "submitting" }),
      onRunObserved: run => textTaskHistory.observeRun(run),
    }));
    await vi.advanceTimersByTimeAsync(0);
    const lateRefresh = textTaskHistory.refresh(project.id);
    expect(getCount).toBe(1);
    await vi.runAllTimersAsync();
    await expect(completed).resolves.toEqual(answer);
    finishPoll(row({ state: "running", goal: instruction, updatedAt: pollTime, result: null }));
    await lateRefresh;
    const observation = textTaskHistory.observations(project.id).find(task => task.runId === acceptedId);
    expect(observation).toMatchObject({ state: "succeeded", serverUpdatedAt: Date.parse(newTime) });
    const merged = mergeCanvasTaskHistory(textTaskHistory.list(project.id), [{ runId: acceptedId, projectId: project.id, cardId: project.shots[0].id, kind: "node", instruction, mode: "general", createdAt: Date.parse(oldTime), state: "running", recoveredFromServer: true, serverUpdatedAt: Date.parse(oldTime) }], textTaskHistory.observations(project.id));
    expect(merged.find(task => task.runId === acceptedId)?.state).toBe("succeeded");
    expect(getCount).toBe(2);
    expect(postCalls()).toHaveLength(1);
  });

  it("keeps a normal polled completion newer than the recovered running snapshot", async () => {
    vi.useFakeTimers();
    const branchId = "66666666-6666-4666-8666-666666666666";
    const instruction = "只读核对当前节点的原任务。";
    const oldTime = "2026-10-15T00:00:00Z", newTime = "2026-10-15T00:00:01Z";
    request.mockImplementation((async (method: string, route: string, body?: unknown) => {
      if (route === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST") acceptedId = (body as { id: string }).id;
      return row({ state: method === "POST" ? "queued" : "succeeded", goal: instruction, updatedAt: method === "POST" ? oldTime : newTime });
    }) as typeof api.request);
    const completed = requestCanvasReply(input({ branchId, instruction,
      onRunPrepared: runId => textTaskHistory.put({ runId, projectId: project.id, cardId: project.shots[0].id, kind: "node", instruction, mode: "general", sourceHash: "b".repeat(64), createdAt: Date.parse(oldTime), state: "submitting" }),
      onRunObserved: run => textTaskHistory.observeRun(run),
    }));
    await vi.runAllTimersAsync();
    await expect(completed).resolves.toEqual(answer);
    const merged = mergeCanvasTaskHistory(textTaskHistory.list(project.id), [{ runId: acceptedId, projectId: project.id, cardId: project.shots[0].id, kind: "node", instruction, mode: "general", createdAt: Date.parse(oldTime), state: "running", recoveredFromServer: true, serverUpdatedAt: Date.parse(oldTime) }], textTaskHistory.observations(project.id));
    expect(merged.find(task => task.runId === acceptedId)?.state).toBe("succeeded");
    expect(textTaskHistory.observations(project.id).find(task => task.runId === acceptedId)).toMatchObject({ state: "succeeded", serverUpdatedAt: Date.parse(newTime) });
    expect(request.mock.calls.filter(([method, route]) => method === "GET" && route === `/runtime/runs/${acceptedId}`)).toHaveLength(1);
    expect(postCalls()).toHaveLength(1);
  });

  it("never publishes observations from an admission with the wrong original scope", async () => {
    const observed = vi.fn();
    request.mockImplementation((async (method: string, route: string, body?: unknown) => {
      if (route === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST") acceptedId = (body as { id: string }).id;
      return row({ scope: { projectId: project.id, objectIds: [project.characters[0].id] } });
    }) as typeof api.request);
    await expect(requestCanvasReply(input({ onRunObserved: observed }))).rejects.toThrow();
    expect(observed).not.toHaveBeenCalled();
  });
});

describe("canvasToolProgressFromRun", () => {
  it("leaves absent observations absent", () => {
    expect(canvasToolProgressFromRun(row())).toBeNull();
    expect(canvasToolProgressFromRun(undefined)).toBeNull();
  });

  it("holds invalid observations rather than displaying unverified tool claims", () => {
    expect(canvasToolProgressFromRun(row({ canvasToolProgress: { ...observedTools, visionAvailable: "true" } }))).toBeNull();
  });

  it("restores valid persisted summaries with the original server label", () => {
    expect(canvasToolProgressFromRun(row({ canvasToolProgress: observedTools }))).toEqual(observedTools);
    const vision = { ...observedTools, calls: [{ step: 1, name: "canvas.image.inspect", label: "查看所选画面", outcome: "succeeded" }], visionAvailable: true };
    expect(canvasToolProgressFromRun(row({ canvasToolProgress: vision }))).toEqual(vision);
  });
});

describe("parseCanvasReply", () => {
  it("accepts conversational replies and complete node proposals without applying them", () => {
    expect(parseCanvasReply(JSON.stringify(answer))).toEqual(answer);
    expect(parseCanvasReply(JSON.stringify(proposal))).toEqual(proposal);
    expect(project.shots[0].title).toBe("来信");
  });

  it("holds proposals when an unresolved setting conflict remains", () => {
    expect(parseCanvasReply(JSON.stringify({ ...proposal, issues: ["剧本仍设定林岚不知道寄信者身份。"] }))).toEqual({ ...proposal, proposal: null, issues: ["剧本仍设定林岚不知道寄信者身份。"] });
  });

  it.each([
    "普通文字回复",
    `\`\`\`json\n${JSON.stringify(answer)}\n\`\`\``,
    JSON.stringify({ ...answer, extra: "unexpected" }),
    JSON.stringify({ ...answer, reply: "" }),
    JSON.stringify({ ...answer, reply: "字".repeat(4001) }),
    JSON.stringify({ ...answer, issues: Array(21).fill("矛盾") }),
    JSON.stringify({ ...answer, proposal: { title: "", prompt: "描述" } }),
    JSON.stringify({ ...answer, proposal: { title: "名称", prompt: " " } }),
    JSON.stringify({ ...answer, proposal: { title: "名称", prompt: "字".repeat(24_001) } }),
    JSON.stringify({ ...answer, proposal: { title: "名称", prompt: "描述", generate: true } }),
    JSON.stringify({ reply: "缺少 proposal", issues: [] }),
  ])("rejects malformed or excessive model output with a fixed safe error", (raw) => {
    expect(() => parseCanvasReply(raw)).toThrow("助手返回的内容无法核对，节点没有改动，可以重试。");
  });
});

describe("requestCanvasReply", () => {
  it("records the prepared id before an unsettled create request and the started id only after admission", async () => {
    let accept!: (run: RunRow) => void;
    const created = new Promise<RunRow>(resolve => { accept = resolve; });
    const order: string[] = [];
    const onRunPrepared = vi.fn(() => { order.push("prepared"); });
    const onRunStarted = vi.fn(() => { order.push("started"); });
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST" && path === "/runtime/canvas-agent/runs") { acceptedId = (body as { id: string }).id; order.push("post"); return created; }
      return row();
    }) as typeof api.request);
    const pending = requestCanvasReply(input({ onRunPrepared, onRunStarted }));
    await vi.waitFor(() => expect(postCalls()).toHaveLength(1));
    expect(onRunPrepared).toHaveBeenCalledExactlyOnceWith(acceptedId);
    expect(onRunStarted).not.toHaveBeenCalled();
    expect(order).toEqual(["prepared", "post"]);
    accept(row());
    await expect(pending).resolves.toEqual(answer);
    expect(order).toEqual(["prepared", "post", "started"]);
  });

  it.each([400, 401, 403, 404, 409, 422])("marks only a definite HTTP %s creation rejection as rejected", async status => {
    const onRunPrepared = vi.fn();
    const onRunRejected = vi.fn(() => { throw new Error("record callback failed"); });
    const onRunStarted = vi.fn();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockRejectedValueOnce(new OrafoApiError(status, { code: "REQUEST_INVALID", message: "private detail" }));
    await expect(requestCanvasReply(input({ onRunPrepared, onRunRejected, onRunStarted }))).rejects.toMatchObject({ name: "CanvasAssistantError" });
    const id = (postCalls()[0][2] as { id: string }).id;
    expect(onRunPrepared).toHaveBeenCalledExactlyOnceWith(id);
    expect(onRunRejected).toHaveBeenCalledExactlyOnceWith(id);
    expect(onRunStarted).not.toHaveBeenCalled();
    expect(postCalls()).toHaveLength(1);
  });

  it.each([0, 500, 502, 503])("keeps a prepared id after an uncertain HTTP %s create outcome without resubmitting", async status => {
    const onRunPrepared = vi.fn(async () => { throw new Error("async record callback failed"); });
    const onRunRejected = vi.fn();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockRejectedValueOnce(new OrafoApiError(status, { code: status ? "UPSTREAM_ERROR" : "network", message: "private detail" }));
    await expect(requestCanvasReply(input({ onRunPrepared, onRunRejected }))).rejects.toMatchObject({ name: "CanvasAssistantError" });
    expect(onRunPrepared).toHaveBeenCalledExactlyOnceWith((postCalls()[0][2] as { id: string }).id);
    expect(onRunRejected).not.toHaveBeenCalled();
    expect(postCalls()).toHaveLength(1);
  });

  it("does not reject an accepted run when its result fails parsing", async () => {
    const onRunRejected = vi.fn();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockImplementationOnce(admit({ result: { text: "invalid JSON" } }));
    await expect(requestCanvasReply(input({ onRunRejected }))).rejects.toThrow("助手返回的内容无法核对");
    expect(onRunRejected).not.toHaveBeenCalled();
    expect(postCalls()).toHaveLength(1);
  });

  it("notifies the accepted run id without letting a persistence hook interrupt the run", async () => {
    const onRunStarted = vi.fn(() => { throw new Error("local persistence unavailable"); });
    await expect(requestCanvasReply(input({ onRunStarted }))).resolves.toEqual(answer);
    expect(onRunStarted).toHaveBeenCalledExactlyOnceWith(acceptedId);
    expect(postCalls()).toHaveLength(1);
  });

  it("reports persisted tool calls even when a fast task is already complete at admission", async () => {
    const onToolProgress = vi.fn();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] })
      .mockImplementationOnce(admit({ canvasToolProgress: observedTools }));
    await expect(requestCanvasReply(input({ onToolProgress }))).resolves.toEqual(answer);
    expect(onToolProgress).toHaveBeenCalledExactlyOnceWith(observedTools);
    expect(postCalls()).toHaveLength(1);
  });

  it("reports the final GET's actual tool summaries after a pending observation", async () => {
    vi.useFakeTimers();
    const onToolProgress = vi.fn();
    const pendingTools = { ...observedTools, calls: [{ ...observedTools.calls[0], outcome: "pending" as const }], completedSteps: 0 };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] })
      .mockImplementationOnce(admit({ state: "running", result: null, canvasToolProgress: pendingTools }))
      .mockImplementationOnce(async () => row({ canvasToolProgress: observedTools }));
    const pending = requestCanvasReply(input({ onToolProgress }));
    await vi.advanceTimersByTimeAsync(500);
    await expect(pending).resolves.toEqual(answer);
    expect(onToolProgress.mock.calls).toEqual([[pendingTools], [observedTools]]);
  });

  it.each([false, true])("keeps following the original run if a progress callback throws (async=%s)", async asynchronous => {
    const onToolProgress = vi.fn(() => {
      if (asynchronous) return Promise.reject(new Error("local display unavailable"));
      throw new Error("local display unavailable");
    });
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] })
      .mockImplementationOnce(admit({ canvasToolProgress: observedTools }));
    await expect(requestCanvasReply(input({ onToolProgress }))).resolves.toEqual(answer);
    expect(onToolProgress).toHaveBeenCalledExactlyOnceWith(observedTools);
    expect(postCalls()).toHaveLength(1);
  });

  it("does not invent tool activity for a recovered legacy response without observations", async () => {
    const onToolProgress = vi.fn();
    request.mockResolvedValueOnce(row({ id: resumedId, canvasAgent: undefined }));
    await expect(requestCanvasReply(input({ resumeId: resumedId, onToolProgress }))).resolves.toEqual(answer);
    expect(onToolProgress).not.toHaveBeenCalled();
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
  });

  it.each([
    { ...observedTools, calls: [{ ...observedTools.calls[0], name: "image.generate" }] },
    { ...observedTools, visionAvailable: "true" },
    { ...observedTools, calls: Array(49).fill(observedTools.calls[0]) },
    { ...observedTools, calls: [{ ...observedTools.calls[0], step: 7 }] },
    { ...observedTools, calls: [{ ...observedTools.calls[0], outcome: "imagined" }] },
  ])("ignores invalid tool observations while preserving a valid creative result", async canvasToolProgress => {
    const onToolProgress = vi.fn();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] })
      .mockImplementationOnce(admit({ canvasToolProgress }));
    await expect(requestCanvasReply(input({ onToolProgress }))).resolves.toEqual(answer);
    expect(onToolProgress).not.toHaveBeenCalled();
  });

  it("does not expose even valid progress from a response outside the verified target scope", async () => {
    const onToolProgress = vi.fn();
    request.mockResolvedValueOnce(row({ id: resumedId, scope: { projectId: "other-project", objectIds: [project.shots[0].id] }, canvasToolProgress: observedTools }));
    await expect(requestCanvasReply(input({ resumeId: resumedId, onToolProgress }))).rejects.toThrow("这条文字创作记录与当前节点不一致");
    expect(onToolProgress).not.toHaveBeenCalled();
  });

  it("reports real action and media receipts from a fast final response independently of the progress callback", async () => {
    const branchId = "33333333-3333-4333-8333-333333333333";
    const onActionProposals = vi.fn<NonNullable<CanvasAssistantInput["onActionProposals"]>>(() => { throw new Error("action panel unavailable"); });
    const onMediaObservations = vi.fn<NonNullable<CanvasAssistantInput["onMediaObservations"]>>(async () => { throw new Error("observation panel unavailable"); });
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] })
      .mockImplementationOnce((async (_method, _path, body) => {
        acceptedId = (body as { id: string }).id;
        return row({
          canvasActions: [{ schemaVersion: 1, id: resumedId, kind: "object_text", parentRunId: acceptedId, toolCallId: "call-edit", projectId: project.id, branchId, targetObjectId: project.shots[0].id, targetRevision: 2, state: "awaiting_review", requiresConfirmation: true, written: false, generationStarted: false, referencesConsumed: false, title: "新标题", prompt: "待作者审阅的完整描述" }],
          canvasMediaObservations: [{ schemaVersion: 1, kind: "image_pixels", assetId: resumedId, sha256: "a".repeat(64), mimeType: "image/png", width: 1024, height: 768, durationMs: 0, inputStatus: "sent_to_model", detail: "low", coverage: "只读这一张图片。", limitations: ["没有检查其他候选。"] }],
        });
      }) as typeof api.request);
    await expect(requestCanvasReply(input({ branchId, onActionProposals, onMediaObservations }))).resolves.toEqual(answer);
    expect(onActionProposals).toHaveBeenCalledOnce();
    expect(onActionProposals.mock.calls[0][0]).toMatchObject([{ parentRunId: acceptedId, written: false }]);
    expect(onMediaObservations).toHaveBeenCalledOnce();
    expect(onMediaObservations.mock.calls[0][0]).toMatchObject([{ inputStatus: "sent_to_model", detail: "low" }]);
    expect(postCalls()).toHaveLength(1);
  });

  it("resumes a successful text run by GET without checking capabilities or creating a run", async () => {
    request.mockResolvedValueOnce(row({ id: resumedId, result: { text: JSON.stringify(proposal) } }));
    const onRunStarted = vi.fn();
    const onRunPrepared = vi.fn();
    const onRunRejected = vi.fn();
    await expect(requestCanvasReply(input({ instruction: "修改当前镜头描述", resumeId: resumedId, onRunStarted, onRunPrepared, onRunRejected }))).resolves.toEqual(proposal);
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
    expect(onRunStarted).not.toHaveBeenCalled();
    expect(onRunPrepared).not.toHaveBeenCalled();
    expect(onRunRejected).not.toHaveBeenCalled();
  });

  it("holds an unsolicited proposal when resuming a discussion", async () => {
    request.mockResolvedValueOnce(row({ id: resumedId, result: { text: JSON.stringify(proposal) } }));
    await expect(requestCanvasReply(input({ resumeId: resumedId }))).resolves.toEqual({ ...proposal, proposal: null });
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
  });

  it("continues polling an existing text run without creating or checking capabilities", async () => {
    vi.useFakeTimers();
    request.mockResolvedValueOnce(row({ id: resumedId, state: "running", result: null })).mockResolvedValueOnce(row({ id: resumedId }));
    const pending = requestCanvasReply(input({ resumeId: resumedId }));
    await vi.advanceTimersByTimeAsync(500);
    await expect(pending).resolves.toEqual(answer);
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`], ["GET", `/runtime/runs/${resumedId}`]]);
  });

  it("cancels only the verified saved run when its recovery is stopped", async () => {
    vi.useFakeTimers();
    request.mockResolvedValueOnce(row({ id: resumedId, state: "running", planRevision: 7, result: null })).mockResolvedValueOnce({ receipt: "accepted" });
    const controller = new AbortController();
    const pending = requestCanvasReply(input({ resumeId: resumedId, signal: controller.signal }));
    const rejected = expect(pending).rejects.toMatchObject({ name: "AbortError" });
    await vi.advanceTimersByTimeAsync(0);
    controller.abort();
    await rejected;
    expect(request.mock.calls).toEqual([
      ["GET", `/runtime/runs/${resumedId}`],
      ["POST", `/runtime/runs/${resumedId}/inputs`, { messageId: expect.any(String), kind: "cancel", expectedPlanRevision: 7 }],
    ]);
  });

  it.each([
    { scope: { projectId: "another-project", objectIds: [project.shots[0].id] } },
    { scope: { projectId: project.id, objectIds: [project.script.id] } },
    { scope: { projectId: project.id, objectIds: [project.shots[0].id, project.script.id] } },
    { scope: { projectId: project.id } },
    { modality: "image" },
    { id: "55555555-5555-4555-8555-555555555552" },
  ])("refuses a saved run outside the selected node's exact text scope: %j", async (patch) => {
    request.mockResolvedValueOnce(row({ id: resumedId, ...patch }));
    await expect(requestCanvasReply(input({ resumeId: resumedId }))).rejects.toThrow("这条文字创作记录与当前节点不一致，已保留原稿。");
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
  });

  it.each([
    { canvasAgent: undefined },
    { canvasAgent: { schemaVersion: 3, mode: "general" } },
    { canvasAgent: { schemaVersion: 1, mode: "general" } },
    { canvasAgent: { schemaVersion: 1, mode: "another-agent" } },
    { canvasAgent: { schemaVersion: 1, mode: "general", task: "adaptation" } },
    { canvasAgent: { schemaVersion: 1, mode: "director" } },
    { id: "55555555-5555-4555-8555-555555555552" },
    { scope: { projectId: project.id, objectIds: [project.script.id] } },
  ])("keeps a mismatched new admission unresolved without using or resubmitting it: %j", async patch => {
    const onRunPrepared = vi.fn(), onRunRejected = vi.fn(), onRunStarted = vi.fn();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockImplementationOnce(admit(patch));
    await expect(requestCanvasReply(input({ onRunPrepared, onRunRejected, onRunStarted }))).rejects.toThrow("这条文字创作记录与当前节点不一致");
    expect(onRunPrepared).toHaveBeenCalledOnce();
    expect(onRunRejected).not.toHaveBeenCalled();
    expect(onRunStarted).not.toHaveBeenCalled();
    expect(postCalls()).toHaveLength(1);
  });

  it("preserves the original agent mode when recovering a bound run from a different current mode", async () => {
    request.mockResolvedValueOnce(row({ id: resumedId, canvasAgent: { schemaVersion: 1, mode: "screenwriter", task: "adaptation" } }));
    await expect(requestCanvasReply(input({ mode: "director", resumeId: resumedId }))).resolves.toEqual(answer);
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
  });

  it("recovers legacy runs without requiring the new binding or serializing a long current script", async () => {
    request.mockResolvedValueOnce(row({ id: resumedId, canvasAgent: undefined }));
    const large = { ...project, script: { ...project.script, prompt: "汉".repeat(100_000) } };
    await expect(requestCanvasReply(input({ project: large, branchId: "33333333-3333-4333-8333-333333333333", resumeId: resumedId }))).resolves.toEqual(answer);
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
  });

  it.each([
    { canvasAgent: { schemaVersion: 3, mode: "general" } },
    { canvasAgent: { schemaVersion: 1, mode: "screenwriter", task: "unknown-task" } },
    { scope: { projectId: project.id, branchId: "33333333-3333-4333-8333-333333333334", objectIds: [project.shots[0].id] } },
    { scope: { projectId: project.id, objectIds: [project.shots[0].id] } },
  ])("refuses malformed or differently bound agent recovery without dispatching: %j", async patch => {
    request.mockResolvedValueOnce(row({ id: resumedId, ...patch }));
    await expect(requestCanvasReply(input({ resumeId: resumedId, branchId: "33333333-3333-4333-8333-333333333333" }))).rejects.toThrow("这条文字创作记录与当前节点不一致");
    expect(request.mock.calls).toEqual([["GET", `/runtime/runs/${resumedId}`]]);
  });

  it("does not accept a missing binding on a later page of a new run", async () => {
    vi.useFakeTimers();
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] })
      .mockImplementationOnce(admit({ state: "running", result: null }))
      .mockImplementationOnce(async () => row({ canvasAgent: undefined }));
    const pending = requestCanvasReply(input());
    const rejected = expect(pending).rejects.toThrow("这条文字创作记录与当前节点不一致");
    await vi.advanceTimersByTimeAsync(500);
    await rejected;
    expect(postCalls()).toHaveLength(1);
  });

  it.each([
    { instruction: " " },
    { instruction: "字".repeat(4001) },
    { mode: "unknown" as CanvasAssistantInput["mode"] },
    { mode: "screenwriter" as const, task: "unknown" as CanvasAssistantInput["task"] },
    { branchId: "not-a-saved-branch" },
  ])("rejects invalid creation fields before dispatch: %j", async patch => {
    await expect(requestCanvasReply(input(patch))).rejects.toMatchObject({ name: "CanvasAssistantError" });
    expect(request).not.toHaveBeenCalled();
  });

  it("uses the dedicated server-owned tool run with only the target and user instruction", async () => {
    await expect(requestCanvasReply(input())).resolves.toEqual(answer);
    expect(postCalls()[0][2]).toEqual({ id: acceptedId, projectId: project.id, targetObjectId: project.shots[0].id, instruction: input().instruction, mode: "general" });
    expect(postCalls()).toHaveLength(1);
    expect(request.mock.calls.some(([method, path]) => method === "POST" && path === "/runtime/runs")).toBe(false);
  });

  it("returns a reviewable replacement only when editing is explicitly requested", async () => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockImplementationOnce(admit({ result: { text: JSON.stringify(proposal) } }));
    await expect(requestCanvasReply(input({ instruction: "修改这一镜描述，补充推镜和放大镜" }))).resolves.toEqual(proposal);
    expect(project.shots[0].title).toBe("来信");
    expect(request.mock.calls.some(([, path]) => path.includes("commands"))).toBe(false);
  });

  it("binds the real branch and sends an adaptation task only in screenwriter mode", async () => {
    const branchId = "33333333-3333-4333-8333-333333333333";
    await requestCanvasReply(input({ branchId, mode: "screenwriter", task: "adaptation" }));
    expect(postCalls()[0][2]).toMatchObject({ branchId, mode: "screenwriter", task: "adaptation" });
    await requestCanvasReply(input({ mode: "director", task: "original" }));
    expect(postCalls()[1][2]).toMatchObject({ mode: "director" });
    expect(postCalls()[1][2]).not.toHaveProperty("task");
  });

  it("preserves maximum-length user and assistant messages after saving and reloading a proposal", async () => {
    const instruction = `修改${"字".repeat(1998)}`;
    const longReply = { ...proposal, reply: "答".repeat(4000) };
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockImplementationOnce(admit({ result: { text: JSON.stringify(longReply) } }));
    const result = await requestCanvasReply(input({ instruction }));
    const messages = [{ role: "user" as const, text: instruction }, { role: "agent" as const, text: result.reply }];
    let saved = withWorkspaceSession(project, project.shots[0].id, { messages, issues: [] });
    const sourceHash = await workspaceContextHash(canvasAssistantFingerprint(workspaceContext(saved, project.shots[0].id), project.shots[0].id));
    saved = withWorkspaceSession(saved, project.shots[0].id, { messages, issues: [], proposal: { ...result.proposal!, sourceHash } });
    const decoded = readScriptContent(scriptContent(saved.script));
    const restored = { ...saved, script: { ...saved.script, prompt: decoded.text, messages: decoded.messages, scriptStudio: decoded.scriptStudio } };
    expect(workspaceSession(restored, project.shots[0].id).messages).toEqual(messages);
    expect(await workspaceContextHash(canvasAssistantFingerprint(workspaceContext(restored, project.shots[0].id), project.shots[0].id))).toBe(sourceHash);
    expect(workspaceSession(restored, project.shots[0].id).proposal).toEqual({ ...result.proposal, sourceHash });
  });

  it.each(["讨论怎么修改这一镜", "修改这一镜是否更好？", "先不要修改，只解释镜头意图", "给出这一镜的优化建议"])("holds an unsolicited proposal during discussion: %s", async (instruction) => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockImplementationOnce(admit({ result: { text: JSON.stringify(proposal) } }));
    await expect(requestCanvasReply(input({ instruction }))).resolves.toEqual({ ...proposal, proposal: null });
  });

  it.each(["general", "screenwriter", "director"] as const)("supports %s without dispatching media", async (mode) => {
    await requestCanvasReply(input({ mode }));
    const body = postCalls()[0][2];
    expect(body).toMatchObject({ mode });
    expect(body).not.toHaveProperty("budget");
    expect(body).not.toHaveProperty("modality");
    expect(body).not.toHaveProperty("tools");
    expect(body).not.toHaveProperty("goal");
    expect(postCalls()).toHaveLength(1);
  });

  it.each(["character", "scene", "poster"] as const)("keeps %s targets and their available links in scope", async (kind) => {
    const target = kind === "character" ? project.characters[0].id : kind === "scene" ? project.scenes[0].id : project.shots[0].id;
    const selectedProject = kind === "poster" ? { ...project, shots: [{ ...project.shots[0], kind: "poster" as const }] } : project;
    await requestCanvasReply(input({ project: selectedProject, cardId: target }));
    const body = postCalls()[0][2] as { targetObjectId: string };
    expect(body.targetObjectId).toBe(target);
    expect(body).not.toHaveProperty("context");
  });

  it.each([project.script.id, "virtual-shot", "44444444-4444-4444-8444-444444444499"])("refuses script, virtual and absent target %s before network dispatch", async (cardId) => {
    await expect(requestCanvasReply(input({ cardId }))).rejects.toMatchObject({ name: "CanvasAssistantError", message: "请先选择一个已保存的角色、场景、分镜或图文节点后再对话。" });
    expect(request).not.toHaveBeenCalled();
  });

  it("does not serialize or silently truncate a long project into the instruction", async () => {
    const large = { ...project, script: { ...project.script, prompt: "汉".repeat(11_000) } };
    await expect(requestCanvasReply(input({ project: large }))).resolves.toEqual(answer);
    expect(postCalls()[0][2]).toEqual({ id: acceptedId, projectId: project.id, targetObjectId: project.shots[0].id, instruction: input().instruction, mode: "general" });
  });

  it("requires the available text.generate capability and does not fall back to media", async () => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "image.generate", available: true }, { id: "text.generate", available: false }] });
    await expect(requestCanvasReply(input())).rejects.toThrow("文字模型还没有配置，在 backend/.env.local 填好 ORAFO_TEXT_* 后重新运行 npm run dev。");
    expect(postCalls()).toHaveLength(0);
  });

  it("polls result.text without downloading or adopting the worker's candidate", async () => {
    vi.useFakeTimers();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (method === "POST") { acceptedId = (body as { id: string }).id; return row({ state: "queued", result: null }); }
      return row({ result: { text: JSON.stringify(answer), artifactRefs: ["take:unselected"] } });
    }) as typeof api.request);
    const pending = requestCanvasReply(input());
    await vi.advanceTimersByTimeAsync(500);
    await expect(pending).resolves.toEqual(answer);
    expect(request.mock.calls.map(([method, path]) => [method, path])).toEqual([["GET", "/runtime/capabilities"], ["POST", "/runtime/canvas-agent/runs"], ["GET", `/runtime/runs/${acceptedId}`]]);
  });

  it("does not dispatch an already aborted request", async () => {
    const controller = new AbortController();
    controller.abort();
    await expect(requestCanvasReply(input({ signal: controller.signal }))).rejects.toMatchObject({ name: "AbortError" });
    expect(request).not.toHaveBeenCalled();
  });

  it("cancels exactly the accepted run and its current plan revision", async () => {
    vi.useFakeTimers();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (path.endsWith("/inputs")) return { receipt: "accepted" };
      if (method === "POST") acceptedId = (body as { id: string }).id;
      return row({ state: "running", result: null });
    }) as typeof api.request);
    const controller = new AbortController();
    const pending = requestCanvasReply(input({ signal: controller.signal }));
    const rejected = expect(pending).rejects.toMatchObject({ name: "AbortError" });
    await vi.advanceTimersByTimeAsync(0);
    controller.abort();
    await rejected;
    expect(request.mock.calls.find(([, path]) => path.endsWith("/inputs"))).toEqual(["POST", `/runtime/runs/${acceptedId}/inputs`, { messageId: expect.any(String), kind: "cancel", expectedPlanRevision: 3 }]);
    expect(postCalls()).toHaveLength(1);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("waits for a late POST admission before sending cancellation", async () => {
    let accept!: (run: RunRow) => void;
    const created = new Promise<RunRow>((resolve) => { accept = resolve; });
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (path.endsWith("/inputs")) return { receipt: "accepted" };
      if (method === "POST") { acceptedId = (body as { id: string }).id; return created; }
      return row();
    }) as typeof api.request);
    const controller = new AbortController();
    const pending = requestCanvasReply(input({ signal: controller.signal }));
    const rejected = expect(pending).rejects.toMatchObject({ name: "AbortError" });
    await vi.waitFor(() => expect(postCalls()).toHaveLength(1));
    controller.abort();
    expect(request.mock.calls.some(([, path]) => path.endsWith("/inputs"))).toBe(false);
    accept(row({ state: "queued", planRevision: 1, result: null }));
    await rejected;
    expect(request.mock.calls.find(([, path]) => path.endsWith("/inputs"))?.[2]).toMatchObject({ kind: "cancel", expectedPlanRevision: 1 });
  });

  it("reports cancellation failure with the safe fixed message", async () => {
    vi.useFakeTimers();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (path.endsWith("/inputs")) throw new Error("http://private-provider.example/token=secret");
      if (method === "POST") acceptedId = (body as { id: string }).id;
      return row({ state: "running", result: null });
    }) as typeof api.request);
    const controller = new AbortController();
    const pending = requestCanvasReply(input({ signal: controller.signal }));
    const rejected = expect(pending).rejects.toThrow("取消没有发出，可以再试一次");
    await vi.advanceTimersByTimeAsync(0);
    controller.abort();
    await rejected;
  });

  it("handles a terminal cancellation race without falsely reporting failure", async () => {
    vi.useFakeTimers();
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === "/runtime/capabilities") return { capabilities: [{ id: "text.generate", available: true }] };
      if (path.endsWith("/inputs")) throw new OrafoApiError(409, { code: "RUN_TERMINAL", message: "terminal" });
      if (method === "POST") acceptedId = (body as { id: string }).id;
      return row({ state: "running", result: null });
    }) as typeof api.request);
    const controller = new AbortController();
    const pending = requestCanvasReply(input({ signal: controller.signal }));
    const rejected = expect(pending).rejects.toMatchObject({ name: "AbortError" });
    await vi.advanceTimersByTimeAsync(0);
    controller.abort();
    await rejected;
  });

  it("never retries an unknown result or exposes provider details", async () => {
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockImplementationOnce(admit({ state: "waiting_external", reason: "http://private-provider.example/key=secret", result: null }));
    await expect(requestCanvasReply(input())).rejects.toThrow("模型没有明确回应，结果未知。为避免重复计费没有自动重试，请在文字创作记录中查询原任务。");
    expect(postCalls()).toHaveLength(1);
    request.mockRejectedValueOnce(new OrafoApiError(401, { code: "UNAUTHORIZED", message: "token=secret" }));
    await expect(requestCanvasReply(input())).rejects.toThrow("登录已过期，请重新登录后继续创作。");
    request.mockResolvedValueOnce({ capabilities: [{ id: "text.generate", available: true }] }).mockImplementationOnce(admit({ state: "failed", reason: "PROVIDER_NOT_CONFIGURED: http://private-provider.example/key=secret" }));
    await expect(requestCanvasReply(input())).rejects.toThrow("文字模型还没有配置，在 backend/.env.local 填好 ORAFO_TEXT_* 后重新运行 npm run dev。");
    expect(postCalls()).toHaveLength(2);
  });
});

describe("canvasAssistantFingerprint", () => {
  it("invalidates a shot proposal when neighboring text, order or linked canon changes", () => {
    const previous = { ...project.shots[0], id: "44444444-4444-4444-8444-444444444446", title: "开门", characters: [project.characters[1].id] };
    const next = { ...project.shots[0], id: "44444444-4444-4444-8444-444444444447", title: "辨认" };
    const distant = { ...project.shots[0], id: "44444444-4444-4444-8444-444444444448", title: "远景" };
    const sequence = { ...project, shots: [previous, project.shots[0], next, distant] };
    const initial = canvasAssistantFingerprint(sequence, project.shots[0].id);
    const changed: Project[] = [
      { ...sequence, shots: [{ ...previous, prompt: "信仍在来客手上" }, project.shots[0], next, distant] },
      { ...sequence, shots: [previous, project.shots[0], { ...next, duration: 4 }, distant] },
      { ...sequence, shots: [previous, project.shots[0], { ...next, movement: "推近" }, distant] },
      { ...sequence, shots: [next, project.shots[0], previous, distant] },
      { ...sequence, shots: [project.shots[0], next, distant] },
      { ...sequence, shots: [{ ...previous, characters: [] }, project.shots[0], next, distant] },
      { ...sequence, characters: [project.characters[0], { ...project.characters[1], prompt: "来客知道信件来源" }] },
    ];
    for (const changedProject of changed) expect(canvasAssistantFingerprint(changedProject, project.shots[0].id)).not.toBe(initial);
    expect(canvasAssistantFingerprint({ ...sequence, shots: [previous, project.shots[0], next, { ...distant, prompt: "远处已读正文更改" }] }, project.shots[0].id)).not.toBe(initial);
    expect(canvasAssistantFingerprint({ ...sequence, shots: [{ ...previous, position: { x: 80, y: 90 }, image: "/different-preview" }, project.shots[0], next, distant] }, project.shots[0].id)).not.toBe(initial);
  });

  it("treats a mode switch as a context change, including the default general mode", () => {
    const initial = canvasAssistantFingerprint(project, project.shots[0].id);
    const withMode = (mode: "general" | "screenwriter" | "director"): Project => ({ ...project, script: { ...project.script, scriptStudio: { mode, section: "outline", issues: [] } } });
    expect(canvasAssistantFingerprint(withMode("general"), project.shots[0].id)).toBe(initial);
    expect(canvasAssistantFingerprint(withMode("screenwriter"), project.shots[0].id)).not.toBe(initial);
    expect(canvasAssistantFingerprint(withMode("director"), project.shots[0].id)).not.toBe(canvasAssistantFingerprint(withMode("screenwriter"), project.shots[0].id));
  });

  it("changes for text, adopted media, selected conversation and any canon available to read tools", () => {
    const initial = canvasAssistantFingerprint(project, project.shots[0].id);
    const changed: Project[] = [
      { ...project, shots: [{ ...project.shots[0], prompt: "新描述" }] },
      { ...project, shots: [{ ...project.shots[0], takeId: "new-take" }] },
      { ...project, shots: [{ ...project.shots[0], messages: [{ role: "user", text: "保留原来的光线" }] }] },
      { ...project, script: { ...project.script, prompt: "新的正典" } },
      { ...project, characters: [{ ...project.characters[0], prompt: "修改的角色设定" }, project.characters[1]] },
      { ...project, scenes: [{ ...project.scenes[0], prompt: "修改的场景设定" }] },
      { ...project, characters: [project.characters[0], { ...project.characters[1], prompt: "远处人物的新设定" }] },
      { ...project, references: [{ entityId: "entity", takeId: "take", assetId: "asset", url: "/adopted-reference" }] },
    ];
    for (const next of changed) expect(canvasAssistantFingerprint(next, project.shots[0].id)).not.toBe(initial);
  });

  it("ignores canvas movement, other node conversations and transient interface state", () => {
    const next = { ...project, updatedAt: 99, favorite: true, characters: [project.characters[0], { ...project.characters[1], messages: [{ role: "user" as const, text: "另一节点继续聊聊" }] }], shots: [{ ...project.shots[0], position: { x: 100, y: 200 } }] };
    expect(canvasAssistantFingerprint(next, project.shots[0].id)).toBe(canvasAssistantFingerprint(project, project.shots[0].id));
  });
});
