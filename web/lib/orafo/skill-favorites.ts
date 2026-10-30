export const LEGACY_SKILL_FAVORITES = 'orafo.skills.starred';
export function skillFavoritesKey(workspaceId: string, userId: string) {
 return `orafo.skills.starred.v2:${encodeURIComponent(workspaceId)}:${encodeURIComponent(userId)}`;
}
export function parseSkillFavorites(raw: string | null, known: readonly string[]): string[] {
 if (raw === null) return [];
 const values: unknown = JSON.parse(raw);
 if (!Array.isArray(values) || values.length > 2000 || !values.every(item => typeof item === 'string')) throw new Error('收藏记录暂时无法读取，原记录已保留');
 const allowed = new Set(known);
 return [...new Set(values.filter(item => allowed.has(item)))];
}
