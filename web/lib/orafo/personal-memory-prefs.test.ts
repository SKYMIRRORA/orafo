import { describe, expect, it, vi } from 'vitest';
import { OrafoApiError } from '@/lib/orafo/http';
import {
  defaultPersonalMemoryPrefs,
  fetchPersonalMemoryPrefs,
  parsePersonalMemoryPrefs,
  personalMemoryIntentPrefsEntry,
  personalMemoryPrefsLoadErrorMessage,
  personalMemoryPrefsSaveErrorMessage,
  personalMemoryPrefsShouldApplyResult,
  personalMemoryPrefsSurface,
  personalMemorySettingsPrefsToggleView,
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

describe('personalMemorySettingsPrefsToggleView (Batch13 settings toggle)', () => {
  it('loading is distinct from empty/ready and is not fake-green', () => {
    const view = personalMemorySettingsPrefsToggleView({ loading: true, prefs: null });
    expect(view.surface).toBe('loading');
    expect(view.checked).toBe(false);
    expect(view.disabled).toBe(true);
    expect(view.showRetry).toBe(false);
    expect(view.message).toContain('正在读取');
  });

  it('forbidden and load-error are exclusive with retry', () => {
    const forbidden = personalMemorySettingsPrefsToggleView({
      prefs: null,
      loadError: '当前身份不能读取个人记忆偏好。',
    });
    expect(forbidden.surface).toBe('forbidden');
    expect(forbidden.checked).toBe(false);
    expect(forbidden.disabled).toBe(true);
    expect(forbidden.showRetry).toBe(true);

    const loadError = personalMemorySettingsPrefsToggleView({
      prefs: null,
      loadError: '个人记忆偏好暂时无法读取，不会假装本地开关已同步。',
    });
    expect(loadError.surface).toBe('load-error');
    expect(loadError.checked).toBe(false);
    expect(loadError.disabled).toBe(true);
    expect(loadError.showRetry).toBe(true);
    expect(loadError.message).toContain('不会假装');
  });

  it('success ready reflects server ack only', () => {
    const on = personalMemorySettingsPrefsToggleView({ prefs: { revision: 0, personalMemoryEnabled: true } });
    expect(on.surface).toBe('ready');
    expect(on.checked).toBe(true);
    expect(on.disabled).toBe(false);
    expect(on.showRetry).toBe(false);
    expect(on.message).toContain('已开启');

    const off = personalMemorySettingsPrefsToggleView({ prefs: { revision: 1, personalMemoryEnabled: false } });
    expect(off.surface).toBe('ready');
    expect(off.checked).toBe(false);
    expect(off.disabled).toBe(false);
    expect(off.message).toContain('已关闭');
  });

  it('toggle-fail save-error keeps prior checked and offers retry (not empty)', () => {
    const prior = { revision: 2, personalMemoryEnabled: true };
    const view = personalMemorySettingsPrefsToggleView({
      prefs: prior,
      saveError: '个人记忆偏好没有保存，不会假装已切换。',
    });
    expect(view.surface).toBe('save-error');
    expect(view.checked).toBe(true);
    expect(view.disabled).toBe(false);
    expect(view.showRetry).toBe(true);
    expect(view.message).toContain('不会假装已切换');
  });

  it('revision_conflict surfaces honestly with retry and keeps prior checked', () => {
    const prior = { revision: 3, personalMemoryEnabled: false };
    const view = personalMemorySettingsPrefsToggleView({
      prefs: prior,
      conflict: true,
      saveError: '个人记忆偏好已在另一处更新，请先读取当前版本。',
    });
    expect(view.surface).toBe('revision-conflict');
    expect(view.checked).toBe(false);
    expect(view.disabled).toBe(true);
    expect(view.showRetry).toBe(true);
    expect(view.message).toContain('另一处');
  });
});

describe('Batch14 concurrent GET/PUT apply gate', () => {
  it('drops stale tokens and stray GET during PUT (conflict refresh allowed)', () => {
    expect(personalMemoryPrefsShouldApplyResult({ requestToken: 1, epoch: 2, kind: 'put' })).toBe(false);
    expect(personalMemoryPrefsShouldApplyResult({ requestToken: 3, epoch: 3, kind: 'put' })).toBe(true);
    expect(personalMemoryPrefsShouldApplyResult({
      requestToken: 4,
      epoch: 4,
      kind: 'get',
      putInFlight: true,
    })).toBe(false);
    expect(personalMemoryPrefsShouldApplyResult({
      requestToken: 4,
      epoch: 4,
      kind: 'get',
      putInFlight: true,
      conflictRefresh: true,
    })).toBe(true);
    expect(personalMemoryPrefsShouldApplyResult({
      requestToken: 5,
      epoch: 5,
      kind: 'get',
      putInFlight: false,
    })).toBe(true);
  });
});

describe('Batch14 intent prefs entry honesty', () => {
  it('prefs-off keeps allowReview and warns without blocking', () => {
    const off = personalMemoryIntentPrefsEntry({
      prefs: { revision: 2, personalMemoryEnabled: false },
    });
    expect(off.allowReview).toBe(true);
    expect(off.surface).toBe('ready-off');
    expect(off.message).toContain('已关闭');
    expect(off.message).toContain('仍可审阅');

    const on = personalMemoryIntentPrefsEntry({
      prefs: { revision: 2, personalMemoryEnabled: true },
    });
    expect(on.surface).toBe('ready-on');
    expect(on.message).toBe('');
    expect(on.allowReview).toBe(true);
  });

  it('loading / forbidden / load-error stay exclusive and non-blocking', () => {
    const loading = personalMemoryIntentPrefsEntry({ loading: true, prefs: null });
    expect(loading.surface).toBe('loading');
    expect(loading.allowReview).toBe(true);

    const forbidden = personalMemoryIntentPrefsEntry({
      prefs: null,
      loadError: '当前身份不能读取个人记忆偏好。',
    });
    expect(forbidden.surface).toBe('forbidden');
    expect(forbidden.allowReview).toBe(true);

    const failed = personalMemoryIntentPrefsEntry({
      prefs: null,
      loadError: '个人记忆偏好暂时无法读取，不会假装本地开关已同步。',
    });
    expect(failed.surface).toBe('load-error');
    expect(failed.allowReview).toBe(true);
  });
});

describe('Batch14 toggle saving edge', () => {
  it('saving keeps prior checked and disables without fake flip', () => {
    const view = personalMemorySettingsPrefsToggleView({
      prefs: { revision: 1, personalMemoryEnabled: true },
      saving: true,
    });
    expect(view.surface).toBe('saving');
    expect(view.checked).toBe(true);
    expect(view.disabled).toBe(true);
    expect(view.showRetry).toBe(false);
  });
});

describe('Batch24 CLEAR-by-inventory: prefs save/load/403 exclusivity', () => {
  it('save failure ≠ saved: keeps prior checked; no ready/已开启|已关闭 success copy', () => {
    const priorOn = { revision: 4, personalMemoryEnabled: true };
    const saveFail = personalMemorySettingsPrefsToggleView({
      prefs: priorOn,
      saveError: '个人记忆偏好没有保存，不会假装已切换。',
    });
    expect(saveFail.surface).toBe('save-error');
    expect(saveFail.checked).toBe(true);
    expect(saveFail.message).toContain('不会假装已切换');
    expect(saveFail.message).not.toContain('已开启');
    expect(saveFail.message).not.toContain('已关闭');
    expect(saveFail.showRetry).toBe(true);

    const save403 = personalMemoryPrefsSaveErrorMessage(
      new OrafoApiError(403, { code: 'forbidden', message: 'PRIVATE' }),
    );
    expect(save403).toContain('不能修改');
    expect(save403).not.toContain('PRIVATE');
    const save403View = personalMemorySettingsPrefsToggleView({
      prefs: { revision: 1, personalMemoryEnabled: false },
      saveError: save403,
    });
    expect(save403View.surface).toBe('save-error');
    expect(save403View.checked).toBe(false);
    expect(save403View.message).not.toMatch(/已开启|已关闭/);
    expect(save403View.surface).not.toBe('ready');
    expect(save403View.surface).not.toBe('forbidden');
  });

  it('load failure ≠ empty prefs / prefs-off: exclusive surfaces; no 已关闭 claim', () => {
    const loadFail = personalMemorySettingsPrefsToggleView({
      prefs: null,
      loadError: '个人记忆偏好暂时无法读取，不会假装本地开关已同步。',
    });
    expect(loadFail.surface).toBe('load-error');
    expect(loadFail.checked).toBe(false);
    expect(loadFail.disabled).toBe(true);
    expect(loadFail.message).toContain('不会假装');
    expect(loadFail.message).not.toContain('已关闭');
    expect(loadFail.message).not.toContain('已开启');
    expect(loadFail.surface).not.toBe('ready');

    const intentFail = personalMemoryIntentPrefsEntry({
      prefs: null,
      loadError: '个人记忆偏好暂时无法读取，不会假装本地开关已同步。',
    });
    expect(intentFail.surface).toBe('load-error');
    expect(intentFail.surface).not.toBe('ready-off');
    expect(intentFail.surface).not.toBe('ready-on');
    expect(intentFail.message).not.toContain('已关闭');
  });

  it('403 ≠ empty: forbidden exclusive from load-error/ready/prefs-off', () => {
    const forbiddenMsg = personalMemoryPrefsLoadErrorMessage(
      new OrafoApiError(403, { code: 'forbidden', message: 'PRIVATE_SCOPE' }),
    );
    expect(forbiddenMsg).toContain('不能读取');
    expect(forbiddenMsg).not.toContain('PRIVATE');

    const forbidden = personalMemorySettingsPrefsToggleView({
      prefs: null,
      loadError: forbiddenMsg,
    });
    expect(forbidden.surface).toBe('forbidden');
    expect(forbidden.checked).toBe(false);
    expect(forbidden.disabled).toBe(true);
    expect(forbidden.showRetry).toBe(true);
    expect(forbidden.message).not.toContain('还没有');
    expect(forbidden.message).not.toContain('已关闭');
    expect(forbidden.surface).not.toBe('load-error');
    expect(forbidden.surface).not.toBe('ready');
    expect(forbidden.surface).not.toBe('save-error');

    const intentForbidden = personalMemoryIntentPrefsEntry({
      prefs: null,
      loadError: forbiddenMsg,
    });
    expect(intentForbidden.surface).toBe('forbidden');
    expect(intentForbidden.surface).not.toBe('ready-off');
    expect(intentForbidden.surface).not.toBe('load-error');
  });
});

describe('settings prefs 401 is not empty, off, or a generic load failure', () => {
  it('GET 401 stays unauthorized and unchecked', () => {
    const message = personalMemoryPrefsLoadErrorMessage(
      new OrafoApiError(401, { code: 'unauthorized', message: 'session' }),
    );
    expect(message).toContain('请先登录');
    expect(message).not.toContain('session');
    expect(personalMemoryPrefsSurface({ prefs: null, loadError: message })).toBe('unauthorized');

    const view = personalMemorySettingsPrefsToggleView({ prefs: null, loadError: message });
    expect(view.surface).toBe('unauthorized');
    expect(view.checked).toBe(false);
    expect(view.disabled).toBe(true);
    expect(view.showRetry).toBe(true);
    expect(view.message).toContain('请先登录');
    expect(view.message).not.toMatch(/已开启|已关闭|还没有/);
    expect(view.surface).not.toBe('load-error');
    expect(view.surface).not.toBe('forbidden');
    expect(view.surface).not.toBe('ready');

    const ackedOff = personalMemorySettingsPrefsToggleView({
      prefs: { revision: 0, personalMemoryEnabled: false },
    });
    expect(ackedOff.surface).toBe('ready');
    expect(ackedOff.message).toContain('已关闭');
  });

  it('PUT 401 keeps the last ack and does not claim a saved flip', () => {
    const message = personalMemoryPrefsSaveErrorMessage(
      new OrafoApiError(401, { code: 'unauthorized', message: 'session' }),
    );
    expect(message).toContain('请先登录');
    expect(message).not.toContain('session');
    const view = personalMemorySettingsPrefsToggleView({
      prefs: { revision: 4, personalMemoryEnabled: true },
      saveError: message,
    });
    expect(view.surface).toBe('unauthorized');
    expect(view.checked).toBe(true);
    expect(view.disabled).toBe(true);
    expect(view.showRetry).toBe(true);
    expect(view.message).toContain('请先登录');
    expect(view.message).not.toMatch(/已开启|已关闭/);
    expect(view.surface).not.toBe('save-error');
    expect(view.surface).not.toBe('ready');
  });

  it('intent entry keeps 401 off the prefs-off review copy', () => {
    const message = personalMemoryPrefsLoadErrorMessage(
      new OrafoApiError(401, { code: 'unauthorized', message: 'session' }),
    );
    const entry = personalMemoryIntentPrefsEntry({ prefs: null, loadError: message });
    expect(entry.surface).toBe('unauthorized');
    expect(entry.allowReview).toBe(true);
    expect(entry.message).toContain('请先登录');
    expect(entry.message).not.toContain('已关闭');
    expect(entry.surface).not.toBe('ready-off');
    expect(entry.surface).not.toBe('load-error');
    expect(entry.surface).not.toBe('unknown');
  });
});
