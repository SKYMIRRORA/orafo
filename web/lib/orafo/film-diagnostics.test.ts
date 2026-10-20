import { describe, expect, it } from "vitest";
import { filmPlanDiagnostics, filmPlanRequirements, parseFilmPlan } from "./film";
import { creationFilmPlan } from "../../../scripts/mock-creation-chain.mjs";

const spec = { count: 6, seconds: 5 };
describe("deterministic FilmPlan diagnostics and explicit requirements", () => {
  it("only extracts bounded exact dialogue and narration constraints", () => {
    for (const phrase of ["仅三句对白", "只3句对白", "仅有三句对白"]) expect(filmPlanRequirements(`做一部短剧，无旁白，${phrase}`)).toEqual({ dialogueCount: 3, allowNarration: false });
    expect(filmPlanRequirements("只一百零二句对白")).toEqual({ dialogueCount: 102 });
    expect(filmPlanRequirements("仅两句对白")).toEqual({ dialogueCount: 2 });
    for (const phrase of ["三到五句对白", "大约三句对白", "仅两三句对白", "3句对白", "不只三句对白", "不要仅三句对白"]) expect(filmPlanRequirements(phrase)).toEqual({});
    expect(() => filmPlanRequirements("仅999句对白")).toThrow("360");
    expect(() => filmPlanRequirements("仅一千句对白")).toThrow("360");
    expect(() => filmPlanRequirements("仅三句对白，只四句对白")).toThrow("冲突");
  });
  it("lists the missing shot speaker, dialogue count and every camelCase fixture reference", () => {
    const p = creationFilmPlan();
    p.shots[5].line = "第四句"; p.shots[5].speaker = "女孩"; p.shots[5].characters = ["送货机器人"];
    p.scenes[1].filmContinuity.fixtures[0].id = "porchLight";
    for (const shot of p.shots.slice(3)) {
      shot.filmContinuity.startState.fixtures[0].fixtureId = "porchLight";
      shot.filmContinuity.endState.fixtures[0].fixtureId = "porchLight";
      if (shot.filmContinuity.action.target) shot.filmContinuity.action.target.id = "porchLight";
    }
    const issues = filmPlanDiagnostics(JSON.stringify(p), spec, { dialogueCount: 3, allowNarration: false });
    expect(issues.some(issue => issue.includes("第6镜有对白") && issue.includes("speaker"))).toBe(true);
    expect(issues.some(issue => issue.includes("恰有3句") && issue.includes("实际4句"))).toBe(true);
    expect(issues.some(issue => issue.includes("scenes[1].filmContinuity.fixtures[0].id") && issue.includes("小写slug"))).toBe(true);
    expect(issues.some(issue => issue.includes("startState.fixtures[0].fixtureId"))).toBe(true);
    expect(issues.some(issue => issue.includes("action.target.id"))).toBe(true);
  });
  it("accepts exactly three real character lines and independently rejects forbidden narration", () => {
    const p = creationFilmPlan(), requirements = { dialogueCount: 3, allowNarration: false };
    expect(filmPlanDiagnostics(JSON.stringify(p), spec, requirements)).toEqual([]);
    expect(parseFilmPlan(JSON.stringify(p), spec, undefined, requirements).shots).toHaveLength(6);
    p.shots[5].line = "多加一句";
    expect(() => parseFilmPlan(JSON.stringify(p), spec, undefined, requirements)).toThrow();
    p.shots[5].line = ""; p.shots[0].speaker = "旁白";
    expect(filmPlanDiagnostics(JSON.stringify(p), spec, requirements).some(issue => issue.includes("第1镜") && issue.includes("无旁白"))).toBe(true);
  });
  it("explains why a moving actor cannot use hold and accepts the explicit perform correction", () => {
    const p = creationFilmPlan();
    p.shots[0].filmContinuity.endState.actors[0].pose = "转头看向同伴";
    p.shots[0].filmContinuity.action.phase = "hold";
    expect(() => parseFilmPlan(JSON.stringify(p), spec)).toThrow();
    expect(filmPlanDiagnostics(JSON.stringify(p), spec).some(issue => issue.includes("shots[0]") && issue.includes("hold但startState与endState不同") && issue.includes("perform"))).toBe(true);
    p.shots[0].filmContinuity.action.phase = "perform";
    expect(filmPlanDiagnostics(JSON.stringify(p), spec)).toEqual([]);
  });
  it("identifies duration, shot-count and cross-shot fixture-state errors without story-specific timing rules", () => {
    const p = creationFilmPlan(); p.shots[0].duration = 6;
    let issues = filmPlanDiagnostics(JSON.stringify(p), spec);
    expect(issues.some(issue => issue.includes("第1镜duration必须为数字5秒"))).toBe(true);
    p.shots[0].duration = 5;
    for (const state of [p.shots[5].filmContinuity.startState, p.shots[5].filmContinuity.endState]) state.fixtures[0].state = "off";
    issues = filmPlanDiagnostics(JSON.stringify(p), spec);
    expect(issues.some(issue => issue.includes("第6镜") && issue.includes("上一镜终态"))).toBe(true);
    p.shots.pop(); expect(filmPlanDiagnostics(JSON.stringify(p), spec).some(issue => issue.includes("必须6镜，实际5镜"))).toBe(true);
  });
  it("tracks global dialogue quotas across segments and requires an exact final total", () => {
    const first = creationFilmPlan({ total: 60, seconds: 10 }), requirements = { dialogueCount: 3, allowNarration: false };
    const parsed = parseFilmPlan(JSON.stringify(first), { count: 6, seconds: 10 }, { start: 0, count: 6, total: 60, seconds: 10, priorDialogueCount: 0 }, requirements);
    const bible = { visualStyle: parsed.visualStyle!, characters: parsed.characters, scenes: parsed.scenes, outline: parsed.outline! };
    const last = creationFilmPlan({ total: 60, start: 54, seconds: 10 });
    const range = { start: 54, count: 6, total: 60, seconds: 10, priorDialogueCount: 2, bible };
    expect(parseFilmPlan(JSON.stringify(last), { count: 6, seconds: 10 }, range, requirements).shots).toHaveLength(6);
    expect(() => parseFilmPlan(JSON.stringify(last), { count: 6, seconds: 10 }, { ...range, priorDialogueCount: 3 }, requirements)).toThrow();
    expect(() => parseFilmPlan(JSON.stringify(last), { count: 6, seconds: 10 }, { ...range, priorDialogueCount: 1 }, requirements)).toThrow();
  });
});
