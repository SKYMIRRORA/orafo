import { describe, expect, it } from "vitest";
import { readScriptDocument, scriptDateLabel, scriptNodeSummary } from "./script-document";

describe("script document", () => {
  it("stays empty until a section has real text", () => {
    expect(readScriptDocument("")).toEqual({ empty: true, prose: "", sections: [] });
    expect(readScriptDocument("## 故事大纲\n\n待补充\n\n## 人物设定\n\n")).toEqual({ empty: true, prose: "", sections: [] });
    expect(scriptNodeSummary("")).toBe("还没有内容");
  });

  it("lists only the sections and episodes that have been written", () => {
    const text = [
      "# 重燃高炉",
      "## 故事大纲",
      "题材：硬核末世工业重建。",
      "### 概要设计",
      "核冬天第三年，北方只剩下一只冰裂的锅炉。",
      "### 背景设定",
      "城里再无备件，几千人撑不过十天。",
      "## 人物设定",
      "老铁头是二十八岁的工艺工程师，决定从一炉土铁开始。",
      "## 背景设计",
      "待补充",
      "## 分集剧本",
      "### 第一集",
      "陆铮带着工艺图纸，走进第九机械厂的废墟。",
      "### 第二集",
      "待补充",
    ].join("\n\n");
    const view = readScriptDocument(text);
    expect(view.sections.map((section) => section.label)).toEqual(["故事大纲", "人物设定", "分集剧本"]);
    expect(view.sections[0].body).toContain("概要设计");
    expect(view.sections[0].body).toContain("背景设定");
    expect(view.sections[0].children).toEqual([]);
    expect(view.sections[2].children.map((child) => child.label)).toEqual(["第一集"]);
    expect(scriptNodeSummary(text)).toBe("故事大纲\n人物设定\n分集剧本");
  });

  it("keeps a loose idea visible before any section exists", () => {
    const view = readScriptDocument("凌晨有人在桥洞里点了一盏灯");
    expect(view).toMatchObject({ empty: false, sections: [] });
    expect(view.prose).toContain("桥洞");
    expect(scriptNodeSummary(view.prose)).toBe("凌晨有人在桥洞里点了一盏灯");
  });

  it("formats the document date in the local calendar", () => {
    expect(scriptDateLabel(new Date(2026, 9, 13, 8, 0, 0).getTime())).toBe("2026/10/13");
    expect(scriptDateLabel(undefined)).toBe("");
  });
});
