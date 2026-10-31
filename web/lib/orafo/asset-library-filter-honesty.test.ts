import { describe, expect, it } from 'vitest';
import {
  assetLibraryFilterChips,
  assetLibraryFilterIsActive,
  assetLibraryPanelFilterCount,
  emptyAssetLibraryFilterConditions,
} from './asset-library-filter-honesty';

const kindNames = { script: '剧本', character: '角色', scene: '场景' };

describe('A24-N02 asset-library filter indicator honesty', () => {
  it('cleared defaults are inactive with no chips and zero panel badge', () => {
    const c = emptyAssetLibraryFilterConditions();
    expect(assetLibraryFilterIsActive(c)).toBe(false);
    expect(assetLibraryFilterChips(c, { kindNames })).toEqual([]);
    expect(assetLibraryPanelFilterCount(c)).toBe(0);
  });

  it('keeps indicator active when filter matches every item (not pretend cleared)', () => {
    // Conditions active; helper never consults result emptiness.
    const c = { ...emptyAssetLibraryFilterConditions(), media: 'image', adoption: 'adopted' };
    expect(assetLibraryFilterIsActive(c)).toBe(true);
    const chips = assetLibraryFilterChips(c, { kindNames });
    expect(chips.map(chip => chip.key)).toEqual(['media', 'adoption']);
    expect(chips.map(chip => chip.label)).toEqual(['图片', '已采用']);
  });

  it('lists media and query chips so indicator matches the actual predicate', () => {
    const c = { ...emptyAssetLibraryFilterConditions(), media: 'video', query: '  海报  ' };
    expect(assetLibraryFilterIsActive(c)).toBe(true);
    expect(assetLibraryFilterChips(c, { kindNames })).toEqual([
      { key: 'query', label: '搜索「海报」' },
      { key: 'media', label: '视频' },
    ]);
    // Panel badge stays panel-only; media/query have their own controls but still appear as chips.
    expect(assetLibraryPanelFilterCount(c)).toBe(0);
  });

  it('panel badge counts panel conditions; chips cover project/kind/order too', () => {
    const c = {
      projectId: 'p1',
      media: 'all',
      kind: 'script',
      adoption: 'all',
      query: '',
      order: 'name',
    };
    expect(assetLibraryPanelFilterCount(c)).toBe(3);
    expect(assetLibraryFilterChips(c, { projectName: '短剧甲', kindNames })).toEqual([
      { key: 'project', label: '短剧甲' },
      { key: 'kind', label: '剧本' },
      { key: 'order', label: '名称排序' },
    ]);
  });

  it('clearing conditions clears the indicator together', () => {
    const active = { ...emptyAssetLibraryFilterConditions(), kind: 'scene', query: '雨夜' };
    expect(assetLibraryFilterIsActive(active)).toBe(true);
    expect(assetLibraryFilterChips(active, { kindNames }).length).toBeGreaterThan(0);
    const cleared = emptyAssetLibraryFilterConditions();
    expect(assetLibraryFilterIsActive(cleared)).toBe(false);
    expect(assetLibraryFilterChips(cleared, { kindNames })).toEqual([]);
    expect(assetLibraryPanelFilterCount(cleared)).toBe(0);
  });
});
