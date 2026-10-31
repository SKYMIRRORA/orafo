/** Track A honesty: browser/network online signal ≠ API / backend health.
 *
 * `navigator.onLine` only reflects the browser's network online bit. It must
 * never be presented as "指定 API 已连接" / "服务正常" / backend OK.
 * Independent API evidence (health probe body, authenticated request success,
 * capability receipt, etc.) is required before any API-health claim.
 */

export type BrowserNetworkSignal = "online" | "offline" | "unknown";

export type BrowserNetworkReader = { onLine?: boolean } | null | undefined;

/** Read the browser online bit without inventing a signal. */
export function readBrowserNetworkSignal(
  nav: BrowserNetworkReader = typeof globalThis !== "undefined"
    ? (globalThis as { navigator?: BrowserNetworkReader }).navigator
    : undefined,
): BrowserNetworkSignal {
  if (!nav || typeof nav.onLine !== "boolean") return "unknown";
  return nav.onLine ? "online" : "offline";
}

/**
 * True only when independent API evidence is present.
 * Browser online alone → always false (online ≠ API healthy).
 */
export function mayClaimApiHealthy(input: {
  browserOnline?: BrowserNetworkSignal | boolean;
  /** Evidence independent of navigator.onLine (probe, request OK, etc.). */
  independentApiEvidence?: boolean;
}): boolean {
  return input.independentApiEvidence === true;
}

/** Explicit: browser online never implies API / backend health. */
export function browserOnlineImpliesApiHealthy(
  _online: boolean | BrowserNetworkSignal,
): false {
  return false;
}

export const BROWSER_NETWORK_ONLINE_LABEL = "浏览器显示已联网";
export const BROWSER_NETWORK_OFFLINE_LABEL = "浏览器显示离线";
export const BROWSER_NETWORK_UNKNOWN_LABEL = "浏览器联网状态未知";

export const BROWSER_ONLINE_NOT_API_HEALTH_DETAIL =
  "浏览器联网信号不能证明本机 API 已连接或服务正常；需独立健康或请求证据。";

export const BROWSER_OFFLINE_FAILURE_TITLE = "浏览器离线";
export const BROWSER_OFFLINE_FAILURE_MESSAGE =
  "浏览器显示离线。联网信号不能证明本机 API 是否在运行；恢复网络后再试。";

export const API_UNREACHABLE_FAILURE_TITLE = "连不上本机服务";
export const API_UNREACHABLE_FAILURE_MESSAGE =
  "无法连接本机服务，请确认 API 已启动后重试";

export function browserNetworkLabel(signal: BrowserNetworkSignal): string {
  if (signal === "online") return BROWSER_NETWORK_ONLINE_LABEL;
  if (signal === "offline") return BROWSER_NETWORK_OFFLINE_LABEL;
  return BROWSER_NETWORK_UNKNOWN_LABEL;
}

/**
 * Presentation when the only evidence is the browser online bit.
 * Never returns an API-healthy / backend-OK claim.
 */
export function presentBrowserNetworkOnly(signal: BrowserNetworkSignal): {
  label: string;
  detail: string;
  mayClaimApiHealthy: false;
} {
  return {
    label: browserNetworkLabel(signal),
    detail: BROWSER_ONLINE_NOT_API_HEALTH_DETAIL,
    mayClaimApiHealthy: false,
  };
}

export function connectivityFailureTitle(signal: BrowserNetworkSignal): string {
  return signal === "offline"
    ? BROWSER_OFFLINE_FAILURE_TITLE
    : API_UNREACHABLE_FAILURE_TITLE;
}

/**
 * Default failure copy for a connect attempt.
 * Offline browser signal → narrow to what onLine can prove (not "API 未启动").
 * Online / unknown → keep API-unreachable wording (request failure is independent).
 */
export function connectivityFailureMessage(
  signal: BrowserNetworkSignal,
  fallbackApiUnreachable: string = API_UNREACHABLE_FAILURE_MESSAGE,
): string {
  return signal === "offline"
    ? BROWSER_OFFLINE_FAILURE_MESSAGE
    : fallbackApiUnreachable;
}
