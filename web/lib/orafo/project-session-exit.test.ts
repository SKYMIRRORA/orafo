import { describe, expect, it, vi } from "vitest";
import { saveProjectsBeforeSignOut } from "./project-session-exit";
import type { Project } from "@/lib/studio";

describe("explicit sign out after project persistence", () => {
  it("saves and reads back each loaded project before flushing and signing out", async () => {
    const events: string[] = [];
    const store = { pendingProjectIds: vi.fn().mockReturnValueOnce(["active", "archived", "active"]).mockReturnValue([]), save: vi.fn(async (id: string) => { events.push(`saved:${id}`); return {} as Project; }), flushAll: vi.fn(async () => { events.push("flushed"); }) };
    await saveProjectsBeforeSignOut(store, () => true, async () => { events.push("signed-out"); });
    expect(events).toEqual(["saved:active", "saved:archived", "flushed", "signed-out"]);
  });
  it("keeps the account open after a failed or refused project save", async () => {
    const signOut = vi.fn(), flushAll = vi.fn();
    await expect(saveProjectsBeforeSignOut({ pendingProjectIds: () => ["project"], save: vi.fn().mockRejectedValue(new Error("保存失败")), flushAll }, () => true, signOut)).rejects.toThrow("保存失败");
    expect(flushAll).not.toHaveBeenCalled();
    expect(signOut).not.toHaveBeenCalled();
  });
  it("does not continue old-account saves or sign out the next account after a switch", async () => {
    let finish!: (project: Project) => void;
    let current = true;
    const save = vi.fn(() => new Promise<Project>(resolve => { finish = resolve; })), flushAll = vi.fn(), signOut = vi.fn();
    const exiting = saveProjectsBeforeSignOut({ pendingProjectIds: () => ["old-first", "old-second"], save, flushAll }, () => current, signOut);
    current = false;
    finish({} as Project);
    await expect(exiting).rejects.toThrow("已切换");
    expect(save).toHaveBeenCalledTimes(1);
    expect(flushAll).not.toHaveBeenCalled();
    expect(signOut).not.toHaveBeenCalled();
  });
  it("does not read or write projects merely viewed by a read-only account", async () => {
    const store = { pendingProjectIds: () => [], save: vi.fn(), flushAll: vi.fn() }, signOut = vi.fn();
    await saveProjectsBeforeSignOut(store, () => true, signOut);
    expect(store.save).not.toHaveBeenCalled();
    expect(signOut).toHaveBeenCalledTimes(1);
  });
  it("keeps the account open if another edit remains during the final flush", async () => {
    let edited = false;
    const store = { pendingProjectIds: () => edited ? ["project"] : [], save: vi.fn(), flushAll: vi.fn(async () => { edited = true; }) }, signOut = vi.fn();
    await expect(saveProjectsBeforeSignOut(store, () => true, signOut)).rejects.toThrow("尚未完成");
    expect(signOut).not.toHaveBeenCalled();
  });
});
