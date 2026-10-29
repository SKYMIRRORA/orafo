import { afterEach, describe, expect, it, vi } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { api, OrafoApiError } from "./http";
import { snapshotToProject } from "./mapping";
import { cancelRun, createImageRun, createSpeechRun, createTextRun, createVideoRun, describeFailure, generationBlocker, getCapabilities, getUsage, imagePrompt, imageSize, listRuns, SPEECH_HINT, speechBlocked, videoBlocked, videoControls, type Capability, type RunRow, type Usage } from "./runtime";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const run = (patch: Partial<RunRow> = {}): RunRow => ({ id: ids.run, state: "queued", planRevision: 1, modality: "image", goal: "手绘动画风格。老人拆信", size: "864x1536", scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.shot1] }, result: null, createdAt: "2026-10-14T08:00:00Z", updatedAt: "2026-10-14T08:00:00Z", ...patch });
const input = { id: ids.run, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.shot1, goal: "手绘动画风格。老人拆信", size: "864x1536", referenceAssetIds: [] as string[] };
const offline = () => new OrafoApiError(0, { code: "network", message: "连不上" });

describe("runtime requests", () => {
  afterEach(() => vi.restoreAllMocks());
  it("keeps generic text defaults and only includes explicit bounded text controls", async () => {
    const request = vi.spyOn(api, "request").mockResolvedValue(run());
    const text = { id: ids.run, projectId: ids.project, branchId: ids.branch, goal: "整理方案" };
    await createTextRun(text); expect(request.mock.calls[0][2]).toMatchObject({ budget: { maxSteps: 1 } }); expect(request.mock.calls[0][2]).not.toHaveProperty("text"); expect(request.mock.calls[0][2]).not.toHaveProperty("budget.maxOutputTokens");
    await createTextRun({ ...text, maxOutputTokens: 16384, text: { thinking: "disabled" } });
    expect(request.mock.calls[1][2]).toMatchObject({ budget: { maxSteps: 1, maxOutputTokens: 16384 }, text: { thinking: "disabled" } });
    await expect(createTextRun({ ...text, maxOutputTokens: 16385 })).rejects.toThrow(); expect(request).toHaveBeenCalledTimes(2);
  });

  it("asks for one image per run and sends reference images only when there are some", async () => {
    const request = vi.spyOn(api, "request").mockResolvedValue(run());
    await expect(createImageRun(input)).resolves.toEqual(run());
    await createImageRun({ ...input, referenceAssetIds: [ids.assetRef] });
    const body = { id: ids.run, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.shot1, goal: "手绘动画风格。老人拆信", modality: "image", mode: "delegate", size: "864x1536", budget: { maxSteps: 1, maxImages: 1 } };
    expect(request.mock.calls[0]).toStrictEqual(["POST", "/runtime/runs", body]);
    expect(request.mock.calls[1]).toStrictEqual(["POST", "/runtime/runs", { ...body, referenceAssetIds: [ids.assetRef] }]);
  });

  it("posts a closed imageEdit body and unwraps the accepted run", async () => {
    const created = run();
    const imageEdit = { sourceAssetId: ids.asset, sourceTakeId: ids.take, maskAssetId: ids.assetUpload };
    const request = vi.spyOn(api, "request").mockResolvedValue({ run: created, admission: { state: "accepted" } });
    await expect(createImageRun({ ...input, imageEdit })).resolves.toEqual(created);
    const sent = request.mock.calls[0][2] as { sessionId: string };
    expect(request.mock.calls[0][0]).toBe("POST");
    expect(request.mock.calls[0][1]).toBe("/runtime/runs");
    expect(sent.sessionId).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/);
    expect(sent).toEqual({
      admissionVersion: 1,
      id: ids.run,
      sessionId: sent.sessionId,
      projectId: ids.project,
      branchId: ids.branch,
      targetObjectId: ids.shot1,
      goal: input.goal,
      modality: "image",
      mode: "delegate",
      budget: { maxSteps: 1, maxImages: 1, maxAudio: 0, maxVideos: 0, maxOutputTokens: 500, maxDurationSeconds: 900 },
      size: "864x1536",
      imageEdit,
    });
    expect(Object.keys(sent)).toEqual(["admissionVersion", "id", "sessionId", "projectId", "branchId", "targetObjectId", "goal", "modality", "mode", "budget", "size", "imageEdit"]);
    request.mockRejectedValueOnce(offline());
    await expect(createImageRun({ ...input, imageEdit })).resolves.toEqual(created);
    expect(request.mock.calls[2][2]).toEqual(request.mock.calls[1][2]);
    request.mockResolvedValueOnce({});
    await expect(createImageRun({ ...input, imageEdit })).rejects.toThrow();
  });

  it("resends the same run once after a network failure and never after other errors", async () => {
    const request = vi.spyOn(api, "request").mockResolvedValue(run());
    request.mockRejectedValueOnce(offline());
    await expect(createImageRun(input)).resolves.toEqual(run());
    expect(request).toHaveBeenCalledTimes(2);
    expect(request.mock.calls[1]).toStrictEqual(request.mock.calls[0]);
    request.mockClear();
    request.mockRejectedValueOnce(offline()).mockRejectedValueOnce(offline());
    await expect(createImageRun(input)).rejects.toMatchObject({ status: 0, code: "network" });
    expect(request).toHaveBeenCalledTimes(2);
    request.mockClear();
    request.mockRejectedValueOnce(new OrafoApiError(409, { code: "CAPABILITY_UNAVAILABLE", message: "参考图出图还没有配置" }));
    await expect(createImageRun(input)).rejects.toMatchObject({ code: "CAPABILITY_UNAVAILABLE" });
    expect(request).toHaveBeenCalledTimes(1);
  });

  it("lists runs, reads capabilities and usage, and cancels against the run's plan revision", async () => {
    const usage: Usage = { caps: { images: 80 }, used: { images: 3, videoSeconds: 0, speechSeconds: 0, textTokens: 120 }, project: null };
    const capabilities: Capability[] = [{ id: "image.generate", modality: "image", model: "image-01", available: true }];
    const request = vi.spyOn(api, "request").mockImplementation((async (_method: string, path: string) => {
      if (path.startsWith("/runtime/runs?")) return { runs: [run()] };
      if (path === "/runtime/capabilities") return { capabilities, executionEngine: "temporal" };
      if (path.startsWith("/runtime/usage")) return usage;
      return { receipt: "accepted" };
    }) as unknown as typeof api.request);
    await expect(listRuns(ids.project, ids.branch)).resolves.toEqual([run()]);
    await expect(getCapabilities()).resolves.toEqual(capabilities);
    await expect(getUsage()).resolves.toEqual(usage);
    await getUsage(ids.project);
    await cancelRun(run({ planRevision: 3 }));
    expect(request.mock.calls.map(([method, path]) => [method, path])).toEqual([
      ["GET", `/runtime/runs?projectId=${ids.project}&branchId=${ids.branch}`],
      ["GET", "/runtime/capabilities"],
      ["GET", "/runtime/usage"],
      ["GET", `/runtime/usage?projectId=${ids.project}`],
      ["POST", `/runtime/runs/${ids.run}/inputs`],
    ]);
    expect(request.mock.calls[4][2]).toEqual({ messageId: expect.stringMatching(UUID), kind: "cancel", expectedPlanRevision: 3 });
  });
});

describe("describeFailure", () => {
  it("turns each failure code into a next step without showing the backend message", () => {
    const size = "这个画幅暂不支持出图，换一个画幅再试。";
    const prompt = "画面描述太长或包含不支持的内容，改短一些再生成。";
    const reference = "参考图不可用，换一张或去掉参考图后再试。";
    const unknown = "原请求结果待核对，可能已经计费。只读取原任务回执，不要重复提交或更换任务编号。";
    const output = "模型返回的结果不可用。请先查看原运行回执并处理原因，再明确创建新版本。";
    const cases: [string | undefined, string][] = [
      ["PROVIDER_NOT_CONFIGURED: image channel is missing", "出图模型还没有配置。在 backend/.env.local 填好后重新运行 npm run dev。"],
      ["DEV_CAP_REACHED: 已达到开发期出图上限（80 张）", "已达到开发期图片上限，请核对已用额度与授权后再继续。"],
      ["CONTROL_UNSUPPORTED: 这个画幅暂不支持出图", size],
      ["IMAGE_REFERENCE_SIZE_UNSUPPORTED: 1536x656", size],
      ["IMAGE_REFERENCE_ORIENTATION_UNSUPPORTED: portrait", size],
      ["IMAGE_PROMPT_TOO_LONG: 4001 runes", prompt],
      ["IMAGE_REFERENCE_PROMPT_INVALID: blocked", prompt],
      ["IMAGE_REFERENCE_INPUT_INVALID: 参考图不可用：不是本项目的图片", reference],
      ["IMAGE_REFERENCE_CONFIGURATION_INVALID: role", reference],
      ["IMAGE_REFERENCE_CONFIGURATION_CHANGED: model", reference],
      ["CAPABILITY_UNAVAILABLE: 参考图出图还没有配置", "参考图出图还没有配置，去掉参考图即可直接出图。"],
      ["PROVIDER_OUTCOME_UNKNOWN: The request connection ended", unknown],
      ["PROVIDER_RECONCILE_REQUIRED: accepted_pending", unknown],
      ["PROVIDER_OUTCOME_UNKNOWN", unknown],
      ["OUTPUT_DECODE_FAILED: not a png", output],
      ["OUTPUT_SIZE_MISMATCH: 1024x1024", output],
      ["PROVIDER_RESPONSE_INVALID: http://10.0.0.1:8799 said no", output],
      ["PROVIDER_RESPONSE_INCOMPLETE: no data", output],
      ["REQUEST_INVALID: size", "请求参数不正确。请先查看原运行回执并核对参数，再明确创建新版本。"],
      ["network: ", "暂时连不上服务。请先核对原任务状态，不要重复提交。"],
      ["GATEWAY_TIMEOUT: http://10.0.0.1:8799 timed out", "生成未完成（GATEWAY_TIMEOUT）。请先查看原运行回执并处理原因，再明确创建新版本。"],
      ["上游返回了错误", "生成未完成。请先查看原运行回执并处理原因，再明确创建新版本。"],
      ["", "生成未完成。请先查看原运行回执并处理原因，再明确创建新版本。"],
      [undefined, "生成未完成。请先查看原运行回执并处理原因，再明确创建新版本。"],
    ];
    for (const [reason, text] of cases) expect(describeFailure(reason), String(reason)).toBe(text);
  });
});

describe("speech runs", () => {
  afterEach(() => vi.restoreAllMocks());
  const voice = "capability-voice";
  const capabilities: Capability[] = [{ id: "audio.tts", modality: "speech", available: true, parameters: { voice: { default: voice }, language: { default: "Chinese" } } }];
  const speechInput = (shots: { id: string; line: string }[], shotId: string) => ({ id: ids.run, projectId: ids.project, branchId: ids.branch, shots, shotId, capabilities });

  it("does not call for an empty line, and a redo sends only that shot's line", async () => {
    const request = vi.spyOn(api, "request").mockResolvedValue(run({ modality: "speech", goal: "第二句", size: undefined }));
    await createSpeechRun(speechInput([{ id: ids.shot1, line: "" }, { id: ids.shot2, line: "第二句" }], ids.shot1));
    await createSpeechRun(speechInput([{ id: ids.shot1, line: "   \n" }, { id: ids.shot2, line: "第二句" }], ids.shot1));
    await createSpeechRun(speechInput([{ id: ids.shot1, line: "字".repeat(601) }, { id: ids.shot2, line: "第二句" }], ids.shot1));
    expect(request).not.toHaveBeenCalled();

    const shots = [{ id: ids.shot1, line: "第一句" }, { id: ids.shot2, line: "第二句" }];
    await expect(createSpeechRun(speechInput(shots, ids.shot2))).resolves.toMatchObject({ modality: "speech" });
    expect(request).toHaveBeenCalledTimes(1);
    expect(request.mock.calls[0]).toEqual(["POST", "/runtime/runs", {
      id: ids.run,
      projectId: ids.project,
      branchId: ids.branch,
      targetObjectId: ids.shot2,
      goal: "第二句",
      modality: "speech",
      mode: "delegate",
      budget: { maxSteps: 1, maxAudio: 1 },
      speech: { text: "第二句", voice, language: "Chinese" },
    }]);
    expect(request.mock.calls[0][2]).not.toHaveProperty("video");
    await createSpeechRun({ ...speechInput(shots, ids.shot2), language: "English" });
    expect(request.mock.calls[1][2]).toMatchObject({ speech: { text: "第二句", voice, language: "English" } });
  });

  it("disables speech when audio.tts is missing or unavailable", () => {
    expect(speechBlocked(undefined)).toBe(SPEECH_HINT);
    expect(speechBlocked([])).toBe(SPEECH_HINT);
    expect(speechBlocked([{ id: "audio.tts", available: false }])).toBe(SPEECH_HINT);
    expect(speechBlocked(capabilities)).toBeNull();
    expect(SPEECH_HINT).toBe("在 backend/.env.local 填写 ORAFO_TTS_* 后重新运行 npm run dev");
  });
});

describe("video request helpers", () => {
  it("keeps MiniMax-H3 inside 4 to 15 seconds and the ratios it accepts", () => {
    expect(videoControls("16:9", 7, "MiniMax-Hailuo-2.3")).toMatchObject({ durationSeconds: 6, resolution: "768P", ratio: "adaptive", adjustedDuration: true, adjustedRatio: true });
    expect(videoControls("adaptive", 10, "MiniMax-Hailuo-02")).toMatchObject({ durationSeconds: 10, ratio: "adaptive", adjustedDuration: false, adjustedRatio: false });
    expect(videoControls("16:9", 5, "MiniMax-H3")).toEqual({ durationSeconds: 5, resolution: "768P", ratio: "16:9", adjustedRatio: false, adjustedDuration: false });
    expect(videoControls("2.35:1", 2, "MiniMax-H3")).toMatchObject({ durationSeconds: 4, ratio: "16:9", adjustedRatio: true, adjustedDuration: true });
    expect(videoControls("9:16", 30, "MiniMax-H3-Max")).toMatchObject({ durationSeconds: 5, ratio: "9:16", adjustedDuration: true });
    expect(videoControls("16:9", 6, "wan3.0-video")).toMatchObject({ durationSeconds: 6, resolution: "720P" });
    expect(videoControls("16:9", 6, "doubao-seedance-2-5-260628")).toMatchObject({ durationSeconds: 6, resolution: "720p" });
    expect(videoBlocked(undefined)).toContain("ORAFO_VIDEO_");
    expect(videoBlocked([{ id: "video.generate", available: true, model: "MiniMax-H3" }])).toBeNull();
  });

  it("posts one delegated video run and does not post when the channel is closed", async () => {
    const request = vi.spyOn(api, "request").mockResolvedValue(run({ modality: "video" }));
    const capabilities: Capability[] = [{ id: "video.generate", available: true, model: "MiniMax-H3" }];
    await expect(createVideoRun({ id: ids.run, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.shot1, goal: "雪夜门口", ratio: "16:9", durationSeconds: 5, capabilities })).resolves.toMatchObject({ modality: "video" });
    expect(request.mock.calls[0][2]).toMatchObject({ modality: "video", mode: "delegate", budget: { maxSteps: 1, maxVideos: 1 }, video: { durationSeconds: 5, resolution: "768P", ratio: "16:9" } });
    request.mockClear();
    await expect(createVideoRun({ id: ids.run, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.shot1, goal: "雪夜门口", ratio: "16:9", durationSeconds: 5, capabilities: [] })).resolves.toBeNull();
    expect(request).not.toHaveBeenCalled();
  });
});

describe("image request helpers", () => {
  const { project } = snapshotToProject(snapshotFixture());
  const withShot = (prompt: string, title = "01") => ({ ...project, shots: project.shots.map((s) => (s.id === ids.shot3 ? { ...s, prompt, title } : s)) });

  it("picks the image size from the project ratio and always draws characters at 3:4", () => {
    const ratios = ["16:9", "9:16", "1:1", "4:3", "3:4", "4:5", "2.35:1"];
    expect(Object.fromEntries(ratios.map((ratio) => [ratio, imageSize(ratio, "shot")]))).toEqual({ "16:9": "1536x864", "9:16": "864x1536", "1:1": "1024x1024", "4:3": "1152x864", "3:4": "864x1152", "4:5": "1024x1280", "2.35:1": "1536x656" });
    expect(imageSize("2.35:1", "scene")).toBe("1536x656");
    expect(ratios.map((ratio) => imageSize(ratio, "character"))).toEqual(Array(7).fill("864x1152"));
    expect(imageSize("free", "shot")).toBe("1536x864");
    expect(imageSize("constructor", "scene")).toBe("1536x864");
  });

  it("builds the prompt from the style, the kind of card and its description", () => {
    expect(imagePrompt(project, ids.char1)).toBe("手绘动画风格。人物设定图，白发，穿灰色毛衣");
    expect(imagePrompt(project, ids.scene)).toBe("手绘动画风格。场景设定图，黄昏");
    expect(imagePrompt(project, ids.shot1)).toBe("手绘动画风格。老人拆信");
    const planned = imagePrompt(withShot("画面方案：25宫格连贯分镜\n炉前等人"), ids.shot3);
    expect(planned).toContain("5 行 5 列");
    expect(planned).toContain("画面内容：炉前等人");
    expect(planned.match(/画面方案/g)).toBeNull();
    expect(imagePrompt(project, ids.char2)).toBe("手绘动画风格。人物设定图，邮差");
    expect(imagePrompt(withShot("  \n", "回信"), ids.shot3)).toBe("手绘动画风格。回信");
    expect(imagePrompt(withShot(" \n", "  "), ids.shot3)).toBe("");
    expect(imagePrompt(project, "missing")).toBe("");
    const long = imagePrompt(withShot("😀".repeat(2000)), ids.shot3);
    expect(Array.from(long)).toHaveLength(1500);
    expect(long.startsWith("手绘动画风格。😀")).toBe(true);
  });

  it("says why generation is blocked", () => {
    const caps = (generate: boolean, multireference: boolean): Capability[] => [
      { id: "image.generate", modality: "image", model: "image-01", available: generate },
      { id: "image.multireference", modality: "image", available: multireference },
    ];
    expect(generationBlocker(undefined, { references: 2 })).toBeNull();
    expect(generationBlocker(caps(false, true), { references: 0 })).toBe("出图模型还没有配置：在 backend/.env.local 填好 ORAFO_IMAGE_* 后重新运行 npm run dev");
    expect(generationBlocker([], { references: 0 })).toBe("出图模型还没有配置：在 backend/.env.local 填好 ORAFO_IMAGE_* 后重新运行 npm run dev");
    expect(generationBlocker(caps(true, false), { references: 1 })).toBe("参考图出图还没有配置；去掉参考图即可直接出图");
    expect(generationBlocker(caps(true, false), { references: 0 })).toBeNull();
    expect(generationBlocker(caps(true, true), { references: 3 })).toBeNull();
  });
});
