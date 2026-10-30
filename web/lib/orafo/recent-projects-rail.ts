/** Recent project rail excluding resume/continue ids so home strips do not duplicate. */

export type ProjectIdRef = { id: string; updatedAt: number };

export function recentProjectsExcludingResume<T extends ProjectIdRef>(
  projects: T[],
  resumeIds: Iterable<string>,
  limit = 4,
): T[] {
  const skip = new Set(resumeIds);
  return [...projects]
    .filter(project => !skip.has(project.id))
    .sort((a, b) => b.updatedAt - a.updatedAt)
    .slice(0, limit);
}
