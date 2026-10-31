import { describe, expect, it } from "vitest";
import {
  applyAgentCreativeWriteback,
  buildAgentDeepLink,
  demoBotTaskForShell,
  localMockResultRef,
  hashPathOnly,
  parseHashQuery,
  taskIdFromHash,
  wantsMockAgentComplete,
  type BotTask,
} from "./bot-agent-crosslink";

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

describe("buildAgentDeepLink", () => {
  it("prefers openInAgent when set", () => {
    expect(
      buildAgentDeepLink(baseTask({ openInAgent: "#projects?taskId=custom-1" })),
    ).toBe("#projects?taskId=custom-1");
  });

  it("prefixes # when openInAgent omits it", () => {
    expect(buildAgentDeepLink(baseTask({ openInAgent: "projects?taskId=x" }))).toBe(
      "#projects?taskId=x",
    );
  });

  it("defaults to #projects?taskId= from task id", () => {
    expect(buildAgentDeepLink(baseTask({ id: "a b" }))).toBe(
      `#projects?taskId=${encodeURIComponent("a b")}`,
    );
  });

  it("can emit #editor?taskId= when target is editor", () => {
    expect(buildAgentDeepLink(baseTask(), { target: "editor" })).toBe("#editor?taskId=task-1");
  });
});

describe("hash query helpers", () => {
  it("strips query for path-only routing", () => {
    expect(hashPathOnly("#projects?taskId=t1")).toBe("projects");
    expect(hashPathOnly("bot/bot-demo-1?mockAgentComplete=1")).toBe("bot/bot-demo-1");
    expect(hashPathOnly("#home")).toBe("home");
  });

  it("reads taskId and mockAgentComplete flags", () => {
    const hash = "#projects?taskId=task-9&mockAgentComplete=1";
    expect(taskIdFromHash(hash)).toBe("task-9");
    expect(wantsMockAgentComplete(hash)).toBe(true);
    expect(parseHashQuery(hash).get("mockAgentComplete")).toBe("1");
    expect(wantsMockAgentComplete("#projects?taskId=task-9")).toBe(false);
  });
});

describe("applyAgentCreativeWriteback", () => {
  it("sets status to review and optional resultRef", () => {
    const next = applyAgentCreativeWriteback(baseTask(), {
      resultRef: "local:mock-draft-1",
      now: "2026-10-31T12:00:00.000Z",
    });
    expect(next.status).toBe("review");
    expect(next.resultRef).toBe("local:mock-draft-1");
    expect(next.updatedAt).toBe("2026-10-31T12:00:00.000Z");
    expect(next.id).toBe("task-1");
  });

  it("keeps existing resultRef when input omits it", () => {
    const next = applyAgentCreativeWriteback(
      baseTask({ resultRef: "keep-me" }),
      { now: "2026-10-31T12:01:00.000Z" },
    );
    expect(next.status).toBe("review");
    expect(next.resultRef).toBe("keep-me");
  });
});

describe("demoBotTaskForShell", () => {
  it("wires openInAgent to projects?taskId", () => {
    const task = demoBotTaskForShell("bot-demo-1");
    expect(task.status).toBe("running");
    expect(task.openInAgent).toBe(`#projects?taskId=${encodeURIComponent(task.id)}`);
    expect(buildAgentDeepLink(task)).toBe(task.openInAgent);
  });
});

describe("localMockResultRef", () => {
  it("builds non-empty mock resultRef from task id (writeback success path)", () => {
    expect(localMockResultRef("task-1")).toBe("local:mock-result:task-1");
    expect(localMockResultRef("  ")).toBe("local:mock-result:unknown");
  });

  it("documents openInAgent pass-through: missing taskId stays missing (no pretend wire)", () => {
    expect(taskIdFromHash(buildAgentDeepLink(baseTask({ openInAgent: "#projects?taskId=x" })))).toBe(
      "x",
    );
    expect(taskIdFromHash(buildAgentDeepLink(baseTask({ openInAgent: "   " })))).toBe("task-1");
    // Custom openInAgent without taskId is passed through as-is — CTA gate requires openInAgent set;
    // callers must not claim a task-scoped Agent open when taskIdFromHash is null.
    expect(taskIdFromHash(buildAgentDeepLink(baseTask({ openInAgent: "#projects" })))).toBeNull();
  });
});
