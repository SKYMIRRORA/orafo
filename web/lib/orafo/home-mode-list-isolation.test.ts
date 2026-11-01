import { describe, expect, it } from "vitest";
import {
  beginHomeProjectsReload,
  homeModeListScopeKey,
  homeProjectsBlankLoadingHero,
  homeProjectsPhaseFromError,
  homeProjectsRefreshStatus,
  homeProjectsShowsItems,
  shouldAcceptHomeModeListResult,
} from "./home-mode-list-isolation";

describe("homeModeListScopeKey / shouldAcceptHomeModeListResult (WO-07 mode isolation)", () => {
  it("scopes Agent and Bot to distinct list buckets", () => {
    expect(homeModeListScopeKey("agent")).toBe("home-list:agent");
    expect(homeModeListScopeKey("bot")).toBe("home-list:bot");
    expect(homeModeListScopeKey("agent")).not.toBe(homeModeListScopeKey("bot"));
  });

  it("accepts only same mode + same epoch", () => {
    const active = { mode: "agent" as const, epoch: 3 };
    expect(shouldAcceptHomeModeListResult(active, { mode: "agent", epoch: 3 })).toBe(true);
    expect(shouldAcceptHomeModeListResult(active, { mode: "agent", epoch: 2 })).toBe(false);
    expect(shouldAcceptHomeModeListResult(active, { mode: "bot", epoch: 3 })).toBe(false);
  });

  it("rejects a late Bot response after switch to Agent (and vice versa)", () => {
    const agentActive = { mode: "agent" as const, epoch: 5 };
    const lateBot = { mode: "bot" as const, epoch: 4 };
    expect(shouldAcceptHomeModeListResult(agentActive, lateBot)).toBe(false);

    const botActive = { mode: "bot" as const, epoch: 2 };
    const lateAgent = { mode: "agent" as const, epoch: 9 };
    expect(shouldAcceptHomeModeListResult(botActive, lateAgent)).toBe(false);
  });
});

describe("beginHomeProjectsReload / refreshing honesty", () => {
  it("uses loading when there is no prior list data", () => {
    expect(beginHomeProjectsReload({ itemCount: 0 })).toBe("loading");
  });

  it("uses refreshing when old rows are still on screen", () => {
    expect(beginHomeProjectsReload({ itemCount: 2 })).toBe("refreshing");
  });

  it("shows items while ready or refreshing, blank hero only on first loading", () => {
    expect(homeProjectsShowsItems("ready")).toBe(true);
    expect(homeProjectsShowsItems("refreshing")).toBe(true);
    expect(homeProjectsShowsItems("loading")).toBe(false);
    expect(homeProjectsShowsItems("error")).toBe(false);
    expect(homeProjectsShowsItems("unauthorized")).toBe(false);
    expect(homeProjectsShowsItems("forbidden")).toBe(false);
    expect(homeProjectsBlankLoadingHero("loading")).toBe(true);
    expect(homeProjectsBlankLoadingHero("refreshing")).toBe(false);
  });

  it("exposes explicit refresh status copy only while refreshing", () => {
    expect(homeProjectsRefreshStatus("ready")).toBeNull();
    expect(homeProjectsRefreshStatus("loading")).toBeNull();
    const status = homeProjectsRefreshStatus("refreshing");
    expect(status?.role).toBe("status");
    expect(status?.title).toContain("刷新");
    expect(status?.detail).toContain("仍显示");
  });
});

describe("homeProjectsPhaseFromError", () => {
  it("maps 401 to unauthorized, 403 to forbidden, and other failures to error", () => {
    expect(homeProjectsPhaseFromError({ status: 401 })).toBe("unauthorized");
    expect(homeProjectsPhaseFromError({ status: 403 })).toBe("forbidden");
    expect(homeProjectsPhaseFromError({ status: 500 })).toBe("error");
    expect(homeProjectsPhaseFromError({ status: 404 })).toBe("error");
    expect(homeProjectsPhaseFromError(new Error("offline"))).toBe("error");
  });
});
