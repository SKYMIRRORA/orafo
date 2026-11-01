import { describe, expect, it } from 'vitest';
import { OrafoApiError } from './http';
import {
  classifyListLoadFail,
  isListLoadAuthFail,
  listLoadFailFromError,
  listLoadFailPhase,
} from './list-load-honesty';
import {
  assetLibraryLoadHonestyFromPhase,
  assetLibraryMayShowEmpty,
  classifyAssetLibraryLoadFail,
  isAssetLibraryAuthPhase,
} from './asset-library-load-honesty';
import { projectListState } from './project-list-state';

function apiError(status: number) {
  return new OrafoApiError(status, { code: 'test', message: `status ${status}` });
}

describe('list-load honesty shared classifier', () => {
  it('maps 401 / 403 / other fail distinctly (never empty)', () => {
    expect(classifyListLoadFail({ httpStatus: 401 })).toBe('unauthorized');
    expect(classifyListLoadFail({ httpStatus: 403 })).toBe('forbidden');
    expect(classifyListLoadFail({ httpStatus: 500 })).toBe('load-error');
    expect(classifyListLoadFail({ error: apiError(401) })).toBe('unauthorized');
    expect(classifyListLoadFail({ error: apiError(403) })).toBe('forbidden');
    expect(classifyListLoadFail({ error: new Error('boom') })).toBe('load-error');
    expect(listLoadFailFromError(apiError(401))).toBe('unauthorized');
    expect(listLoadFailPhase('load-error')).toBe('error');
    expect(isListLoadAuthFail('unauthorized')).toBe(true);
    expect(isListLoadAuthFail('load-error')).toBe(false);
  });
});

describe('AssetLibrary load honesty', () => {
  it('keeps empty ≠ 401 ≠ 403 ≠ generic load-error', () => {
    const emptyOk = assetLibraryMayShowEmpty('ready');
    expect(emptyOk).toBe(true);
    expect(assetLibraryMayShowEmpty('error')).toBe(false);
    expect(assetLibraryMayShowEmpty('unauthorized')).toBe(false);
    expect(assetLibraryMayShowEmpty('forbidden')).toBe(false);

    const u = classifyAssetLibraryLoadFail(apiError(401));
    expect(u.phase).toBe('unauthorized');
    expect(u.title).toContain('401');
    expect(u.body).toContain('这不是空资产库');
    expect(u.action).toBeUndefined();
    expect(isAssetLibraryAuthPhase(u.phase)).toBe(true);

    const f = classifyAssetLibraryLoadFail(apiError(403));
    expect(f.phase).toBe('forbidden');
    expect(f.title).toContain('403');
    expect(f.body).toContain('这不是空资产库');
    expect(f.action).toBeUndefined();

    const e = classifyAssetLibraryLoadFail(apiError(502));
    expect(e.phase).toBe('error');
    expect(e.kind).toBe('load-error');
    expect(e.action).toBe('重新读取');
    expect(e.body).toContain('不是权限问题');
    expect(e.title).not.toMatch(/401|403/);

    expect(u.title).not.toBe(f.title);
    expect(u.title).not.toBe(e.title);
    expect(f.title).not.toBe(e.title);

    expect(assetLibraryLoadHonestyFromPhase('unauthorized')?.kind).toBe('unauthorized');
    expect(assetLibraryLoadHonestyFromPhase('forbidden')?.kind).toBe('forbidden');
    expect(assetLibraryLoadHonestyFromPhase('error')?.kind).toBe('load-error');
    expect(assetLibraryLoadHonestyFromPhase('ready')).toBeNull();
  });
});

describe('projectListState auth honesty', () => {
  it('keeps empty ≠ 401 ≠ 403 ≠ retryable error', () => {
    const empty = projectListState({ phase: 'ready', count: 0, query: '' });
    expect(empty).toEqual({ title: '还没有项目', action: '新建' });

    const unauthorized = projectListState({ phase: 'unauthorized', count: 0, query: '' });
    expect(unauthorized?.title).toContain('401');
    expect(unauthorized?.title).toContain('这不是空列表');
    expect(unauthorized).not.toHaveProperty('action');
    expect(unauthorized?.title).not.toMatch(/还没有项目|再试一次|没有找到匹配/);

    const forbidden = projectListState({ phase: 'forbidden', count: 0, query: '' });
    expect(forbidden?.title).toContain('403');
    expect(forbidden?.title).toContain('这不是空列表');
    expect(forbidden).not.toHaveProperty('action');

    const failed = projectListState({ phase: 'error', count: 0, query: '' });
    expect(failed).toEqual({ title: '项目暂时没有读出来，可以再试一次', action: '再试一次' });
    expect(failed?.title).not.toMatch(/401|403|还没有项目/);

    expect(unauthorized?.title).not.toBe(forbidden?.title);
    expect(unauthorized?.title).not.toBe(failed?.title);
    expect(forbidden?.title).not.toBe(failed?.title);
    expect(empty?.title).not.toBe(unauthorized?.title);
  });

  it('lets httpStatus overlay promote error into 401/403', () => {
    expect(projectListState({ phase: 'error', count: 0, query: '', httpStatus: 401 })?.title).toContain('401');
    expect(projectListState({ phase: 'error', count: 0, query: '', httpStatus: 403 })?.title).toContain('403');
    expect(projectListState({ phase: 'error', count: 0, query: '', httpStatus: 500 })).toEqual({
      title: '项目暂时没有读出来，可以再试一次',
      action: '再试一次',
    });
  });

  it('never treats auth as search-empty or honest empty when count is 0', () => {
    const unauthorized = projectListState({ phase: 'unauthorized', count: 0, query: '雾' });
    expect(unauthorized?.title).toContain('401');
    expect(unauthorized?.action).toBeUndefined();
    const forbidden = projectListState({ phase: 'forbidden', count: 0, query: '雾' });
    expect(forbidden?.title).toContain('403');
  });
});
