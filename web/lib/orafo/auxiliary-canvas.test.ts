import { beforeEach, describe, expect, it, vi } from "vitest";
import { collectGraph } from "@/lib/studio";
import { auxiliaryDragPosition, auxiliaryMoveCommand, collectAuxiliaryNodes, collectAuxiliaryReferenceLines, submitAuxiliaryMove } from "./auxiliary-canvas";
import { boardId, ids, snapshotFixture, withPoster } from "./fixtures";
import { snapshotToProject } from "./mapping";
import { getSnapshot, sendCommand } from "./projects";
import type { Session, Snapshot } from "./types";
import type { ReferenceBindingRow } from "./workspace-anchors";

vi.mock("./projects", () => ({ getSnapshot: vi.fn(), sendCommand: vi.fn() }));
const session: Session = { role: "owner", csrfToken: "test", user: { id: ids.char1, name: "测试", role: "owner" }, workspace: { id: ids.char2, name: "测试", role: "owner" } };
function placed(type = "prop", id = ids.note) {
  const snapshot = snapshotFixture();
  snapshot.entities = snapshot.entities.filter(entity => entity.id !== id);
  snapshot.entities.push({ id, type, title: "旧信封", content: "邮戳仍然清晰", properties: {}, revision: 3 });
  snapshot.boardItems.push({ id: boardId(id), entityId: id, x: 850, y: 75, width: 270, height: 250, revision: 7 });
  return snapshot;
}
function ownTake(snapshot: Snapshot, selected = false, assetId = ids.asset) {
  snapshot.takes.push({ id: ids.run, entityId: ids.note, assetId, selected, revision: 2, createdAt: "2026-10-16T00:00:00Z" });
}
function binding(id: string, sourceEntityId: string, targetEntityId: string, status = "confirmed"): ReferenceBindingRow {
  return { id, revision: 2, sourceEntityId, targetEntityId, spec: { sourceEntityId, targetEntityId, name: "道具参考", role: "reference", versionPolicy: "current", sourceRevision: 3, polarity: "include", origin: "manual", status: status as "confirmed", explanation: "仅保存参考关系", priority: 1, range: { kind: "whole" } } };
}
beforeEach(() => { vi.mocked(sendCommand).mockReset(); vi.mocked(getSnapshot).mockReset(); });

describe("placed native auxiliary canvas", () => {
  it("excludes legacy hidden uploads, unplaced images, notes and the ordinary graph cards", () => {
    const snapshot = withPoster(snapshotFixture());
    expect(collectAuxiliaryNodes(snapshot)).toEqual([]);
    snapshot.boardItems.push({ id: boardId(ids.note), entityId: ids.note, x: 10, y: 10, revision: 1 });
    expect(collectAuxiliaryNodes(snapshot)).toEqual([]);
  });
  it("shows real-position library text references even when they carry the legacy upload tag", () => {
    const snapshot = snapshotFixture();
    snapshot.entities.find(entity => entity.id === ids.reference)!.content = "参考文献原文";
    const row = snapshot.boardItems.find(item => item.entityId === ids.reference)!; row.x = 940; row.y = 100;
    snapshot.takes = snapshot.takes.filter(take => take.entityId !== ids.reference);
    const nodes = collectAuxiliaryNodes(snapshot);
    expect(nodes).toHaveLength(1);
    expect(nodes[0]).toMatchObject({ id: ids.reference, type: "reference", description: "参考文献原文", position: { x: 940, y: 100 }, anchor: false });
    expect(nodes[0].media).toBeUndefined();
  });
  it("hides exactly the legacy sentinel rather than every negative coordinate", () => {
    const snapshot = snapshotFixture();
    snapshot.boardItems.find(item => item.entityId === ids.reference)!.x = -100;
    expect(collectAuxiliaryNodes(snapshot).map(node => node.id)).toEqual([ids.reference]);
  });
  it.each(["prop", "reference", "audio", "video", "image"])("projects the actual placed %s with board identity and geometry", type => {
    const node = collectAuxiliaryNodes(placed(type))[0];
    expect(node).toMatchObject({ id: ids.note, type, boardItemId: boardId(ids.note), boardItemRevision: 7, width: 270, height: 250, position: { x: 850, y: 75 } });
  });
  it("prefers an adopted own take over a newer real candidate and preserves real asset metadata", () => {
    const snapshot = placed(); ownTake(snapshot, true);
    snapshot.assets.find(asset => asset.id === ids.asset)!.width = 864;
    snapshot.assets.find(asset => asset.id === ids.asset)!.height = 1536;
    snapshot.takes.push({ id: ids.runNew, entityId: ids.note, assetId: ids.assetNew, selected: false, revision: 1, createdAt: "2026-10-17T00:00:00Z" });
    expect(collectAuxiliaryNodes(snapshot)[0].media).toMatchObject({ kind: "image", adopted: true, take: { id: ids.run, entityId: ids.note }, asset: { id: ids.asset, width: 864, height: 1536 }, url: `/api/v1/assets/${ids.asset}/file` });
  });
  it("previews the newest real candidate without mutating adoption or issuing a command", () => {
    const snapshot = placed(); ownTake(snapshot);
    snapshot.takes.push({ id: ids.runNew, entityId: ids.note, assetId: ids.assetNew, selected: false, revision: 1, createdAt: "2026-10-17T00:00:00Z" });
    const original = JSON.stringify(snapshot);
    expect(collectAuxiliaryNodes(snapshot)[0].media).toMatchObject({ adopted: false, take: { id: ids.runNew, selected: false }, asset: { id: ids.assetNew } });
    expect(JSON.stringify(snapshot)).toBe(original); expect(sendCommand).not.toHaveBeenCalled();
  });
  it("rejects foreign, rejected, missing-asset and incompatible takes", () => {
    const snapshot = placed("audio");
    // Existing selected image belongs to another entity and must never leak in.
    expect(collectAuxiliaryNodes(snapshot)[0].media).toBeUndefined();
    ownTake(snapshot, true); // Own image is still incompatible with audio.
    snapshot.takes.push({ id: ids.runNew, entityId: ids.note, assetId: "missing", selected: true, revision: 1, createdAt: "2026-10-17T00:00:00Z" });
    snapshot.assets.push({ id: "audio-asset", mimeType: "audio/wav", durationMs: 4300 });
    snapshot.takes.push({ id: "rejected-take", entityId: ids.note, assetId: "audio-asset", selected: true, status: "rejected", revision: 1, createdAt: "2026-10-18T00:00:00Z" });
    expect(collectAuxiliaryNodes(snapshot)[0].media).toBeUndefined();
    snapshot.takes.push({ id: "real-audio", entityId: ids.note, assetId: "audio-asset", selected: false, revision: 1, createdAt: "2026-10-16T00:00:00Z" });
    expect(collectAuxiliaryNodes(snapshot)[0].media).toMatchObject({ kind: "audio", adopted: false, asset: { id: "audio-asset", durationMs: 4300 } });
  });
  it("opens every native prop and the specifically tagged pose and voice anchors", () => {
    expect(collectAuxiliaryNodes(placed())[0].anchor).toBe(true);
    for (const [type, tag] of [["reference", "orafo:anchor:pose"], ["audio", "orafo:anchor:voice"]]) {
      const snapshot = placed(type); expect(collectAuxiliaryNodes(snapshot)[0].anchor).toBe(false);
      snapshot.entities.find(entity => entity.id === ids.note)!.properties = { tags: [tag] };
      expect(collectAuxiliaryNodes(snapshot)[0].anchor).toBe(true);
    }
  });
});

describe("actual confirmed reference lines", () => {
  it("uses saved referenceBindings and placed actual endpoints, including the existing graph", () => {
    const snapshot = placed() as Snapshot & { referenceBindings: ReferenceBindingRow[] };
    snapshot.referenceBindings = [binding("valid", ids.note, ids.shot1), binding("removed", ids.note, ids.shot2, "removed"), binding("proposal", ids.note, ids.shot2, "proposed"), binding("missing", ids.note, "missing"), binding("hidden", ids.reference, ids.shot1)];
    const targets = collectGraph(snapshotToProject(snapshot).project);
    const lines = collectAuxiliaryReferenceLines(snapshot, collectAuxiliaryNodes(snapshot), targets);
    expect(lines.map(line => line.id)).toEqual(["valid"]);
    expect(lines[0]).toMatchObject({ sourceId: ids.note, targetId: ids.shot1, from: { x: 985, y: 325 } });
    snapshot.boardItems = snapshot.boardItems.filter(item => item.entityId !== ids.shot1);
    expect(collectAuxiliaryReferenceLines(snapshot, collectAuxiliaryNodes(snapshot), targets)).toEqual([]);
  });
  it("does not draw ordinary graph relations or a binding with conflicting endpoint identity", () => {
    const snapshot = placed() as Snapshot & { referenceBindings: ReferenceBindingRow[] };
    const targets = collectGraph(snapshotToProject(snapshot).project);
    expect(collectAuxiliaryReferenceLines(snapshot, collectAuxiliaryNodes(snapshot), targets)).toEqual([]);
    snapshot.referenceBindings = [{ ...binding("conflict", ids.note, ids.shot1), targetEntityId: ids.shot2 }];
    expect(collectAuxiliaryReferenceLines(snapshot, collectAuxiliaryNodes(snapshot), targets)).toEqual([]);
  });
});

describe("revision-bound auxiliary dragging", () => {
  it("converts client displacement into board coordinates at the current zoom", () => {
    expect(auxiliaryDragPosition({ x: 850, y: 75 }, { x: 50, y: -20 }, 50)).toEqual({ x: 950, y: 35 });
    expect(auxiliaryDragPosition({ x: 850, y: 75 }, { x: 50, y: -20 }, 200)).toEqual({ x: 875, y: 65 });
  });
  it("starts one board.move immediately with the known board revision and no preceding GET or adoption", async () => {
    const snapshot = placed(); const node = collectAuxiliaryNodes(snapshot)[0];
    let resolve!: (value: any) => void;
    vi.mocked(sendCommand).mockImplementation(() => new Promise(done => { resolve = done; }));
    const pending = submitAuxiliaryMove(session, snapshot, node, { x: 990, y: 80 });
    expect(sendCommand).toHaveBeenCalledOnce(); expect(getSnapshot).not.toHaveBeenCalled();
    expect(vi.mocked(sendCommand).mock.calls[0][2]).toEqual({ type: "board.move", payload: { items: [{ id: boardId(ids.note), x: 990, y: 80 }] }, entityIds: [ids.note], expected: { [boardId(ids.note)]: 7 }, refetchAfter: true });
    resolve({ commandId: "move", projectRevision: 10, revisions: { [boardId(ids.note)]: 8 } }); await pending;
    expect(sendCommand).toHaveBeenCalledOnce();
  });
  it("never retries an unknown network result", async () => {
    const snapshot = placed(); const node = collectAuxiliaryNodes(snapshot)[0];
    vi.mocked(sendCommand).mockRejectedValue(new Error("connection lost"));
    await expect(submitAuxiliaryMove(session, snapshot, node, { x: 990, y: 80 })).rejects.toThrow("connection lost");
    expect(sendCommand).toHaveBeenCalledOnce(); expect(getSnapshot).not.toHaveBeenCalled();
  });
  it("refuses a missing or stale board revision without sending a write", async () => {
    const snapshot = placed(); const node = collectAuxiliaryNodes(snapshot)[0];
    expect(auxiliaryMoveCommand({ ...node, boardItemRevision: 0 }, { x: 1, y: 2 })).toBeNull();
    snapshot.boardItems.find(item => item.id === node.boardItemId)!.revision = 8;
    await expect(submitAuxiliaryMove(session, snapshot, node, { x: 1, y: 2 })).rejects.toThrow("位置版本已变化");
    expect(sendCommand).not.toHaveBeenCalled();
  });
});
