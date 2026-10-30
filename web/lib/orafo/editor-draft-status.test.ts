import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { EditorDraftStatus } from "@/components/editor-draft-status";
import type { EditorDraftSnapshot } from "./editor-draft";

const snap = <T,>(value: T | null, recovered = false): EditorDraftSnapshot<T> => ({
  value, saved: true, error: null, recovered, alternatives: [],
});

describe("EditorDraftStatus empty-body quiet", () => {
  it("does not claim 可继续 for a saved draft without body text", () => {
    const empty = renderToStaticMarkup(createElement(EditorDraftStatus, { snapshot: snap({ taskType: "episode.revise", instruction: "" }) }));
    expect(empty).not.toContain("可继续");
    expect(empty).not.toContain("草稿已保存在本机");
    const filled = renderToStaticMarkup(createElement(EditorDraftStatus, { snapshot: snap({ taskType: "episode.revise", instruction: "修订开头" }) }));
    expect(filled).toContain("草稿已保存在本机");
    expect(filled).toContain("可继续");
    const forced = renderToStaticMarkup(createElement(EditorDraftStatus, { snapshot: snap({ instruction: "" }), hasBody: true }));
    expect(forced).toContain("可继续");
  });
});
