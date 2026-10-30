import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const root = join(__dirname, "../..");
const read = (...parts: string[]) => readFileSync(join(root, ...parts), "utf8");

/**
 * Batch18: read-only source-scan for feat-b D5-05～09 (canvas titles)
 * + honesty that 制作卡 mega is NOT claimed done.
 * Does not modify feat-b / emotion / knowledge production beyond reading files.
 * Canvas titles are authoritative — not feat-b handoff ID remapping.
 */
describe("Batch18 acceptance evidence pointers (feat-b D5-05～09)", () => {
  it("D5-05 knowledge truncated search exposes continue-read next page", () => {
    const pages = read("lib/orafo/knowledge-source-pages.ts");
    expect(pages).toContain("mergeKnowledgeSourcePages");
    expect(pages).toContain("knowledgeSourcesContinueAvailable");
    expect(pages).toContain("hasMore");
    expect(pages).toContain("nextCursor");
    const ui = read("components/canvas/drama-project-knowledge.tsx");
    expect(ui).toContain("knowledgeSourcesContinueAvailable");
    expect(ui).toContain("mergeKnowledgeSourcePages");
    expect(ui).toContain("loadMore");
    expect(ui).toMatch(/加载更多知识来源/);
    const openapi = readFileSync(
      join(root, "../backend/internal/httpapi/drama_knowledge_openapi.go"),
      "utf8",
    );
    expect(openapi).toContain("hasMore");
    expect(openapi).toContain("nextCursor");
    expect(openapi).toMatch(/param\("after"/);
  });

  it("D5-06 comparison candidate enforces 4000 char ceiling in UI", () => {
    const lib = read("lib/orafo/emotion-comparison.ts");
    expect(lib).toMatch(/EMOTION_COMPARISON_LIMIT\s*=\s*4000/);
    const ui = read("components/canvas/emotion-comparison.tsx");
    expect(ui).toContain("EMOTION_COMPARISON_LIMIT");
    expect(ui).toContain("maxLength={EMOTION_COMPARISON_LIMIT}");
    expect(ui).toMatch(/已到上限/);
    expect(ui).toContain("Array.from(draft.candidate).length > EMOTION_COMPARISON_LIMIT");
  });

  it("D5-07 keep-candidate returns without closing creation-intent workspace", () => {
    const ws = read("components/canvas/emotion-workspace.tsx");
    expect(ws).toContain("onReturn={() => setComparisonOpen(false)}");
    expect(ws).not.toMatch(/onReturn=\{props\.onClose\}/);
    const cmp = read("components/canvas/emotion-comparison.tsx");
    expect(cmp).toMatch(/保留候选并返回剧本/);
    expect(cmp).toContain("onClick={onReturn}");
  });

  it("D5-08 beat and reveal caps are explained when at limit", () => {
    const ws = read("components/canvas/emotion-workspace.tsx");
    expect(ws).toMatch(/关键节拍（最多 64）/);
    expect(ws).toMatch(/最多标记 64 个关键节拍/);
    expect(ws).toContain('id="emotion-beat-limit"');
    expect(ws).toMatch(/信息揭示（最多 32）/);
    expect(ws).toMatch(/最多 32 条信息揭示/);
    expect(ws).toContain('id="emotion-reveal-limit"');
    expect(ws).toContain('aria-describedby={draft.beats.length >= 64 ? "emotion-beat-limit"');
    expect(ws).toContain('aria-describedby={draft.reveals.length >= 32 ? "emotion-reveal-limit"');
  });

  it("D5-09 novel chapter directory has search and paging", () => {
    const lib = read("lib/orafo/novel-chapter-list.ts");
    expect(lib).toContain("filterNovelChapters");
    expect(lib).toContain("pageNovelChapters");
    expect(lib).toContain("NOVEL_CHAPTER_PAGE_SIZE");
    const ui = read("components/canvas/novel-workspace.tsx");
    expect(ui).toContain("filterNovelChapters");
    expect(ui).toContain("pageNovelChapters");
    expect(ui).toMatch(/搜索或跳转章节/);
    expect(ui).toMatch(/上一页/);
    expect(ui).toMatch(/下一页/);
  });

  it("M-制作卡 / DD mega remain rules-only (no invent done)", () => {
    const film = read("components/canvas/film-production.tsx");
    // planBlocked honesty may exist — that is NOT 制作卡本体 / 端口 / 五批
    expect(film).toContain("planBlocked");
    const canvasTree = [
      "components/canvas/drama-project-knowledge.tsx",
      "components/canvas/novel-workspace.tsx",
      "components/canvas/emotion-workspace.tsx",
      "components/canvas/film-production.tsx",
    ]
      .map((p) => read(p))
      .join("\n");
    // No typed production-card / five-batch product surface claimed landed
    expect(canvasTree).not.toMatch(/五种批处理已落地/);
    expect(canvasTree).not.toMatch(/制作卡本体已实现/);
  });

  it("feat-b CLEAR tip declares no new novel/script honesty slices", () => {
    const clear = readFileSync(
      join(root, "../docs/handoffs/R-1030-trackb-novel-script-honesty-clear.md"),
      "utf8",
    );
    expect(clear).toMatch(/CLEAR/);
    expect(clear).toMatch(/shipped \|\s*\*\*none\*\*/);
  });

  it("Batch18 ledger exists and follows canvas titles for D5-05～09", () => {
    const ledger = readFileSync(
      join(root, "../docs/design/2026-10-30-canvas-acceptance-ledger-batch18.md"),
      "utf8",
    );
    expect(ledger).toContain("Batch18");
    expect(ledger).toMatch(/follows canvas titles/);
    expect(ledger).toContain("D5-05");
    expect(ledger).toContain("D5-09");
    expect(ledger).toMatch(/已对账 GREEN/);
    expect(ledger).toMatch(/仍属非薄片\/他轨/);
    expect(ledger).toMatch(/CLEAR 待命/);
  });
});
