import { describe, expect, it } from "vitest";
import { createProject, type Shot } from "@/lib/studio";
import { ids } from "./fixtures";
import { applyFilmPlan, filmPrompt, filmShotSpec, parseFilmPlan, type FilmDuration, type FilmMode, type FilmPlan } from "./film";

const REJECT = "方案没有读出来，可以再试一次";

const spec4 = { count: 4, seconds: 4 };

function shot(duration: number, index = 0, patch: Record<string, unknown> = {}) {
  return {
    title: index === 0 ? "" : `镜头${index + 1}`,
    prompt: `画面${index + 1}`,
    line: index === 0 ? "" : "一句台词",
    speaker: index === 0 ? "旁白" : "阿禾",
    duration,
    ...patch,
  };
}

function plan(spec: { count: number; seconds: number }, patch: Record<string, unknown> = {}): FilmPlan {
  return {
    title: "短片标题",
    synopsis: "一段梗概",
    characters: [{ name: "阿禾", prompt: "年轻旅人" }],
    scenes: [{ name: "渡口", prompt: "黄昏的河岸" }],
    shots: Array.from({ length: spec.count }, (_, index) => shot(spec.seconds, index)),
    ...patch,
  } as FilmPlan;
}

function text(spec: { count: number; seconds: number }, patch: Record<string, unknown> = {}) {
  return JSON.stringify(plan(spec, patch));
}

function rejection(raw: string, spec: { count: number; seconds: number }) {
  try {
    parseFilmPlan(raw, spec);
  } catch (error) {
    expect(error).toBeInstanceOf(Error);
    expect((error as Error).message).toBe(REJECT);
    return error as Error;
  }
  throw new Error("expected parseFilmPlan to throw");
}

describe("filmShotSpec", () => {
  it.each([30, 60, 90] as const)("video %i is 4 shots of 4 seconds", (duration) => {
    expect(filmShotSpec("video", duration)).toEqual({ count: 4, seconds: 4 });
  });

  it("story durations map to the fixed shot grids", () => {
    expect(filmShotSpec("story", 30)).toEqual({ count: 6, seconds: 5 });
    expect(filmShotSpec("story", 60)).toEqual({ count: 12, seconds: 5 });
    expect(filmShotSpec("story", 90)).toEqual({ count: 15, seconds: 6 });
  });
});

describe("parseFilmPlan", () => {
  it("reads a plan and trims strings, dropping extra fields", () => {
    const raw = JSON.stringify({
      title: "  短片标题  ",
      synopsis: "  一段梗概  ",
      mood: "忽略",
      characters: [{ name: " 阿禾 ", prompt: " 年轻旅人 ", age: 20 }],
      scenes: [{ name: " 渡口 ", prompt: " 黄昏的河岸 ", weather: "雨" }],
      shots: [
        { title: "  ", prompt: " 画面1 ", line: "  ", speaker: " 旁白 ", duration: 4, seed: 1 },
        { title: " 镜头2 ", prompt: " 画面2 ", line: " 一句台词 ", speaker: " 阿禾 ", duration: 4 },
        { prompt: "画面3", line: "", speaker: "旁白", duration: 4 },
        { title: "", prompt: "画面4", line: "一句台词", speaker: "阿禾", duration: 4 },
      ],
    });
    const parsed = parseFilmPlan(raw, spec4);
    expect(parsed).toEqual({
      title: "短片标题",
      synopsis: "一段梗概",
      characters: [{ name: "阿禾", prompt: "年轻旅人" }],
      scenes: [{ name: "渡口", prompt: "黄昏的河岸" }],
      shots: [
        { title: "", prompt: "画面1", line: "", speaker: "旁白", duration: 4 },
        { title: "镜头2", prompt: "画面2", line: "一句台词", speaker: "阿禾", duration: 4 },
        { title: "", prompt: "画面3", line: "", speaker: "旁白", duration: 4 },
        { title: "", prompt: "画面4", line: "一句台词", speaker: "阿禾", duration: 4 },
      ],
    });
    expect(parsed).not.toHaveProperty("mood");
    expect(parsed.characters[0]).not.toHaveProperty("age");
    expect(parsed.scenes[0]).not.toHaveProperty("weather");
    expect(parsed.shots[0]).not.toHaveProperty("seed");
  });

  it("strips one optional json fence", () => {
    const body = text(spec4);
    for (const raw of [`\`\`\`json\n${body}\n\`\`\``, `\`\`\`JSON\r\n${body}\r\n\`\`\``, `\`\`\`\n${body}\n\`\`\``]) {
      expect(parseFilmPlan(`\n${raw}\n`, spec4)).toEqual(plan(spec4));
    }
  });

  it("accepts one to four characters and scenes, an empty shot title, and narration", () => {
    const names = ["甲", "乙", "丙", "丁"];
    const characters = names.map((name) => ({ name, prompt: `${name}的样子` }));
    const scenes = names.map((name) => ({ name: `${name}处`, prompt: `${name}的地方` }));
    const shots = Array.from({ length: 4 }, (_, index) => shot(4, index, { title: "", speaker: index % 2 === 0 ? "旁白" : "乙", line: "" }));
    expect(parseFilmPlan(text(spec4, { characters, scenes, shots }), spec4)).toEqual({
      ...plan(spec4),
      characters,
      scenes,
      shots,
    });
    expect(parseFilmPlan(text(spec4), spec4).characters).toHaveLength(1);
    expect(parseFilmPlan(text(spec4), spec4).scenes).toHaveLength(1);
  });

  it.each([
    ["video", 30],
    ["video", 60],
    ["video", 90],
    ["story", 30],
    ["story", 60],
    ["story", 90],
  ] as const)("requires the shot count and seconds from %s %i", (mode: FilmMode, duration: FilmDuration) => {
    const spec = filmShotSpec(mode, duration);
    const parsed = parseFilmPlan(text(spec), spec);
    expect(parsed.shots).toHaveLength(spec.count);
    expect(parsed.shots.every((item) => item.duration === spec.seconds)).toBe(true);
  });

  it("keeps strings at the limit", () => {
    const title = "标".repeat(60);
    const synopsis = "概".repeat(500);
    const name = "名".repeat(40);
    const prompt = "画".repeat(1500);
    const line = "字".repeat(200);
    const shots = Array.from({ length: 4 }, (_, index) =>
      index === 1 ? { ...shot(4, index), title, prompt, line, speaker: name } : shot(4, index, { speaker: "旁白" }),
    );
    expect(
      parseFilmPlan(
        text(spec4, {
          title,
          synopsis,
          characters: [{ name, prompt }],
          scenes: [{ name, prompt }],
          shots,
        }),
        spec4,
      ),
    ).toMatchObject({ title, synopsis, characters: [{ name, prompt }], scenes: [{ name, prompt }] });
  });

  it("parses a 61-character shot title", () => {
    const shotTitle = "镜".repeat(61);
    const shots = plan(spec4).shots.map((item, index) => (index === 0 ? { ...item, title: shotTitle } : item));
    const parsed = parseFilmPlan(text(spec4, { shots }), spec4);
    expect(parsed.shots[0].title).toBe(shotTitle);
    expect(parsed.title).toBe("短片标题");
  });

  it("accepts an empty character name and a matching empty speaker", () => {
    const shots = plan(spec4).shots.map((item, index) => ({ ...item, speaker: index === 2 ? "" : "旁白" }));
    const parsed = parseFilmPlan(
      text(spec4, {
        characters: [{ name: "", prompt: "没有名字" }],
        scenes: [{ name: "", prompt: "空场景" }],
        shots,
      }),
      spec4,
    );
    expect(parsed.characters).toEqual([{ name: "", prompt: "没有名字" }]);
    expect(parsed.scenes).toEqual([{ name: "", prompt: "空场景" }]);
    expect(parsed.shots[2].speaker).toBe("");
  });

  it("rejects an empty speaker when no character name is empty", () => {
    const shots = plan(spec4).shots.map((item, index) => (index === 0 ? { ...item, speaker: "" } : item));
    rejection(text(spec4, { shots }), spec4);
  });

  it("rejects the wrong shot count, wrong seconds, no characters, a long line, a stray speaker, prose, and an empty string", () => {
    rejection(text(spec4, { shots: plan(spec4).shots.slice(0, 3) }), spec4);
    rejection(text(spec4, { shots: [...plan(spec4).shots, shot(4, 4)] }), spec4);
    const wrongSeconds = plan(spec4).shots.map((item, index) => (index === 2 ? { ...item, duration: 5 } : item));
    rejection(text(spec4, { shots: wrongSeconds }), spec4);
    rejection(text(spec4, { characters: [] }), spec4);
    rejection(text(spec4, { characters: undefined }), spec4);
    const longLine = plan(spec4).shots.map((item, index) => (index === 0 ? { ...item, line: "字".repeat(201) } : item));
    rejection(text(spec4, { shots: longLine }), spec4);
    const stray = plan(spec4).shots.map((item, index) => (index === 1 ? { ...item, speaker: "路人" } : item));
    rejection(text(spec4, { shots: stray }), spec4);
    rejection("这是一段散文，不是方案。", spec4);
    rejection("", spec4);
    rejection("   \n", spec4);
  });

  it("rejects plans outside the field limits", () => {
    const title = "标".repeat(60);
    const synopsis = "概".repeat(500);
    const name = "名".repeat(40);
    const prompt = "画".repeat(1500);
    rejection(text(spec4, { title: `${title}多` }), spec4);
    rejection(text(spec4, { synopsis: `${synopsis}多` }), spec4);
    rejection(text(spec4, { characters: [{ name: `${name}多`, prompt: "样子" }] }), spec4);
    rejection(text(spec4, { scenes: [{ name: `${name}多`, prompt: "地方" }] }), spec4);
    rejection(text(spec4, { characters: [{ name: "阿禾", prompt: `${prompt}多` }] }), spec4);
    rejection(text(spec4, { scenes: [{ name: "渡口", prompt: `${prompt}多` }] }), spec4);
    const longPrompt = plan(spec4).shots.map((item, index) => (index === 0 ? { ...item, prompt: `${prompt}多` } : item));
    rejection(text(spec4, { shots: longPrompt }), spec4);
    const blankPrompt = plan(spec4).shots.map((item, index) => (index === 3 ? { ...item, prompt: "  \t" } : item));
    rejection(text(spec4, { shots: blankPrompt }), spec4);
    const five = ["甲", "乙", "丙", "丁", "戊"].map((item) => ({ name: item, prompt: "描述" }));
    rejection(text(spec4, { characters: five }), spec4);
    rejection(text(spec4, { scenes: five }), spec4);
    rejection(text(spec4, { scenes: [] }), spec4);
  });

  it("rejects a fence whose contents are not an object and does not echo the model text", () => {
    for (const body of ["[]", '"hello"', "null", "12", "true"]) {
      rejection(`\`\`\`json\n${body}\n\`\`\``, spec4);
    }
    const leak = "模型原文-余额不足-TOKEN-9f3a";
    const error = rejection(`供应商报错 ${leak}`, spec4);
    expect(error.message).not.toContain(leak);
    expect(error.message).not.toContain("供应商");
    expect(String(error)).toBe(`Error: ${REJECT}`);
  });
});

function videoProject() {
  return createProject({ title: "短片", prompt: "海边黄昏", kind: "video", style: "电影写实", ratio: "16:9", duration: 30 });
}

function withShot(project: ReturnType<typeof videoProject>, index: number, patch: Partial<Shot>) {
  return { ...project, shots: project.shots.map((shot, i) => (i === index ? { ...shot, ...patch } : shot)) };
}

describe("filmPrompt", () => {
  it("asks for original fiction from the brief and uses an actual duration in its output-only example", () => {
    for (const [mode, duration] of [["video", 30], ["story", 30], ["story", 600]] as const) {
      const range = duration === 600 ? { start: 0, count: 6, total: 60, seconds: 10 } : undefined;
      const prompt = filmPrompt(mode, duration, "陌生人在雨夜相逢", range);
      expect(prompt).toContain("原创一个可制作的完整方案"); expect(prompt).toContain("不是信息抽取"); expect(prompt).toContain("用户无需提供title"); expect(prompt).toContain("顶层schemaVersion必须是JSON数字2"); expect(prompt).toContain("仅为输出结构示例，不是待处理输入");
      const example = JSON.parse(prompt.split("\n").find(line => line.startsWith('{"schemaVersion":2'))!);
      expect(example.schemaVersion).toBe(2); expect(example.title).not.toBe(""); expect(example.synopsis).not.toBe(""); expect(example.shots[0].duration).toBe(range?.seconds ?? filmShotSpec(mode, duration).seconds);
      expect(prompt).not.toContain('"duration":0');
    }
  });
  it("starts with the film-plan marker and the shot count from filmShotSpec", () => {
    const sentence = "海边黄昏";
    for (const duration of [30, 60, 90] as const) {
      const video = filmPrompt("video", duration, sentence);
      const story = filmPrompt("story", duration, sentence);
      expect(video.startsWith(`[[film-plan:video:${filmShotSpec("video", duration).count}]]`)).toBe(true);
      expect(story.startsWith(`[[film-plan:story:${filmShotSpec("story", duration).count}]]`)).toBe(true);
      expect(video).toContain(sentence);
      expect(story).toContain(sentence);
    }
    expect(filmPrompt("video", 30, sentence).startsWith("[[film-plan:video:4]]")).toBe(true);
    expect(filmPrompt("video", 90, sentence).startsWith("[[film-plan:video:4]]")).toBe(true);
    expect(filmPrompt("story", 30, sentence).startsWith("[[film-plan:story:6]]")).toBe(true);
    expect(filmPrompt("story", 60, sentence).startsWith("[[film-plan:story:12]]")).toBe(true);
    expect(filmPrompt("story", 90, sentence).startsWith("[[film-plan:story:15]]")).toBe(true);
  });
});

describe("applyFilmPlan", () => {
  it("writes no shot when the plan shot count differs", () => {
    const source = videoProject();
    const applied = applyFilmPlan(source, plan({ count: 3, seconds: 4 }));
    expect(applied.shots.map((shot) => shot.prompt)).toEqual(source.shots.map((shot) => shot.prompt));
    expect(applied.shots.every((shot) => shot.prompt === "")).toBe(true);
    expect(applied.shots.map((shot) => shot.duration)).toEqual(source.shots.map((shot) => shot.duration));
    expect(applied.script.prompt).toBe(source.script.prompt);
    expect(applied.characters.map((card) => card.title)).toEqual(source.characters.map((card) => card.title));
    expect(applied.scenes.map((card) => card.title)).toEqual(source.scenes.map((card) => card.title));
    expect(applied.shots[0]).not.toHaveProperty("line");
    expect(applied.shots[0]).not.toHaveProperty("speaker");
  });

  it("does not copy a parsed line into notes", () => {
    const source = withShot(videoProject(), 1, { notes: "用户写的" });
    const applied = applyFilmPlan(source, plan(spec4));
    expect(applied.shots[1].notes).toBe("用户写的");
    expect(applied.shots[1].prompt).toBe("画面2");
    expect(applied.shots[1].prompt).not.toBe("一句台词");
    expect(applied.shots.filter((_, index) => index !== 1).every((item) => item.notes === undefined)).toBe(true);
    expect(applied.shots[0]).not.toHaveProperty("line");
    expect(applied.shots[0]).not.toHaveProperty("speaker");
  });

  it("keeps a prompt that is already written", () => {
    const source = withShot(videoProject(), 1, { prompt: "用户改过" });
    const applied = applyFilmPlan(source, plan(spec4));
    expect(applied.shots.map((shot) => shot.prompt)).toEqual(["画面1", "用户改过", "画面3", "画面4"]);
    expect(applied.shots[1].duration).toBe(source.shots[1].duration);
    expect(applied.script.prompt).toBe(source.script.prompt);
    expect(applied.shots[0]).not.toHaveProperty("line");
    expect(applied.shots[0]).not.toHaveProperty("speaker");
  });

  it("keeps the prompt of a shot that already has an image or a take", () => {
    const source = withShot(withShot(videoProject(), 2, { image: "/pic.png" }), 3, { takeId: ids.take });
    const applied = applyFilmPlan(source, plan(spec4));
    expect(applied.shots.map((shot) => shot.prompt)).toEqual(["画面1", "画面2", "", ""]);
    expect(applied.shots[2].image).toBe("/pic.png");
    expect(applied.shots[2].duration).toBe(4);
    expect(applied.shots[3].takeId).toBe(ids.take);
    expect(applied.shots[3].prompt).toBe("");
    expect(applied.script.prompt).toBe(source.script.prompt);
    expect(applied.characters.map((card) => card.title)).toEqual(source.characters.map((card) => card.title));
    expect(applied.scenes.map((card) => card.title)).toEqual(source.scenes.map((card) => card.title));
  });
});
