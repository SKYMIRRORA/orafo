import { afterEach, describe, expect, it, vi } from "vitest";
import { createElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { CanvasProjectBar } from "@/components/canvas/canvas-chrome";
import { createProject } from "@/lib/studio";
import type { WorkspaceAsset } from "@/lib/orafo/workspace-assets";
import {
  canvasShortcutBoundaryNote,
  canvasShortcutGroups,
  characterLookBoundaryNote,
  characterLooks,
  filterCharacterLooks,
  generationHistoryCounts,
  generationHistoryGroups,
} from "@/lib/orafo/canvas-shortcuts";

vi.mock("@/components/ui/dropdown-menu", async () => {
  const { createElement } = await import("react");
  const content = ({ children }: { children?: ReactNode }) => createElement("div", null, children);
  return Object.fromEntries(["DropdownMenu", "DropdownMenuContent", "DropdownMenuItem", "DropdownMenuSeparator", "DropdownMenuTrigger"].map(name => [name, content]));
});

afterEach(() => vi.unstubAllGlobals());

function asset(partial: Partial<WorkspaceAsset> & Pick<WorkspaceAsset, "id" | "media">): WorkspaceAsset {
  return {
    cardId: "card",
    title: partial.id,
    kind: "shot",
    url: `https://example.test/${partial.id}`,
    adopted: false,
    ...partial,
  };
}

describe("canvas shortcuts", () => {
  it.each([
    ["Win32", "Ctrl+Z", "Ctrl+Shift+Z"],
    ["Linux x86_64", "Ctrl+Z", "Ctrl+Shift+Z"],
    ["MacIntel", "⌘Z", "⇧⌘Z"],
  ])("labels the actual project menu undo and redo chords on %s", (platform, undo, redo) => {
    vi.stubGlobal("navigator", { platform });
    const noop = () => {};
    const html = renderToStaticMarkup(createElement(CanvasProjectBar, {
      title: "当前项目", onBack: noop, onTitle: noop, onSettings: noop, onModules: noop, onArrange: noop,
      onUndo: noop, onRedo: noop, canUndo: true, canRedo: true, onGenerateEmpty: noop,
      onHelp: noop, onTutorial: noop, onImport: noop, onExport: noop,
    }));
    expect(html).toContain(undo);
    expect(html).toContain(redo);
    expect(html.includes("⌘Z")).toBe(platform === "MacIntel");
  });

  it("lists the chords the canvas handles, once each", () => {
    const ids = canvasShortcutGroups.flatMap((group) => group.items.map((item) => item.id));
    expect(new Set(ids).size).toBe(ids.length);
    for (const id of ["zoom-in", "zoom-out", "fit", "search", "duplicate", "copy", "paste", "generate", "undo", "redo", "delete", "help", "hand", "select"]) {
      expect(ids).toContain(id);
    }
    expect(canvasShortcutGroups.map((group) => group.title)).toEqual(["创作", "缩放", "移动画布", "其他"]);
  });
});

describe("generation history", () => {
  const noon = new Date(2026, 9, 17, 12).getTime();
  const morning = new Date(2026, 9, 15, 9).getTime();
  const rows = [
    asset({ id: "furnace", media: "image", title: "炉", createdAt: noon }),
    asset({ id: "night", media: "video", title: "夜", createdAt: morning }),
    asset({ id: "voice", media: "audio", title: "声", createdAt: noon + 1000 }),
    asset({ id: "script", media: "text", title: "字" }),
    asset({ id: "blank", media: "image", title: "没时间", url: "" }),
    asset({ id: "loose", media: "image", title: "没时间" }),
  ];

  it("keeps pictures, video and audio, newest day first, and parks undated rows last", () => {
    expect(generationHistoryCounts(rows)).toEqual({ all: 4, image: 2, video: 1, audio: 1 });
    const groups = generationHistoryGroups(rows, "all", "desc");
    expect(groups.map((group) => group.date)).toEqual(["2026-10-17", "2026-10-15", "时间未知"]);
    expect(groups[0].items.map((item) => item.title)).toEqual(["声", "炉"]);
    expect(groups[2].items.map((item) => item.id)).toEqual(["loose"]);
    const pictures = generationHistoryGroups(rows, "image", "asc");
    expect(pictures.map((group) => group.date)).toEqual(["2026-10-17", "时间未知"]);
    expect(pictures.map((group) => group.items.map((item) => item.title))).toEqual([["炉"], ["没时间"]]);
  });

  it("sorts a single day oldest first when asked", () => {
    const groups = generationHistoryGroups(rows, "all", "asc");
    expect(groups.map((group) => group.date)).toEqual(["2026-10-15", "2026-10-17", "时间未知"]);
    expect(groups[1].items.map((item) => item.title)).toEqual(["炉", "声"]);
  });
});

describe("character looks", () => {
  it("uses the adopted picture, ignores another card's take, and filters by name or description", () => {
    const project = createProject({ title: "戏", prompt: "夜里修炉", kind: "video", style: "电影写实", ratio: "16:9" });
    project.characters = [
      { id: "c1", title: "示例 · 老孙", prompt: "五十岁，工装，脸上有灰。", image: "https://example.test/card.png", messages: [] },
      { id: "c2", title: "学徒", prompt: "", image: "https://example.test/apprentice.png", messages: [] },
    ];
    project.shots[0].characters = ["c1"];
    const looks = characterLooks(project, {
      c1: [
        { takeId: "t1", entityId: "c1", assetId: "a1", url: "https://example.test/sun.png", createdAt: 2, selected: true },
        { takeId: "t2", entityId: "c1", assetId: "a2", url: "https://example.test/sun-old.png", createdAt: 1, selected: false },
        { takeId: "foreign", entityId: "other", assetId: "ax", url: "https://example.test/no.png", createdAt: 3, selected: true },
      ],
    });
    expect(looks[0]).toMatchObject({ title: "老孙", url: "https://example.test/sun.png", takes: 2, linkedShots: 1 });
    expect(looks[1]).toMatchObject({ title: "学徒", url: "https://example.test/apprentice.png", takes: 0, linkedShots: 0 });
    expect(filterCharacterLooks(looks, " 工装 ").map((look) => look.id)).toEqual(["c1"]);
    expect(filterCharacterLooks(looks, "学徒").map((look) => look.id)).toEqual(["c2"]);
  });
});

describe("shortcut and character boundary notes", () => {
  it("states no grouping and project-only character history", () => {
    expect(canvasShortcutBoundaryNote()).toMatch(/不成组/);
    expect(characterLookBoundaryNote()).toMatch(/当前项目/);
    expect(characterLookBoundaryNote()).toMatch(/跨项目角色历史/);
  });
});
