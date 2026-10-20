import type { PlannedCommand } from "./diff";
import type { AssetRow, TakeRow } from "./types";

const EVIDENCE = "只替换这一处，按当前入点和时长对应";

export type ReplaceClip = {
  id: string;
  entityId: string;
  kind: "media" | "placeholder";
  takeId?: string;
  revision?: number;
  sourceInTick: number;
  durationTick: number;
  playbackRate?: { numerator?: number; denominator?: number };
};

export type ReplaceCandidate = {
  takeId: string;
  entityId: string;
  mimeType: string;
};

function coveredEnd(sourceInTick: number, durationTick: number) {
  if (!Number.isSafeInteger(sourceInTick) || !Number.isSafeInteger(durationTick) || sourceInTick < 0 || durationTick < 1) return null;
  const end = sourceInTick + durationTick;
  if (!Number.isSafeInteger(end) || end <= 0) return null;
  return end;
}

export function replaceTakeCommand(input: { clips: ReplaceClip[]; usageId: string; newTakeId: string; confirm: boolean }): PlannedCommand | null {
  if (!input.confirm || !input.newTakeId) return null;
  const clip = input.clips.find((item) => item.id === input.usageId);
  if (!clip || clip.kind !== "media" || !clip.takeId || !clip.entityId || clip.takeId === input.newTakeId) return null;
  const revision = clip.revision;
  if (typeof revision !== "number" || !Number.isSafeInteger(revision)) return null;
  if (clip.playbackRate?.numerator !== 1 || clip.playbackRate.denominator !== 1) return null;
  const end = coveredEnd(clip.sourceInTick, clip.durationTick);
  if (end == null) return null;
  return {
    type: "clip.replaceTake",
    payload: {
      usageId: clip.id,
      oldTakeId: clip.takeId,
      newTakeId: input.newTakeId,
      sourceMap: {
        oldStartTick: 0,
        oldEndTick: end,
        newStartTick: 0,
        newEndTick: end,
        evidence: EVIDENCE,
      },
    },
    entityIds: [clip.entityId],
    expected: { [clip.id]: revision },
    refetchAfter: true,
  };
}

export function replaceCandidates(snapshot: { takes: TakeRow[]; assets: AssetRow[] }): ReplaceCandidate[] {
  const media = new Map<string, string>();
  for (const asset of snapshot.assets) {
    const mimeType = asset.mimeType ?? "";
    if (mimeType.startsWith("image/") || mimeType.startsWith("video/")) media.set(asset.id, mimeType);
  }
  return snapshot.takes
    .flatMap((take) => {
      const mimeType = media.get(take.assetId);
      if (!mimeType || take.status === "rejected" || !take.id || !take.entityId) return [];
      const createdAt = Date.parse(take.createdAt);
      return [{ takeId: take.id, entityId: take.entityId, mimeType, createdAt: Number.isFinite(createdAt) ? createdAt : 0 }];
    })
    .sort((left, right) => right.createdAt - left.createdAt || left.takeId.localeCompare(right.takeId))
    .map(({ takeId, entityId, mimeType }) => ({ takeId, entityId, mimeType }));
}

export function replaceOffers(clip: { entityId: string; kind: string; takeId?: string } | undefined, candidates: ReplaceCandidate[]) {
  if (!clip || clip.kind !== "media" || !clip.takeId) return [];
  return candidates.filter((item) => item.entityId === clip.entityId && item.takeId !== clip.takeId && (item.mimeType.startsWith("image/") || item.mimeType.startsWith("video/")));
}
