import type { Project, StoryCard } from "@/lib/studio";
import { assetUrl, type Candidate } from "./mapping";
import { imageCandidateReadiness } from "./runtime";
import { libraryMedia, type LibrarySnapshot } from "./media-library";
import { provenanceSource } from "./provenance-source";
import { readTargetSnapshot, recordedTargetSnapshot, targetHasUpdated, type TargetSnapshot } from "./generation-source";

export type WorkspaceAsset = {
  id: string;
  cardId: string;
  title: string;
  kind: "script" | "character" | "scene" | "shot" | "poster" | "prop" | "voice" | "reference" | "audio" | "video" | "text" | "other";
  media: "text" | "image" | "video" | "audio";
  url: string;
  adopted: boolean;
  takeId?: string;
  createdAt?: number;
  prompt?: string;
  size?: string;
  assetId?: string;
  runId?: string;
  providerModel?: string;
  providerAdapter?: string;
  providerRequestId?: string;
  targetSnapshot?: TargetSnapshot;
  targetUpdated?: boolean;
  referenceAssetIds?: string[];
  origin?: Candidate["origin"];
  sourcePrompt?: string;
  old?: boolean;
  generationDiagnostics?: string[];
  canFocus?: boolean;
  fileName?: string;
  mimeType?: string;
  width?: number;
  height?: number;
  durationMs?: number;
  sha256?: string;
  fileSize?: number;
  purpose?: string;
  tags?: string[];
  usedInClips?: number;
};

export type WorkspaceAssetReference = { assetId: string; url: string; title?: string; cardId?: string; media?: WorkspaceAsset["media"] };

export type WorkspaceAssetFilter = {
  kind?: "all" | WorkspaceAsset["kind"];
  query?: string;
  adoptedOnly?: boolean;
  adoption?: "all" | "adopted" | "unadopted";
  media?: "all" | WorkspaceAsset["media"];
};

function recordedProviderFields(source: Record<string, unknown>): Pick<WorkspaceAsset, "providerModel" | "providerAdapter" | "providerRequestId"> {
  const fields: Pick<WorkspaceAsset, "providerModel" | "providerAdapter" | "providerRequestId"> = {};
  for (const key of ["providerModel", "providerAdapter", "providerRequestId"] as const) {
    const value = source[key];
    if (Object.prototype.hasOwnProperty.call(source, key) && typeof value === "string" && value.trim()) fields[key] = value;
  }
  return fields;
}

/** A view of existing project objects and takes, never a second asset store. */
export function collectWorkspaceAssets(project: Project, candidates: Record<string, Candidate[]>): WorkspaceAsset[] {
  const result: WorkspaceAsset[] = [];
  const takes = new Map<string, WorkspaceAsset>();
  const addMedia = (card: StoryCard, kind: WorkspaceAsset["kind"], candidate?: Candidate) => {
    const url = candidate?.url || card.image;
    if (!url.trim()) return;
    const media = candidate?.mimeType ? libraryMedia(candidate.mimeType) : "image";
    if (!media) return;
    const takeId = candidate?.takeId || card.takeId;
    const adopted = candidate ? candidate.selected || card.takeId === candidate.takeId : true;
    const targetSnapshot = readTargetSnapshot(candidate?.targetSnapshot, card.id);
    const existing = takeId ? takes.get(takeId) : undefined;
    if (existing) {
      existing.adopted ||= adopted;
      return;
    }
    const asset: WorkspaceAsset = {
      id: takeId ? `take:${takeId}` : `card:${card.id}:image`,
      cardId: card.id,
      title: card.title,
      kind,
      media,
      url,
      adopted,
      canFocus: true,
      ...(takeId ? { takeId } : {}),
      ...(candidate ? { createdAt: candidate.createdAt } : {}),
      ...(candidate?.mimeType ? { mimeType: candidate.mimeType } : {}),
      ...(candidate?.durationMs ? { durationMs: candidate.durationMs } : {}),
      prompt: candidate?.prompt || card.prompt,
      ...(candidate?.size ? { size: candidate.size } : {}),
      ...(candidate ? {
        assetId: candidate.assetId,
        ...(candidate.runId ? { runId: candidate.runId } : {}),
        referenceAssetIds: [...(candidate.referenceAssetIds ?? [])],
        origin: candidate.origin,
        ...(targetSnapshot ? { targetSnapshot, ...(candidate.targetUpdated ? { targetUpdated: true } : {}) } : {}),
        ...(candidate.prompt ? { sourcePrompt: candidate.prompt } : {}),
      } : {}),
      ...(media === "image" ? imageCandidateReadiness(project, card.id, candidate?.prompt) : {}),
    };
    result.push(asset);
    if (takeId) takes.set(takeId, asset);
  };

  if (project.script.prompt.trim()) {
    result.push({
      id: `card:${project.script.id}:text`,
      cardId: project.script.id,
      title: project.script.title,
      kind: "script",
      media: "text",
      url: "",
      adopted: true,
      canFocus: true,
      prompt: project.script.prompt,
    });
  }

  const cards: { card: StoryCard; kind: WorkspaceAsset["kind"] }[] = [
    { card: project.script, kind: "script" },
    ...project.characters.map((card) => ({ card, kind: "character" as const })),
    ...project.scenes.map((card) => ({ card, kind: "scene" as const })),
    ...project.shots.map((card) => ({ card, kind: card.kind === "poster" ? "poster" as const : "shot" as const })),
  ];
  for (const { card, kind } of cards) {
    // A stale candidate dictionary must not introduce deleted or foreign objects.
    const available = (candidates[card.id] ?? []).filter((candidate) => candidate.entityId === card.id && candidate.url.trim());
    for (const candidate of available) addMedia(card, kind, candidate);
    const represented = available.some((candidate) => card.takeId ? candidate.takeId === card.takeId : candidate.url === card.image);
    if (card.image.trim() && !represented) addMedia(card, kind);
  }
  return result;
}

/** Current branch takes plus real project originals absent from the old card adapter. */
export function snapshotWorkspaceMedia(project: Project, candidates: Record<string, Candidate[]>, snapshot?: LibrarySnapshot | null): WorkspaceAsset[] {
  const assets = collectWorkspaceAssets(project, candidates);
  if (!snapshot || snapshot.project.id !== project.id) return assets;
  const rows = new Map(snapshot.assets.map((asset) => [asset.id, asset]));
  const entities = new Map(snapshot.entities.map((entity) => [entity.id, entity]));
  const knownCards = new Set([project.script.id, ...project.characters.map((card) => card.id), ...project.scenes.map((card) => card.id), ...project.shots.map((card) => card.id)]);
  const placed = new Set(snapshot.boardItems.map((item) => item.entityId));
  const metadata = new Map((snapshot.assetMetadata ?? []).filter((row) => row.assetId).map((row) => [row.assetId!, row]));
  const byTake = new Map(assets.flatMap((asset) => asset.takeId ? [[asset.takeId, asset] as const] : []));
  const represented = new Set<string>();
  const positive = (value?: number) => typeof value === "number" && Number.isFinite(value) && value > 0 ? value : undefined;
  const provenanceFields = (source: Record<string, unknown>, entityId?: string): Partial<WorkspaceAsset> => {
    const targetSnapshot = entityId ? recordedTargetSnapshot(source, entityId) : undefined;
    return {
      ...provenanceSource(source),
      ...recordedProviderFields(source),
      ...(targetSnapshot ? { targetSnapshot } : {}),
      ...(typeof source.prompt === "string" ? { sourcePrompt: source.prompt } : {}),
      ...(typeof source.size === "string" ? { size: source.size } : {}),
      ...(Array.isArray(source.referenceAssetIds) ? { referenceAssetIds: source.referenceAssetIds.filter((id): id is string => typeof id === "string") } : {}),
    };
  };
  const extra = (id: string) => {
    const row = rows.get(id), meta = metadata.get(id);
    return { fileName: row?.name, mimeType: row?.mimeType, width: positive(row?.width), height: positive(row?.height), durationMs: positive(row?.durationMs), sha256: row?.sha256, fileSize: positive(row?.size), purpose: meta?.purpose || (typeof row?.metadata?.purpose === "string" ? row.metadata.purpose : undefined), tags: meta?.tags?.filter((tag) => typeof tag === "string") };
  };
  for (const take of snapshot.takes) {
    represented.add(take.assetId);
    const row = rows.get(take.assetId);
    const media = row ? libraryMedia(row.mimeType ?? "") : null;
    if (!row || !media || take.status === "rejected") continue;
    represented.add(row.id);
    const usedInClips = (snapshot.clips ?? []).filter((clip) => clip.kind === "media" && clip.takeId === take.id).length;
    const entity = entities.get(take.entityId);
    const source = take.provenance ?? {};
    const tags = [...(Array.isArray(entity?.properties?.tags) ? entity.properties.tags.filter((tag): tag is string => typeof tag === "string") : []), ...(metadata.get(row.id)?.tags ?? [])];
    const createdAt = Date.parse(take.createdAt || row.createdAt || "");
    const existing = byTake.get(take.id);
    if (existing) {
      Object.assign(existing, extra(row.id), provenanceFields(source, take.entityId), { assetId: row.id, media, usedInClips, tags });
      if (targetHasUpdated(existing.targetSnapshot, take.entityId, entity?.revision)) existing.targetUpdated = true;
      else delete existing.targetUpdated;
      if (!existing.createdAt && Number.isFinite(createdAt)) existing.createdAt = createdAt;
      if (existing.media === "image" && knownCards.has(take.entityId)) {
        delete existing.generationDiagnostics;
        Object.assign(existing, imageCandidateReadiness(project, take.entityId, existing.sourcePrompt));
      } else if (existing.media !== "image") {
        delete existing.old;
        delete existing.generationDiagnostics;
      }
      continue;
    }
    const typeKinds: Record<string, WorkspaceAsset["kind"]> = { script: "script", character: "character", location: "scene", shot: "shot", design: "poster", prop: "prop", object: "prop", reference: "reference", image: "reference", audio: "audio", video: "video", text: "text" };
    const kind = tags.includes("voice") ? "voice" : tags.includes("prop") ? "prop" : typeKinds[entity?.type ?? ""] ?? "other";
    const sourcePrompt = typeof source.prompt === "string" ? source.prompt : undefined;
    const targetSnapshot = recordedTargetSnapshot(source, take.entityId);
    const item: WorkspaceAsset = {
      id: `take:${take.id}`, cardId: take.entityId, title: metadata.get(row.id)?.displayName || entity?.title || take.label || row.name || "未命名素材",
      kind, media, url: assetUrl(row.id), assetId: row.id, takeId: take.id, adopted: take.selected, canFocus: knownCards.has(take.entityId) || placed.has(take.entityId),
      createdAt: Number.isFinite(createdAt) ? createdAt : undefined, prompt: sourcePrompt || (typeof entity?.content === "string" ? entity.content : ""),
      sourcePrompt, ...provenanceSource(source), ...recordedProviderFields(source), referenceAssetIds: Array.isArray(source.referenceAssetIds) ? source.referenceAssetIds.filter((id): id is string => typeof id === "string") : [],
      ...(targetSnapshot ? { targetSnapshot } : {}),
      ...(targetHasUpdated(targetSnapshot, take.entityId, entity?.revision) ? { targetUpdated: true } : {}),
      size: typeof source.size === "string" ? source.size : undefined, ...extra(row.id), tags, usedInClips,
    };
    if (media === "image" && knownCards.has(take.entityId)) Object.assign(item, imageCandidateReadiness(project, take.entityId, sourcePrompt));
    assets.push(item); byTake.set(take.id, item);
  }
  for (const row of snapshot.assets) {
    const media = libraryMedia(row.mimeType ?? "");
    // Source-bound masks stay in the snapshot for repainting, outside the material library.
    if (!media || represented.has(row.id) || row.metadata?.purpose === "mask") continue;
    const meta = metadata.get(row.id);
    const source = row.metadata?.provenance;
    const provenance = source && typeof source === "object" && !Array.isArray(source) ? provenanceFields(source as Record<string, unknown>) : {};
    const createdAt = Date.parse(row.createdAt ?? "");
    assets.push({ id: `asset:${row.id}`, cardId: "", title: meta?.displayName || row.name || "未命名原件", kind: media === "audio" || media === "video" || media === "text" ? media : "other", media, url: assetUrl(row.id), adopted: false, assetId: row.id, canFocus: false, createdAt: Number.isFinite(createdAt) ? createdAt : undefined, ...extra(row.id), ...provenance, usedInClips: 0 });
  }
  return assets;
}

export function workspaceAssetReferences(asset: WorkspaceAsset, assets: WorkspaceAsset[]): WorkspaceAssetReference[] {
  return [...new Set(asset.referenceAssetIds ?? [])].map((assetId) => {
    const known = assets.find((entry) => entry.assetId === assetId);
    return {
      assetId,
      url: known?.url || assetUrl(assetId),
      ...(known ? { title: known.title, cardId: known.cardId, media: known.media } : {}),
    };
  });
}

export function filterWorkspaceAssets(assets: WorkspaceAsset[], filter: WorkspaceAssetFilter = {}): WorkspaceAsset[] {
  const query = filter.query?.trim().toLocaleLowerCase() ?? "";
  const adoption = filter.adoption ?? (filter.adoptedOnly ? "adopted" : "all");
  return assets.filter((asset) =>
    (!filter.kind || filter.kind === "all" || asset.kind === filter.kind)
    && (!filter.media || filter.media === "all" || asset.media === filter.media)
    && (adoption === "all" || (adoption === "adopted" ? asset.adopted : !asset.adopted))
    && (!query || `${asset.title}\n${asset.prompt ?? ""}\n${asset.fileName ?? ""}\n${asset.purpose ?? ""}\n${(asset.tags ?? []).join(" ")}`.toLocaleLowerCase().includes(query)),
  );
}

export function workspaceAssetWarnings(asset: WorkspaceAsset, cancelledRunIds: Record<string, string[]> = {}): string[] {
  const warnings: string[] = [];
  if (asset.old) warnings.push("基于旧版本");
  if (asset.generationDiagnostics?.length) warnings.push(`连续性依赖待修复：${asset.generationDiagnostics.join("；")}`);
  if (asset.targetUpdated) warnings.push("目标已更新");
  if (asset.runId && cancelledRunIds[asset.cardId]?.includes(asset.runId)) warnings.push("取消前完成");
  return warnings;
}
