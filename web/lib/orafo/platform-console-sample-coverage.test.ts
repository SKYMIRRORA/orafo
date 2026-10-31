import { describe, expect, it } from "vitest";
import {
  buildConsoleSampleCoverage,
  consoleSampleCoverageLines,
  consoleSampleEmptyMessage,
  consoleSampleHasPartialFail,
  consoleSampleIsTruncated,
  consoleSampleOpsCaveat,
  consoleSampleRangeUnknown,
  consoleSampleUnknownKeepsOriginalId,
  mergeConsoleSampleProjectIds,
  mergeConsoleSampleRuns,
} from "./platform-console-sample-coverage";
import type { ParameterExecution } from "./platform-console";

function run(id: string, outcome: ParameterExecution["outcome"] = "open"): ParameterExecution {
  return {
    id,
    projectName: "p",
    outcome,
    modality: "image",
    updatedAt: "2026-10-31T00:00:00.000Z",
    title: id,
  } as ParameterExecution;
}

describe("A21-N01 platform-console sample coverage honesty", () => {
  it("exposes authorized scope, window, truncation, and last-check time", () => {
    const coverage = buildConsoleSampleCoverage({
      projectsListed: 24,
      projectReads: Array.from({ length: 24 }, (_, i) => ({ projectId: "p" + i, ok: true, runs: [] })),
      projectPageHasMore: true,
      projectNextCursor: "cur-1",
      runsKept: 0,
      checkedAt: "2026-10-31T13:00:00.000Z",
    });
    expect(coverage.authorizedScope).toBe("session_active_projects");
    expect(coverage.coverageKind).toBe("sample");
    expect(coverage.fullRangeEnum).toBe(false);
    expect(coverage.projectWindow).toBe(24);
    expect(coverage.runCap).toBe(200);
    expect(coverage.projectPageHasMore).toBe(true);
    expect(coverage.projectNextCursor).toBe("cur-1");
    expect(coverage.lastCheckedAt).toBe("2026-10-31T13:00:00.000Z");
    expect(consoleSampleIsTruncated(coverage)).toBe(true);
    expect(consoleSampleRangeUnknown(coverage)).toBe(true);
    const lines = consoleSampleCoverageLines(coverage).join("|");
    expect(lines).toContain("授权范围");
    expect(lines).toContain("采样窗口");
    expect(lines).toContain("最后核对");
    expect(lines).toContain("2026-10-31T13:00:00.000Z");
    expect(lines).not.toMatch(/(^|[^「])全部覆盖([^」]|$)/);
  });

  it("keeps mid-fail and unscanned ids distinguishable from empty", () => {
    const coverage = buildConsoleSampleCoverage({
      projectsListed: 2,
      projectReads: [
        { projectId: "ok-1", ok: true, runs: [] },
        { projectId: "fail-xyz", ok: false, runs: [] },
      ],
      runsKept: 0,
      checkedAt: "2026-10-31T13:01:00.000Z",
    });
    expect(consoleSampleHasPartialFail(coverage)).toBe(true);
    expect(coverage.projectsUnscannedIds).toEqual(["fail-xyz"]);
    expect(consoleSampleEmptyMessage(coverage, false)).toContain("读取失败");
    expect(consoleSampleEmptyMessage(coverage, false)).toContain("不能推断全范围无待办");
    const lines = consoleSampleCoverageLines(coverage).join("|");
    expect(lines).toContain("fail-xyz");
    expect(lines).toContain("与空样本可辨");
  });

  it("empty sample does not imply full-range no-todos", () => {
    const coverage = buildConsoleSampleCoverage({
      projectsListed: 3,
      projectReads: [
        { projectId: "a", ok: true, runs: [] },
        { projectId: "b", ok: true, runs: [] },
        { projectId: "c", ok: true, runs: [] },
      ],
      runsKept: 0,
      checkedAt: "2026-10-31T13:02:00.000Z",
    });
    const empty = consoleSampleEmptyMessage(coverage, false);
    expect(empty).toContain("不能推断全范围无待办");
    expect(empty).not.toMatch(/没有待办$/);
    expect(consoleSampleOpsCaveat(coverage)).toContain("样本为空不表示全范围无待办");
    expect(consoleSampleCoverageLines(coverage).join("|")).not.toMatch(/(^|[^「])全部覆盖([^」]|$)/); expect(consoleSampleCoverageLines(coverage).join("|")).toContain("无全量枚举能力");
  });

  it("continue-read merge dedupes by id and keeps first", () => {
    const first = run("r1", "open");
    const dup = run("r1", "succeeded");
    const second = run("r2", "failed");
    const merged = mergeConsoleSampleRuns([first], [dup, second]);
    expect(merged.map((item) => item.id)).toEqual(["r1", "r2"]);
    expect(merged[0].outcome).toBe("open");
    expect(mergeConsoleSampleProjectIds(["a", "b"], ["b", "c"])).toEqual(["a", "b", "c"]);
  });

  it("unknown outcome keeps original id", () => {
    expect(consoleSampleUnknownKeepsOriginalId({ id: "run-77", outcome: "unknown" }, "run-77")).toBe(true);
    expect(consoleSampleUnknownKeepsOriginalId({ id: "rewritten", outcome: "unknown" }, "run-77")).toBe(false);
    expect(consoleSampleUnknownKeepsOriginalId({ id: "run-77", outcome: "failed" }, "run-77")).toBe(false);
  });

  it("marks run-list incompleteness and run-cap truncation", () => {
    const coverage = buildConsoleSampleCoverage({
      projectsListed: 1,
      projectReads: [{ projectId: "p1", ok: true, runs: [run("r1")], hasMoreRuns: true }],
      runsKept: 200,
      runsTruncatedByCap: true,
      checkedAt: "2026-10-31T13:03:00.000Z",
    });
    expect(coverage.runListsIncomplete).toBe(true);
    expect(coverage.runsTruncatedByCap).toBe(true);
    expect(consoleSampleIsTruncated(coverage)).toBe(true);
    const lines = consoleSampleCoverageLines(coverage).join("|");
    expect(lines).toContain("nextCursor");
    expect(lines).toContain("只保留最近 200");
  });
});
