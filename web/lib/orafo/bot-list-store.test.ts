import { beforeEach, describe, expect, it, vi } from "vitest";
import { OrafoApiError, api } from "./http";
import {
  botListErrorResult,
  botListItemFromApi,
  getCachedBot,
  loadBotForDetail,
  loadBotList,
  setBotListDemoFallback,
  setBotListLoadOverride,
} from "./bot-list-store";

describe("bot-list-store API adapter", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    setBotListLoadOverride(null);
    setBotListDemoFallback(false);
  });

  it("maps API Bot → list item without inventing goals progress", () => {
    expect(
      botListItemFromApi({
        id: "11111111-1111-4111-8111-111111111111",
        name: "Desk",
        summary: "P0",
        createdAt: "2026-10-31T12:00:00Z",
      }),
    ).toEqual({
      id: "11111111-1111-4111-8111-111111111111",
      name: "Desk",
      roleBrief: "P0",
      inProgressCount: 0,
    });
    expect(
      botListItemFromApi({
        id: "22222222-2222-4222-8222-222222222222",
        name: "Bare",
        createdAt: "2026-10-31T12:00:00Z",
      }).roleBrief,
    ).toBe("");
  });

  it("loadBotList prefers GET /bots and keeps empty ≠ mock", async () => {
    const request = vi.spyOn(api, "request");
    request.mockResolvedValueOnce({ items: [] });
    await expect(loadBotList()).resolves.toEqual({ status: "ok", bots: [], goals: [] });
    expect(request).toHaveBeenCalledWith("GET", "/bots");
  });

  it("loadBotList maps items and caches for detail", async () => {
    const request = vi.spyOn(api, "request");
    request.mockResolvedValueOnce({
      items: [
        {
          id: "11111111-1111-4111-8111-111111111111",
          name: "Desk",
          summary: "P0",
          createdAt: "2026-10-31T12:00:00Z",
        },
      ],
    });
    const result = await loadBotList();
    expect(result.status).toBe("ok");
    if (result.status === "ok") {
      expect(result.bots).toEqual([
        {
          id: "11111111-1111-4111-8111-111111111111",
          name: "Desk",
          roleBrief: "P0",
          inProgressCount: 0,
        },
      ]);
      expect(result.goals).toEqual([]);
    }
    expect(getCachedBot("11111111-1111-4111-8111-111111111111")?.name).toBe("Desk");
  });

  it("loadBotList honesty: 401 ≠ 403 ≠ load-error", async () => {
    const request = vi.spyOn(api, "request");
    request.mockRejectedValueOnce(new OrafoApiError(401, { code: "authentication_required", message: "x" }));
    await expect(loadBotList()).resolves.toEqual({ status: "unauthorized" });
    request.mockRejectedValueOnce(new OrafoApiError(403, { code: "forbidden", message: "x" }));
    await expect(loadBotList()).resolves.toEqual({ status: "forbidden" });
    request.mockRejectedValueOnce(new Error("network"));
    const failed = await loadBotList();
    expect(failed.status).toBe("load-error");
  });

  it("demo fallback keeps mock only when explicitly enabled", async () => {
    const request = vi.spyOn(api, "request");
    setBotListDemoFallback(true);
    const result = await loadBotList();
    expect(request).not.toHaveBeenCalled();
    expect(result.status).toBe("ok");
    if (result.status === "ok") {
      expect(result.bots.length).toBe(2);
      expect(result.goals.length).toBe(2);
      expect(result.bots[0]?.id).toBe("bot-demo-1");
    }
  });

  it("loadBotForDetail returns missing after empty API list", async () => {
    const request = vi.spyOn(api, "request");
    request.mockResolvedValueOnce({ items: [] });
    await expect(loadBotForDetail("no-such")).resolves.toEqual({ status: "missing" });
  });

  it("loadBotForDetail honesty: 401 ≠ 403 ≠ load-error ≠ missing", async () => {
    const request = vi.spyOn(api, "request");
    request.mockRejectedValueOnce(new OrafoApiError(401, { code: "authentication_required", message: "x" }));
    await expect(loadBotForDetail("any")).resolves.toEqual({ status: "unauthorized" });
    request.mockRejectedValueOnce(new OrafoApiError(403, { code: "forbidden", message: "x" }));
    await expect(loadBotForDetail("any")).resolves.toEqual({ status: "forbidden" });
    request.mockRejectedValueOnce(new Error("network"));
    const failed = await loadBotForDetail("any");
    expect(failed.status).toBe("load-error");
    request.mockResolvedValueOnce({ items: [] });
    await expect(loadBotForDetail("gone")).resolves.toEqual({ status: "missing" });
  });

  it("botListErrorResult closed set", () => {
    expect(botListErrorResult(new OrafoApiError(401, { code: "authentication_required", message: "x" })).status).toBe(
      "unauthorized",
    );
    expect(botListErrorResult(new OrafoApiError(403, { code: "forbidden", message: "x" })).status).toBe("forbidden");
    expect(botListErrorResult(new Error("boom")).status).toBe("load-error");
  });
});
