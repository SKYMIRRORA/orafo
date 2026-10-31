import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "./http";
import { getCapabilities, listRunsPage } from "./runtime";
import { ids } from "./fixtures";

describe("A23-N01 runtime wire — structural break ≠ empty", () => {
  afterEach(() => vi.restoreAllMocks());

  it("getCapabilities rejects missing capabilities instead of []", async () => {
    vi.spyOn(api, "request").mockResolvedValueOnce({ models: [] } as never);
    await expect(getCapabilities()).rejects.toThrow("不完整");
  });

  it("getCapabilities accepts legal empty capabilities array", async () => {
    vi.spyOn(api, "request").mockResolvedValueOnce({ capabilities: [] });
    await expect(getCapabilities()).resolves.toEqual([]);
  });

  it("listRunsPage rejects missing runs (contract) while empty runs stay empty", async () => {
    const request = vi.spyOn(api, "request");
    request.mockResolvedValueOnce({} as never);
    await expect(listRunsPage(ids.project, ids.branch)).rejects.toThrow("不完整");
    request.mockResolvedValueOnce({ runs: [] });
    await expect(listRunsPage(ids.project, ids.branch)).resolves.toEqual({ runs: [], hasNext: false });
  });
});
