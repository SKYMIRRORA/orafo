import { describe, expect, it } from "vitest";
import { speechCaptionId } from "./caption";
import { filmCheckNotice, filmExportAction, filmExportProblems, filmSubtitleExportRequest, srtCueCount } from "./film-export";

const poster = "dddddddd-dddd-4ddd-8ddd-dddddddddddd";
const earlier = "33333333-3333-4333-8333-333333333333";
const shotA = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const shotB = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
const captionA = speechCaptionId(shotA);
const captionB = speechCaptionId(shotB);

describe("film export check", () => {
  it("lists a shot with no adopted picture and a caption that ends after the shot", () => {
    expect(captionA).toBeTruthy();
    const problems = filmExportProblems({
      shots: [
        { id: poster, duration: 9, kind: "poster", notes: "海报上的字" },
        { id: shotA, duration: 4, notes: "" },
      ],
      adopted: [],
      narration: [],
      captions: [{ id: captionA ?? "", endTick: 5000 }],
      clips: [{ entityId: shotA, startTick: 0, durationTick: 4000 }],
    });
    expect(problems).toEqual([
      { shotId: shotA, kind: "first-frame", label: "缺首帧" },
      { shotId: shotA, kind: "caption", label: "字幕超出该镜范围" },
    ]);
    expect(problems.some((item) => item.shotId === poster)).toBe(false);
  });

  it("lists missing speech only for a non-empty line without narration", () => {
    const problems = filmExportProblems({
      shots: [
        { id: shotA, duration: 4, notes: "  你好  " },
        { id: shotB, duration: 4, notes: "   " },
      ],
      adopted: [
        { shotId: shotA, mimeType: "image/png" },
        { shotId: shotB, mimeType: "video/mp4" },
      ],
      narration: [
        { shotId: shotA, durationTick: 0 },
        { shotId: shotB, durationTick: 1200 },
      ],
      captions: [],
      clips: [
        { entityId: shotA, startTick: 0, durationTick: 4000 },
        { entityId: shotB, startTick: 4000, durationTick: 4000 },
      ],
    });
    expect(problems).toEqual([{ shotId: shotA, kind: "speech", label: "缺配音" }]);
  });

  it("returns a clean list when first frames, speech, and captions fit", () => {
    const problems = filmExportProblems({
      shots: [
        { id: poster, duration: 9, kind: "poster", notes: "不检查" },
        { id: shotA, duration: 4, notes: "你好" },
        { id: shotB, duration: 5 },
      ],
      adopted: [
        { shotId: shotA, mimeType: "image/jpeg" },
        { shotId: shotB, mimeType: "video/mp4" },
      ],
      narration: [{ shotId: shotA, durationTick: 2000 }],
      captions: [
        { id: captionA ?? "", endTick: 4000 },
        { id: "not-a-speech-caption", endTick: 999999 },
      ],
      clips: [{ entityId: shotA, startTick: 0, durationTick: 4000 }],
    });
    expect(problems).toEqual([]);
    expect(filmCheckNotice(problems)).toBe("校验通过");
    expect(filmExportAction(problems)).toEqual({ render: true, format: "mp4" });
    expect(JSON.stringify(filmExportAction(problems))).not.toContain("render/");
  });

  it("uses the summed shot end when that picture clip is absent", () => {
    expect(captionB).toBeTruthy();
    const problems = filmExportProblems({
      shots: [
        { id: poster, duration: 9, kind: "poster" },
        { id: earlier, duration: 4 },
        { id: shotB, duration: 5, notes: "" },
      ],
      adopted: [
        { shotId: earlier, mimeType: "image/png" },
        { shotId: shotB, mimeType: "image/png" },
      ],
      captions: [{ id: captionB ?? "", endTick: 9001 }],
      clips: [],
    });
    expect(problems).toEqual([{ shotId: shotB, kind: "caption", label: "字幕超出该镜范围" }]);
    const fitting = filmExportProblems({
      shots: [
        { id: poster, duration: 9, kind: "poster" },
        { id: earlier, duration: 4 },
        { id: shotB, duration: 5 },
      ],
      adopted: [{ shotId: earlier, mimeType: "image/png" }, { shotId: shotB, mimeType: "image/png" }],
      captions: [{ id: captionB ?? "", endTick: 9000 }],
      clips: [],
    });
    expect(fitting).toEqual([]);
  });

  it("counts existing subtitle cues without encoding a second file", () => {
    const body = "1\n00:00:00,000 --> 00:00:04,000\n你好\n\n2\n00:00:04,000 --> 00:00:08,000\n再见\n\n";
    expect(srtCueCount(body)).toBe(2);
    expect(srtCueCount("")).toBe(0);
    expect(filmCheckNotice([{ shotId: shotA }])).toBe("1 处需要补上");
    expect(filmExportAction([{ shotId: shotA }])).toEqual({ render: false });
    const request = filmSubtitleExportRequest("project", "branch");
    expect(request).toEqual({ method: "POST", path: "/projects/project/exports", body: { format: "srt", branchId: "branch" } });
    expect(request.path).not.toContain("render");
    expect(JSON.stringify(request.body)).not.toContain("mp4");
  });
});
