import { OrafoApiError } from "./http";

/** Bot list surface honesty kinds — distinct empty vs fail vs auth — list. */
export type BotListKind = "empty" | "load-error" | "unauthorized" | "forbidden" | "ok";

export type BotListLoadResult =
  | { status: "ok"; bots: BotListItem[]; goals: BotGoalItem[] }
  | { status: "unauthorized" }
  | { status: "forbidden" }
  | { status: "load-error"; error?: unknown };

export type BotListItem = {
  id: string;
  name: string;
  roleBrief: string;
  inProgressCount: number;
};

export type BotGoalItem = {
  id: string;
  title: string;
  status: "in-progress" | "pending-review";
  botId?: string;
};

/** Map injectable / thrown load outcomes to data-*-kind values. */
export function botListKindFromResult(result: BotListLoadResult): BotListKind {
  if (result.status === "unauthorized") return "unauthorized";
  if (result.status === "forbidden") return "forbidden";
  if (result.status === "load-error") return "load-error";
  if (result.bots.length === 0) return "empty";
  return "ok";
}

export function botListKindFromError(error: unknown): Exclude<BotListKind, "empty" | "ok"> {
  if (error instanceof OrafoApiError && error.status === 401) return "unauthorized";
  if (error instanceof OrafoApiError && error.status === 403) return "forbidden";
  return "load-error";
}

export function botListFailureMessage(kind: Exclude<BotListKind, "empty" | "ok">): string {
  if (kind === "unauthorized") {
    return "会话已失效，请先重新登录；不是空列表。Bot 与目标保留，没有新建。";
  }
  if (kind === "forbidden") {
    return "当前没有权限读取 Bot 列表；不是空列表，也不是网络故障。没有新建。";
  }
  return "Bot 列表暂时取不到；不是空列表。请稍后重试，没有新建。";
}

/** Honest empty after successful load with zero bots — not fail / auth. */
export function botListEmptyNote(): string {
  return "还没有 Bot；不是读取失败，也不是权限不足。新建目标后会出现在这里。";
}

export function botGoalsEmptyNote(): string {
  return "暂无进行中的目标或待审项；不是读取失败。";
}

/**
 * Detail shell kinds after loadBotForDetail.
 * missing ≠ unauthorized ≠ forbidden ≠ load-error ≠ shell (loading while fetch in flight).
 */
export type BotDetailShellKind =
  | "loading"
  | "shell"
  | "missing"
  | "unauthorized"
  | "forbidden"
  | "load-error";

/** Statuses returned by loadBotForDetail (ok maps to shell in UI attr). */
export type BotDetailLoadStatus =
  | "ok"
  | "missing"
  | "unauthorized"
  | "forbidden"
  | "load-error";

/** Map loadBotForDetail status → data-bot-detail-kind. */
export function botDetailKindFromLoadStatus(
  status: BotDetailLoadStatus | "loading",
): BotDetailShellKind {
  if (status === "ok") return "shell";
  return status;
}

/**
 * Presence-only helper: known bot row → shell, else missing.
 * Does not encode auth/load — use botDetailKindFromLoadStatus for that.
 */
export function botDetailShellKind(bot: BotListItem | undefined | null): "shell" | "missing" {
  return bot ? "shell" : "missing";
}

/** Honest missing-bot copy — not 401/403/empty-list/load-error. */
export function botDetailMissingNote(): string {
  return "未找到该 Bot；可返回列表查看现有项。不是未登录、不是无权限、也不是列表加载失败。";
}

/** Detail fail/missing status copy — 401 ≠ 403 ≠ missing ≠ load-error. */
export function botDetailStatusNote(
  kind: Exclude<BotDetailShellKind, "shell" | "loading">,
): string {
  if (kind === "unauthorized") {
    return "会话已失效，请先重新登录后打开该 Bot；不是未找到，也不是无权限。";
  }
  if (kind === "forbidden") {
    return "当前没有权限读取该 Bot；不是未找到，也不是未登录或网络故障。";
  }
  if (kind === "load-error") {
    return "该 Bot 暂时读不出来；不是未找到，也不是未登录或无权限。请稍后重试。";
  }
  return botDetailMissingNote();
}
