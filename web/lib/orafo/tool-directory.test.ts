import { describe, expect, it } from "vitest";
import { connectionState, directoryMatches, directoryTags, type DirectoryEngine, type DirectoryTool } from "./tool-directory";

const film: DirectoryTool = {
  id: "ai-film-maker",
  name: "AI 电影短片",
  englishName: "AI Film Maker",
  group: "marketing",
  summary: "将故事、表演意图和镜头语言组织成电影短片工程。",
  result: "可继续制作的短片工程",
  steps: ["保存创作要求"],
  boundaries: ["生成仍需确认报价"],
};
const engine: DirectoryEngine = { id: "video-smoothing", available: true, reason: "", engine: "RIFE v4.6" };

describe("tool directory search", () => {
  it("matches Chinese and English words across different descriptive fields", () => {
    expect(directoryMatches(film, "电影 film 表演 制作")).toBe(true);
    expect(directoryMatches(film, "maker 故事")).toBe(true);
  });

  it("requires every search word and does not depend on word order", () => {
    expect(directoryMatches(film, "制作 maker 电影")).toBe(true);
    expect(directoryMatches(film, "maker 超分")).toBe(false);
    expect(directoryMatches(film, "不存在")).toBe(false);
  });

  it("normalizes case, full-width characters, whitespace and punctuation", () => {
    expect(directoryMatches(film, "  ＡＩ，ＦＩＬＭ / 镜头！ ")).toBe(true);
    expect(directoryMatches(film, "Film-Maker")).toBe(true);
    expect(directoryMatches(film, "故事、表演意图")).toBe(true);
  });

  it("shows the directory for an empty or punctuation-only query", () => {
    for (const query of ["", " \t\n ", "，。！？ / --"]) expect(directoryMatches(film, query)).toBe(true);
  });

  it("searches user-facing descriptions without exposing technical IDs as results", () => {
    expect(directoryMatches({ ...film, id: "private-engine-42" }, "private-engine-42")).toBe(false);
    expect(directoryMatches(film, "marketing")).toBe(false);
  });

  it("finds purpose tags together with names without interpreting them as connection state", () => {
    const tagged = { ...film, tags: ["国风", "视频创作"] };
    expect(directoryMatches(tagged, "国风 ＦＩＬＭ")).toBe(true);
    expect(directoryMatches(tagged, "视频创作 超分")).toBe(false);
    expect(connectionState()).toMatchObject({ kind: "unknown" });
  });

  it("lets live browser utilities share discovery tags without changing capability state", () => {
    const utility = { ...film, id: "utility-json-extract" };
    expect(directoryTags(utility)).toEqual(["数据处理", "JSON"]);
    expect(directoryMatches(utility, "数据处理 ＪＳＯＮ")).toBe(true);
    expect(directoryTags({ id: "utility-math" })).toEqual(["数学计算"]);
    expect(directoryTags({ id: "toString" })).toEqual([]);
    expect(directoryTags({ id: "unregistered-utility" })).toEqual([]);
    expect(directoryTags({ id: "utility-json-extract", tags: ["自定义用途"] })).toEqual(["自定义用途"]);
    expect(directoryTags({ id: "utility-json-extract", tags: [] })).toEqual([]);
  });
});

describe("tool directory connection state", () => {
  it("keeps missing capability data unknown", () => {
    expect(connectionState()).toEqual({ kind: "unknown", label: "待核对", description: "尚未取得当前服务的连接状态。" });
  });

  it("does not show a stale successful capability as ready after a failed request", () => {
    expect(connectionState(engine, "当前服务暂时无法读取")).toEqual({ kind: "unknown", label: "待核对", description: "当前服务暂时无法读取" });
  });

  it("preserves the complete reason for a real unavailable capability", () => {
    const reason = "本地 AI 视频处理需要带进程资源限制的 Linux 工作环境。\n当前引擎未配置。";
    expect(connectionState({ ...engine, available: false, reason })).toEqual({ kind: "unavailable", label: "未就绪", description: reason });
  });

  it("uses a neutral fallback when unavailable capability has no reason", () => {
    expect(connectionState({ ...engine, available: false })).toEqual({ kind: "unavailable", label: "未就绪", description: "当前服务尚未提供可用引擎。" });
  });

  it("reports ready only from a successful available capability", () => {
    expect(connectionState(engine)).toEqual({ kind: "ready", label: "已就绪", description: "当前服务已确认 RIFE v4.6 可用。" });
    expect(connectionState({ ...engine, engine: "" })).toEqual({ kind: "ready", label: "已就绪", description: "当前服务已确认引擎可用。" });
  });
});
