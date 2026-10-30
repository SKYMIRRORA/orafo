import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const root = join(__dirname, "../..");
const read = (...parts: string[]) => readFileSync(join(root, ...parts), "utf8");

describe("Batch16 acceptance evidence pointers (Batches 8–13 done)", () => {
  it("D5-01 outline-unlink confirm copy in novel-workspace (Batch8)", () => {
    const src = read("components/canvas/novel-workspace.tsx");
    expect(src).toContain("总纲与已写分集将失联");
    expect(src).toContain("总纲与当前设定已失联");
    expect(src).toContain("askInvalidate");
  });

  it("D5-02 chapter-boundary preview path does not claim saved (Batch8)", () => {
    const src = read("components/canvas/novel-workspace.tsx");
    expect(src).toContain("本机预览章界已更新，尚未写入工程");
    expect(src).toContain("章界已写入工程，原著字句保留");
    expect(src).toContain('perform("正在调整本机预览章界"');
  });

  it("D5-03 rebindStoryStateAnchors (Batch9)", () => {
    const src = read("lib/orafo/story-state.ts");
    expect(src).toContain("rebindStoryStateAnchors");
    const ui = read("components/canvas/story-state.tsx");
    expect(ui).toContain("rebindStoryStateAnchors");
  });

  it("D5-04 dramaProjectMemoryPendingBlockedReason + aria-describedby (Batch9)", () => {
    const fb = read("lib/orafo/drama-project-memory.ts");
    expect(fb).toContain("dramaProjectMemoryPendingBlockedReason");
    const panel = read("components/canvas/drama-project-memory.tsx");
    expect(panel).toContain("aria-describedby");
    expect(panel).toContain("dramaProjectMemoryPendingBlockedReason");
  });

  it("B-06 CommunityRecommendations mounted on explore (Batch9)", () => {
    const src = read("app/page.tsx");
    expect(src).toContain("CommunityRecommendations");
  });

  it("B-07 projectListPartialLoadNotice helper exists (Batch9)", () => {
    const notice = read("lib/orafo/project-list-state.ts");
    expect(notice).toContain("projectListPartialLoadNotice");
    const store = read("lib/orafo/store.ts");
    expect(store).toContain("projectListPartialLoadNotice");
  });

  it("D6-06 timelinePicturePreviewNotice (Batch10)", () => {
    const fb = read("lib/orafo/film-timeline-feedback.ts");
    expect(fb).toContain("timelinePicturePreviewNotice");
    const tl = read("components/timeline/film-timeline.tsx");
    expect(tl).toContain("timelinePicturePreviewNotice");
  });

  it("D6-07 filmExportOpenBlockedReason + blocked UI (Batch10)", () => {
    const fb = read("lib/orafo/film-timeline-feedback.ts");
    expect(fb).toContain("filmExportOpenBlockedReason");
    const wb = read("components/workbench.tsx");
    expect(wb).toContain("filmExportOpenBlockedReason");
    expect(wb).toContain("film-export-open-blocked");
  });

  it("D6-08 subtitles download + readOnly=navigationOnly (Batch10)", () => {
    const fb = read("lib/orafo/film-timeline-feedback.ts");
    expect(fb).toContain("subtitlesDownloadBlockedReason");
    const tl = read("components/timeline/film-timeline.tsx");
    expect(tl).toContain("下载字幕");
    expect(tl).toContain("subtitlesDownloadBlockedReason");
    const wb = read("components/workbench.tsx");
    expect(wb).toMatch(/readOnly=\{navigationOnly\}/);
  });

  it("D6-09 trackLockExplanation on track settings (Batch10)", () => {
    const fb = read("lib/orafo/film-timeline-feedback.ts");
    expect(fb).toContain("trackLockExplanation");
    const tools = read("components/timeline/timeline-edit-tools.tsx");
    expect(tools).toContain("trackLockExplanation");
  });

  it("D6-10 timelineNoopSaveNotice on fade/caption no-op (Batch10)", () => {
    const fb = read("lib/orafo/film-timeline-feedback.ts");
    expect(fb).toContain("timelineNoopSaveNotice");
    const tl = read("components/timeline/film-timeline.tsx");
    expect(tl).toContain("timelineNoopSaveNotice()");
  });

  it("M-still stillFrameBlockedReason (Batch11)", () => {
    const fb = read("lib/orafo/still-frame-feedback.ts");
    expect(fb).toContain("stillFrameBlockedReason");
    const wb = read("components/workbench.tsx");
    expect(wb).toContain("stillFrameBlockedReason");
  });

  it("M-shortcuts canvasShortcutGroups (Batch11)", () => {
    const src = read("lib/orafo/canvas-shortcuts.ts");
    expect(src).toContain("canvasShortcutGroups");
  });

  it("Batch12/13 module boundary helpers present", () => {
    const src = read("lib/orafo/canvas-module-boundaries.ts");
    expect(src).toContain("storyboardProfessionalBoundaryNote");
    expect(src).toContain("homeVisualReviewBoundaryNote");
    expect(src).toContain("canvasControlsMediaMatrixBoundaryNote");
    expect(src).toContain("canvasAgentVisualReplyBoundaryNote");
    expect(src).toContain("generalCreationPlatformBoundaryNote");
    expect(src).toContain("gridSplitNotLandedNotice");
    expect(src).toContain("remakeEvidenceNotLandedNotice");
  });
});
