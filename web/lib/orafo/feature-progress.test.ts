import { describe, expect, it } from 'vitest';
import { filterProgressModules, readableFeatureSource, type ProgressModule, type ProgressDetail } from './feature-progress';

describe('feature progress document projection', () => {
  const modules: ProgressModule[] = [
    { key: 'a', group: '画布', name: '图片', progress: '有边界', now: '预览候选', boundary: '未采用；视觉待评阅', requirementIds: ['R-1024-03'], source: { path: 'README.md', line: 1 }, kind: 'module' },
    { key: 'b', group: '专业能力', name: '品牌母版', progress: null, now: '仅历史迁移记录', boundary: '未逐项核定', requirementIds: [], source: { path: 'README.md', line: 2 }, kind: 'module' },
  ];
  it('searches boundaries and explicit IDs together without inventing progress', () => {
    expect(filterProgressModules(modules, 'R-1024-03 未采用', '', '').map(item => item.key)).toEqual(['a']);
    expect(filterProgressModules(modules, '', 'unverified', '').map(item => item.key)).toEqual(['b']);
    expect(filterProgressModules(modules, '', '库里有', '')).toEqual([]);
    expect(filterProgressModules(modules, '', '', '画布').map(item => item.key)).toEqual(['a']);
    expect(filterProgressModules(modules, '没有这项', '', '')).toEqual([]);
  });
  it('only offers registered prose families as source readers', () => {
    for (const path of ['README.md', 'docs/design/需求.md', 'docs/handoffs/task.md']) expect(readableFeatureSource(path)).toBe(true);
    for (const path of ['.env', 'docs/design/snapshot.json', 'backend/main.go', 'docs/design/../../secret.md', 'docs\\design\\secret.md']) expect(readableFeatureSource(path)).toBe(false);
  });
  it('finds an operation by its own ID or acceptance text without changing its parent status', () => {
    const detail = { id: 'D-TEST-001', parentKey: 'a', title: '逐字核对输入', acceptance: ['原文精确保留'] } as ProgressDetail;
    expect(filterProgressModules(modules, 'D-TEST-001', '', '', [detail]).map(item => item.key)).toEqual(['a']);
    expect(filterProgressModules(modules, '精确保留', '', '', [detail]).map(item => item.key)).toEqual(['a']);
    expect(filterProgressModules(modules, 'D-TEST-001', '能走', '', [detail])).toEqual([]);
  });
});
