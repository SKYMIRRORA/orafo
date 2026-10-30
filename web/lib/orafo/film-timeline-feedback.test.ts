import { describe, expect, it } from "vitest";
import {
  filmExportOpenBlockedReason,
  subtitlesDownloadBlockedReason,
  timelineNoopSaveNotice,
  timelinePicturePreviewNotice,
  trackLockExplanation,
} from "./film-timeline-feedback";

describe("film timeline honest feedback", () => {
  it("explains missing adopted picture when preview is on", () => {
    expect(timelinePicturePreviewNotice({ showPicture: false, hasActivePicture: false, hasPictureSource: false })).toBeNull();
    expect(timelinePicturePreviewNotice({ showPicture: true, hasActivePicture: true, hasPictureSource: true })).toBeNull();
    expect(timelinePicturePreviewNotice({ showPicture: true, hasActivePicture: false, hasPictureSource: false })).toMatch(/没有已采用的画面/);
    expect(timelinePicturePreviewNotice({ showPicture: true, hasActivePicture: true, hasPictureSource: false })).toMatch(/没有可读取的采用素材源/);
  });

  it("blocks export dialog open without branch or save", () => {
    expect(filmExportOpenBlockedReason({ branchId: "b", hasSave: true })).toBeNull();
    expect(filmExportOpenBlockedReason({ branchId: "", hasSave: true })).toMatch(/分支/);
    expect(filmExportOpenBlockedReason({ branchId: "b", hasSave: false })).toMatch(/保存入口/);
  });

  it("names noop save, lock meaning, and subtitle blockers", () => {
    expect(timelineNoopSaveNotice()).toMatch(/没有改动/);
    expect(trackLockExplanation()).toMatch(/锁定后/);
    expect(subtitlesDownloadBlockedReason({ hasHandler: true, captionCount: 2, branchId: "b" })).toBeNull();
    expect(subtitlesDownloadBlockedReason({ hasHandler: false, captionCount: 0, branchId: "b" })).toMatch(/尚未接线/);
    expect(subtitlesDownloadBlockedReason({ hasHandler: true, captionCount: 1, branchId: null })).toMatch(/分支/);
  });
});
