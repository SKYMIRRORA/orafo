import { composeSkillPrompt, filterSkills, type Skill } from "@/lib/studio";
import { readAccountControlsState, saveAccountControls, subscribeAccountControls } from './account-controls';
import { getSessionScope, onSessionScope } from './session-scope';

export type ComposerSkillTab = "general" | "starred" | "mine";
export type ComposerModels = { image?: string; video?: string; audio?: string };

const MODEL_KEY = "orafo.composer.models";
const STAR_KEY = "orafo.skills.starred";
const EMPTY: ComposerModels = {};

export const composerGeneration = {
  manual: { title: "手动生成", detail: "创作助手每次生成前询问" },
  automatic: { title: "自动准备偏好", detail: "只保存准备偏好；每次仍需确认报价，没有连续运行", enabled: true as const },
};

const listeners = new Set<() => void>();
let cache: ComposerModels = EMPTY;
let loaded = false;

function cleanId(value: unknown) {
  if (typeof value !== "string") return undefined;
  const id = value.trim();
  if (!id || id.length > 80 || /\s/.test(id)) return undefined;
  return id;
}

export function parseComposerModels(raw: string | null): ComposerModels {
  if (!raw) return EMPTY;
  try {
    const parsed = JSON.parse(raw) as { image?: unknown; video?: unknown; audio?: unknown };
    if (!parsed || typeof parsed !== "object") return EMPTY;
    const next: ComposerModels = {};
    const image = cleanId(parsed.image);
    const video = cleanId(parsed.video);
    const audio = cleanId(parsed.audio);
    if (image) next.image = image;
    if (video) next.video = video;
    if (audio) next.audio = audio;
    return next.image || next.video || next.audio ? next : EMPTY;
  } catch {
    return EMPTY;
  }
}

export function readComposerModels(): ComposerModels {
  try {
    return parseComposerModels(globalThis.localStorage?.getItem(MODEL_KEY) ?? null);
  } catch {
    return EMPTY;
  }
}

export function getComposerModels() {
  const account = readAccountControlsState();
  // Authenticated choices belong to this actor/workspace, including an empty
  // server preference. Never import the old unscoped localStorage bytes.
  if (account.phase !== 'unavailable') return account.value.composerModels ?? EMPTY;
  if (getSessionScope().phase !== 'unknown') return EMPTY;
  if (!loaded) {
    cache = readComposerModels();
    loaded = true;
  }
  return cache;
}

/** Stable SSR hydration snapshot; remote persistence is /account/preferences. */
export function getComposerModelsServerSnapshot() {
  return EMPTY;
}

export function subscribeComposerModels(listener: () => void) {
  listeners.add(listener);
  const unsubscribe = subscribeAccountControls(listener);
  const unsubscribeSession = onSessionScope(listener);
  return () => { listeners.delete(listener); unsubscribe(); unsubscribeSession(); };
}

function packModels(next: ComposerModels): ComposerModels {
  const packed: ComposerModels = {};
  if (next.image) packed.image = next.image;
  if (next.video) packed.video = next.video;
  if (next.audio) packed.audio = next.audio;
  return packed.image || packed.video || packed.audio ? packed : EMPTY;
}

function publish(next: ComposerModels) {
  cache = packModels(next);
  loaded = true;
  for (const listener of listeners) listener();
}

export function writeComposerModel(modality: "image" | "video" | "audio", id: string) {
  const clean = cleanId(id);
  if (!clean) return false;
  const account = readAccountControlsState();
  if (account.phase !== 'unavailable') {
    return saveAccountControls({ ...account.value, composerModels:packModels({ ...account.value.composerModels, [modality]:clean }) });
  }
  if (getSessionScope().phase !== 'unknown') return false;
  const current = loaded ? cache : readComposerModels();
  const next = packModels({ ...current, [modality]: clean });
  try { globalThis.localStorage?.setItem(MODEL_KEY, JSON.stringify(next)); } catch { /* this page still keeps the choice */ }
  publish(next);
  return true;
}

export function clearComposerModels() {
  try { globalThis.localStorage?.removeItem(MODEL_KEY); } catch { /* ignore */ }
  publish(EMPTY);
}

const EMPTY_STARRED: string[] = [];
let starredSnapshot: string[] = EMPTY_STARRED;

/** Keep useSyncExternalStore getSnapshot referentially stable across renders. */
function cacheStarredSnapshot(next: string[]): string[] {
  if (next.length === starredSnapshot.length && next.every((id, index) => id === starredSnapshot[index])) {
    return starredSnapshot;
  }
  starredSnapshot = next.length === 0 ? EMPTY_STARRED : next;
  return starredSnapshot;
}

export function parseStarredSkillIds(raw: string | null, valid: readonly string[]) {
  try {
    const parsed = JSON.parse(raw ?? "null") as unknown;
    if (!Array.isArray(parsed)) return EMPTY_STARRED;
    const allowed = new Set(valid);
    const next = parsed.filter((id): id is string => typeof id === "string" && allowed.has(id));
    return next.length === 0 ? EMPTY_STARRED : next;
  } catch {
    return EMPTY_STARRED;
  }
}

export function readStarredSkillIds(valid: readonly string[]) {
  const account = readAccountControlsState();
  // Authenticated stars belong to this actor/workspace via /account/preferences.
  // Always cache: parseStarredSkillIds allocates, and a fresh [] after login
  // was tripping React getSnapshot-should-be-cached -> Maximum update depth.
  if (account.phase !== "unavailable") {
    return cacheStarredSnapshot(parseStarredSkillIds(JSON.stringify(account.value.starredSkillIds ?? []), valid));
  }
  if (getSessionScope().phase !== "unknown") return cacheStarredSnapshot(EMPTY_STARRED);
  try {
    return cacheStarredSnapshot(parseStarredSkillIds(globalThis.localStorage?.getItem(STAR_KEY) ?? null, valid));
  } catch {
    return cacheStarredSnapshot(EMPTY_STARRED);
  }
}

export function writeStarredSkillIds(ids: readonly string[], valid: readonly string[]) {
  const cleaned = parseStarredSkillIds(JSON.stringify([...ids]), valid);
  const account = readAccountControlsState();
  if (account.phase !== "unavailable") {
    return saveAccountControls({ ...account.value, starredSkillIds: cleaned });
  }
  if (getSessionScope().phase !== "unknown") return false;
  try {
    globalThis.localStorage?.setItem(STAR_KEY, JSON.stringify(cleaned));
  } catch {
    /* page still keeps in-memory callers */
  }
  return true;
}

export function toggleStarredSkillId(id: string, valid: readonly string[]) {
  const current = readStarredSkillIds(valid);
  const next = current.includes(id) ? current.filter((item) => item !== id) : [...current, id];
  return writeStarredSkillIds(next, valid);
}

export function filterComposerSkills(list: Skill[], tab: ComposerSkillTab, query: string, starred: string[], category = "all") {
  // No local/server store for user-authored skills yet — keep 「我的」 honestly empty.
  if (tab === "mine") return [];
  return filterSkills(list, tab === "starred" ? "starred" : "all", query, starred)
    .filter(skill => category === "all" || skill.category === category);
}

export function applySkillInstruction(skill: Skill, current: string, limit = 2000) {
  const idea = current.trim();
  const prompt = composeSkillPrompt(skill);
  const original = skill.prompt.trim();
  const included = [prompt, original].some(text => idea === text || idea.startsWith(`${text}\n`));
  const next = !idea ? prompt : included ? idea : composeSkillPrompt(skill, idea);
  if(next.length > limit)throw new Error('技能和当前要求超出输入上限，请精简要求或从技能详情创建项目');
  return next;
}
