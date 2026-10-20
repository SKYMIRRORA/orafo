import { describe, expect, it } from "vitest";
import { fillNodePrompt, isAudioNode, isEditNode, isTextNode, nodeStudioKind, referenceFacts } from "./node-studio";

describe("node studio", () => {
  it("picks a different composer for script, image, video, audio and text", () => {
    expect(nodeStudioKind({ kind: "script" })).toBe("script");
    expect(nodeStudioKind({ kind: "character" })).toBe("image");
    expect(nodeStudioKind({ kind: "scene" })).toBe("image");
    expect(nodeStudioKind({ kind: "shot", poster: true, title: "图片节点 1" })).toBe("image");
    expect(nodeStudioKind({ kind: "shot", poster: true })).toBe("image");
    expect(nodeStudioKind({ kind: "shot", poster: true, title: "文本" })).toBe("text");
    expect(nodeStudioKind({ kind: "shot", poster: true, title: "文本节点 1" })).toBe("text");
    expect(nodeStudioKind({ kind: "shot", poster: true, title: "音频节点 3" })).toBe("audio");
    expect(isAudioNode({ poster: true, title: "音频节点 3" })).toBe(true);
    expect(isAudioNode({ poster: true, title: "音频" })).toBe(true);
    expect(isAudioNode({ poster: true, title: "图片节点 1" })).toBe(false);
    expect(isAudioNode({ poster: false, title: "音频节点 1" })).toBe(false);
    expect(isTextNode({ poster: true, title: "文本" })).toBe(true);
    expect(isTextNode({ poster: true, title: "文本节点 1" })).toBe(true);
    expect(isTextNode({ poster: true, title: "图片节点 1" })).toBe(false);
    expect(isTextNode({ poster: false, title: "文本" })).toBe(false);
    expect(isEditNode({ poster: true, title: "智能剪辑节点 1" })).toBe(true);
    expect(isEditNode({ poster: true, title: "智能剪辑" })).toBe(true);
    expect(isEditNode({ poster: true, title: "图片节点 1" })).toBe(false);
    expect(isEditNode({ poster: false, title: "智能剪辑节点 1" })).toBe(false);
    expect(nodeStudioKind({ kind: "shot", line: true })).toBe("audio");
    expect(nodeStudioKind({ kind: "shot" })).toBe("video");
    expect(nodeStudioKind({ kind: "shot", title: "视频节点 1" })).toBe("video");
  });

  it("fills only references that are not already in the prompt", () => {
    const facts = referenceFacts([
      { title: "老孙", kind: "character", text: "五十岁，管仓库。" },
      { title: "料仓门口", kind: "scene", text: "雪夜，门前两级台阶。" },
      { title: "重燃高炉", kind: "script", text: "夜班的人堵在门口。" },
    ]);
    expect(facts[0]).toContain("角色 老孙");
    const pictured = referenceFacts([{ title: "老孙", kind: "character", image: "/api/v1/assets/a/file", text: "五十岁。" }]);
    expect(pictured[0].startsWith("图片1 角色 老孙")).toBe(true);
    const once = fillNodePrompt("夜班已经开始。", facts);
    expect(once.added).toBe(3);
    expect(once.text).toContain("场景 料仓门口");
    expect(fillNodePrompt(once.text, facts)).toEqual({ text: once.text, added: 0 });
  });
});