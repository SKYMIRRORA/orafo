import { describe, expect, it } from "vitest";
import { connectionReceipts, getLocalTool, LOCAL_CONNECTION_TOOLS, LOCAL_TOOLS, localToolInput, localToolRatios } from "./local-tool-catalog";
import { createProject } from "@/lib/studio";

describe("local tool project preparation", () => {
  it("gives every real tool and connection purpose tags", () => {
    for (const tool of [...LOCAL_TOOLS, ...LOCAL_CONNECTION_TOOLS]) {
      expect(tool.tags?.length, tool.id).toBeGreaterThan(0);
      expect(new Set(tool.tags).size, tool.id).toBe(tool.tags?.length);
      expect(tool.tags?.every(tag => tag.trim() === tag && tag.length > 0), tool.id).toBe(true);
    }
    expect(getLocalTool("video-smoothing")?.tags).toContain("视频处理");
    expect(getLocalTool("service-audio")?.tags).toContain("声音");
    expect(LOCAL_TOOLS.filter(tool => !tool.disabledReason)).toHaveLength(13);
  });

  it("routes source-bound tools to dedicated forms instead of generic project preparation", () => {
    expect(new Set(LOCAL_TOOLS.map(tool => tool.id)).size).toBe(13);
    expect(LOCAL_TOOLS.filter(tool => !tool.requiresDedicatedFlow)).toHaveLength(8);
    for (const id of ["video-smoothing", "video-upscaler", "characters", "ugc-lipsync", "layer-animation"]) {
      const tool = getLocalTool(id)!;
      expect(tool.disabledReason).toBeUndefined();
      expect(tool.requiresDedicatedFlow).toBe(true);
      expect(() => localToolInput(tool, { title: "测试", prompt: "材料" })).toThrow("专用表单");
    }
    expect(getLocalTool("missing")).toBeUndefined();
  });

  it("keeps the full user prompt unchanged without adding the template hint", () => {
    const tool = getLocalTool("ai-animation")!;
    const prompt = "  第一行\r\n第二行包含原话。\n保留末尾空格  ";
    expect(localToolInput(tool, { title: " 动画准备 ", prompt })).toEqual({ title: "动画准备", prompt, kind: "agent", style: "手绘动画", ratio: "16:9" });
  });

  it("rejects excessive title or prompt rather than silently truncating the source", () => {
    const tool = getLocalTool("ai-film-maker")!;
    expect(() => localToolInput(tool, { title: "名".repeat(61), prompt: "故事" })).toThrow("60");
    expect(() => localToolInput(tool, { title: "短片", prompt: "字".repeat(4001) })).toThrow("4000");
    expect(() => localToolInput(tool, { title: "   ", prompt: "故事" })).toThrow("名称");
    const result = localToolInput(tool, { title: "名".repeat(60), prompt: "字".repeat(4000) });
    expect(result.title).toHaveLength(60);
    expect(result.prompt).toHaveLength(4000);
  });

  it("requires a real upload value for image reference and preserves it for the host upload flow", () => {
    const tool = getLocalTool("image-to-anime")!;
    for (const cover of [undefined, "", "photo.png", "https://example.com/photo.png"]) {
      expect(() => localToolInput(tool, { title: "参考画面", prompt: "保留五官", cover })).toThrow("参考图片原件");
    }
    const cover = "data:image/png;base64,iVBORw0KGgo=";
    expect(localToolInput(tool, { title: "参考画面", prompt: "保留五官", cover })).toMatchObject({ kind: "image", cover, style: "赛璐璐", ratio: "1:1" });
  });

  it("uses explicit preparation choices without adding generation or billing controls", () => {
    const result = localToolInput(getLocalTool("chibi-maker")!, { title: "人物", prompt: "原文", ratio: "3:4", style: "手绘动画" });
    expect(result).toEqual({ title: "人物", prompt: "原文", kind: "image", ratio: "3:4", style: "手绘动画" });
    expect(Object.keys(result).sort()).toEqual(["kind", "prompt", "ratio", "style", "title"]);
  });

  it("rejects whitespace-only requirements while preserving meaningful text exactly", () => {
    const tool = getLocalTool("ai-animation")!;
    for (const prompt of ["", " \t\r\n\u3000"]) expect(() => localToolInput(tool, { title: "动画", prompt })).toThrow("请先填写创作要求");
    const prompt = "\u3000原话\r\n保留行尾  ";
    expect(localToolInput(tool, { title: "动画", prompt }).prompt).toBe(prompt);
  });

  it("offers exactly the ratios accepted by the existing constructor for every project kind", () => {
    const candidates = ["16:9", "9:16", "1:1", "3:4", "4:5", "4:3", "2.35:1", "7:3"];
    for (const kind of ["agent", "image", "video", "audio"] as const) {
      for (const ratio of candidates) {
        let constructorAccepts = false;
        try { createProject({ title: "比例合同", prompt: "准备要求", kind, style: "电影写实", ratio }); constructorAccepts = true; } catch { /* An unsupported ratio is expected to reject locally. */ }
        expect(localToolRatios({ kind }).includes(ratio), `${kind} ${ratio}`).toBe(constructorAccepts);
      }
    }
  });

  it("rejects incompatible story, video and audio ratios before the host can submit a project", () => {
    for (const id of ["ai-animation", "service-video", "service-audio"]) {
      const tool = getLocalTool(id)!;
      for (const ratio of ["3:4", "4:3", "4:5", ""]) expect(() => localToolInput(tool, { title: "要求", prompt: "原话", ratio })).toThrow("不支持所选画面比例");
      expect(localToolInput(tool, { title: "要求", prompt: "原话", ratio: "2.35:1" }).ratio).toBe("2.35:1");
    }
    expect(localToolInput(getLocalTool("chibi-maker")!, { title: "人物", prompt: "原话", ratio: "4:5" }).ratio).toBe("4:5");
  });
});

describe("local connection capability receipts", () => {
  it("has four model service entries and two distinct local engines", () => {
    expect(LOCAL_CONNECTION_TOOLS).toHaveLength(6);
    expect(LOCAL_CONNECTION_TOOLS.filter(tool => tool.connectionKind === "模型服务").map(tool => tool.id)).toEqual(["service-text", "service-image", "service-video", "service-audio"]);
    expect(LOCAL_CONNECTION_TOOLS.filter(tool => tool.connectionKind === "本地引擎").map(tool => tool.id)).toEqual(["video-smoothing", "video-upscaler"]);
  });

  it("keeps missing model and engine receipts unknown", () => {
    expect(connectionReceipts()).toEqual(connectionReceipts([]));
    expect(connectionReceipts()).toEqual([]);
  });

  it("uses only exact live processing receipts for ready and unavailable engines", () => {
    const live = [
      { id: "video-smoothing" as const, available: true, engine: "RIFE", reason: "ready" },
      { id: "video-upscaler" as const, available: false, engine: "Real-ESRGAN", reason: "weights unavailable" },
    ];
    expect(connectionReceipts([], live)).toEqual(live);
  });

  it("maps each exact model capability and distinguishes configuration from actual model verification", () => {
    const result = connectionReceipts([
      { id: "text.generate", available: true, model: "configured-text-model" },
      { id: "image.generate", available: false, model: "configured-image-model" },
      { id: "video.generate", available: true },
      { id: "audio.tts", available: true, model: "configured-speech-model" },
    ]);
    expect(result.find(item => item.id === "service-text")).toMatchObject({ available: true, engine: "configured-text-model" });
    expect(result.find(item => item.id === "service-image")).toMatchObject({ available: false, engine: "configured-image-model" });
    expect(result.find(item => item.id === "service-video")).toMatchObject({ available: true, engine: "当前服务" });
    expect(result.find(item => item.id === "service-audio")).toMatchObject({ available: true, engine: "configured-speech-model" });
    expect(result.find(item => item.id === "service-text")).toMatchObject({ readyLabel: "已配置", description: "本机服务已配置此模型能力；实际生成仍需确认模型和报价，供应商连通性以执行结果为准。" });
    expect(result.find(item => item.id === "service-image")?.reason).toContain("未将此模型能力配置为可用");
  });

  it("never treats video generation or unrelated capabilities as a ready processing engine", () => {
    const result = connectionReceipts([{ id: "video.generate", available: true, model: "video-provider" }, { id: "video.interpolate", available: true }, { id: "image.multireference", available: true }, { id: "audio.generate", available: true }]);
    expect(result.filter(item => item.available).map(item => item.id)).toEqual(["service-video"]);
    expect(result.filter(item => item.id === "video-smoothing" || item.id === "video-upscaler").every(item => item.available === false)).toBe(true);
    expect(result.some(item => item.id === "service-audio")).toBe(false);
  });

  it("lets every model service prepare its corresponding project kind without implying installation", () => {
    for (const [id, kind] of [["service-text", "agent"], ["service-image", "image"], ["service-video", "video"], ["service-audio", "audio"]]) {
      const tool = getLocalTool(id)!;
      expect(localToolInput(tool, { title: "准备工程", prompt: "当前要求" }).kind).toBe(kind);
      expect(tool.boundaries.some(boundary => boundary.includes("不代表已安装插件"))).toBe(true);
    }
  });
});
