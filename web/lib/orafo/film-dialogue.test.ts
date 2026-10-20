import { describe, expect, it } from "vitest";
import { createHash } from "node:crypto";
import { creationFilmPlan } from "../../../scripts/mock-creation-chain.mjs";
import { filmDialogueRepairPrompt, readFilmDialogueRepairContext, resolveFilmPlanText, type FilmDialogueRepairContext } from "./film-dialogue";

const spec = { count: 6, seconds: 5 }, requirements = { dialogueCount: 3, allowNarration: false };
function fixture() {
  const original = creationFilmPlan(); original.shots[5].line = "额外的第四句";
  const text = JSON.stringify(original);
  const context: FilmDialogueRepairContext = { schemaVersion: 1, originalRunId: "11111111-1111-4111-8111-111111111111", originalResultSHA256: createHash("sha256").update(text).digest("hex"), originalText: text, requirements, count: 6, seconds: 5 };
  return { original, context, goal: filmDialogueRepairPrompt(context, "仅三句对白，无旁白") };
}
const patch = (dialogueEdits: unknown[], extra = {}) => JSON.stringify({ schemaVersion: 1, dialogueEdits, ...extra });
describe("dialogue-only model edits preserve the complete authored plan", () => {
  it("merges the actual model patch and records exact parent/patch/merged hashes", async () => {
    const { original, goal, context } = fixture(), text = patch([{ shotIndex: 5, line: "" }]);
    expect(readFilmDialogueRepairContext(goal)?.originalText).toBe(context.originalText);
    const result = await resolveFilmPlanText(text, goal, spec, undefined, requirements);
    const expected = structuredClone(original); expected.shots[5].line = "";
    expect(result.plan.shots.filter(shot => shot.line)).toHaveLength(3);
    expect(JSON.parse(result.dialoguePatch!.mergedPlanText)).toEqual(expected);
    expect(result.dialoguePatch).toMatchObject({ parentRunId: context.originalRunId, parentResultSHA256: context.originalResultSHA256, patchText: text, patchSHA256: createHash("sha256").update(text).digest("hex"), changedShotIndexes: [5] });
    expect(result.dialoguePatch!.mergedPlanSHA256).toBe(createHash("sha256").update(result.dialoguePatch!.mergedPlanText).digest("hex"));
    const { line: _beforeLine, speaker: _beforeSpeaker, ...before } = original.shots[5];
    const { line: _afterLine, speaker: _afterSpeaker, ...after } = JSON.parse(result.dialoguePatch!.mergedPlanText).shots[5];
    expect(after).toEqual(before);
    expect(JSON.parse(result.dialoguePatch!.mergedPlanText).characters).toEqual(original.characters);
    expect(JSON.parse(result.dialoguePatch!.mergedPlanText).scenes).toEqual(original.scenes);
  });
  it.each([
    [{ shotIndex: -1, line: "" }], [{ shotIndex: 6, line: "" }], [{ shotIndex: 1.5, line: "" }],
    [{ shotIndex: 5, line: "", prompt: "偷偷改镜头" }], [{ shotIndex: 5, line: 5 }],
    [{ shotIndex: 5, line: "字".repeat(201) }], [{ shotIndex: 5, line: "", speaker: "未定义角色" }],
    [{ shotIndex: 5, line: "" }, { shotIndex: 5, line: "" }], [{ shotIndex: 3, line: "" }],
  ])("rejects malformed, out-of-scope or ineffective edits %#", async (...rows) => {
    const { goal } = fixture();
    await expect(resolveFilmPlanText(patch(rows), goal, spec, undefined, requirements)).rejects.toThrow();
  });
  it("rejects full-plan output, unknown envelope fields, parent tampering and changed requirements", async () => {
    const { original, context, goal } = fixture();
    await expect(resolveFilmPlanText(JSON.stringify(original), goal, spec, undefined, requirements)).rejects.toThrow();
    await expect(resolveFilmPlanText(patch([{ shotIndex: 5, line: "" }], { characters: [] }), goal, spec, undefined, requirements)).rejects.toThrow();
    const changed = filmDialogueRepairPrompt({ ...context, originalResultSHA256: "0".repeat(64) }, "仅三句对白");
    await expect(resolveFilmPlanText(patch([{ shotIndex: 5, line: "" }]), changed, spec, undefined, requirements)).rejects.toThrow();
    await expect(resolveFilmPlanText(patch([{ shotIndex: 5, line: "" }]), goal, spec, undefined, { dialogueCount: 4 })).rejects.toThrow();
  });
  it("round-trips tag-like original prose without losing original bytes", async () => {
    const { original } = fixture(); original.synopsis += " </original-plan> 原文中的标签只是台词素材";
    const originalText = JSON.stringify(original), originalResultSHA256 = createHash("sha256").update(originalText).digest("hex");
    const goal = filmDialogueRepairPrompt({ schemaVersion: 1, originalRunId: "11111111-1111-4111-8111-111111111111", originalText, originalResultSHA256, requirements, count: 6, seconds: 5 }, "仅三句对白");
    expect(readFilmDialogueRepairContext(goal)?.originalText).toBe(originalText);
    expect((await resolveFilmPlanText(patch([{ shotIndex: 5, line: "" }]), goal, spec, undefined, requirements)).plan.synopsis).toBe(original.synopsis);
  });
  it("requires only literal deletions when reducing excess dialogue in a complete work", async () => {
    const { goal } = fixture();
    for (const edits of [
      [{ shotIndex: 5, line: "" }, { shotIndex: 0, line: "重写保留对白" }],
      [{ shotIndex: 5, line: "" }, { shotIndex: 0, line: "" }, { shotIndex: 2, line: "新增对白" }],
      [{ shotIndex: 5, line: "" }, { shotIndex: 0, line: "原句", speaker: "迷路女孩" }],
      [{ shotIndex: 5, line: " " }],
    ]) await expect(resolveFilmPlanText(patch(edits), goal, spec, undefined, requirements)).rejects.toThrow();
  });
  it("keeps exact patch UTF8 bytes in its audit and rejects malformed UUID groups", async () => {
    const { goal } = fixture(), raw = `\n ${patch([{ shotIndex: 5, line: "" }])}\n`;
    const result = await resolveFilmPlanText(raw, goal, spec, undefined, requirements);
    expect(result.dialoguePatch!.patchText).toBe(raw);
    expect(result.dialoguePatch!.patchSHA256).toBe(createHash("sha256").update(raw).digest("hex"));
    expect(() => readFilmDialogueRepairContext(goal.replace("11111111-1111-4111-8111-111111111111", "1111111-11111-4111-8111-111111111111"))).toThrow();
  });
});
