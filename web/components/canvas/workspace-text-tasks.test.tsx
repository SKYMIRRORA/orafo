import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { WorkspaceTextTasks } from "./workspace-text-tasks";
import type { RecoveredTextTaskRecord, TextTaskHistoryEntry, TextTaskRecord } from "@/lib/orafo/text-task-history";

const id = (value: number) => `11111111-1111-4111-8111-${String(value).padStart(12, "0")}`;
const recovered = (state: string): RecoveredTextTaskRecord => ({
  runId: id(1), projectId: id(2), cardId: id(3), kind: "node", instruction: "只读核对原候选。",
  mode: "general", createdAt: Date.parse("2026-10-20T10:00:00Z"), state,
  recoveredFromServer: true, serverUpdatedAt: 100,
});
const original = (state: string): TextTaskRecord => ({
  runId: id(1), projectId: id(2), cardId: id(3), kind: "node", instruction: "只读核对原候选。",
  mode: "general", createdAt: Date.parse("2026-10-20T10:00:00Z"), state, sourceHash: "a".repeat(64),
});

function markup(record: TextTaskHistoryEntry) {
  const onCancel = vi.fn();
  const html = renderToStaticMarkup(createElement(WorkspaceTextTasks, {
    records: [record], cardTitle: () => "原图片节点", onFocus: vi.fn(), onReview: vi.fn(),
    onCancel, onRefresh: vi.fn(),
  }));
  return { html, onCancel };
}

describe("server-recovered task controls", () => {
  it.each(["queued", "running", "paused", "waiting_external", "waiting_approval"])("does not expose cancellation for a read-only recovered %s Run", state => {
    const { html, onCancel } = markup(recovered(state));
    expect(html).toContain("原图片节点");
    expect(html).not.toContain("取消");
    expect(onCancel).not.toHaveBeenCalled();
  });

  it.each(["queued", "running"])("preserves cancellation on an original browser-indexed %s Run", state => {
    const { html, onCancel } = markup(original(state));
    expect(html).toContain("取消");
    expect(onCancel).not.toHaveBeenCalled();
  });

  it("still lets a successful recovered Run expose its read-only reply entry", () => {
    const { html } = markup(recovered("succeeded"));
    expect(html).toContain("查看回复");
    expect(html).not.toContain("取消");
  });
});
