import { beforeEach, describe, expect, it, vi } from "vitest";
import { boardId, ids, snapshotFixture } from "./fixtures";
import { api, OrafoApiError } from "./http";
import type { Project } from "@/lib/studio";
import { prepareCreationVersionSave, saveCreationVersion } from "./creation-process";
import { CreationVersionSaveEntry } from "./creation-version-save-entry";
import { ProjectArchiveImportEntry } from "./project-archive-import-entry";
import { duplicateProjectRemote, getSnapshot, listProjectRows, sendCommand, uploadAsset } from "./projects";
import type { Session, Snapshot } from "./types";
import { isCanvasStart } from "@/lib/orafo/canvas-start";
import { readScriptContent } from "@/lib/orafo/script-content";
import { snapshotToProject } from "./mapping";
import { planCommands } from "./diff";
import { canvasAssistantFingerprint } from "./canvas-assistant";
import { withWorkspaceSession, workspaceContext } from "./workspace-sessions";
import { ProjectEditDraftJournal } from "./project-edit-draft";

const calls: { type: string; payload: Record<string, unknown> }[] = [];
const uploaded = "66666666-6666-4666-8666-6666666666aa";
let remote: () => Snapshot = snapshotFixture;

vi.mock("./projects", () => ({
  createProjectRow: vi.fn(async () => snapshotFixture().project),
  getSnapshot: vi.fn(async () => {
    calls.push({ type: "snapshot", payload: {} });
    return remote();
  }),
  listProjectRows: vi.fn(async () => []),
  duplicateProjectRemote: vi.fn(),
  sendCommand: vi.fn(async (_session: Session, index: { projectRevision: number }, command: { type: string; payload: Record<string, unknown> }) => {
    calls.push({ type: command.type, payload: command.payload });
    if (command.type === "brief.revise") throw new OrafoApiError(400, { code: "invalid_argument", message: "画幅不正确" });
    return { commandId: "c", projectRevision: index.projectRevision + 1, revisions: command.type === "entity.create" ? { [String(command.payload.id)]: 1 } : {} };
  }),
  uploadAsset: vi.fn(async (_projectId: string, input: { branchId: string; entityId?: string; name: string }) => {
    calls.push({ type: "upload", payload: { branchId: input.branchId, entityId: input.entityId, name: input.name } });
    const take = { id: uploaded, entityId: input.entityId ?? "", assetId: ids.assetUpload, selected: false, revision: 1, createdAt: "2026-10-14T08:00:00Z" };
    return { asset: { id: ids.assetUpload, mimeType: "image/png" }, take, entityId: take.entityId };
  }),
}));

const session: Session = { role: "owner", user: { id: "u", name: "测试", role: "owner" }, workspace: { id: "w", name: "工作室", role: "owner" }, csrfToken: "t" };
const image = () => new File([new Uint8Array(8)], "画面.png", { type: "image/png" });
const bare = (): Snapshot => ({ ...snapshotFixture(), entities: [], boardItems: [], relations: [], takes: [], clips: [] });

async function loaded(options: { onSnapshot?: (projectId: string, snapshot: Snapshot) => void; onRemote?: (project: Project) => void } = {}) {
  const { createStore } = await import("./store");
  const store = createStore({ session, onRemote: () => undefined, onError: () => undefined, ...options });
  const project = await store.load(ids.project);
  calls.length = 0;
  return { store, project };
}

function writableRemote() {
  const database = snapshotFixture();
  remote = () => structuredClone(database);
  const ack: typeof sendCommand = async (_session, _index, command) => {
    calls.push({ type: command.type, payload: command.payload });
    if (command.type !== "entity.update") throw new Error("Unexpected command in save regression");
    const entity = database.entities.find(item => item.id === command.payload.id);
    if (!entity) throw new Error("Missing entity in save regression");
    if (typeof command.payload.title === "string") entity.title = command.payload.title;
    if (Object.hasOwn(command.payload, "content")) entity.content = command.payload.content;
    if (command.payload.properties) entity.properties = command.payload.properties as Record<string, unknown>;
    entity.revision += 1;
    database.project.revision += 1;
    return { commandId: `save-${calls.length}`, projectRevision: database.project.revision, revisions: { [entity.id]: entity.revision } };
  };
  return { database, ack };
}

describe("createStore", () => {
  it("exposes only scoped alternate revisions and selects them without a business command", async () => {
    vi.useFakeTimers();
    const rows = new Map<string, string>(), storage = { get length() { return rows.size; }, key: (i: number) => [...rows.keys()][i] ?? null,
      getItem: (key: string) => rows.get(key) ?? null, setItem: (key: string, value: string) => { rows.set(key, value); }, removeItem: (key: string) => { rows.delete(key); } };
    vi.stubGlobal("localStorage", storage);
    const base = snapshotToProject(snapshotFixture()).project, scope = { workspaceId: session.workspace.id, userId: session.user.id, projectId: ids.project, branchId: ids.branch };
    const rename = (name: string) => ({ ...base, characters: base.characters.map(card => card.id === ids.char2 ? { ...card, title: name } : card) });
    const a = new ProjectEditDraftJournal(scope, storage, "A", () => 10).write(base, "old", rename("本机A"));
    new ProjectEditDraftJournal(scope, storage, "B", () => 20).write(base, "old", rename("本机B"));
    const other = new ProjectEditDraftJournal({ ...scope, userId: "other-user" }, storage, "other").write(base, "old", rename("其他用户"));
    let current: Awaited<ReturnType<typeof loaded>> | undefined;
    try {
      current = await loaded({ onRemote: vi.fn() }); expect(current.store.editRecovery(ids.project)?.choices).toHaveLength(2);
      await expect(current.store.selectRecoveredDraft(ids.project, other.entry!.revision)).rejects.toThrow("不可读取");
      const selected = await current.store.selectRecoveredDraft(ids.project, a.entry!.revision);
      expect(selected.characters.find(card => card.id === ids.char2)?.title).toBe("本机A");
      expect(calls.filter(call => call.type !== "snapshot")).toEqual([]);
    } finally { current?.store.dispose(); vi.unstubAllGlobals(); vi.useRealTimers(); }
  });
  it("exposes a scoped durable recovery with explicit save and read-only server/local views", async () => {
    vi.useFakeTimers();
    const rows = new Map<string, string>();
    vi.stubGlobal("localStorage", { get length() { return rows.size; }, key: (i: number) => [...rows.keys()][i] ?? null,
      getItem: (key: string) => rows.get(key) ?? null, setItem: (key: string, value: string) => rows.set(key, value), removeItem: (key: string) => rows.delete(key) });
    const { database, ack } = writableRemote();
    let first: Awaited<ReturnType<typeof loaded>> | undefined, reopened: Awaited<ReturnType<typeof loaded>> | undefined;
    try {
      first = await loaded();
      first.store.update({ ...first.project, characters: first.project.characters.map(card => card.id === ids.char2 ? { ...card, title: "持久恢复原稿" } : card) }); first.store.dispose();
      const onRemote = vi.fn(); reopened = await loaded({ onRemote });
      expect(reopened.project.characters.find(card => card.id === ids.char2)?.title).toBe("持久恢复原稿");
      expect(reopened.store.editRecovery(ids.project)?.kind).toBe("recovered");
      await expect(reopened.store.save(ids.project)).rejects.toThrow("明确选择保存恢复稿");
      await reopened.store.flushAll(); reopened.store.resumeAll(); reopened.store.flushNow();
      expect(calls).toEqual([]);
      const server = await reopened.store.viewServerVersion(ids.project);
      expect(server.characters.find(card => card.id === ids.char2)?.title).not.toBe("持久恢复原稿");
      expect(reopened.store.viewRecoveredEdits(ids.project).characters.find(card => card.id === ids.char2)?.title).toBe("持久恢复原稿");
      vi.mocked(sendCommand).mockImplementationOnce(ack);
      await reopened.store.saveRecoveredEdits(ids.project);
      expect(reopened.store.editRecovery(ids.project)).toBeNull();
      expect(database.entities.find(card => card.id === ids.char2)?.title).toBe("持久恢复原稿"); expect(onRemote).toHaveBeenCalled();
      const { createStore } = await import("./store");
      const other = createStore({ session: { ...session, user: { ...session.user, id: "another-user" } }, onRemote: vi.fn(), onError: vi.fn() });
      try { await other.load(ids.project); expect(other.editRecovery(ids.project)).toBeNull(); } finally { other.dispose(); }
    } finally { first?.store.dispose(); reopened?.store.dispose(); vi.unstubAllGlobals(); vi.useRealTimers(); }
  });

  it("lists only projects with queued, refused or in-flight edits for a lossless logout", async () => {
    const { store, project } = await loaded();
    expect(store.pendingProjectIds()).toEqual([]); expect(calls).toEqual([]);
    let release!: (value: Awaited<ReturnType<typeof sendCommand>>) => void;
    vi.mocked(sendCommand).mockImplementationOnce(() => new Promise(resolve => { release = resolve; }));
    try {
      store.update({ ...project, characters: project.characters.map(card => card.id === ids.char2 ? { ...card, title: "退出前尚未保存" } : card) });
      expect(store.pendingProjectIds()).toEqual([ids.project]); const writing = store.flushAll();
      expect(store.pendingProjectIds()).toEqual([ids.project]);
      release({ commandId: "logout-save", projectRevision: 3, revisions: { [ids.char2]: 3 } }); await writing;
      expect(store.pendingProjectIds()).toEqual([]);
      vi.mocked(sendCommand).mockRejectedValueOnce(new OrafoApiError(403, { code: "refused", message: "拒绝" }));
      store.update({ ...project, characters: project.characters.map(card => card.id === ids.char2 ? { ...card, title: "失败仍在队列" } : card) }); await store.flushAll();
      expect(store.pendingProjectIds()).toEqual([ids.project]);
    } finally { store.dispose(); }
  });
  it("keeps a newly loaded draft when all-loaded list rows arrive after the edit", async () => {
    vi.useFakeTimers();
    const { createStore } = await import("./store"), { ProjectSync } = await import("./sync");
    const source = snapshotFixture(); source.project.id = "11111111-1111-4111-8111-111111111112";
    remote = () => structuredClone(source);
    let resolveRows!: (rows: Awaited<ReturnType<typeof listProjectRows>>) => void;
    vi.mocked(listProjectRows).mockReturnValueOnce(new Promise(resolve => { resolveRows = resolve; }));
    const store = createStore({ session, onRemote: () => undefined, onError: () => undefined });
    const syncDisposed = vi.spyOn(ProjectSync.prototype, "dispose");
    try {
      const listing = store.list("active", "all");
      const project = await store.load(source.project.id), production = store.production(source.project.id);
      const productionDisposed = vi.spyOn(production, "dispose");
      const edited = { ...project, title: "列表等待期间输入的名称", script: { ...project.script, prompt: "列表等待期间尚未保存的正文" } };
      store.update(edited);
      resolveRows([source.project]);
      expect(await listing).toMatchObject([{ id: project.id, title: edited.title, script: { prompt: edited.script.prompt } }]);
      expect(store.production(project.id)).toBe(production);
      expect(syncDisposed).not.toHaveBeenCalled(); expect(productionDisposed).not.toHaveBeenCalled();
      expect(calls.map(call => call.type)).toEqual(["snapshot"]);
      // The pending sync remains live for typing after the list has returned.
      store.update({ ...edited, title: "刷新后继续输入" });
      vi.mocked(listProjectRows).mockResolvedValueOnce([source.project]);
      expect(await store.list("active", "all")).toMatchObject([{ title: "刷新后继续输入", script: { prompt: edited.script.prompt } }]);
      expect(calls.map(call => call.type)).toEqual(["snapshot"]);
    } finally { vi.restoreAllMocks(); store.dispose(); vi.useRealTimers(); }
  });

  it("keeps a concurrent load and its pending draft when an older list snapshot finally returns", async () => {
    vi.useFakeTimers();
    const { createStore } = await import("./store"), { ProjectSync } = await import("./sync");
    const stale = snapshotFixture(), current = snapshotFixture(); current.project.revision = 10;
    remote = () => structuredClone(current);
    let resolveSnapshot!: (value: Snapshot) => void, started!: () => void;
    const readStarted = new Promise<void>(resolve => { started = resolve; });
    const snapshotRead = new Promise<Snapshot>(resolve => { resolveSnapshot = resolve; });
    vi.mocked(listProjectRows).mockResolvedValueOnce([stale.project]);
    vi.mocked(getSnapshot).mockImplementationOnce(() => { calls.push({ type: "snapshot", payload: {} }); started(); return snapshotRead; });
    const store = createStore({ session, onRemote: () => undefined, onError: () => undefined });
    const syncDisposed = vi.spyOn(ProjectSync.prototype, "dispose");
    try {
      const listing = store.list("active", "all");
      await readStarted;
      const project = await store.load(ids.project), production = store.production(ids.project);
      const productionDisposed = vi.spyOn(production, "dispose");
      const edited = { ...project, title: "并发打开后输入的名称", script: { ...project.script, prompt: "在旧列表快照在途时输入的正文" } };
      store.update(edited);
      resolveSnapshot(stale);
      expect(await listing).toMatchObject([{ title: edited.title, script: { prompt: edited.script.prompt } }]);
      expect(store.snapshot(ids.project)?.project.revision).toBe(10);
      expect(store.production(ids.project)).toBe(production);
      expect(syncDisposed).not.toHaveBeenCalled(); expect(productionDisposed).not.toHaveBeenCalled();
      expect(calls.map(call => call.type)).toEqual(["snapshot", "snapshot"]);
      vi.mocked(listProjectRows).mockResolvedValueOnce([current.project]);
      expect(await store.list("active", "all")).toMatchObject([{ title: edited.title, script: { prompt: edited.script.prompt } }]);
      expect(calls.map(call => call.type)).toEqual(["snapshot", "snapshot"]);
    } finally { vi.restoreAllMocks(); store.dispose(); vi.useRealTimers(); }
  });

  it("reads a timeline without flushing edits or resurrecting a deleted clip", async () => {
    const source = snapshotFixture();
    source.tracks = [{ id: "picture", kind: "video", revision: 3, locked: true }];
    source.clips = [];
    remote = () => structuredClone(source);
    const { store, project } = await loaded();
    try {
      store.update({ ...project, title: "仍在输入的工作稿" });
      const view = await store.readFilm(ids.project);
      if (!view) throw new Error("Expected a stored timeline view");
      expect(view.picture).toEqual([]);
      expect(view.tracks).toContainEqual(expect.objectContaining({ id: "picture", locked: true }));
      expect(calls.map(call => call.type)).toEqual(["snapshot"]);
      expect(store.snapshot(ids.project)?.project.name).toBe(source.project.name);
    } finally { store.dispose(); }
  });

  it("offers original candidate Takes without adopting them and preserves stored usage time bases", async () => {
    const source = snapshotFixture();
    source.tracks = [{ id: "picture", kind: "video", revision: 3 }];
    source.clips = [{ id: ids.clip, entityId: ids.shot1, trackId: "picture", kind: "media", revision: 2, startTick: 0, durationTick: 1000, sourceInTick: 50, timebase: 1000, sourceTimebase: 48000, takeId: ids.take }];
    remote = () => structuredClone(source);
    const { store } = await loaded();
    try {
      const view = await store.readFilm(ids.project);
      if (!view) throw new Error("Expected a stored timeline view");
      expect(view.picture[0]).toMatchObject({ timebase: 1000, sourceTimebase: 48000 });
      const permitted = source.takes.filter(t => t.status !== "rejected" && source.entities.some(entity => entity.id === t.entityId)).map(t => t.id);
      expect(view.materials?.every(material => permitted.includes(material.takeId))).toBe(true);
      for (const material of view.materials ?? []) {
        const take = source.takes.find(take => take.id === material.takeId)!;
        expect(material).toMatchObject({ assetId: take.assetId, selected: take.selected });
      }
      expect(calls.map(call => call.type)).toEqual(["snapshot"]);
    } finally { store.dispose(); }
  });

  it("returns the actual persisted snapshot as the basis for a named version", async () => {
    const { store } = await loaded();
    const newer = snapshotFixture();
    newer.project.revision += 10;
    remote = () => structuredClone(newer);
    try {
      const basis = await store.saveCreationBasis(ids.project);
      expect(basis.project.revision).toBe(newer.project.revision);
      expect(calls.some(call => call.type === "snapshot")).toBe(true);
      expect(calls.every(call => call.type === "snapshot")).toBe(true);
    } finally { store.dispose(); }
  });

  beforeEach(() => {
    calls.length = 0;
    remote = snapshotFixture;
  });

  it.each([false, true])("opens a recovered unknown import without replacing its edited sync or production (refused=%s)", async (refused) => {
    vi.useFakeTimers();
    const storage = new Map<string, string>();
    vi.stubGlobal("sessionStorage", { getItem: (key: string) => storage.get(key) ?? null, setItem: (key: string, value: string) => storage.set(key, value), removeItem: (key: string) => storage.delete(key) });
    const receipt = { project: snapshotFixture().project, replayed: true };
    const request = vi.spyOn(api, "request").mockRejectedValueOnce(new Error("lost import response")).mockResolvedValueOnce(receipt);
    const archive = new File(["synthetic complete archive"], "原工程.zip", { type: "application/zip" });
    const entry = new ProjectArchiveImportEntry("w:u"); entry.restore();
    let cleanupStore: Awaited<ReturnType<typeof loaded>>["store"] | undefined;
    let restoreSpies = () => {};
    try {
      await expect(entry.submit(archive, "原导入名", () => true, vi.fn())).rejects.toThrow("lost import response");
      const original = entry.state.pending;
      const { store, project } = await loaded(); cleanupStore = store;
      const { ProjectSync } = await import("./sync");
      const syncDisposed = vi.spyOn(ProjectSync.prototype, "dispose"), production = store.production(ids.project), productionDisposed = vi.spyOn(production, "dispose");
      restoreSpies = () => { syncDisposed.mockRestore(); productionDisposed.mockRestore(); };
      const edited = { ...project, title: "从列表打开后尚未保存的名字", script: { ...project.script, prompt: "原导入响应未知后继续写的正文" } };
      store.update(edited);
      if (refused) {
        vi.mocked(sendCommand).mockRejectedValueOnce(new OrafoApiError(422, { code: "save_refused", message: "保留待纠正的稿件" }));
        await store.flushAll();
      }
      const basis = store.snapshot(ids.project), recheck = new ProjectArchiveImportEntry("w:u"); recheck.restore();
      expect(recheck.state.pending).toEqual(original);
      const recovered = await recheck.submit(archive, "不能替换原名称", () => true, vi.fn());
      expect(recovered?.projectId).toBe(ids.project);
      expect(request.mock.calls[1][3]).toEqual(request.mock.calls[0][3]);
      expect((request.mock.calls[1][2] as FormData).get("name")).toBe("原导入名");
      calls.length = 0;
      const opened = await store.openImported(recovered!.projectId, "w:u", () => true, () => edited);
      expect(opened).toMatchObject({ title: edited.title, script: { prompt: edited.script.prompt } });
      expect(store.production(ids.project)).toBe(production);
      expect(store.snapshot(ids.project)).toBe(basis);
      expect(syncDisposed).not.toHaveBeenCalled(); expect(productionDisposed).not.toHaveBeenCalled();
      expect(calls.map(call => call.type)).toEqual(["snapshot"]);
      expect(request).toHaveBeenCalledTimes(2);
      // The original queue, including a refusal, remains live and can still
      // retain a newer edit; opening must not silently retry it.
      store.update({ ...opened, script: { ...opened.script, prompt: "打开后继续输入的最新正文" } });
      vi.mocked(listProjectRows).mockResolvedValueOnce([snapshotFixture().project]);
      expect(await store.list("active", [ids.project])).toMatchObject([{ script: { prompt: "打开后继续输入的最新正文" } }]);
      expect(calls.map(call => call.type)).toEqual(["snapshot"]);
      if (refused) await expect(store.saveCreationBasis(ids.project)).rejects.toThrow("保存失败");
      expect(request).toHaveBeenCalledTimes(2);
    } finally { request.mockRestore(); restoreSpies(); cleanupStore?.dispose(); vi.unstubAllGlobals(); vi.useRealTimers(); }
  });

  it("keeps the current imported-project view while its original save POST is unresolved", async () => {
    vi.useFakeTimers();
    const { ack } = writableRemote(), { store, project } = await loaded(), production = store.production(ids.project);
    const { ProjectSync } = await import("./sync"), syncDisposed = vi.spyOn(ProjectSync.prototype, "dispose"), productionDisposed = vi.spyOn(production, "dispose");
    const edited = { ...project, script: { ...project.script, prompt: "原保存仍在途时不能退回旧正文" } };
    let resolve!: () => void, started!: () => void;
    const sent = new Promise<void>(done => { started = done; }), released = new Promise<void>(done => { resolve = done; });
    vi.mocked(sendCommand).mockImplementationOnce(async (...args) => { started(); await released; return ack(...args); });
    let saving: Promise<void> | undefined;
    try {
      store.update(edited); saving = store.flushAll(); await sent;
      const basis = store.snapshot(ids.project);
      expect(await store.openImported(ids.project, "w:u", () => true, () => edited)).toMatchObject({ script: { prompt: edited.script.prompt } });
      expect(store.production(ids.project)).toBe(production); expect(store.snapshot(ids.project)).toBe(basis);
      expect(syncDisposed).not.toHaveBeenCalled(); expect(productionDisposed).not.toHaveBeenCalled();
      expect(calls.map(call => call.type)).toEqual(["snapshot"]);
      resolve(); await saving;
      expect(store.production(ids.project)).toBe(production);
      expect(calls.filter(call => call.type === "entity.update")).toHaveLength(1);
      expect(calls.filter(call => call.type === "entity.update")[0].payload.content).toBe(edited.script.prompt);
    } finally { resolve(); await saving; syncDisposed.mockRestore(); productionDisposed.mockRestore(); store.dispose(); vi.useRealTimers(); }
  });

  it.each([401, 403, 404, 503])("refuses imported-project opening after a fresh %s read failure without discarding its draft", async (status) => {
    vi.useFakeTimers();
    const { store, project } = await loaded(), production = store.production(ids.project);
    const dispose = vi.spyOn(production, "dispose"), failure = new OrafoApiError(status, { code: "unavailable", message: "不可读取" });
    const edited = { ...project, script: { ...project.script, prompt: "拒绝后仍保留的本地稿" } };
    const reads = vi.mocked(getSnapshot).mock.calls.length;
    store.update(edited); vi.mocked(getSnapshot).mockRejectedValueOnce(failure);
    try {
      await expect(store.openImported(ids.project, "w:u", () => true, () => edited)).rejects.toBe(failure);
      expect(vi.mocked(getSnapshot).mock.calls.length).toBe(reads + 1);
      vi.mocked(listProjectRows).mockResolvedValueOnce([snapshotFixture().project]);
      expect(await store.list("active", [ids.project])).toMatchObject([{ script: { prompt: edited.script.prompt } }]);
      expect(store.production(ids.project)).toBe(production); expect(dispose).not.toHaveBeenCalled();
      expect(calls).toEqual([]);
    } finally { dispose.mockRestore(); store.dispose(); vi.useRealTimers(); }
  });

  it("keeps a sync loaded and edited while the imported-project permission read is in flight", async () => {
    vi.useFakeTimers();
    const { createStore } = await import("./store"), { ProjectSync } = await import("./sync");
    const store = createStore({ session, onRemote: () => undefined, onError: () => undefined });
    let resolve!: (snapshot: Snapshot) => void;
    vi.mocked(getSnapshot).mockImplementationOnce(() => new Promise<Snapshot>(done => { resolve = done; }));
    const dispose = vi.spyOn(ProjectSync.prototype, "dispose");
    try {
      const opening = store.openImported(ids.project, "w:u", () => true, () => undefined);
      const project = await store.load(ids.project), production = store.production(ids.project);
      const edited = { ...project, title: "读权限期间已打开并输入" }; store.update(edited);
      resolve(snapshotFixture());
      expect(await opening).toMatchObject({ title: edited.title });
      expect(store.production(ids.project)).toBe(production); expect(dispose).not.toHaveBeenCalled();
      expect(calls.map(call => call.type)).toEqual(["snapshot"]);
    } finally { dispose.mockRestore(); store.dispose(); vi.useRealTimers(); }
  });

  it.each(["project", "branch"])("rejects a changed imported %s identity without replacing the loaded sync", async (changed) => {
    vi.useFakeTimers();
    const { store, project } = await loaded(), production = store.production(ids.project);
    const dispose = vi.spyOn(production, "dispose"), source = snapshotFixture();
    if (changed === "project") source.project.id = "11111111-1111-4111-8111-111111111112";
    else source.project.branchId = "22222222-2222-4222-8222-222222222223";
    const edited = { ...project, title: "范围错误也保留的改名" }; store.update(edited);
    vi.mocked(getSnapshot).mockResolvedValueOnce(source);
    try {
      await expect(store.openImported(ids.project, "w:u", () => true, () => edited)).rejects.toThrow("读取范围已变化");
      vi.mocked(listProjectRows).mockResolvedValueOnce([snapshotFixture().project]);
      expect(await store.list("active", [ids.project])).toMatchObject([{ title: edited.title }]);
      expect(store.production(ids.project)).toBe(production); expect(dispose).not.toHaveBeenCalled();
      expect(calls).toEqual([]);
    } finally { dispose.mockRestore(); store.dispose(); vi.useRealTimers(); }
  });

  it.each(["navigation", "disposed store"])("does not track a late imported-project read after %s", async (changed) => {
    const { createStore } = await import("./store"), onSnapshot = vi.fn();
    const store = createStore({ session, onSnapshot, onRemote: () => undefined, onError: () => undefined });
    let epoch = 1, resolve!: (snapshot: Snapshot) => void;
    vi.mocked(getSnapshot).mockImplementationOnce(() => new Promise<Snapshot>(done => { resolve = done; }));
    const opening = store.openImported(ids.project, "w:u", () => epoch === 1, () => undefined);
    const rejected = expect(opening).rejects.toThrow("页面已切换");
    if (changed === "navigation") epoch++; else store.dispose();
    resolve(snapshotFixture());
    try { await rejected; expect(onSnapshot).not.toHaveBeenCalled(); expect(store.snapshot(ids.project)).toBeUndefined(); }
    finally { store.dispose(); }
  });

  it.each(["navigation", "workspace"])("keeps the original draft when the imported-project read outlives its %s scope", async (changed) => {
    vi.useFakeTimers();
    const { store, project } = await loaded(), production = store.production(ids.project), dispose = vi.spyOn(production, "dispose");
    const edited = { ...project, script: { ...project.script, prompt: "范围切走前的原稿仍归原工程" } }, visible = vi.fn(() => edited);
    let epoch = 1, liveScope = "w:u", resolve!: (snapshot: Snapshot) => void;
    store.update(edited); vi.mocked(getSnapshot).mockImplementationOnce(() => new Promise<Snapshot>(done => { resolve = done; }));
    const opening = store.openImported(ids.project, "w:u", () => epoch === 1 && liveScope === "w:u", visible), rejected = expect(opening).rejects.toThrow("页面已切换");
    if (changed === "navigation") epoch++; else liveScope = "next-workspace:u";
    resolve(snapshotFixture());
    try {
      await rejected; expect(visible).not.toHaveBeenCalled();
      vi.mocked(listProjectRows).mockResolvedValueOnce([snapshotFixture().project]);
      expect(await store.list("active", [ids.project])).toMatchObject([{ script: { prompt: edited.script.prompt } }]);
      expect(store.production(ids.project)).toBe(production); expect(dispose).not.toHaveBeenCalled(); expect(calls).toEqual([]);
    } finally { dispose.mockRestore(); store.dispose(); vi.useRealTimers(); }
  });

  it.each(["other-workspace:u", "w:other-user"])("rejects imported-project opening from %s before reading or replacing the original scope", async (scope) => {
    vi.useFakeTimers();
    const { store, project } = await loaded(), production = store.production(ids.project), dispose = vi.spyOn(production, "dispose");
    const edited = { ...project, title: "原身份下尚未保存的改名" }, visible = vi.fn(() => edited), reads = vi.mocked(getSnapshot).mock.calls.length;
    store.update(edited);
    try {
      await expect(store.openImported(ids.project, scope, () => true, visible)).rejects.toThrow("工作室或账号已切换");
      expect(vi.mocked(getSnapshot).mock.calls.length).toBe(reads); expect(visible).not.toHaveBeenCalled();
      vi.mocked(listProjectRows).mockResolvedValueOnce([snapshotFixture().project]);
      expect(await store.list("active", [ids.project])).toMatchObject([{ title: edited.title }]);
      expect(store.production(ids.project)).toBe(production); expect(dispose).not.toHaveBeenCalled(); expect(calls).toEqual([]);
    } finally { dispose.mockRestore(); store.dispose(); vi.useRealTimers(); }
  });

  it("creates the requested poster cards for an image project and leaves the story template alone", async () => {
    const templateId = "44444444-4444-4444-8444-44444444444c";
    remote = () => {
      const snap = bare();
      snap.project = { ...snap.project, kind: "visual", name: "海报", description: "一只猫", tags: [] };
      snap.brief = { ...snap.brief, goal: "一只猫", style: "电影写实", aspectRatio: "1:1" };
      snap.entities = [{ id: templateId, type: "design", title: "主视觉设计", content: "", properties: { schemaVersion: 1, width: 1080, height: 1080, background: "#19372f", elements: [] }, revision: 1 }];
      snap.boardItems = [{ id: boardId(templateId), entityId: templateId, x: 100, y: 80, revision: 1 }];
      return snap;
    };
    const { createStore } = await import("./store");
    const store = createStore({ session, onRemote: () => undefined, onError: () => undefined });
    await store.create({ title: "海报", prompt: "一只猫", kind: "image", style: "电影写实", ratio: "1:1", count: 4 });
    const creates = calls.filter((call) => call.type === "entity.create");
    expect(creates.map((call) => call.payload.title)).toEqual(["主图", "内页 02", "内页 03", "内页 04"]);
    expect(creates.every((call) => call.payload.type === "design" && call.payload.content === "")).toBe(true);
    expect(creates[0].payload.properties).toEqual({ width: 1080, height: 1080, background: "#141414", elements: [] });
    expect(creates[0].payload.properties).not.toHaveProperty("durationSeconds");
    expect(creates[0].payload.properties).not.toHaveProperty("movement");
    expect(calls.some((call) => call.type === "entity.create" && ["character", "location", "text", "script"].includes(String(call.payload.type)))).toBe(false);
    expect(calls.some((call) => call.type === "entity.delete" && call.payload.id === templateId)).toBe(true);
  });

  it("creates four empty four-second shots for a video, plus characters, scenes, and the script", async () => {
    const templateShot = "44444444-4444-4444-8444-44444444444d";
    remote = () => {
      const snap = bare();
      snap.project = { ...snap.project, kind: "narrative", name: "短片", description: "雨后街道", tags: ["orafo:mode:video"] };
      snap.brief = { ...snap.brief, goal: "雨后街道", style: "电影写实", aspectRatio: "16:9" };
      snap.entities = [{ id: templateShot, type: "shot", title: "01 · 开场", content: "模板画面", properties: { shotNumber: 1, durationSeconds: 4 }, revision: 1 }];
      snap.boardItems = [{ id: boardId(templateShot), entityId: templateShot, x: 100, y: 80, revision: 1 }];
      return snap;
    };
    const { createStore } = await import("./store");
    const store = createStore({ session, onRemote: () => undefined, onError: () => undefined });
    await store.create({ title: "短片", prompt: "雨后街道", kind: "video", style: "电影写实", ratio: "16:9" });
    const creates = calls.filter((call) => call.type === "entity.create");
    const shots = creates.filter((call) => call.payload.type === "shot");
    expect(shots).toHaveLength(4);
    expect(shots.map((call) => call.payload.content)).toEqual(["", "", "", ""]);
    expect(shots.map((call) => (call.payload.properties as { durationSeconds: number }).durationSeconds)).toEqual([4, 4, 4, 4]);
    expect(creates.filter((call) => call.payload.type === "character")).toHaveLength(2);
    expect(creates.filter((call) => call.payload.type === "location")).toHaveLength(2);
    expect(creates.filter((call) => call.payload.type === "text").map((call) => call.payload.content)).toEqual(["雨后街道"]);
    expect(creates.some((call) => call.payload.type === "shot" && call.payload.content === "雨后街道")).toBe(false);
    expect(calls.some((call) => call.type === "entity.delete" && call.payload.id === templateShot)).toBe(true);
  });

  it("keeps four design pages when an image project is also given a duration", async () => {
    const templateId = "44444444-4444-4444-8444-44444444444c";
    remote = () => {
      const snap = bare();
      snap.project = { ...snap.project, kind: "visual", name: "海报", description: "一只猫", tags: [] };
      snap.brief = { ...snap.brief, goal: "一只猫", style: "电影写实", aspectRatio: "1:1" };
      snap.entities = [{ id: templateId, type: "design", title: "主视觉设计", content: "", properties: { schemaVersion: 1, width: 1080, height: 1080, background: "#19372f", elements: [] }, revision: 1 }];
      snap.boardItems = [{ id: boardId(templateId), entityId: templateId, x: 100, y: 80, revision: 1 }];
      return snap;
    };
    const { createStore } = await import("./store");
    const store = createStore({ session, onRemote: () => undefined, onError: () => undefined });
    await store.create({ title: "海报", prompt: "一只猫", kind: "image", style: "电影写实", ratio: "1:1", count: 4, duration: 60 });
    const creates = calls.filter((call) => call.type === "entity.create");
    expect(creates.map((call) => call.payload.title)).toEqual(["主图", "内页 02", "内页 03", "内页 04"]);
    expect(creates.every((call) => call.payload.type === "design" && call.payload.content === "")).toBe(true);
    expect(creates.some((call) => call.payload.type === "shot")).toBe(false);
  });

  it.each([
    { kind: "image" as const, templateText: undefined },
    { kind: "image" as const, templateText: "" },
    { kind: "image" as const, templateText: "模板正文" },
    { kind: "agent" as const, templateText: undefined },
    { kind: "agent" as const, templateText: "" },
    { kind: "agent" as const, templateText: "模板正文" },
  ])("stores the blank canvas marker for $kind with template text $templateText", async ({ kind, templateText }) => {
    const snap = bare();
    snap.project = { ...snap.project, kind: "blank", name: "未命名项目", description: "", tags: [] };
    snap.brief = { ...snap.brief, goal: "", style: "电影写实", aspectRatio: "16:9" };
    snap.assets = [];
    if (templateText !== undefined) {
      snap.entities = [{ id: ids.story, type: "text", title: "故事", content: templateText, properties: { tags: ["orafo:story"] }, revision: 1 }];
      snap.boardItems = [{ id: boardId(ids.story), entityId: ids.story, x: 24, y: 24, revision: 1 }];
    }
    remote = () => structuredClone(snap);
    const original = vi.mocked(sendCommand).getMockImplementation()!;
    vi.mocked(sendCommand).mockImplementation(async (...args) => {
      const command = args[2];
      const payload = command.payload;
      if (command.type === "entity.create") {
        const id = String(payload.id);
        snap.entities.push({ id, type: String(payload.type), title: String(payload.title), content: payload.content, properties: payload.properties as Record<string, unknown>, revision: 1 });
        snap.boardItems.push({ id: boardId(id), entityId: id, x: Number(payload.x), y: Number(payload.y), revision: 1 });
      } else if (command.type === "entity.update") {
        Object.assign(snap.entities.find(entity => entity.id === payload.id)!, payload);
      } else if (command.type === "project.update") {
        Object.assign(snap.project, payload);
      }
      return original(...args);
    });
    const { createStore } = await import("./store");
    const store = createStore({ session, onRemote: () => undefined, onError: () => undefined });
    try {
      const created = await store.create({ title: "未命名项目", prompt: "", kind, style: "电影写实", ratio: "16:9", blank: true });
      const persisted = snap.entities.find(entity => entity.id === created.script.id)!;
      expect(readScriptContent(persisted.content)).toMatchObject({ text: templateText ?? "", scriptStudio: { canvasStarted: false } });
      if (templateText !== undefined) expect(created.script.id).toBe(ids.story);
      expect(created.script.prompt).toBe(templateText ?? "");
      expect(isCanvasStart(created)).toBe(!templateText);
      const restored = await store.load(ids.project);
      expect(restored.script.scriptStudio?.canvasStarted).toBe(false);
      expect(isCanvasStart(restored)).toBe(!templateText);
    } finally {
      store.dispose();
      vi.mocked(sendCommand).mockImplementation(original);
    }
  });

  it("archives a half-built project when setting it up fails", async () => {
    const { createStore } = await import("./store");
    const store = createStore({ session, onRemote: () => undefined, onError: () => undefined });
    await expect(store.create({ title: "失败的项目", prompt: "一句话", kind: "agent", style: "手绘动画", ratio: "16:9" })).rejects.toThrow("画幅不正确");
    expect(calls.at(-1)).toEqual({ type: "project.archive", payload: { archived: true } });
    expect(ids.project).toBeTruthy();
  });

  it.each([true, false])("keeps persisted script messages instead of an older local history when studio is $value", async (withStudio) => {
    const project = snapshotToProject(snapshotFixture()).project;
    const messages = [{ role: "user" as const, text: "服务器上刚保存的对话" }];
    project.script = { ...project.script, messages, ...(withStudio ? { scriptStudio: { mode: "general", section: "outline", issues: [] } } : {}) };
    vi.stubGlobal("localStorage", { getItem: () => JSON.stringify([{ role: "user", text: "本机旧对话" }]) });
    try {
      const { withChats } = await import("./store");
      expect(withChats(project).script.messages).toEqual(messages);
      expect(project.script.messages).toEqual(messages);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("keeps an intentionally cleared script conversation empty after restoring studio state", async () => {
    const project = snapshotToProject(snapshotFixture()).project;
    project.script = { ...project.script, messages: [], scriptStudio: { mode: "general", section: "outline", issues: [], conversationHeads: { [project.script.id]: { id: "new-empty-topic" } } } };
    vi.stubGlobal("localStorage", { getItem: () => JSON.stringify([{ role: "user", text: "不要复活已归档的对话" }]) });
    try {
      const { withChats } = await import("./store");
      const restored = withChats(project);
      expect(restored.script.messages).toEqual([]);
      expect(restored.script.scriptStudio?.conversationHeads?.[project.script.id].id).toBe("new-empty-topic");
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("restores and bounds legacy local script messages only when persisted conversation state is absent", async () => {
    const project = snapshotToProject(snapshotFixture()).project;
    const legacy = Array.from({ length: 45 }, (_, index) => ({ role: "user", text: `旧对话 ${index}` }));
    const namespace = 'workspace:author', key = `orafo:chat:v2:${encodeURIComponent(namespace)}:${project.id}:${project.script.id}`;
    const getItem = vi.fn((requested: string) => requested === key ? JSON.stringify(legacy) : null);
    vi.stubGlobal("localStorage", { getItem });
    try {
      const { withChats } = await import("./store");
      expect(withChats(project, namespace).script.messages).toEqual(legacy.slice(-40));
      expect(getItem).toHaveBeenCalledWith(key);
      getItem.mockReturnValue("{broken");
      expect(withChats(project, namespace).script.messages).toEqual([]);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('isolates the same project legacy cache by account and workspace, leaving ownerless keys untouched', async () => {
    const project = snapshotToProject(snapshotFixture()).project, data = new Map<string, string>();
    const oldKey = `orafo:chat:${project.id}:${project.script.id}`;
    data.set(oldKey, JSON.stringify([{ role: 'user', text: '无归属旧缓存' }]));
    data.set(`orafo:chat:v2:${encodeURIComponent('w:author-a')}:${project.id}:${project.script.id}`, JSON.stringify([{ role: 'user', text: '甲的本机记录' }]));
    const getItem = vi.fn((key: string) => data.get(key) ?? null); vi.stubGlobal('localStorage', { getItem });
    try {
      const { withChats } = await import('./store');
      expect(withChats(project, 'w:author-a').script.messages).toEqual([{ role: 'user', text: '甲的本机记录' }]);
      expect(withChats(project, 'w:author-b').script.messages).toEqual([]);
      expect(withChats(project, 'other-workspace:author-a').script.messages).toEqual([]);
      expect(withChats(project).script.messages).toEqual([]);
      expect(getItem.mock.calls.some(([key]) => key === oldKey)).toBe(false); expect(data.has(oldKey)).toBe(true);
    } finally { vi.unstubAllGlobals(); }
  });

  it("imports conversation archives and heads with fresh card and topic ids through actual planned commands", async () => {
    const source = snapshotToProject(snapshotFixture()).project;
    source.id = "source-project";
    source.script.messages = [{ role: "user", text: "当前剧本对话" }];
    source.script.scriptStudio = {
      mode: "general", section: "outline", issues: [],
      nodeSessions: {
        [ids.char1]: { messages: [{ role: "user", text: "当前人物对话" }], issues: [], proposal: { title: "旧提案", prompt: "旧描述", sourceHash: "a".repeat(64) } },
        missing: { messages: [{ role: "user", text: "已删除节点" }], issues: [] },
      },
      conversationHeads: {
        [ids.story]: { id: "script-head", updatedAt: 100 },
        [ids.char1]: { id: "character-head", updatedAt: 200 },
        missing: { id: "missing-head" },
      },
      conversationHistory: [
        { id: "old-script", cardId: ids.story, title: "剧本旧对话", updatedAt: 50, messages: [{ role: "user", text: "剧本旧对话" }] },
        { id: "old-character", cardId: ids.char1, title: "人物旧对话", updatedAt: 75, messages: [{ role: "user", text: "人物旧对话" }] },
        { id: "deleted-topic", cardId: "missing", title: "删除节点", messages: [{ role: "user", text: "删除节点" }] },
      ],
    };
    const snapshot = bare();
    snapshot.assets = [];
    remote = () => structuredClone(snapshot);
    const original = vi.mocked(sendCommand).getMockImplementation()!;
    vi.mocked(sendCommand).mockImplementation(async (...args) => {
      const { type, payload } = args[2];
      if (type === "entity.create") {
        const id = String(payload.id);
        snapshot.entities.push({ id, type: String(payload.type), title: String(payload.title), content: payload.content, properties: payload.properties as Record<string, unknown>, revision: 1 });
        snapshot.boardItems.push({ id: boardId(id), entityId: id, x: Number(payload.x), y: Number(payload.y), revision: 1 });
      } else if (type === "project.update") Object.assign(snapshot.project, payload);
      return original(...args);
    });
    const { createStore } = await import("./store");
    const store = createStore({ session, onRemote: () => undefined, onError: () => undefined });
    try {
      const imported = await store.importProject(source);
      const character = imported.characters.find(card => card.title === source.characters[0].title)!;
      expect(imported.script.id).not.toBe(ids.story);
      expect(character.id).not.toBe(ids.char1);
      const persisted = calls.find(call => call.type === "entity.create" && call.payload.id === imported.script.id)!;
      const content = readScriptContent(persisted.payload.content);
      expect(content.messages).toEqual(source.script.messages);
      const studio = content.scriptStudio!;
      expect(Object.keys(studio.nodeSessions!)).toEqual([character.id]);
      expect(studio.nodeSessions![character.id]).toEqual({ messages: [{ role: "user", text: "当前人物对话" }], issues: [] });
      expect(Object.keys(studio.conversationHeads!).sort()).toEqual([imported.script.id, character.id].sort());
      expect(studio.conversationHeads![imported.script.id]).toMatchObject({ updatedAt: 100 });
      expect(studio.conversationHeads![character.id]).toMatchObject({ updatedAt: 200 });
      const topics = [...Object.values(studio.conversationHeads!).map(head => head.id), ...studio.conversationHistory!.map(entry => entry.id)];
      expect(new Set(topics).size).toBe(4);
      expect(topics.every(id => /^[a-f0-9-]{36}$/.test(id) && !["script-head", "character-head", "old-script", "old-character"].includes(id))).toBe(true);
      expect(studio.conversationHistory!.map(entry => ({ cardId: entry.cardId, title: entry.title }))).toEqual([
        { cardId: character.id, title: "人物旧对话" },
        { cardId: imported.script.id, title: "剧本旧对话" },
      ]);
      expect(imported.script.scriptStudio).toEqual(studio);
      expect(source.script.scriptStudio.nodeSessions![ids.char1].proposal).toBeDefined();
      expect(source.script.scriptStudio.conversationHeads![ids.story].id).toBe("script-head");
    } finally {
      store.dispose();
      vi.mocked(sendCommand).mockImplementation(original);
    }
  });

  it("repairs archived ZIP conversation ids after remote duplication and persists the copied conversations", async () => {
    const originalSnapshot = bare();
    originalSnapshot.entities = snapshotFixture().entities.filter(entity => entity.id === ids.story || entity.id === ids.char1);
    originalSnapshot.boardItems = snapshotFixture().boardItems.filter(item => item.entityId === ids.story || item.entityId === ids.char1);
    originalSnapshot.assets = [];
    const sourceStudio = {
      mode: "general", section: "outline", issues: [],
      nodeSessions: { [ids.char1]: { messages: [{ role: "user", text: "人物当前话题" }], issues: [] } },
      conversationHeads: { [ids.story]: { id: "original-script-topic", updatedAt: 200 }, [ids.char1]: { id: "original-character-topic", updatedAt: 100 } },
      conversationHistory: [{ id: "original-archive", cardId: ids.char1, title: "人物旧话题", updatedAt: 50, messages: [{ role: "user", text: "人物旧话题" }] }],
    };
    originalSnapshot.entities.find(entity => entity.id === ids.story)!.content = JSON.stringify({ format: "orafo-script-v1", text: "剧本文稿", messages: [{ role: "user", text: "剧本当前话题" }], studio: sourceStudio });
    remote = () => structuredClone(originalSnapshot);
    const { store } = await loaded();
    const copiedSnapshot = structuredClone(originalSnapshot);
    const copiedProjectId = crypto.randomUUID();
    const copiedStoryId = crypto.randomUUID();
    const copiedCharacterId = crypto.randomUUID();
    const idMap = { [ids.project]: copiedProjectId, [ids.story]: copiedStoryId, [ids.char1]: copiedCharacterId };
    copiedSnapshot.project = { ...copiedSnapshot.project, id: copiedProjectId, name: "雾岛来信 副本" };
    copiedSnapshot.entities = copiedSnapshot.entities.map(entity => ({ ...entity, id: idMap[entity.id] }));
    copiedSnapshot.boardItems = copiedSnapshot.boardItems.map(item => ({ ...item, entityId: idMap[item.entityId], id: boardId(idMap[item.entityId]) }));
    remote = () => structuredClone(copiedSnapshot);
    vi.mocked(duplicateProjectRemote).mockResolvedValueOnce({ id: copiedProjectId, idMap });
    const original = vi.mocked(sendCommand).getMockImplementation()!;
    vi.mocked(sendCommand).mockImplementation(async (...args) => {
      const { type, payload } = args[2];
      if (type === "entity.update") Object.assign(copiedSnapshot.entities.find(entity => entity.id === payload.id)!, payload);
      return original(...args);
    });
    try {
      const copied = await store.duplicate(ids.project);
      expect(duplicateProjectRemote).toHaveBeenCalledWith(ids.project, "雾岛来信 副本", undefined);
      const studio = copied.script.scriptStudio!;
      expect(copied.script.messages).toEqual([{ role: "user", text: "剧本当前话题" }]);
      expect(Object.keys(studio.nodeSessions!)).toEqual([copiedCharacterId]);
      expect(studio.nodeSessions![copiedCharacterId].messages).toEqual([{ role: "user", text: "人物当前话题" }]);
      expect(Object.keys(studio.conversationHeads!).sort()).toEqual([copiedStoryId, copiedCharacterId].sort());
      expect(studio.conversationHeads![copiedStoryId].id).not.toBe("original-script-topic");
      expect(studio.conversationHeads![copiedCharacterId].id).not.toBe("original-character-topic");
      expect(studio.conversationHistory).toEqual([{ id: expect.any(String), cardId: copiedCharacterId, title: "人物旧话题", updatedAt: 50, messages: [{ role: "user", text: "人物旧话题" }] }]);
      expect(studio.conversationHistory![0].id).not.toBe("original-archive");
      expect(calls.filter(call => call.type === "entity.update").map(call => call.payload.id)).toEqual([copiedStoryId]);
      const reloaded = await store.load(copiedProjectId);
      expect(reloaded.script.scriptStudio).toEqual(studio);
      expect(readScriptContent(originalSnapshot.entities.find(entity => entity.id === ids.story)!.content).scriptStudio?.conversationHeads?.[ids.story].id).toBe("original-script-topic");
    } finally {
      store.dispose();
      vi.mocked(sendCommand).mockImplementation(original);
    }
  });

  it("uploads to a placeholder card after creating it and refreshes before returning the candidate", async () => {
    remote = bare;
    const { store, project } = await loaded();
    const card = project.shots[0].id;
    await expect(store.uploadToCard(ids.project, card, image())).resolves.toEqual({ takeId: uploaded, url: `/api/v1/assets/${ids.assetUpload}/file` });
    expect(calls.map((c) => c.type)).toEqual(["entity.create", "snapshot", "upload", "snapshot"]);
    expect(calls[0].payload.id).toBe(card);
    expect(calls[2].payload).toEqual({ branchId: ids.branch, entityId: card, name: "画面.png" });
  });

  it("uploads straight into a card that already exists and reports an upload without a candidate", async () => {
    const { store } = await loaded();
    await store.uploadToCard(ids.project, ids.shot1, image());
    expect(calls.map((c) => [c.type, c.payload.entityId])).toEqual([["upload", ids.shot1], ["snapshot", undefined]]);
    vi.mocked(uploadAsset).mockResolvedValueOnce({ asset: { id: ids.assetUpload }, take: null, entityId: "" });
    await expect(store.uploadToCard(ids.project, ids.shot1, image())).rejects.toThrow("上传完成但没有生成候选");
  });

  it("keeps an already-created original entity but stops before upload when ensureEntity readback outlives the view", async () => {
    remote = bare;
    const { store, project } = await loaded();
    let release!: (snapshot: Snapshot) => void, entered!: () => void;
    const started = new Promise<void>(resolve => { entered = resolve; });
    const readback = new Promise<Snapshot>(resolve => { release = resolve; });
    vi.mocked(getSnapshot).mockImplementationOnce(() => { entered(); return readback; });
    let current = true;
    const work = store.uploadToCard(ids.project, project.shots[0].id, image(), () => { if (!current) throw new Error('upload view retired'); });
    const rejected = expect(work).rejects.toThrow('upload view retired');
    await started; current = false; release(bare()); await rejected;
    expect(calls.map(call => call.type)).toEqual(['entity.create']);
    expect(calls[0].payload.id).toBe(project.shots[0].id);
    expect(uploadAsset).not.toHaveBeenCalled();
    store.dispose();
  });

  it("adds a reference image as an adopted upload on a hidden reference entity", async () => {
    const { store } = await loaded();
    await store.addReference(ids.project, image());
    expect(calls.map((c) => c.type)).toEqual(["entity.create", "upload", "take.select", "snapshot"]);
    const id = calls[0].payload.id as string;
    expect(calls[0].payload).toEqual({ id, type: "reference", title: "参考图", properties: { tags: ["orafo:reference"] }, x: -100000, y: -100000 });
    expect(calls[1].payload).toEqual({ branchId: ids.branch, entityId: id, name: "画面.png" });
    expect(vi.mocked(sendCommand).mock.lastCall?.[2]).toMatchObject({ type: "take.select", payload: { id: uploaded }, entityIds: [id], expected: { [uploaded]: 1, [id]: 1 } });
  });

  it("takes a reference image off the canvas and refreshes", async () => {
    const { store } = await loaded();
    await store.removeReference(ids.project, ids.reference);
    expect(calls).toEqual([{ type: "board.item.delete", payload: { id: boardId(ids.reference) } }, { type: "snapshot", payload: {} }]);
    expect(vi.mocked(sendCommand).mock.lastCall?.[2]).toMatchObject({ entityIds: [ids.reference], expected: { [boardId(ids.reference)]: 1 } });
    await expect(store.removeReference(ids.project, "missing")).rejects.toThrow("找不到这张参考图");
  });

  it("saves an ACKed ordinary edit by reading fresh title, prose and selected-node conversation from the server", async () => {
    const { ack } = writableRemote();
    const { store, project } = await loaded();
    const messages = [{ role: "user" as const, text: "请调整当前画面的光线" }, { role: "agent" as const, text: "这一版等待作者审阅。" }];
    const edited = withWorkspaceSession({ ...project, shots: project.shots.map(shot => shot.id === ids.shot1 ? { ...shot, title: "审阅后标题", prompt: "审阅后保存的完整描述" } : shot) }, ids.shot1, { messages, issues: [] });
    vi.mocked(sendCommand).mockImplementationOnce(ack).mockImplementationOnce(ack);
    try {
      store.update(edited);
      await store.flushAll();
      const stale = store.snapshot(ids.project)!;
      expect(snapshotToProject(stale).project.shots.find(shot => shot.id === ids.shot1)?.title).toBe(project.shots.find(shot => shot.id === ids.shot1)?.title);
      expect(readScriptContent(stale.entities.find(entity => entity.id === ids.story)?.content).scriptStudio?.nodeSessions?.[ids.shot1]).toBeUndefined();
      const saved = await store.save(ids.project);
      expect(saved.shots.find(shot => shot.id === ids.shot1)).toMatchObject({ title: "审阅后标题", prompt: "审阅后保存的完整描述" });
      expect(saved.script.scriptStudio?.nodeSessions?.[ids.shot1].messages).toEqual(messages);
      expect(store.snapshot(ids.project)).not.toBe(stale);
      expect(calls.map(call => call.type)).toEqual(["entity.update", "entity.update", "snapshot"]);
      expect(canvasAssistantFingerprint(workspaceContext(saved, ids.shot1), ids.shot1)).toBe(canvasAssistantFingerprint(workspaceContext(edited, ids.shot1), ids.shot1));
    } finally { store.dispose(); }
  });

  it("returns a concurrent server change so the original creative fingerprint remains stale", async () => {
    const { database, ack } = writableRemote();
    const { store, project } = await loaded();
    const edited = { ...project, shots: project.shots.map(shot => shot.id === ids.shot1 ? { ...shot, prompt: "本机刚保存的描述" } : shot) };
    vi.mocked(sendCommand).mockImplementationOnce(ack);
    try {
      store.update(edited);
      await store.flushAll();
      const changed = database.entities.find(entity => entity.id === ids.char2)!;
      changed.content = "远端同时更正的人物设定";
      changed.revision += 1;
      database.project.revision += 1;
      const saved = await store.save(ids.project);
      expect(saved.characters.find(card => card.id === ids.char2)?.prompt).toBe("远端同时更正的人物设定");
      expect(store.snapshot(ids.project)?.entities.find(entity => entity.id === ids.char2)?.revision).toBe(changed.revision);
      expect(canvasAssistantFingerprint(workspaceContext(saved, ids.shot1), ids.shot1)).not.toBe(canvasAssistantFingerprint(workspaceContext(edited, ids.shot1), ids.shot1));
    } finally { store.dispose(); }
  });

  it("does not confuse a fresh legacy snapshot without shot numbers with an actual pending edit", async () => {
    remote = () => {
      const snapshot = snapshotFixture();
      for (const entity of snapshot.entities) if (entity.type === "shot" && entity.properties) delete entity.properties.shotNumber;
      return snapshot;
    };
    const { store, project } = await loaded();
    try {
      const mapped = snapshotToProject(store.snapshot(ids.project)!);
      const normalization = planCommands(mapped.project, mapped.project, mapped.index);
      expect(normalization.length).toBeGreaterThan(0);
      expect(normalization.every(command => command.type === "entity.update" && typeof (command.payload.properties as Record<string, unknown>)?.shotNumber === "number")).toBe(true);
      const saved = await store.save(ids.project);
      expect(saved.shots.map(shot => shot.id)).toEqual(project.shots.map(shot => shot.id));
      expect(calls.map(call => call.type)).toEqual(["snapshot"]);
      expect(store.snapshot(ids.project)?.entities.filter(entity => entity.type === "shot").every(entity => entity.properties?.shotNumber === undefined)).toBe(true);
    } finally { store.dispose(); }
  });

  it("rejects an ordinary save refusal rather than returning the recovered old source as a saved receipt", async () => {
    const { store, project } = await loaded();
    vi.mocked(sendCommand).mockRejectedValueOnce(new OrafoApiError(400, { code: "invalid_argument", message: "private detail" }));
    try {
      store.update({ ...project, characters: project.characters.map(card => card.id === ids.char2 ? { ...card, title: "尚未保存的改名" } : card) });
      await expect(store.save(ids.project)).rejects.toThrow("保存失败：工程尚未完成服务端保存与回读");
    } finally { store.dispose(); }
  });

  it.each([400, 403, 422])("keeps refused title and script edits (%s) pending and never posts a named version of old server content", async (status) => {
    const onRemote = vi.fn();
    const { store, project } = await loaded({ onRemote });
    const edited = { ...project, title: "未保存的工程改名", script: { ...project.script, prompt: "未保存的创作正文" } };
    const request = vi.spyOn(api, "request").mockRejectedValue(new Error("Unexpected version POST"));
    vi.mocked(sendCommand).mockRejectedValueOnce(new OrafoApiError(status, { code: "save_refused", message: "保存被拒绝" }));
    const saveVersion = async () => {
      const body = await prepareCreationVersionSave(ids.project, snapshotFixture().project.branchId, "待保存版本", "refused-version", () => store.saveCreationBasis(ids.project), () => true);
      return saveCreationVersion(ids.project, body);
    };
    try {
      store.update(edited);
      await expect(saveVersion()).rejects.toThrow("保存失败：工程尚未完成服务端保存与回读");
      await store.refresh(ids.project);
      await store.flushAll();
      // A later click cannot freeze the old snapshot while a refused edit is pending.
      await expect(saveVersion()).rejects.toThrow("保存失败：工程尚未完成服务端保存与回读");
      vi.mocked(listProjectRows).mockResolvedValueOnce([snapshotFixture().project]);
      expect(await store.list("active", [ids.project])).toMatchObject([{ id: ids.project, title: edited.title, script: { prompt: edited.script.prompt } }]);
      expect(onRemote).not.toHaveBeenCalled();
      expect(sendCommand).toHaveBeenCalledTimes(1);
      expect(request).not.toHaveBeenCalled();
      expect(store.snapshot(ids.project)?.project.name).toBe(snapshotFixture().project.name);
    } finally { store.dispose(); request.mockRestore(); }
  });

  it.each([400, 422])("saves corrected content after an explicit version-entry retry (%s), using only its acknowledged fresh revision", async (status) => {
    const { database, ack } = writableRemote();
    const onRemote = vi.fn(), { store, project } = await loaded({ onRemote });
    const entry = new CreationVersionSaveEntry(ids.project, ids.branch);
    const props = { name: "纠正后的版本", onSave: (options?: { retryRefusedEdits?: boolean }) => store.saveCreationBasis(ids.project, options), isCurrent: () => true, onChange: vi.fn() };
    const request = vi.spyOn(api, "request").mockImplementation(async () => {
      const revision = database.project.revision;
      return { id: "corrected-version", name: props.name, branchId: ids.branch, projectRevision: revision, digest: "saved-content", createdAt: "2026-10-21T08:00:00Z", entryCount: 2, assetCount: 0, coverage: { asOf: "2026-10-21T08:00:00Z", projectRevision: revision, commandCount: 2, runCount: 0, eventCount: 0, attemptCount: 0, privateScope: "current-author", complete: true, omissions: [], runSequences: {} } } as never;
    });
    vi.mocked(sendCommand).mockImplementation(ack).mockRejectedValueOnce(new OrafoApiError(status, { code: "invalid_argument", message: "正文待纠正" }));
    try {
      store.update({ ...project, script: { ...project.script, prompt: "被拒绝的正文" } });
      await expect(entry.save(props)).rejects.toThrow("保存失败");
      expect(entry.state.retryRefusedEdits).toBe(true);
      expect(request).not.toHaveBeenCalled();
      const corrected = { ...project, script: { ...project.script, prompt: "用户纠正后的正文" }, characters: project.characters.map(card => card.id === ids.char2 ? { ...card, title: "用户纠正后的名称" } : card) };
      store.update(corrected);
      store.resumeAll();
      await store.refresh(ids.project);
      await store.flushAll();
      expect(sendCommand).toHaveBeenCalledTimes(1);
      expect(onRemote).not.toHaveBeenCalled();
      expect(request).not.toHaveBeenCalled();
      const result = await entry.save(props);
      expect(result?.projectRevision).toBe(database.project.revision);
      expect(database.entities.find(entity => entity.id === ids.story)?.content).toBe(corrected.script.prompt);
      expect(database.entities.find(entity => entity.id === ids.char2)?.title).toBe("用户纠正后的名称");
      expect(request).toHaveBeenCalledExactlyOnceWith("POST", `/projects/${ids.project}/creation-versions`, expect.objectContaining({ name: props.name, expectedRevision: database.project.revision, branchId: ids.branch }));
      expect(entry.state).toEqual({ pendingSave: null, retryRefusedEdits: false });
    } finally { store.dispose(); request.mockRestore(); }
  });

  it.each([401, 403])("does not bypass an unresolved %s refusal from the actual version retry entry", async (status) => {
    const { store, project } = await loaded();
    const entry = new CreationVersionSaveEntry(ids.project, ids.branch);
    const props = { name: "无权保存的版本", onSave: (options?: { retryRefusedEdits?: boolean }) => store.saveCreationBasis(ids.project, options), isCurrent: () => true, onChange: vi.fn() };
    const request = vi.spyOn(api, "request").mockRejectedValue(new Error("Unexpected version POST"));
    vi.mocked(sendCommand).mockRejectedValue(new OrafoApiError(status, { code: "save_blocked", message: "尚不能保存" }));
    try {
      store.update({ ...project, script: { ...project.script, prompt: "保留的正文" } });
      await expect(entry.save(props)).rejects.toThrow("保存失败");
      await expect(entry.save(props)).rejects.toThrow("保存失败");
      expect(sendCommand).toHaveBeenCalledTimes(status === 401 ? 1 : 2);
      expect(request).not.toHaveBeenCalled();
      vi.mocked(listProjectRows).mockResolvedValueOnce([snapshotFixture().project]);
      expect((await store.list("active", [ids.project]))[0].script.prompt).toBe("保留的正文");
    } finally { store.dispose(); request.mockRestore(); }
  });

  it("does not flush a failed explicit retry a second time during the same version-save click", async () => {
    const { store, project } = await loaded();
    const entry = new CreationVersionSaveEntry(ids.project, ids.branch);
    const props = { name: "回读失败的版本", onSave: (options?: { retryRefusedEdits?: boolean }) => store.saveCreationBasis(ids.project, options), isCurrent: () => true, onChange: vi.fn() };
    const request = vi.spyOn(api, "request").mockRejectedValue(new Error("Unexpected version POST"));
    vi.mocked(sendCommand).mockRejectedValueOnce(new OrafoApiError(422, { code: "invalid_argument", message: "正文待纠正" }));
    try {
      store.update({ ...project, script: { ...project.script, prompt: "尚未保存的正文" } });
      await expect(entry.save(props)).rejects.toThrow("保存失败");
      vi.mocked(getSnapshot).mockRejectedValueOnce(new OrafoApiError(500, { code: "upstream", message: "读取暂时失败" }));
      await expect(entry.save(props)).rejects.toThrow("保存失败");
      expect(sendCommand).toHaveBeenCalledTimes(1);
      expect(request).not.toHaveBeenCalled();
      expect(entry.state).toEqual({ pendingSave: null, retryRefusedEdits: true });
    } finally { store.dispose(); request.mockRestore(); }
  });

  it.each([401, 500])("rejects a failed fresh read (%s) without using the cached snapshot as proof", async (status) => {
    const { store } = await loaded();
    const cached = store.snapshot(ids.project);
    vi.mocked(getSnapshot).mockRejectedValueOnce(new OrafoApiError(status, { code: status === 401 ? "UNAUTHORIZED" : "upstream", message: "http://private.example/key=secret" }));
    try {
      await expect(store.save(ids.project)).rejects.toThrow("保存失败：工程尚未完成服务端保存与回读");
      expect(store.snapshot(ids.project)).toBe(cached);
      expect(calls).toEqual([]);
    }
    finally { store.dispose(); }
  });

  it("rejects edits left blocked by an earlier authentication refusal even when a later snapshot read works", async () => {
    const { store, project } = await loaded();
    vi.mocked(sendCommand).mockRejectedValueOnce(new OrafoApiError(401, { code: "UNAUTHORIZED", message: "expired" }));
    try {
      store.update({ ...project, characters: project.characters.map(card => card.id === ids.char2 ? { ...card, title: "认证前未保存的改名" } : card) });
      await store.flushAll();
      await expect(store.save(ids.project)).rejects.toThrow("保存失败：工程尚未完成服务端保存与回读");
      expect(calls.filter(call => call.type === "entity.update")).toHaveLength(0);
    } finally { store.dispose(); }
  });

  it("does not certify an edit queued while the fresh snapshot is being read", async () => {
    const { store, project } = await loaded();
    let resolve!: (snapshot: Snapshot) => void;
    vi.mocked(getSnapshot).mockImplementationOnce(() => new Promise<Snapshot>(done => { resolve = done; }));
    try {
      const saving = store.save(ids.project);
      const rejected = expect(saving).rejects.toThrow("保存失败：工程尚未完成服务端保存与回读");
      await vi.waitFor(() => expect(resolve).toBeTypeOf("function"));
      store.update({ ...project, characters: project.characters.map(card => card.id === ids.char2 ? { ...card, title: "回读期间的新修改" } : card) });
      resolve(snapshotFixture());
      await rejected;
    } finally { store.dispose(); }
  });

  it("never writes legacy JSON launch markers into the imported project", async () => {
    const { store, project } = await loaded();
    vi.mocked(sendCommand).mockImplementation(async (_session, index, command) => {
      calls.push({ type: command.type, payload: command.payload });
      return { commandId: "import-ack", projectRevision: index.projectRevision + 1, revisions: command.type === "entity.create" ? { [String(command.payload.id)]: 1 } : {} };
    });
    const source: Project = { ...project, script: { ...project.script, prompt: "导入后保持的正文", scriptStudio: { mode: "general", section: "outline", issues: [], pendingInstruction: "不得自动派文字任务", paintFirst: true, reveal: true } } };
    try {
      await store.importProject(source);
      const scriptWrites = calls.flatMap(call => {
        if (!call.type.startsWith("entity.") || typeof call.payload.content !== "string") return [];
        try { const content = JSON.parse(call.payload.content); return content?.format === "orafo-script-v1" ? [content] : []; } catch { return []; }
      });
      expect(scriptWrites).toHaveLength(1);
      expect(scriptWrites[0]).toMatchObject({ text: source.script.prompt, studio: { mode: "general", section: "outline" } });
      for (const key of ["pendingInstruction", "paintFirst", "reveal"]) expect(scriptWrites[0].studio).not.toHaveProperty(key);
      expect(source.script.scriptStudio?.pendingInstruction).toBe("不得自动派文字任务");
    } finally { store.dispose(); }
  });

  it("keeps the latest snapshot of each project and reports every one it reads", async () => {
    const seen: [string, Snapshot][] = [];
    const { store } = await loaded({ onSnapshot: (projectId, snapshot) => seen.push([projectId, snapshot]) });
    const first = store.snapshot(ids.project);
    await store.refresh(ids.project);
    const latest = store.snapshot(ids.project);
    expect(latest).not.toBe(first);
    expect(seen.map(([projectId]) => projectId)).toEqual([ids.project, ids.project]);
    expect(seen[0][1]).toBe(first);
    expect(seen[1][1]).toBe(latest);
    expect(store.snapshot("missing")).toBeUndefined();
  });

  it("keeps an open project's pending edits and production instance when a background list arrives", async () => {
    const { store, project } = await loaded();
    const production = store.production(ids.project);
    const dispose = vi.spyOn(production, "dispose");
    vi.mocked(getSnapshot).mockClear();
    let resolveRows!: (rows: Snapshot["project"][]) => void;
    vi.mocked(listProjectRows).mockReturnValueOnce(new Promise(resolve => { resolveRows = resolve; }));
    try {
      const listing = store.list("active", [ids.project]);
      const edited = { ...project, title: "还没保存的新标题", script: { ...project.script, prompt: "还没保存的剧本修改" } };
      store.update(edited);
      resolveRows([snapshotFixture().project]);
      const listed = await listing;
      expect(listed).toHaveLength(1);
      expect(listed[0]).toMatchObject({ id: ids.project, title: edited.title, script: { prompt: edited.script.prompt } });
      expect(vi.mocked(getSnapshot)).not.toHaveBeenCalled();
      expect(dispose).not.toHaveBeenCalled();
      expect(store.production(ids.project)).toBe(production);
      expect(calls).toEqual([]);
    } finally {
      store.dispose();
      dispose.mockRestore();
    }
  });
});
