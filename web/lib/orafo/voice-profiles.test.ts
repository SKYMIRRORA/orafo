import { beforeEach, describe, expect, it, vi } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { api, OrafoApiError } from "./http";
import { getSnapshot } from "./projects";
import { ANCHOR_TAG, ANCHOR_TAGS, inspectAnchorOperation, listAnchorOperations, type AnchorContext, type AnchorSnapshot } from "./workspace-anchors";
import { adoptVoiceSample, cancelVoiceAudition, createVoiceVersion, initializeVoiceProfile, saveVoiceSample, startVoiceAudition, type VoiceState } from "./voice-profiles";
vi.mock("./projects", () => ({ getSnapshot: vi.fn() }));
vi.mock("./http", async original => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn() } }));
const ctx: AnchorContext = { session: { role: "owner", csrfToken: "test", user: { id: ids.char1, name: "测试", role: "owner" }, workspace: { id: ids.char2, name: "测试", role: "owner" } }, projectId: ids.project, branchId: ids.branch };
let state: VoiceState;
const request = vi.mocked(api.request); const writes = () => request.mock.calls.filter(([method]) => method === "POST");
beforeEach(() => {
  const values = new Map<string, string>(); vi.stubGlobal("localStorage", { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => values.set(key, value) });
  const snapshot = snapshotFixture() as AnchorSnapshot; snapshot.entities = snapshot.entities.filter(entity => entity.id !== ids.note);
  snapshot.entities.push({ id: ids.note, type: "audio", title: "林舟声线", content: "谨慎而克制的成年男声", revision: 3, properties: { tags: [ANCHOR_TAG, ANCHOR_TAGS.voice] } });
  vi.mocked(getSnapshot).mockReset().mockResolvedValue(snapshot);
  state = { catalog: { available: true, provider: "dashscope", model: "qwen3-tts-flash", voices: ["Cherry", "Ethan"], defaultVoice: "Ethan" }, speechDocument: { id: ids.hidden, entityId: ids.note, revision: 4, document: { schemaVersion: 1, voices: [{ id: ids.rel, roleId: ids.char1, version: 1, name: "林舟", provider: "dashscope", model: "qwen3-tts-flash", voice: "Ethan", language: "Chinese" }], segments: [{ id: ids.shot1, text: "请把这封信送到渡口。", contentRevision: 2, voiceVersionId: ids.rel, pauseAfterMs: 120, locked: false }] } }, candidates: [{ id: ids.take, revision: 2, assetId: ids.asset, mimeType: "audio/wav", durationMs: 1500, url: `/api/v1/assets/${ids.asset}/file`, provenance: { kind: "speech_segment", speechDocumentId: ids.hidden, speechSegmentId: ids.shot1, speechDigest: "current-digest" } }], segmentStates: [{ id: ids.shot1, current: false, digest: "current-digest" }] };
  request.mockReset().mockImplementation((async (method: string, path: string, body?: unknown) => {
    if (method === "GET" && path.startsWith("/runtime/speech-documents?")) return state;
    if (method === "POST" && path.endsWith("/commands")) return { commandId: (body as any).commandId, projectRevision: 5, revisions: {} };
    if (method === "POST" && path === "/runtime/runs") return { id: (body as any).id, modality: "speech", state: "queued", scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.note] } };
    return {};
  }) as typeof api.request);
});
describe("real system voice profiles", () => {
  it("initializes a native audio document without generating a sample", async () => {
    state.speechDocument = null; await initializeVoiceProfile(ctx, ids.note);
    expect(writes()[0][2]).toMatchObject({ type: "speech.initialize", payload: { entityId: ids.note }, expectedRevisions: { [ids.note]: 3 } }); expect(writes()).toHaveLength(1);
  });
  it("creates an immutable system voice version from the actual catalog", async () => {
    const original = structuredClone(state.speechDocument);
    await createVoiceVersion(ctx, ids.note, { revision: 4, name: "林舟新读法", voice: "Cherry", language: "Chinese", roleId: ids.char1 });
    expect(writes()[0][2]).toMatchObject({ type: "speech.voice.create", expectedRevisions: { [ids.hidden]: 4 }, payload: { id: ids.hidden, voice: { roleId: ids.char1, provider: "dashscope", model: "qwen3-tts-flash", voice: "Cherry", language: "Chinese" } } });
    expect(state.speechDocument).toEqual(original); expect(writes()).toHaveLength(1);
  });
  it("does not invent a catalog or dispatch samples when the provider is unavailable", async () => {
    state.catalog.available = false;
    await expect(createVoiceVersion(ctx, ids.note, { revision: 4, name: "配置", voice: "Ethan", language: "Chinese" })).rejects.toThrow("尚未配置");
    await expect(startVoiceAudition(ctx, ids.note, ids.shot1, 4)).rejects.toThrow("先保存可用声线"); expect(writes()).toHaveLength(0);
  });
  it("refuses a stale document or a voice outside the real catalog", async () => {
    await expect(createVoiceVersion(ctx, ids.note, { revision: 3, name: "旧稿", voice: "Ethan", language: "Chinese" })).rejects.toThrow("文档已更新");
    await expect(createVoiceVersion(ctx, ids.note, { revision: 4, name: "假克隆", voice: "uploaded-voice", language: "Chinese" })).rejects.toThrow("不能替换供应商"); expect(writes()).toHaveLength(0);
  });
  it("saves the chosen sample while preserving all other saved segments", async () => {
    state.speechDocument!.document.segments.push({ id: ids.shot2, text: "另一句话保持。", contentRevision: 7, voiceVersionId: ids.rel, pauseAfterMs: 300, locked: false });
    await saveVoiceSample(ctx, ids.note, { revision: 4, segmentId: ids.shot1, voiceVersionId: ids.rel, text: "请在十点前把信交给守灯人。" });
    expect(writes()[0][2]).toMatchObject({ type: "speech.save", expectedRevisions: { [ids.hidden]: 4 }, payload: { segments: [{ id: ids.shot1, text: "请在十点前把信交给守灯人。", voiceVersionId: ids.rel, pauseAfterMs: 120 }, { id: ids.shot2, text: "另一句话保持。", voiceVersionId: ids.rel, pauseAfterMs: 300 }] } });
  });
  it("submits exactly one saved speechSegment, preserving its identity before POST", async () => {
    await startVoiceAudition(ctx, ids.note, ids.shot1, 4);
    const body = writes()[0][2] as any;
    expect(body).toMatchObject({ targetObjectId: ids.note, modality: "speech", mode: "delegate", goal: "请把这封信送到渡口。", speechSegment: { documentId: ids.hidden, segmentId: ids.shot1, expectedContentRevision: 2, voiceVersionId: ids.rel }, budget: { maxSteps: 1, maxAudio: 1, maxImages: 0, maxVideos: 0 } });
    expect(body).not.toHaveProperty("speech"); expect(listAnchorOperations(ctx)[0]).toMatchObject({ id: body.id, kind: "voice-run", state: "running" });
    await expect(startVoiceAudition(ctx, ids.note, ids.shot1, 4)).rejects.toThrow("已有试听任务"); expect(writes()).toHaveLength(1);
  });
  it("retains an uncertain paid request and recovers it only with GET", async () => {
    request.mockImplementationOnce((async () => state) as typeof api.request).mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "private" }));
    await expect(startVoiceAudition(ctx, ids.note, ids.shot1, 4)).rejects.toThrow("结果待核对");
    const operation = listAnchorOperations(ctx)[0]; expect(operation.state).toBe("unknown");
    request.mockResolvedValueOnce({ id: operation.id, modality: "speech", state: "succeeded", scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.note] } });
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("试听已完成"); expect(writes()).toHaveLength(1);
  });
  it("does not dispatch a saved voice that the current catalog no longer supports", async () => {
    state.catalog.voices = ["Cherry"];
    await expect(startVoiceAudition(ctx, ids.note, ids.shot1, 4)).rejects.toThrow("先保存可用声线");
    expect(writes()).toHaveLength(0);
  });
  it("rejects a different branch on run recovery and cancellation without another POST", async () => {
    await startVoiceAudition(ctx, ids.note, ids.shot1, 4);
    const operation = listAnchorOperations(ctx)[0];
    const other = { id: operation.id, modality: "speech", state: "running", planRevision: 2, scope: { projectId: ids.project, branchId: ids.char1, objectIds: [ids.note] } };
    request.mockResolvedValueOnce(other);
    await expect(inspectAnchorOperation(ctx, operation)).rejects.toThrow("来源无法核对");
    request.mockResolvedValueOnce(other);
    await expect(cancelVoiceAudition(ctx, operation)).rejects.toThrow("没有取消其他");
    expect(writes()).toHaveLength(1);
  });
  it("adopts only the current segment digest through speech.adopt and never take.select", async () => {
    state.candidates[0].provenance!.speechDigest = "old";
    await expect(adoptVoiceSample(ctx, ids.note, ids.shot1, ids.take, 4)).rejects.toThrow("仅供试听");
    state.candidates[0].provenance!.speechDigest = "current-digest";
    await adoptVoiceSample(ctx, ids.note, ids.shot1, ids.take, 4);
    expect(writes()[0][2]).toMatchObject({ type: "speech.adopt", expectedRevisions: { [ids.hidden]: 4, [ids.take]: 2 }, payload: { id: ids.hidden, segmentId: ids.shot1, takeId: ids.take } });
    expect(writes()).toHaveLength(1);
  });
});
