import { describe, expect, it } from "vitest";
import { asksForScriptScore, scoreScript } from "./script-score";

const relationship = `# 远嫁

## 故事大纲
林婉怡远嫁八年没回娘家。父亲病重，她要回去。婆婆说，给娘家一百块，看他们还想不想你。她把一百块推回桌上，否则她就继续当王家的人。

## 人物小传
林婉怡三十二岁，想在弟弟婚礼前回到父亲身边。婆婆用一百块把她的娘家定成可有可无。

## 分集剧本
第一集婆婆把一百块拍在桌上。林婉怡推回去，转身走。婆婆失去了她替王家守的那个年。
`;

const mixed = `# 混

## 故事大纲
她不嫁豪门，同时在游戏里挖矿上交国家，还觉醒神通等级。爽，热血，打脸。
`;

describe("script score", () => {
  it("names the audience and the action that pays them off", () => {
    const score = scoreScript(relationship);
    expect(score.audience).toContain("被婚约或亲缘定过价");
    expect(score.direction).toContain("心疼");
    expect(score.direction).toContain("谁先开口");
    expect(score.payoffs[0]).toContain("推回");
    expect(score.items.find(item => item.name === "这一集有结果")?.score).toBe(2);
    expect(score.items.find(item => item.name === "材料干净")?.score).toBe(2);
    expect(score.reply).toContain("不是热度分");
    expect(score.ready).toBeGreaterThanOrEqual(4);
  });

  it("asks to keep one audience when the opening serves two crowds", () => {
    const score = scoreScript(mixed);
    expect(score.items.find(item => item.name === "受众单一")?.score).toBeLessThan(2);
    expect(score.direction).toContain("两头晃");
    expect(score.issues[0]).toContain("只留观众想站过去的那一下");
    expect(score.reply).not.toContain("完播");
  });

  it("scores a review in place and leaves a rewrite to the model", () => {
    expect(asksForScriptScore("给这份剧本打分，并写改进建议")).toBe(true);
    expect(asksForScriptScore("受众的爽点在哪")).toBe(true);
    expect(asksForScriptScore("按评分把大纲改一版")).toBe(false);
  });
});
