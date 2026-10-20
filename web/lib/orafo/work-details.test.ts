import { describe, expect, it } from "vitest";
import { compileWorkSheet, workSheetAllowsTool } from "./work-details";

const cases: { text: string; kind: string; ask?: string; image?: boolean; inspect?: boolean; locked?: string[]; next?: string }[] = [
  { text: "帮我看看有哪些项目", kind: "discuss", image: false, inspect: false, next: "项目列表" },
  { text: "画一张", kind: "image", ask: "这一张画什么？先说画面，再准备提案。", image: false, inspect: false },
  { text: "为当前卡画一张雨夜门口的机器人", kind: "image", image: true, inspect: false, locked: ["用户原话", "张数"], next: "待审提案" },
  { text: "请为当前卡制作一张黄昏海边图片。", kind: "image", image: true, locked: ["用户原话", "张数"], next: "待审提案" },
  { text: "请为当前卡制作一幅黄昏海边图片。", kind: "image", image: true, next: "待审提案" },
  { text: "请为当前卡制作一张图片", kind: "image", ask: "这一张画什么？先说画面，再准备提案。", image: false },
  { text: "给当前卡制作一张图片", kind: "image", ask: "这一张画什么？先说画面，再准备提案。", image: false },
  { text: "给这张卡制作一张图片", kind: "image", ask: "这一张画什么？先说画面，再准备提案。", image: false },
  { text: "制作两幅竖屏的猫", kind: "image", ask: "这一轮只能准备 1 张。先说做哪一张。", image: false, locked: ["画幅"] },
  { text: "先别制作一张海边图片", kind: "discuss", image: false },
  { text: "不要制作一幅海边图片", kind: "discuss", image: false },
  { text: "讨论一下制作一张海边图片怎么样", kind: "discuss", image: false },
  { text: "讨论一下制作一幅海边图片怎么样", kind: "discuss", image: false },
  { text: "画两张竖屏的猫", kind: "image", ask: "这一轮只能准备 1 张。先说做哪一张。", image: false, locked: ["用户原话", "画幅"] },
  { text: "画一张竖屏的猫，也要横屏", kind: "image", ask: "画幅写了不止一种。这一张用哪一种？", image: false, locked: ["用户原话", "张数"] },
  { text: "记住：我喜欢竖屏", kind: "memory", image: false, inspect: false, next: "个人记忆" },
  { text: "检查这个视频的时长", kind: "inspect", image: false, inspect: true, locked: ["测量范围"] },
  { text: "检查这个视频，再画一张修复图", kind: "inspect", image: false, inspect: true, next: "出图另说一次" },
  { text: "查看原检查的实际报告，不要新增检查", kind: "report", image: false, inspect: false, next: "不新建检查" },
  { text: "只改第三镜的运镜，其他镜保持", kind: "film", image: false, inspect: false, locked: ["镜头"], next: "第三镜" },
  { text: "只改镜头，别动其他", kind: "film", ask: "要改哪一镜？其他镜先不动。", image: false },
  { text: "做一条短剧", kind: "production", ask: "先定时长：30 秒、60 秒或 90 秒。这一轮不出图。", image: false },
  { text: "做一条 30 秒的短剧，暴雨里机器人送小女孩回家", kind: "production", image: false, inspect: false, locked: ["时长"], next: "不出图" },
  { text: "只改第三镜，画一张雨夜门口的灯", kind: "image", image: true, inspect: false, locked: ["用户原话", "张数", "镜头"] },
  { text: "讨论一下画一张猫怎么样", kind: "discuss", image: false, inspect: false },
  { text: "讨论完了，现在画一张猫", kind: "image", image: true, locked: ["用户原话"] },
  { text: "特别画一张猫", kind: "image", image: true },
  { text: "第三镜的灯是灭的还是亮的", kind: "discuss", image: false, inspect: false, locked: ["镜头"], next: "不改其他镜，不出图" },
  { text: "先别画，我们聊聊结局", kind: "discuss", image: false },
];

describe("work details", () => {
  it.each(cases)("$text", (tc) => {
    const sheet = compileWorkSheet(tc.text);
    expect(sheet.kind).toBe(tc.kind);
    expect(sheet.ask.map((item) => item.value)).toEqual(tc.ask ? [tc.ask] : []);
    expect(workSheetAllowsTool(sheet, "image_propose")).toBe(tc.image ?? false);
    expect(workSheetAllowsTool(sheet, "sandbox_inspect")).toBe(tc.inspect ?? false);
    const labels = sheet.locked.map((item) => item.label);
    for (const label of tc.locked ?? []) expect(labels).toContain(label);
    if (tc.next) expect(sheet.next).toContain(tc.next);
  });

  it("keeps a portrait request while asking which single image, and does not invent a ratio", () => {
    const many = compileWorkSheet("画两张竖屏的猫");
    expect(many.locked.find((item) => item.label === "画幅")?.value).toBe("竖屏");
    const one = compileWorkSheet("为当前卡画一张雨夜门口的机器人");
    expect(one.defaults).toEqual([{ label: "画幅", value: "未写明，沿用提案给出的尺寸", source: "default" }]);
    expect(compileWorkSheet("做一条 30 秒的短剧，暴雨里机器人送小女孩回家").locked[0]).toMatchObject({ label: "时长", value: "30 秒" });
  });
});
