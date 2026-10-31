import { describe, expect, it } from "vitest";
import { formatQueueWaitMillisDisplay } from "./platform-console-number-format";
import { queueObservationText, type RunObservation } from "./console-observations";

const run = (partial: Partial<RunObservation>): RunObservation => ({
  runId: "original",
  state: "waiting_external",
  createdAt: "2026-10-25T00:00:00Z",
  firstRunningAt: null,
  queueWaitMillis: null,
  queueKind: "unknown",
  attempts: [],
  ...partial,
});

describe("A23-N02 platform-console number format fidelity", () => {
  it("keeps the established one-decimal second rule for ordinary waits", () => {
    expect(formatQueueWaitMillisDisplay(1250)).toBe("1.3 秒");
    expect(formatQueueWaitMillisDisplay(1000)).toBe("1.0 秒");
    expect(formatQueueWaitMillisDisplay(50)).toBe("0.1 秒");
    expect(formatQueueWaitMillisDisplay(0)).toBe("0.0 秒");
  });

  it("does not round a positive sub-0.1s receipt into an exact 0.0 second claim", () => {
    expect(formatQueueWaitMillisDisplay(1)).toBe("1 毫秒");
    expect(formatQueueWaitMillisDisplay(49)).toBe("49 毫秒");
    expect(formatQueueWaitMillisDisplay(1)).not.toBe("0.0 秒");
    expect(formatQueueWaitMillisDisplay(49)).not.toMatch(/^0\.0/);
  });

  it("wires the same fidelity through queueObservationText for both queue kinds", () => {
    expect(
      queueObservationText(run({ queueKind: "first_running_event", queueWaitMillis: 1250 })),
    ).toBe("首次运行事件前等待 1.3 秒");
    expect(
      queueObservationText(run({ queueKind: "first_running_event", queueWaitMillis: 0, firstRunningAt: "2026-10-25T00:00:00Z" })),
    ).toBe("首次运行事件前等待 0.0 秒");
    expect(
      queueObservationText(run({ queueKind: "first_running_event", queueWaitMillis: 40 })),
    ).toBe("首次运行事件前等待 40 毫秒");
    expect(
      queueObservationText(run({ queueKind: "still_queued", queueWaitMillis: 25 })),
    ).toBe("采样时仍排队，已等待 25 毫秒");
  });
});