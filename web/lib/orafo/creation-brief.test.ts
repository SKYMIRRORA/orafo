import { describe, expect, it } from "vitest";
import { createProject } from "@/lib/studio";
import { asksForCurrentPicture, asksForScriptPreparation, resolveCreation, type CreationChoice, holdCreationNotice} from "./creation-brief";

const general: CreationChoice = { mode: "general" };
const start = (text: string, choice: CreationChoice = general, extra: { style?: string; ratio?: string; count?: 1 | 4 | 6 | 9; duration?: 30 | 60 | 90 | 600; explicitKind?: "image" | "video" | "agent" } = {}) => resolveCreation({
  text,
  choice,
  style: extra.style ?? "电影写实",
  ratio: extra.ratio ?? "16:9",
  count: extra.count,
  duration: extra.duration,
  explicitKind: extra.explicitKind,
});
it("keeps an explicit home type choice when the sentence has no kind keyword (A-01)", () => {
  expect(start("一只小猫在海边", general, { explicitKind: "video" })?.kind).toBe("video");
  expect(start("一只小猫在海边", general, { explicitKind: "image" })?.kind).toBe("image");
  expect(start("一只小猫在海边", general)?.kind).toBe("image");
  // 关键词仍然优先：写了短剧就是短剧，写了图片就是图片。
  expect(start("一只小猫在海边的短剧", general, { explicitKind: "video" })?.kind).toBe("agent");
  expect(start("画一张小猫海报", general, { explicitKind: "video" })?.kind).toBe("image");
});

describe("resolveCreation", () => {
  it.each(["做一部10分钟手绘漫剧", "做一部十分钟电影", "做一个600秒视频"])("routes %s to the segmented 60-shot project instead of the four-shot video path", text => {
    const brief = start(text)!;
    expect(brief).toMatchObject({ kind: "agent", duration: 600 });
    const project = createProject({ ...brief, duration: brief.duration });
    expect(project.shots).toHaveLength(60);
    expect(project.shots.every(shot => shot.duration === 10)).toBe(true);
    expect(start("做一部30秒漫剧", general, { duration: 600 })).toMatchObject({ duration: 30 });
  });
  it("routes a 30-second hand-drawn animated drama to six-shot story production without adding a comic module", () => {
    const brief = start("做一部30秒二维手绘漫剧，横屏。机器人送女孩回家，结尾女孩点灯，无旁白，仅三句对白。");
    expect(brief).toMatchObject({ kind: "agent", duration: 30, style: "手绘动画", ratio: "16:9", summary: "30 秒短剧", paintFirst: false });
    expect(start("画一张手绘漫画封面")).toMatchObject({ kind: "image", paintFirst: true });
  });

  it("turns one sentence into a short drama, ad, picture, video, or film brief", () => {
    const drama = start("帮我做一条30秒咖啡短剧");
    expect(drama).toMatchObject({ kind: "agent", duration: 30, hold: false, explicit: true, summary: "30 秒短剧", title: "30秒咖啡短剧" });

    const poster = start("画一张蓝眼睛的猫");
    expect(poster).toMatchObject({ kind: "image", count: 1, paintFirst: true, summary: "一张画面" });

    const pages = start("做四张香水海报", general, { count: 1 });
    expect(pages).toMatchObject({ kind: "image", count: 4, paintFirst: false, style: "电影写实" });

    const ad = start("来一条竖屏咖啡广告");
    expect(ad).toMatchObject({ kind: "image", ratio: "9:16", style: "商业广告", paintFirst: true });

    const adVideo = start("做一条15秒咖啡广告");
    expect(adVideo).toMatchObject({ kind: "video", duration: 30, summary: "4 个 4 秒镜头" });
    expect(adVideo?.notice).toMatch(/制作短剧.*生成并采用首帧、视频和声音.*时间线/);

    const film = start("我想做一部电影，讲回乡");
    expect(film).toMatchObject({ kind: "agent", duration: 90, summary: "90 秒电影短片" });
    expect(film?.notice).toMatch(/电影短片分镜.*制作短剧.*首帧、视频和配音.*时间线/);

    const ink = start("用水墨做一条雨夜短剧");
    expect(ink).toMatchObject({ kind: "agent", style: "水墨国风" });
  });

  it("starts an original script or an adaptation from the same sentence", () => {
    const original = start("雨夜有人送信", { mode: "screenwriter", task: "original" });
    expect(original).toMatchObject({ kind: "agent", mode: "screenwriter", task: "original", explicit: true });
    expect(original?.scriptInstruction).toBe("请写一部原创剧本。这一步只写故事大纲、人物设定和背景设计。");
    expect(original?.prompt).toBe("雨夜有人送信");

    const adaptation = start("老人在海边等船", { mode: "screenwriter", task: "adaptation" });
    expect(adaptation).toMatchObject({ task: "adaptation", mode: "screenwriter" });
    expect(adaptation?.scriptInstruction).toBe("请把当前文稿改写成可拍摄剧本，保留人物、因果和结局。这一步只写故事大纲、人物设定和背景设计。");
    expect(adaptation?.prompt).toBe("老人在海边等船");

    const spoken = start("把老人在海边等船的故事改编成剧本");
    expect(spoken).toMatchObject({ task: "adaptation" });
  });

  it("keeps questions on the page and builds a real project for the rest", () => {
    expect(start("")).toBeNull();
    expect(start("你好")).toMatchObject({ hold: true });
    expect(start("如何写短剧？")?.hold).toBe(true);
    expect(start("他为什么离开故乡？", { mode: "screenwriter", task: "original" })).toMatchObject({ hold: false, task: "original", prompt: "他为什么离开故乡？" });
    expect(start("帮我做一条短剧好吗？")?.hold).toBe(false);

    const picture = start("画一张竖屏海报", general, { ratio: "3:4", count: 9 });
    expect(picture && createProject({ title: picture.title, prompt: picture.prompt, kind: picture.kind, style: picture.style, ratio: picture.ratio, count: picture.count, duration: picture.duration }).shots).toHaveLength(1);

    const story = start("短剧", general, { ratio: "3:4" });
    expect(story?.ratio).toBe("16:9");
    expect(story && createProject({ title: story.title, prompt: story.prompt, kind: story.kind, style: story.style, ratio: story.ratio, duration: story.duration }).shots.length).toBeGreaterThan(0);

    expect(start("一只猫在雨里")?.explicit).toBe(false);
    expect(start("他在雨里等一封信")).toMatchObject({ kind: "agent", explicit: false });
    expect(start("雨夜码头", { mode: "director" })).toMatchObject({ mode: "director", kind: "agent", explicit: false });
  });
});

describe("asksForCurrentPicture", () => {
  it("only matches a direct request to render the current frame", () => {
    expect(asksForCurrentPicture("出图")).toBe(true);
    expect(asksForCurrentPicture("生成当前画面")).toBe(true);
    expect(asksForCurrentPicture("画一张蓝猫")).toBe(false);
    expect(asksForCurrentPicture("怎么出图？")).toBe(false);
  });
});

describe("asksForScriptPreparation", () => {
  it("opens preparation only when the sentence starts production from the current script", () => {
    expect(asksForScriptPreparation("根据同组的剧本内容，用已有剧本开始做人物设计，关键帧生成，做成一批视觉稿")).toBe(true);
    expect(asksForScriptPreparation("按当前章节做制作准备")).toBe(true);
    expect(asksForScriptPreparation("从剧本整理人物设定图")).toBe(true);
    expect(asksForScriptPreparation("根据剧本写人物小传")).toBe(false);
    expect(asksForScriptPreparation("怎么根据剧本做人物设计？")).toBe(false);
    expect(asksForScriptPreparation("做一条30秒短剧")).toBe(false);
    expect(asksForScriptPreparation("出图")).toBe(false);
    expect(asksForScriptPreparation("根据剧本画一张海报")).toBe(false);
  });

  it("surfaces a hold notice for beginCreation instead of a silent drop", () => {
    expect(holdCreationNotice({ hold: false, notice: "x" })).toBeNull();
    expect(holdCreationNotice({ hold: true, notice: "先说你想做的短剧。" })).toBe("先说你想做的短剧。");
    expect(holdCreationNotice({ hold: true, notice: "  " })).toMatch(/请先说清楚/);
  });
});
