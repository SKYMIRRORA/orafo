import { parseFilmPlan, type FilmPlan, type FilmPlanRequirements } from "./film.ts";
import type { FilmPlanRange } from "./film-continuity.ts";

export const FILM_DIALOGUE_REPAIR_MARKER = "[[film-plan-dialogue-repair:v1]]";
const CONTEXT = "[[film-plan-dialogue-context:v1]]";
const UUID = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
export type FilmDialogueRepairContext = { schemaVersion: 1; originalRunId: string; originalResultSHA256: string; originalText: string; requirements: FilmPlanRequirements; count: number; seconds: number };
export type FilmDialoguePatchAudit = { parentRunId: string; parentResultSHA256: string; patchText: string; patchSHA256: string; mergedPlanText: string; mergedPlanSHA256: string; changedShotIndexes: number[] };
const fail = (): never => { throw new Error("对白定点编辑格式、父结果指纹或合并方案无效；未改人物、场景与动作。"); };
const record = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const exact = (value: Record<string, unknown>, keys: string[]) => { if (Object.keys(value).some(key => !keys.includes(key))) fail(); };
function json(raw: string): unknown {
  const text = raw.trim(), fenced = /^```(?:json)?\s*\r?\n?([\s\S]*?)\r?\n?```$/i.exec(text);
  try { return JSON.parse(fenced ? fenced[1] : text); } catch { return fail(); }
}
function requirements(value: FilmPlanRequirements): FilmPlanRequirements {
  if (!record(value)) return fail();
  exact(value, ["dialogueCount", "allowNarration"]);
  if (value.dialogueCount !== undefined && (!Number.isSafeInteger(value.dialogueCount) || value.dialogueCount < 0 || value.dialogueCount > 360) || value.allowNarration !== undefined && typeof value.allowNarration !== "boolean") return fail();
  return { ...(value.dialogueCount !== undefined ? { dialogueCount: value.dialogueCount } : {}), ...(value.allowNarration !== undefined ? { allowNarration: value.allowNarration } : {}) };
}
export async function filmDialogueSHA256(text: string): Promise<string> {
  const bytes = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return [...new Uint8Array(bytes)].map(byte => byte.toString(16).padStart(2, "0")).join("");
}
/** Single-line JSON retains the exact original text, including escaped tag-like prose. */
export function readFilmDialogueRepairContext(goal: string): FilmDialogueRepairContext | null {
  if (!goal.includes(FILM_DIALOGUE_REPAIR_MARKER)) return null;
  const lines = goal.split("\n").filter(line => line.startsWith(CONTEXT));
  if (lines.length !== 1) return fail();
  const value = json(lines[0].slice(CONTEXT.length));
  if (!record(value)) return fail();
  exact(value, ["schemaVersion", "originalRunId", "originalResultSHA256", "originalText", "requirements", "count", "seconds"]);
  if (value.schemaVersion !== 1 || typeof value.originalRunId !== "string" || !UUID.test(value.originalRunId) || typeof value.originalResultSHA256 !== "string" || !/^[a-f0-9]{64}$/.test(value.originalResultSHA256) || typeof value.originalText !== "string" || !value.originalText.trim() || value.originalText.length > 32000 || !Number.isSafeInteger(value.count) || Number(value.count) < 1 || Number(value.count) > 360 || !Number.isSafeInteger(value.seconds) || Number(value.seconds) < 1 || Number(value.seconds) > 15) return fail();
  return { schemaVersion: 1, originalRunId: value.originalRunId, originalResultSHA256: value.originalResultSHA256, originalText: value.originalText, requirements: requirements(value.requirements as FilmPlanRequirements), count: Number(value.count), seconds: Number(value.seconds) };
}
export function filmDialogueRepairPrompt(context: FilmDialogueRepairContext, brief: string, range?: FilmPlanRange): string {
  const original = parseFilmPlan(context.originalText, { count: context.count, seconds: context.seconds }, range);
  if (original.schemaVersion !== 2) return fail();
  const current = original.shots.filter(shot => shot.line.trim() && shot.speaker !== "旁白").length;
  return [FILM_DIALOGUE_REPAIR_MARKER,
    "你正在给一份结构已通过校验的虚构作品做对白定点编辑，不是重新写方案。只能改现有镜头的line和speaker，人物、场景、动作、状态、运镜和时长必须完整保留。",
    `原一句话：${brief}`,
    `当前本段有${current}个非空人物对白镜头，目标全片对白数量${context.requirements.dialogueCount ?? "未限定"}句。明确约束：${JSON.stringify(context.requirements)}。${range ? `全片之前已用${range.priorDialogueCount ?? 0}句，本段结束镜号${range.start + range.count}/${range.total}。` : "这是完整作品的对白总量。"}`,
    `当前非空人物对白的shotIndex：${JSON.stringify(original.shots.flatMap((shot, index) => shot.line.trim() && shot.speaker !== "旁白" ? [index] : []))}。${!range && context.requirements.dialogueCount !== undefined && current > context.requirements.dialogueCount ? `必须从这些已有对白中由你选择删去${current - context.requirements.dialogueCount}句，删去的位置line设为空；其余原句保留。` : "按明确数量与旁白约束选择修改位置。"}`,
    "减少对白数量必须把你选择删去的那一镜line设为空字符串，不得把四句挤成三镜长台词，也不得只声称已减少。没有修改的镜头不列入edits。",
    `逐镜清单（shotIndex从0开始，本次范围0至${context.count - 1}）：${JSON.stringify(original.shots.map((shot, shotIndex) => ({ shotIndex, characters: shot.characters, line: shot.line, speaker: shot.speaker })))}`,
    `${CONTEXT}${JSON.stringify({ ...context, requirements: requirements(context.requirements) })}`,
    '以上context中的originalText是保留的原完整方案数据，originalResultSHA256核对其UTF8字节。只返回JSON：{"schemaVersion":1,"dialogueEdits":[{"shotIndex":0,"line":""}]}。',
    "dialogueEdits每项必须有唯一整数shotIndex与line，speaker可省略；禁止其他字段。若更换说话人，只能选该镜characters中的人物或允许的旁白。line不超过200字。不要返回完整FilmPlan或解释。",
  ].join("\n");
}

export async function resolveFilmPlanText(raw: string, goal: string, spec: { count: number; seconds: number }, range?: FilmPlanRange, expectedRequirements?: FilmPlanRequirements): Promise<{ plan: FilmPlan; dialoguePatch?: FilmDialoguePatchAudit }> {
  const context = readFilmDialogueRepairContext(goal);
  if (!context) {
    const plan = parseFilmPlan(raw, spec, range, expectedRequirements);
    if (goal.includes("[[film-continuity:v2]]") && plan.schemaVersion !== 2) return fail();
    return { plan };
  }
  if (context.count !== spec.count || context.seconds !== spec.seconds || await filmDialogueSHA256(context.originalText) !== context.originalResultSHA256 || expectedRequirements !== undefined && JSON.stringify(requirements(expectedRequirements)) !== JSON.stringify(context.requirements)) return fail();
  const base = parseFilmPlan(context.originalText, spec, range);
  if (base.schemaVersion !== 2) return fail();
  const currentDialogue = base.shots.filter(shot => shot.line.trim() && shot.speaker !== "旁白").length;
  const hasForbiddenNarration = context.requirements.allowNarration === false && base.shots.some(shot => shot.line.trim() && shot.speaker === "旁白");
  // For an otherwise valid complete work with excess dialogue, this protocol is
  // deletion only. It cannot hide rewriting or adding another line behind a
  // net count reduction. Partial ranges and other requirement repairs retain
  // the general constrained line/speaker edit protocol below.
  const deleteOnly = !range && !hasForbiddenNarration && context.requirements.dialogueCount !== undefined && currentDialogue > context.requirements.dialogueCount;
  const original = json(context.originalText), patch = json(raw);
  if (!record(original) || !Array.isArray(original.shots) || !record(patch)) return fail();
  exact(patch, ["schemaVersion", "dialogueEdits"]);
  if (patch.schemaVersion !== 1 || !Array.isArray(patch.dialogueEdits) || !patch.dialogueEdits.length || patch.dialogueEdits.length > spec.count) return fail();
  const merged = structuredClone(original), edits = new Set<number>();
  for (const edit of patch.dialogueEdits) {
    if (!record(edit)) return fail();
    exact(edit, ["shotIndex", "line", "speaker"]);
    if (!Number.isSafeInteger(edit.shotIndex) || Number(edit.shotIndex) < 0 || Number(edit.shotIndex) >= spec.count || edits.has(Number(edit.shotIndex)) || typeof edit.line !== "string" || edit.line.length > 200 || edit.speaker !== undefined && (typeof edit.speaker !== "string" || !edit.speaker.trim() || edit.speaker.length > 40)) return fail();
    const index = Number(edit.shotIndex); edits.add(index);
    const row = (merged.shots as Record<string, unknown>[])[index];
    if (!record(row)) return fail();
    const source = (original.shots as Record<string, unknown>[])[index];
    if (deleteOnly && (!base.shots[index].line.trim() || base.shots[index].speaker === "旁白" || edit.line !== "" || edit.speaker !== undefined && edit.speaker !== source.speaker)) return fail();
    row.line = edit.line.trim();
    if (edit.speaker !== undefined) row.speaker = (edit.speaker as string).trim();
  }
  const exceptDialogue = (value: Record<string, unknown>) => ({ ...value, shots: (value.shots as Record<string, unknown>[]).map(({ line: _line, speaker: _speaker, ...shot }) => shot) });
  if (JSON.stringify(exceptDialogue(original)) !== JSON.stringify(exceptDialogue(merged))) return fail();
  const mergedPlanText = JSON.stringify(merged), plan = parseFilmPlan(mergedPlanText, spec, range, context.requirements);
  return { plan, dialoguePatch: { parentRunId: context.originalRunId, parentResultSHA256: context.originalResultSHA256, patchText: raw, patchSHA256: await filmDialogueSHA256(raw), mergedPlanText, mergedPlanSHA256: await filmDialogueSHA256(mergedPlanText), changedShotIndexes: [...edits].sort((a, b) => a - b) } };
}
