import { beforeEach, describe, expect, it, vi } from "vitest";
import { boardId, ids, snapshotFixture } from "./fixtures";
import type { Session, Snapshot } from "./types";
import type { WorkspaceAsset } from "./workspace-assets";
import { libraryAssetSourceProject, loadLibrarySnapshot } from "./media-library";
import { snapshotReferences } from "./mapping";
import { PROJECT_REFERENCE_NAME, projectAssetBindings } from "./project-asset-references";
import { assertCurrentProjectReferences, loadProjectAssetLibrary, openProjectAssetCanvas, projectAssetReferenceId, projectLibraryHash, projectLibraryHashId, recoverProjectAssetOperations, removeProjectAssetReference, setProjectAssetReference , projectAssetLibraryEntryHash} from "./project-asset-library";
import { inspectAnchorOperation, listAnchorOperations, submitAnchorCommand, type ReferenceBindingRow } from "./workspace-anchors";
import { ProjectProduction, type ProductionDeps } from "./production";

vi.mock("./media-library", async original => ({ ...await original<typeof import("./media-library")>(), loadLibrarySnapshot: vi.fn() }));
vi.mock("./workspace-anchors", () => ({ inspectAnchorOperation: vi.fn(), listAnchorOperations: vi.fn(() => []), submitAnchorCommand: vi.fn() }));

const session = { user: { id: ids.char1 }, workspace: { id: ids.char2 }, role: "owner" } as Session;
let snapshot: Snapshot;
const picked = (): WorkspaceAsset => ({ id: `take:${ids.takeUpload}`, cardId: ids.shot1, assetId: ids.assetUpload, takeId: ids.takeUpload, title: "原件", kind: "reference", media: "image", url: `/api/v1/assets/${ids.assetUpload}/file`, adopted: false });
const binding = (): ReferenceBindingRow => ({ id: ids.note, revision: 3, spec: { sourceEntityId: ids.shot1, sourceRevision: 1, takeId: ids.takeUpload, role: "object", versionPolicy: "fixed", status: "confirmed", polarity: "include", origin: "manual", priority: 50, explanation: "", name: `${PROJECT_REFERENCE_NAME}原件`, range: { kind: "whole" } }, sourceSnapshot: { entityId: ids.shot1, entityRevision: 1, takeId: ids.takeUpload, asset: { id: ids.assetUpload } } });
const input = () => ({ session, projectId: ids.project, branchId: ids.branch, asset: picked(), enabled: true });

beforeEach(() => {
  snapshot = snapshotFixture();
  snapshot.entities.find(row => row.id === ids.shot1)!.revision = 1;
  snapshot.takes.find(row => row.id === ids.takeUpload)!.selected = false;
  snapshot.assets.find(row => row.id === ids.assetUpload)!.mimeType = "image/png";
  snapshot.referenceBindings = [];
  vi.mocked(loadLibrarySnapshot).mockReset().mockImplementation(async () => snapshot);
  vi.mocked(submitAnchorCommand).mockReset().mockImplementation(async (_ctx, command) => {
    if (command.type === "reference.delete") {
      const row = snapshot.referenceBindings?.find(row => row.id === command.payload.id);
      if (row) { row.spec.status = "removed"; row.revision++; }
    }
    if (command.type === "board.item.delete") snapshot.boardItems = snapshot.boardItems.filter(row => row.id !== command.payload.id);
    return { commandId: ids.run, projectRevision: 2, revisions: {} };
  });
  vi.mocked(listAnchorOperations).mockReset().mockReturnValue([]);
  vi.mocked(inspectAnchorOperation).mockReset().mockResolvedValue("已查询");
});

describe("project-scoped original material library", () => {
  it("persists only selected project identity in the route and rejects arbitrary paths", () => {
    expect(projectLibraryHash()).toBe("#assets");
    expect(projectLibraryHashId(projectLibraryHash(ids.project))).toBe(ids.project);
    expect(projectLibraryHashId("#assets/../../other")).toBeNull();
    expect(projectLibraryHashId("#editor/" + ids.project)).toBeNull();
  });
  
  it("keeps a fixed project-material entry hash distinct from studio #assets", () => {
    expect(projectAssetLibraryEntryHash()).toBe("#assets/");
    expect(projectAssetLibraryEntryHash("")).toBe("#assets/");
    expect(projectAssetLibraryEntryHash("not-a-uuid")).toBe("#assets/");
    expect(projectAssetLibraryEntryHash(ids.project)).toBe(projectLibraryHash(ids.project));
    expect(projectLibraryHashId("#assets/")).toBe("");
  });

  it("does not aggregate or fetch an unselected project", async () => {
    await expect(loadProjectAssetLibrary(ids.project, [])).rejects.toThrow("有权查看");
    expect(loadLibrarySnapshot).not.toHaveBeenCalled();
    const loaded = await loadProjectAssetLibrary(ids.project, [ids.project]);
    expect(loadLibrarySnapshot).toHaveBeenCalledTimes(1);
    expect(loaded.snapshot).toBe(snapshot);
    expect(loaded.candidates[ids.shot1].some(row => row.assetId === ids.assetUpload && row.takeId === ids.takeUpload)).toBe(true);
    expect(submitAnchorCommand).not.toHaveBeenCalled();
  });
  it("checks the returned source project instead of accepting a mixed snapshot", async () => {
    snapshot.project.id = ids.char1;
    await expect(loadProjectAssetLibrary(ids.project, [ids.project])).rejects.toThrow("来源项目");
  });
  it("rejects a late old-account read after switching to the next account scope", async () => {
    let finish!: (value: Snapshot) => void;
    let scope = "workspace-a:user-a";
    vi.mocked(loadLibrarySnapshot).mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
    const old = loadProjectAssetLibrary(ids.project, [ids.project], () => scope === "workspace-a:user-a");
    scope = "workspace-b:user-b";
    const current = structuredClone(snapshot); current.project.id = ids.char2;
    vi.mocked(loadLibrarySnapshot).mockResolvedValueOnce(current);
    const next = await loadProjectAssetLibrary(ids.char2, [ids.char2], () => scope === "workspace-b:user-b");
    finish(snapshot);
    await expect(old).rejects.toThrow("已切换");
    expect(next.project.id).toBe(ids.char2);
    expect(submitAnchorCommand).not.toHaveBeenCalled();
  });
});

describe("same original asset to explicit fixed project reference", () => {
  it("keeps the actual owning project visible and refuses a new global binding for a foreign original", async () => {
    Object.assign(snapshot.assets.find(row => row.id === ids.assetUpload)!, { projectId: ids.hidden });
    expect(libraryAssetSourceProject(snapshot, ids.assetUpload)).toBe(ids.hidden);
    const loaded = await loadProjectAssetLibrary(ids.project, [ids.project]);
    expect(loaded.candidates[ids.shot1].some(row => row.assetId === ids.assetUpload)).toBe(true);
    await expect(setProjectAssetReference(input())).rejects.toThrow("不能设为子工程全局参考");
    expect(submitAnchorCommand).not.toHaveBeenCalled();
    expect(snapshot.assets.find(row => row.id === ids.assetUpload)).toBeTruthy();
  });

  it("still allows explicit removal of an old foreign global binding without changing its original", async () => {
    Object.assign(snapshot.assets.find(row => row.id === ids.assetUpload)!, { projectId: ids.hidden });
    snapshot.referenceBindings = [binding()];
    const asset = structuredClone(snapshot.assets.find(row => row.id === ids.assetUpload));
    await setProjectAssetReference({ ...input(), enabled: false });
    expect(vi.mocked(submitAnchorCommand).mock.calls.map(([, command]) => command.type)).toContain("reference.delete");
    expect(vi.mocked(submitAnchorCommand).mock.calls.map(([, command]) => command.type)).not.toContain("reference.bind");
    expect(snapshot.assets.find(row => row.id === ids.assetUpload)).toEqual(asset);
  });
  it("binds the native Asset/Take without selecting, uploading again, or creating a Run", async () => {
    const before = JSON.stringify(snapshot);
    await setProjectAssetReference(input());
    expect(submitAnchorCommand).toHaveBeenCalledTimes(1);
    const [ctx, command] = vi.mocked(submitAnchorCommand).mock.calls[0];
    expect(ctx).toMatchObject({ session, projectId: ids.project, branchId: ids.branch });
    expect(command).toMatchObject({ type: "reference.bind", targetId: ids.shot1, expected: { [ids.shot1]: 1 }, payload: { spec: { sourceEntityId: ids.shot1, takeId: ids.takeUpload, sourceRevision: 1, versionPolicy: "fixed", status: "confirmed", origin: "manual", role: "object" } } });
    expect(command.payload.spec).not.toHaveProperty("assetId");
    expect(JSON.stringify(snapshot)).toBe(before);
    expect(snapshot.takes.find(row => row.id === ids.takeUpload)?.selected).toBe(false);
  });
  it("uses the same source identity across two simultaneous bind attempts", async () => {
    await Promise.all([setProjectAssetReference(input()), setProjectAssetReference(input())]);
    const writes = vi.mocked(submitAnchorCommand).mock.calls.map(([, command]) => command);
    expect(writes).toHaveLength(2);
    expect(writes[0].payload.id).toBe(writes[1].payload.id);
    expect(writes[0].payload.id).toBe(await projectAssetReferenceId(ids.project, ids.branch, ids.shot1));
    expect(await projectAssetReferenceId(ids.project, ids.branch, ids.shot2)).not.toBe(writes[0].payload.id);
  });
  it("reuses a removed stable binding slot with its current CAS revision", async () => {
    const removed = binding(); removed.id = await projectAssetReferenceId(ids.project, ids.branch, ids.shot1); removed.spec.status = "removed";
    snapshot.referenceBindings = [removed];
    await setProjectAssetReference(input());
    expect(vi.mocked(submitAnchorCommand).mock.calls[0][1]).toMatchObject({ type: "reference.update", expected: { [removed.id]: 3 }, payload: { id: removed.id, spec: { status: "confirmed", takeId: ids.takeUpload } } });
  });
  it("projects a confirmed binding into the existing image references after refresh", () => {
    snapshot.referenceBindings = [binding()];
    expect(snapshotReferences(snapshot)).toContainEqual({ entityId: ids.shot1, takeId: ids.takeUpload, assetId: ids.assetUpload, url: `/api/v1/assets/${ids.assetUpload}/file` });
    const refreshed = JSON.parse(JSON.stringify(snapshot)) as Snapshot;
    expect(snapshotReferences(refreshed)).toEqual(snapshotReferences(snapshot));
    (refreshed.referenceBindings![0] as ReturnType<typeof binding>).spec.status = "removed";
    expect(snapshotReferences(refreshed).some(row => row.assetId === ids.assetUpload)).toBe(false);
  });
  it("updates the original Production reference view on refresh without adopting or running", () => {
    const api = { createImageRun: vi.fn(), listRuns: vi.fn(), cancelRun: vi.fn(), resumeRun: vi.fn() } as ProductionDeps["api"];
    const production = new ProjectProduction({ projectId: ids.project, branchId: ids.branch, api, refresh: vi.fn(), ensure: vi.fn(), storage: { getItem: () => null, setItem: vi.fn() } });
    snapshot.referenceBindings = [binding()];
    production.setSnapshot(snapshot);
    expect(production.references().some(row => row.assetId === ids.assetUpload && row.takeId === ids.takeUpload)).toBe(true);
    expect(production.card(ids.shot1).candidates.find(row => row.takeId === ids.takeUpload)?.selected).toBe(false);
    snapshot.referenceBindings = [];
    production.setSnapshot(structuredClone(snapshot));
    expect(production.references().some(row => row.assetId === ids.assetUpload)).toBe(false);
    expect(api.createImageRun).not.toHaveBeenCalled();
    production.dispose();
  });
  it("does not use proposed, target-specific, mismatched or unrelated bindings", () => {
    for (const patch of [{ spec: { ...binding().spec, status: "proposed" } }, { spec: { ...binding().spec, targetEntityId: ids.shot2 } }, { spec: { ...binding().spec, name: "其他领域引用" } }, { sourceSnapshot: { takeId: ids.take, asset: { id: ids.assetUpload } } }]) {
      snapshot.referenceBindings = [{ ...binding(), ...patch }] as ReferenceBindingRow[];
      expect(projectAssetBindings(snapshot)).toEqual([]);
      expect(snapshotReferences(snapshot).some(row => row.assetId === ids.assetUpload)).toBe(false);
    }
  });
  it("rejects changed branch, foreign Take, and unsupported bytes before mutation", async () => {
    await expect(setProjectAssetReference({ ...input(), branchId: ids.char1 })).rejects.toThrow("方案已切换");
    await expect(setProjectAssetReference({ ...input(), asset: { ...picked(), assetId: ids.assetRef } })).rejects.toThrow("原件和版本");
    snapshot.assets.find(row => row.id === ids.assetUpload)!.mimeType = "image/gif";
    await expect(setProjectAssetReference(input())).rejects.toThrow("PNG 或 JPEG");
    expect(submitAnchorCommand).not.toHaveBeenCalled();
  });
  it("retains the original binding identity when replacing its fixed source version", async () => {
    snapshot.referenceBindings = [binding()];
    snapshot.takes.push({ id: ids.char2, entityId: ids.shot1, assetId: ids.asset, selected: false, revision: 1, createdAt: "2026-10-23T00:00:00Z" });
    await setProjectAssetReference({ ...input(), asset: { ...picked(), takeId: ids.char2, assetId: ids.asset } });
    expect(vi.mocked(submitAnchorCommand).mock.calls[0][1]).toMatchObject({ type: "reference.update", expected: { [ids.note]: 3 }, payload: { id: ids.note, spec: { takeId: ids.char2 } } });
  });
  it("treats an already matching server binding as a read, and removes through the original command", async () => {
    snapshot.referenceBindings = [binding()];
    await setProjectAssetReference(input());
    expect(submitAnchorCommand).not.toHaveBeenCalled();
    expect(await removeProjectAssetReference(session, ids.project, ids.branch, ids.shot1)).toBe(true);
    expect(vi.mocked(submitAnchorCommand).mock.calls[0][1]).toMatchObject({ type: "reference.delete", expected: { [ids.note]: 3 }, payload: { id: ids.note } });
  });
  it("removes every pre-existing duplicate through its own CAS and verifies the fresh empty source", async () => {
    snapshot.referenceBindings = [binding(), { ...binding(), id: ids.char1, revision: 7 }];
    await expect(setProjectAssetReference(input())).rejects.toThrow("重复参考");
    await setProjectAssetReference({ ...input(), enabled: false });
    const writes = vi.mocked(submitAnchorCommand).mock.calls.map(([, command]) => command);
    expect(writes).toHaveLength(2);
    expect(writes[0]).toMatchObject({ type: "reference.delete", payload: { id: ids.note }, expected: { [ids.note]: 3 } });
    expect(writes[1]).toMatchObject({ type: "reference.delete", payload: { id: ids.char1 }, expected: { [ids.char1]: 7 } });
    expect(snapshotReferences(snapshot).some(row => row.assetId === ids.assetUpload)).toBe(false);
  });
  it("does not report complete removal when another binding remains in the fresh result", async () => {
    snapshot.referenceBindings = [binding()];
    vi.mocked(submitAnchorCommand).mockImplementationOnce(async () => ({ commandId: ids.run, projectRevision: 2, revisions: {} }));
    await expect(removeProjectAssetReference(session, ids.project, ids.branch, ids.shot1)).rejects.toThrow("尚未全部解除");
  });
  it("gives an explicit binding precedence and removes the legacy reference to the same original too", async () => {
    snapshot.referenceBindings = [binding()];
    snapshot.takes.find(row => row.id === ids.takeRef)!.assetId = ids.assetUpload;
    for (const asset of snapshot.assets) asset.sha256 = "a".repeat(64);
    (snapshot.referenceBindings[0].sourceSnapshot as { asset: { sha256?: string } }).asset.sha256 = "a".repeat(64);
    expect(snapshotReferences(snapshot)).toHaveLength(1);
    expect(snapshotReferences(snapshot)[0].sourceVersion?.bindingId).toBe(ids.note);
    await removeProjectAssetReference(session, ids.project, ids.branch, ids.shot1);
    expect(snapshotReferences(snapshot)).toEqual([]);
    expect(vi.mocked(submitAnchorCommand).mock.calls[1][1]).toMatchObject({ type: "board.item.delete", payload: { id: boardId(ids.reference) }, expected: { [boardId(ids.reference)]: 1 } });
    expect(snapshot.takes.find(row => row.id === ids.takeRef)?.selected).toBe(true);
    expect(snapshot.assets.some(row => row.id === ids.assetUpload)).toBe(true);
  });
  it("queries an unknown reference operation without submitting a new mutation", async () => {
    const original = { id: ids.run, type: "reference.bind", kind: "command", state: "unknown", projectId: ids.project, branchId: ids.branch, targetId: ids.shot1, createdAt: 1, request: {} } as const;
    vi.mocked(listAnchorOperations).mockReturnValue([original]);
    expect(await recoverProjectAssetOperations(session, ids.project, ids.branch)).toBe(1);
    expect(inspectAnchorOperation).toHaveBeenCalledWith({ session, projectId: ids.project, branchId: ids.branch }, original);
    expect(submitAnchorCommand).not.toHaveBeenCalled();
  });
});

describe("fresh source check before sending confirmed project references", () => {
  const prepare = () => {
    for (const asset of snapshot.assets) asset.sha256 = "a".repeat(64);
    snapshot.referenceBindings = [binding()];
    (snapshot.referenceBindings[0].sourceSnapshot as { asset: { sha256?: string } }).asset.sha256 = "a".repeat(64);
    return structuredClone(snapshotReferences(snapshot));
  };
  it("checks all original legacy and fixed references with hashes and exact binding versions", async () => {
    const refs = prepare();
    expect(refs).toHaveLength(2);
    expect(refs.find(row => row.assetId === ids.assetUpload)?.sourceVersion).toMatchObject({ entityRevision: 1, takeRevision: 1, sha256: "a".repeat(64), bindingId: ids.note, bindingRevision: 3 });
    expect(refs.find(row => row.assetId === ids.assetRef)?.sourceVersion).toMatchObject({ entityRevision: 1, takeRevision: 2, sha256: "a".repeat(64) });
    await expect(assertCurrentProjectReferences(ids.project, ids.branch, refs)).resolves.toBeUndefined();
    expect(submitAnchorCommand).not.toHaveBeenCalled();
  });
  it("refuses removal, binding updates, original changes and missing source versions", async () => {
    const baseline = structuredClone(snapshot);
    const mutations: ((s: Snapshot) => void)[] = [
      s => { s.referenceBindings = []; },
      s => { s.referenceBindings![0].revision += 1; },
      s => { s.referenceBindings![0].spec.status = "removed"; },
      s => { s.assets.find(row => row.id === ids.assetUpload)!.sha256 = "b".repeat(64); },
      s => { (s.referenceBindings![0].sourceSnapshot as { asset: { sha256?: string } }).asset.sha256 = "b".repeat(64); },
      s => { s.takes.find(row => row.id === ids.takeUpload)!.status = "rejected"; },
      s => { s.takes.find(row => row.id === ids.takeRef)!.selected = false; },
      s => { s.boardItems.find(row => row.entityId === ids.reference)!.revision += 1; },
      s => { s.entities.find(row => row.id === ids.shot1)!.revision += 1; },
      s => { delete s.assets.find(row => row.id === ids.assetRef)!.sha256; },
    ];
    for (const mutate of mutations) {
      snapshot = structuredClone(baseline);
      const refs = prepare();
      mutate(snapshot);
      await expect(assertCurrentProjectReferences(ids.project, ids.branch, refs)).rejects.toThrow(/变化|缺少/);
    }
    const refs = prepare();
    delete refs[0].sourceVersion;
    await expect(assertCurrentProjectReferences(ids.project, ids.branch, refs)).rejects.toThrow("缺少");
    expect(submitAnchorCommand).not.toHaveBeenCalled();
  });
  it("refuses changed project/branch or revoked permissions without a write or retry", async () => {
    const refs = prepare();
    await expect(assertCurrentProjectReferences(ids.project, ids.char1, refs)).rejects.toThrow("权限已变化");
    snapshot.project.id = ids.char1;
    await expect(assertCurrentProjectReferences(ids.project, ids.branch, refs)).rejects.toThrow("权限已变化");
    vi.mocked(loadLibrarySnapshot).mockRejectedValueOnce(new Error("403 permission denied"));
    await expect(assertCurrentProjectReferences(ids.project, ids.branch, refs)).rejects.toThrow("403");
    expect(submitAnchorCommand).not.toHaveBeenCalled();
  });
  it("rejects a fourth reference explicitly before fetching or dispatching", async () => {
    const refs = prepare();
    await expect(assertCurrentProjectReferences(ids.project, ids.branch, [...refs, ...refs])).rejects.toThrow("超过3张");
    expect(loadLibrarySnapshot).not.toHaveBeenCalled();
    expect(submitAnchorCommand).not.toHaveBeenCalled();
  });
});

describe("opening a library project stays within its selected route generation", () => {
  it.each(["refresh", "load"])("does not open the previous project when %s finishes after a source switch", async stage => {
    let finish!: () => void;
    const wait = new Promise<void>(resolve => { finish = resolve; });
    let current = true;
    const project = (await loadProjectAssetLibrary(ids.project, [ids.project])).project;
    const store = { refresh: vi.fn(async () => { if (stage === "refresh") await wait; }), load: vi.fn(async () => { if (stage === "load") await wait; return project; }) };
    const opened = vi.fn();
    const opening = openProjectAssetCanvas(store, ids.project, () => current, opened);
    await Promise.resolve();
    current = false;
    finish();
    await expect(opening).rejects.toThrow("已切换");
    expect(opened).not.toHaveBeenCalled();
    if (stage === "refresh") expect(store.load).not.toHaveBeenCalled();
    const next = { ...project, id: ids.char2 };
    await openProjectAssetCanvas({ refresh: vi.fn(), load: vi.fn(async () => next) }, ids.char2, () => true, opened);
    expect(opened).toHaveBeenCalledExactlyOnceWith(next);
  });
});
