import { api } from './http';

export const PROGRESS_LEVELS = ['能走', '有边界', '库里有', '只定规则', '不做'] as const;
export type ProgressLevel = typeof PROGRESS_LEVELS[number];
export type ProgressSource = { path: string; line: number };
export type ProgressModule = { key: string; group: string; name: string; progress: ProgressLevel | null; now: string; boundary: string; requirementIds: string[]; source: ProgressSource; kind: string };
export type ProgressDetail = { id: string; parentKey: string; parentName: string; title: string; progress: ProgressLevel | null; intent: string; boundary: string; inputs: string[]; outputs: string[]; preconditions: string[]; acceptance: string[]; source: ProgressSource; relations: { targetId: string; type: string; reason: string }[] };
export type ProgressRequirement = { id: string; date: string; requirement: string; progress: ProgressLevel | null; review: string | null; boundary: string; source: ProgressSource };
export type ProgressAdvance = { date: string; ids: string; change: string; boundary: string; source: ProgressSource };
export type ProgressChange = { date: string; oldIds: string; oldDecision: string; newDecision: string; newIds: string; source: ProgressSource };
export type FeatureProgress = {
  status: 'current' | 'stale'; changedSources: string[];
  snapshot: { generatedAt: string; version: string; modules: ProgressModule[]; requirements: ProgressRequirement[]; advances: ProgressAdvance[]; changes: ProgressChange[]; details: ProgressDetail[]; checks: { title: string; detail: string; count: number; level: string }[]; sources: { path: string; label: string; sha256: string }[] };
};
export async function getFeatureProgress(): Promise<FeatureProgress> {
  const value = await api.request<FeatureProgress>('GET', '/feature-progress');
  // Older generated records omit an empty relations field. Normalize only
  // absence; this never invents a reference or changes a progress decision.
  return { ...value, snapshot: { ...value.snapshot, details: value.snapshot.details.map(detail => ({ ...detail, relations: detail.relations ?? [] })) } };
}
export const getFeatureSource = (index: number, path: string, sha256: string) => api.request<{ path: string; sha256: string; text: string }>('GET', `/feature-progress/source?${new URLSearchParams({ index: String(index), path, sha256 })}`);

export function filterProgressModules(modules: ProgressModule[], query: string, level: string, group: string, details: ProgressDetail[] = []) {
  const words = query.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
  return modules.filter(item => {
    if (level && (level === 'unverified' ? !!item.progress : item.progress !== level) || group && item.group !== group) return false;
    const searchable = [item.name, item.group, item.now, item.boundary, ...item.requirementIds, ...details.filter(detail => detail.parentKey === item.key).map(detail => JSON.stringify(detail))].join(' ').toLocaleLowerCase();
    return words.every(word => searchable.includes(word));
  });
}

export function readableFeatureSource(path: string): boolean {
  return path.endsWith('.md') && (['README.md', 'AGENTS.md', 'CLAUDE.md', 'CONTRIBUTING.md'].includes(path) || ['docs/design/', 'docs/handoffs/', 'docs/superpowers/'].some(prefix => path.startsWith(prefix))) && !path.split('/').some(part => part === '..' || part === '.') && !path.includes('\\');
}
