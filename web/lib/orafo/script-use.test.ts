import { describe, expect, it } from "vitest";
import { generalNeedsScript, materialLines, readInspirations } from "./script-use";

const snapshot = JSON.stringify({
  inspirationSnapshot: [
    { id: "m1", title: "开局已在麻烦里", mechanism: "第一段只做排除。在读 70.3万", evidenceState: "原创常青创作练习，无实时热度声明", uses: [], pitfalls: [] },
    { id: "m2", title: "整顿全家", mechanism: "只有剧名，中段不在材料里", evidenceState: "题面", uses: [], pitfalls: [] },
    { id: "m3", title: "外挂立刻要用", mechanism: "职业动作先出现", evidenceState: "无实时热度", uses: [], pitfalls: [] },
    { id: "m4", title: "多出来的第四条", mechanism: "不该进入", evidenceState: "", uses: [], pitfalls: [] },
  ],
});

const ready = "# 戏\n\n## 故事大纲\n林岚在雨夜拆信，信是父亲留下的，她必须在天亮前决定是否回镇，否则旧镇的房子会被收走。她站在窗边。\n\n## 人物小传\n林岚三十岁，修复师，不知道寄信者是谁，怕这封信揭开她离开旧镇的原因，也怕父亲还活着。她站在窗边。\n\n## 分集剧本\n第一集林岚在修复室拆信，读到父亲让她天亮前回镇，她把信按在灯下没有回头。第二集她把信装回信封，没有告诉同事。";

describe("script materials", () => {
  it("keeps three inspirations, assigns roles, and strips heat figures", () => {
    const items = readInspirations(snapshot);
    expect(items.map(item => item.role)).toEqual(["开场", "升级", "回收"]);
    expect(items).toHaveLength(3);
    expect(items[0].mechanism).not.toContain("70.3");
    expect(items[0].mechanism).not.toContain("在读");
    expect(items[1].titleOnly).toBe(true);
    expect(items[2].titleOnly).toBe(false);
  });

  it("stops general production until the script has outline and characters", () => {
    expect(generalNeedsScript("根据当前剧本做画面", "# 只有标题")).toEqual([
      "故事大纲和人物小传还没有可拍摄的正文。先由剧本编导写完，再按文稿做画面。不要用一句话灵感铺成成片。",
    ]);
    expect(generalNeedsScript("怎么根据剧本做画面？", "# 只有标题")).toEqual([]);
    expect(generalNeedsScript("根据当前剧本做画面", ready)).toEqual([]);
  });

  it("tells the screenwriter how to spend a meme and the generalist to cite the script", () => {
    const screen = materialLines({ mode: "screenwriter", task: "adaptation", prompt: snapshot, document: ready }).join("\n");
    expect(screen).toContain("开场、升级、回收");
    expect(screen).toContain("已有文稿里的人物、因果和结局");
    expect(screen).toContain("分集剧本有");
    const general = materialLines({ mode: "general", prompt: "", document: ready }).join("\n");
    expect(general).toContain("必须点名来自故事大纲");
    expect(general).toContain("不声称已经出图或出片");
  });
});
