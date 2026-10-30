import { describe, expect, it } from "vitest";
import { libraryUsageFocusCardId, libraryUsageOpenHint } from "./library-usage-open";

const project = { id: "11111111-1111-4111-8111-111111111111", name: "Demo" };
const card = "22222222-2222-4222-8222-222222222222";

describe("libraryUsageOpen (W04)", () => {
  it("focuses entity ids that look like canvas cards", () => {
    expect(libraryUsageFocusCardId({
      kind: "take",
      project,
      entity: { id: card, title: "Shot A" },
      take: { id: "33333333-3333-4333-8333-333333333333", selected: true },
    })).toBe(card);
  });

  it("returns null when usage has no entity (open-project only)", () => {
    expect(libraryUsageFocusCardId({
      kind: "clip",
      project,
      clip: { trackName: "V1", startTick: 0, durationTick: 120, timebase: 30 },
    })).toBeNull();
  });

  it("rejects non-uuid entity ids", () => {
    expect(libraryUsageFocusCardId({
      kind: "asset",
      project,
      entity: { id: "not-a-uuid", title: "x" },
    })).toBeNull();
  });

  it("labels locate vs open-only honestly", () => {
    expect(libraryUsageOpenHint({
      kind: "board",
      project,
      entity: { id: card, title: "Board card" },
    })).toBe("打开并定位到画布卡片");
    expect(libraryUsageOpenHint({
      kind: "asset",
      project,
    })).toBe("仅打开所属项目（无可用卡片定位）");
  });
});
