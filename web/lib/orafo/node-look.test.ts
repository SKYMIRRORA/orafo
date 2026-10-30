import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { imageSize, videoControls } from "./runtime";
import { AudioOutputPanel, LookSettingsPanel } from "@/components/canvas/node-look";
import {
  addName, applyRecipe, audioChip, audioNote, audioSpeechLanguage, audioSpeechModel, cameraBody, compileRecipeGoal, countChoices, DEFAULT_AUDIO_OUTPUT, durationChoices, imageChip, IMAGE_RATIOS, LOOK_RATIOS, MOVEMENTS, PROMPT_RECIPES, readAudioOutput, readRecipe, recipeReferenceIds, spokenAudioText, writeAudioNote, writeRecipe,
  readCamera, readList, readVideoMode, ratioEnabled, rememberName, replaceMarkedLine, STYLE_NOTES, toggleName,
  videoChip, writeCamera, writeVideoMode,
} from "./node-look";
import { visualStyles } from "@/lib/studio";

describe("node look settings stay inside what generation actually sends", () => {
  it("enables only ratios the image and video paths keep", () => {
    for (const ratio of LOOK_RATIOS) {
      const imageOn = ratioEnabled("image", ratio);
      const fallback = imageSize("not-a-ratio", "shot");
      if (ratio === "16:9") expect(imageOn).toBe(true);
      else expect(imageOn).toBe(imageSize(ratio, "shot") !== fallback);
      expect(ratioEnabled("video", ratio)).toBe(!videoControls(ratio, 5).adjustedRatio);
    }
  });

  it("keeps the current count or duration visible when it is outside the presets", () => {
    expect(countChoices(2)).toEqual([1, 2, 4]);
    expect(countChoices(3)).toEqual([3, 1, 2, 4]);
    expect(durationChoices(7)).toEqual([7, 4, 5, 6, 8, 10, 15]);
  });

  it("labels the chip with the sent ratio and count, and shows locked quality as text", () => {
    expect(imageChip("16:9", 1)).toBe("16:9 · 标准画质 · 2K · 1张");
    expect(videoChip("9:16", 5)).toBe("9:16 · 768P · 5秒");
    expect(imageChip("16:9", 1)).not.toMatch(/720P|30秒/);
    expect(audioChip(DEFAULT_AUDIO_OUTPUT)).toBe("中文 · 24k · wav");
    expect(readAudioOutput({ language: "英文", rate: "48k", format: "ogg_opus" })).toEqual({ language: "英文", rate: "48k", format: "ogg_opus" });
    expect(readAudioOutput({ language: "日文", rate: "96k", format: "flac" })).toEqual(DEFAULT_AUDIO_OUTPUT);
    expect(audioNote(undefined)).toEqual(DEFAULT_AUDIO_OUTPUT);
    expect(audioNote(writeAudioNote("旧备注", { language: "英文", rate: "48k", format: "mp3" }))).toEqual({ language: "英文", rate: "48k", format: "mp3" });
    expect(writeAudioNote("音频规格：中文 · 24k · wav\n旧备注", DEFAULT_AUDIO_OUTPUT)).toBe("音频规格：中文 · 24k · wav\n旧备注");
    expect(audioSpeechLanguage("英文")).toBe("English");
    expect(audioSpeechLanguage("中文")).toBe("Chinese");
    expect(audioSpeechModel("minimax-speech-2.8-hd")).toBe(true);
    expect(audioSpeechModel("seed-audio-1.0")).toBe(false);
    expect(spokenAudioText("雨声 @门口 渐渐大")).toBe("雨声 渐渐大");
    const html = renderToStaticMarkup(createElement(AudioOutputPanel, { value: DEFAULT_AUDIO_OUTPUT, onChange: () => undefined }));
    expect(html).toContain("语种");
    expect(html).toContain("采样率");
    expect(html).toContain("输出格式");
    expect(html).toContain("ogg_opus");
    expect(html).toContain("语种、采样率和格式会交给已接入的模型");
    expect(html).toContain("没有密钥或没有单价时不会发送");
  });

  it("shows locked quality controls as unavailable", () => {
    const html = renderToStaticMarkup(createElement(LookSettingsPanel, { studio: "image", ratio: "16:9", count: 1, onRatio: () => undefined, onCount: () => undefined }));
    expect(html).toContain("16:9");
    expect(html).toContain("1张");
    expect(html).toContain("还不能单独改");
    expect(html).toContain("disabled");
    expect(html).toContain("尚未开放");
    expect(html).toContain("标准画质");
    expect(html).toContain("2K");
    expect(html).toContain("自动");
    // D2-06: locked pills must not fake a selected/pressed chrome
    expect(html).not.toMatch(/aria-pressed="true">标准画质/);
    expect(html).not.toMatch(/aria-pressed="true">2K/);
    expect(html).not.toMatch(/aria-pressed="true">自动/);
  });

  it("sends recipe layouts only as a prompt plus a size and count the image path accepts", () => {
    expect(PROMPT_RECIPES.map(item => item.id)).toEqual(["schedule", "board", "grid25", "grid4", "after3", "before5", "portrait", "grade", "pano", "nine", "face3", "char", "turn", "scene", "product"]);
    for (const recipe of PROMPT_RECIPES) {
      if (recipe.ratio) expect(IMAGE_RATIOS).toContain(recipe.ratio);
      if (recipe.count) expect(recipe.count).toBe(1);
      expect(recipe.text.includes("720") && recipe.id !== "pano").toBe(false);
    }
    expect(PROMPT_RECIPES.find(item => item.id === "grid25")).toMatchObject({ ratio: "1:1", count: 1 });
    expect(PROMPT_RECIPES.find(item => item.id === "pano")?.text).toContain("不是可拖动的全景文件");
    expect(imageSize("1:1", "shot")).toBe("1024x1024");
    expect(imageSize("2.35:1", "shot")).toBe("1536x656");
    const first = writeRecipe("夜里。", PROMPT_RECIPES.find(item => item.id === "grid25")!, 400);
    const second = writeRecipe(first.text, PROMPT_RECIPES.find(item => item.id === "after3")!, 400);
    expect(readRecipe(second.text)?.id).toBe("after3");
    expect(second.text.match(/画面方案/g)).toHaveLength(1);
    expect(second.text).toContain("夜里。");
    expect(compileRecipeGoal({ style: "电影写实", prompt: second.text })).toContain("大约 3 秒之后");
    expect(compileRecipeGoal({ style: "电影写实", prompt: second.text })).toContain("画面内容：夜里。");
    expect(recipeReferenceIds({ prompt: second.text, ownAssetId: "own", linkedAssetIds: ["link"], base: ["base", "own"] })).toEqual(["own", "link", "base"]);
    expect(recipeReferenceIds({ prompt: "没有方案", ownAssetId: "own", base: ["base"] })).toEqual(["base"]);
  });
});

describe("node look writes prompt lines without dropping the author text", () => {
  it("inserts a recipe once and refuses to cut it off", () => {
    const once = applyRecipe("夜班已经开始。", "画成故事板的一格，主体清楚，留出动作方向，背景只保留能认出场的信息。", 200);
    expect(once.added).toBe(true);
    expect(applyRecipe(once.text, "画成故事板的一格，主体清楚，留出动作方向，背景只保留能认出场的信息。", 200)).toEqual({ text: once.text, added: false });
    expect(applyRecipe("已有", "画成故事板的一格，主体清楚，留出动作方向，背景只保留能认出场的信息。", 8)).toEqual({ text: "已有", added: false });
  });

  it("replaces the camera line and can remove it", () => {
    const pick = { body: "ARRI Alexa 35", lens: "Cooke S7/i", focal: 50, aperture: "f/2.8" };
    const next = writeCamera("雨还在下。", pick, 200);
    expect(readCamera(next)).toEqual(pick);
    expect(next).toContain("雨还在下。");
    expect(cameraBody(pick)).toBe("ARRI Alexa 35，Cooke S7/i，50mm，f/2.8。");
    expect(writeCamera(next, null, 200)).toBe("雨还在下。");
    expect(readCamera("摄影机：未知机身，未知镜头，35mm，f/4。")).toBeNull();
    expect(replaceMarkedLine("摄影机：保留这行\n正文", "摄影机", "新的。", 4)).toBe("摄影机：保留这行\n正文");
  });

  it("switches video mode without stacking old lines", () => {
    const explain = writeVideoMode("跟她走进门廊。", "explain", 200);
    expect(readVideoMode(explain)).toBe("explain");
    const ads = writeVideoMode(explain, "ads", 200);
    expect(ads.match(/成片方式/g)).toHaveLength(1);
    expect(readVideoMode(ads)).toBe("ads");
    expect(writeVideoMode(ads, "default", 200)).toBe("跟她走进门廊。");
    expect(readVideoMode("成片方式：不存在的模式。随便写")).toBe("default");
  });
});

describe("node look lists", () => {
  it("reads only short unique names and can star, recall, and add", () => {
    expect(readList("[\"固定镜头\", \"固定镜头\", \"  \", 3, \"这个名称实在太长了已经超过十六字\"]", new Set(["固定镜头"]))).toEqual(["固定镜头"]);
    expect(readList("not-json")).toEqual([]);
    expect(toggleName(["固定镜头"], "跟随拍摄")).toEqual(["固定镜头", "跟随拍摄"]);
    expect(toggleName(["固定镜头"], "固定镜头")).toEqual([]);
    expect(rememberName(["手绘动画", "电影写实"], "电影写实")).toEqual(["电影写实", "手绘动画"]);
    expect(addName(["我的环绕"], "我的环绕").ok).toBe(false);
    expect(addName([], "固定镜头").ok).toBe(false);
    expect(addName([], "斜向推近")).toEqual({ ok: true, names: ["斜向推近"] });
  });

  it("covers every project style and gives every camera move a picture", () => {
    expect(visualStyles.every(style => STYLE_NOTES[style]?.note && STYLE_NOTES[style].ink)).toBe(true);
    expect(new Set(MOVEMENTS.map(item => item.glyph))).toEqual(new Set(["text", "still", "follow", "orbit", "tilt-up", "tilt-down", "pan-left", "pan-right", "crane-up", "crane-down", "truck-left", "truck-right", "dolly-in", "dolly-out", "zoom-in", "zoom-out"]));
  });
});
