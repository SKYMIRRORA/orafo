import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "./http";
import { ids } from "./fixtures";
import { listRuns, listRunsPage, type RunRow } from "./runtime";

const row = (number: number): RunRow => ({ id: `a0000000-0000-4000-8000-${String(number).padStart(12, "0")}`, state: "queued", planRevision: 1, modality: "video", goal: "十分钟历史夹具", scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.shot1] }, result: null, createdAt: "2026-10-18T00:00:00Z", updatedAt: "2026-10-18T00:00:00Z" });

describe("read-only runtime history pagination", () => {
  afterEach(() => vi.restoreAllMocks());

  it("returns 245 original Run identities beyond the latest hundred with GETs only", async () => {
    const all = Array.from({ length: 245 }, (_, index) => row(index + 1));
    const request = vi.spyOn(api, "request").mockResolvedValueOnce({ runs: all.slice(0, 100), nextCursor: "page-2" }).mockResolvedValueOnce({ runs: all.slice(100, 200), nextCursor: "page-3" }).mockResolvedValueOnce({ runs: all.slice(200) });
    await expect(listRuns(ids.project, ids.branch)).resolves.toEqual(all);
    expect(request.mock.calls.map(call => call.slice(0, 2))).toEqual([
      ["GET", `/runtime/runs?projectId=${ids.project}&branchId=${ids.branch}`],
      ["GET", `/runtime/runs?projectId=${ids.project}&branchId=${ids.branch}&cursor=page-2`],
      ["GET", `/runtime/runs?projectId=${ids.project}&branchId=${ids.branch}&cursor=page-3`],
    ]);
  });

  it("continues an empty visibility-filtered page and preserves a legacy unpaged response", async () => {
    const request = vi.spyOn(api, "request").mockResolvedValueOnce({ runs: [], nextCursor: "hidden" }).mockResolvedValueOnce({ runs: [row(1)] });
    await expect(listRuns(ids.project, ids.branch)).resolves.toEqual([row(1)]);
    request.mockResolvedValueOnce({ runs: [row(2)] });
    await expect(listRuns(ids.project, ids.branch)).resolves.toEqual([row(2)]);
  });

  it("rejects a second-page failure without returning a misleading partial view", async () => {
    vi.spyOn(api, "request").mockResolvedValueOnce({ runs: [row(1)], nextCursor: "next" }).mockRejectedValueOnce(new Error("offline"));
    await expect(listRuns(ids.project, ids.branch)).rejects.toThrow("offline");
  });

  it("rejects duplicate IDs, repeated cursors and cross-scope results", async () => {
    const request = vi.spyOn(api, "request").mockResolvedValueOnce({ runs: [row(1)], nextCursor: "next" }).mockResolvedValueOnce({ runs: [row(1)] });
    await expect(listRuns(ids.project, ids.branch)).rejects.toThrow("重复身份");
    request.mockResolvedValueOnce({ runs: [], nextCursor: "stuck" }).mockResolvedValueOnce({ runs: [], nextCursor: "stuck" });
    await expect(listRuns(ids.project, ids.branch)).rejects.toThrow("没有推进");
    request.mockResolvedValueOnce({ runs: [{ ...row(1), scope: { projectId: ids.project, branchId: "other" } }] });
    await expect(listRunsPage(ids.project, ids.branch)).rejects.toThrow("范围不匹配");
  });

  it("keeps a hard page budget and validates request options before network use", async () => {
    const request = vi.spyOn(api, "request").mockImplementation(async () => ({ runs: [], nextCursor: `cursor-${request.mock.calls.length}` }) as never);
    await expect(listRuns(ids.project, ids.branch)).rejects.toThrow("读取上限");
    expect(request).toHaveBeenCalledTimes(100);
    request.mockClear();
    for (const limit of [0, 101, 1.5, NaN]) await expect(listRunsPage(ids.project, ids.branch, { limit })).rejects.toThrow("参数无效");
    await expect(listRunsPage(ids.project, ids.branch, { cursor: "a".repeat(1025) })).rejects.toThrow("参数无效");
    expect(request).not.toHaveBeenCalled();
    request.mockResolvedValueOnce({ runs: [] });
    await listRunsPage(ids.project, ids.branch, { limit: 25, cursor: "a+b" });
    expect(request).toHaveBeenCalledWith("GET", `/runtime/runs?projectId=${ids.project}&branchId=${ids.branch}&limit=25&cursor=a%2Bb`);
  });

  it("rejects a missing required runs field instead of inventing empty success", async () => {
    const request = vi.spyOn(api, "request").mockResolvedValueOnce({ nextCursor: undefined } as never);
    await expect(listRunsPage(ids.project, ids.branch)).rejects.toThrow("不完整");
    expect(request).toHaveBeenCalledTimes(1);
  });

  it("rejects null / non-array runs as contract breaks, not legal empty", async () => {
    const request = vi.spyOn(api, "request");
    request.mockResolvedValueOnce({ runs: null } as never);
    await expect(listRunsPage(ids.project, ids.branch)).rejects.toThrow("不完整");
    request.mockResolvedValueOnce({ runs: "none" } as never);
    await expect(listRunsPage(ids.project, ids.branch)).rejects.toThrow("不完整");
  });

  it("still accepts a present empty runs array as legal empty", async () => {
    vi.spyOn(api, "request").mockResolvedValueOnce({ runs: [] });
    await expect(listRunsPage(ids.project, ids.branch)).resolves.toEqual({ runs: [], hasNext: false });
  });


  it("publishes hasNext only from nextCursor — empty page may continue; full page without cursor does not", async () => {
    const request = vi.spyOn(api, "request")
      .mockResolvedValueOnce({ runs: [], nextCursor: "more" })
      .mockResolvedValueOnce({ runs: [row(1), row(2)], nextCursor: undefined });
    await expect(listRunsPage(ids.project, ids.branch)).resolves.toEqual({ runs: [], nextCursor: "more", hasNext: true });
    await expect(listRunsPage(ids.project, ids.branch)).resolves.toEqual({ runs: [row(1), row(2)], hasNext: false });
    expect(request).toHaveBeenCalledTimes(2);
  });

  it("listRuns follows explicit next direction only and stops without inventing reverse", async () => {
    const request = vi.spyOn(api, "request")
      .mockResolvedValueOnce({ runs: [row(1)], nextCursor: "p2" })
      .mockResolvedValueOnce({ runs: [row(2)] });
    await expect(listRuns(ids.project, ids.branch)).resolves.toEqual([row(1), row(2)]);
    expect(request.mock.calls.map((c) => c[1])).toEqual([
      `/runtime/runs?projectId=${ids.project}&branchId=${ids.branch}`,
      `/runtime/runs?projectId=${ids.project}&branchId=${ids.branch}&cursor=p2`,
    ]);
  });

});
