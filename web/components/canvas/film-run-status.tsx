"use client";

import { describeFailure } from "@/lib/orafo/runtime";

type DisplayState = "running" | "unknown" | "failed" | "adopted" | "candidate" | "idle";

// Presentation only: interrupted remains in the original runtime, admission,
// journal and capacity classifications. A missing receipt is not a confirmed
// provider failure or permission to submit another request.
export function FilmProductionRunStatus({ state, interrupted, adopted, reason, busy, onProgress }: {
  state: DisplayState; interrupted: boolean; adopted: boolean; reason?: string; busy: boolean; onProgress?: () => void;
}) {
  const awaitingOriginal = state === "failed" && interrupted;
  const displayState = awaitingOriginal ? "unknown" : state;
  const label = awaitingOriginal ? "执行中断 · 结果待核对" : state === "running" ? "制作中" : state === "unknown" ? "结果待核对" : state === "failed" ? adopted ? "本次制作失败 · 已采用版本保留" : "制作失败" : state === "adopted" ? "已采用" : state === "candidate" ? "待选择" : "待制作";
  return <>
    <p className="film-production-item-status" data-state={displayState}>{label}</p>
    {state === "failed" && <div className="film-production-item-state">
      <p>{awaitingOriginal ? `原请求结果仍待核对，可能已经计费。请查看原运行。${adopted ? "已采用版本保留。" : ""}` : describeFailure(reason)}</p>
      {onProgress && <button type="button" disabled={busy} onClick={onProgress}>{awaitingOriginal ? "查看原运行" : "查看失败与重试"}</button>}
    </div>}
  </>;
}
