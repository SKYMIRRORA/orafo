import { describe, expect, it } from "vitest";
import { arrangeScriptForGeneral, canvasScriptRequest, chooseKeywords, screenwriterBrief, scriptCategories, scriptIsBlank } from "./script-classification";
import { scriptCanon } from "./script-use";

const long = (label: string) => `${label}里写清谁在场、要做什么、这一下会失去什么，以及下一场从哪里接上。门口的灯还亮着。`;

describe("script classification", () => {
  it("offers a fixed category and at most three keywords", () => {
    expect(scriptCategories.map(item => item.name)).toContain("女频关系");
    const picked = chooseKeywords("female-relation", ["甜宠", "退婚", "重逢", "虐恋"], "");
    expect(picked.keywords).toEqual(["甜宠", "退婚", "重逢"]);
    expect(picked.error).toBeNull();
    expect(chooseKeywords("female-relation", ["甜宠", "退婚"], "完播率高")).toMatchObject({ error: expect.stringContaining("不写在读或播放量") });
    expect(chooseKeywords("female-relation", [], "")).toMatchObject({ error: "再选至少一个关键词" });
  });

  it("builds a shot script from the chosen type", () => {
    const request = canvasScriptRequest("guofeng", ["仙侠", "宅斗", "权谋", "古言"], "灯还没灭");
    expect(request.error).toBeNull();
    expect(request.text).toContain("类型：古装国风");
    expect(request.text).toContain("关键词：仙侠、宅斗、权谋");
    expect(request.text).toContain("补充：灯还没灭");
    expect(request.text).toContain("分镜脚本");
    expect(request.text).not.toContain("古言");
    expect(canvasScriptRequest("", [], "")).toMatchObject({ text: null, error: "先选一个类型" });
    expect(canvasScriptRequest("urban", [], "完播率很高")).toMatchObject({ text: null, error: expect.stringContaining("不写在读") });
  });

  it("writes a screenwriter request for outline and characters", () => {
    const brief = screenwriterBrief("female-relation", ["甜宠", "退婚"]);
    expect(brief).toContain("分类：女频关系");
    expect(brief).toContain("关键词：甜宠、退婚");
    expect(brief).toContain("故事大纲、人物小传和背景设定");
    expect(brief).not.toContain("分集剧本");
    expect(brief).not.toContain("?");
    expect(screenwriterBrief("missing", ["甜宠"])).toBeNull();
  });

  it("renames existing sections without adding plot", () => {
    const raw = `# 人物设定\n\n${long("林夏")}她不接那份婚约。\n\n# 故事大纲\n\n${long("开场")}她把休书放在桌上。`;
    const arranged = arrangeScriptForGeneral(raw);
    expect(arranged.document.startsWith("## 故事大纲")).toBe(true);
    expect(arranged.document).toContain("## 人物小传");
    expect(arranged.document).toContain("她不接那份婚约");
    expect(arranged.ready).toBe(true);
    expect(scriptCanon(arranged.document)).toMatchObject({ outline: true, characters: true });
    expect(arrangeScriptForGeneral(arranged.document).document).toContain("她把休书放在桌上");
  });

  it("keeps a loose draft as outline and does not invent a character", () => {
    const arranged = arrangeScriptForGeneral(`${long("一段故事")}她站在门口，没有进去。完播率 80%。`);
    expect(arranged.document).toContain("## 故事大纲");
    expect(arranged.document).not.toContain("## 人物小传");
    expect(arranged.document).not.toContain("完播率");
    expect(arranged.ready).toBe(false);
    expect(arranged.missing).toEqual(["人物小传"]);
    expect(arranged.notes.join("")).toContain("不会补写情节");
  });

  it("splits an explicit character block and parks unknown headings", () => {
    const raw = `${long("大纲")}故事从门口开始。\n\n人物：\n${long("林夏")}她是来退婚的人。\n\n## 花絮\n\n${long("花絮")}拍摄日下雨。`;
    const arranged = arrangeScriptForGeneral(raw);
    expect(arranged.ready).toBe(true);
    expect(arranged.document).toContain("## 人物小传");
    expect(arranged.notes.join("")).toContain("花絮");
    expect(scriptIsBlank(" \n ")).toBe(true);
  });
});
