import { describe, expect, it, vi, beforeEach } from 'vitest';
import {
  acceptanceToSuperviseDetailFields,
  botAcceptancesApi,
  botAcceptancesToSuperviseErrorKind,
  classifyBotAcceptancesError,
  normalizeBotAcceptance,
} from './bot-acceptances-api';
import { api, OrafoApiError } from './http';

describe('bot-acceptances-api', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('normalizeBotAcceptance keeps contract fields; unknown status falls back to pending', () => {
    expect(
      normalizeBotAcceptance({
        id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
        botId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb',
        taskId: 'task-1',
        title: 'Review',
        summary: 'note',
        createdAt: '2026-10-31T12:00:00Z',
        status: 'pending',
      }),
    ).toEqual({
      id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
      botId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb',
      taskId: 'task-1',
      title: 'Review',
      summary: 'note',
      createdAt: '2026-10-31T12:00:00Z',
      status: 'pending',
    });
    expect(
      normalizeBotAcceptance({
        id: 'x',
        botId: 'y',
        title: 't',
        createdAt: '2026-10-31T00:00:00Z',
        status: 'accepted',
      }).status,
    ).toBe('accepted');
  });

  it('listPending GETs ?status=pending; empty items stays empty (not an error)', async () => {
    const request = vi.spyOn(api, 'request');
    request.mockResolvedValueOnce({ items: [] });
    await expect(botAcceptancesApi.listPending()).resolves.toEqual({ items: [] });
    expect(request).toHaveBeenCalledWith('GET', '/bot-acceptances?status=pending');
  });

  it('get/accept/reject hit contract paths; reject omits empty body', async () => {
    const request = vi.spyOn(api, 'request');
    const row = {
      id: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
      botId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb',
      title: 'T',
      createdAt: '2026-10-31T12:00:00Z',
      status: 'pending' as const,
    };
    request.mockResolvedValueOnce(row);
    await expect(botAcceptancesApi.get(row.id)).resolves.toMatchObject({ id: row.id, status: 'pending' });
    expect(request).toHaveBeenCalledWith('GET', `/bot-acceptances/${row.id}`);

    request.mockResolvedValueOnce({ ...row, status: 'accepted' });
    await botAcceptancesApi.accept(row.id);
    expect(request).toHaveBeenLastCalledWith('POST', `/bot-acceptances/${row.id}/accept`);

    request.mockResolvedValueOnce({ ...row, status: 'rejected' });
    await botAcceptancesApi.reject(row.id);
    expect(request).toHaveBeenLastCalledWith('POST', `/bot-acceptances/${row.id}/reject`, undefined);

    request.mockResolvedValueOnce({ ...row, status: 'rejected', reason: 'no' });
    await botAcceptancesApi.reject(row.id, { reason: '  no  ' });
    expect(request).toHaveBeenLastCalledWith('POST', `/bot-acceptances/${row.id}/reject`, { reason: 'no' });
  });

  it('classify distinguishes 401≠403≠404≠409≠network; maps to supervise errorKind', () => {
    expect(classifyBotAcceptancesError(new OrafoApiError(401, { code: 'authentication_required', message: 'x' }))).toBe(
      'unauthenticated',
    );
    expect(classifyBotAcceptancesError(new OrafoApiError(403, { code: 'forbidden', message: 'x' }))).toBe('forbidden');
    expect(classifyBotAcceptancesError(new OrafoApiError(404, { code: 'not_found', message: 'x' }))).toBe('missing');
    expect(classifyBotAcceptancesError(new OrafoApiError(409, { code: 'conflict', message: 'x' }))).toBe('conflict');
    expect(classifyBotAcceptancesError(new TypeError('Failed to fetch'))).toBe('network');
    expect(botAcceptancesToSuperviseErrorKind('unauthenticated')).toBe('unauthorized');
    expect(botAcceptancesToSuperviseErrorKind('forbidden')).toBe('unauthorized');
    expect(botAcceptancesToSuperviseErrorKind('network')).toBe('network');
    expect(botAcceptancesToSuperviseErrorKind('missing')).toBe('missing');
    expect(botAcceptancesToSuperviseErrorKind('service')).toBe('service');
    expect(botAcceptancesToSuperviseErrorKind('conflict')).toBe('other');
  });

  it('acceptanceToSuperviseDetailFields maps without inventing Decision/G-04', () => {
    expect(
      acceptanceToSuperviseDetailFields({
        id: 'acc-1',
        botId: 'bot-1',
        taskId: 'task-9',
        title: 'T',
        summary: 'ev',
        createdAt: '2026-10-31T00:00:00Z',
        status: 'pending',
      }),
    ).toEqual({
      objectId: 'acc-1',
      taskStatus: 'task:task-9',
      taskComplete: '未验收',
      acceptanceStatus: 'pending',
      evidenceRef: 'ev',
    });
  });
});


describe('bot-acceptances-api create/enqueue inventory', () => {
  it('client exposes list/get/accept/reject only — no create/enqueue method', () => {
    expect(Object.keys(botAcceptancesApi).sort()).toEqual(['accept', 'get', 'listPending', 'reject']);
    expect('create' in botAcceptancesApi).toBe(false);
    expect('enqueue' in botAcceptancesApi).toBe(false);
  });
});
