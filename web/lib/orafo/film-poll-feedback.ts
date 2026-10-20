import { OrafoApiError } from "./http";

// Background reads have their own notice; they never replace an operation receipt/error.
export function filmPollFailureMessage(error: unknown): string {
  return error instanceof OrafoApiError && error.status === 401
    ? "会话已失效，请先重新登录；原运行与候选保留，没有重新发送。"
    : "制作状态暂时取不到，保留上次读取的状态；请核对原运行，没有重新发送。";
}
