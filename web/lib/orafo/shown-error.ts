const han = /\p{Script=Han}/u;
const blocked = /https:\/\/|http:\/\/|localhost|token=|password|secret|api_key|[a-z]:\\/i;

export function shownError(error: unknown, fallback: string): string {
  if (error instanceof TypeError || (error instanceof Error && /failed to fetch|networkerror|load failed|network request failed/i.test(error.message))) {
    return fallback.includes("网络") || fallback.includes("连接") ? fallback : "网络不可用，请检查连接后重试";
  }
  if (!(error instanceof Error) || typeof error.message !== "string") return fallback;
  const message = error.message;
  if (message.length === 0 || message.length > 160 || !han.test(message) || blocked.test(message)) return fallback;
  return message;
}
