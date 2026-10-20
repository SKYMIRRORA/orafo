import type { Snapshot } from "./types";
import { parseFilmContinuity } from "./film-continuity";

type Row = Record<string, unknown>;
const record = (value: unknown): value is Row => !!value && typeof value === "object" && !Array.isArray(value);
const digest = (value: unknown): value is string => typeof value === "string" && /^[a-f0-9]{64}$/.test(value);
function canonical(value: unknown): string {
  const ordered = (value: unknown): unknown => Array.isArray(value) ? value.map(ordered) : record(value) ? Object.fromEntries(Object.keys(value).sort().map(key => [key, ordered(value[key])])) : value;
  return JSON.stringify(ordered(value));
}

/** Reconstructs the server's image-stage material, not its cryptographic hash.
 * Full design values remain audit/freshness inputs even when absent from wire. */
export function filmImageCurrentSource(snapshot: Snapshot, entityId: string): Row | null {
  try {
    const target = snapshot.entities.find(entity => entity.id === entityId);
    if (!target || !["character", "location", "shot"].includes(target.type)) return null;
    const design = parseFilmContinuity(target.properties?.filmContinuity, target.type === "location" ? "scene" : target.type === "character" ? "character" : "shot");
    const source: Row = { schemaVersion: 1, projectionVersion: 2, entityId, entityType: target.type, title: target.title, subjects: [] };
    if (design.kind !== "shot") return { ...source, design };
    const ids = [...new Set([design.sceneId, ...design.startState.actors.map(actor => actor.actorId)])];
    const subject = (id: string) => {
      const entity = snapshot.entities.find(entity => entity.id === id), kind = id === design.sceneId ? "location" : "character";
      if (!entity || entity.type !== kind) throw new Error("subject");
      return { entityId: id, entityType: entity.type, title: entity.title, design: parseFilmContinuity(entity.properties?.filmContinuity, kind === "location" ? "scene" : "character") };
    };
    const related = snapshot.relations.filter(relation => (relation.sourceId === entityId || relation.targetId === entityId) && ["character_in_shot", "location_in_shot"].includes(relation.type));
    const linked = new Set<string>();
    for (const relation of related) {
      const id = relation.sourceId === entityId ? relation.targetId : relation.sourceId;
      if (!ids.includes(id) || (relation.type === "location_in_shot") !== (id === design.sceneId)) return null;
      linked.add(id);
    }
    if (linked.size !== ids.length) return null;
    source.subjects = ids.map(subject);
    source.visualStyle = design.visualStyle; source.sceneId = design.sceneId; source.startState = design.startState;
    source.screenDirection = design.screenDirection; source.camera = { framing: design.camera.framing };
    source.referenceImages = ids.map(id => {
      const selected = snapshot.takes.filter(take => take.entityId === id && take.selected && take.status !== "rejected" && snapshot.assets.some(asset => asset.id === take.assetId && ["image/png", "image/jpeg"].includes(asset.mimeType ?? "")));
      if (selected.length !== 1) throw new Error("reference");
      const take = selected[0], asset = snapshot.assets.find(asset => asset.id === take.assetId) as Snapshot["assets"][number] & { sha256?: string };
      if (!digest(asset.sha256) || take.provenance?.sha256 !== asset.sha256 || take.provenance.filmProjectionVersion !== 2 || !digest(take.provenance.filmStageSourceDigest)) throw new Error("reference identity");
      return { entityId: id, sha256: asset.sha256, sourceDigest: take.provenance.filmStageSourceDigest };
    });
    return source;
  } catch { return null; }
}

/** Compare semantic material across physical entity UUID remapping. Alias text
 * contains complete canonical design instead of duplicating Go's hash encoder;
 * both sides undergo the same normalization, so equality has the same inputs. */
export function filmImageSemanticSource(value: unknown): string | null {
  if (!record(value) || value.schemaVersion !== 1 || value.projectionVersion !== 2 || !Array.isArray(value.subjects)) return null;
  const aliases = new Map<string, string>();
  for (const subject of value.subjects) {
    if (!record(subject) || typeof subject.entityId !== "string" || typeof subject.entityType !== "string" || typeof subject.title !== "string" || !record(subject.design) || aliases.has(subject.entityId)) return null;
    aliases.set(subject.entityId, JSON.stringify([subject.entityType, subject.title, canonical(subject.design)]));
  }
  const semantic = (item: unknown): unknown => {
    if (typeof item === "string") return aliases.get(item) ?? item;
    if (Array.isArray(item)) return item.map(semantic);
    if (!record(item)) return item;
    return Object.fromEntries(Object.keys(item).filter(key => key !== "entityId").map(key => [key, semantic(item[key])]));
  };
  const byAlias = (a: unknown, b: unknown) => {
    const left = record(a) ? aliases.get(String(a.entityId)) ?? "" : "", right = record(b) ? aliases.get(String(b.entityId)) ?? "" : "";
    return left < right ? -1 : left > right ? 1 : 0;
  };
  const ordered: Row = { ...value, subjects: [...value.subjects].sort(byAlias) };
  if (value.referenceImages !== undefined) {
    if (!Array.isArray(value.referenceImages) || value.referenceImages.some(image => !record(image) || !aliases.has(String(image.entityId)) || !digest(image.sha256) || !digest(image.sourceDigest))) return null;
    // Sort while identity is still available. Sorting by bytes after dropping
    // entityId would miss swapped references belonging to different subjects.
    ordered.referenceImages = [...value.referenceImages].sort(byAlias);
  }
  return canonical(semantic(ordered));
}

export function filmImageCanonicalSourceFresh(snapshot: Snapshot, take: Snapshot["takes"][number]): boolean {
  const retained = snapshot.takes.find(candidate => candidate.id === take.id);
  if (!retained) return false;
  const expected = filmImageCurrentSource(snapshot, retained.entityId);
  const current = filmImageSemanticSource(expected), frozen = filmImageSemanticSource(retained.provenance?.filmStageSource);
  return current !== null && frozen !== null && current === frozen;
}
