import { afterEach, describe, expect, it, vi } from "vitest";
import { createProject, type Project, type Shot } from "@/lib/studio";
import { ids } from "./fixtures";
import { OrafoApiError, api } from "./http";
import { POSTER_PLAN_REJECT, type PosterCount, type PosterPlan } from "./poster";
import { createTextRun, getRun, type RunRow } from "./runtime";
import { POSTER_TEXT_UNAVAILABLE, applyPosterPlan, fillPosterPlan, posterPrompt } from "./poster-run";

const MODEL_TEXT = "模型原文不要出现在界面上";

function poster(count: PosterCount, prompt = "雨夜橱窗"): Project {
  return createProject({ title: "海报", prompt, kind: "image", style: "电影写实", ratio: "3:4", count });
}

function plan(count: PosterCount): PosterPlan {
  return {
    title: "总标题",
    points: ["要点一"],
    pages: Array.from({ length: count }, (_, index) => ({
      role: index === 0 ? "cover" : "page",
      title: `页${index + 1}`,
      prompt: `画面${index + 1}`,
      caption: "配文",
    })),
  };
}

function withShot(project: Project, index: number, patch: Partial<Shot>): Project {
  return { ...project, shots: project.shots.map((shot, i) => (i === index ? { ...shot, ...patch } : shot)) };
}

function run(patch: Partial<RunRow> = {}): RunRow {
  return {
    id: ids.run,
    state: "succeeded",
    planRevision: 1,
    modality: "text",
    goal: "方案",
    scope: { projectId: ids.project, branchId: ids.branch },
    result: { text: JSON.stringify(plan(4)) },
    createdAt: "2026-10-15T08:00:00Z",
    updatedAt: "2026-10-15T08:00:00Z",
    ...patch,
  };
}

describe("posterPrompt", () => {
  it("asks for only JSON and includes the page count", () => {
    const text = posterPrompt("雨夜橱窗", 6, "电影写实", "3:4");
    expect(text).toContain("6");
    expect(text).toContain("只返回 JSON");
    expect(text).toContain("雨夜橱窗");
    expect(text).toContain("电影写实");
    expect(text).toContain("3:4");
    expect(text).toContain("[[poster-plan:6]]");
  });
});

describe("applyPosterPlan", () => {
  it("writes prompts onto empty cards and leaves edited or adopted cards alone", () => {
    const source = withShot(
      withShot(withShot(poster(4), 1, { prompt: "用户改过" }), 2, { image: "/api/v1/assets/x/file" }),
      3,
      { takeId: ids.take },
    );
    const applied = applyPosterPlan(source, plan(4));
    expect(applied.project.shots.map((shot) => shot.prompt)).toEqual(["画面1", "用户改过", "", ""]);
    expect(applied.project.shots[2].image).toBe("/api/v1/assets/x/file");
    expect(applied.project.shots[2].takeId).toBeUndefined();
    expect(applied.project.shots[3].takeId).toBe(ids.take);
    expect(applied.project.shots[3].image).toBe("");
    expect(applied.skipped).toEqual([source.shots[1].id, source.shots[2].id, source.shots[3].id]);
    expect(source.shots[0].prompt).toBe("");
    expect(applied.project.shots[0].title).toBe("主图");
    expect(applied.project.shots[0].layout).toEqual(source.shots[0].layout);
  });

  it("assigns pages by card position when the list order differs", () => {
    const source = poster(4);
    const reversed = { ...source, shots: [...source.shots].reverse() };
    const applied = applyPosterPlan(reversed, plan(4));
    const prompts = Object.fromEntries(applied.project.shots.map((shot) => [shot.title, shot.prompt]));
    expect(prompts).toEqual({ 主图: "画面1", "内页 02": "画面2", "内页 03": "画面3", "内页 04": "画面4" });
  });

  it("skips a card that already has both an adopted picture and a description", () => {
    const source = withShot(poster(4), 0, { prompt: "已采用的描述", image: "/pic.png", takeId: ids.take });
    const applied = applyPosterPlan(source, plan(4));
    expect(applied.skipped).toContain(source.shots[0].id);
    expect(applied.project.shots[0]).toMatchObject({ prompt: "已采用的描述", image: "/pic.png", takeId: ids.take });
  });
});

describe("fillPosterPlan", () => {
  afterEach(() => vi.restoreAllMocks());

  it("does not call the text model for a single card", async () => {
    const createRun = vi.fn();
    const loadCapabilities = vi.fn();
    const project = poster(1, "海边黄昏");
    const outcome = await fillPosterPlan({ project, branchId: ids.branch, createRun, loadCapabilities });
    expect(createRun).not.toHaveBeenCalled();
    expect(loadCapabilities).not.toHaveBeenCalled();
    expect(outcome.notice).toBeNull();
    expect(outcome.wrote).toBe(false);
    expect(outcome.project.shots[0].prompt).toBe("海边黄昏");
  });

  it("leaves prompts empty when text is not configured", async () => {
    const createRun = vi.fn();
    const outcome = await fillPosterPlan({
      project: poster(4),
      branchId: ids.branch,
      createRun,
      loadCapabilities: async () => [{ id: "text.generate", available: false }, { id: "image.generate", available: true }],
    });
    expect(createRun).not.toHaveBeenCalled();
    expect(outcome.notice).toBe(POSTER_TEXT_UNAVAILABLE);
    expect(outcome.notice).toBe("文本方案还没有配置，可以自己写画面描述");
    expect(outcome.wrote).toBe(false);
    expect(outcome.project.shots.every((shot) => shot.prompt === "")).toBe(true);
  });

  it("writes the plan from result.text and posts one text run with no image call", async () => {
    const request = vi.spyOn(api, "request").mockImplementation((async (method: string, path: string, body?: { id?: string }) => {
      if (method === "POST" && path === "/runtime/runs") return run({ id: body?.id, state: "queued" });
      if (method === "GET") return run({ id: path.split("/").pop(), state: "succeeded", result: { text: JSON.stringify(plan(4)), artifactRefs: [`take:${ids.take}`] } });
      throw new Error(`unexpected ${method} ${path}`);
    }) as typeof api.request);
    const four = poster(4);
    const outcome = await fillPosterPlan({
      project: four,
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
      projectId: four.id,
      branchId: ids.branch,
      goal: posterPrompt(four.prompt, 4, four.style, four.ratio),
      modality: "text",
      mode: "delegate",
      budget: { maxSteps: 1 },
    });
    expect(body).not.toHaveProperty("targetObjectId");
    expect(body).not.toHaveProperty("size");
    expect(request.mock.calls[1][0]).toBe("GET");
    expect(outcome.notice).toBeNull();
    expect(outcome.wrote).toBe(true);
    expect(outcome.project.shots.map((shot) => shot.prompt)).toEqual(["画面1", "画面2", "画面3", "画面4"]);
    expect(request.mock.calls.every((call) => (call[2] as { modality?: string } | undefined)?.modality !== "image")).toBe(true);
  });

  it("reads an asset file when artifactRefs are asset ids", async () => {
    const readAsset = vi.fn(async () => JSON.stringify(plan(6)));
    const createRun = vi.fn(async () => run({ state: "succeeded", result: { text: MODEL_TEXT, artifactRefs: [`asset:${ids.asset}`] } }));
    const outcome = await fillPosterPlan({
      project: poster(6),
      branchId: ids.branch,
      capabilities: [{ id: "text.generate", available: true }],
      createRun,
      readAsset,
    });
    expect(readAsset).toHaveBeenCalledWith(ids.asset);
    expect(outcome.notice).toBeNull();
    expect(outcome.project.shots.map((shot) => shot.prompt)).toEqual(["画面1", "画面2", "画面3", "画面4", "画面5", "画面6"]);
    expect(JSON.stringify(outcome)).not.toContain(MODEL_TEXT);
  });

  it("keeps a prompt the user changed while the run was in flight", async () => {
    const created = poster(4);
    const edited = withShot(created, 0, { prompt: "手改" });
    const outcome = await fillPosterPlan({
      project: created,
      branchId: ids.branch,
      capabilities: [{ id: "text.generate", available: true }],
      latest: () => edited,
      createRun: async () => run(),
    });
    expect(outcome.project.shots[0].prompt).toBe("手改");
    expect(outcome.skipped).toContain(created.shots[0].id);
    expect(outcome.project.shots[1].prompt).toBe("画面2");
  });

  it.each([
    ["run rejected", { createRun: async () => { throw new OrafoApiError(502, { code: "PROVIDER_HTTP_502", message: MODEL_TEXT }); } }],
    ["failed run", { createRun: async () => run({ state: "failed", reason: MODEL_TEXT, result: { text: MODEL_TEXT } }) }],
    ["empty result", { createRun: async () => run({ result: { artifactRefs: [] } }) }],
    ["unreadable plan", { createRun: async () => run({ result: { text: MODEL_TEXT } }) }],
  ])("returns the fixed rejection for %s and hides the model text", async (_name, deps) => {
    const outcome = await fillPosterPlan({
      project: poster(4),
      branchId: ids.branch,
      capabilities: [{ id: "text.generate", available: true }],
      ...deps,
    });
    expect(outcome.notice).toBe(POSTER_PLAN_REJECT);
    expect(outcome.wrote).toBe(false);
    expect(outcome.project.shots.every((shot) => shot.prompt === "")).toBe(true);
    expect(JSON.stringify(outcome)).not.toContain(MODEL_TEXT);
    expect(outcome.notice).not.toContain("PROVIDER");
  });
});
