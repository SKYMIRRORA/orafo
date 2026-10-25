import { describe, expect, it } from "vitest";
import type { Project, Shot } from "@/lib/studio";
import { snapshotFixture } from "./fixtures";
import { snapshotToProject } from "./mapping";
import { applyProjectEditProjection, mergeProjectEditDelta, PROJECT_EDIT_DRAFT_MAX_BYTES, ProjectEditDraftJournal, projectEditFingerprint, projectEditProjection, sameProjectEditProjection, type ProjectEditDraftScope, type ProjectEditDraftStorage } from "./project-edit-draft";

class MemoryStorage implements ProjectEditDraftStorage {
  readonly values = new Map<string, string>();
  get length() { return this.values.size; }
  key(index: number) { return [...this.values.keys()][index] ?? null; }
  getItem(key: string) { return this.values.get(key) ?? null; }
  setItem(key: string, value: string) { this.values.set(key, value); }
  removeItem(key: string) { this.values.delete(key); }
}
const fixture = () => snapshotToProject(snapshotFixture());
const scope = (): ProjectEditDraftScope => ({ workspaceId: "workspace", userId: "author", projectId: fixture().project.id, branchId: fixture().index.branchId });
const changed = (project: Project, title = "未保存的本机稿") => ({ ...project, title });

describe("safe project edit projection", () => {
  it("only retains explicit author-edit fields and strips approval, execution, media and conversation state", () => {
    const { project } = fixture();
    const unsafe = { ...project, references: [{ entityId: "e", takeId: "take", assetId: "asset", url: "private" }], runId: "run", approved: true, script: { ...project.script, image: "private", takeId: "take", scriptStudio: { mode: "general", section: "x", issues: [], pendingInstruction: "execute" }, generation: { requestId: "request" }, filmContinuity: { approved: true }, filmImageReviews: [{ decision: "approved" }] }, shots: project.shots.map(shot => ({ ...shot, video: "private", propReferenceBasis: "authority", generation: { requestId: "request" }, filmImageReviews: [{ decision: "approved" }] })) } as unknown as Project;
    const result = projectEditProjection(unsafe);
    expect(result.title).toBe(project.title);
    for (const name of ["references", "runId", "approved", "takeId", "image", "video", "scriptStudio", "generation", "filmContinuity", "filmImageReviews", "propReferenceBasis"]) expect(JSON.stringify(result)).not.toContain(`"${name}"`);
    expect(sameProjectEditProjection(result, unsafe)).toBe(true);
  });
  it("applies local text, ordering, addition and deletion while retaining fresh server media and authority fields", () => {
    const { project } = fixture();
    const fresh: Project = { ...project, cover: "fresh-cover", references: [{ entityId: "e", takeId: "t", assetId: "a", url: "fresh-ref" }], script: { ...project.script, image: "fresh-image", takeId: "fresh-take", generation: { model: "m", responseId: "r", requestId: "q", promptVersion: "1", createdAt: 1, inputTokens: 1, outputTokens: 1 } } };
    const projection = projectEditProjection(fresh);
    projection.script.prompt = "原稿编辑";
    projection.characters = [{ id: "new-character", title: "新增角色", prompt: "本机文字" }];
    projection.shots = [{ id: "new-shot", title: "新增镜头", prompt: "新镜头文字", duration: 5, movement: "固定镜头" }];
    const restored = applyProjectEditProjection(fresh, projection);
    expect(restored.script).toMatchObject({ prompt: "原稿编辑", image: "fresh-image", takeId: "fresh-take", generation: fresh.script.generation });
    expect(restored.cover).toBe("fresh-cover"); expect(restored.references).toEqual(fresh.references);
    expect(restored.characters).toEqual([{ id: "new-character", title: "新增角色", prompt: "本机文字", image: "" }]);
    expect(restored.shots).toEqual([{ id: "new-shot", title: "新增镜头", prompt: "新镜头文字", image: "", duration: 5, movement: "固定镜头" }]);
    expect(projectEditProjection(restored)).toEqual(projection);
    expect(fresh.script.prompt).toBe(project.script.prompt);
  });
  it("does not revive removed optional edit fields or trust extra fields supplied directly to apply", () => {
    const { project } = fixture();
    const fresh = { ...project, shots: [{ ...project.shots[0], notes: "旧备注", image: "fresh", takeId: "fresh-take", position: { x: 1, y: 2 } }] };
    const projection = projectEditProjection(fresh); delete projection.shots[0].notes; delete projection.shots[0].position;
    Object.assign(projection.shots[0], { takeId: "stale-take", image: "stale", approved: true });
    const restored = applyProjectEditProjection(fresh, projection);
    expect(restored.shots[0]).toMatchObject({ image: "fresh", takeId: "fresh-take" });
    expect(restored.shots[0]).not.toHaveProperty("notes"); expect(restored.shots[0]).not.toHaveProperty("position"); expect(restored.shots[0]).not.toHaveProperty("approved");
  });
  it("keeps layout text/geometry and preserves bindings exclusively from matching fresh elements", () => {
    const { project } = fixture();
    const shot: Shot = { id: "poster", title: "海报", prompt: "文案", duration: 5, movement: "固定镜头", image: "fresh", layout: { width: 100, height: 200, elements: [{ id: "logo", type: "image", x: 1, y: 2, width: 3, height: 4, assetId: "fresh-asset", url: "fresh-url", brandRef: { kitId: "k", revisionId: "r", revisionHash: "h", variantId: "v", sourceAssetId: "s", assetId: "fresh-asset", sha256: "hash" } }] } };
    const fresh = { ...project, shots: [shot] };
    const projection = projectEditProjection(fresh);
    expect(projection.shots[0].layout!.elements[0]).not.toHaveProperty("assetId");
    Object.assign(projection.shots[0].layout!.elements[0], { x: 50, assetId: "stale", url: "stale", brandRef: { approved: true } });
    projection.shots[0].layout!.elements.push(Object.assign({ id: "new", type: "image", x: 0, y: 0, width: 4, height: 4 }, { url: "untrusted" }));
    const restored = applyProjectEditProjection(fresh, projection);
    expect(restored.shots[0].layout!.elements[0]).toMatchObject({ x: 50, assetId: "fresh-asset", url: "fresh-url", brandRef: shot.layout!.elements[0].brandRef });
    expect(restored.shots[0].layout!.elements[1]).not.toHaveProperty("url");
  });
  it("fingerprints stable revision identities, including hidden/take/board/document/workbook identities", () => {
    const { index } = fixture();
    const reordered = { ...index, entities: Object.fromEntries(Object.entries(index.entities).reverse()), takes: Object.fromEntries(Object.entries(index.takes).reverse()) };
    expect(projectEditFingerprint(reordered)).toBe(projectEditFingerprint(index));
    const edits = [
      (next: typeof index) => { next.projectRevision++; },
      (next: typeof index) => { next.branchId += "-other"; },
      (next: typeof index) => { next.briefRevision++; },
      (next: typeof index) => { Object.values(next.entities)[0].revision++; },
      (next: typeof index) => { Object.values(next.entities)[0].boardItemRevision = 999; },
      (next: typeof index) => { next.hidden.other = { revision: 2, type: "note", title: "", content: "", properties: {} }; },
      (next: typeof index) => { next.takes.other = { revision: 1, entityId: "e", selected: true }; },
      (next: typeof index) => { next.relations.other = { id: "r", revision: 1 }; },
      (next: typeof index) => { next.workbook.design = { id: "w", revision: 1 }; },
      (next: typeof index) => { Object.values(next.entities)[0].structuredDocument = { id: "doc", revision: 1, text: "do not include", plainEditable: true, scenes: [], blocks: [{ id: "block", kind: "raw", text: "private", contentRevision: 1 }] }; },
    ];
    for (const edit of edits) { const next = structuredClone(index); edit(next); expect(projectEditFingerprint(next)).not.toBe(projectEditFingerprint(index)); }
    const next = structuredClone(index); Object.values(next.entities)[0].properties.secret = "private manuscript";
    expect(projectEditFingerprint(next)).toBe(projectEditFingerprint(index));
    expect(projectEditFingerprint(next)).not.toContain("private manuscript");
  });
});

describe("three-way project author edits", () => {
  it("applies a script-only edit without dropping the server title, changed cards or new/deleted nodes", () => {
    const { project } = fixture(), base = projectEditProjection(project), local = structuredClone(base);
    local.script.prompt = "本机只改正文";
    const server = { ...project, title: "服务器后来改的工程名", characters: [...project.characters.slice(1).map(card => ({ ...card, title: "服务器角色新名字" })), { id: "server-character", title: "服务器新角色", prompt: "新内容", image: "fresh-new-image", takeId: "fresh-new-take" }], shots: [...project.shots, { id: "server-shot", title: "服务器新镜头", prompt: "新镜头", image: "server-image", duration: 8, movement: "横移" }] };
    const merged = mergeProjectEditDelta(server, base, local);
    expect(merged.conflicts).toEqual([]); expect(merged.project.title).toBe(server.title); expect(merged.project.script.prompt).toBe("本机只改正文");
    expect(merged.project.characters).toEqual(server.characters); expect(merged.project.shots).toEqual(server.shots);
  });
  it("merges different fields on the same node and takes protected media only from the fresh server", () => {
    const { project } = fixture(), base = projectEditProjection(project), local = structuredClone(base), id = base.characters[0].id;
    local.characters[0].prompt = "本机描述"; Object.assign(local.characters[0], { image: "stale", takeId: "stale", approved: true });
    const server = { ...project, characters: project.characters.map(card => card.id === id ? { ...card, title: "服务器名字", image: "fresh", takeId: "fresh-take" } : card) };
    const merged = mergeProjectEditDelta(server, base, local), card = merged.project.characters.find(card => card.id === id)!;
    expect(merged.conflicts).toEqual([]); expect(card).toMatchObject({ title: "服务器名字", prompt: "本机描述", image: "fresh", takeId: "fresh-take" }); expect(card).not.toHaveProperty("approved");
  });
  it("lists same-field conflicts while presenting local text and retaining fresh authority", () => {
    const { project } = fixture(), base = projectEditProjection(project), local = structuredClone(base);
    local.title = "本机工程名"; local.script.prompt = "本机正文";
    const server = { ...project, title: "服务器工程名", script: { ...project.script, prompt: "服务器正文", image: "fresh", takeId: "fresh-take" } };
    const merged = mergeProjectEditDelta(server, base, local);
    expect(merged.conflicts).toEqual(["script.prompt", "title"]); expect(merged.project).toMatchObject({ title: "本机工程名", script: { prompt: "本机正文", image: "fresh", takeId: "fresh-take" } });
  });
  it("retains a replacement server script identity, title and Take when only the old manuscript was edited locally", () => {
    const { project } = fixture(), base = projectEditProjection(project), local = structuredClone(base); local.script.prompt = "本机只改的正文";
    const server = { ...project, script: { ...project.script, id: "fresh-script", title: "服务器新正文卡", prompt: "服务器新正文", image: "fresh-image", takeId: "fresh-take" } };
    const merged = mergeProjectEditDelta(server, base, local);
    expect(merged.conflicts).toEqual(["script.$identity", "script.prompt"]); expect(merged.project.script).toMatchObject({ id: "fresh-script", title: "服务器新正文卡", prompt: "本机只改的正文", image: "fresh-image", takeId: "fresh-take" });
  });
  it("reports local deletion versus remote modification without deleting a server-only new node", () => {
    const { project } = fixture(), base = projectEditProjection(project), local = structuredClone(base), removed = base.characters[0];
    local.characters = local.characters.filter(card => card.id !== removed.id);
    const server = { ...project, characters: [...project.characters.map(card => card.id === removed.id ? { ...card, prompt: "服务器已修改" } : card), { id: "fresh-added", title: "服务器新角色", prompt: "保留", image: "fresh" }] };
    const merged = mergeProjectEditDelta(server, base, local);
    expect(merged.conflicts).toContain(`characters/${removed.id}.$delete`); expect(merged.project.characters.some(card => card.id === removed.id)).toBe(false); expect(merged.project.characters.find(card => card.id === "fresh-added")?.image).toBe("fresh");
  });
  it("keeps a locally modified remotely-deleted node as an explicit conflict with no stale media", () => {
    const { project } = fixture(), base = projectEditProjection(project), local = structuredClone(base), removed = base.characters[0];
    local.characters[0].prompt = "本机需要保留的文字";
    const merged = mergeProjectEditDelta({ ...project, characters: project.characters.filter(card => card.id !== removed.id) }, base, local);
    expect(merged.conflicts).toContain(`characters/${removed.id}.$missing`); expect(merged.project.characters.find(card => card.id === removed.id)).toMatchObject({ prompt: "本机需要保留的文字", image: "" }); expect(merged.project.characters.find(card => card.id === removed.id)).not.toHaveProperty("takeId");
  });
  it("merges layout elements by id and retains new server elements, layouts and asset bindings", () => {
    const { project } = fixture();
    const original: Project = { ...project, shots: [{ ...project.shots[0], layout: { width: 100, height: 100, elements: [{ id: "text", type: "text", x: 1, y: 2, width: 30, height: 40, text: "原文", assetId: "old" }] }, layouts: { square: { width: 100, height: 100, elements: [] } } }] };
    const base = projectEditProjection(original), local = structuredClone(base); local.shots[0].layout!.elements[0].text = "本机文案";
    const server = structuredClone(original); server.shots[0].layout!.width = 200; server.shots[0].layout!.elements[0].assetId = "fresh-asset"; server.shots[0].layout!.elements.push({ id: "fresh-element", type: "text", x: 5, y: 6, width: 8, height: 9, text: "服务器新元素" }); server.shots[0].layouts!.portrait = { width: 90, height: 160, elements: [] };
    const merged = mergeProjectEditDelta(server, base, local);
    expect(merged.conflicts).toEqual([]); expect(merged.project.shots[0].layout).toMatchObject({ width: 200, elements: [{ id: "text", text: "本机文案", assetId: "fresh-asset" }, { id: "fresh-element", text: "服务器新元素" }] }); expect(merged.project.shots[0].layouts!.portrait).toEqual(server.shots[0].layouts!.portrait);
  });
  it("merges reference-id memberships and local ordering without dropping new server members", () => {
    const { project } = fixture(), base = projectEditProjection(project), local = structuredClone(base);
    base.shots[0].characters = ["existing"]; local.shots[0].characters = ["existing", "local-added"];
    const server = applyProjectEditProjection(project, base); server.shots[0].characters = ["existing", "server-added"];
    const merged = mergeProjectEditDelta(server, base, local);
    expect(merged.conflicts).toEqual([]); expect(new Set(merged.project.shots[0].characters)).toEqual(new Set(["existing", "local-added", "server-added"]));
    const localOrder = structuredClone(base); [localOrder.shots[0], localOrder.shots[1]] = [localOrder.shots[1], localOrder.shots[0]];
    const withNew = { ...server, shots: [server.shots[0], { id: "remote-between", title: "新", prompt: "", image: "fresh", duration: 5, movement: "固定" }, ...server.shots.slice(1)] };
    const reordered = mergeProjectEditDelta(withNew, base, localOrder);
    expect(reordered.project.shots.map(shot => shot.id)).toEqual([base.shots[1].id, "remote-between", base.shots[0].id, ...base.shots.slice(2).map(shot => shot.id)]);
  });
  it("can reverse only the old author delta while retaining unrelated fresh fields and nodes", () => {
    const { project } = fixture(), base = projectEditProjection(project), local = structuredClone(base); local.script.prompt = "原作者改动"; local.characters.push({ id: "local-new", title: "本机新增", prompt: "本机文字" });
    const server = { ...project, title: "后来服务器标题", characters: [...project.characters, { id: "server-new", title: "后来服务器新增", prompt: "不能丢", image: "fresh" }] };
    const composed = mergeProjectEditDelta(server, base, local).project;
    const reversed = mergeProjectEditDelta(composed, local, base);
    expect(reversed.conflicts).toEqual([]); expect(reversed.project.title).toBe(server.title); expect(reversed.project.script.prompt).toBe(project.script.prompt); expect(reversed.project.characters.some(card => card.id === "local-new")).toBe(false); expect(reversed.project.characters.find(card => card.id === "server-new")).toEqual(server.characters.at(-1));
  });
  it("distinguishes explicit null edits from absent optional fields", () => {
    const { project } = fixture(), base = projectEditProjection(project), local = structuredClone(base); delete base.shots[0].dialogueSpeakerId; delete local.shots[0].dialogueSpeakerId; local.shots[0].dialogueSpeakerId = null;
    const server = structuredClone(project); server.shots[0].dialogueSpeakerId = "server-speaker";
    const merged = mergeProjectEditDelta(server, base, local);
    expect(merged.conflicts).toContain(`shots/${base.shots[0].id}.dialogueSpeakerId`); expect(merged.project.shots[0].dialogueSpeakerId).toBeNull();
  });
});

describe("project edit draft durable journal", () => {
  it("isolates all four scope identities and keeps parallel documents' slots", () => {
    const storage = new MemoryStorage(), base = fixture().project;
    const a = new ProjectEditDraftJournal(scope(), storage, "page-a", () => 100);
    const b = new ProjectEditDraftJournal(scope(), storage, "page-b", () => 200);
    const first = a.write(base, "server-v1", changed(base, "A")); const second = b.write(base, "server-v1", changed(base, "B"));
    expect(first.error).toBeNull(); expect(second.error).toBeNull(); expect(storage.length).toBe(2);
    expect(a.read()).toMatchObject({ entry: { writerId: "page-b", draft: { title: "B" } }, alternatives: 1, error: null });
    for (const field of ["workspaceId", "userId", "projectId", "branchId"] as const) expect(new ProjectEditDraftJournal({ ...scope(), [field]: "other" }, storage, "reader").read()).toEqual({ entry: null, alternatives: 0, choices: [], error: null });
    a.write(base, "server-v1", changed(base, "A2")); expect(storage.length).toBe(2); expect(b.read().alternatives).toBe(1);
  });
  it("restores a former document's entry and ACKs only its exact immutable revision", () => {
    const storage = new MemoryStorage(), base = fixture().project;
    const old = new ProjectEditDraftJournal(scope(), storage, "old", () => 100);
    const original = old.write(base, "v1", changed(base, "first")).entry!;
    const reopened = new ProjectEditDraftJournal(scope(), storage, "reopened", () => 200);
    const later = reopened.write(base, "v1", changed(base, "later")).entry!;
    expect(reopened.acknowledge(original.revision)).toBe(true);
    expect(reopened.read().entry?.revision).toBe(later.revision);
    expect(reopened.acknowledge(original.revision)).toBe(false);
    const newest = reopened.write(base, "v1", changed(base, "newest")).entry!;
    expect(reopened.acknowledge(later.revision)).toBe(false);
    expect(reopened.read().entry?.revision).toBe(newest.revision);
  });
  it("does not clear or overwrite another page's alternative on an exact ACK", () => {
    const storage = new MemoryStorage(), base = fixture().project;
    const a = new ProjectEditDraftJournal(scope(), storage, "a", () => 100), b = new ProjectEditDraftJournal(scope(), storage, "b", () => 200);
    const original = a.write(base, "v1", changed(base, "A")).entry!; const other = b.write(base, "v1", changed(base, "B")).entry!;
    expect(a.acknowledge(other.revision)).toBe(true); expect(a.read().entry?.revision).toBe(original.revision);
  });
  it("retains damaged slots, reports the issue and still chooses the newest valid record", () => {
    const storage = new MemoryStorage(), base = fixture().project;
    const a = new ProjectEditDraftJournal(scope(), storage, "a", () => 100), b = new ProjectEditDraftJournal(scope(), storage, "b", () => 200);
    a.write(base, "v1", changed(base, "valid")); b.write(base, "v1", changed(base, "corrupt"));
    const corruptKey = [...storage.values.keys()].find(key => JSON.parse(storage.values.get(key)!).writerId === "b")!; storage.setItem(corruptKey, "{");
    expect(a.read()).toMatchObject({ entry: { draft: { title: "valid" } }, alternatives: 0, error: expect.stringContaining("格式无效") });
    expect(a.acknowledge("unknown")).toBe(false); expect(storage.getItem(corruptKey)).toBe("{");
  });
  it("sanitizes unknown stored fields but refuses malformed allowed fields or mismatched scope/version", () => {
    const storage = new MemoryStorage(), base = fixture().project, journal = new ProjectEditDraftJournal(scope(), storage, "a", () => 100);
    journal.write(base, "v1", changed(base)); const key = storage.key(0)!, value = JSON.parse(storage.getItem(key)!);
    value.draft.script.takeId = "stale"; value.draft.script.generation = { approval: true }; value.approval = true;
    storage.setItem(key, JSON.stringify(value)); expect(journal.read().entry?.draft.script).not.toHaveProperty("takeId"); expect(journal.read().entry).not.toHaveProperty("approval");
    for (const mutate of [(v: typeof value) => { v.version = 2; }, (v: typeof value) => { v.scope.userId = "foreign"; }, (v: typeof value) => { v.draft.script.position = { x: "bad", y: 1 }; }, (v: typeof value) => { v.draft.characters = [v.draft.script]; }]) {
      const damaged = structuredClone(value); mutate(damaged); storage.setItem(key, JSON.stringify(damaged)); expect(journal.read()).toMatchObject({ entry: null, error: expect.any(String) });
    }
  });
  it("enforces the aggregate 2 MiB UTF-8 limit without deleting a prior copy or writing the oversized draft", () => {
    const storage = new MemoryStorage(), base = fixture().project, a = new ProjectEditDraftJournal(scope(), storage, "a", () => 100), b = new ProjectEditDraftJournal(scope(), storage, "b", () => 200);
    const original = a.write(base, "v1", changed(base)).entry!; const before = new Map(storage.values);
    expect(b.write(base, "v1", { ...base, prompt: "中".repeat(Math.ceil(PROJECT_EDIT_DRAFT_MAX_BYTES / 3)) })).toMatchObject({ entry: null, error: expect.stringContaining("2 MiB") });
    expect(storage.values).toEqual(before); expect(a.read().entry?.revision).toBe(original.revision);
  });
  it("counts other documents' records toward the scope quota rather than evicting their alternatives", () => {
    const storage = new MemoryStorage(), base = fixture().project, a = new ProjectEditDraftJournal(scope(), storage, "a", () => 100), b = new ProjectEditDraftJournal(scope(), storage, "b", () => 200);
    const largeBase = { ...base, prompt: "a".repeat(600000) };
    const first = a.write(largeBase, "v1", changed(largeBase)); expect(first.error).toBeNull();
    const before = new Map(storage.values);
    expect(b.write(base, "v1", { ...base, prompt: "b".repeat(1100000) })).toMatchObject({ entry: null, error: expect.stringContaining("2 MiB") });
    expect(storage.values).toEqual(before); expect(b.read().entry?.revision).toBe(first.entry?.revision);
  });
  it("keeps the last durable record on browser quota/readback failures and exposes failure to the caller", () => {
    const storage = new MemoryStorage(), base = fixture().project, journal = new ProjectEditDraftJournal(scope(), storage, "a", () => 100);
    const old = journal.write(base, "v1", changed(base)).entry!;
    storage.setItem = () => { throw new Error("QuotaExceededError"); };
    expect(journal.write(base, "v1", changed(base, "not durable"))).toMatchObject({ entry: null, error: expect.stringContaining("未能写入") });
    expect(journal.read().entry?.revision).toBe(old.revision);
    const broken: ProjectEditDraftStorage = { length: 0, key: () => null, getItem: () => null, setItem: () => {}, removeItem: () => {} };
    expect(new ProjectEditDraftJournal(scope(), broken, "x").write(base, "v1", changed(base))).toMatchObject({ entry: null, error: expect.stringContaining("回读未确认") });
  });
  it("refuses nonfinite/mismatched project input before storage mutation", () => {
    const storage = new MemoryStorage(), base = fixture().project, journal = new ProjectEditDraftJournal(scope(), storage, "a");
    expect(journal.write(base, "v1", { ...base, id: "other" }).entry).toBeNull();
    const bad = structuredClone(base); bad.script.position = { x: Number.NaN, y: 0 };
    expect(journal.write(base, "v1", bad).entry).toBeNull(); expect(storage.length).toBe(0);
  });
  it("exposes scoped exact choices and keeps a checkpoint after the active slot changes in the same millisecond", () => {
    const storage = new MemoryStorage(), base = fixture().project, current = new ProjectEditDraftJournal(scope(), storage, "current", () => 1), other = new ProjectEditDraftJournal(scope(), storage, "other", () => 1);
    current.write(base, "v1", changed(base, "本窗口初稿")); const selected = other.write(base, "v1", changed(base, "待选另一稿")).entry!;
    const backup = current.checkpoint(base, "v1", changed(base, "切换前RAM最后输入")).entry!;
    const active = current.write(base, selected.baseRevision, applyProjectEditProjection(base, selected.draft)).entry!;
    expect(active.updatedAt).toBeGreaterThan(backup.updatedAt); expect(backup.writerId).not.toBe(active.writerId);
    expect(current.read().entry?.revision).toBe(active.revision); expect(current.read().choices.map(entry => entry.revision)).toContain(backup.revision);
    expect(current.readRevision(backup.revision).entry?.draft.title).toBe("切换前RAM最后输入");
    expect(new ProjectEditDraftJournal({ ...scope(), userId: "foreign" }, storage, "reader").readRevision(backup.revision).entry).toBeNull();
    expect(current.acknowledge(selected.revision)).toBe(true); expect(current.readRevision(backup.revision).entry).not.toBeNull(); expect(current.readRevision(active.revision).entry).not.toBeNull();
  });
  it("does not change a durable choice when an independent checkpoint cannot be stored", () => {
    const storage = new MemoryStorage(), base = fixture().project, current = new ProjectEditDraftJournal(scope(), storage, "current", () => 1);
    const original = current.write(base, "v1", changed(base)).entry!; const before = new Map(storage.values); storage.setItem = () => { throw new Error("quota"); };
    expect(current.checkpoint(base, "v1", changed(base, "RAM最新"))).toMatchObject({ entry: null, error: expect.any(String) });
    expect(storage.values).toEqual(before); expect(current.read().entry?.revision).toBe(original.revision);
  });
});
