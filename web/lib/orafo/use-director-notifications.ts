import { useEffect, useSyncExternalStore } from "react";
import { getDirectorNotificationPermission, notifyDirector, readDirectorSettings, subscribeDirectorSettings, type DirectorNotice } from "./director-settings";
import { listRuns, type RunRow } from "./runtime";

export type DirectorNotificationContext = { projectId: string; branchId: string; projectTitle: string; enabled: boolean };
export type DirectorRunOutcome = { id: string; modality: string; state: "succeeded" | "failed" | "interrupted" };
type ObservedRun = Pick<RunRow, "id" | "modality" | "state" | "scope"> & Partial<Pick<RunRow, "createdAt">>;
const ACTIVE = new Set(["submitting", "queued", "running", "cancel_requested", "pausing"]);
const OUTCOMES = new Set(["succeeded", "failed", "interrupted"]);
const MODALITIES: Record<string, string> = { image: "图片", video: "视频", audio: "音频", speech: "配音", text: "文字" };

export function createDirectorCompletionDetector(projectId: string, branchId: string, startedAt = Date.now()) {
  const eligible = new Set<string>();
  const completed = new Set<string>();
  const seen = new Set<string>();
  let baseline = false;
  return {
    observe(rows: readonly ObservedRun[]): DirectorRunOutcome[] {
      const outcomes: DirectorRunOutcome[] = [];
      for (const row of rows) {
        if (!row.id || row.scope?.projectId !== projectId || row.scope.branchId !== branchId) continue;
        const previouslySeen = seen.has(row.id);
        seen.add(row.id);
        if (!Object.hasOwn(MODALITIES, row.modality) || completed.has(row.id)) continue;
        if (ACTIVE.has(row.state)) eligible.add(row.id);
        else if (OUTCOMES.has(row.state) || row.state === "cancelled") {
          // Fast tasks can start and finish between two polls. Only an exact
          // server timestamp from this watch may qualify an unseen terminal row;
          // old history and an unknown outcome first seen earlier stay quiet.
          const createdAt = typeof row.createdAt === "string" && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/.test(row.createdAt) ? Date.parse(row.createdAt) : NaN;
          const freshTerminal = !previouslySeen && Number.isFinite(createdAt) && createdAt >= startedAt && createdAt <= Date.now() + 30_000;
          if (baseline && (eligible.has(row.id) || freshTerminal) && OUTCOMES.has(row.state)) outcomes.push({ id: row.id, modality: row.modality, state: row.state as DirectorRunOutcome["state"] });
          eligible.delete(row.id);
          completed.add(row.id);
        }
      }
      baseline = true;
      return outcomes;
    },
  };
}

type WatchDependencies = { list?: typeof listRuns; notify?: (notice: DirectorNotice) => boolean; allowed?: () => boolean };

// Recursive scheduling prevents overlapping reads. Stopping invalidates any
// in-flight response before it can emit or schedule more work for the old project.
export function startDirectorRunWatcher(context: Omit<DirectorNotificationContext, "enabled">, deps: WatchDependencies = {}): () => void {
  const detector = createDirectorCompletionDetector(context.projectId, context.branchId);
  const read = deps.list ?? listRuns;
  const notify = deps.notify ?? notifyDirector;
  const allowed = deps.allowed ?? (() => readDirectorSettings().browserNotifications && getDirectorNotificationPermission() === "granted");
  let stopped = false;
  let timer: ReturnType<typeof setTimeout> | null = null;
  const poll = async () => {
    if (stopped || !allowed()) return;
    try {
      const rows = await read(context.projectId, context.branchId);
      if (stopped || !allowed()) return;
      for (const outcome of detector.observe(rows)) {
        const success = outcome.state === "succeeded";
        notify({ key: `${context.projectId}:${context.branchId}:${outcome.id}:${outcome.state}`, title: success ? "创作已完成" : "创作需要处理", body: `${context.projectTitle.trim().slice(0, 80) || "当前项目"} · ${success ? "任务已完成，回到工作台查看。" : "有任务需要处理，回到工作台查看。"}` });
      }
    } catch { /* A polling failure is not a generation outcome. */ }
    if (!stopped && allowed()) timer = setTimeout(() => { timer = null; void poll(); }, 5000);
  };
  if (context.projectId && context.branchId) void poll();
  return () => { stopped = true; if (timer) clearTimeout(timer); };
}

export function useDirectorNotifications(context: DirectorNotificationContext): void {
  const prefs = useSyncExternalStore(subscribeDirectorSettings, readDirectorSettings, readDirectorSettings);
  // Notification.permission can synchronously query the browser process. An
  // inactive watcher needs no permission observation; null grants no authority.
  const permission = context.enabled && prefs.browserNotifications ? getDirectorNotificationPermission() : null;
  useEffect(() => {
    if (!context.enabled || !prefs.browserNotifications || permission !== "granted") return;
    return startDirectorRunWatcher(context);
  }, [context.projectId, context.branchId, context.projectTitle, context.enabled, prefs.browserNotifications, permission]);
}
