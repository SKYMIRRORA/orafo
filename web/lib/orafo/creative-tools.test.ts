import { describe, expect, it, vi } from "vitest";
import { CREATIVE_TOOLS, CREATIVE_TOOL_IDS, CreativeToolNotSubmittedError, CreativeToolOutcomeUnknownError, buildCreativeToolPlan, claimCreativeToolOperation, createCreativeToolRequest, creativeToolCapabilityGaps, executeCreativeVideo, getCreativeTool, isProjectCreativeTool, matchCreativeToolReceipt, prepareCreativeToolProject, prepareCreativeVideo, readCreativeToolProject, readCreativeVideo, releaseCreativeToolOperation, validateCreativeToolInput, validateCreativeVideoPreparation, type CreativeToolInput, type CreativeToolPreparationRequest, type CreativeVideoPreparation } from "./creative-tools";
import { OrafoApiError, type Http } from "./http";

const id = (n: number) => `11111111-1111-4111-8111-${String(n).padStart(12, "0")}`;
const original = { sourceProjectId: id(1), sourceBranchId: id(2), sourceEntityId: id(3), referenceAssetId: id(4) };
const valid: CreativeToolInput[] = [
  { profile: "ai-animation", prompt: "一只刺猬在雨夜送信。" },
  { profile: "script-to-animation", script: "场一：小巷\r\n小青：信到了。\r\n（她把信放在门前。）" },
  { profile: "image-to-anime", ...original },
  { profile: "chibi-maker", subject: "头戴绿帽、背邮袋的小刺猬" },
  { profile: "ugc-video", product: "便携保温杯，350毫升" },
  { profile: "ai-ads", product: "手工笔记本", sellingPoints: "可平摊，替换内页" },
  { profile: "ai-film-maker", prompt: "退休邮递员送出最后一封信。" },
  { profile: "ai-influencer", prompt: "第一条介绍城市散步路线的内容", subject: "原创的虚拟城市向导，蓝色短发" },
];

describe("creative tool preparation plans", () => {
  it("covers all ten requested tools with one stable identity per tool", () => {
    expect(CREATIVE_TOOLS.map(tool => tool.id)).toEqual([...CREATIVE_TOOL_IDS]);
    expect(new Set(CREATIVE_TOOLS.map(tool => tool.id)).size).toBe(10);
    expect(CREATIVE_TOOLS.filter(tool => isProjectCreativeTool(tool.id))).toHaveLength(8);
    expect(getCreativeTool("unknown")).toBeUndefined();
  });

  it.each(valid)("builds the $profile request from real profile fields without dispatch flags", input => {
    const plan = buildCreativeToolPlan(input);
    expect(plan.profile).toBe(input.profile);
    expect(plan.title).toBe(getCreativeTool(input.profile)?.name);
    expect(plan.style).toBe(getCreativeTool(input.profile)?.defaultStyle);
    expect(plan.ratio).toBe(getCreativeTool(input.profile)?.defaultRatio);
    expect(plan).not.toHaveProperty("generate");
    expect(plan).not.toHaveProperty("adopt");
    expect(plan).not.toHaveProperty("confirmed");
  });

  it.each(valid)("rejects missing required material for $profile", input => {
    const stripped = { ...input };
    for (const field of getCreativeTool(input.profile)!.fields) if (field.required) delete stripped[field.key];
    expect(validateCreativeToolInput(stripped).success).toBe(false);
  });

  it("keeps the complete existing screenplay and separates production instructions", () => {
    const script = "  场一：院门\r\n阿宁：回来了。\n\n" + "她把旧伞放到墙边。\n".repeat(1200) + "最后：灯熄灭。  ";
    expect(script.length).toBeGreaterThan(4000);
    const result = buildCreativeToolPlan({ profile: "script-to-animation", script, prompt: "只改变视觉风格，不改对白和结尾。" });
    expect(result.script).toBe(script);
    expect(result.prompt).toBe("只改变视觉风格，不改对白和结尾。");
    expect(result.prompt).not.toContain("灯熄灭");
  });

  it("refuses oversized material instead of silently truncating it", () => {
    expect(validateCreativeToolInput({ profile: "script-to-animation", script: "字".repeat(20001) }).success).toBe(false);
    expect(validateCreativeToolInput({ profile: "ai-animation", prompt: "字".repeat(2001) }).success).toBe(false);
  });

  it.each(["sourceProjectId", "sourceBranchId", "sourceEntityId", "referenceAssetId"] as const)("requires original image identity %s", key => {
    const input: CreativeToolInput = { profile: "image-to-anime", ...original };
    delete input[key];
    expect(validateCreativeToolInput(input).success).toBe(false);
  });

  it.each(["file:///C:/private.png", "https://example.com/image.png", "data:image/png;base64,AAAA", "123"])("does not accept %s as a reference asset", referenceAssetId => {
    expect(validateCreativeToolInput({ profile: "image-to-anime", ...original, referenceAssetId }).success).toBe(false);
  });

  it.each(["generate", "autoAdopt", "quoteToken", "runId", "confirm", "requestId"])("refuses a hidden %s field", key => {
    expect(validateCreativeToolInput({ profile: "ai-animation", prompt: "小猫回家", [key]: true }).success).toBe(false);
  });

  it("keeps optional product facts distinct rather than mixing them into user prose", () => {
    const plan = buildCreativeToolPlan({ profile: "ai-ads", product: "白色帆布袋", sellingPoints: "棉质、内袋", audience: "通勤的人", callToAction: "了解更多", prompt: "雨后街头的轻快节奏" });
    expect(plan).toMatchObject({ product: "白色帆布袋", sellingPoints: "棉质、内袋", audience: "通勤的人", callToAction: "了解更多", prompt: "雨后街头的轻快节奏" });
  });

  it("omits hidden form duration defaults for still-image requests", () => {
    expect(buildCreativeToolPlan({ profile: "chibi-maker", subject: "小刺猬", durationSeconds: 30 }).durationSeconds).toBeUndefined();
    expect(buildCreativeToolPlan({ profile: "image-to-anime", ...original, durationSeconds: 30 }).durationSeconds).toBeUndefined();
  });

  it("refuses to prepare video enhancements through an unrelated project creation route", () => {
    expect(() => buildCreativeToolPlan({ profile: "video-smoothing" })).toThrow("专用处理入口");
    expect(() => buildCreativeToolPlan({ profile: "video-upscaler" })).toThrow("专用处理入口");
  });

  it("reports missing capabilities without claiming unavailable stages can execute", () => {
    const tool = getCreativeTool("ugc-video")!;
    expect(creativeToolCapabilityGaps(tool)).toEqual(["text.generate", "image.generate", "video.generate", "audio.tts"]);
    expect(creativeToolCapabilityGaps(tool, [{ id: "text.generate", available: true }, { id: "image.generate", available: false }, { id: "video.generate", available: true }, { id: "audio.tts", available: true }])).toEqual(["image.generate"]);
    expect(creativeToolCapabilityGaps(getCreativeTool("image-to-anime")!, [{ id: "image.edit", available: true }])).toEqual(["image.multireference"]);
  });
});

const prepared = (pending: CreativeToolPreparationRequest) => ({
  schemaVersion: 1, operationId: pending.operationId, profile: pending.profile, projectId: pending.sourceProjectId ?? id(10), branchId: pending.sourceBranchId ?? id(11), targetEntityId: id(12), state: "prepared", steps: [{ id: "review", label: "核对原文", action: "review", entityId: id(12), status: "ready" }], generationPrompt: "由固定配方构建的制作要求", ...(pending.referenceAssetId ? { referenceAssetId: pending.referenceAssetId } : {}), request: { ...pending },
});
const transport = (request: ReturnType<typeof vi.fn>) => ({ request } as unknown as Pick<Http, "request">);

describe("creative tool original-operation recovery", () => {
  it("submits a valid structured preparation once and verifies the original operation", async () => {
    const pending = createCreativeToolRequest(valid[0], id(20));
    const request = vi.fn().mockResolvedValue(prepared(pending));
    await expect(prepareCreativeToolProject(pending, transport(request))).resolves.toMatchObject({ operationId: id(20), projectId: id(10), state: "prepared" });
    expect(request.mock.calls).toEqual([["POST", "/creative-tools/projects", pending]]);
  });

  it("recovers a lost POST response by reading the same operation without creating another project", async () => {
    const pending = createCreativeToolRequest(valid[0], id(20));
    const request = vi.fn().mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "lost response" })).mockResolvedValueOnce(prepared(pending));
    await expect(prepareCreativeToolProject(pending, transport(request))).resolves.toMatchObject({ operationId: id(20) });
    expect(request.mock.calls).toEqual([["POST", "/creative-tools/projects", pending], ["GET", `/creative-tools/projects/${id(20)}`]]);
  });

  it("keeps an unknown original operation when neither write response nor read is visible", async () => {
    const pending = createCreativeToolRequest(valid[0], id(20));
    const request = vi.fn().mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "lost response" })).mockRejectedValueOnce(new OrafoApiError(404, { code: "not_found", message: "missing" }));
    await expect(prepareCreativeToolProject(pending, transport(request))).rejects.toMatchObject({ name: "CreativeToolOutcomeUnknownError", operationId: id(20) });
    expect(request).toHaveBeenCalledTimes(2);
    expect(request.mock.calls.filter(call => call[0] === "POST")).toHaveLength(1);
  });

  it("retains a definite validation rejection if the original read confirms no receipt", async () => {
    const pending = createCreativeToolRequest(valid[0], id(20));
    const error = new OrafoApiError(422, { code: "invalid_input", message: "invalid input" });
    const request = vi.fn().mockRejectedValueOnce(error).mockRejectedValueOnce(new OrafoApiError(404, { code: "not_found", message: "missing" }));
    await expect(prepareCreativeToolProject(pending, transport(request))).rejects.toMatchObject({ name: "CreativeToolNotSubmittedError", operationId: id(20), stage: "prepare", cause: error });
  });

  it("recovers an original project whose material command has not completed without inventing saved content", async () => {
    const pending = createCreativeToolRequest(valid[0], id(20));
    const response = { schemaVersion: 1, operationId: id(20), profile: "", projectId: id(10), branchId: id(11), targetEntityId: "", state: "requires_input", steps: [], generationPrompt: "", request: { operationId: "", profile: "" } };
    const request = vi.fn().mockResolvedValue(response);
    await expect(readCreativeToolProject(pending, transport(request))).resolves.toMatchObject({ projectId: id(10), branchId: id(11), state: "requires_input", targetEntityId: "", generationPrompt: "", steps: [] });
    expect(request.mock.calls).toEqual([["GET", `/creative-tools/projects/${id(20)}`]]);
  });

  it("never clears an uncertain prepare merely because permission hides its receipt", async () => {
    const pending = createCreativeToolRequest(valid[0], id(20));
    const request = vi.fn().mockRejectedValueOnce(new OrafoApiError(403, { code: "forbidden", message: "write denied" })).mockRejectedValueOnce(new OrafoApiError(403, { code: "forbidden", message: "read denied" }));
    await expect(prepareCreativeToolProject(pending, transport(request))).rejects.toBeInstanceOf(CreativeToolOutcomeUnknownError);
  });

  it.each(["operationId", "profile", "projectId", "branchId", "referenceAssetId"])("rejects image-reference receipt drift in %s", key => {
    const pending = createCreativeToolRequest(valid[2], id(20));
    const receipt = { ...prepared(pending), [key]: key === "profile" ? "chibi-maker" : id(99) };
    expect(() => matchCreativeToolReceipt(receipt, pending)).toThrow(CreativeToolOutcomeUnknownError);
  });

  it("rejects a receipt that changes submitted source material", () => {
    const pending = createCreativeToolRequest(valid[1], id(20));
    const receipt = prepared(pending);
    receipt.request.script = "被改写的结局";
    expect(() => matchCreativeToolReceipt(receipt, pending)).toThrow(CreativeToolOutcomeUnknownError);
  });

  it("accepts Go omitempty serialization of an empty optional prompt without weakening source matching", () => {
    const pending = createCreativeToolRequest(valid[3], id(20));
    const receipt = prepared(pending);
    const { prompt: _prompt, ...request } = receipt.request;
    expect(matchCreativeToolReceipt({ ...receipt, request }, pending)).toMatchObject({ operationId: id(20), profile: "chibi-maker" });
  });

  it("uses GET alone when the user reopens an existing operation", async () => {
    const pending = createCreativeToolRequest(valid[1], id(20));
    const request = vi.fn().mockResolvedValue(prepared(pending));
    await readCreativeToolProject(pending, transport(request));
    expect(request.mock.calls).toEqual([["GET", `/creative-tools/projects/${id(20)}`]]);
  });

  it("does not send a malformed operation or hidden dispatch fields", async () => {
    const pending = { ...createCreativeToolRequest(valid[0], id(20)), generate: true };
    const request = vi.fn();
    await expect(prepareCreativeToolProject(pending, transport(request))).rejects.toThrow();
    expect(request).not.toHaveBeenCalled();
  });
});

describe("cross-window creative operation journals", () => {
  function environment() {
    const values = new Map<string, string>();
    const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); }, removeItem: (key: string) => { values.delete(key); } };
    const tails = new Map<string, Promise<unknown>>();
    const request = (name: string, _options: unknown, callback: () => unknown) => {
      const previous = tails.get(name) ?? Promise.resolve();
      const current = previous.catch(() => {}).then(callback);
      tails.set(name, current);
      return current;
    };
    return { storage, locks: { request: request as LockManager["request"] } };
  }
  const key = "orafo:creative-tools:v1:workspace:user:ai-animation";

  it("allows only one tab to claim an empty journal even when both submissions start together", async () => {
    const env = environment();
    const attempts = await Promise.allSettled([claimCreativeToolOperation(key, { operationId: id(20) }, env), claimCreativeToolOperation(key, { operationId: id(21) }, env)]);
    expect(attempts.filter(attempt => attempt.status === "fulfilled")).toHaveLength(1);
    expect(attempts.filter(attempt => attempt.status === "rejected")).toHaveLength(1);
    expect(JSON.parse(env.storage.getItem(key)!)).toEqual({ operationId: id(20) });
  });

  it("does not release another tab's saved identity", async () => {
    const env = environment();
    await claimCreativeToolOperation(key, { operationId: id(20) }, env);
    await expect(releaseCreativeToolOperation(key, id(21), env)).rejects.toThrow("已保留");
    expect(JSON.parse(env.storage.getItem(key)!)).toEqual({ operationId: id(20) });
  });

  it("compares the actual image Run identity instead of the shared preparation identity", async () => {
    const env = environment();
    await claimCreativeToolOperation(key, { operationId: id(20), runId: id(30) }, env);
    await expect(releaseCreativeToolOperation(key, id(20), env)).rejects.toThrow();
    await expect(releaseCreativeToolOperation(key, id(30), env)).resolves.toBe(true);
    expect(env.storage.getItem(key)).toBeNull();
  });

  it("leaves malformed journal data intact instead of guessing which request it belongs to", async () => {
    const env = environment();
    env.storage.setItem(key, "not JSON");
    await expect(releaseCreativeToolOperation(key, id(20), env)).rejects.toThrow();
    expect(env.storage.getItem(key)).toBe("not JSON");
  });

  it("refuses a write without real browser locks instead of falling back to a racy local-storage lease", async () => {
    const env = environment();
    vi.stubGlobal("navigator", {});
    try { await expect(claimCreativeToolOperation(key, { operationId: id(20) }, { storage: env.storage })).rejects.toThrow("暂不能安全提交"); }
    finally { vi.unstubAllGlobals(); }
    expect(env.storage.getItem(key)).toBeNull();
  });
});

describe("creative video enhancement admission", () => {
  const video: CreativeVideoPreparation = { projectId: id(1), branchId: id(2), operationId: id(20), sourceAssetId: id(4), kind: "video-smoothing", targetFps: 60 };
  const facts = { width: 640, height: 360, frames: 60, fpsNumerator: 30, fpsDenominator: 1, durationMs: 2000, audioStreams: 0 };
  const receipt = () => ({ id: id(20), projectId: id(1), branchId: id(2), actorId: id(7), workspaceId: id(8), kind: "video-smoothing", state: "prepared", digest: "a".repeat(64), source: { assetId: id(4), takeId: id(5), entityId: id(6), projectId: id(1), branchId: id(2) }, sourceFacts: facts, targetFps: 60, engine: "RIFE", profileDigest: "b".repeat(64), createdAt: "2026-10-21T00:00:00Z", updatedAt: "2026-10-21T00:00:00Z" });

  it("prepares only the authorized original video and preserves its operation ID", async () => {
    const request = vi.fn().mockResolvedValue(receipt());
    await expect(prepareCreativeVideo(video, transport(request))).resolves.toMatchObject({ id: id(20), state: "prepared" });
    const { projectId: _projectId, ...body } = video;
    expect(request.mock.calls).toEqual([["POST", `/projects/${id(1)}/video-enhancements/prepare`, body]]);
  });

  it.each([
    { ...video, targetFps: undefined },
    { ...video, scale: 2 },
    { ...video, sourceAssetId: "C:/private.mp4" },
    { ...video, sourceAssetId: "https://example.com/video.mp4" },
    { ...video, kind: "video-upscaler", targetFps: undefined },
  ])("does not admit an incomplete or unsafe video processing request", async input => {
    const request = vi.fn();
    expect(() => validateCreativeVideoPreparation(input)).toThrow();
    await expect(prepareCreativeVideo(input as CreativeVideoPreparation, transport(request))).rejects.toThrow();
    expect(request).not.toHaveBeenCalled();
  });

  it("requires a confirmed digest before starting processing", async () => {
    const request = vi.fn().mockResolvedValue({ ...receipt(), state: "running" });
    await executeCreativeVideo(video, "a".repeat(64), transport(request));
    expect(request.mock.calls).toEqual([["POST", `/projects/${id(1)}/video-enhancements/${id(20)}/execute`, { branchId: id(2), expectedDigest: "a".repeat(64) }]]);
  });

  it("uses a read instead of a second execute after the response is lost", async () => {
    const request = vi.fn().mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "lost" })).mockResolvedValueOnce({ ...receipt(), state: "running" });
    await executeCreativeVideo(video, "a".repeat(64), transport(request));
    expect(request.mock.calls).toEqual([["POST", `/projects/${id(1)}/video-enhancements/${id(20)}/execute`, { branchId: id(2), expectedDigest: "a".repeat(64) }], ["GET", `/projects/${id(1)}/video-enhancements/${id(20)}?branchId=${id(2)}`]]);
  });

  it.each(["projectId", "branchId", "sourceAssetId", "digest"])("rejects video %s drift during original-operation recovery", async key => {
    const changed = key === "sourceAssetId" ? { ...receipt(), source: { ...receipt().source, assetId: id(99) } } : { ...receipt(), [key]: key === "digest" ? "c".repeat(64) : id(99) };
    const request = vi.fn().mockResolvedValue(changed);
    if (key === "digest") await expect(executeCreativeVideo(video, "a".repeat(64), transport(request))).rejects.toBeInstanceOf(CreativeToolOutcomeUnknownError);
    else await expect(readCreativeVideo(video, transport(request))).rejects.toBeInstanceOf(CreativeToolOutcomeUnknownError);
  });

  it("does not describe a succeeded status without an actual output file as complete", async () => {
    const request = vi.fn().mockResolvedValue({ ...receipt(), state: "succeeded" });
    await expect(readCreativeVideo(video, transport(request))).rejects.toBeInstanceOf(CreativeToolOutcomeUnknownError);
  });
});
