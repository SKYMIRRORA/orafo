import { describe, expect, it } from "vitest";
import { applySkillInstruction } from "@/lib/orafo/composer-picks";
import { skills } from "@/lib/studio";
import { recommendScriptSkills, scriptMatchText } from "./script-skill-recommend";

describe("script skill recommendation", () => {
  it("follows the skill name and scene for a romance serial", () => {
    const got = recommendScriptSkills("一篇女频短剧，甜宠", skills);
    expect(got.picks[0]?.id).toBe("female-serial");
    expect(got.picks[0]?.reason).toContain("甜宠");
    expect(got.picks.length).toBeLessThanOrEqual(3);
  });

  it("uses the explicit game-ad trigger instead of a generic serial", () => {
    const got = recommendScriptSkills("做一条游戏广告短剧", skills);
    expect(got.type).toBe("游戏广告");
    expect(got.picks[0]?.id).toBe("game-ad");
  });

  it("keeps a bare advertisement on the skill that actually says so", () => {
    const got = recommendScriptSkills("想做广告故事", skills);
    expect(got.picks[0]?.id).toBe("hit-writer");
  });

  it("sends a product ad to the product skill", () => {
    expect(recommendScriptSkills("一条产品广告", skills).picks[0]?.id).toBe("product-ad");
  });

  it("does not invent a type or keep a removed skill", () => {
    expect(recommendScriptSkills("今天天气不错", skills)).toEqual({ type: null, picks: [] });
    expect(recommendScriptSkills("   ", skills).picks).toEqual([]);
    const got = recommendScriptSkills("女频", skills.filter(skill => skill.id !== "female-serial"));
    expect(got.picks.some(pick => pick.id === "female-serial")).toBe(false);
  });

  it("matches MV as its own word and keeps a period look on the film skill", () => {
    expect(recommendScriptSkills("这首歌要做 MV", skills).picks[0]?.id).toBe("music-mv");
    expect(recommendScriptSkills("amvlog", skills).type).toBeNull();
    expect(recommendScriptSkills("少对白，靠光线", skills).picks[0]?.id).toBe("film-mood");
  });

  it("keeps the user's sentence after a skill prompt is written into the box", () => {
    const skill = skills.find(item => item.id === "female-serial");
    expect(skill).toBeTruthy();
    if (!skill) return;
    const idea = "一篇女频短剧，甜宠";
    const written = applySkillInstruction(skill, idea, 20000);
    const again = recommendScriptSkills(scriptMatchText({ instruction: written, document: "古装 江湖" }, skills), skills);
    expect(again.picks[0]?.id).toBe("female-serial");
    expect(recommendScriptSkills(scriptMatchText({ document: "古装 江湖" }, skills), skills).picks[0]?.id).toBe("eastern-epic");
  });
});
