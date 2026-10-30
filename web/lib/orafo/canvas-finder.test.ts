import { describe, expect, it } from "vitest";
import type { GraphNode } from "@/lib/studio";
import { FINDER_PAGE_SIZE, rankNodes, searchNodes } from "@/components/canvas/canvas-finder";

function node(id: string, title: string): GraphNode {
  return { id, kind: "shot", title, prompt: `${title} 描述`, image: "", position: { x: 0, y: 0 }, width: 100, height: 100 };
}

describe("canvas finder search pages", () => {
  it("caps the first page and still ranks the full set for 查找更多", () => {
    const nodes = Array.from({ length: 20 }, (_, index) => node(`n${index}`, `夜戏 ${index}`));
    expect(searchNodes(nodes, "夜戏")).toHaveLength(FINDER_PAGE_SIZE);
    const ranked = rankNodes(nodes, "夜戏");
    expect(ranked).toHaveLength(20);
    expect(searchNodes(nodes, "夜戏", FINDER_PAGE_SIZE * 2)).toHaveLength(16);
    expect(searchNodes(nodes, "夜戏", 100)).toEqual(ranked);
  });

  it("returns an honest empty list when nothing matches", () => {
    expect(searchNodes([node("a", "晨光")], "夜戏")).toEqual([]);
    expect(rankNodes([node("a", "晨光")], "夜戏")).toEqual([]);
  });
});
