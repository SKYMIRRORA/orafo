import { describe, expect, it } from "vitest";
import { helpSearchOpenHint, isApplePlatform } from "./help-shortcuts";

describe("helpSearchOpenHint", () => {
  it.each([
    ["Win32", "Ctrl K"],
    ["Linux x86_64", "Ctrl K"],
    ["MacIntel", "⌘ K"],
    ["iPhone", "⌘ K"],
    ["iPad", "⌘ K"],
  ])("labels the bound search-open chord on %s", (platform, label) => {
    expect(isApplePlatform(platform)).toBe(label.startsWith("⌘"));
    expect(helpSearchOpenHint(platform)).toBe(label);
  });

  it("hides the chord while support owns the help shell (binding off)", () => {
    expect(helpSearchOpenHint("Win32", true)).toBeNull();
    expect(helpSearchOpenHint("MacIntel", true)).toBeNull();
  });
});
