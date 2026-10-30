import { describe, expect, it } from "vitest";
import {
  DRAMA_CLASSIC_FIRST_BATCH,
  DRAMA_STUBS_HANDOFF,
  DRAMA_SURFACE_SCOPE_NOTE,
  dramaSurfaceScopeNote,
  isDramaClassicFirstBatch,
} from "./drama-surface-honesty";

describe("drama surface honesty (first-batch scope)", () => {
  it("lists the classic six plan task types and rejects stub types", () => {
    expect(DRAMA_CLASSIC_FIRST_BATCH).toEqual([
      "episode.revise",
      "episode.draft",
      "script.audit",
      "script.recheck",
      "shot.plan",
      "shot.revise",
    ]);
    for (const type of DRAMA_CLASSIC_FIRST_BATCH) {
      expect(isDramaClassicFirstBatch(type)).toBe(true);
    }
    expect(isDramaClassicFirstBatch("producer.plan")).toBe(false);
    expect(isDramaClassicFirstBatch("topic.propose")).toBe(false);
    expect(isDramaClassicFirstBatch("story.outline")).toBe(false);
  });

  it("keeps surface copy honest about unfinished controls", () => {
    expect(dramaSurfaceScopeNote()).toBe(DRAMA_SURFACE_SCOPE_NOTE);
    expect(DRAMA_SURFACE_SCOPE_NOTE).toContain("first_batch_not_implemented");
    expect(DRAMA_SURFACE_SCOPE_NOTE).toContain("不提供假入口");
    expect(DRAMA_STUBS_HANDOFF).toContain("drama-first-batch-remaining-stubs");
  });
});
