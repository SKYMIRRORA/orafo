/** Home 灵感区 surface honesty: load-fail vs empty vs filter-empty. */

export type InspirationPhase = "loading" | "error" | "ready";

export type InspirationStateInput = {
  phase: InspirationPhase;
  /** Ideas before category filter. */
  totalCount: number;
  /** Ideas after category filter (what the gallery would show). */
  visibleCount: number;
};

export type InspirationSurface =
  | { kind: "loading"; title: string; detail: string }
  | { kind: "error"; title: string; detail: string; action: string }
  | { kind: "empty"; title: string; detail: string; action: string }
  | { kind: "filter-empty"; title: string; detail: string; action: string };

/**
 * Returns a surface notice when the inspiration gallery should not render cards.
 * Distinguishes 加载失败 from 空 and from 分类无匹配 — never treats load-fail as empty.
 */
export function inspirationSurfaceState(input: InspirationStateInput): InspirationSurface | null {
  if (input.phase === "loading") {
    return {
      kind: "loading",
      title: "正在读取灵感",
      detail: "灵感示例正在读取，稍候就会显示。",
    };
  }
  if (input.phase === "error") {
    return {
      kind: "error",
      title: "灵感暂时没有读出来",
      detail: "不是没有灵感，只是这一次没有读出来。可以再试一次，或去灵感广场看看。",
      action: "再试一次",
    };
  }
  if (input.visibleCount > 0) return null;
  if (input.totalCount === 0) {
    return {
      kind: "empty",
      title: "暂时没有灵感示例",
      detail: "平台创意示例暂未准备好。可以去灵感广场或社区看真实作品。",
      action: "去灵感广场",
    };
  }
  return {
    kind: "filter-empty",
    title: "这个分类暂时没有灵感",
    detail: "换个分类，或查看全部灵感示例。",
    action: "查看全部",
  };
}
