/** Track A honesty: local stop-waiting ≠ remote cancel.
 *
 * UI abort / user stopped waiting ends the local wait loop only. That must not
 * be labeled or classified as a server-side job cancel. Remote cancel is when
 * the run terminal state is cancelled (explicit cancel input accepted server-side).
 * Callers that previously auto-POSTed cancel on wait abort should stop equating
 * the two; use runtime.cancelRun / explicit cancel UI for remote cancel.
 */
export type WaitEndKind = "local_stop_waiting" | "remote_cancel";

export const LOCAL_STOP_WAITING_MESSAGE =
  "已停止等待。原任务身份已保留，稍后可继续查询；没有取消或重新发送生成请求。";

export const REMOTE_CANCEL_MESSAGE =
  "原任务已取消。这是服务端取消结果，不是仅停止本地等待。";

export type WaitEndObservation = {
  /** True when the local AbortSignal / UI wait was aborted. */
  signalAborted?: boolean;
  /** Latest observed run.state from the server, if any. */
  runState?: string | null;
};

export type WaitEndClassification =
  | { kind: "local_stop_waiting"; message: typeof LOCAL_STOP_WAITING_MESSAGE }
  | { kind: "remote_cancel"; message: typeof REMOTE_CANCEL_MESSAGE }
  | { kind: null; message: null };

/**
 * Classify how a wait ended. Local stop-waiting wins when the UI aborted —
 * even if the run later shows cancelled — so copy never claims remote cancel
 * for a user who only stopped waiting. Remote cancel is only when the wait
 * was not locally aborted and the server reports cancelled.
 */
export function classifyWaitEnd(obs: WaitEndObservation): WaitEndClassification {
  if (obs.signalAborted) {
    return { kind: "local_stop_waiting", message: LOCAL_STOP_WAITING_MESSAGE };
  }
  if (obs.runState === "cancelled") {
    return { kind: "remote_cancel", message: REMOTE_CANCEL_MESSAGE };
  }
  return { kind: null, message: null };
}

export function isLocalStopWaiting(obs: WaitEndObservation): boolean {
  return classifyWaitEnd(obs).kind === "local_stop_waiting";
}

export function isRemoteCancel(obs: WaitEndObservation): boolean {
  return classifyWaitEnd(obs).kind === "remote_cancel";
}

/** AbortError for local stop-waiting — not a remote cancel claim. */
export function localStopWaitingError(): DOMException {
  return new DOMException(LOCAL_STOP_WAITING_MESSAGE, "AbortError");
}

/** AbortError for confirmed server-side cancel. */
export function remoteCancelError(): DOMException {
  return new DOMException(REMOTE_CANCEL_MESSAGE, "AbortError");
}
