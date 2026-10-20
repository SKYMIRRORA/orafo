import type { Project, Shot, StoryCard, Workbook } from "@/lib/studio";
import { WORKBOOK_KEYS, type WorkbookKey } from "./mapping";

type Card = StoryCard | Shot;

const CARD_FIELDS = ["title", "prompt", "position", "duration", "movement", "characters", "scenes", "layout", "layouts", "notes", "dialogueSpeakerId", "filmContinuity", "filmImageReviews"] as const;
const PROJECT_FIELDS = ["title", "favorite", "kind", "style", "ratio", "prompt"] as const;

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
const pick = <T>(base: T, target: T, remote: T) => (same(target, base) ? remote : target);

function changes(base: Card, target: Card) {
  const was: Partial<Shot> = base;
  const now: Partial<Shot> = target;
  const changed: Partial<Shot> = {};
  for (const field of CARD_FIELDS) if (!same(now[field], was[field])) Object.assign(changed, { [field]: now[field] });
  if ((now.takeId ?? "") !== (was.takeId ?? "")) Object.assign(changed, { takeId: now.takeId, image: now.image, video: now.video });
  return changed;
}

function mergeCard<T extends Card>(base: T | undefined, target: T, remote: T | undefined): T {
  return base && remote ? { ...remote, ...changes(base, target) } : target;
}

function mergeScript(base: StoryCard | undefined, target: StoryCard, remote: StoryCard): StoryCard {
  const card = mergeCard(base, target, remote);
  if (!base) return card;
  return { ...card, messages: pick(base.messages, target.messages, remote.messages), scriptStudio: pick(base.scriptStudio, target.scriptStudio, remote.scriptStudio) };
}

// A changed card survives even when the remote no longer lists it: a placeholder card drops out of the snapshot as soon
// as a real card of its kind exists, and what was typed into it must still be saved.
function mergeCards<T extends Card>(base: T[], target: T[], remote: T[]): T[] {
  const inBase = new Map(base.map((card) => [card.id, card]));
  const inRemote = new Map(remote.map((card) => [card.id, card]));
  const inTarget = new Set(target.map((card) => card.id));
  const kept = new Map<string, T>();
  for (const card of target) {
    const old = inBase.get(card.id);
    if (!old || inRemote.has(card.id) || Object.keys(changes(old, card)).length) kept.set(card.id, mergeCard(old, card, inRemote.get(card.id)));
  }
  for (const card of remote) if (!inBase.has(card.id) && !inTarget.has(card.id)) kept.set(card.id, card);
  const order = (list: T[], among: { has(id: string): boolean }) => list.flatMap((card) => (among.has(card.id) ? [card.id] : [])).join();
  if (order(target, inBase) !== order(base, inTarget)) return [...kept.values()];
  return [...remote, ...target.filter((card) => !inRemote.has(card.id))].flatMap((card) => kept.get(card.id) ?? []);
}

export function rebaseProject(base: Project, target: Project, remote: Project): Project {
  const project = { ...remote };
  for (const field of PROJECT_FIELDS) Object.assign(project, { [field]: pick(base[field], target[field], remote[field]) });
  const note = (p: Project, key: WorkbookKey) => p.workbook?.[key] ?? "";
  project.workbook = Object.fromEntries(WORKBOOK_KEYS.map((key) => [key, pick(note(base, key), note(target, key), note(remote, key))])) as Workbook;
  // The story is a single slot: keeping the editor's card next to a different remote one would plan deleting the remote one.
  project.script = target.script.id === remote.script.id ? mergeScript(base.script.id === target.script.id ? base.script : undefined, target.script, remote.script) : remote.script;
  project.characters = mergeCards(base.characters, target.characters, remote.characters);
  project.scenes = mergeCards(base.scenes, target.scenes, remote.scenes);
  project.shots = mergeCards(base.shots, target.shots, remote.shots);
  return project;
}
