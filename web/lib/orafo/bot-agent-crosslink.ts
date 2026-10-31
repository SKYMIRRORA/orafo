/** P1-F Agent cross-link for Bot mode.
 * Field alignment: mod-5 tip 312bf7560 `bot-goal-task.ts` BotTask statuses + ids.
 * This batch adds optional `openInAgent` / `resultRef` (not yet on P0-C).
 * No fake backend API — local helpers + mock writeback only.
 */

/** Same literal set as mod-5 BOT_TASK_STATUSES — do not invent parallel enums. */
export type BotTaskStatus =
  | "draft"
  | "planned"
  | "running"
  | "blocked"
  | "review"
  | "done"
  | "failed"
  | "cancelled";

/** Aligned with mod-5 BotTask; P1-F optional cross-link fields. */
export type BotTask = {
  id: string;
  title: string;
  status: BotTaskStatus;
  blockedReason?: string;
  successCriteria: string[];
  parentGoalId: string;
  createdAt: string;
  updatedAt: string;
  /** When set, CTA uses this Agent deep link as-is. */
  openInAgent?: string;
  /** Creative result pointer written back after Agent return. */
  resultRef?: string;
};

/** Existing page.tsx Agent shells: `#projects` exact; `#editor/{uuid}` for a project. */
export type AgentDeepLinkTarget = "projects" | "editor";

/**
 * Build Agent deep link from a Task.
 * Prefer `openInAgent` when set; otherwise `#projects?taskId=` (default) —
 * plain `#editor` is not a valid route without a project id in page.tsx.
 */
export function buildAgentDeepLink(
  task: Pick<BotTask, "id" | "openInAgent">,
  options?: { target?: AgentDeepLinkTarget },
): string {
  const custom = task.openInAgent?.trim();
  if (custom) {
    return custom.startsWith("#") ? custom : `#${custom}`;
  }
  const target = options?.target ?? "projects";
  const id = encodeURIComponent(task.id);
  if (target === "editor") {
    // Honest: without a project uuid, editor path is not routable; still emit
    // query form so callers can attach a project later — prefer projects.
    return `#editor?taskId=${id}`;
  }
  return `#projects?taskId=${id}`;
}

/** Strip `?query` from location.hash path so existing includes/startsWith keep working. */
export function hashPathOnly(rawHash: string): string {
  const bare = rawHash.startsWith("#") ? rawHash.slice(1) : rawHash;
  const q = bare.indexOf("?");
  return q >= 0 ? bare.slice(0, q) : bare;
}

/** Parse query from a hash like `#projects?taskId=a&mockAgentComplete=1`. */
export function parseHashQuery(rawHash: string): URLSearchParams {
  const bare = rawHash.startsWith("#") ? rawHash.slice(1) : rawHash;
  const q = bare.indexOf("?");
  if (q < 0) return new URLSearchParams();
  return new URLSearchParams(bare.slice(q + 1));
}

export function taskIdFromHash(rawHash: string): string | null {
  const id = parseHashQuery(rawHash).get("taskId")?.trim();
  return id || null;
}

/** Query flag for local mock writeback after simulated Agent return. */
export function wantsMockAgentComplete(rawHash: string): boolean {
  const value = parseHashQuery(rawHash).get("mockAgentComplete");
  return value === "1" || value === "true";
}

export type AgentCreativeWritebackInput = {
  resultRef?: string;
  now?: string;
};

/**
 * Local mock writeback: mark task status='review' + optional resultRef.
 * Honest local transition only — no network.
 */
export function applyAgentCreativeWriteback(
  task: BotTask,
  input?: AgentCreativeWritebackInput,
): BotTask {
  const now = input?.now ?? new Date().toISOString();
  const resultRef = (input?.resultRef ?? task.resultRef)?.trim() || undefined;
  return {
    ...task,
    status: "review",
    resultRef,
    updatedAt: now,
  };
}

/** Local mock resultRef for detail-shell writeback demos — always non-empty when taskId present. */
export function localMockResultRef(taskId: string): string {
  const id = taskId.trim();
  return id ? `local:mock-result:${id}` : "local:mock-result:unknown";
}

/** Demo task for `#bot/:id` shell — openInAgent set so CTA is wired. */
export function demoBotTaskForShell(botId: string, now = "2026-10-31T10:00:00.000Z"): BotTask {
  const id = `${botId}-task-demo-1`;
  return {
    id,
    title: "示范：在 Agent 中完成一段创作",
    status: "running",
    successCriteria: ["产出可验收草稿", "回写 resultRef"],
    parentGoalId: `${botId}-goal-demo`,
    createdAt: now,
    updatedAt: now,
    openInAgent: `#projects?taskId=${encodeURIComponent(id)}`,
  };
}