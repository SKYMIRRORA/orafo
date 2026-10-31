/**
 * A22-N01 — single parameter value kind honesty (configured / estimate / measured).
 * Thin slice: selected-run first queue wait in the parameter preview.
 * Consumes existing console observations only; no new collectors or sources.
 */
import { queueObservationText, type RunObservation } from "./console-observations";

export type ParamValueKind = "configured" | "estimate" | "measured" | "unknown" | "read_fail";

export const PARAM_VALUE_KIND_LABEL: Record<ParamValueKind, string> = {
  configured: "配置/请求",
  estimate: "估算",
  measured: "实测",
  unknown: "未知",
  read_fail: "读取失败",
};

export type ObservationsReadStatus = "ok" | "read_fail" | "pending";

export type ParamValueView = {
  kind: ParamValueKind;
  kindLabel: string;
  /** Full display including kind tag; never labels 实测 without a receipt. */
  display: string;
  /** Only set for kind=measured with a safe non-negative integer receipt. */
  measuredMillis?: number;
};

function view(kind: ParamValueKind, body: string, measuredMillis?: number): ParamValueView {
  return {
    kind,
    kindLabel: PARAM_VALUE_KIND_LABEL[kind],
    display: `【${PARAM_VALUE_KIND_LABEL[kind]}】${body}`,
    ...(measuredMillis !== undefined ? { measuredMillis } : {}),
  };
}

/**
 * Classify first-queue-wait for one selected run in the parameter preview.
 * Distinguishes observation read_fail from missing-from-sample unknown, and
 * never shows 实测 or a measured zero without a credible observation receipt.
 */
export function selectedRunQueueWaitValue(input: {
  observationsStatus: ObservationsReadStatus;
  observation?: RunObservation | null;
}): ParamValueView {
  if (input.observationsStatus === "pending") {
    return view("unknown", "观测尚未就绪，首次队列等待不可核");
  }
  if (input.observationsStatus === "read_fail") {
    return view("read_fail", "观测读取失败，首次队列等待不可核；不等于实测为零");
  }

  const observation = input.observation ?? null;
  if (!observation) {
    return view("unknown", "本次观测采样未覆盖此运行，首次队列等待无来源");
  }

  const ms = observation.queueWaitMillis;
  if (ms === null || !Number.isSafeInteger(ms) || ms < 0) {
    return view("unknown", "没有可核对的首次运行事件，首次队列等待未知；不显示实测零");
  }

  if (observation.queueKind !== "first_running_event" && observation.queueKind !== "still_queued") {
    return view("unknown", "队列等待类别未核对，不以毫秒值冒充实测");
  }

  return view("measured", queueObservationText(observation), ms);
}