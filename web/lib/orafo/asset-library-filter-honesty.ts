/** A24-N02: asset-library filter indicator must match actual local predicate conditions.
 * Active chips/badge derive from conditions only — never from result emptiness.
 * Clear resets conditions and indicator together.
 */

export type AssetLibraryFilterConditions = {
  projectId: string;
  media: string;
  kind: string;
  adoption: string;
  query: string;
  order: string;
};

export type AssetLibraryFilterChipKey = 'query' | 'media' | 'project' | 'kind' | 'adoption' | 'order';

export type AssetLibraryFilterChip = {
  key: AssetLibraryFilterChipKey;
  label: string;
};

const MEDIA_LABELS: Record<string, string> = {
  image: '图片',
  video: '视频',
  audio: '音频',
  text: '文字',
};

/** True when any predicate condition differs from the unloaded defaults. Independent of result count. */
export function assetLibraryFilterIsActive(c: AssetLibraryFilterConditions): boolean {
  return (
    !!c.query.trim() ||
    c.media !== 'all' ||
    c.kind !== 'all' ||
    c.adoption !== 'all' ||
    c.projectId !== 'all' ||
    c.order !== 'newest'
  );
}

/** Chips for every active condition the local predicate actually applies. */
export function assetLibraryFilterChips(
  c: AssetLibraryFilterConditions,
  labels: { projectName?: string; kindNames: Record<string, string> },
): AssetLibraryFilterChip[] {
  const chips: AssetLibraryFilterChip[] = [];
  const q = c.query.trim();
  if (q) chips.push({ key: 'query', label: '搜索「' + q + '」' });
  if (c.media !== 'all') chips.push({ key: 'media', label: MEDIA_LABELS[c.media] ?? c.media });
  if (c.projectId !== 'all') chips.push({ key: 'project', label: labels.projectName || '指定项目' });
  if (c.kind !== 'all') chips.push({ key: 'kind', label: labels.kindNames[c.kind] ?? c.kind });
  if (c.adoption !== 'all') chips.push({ key: 'adoption', label: c.adoption === 'adopted' ? '已采用' : '未采用' });
  if (c.order !== 'newest') chips.push({ key: 'order', label: c.order === 'name' ? '名称排序' : '最早在前' });
  return chips;
}

/** Badge on the panel toggle: panel-controlled conditions (not media tabs / search box). */
export function assetLibraryPanelFilterCount(c: AssetLibraryFilterConditions): number {
  return (
    Number(c.projectId !== 'all') +
    Number(c.kind !== 'all') +
    Number(c.adoption !== 'all') +
    Number(c.order !== 'newest')
  );
}

/** Defaults after clear — conditions and indicator both inactive. */
export function emptyAssetLibraryFilterConditions(): AssetLibraryFilterConditions {
  return { projectId: 'all', media: 'all', kind: 'all', adoption: 'all', query: '', order: 'newest' };
}
