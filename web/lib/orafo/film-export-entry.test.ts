import { describe, expect, it, vi } from "vitest";
import { createHttp } from "./http";
import { prepareFilmExport } from "./film-export";
import { FilmExportJournal, filmExportStorageKey, requireSettledTimelineForExport, startJournaledFilmExport } from "./film-export-entry";
import { TimelineCommandJournal } from "./timeline-command-journal";

const ids = Array.from({ length: 6 }, (_, i) => `00000000-0000-4000-8000-${String(i + 1).padStart(12, "0")}`);
const [projectId, branchId, exportId, actorId, workspaceId] = ids;
const scope = { projectId, branchId, actorId, workspaceId };
function memory() { const rows = new Map<string, string>(); return { rows, getItem: (key: string) => rows.get(key) ?? null, setItem: (key: string, value: string) => { rows.set(key, value); }, removeItem: (key: string) => { rows.delete(key); } }; }
async function prepared() {
  const response = { scope: { userId: actorId, workspaceId }, checkedAt: "2026-10-25T08:00:00Z", plan: { schemaVersion: 2, compilerVersion: "orafo-render-plan-v2", planDigest: "a".repeat(64), scope: { projectId, workspaceId, branchId, projectRevision: 8 }, executionProfile: { id: "ffmpeg-timeline-v2" }, output: { mode: "final", width: 1920, height: 1080, frameCount: 100, timebase: 1000, programDurationTick: 4000, outputDurationTick: 4000, videoCodec: "h264", container: "mp4" }, placeholders: [], captions: [], visuals: [{ frameStart: 0, frameEndExclusive: 100 }] } };
  return prepareFilmExport({ projectId, branchId, exportId }, createHttp({ fetchImpl: async () => new Response(JSON.stringify(response), { headers: { "Content-Type": "application/json" } }) }));
}

describe("fixed film export navigation and durable original identity", () => {
  it("reads the original v1 identity without starting another export", async () => {
    const storage = memory(), value = await prepared();
    storage.setItem(filmExportStorageKey(scope), JSON.stringify(value));
    expect(new FilmExportJournal(scope, storage).read()).toEqual(value);
    expect(storage.rows.size).toBe(1);
  });
  it.each(["{broken", "null", "{}"])("refuses corrupt stored identity rather than silently replacing it: %s", raw => {
    const storage = memory(); storage.setItem(filmExportStorageKey(scope), raw);
    expect(() => new FilmExportJournal(scope, storage).read()).toThrow("原导出身份");
    expect(storage.getItem(filmExportStorageKey(scope))).toBe(raw);
  });
  it("refuses a foreign actor or branch and preserves the original value", async () => {
    const storage = memory(), value = await prepared();
    storage.setItem(filmExportStorageKey(scope), JSON.stringify({ ...value, actorId: ids[5] }));
    expect(() => new FilmExportJournal(scope, storage).read()).toThrow();
    expect(storage.rows.size).toBe(1);
    expect(new FilmExportJournal({ ...scope, branchId: ids[5] }, storage).read()).toBeNull();
  });
  it("verifies storage readback before the only dispatch", async () => {
    const value = await prepared(), start = vi.fn(async () => "accepted"), onPrepared = vi.fn();
    const storage = { getItem: () => null, setItem: () => undefined, removeItem: () => undefined };
    await expect(startJournaledFilmExport({ journal: new FilmExportJournal(scope, storage), isCurrent: () => true, prepare: async () => value, onPrepared, start })).rejects.toThrow("原导出身份");
    expect(start).not.toHaveBeenCalled(); expect(onPrepared).not.toHaveBeenCalled();
  });
  it("stops after a late plan response when the author leaves", async () => {
    const value = await prepared(), storage = memory(), start = vi.fn(), onPrepared = vi.fn(); let current = true;
    await expect(startJournaledFilmExport({ journal: new FilmExportJournal(scope, storage), isCurrent: () => current, prepare: async () => { current = false; return value; }, onPrepared, start })).rejects.toThrow("页面或工程已切换");
    expect(start).not.toHaveBeenCalled(); expect(onPrepared).not.toHaveBeenCalled(); expect(storage.rows.size).toBe(0);
  });
  it("retains a local not-sent proof and releases the active pointer only before POST", async () => {
    const value = await prepared(), storage = memory(), journal = new FilmExportJournal(scope, storage), start = vi.fn(); let current = true;
    await expect(startJournaledFilmExport({ journal, isCurrent: () => current, prepare: async () => value, onPrepared: () => { current = false; }, start })).rejects.toThrow("页面或工程已切换");
    expect(start).not.toHaveBeenCalled(); expect(journal.read()).toBeNull();
    expect(JSON.parse(storage.getItem(`${filmExportStorageKey(scope)}:not_sent:${exportId}`)!)).toMatchObject({ state: "not_sent", prepared: value });
    current = true;
    const next = { ...value, request: { ...value.request, id: ids[5] } };
    await startJournaledFilmExport({ journal, isCurrent: () => current, prepare: async () => next, onPrepared: () => undefined, start });
    expect(start).toHaveBeenCalledTimes(1); expect(start).toHaveBeenCalledWith(next); expect(journal.read()).toEqual(next);
    expect(() => journal.recordNotDispatched(next, null, { commandDispatched: false })).toThrow();
    expect(journal.read()).toEqual(next);
  });
  it("retains the exact request after a lost successful response, without a retry", async () => {
    const value = await prepared(), journal = new FilmExportJournal(scope, memory()), start = vi.fn(async () => { throw new Error("response lost"); });
    await expect(startJournaledFilmExport({ journal, isCurrent: () => true, prepare: async () => value, onPrepared: () => undefined, start })).rejects.toThrow("response lost");
    expect(start).toHaveBeenCalledTimes(1); expect(start).toHaveBeenCalledWith(value); expect(journal.read()?.request).toEqual(value.request);
  });
  it("does not overwrite another window's accepted original when a slower prepare returns", async () => {
    const value = await prepared(), journal = new FilmExportJournal(scope, memory()), start = vi.fn(async () => "accepted");
    let finish!: (preparedValue: Awaited<ReturnType<typeof prepared>>) => void;
    const delayed = new Promise<typeof value>(resolve => { finish = resolve; });
    const second = startJournaledFilmExport({ journal, isCurrent: () => true, prepare: () => delayed, onPrepared: () => undefined, start });
    await startJournaledFilmExport({ journal, isCurrent: () => true, prepare: async () => value, onPrepared: () => undefined, start });
    finish({ ...value, request: { ...value.request, id: ids[5] } });
    await expect(second).rejects.toThrow("另一窗口已有原导出");
    expect(start).toHaveBeenCalledTimes(1); expect(journal.read()).toEqual(value);
  });
  it("checks real pending editing identities again immediately before render admission", async () => {
    const value = await prepared(), rows = new Map<string, string>();
    const storage = { get length() { return rows.size; }, key: (n: number) => [...rows.keys()][n] ?? null, getItem: (key: string) => rows.get(key) ?? null, setItem: (key: string, v: string) => { rows.set(key, v); }, removeItem: (key: string) => { rows.delete(key); } };
    const timeline = new TimelineCommandJournal(scope, { storage, sendPrepared: async () => { throw new Error("lost command response"); } });
    const start = vi.fn(), journal = new FilmExportJournal(scope, storage);
    await expect(startJournaledFilmExport({ journal, isCurrent: () => true, prepare: async () => {
      await expect(timeline.execute({ projectId, branchId }, { type: "track.update", payload: { id: ids[5], muted: true }, entityIds: [], expected: { [ids[5]]: 1 }, refetchAfter: true })).rejects.toThrow();
      return value;
    }, onPrepared: () => undefined, beforePost: () => requireSettledTimelineForExport(scope, timeline), start })).rejects.toThrow("剪辑原操作尚待核对");
    expect(start).not.toHaveBeenCalled(); expect(journal.read()).toBeNull(); expect(timeline.entries()[0].state).toBe("pending");
    expect(JSON.parse(storage.getItem(`${filmExportStorageKey(scope)}:not_sent:${exportId}`)!)).toMatchObject({ state: "not_sent", prepared: value });
  });
});
