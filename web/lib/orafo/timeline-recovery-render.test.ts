import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { TimelineRecoveryContent } from "@/components/timeline/timeline-recovery";
import { TimelineEditTools } from "@/components/timeline/timeline-edit-tools";
import { FilmTimeline } from "@/components/timeline/film-timeline";
import { ShotPlanPanel, StudioModules } from "@/components/studio-modules";
import { createProject } from "@/lib/studio";
import type { TimelineCommandOperation } from "./timeline-command-journal";
import type { FilmTimelineView } from "./timeline";

const persistedPending = vi.hoisted(() => ({ count: null as number | null }));
vi.mock("react", async importOriginal => {
  const react = await importOriginal<typeof import("react")>();
  return { ...react, useState: ((initial: unknown) => {
    const state = react.useState(initial);
    // SSR does not run the journal subscription. Project its restored count into
    // the real editor while keeping every later hook and recovery control real.
    if (persistedPending.count !== null && initial === 0) {
      const count = persistedPending.count; persistedPending.count = null;
      return [count, state[1]];
    }
    return state;
  }) as typeof react.useState };
});

describe("ordinary editing boundaries", () => {
  it("exposes original pending identities and only read recovery actions, without dispatching on render", () => {
    const recover = vi.fn(), more = vi.fn(), rows = [{ id: "original-command", request: { type: "timeline.edit" }, state: "pending" }] as unknown as TimelineCommandOperation[];
    const html = renderToStaticMarkup(createElement(TimelineRecoveryContent, { rows, disabled: false, message: "原回执尚未可见", more: true, onRecover: recover, onMore: more }));
    for (const s of ["剪辑原操作与恢复", "original-command", "待核对", "查询原剪辑操作", "更多本机剪辑记录", "不重新发送", "不自动续发"]) expect(html).toContain(s);
    expect(html).toContain("open=\"\""); expect(html).not.toContain("重新提交"); expect(recover).not.toHaveBeenCalled(); expect(more).not.toHaveBeenCalled();
    expect(html).not.toMatch(/<button[^>]*disabled[^>]*>查询原剪辑操作<\/button>/);
    const inFlight = renderToStaticMarkup(createElement(TimelineRecoveryContent, { rows, disabled: true, message: "", more: false, onRecover: recover, onMore: more }));
    expect(inFlight).toMatch(/<button[^>]*disabled[^>]*>查询原剪辑操作<\/button>/);
  });
  it("keeps a restored pending mutation blocked without marking the whole readable editor as an active request", () => {
    const view = { picture: [], narration: [], captions: [], tracks: [], shots: [], media: [], durationTick: 1000, titles: {}, materials: [], sources: {} } as FilmTimelineView;
    persistedPending.count = 1;
    let html: string;
    try {
      html = renderToStaticMarkup(createElement(FilmTimeline, { view, busy: false, apiRef: { current: null }, onClose: vi.fn(), onEdit: vi.fn(), onShot: vi.fn(), onExport: vi.fn() }));
    } finally { persistedPending.count = null; }
    expect(html).toContain('aria-label="时间线" aria-busy="false"');
    expect(html).toMatch(/<fieldset[^>]*class="film-timeline-tools"[^>]*disabled/);
    expect(html).toMatch(/<button[^>]*class="film-export"[^>]*disabled[^>]*>导出<\/button>/);
  });
  it("keeps local history empty rather than borrowing another scope or suggesting a resend", () => {
    const html = renderToStaticMarkup(createElement(TimelineRecoveryContent, { rows: [], disabled: false, message: "", more: false, onRecover: vi.fn(), onMore: vi.fn() }));
    expect(html).toContain("本机没有此账号与工程"); expect(html).not.toContain("data-timeline-command"); expect(html).not.toContain("查询原剪辑操作</button>");
  });
  it("names planned shot duration accurately and links to the original editor without editing during render", () => {
    const project = createProject({ title: "原稿", kind: "video", prompt: "", style: "写实", ratio: "16:9" }), change = vi.fn(), open = vi.fn();
    const tabs = renderToStaticMarkup(createElement(StudioModules, { project, assets: [], onChange: change, onOpenTimeline: open }));
    expect(tabs).toContain("镜头计划"); expect(tabs).not.toContain(">时间线</button>");
    const plan = renderToStaticMarkup(createElement(ShotPlanPanel, { project, onChange: change, onOpenTimeline: open }));
    expect(plan).toContain("预计时长"); expect(plan).toContain("单独编辑"); expect(plan).toContain("打开实际剪辑"); expect(change).not.toHaveBeenCalled(); expect(open).not.toHaveBeenCalled();
  });
  it("offers the real unselected Take explicitly without claiming node adoption or substituting an Asset", () => {
    const view = { picture: [], narration: [], captions: [], tracks: [{ id: "track", kind: "video" }], shots: [], media: [], durationTick: 1000, titles: {}, materials: [{ entityId: "owner", takeId: "actual-unselected-take", assetId: "actual-asset", mimeType: "image/png", title: "原件", selected: false }], sources: { "actual-unselected-take": { url: "/api/v1/assets/actual-asset/file", mimeType: "image/png" } } } as FilmTimelineView;
    const edit = vi.fn(), html = renderToStaticMarkup(createElement(TimelineEditTools, { view, playheadTick: 0, busy: false, onEdit: edit }));
    expect(html).toContain('value="actual-unselected-take"'); expect(html).toContain("节点未采用"); expect(html).not.toContain("节点已采用"); expect(edit).not.toHaveBeenCalled();
  });
  it("shows explicit undo only for complete, accepted and not yet undone original editing commands", () => {
    const onUndo = vi.fn(), op = { id: "original-command", state: "accepted", request: { type: "timeline.edit", scope: { entityIds: [], usageIds: [] } }, result: { revisions: {}, changes: [{ resourceType: "clip", resourceId: "00000000-0000-4000-8000-000000000001", after: { entity_id: "00000000-0000-4000-8000-000000000002" } }] } } as unknown as TimelineCommandOperation;
    const props = { rows: [op], disabled: false, message: "", more: false, onRecover: vi.fn(), onMore: vi.fn(), onUndo };
    expect(renderToStaticMarkup(createElement(TimelineRecoveryContent, props))).toContain("撤销这次剪辑");
    const done = renderToStaticMarkup(createElement(TimelineRecoveryContent, { ...props, rows: [{ ...op, undoneBy: "undo-original-id" }] })); expect(done).toContain("原修改已撤销"); expect(done).not.toContain("撤销这次剪辑</button>"); expect(onUndo).not.toHaveBeenCalled();
  });
});
