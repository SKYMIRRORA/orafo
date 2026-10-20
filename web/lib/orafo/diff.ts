import type { Point, Project, Shot, StoryCard } from "@/lib/studio";
import { TAG, WORKBOOK_KEYS, defaultMode, designProperties, posterLayout, type SyncIndex } from "./mapping";
import { scriptContent } from "./script-content";
import { structuredScriptSave } from "./structured-script-save";

export type PlannedCommand = {
  type: string;
  payload: Record<string, unknown>;
  entityIds: string[];
  usageIds?: string[];
  expected: Record<string, number>;
  refetchAfter: boolean;
};

type Kind = "script" | "character" | "scene" | "shot" | "poster";
type Entry = { kind: Kind; card: StoryCard | Shot; order: number };

const ENTITY_TYPE: Record<Kind, string> = { script: "text", character: "character", scene: "location", shot: "shot", poster: "design" };
const FALLBACK_TITLE: Record<Kind, string> = { script: "故事", character: "人物", scene: "场景", shot: "分镜", poster: "图文" };
const LINKS = [
  { field: "characters", type: "character_in_shot" },
  { field: "scenes", type: "location_in_shot" },
] as const;
const TITLE_MAX = 80;
const MOVE_BATCH = 500;

function entries(project: Project): Map<string, Entry> {
  const map = new Map<string, Entry>();
  map.set(project.script.id, { kind: "script", card: project.script, order: 0 });
  project.characters.forEach((card, order) => map.set(card.id, { kind: "character", card, order }));
  project.scenes.forEach((card, order) => map.set(card.id, { kind: "scene", card, order }));
  let shotOrder = 0;
  for (const card of project.shots) {
    if (card.kind === "poster") map.set(card.id, { kind: "poster", card, order: 0 });
    else map.set(card.id, { kind: "shot", card, order: shotOrder++ });
  }
  return map;
}

const cleanTitle = (title: string) => title.trim().slice(0, TITLE_MAX);
const samePoint = (a?: Point, b?: Point) => (a?.x ?? 0) === (b?.x ?? 0) && (a?.y ?? 0) === (b?.y ?? 0);
const asShot = (entry: Entry) => entry.card as Shot;
const links = (shot: Shot, field: "characters" | "scenes") => shot[field] ?? [];
const sameLayout = (a: Shot, b: Shot) => JSON.stringify(a.layout ?? null) === JSON.stringify(b.layout ?? null);
const layoutMap = (shot: Shot) => (shot.layouts && Object.keys(shot.layouts).length ? shot.layouts : null);
const samePoster = (a: Shot, b: Shot) => sameLayout(a, b) && JSON.stringify(layoutMap(a)) === JSON.stringify(layoutMap(b));
const contentOf = (entry: Entry) => entry.kind === "script" ? scriptContent(entry.card) : entry.card.prompt;

function sameCard(a: Entry, b: Entry) {
  if (a.card.title !== b.card.title || contentOf(a) !== contentOf(b) || !samePoint(a.card.position, b.card.position)) return false;
  if (JSON.stringify(a.card.filmContinuity) !== JSON.stringify(b.card.filmContinuity)) return false;
  if (JSON.stringify(a.card.filmImageReviews) !== JSON.stringify(b.card.filmImageReviews)) return false;
  if (a.kind === "poster" || b.kind === "poster") return a.kind === b.kind && samePoster(asShot(a), asShot(b));
  if (a.kind !== "shot") return true;
  const x = asShot(a);
  const y = asShot(b);
  return x.duration === y.duration && x.movement === y.movement && (x.notes ?? "") === (y.notes ?? "") && x.dialogueSpeakerId === y.dialogueSpeakerId && LINKS.every(({ field }) => links(x, field).join() === links(y, field).join());
}

function createCommand(id: string, entry: Entry): PlannedCommand {
  const { card, kind } = entry;
  const payload: Record<string, unknown> = { id, type: ENTITY_TYPE[kind], title: cleanTitle(card.title) || FALLBACK_TITLE[kind], content: contentOf(entry) };
  if (kind === "poster") {
    payload.properties = designProperties(asShot(entry).layout, {}, asShot(entry).layouts);
  } else if (kind === "shot") {
    const shot = asShot(entry);
    payload.properties = { shotNumber: entry.order + 1, durationSeconds: shot.duration, ...(shot.movement ? { movement: shot.movement } : {}), ...(shot.notes ? { notes: shot.notes } : {}), ...(shot.dialogueSpeakerId !== undefined ? { dialogueSpeakerId: shot.dialogueSpeakerId } : {}), ...(shot.filmContinuity ? { filmContinuity: shot.filmContinuity } : {}) };
  } else if (kind === "script") {
    payload.properties = { tags: [TAG.story] };
  } else if (card.filmContinuity) {
    payload.properties = { filmContinuity: card.filmContinuity };
  }
  if (card.filmImageReviews !== undefined) payload.properties = { ...(payload.properties as Record<string, unknown> ?? {}), filmImageReviews: card.filmImageReviews };
  payload.x = card.position?.x ?? 0;
  payload.y = card.position?.y ?? 0;
  return { type: "entity.create", payload, entityIds: [id], expected: {}, refetchAfter: true };
}

export function createEntityCommand(project: Project, cardId: string): PlannedCommand | null {
  const entry = entries(project).get(cardId);
  return entry ? createCommand(cardId, entry) : null;
}

function adoption(index: SyncIndex, id: string, was: string, now: string): PlannedCommand | null {
  if (was === now) return null;
  const revision = index.entities[id].revision;
  if (now) {
    const take = index.takes[now];
    if (take?.entityId !== id) return null;
    return { type: "take.select", payload: { id: now }, entityIds: [id], expected: { [now]: take.revision, [id]: revision }, refetchAfter: true };
  }
  const selected = Object.entries(index.takes).filter(([, take]) => take.entityId === id && take.selected);
  if (!selected.length) return null;
  return { type: "take.clear", payload: { entityId: id }, entityIds: [id], expected: { [id]: revision, ...Object.fromEntries(selected.map(([takeId, take]) => [takeId, take.revision])) }, refetchAfter: true };
}

function storedNotes(properties: Record<string, unknown> | undefined) {
  return typeof properties?.notes === "string" ? properties.notes : "";
}

function writeNotes(properties: Record<string, unknown>, notes: string) {
  if (notes) properties.notes = notes;
  else delete properties.notes;
}

function shotProperties(index: SyncIndex, id: string, prev: Shot, next: Shot, number: number) {
  const properties = { ...index.entities[id].properties };
  let changed = false;
  if (Number(properties.shotNumber) !== number) {
    properties.shotNumber = number;
    changed = true;
  }
  if (prev.duration !== next.duration) {
    properties.durationSeconds = next.duration;
    changed = true;
  }
  if (prev.movement !== next.movement) {
    if (next.movement) properties.movement = next.movement;
    else delete properties.movement;
    changed = true;
  }
  const notes = next.notes ?? "";
  if (storedNotes(index.entities[id].properties) !== notes) {
    writeNotes(properties, notes);
    changed = true;
  }
  if (prev.dialogueSpeakerId !== next.dialogueSpeakerId) {
    if (next.dialogueSpeakerId === undefined) delete properties.dialogueSpeakerId;
    else properties.dialogueSpeakerId = next.dialogueSpeakerId;
    changed = true;
  }
  if (JSON.stringify(prev.filmContinuity) !== JSON.stringify(next.filmContinuity)) {
    if (next.filmContinuity === undefined) delete properties.filmContinuity;
    else properties.filmContinuity = next.filmContinuity;
    changed = true;
  }
  if (JSON.stringify(prev.filmImageReviews) !== JSON.stringify(next.filmImageReviews)) {
    if (next.filmImageReviews === undefined) delete properties.filmImageReviews;
    else properties.filmImageReviews = next.filmImageReviews;
    changed = true;
  }
  return changed ? properties : null;
}

export function planCommands(prev: Project, next: Project, index: SyncIndex): PlannedCommand[] {
  const head: PlannedCommand[] = [];
  const creates: PlannedCommand[] = [];
  const updates: PlannedCommand[] = [];
  const adoptions: PlannedCommand[] = [];
  const linkCreates: PlannedCommand[] = [];
  const linkDeletes: PlannedCommand[] = [];
  const deletes: PlannedCommand[] = [];
  const moves: { items: { id: string; x: number; y: number }[]; entityIds: string[]; expected: Record<string, number> } = { items: [], entityIds: [], expected: {} };

  const project: Record<string, unknown> = {};
  const name = next.title.trim().slice(0, 60);
  if (name && name !== prev.title) project.name = name;
  if (prev.favorite !== next.favorite || prev.kind !== next.kind) {
    const tags = index.tags.filter((tag) => tag !== TAG.favorite && !tag.startsWith(TAG.mode));
    if (next.favorite) tags.push(TAG.favorite);
    if (next.kind !== defaultMode(index.kind)) tags.push(`${TAG.mode}${next.kind}`);
    project.tags = tags;
  }
  if (Object.keys(project).length) head.push({ type: "project.update", payload: project, entityIds: [], expected: { [index.projectId]: index.projectRevision }, refetchAfter: false });

  const brief: Record<string, unknown> = {};
  if (prev.style !== next.style) brief.style = next.style;
  if (prev.ratio !== next.ratio) brief.aspectRatio = next.ratio;
  if (prev.prompt !== next.prompt) brief.goal = next.prompt;
  if (Object.keys(brief).length) head.push({ type: "brief.revise", payload: { id: index.briefId, ...brief }, entityIds: [], expected: { [index.briefId]: index.briefRevision }, refetchAfter: false });

  const before = entries(prev);
  const after = entries(next);
  const created = new Set<string>();
  const virtual = new Set([index.virtual.script, index.virtual.shot].filter((id): id is string => !!id));
  const queuedRelations = new Set<string>();
  const deleteRelation = (key: string) => {
    const relation = index.relations[key];
    if (!relation || queuedRelations.has(relation.id)) return;
    queuedRelations.add(relation.id);
    linkDeletes.push({ type: "relation.delete", payload: { id: relation.id }, entityIds: [], expected: { [relation.id]: relation.revision }, refetchAfter: true });
  };
  const exists = (id: string) => !!index.entities[id] || created.has(id);

  for (const [id, entry] of after) {
    const old = before.get(id);
    const known = index.entities[id];
    const hidden = index.hidden[id];
    if (!known && hidden && !old) {
      creates.push({ type: "board.item.create", payload: { entityId: id, x: entry.card.position?.x ?? 0, y: entry.card.position?.y ?? 0 }, entityIds: [id], expected: {}, refetchAfter: true });
      created.add(id);
      const payload: Record<string, unknown> = { id };
      const title = cleanTitle(entry.card.title);
      if (title && title !== hidden.title) payload.title = title;
      if (contentOf(entry) !== hidden.content) payload.content = contentOf(entry);
      if (entry.kind === "poster") {
        const properties = designProperties(asShot(entry).layout, hidden.properties, asShot(entry).layouts);
        const current = designProperties(posterLayout(hidden.properties), hidden.properties);
        if (JSON.stringify(current) !== JSON.stringify(properties)) payload.properties = properties;
      } else if (entry.kind === "shot") {
        const shot = asShot(entry);
        const properties: Record<string, unknown> = { ...hidden.properties, shotNumber: entry.order + 1, durationSeconds: shot.duration, ...(shot.movement ? { movement: shot.movement } : {}) };
        if (typeof shot.notes === "string") writeNotes(properties, shot.notes);
        if (shot.dialogueSpeakerId !== undefined) properties.dialogueSpeakerId = shot.dialogueSpeakerId;
        if (shot.filmContinuity !== undefined) properties.filmContinuity = shot.filmContinuity;
        if (["shotNumber", "durationSeconds", "movement", "notes", "dialogueSpeakerId", "filmContinuity"].some((key) => JSON.stringify(hidden.properties[key]) !== JSON.stringify(properties[key]))) payload.properties = properties;
      } else if (entry.card.filmContinuity !== undefined && JSON.stringify(entry.card.filmContinuity) !== JSON.stringify(hidden.properties.filmContinuity)) {
        payload.properties = { ...hidden.properties, filmContinuity: entry.card.filmContinuity };
      }
      if (entry.card.filmImageReviews !== undefined && JSON.stringify(entry.card.filmImageReviews) !== JSON.stringify(hidden.properties.filmImageReviews)) payload.properties = { ...hidden.properties, ...(payload.properties as Record<string, unknown> ?? {}), filmImageReviews: entry.card.filmImageReviews };
      if (Object.keys(payload).length > 1) updates.push({ type: "entity.update", payload, entityIds: [id], expected: { [id]: hidden.revision }, refetchAfter: true });
      continue;
    }
    if (!known) {
      if (!old || (virtual.has(id) && !sameCard(old, entry))) {
        creates.push(createCommand(id, entry));
        created.add(id);
      }
      continue;
    }
    if (!old) continue;
    const payload: Record<string, unknown> = { id };
    const title = cleanTitle(entry.card.title);
    if (title && title !== old.card.title) payload.title = title;
    if (contentOf(entry) !== contentOf(old) && !known.structured) payload.content = contentOf(entry);
    if (entry.kind === "script" && known.structured && old.card.prompt !== entry.card.prompt) {
      const save = structuredScriptSave({ entityId: id, entityRevision: known.revision, state: known.structuredDocument, before: old.card.prompt, text: entry.card.prompt });
      if (save) updates.push(save);
    }
    if (entry.kind === "poster") {
      if (!samePoster(asShot(old), asShot(entry))) payload.properties = designProperties(asShot(entry).layout, known.properties, asShot(entry).layouts);
    } else if (entry.kind === "shot" && known.type !== "design") {
      const properties = shotProperties(index, id, asShot(old), asShot(entry), entry.order + 1);
      if (properties) payload.properties = properties;
    } else if (JSON.stringify(old.card.filmContinuity) !== JSON.stringify(entry.card.filmContinuity)) {
      const properties = { ...known.properties };
      if (entry.card.filmContinuity === undefined) delete properties.filmContinuity;
      else properties.filmContinuity = entry.card.filmContinuity;
      payload.properties = properties;
    }
    if (entry.kind !== "shot" && JSON.stringify(old.card.filmImageReviews) !== JSON.stringify(entry.card.filmImageReviews)) {
      const properties = { ...known.properties, ...(payload.properties as Record<string, unknown> ?? {}) };
      if (entry.card.filmImageReviews === undefined) delete properties.filmImageReviews;
      else properties.filmImageReviews = entry.card.filmImageReviews;
      payload.properties = properties;
    }
    if (Object.keys(payload).length > 1) updates.push({ type: "entity.update", payload, entityIds: [id], expected: { [id]: known.revision }, refetchAfter: false });
    const adopt = adoption(index, id, old.card.takeId ?? "", entry.card.takeId ?? "");
    if (adopt) adoptions.push(adopt);
    if (known.boardItemId && !samePoint(old.card.position, entry.card.position)) {
      moves.items.push({ id: known.boardItemId, x: entry.card.position?.x ?? 0, y: entry.card.position?.y ?? 0 });
      moves.entityIds.push(id);
      moves.expected[known.boardItemId] = known.boardItemRevision ?? 0;
    }
  }

  for (const [id, entry] of after) {
    if (entry.kind !== "shot" || (!exists(id))) continue;
    const old = before.get(id);
    for (const { field, type } of LINKS) {
      const now = links(asShot(entry), field);
      const was = old && index.entities[id] ? links(asShot(old), field) : [];
      for (const source of now) {
        if (was.includes(source) || !exists(source) || index.relations[`${source}>${id}`]) continue;
        linkCreates.push({ type: "relation.create", payload: { sourceId: source, targetId: id, type }, entityIds: [source, id], expected: {}, refetchAfter: true });
      }
      for (const source of was) if (!now.includes(source)) deleteRelation(`${source}>${id}`);
    }
  }

  for (const [id] of before) {
    if (after.has(id)) continue;
    const known = index.entities[id];
    if (!known) continue;
    let linked = false;
    for (const key of Object.keys(index.relations)) {
      const [source, target] = key.split(">");
      if (source === id || target === id) {
        linked = true;
        deleteRelation(key);
      }
    }
    if ((known.inUse || linked) && known.boardItemId) {
      deletes.push({ type: "board.item.delete", payload: { id: known.boardItemId }, entityIds: [id], expected: { [known.boardItemId]: known.boardItemRevision ?? 0 }, refetchAfter: true });
    } else {
      deletes.push({ type: "entity.delete", payload: { id }, entityIds: [id], expected: { [id]: known.revision }, refetchAfter: true });
    }
  }

  for (const key of WORKBOOK_KEYS) {
    const was = prev.workbook?.[key] ?? "";
    const now = next.workbook?.[key] ?? "";
    if (was === now) continue;
    const note = index.workbook[key];
    if (note) {
      updates.push({ type: "entity.update", payload: { id: note.id, content: now }, entityIds: [note.id], expected: { [note.id]: note.revision }, refetchAfter: false });
    } else if (now) {
      const id = crypto.randomUUID();
      creates.push({ type: "entity.create", payload: { id, type: "note", title: "制作说明", content: now, properties: { tags: [`${TAG.workbook}${key}`] }, x: -100000, y: -100000 }, entityIds: [id], expected: {}, refetchAfter: true });
    }
  }

  const moveCommands: PlannedCommand[] = [];
  for (let start = 0; start < moves.items.length; start += MOVE_BATCH) {
    const items = moves.items.slice(start, start + MOVE_BATCH);
    const expected = Object.fromEntries(items.map((item) => [item.id, moves.expected[item.id]]));
    moveCommands.push({ type: "board.move", payload: { items }, entityIds: moves.entityIds.slice(start, start + MOVE_BATCH), expected, refetchAfter: false });
  }

  return [...head, ...creates, ...updates, ...adoptions, ...linkCreates, ...linkDeletes, ...moveCommands, ...deletes];
}

export function planWarnings(prev: Project, next: Project, index: SyncIndex): string[] {
  const before = entries(prev);
  for (const [id, entry] of entries(next)) {
    const old = before.get(id);
    if (old && index.entities[id]?.structured && !index.entities[id]?.structuredDocument?.plainEditable && old.card.prompt !== entry.card.prompt) return ["这个剧本已开启结构化稿，正文要在剧本编辑器里修改，这次的正文改动没有保存"];
  }
  return [];
}
