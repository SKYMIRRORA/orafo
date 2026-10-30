import { beforeEach, describe, expect, it, vi } from "vitest";
import { migrateLegacyPageStarredSkillIds, useStarredSkillIds } from "./use-starred-skill-ids";
import { readStarredSkillIds, writeStarredSkillIds } from "./composer-picks";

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
