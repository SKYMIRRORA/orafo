import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { CreativeToolDirectory } from '@/components/creative-tool-directory';
import { DEFAULT_ACCOUNT_CONTROLS, builtinDirectoryLabel, type AccountControls } from './account-controls';
import { largePreviewFailure } from './asset-preview-copy';
import { knowledgeSourceStatus, type KnowledgeLibrary } from './knowledge';
import type { DirectoryTool } from './tool-directory';

const preference = vi.hoisted(() => ({ pluginsAllDisabled: false, pluginIds: [] as string[] }));
vi.mock('@/lib/orafo/use-account-controls', () => ({
  useAccountControls: () => {
    const controls: AccountControls = {
      appearance: 'dark',
      watermark: { show: true, text: 'AI生成' },
      pluginIds: preference.pluginIds,
      pluginsAllDisabled: preference.pluginsAllDisabled,
      budget: { enabled: false, threshold: 1000 },
      generation: 'manual',
      redemptionNotes: [],
    };
    return { controls, client: null, state: { value: controls, revision: 0, phase: 'ready', message: '', pending: null, dirty: false, hasConflict: false }, scopeKey: 'test', captureCurrent: () => () => {}, retire: () => {} };
  },
}));

const connection: DirectoryTool = {
  id: 'service-text',
  name: '文字生成服务',
  englishName: 'Text Generation',
  group: 'services',
  connectionKind: '模型服务',
  summary: '查看文字生成能力配置。',
  result: '文字创作工程',
  steps: ['核对模型'],
  boundaries: ['生成仍需确认报价'],
};

const library = (state: KnowledgeLibrary['refresh']['state'], lastError?: string): KnowledgeLibrary => ({
  items: [], updatedAt: '2026-10-29T00:00:00Z',
  refresh: { state, message: '' },
  sources: [{ id: 'source', title: '来源', url: 'https://example.invalid', enabled: true, intervalMinutes: 30, ...(lastError ? { lastError } : {}) }],
  automation: { enabled: false, intervalMinutes: 30 },
});

describe('unfinished control copy that the design already allows', () => {
  it('does not mark the empty built-in list as selected, and labels an opt-out as 未启用', () => {
    const all = structuredClone(DEFAULT_ACCOUNT_CONTROLS);
    expect(builtinDirectoryLabel(all, 'service-text')).toBeNull();
    expect(builtinDirectoryLabel({ ...all, pluginIds: ['service-image'] }, 'service-text')).toBe('未启用');
    expect(builtinDirectoryLabel({ ...all, pluginIds: ['service-text'] }, 'service-text')).toBeNull();
    expect(builtinDirectoryLabel({ ...all, pluginsAllDisabled: true, pluginIds: [] }, 'video-smoothing')).toBe('未启用');
    expect(builtinDirectoryLabel(all, 'third-party')).toBeNull();
    preference.pluginsAllDisabled = false;
    preference.pluginIds = [];
    const open = renderToStaticMarkup(createElement(CreativeToolDirectory, { tools: [], connectionTools: [connection], activePane: 'connections', embedded: true, onOpen: () => {} }));
    expect(open).not.toContain('偏好已选');
    expect(open).not.toContain('偏好未选');
    expect(open).not.toContain('未启用');
    preference.pluginsAllDisabled = true;
    const closed = renderToStaticMarkup(createElement(CreativeToolDirectory, { tools: [], connectionTools: [connection], activePane: 'connections', embedded: true, onOpen: () => {} }));
    expect(closed).toContain('未启用');
    expect(closed).toContain('aria-label="查看文字生成服务引擎详情"');
    expect(closed).not.toContain('disabled=""');
    expect(closed).not.toContain('偏好未选');
  });

  it('keeps the last knowledge records and offers 重新读取 after a failed or partial source check', () => {
    expect(knowledgeSourceStatus(null, '')).toEqual({ text: '', reread: false });
    const failed = knowledgeSourceStatus(library('failed'), '');
    expect(failed.text).toBe('来源检查暂未成功，保留原有记录与时间。');
    expect(failed.reread).toBe(true);
    const partial = knowledgeSourceStatus(library('completed', '暂时未读到'), '');
    expect(partial.text).toBe('部分来源暂时未读到，已有记录保留。');
    expect(partial.reread).toBe(true);
    const unknown = knowledgeSourceStatus(library('failed'), '本次检查结果暂未确认，列表保留。可重新读取状态。');
    expect(unknown.text).toContain('暂未确认');
    expect(unknown.reread).toBe(true);
  });

  it('names the large-preview recovery 重新读取 and keeps a failed audio player distinct', () => {
    expect(largePreviewFailure('audio')).toEqual({ message: '原件暂时无法播放，请检查文件或稍后重试。', action: '重新读取', keepPlayer: true });
    expect(largePreviewFailure('image')).toEqual({ message: '原件暂时无法预览', action: '重新读取', keepPlayer: false });
    expect(largePreviewFailure('video').keepPlayer).toBe(false);
  });
});
