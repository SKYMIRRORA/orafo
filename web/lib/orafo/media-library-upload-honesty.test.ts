import { describe, expect, it } from 'vitest';
import { OrafoApiError } from './http';
import {
  classifyLibraryUploadState,
  isStorageQuotaCode,
  isStorageQuotaError,
  libraryUploadErrorHonesty,
  libraryUploadFinishHonesty,
  libraryUploadRetryHonesty,
  libraryUploadStoppedLabel,
  transferUploadRowHonesty,
  transferUploadsLoadHonesty,
  transferUploadsMayShowEmpty,
} from './media-library-upload-honesty';

function apiError(status: number, code = 'test') {
  return new OrafoApiError(status, { code, message: `status ${status}` });
}

describe('library upload finish honesty', () => {
  it('keeps completed ≠ still-checking ≠ failed/cancelled/expired (no fake success)', () => {
    expect(classifyLibraryUploadState('completed')).toBe('completed');
    expect(classifyLibraryUploadState('checking')).toBe('still-checking');
    expect(classifyLibraryUploadState('uploading')).toBe('still-checking');
    expect(classifyLibraryUploadState('failed')).toBe('failed');

    const ok = libraryUploadFinishHonesty({ state: 'completed' });
    expect(ok.mayShowSuccess).toBe(true);
    expect(ok.role).toBe('status');
    expect(ok.message).toContain('已登记');

    const pending = libraryUploadFinishHonesty({ state: 'checking' });
    expect(pending.mayShowSuccess).toBe(false);
    expect(pending.role).toBe('status');
    expect(pending.message).toContain('不是上传成功');

    for (const state of ['failed', 'cancelled', 'expired'] as const) {
      const bad = libraryUploadFinishHonesty({ state });
      expect(bad.mayShowSuccess).toBe(false);
      expect(bad.role).toBe('alert');
      expect(bad.message).toContain('不是上传成功');
      expect(bad.message).not.toMatch(/已登记素材|校验通过/);
    }
  });

  it('keeps storage_quota_exceeded finish fail ≠ generic failed', () => {
    const quota = libraryUploadFinishHonesty({ state: 'failed', errorCode: 'storage_quota_exceeded' });
    expect(quota.kind).toBe('insufficient-storage');
    expect(quota.role).toBe('alert');
    expect(quota.mayShowSuccess).toBe(false);
    expect(quota.message).toContain('空间不足');
    expect(quota.message).toContain('不是通用');

    const generic = libraryUploadFinishHonesty({ state: 'failed', errorCode: 'checksum_mismatch' });
    expect(generic.kind).toBe('failed');
    expect(generic.message).not.toBe(quota.message);
  });
});

describe('library upload error honesty', () => {
  it('keeps 401 ≠ 403 ≠ insufficient-storage ≠ generic fail; never success', () => {
    const u = libraryUploadErrorHonesty(apiError(401));
    expect(u.kind).toBe('unauthorized');
    expect(u.role).toBe('alert');
    expect(u.mayShowSuccess).toBe(false);
    expect(u.message).toContain('401');
    expect(u.message).toContain('不是上传成功');

    const f = libraryUploadErrorHonesty(apiError(403));
    expect(f.kind).toBe('forbidden');
    expect(f.role).toBe('alert');
    expect(f.mayShowSuccess).toBe(false);
    expect(f.message).toContain('403');

    const quota = libraryUploadErrorHonesty(apiError(400, 'storage_quota_exceeded'));
    expect(isStorageQuotaError(apiError(400, 'storage_quota_exceeded'))).toBe(true);
    expect(isStorageQuotaCode('storage_quota_exceeded')).toBe(true);
    expect(quota.kind).toBe('insufficient-storage');
    expect(quota.role).toBe('alert');
    expect(quota.mayShowSuccess).toBe(false);
    expect(quota.message).toContain('空间不足');
    expect(quota.message).toContain('不是通用');

    const e = libraryUploadErrorHonesty(apiError(502));
    expect(e.kind).toBe('load-error');
    expect(e.role).toBe('alert');
    expect(e.mayShowSuccess).toBe(false);
    expect(e.message).not.toMatch(/401|403|空间不足/);

    expect(u.message).not.toBe(f.message);
    expect(u.message).not.toBe(e.message);
    expect(f.message).not.toBe(e.message);
    expect(quota.message).not.toBe(e.message);
    expect(quota.kind).not.toBe(e.kind);
  });
});

describe('library upload retry honesty', () => {
  it('keeps retrying ≠ failed-after-retry ≠ completed (no fake green on retry fail)', () => {
    const retrying = libraryUploadRetryHonesty({ outcome: 'retrying' });
    expect(retrying.kind).toBe('retrying');
    expect(retrying.role).toBe('status');
    expect(retrying.mayShowSuccess).toBe(false);
    expect(retrying.message).toContain('正在重试');
    expect(retrying.message).toContain('不是上传成功');

    const done = libraryUploadRetryHonesty({ outcome: 'completed' });
    expect(done.kind).toBe('completed');
    expect(done.mayShowSuccess).toBe(true);
    expect(done.role).toBe('status');

    const failed = libraryUploadRetryHonesty({ outcome: 'failed-after-retry', error: apiError(502) });
    expect(failed.kind).toBe('failed-after-retry');
    expect(failed.role).toBe('alert');
    expect(failed.mayShowSuccess).toBe(false);
    expect(failed.message).toContain('重试后仍未完成');
    expect(failed.message).toContain('不是上传成功');

    const quota = libraryUploadRetryHonesty({
      outcome: 'failed-after-retry',
      error: apiError(400, 'storage_quota_exceeded'),
    });
    expect(quota.kind).toBe('insufficient-storage');
    expect(quota.mayShowSuccess).toBe(false);
    expect(quota.message).toContain('空间不足');

    expect(retrying.mayShowSuccess).toBe(false);
    expect(failed.mayShowSuccess).toBe(false);
    expect(done.message).not.toBe(failed.message);
    expect(done.message).not.toBe(retrying.message);
  });
});

describe('transfer upload row honesty', () => {
  it('keeps completed chrome only for completed; quota fail ≠ generic fail', () => {
    const ok = transferUploadRowHonesty({ state: 'completed' });
    expect(ok.showCompleteChrome).toBe(true);
    expect(ok.mayShowSuccess).toBe(true);
    expect(ok.kind).toBe('completed');

    const pending = transferUploadRowHonesty({ state: 'uploading' });
    expect(pending.showCompleteChrome).toBe(false);
    expect(pending.mayShowSuccess).toBe(false);
    expect(pending.kind).toBe('still-checking');
    expect(pending.detail).toContain('不要当作已登记');

    const failed = transferUploadRowHonesty({ state: 'failed' });
    expect(failed.showCompleteChrome).toBe(false);
    expect(failed.kind).toBe('failed');
    expect(failed.role).toBe('alert');

    const quota = transferUploadRowHonesty({ state: 'failed', errorCode: 'storage_quota_exceeded' });
    expect(quota.kind).toBe('insufficient-storage');
    expect(quota.showCompleteChrome).toBe(false);
    expect(quota.mayShowSuccess).toBe(false);
    expect(quota.label).toContain('空间不足');
    expect(quota.detail).toContain('不是通用');
    expect(quota.label).not.toBe(failed.label);

    expect(libraryUploadStoppedLabel({ state: 'failed', errorCode: 'storage_quota_exceeded' })).toContain('空间不足');
    expect(libraryUploadStoppedLabel({ state: 'failed' })).toBe('校验失败');
  });
});

describe('transfer uploads load honesty', () => {
  it('keeps empty ≠ 401 ≠ 403 ≠ load-error; error never uses empty gate', () => {
    expect(transferUploadsMayShowEmpty({ loading: false, failKind: null })).toBe(true);
    expect(transferUploadsMayShowEmpty({ loading: true, failKind: null })).toBe(false);
    expect(transferUploadsMayShowEmpty({ loading: false, failKind: 'load-error' })).toBe(false);
    expect(transferUploadsMayShowEmpty({ loading: false, failKind: 'unauthorized' })).toBe(false);

    const u = transferUploadsLoadHonesty(apiError(401));
    expect(u.kind).toBe('unauthorized');
    expect(u.role).toBe('alert');
    expect(u.title).toContain('401');
    expect(u.body).toContain('不是空传输列表');
    expect(u.action).toBe('重新读取');

    const f = transferUploadsLoadHonesty(apiError(403));
    expect(f.kind).toBe('forbidden');
    expect(f.title).toContain('403');
    expect(f.body).toContain('不是空传输列表');

    const e = transferUploadsLoadHonesty(apiError(500));
    expect(e.kind).toBe('load-error');
    expect(e.role).toBe('alert');
    expect(e.title).toContain('读不出来');
    expect(e.body).toContain('不是空列表');
    expect(e.body).toContain('不是权限问题');
    expect(e.title).not.toMatch(/401|403|还没有/);

    expect(u.title).not.toBe(f.title);
    expect(u.title).not.toBe(e.title);
    expect(f.title).not.toBe(e.title);
  });
});
