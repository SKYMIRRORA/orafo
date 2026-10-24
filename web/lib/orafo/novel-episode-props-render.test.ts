import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { EpisodeProp } from "@/components/canvas/novel-episode-props";
import { ids } from "./fixtures";
import type { NovelEpisodeProp } from "./novel-episode-props";

const prop: NovelEpisodeProp = { linkId: ids.rel, linkRevision: 2, entity: { id: ids.note, type: "prop", title: "铜钥匙", content: "原著的证据说明", revision: 3 }, takes: [{ id: ids.take, entityId: ids.note, assetId: ids.asset, revision: 4, selected: true, createdAt: "2026-10-24T00:00:00Z" }], assets: [{ id: ids.asset, name: "原著钥匙.png", mimeType: "image/png", sha256: "a".repeat(64) }], fresh: true, childEntityIds: [] };
describe("production episode original prop source controls", () => {
  it("requires an explicit original image choice and separate manual adoption", () => {
    const onReuse = vi.fn();
    const html = renderToStaticMarkup(createElement(EpisodeProp, { prop, anchors: [], busy: false, onReuse }));
    expect(html).toContain("原著已采用");
    expect(html).toContain("明确选择原著原件");
    expect(html).toContain("新图片仅加入候选");
    expect(html).toContain('disabled="">关联为本集道具候选');
    expect(onReuse).not.toHaveBeenCalled();
  });
  it("keeps an unavailable child target identity instead of silently creating another prop", () => {
    const html = renderToStaticMarkup(createElement(EpisodeProp, { prop: { ...prop, childEntityIds: [ids.takeNew] }, anchors: [], busy: false, onReuse: vi.fn() }));
    expect(html).toContain(`value="${ids.takeNew}" selected=""`);
    expect(html).toContain("原关联道具已不可用，请明确重选");
    expect(html).toContain('disabled="">关联为本集道具候选');
  });
  it("makes stale original sources visibly unavailable and escapes evidence text", () => {
    const html = renderToStaticMarkup(createElement(EpisodeProp, { prop: { ...prop, fresh: false, reason: "原著资料已改版", entity: { ...prop.entity, content: "<script>bad</script>" } }, anchors: [], busy: false, onReuse: vi.fn() }));
    expect(html).toContain("原著资料已改版");
    expect(html).toContain('<fieldset disabled="">');
    expect(html).toContain("&lt;script&gt;");
    expect(html).not.toContain("<script>");
  });
});
