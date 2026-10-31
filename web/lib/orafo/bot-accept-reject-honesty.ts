/** Bot review accept/reject honesty (mod-4 thin slice).
 * Inventory: no approve/reject UI or API in bot-detail-shell / crosslink / task-status.
 * No real accept/reject API — buttons stay disabled with not-wired copy.
 * Never fake success; never silently no-op looking like success.
 * Status change (approve→done; reject→blocked|failed|planned) left stubbed until product-clear.
 */
import type { BotTask, BotTaskStatus } from "./bot-agent-crosslink";
import {
  checkProductionReceiptEvidenceSourceConsistency,
  reviewEvidenceFromBotTask,
  type ProductionOriginalReceipt,
} from "./production-receipt-evidence-source-honesty";

/** Flip only when a real accept/reject HTTP (or equivalent) exists. */
export const BOT_ACCEPT_REJECT_API_AVAILABLE = false;

export type BotAcceptRejectAction = "approve" | "reject";

/** Honesty kinds — not-wired when API absent; success ≠ empty ≠ error when wired. */
export type BotAcceptRejectKind = "not-wired" | "success" | "empty" | "error";

export type BotAcceptRejectControls = {
  /** Show 通过/驳回 only for review (待验收) — extend detail shell, no parallel board. */
  visible: boolean;
  approveDisabled: boolean;
  rejectDisabled: boolean;
  /** data-accept-reject-kind when not wired (or after an attempt). */
  kind: BotAcceptRejectKind | null;
  notWiredMessage: string;
};

export function botAcceptRejectNotWiredMessage(action?: BotAcceptRejectAction): string {
  if (action === "approve") {
    return "「通过」尚未接线；不会假成功，也不会静默无操作当成功。";
  }
  if (action === "reject") {
    return "「驳回」尚未接线；不会假成功，也不会静默无操作当成功。";
  }
  return "验收「通过 / 驳回」尚未接线；按钮已禁用，不会假成功，也不会静默无操作当成功。";
}

export function botAcceptRejectWiredMessage(
  kind: Exclude<BotAcceptRejectKind, "not-wired">,
  action: BotAcceptRejectAction,
): string {
  const verb = action === "approve" ? "通过" : "驳回";
  if (kind === "success") {
    return action === "approve"
      ? "已通过验收（本地/API 成功）；状态将按产品约定更新。"
      : "已驳回（本地/API 成功）；状态将按产品约定更新。";
  }
  if (kind === "empty") {
    return `「${verb}」没有可应用的结果；不是成功，也未改状态。`;
  }
  return `「${verb}」失败；不是成功，也未改状态。`;
}

/**
 * Intended status after a successful accept/reject — product-clear only.
 * Approve → done is clear from mod-5 status set + review≠done honesty.
 * Reject target (blocked | failed | planned) is NOT product-clear in notes → null.
 */
export function botAcceptRejectIntendedStatus(
  action: BotAcceptRejectAction,
): BotTaskStatus | null {
  if (action === "approve") return "done";
  return null;
}

export function botAcceptRejectControls(
  task: Pick<BotTask, "status">,
  apiAvailable = BOT_ACCEPT_REJECT_API_AVAILABLE,
): BotAcceptRejectControls {
  const visible = task.status === "review";
  if (!apiAvailable) {
    return {
      visible,
      approveDisabled: true,
      rejectDisabled: true,
      kind: visible ? "not-wired" : null,
      notWiredMessage: botAcceptRejectNotWiredMessage(),
    };
  }
  return {
    visible,
    approveDisabled: !visible,
    rejectDisabled: !visible,
    kind: null,
    notWiredMessage: botAcceptRejectNotWiredMessage(),
  };
}

export type BotAcceptRejectAttemptInput = {
  /** Local mock only when API is available — never invents backend. */
  simulate?: Exclude<BotAcceptRejectKind, "not-wired">;
  errorMessage?: string;
  now?: string;
  /** Test hook: exercise wired empty/error/success path without flipping the module flag. */
  forceApiAvailable?: boolean;
  /** Optional production original receipt — when set on approve, A21-N05 consistency is required. */
  productionReceipt?: ProductionOriginalReceipt | null;
};

export type BotAcceptRejectResult =
  | { kind: "not-wired"; action: BotAcceptRejectAction; task: BotTask; message: string }
  | { kind: "success"; action: BotAcceptRejectAction; task: BotTask; message: string }
  | { kind: "empty"; action: BotAcceptRejectAction; task: BotTask; message: string }
  | { kind: "error"; action: BotAcceptRejectAction; task: BotTask; message: string };

/**
 * Attempt approve/reject. Without a real API (default): always not-wired, no status change.
 * With API / forceApiAvailable: empty ≠ error ≠ success; approve success → done;
 * reject success leaves status unchanged until product picks blocked|failed|planned.
 */
export function attemptBotAcceptReject(
  task: BotTask,
  action: BotAcceptRejectAction,
  input?: BotAcceptRejectAttemptInput,
): BotAcceptRejectResult {
  const apiAvailable = input?.forceApiAvailable ?? BOT_ACCEPT_REJECT_API_AVAILABLE;
  if (!apiAvailable) {
    return {
      kind: "not-wired",
      action,
      task,
      message: botAcceptRejectNotWiredMessage(action),
    };
  }

  // A21-N05: approve with an explicit production receipt must match P1-F evidence source.
  if (action === "approve" && input?.productionReceipt != null) {
    const evidence = reviewEvidenceFromBotTask(task);
    const consistency = checkProductionReceiptEvidenceSourceConsistency(
      input.productionReceipt,
      evidence,
    );
    if (!consistency.allowAcceptance) {
      return {
        kind: "error",
        action,
        task,
        message: consistency.message || "生产原回执与审核证据来源不一致；不静默验收。",
      };
    }
  }
  const simulate = input?.simulate ?? "success";
  if (simulate === "empty") {
    return {
      kind: "empty",
      action,
      task,
      message: botAcceptRejectWiredMessage("empty", action),
    };
  }
  if (simulate === "error") {
    return {
      kind: "error",
      action,
      task,
      message: input?.errorMessage?.trim() || botAcceptRejectWiredMessage("error", action),
    };
  }

  const intended = botAcceptRejectIntendedStatus(action);
  const now = input?.now ?? new Date().toISOString();
  if (!intended) {
    // Reject success without product-clear target: honest empty-equivalent, no silent status invent.
    return {
      kind: "empty",
      action,
      task,
      message:
        "「驳回」成功回执已收到，但驳回后目标状态（blocked / failed / planned）尚未在产品说明中定稿；未改状态，不是假成功静默。",
    };
  }

  return {
    kind: "success",
    action,
    task: {
      ...task,
      status: intended,
      updatedAt: now,
    },
    message: botAcceptRejectWiredMessage("success", action),
  };
}
