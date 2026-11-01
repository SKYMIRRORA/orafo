/**
 * A20 WO-09: home list read phases + Agent↔Bot mode data isolation.
 *
 * Mode values follow PA WO-07 / feat-a WO-08 `StudioShellMode` (`agent` | `bot`).
 * Do NOT invent a parallel mode source or selector here — consumers pass the
 * unique mode contract value they already resolved.
 */

/** WO-07 unique shell mode contract values (agent creation vs bot assistant). */
export type HomeShellMode = "agent" | "bot";

/**
 * Home projects list phase including refreshing-with-stale-data.
 * Extends the shared project-list phases without collapsing refresh into blank loading.
 */
export type HomeProjectsReadPhase =
  | "loading"
  | "refreshing"
  | "error"
  | "unauthorized"
  | "forbidden"
  | "ready";

export type HomeModeListTicket = {
  mode: HomeShellMode;
  /** Monotonic per-mode fetch generation; bump on each request for that mode. */
  epoch: number;
};

/** Cache / request scope key — Agent and Bot never share one list bucket. */
export function homeModeListScopeKey(mode: HomeShellMode): `home-list:${HomeShellMode}` {
  return `home-list:${mode}`;
}

/**
 * Accept a list response only when it matches the *current* mode and epoch.
 * Late responses from a previous mode (or superseded fetch) must not overwrite.
 */
export function shouldAcceptHomeModeListResult(
  active: HomeModeListTicket,
  incoming: HomeModeListTicket,
): boolean {
  return active.mode === incoming.mode && active.epoch === incoming.epoch;
}

/**
 * Choose the phase when starting a reload.
 * If prior items are still on screen, keep them under `refreshing` (not blank loading).
 */
export function beginHomeProjectsReload(input: {
  itemCount: number;
}): Extract<HomeProjectsReadPhase, "loading" | "refreshing"> {
  return input.itemCount > 0 ? "refreshing" : "loading";
}

/** Strips / cards may render while ready or while refreshing stale rows. */
export function homeProjectsShowsItems(phase: HomeProjectsReadPhase): boolean {
  return phase === "ready" || phase === "refreshing";
}

/** Primary CTA treats first-load loading as the only blank hero; refreshing keeps prior CTA. */
export function homeProjectsBlankLoadingHero(phase: HomeProjectsReadPhase): boolean {
  return phase === "loading";
}

export type HomeProjectsRefreshStatus = {
  title: string;
  detail: string;
  role: "status";
};

/** Explicit refresh status when old data remains visible. */
export function homeProjectsRefreshStatus(
  phase: HomeProjectsReadPhase,
): HomeProjectsRefreshStatus | null {
  if (phase !== "refreshing") return null;
  return {
    title: "正在刷新项目列表",
    detail: "仍显示刚才读到的项目；刷新完成后会换成最新结果。",
    role: "status",
  };
}

/**
 * Map a caught list failure onto 401, 403, or a retryable error.
 * Same split as `projectListPhaseFromError`: 401 is unauthorized, 403 is forbidden.
 */
export function homeProjectsPhaseFromError(error: unknown): "error" | "unauthorized" | "forbidden" {
  if (error && typeof error === "object" && "status" in error) {
    const status = (error as { status?: unknown }).status;
    if (status === 401) return "unauthorized";
    if (status === 403) return "forbidden";
  }
  return "error";
}
