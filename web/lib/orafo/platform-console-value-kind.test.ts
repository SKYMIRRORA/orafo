import { describe, expect, it } from "vitest";
import {
  PARAM_VALUE_KIND_LABEL,
  selectedRunQueueWaitValue,
} from "./platform-console-value-kind";
import type { RunObservation } from "./console-observations";

function observation(partial: Partial<RunObservation>): RunObservation {
  return {
    runId: "11111111-1111-1111-1111-111111111111",
    state: "running",
    createdAt: "2026-10-31T00:00:00.000Z",
    firstRunningAt: "2026-10-31T00:00:01.000Z",
    queueWaitMillis: null,
    queueKind: "unknown",
    attempts: [],
    ...partial,
  };
}

describe("A22-N01 platform-console value kind honesty", () => {
  it("labels kinds with distinct Chinese tags", () => {
    expect(PARAM_VALUE_KIND_LABEL.configured).toBe("配置/请求");
    expect(PARAM_VALUE_KIND_LABEL.estimate).toBe("估算");
    expect(PARAM_VALUE_KIND_LABEL.measured).toBe("实测");
    expect(PARAM_VALUE_KIND_LABEL.unknown).toBe("未知");
    expect(PARAM_VALUE_KIND_LABEL.read_fail).toBe("读取失败");
  });

  it("distinguishes observation read_fail from missing-from-sample unknown", () => {
    const failed = selectedRunQueueWaitValue({ observationsStatus: "read_fail" });
    const missing = selectedRunQueueWaitValue({ observationsStatus: "ok", observation: null });
    expect(failed.kind).toBe("read_fail");
    expect(missing.kind).toBe("unknown");
    expect(failed.kind).not.toBe(missing.kind);
    expect(failed.display).toContain("读取失败");
    expect(failed.display).toContain("不等于实测为零");
    expect(missing.display).toContain("无来源");
    expect(failed.measuredMillis).toBeUndefined();
    expect(missing.measuredMillis).toBeUndefined();
  });

  it("never shows measured or measured zero without a credible receipt", () => {
    const pending = selectedRunQueueWaitValue({ observationsStatus: "pending" });
    const nullMs = selectedRunQueueWaitValue({
      observationsStatus: "ok",
      observation: observation({ queueWaitMillis: null, queueKind: "first_running_event" }),
    });
    const badMs = selectedRunQueueWaitValue({
      observationsStatus: "ok",
      observation: observation({ queueWaitMillis: -1, queueKind: "first_running_event" }),
    });
    for (const row of [pending, nullMs, badMs]) {
      expect(row.kind).toBe("unknown");
      expect(row.display).not.toContain("【实测】");
      expect(row.measuredMillis).toBeUndefined();
    }
    expect(nullMs.display).toContain("不显示实测零");
  });

  it("refuses to treat an untyped millisecond value as measured", () => {
    const row = selectedRunQueueWaitValue({
      observationsStatus: "ok",
      observation: observation({ queueWaitMillis: 0, queueKind: "mystery" }),
    });
    expect(row.kind).toBe("unknown");
    expect(row.display).not.toContain("【实测】");
    expect(row.measuredMillis).toBeUndefined();
  });

  it("labels a credible first-running receipt as measured, including legitimate zero", () => {
    const zero = selectedRunQueueWaitValue({
      observationsStatus: "ok",
      observation: observation({ queueWaitMillis: 0, queueKind: "first_running_event", firstRunningAt: "2026-10-31T00:00:00.000Z" }),
    });
    const positive = selectedRunQueueWaitValue({
      observationsStatus: "ok",
      observation: observation({ queueWaitMillis: 1500, queueKind: "still_queued" }),
    });
    expect(zero.kind).toBe("measured");
    expect(zero.kindLabel).toBe("实测");
    expect(zero.measuredMillis).toBe(0);
    expect(zero.display).toContain("【实测】");
    expect(zero.display).toContain("首次运行事件前等待");
    expect(positive.kind).toBe("measured");
    expect(positive.measuredMillis).toBe(1500);
    expect(positive.display).toContain("采样时仍排队");
  });
});