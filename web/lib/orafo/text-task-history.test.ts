import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { RunRow } from "./runtime";
import type { TextTaskRecord } from "./text-task-history";

const { getRun } = vi.hoisted(() => ({ getRun: vi.fn() }));
vi.mock("./runtime", () => ({ getRun, TERMINAL_STATES: ["succeeded", "failed", "cancelled", "interrupted"] }));

const projectId = "11111111-1111-4111-8111-111111111111";
const cardId = "44444444-4444-4444-8444-444444444441";
const secondProject = "22222222-2222-4222-8222-222222222222";
const uuid = (index: number) => `${index.toString(16).padStart(8, "0")}-1111-4111-8111-111111111111`;
const task = (patch: Partial<TextTaskRecord> = {}): TextTaskRecord => ({ runId: uuid(1), projectId, cardId, kind: "node", instruction: "修改人物描述", mode: "general", sourceHash: "a".repeat(64), createdAt: 1000, state: "queued", ...patch });
const run = (patch: Partial<RunRow> = {}): RunRow => ({ id: uuid(1), modality: "text", state: "running", planRevision: 1, scope: { projectId, objectIds: [cardId] }, goal: "private goal must not be stored", createdAt: "2026-10-15T01:00:00Z", updatedAt: "2026-10-15T01:00:00Z", ...patch });
let stored: Map<string, string>;
let browser: EventTarget;
let storage: { getItem: ReturnType<typeof vi.fn>; setItem: ReturnType<typeof vi.fn> };

beforeEach(() => {
  vi.resetModules(); getRun.mockReset();
  stored = new Map(); browser = new EventTarget();
  storage = { getItem: vi.fn((key: string) => stored.get(key) ?? null), setItem: vi.fn((key: string, value: string) => { stored.set(key, value); }) };
  vi.stubGlobal("localStorage", storage); vi.stubGlobal("window", browser);
});
afterEach(() => vi.unstubAllGlobals());

async function history() { return import("./text-task-history"); }
function storageEvent(key: string | null, newValue: string | null) {
  const event = new Event("storage");
  Object.defineProperties(event, { key: { value: key }, newValue: { value: newValue } });
  browser.dispatchEvent(event);
}
function storageKey(): string { return storage.setItem.mock.calls.at(-1)![0] as string; }

describe("text task history", () => {
  it("persists a real task index, restores it after module reload and isolates projects", async () => {
    const { textTaskHistory } = await history();
    textTaskHistory.put(task({ kind: "script", section: "outline", mode: "screenwriter" }));
    textTaskHistory.put(task({ runId: uuid(2), projectId: secondProject, createdAt: 2000 }));
    expect(textTaskHistory.list(projectId)).toEqual([task({ kind: "script", section: "outline", mode: "screenwriter" })]);
    expect(storageKey()).toBe("orafo:private:text-task-history:v1");
    vi.resetModules();
    const restored = (await history()).textTaskHistory;
    expect(restored.list(projectId)).toEqual(textTaskHistory.list(projectId));
    expect(restored.list(secondProject)).toHaveLength(1);
    expect(getRun).not.toHaveBeenCalled();
  });

  it("keeps only the newest sixty tasks and returns copies rather than mutable storage", async () => {
    const { textTaskHistory } = await history();
    for (let index = 1; index <= 70; index++) textTaskHistory.put(task({ runId: uuid(index), createdAt: index }));
    const list = textTaskHistory.list(projectId);
    expect(list).toHaveLength(60);
    expect(list[0].runId).toBe(uuid(70));
    expect(list.at(-1)?.runId).toBe(uuid(11));
    list[0].instruction = "attempted mutation";
    expect(textTaskHistory.list(projectId)[0].instruction).toBe("修改人物描述");
  });

  it("filters malformed and unexpected persisted data instead of trusting browser storage", async () => {
    const { textTaskHistory } = await history();
    textTaskHistory.put(task());
    const key = storageKey();
    stored.set(key, JSON.stringify({ version: 1, tasks: [
      task(), task({ runId: "not-a-run-id" }), task({ runId: uuid(2), sourceHash: "wrong" }),
      task({ runId: uuid(3), mode: "invalid" as "general" }), task({ runId: uuid(4), state: "<script>" }),
      task({ runId: uuid(5), instruction: "x".repeat(4001) }), task({ runId: uuid(6), createdAt: -1 }),
      task({ runId: uuid(7), kind: "other" as "node" }), task({ runId: uuid(8), section: "x".repeat(121) }),
      { ...task({ runId: uuid(9) }), extra: "provider-secret" },
    ] }));
    vi.resetModules();
    const restored = (await history()).textTaskHistory.list(projectId);
    expect(restored.map(value => value.runId)).toEqual([uuid(1), uuid(9)]);
    expect(JSON.stringify(restored)).not.toContain("provider-secret");
  });

  it("ignores broken storage and retains new records in memory when writes fail", async () => {
    storage.getItem.mockImplementation(() => { throw new Error("blocked"); });
    storage.setItem.mockImplementation(() => { throw new Error("quota"); });
    const { textTaskHistory } = await history();
    textTaskHistory.put(task());
    textTaskHistory.update(uuid(1), { state: "succeeded", reply: "可查看原任务回复" });
    expect(textTaskHistory.list(projectId)).toEqual([task({ state: "succeeded", reply: "可查看原任务回复" })]);
  });

  it("notifies subscribers in the same page and listens for storage changes from another tab", async () => {
    const { textTaskHistory } = await history();
    const listener = vi.fn();
    const unsubscribe = textTaskHistory.subscribe(listener);
    textTaskHistory.put(task());
    expect(listener).toHaveBeenCalledTimes(1);
    const key = storageKey();
    const external = task({ runId: uuid(2), createdAt: 2000 });
    storageEvent(key, JSON.stringify({ version: 1, tasks: [external] }));
    expect(textTaskHistory.list(projectId)).toEqual([external]);
    expect(listener).toHaveBeenCalledTimes(2);
    storageEvent("other-app-key", null);
    expect(listener).toHaveBeenCalledTimes(2);
    unsubscribe();
    storageEvent(key, null);
    expect(textTaskHistory.list(projectId)).toEqual([]);
    expect(listener).toHaveBeenCalledTimes(2);
  });

  it("preserves unsaved memory records when another tab emits a storage update", async () => {
    const { textTaskHistory } = await history();
    storage.setItem.mockImplementation(() => { throw new Error("quota"); });
    textTaskHistory.put(task());
    const external = task({ runId: uuid(2), createdAt: 2000 });
    storageEvent("orafo:private:text-task-history:v1", JSON.stringify({ version: 1, tasks: [external] }));
    expect(textTaskHistory.list(projectId)).toEqual([external, task()]);
  });

  it("preserves immutable task identity and never regresses a terminal task on a late update", async () => {
    const { textTaskHistory } = await history();
    textTaskHistory.put(task());
    textTaskHistory.put(task({ projectId: secondProject, state: "succeeded" }));
    expect(textTaskHistory.list(secondProject)).toEqual([]);
    textTaskHistory.update(uuid(1), { state: "succeeded", reply: "已完成" });
    textTaskHistory.update(uuid(1), { state: "queued" });
    expect(textTaskHistory.list(projectId)).toEqual([task({ state: "succeeded", reply: "已完成" })]);
    textTaskHistory.put(task());
    expect(textTaskHistory.list(projectId)[0].state).toBe("succeeded");
  });

  it("refreshes genuine text runs through getRun and stores a safe short structured preview", async () => {
    const { textTaskHistory } = await history();
    textTaskHistory.put(task());
    getRun.mockResolvedValue(run({ state: "succeeded", result: { text: JSON.stringify({ reply: "答".repeat(300), proposal: null, issues: [] }) }, reason: "http://private-provider/key=secret" }));
    await textTaskHistory.refresh(projectId);
    expect(getRun).toHaveBeenCalledExactlyOnceWith(uuid(1));
    expect(textTaskHistory.list(projectId)[0]).toEqual(task({ state: "succeeded", reply: "答".repeat(240) }));
    expect([...stored.values()].join(" ")).not.toContain("private-provider");
    await textTaskHistory.refresh(projectId);
    expect(getRun).toHaveBeenCalledTimes(1);
  });

  it.each([
    { id: uuid(2) }, { modality: "image" }, { scope: { projectId: secondProject, objectIds: [cardId] } },
    { scope: { projectId, objectIds: [uuid(9)] } }, { scope: { projectId, objectIds: [cardId, uuid(9)] } },
  ])("does not attach another run, project, modality or target to a saved task: %j", async patch => {
    const { textTaskHistory } = await history();
    textTaskHistory.put(task());
    getRun.mockResolvedValue(run({ ...patch, state: "succeeded", result: { text: JSON.stringify({ reply: "must not appear" }) } }));
    await textTaskHistory.refresh(projectId);
    expect(textTaskHistory.list(projectId)).toEqual([task()]);
  });

  it("retains unknown and failed states without reissuing any generation request", async () => {
    const { textTaskHistory, isTextTaskActive } = await history();
    textTaskHistory.put(task());
    getRun.mockResolvedValueOnce(run({ state: "waiting_external", reason: "private provider failure" })).mockResolvedValueOnce(run({ state: "future_provider_state" })).mockResolvedValueOnce(run({ state: "failed", reason: "private provider failure" }));
    await textTaskHistory.refresh(projectId);
    expect(textTaskHistory.list(projectId)[0].state).toBe("waiting_external");
    expect(isTextTaskActive(textTaskHistory.list(projectId)[0])).toBe(true);
    await textTaskHistory.refresh(projectId);
    expect(textTaskHistory.list(projectId)[0].state).toBe("future_provider_state");
    await textTaskHistory.refresh(projectId);
    expect(textTaskHistory.list(projectId)[0].state).toBe("failed");
    expect(isTextTaskActive(textTaskHistory.list(projectId)[0])).toBe(false);
    expect(getRun).toHaveBeenCalledTimes(3);
    expect([...stored.values()].join(" ")).not.toContain("private provider");
  });

  it("keeps the last confirmed state when refresh fails and never treats plain text as a verified preview", async () => {
    const { textTaskHistory } = await history();
    textTaskHistory.put(task({ state: "running" }));
    getRun.mockRejectedValueOnce(new Error("provider-url-and-key"));
    await textTaskHistory.refresh(projectId);
    expect(textTaskHistory.list(projectId)[0].state).toBe("running");
    getRun.mockResolvedValueOnce(run({ state: "succeeded", result: { text: "unstructured provider bytes" } }));
    await textTaskHistory.refresh(projectId);
    expect(textTaskHistory.list(projectId)[0]).toEqual(task({ state: "succeeded" }));
  });

  it("coalesces overlapping refreshes and cannot overwrite a newer terminal update", async () => {
    const { textTaskHistory } = await history();
    textTaskHistory.put(task());
    let resolve!: (value: RunRow) => void;
    getRun.mockImplementationOnce(() => new Promise<RunRow>(done => { resolve = done; }));
    const first = textTaskHistory.refresh(projectId);
    const second = textTaskHistory.refresh(projectId);
    expect(second).toBe(first);
    expect(getRun).toHaveBeenCalledTimes(1);
    textTaskHistory.update(uuid(1), { state: "cancelled" });
    resolve(run({ state: "running" }));
    await Promise.all([first, second]);
    expect(textTaskHistory.list(projectId)[0].state).toBe("cancelled");
  });
});
