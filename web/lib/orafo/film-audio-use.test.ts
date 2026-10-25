import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { speechCaptionId, speechClipCommand } from "./caption";
import type { PlannedCommand } from "./diff";
import { ids, snapshotFixture } from "./fixtures";
import type { Session, Snapshot } from "./types";
import type { PreparedLeasedCommand, PreparedLeasedCommandGuards } from "./projects";
import { TimelineCommandJournal } from "./timeline-command-journal";

const u = (n: number) => `e0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const commands: PlannedCommand[] = [];
const requests: PreparedLeasedCommand[] = [];
let remote: Snapshot;
vi.mock("./projects", async (original) => ({
  ...await original<typeof import("./projects")>(),
  getSnapshot: vi.fn(async () => structuredClone(remote)),
  sendCommand: vi.fn(async (_session: Session, _index: unknown, command: PlannedCommand) => {
    commands.push(structuredClone(command));
    throw new Error("音频采用不得调用通用选用命令");
  }),
  sendPreparedLeasedCommand: vi.fn(async (body: PreparedLeasedCommand, guards?: PreparedLeasedCommandGuards) => {
    expect(guards?.isCurrent?.()).not.toBe(false);
    guards?.beforePost?.();
    expect(body).toMatchObject({ workspaceId: session.workspace.id, projectId: ids.project, branchId: remote.project.branchId, actor: { kind: "user", id: session.user.id } });
    expect(body).not.toHaveProperty("editLeases");
    requests.push(structuredClone(body));
    const command: PlannedCommand = { type: body.type, payload: body.payload, entityIds: body.scope.entityIds, usageIds: body.scope.usageIds, expected: body.expectedRevisions, refetchAfter: true };
    commands.push(structuredClone(command));
    const id = String(command.payload.id);
    const revision = (command.expected[id] ?? 0) + 1;
    let before: Record<string, unknown> | undefined, after: Record<string, unknown>;
    const row = (value: object) => Object.fromEntries(Object.entries(value).map(([key, entry]) => [key.replace(/[A-Z]/g, letter => `_${letter.toLowerCase()}`), entry]));
    if (command.type === "clip.upsert") {
      const old = remote.clips?.find(clip => clip.id === id); before = old ? row(old) : undefined;
      const clip = { ...command.payload, id, revision } as NonNullable<Snapshot["clips"]>[number];
      remote.clips = [...(remote.clips ?? []).filter(old => old.id !== id), clip];
      after = row(clip);
    } else if (command.type === "caption.upsert") {
      const old = remote.captions?.find(caption => caption.id === id); before = old ? row(old) : undefined;
      const caption = { ...command.payload, id, revision } as NonNullable<Snapshot["captions"]>[number];
      remote.captions = [...(remote.captions ?? []).filter(old => old.id !== id), caption];
      after = row(caption);
    } else throw new Error(`非预期命令 ${command.type}`);
    remote.project.revision += 1;
    return { commandId: body.commandId, branchId: body.branchId, eventId: 100 + commands.length, projectRevision: remote.project.revision, revisions: { [id]: revision }, changes: [{ resourceType: command.type === "clip.upsert" ? "clip" : "caption", resourceId: id, before: before ?? null, after, fields: Object.keys(command.payload) }] };
  }),
}));

const session: Session = { role: "owner", user: { id: u(100), name: "测试", role: "owner" }, workspace: { id: u(101), name: "测试工作室", role: "owner" }, csrfToken: "test-only" };
const audioTake = u(1), audioAsset = u(2), audioTrack = u(3), videoTrack = u(4), pictureClip = u(5), otherAudioClip = u(6);
function soundSnapshot() {
  const snapshot = snapshotFixture();
  snapshot.entities.find(entity => entity.id === ids.shot1)!.properties = { shotNumber: 2, durationSeconds: 6, notes: "跟着我。", dialogueSpeakerId: ids.char1 };
  snapshot.assets.push({ id: audioAsset, mimeType: "audio/mpeg", durationMs: 1400 });
  snapshot.takes.push({ id: audioTake, entityId: ids.shot1, assetId: audioAsset, selected: false, revision: 2, createdAt: "2026-10-18T07:00:00Z", provenance: { runId: ids.runNew } });
  snapshot.tracks = [{ id: videoTrack, kind: "video", name: "画面" }, { id: audioTrack, kind: "audio", name: "声音" }];
  snapshot.clips = [
    { id: pictureClip, kind: "media", entityId: ids.shot1, takeId: ids.take, trackId: videoTrack, revision: 2, startTick: 12000, durationTick: 6000, sourceInTick: 0, timebase: 1000 },
    { id: otherAudioClip, kind: "media", entityId: ids.shot2, takeId: u(9), trackId: audioTrack, revision: 4, startTick: 1000, durationTick: 1000, sourceInTick: 300, volume: 0.7, timebase: 1000 },
  ];
  snapshot.captions = [];
  return snapshot;
}
const stores: { dispose(): void }[] = [];
async function loaded() {
  const { createStore } = await import("./store");
  const store = createStore({ session, onRemote: () => undefined, onError: () => undefined });
  stores.push(store);
  await store.load(ids.project);
  commands.length = 0;
  return store;
}

describe("film sound usage commands", () => {
  beforeEach(() => {
    commands.length = 0; requests.length = 0; remote = soundSnapshot();
    const values = new Map<string, string>();
    vi.stubGlobal("localStorage", { get length() { return values.size; }, key: (n: number) => [...values.keys()][n] ?? null, getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); }, removeItem: (key: string) => { values.delete(key); } });
  });
  afterEach(() => { for (const store of stores.splice(0)) store.dispose(); vi.unstubAllGlobals(); });

  it("creates a deterministic audio usage separate from the visual take selection", () => {
    const input = { shotId: ids.shot1, takeId: audioTake, durationMs: 1400, startTick: 12000, trackId: audioTrack };
    const command = speechClipCommand(input)!;
    expect(command.type).toBe("clip.upsert");
    expect(command.payload).toMatchObject({ entityId: ids.shot1, takeId: audioTake, trackId: audioTrack, startTick: 12000, durationTick: 1400, sourceInTick: 0, sourceTimebase: 1000, timebase: 1000, volume: 1 });
    expect(command.entityIds).toEqual([ids.shot1]);
    expect(command.usageIds).toEqual([]);
    expect(command.payload.id).not.toBe(ids.shot1);
    expect(speechClipCommand(input)!.payload.id).toBe(command.payload.id);
    expect(speechClipCommand({ ...input, shotId: ids.shot2 })!.payload.id).not.toBe(command.payload.id);
    expect(speechClipCommand({ ...input, durationMs: 0 })).toBeNull();
    expect(speechClipCommand({ ...input, takeId: "not-a-take" })).toBeNull();
    expect(speechClipCommand({ ...input, startTick: -1 })).toBeNull();
  });

  it("keeps the targeted audio usage identity, manual placement and level when replacing its sentence", () => {
    const command = speechClipCommand({ shotId: ids.shot1, takeId: audioTake, durationMs: 1400, startTick: 12000, trackId: audioTrack, existing: { id: u(7), revision: 9, startTick: 12500, volume: 0.45 } })!;
    expect(command.payload).toMatchObject({ id: u(7), startTick: 12500, volume: 0.45, durationTick: 1400 });
    expect(command.usageIds).toEqual([u(7)]);
    expect(command.expected).toEqual({ [u(7)]: 9 });
  });

  it("adopts one shot's sound as an audio clip plus caption and never clears its adopted image or another shot", async () => {
    const store = await loaded();
    const visualBefore = JSON.stringify(remote.takes.filter(take => take.selected));
    const pictureBefore = structuredClone(remote.clips!.find(clip => clip.id === pictureClip));
    const otherBefore = structuredClone(remote.clips!.find(clip => clip.id === otherAudioClip));
    expect(await store.adoptSpeech(ids.project, ids.shot1, audioTake)).toBe("caption");
    expect(commands.map(command => command.type)).toEqual(["clip.upsert", "caption.upsert"]);
    expect(new Set(requests.map(request => request.commandId)).size).toBe(2);
    const journal = new TimelineCommandJournal({ workspaceId: session.workspace.id, actorId: session.user.id, projectId: ids.project, branchId: remote.project.branchId });
    expect(journal.entries()).toHaveLength(2);
    expect(journal.entries().every(op => op.state === "accepted" && requests.some(request => request.commandId === op.id))).toBe(true);
    const [sound, caption] = commands;
    expect(sound.payload).toMatchObject({ entityId: ids.shot1, takeId: audioTake, trackId: audioTrack, startTick: 12000, durationTick: 1400 });
    expect(caption.payload).toMatchObject({ id: speechCaptionId(ids.shot1), startTick: 12000, endTick: 13400, text: "跟着我。" });
    expect(JSON.stringify(remote.takes.filter(take => take.selected))).toBe(visualBefore);
    expect(remote.takes.find(take => take.id === ids.take)!.selected).toBe(true);
    expect(remote.takes.find(take => take.id === audioTake)!.selected).toBe(false);
    expect(remote.clips!.find(clip => clip.id === pictureClip)).toEqual(pictureBefore);
    expect(remote.clips!.find(clip => clip.id === otherAudioClip)).toEqual(otherBefore);
    expect(commands.some(command => command.type === "take.select" || command.type === "take.clear")).toBe(false);
  });

  it("does not borrow another shot's audio candidate or create captions from a missing media duration", async () => {
    const store = await loaded();
    expect(await store.adoptSpeech(ids.project, ids.shot2, audioTake)).toBe("missing");
    expect(commands).toEqual([]);
    remote.assets.find(asset => asset.id === audioAsset)!.durationMs = undefined;
    expect(await store.adoptSpeech(ids.project, ids.shot1, audioTake)).toBe("no-duration");
    expect(commands).toEqual([]);
    remote.assets.find(asset => asset.id === audioAsset)!.durationMs = 1400;
    remote.takes.find(take => take.id === audioTake)!.status = "rejected";
    expect(await store.adoptSpeech(ids.project, ids.shot1, audioTake)).toBe("missing");
    expect(commands).toEqual([]);
  });

  it("keeps subtitles aligned to the existing manually moved sound usage", async () => {
    const existing = speechClipCommand({ shotId: ids.shot1, takeId: audioTake, durationMs: 1400, startTick: 12500, trackId: audioTrack })!;
    remote.clips!.push({ ...existing.payload, id: String(existing.payload.id), revision: 8, volume: 0.45 } as NonNullable<Snapshot["clips"]>[number]);
    const store = await loaded();
    expect(await store.adoptSpeech(ids.project, ids.shot1, audioTake)).toBe("caption");
    expect(commands[0].payload).toMatchObject({ id: existing.payload.id, startTick: 12500, volume: 0.45 });
    expect(commands[1].payload).toMatchObject({ startTick: 12500, endTick: 13900 });
  });

  it("refuses an overlong spoken line instead of silently extending it into the next picture", async () => {
    remote.assets.find(asset => asset.id === audioAsset)!.durationMs = 7000;
    const store = await loaded();
    expect(await store.adoptSpeech(ids.project, ids.shot1, audioTake)).not.toBe("caption");
    expect(commands).toEqual([]);
  });
});
