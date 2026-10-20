import { afterEach, describe, expect, it, vi } from "vitest";
import { createProject, type Project, type Shot } from "@/lib/studio";
import { ids } from "./fixtures";
import { api } from "./http";
import { FILM_PLAN_REJECT, filmPrompt, type FilmPlan } from "./film";
import { createTextRun, getRun, type RunRow } from "./runtime";
import { FILM_TEXT_UNAVAILABLE, fillFilmPlan } from "./film-run";

const MODEL_TEXT = "模型原文-余额不足-TOKEN-9f3a";

function videoProject() {
  return createProject({ title: "短片", prompt: "海边黄昏", kind: "video", style: "电影写实", ratio: "16:9", duration: 30 });
}

function withShot(project: Project, index: number, patch: Partial<Shot>): Project {
  return { ...project, shots: project.shots.map((shot, i) => (i === index ? { ...shot, ...patch } : shot)) };
}

function filmPlan(count: number, seconds: number): FilmPlan {
  const visualStyle = "统一电影写实";
  const actors = [{ actorId: "阿禾", position: "渡口", pose: "站立", facing: "河面" }];
  return {
    schemaVersion: 2, visualStyle, outline: Array.from({ length: Math.ceil(count / 6) }, (_, index) => ({ start: index * 6, count: Math.min(6, count - index * 6), summary: "送信" })),
    title: "短片标题",
    synopsis: "一段梗概",
    characters: [{ name: "阿禾", prompt: "年轻旅人", filmContinuity: { schemaVersion: 1, kind: "character", visualStyle, identity: "年轻旅人", silhouette: "瘦高", face: "方脸", palette: "灰蓝", clothing: "夹克", distinctiveFeatures: [] } }],
    scenes: [{ name: "渡口", prompt: "黄昏的河岸", filmContinuity: { schemaVersion: 1, kind: "scene", visualStyle, layout: "木栈桥", lighting: "夕光", landmarks: [], fixtures: [] } }],
    shots: Array.from({ length: count }, (_, index) => ({
      title: "",
      prompt: `画面${index + 1}`,
      line: "一句台词",
      speaker: "旁白",
      duration: seconds,
      characters: ["阿禾"], scenes: ["渡口"], filmContinuity: { schemaVersion: 1, kind: "shot", visualStyle, sceneId: "渡口", startState: { actors, fixtures: [] }, endState: { actors, fixtures: [] }, action: { actorId: "阿禾", verb: "望向河面", hand: "none", phase: "hold" }, camera: { framing: "中景", movement: "固定" }, screenDirection: "向右", timeJump: false },
    })),
  };
}

function run(patch: Partial<RunRow> = {}): RunRow {
  return {
    id: ids.run,
    state: "succeeded",
    planRevision: 1,
    modality: "text",
    goal: "方案",
    scope: { projectId: ids.project, branchId: ids.branch },
    result: { text: JSON.stringify(filmPlan(4, 4)) },
    createdAt: "2026-10-15T08:00:00Z",
    updatedAt: "2026-10-15T08:00:00Z",
    ...patch,
  };
}

describe("fillFilmPlan", () => {
  afterEach(() => vi.restoreAllMocks());

  it("writes nothing when the text has no plan", async () => {
    const project = videoProject();
    const outcome = await fillFilmPlan({
      project,
      branchId: ids.branch,
      capabilities: [{ id: "text.generate", available: true }],
      createRun: async () => run({ result: { text: MODEL_TEXT } }),
    });
    expect(outcome.wrote).toBe(false);
    expect(outcome.notice).toBe(FILM_PLAN_REJECT);
    expect(outcome.project.shots.every((shot) => shot.prompt === "")).toBe(true);
    expect(JSON.stringify(outcome)).not.toContain(MODEL_TEXT);
    expect(outcome.notice).not.toContain("TOKEN");
  });

  it.each([
    ["text.generate unavailable", [{ id: "text.generate", available: false }, { id: "image.generate", available: true }]],
    ["text.generate missing", [{ id: "image.generate", available: true }]],
  ])("does not call createRun when %s", async (_name, capabilities) => {
    const createRun = vi.fn();
    const outcome = await fillFilmPlan({
      project: videoProject(),
      branchId: ids.branch,
      capabilities,
      createRun,
    });
    expect(createRun).not.toHaveBeenCalled();
    expect(outcome.notice).toBe(FILM_TEXT_UNAVAILABLE);
    expect(outcome.notice).toBe("文本方案还没有配置，可以自己写画面描述");
    expect(outcome.wrote).toBe(false);
    expect(outcome.project.shots.every((shot) => shot.prompt === "")).toBe(true);
  });

  it("writes only empty shots from result.text and posts one text run", async () => {
    const project = withShot(withShot(videoProject(), 1, { prompt: "用户改过" }), 2, { image: "/pic.png" });
    const request = vi.spyOn(api, "request").mockImplementation((async (method: string, path: string, body?: { id?: string }) => {
      if (method === "POST" && path === "/runtime/runs") return run({ id: body?.id, state: "queued" });
      if (method === "GET") {
        return run({
          id: path.split("/").pop(),
          state: "succeeded",
          result: { text: JSON.stringify(filmPlan(4, 4)), artifactRefs: [`take:${ids.take}`] },
        });
      }
      throw new Error(`unexpected ${method} ${path}`);
    }) as typeof api.request);
    const outcome = await fillFilmPlan({
      project,
      branchId: ids.branch,
      capabilities: [{ id: "text.generate", available: true }],
      createRun: createTextRun,
      getRun,
      sleep: async () => undefined,
    });
    const body = request.mock.calls[0][2] as Record<string, unknown>;
    expect(request.mock.calls[0][0]).toBe("POST");
    expect(request.mock.calls[0][1]).toBe("/runtime/runs");
    expect(body).toMatchObject({
      projectId: project.id,
      branchId: ids.branch,
      goal: filmPrompt("video", 30, project.prompt),
      modality: "text",
      mode: "delegate",
      budget: { maxSteps: 1 },
    });
    expect(body).not.toHaveProperty("targetObjectId");
    expect(String(body.goal).startsWith("[[film-plan:video:4]]")).toBe(true);
    expect(request.mock.calls.every((call) => (call[2] as { modality?: string } | undefined)?.modality !== "image")).toBe(true);
    expect(outcome.notice).toContain("已有内容保留");
    expect(outcome.wrote).toBe(true);
    expect(outcome.project.shots.map((shot) => shot.prompt)).toEqual(["画面1", "用户改过", "", "画面4"]);
    expect(outcome.project.shots[2].image).toBe("/pic.png");
    expect(outcome.project.shots.every((shot) => shot.duration === 4)).toBe(true);
    expect(outcome.project.script.prompt).toBe(project.script.prompt);
    expect(outcome.project.characters[0]).toMatchObject({ title: "阿禾", prompt: "年轻旅人" });
    expect(outcome.project.scenes[0]).toMatchObject({ title: "渡口", prompt: "黄昏的河岸" });
    expect(outcome.project.shots[0]).toMatchObject({ notes: "一句台词", dialogueSpeakerId: null, characters: [outcome.project.characters[0].id], scenes: [outcome.project.scenes[0].id] });
    expect(outcome.project.shots[0]).not.toHaveProperty("line");
    expect(outcome.project.shots[0]).not.toHaveProperty("speaker");
    expect(JSON.stringify(outcome)).not.toContain(MODEL_TEXT);
  });

  it("does not call the model for a remake, an image project, or a grid that is not a film", async () => {
    const createRun = vi.fn();
    const loadCapabilities = vi.fn();
    const remake = createProject({ title: "拉片", prompt: "复刻这段", kind: "agent", style: "电影写实", ratio: "16:9", remake: true });
    const image = createProject({ title: "海报", prompt: "雨夜", kind: "image", style: "电影写实", ratio: "3:4", count: 4 });
    const odd = videoProject();
    const shifted = { ...odd, shots: odd.shots.map((shot, index) => (index === 0 ? { ...shot, duration: 5 } : shot)) };
    for (const project of [
      { project: remake, remake: true },
      { project: image, remake: false },
      { project: shifted, remake: false },
    ]) {
      const outcome = await fillFilmPlan({
        project: project.project,
        branchId: ids.branch,
        remake: project.remake,
        createRun,
        loadCapabilities,
      });
      expect(outcome.wrote).toBe(false);
      expect(outcome.notice).toBeNull();
    }
    expect(createRun).not.toHaveBeenCalled();
    expect(loadCapabilities).not.toHaveBeenCalled();
  });

  it("posts the story marker that matches the shot grid", async () => {
    const project = createProject({ title: "故事", prompt: "山里送信", kind: "agent", style: "电影写实", ratio: "16:9", duration: 60 });
    const createRun = vi.fn(async (input: { goal: string }) => run({ state: "succeeded", goal: input.goal, result: { text: JSON.stringify(filmPlan(12, 5)) } }));
    const outcome = await fillFilmPlan({
      project,
      branchId: ids.branch,
      capabilities: [{ id: "text.generate", available: true }],
      createRun,
    });
    expect(createRun).toHaveBeenCalledTimes(1);
    expect(String(createRun.mock.calls[0][0].goal).startsWith("[[film-plan:story:12]]")).toBe(true);
    expect(outcome.wrote).toBe(true);
    expect(outcome.project.shots).toHaveLength(12);
    expect(outcome.project.shots.every((shot) => shot.prompt.startsWith("画面") && shot.duration === 5)).toBe(true);
    expect(outcome.project.script.prompt).toBe(project.script.prompt);
  });
});
