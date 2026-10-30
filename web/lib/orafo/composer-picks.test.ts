import { afterEach, describe, expect, it } from "vitest";
import { skills } from "@/lib/studio";
import { applySkillInstruction, clearComposerModels, composerGeneration, filterComposerSkills, getComposerModels, parseComposerModels, parseStarredSkillIds, writeComposerModel } from "./composer-picks";

afterEach(() => { clearComposerModels(); });

describe("composer picks", () => {
  it("offers automatic preparation without skipping the quote confirmation", () => {
    expect(composerGeneration.manual.title).toBe("手动生成");
    expect(composerGeneration.automatic.enabled).toBe(true);
    expect(composerGeneration.automatic.detail).toContain("仍需确认报价");
    expect(composerGeneration.automatic.title).toBe("自动准备偏好");
    expect(composerGeneration.automatic.detail).toContain("没有连续运行");
    expect(composerGeneration.automatic.detail).not.toContain("尚未接入");
  });
  it("offers only an explicitly quoted bounded image plan from automatic mode", () => {
    expect(composerGeneration.manual.title).toBe("手动生成");
    expect(composerGeneration.bounded.enabled).toBe(true);
    expect(composerGeneration.bounded.detail).toContain("先批准完整总报价");
    expect(composerGeneration.bounded.detail).toContain("未知暂停");
  });

  it("reads image and video choices and drops blank ids", () => {
    expect(parseComposerModels(null)).toEqual({});
    expect(parseComposerModels("{")).toEqual({});
    expect(parseComposerModels(JSON.stringify({ image: " lib-image ", video: "bad id", extra: 1 }))).toEqual({ image: "lib-image" });
    expect(writeComposerModel("image", " ")).toBe(false);
    expect(writeComposerModel("image", "lib-image-2.5-pro")).toBe(true);
    expect(writeComposerModel("video", "minimax-h3")).toBe(true);
    expect(getComposerModels()).toEqual({ image: "lib-image-2.5-pro", video: "minimax-h3" });
    expect(writeComposerModel("audio", "seed-audio-1.0")).toBe(true);
    expect(getComposerModels()).toEqual({ image: "lib-image-2.5-pro", video: "minimax-h3", audio: "seed-audio-1.0" });
  });

  it("filters the real skill catalog without inventing a personal list", () => {
    expect(filterComposerSkills(skills, "mine", "", [])).toEqual([]);
    expect(filterComposerSkills(skills, "starred", "", ["remake"]).map(skill => skill.id)).toEqual(["remake"]);
    expect(parseStarredSkillIds("[\"remake\", 3, \"missing\"]", skills.map(skill => skill.id))).toEqual(["remake"]);
    expect(filterComposerSkills(skills, "general", "九宫格", [], "story").some(skill => skill.id === "grid")).toBe(true);
    expect(filterComposerSkills(skills, "general", "九宫格", [], "ad")).toEqual([]);
  });

  it("writes a skill into the draft once and keeps a later edit", () => {
    const skill = skills.find(item => item.id === "story-short");
    expect(skill).toBeTruthy();
    if (!skill) return;
    expect(applySkillInstruction(skill, "")).toContain(skill.prompt);
    expect(applySkillInstruction(skill, "")).toContain('## 怎样检查');
    expect(applySkillInstruction(skill, "海边老人")).toContain('创作需求：海边老人');
    const edited = `${skill.prompt}\n\n把结局留在信上`;
    expect(applySkillInstruction(skill, edited)).toBe(edited);
    expect(() => applySkillInstruction(skill, "海边老人", 8)).toThrow('超出输入上限');
    const full = applySkillInstruction(skill, '海边老人');
    expect(applySkillInstruction(skill, full)).toBe(full);
  });
});
