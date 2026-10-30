export type ProjectListPhase = "loading" | "error" | "ready";

export type ProjectListStateInput = {
  phase: ProjectListPhase;
  count: number;
  query: string;
  message?: string;
};

export type ProjectListEmptyState = {
  title: string;
  action?: string;
};

const loadingTitle = "正在读取项目";
const errorTitle = "项目暂时没有读出来，可以再试一次";
const errorAction = "再试一次";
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

export function projectListState(input: ProjectListStateInput): ProjectListEmptyState | null {
  if (input.count > 0) return null;
  if (input.phase === "loading") return reveal({ title: loadingTitle }, input.message);
  if (input.phase === "error") return reveal({ title: errorTitle, action: errorAction }, input.message);
  if (input.query.length > 0) return reveal({ title: nomatchTitle, action: nomatchAction }, input.message);
  return reveal({ title: emptyTitle, action: emptyAction }, input.message);
}

/** Honest notice when some list rows failed to load and were omitted (null when none failed). */
export function projectListPartialLoadNotice(failedCount: number, totalCount: number): string | null {
  if (!Number.isFinite(failedCount) || failedCount <= 0) return null;
  const failed = Math.floor(failedCount);
  const total = Math.floor(totalCount);
  if (total > 0 && failed >= total) return `本页 ${failed} 个工程都暂时读不出，可以稍后刷新再试。`;
  return `有 ${failed} 个工程暂时读不出，已从列表省略；可稍后刷新再试。`;
}
