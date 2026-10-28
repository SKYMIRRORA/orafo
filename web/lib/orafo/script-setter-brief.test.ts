import { describe, expect, it } from "vitest";
import { canvasScriptRequest } from "./script-classification";
import { canvasSetterRequest, emptySetterBrief, setSetterSpan, toggleSetterTag } from "./script-setter-brief";

describe("script setter brief", () => {
  it("keeps the original shot request when no tag is chosen", () => {
    const plain = canvasScriptRequest("guofeng", ["仙侠"], "灯还没灭");
    expect(canvasSetterRequest("guofeng", ["仙侠"], "灯还没灭", emptySetterBrief())).toEqual(plain);
  });

  it("writes the chosen tags into one scene and stops at the limit", () => {
    let brief = emptySetterBrief();
    brief = toggleSetterTag(brief, "audience", "female").brief;
    brief = toggleSetterTag(brief, "audience", "broad").brief;
    const blocked = toggleSetterTag(brief, "audience", "male");
    expect(blocked.error).toContain("最多 2");
    expect(blocked.brief.audience).toEqual(["female", "broad"]);
    brief = toggleSetterTag(brief, "roles", "princess").brief;
    brief = toggleSetterTag(brief, "era", "ancient").brief;
    brief = toggleSetterTag(brief, "hooks", "marry-first").brief;
    brief = { ...brief, look: "romance", structure: "three" };
    brief = setSetterSpan(brief, 20);
    const request = canvasSetterRequest("guofeng", ["仙侠"], "", brief);
    expect(request.error).toBeNull();
    expect(request.text).toContain("给谁看：女频、泛人群");
    expect(request.text).toContain("角色：王妃");
    expect(request.text).toContain("时代：古代");
    expect(request.text).toContain("看点：先婚后爱");
    expect(request.text).toContain("画风：柔光古装言情");
    expect(request.text).toContain("结构：三幕式");
    expect(request.text).toContain("篇幅尺度是 20 集");
    expect(request.text).toContain("只写一场可拍的分镜");
    expect(request.text).toContain("正文不出现在读、完播率或播放量");
    expect(request.text).not.toContain("分集剧本");
  });

  it("asks for a sentence when the look is custom", () => {
    expect(canvasSetterRequest("urban", [], "", { ...emptySetterBrief(), look: "custom" })).toMatchObject({ text: null, error: "选了其他或自定义，再补一句" });
    expect(canvasSetterRequest("urban", [], "雨夜的玻璃", { ...emptySetterBrief(), look: "custom" }).text).toContain("画风：自定义");
  });
});
