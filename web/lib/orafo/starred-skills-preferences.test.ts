import { describe, expect, it, beforeEach, afterEach, vi } from "vitest";

describe("C-02 starred skill preference helpers", () => {
  beforeEach(() => {
    vi.resetModules();
    vi.unstubAllGlobals();
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("normalizeStarredSkillIds dedupes, drops whitespace, and caps at 64", async () => {
    const { normalizeStarredSkillIds } = await import("./account-controls");
    expect(normalizeStarredSkillIds(["a", "a", " bad", "ok", 1, ""])).toEqual(["a", "ok"]);
    const many = Array.from({ length: 70 }, (_, i) => `skill-${i}`);
    expect(normalizeStarredSkillIds(many)).toHaveLength(64);
  });

  it("toServerPreferences includes starredSkillIds for CAS round-trip", async () => {
    const { toServerPreferences, DEFAULT_ACCOUNT_CONTROLS } = await import("./account-controls");
    const prefs = toServerPreferences({ ...DEFAULT_ACCOUNT_CONTROLS, starredSkillIds: ["skill-a", "skill-b"] });
    expect(prefs.starredSkillIds).toEqual(["skill-a", "skill-b"]);
  });

  it("parseStarredSkillIds filters to valid catalog ids", async () => {
    const { parseStarredSkillIds } = await import("./composer-picks");
    expect(parseStarredSkillIds(JSON.stringify(["a", "nope", "b"]), ["a", "b"])).toEqual(["a", "b"]);
  });
});
