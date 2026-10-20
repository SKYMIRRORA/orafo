/** Go's ordinary Run admission bounds goal by UTF-8 bytes, not JS length. */
export const FILM_GOAL_MAX_BYTES = 32_000;
export function filmGoalBytes(goal: string): number { return new TextEncoder().encode(goal).length; }
export const FILM_GOAL_TOO_LARGE = '完整文字材料超过32000 UTF-8字节，尚未提交；原稿与诊断已保留，请先缩短要求或分段处理。';

/** Keep one concrete example for each repeated field/index error. Full original
 * diagnostics remain in the journal; the complete model output is never cut. */
export function compactFilmRepairDiagnostics(issues: readonly string[]) {
 const groups = new Map<string, { example: string; count: number }>();
 for (const issue of issues) {
  const key = issue.replace(/\[\d+\]/g, '[*]').replace(/第\d+镜/g, '第N镜');
  const group = groups.get(key); if (group) group.count++; else groups.set(key, { example: issue, count: 1 });
 }
 const all = [...groups.values()];
 return { totalIssues: issues.length, totalGroups: all.length, examples: all.slice(0, 32).map(group => group.count > 1 ? `${group.example}（同类${group.count}处，需逐处修正）` : group.example), omittedGroups: Math.max(0, all.length - 32) };
}
