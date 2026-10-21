import type { Project } from "@/lib/studio";
import type { Candidate } from "./mapping";
import { assetUrl, snapshotToProject } from "./mapping";
import type { RunRow } from "./runtime";
import type { Snapshot } from "./types";
import type { ReferenceBindingRow } from "./workspace-anchors";
import { compileFilmImagePrompt, compileFilmProjectShot, filmRetainedPromptMatches, filmStageSourceDigest, hasFilmContinuity, requireFilmCompiledPrompt, type FilmPromptReference } from "./film-prompt";
import type { FirstFrameSourceMap } from "./first-frame-video";
import { filmImageReviewFor, filmImageSourceIdentityVerified, type FilmImageReviewState } from "./film-image-review";
import { filmImageCanonicalSourceFresh } from "./film-image-source";
import { hasFilmImageContinuity } from "./film-image-capability";

export type FilmProductionItem = {
  id: string; title: string; kind: "reference" | "keyframe" | "video" | "speech";
  candidates: (Candidate & { stale?: boolean; staleReason?: string; imageSourceFresh?: boolean; imageReview?: FilmImageReviewState; imageReviewReason?: string })[]; adoptedTakeId?: string; activeRunId?: string; unknownRunId?: string;
  references: FilmPromptReference[]; missingReferences: string[]; continuityIssues?: string[]; generationBlocked?: boolean; sourceDigest?: string;
  imageReview?: FilmImageReviewState; imageReviewReason?: string; unapprovedReferences?: string[]; firstFrameImageReview?: FilmImageReviewState;
};
export function filmVideoPrompt(style: string | Project, shot: { id?: string; prompt: string; movement?: string }) {
  if (typeof style !== "string") {
    if (hasFilmContinuity(style)) return requireFilmCompiledPrompt(compileFilmProjectShot(style, shot.id ?? "", "video"));
    style = style.style;
  }
  const movement = shot.movement?.trim();
  return `${style}风格。${shot.prompt.trim()}${movement && movement !== '按描述' ? `\n镜头运动：${movement}` : ''}`;
}
export function filmProductionTargets(items: FilmProductionItem[], kind: FilmProductionItem["kind"], selectedIds: readonly string[]): FilmProductionItem[] {
  const visible = items.filter(item => item.kind === kind);
  const chosen = selectedIds.length ? visible.filter(item => selectedIds.includes(item.id)) : visible;
  return selectedIds.length ? chosen : chosen.filter(item => (!item.adoptedTakeId || item.imageReview === "rejected" || item.imageReview === "stale") && item.candidates.every(candidate => candidate.stale || candidate.imageReview === "rejected" || candidate.imageReview === "stale") && !item.activeRunId && !item.unknownRunId);
}
const active = new Set(["queued", "running", "pausing", "cancel_requested"]);
const unresolved = new Set(["waiting_external", "waiting_input", "waiting_approval", "paused"]);

// This is a projection of domain/Run facts, never a second workflow state.
export function filmProductionItems(project: Project, snapshot: Snapshot & { referenceBindings?: ReferenceBindingRow[] }, runs: RunRow[]): FilmProductionItem[] {
  if (snapshot.project.id !== project.id) throw new Error("项目已变化，请重新打开制作");
  const assets = new Map(snapshot.assets.map(asset => [asset.id, asset]));
  const cards = [...project.characters, ...project.scenes];
  const usedReferenceIds = new Set(project.shots.filter(shot => shot.kind !== "poster").flatMap(shot => [...(shot.characters ?? []), ...(shot.scenes ?? [])]));
  const referenceCards = hasFilmImageContinuity(project) ? cards.filter(card => usedReferenceIds.has(card.id)) : cards;
  const latest = [...runs].sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  const versioned = hasFilmContinuity(project);
  const takesFor = (id: string, modality: string) => snapshot.takes.filter(take => take.entityId === id && take.status !== "rejected" && (assets.get(take.assetId)?.mimeType ?? "").startsWith(`${modality}/`));
  const frameFor = (id: string) => {
    const images = takesFor(id, "image").filter(take => ["image/png", "image/jpeg"].includes(assets.get(take.assetId)?.mimeType ?? ""));
    const selected = images.filter(take => take.selected);
    if (selected.length) return selected.length === 1 ? selected[0] : undefined;
    const bindings = snapshot.referenceBindings?.filter(({ spec }) => spec.sourceEntityId === id && spec.targetEntityId === id && spec.role === "firstFrame" && spec.status === "confirmed" && spec.versionPolicy === "fixed" && spec.polarity === "include" && spec.range.kind === "whole" && images.some(take => take.id === spec.takeId)) ?? [];
    return bindings.length === 1 ? images.find(take => take.id === bindings[0].spec.takeId) : undefined;
  };
  const item = (id: string, title: string, kind: FilmProductionItem["kind"], modality: string): FilmProductionItem => {
    const takes = takesFor(id, modality);
    const firstFrame = kind === "video" || kind === "keyframe" ? frameFor(id) : undefined;
    const frameAsset = assets.get(firstFrame?.assetId ?? "") as (Snapshot["assets"][number] & { sha256?: string }) | undefined;
    const frameRefs: FilmPromptReference[] = firstFrame && frameAsset ? [{ entityId: id, takeId: firstFrame.id, assetId: firstFrame.assetId, sha256: frameAsset.sha256, title: "本镜固定首帧" }] : [];
    const adoptedPicture = kind === "keyframe" ? firstFrame?.id : takes.find(take => take.selected)?.id;
    const expectedRefs = kind === "keyframe" ? [...new Set([...(project.shots.find(shot => shot.id === id)?.characters ?? []), ...(project.shots.find(shot => shot.id === id)?.scenes ?? [])])].flatMap(entityId => {
      const take = snapshot.takes.find(take => take.entityId === entityId && take.selected && assets.get(take.assetId)?.mimeType?.startsWith("image/"));
      const asset = assets.get(take?.assetId ?? "") as (Snapshot["assets"][number] & { sha256?: string }) | undefined;
      return take && asset ? [{ entityId, takeId: take.id, assetId: asset.id, sha256: asset.sha256, title: cards.find(card => card.id === entityId)?.title ?? "参考" }] : [];
    }).filter((ref, index, refs) => refs.findIndex(other => other.assetId === ref.assetId) === index) : [];
    const compiled = versioned && (kind === "reference" || kind === "keyframe") ? compileFilmImagePrompt(project, id, kind === "keyframe" ? expectedRefs : undefined) : versioned && kind === "video" ? compileFilmProjectShot(project, id, "video") : null;
    const candidates = takes.map(take => {
      const asset = assets.get(take.assetId)!;
      const provenance = take.provenance ?? {}, original = latest.find(run => run.state === "succeeded" && run.scope.projectId === snapshot.project.id && run.scope.branchId === snapshot.project.branchId && run.scope.objectIds?.includes(id) && run.result?.artifactRefs?.includes(`take:${take.id}`));
      const prompt = original?.goal ?? (typeof provenance.requestGoal === "string" ? provenance.requestGoal : typeof provenance.prompt === "string" ? provenance.prompt : undefined);
      const referenceIds = Array.isArray(provenance.referenceAssetIds) ? provenance.referenceAssetIds : original?.referenceAssetIds ?? [];
      const submitted = Array.isArray(provenance.submittedReferences) ? provenance.submittedReferences as { sha256?: string }[] : [];
      const frozenFrames = (original as (RunRow & { referenceInputs?: FirstFrameSourceMap[] }) | undefined)?.referenceInputs ?? (Array.isArray(provenance.referenceInputs) ? provenance.referenceInputs as FirstFrameSourceMap[] : []);
      // Compare a retained image in its original request order, not the current
      // relation UUID order. Each original asset must still belong to the same
      // associated subject with identical bytes; never sort submitted hashes or
      // infer owners from an unordered byte set. New requests keep expectedRefs.
      const retainedRefs = kind === "keyframe" ? referenceIds.map((assetId, index) => {
        if (typeof assetId !== "string") return undefined;
        const previous = assets.get(assetId) as { sha256?: string } | undefined;
        const matches = expectedRefs.filter(ref => ref.sha256 && ref.sha256 === submitted[index]?.sha256 && (ref.assetId === assetId || previous?.sha256 === ref.sha256 && snapshot.takes.some(source => source.assetId === assetId && source.entityId === ref.entityId)));
        return matches.length === 1 ? matches[0] : undefined;
      }) : [];
      const staleReferences = kind === "keyframe" && (referenceIds.length !== expectedRefs.length || submitted.length !== expectedRefs.length || new Set(referenceIds).size !== referenceIds.length || retainedRefs.some(ref => !ref) || new Set(retainedRefs.map(ref => ref?.entityId)).size !== expectedRefs.length);
      const retainedCompiled = kind === "keyframe" && !staleReferences ? compileFilmImagePrompt(project, id, retainedRefs as FilmPromptReference[]) : compiled;
      const staleFrame = kind === "video" && (frameRefs.length !== 1 || !frameAsset?.sha256 || frozenFrames.length !== 1 || frozenFrames[0].role !== "firstFrame" || frozenFrames[0].versionPolicy !== "fixed" || frozenFrames[0].sourceEntityId !== id || frozenFrames[0].sha256 !== frameAsset.sha256);
      const staleSource = !!compiled && (!!compiled.diagnostics.length || !retainedCompiled || !!retainedCompiled.diagnostics.length || !filmRetainedPromptMatches(project, id, retainedCompiled.prompt, prompt) || staleReferences || staleFrame || modality === "image" && !filmImageCanonicalSourceFresh(snapshot, take));
      const review = versioned && modality === "image" ? filmImageReviewFor(snapshot, take, !staleSource) : undefined;
      const stale = staleSource || review?.imageReview === "stale";
      return { takeId: take.id, entityId: id, assetId: take.assetId, url: assetUrl(take.assetId), selected: take.selected, createdAt: Date.parse(take.createdAt), mimeType: asset.mimeType, durationMs: asset.durationMs, ...(versioned ? { stale, ...(stale ? { staleReason: review?.imageReviewReason ?? "设计、阶段说明或实际参考来源已改变，需要明确重新制作/审阅" } : {}) } : {}), ...(review ? { ...review, imageSourceFresh: !staleSource && filmImageSourceIdentityVerified(snapshot, take) } : {}) };
    }).sort((a, b) => b.createdAt - a.createdAt);
    const audioTrackIds = new Set(snapshot.tracks?.filter(track => track.kind === "audio").map(track => track.id));
    const usedAudio = kind === "speech" ? snapshot.clips?.find(clip => clip.entityId === id && clip.trackId && audioTrackIds.has(clip.trackId) && takes.some(take => take.id === clip.takeId))?.takeId : undefined;
    const targetRuns = latest.filter(run => run.scope.projectId === snapshot.project.id && run.scope.branchId === snapshot.project.branchId && run.modality === (modality === "audio" ? "speech" : modality) && run.scope.objectIds?.includes(id));
    const reviewedCandidate = candidates.find(candidate => candidate.takeId === adoptedPicture) ?? candidates[0];
    return { id, title, kind, candidates, adoptedTakeId: kind === "speech" ? usedAudio ?? undefined : candidates.some(candidate => candidate.takeId === adoptedPicture && !candidate.stale) ? adoptedPicture : undefined, activeRunId: targetRuns.find(run => active.has(run.state))?.id, unknownRunId: targetRuns.find(run => unresolved.has(run.state))?.id, references: versioned && kind === "video" ? frameRefs : [], missingReferences: [], ...(versioned && modality === "image" ? { imageReview: reviewedCandidate?.imageReview ?? "pending", imageReviewReason: reviewedCandidate?.imageReviewReason ?? "还没有可审阅的图片候选" } : {}), ...(compiled ? { continuityIssues: compiled.diagnostics, generationBlocked: compiled.diagnostics.length > 0, sourceDigest: kind === "video" ? filmStageSourceDigest({ design: compiled.sourceDigest, firstFrame: frameRefs }) : compiled.sourceDigest } : {}) };
  };
  const items = [
    ...referenceCards.map(card => item(card.id, card.title, "reference", "image")),
    ...project.shots.filter(shot => shot.kind !== "poster").flatMap((shot, index) => {
      const key = item(shot.id, `第${index + 1}镜 · ${shot.title}`, "keyframe", "image");
      for (const id of [...new Set([...(shot.characters ?? []), ...(shot.scenes ?? [])])]) {
        const card = cards.find(card => card.id === id);
        const take = takesFor(id, "image").find(take => take.selected);
        if (take) {
          if (!key.references.some(ref => ref.assetId === take.assetId)) key.references.push({ entityId: id, assetId: take.assetId, title: card?.title ?? "参考", ...(versioned ? { takeId: take.id, sha256: (assets.get(take.assetId) as { sha256?: string })?.sha256 } : {}) });
        } else key.missingReferences.push(card?.title ?? id);
      }
      const video = item(shot.id, key.title, "video", "video");
      if (versioned && !key.adoptedTakeId) { video.continuityIssues = [...(video.continuityIssues ?? []), "本镜没有与当前起始设计一致的已采用首帧"]; video.generationBlocked = true; }
      return [key, video, ...(shot.notes?.trim() ? [item(shot.id, `${key.title} · ${shot.notes}`, "speech", "audio")] : [])];
    }),
  ];
  if (versioned) for (const key of items.filter(item => item.kind === "keyframe")) {
    const missing = key.references.filter(ref => !items.find(item => item.kind === "reference" && item.id === ref.entityId)?.adoptedTakeId);
    if (missing.length) { key.continuityIssues = [...(key.continuityIssues ?? []), "人物或场景的已采用参考与当前设计不一致"]; key.generationBlocked = true; key.adoptedTakeId = undefined; }
    key.unapprovedReferences = key.references.filter(ref => items.find(item => item.kind === "reference" && item.id === ref.entityId)?.imageReview !== "approved").map(ref => ref.title);
    if (key.unapprovedReferences.length) { key.continuityIssues = [...(key.continuityIssues ?? []), `参考图尚未通过视觉审阅：${key.unapprovedReferences.join("、")}`]; key.generationBlocked = true; }
    const video = items.find(item => item.kind === "video" && item.id === key.id)!;
    video.firstFrameImageReview = key.imageReview;
    if (key.imageReview !== "approved") { video.generationBlocked = true; video.continuityIssues = [...(video.continuityIssues ?? []), "本镜首帧尚未通过视觉审阅"]; }
    if (key.generationBlocked || !key.adoptedTakeId) { video.generationBlocked = true; video.adoptedTakeId = undefined; video.continuityIssues = [...new Set([...(video.continuityIssues ?? []), "先取得并采用与当前起态设计一致的首帧"])]; }
  }
  return items;
}

/** Store review admission reads the saved canonical snapshot, not a possibly
 * unsaved project preview or the old review decision. No Run history required. */
export function filmImageSourceFresh(snapshot: Snapshot, take: Snapshot["takes"][number]): boolean {
  try {
    if (!filmImageSourceIdentityVerified(snapshot, take)) return false;
    const project = snapshotToProject(snapshot).project;
    return filmProductionItems(project, snapshot, []).some(item => (item.kind === "reference" || item.kind === "keyframe") && item.candidates.some(candidate => candidate.takeId === take.id && candidate.imageSourceFresh === true));
  } catch { return false; }
}

export function filmBatchFingerprint(project: Project, branchId: string, kind: FilmProductionItem["kind"], items: FilmProductionItem[], imageChannel?: { id?: string; model: string }): string {
  return JSON.stringify({ projectId: project.id, branchId, kind, ...(imageChannel ? { imageChannel } : {}), style: project.style, ratio: project.ratio, items: items.filter(item => item.kind === kind).map(item => {
    const card = [...project.characters, ...project.scenes, ...project.shots].find(card => card.id === item.id);
    return { id: item.id, visualTakeId: card?.takeId, prompt: card?.prompt, movement: card && "movement" in card ? card.movement : undefined, notes: card && "notes" in card ? card.notes : undefined, duration: card && "duration" in card ? card.duration : undefined, references: item.references, adoptedTakeId: item.adoptedTakeId, sourceDigest: item.sourceDigest, continuityIssues: item.continuityIssues, imageReview: item.imageReview, unapprovedReferences: item.unapprovedReferences, firstFrameImageReview: item.firstFrameImageReview };
  }) });
}

export function requireFilmBatchReady(kind: FilmProductionItem["kind"], items: FilmProductionItem[]) {
  for (const item of items.filter(item => item.kind === kind)) {
    if (item.activeRunId || item.unknownRunId) throw new Error(`${item.title}有在途或待核对运行，请先读取原结果`);
    if (item.generationBlocked) throw new Error(`${item.title}：${item.continuityIssues?.join("；") ?? "连续性设计尚未就绪"}`);
    if (kind === "keyframe" && item.missingReferences.length) throw new Error(`${item.title}还缺已采用参考：${item.missingReferences.join("、")}`);
    if (kind === "keyframe" && item.unapprovedReferences?.length) throw new Error(`${item.title}的参考图尚未通过视觉审阅：${item.unapprovedReferences.join("、")}`);
    if (kind === "video" && item.firstFrameImageReview !== undefined && item.firstFrameImageReview !== "approved") throw new Error(`${item.title}的首帧尚未通过视觉审阅`);
    if (kind === "keyframe" && item.references.length > 3) throw new Error(`${item.title}需要${item.references.length}张参考，当前最多3张，请先调整引用`);
  }
}
