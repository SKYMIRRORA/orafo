import { describe, expect, it, vi, beforeEach } from 'vitest';
import { botsApi, botsErrorCopy, classifyBotsError, normalizeBot, BOTS_UX_COPY } from './bots-api';
import { api, OrafoApiError } from './http';

describe('bots-api', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('normalizeBot keeps id/name/createdAt and optional summary', () => {
    expect(
      normalizeBot({
        id: '11111111-1111-4111-8111-111111111111',
        name: 'Desk',
        summary: 'P0',
        createdAt: '2026-10-31T12:00:00Z',
      }),
    ).toEqual({
      id: '11111111-1111-4111-8111-111111111111',
      name: 'Desk',
      summary: 'P0',
      instructions: undefined,
      createdAt: '2026-10-31T12:00:00Z',
    });
  });

  it('list maps items:[] and create posts name/summary only when set', async () => {
    const request = vi.spyOn(api, 'request');
    request.mockResolvedValueOnce({ items: [] });
    await expect(botsApi.list()).resolves.toEqual({ items: [] });
    expect(request).toHaveBeenCalledWith('GET', '/bots');

    request.mockResolvedValueOnce({
      id: '22222222-2222-4222-8222-222222222222',
      name: 'New',
      createdAt: '2026-10-31T12:01:00Z',
    });
    await botsApi.create({ name: ' New ', summary: '  ' });
    expect(request).toHaveBeenLastCalledWith('POST', '/bots', { name: 'New' });
  });

  it('get fetches /bots/:id and classify distinguishes 401≠403≠404≠load-error', async () => {
    const request = vi.spyOn(api, 'request');
    request.mockResolvedValueOnce({
      id: '55555555-5555-4555-8555-555555555555',
      name: 'Preview',
      summary: 'read-only',
      createdAt: '2026-10-31T12:03:00Z',
    });
    await expect(botsApi.get('55555555-5555-4555-8555-555555555555')).resolves.toMatchObject({
      id: '55555555-5555-4555-8555-555555555555',
      name: 'Preview',
      summary: 'read-only',
    });
    expect(request).toHaveBeenCalledWith('GET', '/bots/55555555-5555-4555-8555-555555555555');

    expect(classifyBotsError(new OrafoApiError(401, { code: 'authentication_required', message: 'x' }))).toBe(
      'unauthenticated',
    );
    expect(classifyBotsError(new OrafoApiError(403, { code: 'forbidden', message: 'x' }))).toBe('forbidden');
    expect(classifyBotsError(new OrafoApiError(404, { code: 'not_found', message: 'x' }))).toBe('missing');
    expect(classifyBotsError(new OrafoApiError(500, { code: 'unavailable', message: 'x' }))).toBe('load_failed');
    expect(botsErrorCopy('missing', 'detail')).toBe(BOTS_UX_COPY.detailMissing);
    expect(botsErrorCopy('unauthenticated', 'detail')).toBe(BOTS_UX_COPY.detailUnauthorized);
    expect(botsErrorCopy('forbidden', 'detail')).toBe(BOTS_UX_COPY.detailForbidden);
    expect(botsErrorCopy('other', 'detail')).toBe(BOTS_UX_COPY.detailLoadFailed);
    expect(BOTS_UX_COPY.detailMissing).toMatch(/不是未登录/);
    expect(BOTS_UX_COPY.detailUnauthorized).toMatch(/不是未找到/);
    expect(BOTS_UX_COPY.detailForbidden).toMatch(/不是未找到/);
  });

  it('classifyBotsError distinguishes 401 vs 403 vs soft fail; empty copy stays honest', () => {
    expect(classifyBotsError(new OrafoApiError(401, { code: 'authentication_required', message: 'x' }))).toBe(
      'unauthenticated',
    );
    expect(classifyBotsError(new OrafoApiError(403, { code: 'forbidden', message: 'x' }))).toBe('forbidden');
    expect(classifyBotsError(new OrafoApiError(500, { code: 'unavailable', message: 'x' }))).toBe('load_failed');
    expect(BOTS_UX_COPY.emptyList).toMatch(/不是读取失败/);
    expect(BOTS_UX_COPY.createFailed).toMatch(/不会假装/);
    expect(BOTS_UX_COPY.forbidden.body).toMatch(/不是未登录/);
    expect(botsErrorCopy('unauthenticated', 'list')).toBe(BOTS_UX_COPY.notLoggedIn.body);
    expect(botsErrorCopy('forbidden', 'create')).toBe(BOTS_UX_COPY.forbidden.body);
    expect(botsErrorCopy('other', 'list')).toBe(BOTS_UX_COPY.loadFailed);
    expect(botsErrorCopy('other', 'create')).toBe(BOTS_UX_COPY.createFailed);
  });

  it('create forwards trimmed clientRequestId for idempotent replay', async () => {
    const request = vi.spyOn(api, 'request');
    request.mockResolvedValueOnce({
      id: '33333333-3333-4333-8333-333333333333',
      name: 'Idem',
      createdAt: '2026-10-31T12:02:00Z',
    });
    await botsApi.create({
      name: 'Idem',
      clientRequestId: ' 44444444-4444-4444-8444-444444444444 ',
    });
    expect(request).toHaveBeenCalledWith('POST', '/bots', {
      name: 'Idem',
      clientRequestId: '44444444-4444-4444-8444-444444444444',
    });
  });

  it('patch sends PATCH /bots/:id with open fields only', async () => {
    const request = vi.fn().mockResolvedValue({
      id: '55555555-5555-4555-8555-555555555555',
      name: 'After',
      summary: '',
      instructions: 'new',
      createdAt: '2026-10-31T00:00:00Z',
    });
    vi.spyOn(api, 'request').mockImplementation(request as typeof api.request);
    const out = await botsApi.patch('55555555-5555-4555-8555-555555555555', {
      name: ' After ',
      summary: '  ',
      instructions: ' new ',
    });
    expect(request).toHaveBeenCalledWith('PATCH', '/bots/55555555-5555-4555-8555-555555555555', {
      name: 'After',
      summary: '',
      instructions: 'new',
    });
    expect(out.name).toBe('After');
    expect(out.instructions).toBe('new');
  });

  it('botsErrorCopy patch surface distinguishes 401≠403≠404≠validation≠load', () => {
    expect(botsErrorCopy('unauthenticated', 'patch')).toContain('登录');
    expect(botsErrorCopy('forbidden', 'patch')).toContain('无权');
    expect(botsErrorCopy('missing', 'patch')).toContain('不存在');
    expect(botsErrorCopy('other', 'patch')).toContain('无效');
    expect(botsErrorCopy('load_failed', 'patch')).toContain('保存失败');
  });
});
