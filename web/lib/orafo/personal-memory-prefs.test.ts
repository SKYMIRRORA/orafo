import { describe, expect, it, vi } from 'vitest';
import { OrafoApiError } from '@/lib/orafo/http';
import {
  defaultPersonalMemoryPrefs,
  fetchPersonalMemoryPrefs,
  parsePersonalMemoryPrefs,
  personalMemoryPrefsLoadErrorMessage,
  personalMemoryPrefsSaveErrorMessage,
  personalMemoryPrefsSurface,
  putPersonalMemoryPrefs,
  PERSONAL_MEMORY_PREFS_PATH,
} from './personal-memory-prefs';

describe('personal-memory-prefs (Batch G / mem-2 contract)', () => {
  it('parses default and toggled envelopes', () => {
    expect(defaultPersonalMemoryPrefs()).toEqual({ revision: 0, personalMemoryEnabled: true });
    expect(parsePersonalMemoryPrefs({ revision: 2, personalMemoryEnabled: false })).toEqual({
      revision: 2,
      personalMemoryEnabled: false,
    });
    expect(() => parsePersonalMemoryPrefs({ revision: 1 })).toThrow(/开关/);
  });

  it('GET/PUT use preferences path and CAS body', async () => {
    const request = vi.fn(async (method: string, path: string, body?: unknown) => {
      expect(path).toBe(PERSONAL_MEMORY_PREFS_PATH);
      if (method === 'GET') return { revision: 0, personalMemoryEnabled: true };
      expect(body).toEqual({ expectedRevision: 0, preferences: { personalMemoryEnabled: false } });
      return { revision: 1, personalMemoryEnabled: false };
    });
    await expect(fetchPersonalMemoryPrefs(request as never)).resolves.toEqual({ revision: 0, personalMemoryEnabled: true });
    await expect(putPersonalMemoryPrefs(0, false, request as never)).resolves.toEqual({ revision: 1, personalMemoryEnabled: false });
    expect(request).toHaveBeenCalledTimes(2);
  });

  it('maps load/save errors without claiming local sync', () => {
    expect(personalMemoryPrefsLoadErrorMessage(new OrafoApiError(403, { code: 'forbidden', message: 'denied' }))).toContain('不能读取');
    expect(personalMemoryPrefsLoadErrorMessage(new Error('net'))).toContain('不会假装');
    expect(personalMemoryPrefsSaveErrorMessage(new OrafoApiError(409, { code: 'revision_conflict', message: 'stale' }))).toContain('另一处');
    expect(personalMemoryPrefsSaveErrorMessage(new Error('net'))).toContain('不会假装已切换');
  });

  it('surfaces are exclusive (loading/ready/error/conflict)', () => {
    expect(personalMemoryPrefsSurface({ loading: true, prefs: null })).toBe('loading');
    expect(personalMemoryPrefsSurface({ prefs: defaultPersonalMemoryPrefs() })).toBe('ready');
    expect(personalMemoryPrefsSurface({ prefs: null, loadError: '个人记忆偏好暂时无法读取，不会假装本地开关已同步。' })).toBe('load-error');
    expect(personalMemoryPrefsSurface({ prefs: null, loadError: '当前身份不能读取个人记忆偏好。' })).toBe('forbidden');
    expect(personalMemoryPrefsSurface({ prefs: defaultPersonalMemoryPrefs(), conflict: true })).toBe('revision-conflict');
    expect(personalMemoryPrefsSurface({ prefs: defaultPersonalMemoryPrefs(), saving: true })).toBe('saving');
    expect(personalMemoryPrefsSurface({ prefs: defaultPersonalMemoryPrefs(), saveError: '个人记忆偏好没有保存，不会假装已切换。' })).toBe('save-error');
  });
});
