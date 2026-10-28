import { z } from "zod";

export const SCRIPT_SETTER_CATALOG_VERSION = "script-setter-v2-20261028";
const id = z.string().max(80);
const localId = z.string().regex(/^[A-Za-z][A-Za-z0-9_-]{0,47}$/);
const ids = (limit: number) => z.array(id).max(limit);
const scopeIds = ids(8);
const entityRef = z.object({ entityId: z.string().uuid(), revision: z.number().int().positive() }).strict();
const structureScope = z.object({
  scopeId: z.enum(["scene", "episode", "series"]),
  plotArc: z.enum(["three", "five"]).optional(),
  characterArc: z.object({ id: z.literal("hero"), characterIds: ids(5) }).strict().optional(),
  threadTopology: z.literal("parallel").optional(),
  presentation: z.literal("cross").optional(),
  chronology: z.literal("nonlinear").optional(),
  closure: z.literal("ring").optional(),
  serialization: z.literal("unit").optional(),
}).strict();

// A draft can be incomplete. Missing creative decisions are checked separately;
// malformed persisted data and unknown object fields never become executable input.
export const scriptSetterSelectionSchema = z.object({
  schemaVersion: z.literal(2),
  catalogVersion: z.literal(SCRIPT_SETTER_CATALOG_VERSION),
  primaryDirection: id,
  secondaryGenres: z.array(z.object({ id, purpose: z.string().max(500), scopeIds }).strict()).max(2),
  keywords: z.array(z.string().max(80)).max(3),
  audience: z.object({
    tagIds: ids(2), primaryPromise: z.string().max(400).optional(),
    market: z.object({ region: z.string().max(500), language: z.string().max(500), localization: z.string().max(500) }).strict().optional(),
  }).strict(),
  characters: z.array(z.object({ localId, entityRef: entityRef.optional(), displayName: z.string().max(80), tagIds: ids(5) }).strict()).max(5),
  relationships: z.array(z.object({ id: localId, tagId: z.literal("pair"), characterIds: ids(2) }).strict()).max(5),
  world: z.object({
    tracks: z.array(z.object({ id: localId, eraId: id, period: z.string().max(200).optional(), attributes: ids(4) }).strict()).max(2),
    transitions: z.array(z.object({ from: localId, to: localId, mechanism: z.string().max(800), carryItems: z.array(z.string().max(160)).max(8), retainedKnowledge: z.array(z.string().max(160)).max(8), cost: z.string().max(800) }).strict()).max(4),
  }).strict(),
  hooks: z.array(z.object({ id, priority: z.enum(["primary", "support"]), scopeIds }).strict()).max(3),
  look: z.object({ primaryId: id, accents: z.array(z.object({ id, dimension: z.enum(["light", "color", "texture", "camera"]), scopeIds }).strict()).max(2) }).strict(),
  structure: z.object({ scopes: z.array(structureScope).max(3) }).strict(),
  plannedEpisodes: z.number().int().min(1).max(20),
  outputScope: z.object({ kind: z.literal("scene"), targetId: localId.optional() }).strict(),
  customNotes: z.array(z.object({ field: id, text: z.string().max(2000) }).strict()).max(20),
  creativeIdea: z.string().max(2000).optional(),
  presetRef: z.object({ id, revision: z.number().int().positive() }).strict().optional(),
}).strict();

export type ScriptSetterSelectionV2 = z.infer<typeof scriptSetterSelectionSchema>;
export type ScriptSetterIssue = { path: string; message: string; severity: "missing" | "conflict" | "advisory" };
export type ScriptSetterChoice = { id: string; name: string; line: string; dimension?: string; still?: string };
export type ScriptSetterCatalog = {
  schemaVersion: 2; version: string; compilerVersion: string;
  groups: { id: string; label: string; limit: number; choices: ScriptSetterChoice[] }[];
  directions: { id: string; name: string; audience: string; opening: string; keywords: string[] }[];
  presets: { id: string; name: string; revision: number; primaryDirection: string; tagIds: string[]; defaults?: ScriptSetterSelectionV2 }[];
};
export type ScriptSetterConstraint = { id: string; [key: string]: unknown };
export type ScriptSetterPreview = {
  selection: ScriptSetterSelectionV2; digest: string; compilerVersion: string; compiledText: string;
  constraints: ScriptSetterConstraint[]; sourcePins: unknown[];
};
export type ScriptSetterBriefRef = { id: string; revision: number; digest: string };
export type ScriptSetterBrief = ScriptSetterPreview & ScriptSetterBriefRef & { updatedAt: string };
export type ScriptSetterScope = { projectId: string; branchId: string; scriptEntityId: string };
export type ScriptSetterRunBinding = {
  schemaVersion: 2; briefRef: ScriptSetterBriefRef; brief: ScriptSetterBrief;
  sources: { kind: string; id: string; revision: number; title: string; content: string; properties: unknown }[];
  requestGoal: string; requestDigest: string; inputDigest: string;
  recentMessages?: { role: 'user' | 'agent'; text: string }[];
};

export function emptyScriptSetterSelection(): ScriptSetterSelectionV2 {
  return {
    schemaVersion: 2, catalogVersion: SCRIPT_SETTER_CATALOG_VERSION, primaryDirection: "guofeng",
    secondaryGenres: [], keywords: [], audience: { tagIds: [] }, characters: [], relationships: [],
    world: { tracks: [], transitions: [] }, hooks: [], look: { primaryId: "", accents: [] },
    structure: { scopes: [{ scopeId: "scene" }] }, plannedEpisodes: 1, outputScope: { kind: "scene" }, customNotes: [], creativeIdea: "",
  };
}

export function parseScriptSetterSelection(value: unknown): ScriptSetterSelectionV2 | null {
  const parsed = scriptSetterSelectionSchema.safeParse(value);
  return parsed.success ? parsed.data : null;
}

/** Object key order is immaterial. Array order stays intact because the order of
 * characters, story tracks and narrative choices can carry an author's meaning. */
export function scriptSetterSelectionKey(value: unknown): string {
  const ordered = (item: unknown): unknown => Array.isArray(item) ? item.map(ordered)
    : item && typeof item === "object" ? Object.fromEntries(Object.entries(item).filter(([, v]) => v !== undefined).sort(([a], [b]) => a.localeCompare(b)).map(([key, v]) => [key, ordered(v)])) : item;
  return JSON.stringify(ordered(value));
}

/** Formal compilation canonicalizes unordered tag sets; drafts retain the author's
 * editing order. Optional empty prose fields have the same semantic meaning as absence. */
export function scriptSetterSemanticKey(selection: ScriptSetterSelectionV2): string {
  const value = structuredClone(selection);
  value.keywords.sort(); value.audience.tagIds.sort();
  if (!value.audience.primaryPromise) delete value.audience.primaryPromise;
  value.characters.forEach(c => c.tagIds.sort()); value.characters.sort((a, b) => a.localId.localeCompare(b.localId));
  value.secondaryGenres.forEach(f => f.scopeIds.sort()); value.secondaryGenres.sort((a, b) => a.id.localeCompare(b.id));
  value.relationships.forEach(r => r.characterIds.sort()); value.relationships.sort((a, b) => a.id.localeCompare(b.id));
  value.world.tracks.forEach(t => { t.attributes.sort(); if (!t.period) delete t.period; });
  value.world.transitions.forEach(t => { t.carryItems.sort(); t.retainedKnowledge.sort(); });
  value.hooks.forEach(h => h.scopeIds.sort()); value.look.accents.forEach(a => a.scopeIds.sort());
  value.hooks.sort((a, b) => a.id.localeCompare(b.id));
  value.structure.scopes.sort((a, b) => a.scopeId.localeCompare(b.scopeId));
  value.structure.scopes.forEach(s => s.characterArc?.characterIds.sort());
  value.customNotes.sort((a, b) => a.field.localeCompare(b.field));
  if (!value.creativeIdea) delete value.creativeIdea;
  return scriptSetterSelectionKey(value);
}

export function validateScriptSetterSelection(selection: ScriptSetterSelectionV2, catalog?: ScriptSetterCatalog): ScriptSetterIssue[] {
  const issues: ScriptSetterIssue[] = [];
  const add = (path: string, message: string, severity: ScriptSetterIssue["severity"] = "missing") => issues.push({ path, message, severity });
  if (!selection.primaryDirection) add("primaryDirection", "先选一种创作方向");
  const duplicates = (list: string[], path: string) => { if (new Set(list).size !== list.length) add(path, "同一选项不能重复", "conflict"); };
  duplicates(selection.audience.tagIds, "audience.tagIds");
  duplicates(selection.characters.map(c => c.localId), "characters");
  duplicates(selection.world.tracks.map(t => t.id), "world.tracks");
  duplicates(selection.structure.scopes.map(s => s.scopeId), "structure.scopes");
  duplicates(selection.hooks.map(h => h.id), "hooks");
  if (selection.hooks.length && selection.hooks.filter(h => h.priority === "primary").length !== 1) add("hooks", "选一个主看点，其余作为辅助");
  const characterIds = new Set(selection.characters.map(c => c.localId));
  const roleCount = new Set([...selection.characters.flatMap(c => c.tagIds), ...selection.relationships.map(r => r.tagId)]).size;
  if (roleCount > 5) add("characters", "角色标签合计最多五项", "conflict");
  selection.characters.forEach((character, index) => {
    if (!character.localId || !character.displayName.trim()) add(`characters.${index}`, "给这位人物一个名字或称呼");
    duplicates(character.tagIds, `characters.${index}.tagIds`);
    if (character.tagIds.includes("pair")) add(`characters.${index}.tagIds`, "双强需要绑定两个人物关系", "conflict");
    if (character.tagIds.some(id => id === "dragon" || id === "other") && !selection.customNotes.some(n => n.field === `character:${character.localId}` && n.text.trim())) add(`characters.${index}`, "补充这位人物的其他设定或龙王含义");
  });
  selection.relationships.forEach((relationship, index) => {
    if (relationship.characterIds.length !== 2 || new Set(relationship.characterIds).size !== 2 || relationship.characterIds.some(c => !characterIds.has(c))) add(`relationships.${index}`, "关系标签需要绑定两位不同的已有草稿人物");
  });
  const tracks = new Set(selection.world.tracks.map(t => t.id));
  if (selection.world.tracks.length === 2 && !selection.world.transitions.some(t => tracks.has(t.from) && tracks.has(t.to) && t.from !== t.to && t.mechanism.trim())) add("world.transitions", "说明两条时空线是穿越、回忆还是平行叙事");
  selection.world.transitions.forEach((transition, index) => {
    if (!tracks.has(transition.from) || !tracks.has(transition.to) || transition.from === transition.to) add(`world.transitions.${index}`, "时空关系必须连接两条不同的有效时空线", "conflict");
  });
  selection.world.tracks.forEach((track, index) => {
    if (track.eraId === "other" && !selection.customNotes.some(n => n.field === `world:${track.id}` && n.text.trim())) add(`world.tracks.${index}`, "补充这条时空线的其他时代设定");
  });
  selection.structure.scopes.forEach((scope, index) => {
    if (scope.characterArc && (!scope.characterArc.characterIds.length || scope.characterArc.characterIds.some(id => !characterIds.has(id)))) add(`structure.scopes.${index}.characterArc`, "英雄旅程需要绑定当前人物");
  });
  const market = selection.audience.market;
  if (selection.audience.tagIds.includes("overseas") && (!market?.region.trim() || !market.language.trim())) add("audience.market", "出海需要明确目标地区和语言");
  if (selection.hooks.some(h => h.id === "homage") && !selection.customNotes.some(n => n.field === "ip-source" && n.text.trim())) add("customNotes.ip-source", "补充二创可用的原材料与改编边界");
  if (selection.look.accents.some(a => !a.dimension.trim())) add("look.accents", "说明辅助画风影响哪个视觉维度");
  if (selection.look.primaryId === "custom" && !selection.customNotes.some(n => n.field === "look" && n.text.trim())) add("customNotes.look", "补充自定义画风的具体要求");
  if (selection.audience.tagIds.includes("other") && !selection.customNotes.some(n => n.field === "audience" && n.text.trim())) add("customNotes.audience", "补充其他目标受众的具体要求");
  const broadScope = new Set(["scene", "episode", "series"]);
  for (let i = 0; i < selection.look.accents.length; i++) for (let j = i + 1; j < selection.look.accents.length; j++) {
    const a = selection.look.accents[i], b = selection.look.accents[j];
    if (a.dimension === b.dimension && a.scopeIds.some(s => b.scopeIds.includes(s) || broadScope.has(s) || b.scopeIds.some(t => broadScope.has(t)))) add("look.accents", "同一范围的同一视觉维度需要选定一种辅助处理，或拆开范围", "conflict");
  }
  duplicates(selection.customNotes.map(n => n.field), "customNotes");
  if (catalog) {
    if (catalog.version !== selection.catalogVersion) add("catalogVersion", "设定目录已变更，请重新核对", "conflict");
    if (selection.primaryDirection && !catalog.directions.some(d => d.id === selection.primaryDirection)) add("primaryDirection", "创作方向不在当前目录中", "conflict");
    const group = (name: string) => catalog.groups.find(g => g.id === name)?.choices;
    const check = (names: string[], list: readonly string[], path: string) => {
      const choices = names.flatMap(name => group(name) ?? []);
      if (choices.length) list.forEach(value => { if (value && !choices.some(c => c.id === value)) add(path, `选项 ${value} 不在当前目录中`, "conflict"); });
    };
    check(["audience"], selection.audience.tagIds, "audience");
    check(["roles"], [...selection.characters.flatMap(c => c.tagIds), ...selection.relationships.map(r => r.tagId)], "characters");
    check(["era", "eras"], selection.world.tracks.map(t => t.eraId), "world");
    check(["hooks"], selection.hooks.map(h => h.id), "hooks");
    check(["look", "looks"], [selection.look.primaryId, ...selection.look.accents.map(a => a.id)], "look");
  }
  return issues;
}

export function scriptSetterSummary(selection: ScriptSetterSelectionV2, catalog?: ScriptSetterCatalog): string {
  const all = catalog?.groups.flatMap(g => g.choices) ?? [];
  const name = (value: string) => all.find(c => c.id === value)?.name ?? value;
  const direction = catalog?.directions.find(d => d.id === selection.primaryDirection)?.name ?? selection.primaryDirection;
  const people = selection.characters.map(c => `${c.displayName || "未命名人物"}（${c.tagIds.map(name).join("、") || "身份自动"}）`).join("；");
  return [direction, selection.audience.tagIds.map(name).join("、"), people, selection.hooks.map(h => `${h.priority === "primary" ? "主看点" : "辅助"} ${name(h.id)}`).join("、"), `规划${selection.plannedEpisodes}集，本次只写一场`].filter(Boolean).join(" · ");
}
