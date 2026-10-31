import { OrafoApiError } from "./http";

/** Server-issued project id (UUID). Local seed ids must never count as create success. */
const REAL_PROJECT_ID = /^[a-f\d]{8}-[a-f\d]{4}-[a-f\d]{4}-[a-f\d]{4}-[a-f\d]{12}$/i;

export function isRealProjectId(id: unknown): id is string {
  return typeof id === "string" && REAL_PROJECT_ID.test(id);
}

export type CreationHandoffScope = {
  projectId?: string;
  branchId?: string;
  targetObjectId?: string;
};

/** Home/Studio live workspace vs PAW chosen scope — aligned when project (and branch when both set) match. */
export function creationHandoffScopeAligned(
  studio: CreationHandoffScope | null | undefined,
  paw: CreationHandoffScope | null | undefined,
): boolean {
  if (!studio?.projectId || !paw?.projectId) return false;
  if (studio.projectId !== paw.projectId) return false;
  if (studio.branchId && paw.branchId && studio.branchId !== paw.branchId) return false;
  return true;
}

/**
 * After Home→Studio create/open: adopt live Studio scope when PAW had none,
 * or still tracked the prior Studio context (user has not manually picked another project).
 */
export function nextCreationHandoffScope(args: {
  previousChosen: CreationHandoffScope | undefined;
  priorStudio: CreationHandoffScope | null | undefined;
  nextStudio: CreationHandoffScope | null | undefined;
}): CreationHandoffScope | undefined {
  const { previousChosen, priorStudio, nextStudio } = args;
  if (!nextStudio?.projectId || !isRealProjectId(nextStudio.projectId)) return previousChosen;
  if (!previousChosen?.projectId) return { ...nextStudio };
  if (
    priorStudio?.projectId &&
    previousChosen.projectId === priorStudio.projectId &&
    (previousChosen.branchId ?? "") === (priorStudio.branchId ?? "")
  ) {
    return { ...nextStudio };
  }
  return previousChosen;
}

function isNetworkFailure(error: unknown): boolean {
  return (
    error instanceof TypeError ||
    (error instanceof Error && /failed to fetch|networkerror|load failed|network request failed/i.test(error.message))
  );
}

/** Home/Studio create failure — 401≠403≠network≠generic; draft retained; never fake success. */
export function homeStudioCreateFailureMessage(error: unknown): string {
  if (error instanceof OrafoApiError && error.status === 401) {
    return "会话已失效，请先重新登录；创建未成功，首页草稿已保留，没有新项目。";
  }
  if (error instanceof OrafoApiError && error.status === 403) {
    return "当前没有权限创建项目；不是网络故障。草稿已保留，没有新项目。";
  }
  if (isNetworkFailure(error)) {
    return "网络暂时不可用，创建未成功；不是权限不足。草稿已保留，没有新项目。";
  }
  return "创建失败，可以再试一次；草稿已保留，没有新项目。";
}

/** PAW first-send failure — 401≠403≠network≠generic; input/draft retained; never fake success. */
export function pawFirstSendFailureMessage(error: unknown): string {
  if (error instanceof OrafoApiError && error.status === 401) {
    return "会话已失效，请先重新登录；发送未成功，请求内容已保留。";
  }
  if (error instanceof OrafoApiError && error.status === 403) {
    return "当前没有权限发送；不是网络故障。请求内容已保留。";
  }
  if (isNetworkFailure(error)) {
    return "网络暂时不可用，发送未成功；不是权限不足。请求内容已保留。";
  }
  return "请求内容已保留。请查看上方状态，再决定下一步。";
}

/** Contract: create/send failure must retain draft (callers must not clear on catch). */
export function creationDraftRetainedOnFailure(): true {
  return true;
}
