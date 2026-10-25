import { emotionDraft, emotionDraftKey, type EmotionContext, type EmotionDraft, type EmotionRecord, type EmotionScope } from "./emotion-design";
import { z } from "zod";

export type EmotionDraftOwner = { userId: string; workspaceId: string };
export type EmotionPageDraft = {
  scope: EmotionScope;
  draft: EmotionDraft;
  recordId: string;
  baselineRecord: EmotionRecord | null;
  baselineKey: string;
  rebind: boolean;
  selected: string[];
  custom: string;
  blockIndex?: number;
};
const text = (max = 10000) => z.string().max(max);
const source = z.object({ kind: z.enum(["entity", "script"]), id: text(100), revision: z.number().int().positive(), sha256: text(64) });
const anchor = z.object({ sourceKind: z.enum(["entity", "script"]), sourceId: text(100), sourceRevision: z.number().int().positive(), blockId: text(100).optional(), blockRevision: z.number().int().positive().optional(), blockSHA256: text(64).optional(), start: z.number().int().nonnegative(), end: z.number().int().nonnegative(), quote: text(8000), sha256: text(64) });
const draftSchema = z.object({
  source: source.nullable(),
  intent: z.object({ audience: text(), context: text(), medium: z.enum(["text", "image", "image_sequence", "audio", "video", "mixed"]), primary: z.array(text(500)).max(2), secondary: z.array(text(500)).max(3), aftertaste: text(), constraints: z.array(text()).max(10001) }),
  beats: z.array(z.object({ id: text(100), title: text(500), anchor, event: text(), choice: text(), cost: text(), feeling: text() })).max(64),
  reveals: z.array(z.object({ id: text(100), fact: text(), setupBeatIds: z.array(text(100)).max(64), revealBeatId: text(100), payoffBeatIds: z.array(text(100)).max(64), audienceBefore: text(), audienceAfter: text() })).max(32),
});
const pageSchema = z.object({
  scope: z.object({ projectId: text(100), branchId: text(100), entityId: text(100) }), draft: draftSchema, recordId: text(100), baselineKey: text(1500000),
  baselineRecord: z.object({ id: text(100), revision: z.number().int().positive(), foreignOwner: z.boolean(), design: draftSchema.extend({ format: z.literal("orafo:emotion-design:v1"), schemaVersion: z.literal(1), ownerProjectId: text(100), ownerBranchId: text(100), ownerEntityId: text(100) }) }).nullable(),
  custom: text(10000), blockIndex: z.number().int().nonnegative().max(100000).optional(),
});
/** Only editable data and the original CAS baseline cross a page lifetime.
 * Review receipts and checked review/rebind controls are read afresh. */
export function parseEmotionPageDraft(value: unknown): EmotionPageDraft | null {
  const result = pageSchema.safeParse(value);
  return result.success ? { ...result.data, rebind: false, selected: [] } as EmotionPageDraft : null;
}
export function emotionDurableDraft(value: EmotionPageDraft): EmotionPageDraft {
  const parsed = parseEmotionPageDraft(value);
  if (!parsed) throw new Error("Invalid emotion editor draft");
  return parsed;
}
export const emotionOwnerKey = (owner: EmotionDraftOwner) => `${owner.userId}/${owner.workspaceId}`;
export const emotionScopeKey = (scope: EmotionScope) => `${scope.projectId}/${scope.branchId}/${scope.entityId}`;
export const emotionViewSourceKey = (value: EmotionContext) => JSON.stringify(value.source);
export function parseEmotionEditorView(value: unknown): { blockIndex: number; sourceKey: string } | null {
  const result = z.object({ blockIndex: z.number().int().nonnegative().max(100000), sourceKey: z.string().max(1000) }).safeParse(value);
  return result.success ? result.data : null;
}

// This page's unsaved form state only. It is neither a persisted document nor
// a command/approval receipt, and is intentionally lost when the page closes.
let ownerKey: string | null = null;
const drafts = new Map<string, EmotionPageDraft>();
let unloadGuard = false;
const protectCachedUnload = (event: BeforeUnloadEvent) => protectEmotionPageUnload(event);
function syncUnloadGuard() {
  if (typeof window === "undefined") return;
  if (drafts.size && !unloadGuard) { window.addEventListener("beforeunload", protectCachedUnload); unloadGuard = true; }
  if (!drafts.size && unloadGuard) { window.removeEventListener("beforeunload", protectCachedUnload); unloadGuard = false; }
}
export function activateEmotionDraftOwner(owner: EmotionDraftOwner | null) {
  const next = owner ? emotionOwnerKey(owner) : null;
  if (next !== ownerKey) drafts.clear();
  ownerKey = next;
  syncUnloadGuard();
}
export function stashEmotionPageDraft(owner: EmotionDraftOwner, loadedScope: EmotionScope, value: EmotionPageDraft): boolean {
  if (ownerKey !== emotionOwnerKey(owner) || emotionScopeKey(loadedScope) !== emotionScopeKey(value.scope)) return false;
  drafts.set(emotionScopeKey(value.scope), structuredClone(value));
  syncUnloadGuard();
  return true;
}
export function readEmotionPageDraft(owner: EmotionDraftOwner, scope: EmotionScope): EmotionPageDraft | null {
  if (ownerKey !== emotionOwnerKey(owner)) return null;
  const value = drafts.get(emotionScopeKey(scope));
  return value ? structuredClone(value) : null;
}
export function forgetEmotionPageDraft(owner: EmotionDraftOwner, scope: EmotionScope) {
  if (ownerKey === emotionOwnerKey(owner)) drafts.delete(emotionScopeKey(scope));
  syncUnloadGuard();
}
export function restoreEmotionPageDraft(fresh: EmotionContext, cached: EmotionPageDraft) {
  if (emotionScopeKey(fresh.scope) !== emotionScopeKey(cached.scope)) throw new Error("Emotion draft scope mismatch");
  const confirmed = !!fresh.record && !fresh.record.foreignOwner && fresh.record.id === cached.recordId
    && emotionDraftKey(emotionDraft(fresh.record.design)) === emotionDraftKey(cached.draft);
  const conflict = !confirmed && (fresh.record?.id !== cached.baselineRecord?.id || fresh.record?.revision !== cached.baselineRecord?.revision);
  return {
    // Preserve the exact old record for CAS, while using fresh manuscript data.
    context: confirmed ? fresh : { ...fresh, record: structuredClone(cached.baselineRecord) },
    draft: confirmed ? emotionDraft(fresh.record!.design) : structuredClone(cached.draft),
    baselineKey: confirmed ? emotionDraftKey(emotionDraft(fresh.record!.design)) : cached.baselineKey,
    recordId: cached.recordId,
    rebind: confirmed ? false : cached.rebind,
    selected: cached.selected.filter(id => cached.draft.beats.some(beat => beat.id === id)),
    custom: cached.custom,
    confirmed,
    conflict,
  };
}
export function protectEmotionPageUnload(event: BeforeUnloadEvent) {
  event.preventDefault();
  event.returnValue = "";
}
