import { describe, expect, it } from "vitest";
import {
  CREATIVE_SHELL_FORBIDDEN_RESIDENT_LABELS,
  CREATIVE_SHELL_RELOCATED,
  CREATIVE_SHELL_RESIDENT_NAV,
  creativeShellResidentLabels,
  creativeShellResidentRouteKeys,
  discoverKnowledgeSecondaryCopy,
  isCreativeShellResidentRoute,
  presentRelocatedEntry,
  relocatedEntriesFor,
} from "./creative-shell-resident-nav";

describe("creative-shell resident nav trim", () => {
  it("keeps only home projects discover bot as resident labels", () => {
    expect(creativeShellResidentLabels()).toEqual(["首页", "项目", "发现", "Bot/助手"]);
    expect(creativeShellResidentRouteKeys()).toEqual(["home", "projects", "knowledge", "bot"]);
    expect(CREATIVE_SHELL_RESIDENT_NAV).toHaveLength(4);
  });

  it("excludes relocated former labels from the resident set", () => {
    const resident = new Set(creativeShellResidentLabels());
    for (const label of CREATIVE_SHELL_FORBIDDEN_RESIDENT_LABELS) {
      expect(resident.has(label)).toBe(false);
    }
    for (const entry of CREATIVE_SHELL_RELOCATED) {
      for (const former of entry.formerSidebarLabels) {
        expect(resident.has(former)).toBe(false);
      }
    }
  });

  it("maps relocated entries to locked destinations", () => {
    expect(relocatedEntriesFor("home-menu").map(e => e.key)).toEqual(["new"]);
    expect(relocatedEntriesFor("discover").map(e => e.key)).toEqual(["assets"]);
    expect(relocatedEntriesFor("discover-knowledge-secondary").map(e => e.key)).toEqual(["creation-resources"]);
    expect(relocatedEntriesFor("projects-workbench").map(e => e.key)).toEqual(["director-3d"]);
    expect(relocatedEntriesFor("discover-secondary").map(e => e.key)).toEqual(["creative-admin"]);
  });

  it("presents wired destinations without fake success copy", () => {
    const assets = presentRelocatedEntry(CREATIVE_SHELL_RELOCATED.find(e => e.key === "assets")!);
    expect(assets.kind).toBe("wired");
    if (assets.kind === "wired") {
      expect(assets.targetHash).toBe("#assets");
      expect(assets.actionHint).not.toMatch(/已就绪|可以使用|成功/);
    }
    const director = presentRelocatedEntry(CREATIVE_SHELL_RELOCATED.find(e => e.key === "director-3d")!);
    expect(director.kind).toBe("wired");
    if (director.kind === "wired") expect(director.targetHash).toBe("#director");
  });

  it("keeps the existing creative-admin route wired in both modes", () => {
    const admin = presentRelocatedEntry(CREATIVE_SHELL_RELOCATED.find(e => e.key === "creative-admin")!);
    expect(admin.kind).toBe("wired");
    if (admin.kind === "wired") {
      expect(admin.targetHash).toBe("#creative-admin");
      expect(admin.actionHint).toContain("Agent 与 Bot");
    }
  });

  it("exposes discover secondary destinations including knowledge secondary copy", () => {
    const knowledge = relocatedEntriesFor("discover-knowledge-secondary")[0];
    const presented = presentRelocatedEntry(knowledge);
    expect(presented.kind).toBe("wired");
    expect(discoverKnowledgeSecondaryCopy()).toContain("知识库二级");
    expect(discoverKnowledgeSecondaryCopy()).toContain("#skills");
  });

  it("distinguishes resident targets from secondary routes", () => {
    expect(isCreativeShellResidentRoute("home")).toBe(true);
    expect(isCreativeShellResidentRoute("knowledge")).toBe(true);
    expect(isCreativeShellResidentRoute("bot")).toBe(true);
    expect(isCreativeShellResidentRoute("director")).toBe(false);
    expect(isCreativeShellResidentRoute("skills")).toBe(false);
    expect(isCreativeShellResidentRoute("assets")).toBe(false);

  });
});
