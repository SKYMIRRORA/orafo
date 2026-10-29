// R-1029-05 B-01：归档列表点卡片/继续创作时，目标工程不在当前活动列表里
// 就必须先 store.load 再打开；否则编辑器整块会因 active 缺失而空白。
export function projectNeedsLoad(projectId: string, projects: readonly { id: string }[]): boolean {
  return !projectId || !projects.some(project => project.id === projectId);
}
