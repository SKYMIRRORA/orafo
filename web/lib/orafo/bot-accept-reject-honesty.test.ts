import { describe, expect, it } from "vitest";
import type { BotTask } from "./bot-agent-crosslink";
import {
  BOT_ACCEPT_REJECT_API_AVAILABLE,
  attemptBotAcceptReject,
  botAcceptRejectControls,
  botAcceptRejectIntendedStatus,
  botAcceptRejectNotWiredMessage,
  botAcceptRejectWiredMessage,
} from "./bot-accept-reject-honesty";

function baseTask(overrides: Partial<BotTask> = {}): BotTask {
  return {
    id: "task-1",
    title: "task",
    status: "review",
    successCriteria: ["ok"],
    parentGoalId: "goal-1",
    createdAt: "2026-10-31T09:00:00.000Z",
    updatedAt: "2026-10-31T09:00:00.000Z",
    resultRef: "local:mock-draft-1",
    ...overrides,
  };
}

describe("bot accept/reject inventory + not-wired path", () => {
  it("reports no real API available (module flag)", () => {
    expect(BOT_ACCEPT_REJECT_API_AVAILABLE).toBe(false);
  });

  it("shows controls only for review; buttons disabled with not-wired kind", () => {
    const review = botAcceptRejectControls(baseTask({ status: "review" }));
    expect(review.visible).toBe(true);
    expect(review.approveDisabled).toBe(true);
    expect(review.rejectDisabled).toBe(true);
    expect(review.kind).toBe("not-wired");
    expect(review.notWiredMessage).toContain("尚未接线");
    expect(review.notWiredMessage).toContain("不会假成功");

    const running = botAcceptRejectControls(baseTask({ status: "running" }));
    expect(running.visible).toBe(false);
    expect(running.approveDisabled).toBe(true);
    expect(running.rejectDisabled).toBe(true);
    expect(running.kind).toBeNull();
  });

  it("attempt without API is not-wired and never changes status (no fake success)", () => {
    const before = baseTask({ status: "review" });
    const approve = attemptBotAcceptReject(before, "approve");
    expect(approve.kind).toBe("not-wired");
    expect(approve.task).toEqual(before);
    expect(approve.task.status).toBe("review");
    expect(approve.task.status).not.toBe("done");
    expect(approve.message).toBe(botAcceptRejectNotWiredMessage("approve"));

    const reject = attemptBotAcceptReject(before, "reject");
    expect(reject.kind).toBe("not-wired");
    expect(reject.task).toEqual(before);
    expect(reject.message).toBe(botAcceptRejectNotWiredMessage("reject"));
  });

  it("documents intended status: approve->done; reject unset until product-clear", () => {
    expect(botAcceptRejectIntendedStatus("approve")).toBe("done");
    expect(botAcceptRejectIntendedStatus("reject")).toBeNull();
  });
});

describe("wired empty != error != success (forceApiAvailable test hook)", () => {
  it("success approve sets done with distinct message", () => {
    const before = baseTask({ status: "review" });
    const result = attemptBotAcceptReject(before, "approve", {
      forceApiAvailable: true,
      simulate: "success",
      now: "2026-10-31T13:00:00.000Z",
    });
    expect(result.kind).toBe("success");
    expect(result.task.status).toBe("done");
    expect(result.task.updatedAt).toBe("2026-10-31T13:00:00.000Z");
    expect(result.message).toBe(botAcceptRejectWiredMessage("success", "approve"));
    expect(result.message).not.toBe(botAcceptRejectWiredMessage("empty", "approve"));
    expect(result.message).not.toBe(botAcceptRejectWiredMessage("error", "approve"));
  });

  it("empty leaves status unchanged and is not success", () => {
    const before = baseTask({ status: "review" });
    const result = attemptBotAcceptReject(before, "approve", {
      forceApiAvailable: true,
      simulate: "empty",
    });
    expect(result.kind).toBe("empty");
    expect(result.task).toEqual(before);
    expect(result.message).toContain("没有可应用的结果");
    expect(result.message).toContain("不是成功");
  });

  it("error leaves status unchanged and is not success", () => {
    const before = baseTask({ status: "review" });
    const result = attemptBotAcceptReject(before, "reject", {
      forceApiAvailable: true,
      simulate: "error",
      errorMessage: "mock accept/reject fail",
    });
    expect(result.kind).toBe("error");
    expect(result.task.status).toBe("review");
    expect(result.message).toBe("mock accept/reject fail");
  });

  it("reject success without product-clear target does not invent status (empty honesty)", () => {
    const before = baseTask({ status: "review" });
    const result = attemptBotAcceptReject(before, "reject", {
      forceApiAvailable: true,
      simulate: "success",
    });
    expect(result.kind).toBe("empty");
    expect(result.task.status).toBe("review");
    expect(result.message).toContain("尚未在产品说明中定稿");
  });
});
