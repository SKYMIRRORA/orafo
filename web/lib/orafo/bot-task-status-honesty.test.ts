import { describe, expect, it } from "vitest";
import type { BotTask } from "./bot-agent-crosslink";
import {
  BOT_TASK_STATUSES,
  agentWritebackMessage,
  attemptAgentCreativeWriteback,
  botTaskBlockedReasonOk,
  botTaskStatusDisplay,
  botTaskStatusKind,
  botTaskStatusLabel,
  demoBlockedBotTask,
} from "./bot-task-status-honesty";

function baseTask(overrides: Partial<BotTask> = {}): BotTask {
  return {
    id: "task-1",
    title: "写一段旁白",
    status: "running",
    successCriteria: ["旁白可朗读"],
    parentGoalId: "goal-1",
    createdAt: "2026-10-31T09:00:00.000Z",
    updatedAt: "2026-10-31T09:00:00.000Z",
    ...overrides,
  };
}

describe("bot task status labels / kinds", () => {
  it("covers the mod-5 status set without inventing extras", () => {
    expect([...BOT_TASK_STATUSES]).toEqual([
      "draft",
      "planned",
      "running",
      "blocked",
      "review",
      "done",
      "failed",
      "cancelled",
    ]);
    for (const status of BOT_TASK_STATUSES) {
      expect(botTaskStatusKind(status)).toBe(status);
      expect(botTaskStatusLabel(status).length).toBeGreaterThan(0);
    }
  });

  it("keeps review label distinct from done", () => {
    expect(botTaskStatusLabel("review")).toBe("待验收");
    expect(botTaskStatusLabel("done")).toBe("已完成");
    expect(botTaskStatusLabel("review")).not.toBe(botTaskStatusLabel("done"));
    expect(botTaskStatusLabel("blocked")).toBe("受阻");
  });

  it("shows blockedReason when blocked; flags missing reason", () => {
    const withReason = botTaskStatusDisplay(
      baseTask({ status: "blocked", blockedReason: "缺素材" }),
    );
    expect(withReason.kind).toBe("blocked");
    expect(withReason.label).toBe("受阻");
    expect(withReason.blockedReason).toBe("缺素材");
    expect(withReason.blockedReasonMissing).toBe(false);
    expect(botTaskBlockedReasonOk(baseTask({ status: "blocked", blockedReason: "缺素材" }))).toBe(
      true,
    );

    const missing = botTaskStatusDisplay(baseTask({ status: "blocked", blockedReason: "  " }));
    expect(missing.blockedReasonMissing).toBe(true);
    expect(missing.blockedReason).toBeUndefined();
    expect(botTaskBlockedReasonOk(baseTask({ status: "blocked" }))).toBe(false);
  });

  it("does not require blockedReason for non-blocked statuses", () => {
    expect(botTaskBlockedReasonOk(baseTask({ status: "review" }))).toBe(true);
    expect(botTaskStatusDisplay(baseTask({ status: "done" })).blockedReasonMissing).toBe(false);
  });
});

describe("attemptAgentCreativeWriteback honesty", () => {
  it("success sets review with resultRef and distinct message (not done)", () => {
    const result = attemptAgentCreativeWriteback(baseTask(), {
      resultRef: "local:mock-draft-1",
      now: "2026-10-31T12:00:00.000Z",
    });
    expect(result.kind).toBe("success");
    expect(result.task.status).toBe("review");
    expect(result.task.status).not.toBe("done");
    expect(result.task.resultRef).toBe("local:mock-draft-1");
    expect(result.message).toContain("待验收");
    expect(result.message).toContain("不是已完成");
    expect(agentWritebackMessage("success")).toBe(result.message);
  });

  it("empty leaves status unchanged and is not success", () => {
    const before = baseTask({ status: "running" });
    const result = attemptAgentCreativeWriteback(before, { simulate: "empty" });
    expect(result.kind).toBe("empty");
    expect(result.task).toEqual(before);
    expect(result.task.status).toBe("running");
    expect(result.message).toContain("没有可回写的创作结果");
    expect(result.message).toContain("不是回写成功");
  });

  it("error leaves status unchanged and is not review/done", () => {
    const before = baseTask({ status: "running", resultRef: "keep" });
    const result = attemptAgentCreativeWriteback(before, {
      simulate: "error",
      errorMessage: "mock network fail",
    });
    expect(result.kind).toBe("error");
    expect(result.task.status).toBe("running");
    expect(result.task.resultRef).toBe("keep");
    expect(result.message).toBe("mock network fail");
  });

  it("success path with no resultRef becomes empty (no fake success)", () => {
    const before = baseTask({ status: "running" });
    const result = attemptAgentCreativeWriteback(before, { simulate: "success" });
    expect(result.kind).toBe("empty");
    expect(result.task.status).toBe("running");
  });
});

describe("demoBlockedBotTask", () => {
  it("is blocked with a non-empty blockedReason", () => {
    const task = demoBlockedBotTask("bot-demo-1");
    expect(task.status).toBe("blocked");
    expect(botTaskBlockedReasonOk(task)).toBe(true);
    expect(botTaskStatusDisplay(task).blockedReason).toContain("等待上游素材");
  });
});

describe("A22-N02 review != production complete on status display", () => {
  it("status=review exposes review_pending and productionCompleteFromStatus false", () => {
    const d = botTaskStatusDisplay(baseTask({ status: "review" }));
    expect(d.reviewState).toBe("review_pending");
    expect(d.productionCompleteFromStatus).toBe(false);
    expect(d.label).not.toBe(botTaskStatusLabel("done"));
  });
});

