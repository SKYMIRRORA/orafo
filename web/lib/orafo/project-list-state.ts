export type ProjectListPhase = "loading" | "error" | "ready" | "unauthorized" | "forbidden";

export type ProjectListStateInput = {
  phase: ProjectListPhase;
  count: number;
  query: string;
  message?: string;
  /** Optional HTTP status overlay; 401/403 win over a generic error phase. */
  httpStatus?: number | null;
};

export type ProjectListEmptyState = {
  title: string;
  action?: string;
};

const loadingTitle = "正在读取项目";
const errorTitle = "项目暂时没有读出来，可以再试一次";
const errorAction = "再试一次";
const unauthorizedTitle = "登录已失效，无法读取项目（401）。这不是空列表，也不是加载失败。";
const forbiddenTitle = "当前账户无权读取项目（403）。这不是空列表，也不是网络加载失败。";
const emptyTitle = "还没有项目";
const emptyAction = "新建";
const nomatchTitle = "没有找到匹配的项目";
const nomatchAction = "清除搜索";

const secretText = /https?:\/\/|localhost|token=/;

function reveal(state: ProjectListEmptyState, message?: string): ProjectListEmptyState {
  const text = `${state.title}${state.action ?? ""}`;
  if ((message && text.includes(message)) || secretText.test(text)) return { title: errorTitle, action: errorAction };
  return state.action ? state : { title: state.title };
}

function resolvePhase(input: ProjectListStateInput): ProjectListPhase {
  if (input.httpStatus === 401) return "unauthorized";
  if (input.httpStatus === 403) return "forbidden";
  if (typeof input.httpStatus === "number" && input.httpStatus >= 400 && input.phase === "error") return "error";
  return input.phase;
}

export function projectListState(input: ProjectListStateInput): ProjectListEmptyState | null {
  if (input.count > 0) return null;
  const phase = resolvePhase(input);
  if (phase === "loading") return reveal({ title: loadingTitle }, input.message);
  if (phase === "error") return reveal({ title: errorTitle, action: errorAction }, input.message);
  if (phase === "unauthorized") return reveal({ title: unauthorizedTitle }, input.message);
  if (phase === "forbidden") return reveal({ title: forbiddenTitle }, input.message);
  if (input.query.length > 0) return reveal({ title: nomatchTitle, action: nomatchAction }, input.message);
  return reveal({ title: emptyTitle, action: emptyAction }, input.message);
}

/** Map list/read failures to honest phases. 401 and 403 stay distinct from each other, from an empty list, and from a retryable load failure. */
export function projectListPhaseFromError(error: unknown): "error" | "unauthorized" | "forbidden" {
  if (error && typeof error === "object" && "status" in error) {
    const status = (error as { status?: unknown }).status;
    if (status === 401) return "unauthorized";
    if (status === 403) return "forbidden";
  }
  return "error";
}
