import { describe, expect, it } from "vitest";
import type { Project } from "@/lib/studio";
import { extractScriptSection, pinScriptSource, preparationHash, preparationId, sourcePinCurrent, verifyBeatCoverage } from "./script-source";

const project = (prompt: string): Project => ({ id: "11111111-1111-4111-8111-111111111111", title: "来信", kind: "agent", style: "电影写实", ratio: "16:9", prompt: "", cover: "", updatedAt: 0, favorite: false, script: { id: "22222222-2222-4222-8222-222222222222", title: "剧本", prompt, image: "" }, characters: [], scenes: [], shots: [] });
const branch = "33333333-3333-4333-8333-333333333333";

describe("script source pins", () => {
  it("extracts only the selected heading subtree and keeps exact Unicode offsets", async () => {
    const document = "# 来信😀\r\n\r\n## 人物小传\r\n林岚。\r\n\r\n## 分集剧本\r\n\r\n### 第一集\r\n😀来信抵达。\r\n\r\n林岚拆信。\r\n\r\n## 道具设计\r\n旧信封。";
    const source = extractScriptSection(document, "episodes");
    expect(source.title).toBe("分集剧本");
    expect(source.quote).toContain("😀来信抵达。");
    expect(source.quote).not.toContain("旧信封");
    expect(Array.from(document).slice(source.start, source.end).join("")).toBe(source.quote);
    expect(source.beats.map((beat) => beat.quote)).toEqual(["## 分集剧本", "### 第一集", "😀来信抵达。", "林岚拆信。"]);
    for (const beat of source.beats) expect(Array.from(document).slice(beat.start, beat.end).join("")).toBe(beat.quote);
    const pin = await pinScriptSource(project(document), branch, "episodes");
    expect(pin.offsetUnit).toBe("unicode_scalar");
    expect(pin.documentHash).toBe(await preparationHash(document));
    expect(pin.sectionHash).toBe(await preparationHash(source.quote));
  });

  it("does not silently choose the first of repeated section titles", () => {
    const document = "# 第一章\n## 开端\n先开门。\n\n# 第二章\n## 开端\n后关门。";
    expect(() => extractScriptSection(document, "开端")).toThrow("有同名章节");
    expect(extractScriptSection(document, "第二章 / 开端").quote).toContain("后关门。");
  });

  it("does not use the first occurrence of repeated paragraph text as every anchor", () => {
    const source = extractScriptSection("## 故事大纲\n\n他开门。\n\n他开门。", "outline");
    expect(source.beats[1].quote).toBe(source.beats[2].quote);
    expect(source.beats[1].id).not.toBe(source.beats[2].id);
    expect(source.beats[1].start).toBeLessThan(source.beats[2].start);
  });

  it("ignores heading-like lines in code fences while locating sections", () => {
    const document = "# 故事\n\n~~~text\n## 世界观\n不是章节。\n~~~\n\n## 世界观\n现实城市。\n\n## 人物设定\n林岚。";
    expect(extractScriptSection(document, "world").quote).toBe("## 世界观\n现实城市。\n\n");
  });

  it("accepts plain drafts as an explicitly labelled whole source and rejects empty shells", () => {
    expect(extractScriptSection("老人在雨夜拆开来信。", "outline").headingPath).toEqual(["全文"]);
    expect(() => extractScriptSection("## 故事大纲\n\n", "outline")).toThrow("当前章节还没有正文");
    expect(() => extractScriptSection("## 故事大纲\n开场。", "episodes")).toThrow("当前章节还没有正文");
  });

  it("expires on any canonical text change while chat metadata alone stays current", async () => {
    const original = project("## 故事大纲\n\n来信抵达。\n\n## 人物小传\n林岚。");
    const pin = await pinScriptSource(original, branch, "outline");
    expect(await sourcePinCurrent({ ...original, script: { ...original.script, messages: [{ role: "agent", text: "聊天不会修改正典" }] } }, branch, pin)).toBe(true);
    expect(await sourcePinCurrent({ ...original, script: { ...original.script, prompt: original.script.prompt.replace("林岚", "林雨") } }, branch, pin)).toBe(false);
    expect(await sourcePinCurrent(original, "44444444-4444-4444-8444-444444444444", pin)).toBe(false);
  });

  it("produces stable scoped object identities", async () => {
    const first = await preparationId("preparation:one:person");
    expect(first).toMatch(/^[a-f0-9]{8}-[a-f0-9]{4}-5[a-f0-9]{3}-a[a-f0-9]{3}-[a-f0-9]{12}$/);
    expect(await preparationId("preparation:one:person")).toBe(first);
    expect(await preparationId("preparation:two:person")).not.toBe(first);
  });

  it("revalidates restored beat text against the actual current document", async () => {
    const original = project("## 故事大纲\n\n林岚拆开来信。");
    const pin = await pinScriptSource(original, branch, "outline");
    const forged = { ...pin, beats: pin.beats.map((beat, index) => index ? { ...beat, quote: "另造的原文" } : beat) };
    expect(await sourcePinCurrent(original, branch, forged)).toBe(false);
    expect(await sourcePinCurrent(original, branch, { ...pin, beats: [...pin.beats, pin.beats[0]] })).toBe(false);
  });
});

describe("exact paragraph coverage", () => {
  const beats = extractScriptSection("## 故事大纲\n\n来信抵达。\n\n林岚拆信。", "outline").beats;
  it("allows grouping paragraphs into existing shots", () => {
    expect(() => verifyBeatCoverage(beats, [{ beatIds: beats.map((beat) => beat.id) }])).not.toThrow();
  });
  it.each(["missing", "duplicate", "invented"])("rejects %s source coverage", (kind) => {
    const ids = beats.map((beat) => beat.id);
    if (kind === "missing") ids.pop();
    if (kind === "duplicate") ids.push(ids[0]);
    if (kind === "invented") ids.push("beat-not-in-source");
    expect(() => verifyBeatCoverage(beats, [{ beatIds: ids }])).toThrow();
  });
});
