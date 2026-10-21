import { describe, expect, it } from "vitest";
import { skills } from "@/lib/studio";
import { recommendScriptSkills, planScriptSkills } from "./script-skill-recommend";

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

  it("plans the next manuscript gap instead of pasting the whole skill", () => {
    const outline = "## 故事大纲\n\n女主在公司重逢前任，甜宠，她要当面把合作谈完。";
    const planned = planScriptSkills({ instruction: "女频短剧，甜宠", document: outline, characters: 2 }, skills);
    expect(planned.picks[0]?.id).toBe("female-serial");
    expect(planned.filled).toContain("故事大纲");
    expect(planned.missing).toContain("人物小传");
    expect(planned.note).toContain("2 张角色卡");
    expect(planned.picks[0]?.instruction).toContain("人物小传");
    expect(planned.picks[0]?.instruction.length).toBeLessThan(800);
    expect(planned.picks[0]?.instruction.includes(skills.find(skill => skill.id === "female-serial")?.prompt ?? "missing-prompt")).toBe(false);
    const bare = planScriptSkills({ document: "古装 江湖" }, skills);
    expect(bare.picks[0]?.id).toBe("eastern-epic");
    expect(bare.filled).toEqual([]);
  });
});
