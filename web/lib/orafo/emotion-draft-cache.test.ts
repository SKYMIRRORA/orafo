import { afterEach, describe, expect, it, vi } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { emotionContextFromSnapshot, emotionDraftKey, emptyEmotionDraft, EMOTION_DESIGN_FORMAT, emotionSourceNeedsRefresh, type EmotionRecord } from "./emotion-design";
import { activateEmotionDraftOwner, emotionDurableDraft, forgetEmotionPageDraft, parseEmotionPageDraft, protectEmotionPageUnload, readEmotionPageDraft, restoreEmotionPageDraft, stashEmotionPageDraft, type EmotionPageDraft } from "./emotion-draft-cache";
import { LocalEditorDraftStore } from "./editor-draft";

const owner = { userId: ids.char1, workspaceId: ids.char2 };
const scope = { projectId: ids.project, branchId: ids.branch, entityId: ids.story };
async function fixture() {
  const fresh = await emotionContextFromSnapshot(scope, snapshotFixture());
  const initial = emptyEmotionDraft(fresh), draft = structuredClone(initial); draft.intent.audience = "未保存的原受众";
  const value: EmotionPageDraft = { scope, draft, recordId: ids.note, baselineRecord: null, baselineKey: emotionDraftKey(initial), rebind: false, selected: [], custom: "尚未加入的感受" };
  return { fresh, value };
}
function record(value: EmotionPageDraft, revision = 1): EmotionRecord { return { id: ids.note, revision, foreignOwner: false, design: { format: EMOTION_DESIGN_FORMAT, schemaVersion: 1, ownerProjectId: scope.projectId, ownerBranchId: scope.branchId, ownerEntityId: scope.entityId, ...structuredClone(value.draft) } }; }
afterEach(() => { activateEmotionDraftOwner(null); vi.unstubAllGlobals(); });

describe("page-lifetime emotion drafts", () => {
  it("recovers durable editor fields with the old CAS baseline, without review or checked controls", async () => {
    const { fresh, value } = await fixture(); value.baselineRecord = record(value, 3); value.selected = [ids.note]; value.rebind = true; value.blockIndex = 2;
    value.baselineRecord.design.review = { method: "deterministic", noteRevision: 3, source: fresh.source, designDigest: "a".repeat(64), beatIds: [ids.note], findings: [] };
    const rows = new Map<string, string>(), storage = { getItem: (key: string) => rows.get(key) ?? null, setItem: (key: string, text: string) => { rows.set(key, text); }, key: (index: number) => [...rows.keys()][index] ?? null, get length() { return rows.size; } };
    const scopeKey = [owner.workspaceId, owner.userId, scope.projectId, scope.branchId, scope.entityId, "emotion"];
    new LocalEditorDraftStore(scopeKey, parseEmotionPageDraft, storage, "11111111-1111-4111-8111-111111111111").setValue(emotionDurableDraft(value));
    const restored = new LocalEditorDraftStore(scopeKey, parseEmotionPageDraft, storage, "22222222-2222-4222-8222-222222222222").getSnapshot().value!;
    expect(restored).toMatchObject({ custom: value.custom, rebind: false, selected: [], blockIndex: 2 });
    expect(restored.baselineRecord?.revision).toBe(3); expect(restored.baselineRecord?.design.review).toBeUndefined();
    fresh.record = record(value, 4); fresh.record.design.intent.audience = "新版";
    expect(restoreEmotionPageDraft(fresh, restored)).toMatchObject({ conflict: true, context: { record: { revision: 3 } } });
    expect(new LocalEditorDraftStore(["other", ...scopeKey], parseEmotionPageDraft, storage, "33333333-3333-4333-8333-333333333333").getSnapshot().value).toBeNull();
  });
  it("never stashes an old loaded form under new project props", async () => {
    const { value } = await fixture(); activateEmotionDraftOwner(owner);
    const nextScope = { ...scope, projectId: ids.char1 };
    expect(stashEmotionPageDraft(owner, nextScope, value)).toBe(false);
    expect(readEmotionPageDraft(owner, scope)).toBeNull(); expect(readEmotionPageDraft(owner, nextScope)).toBeNull();
  });
  it("isolates user, workspace, project, branch and entity, clearing prior-owner RAM", async () => {
    const { value } = await fixture(); activateEmotionDraftOwner(owner); stashEmotionPageDraft(owner, scope, value);
    for (const key of ["projectId", "branchId", "entityId"] as const) expect(readEmotionPageDraft(owner, { ...scope, [key]: ids.char1 })).toBeNull();
    expect(readEmotionPageDraft({ ...owner, userId: ids.hidden }, scope)).toBeNull();
    expect(readEmotionPageDraft({ ...owner, workspaceId: ids.hidden }, scope)).toBeNull();
    activateEmotionDraftOwner({ ...owner, userId: ids.hidden }); activateEmotionDraftOwner(owner);
    expect(readEmotionPageDraft(owner, scope)).toBeNull();
  });
  it("keeps detached drafts, custom text, original record identity and selection", async () => {
    const { value } = await fixture(); activateEmotionDraftOwner(owner); stashEmotionPageDraft(owner, scope, value);
    value.draft.intent.audience = "后来的对象修改";
    const copy = readEmotionPageDraft(owner, scope)!; expect(copy.draft.intent.audience).toBe("未保存的原受众"); expect(copy.custom).toBe("尚未加入的感受"); expect(copy.recordId).toBe(ids.note);
    copy.custom = "修改读取副本"; expect(readEmotionPageDraft(owner, scope)?.custom).toBe("尚未加入的感受");
    forgetEmotionPageDraft(owner, scope); expect(readEmotionPageDraft(owner, scope)).toBeNull();
  });
  it("restores fresh manuscript data without advancing a conflicting CAS baseline", async () => {
    const { fresh, value } = await fixture(); value.baselineRecord = record(value, 3);
    const serverRecord = record(value, 4); serverRecord.design.intent.audience = "服务端新版";
    fresh.record = serverRecord; fresh.targetRevision = 9; fresh.source = { ...fresh.source, revision: 9 }; fresh.text = "新原稿";
    const restored = restoreEmotionPageDraft(fresh, value);
    expect(restored.conflict).toBe(true); expect(restored.context.record?.revision).toBe(3); expect(restored.context.targetRevision).toBe(9); expect(restored.context.text).toBe("新原稿");
    expect(restored.draft.intent.audience).toBe("未保存的原受众"); expect(emotionSourceNeedsRefresh(restored.context, restored.draft.source)).toBe(true);
    expect(restoreEmotionPageDraft(fresh, value).context.record?.revision).toBe(3);
  });
  it("confirms an unknown save only by the same actual note and full design, preserving RAM-only custom text", async () => {
    const { fresh, value } = await fixture(); fresh.record = record(value, 7);
    const restored = restoreEmotionPageDraft(fresh, value);
    expect(restored.confirmed).toBe(true); expect(restored.context.record?.revision).toBe(7); expect(restored.baselineKey).toBe(emotionDraftKey(value.draft)); expect(restored.custom).toBe("尚未加入的感受");
    fresh.record.id = ids.hidden; expect(restoreEmotionPageDraft(fresh, value).confirmed).toBe(false);
    expect(() => restoreEmotionPageDraft({ ...fresh, scope: { ...scope, branchId: ids.hidden } }, value)).toThrow(/scope/);
  });
  it("keeps a global unload guard after leaving the editor until saved or explicitly discarded", async () => {
    const listeners = new Map<string, EventListener>(), target = { addEventListener: vi.fn((name: string, listener: EventListener) => listeners.set(name, listener)), removeEventListener: vi.fn((name: string) => listeners.delete(name)) };
    vi.stubGlobal("window", target);
    const { value } = await fixture(); activateEmotionDraftOwner(owner);
    expect(listeners.has("beforeunload")).toBe(false);
    stashEmotionPageDraft(owner, scope, value); expect(listeners.has("beforeunload")).toBe(true);
    const event = { preventDefault: vi.fn(), returnValue: "untouched" }; listeners.get("beforeunload")!(event as unknown as Event);
    expect(event.preventDefault).toHaveBeenCalledOnce(); expect(event.returnValue).toBe("");
    forgetEmotionPageDraft(owner, scope); expect(listeners.has("beforeunload")).toBe(false);
    stashEmotionPageDraft(owner, scope, value); activateEmotionDraftOwner({ ...owner, workspaceId: ids.hidden }); expect(listeners.has("beforeunload")).toBe(false);
  });
  it("does not let the editor removing its own unload listener remove the cached-draft listener", async () => {
    const listeners = new Set<EventListener>();
    vi.stubGlobal("window", { addEventListener: (_name: string, listener: EventListener) => listeners.add(listener), removeEventListener: (_name: string, listener: EventListener) => listeners.delete(listener) });
    const { value } = await fixture(); activateEmotionDraftOwner(owner);
    window.addEventListener("beforeunload", protectEmotionPageUnload); stashEmotionPageDraft(owner, scope, value);
    expect(listeners.size).toBe(2); window.removeEventListener("beforeunload", protectEmotionPageUnload);
    expect(listeners.size).toBe(1); forgetEmotionPageDraft(owner, scope); expect(listeners.size).toBe(0);
  });
});
