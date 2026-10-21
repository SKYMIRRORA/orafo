import { describe, expect, it } from "vitest";
import { createProject } from "@/lib/studio";
import { buildDramaCreativeBrief, evergreenDramaMechanisms, type DramaMemeSelection } from "./drama-creative";

const now = Date.parse("2026-10-18T12:00:00Z");
const candidate: DramaMemeSelection = { id: "candidate-1", title: "待核验的表达", mechanism: "因误会作出选择", uses: ["引发冲突"], pitfalls: ["不要复制原句"], sourceUrls: ["https://www.bilibili.com/video/BV-example"], status: "candidate" };

describe("drama creative brief", () => {
  it("keeps the story intact and passes explicit art and framing choices into the brief and structured project", () => {
    const idea = "作者的故事原文提到黏土16:9，人物在办公室里抢一只旧饭盒。";
    const style = "粘土定格", ratio = "16:9";
    const brief = buildDramaCreativeBrief({ idea, memes: [], visualStyle: style, aspectRatio: ratio }, now);
    expect(brief).toContain(`作者的故事想法\n${idea}`);
    expect(brief).toContain(`作者明确选择的视觉风格\n${style}`);
    expect(brief).toContain(`作者明确选择的画面比例\n${ratio}`);
    const project = createProject({ title: "饭盒", prompt: brief, kind: "agent", style, ratio, duration: 30 });
    expect(project).toMatchObject({ style, ratio, prompt: brief });
    const explicitDefaults = buildDramaCreativeBrief({ idea, memes: [], visualStyle: "电影写实", aspectRatio: "9:16" }, now);
    expect(explicitDefaults).toContain(`作者的故事想法\n${idea}`);
    expect(explicitDefaults).toContain("作者明确选择的视觉风格\n电影写实");
    expect(explicitDefaults).toContain("作者明确选择的画面比例\n9:16");
    expect(explicitDefaults).toContain("不从原文猜测或替换这两项选择");
  });
  it("pins selected references and preserves the author's story without inventing trend evidence", () => {
    const brief = buildDramaCreativeBrief({ idea: "实习生替老板参加家长会", audience: "职场观众", durationSeconds: 60, memes: [candidate] }, now);
    expect(brief).toContain("实习生替老板参加家长会");
    expect(brief).toContain("职场观众");
    expect(brief).toContain("目标时长约60秒");
    const snapshot = JSON.parse(brief.slice(brief.indexOf('{\n  "inspirationSnapshot"'), brief.lastIndexOf("\n\n完成前")));
    expect(snapshot.inspirationSnapshot[0]).toMatchObject({ id: candidate.id, sourceUrls: candidate.sourceUrls, verifiedAt: null, evidenceState: expect.stringContaining("待核验") });
    expect(brief).toContain("伏笔");
    expect(brief).toContain("观众没见过原梗也能理解故事");
  });

  it("rejects expired, withdrawn and newly stale selections at dispatch time", () => {
    for (const item of [{ ...candidate, status: "expired" }, { ...candidate, status: "archived" }, { ...candidate, status: "verified", expiresAt: "2026-10-18T12:00:00Z" }, { ...candidate, expiresAt: "bad-time" }]) {
      expect(() => buildDramaCreativeBrief({ idea: "误入面试", memes: [item] }, now)).toThrow();
    }
    expect(buildDramaCreativeBrief({ idea: "误入面试", memes: [{ ...candidate, status: "verified", verifiedAt: "2026-10-17T12:00:00Z", expiresAt: "2026-10-19T12:00:00Z" }] }, now)).toContain("2026-10-17T12:00:00Z");
  });

  it("keeps evergreen exercises separate and supports an original story without a meme", () => {
    expect(buildDramaCreativeBrief({ idea: "兄妹争一个旧饭盒", memes: [evergreenDramaMechanisms[2]] }, now)).toContain("原创常青创作练习，无实时热度声明");
    const trouble = evergreenDramaMechanisms.find(item => item.id === "evergreen-already-in-trouble");
    expect(trouble?.status).toBe("evergreen");
    const troubleBrief = buildDramaCreativeBrief({ idea: "门外已经在撞门", memes: [trouble!] }, now);
    expect(troubleBrief).toContain("无实时热度声明");
    expect(troubleBrief).toContain("开局已在麻烦里");
    expect(troubleBrief).not.toContain("爆款概率");
    expect(buildDramaCreativeBrief({ idea: "兄妹争一个旧饭盒", memes: [] }, now)).toContain('"inspirationSnapshot": []');
  });

  it("requires a story, deduplicates choices and limits inspiration overload", () => {
    expect(() => buildDramaCreativeBrief({ idea: " ", memes: [] }, now)).toThrow("先写下");
    expect(() => buildDramaCreativeBrief({ idea: "x".repeat(4001), memes: [] }, now)).toThrow("4000");
    expect(() => buildDramaCreativeBrief({ idea: "面试", memes: evergreenDramaMechanisms }, now)).toThrow("最多选3条");
    const brief = buildDramaCreativeBrief({ idea: "面试", memes: [candidate, candidate] }, now);
    expect(brief.match(/"id": "candidate-1"/g)).toHaveLength(1);
  });

  it("refuses a combined reference pack that the existing project creator would silently truncate", () => {
    const longReference = { ...candidate, uses: Array.from({ length: 12 }, () => "一".repeat(300)) };
    expect(() => buildDramaCreativeBrief({ idea: "替老板参加家长会", memes: [longReference] }, now)).toThrow("创作要求超过4000字");
    const brief = buildDramaCreativeBrief({ idea: "替老板参加家长会", memes: evergreenDramaMechanisms.slice(0, 3) }, now);
    expect(brief.length).toBeLessThanOrEqual(4000);
    expect(brief.slice(0, 4000)).toBe(brief);
    const project = createProject({ title: "家长会", prompt: brief, kind: "agent", style: "电影写实", ratio: "9:16", duration: 60 });
    expect(project.prompt).toBe(brief);
    expect(project.prompt).toContain('"id": "evergreen-payoff"');
  });
});
