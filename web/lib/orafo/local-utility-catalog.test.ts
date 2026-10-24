import { describe, expect, it } from 'vitest';
import { LOCAL_UTILITIES, getLocalUtility } from './local-utility-catalog';
import { LOCAL_CONNECTION_TOOLS } from './local-tool-catalog';
import { resourceTagOptions } from './resource-tags';
import { directoryMatches } from './tool-directory';

describe('local utility purpose tags', () => {
  it('describes deterministic uses without claiming model configuration or project creation', () => {
    for (const tool of LOCAL_UTILITIES) {
      expect(tool.tags?.length).toBeGreaterThanOrEqual(2);
      expect(new Set(tool.tags).size).toBe(tool.tags?.length);
      expect(tool.tags?.every(tag => tag === tag.trim() && /[\p{Script=Han}]/u.test(tag))).toBe(true);
      expect(tool.tags).not.toEqual(expect.arrayContaining(['模型服务']));
      expect(tool).toMatchObject({ group: 'utilities', mode: 'utility' });
      expect(tool).not.toHaveProperty('kind');
      expect(tool).not.toHaveProperty('connectionKind');
      expect(LOCAL_CONNECTION_TOOLS.some(connection => connection.id === tool.id)).toBe(false);
    }
  });

  it('makes the displayed purposes searchable together with the Chinese and English identity', () => {
    expect(directoryMatches(getLocalUtility('utility-text-chunk')!, '长文整理 ＣＨＵＮＫＩＮＧ')).toBe(true);
    expect(directoryMatches(getLocalUtility('utility-json-extract')!, '数据处理 JSON')).toBe(true);
    expect(directoryMatches(getLocalUtility('utility-regex-extract')!, '内容提取 Regular')).toBe(true);
    expect(directoryMatches(getLocalUtility('utility-math')!, '数值计算 Math')).toBe(true);
    expect(directoryMatches(getLocalUtility('utility-chart')!, '数据处理 Bar')).toBe(true);
    expect(directoryMatches(getLocalUtility('utility-qrcode')!, '图像导出 QR')).toBe(true);
    expect(directoryMatches(getLocalUtility('utility-qrcode')!, '图像导出 数值计算')).toBe(false);
  });

  it('uses the common tag count and intersects one selected purpose with the query', () => {
    const options = resourceTagOptions(LOCAL_UTILITIES.map(tool => ({ tags: tool.tags ?? [] })));
    expect(options.find(option => option.tag === '数据处理')?.count).toBe(3);
    expect(options.find(option => option.tag === '文本处理')?.count).toBe(2);
    const matching = LOCAL_UTILITIES.filter(tool => tool.tags?.includes('数据处理') && directoryMatches(tool, 'Bar'));
    expect(matching.map(tool => tool.id)).toEqual(['utility-chart']);
    expect(LOCAL_UTILITIES.filter(tool => tool.tags?.includes('文本处理') && directoryMatches(tool, 'Bar'))).toEqual([]);
  });
});
