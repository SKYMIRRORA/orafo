import { describe, expect, it } from 'vitest';
import { classifyMediaKind, honestMediaKindLabel } from './media-kind-honesty';

describe('A23-N03 media kind honesty (non-status enum)', () => {
  it('keeps known image/video/audio MIME mappings', () => {
    expect(honestMediaKindLabel('image/png')).toBe('图片');
    expect(honestMediaKindLabel('image/jpeg')).toBe('图片');
    expect(honestMediaKindLabel('video/mp4')).toBe('视频');
    expect(honestMediaKindLabel('audio/mpeg')).toBe('音频');
    expect(classifyMediaKind('video/webm')).toEqual({ status: 'known', kind: 'video', label: '视频' });
  });

  it('does not silently fold unrecognized MIME into 文件 or another known category', () => {
    expect(honestMediaKindLabel('application/pdf')).toBe('application/pdf');
    expect(honestMediaKindLabel('application/octet-stream')).toBe('application/octet-stream');
    expect(honestMediaKindLabel('text/plain')).toBe('text/plain');
    expect(honestMediaKindLabel('model/gltf-binary')).toBe('model/gltf-binary');
    for (const mime of ['application/pdf', 'text/plain', 'model/gltf-binary']) {
      const classified = classifyMediaKind(mime);
      expect(classified.status).toBe('unknown');
      expect(classified.label).toBe(mime);
      expect(classified.label).not.toBe('文件');
      expect(classified.label).not.toBe('图片');
      expect(classified.label).not.toBe('视频');
      expect(classified.label).not.toBe('音频');
    }
  });

  it('shows 未知 for missing/blank MIME rather than inventing a type', () => {
    expect(honestMediaKindLabel(undefined)).toBe('未知');
    expect(honestMediaKindLabel(null)).toBe('未知');
    expect(honestMediaKindLabel('')).toBe('未知');
    expect(honestMediaKindLabel('   ')).toBe('未知');
    expect(classifyMediaKind('')).toEqual({ status: 'missing', label: '未知' });
  });

  it('trims but preserves raw unrecognized values', () => {
    expect(honestMediaKindLabel('  application/zip  ')).toBe('application/zip');
    expect(honestMediaKindLabel('  image/png  ')).toBe('图片');
  });
});
