/** Bot task status + writeback honesty (mod-4 thin slice).
 * Aligns with mod-5 BotTask statuses; review ≠ done; blocked needs blockedReason.
 * No real writeback API — local stub outcomes only (success / empty / error).
 */
import {
  applyAgentCreativeWriteback,
  type BotTask,
  type BotTaskStatus,
} from "./bot-agent-crosslink";

/** Same literals as mod-5 BOT_TASK_STATUSES — do not invent a parallel enum. */
export const BOT_TASK_STATUSES = [
  "draft",
  "planned",
  "running",
  "blocked",
  "review",
  "done",
  "failed",
  "cancelled",
] as const satisfies readonly BotTaskStatus[];

/** Distinct UI labels — review is 待验收, never conflated with 已完成. */
export function botTaskStatusLabel(status: BotTaskStatus): string {
  switch (status) {
    case "draft":
      return "草稿";
    case "planned":
      return "已计划";
    case "running":
      return "进行中";
    case "blocked":
      return "受阻";
    case "review":
      return "待验收";
    case "done":
      return "已完成";
    case "failed":
      return "失败";
    case "cancelled":
      return "已取消";
  }
}

/** data-task-status / data-status-kind value — status literal, no parallel kind enum. */
export function botTaskStatusKind(status: BotTaskStatus): BotTaskStatus {
  return status;
}

export type BotTaskStatusDisplay = {
  kind: BotTaskStatus;
  label: string;
  /** Required for honest blocked display when present. */
  blockedReason?: string;
  /** status=blocked but blockedReason missing/blank. */
  blockedReasonMissing: boolean;
  resultRef?: string;
};

export function botTaskStatusDisplay(
  task: Pick<BotTask, "status" | "blockedReason" | "resultRef">,
): BotTaskStatusDisplay {
  const kind = botTaskStatusKind(task.status);
  const label = botTaskStatusLabel(kind);
  const resultRef = task.resultRef?.trim() || undefined;
  if (kind === "blocked") {
    const blockedReason = task.blockedReason?.trim() || undefined;
    return {
      kind,
      label,
      blockedReason,
      blockedReasonMissing: !blockedReason,
      resultRef,
    };
  }
  return {
    kind,
    label,
    blockedReasonMissing: false,
    resultRef,
  };
}

/** True when blockedReason is required and present (status is blocked). */
export function botTaskBlockedReasonOk(
  task: Pick<BotTask, "status" | "blockedReason">,
): boolean {
  if (task.status !== "blocked") return true;
  return Boolean(task.blockedReason?.trim());
}

/** Local writeback outcome kinds — success ≠ empty ≠ error. No fake backend. */
export type AgentWritebackKind = "success" | "empty" | "error";

export type AgentWritebackResult =
  | { kind: "success"; task: BotTask; message: string }
  | { kind: "empty"; task: BotTask; message: string }
  | { kind: "error"; task: BotTask; message: string };

export type AgentWritebackAttemptInput = {
  resultRef?: string;
  now?: string;
  /** Local mock only — no network call. */
  simulate?: AgentWritebackKind;
  errorMessage?: string;
};

export function agentWritebackMessage(kind: AgentWritebackKind): string {
  if (kind === "success") {
    return "已回写为待验收（review）；不是已完成。";
  }
  if (kind === "empty") {
    return "没有可回写的创作结果；不是回写成功，也不是已完成。";
  }
  return "创作回写失败；状态未改为待验收，也不是已完成。";
}

/**
 * Local stub writeback with distinguishable empty/error vs success.
 * Does not invent a backend — simulate is explicit local mock.
 * Empty/error leave task status unchanged (not review, not done).
 */
export function attemptAgentCreativeWriteback(
  task: BotTask,
  input?: AgentWritebackAttemptInput,
): AgentWritebackResult {
  const simulate = input?.simulate ?? "success";
  if (simulate === "empty") {
    return {
      kind: "empty",
      task,
      message: agentWritebackMessage("empty"),
    };
  }
  if (simulate === "error") {
    return {
      kind: "error",
      task,
      message: input?.errorMessage?.trim() || agentWritebackMessage("error"),
    };
  }
  const incoming = input?.resultRef?.trim();
  const existing = task.resultRef?.trim();
  if (!incoming && !existing) {
    return {
      kind: "empty",
      task,
      message: agentWritebackMessage("empty"),
    };
  }
  return {
    kind: "success",
    task: applyAgentCreativeWriteback(task, {
      resultRef: incoming || existing,
      now: input?.now,
    }),
    message: agentWritebackMessage("success"),
  };
}

/** Static blocked sample for detail-shell honesty (local stub, not API). */
export function demoBlockedBotTask(
  botId: string,
  now = "2026-10-31T10:00:00.000Z",
): BotTask {
  return {
    id: `${botId}-task-blocked-demo`,
    title: "示范：受阻任务",
    status: "blocked",
    blockedReason: "等待上游素材；本地 stub，无后端。",
    successCriteria: ["阻塞解除后可继续"],
    parentGoalId: `${botId}-goal-demo`,
    createdAt: now,
    updatedAt: now,
  };
}
