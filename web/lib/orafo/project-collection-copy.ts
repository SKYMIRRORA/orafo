/** Honest collection labels for the projects list (active vs archived). */

export function projectResumeEyebrow(filter: string): string {
  return filter === 'archived' ? '最近已归档' : '继续上次创作';
}

export function projectCollectionHeading(filter: string): string {
  return filter === 'archived' ? '已归档项目' : '全部项目';
}

export function projectResumeAction(filter: string): string {
  return filter === 'archived' ? '打开查看' : '继续创作';
}
