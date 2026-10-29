import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createProject, type Project } from "@/lib/studio";
import { ids } from "./fixtures";
import type { Session } from "./types";
import type { FilmPlan, FilmPlanRange } from "./film";
import { applyFilmPlanObjects } from "./film";
import { filmPlanJobs, markFilmPlanApplied, prepareFilmPlanJob, recordFilmPlanResult, updateFilmPlanJob, type FilmPlanJournalContext, type FilmPlanJob } from "./film-plan-journal";
import type { FilmFillInput, FilmFillOutcome } from "./film-run";
import type { FilmShotContinuity } from "./film-continuity";

const functions = vi.hoisted(() => ({ fill: vi.fn(), recover: vi.fn() }));
vi.mock("./film-run", () => ({ fillFilmPlan: functions.fill, recoverFilmPlan: functions.recover }));
import { fillLongFilm, longFilmProgress } from "./film-long";

const uuid = (number: number) => `b0000000-0000-4000-8000-${String(number).padStart(12, "0")}`;
const session: Session = { role: "owner", csrfToken: "local-test-only-csrf", user: { id: ids.char1, name: "long-film-fixture", role: "owner" }, workspace: { id: ids.char2, name: "fixture", role: "owner" } };
const style = "二维手绘，固定蓝灰色调";
let current: Project, ctx: FilmPlanJournalContext;
let storage: Map<string, string>, results: Map<string, FilmPlan>;

function fixturePlan(): FilmPlan {
  const frame = { actors: [{ actorId: "阿禾", position: "门左", pose: "站立", facing: "向右" }], fixtures: [] };
  return {
    schemaVersion: 2, visualStyle: style, title: "回家的灯", synopsis: "一个人在渡口等到家人。",
    outline: Array.from({ length: 10 }, (_, i) => ({ start: i * 6, count: 6, summary: `第${i + 1}段等待与返回。` })),
    characters: [{ name: "阿禾", prompt: "短发蓝衣青年", filmContinuity: { schemaVersion: 1, kind: "character", visualStyle: style, identity: "青年阿禾", silhouette: "纤细肩线", face: "圆脸短发", palette: "蓝灰", clothing: "蓝色上衣", distinctiveFeatures: ["左袖白线"] } }],
    scenes: [{ name: "渡口", prompt: "河岸上的木门", filmContinuity: { schemaVersion: 1, kind: "scene", visualStyle: style, layout: "门左河右", lighting: "阴天柔光", landmarks: ["右侧木柱"], fixtures: [] } }],
    shots: Array.from({ length: 6 }, (_, i) => ({ title: `本段第${i + 1}镜`, prompt: "阿禾在门左站立，向右看。", duration: 10, line: "", speaker: "旁白", characters: ["阿禾"], scenes: ["渡口"], filmContinuity: { schemaVersion: 1, kind: "shot", visualStyle: style, sceneId: "渡口", startState: structuredClone(frame), endState: structuredClone(frame), action: { actorId: "阿禾", verb: "等待", hand: "none", phase: "hold" }, camera: { framing: "中景", movement: "固定" }, screenDirection: "向右", timeJump: false } })),
  };
}
function applied(source: Project, range: FilmPlanRange): Project {
  const result = applyFilmPlanObjects(source, fixturePlan(), { source, shotIds: range.shotIds });
  expect(result.conflicts).toEqual([]);
  return result.project;
}
function outcome(source: Project, job: FilmPlanJob): FilmFillOutcome {
  const project = applied(source, job.range!);
  return { project, notice: null, wrote: JSON.stringify(project) !== JSON.stringify(source), conflicts: [], runId: job.runId, job };
}
async function produce(input: FilmFillInput): Promise<FilmFillOutcome> {
  const range = input.range!;
  const prepared = await prepareFilmPlanJob(ctx, input.project, `local fixture segment ${range.start}`, undefined, range);
  const plan = fixturePlan(); results.set(prepared.job.runId, plan);
  const job = recordFilmPlanResult(ctx, prepared.job.runId, plan);
  return outcome(input.project, job);
}
function input(persist = vi.fn(async (project: Project) => { current = project; })) {
  return { project: current, latest: () => current, branchId: ids.branch, journal: { session }, persist };
}
async function acknowledgedLampSegment() {
  const range = longFilmProgress(current, []).next!, plan = fixturePlan();
  plan.scenes[0].filmContinuity = {
    ...plan.scenes[0].filmContinuity!, kind: "scene", schemaVersion: 1, visualStyle: style,
    layout: "门左灯右", lighting: "阴天柔光", landmarks: ["右侧木柱"],
    fixtures: [
      { id: "lamp", description: "固定壁灯", placement: "门右墙面", movable: false, initialState: "灭", allowedStates: ["灭", "亮"] },
      { id: "parcel", description: "小包裹", placement: "台阶上", movable: true, initialState: "台阶上", allowedStates: ["台阶上", "手中"] },
    ],
  };
  for (const row of plan.shots) for (const frame of [row.filmContinuity!.startState, row.filmContinuity!.endState]) frame.fixtures = [{ fixtureId: "lamp", state: "灭" }, { fixtureId: "parcel", state: "台阶上" }];
  const last = plan.shots[5].filmContinuity!;
  last.action = { actorId: "阿禾", verb: "按键点灯", hand: "right", phase: "perform", target: { kind: "fixture", id: "lamp" } };
  last.endState.fixtures[0].state = "亮";
  const { job } = await prepareFilmPlanJob(ctx, current, "acknowledged original lamp segment", undefined, range);
  recordFilmPlanResult(ctx, job.runId, plan);
  const result = applyFilmPlanObjects(current, plan, { source: current, shotIds: range.shotIds });
  expect(result.conflicts).toEqual([]);
  current = result.project;
  markFilmPlanApplied(ctx, job.runId);
  expect(longFilmProgress(current, filmPlanJobs(ctx)).next?.previousState?.state.fixtures[0].state).toBe("亮");
  return { job, range };
}
beforeEach(() => {
  storage = new Map(); results = new Map();
  vi.stubGlobal("localStorage", { getItem: (key: string) => storage.get(key) ?? null, setItem: (key: string, value: string) => storage.set(key, value) });
  const base = createProject({ title: "十分钟独立控制器夹具", prompt: "一个人等家人回家", kind: "agent", style, ratio: "16:9", duration: 30 });
  current = { ...base, id: ids.project, shots: Array.from({ length: 60 }, (_, i) => ({ ...base.shots[0], id: uuid(i + 1), title: `S${i + 1}`, prompt: "", duration: 10, characters: [], scenes: [] })) };
  ctx = { session, projectId: current.id, branchId: ids.branch };
  functions.fill.mockReset().mockImplementation(produce);
  functions.recover.mockReset().mockImplementation(async (value: FilmFillInput & { job: FilmPlanJob }) => {
    const plan = results.get(value.job.runId)!;
    const job = recordFilmPlanResult(ctx, value.job.runId, plan);
    return outcome(value.project, job);
  });
});
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("ten-minute segmented planning journal, without model or backend calls", () => {
  it.each(["end-fixture", "start-fixture", "end-position", "start-pose", "held-fixture", "action", "screen-direction", "time-jump", "character-link", "scene-link", "scene-identity", "earlier-action", "duration", "missing-design"] as const)("blocks applied continuity drift %s before another planner and preserves the original acknowledgement", async variation => {
    const { range } = await acknowledgedLampSegment();
    const last = current.shots.find(shot => shot.id === range.shotIds![5])!, design = last.filmContinuity as FilmShotContinuity;
    if (variation === "end-fixture") { design.endState.fixtures[0].state = "灭"; design.action.verb = "保留灯灭"; }
    if (variation === "start-fixture") design.startState.fixtures[0].state = "亮";
    if (variation === "end-position") design.endState.actors[0].position = "门右";
    if (variation === "start-pose") design.startState.actors[0].pose = "半蹲";
    if (variation === "held-fixture") design.endState.actors[0].heldFixtureIds = ["parcel"];
    if (variation === "action") design.action.verb = "离开门廊";
    if (variation === "screen-direction") design.screenDirection = "向左";
    if (variation === "time-jump") { design.timeJump = true; design.timeJumpReason = "作者明确改了时间线"; }
    if (variation === "character-link") last.characters = [];
    if (variation === "scene-link") last.scenes = [];
    if (variation === "scene-identity") design.sceneId = uuid(999);
    if (variation === "earlier-action") (current.shots.find(shot => shot.id === range.shotIds![2])!.filmContinuity as FilmShotContinuity).action.verb = "等候另一人";
    if (variation === "duration") last.duration = 9;
    if (variation === "missing-design") delete last.filmContinuity;
    const originalJournal = JSON.stringify(filmPlanJobs(ctx)), editedProject = JSON.stringify(current), persist = vi.fn();
    functions.fill.mockResolvedValue({ project: current, wrote: false, notice: "test stops before any dispatch" });
    await expect(fillLongFilm(input(persist))).rejects.toThrow();
    expect(functions.fill).not.toHaveBeenCalled(); expect(functions.recover).not.toHaveBeenCalled(); expect(persist).not.toHaveBeenCalled();
    expect(JSON.stringify(filmPlanJobs(ctx))).toBe(originalJournal); expect(JSON.stringify(current)).toBe(editedProject);
  });
  it("blocks pending original recovery after applied continuity drift without changing the pending Run", async () => {
    const { range } = await acknowledgedLampSegment();
    const next = longFilmProgress(current, filmPlanJobs(ctx)).next!;
    const { job } = await prepareFilmPlanJob(ctx, current, "original second segment awaiting response", undefined, next);
    updateFilmPlanJob(ctx, job.runId, "unknown");
    const design = current.shots.find(shot => shot.id === range.shotIds![5])!.filmContinuity as FilmShotContinuity;
    design.endState.fixtures[0].state = "灭";
    const before = JSON.stringify(filmPlanJobs(ctx)), persist = vi.fn();
    functions.recover.mockResolvedValue({ project: current, wrote: false, notice: "test stops before any read or apply", runId: job.runId, job });
    await expect(fillLongFilm({ ...input(persist), recoveryOnly: true })).rejects.toThrow();
    expect(functions.fill).not.toHaveBeenCalled(); expect(functions.recover).not.toHaveBeenCalled(); expect(persist).not.toHaveBeenCalled();
    expect(JSON.stringify(filmPlanJobs(ctx))).toBe(before);
  });
  it("keeps keyed frame collections and omitted empty held lists independent of their display order", async () => {
    const { range } = await acknowledgedLampSegment();
    const design = current.shots.find(shot => shot.id === range.shotIds![5])!.filmContinuity as FilmShotContinuity;
    for (const frame of [design.startState, design.endState]) { frame.fixtures.reverse(); frame.actors[0].heldFixtureIds = []; }
    const before = JSON.stringify(filmPlanJobs(ctx)), edited = JSON.stringify(current);
    expect(longFilmProgress(current, filmPlanJobs(ctx))).toMatchObject({ completed: 1, next: { start: 6 } });
    expect(JSON.stringify(filmPlanJobs(ctx))).toBe(before); expect(JSON.stringify(current)).toBe(edited);
  });
  it("allows camera-only edits to an applied third shot and continues the remaining nine original ranges", async () => {
    const first = await produce({ ...input(), range: longFilmProgress(current, []).next });
    current = first.project; markFilmPlanApplied(ctx, first.runId!);
    const camera = (current.shots[2].filmContinuity as FilmShotContinuity).camera;
    camera.movement = "缓慢同侧横移，保持原首帧、人物动作、行进方向与五秒时长。";
    camera.framing = "拉远景别，保持相同连续性状态";
    const originalId = first.runId, originalAcknowledgement = JSON.stringify(filmPlanJobs(ctx).find(job => job.runId === originalId));
    const result = await fillLongFilm(input());
    expect(result.notice).toBeNull(); expect(functions.fill).toHaveBeenCalledTimes(9); expect(functions.recover).not.toHaveBeenCalled();
    expect(longFilmProgress(current, filmPlanJobs(ctx)).completed).toBe(10);
    expect(JSON.stringify(filmPlanJobs(ctx).find(job => job.runId === originalId))).toBe(originalAcknowledgement);
    expect((current.shots[2].filmContinuity as FilmShotContinuity).camera).toEqual(camera);
  });
  it.each(["added-line", "deleted-line", "changed-line", "changed-speaker", "missing-speaker", "narration-drift"])("stops before any next-segment request when an applied segment has %s", async variation => {
    current = { ...current, prompt: "一个人等家人回家，无旁白，仅三句对白" };
    const range = longFilmProgress(current, []).next!, plan = fixturePlan();
    plan.shots[0] = { ...plan.shots[0], line: "你终于回来了。", speaker: "阿禾" };
    const { job } = await prepareFilmPlanJob(ctx, current, "saved first dialogue part", undefined, range);
    recordFilmPlanResult(ctx, job.runId, plan);
    current = applyFilmPlanObjects(current, plan, { source: current, shotIds: range.shotIds }).project;
    markFilmPlanApplied(ctx, job.runId);
    expect(longFilmProgress(current, filmPlanJobs(ctx)).next?.priorDialogueCount).toBe(1);
    const shot = current.shots.find(shot => shot.id === range.shotIds![variation === "added-line" ? 1 : 0])!;
    if (variation === "added-line") { shot.notes = "多出来的一句。"; shot.dialogueSpeakerId = current.characters.find(character => character.title === "阿禾")!.id; }
    if (variation === "deleted-line") shot.notes = "";
    if (variation === "changed-line") shot.notes = "作者换了一句，数量依然相同。";
    if (variation === "changed-speaker") shot.dialogueSpeakerId = uuid(999);
    if (variation === "missing-speaker") delete shot.dialogueSpeakerId;
    if (variation === "narration-drift") shot.dialogueSpeakerId = null;
    const persist = vi.fn();
    await expect(fillLongFilm(input(persist))).rejects.toThrow("没有继续付费规划");
    expect(functions.fill).not.toHaveBeenCalled(); expect(functions.recover).not.toHaveBeenCalled(); expect(persist).not.toHaveBeenCalled(); expect(filmPlanJobs(ctx)).toHaveLength(1);
  });
  it("counts an unchanged narrator separately from actual character dialogue", async () => {
    const range = longFilmProgress(current, []).next!, plan = fixturePlan();
    plan.shots[0] = { ...plan.shots[0], line: "雨还没有停。", speaker: "旁白" };
    plan.shots[1] = { ...plan.shots[1], line: "我在这里等。", speaker: "阿禾" };
    const { job } = await prepareFilmPlanJob(ctx, current, "saved mixed speech part", undefined, range);
    recordFilmPlanResult(ctx, job.runId, plan);
    current = applyFilmPlanObjects(current, plan, { source: current, shotIds: range.shotIds }).project;
    markFilmPlanApplied(ctx, job.runId);
    expect(current.shots[0].dialogueSpeakerId).toBeNull();
    expect(longFilmProgress(current, filmPlanJobs(ctx)).next?.priorDialogueCount).toBe(1);
  });
  it("flushes all ten six-shot ranges before acknowledgement, carries Bible/boundary, then refreshes without dispatch", async () => {
    const original = current.shots.map(shot => shot.id);
    const seen: number[] = [];
    const persist = vi.fn(async (project: Project) => {
      const pending = filmPlanJobs(ctx).filter(job => !job.applied);
      expect(pending).toHaveLength(1); expect(pending[0].state).toBe("ready");
      current = project;
    });
    const completed = await fillLongFilm({ ...input(persist), onSegment: number => seen.push(number) });
    expect(completed.notice).toBeNull(); expect(seen).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9, 10]);
    expect(functions.fill).toHaveBeenCalledTimes(10); expect(functions.recover).not.toHaveBeenCalled(); expect(persist).toHaveBeenCalledTimes(10);
    expect(current.shots.map(shot => shot.id)).toEqual(original);
    expect(current.shots.reduce((sum, shot) => sum + shot.duration, 0)).toBe(600);
    for (let i = 0; i < 10; i++) {
      const value = functions.fill.mock.calls[i][0] as FilmFillInput;
      expect(value.range).toMatchObject({ start: i * 6, count: 6, total: 60, seconds: 10, shotIds: original.slice(i * 6, i * 6 + 6) });
      if (i) { expect(value.range?.bible?.outline).toHaveLength(10); expect(value.range?.previousState).toMatchObject({ sceneId: "渡口", afterShot: i * 6 }); }
    }
    expect(filmPlanJobs(ctx).every(job => job.applied && job.plan?.schemaVersion === 2)).toBe(true);
    await fillLongFilm(input(persist));
    expect(functions.fill).toHaveBeenCalledTimes(10); expect(persist).toHaveBeenCalledTimes(10);
  });

  it("recovers an unknown third segment by its exact ID and never dispatches an eleventh text Run", async () => {
    let interrupted = false;
    functions.fill.mockImplementation(async (value: FilmFillInput) => {
      if (!interrupted && value.range?.start === 12) {
        interrupted = true;
        const { job } = await prepareFilmPlanJob(ctx, value.project, "lost response at third segment", undefined, value.range);
        results.set(job.runId, fixturePlan());
        return { project: value.project, wrote: false, notice: "仅核对原ID", runId: job.runId, job: updateFilmPlanJob(ctx, job.runId, "unknown") };
      }
      return produce(value);
    });
    const first = await fillLongFilm(input());
    const originalId = first.runId;
    expect(longFilmProgress(current, filmPlanJobs(ctx))).toMatchObject({ completed: 2, pending: { runId: originalId, state: "unknown" } });
    await fillLongFilm(input());
    expect(functions.recover).toHaveBeenCalledOnce(); expect(functions.recover.mock.calls[0][0].job.runId).toBe(originalId);
    expect(functions.fill).toHaveBeenCalledTimes(10); expect(filmPlanJobs(ctx)).toHaveLength(10); expect(filmPlanJobs(ctx).every(job => job.applied)).toBe(true);
  });

  it("retries a failed remote flush even when an optimistic local project makes recovery wrote=false", async () => {
    let failures = 2;
    const persist = vi.fn(async (project: Project) => {
      current = project;
      if (filmPlanJobs(ctx).find(job => !job.applied)?.range?.start === 18 && failures-- > 0) throw new Error("remote flush failed");
    });
    await expect(fillLongFilm(input(persist))).rejects.toThrow("remote flush failed");
    const original = filmPlanJobs(ctx).find(job => !job.applied)!;
    expect(original).toMatchObject({ state: "ready", range: { start: 18 }, applied: false });
    await expect(fillLongFilm(input(persist))).rejects.toThrow("remote flush failed");
    expect(filmPlanJobs(ctx).find(job => job.runId === original.runId)?.applied).toBe(false);
    expect(functions.fill).toHaveBeenCalledTimes(4);
    await fillLongFilm(input(persist));
    expect(functions.fill).toHaveBeenCalledTimes(10); expect(functions.recover).toHaveBeenCalledTimes(2); expect(persist).toHaveBeenCalledTimes(12);
  });

  it("coalesces concurrent full-chain clicks into one flush/ack driver", async () => {
    let release!: () => void;
    const barrier = new Promise<void>(resolve => { release = resolve; });
    functions.fill.mockImplementationOnce(async (value: FilmFillInput) => { await barrier; return produce(value); });
    const persist = vi.fn(async (project: Project) => { current = project; });
    const a = fillLongFilm(input(persist)), b = fillLongFilm(input(persist));
    release();
    const both = await Promise.all([a, b]);
    expect(both[0]).toEqual(both[1]); expect(functions.fill).toHaveBeenCalledTimes(10); expect(persist).toHaveBeenCalledTimes(10);
  });

  it("rejects an altered pending range before any read/apply/dispatch", async () => {
    const range = longFilmProgress(current, []).next!;
    await prepareFilmPlanJob(ctx, current, "pending fixture", undefined, { ...range, shotIds: [uuid(999), ...range.shotIds!.slice(1)] });
    expect(() => longFilmProgress(current, filmPlanJobs(ctx))).toThrow();
    expect(functions.fill).not.toHaveBeenCalled(); expect(functions.recover).not.toHaveBeenCalled();
  });

  it.each(["missing-bible", "changed-bible", "changed-previous-state"])("rejects %s in the next saved segment instead of accepting a new story identity", async variation => {
    const first = await produce({ ...input(), range: longFilmProgress(current, []).next });
    current = first.project; markFilmPlanApplied(ctx, first.runId!);
    const range = structuredClone(longFilmProgress(current, filmPlanJobs(ctx)).next!);
    if (variation === "missing-bible") delete range.bible;
    if (variation === "changed-bible") range.bible!.characters[0].prompt = "换成红衣陌生人";
    if (variation === "changed-previous-state") range.previousState!.state.actors[0].position = "门右";
    await prepareFilmPlanJob(ctx, current, "tampered next segment", undefined, range);
    expect(() => longFilmProgress(current, filmPlanJobs(ctx))).toThrow();
  });

  it("retains the original UUID order across display reordering and rejects a replaced original shot", async () => {
    const first = await produce({ ...input(), range: longFilmProgress(current, []).next });
    current = first.project; markFilmPlanApplied(ctx, first.runId!);
    const original = current.shots.map(shot => shot.id);
    const reordered = { ...current, shots: [...current.shots].reverse() };
    expect(longFilmProgress(reordered, filmPlanJobs(ctx)).next?.shotIds).toEqual(original.slice(6, 12));
    const replaced = { ...current, shots: current.shots.map((shot, i) => i === 9 ? { ...shot, id: uuid(999) } : shot) };
    expect(() => longFilmProgress(replaced, filmPlanJobs(ctx))).toThrow("范围已改变");
  });

  it("recovers the first pending segment after display reorder from its original source, then stops without dispatching the next range", async () => {
    const original = current.shots.map(shot => shot.id);
    const range = longFilmProgress(current, []).next!;
    const { job } = await prepareFilmPlanJob(ctx, current, "first segment response lost", undefined, range);
    results.set(job.runId, fixturePlan()); updateFilmPlanJob(ctx, job.runId, "unknown");
    current = { ...current, shots: [...current.shots].reverse() };
    expect(longFilmProgress(current, filmPlanJobs(ctx))).toMatchObject({ completed: 0, pending: { runId: job.runId } });
    const persist = vi.fn(async (project: Project) => { current = project; });
    await fillLongFilm({ ...input(persist), recoveryOnly: true });
    expect(functions.fill).not.toHaveBeenCalled(); expect(functions.recover).toHaveBeenCalledOnce(); expect(persist).toHaveBeenCalledOnce();
    expect(longFilmProgress(current, filmPlanJobs(ctx))).toMatchObject({ completed: 1, next: { shotIds: original.slice(6, 12) } });
    await fillLongFilm({ ...input(persist), recoveryOnly: true });
    expect(functions.fill).not.toHaveBeenCalled(); expect(functions.recover).toHaveBeenCalledOnce();
  });

  it("never creates the first Run when the caller requests recovery only and no original exists", async () => {
    const persist = vi.fn(async (project: Project) => { current = project; });
    const result = await fillLongFilm({ ...input(persist), recoveryOnly: true });
    expect(result.wrote).toBe(false); expect(result.notice).toContain("未提交新方案");
    expect(functions.fill).not.toHaveBeenCalled(); expect(functions.recover).not.toHaveBeenCalled(); expect(persist).not.toHaveBeenCalled();
    expect(filmPlanJobs(ctx)).toEqual([]);
  });
});
