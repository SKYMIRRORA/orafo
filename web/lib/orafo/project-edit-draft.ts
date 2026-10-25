import type { Mode, Point, PosterElement, PosterLayout, Project, Shot, StoryCard, Workbook } from "@/lib/studio";
import type { SyncIndex } from "./mapping";

export type ProjectEditDraftScope = { workspaceId: string; userId: string; projectId: string; branchId: string };
export type ProjectEditCard = { id: string; title: string; prompt: string; position?: Point };
export type ProjectEditElement = Omit<PosterElement, "assetId" | "url" | "brandRef">;
export type ProjectEditLayout = Omit<PosterLayout, "elements"> & { elements: ProjectEditElement[] };
export type ProjectEditShot = ProjectEditCard & Pick<Shot, "duration" | "movement" | "notes" | "dialogueSpeakerId" | "characters" | "scenes" | "kind"> & { layout?: ProjectEditLayout; layouts?: Record<string, ProjectEditLayout> };
export type ProjectEditProjection = Pick<Project, "title" | "kind" | "style" | "ratio" | "prompt" | "favorite"> & { workbook?: Workbook; script: ProjectEditCard; characters: ProjectEditCard[]; scenes: ProjectEditCard[]; shots: ProjectEditShot[] };
export type ProjectEditDraftEntry = { version: 1; scope: ProjectEditDraftScope; writerId: string; revision: string; updatedAt: number; baseRevision: string; base: ProjectEditProjection; draft: ProjectEditProjection };
export type ProjectEditDraftStorage = Pick<Storage, "length" | "key" | "getItem" | "setItem" | "removeItem">;
export const PROJECT_EDIT_DRAFT_MAX_BYTES = 2 * 1024 * 1024;

const PREFIX = "orafo:project-edit-draft:v1:";
const MODES: readonly Mode[] = ["agent", "video", "image", "audio"];
const cardOptional = ["position"] as const;
const shotOptional = ["position", "notes", "dialogueSpeakerId", "characters", "scenes", "kind", "layout", "layouts"] as const;
const elementOptional = ["opacity", "rotation", "text", "fontSize", "fontFamily", "fontWeight", "letterSpacing", "lineHeight", "color", "textAlign", "hidden"] as const;
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const invalid = () => new Error("本机工程草稿格式无效；原记录已保留，请先核对。");
const bytes = (value: string) => new TextEncoder().encode(value).byteLength;
const text = (value: unknown, max = PROJECT_EDIT_DRAFT_MAX_BYTES) => { if (typeof value !== "string" || value.length > max) throw invalid(); return value; };
const id = (value: unknown) => { const result = text(value, 512); if (!result || /[\u0000-\u001f]/.test(result)) throw invalid(); return result; };
const revisionId = (value: unknown) => { const result = text(value, 2048); if (!result || /[\u0000-\u001f]/.test(result)) throw invalid(); return result; };
const number = (value: unknown) => { if (typeof value !== "number" || !Number.isFinite(value)) throw invalid(); return value; };
const boolean = (value: unknown) => { if (typeof value !== "boolean") throw invalid(); return value; };
const array = (value: unknown, max = 5000) => { if (!Array.isArray(value) || value.length > max) throw invalid(); return value; };
const own = (value: Record<string, unknown>, key: string) => Object.prototype.hasOwnProperty.call(value, key) && value[key] !== undefined;

function scopeOf(value: unknown): ProjectEditDraftScope {
  if (!object(value)) throw invalid();
  return { workspaceId: id(value.workspaceId), userId: id(value.userId), projectId: id(value.projectId), branchId: id(value.branchId) };
}
function pointOf(value: unknown): Point {
  if (!object(value)) throw invalid();
  return { x: number(value.x), y: number(value.y) };
}
function cardOf(value: unknown): ProjectEditCard {
  if (!object(value)) throw invalid();
  return { id: id(value.id), title: text(value.title), prompt: text(value.prompt), ...(own(value, "position") ? { position: pointOf(value.position) } : {}) };
}
function elementOf(value: unknown): PosterElement {
  if (!object(value)) throw invalid();
  const result: PosterElement = { id: id(value.id), type: id(value.type), x: number(value.x), y: number(value.y), width: number(value.width), height: number(value.height) };
  for (const key of ["opacity", "rotation", "fontSize", "fontWeight", "letterSpacing", "lineHeight"] as const) if (own(value, key)) result[key] = number(value[key]);
  for (const key of ["text", "fontFamily", "color"] as const) if (own(value, key)) result[key] = text(value[key]);
  if (own(value, "textAlign")) { if (!["left", "center", "right"].includes(String(value.textAlign))) throw invalid(); result.textAlign = value.textAlign as PosterElement["textAlign"]; }
  if (own(value, "hidden")) result.hidden = boolean(value.hidden);
  // Asset URLs, brand pins, provenance and any future approval fields only come from the fresh server element.
  return result;
}
function unique<T extends { id: string }>(values: T[]): T[] {
  if (new Set(values.map(value => value.id)).size !== values.length) throw invalid();
  return values;
}
function layoutOf(value: unknown): PosterLayout {
  if (!object(value)) throw invalid();
  return { width: number(value.width), height: number(value.height), ...(own(value, "background") ? { background: text(value.background) } : {}), elements: unique(array(value.elements, 1000).map(elementOf)) };
}
function shotOf(value: unknown): ProjectEditShot {
  if (!object(value)) throw invalid();
  const result: ProjectEditShot = { ...cardOf(value), duration: number(value.duration), movement: text(value.movement) };
  if (result.duration < 0) throw invalid();
  if (own(value, "notes")) result.notes = text(value.notes);
  if (own(value, "dialogueSpeakerId")) result.dialogueSpeakerId = value.dialogueSpeakerId === null ? null : id(value.dialogueSpeakerId);
  for (const key of ["characters", "scenes"] as const) if (own(value, key)) result[key] = array(value[key]).map(id);
  if (own(value, "kind")) { if (value.kind !== "poster") throw invalid(); result.kind = "poster"; }
  if (own(value, "layout")) result.layout = layoutOf(value.layout);
  if (own(value, "layouts")) {
    if (!object(value.layouts) || Object.keys(value.layouts).length > 64) throw invalid();
    result.layouts = Object.fromEntries(Object.entries(value.layouts).map(([key, layout]) => [id(key), layoutOf(layout)]));
  }
  return result;
}
function projectionOf(value: unknown): ProjectEditProjection {
  if (!object(value) || !MODES.includes(value.kind as Mode)) throw invalid();
  const result: ProjectEditProjection = { title: text(value.title), kind: value.kind as Mode, style: text(value.style), ratio: text(value.ratio), prompt: text(value.prompt), favorite: boolean(value.favorite), script: cardOf(value.script), characters: array(value.characters).map(cardOf), scenes: array(value.scenes).map(cardOf), shots: array(value.shots).map(shotOf) };
  unique([result.script, ...result.characters, ...result.scenes, ...result.shots]);
  if (own(value, "workbook")) {
    if (!object(value.workbook)) throw invalid();
    const book = value.workbook;
    result.workbook = { design: text(book.design), film: text(book.film), comic: text(book.comic), method: text(book.method), ...(own(book, "typeface") ? { typeface: text(book.typeface) } : {}) };
  }
  return result;
}

/** Only local text, layout and arrangement edits; never a command or adoption/approval receipt. */
export function projectEditProjection(project: Project): ProjectEditProjection { return projectionOf(project); }

function stable(value: unknown): string {
  if (value === undefined) return "null";
  if (Array.isArray(value)) return `[${value.map(stable).join(",")}]`;
  if (object(value)) return `{${Object.keys(value).filter(key => value[key] !== undefined).sort().map(key => `${JSON.stringify(key)}:${stable(value[key])}`).join(",")}}`;
  return JSON.stringify(value);
}
export function sameProjectEditProjection(a: ProjectEditProjection | Project, b: ProjectEditProjection | Project): boolean { return stable(projectionOf(a)) === stable(projectionOf(b)); }

/** The complete revision/identity vector, with no manuscript, media URL or execution state. */
export function projectEditFingerprint(index: SyncIndex): string {
  return stable({ projectId: index.projectId, branchId: index.branchId, kind: index.kind, projectRevision: index.projectRevision, briefId: index.briefId, briefRevision: index.briefRevision, tags: [...index.tags].sort(),
    entities: Object.fromEntries(Object.entries(index.entities).map(([key, value]) => [key, { revision: value.revision, type: value.type, boardItemId: value.boardItemId, boardItemRevision: value.boardItemRevision, structured: value.structured, structuredDocument: value.structuredDocument && { id: value.structuredDocument.id, revision: value.structuredDocument.revision, blocks: value.structuredDocument.blocks.map(block => ({ id: block.id, contentRevision: block.contentRevision })) } }])),
    hidden: Object.fromEntries(Object.entries(index.hidden).map(([key, value]) => [key, { revision: value.revision, type: value.type }])),
    takes: Object.fromEntries(Object.entries(index.takes).map(([key, value]) => [key, { revision: value.revision, entityId: value.entityId, selected: value.selected }])),
    relations: index.relations, workbook: index.workbook, virtual: index.virtual });
}

function applyCard(fresh: StoryCard | undefined, edit: ProjectEditCard): StoryCard {
  const result: StoryCard = fresh ? { ...fresh } : { id: edit.id, title: "", prompt: "", image: "" };
  for (const key of cardOptional) delete result[key];
  return Object.assign(result, edit);
}
function applyLayout(fresh: PosterLayout | undefined, edit: PosterLayout): PosterLayout {
  const existing = new Map(fresh?.elements.map(element => [element.id, element]));
  return { ...edit, elements: edit.elements.map(element => {
    const result = { ...existing.get(element.id) } as PosterElement;
    for (const key of elementOptional) delete result[key];
    return Object.assign(result, element);
  }) };
}
/** Overlay the allowlisted edits on a fresh, scope-checked server project. This performs no save. */
export function applyProjectEditProjection(server: Project, projection: ProjectEditProjection): Project {
  const edit = projectionOf(projection);
  const characters = new Map(server.characters.map(card => [card.id, card]));
  const scenes = new Map(server.scenes.map(card => [card.id, card]));
  const shots = new Map(server.shots.map(card => [card.id, card]));
  const result: Project = { ...server, ...edit, script: applyCard(server.script.id === edit.script.id ? server.script : undefined, edit.script), characters: edit.characters.map(card => applyCard(characters.get(card.id), card)), scenes: edit.scenes.map(card => applyCard(scenes.get(card.id), card)), shots: edit.shots.map(shot => {
    const fresh = shots.get(shot.id);
    const next: Shot = fresh ? { ...fresh } : { id: shot.id, title: "", prompt: "", image: "", duration: 5, movement: "固定镜头" };
    for (const key of shotOptional) delete next[key];
    Object.assign(next, shot);
    if (shot.layout) next.layout = applyLayout(fresh?.layout, shot.layout);
    if (shot.layouts) next.layouts = Object.fromEntries(Object.entries(shot.layouts).map(([key, layout]) => [key, applyLayout(fresh?.layouts?.[key], layout)]));
    return next;
  }) };
  if (!edit.workbook) delete result.workbook;
  return result;
}

const sameEditValue = (a: unknown, b: unknown) => a === undefined || b === undefined ? a === b : stable(a) === stable(b);
const collectionId = (value: unknown): string | undefined => typeof value === "string" ? value : object(value) && typeof value.id === "string" ? value.id : undefined;

/** Apply only the author's base-to-draft delta. Unchanged fresh fields and new server nodes survive. */
export function mergeProjectEditDelta(server: Project, base: ProjectEditProjection, draft: ProjectEditProjection): { project: Project; conflicts: string[] } {
  const fresh = projectEditProjection(server), before = projectionOf(base), local = projectionOf(draft), conflicts = new Set<string>();
  const mergeCollection = (remote: unknown[], was: unknown[], edited: unknown[], at: string): unknown[] => {
    const map = (values: unknown[]) => new Map(values.map(value => [collectionId(value)!, value]));
    const r = map(remote), b = map(was), d = map(edited), kept = new Map<string, unknown>();
    for (const key of new Set([...r.keys(), ...b.keys(), ...d.keys()])) {
      const value = mergeValue(r.get(key), b.get(key), d.get(key), `${at}/${key}`);
      if (value !== undefined) kept.set(key, value);
    }
    const order = [...r.keys()].filter(key => kept.has(key));
    const localOrder = [...d.keys()].filter(key => kept.has(key));
    // Insert new/restored local members next to their authored neighbours, retaining server-only members.
    for (let index = 0; index < localOrder.length; index++) {
      const key = localOrder[index]; if (order.includes(key)) continue;
      const previous = localOrder.slice(0, index).reverse().find(id => order.includes(id));
      const next = localOrder.slice(index + 1).find(id => order.includes(id));
      order.splice(previous !== undefined ? order.indexOf(previous) + 1 : next !== undefined ? order.indexOf(next) : order.length, 0, key);
    }
    const common = new Set([...b.keys()].filter(key => r.has(key) && d.has(key) && kept.has(key)));
    const baseOrder = [...b.keys()].filter(key => common.has(key)), editedOrder = [...d.keys()].filter(key => common.has(key)), remoteOrder = [...r.keys()].filter(key => common.has(key));
    if (!sameEditValue(baseOrder, editedOrder)) {
      if (!sameEditValue(baseOrder, remoteOrder) && !sameEditValue(remoteOrder, editedOrder)) conflicts.add(`${at}.$order`);
      let next = 0; for (let index = 0; index < order.length; index++) if (common.has(order[index])) order[index] = editedOrder[next++];
    }
    return order.map(key => kept.get(key)!);
  };
  const mergeValue = (remote: unknown, was: unknown, edited: unknown, at: string): unknown => {
    if (sameEditValue(was, edited)) return structuredClone(remote);
    if (sameEditValue(remote, was) || sameEditValue(remote, edited)) return structuredClone(edited);
    if (Array.isArray(remote) && Array.isArray(was) && Array.isArray(edited)
      && [...remote, ...was, ...edited].every(value => collectionId(value) !== undefined)) return mergeCollection(remote, was, edited, at);
    if (object(remote) && object(was) && object(edited)) {
      if (typeof was.id === "string" && (remote.id !== was.id || edited.id !== was.id)) conflicts.add(`${at}.$identity`);
      const result: Record<string, unknown> = {};
      for (const key of new Set([...Object.keys(remote), ...Object.keys(was), ...Object.keys(edited)])) {
        const value = mergeValue(remote[key], was[key], edited[key], at ? `${at}.${key}` : key);
        if (value !== undefined) Object.defineProperty(result, key, { value, writable: true, enumerable: true, configurable: true });
      }
      return result;
    }
    conflicts.add(at + (edited === undefined ? ".$delete" : remote === undefined ? ".$missing" : ""));
    return structuredClone(edited);
  };
  const merged = mergeValue(fresh, before, local, "") as ProjectEditProjection;
  return { project: applyProjectEditProjection(server, merged), conflicts: [...conflicts].sort() };
}

let documentWriterId: string | undefined;
let sequence = 0;
const randomId = () => globalThis.crypto?.randomUUID?.() ?? `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
function defaultWriter() { return documentWriterId ??= randomId(); }
function storageOf(): ProjectEditDraftStorage { if (typeof localStorage === "undefined") throw new Error("本机工程草稿存储不可用；当前内容仍保留在页面中。"); return localStorage; }
const message = (error: unknown) => error instanceof Error && error.message.startsWith("本机工程草稿") ? error.message : "本机工程草稿未能写入浏览器存储；当前内容仍保留在页面中，请勿关闭。";

/** Immutable per-revision slots make a late ACK unable to delete a newer write, including in another document. */
export class ProjectEditDraftJournal {
  private readonly scope: ProjectEditDraftScope;
  private readonly prefix: string;
  private readonly writerId: string;
  private lastUpdatedAt = 0;
  constructor(scope: ProjectEditDraftScope, private readonly storage?: ProjectEditDraftStorage, writerId = defaultWriter(), private readonly now: () => number = Date.now) {
    this.scope = scopeOf(scope); this.writerId = id(writerId);
    this.prefix = `${PREFIX}${encodeURIComponent(stable(this.scope))}:`;
  }
  private source() { return this.storage ?? storageOf(); }
  private key(entry: ProjectEditDraftEntry) { return `${this.prefix}${encodeURIComponent(entry.writerId)}:${encodeURIComponent(entry.revision)}`; }
  private parse(raw: string): ProjectEditDraftEntry {
    if (bytes(raw) > PROJECT_EDIT_DRAFT_MAX_BYTES) throw new Error("本机工程草稿超过 2 MiB 限额；原记录已保留，当前内容仍在页面中。");
    const value: unknown = JSON.parse(raw);
    if (!object(value) || value.version !== 1 || stable(scopeOf(value.scope)) !== stable(this.scope)) throw invalid();
    const updatedAt = number(value.updatedAt); if (!Number.isSafeInteger(updatedAt) || updatedAt < 0 || updatedAt >= Number.MAX_SAFE_INTEGER) throw invalid();
    return { version: 1, scope: { ...this.scope }, writerId: id(value.writerId), revision: revisionId(value.revision), updatedAt, baseRevision: text(value.baseRevision), base: projectionOf(value.base), draft: projectionOf(value.draft) };
  }
  private slots() {
    const storage = this.source(), keys: string[] = [];
    for (let index = 0; index < storage.length; index++) { const key = storage.key(index); if (key?.startsWith(this.prefix)) keys.push(key); }
    return keys.map(key => ({ key, raw: storage.getItem(key) }));
  }
  read(): { entry: ProjectEditDraftEntry | null; alternatives: number; choices: ProjectEditDraftEntry[]; error: string | null } {
    const entries: ProjectEditDraftEntry[] = []; let error: string | null = null;
    try {
      const slots = this.slots();
      if (slots.reduce((total, slot) => total + (slot.raw === null ? 0 : bytes(slot.raw)), 0) > PROJECT_EDIT_DRAFT_MAX_BYTES) error = "本机工程草稿超过 2 MiB 限额；原记录已保留，请先核对。";
      for (const slot of slots) { if (slot.raw === null) continue; try { const entry = this.parse(slot.raw); if (this.key(entry) !== slot.key) throw invalid(); entries.push(entry); this.lastUpdatedAt = Math.max(this.lastUpdatedAt, entry.updatedAt); } catch (cause) { error ??= cause instanceof SyntaxError ? invalid().message : message(cause); } }
      entries.sort((a, b) => b.updatedAt - a.updatedAt || b.revision.localeCompare(a.revision));
      return { entry: entries[0] ?? null, alternatives: Math.max(0, entries.length - 1), choices: entries, error };
    } catch (cause) { return { entry: null, alternatives: 0, choices: [], error: message(cause) }; }
  }
  readRevision(revision: string): { entry: ProjectEditDraftEntry | null; error: string | null } {
    try { revisionId(revision); const result = this.read(); return { entry: result.choices.find(entry => entry.revision === revision) ?? null, error: result.error }; }
    catch (cause) { return { entry: null, error: message(cause) }; }
  }
  checkpoint(base: Project, baseRevision: string, draft: Project): { entry: ProjectEditDraftEntry | null; error: string | null } {
    try { return new ProjectEditDraftJournal(this.scope, this.source(), randomId(), this.now).write(base, baseRevision, draft); }
    catch (cause) { return { entry: null, error: message(cause) }; }
  }
  write(base: Project, baseRevision: string, draft: Project): { entry: ProjectEditDraftEntry | null; error: string | null } {
    try {
      if (base.id !== this.scope.projectId || draft.id !== this.scope.projectId) throw invalid();
      const clock = number(this.now()); if (!Number.isSafeInteger(clock) || clock < 0 || clock >= Number.MAX_SAFE_INTEGER) throw invalid();
      const slots = this.slots(), ownSlots: string[] = [];
      let total = 0;
      for (const slot of slots) {
        if (slot.raw === null) continue;
        let previous: ProjectEditDraftEntry | undefined; try { previous = this.parse(slot.raw); } catch { /* Never erase a damaged record. */ }
        if (previous && this.key(previous) === slot.key) this.lastUpdatedAt = Math.max(this.lastUpdatedAt, previous.updatedAt);
        if (previous?.writerId === this.writerId && this.key(previous) === slot.key) ownSlots.push(slot.key); else total += bytes(slot.raw);
      }
      const updatedAt = Math.max(clock, this.lastUpdatedAt + 1); if (!Number.isSafeInteger(updatedAt) || updatedAt >= Number.MAX_SAFE_INTEGER) throw invalid(); this.lastUpdatedAt = updatedAt;
      const entry: ProjectEditDraftEntry = { version: 1, scope: { ...this.scope }, writerId: this.writerId, revision: `${this.writerId}:${updatedAt}:${++sequence}:${randomId()}`, updatedAt, baseRevision: text(baseRevision), base: projectEditProjection(base), draft: projectEditProjection(draft) };
      const raw = JSON.stringify(entry); total += bytes(raw);
      if (total > PROJECT_EDIT_DRAFT_MAX_BYTES) throw new Error("本机工程草稿超过 2 MiB 限额；原记录已保留，当前内容仍在页面中，请勿关闭。");
      const storage = this.source(), key = this.key(entry);
      storage.setItem(key, raw);
      if (storage.getItem(key) !== raw) throw new Error("本机工程草稿回读未确认；当前内容仍在页面中，请勿关闭。");
      // Only this document's older immutable slots are superseded, after the new record is durable.
      for (const old of ownSlots) { try { storage.removeItem(old); } catch { /* A redundant valid copy is safer than losing the new record. */ } }
      return { entry, error: null };
    } catch (cause) { return { entry: null, error: message(cause) }; }
  }
  acknowledge(revision: string): boolean {
    try {
      const storage = this.source(); let removed = false;
      for (const slot of this.slots()) {
        if (slot.raw === null) continue;
        let entry: ProjectEditDraftEntry; try { entry = this.parse(slot.raw); } catch { continue; }
        if (entry.revision !== revision || this.key(entry) !== slot.key || storage.getItem(slot.key) !== slot.raw) continue;
        storage.removeItem(slot.key); removed = storage.getItem(slot.key) === null || removed;
      }
      return removed;
    } catch { return false; }
  }
}
