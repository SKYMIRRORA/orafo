import { beforeEach, describe, expect, it, vi } from "vitest";
import { migrateLegacyPageStarredSkillIds, useStarredSkillIds } from "./use-starred-skill-ids";
import { readStarredSkillIds, writeStarredSkillIds } from "./composer-picks";
import { activateSessionScope, clearSessionScope } from "./session-scope";
import type { Session } from "./types";

const VALID = ["skill-a", "skill-b", "skill-c"] as const;

describe("migrateLegacyPageStarredSkillIds", () => {
  beforeEach(() => {
    const store = new Map<string, string>();
    vi.stubGlobal("localStorage", {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => {
        store.set(k, v);
      },
      removeItem: (k: string) => {
        store.delete(k);
      },
    });
    writeStarredSkillIds([], VALID);
  });

  it("copies page-scoped stars into helper storage once", () => {
    localStorage.setItem("orafo.skills.starred.v1.ws:user", JSON.stringify(["skill-a", "skill-b", "gone"]));
    expect(migrateLegacyPageStarredSkillIds("ws", "user", VALID)).toBe(true);
    expect(readStarredSkillIds(VALID)).toEqual(["skill-a", "skill-b"]);
    expect(localStorage.getItem("orafo.skills.starred.v1.ws:user")).toBeNull();
    expect(migrateLegacyPageStarredSkillIds("ws", "user", VALID)).toBe(false);
  });
});

describe("useStarredSkillIds export", () => {
  it("exports a hook function", () => {
    expect(typeof useStarredSkillIds).toBe("function");
  });
});

describe("readStarredSkillIds snapshot cache", () => {
  beforeEach(() => {
    const store = new Map<string, string>();
    vi.stubGlobal("localStorage", {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => { store.set(k, v); },
      removeItem: (k: string) => { store.delete(k); },
    });
  });

  it("returns the same array reference across reads (useSyncExternalStore contract)", () => {
    // Unscoped localStorage path requires session phase unknown (bootstrap).
    expect(writeStarredSkillIds(["skill-a", "skill-b"], VALID)).toBe(true);
    const a = readStarredSkillIds(VALID);
    const b = readStarredSkillIds(VALID);
    expect(a).toEqual(["skill-a", "skill-b"]);
    expect(a).toBe(b);
  });

  it("stays referentially stable after login when account controls are still unavailable", () => {
    const session = {
      role: "owner",
      user: { id: "00000000-0000-4000-8000-000000000001", name: "t", role: "owner" },
      workspace: { id: "00000000-0000-4000-8000-000000000002", name: "w", role: "owner" },
      csrfToken: "csrf-test-token",
    } satisfies Session;
    activateSessionScope(session);
    const a = readStarredSkillIds(VALID);
    const b = readStarredSkillIds(VALID);
    expect(a).toEqual([]);
    expect(a).toBe(b);
    // Leave anonymous; do not require unknown again in this file.
    clearSessionScope();
  });
});
