/**
 * A21-N01 — parameter-console sample coverage honesty.
 * Pure helpers only: window / truncation / partial-fail / unknown-range /
 * continue-read dedupe. Never claims full-range coverage or "no todos".
 */
import type { ParameterExecution } from "./platform-console";

/** Must match CONSOLE_PROJECT_LIMIT / CONSOLE_RUN_LIMIT in platform-console.ts */
const DEFAULT_PROJECT_WINDOW = 24;
const DEFAULT_RUN_CAP = 200;

export type ConsoleSampleAuthorizedScope = "session_active_projects";

export type ConsoleSampleCoverage = {
  authorizedScope: ConsoleSampleAuthorizedScope;
  /** Always sample — no full-range enum on this surface. */
  coverageKind: "sample";
  /** Explicit blocker: never show full-range coverage. */
  fullRangeEnum: false;
  projectWindow: number;
  runCap: number;
  projectsListed: number;
  projectsReadOk: number;
  projectsReadFailed: number;
  projectsUnscannedIds: string[];
  runsKept: number;
  projectPageHasMore: boolean;
  projectNextCursor: string | null;
  runListsIncomplete: boolean;
  runsTruncatedByCap: boolean;
  lastCheckedAt: string;
};

export type ConsoleSampleProjectRead = {
  projectId: string;
  ok: boolean;
  runs: ParameterExecution[];
  /** True when API returned nextCursor (more runs exist beyond this page). */
  hasMoreRuns?: boolean;
};

export function buildConsoleSampleCoverage(input: {
  projectWindow?: number;
  runCap?: number;
  projectsListed: number;
  projectReads: ConsoleSampleProjectRead[];
  projectPageHasMore?: boolean;
  projectNextCursor?: string | null;
  runsKept: number;
  runsTruncatedByCap?: boolean;
  checkedAt?: string | number | Date;
}): ConsoleSampleCoverage {
  const projectWindow = input.projectWindow ?? DEFAULT_PROJECT_WINDOW;
  const runCap = input.runCap ?? DEFAULT_RUN_CAP;
  const failed = input.projectReads.filter((item) => !item.ok);
  const ok = input.projectReads.filter((item) => item.ok);
  const lastCheckedAt = normalizeCheckedAt(input.checkedAt);
  const cursor = typeof input.projectNextCursor === "string" && input.projectNextCursor.trim()
    ? input.projectNextCursor.trim()
    : null;
  return {
    authorizedScope: "session_active_projects",
    coverageKind: "sample",
    fullRangeEnum: false,
    projectWindow,
    runCap,
    projectsListed: Math.max(0, input.projectsListed),
    projectsReadOk: ok.length,
    projectsReadFailed: failed.length,
    projectsUnscannedIds: failed.map((item) => item.projectId).filter(Boolean),
    runsKept: Math.max(0, input.runsKept),
    projectPageHasMore: Boolean(input.projectPageHasMore) || Boolean(cursor),
    projectNextCursor: cursor,
    runListsIncomplete: input.projectReads.some((item) => item.ok && item.hasMoreRuns),
    runsTruncatedByCap: Boolean(input.runsTruncatedByCap),
    lastCheckedAt,
  };
}

export function consoleSampleIsTruncated(coverage: ConsoleSampleCoverage): boolean {
  return coverage.projectPageHasMore
    || coverage.runListsIncomplete
    || coverage.runsTruncatedByCap
    || coverage.projectsListed >= coverage.projectWindow;
}

export function consoleSampleHasPartialFail(coverage: ConsoleSampleCoverage): boolean {
  return coverage.projectsReadFailed > 0;
}

export function consoleSampleRangeUnknown(coverage: ConsoleSampleCoverage): boolean {
  return !coverage.fullRangeEnum || consoleSampleIsTruncated(coverage) || consoleSampleHasPartialFail(coverage);
}

/** Human lines for note / banner — never says 全部覆盖. */
export function consoleSampleCoverageLines(coverage: ConsoleSampleCoverage): string[] {
  const lines: string[] = [];
  lines.push("授权范围：当前会话可访问的 active 工程采样（非全量枚举）");
  lines.push("采样窗口：最近 " + coverage.projectWindow + " 个工程 · 运行保留上限 " + coverage.runCap + " 条");
  lines.push("本轮：列出 " + coverage.projectsListed + " 个工程，成功读取 " + coverage.projectsReadOk + "，失败 " + coverage.projectsReadFailed + "，保留运行 " + coverage.runsKept + " 条");
  lines.push("最后核对：" + coverage.lastCheckedAt);
  if (coverage.projectPageHasMore) {
    lines.push("工程列表仍有后续页（有分页合同可续读）；未扫描部分未知");
  } else if (coverage.projectsListed >= coverage.projectWindow) {
    lines.push("工程列表触达采样上限 " + coverage.projectWindow + "；未证明全范围已枚举");
  }
  if (coverage.runListsIncomplete) lines.push("部分工程的运行列表仍有 nextCursor，本轮未扫完");
  if (coverage.runsTruncatedByCap) lines.push("合并后只保留最近 " + coverage.runCap + " 条运行");
  if (coverage.projectsReadFailed > 0) {
    const ids = coverage.projectsUnscannedIds.slice(0, 3).join("、");
    const suffix = ids ? ("（含 " + ids + (coverage.projectsUnscannedIds.length > 3 ? "…" : "") + "）") : "";
    lines.push("中途失败 " + coverage.projectsReadFailed + " 个工程未读出运行" + suffix + "，与空样本可辨");
  }
  lines.push("范围状态：采样未完成 / 未知余量仍在（无全量枚举能力，不可标为全量覆盖）");
  return lines;
}

/** Empty ledger copy — sample empty ≠ full-range no-todos. */
export function consoleSampleEmptyMessage(coverage: ConsoleSampleCoverage | null, loadFailed: boolean): string {
  if (loadFailed) return "参数执行暂时没有读出来，可以再刷新一次";
  if (!coverage) return "这一组采样里还没有参数执行；未证明全范围无待办";
  if (consoleSampleHasPartialFail(coverage)) return "当前采样未见参数执行，且有工程读取失败；不能推断全范围无待办";
  if (consoleSampleIsTruncated(coverage)) return "当前采样窗口内没有参数执行；窗口外与未扫描部分未知，不能推断全范围无待办";
  return "当前采样窗口内没有参数执行；这只是采样，不能推断全范围无待办";
}

/** Ops metrics caveat when counts come from a sample. */
export function consoleSampleOpsCaveat(coverage: ConsoleSampleCoverage | null): string {
  if (!coverage) return "下方计数仅来自尚未完成的采样，不能当作全范围待办结论。";
  const bits = ["下方计数仅来自最近 " + coverage.projectWindow + " 工程 / " + coverage.runCap + " 运行采样"];
  if (consoleSampleHasPartialFail(coverage)) bits.push("含部分读取失败");
  if (consoleSampleIsTruncated(coverage)) bits.push("仍有截断或未扫完");
  bits.push("样本为空不表示全范围无待办");
  return bits.join("；") + "。";
}

/** Continue-read under existing pagination: dedupe by id, keep first (already sorted newer-first). */
export function mergeConsoleSampleRuns(
  existing: ParameterExecution[],
  incoming: ParameterExecution[],
): ParameterExecution[] {
  const seen = new Set<string>();
  const out: ParameterExecution[] = [];
  for (const run of [...existing, ...incoming]) {
    if (!run?.id || seen.has(run.id)) continue;
    seen.add(run.id);
    out.push(run);
  }
  return out;
}

export function mergeConsoleSampleProjectIds(existing: string[], incoming: string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const id of [...existing, ...incoming]) {
    if (!id || seen.has(id)) continue;
    seen.add(id);
    out.push(id);
  }
  return out;
}

/** Preserve unknown outcome's original run id (never rewrite). */
export function consoleSampleUnknownKeepsOriginalId(
  run: Pick<ParameterExecution, "id" | "outcome">,
  originalId: string,
): boolean {
  return run.outcome === "unknown" && run.id === originalId && Boolean(originalId);
}

function normalizeCheckedAt(value?: string | number | Date): string {
  if (value instanceof Date && Number.isFinite(value.getTime())) return value.toISOString();
  if (typeof value === "number" && Number.isFinite(value)) return new Date(value).toISOString();
  if (typeof value === "string" && Number.isFinite(Date.parse(value))) return new Date(value).toISOString();
  return new Date().toISOString();
}
