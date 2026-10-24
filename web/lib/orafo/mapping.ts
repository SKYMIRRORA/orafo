import { shotPropReferenceFingerprint } from './shot-prop-references';
import { layoutScript, layoutShot, type Mode, type PosterElement, type PosterLayout, type Project, type ProjectReference, type Shot, type StoryCard } from "@/lib/studio";
import { POSTER_RATIOS, type PosterLayoutMap } from "./poster";
import { plainText, readScriptContent } from "./script-content";
import type { EntityRow, Snapshot } from "./types";
import { provenanceSource, type ProvenanceOrigin } from "./provenance-source";
import { recordedTargetSnapshot, targetHasUpdated, type TargetSnapshot } from "./generation-source";
import { parseFilmContinuity } from "./film-continuity";
import { parseFilmImageReviews } from "./film-image-review-schema";
import { readStructuredScriptState, type StructuredScriptState } from "./structured-script-save";
import { boundProjectImageReferences, legacyProjectImageReferenceOrigins, projectReferenceVersion } from "./project-asset-references";

export { plainText } from "./script-content";

export const TAG = { favorite: "orafo:favorite", story: "orafo:story", reference: "orafo:reference", mode: "orafo:mode:", workbook: "orafo:workbook:" } as const;
export const WORKBOOK_KEYS = ["design", "film", "comic", "method", "typeface"] as const;
export type WorkbookKey = (typeof WORKBOOK_KEYS)[number];
export const RATIOS = ["16:9", "9:16", "1:1", "2.35:1", "4:5", "4:3", "3:4"];
export const DEFAULT_MOVEMENT = "固定镜头";
export const DEFAULT_DURATION = 4;
const MODES: Mode[] = ["agent", "video", "image", "audio"];

export type EntityIndex = {
  revision: number;
  type: string;
  properties: Record<string, unknown>;
  boardItemId?: string;
  boardItemRevision?: number;
  inUse: boolean;
  structured: boolean;
  structuredDocument?: StructuredScriptState;
};

export type HiddenEntity = { revision: number; type: string; title: string; content: string; properties: Record<string, unknown> };

export type Candidate = { takeId: string; entityId: string; assetId: string; url: string; mimeType?: string; durationMs?: number; createdAt: number; selected: boolean; origin?: ProvenanceOrigin; runId?: string; prompt?: string; size?: string; referenceAssetIds?: string[]; targetSnapshot?: TargetSnapshot; targetUpdated?: boolean };

export type SyncIndex = {
  projectId: string;
  branchId: string;
  kind: string;
  projectRevision: number;
  tags: string[];
  briefId: string;
  briefRevision: number;
  entities: Record<string, EntityIndex>;
  hidden: Record<string, HiddenEntity>;
  relations: Record<string, { id: string; revision: number }>;
  takes: Record<string, { revision: number; entityId: string; selected: boolean }>;
  workbook: Partial<Record<WorkbookKey, { id: string; revision: number }>>;
  virtual: { script?: string; shot?: string };
};

export function defaultMode(kind: string): Mode {
  if (kind === "narrative") return "agent";
  if (kind === "audio") return "audio";
  return "image";
}

export function modeOf(kind: string, tags: string[]): Mode {
  const tagged = tags.find((tag) => tag.startsWith(TAG.mode))?.slice(TAG.mode.length) as Mode | undefined;
  return tagged && MODES.includes(tagged) ? tagged : defaultMode(kind);
}

function tagsOf(entity: EntityRow) {
  const tags = entity.properties?.tags;
  return Array.isArray(tags) ? tags.filter((tag): tag is string => typeof tag === "string") : [];
}

function isPosterTextDraft(entity: EntityRow) {
  return !tagsOf(entity).includes(TAG.story) && entity.title.startsWith("draft-") && entity.title.endsWith(".md");
}

function workbookKey(entity: EntityRow): WorkbookKey | null {
  if (entity.type !== "note") return null;
  const tag = tagsOf(entity).find((t) => t.startsWith(TAG.workbook));
  const key = tag?.slice(TAG.workbook.length) as WorkbookKey | undefined;
  return key && WORKBOOK_KEYS.includes(key) ? key : null;
}

function isReference(entity: EntityRow) {
  return entity.type === "reference" && tagsOf(entity).includes(TAG.reference);
}

function timeOf(value?: string) {
  const time = Date.parse(value ?? "");
  return Number.isFinite(time) ? time : 0;
}

const textOf = (value: unknown) => (typeof value === "string" && value ? value : undefined);

export function assetUrl(assetId: string) {
  return `/api/v1/assets/${assetId}/file`;
}

const POSTER_NUMBERS = new Set(["x", "y", "width", "height", "opacity", "rotation", "fontSize", "fontWeight", "letterSpacing", "lineHeight"]);
const TEXT_ALIGNS = new Set(["left", "center", "right"]);
const POSTER_STRINGS = ["text", "fontFamily", "color", "assetId"] as const;
const BRAND_KEYS = ["kitId", "revisionId", "revisionHash", "variantId", "sourceAssetId", "assetId", "sha256"] as const;
const DESIGN_KEEP = ["schemaVersion", "description", "notes", "style", "prompt", "aspectRatio", "color", "tags"] as const;

function finiteNumber(value: unknown) {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

function posterBrandRef(value: unknown): PosterElement["brandRef"] | undefined {
  if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
  const raw = value as Record<string, unknown>;
  const ref = {} as NonNullable<PosterElement["brandRef"]>;
  for (const key of BRAND_KEYS) {
    if (typeof raw[key] !== "string") return undefined;
    ref[key] = raw[key];
  }
  return ref;
}

export function posterElement(value: unknown): PosterElement | null {
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const raw = value as Record<string, unknown>;
  const x = finiteNumber(raw.x);
  const y = finiteNumber(raw.y);
  const width = finiteNumber(raw.width);
  const height = finiteNumber(raw.height);
  if (typeof raw.id !== "string" || typeof raw.type !== "string" || x == null || y == null || width == null || height == null) return null;
  const element: PosterElement = { id: raw.id, type: raw.type, x, y, width, height };
  for (const key of POSTER_NUMBERS) {
    if (key === "x" || key === "y" || key === "width" || key === "height") continue;
    const number = finiteNumber(raw[key]);
    if (number != null) element[key as "opacity"] = number;
  }
  for (const key of POSTER_STRINGS) {
    if (typeof raw[key] === "string") element[key] = raw[key];
  }
  if (typeof raw.hidden === "boolean") element.hidden = raw.hidden;
  if (raw.type === "text" && typeof raw.textAlign === "string" && TEXT_ALIGNS.has(raw.textAlign)) element.textAlign = raw.textAlign as PosterElement["textAlign"];
  if (raw.type === "image") {
    if (typeof raw.url === "string") element.url = raw.url;
    const brandRef = posterBrandRef(raw.brandRef);
    if (brandRef) element.brandRef = brandRef;
  }
  return element;
}

export function posterLayout(properties?: Record<string, unknown> | null): PosterLayout {
  const props = properties ?? {};
  const layout: PosterLayout = {
    width: finiteNumber(props.width) ?? 0,
    height: finiteNumber(props.height) ?? 0,
    elements: Array.isArray(props.elements) ? props.elements.flatMap((item) => {
      const element = posterElement(item);
      return element ? [element] : [];
    }) : [],
  };
  if (typeof props.background === "string") layout.background = props.background;
  return layout;
}

export function posterLayouts(properties?: Record<string, unknown> | null): PosterLayoutMap | undefined {
  const raw = properties?.layouts;
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return undefined;
  const layouts: PosterLayoutMap = {};
  const record = raw as Record<string, unknown>;
  for (const ratio of POSTER_RATIOS) {
    const value = record[ratio];
    if (!value || typeof value !== "object" || Array.isArray(value)) continue;
    layouts[ratio] = posterLayout(value as Record<string, unknown>);
  }
  return Object.keys(layouts).length ? layouts : undefined;
}

function nestedLayout(layout: PosterLayout): Record<string, unknown> {
  const written = designProperties(layout, {}, null);
  const board: Record<string, unknown> = { width: written.width, height: written.height, elements: written.elements };
  if (typeof written.background === "string") board.background = written.background;
  return board;
}

export function designProperties(layout: PosterLayout | undefined, stored: Record<string, unknown> = {}, layouts?: PosterLayoutMap | null): Record<string, unknown> {
  const properties: Record<string, unknown> = {};
  for (const key of DESIGN_KEEP) if (stored[key] !== undefined) properties[key] = stored[key];
  const width = layout ? finiteNumber(layout.width) : finiteNumber(stored.width);
  const height = layout ? finiteNumber(layout.height) : finiteNumber(stored.height);
  if (width != null) properties.width = width;
  if (height != null) properties.height = height;
  const background = layout && typeof layout.background === "string" ? layout.background : stored.background;
  if (typeof background === "string") properties.background = background;
  properties.elements = (layout?.elements ?? []).flatMap((item) => {
    const element = posterElement(item);
    return element ? [element] : [];
  });
  const map = layouts === undefined ? posterLayouts(stored) : layouts;
  if (map) {
    const written: Record<string, unknown> = {};
    for (const ratio of POSTER_RATIOS) {
      const board = map[ratio];
      if (board) written[ratio] = nestedLayout(board);
    }
    if (Object.keys(written).length) properties.layouts = written;
  }
  return properties;
}

export function snapshotCandidates(snapshot: Snapshot): Record<string, Candidate[]> {
  // Audio has separate sentence adoption; it must not enter generic visual take.select.
  const media = new Map(snapshot.assets.filter((asset) => /^(image|video)\//.test(asset.mimeType ?? "")).map((asset) => [asset.id, asset]));
  const revisions = new Map(snapshot.entities.map((entity) => [entity.id, entity.revision]));
  const candidates: Record<string, Candidate[]> = {};
  for (const take of snapshot.takes) {
    const asset = media.get(take.assetId);
    if (!asset || take.status === "rejected") continue;
    const provenance = take.provenance ?? {};
    const source = provenanceSource(provenance);
    const targetSnapshot = recordedTargetSnapshot(provenance, take.entityId);
    const prompt = textOf(provenance.requestGoal) || textOf(provenance.prompt);
    const size = textOf(provenance.size);
    const references = Array.isArray(provenance.referenceAssetIds) ? provenance.referenceAssetIds.filter((id): id is string => typeof id === "string") : [];
    (candidates[take.entityId] ??= []).push({
      takeId: take.id,
      entityId: take.entityId,
      assetId: take.assetId,
      url: assetUrl(take.assetId),
      mimeType: asset.mimeType,
      ...(typeof asset.durationMs === "number" && Number.isFinite(asset.durationMs) && asset.durationMs > 0 ? { durationMs: asset.durationMs } : {}),
      createdAt: timeOf(take.createdAt),
      selected: take.selected,
      ...source,
      ...(targetSnapshot ? { targetSnapshot } : {}),
      ...(targetHasUpdated(targetSnapshot, take.entityId, revisions.get(take.entityId)) ? { targetUpdated: true } : {}),
      ...(prompt ? { prompt } : {}),
      ...(size ? { size } : {}),
      ...(references.length ? { referenceAssetIds: references } : {}),
    });
  }
  for (const list of Object.values(candidates)) list.sort((a, b) => b.createdAt - a.createdAt);
  return candidates;
}

export function snapshotReferences(snapshot: Snapshot): ProjectReference[] {
  const legacy = legacyProjectImageReferenceOrigins(snapshot).map(({ entityId, takeId, assetId, boardItemId, boardItemRevision }): ProjectReference => {
    const sourceVersion = projectReferenceVersion(snapshot, entityId, takeId, assetId);
    return { entityId, takeId, assetId, url: assetUrl(assetId), ...(sourceVersion ? { sourceVersion: { ...sourceVersion, legacyBoardItemId: boardItemId, legacyBoardItemRevision: boardItemRevision } } : {}) };
  });
  const bound = boundProjectImageReferences(snapshot), boundAssets = new Set(bound.map(row => row.assetId));
  return [...legacy.filter(row => !boundAssets.has(row.assetId)), ...bound];
}

// Placeholder cards need the same id on every load, or an untouched placeholder looks like a new card after a reload.
function placeholderId(projectId: string, slot: "script" | "shot") {
  return `${projectId.slice(0, 24)}${slot === "script" ? "f0000000000a" : "f0000000000b"}`;
}

export function snapshotToProject(snapshot: Snapshot): { project: Project; index: SyncIndex } {
  const { project: row, brief } = snapshot;
  const tags = row.tags ?? [];
  const placement = new Map(snapshot.boardItems.map((item) => [item.entityId, item]));
  const candidates = snapshotCandidates(snapshot);
  const adopted = (entityId: string) => candidates[entityId]?.find((candidate) => candidate.selected);
  const refs = (rows?: { entityId?: string | null }[]) => (rows ?? []).map((row) => row.entityId ?? "");
  const structured = new Set(refs(snapshot.scripts));
  const used = new Set([...snapshot.takes.map((take) => take.entityId), ...refs(snapshot.clips), ...structured, ...refs(snapshot.speechDocuments), ...refs(snapshot.constraints), ...refs(snapshot.comments)]);

  const index: SyncIndex = {
    projectId: row.id,
    branchId: row.branchId,
    kind: row.kind,
    projectRevision: row.revision,
    tags: [...tags],
    briefId: brief.id,
    briefRevision: brief.revision,
    entities: {},
    hidden: {},
    relations: {},
    takes: Object.fromEntries(snapshot.takes.map((take) => [take.id, { revision: take.revision, entityId: take.entityId, selected: take.selected }])),
    workbook: {},
    virtual: {},
  };
  const workbook: Record<WorkbookKey, string> = { design: "", film: "", comic: "", method: "", typeface: "" };
  const card = (entity: EntityRow): StoryCard => {
    const item = placement.get(entity.id);
    const take = candidates[entity.id]?.find((candidate) => candidate.selected && candidate.mimeType?.startsWith("image/"));
    return { id: entity.id, title: entity.title, prompt: plainText(entity.content), image: take?.url ?? "", takeId: take?.takeId ?? "", position: item ? { x: item.x, y: item.y } : undefined, messages: [], ...(entity.properties?.filmContinuity === undefined ? {} : { filmContinuity: parseFilmContinuity(entity.properties.filmContinuity, entity.type === "location" ? "scene" : entity.type === "character" ? "character" : "shot") }), ...(entity.properties?.filmImageReviews === undefined ? {} : { filmImageReviews: parseFilmImageReviews(entity.properties.filmImageReviews) }) };
  };

  const placed: EntityRow[] = [];
  for (const entity of snapshot.entities) {
    const key = workbookKey(entity);
    if (key) {
      workbook[key] = plainText(entity.content);
      index.workbook[key] = { id: entity.id, revision: entity.revision };
      continue;
    }
    const item = placement.get(entity.id);
    if (!item) {
      if (!isReference(entity)) index.hidden[entity.id] = { revision: entity.revision, type: entity.type, title: entity.title, content: plainText(entity.content), properties: { ...(entity.properties ?? {}) } };
      continue;
    }
    placed.push(entity);
    const structuredDocument = readStructuredScriptState(snapshot.scripts?.find((row) => row.entityId === entity.id));
    index.entities[entity.id] = { revision: entity.revision, type: entity.type, properties: { ...(entity.properties ?? {}) }, boardItemId: item.id, boardItemRevision: item.revision, inUse: used.has(entity.id), structured: structured.has(entity.id), ...(structuredDocument ? { structuredDocument } : {}) };
  }

  const storyEntity = placed.find((e) => e.type === "script") ?? placed.find((e) => e.type === "text" && tagsOf(e).includes(TAG.story)) ?? placed.find((e) => e.type === "text" && !isPosterTextDraft(e));
  const characters = placed.filter((e) => e.type === "character").map(card);
  const scenes = placed.filter((e) => e.type === "location").map(card);
  const linked = (shotId: string, type: string) => snapshot.relations.filter((r) => r.targetId === shotId && r.type === type).map((r) => r.sourceId);
  for (const relation of snapshot.relations) index.relations[`${relation.sourceId}>${relation.targetId}`] = { id: relation.id, revision: relation.revision };

  const shotNumber = (e: EntityRow) => {
    const n = Number(e.properties?.shotNumber);
    return Number.isFinite(n) ? n : Number.MAX_SAFE_INTEGER;
  };
  let shots: Shot[] = placed
    .filter((e) => e.type === "shot")
    .sort((a, b) => shotNumber(a) - shotNumber(b) || a.title.localeCompare(b.title, "zh"))
    .map((e) => {
      const duration = Number(e.properties?.durationSeconds);
      const movement = e.properties?.movement;
      const notes = e.properties?.notes;
      const dialogueSpeakerId = e.properties?.dialogueSpeakerId;
      const video = adopted(e.id);
      return { ...card(e), ...(video?.mimeType?.startsWith("video/") ? { video: video.url, takeId: video.takeId } : {}), duration: Number.isFinite(duration) && duration > 0 ? duration : DEFAULT_DURATION, movement: typeof movement === "string" && movement ? movement : DEFAULT_MOVEMENT, ...(typeof notes === "string" && notes ? { notes } : {}), ...(dialogueSpeakerId === null || typeof dialogueSpeakerId === "string" ? { dialogueSpeakerId } : {}), characters: linked(e.id, "character_in_shot"), scenes: linked(e.id, "location_in_shot"), ...(shotPropReferenceFingerprint(snapshot, e.id) ? { propReferenceBasis: shotPropReferenceFingerprint(snapshot, e.id) } : {}) };
    });
  const posters: Shot[] = placed
    .filter((e) => e.type === "design")
    .map((e) => {
      const layouts = posterLayouts(e.properties);
      return { ...card(e), kind: "poster", layout: posterLayout(e.properties), ...(layouts ? { layouts } : {}), duration: DEFAULT_DURATION, movement: DEFAULT_MOVEMENT, characters: [], scenes: [] };
    });

  const prompt = brief.goal || row.description || "";
  const ratio = RATIOS.includes(brief.aspectRatio ?? "") ? (brief.aspectRatio as string) : "16:9";
  let script: StoryCard;
  if (storyEntity) {
    const content = readScriptContent(storyEntity.content);
    script = { ...card(storyEntity), prompt: index.entities[storyEntity.id]?.structuredDocument?.text ?? content.text, messages: content.messages, ...(content.scriptStudio ? { scriptStudio: content.scriptStudio } : {}) };
  } else {
    script = { id: placeholderId(row.id, "script"), title: "故事", prompt, image: "", takeId: "", position: layoutScript(), messages: [] };
    index.virtual.script = script.id;
  }
  if (!shots.length && !posters.length) {
    const shot: Shot = { id: placeholderId(row.id, "shot"), title: "01", prompt: "", duration: 5, movement: DEFAULT_MOVEMENT, image: "", takeId: "", messages: [], characters: [], scenes: [] };
    shot.position = layoutShot(shot, 0, ratio, characters.length + scenes.length > 0);
    shots = [shot];
    index.virtual.shot = shot.id;
  }
  shots = [...shots, ...posters];
  const cover = shots.find((s) => s.image)?.image || [script, ...characters, ...scenes].find((c) => c.image)?.image || "";
  const references = snapshotReferences(snapshot);
  const updated = Date.parse(row.updatedAt);

  return {
    index,
    project: {
      id: row.id,
      title: row.name,
      kind: modeOf(row.kind, tags),
      style: brief.style || "电影写实",
      ratio,
      prompt,
      cover,
      updatedAt: Number.isFinite(updated) ? updated : Date.now(),
      favorite: tags.includes(TAG.favorite),
      script,
      characters,
      scenes,
      shots,
      workbook,
      references,
    },
  };
}
