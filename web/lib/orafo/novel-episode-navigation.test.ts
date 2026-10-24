import { describe, expect, it, vi } from "vitest";
import { finishNovelEpisodeNavigation } from "./novel-episode-navigation";

const deferred = <T>() => { let resolve!: (value: T) => void; const promise = new Promise<T>(done => { resolve = done; }); return { promise, resolve }; };

describe("original episode handoff owns only its current page navigation", () => {
  it.each(["associate", "handoff"])("%s does not refresh or navigate after leaving while the original link is pending", async () => {
    const link = deferred<{ projectId: string }>();
    const state = { mounted: true, scope: "original", route: "#editor/parent", epoch: 1 };
    const prepare = vi.fn(() => link.promise), refresh = vi.fn(), navigate = vi.fn();
    const work = finishNovelEpisodeNavigation({ prepare, refresh, navigate, isCurrent: () => state.mounted && state.scope === "original" && state.route === "#editor/parent" && state.epoch === 1 });
    expect(prepare).toHaveBeenCalledOnce();
    state.mounted = false; state.epoch++;
    link.resolve({ projectId: "original-child" });
    await expect(work).resolves.toBe(false);
    expect(refresh).not.toHaveBeenCalled(); expect(navigate).not.toHaveBeenCalled();
  });

  it.each(["associate", "handoff"])("%s does not close the next page after switching project during the original refresh", async () => {
    const readback = deferred<void>();
    const state = { mounted: true, scope: "original", route: "#editor/parent", epoch: 1 };
    const prepare = vi.fn(async () => ({ projectId: "original-child" }));
    const refresh = vi.fn(() => readback.promise), navigate = vi.fn();
    const work = finishNovelEpisodeNavigation({ prepare, refresh, navigate, isCurrent: () => state.mounted && state.scope === "original" && state.route === "#editor/parent" && state.epoch === 1 });
    await Promise.resolve();
    expect(refresh).toHaveBeenCalledOnce();
    state.scope = "next"; state.route = "#editor/next"; state.epoch++;
    readback.resolve();
    await expect(work).resolves.toBe(false);
    expect(navigate).not.toHaveBeenCalled();
  });

  it("does not start a stale page operation and does not navigate after a route-only change", async () => {
    const prepare = vi.fn(async () => ({ projectId: "child" })), refresh = vi.fn(), navigate = vi.fn();
    await expect(finishNovelEpisodeNavigation({ prepare, refresh, navigate, isCurrent: () => false })).resolves.toBe(false);
    expect(prepare).not.toHaveBeenCalled();
    const link = deferred<{ projectId: string }>(); let route = "#editor/parent";
    const work = finishNovelEpisodeNavigation({ prepare: () => link.promise, refresh, navigate, isCurrent: () => route === "#editor/parent" });
    route = "#assets"; link.resolve({ projectId: "child" });
    await expect(work).resolves.toBe(false);
    expect(refresh).not.toHaveBeenCalled(); expect(navigate).not.toHaveBeenCalled();
  });

  it("waits for the original refresh before one current navigation", async () => {
    const link = deferred<{ projectId: string }>(), readback = deferred<void>(), order: string[] = [];
    const navigate = vi.fn((result: { projectId: string }) => { order.push(`navigate:${result.projectId}`); });
    const work = finishNovelEpisodeNavigation({ isCurrent: () => true, prepare: () => link.promise, refresh: () => { order.push("refresh"); return readback.promise; }, navigate });
    link.resolve({ projectId: "same-original-child" }); await Promise.resolve(); expect(order).toEqual(["refresh"]); expect(navigate).not.toHaveBeenCalled();
    readback.resolve(); await expect(work).resolves.toBe(true);
    expect(order).toEqual(["refresh", "navigate:same-original-child"]); expect(navigate).toHaveBeenCalledOnce();
  });
});
