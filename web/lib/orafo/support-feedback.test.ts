import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { filterSupportFeedback, SupportFeedbackJournal, emptySupportDraft, normalizeSupportInput, parseSupportDraft, type SupportDraft, type SupportFeedback, type SupportInput } from './support-feedback';
import { operationSlotFake } from './browser-operation-slots.test-support';
import { BrowserOperationSlotUnavailable } from './browser-operation-slots';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { createHttp, OrafoApiError } from './http';
import type { Session } from './types';

const session: Session = { role: 'viewer', user: { id: '11111111-1111-4111-8111-111111111111', name: '本人', role: 'viewer' }, workspace: { id: '22222222-2222-4222-8222-222222222222', name: '当前工作室', role: 'viewer' }, csrfToken: 'fixture' };
const id = '33333333-3333-4333-8333-333333333333';
const draft: SupportDraft = { ...emptySupportDraft, title: '  无法打开  ', body: '第一行\r\n第二行', contact: '  自愿联系方式  ' };
const stored = (input: SupportInput) => ({ ...input, id: '44444444-4444-4444-8444-444444444444', userId: session.user.id, status: 'received', createdAt: '2026-10-28T07:01:02.345+08:00' });
function fixture(impl?: (method: string, path: string, body: unknown) => unknown) {
  const fake = operationSlotFake(); let live = true;
  const request = vi.fn(async (method: string, path: string, body?: unknown) => impl ? impl(method, path, body) : { item: stored(body as SupportInput) });
  const lock = async <T,>(_key: string, current: () => void, action: () => Promise<T>) => { current(); return action(); };
  const journal = new SupportFeedbackJournal(session, () => live, { slots: fake.slots, http: { request: request as never }, lock });
  return { ...fake, journal, request, retire: () => { live = false; } };
}
beforeEach(() => activateSessionScope(session));
afterEach(() => clearSessionScope());

describe('typed original support feedback', () => {
  it('matches Go trimming/scalar limits while preserving editable CRLF input', () => {
    const input = normalizeSupportInput({ ...draft, requestId: id.toUpperCase() });
    expect(input).toEqual({ ...draft, title: '无法打开', contact: '自愿联系方式', requestId: id });
    expect(draft.title).toBe('  无法打开  '); expect(parseSupportDraft(draft)?.body).toBe('第一行\r\n第二行');
    expect(normalizeSupportInput({ ...draft, title: '\ufeff标题\ufeff', requestId: id }).title).toBe('\ufeff标题\ufeff');
    expect(normalizeSupportInput({ ...draft, title: '😀'.repeat(120), requestId: id }).title.length).toBe(240);
    for (const change of [{ title: '😀'.repeat(121) }, { body: '字'.repeat(6001) }, { contact: '字'.repeat(201) }, { projectId: 'bad' }, { body: '\ud800' }, { body: 'x\0' }, { category: '__proto__' }]) expect(() => normalizeSupportInput({ ...draft, ...change, requestId: id } as SupportInput)).toThrow();
  });
  it('commits frozen identity/body before the sole POST and clears only its matching receipt', async () => {
    const f = fixture((_method, _path, body) => { expect(f.values.size).toBe(1); const entry = JSON.parse([...f.values.values()][0]); expect(entry.input).toEqual(body); expect(entry.actorId).toBe(session.user.id); return { item: stored(body as SupportInput) }; });
    const result = await f.journal.submit(draft);
    expect(result.retained).toBe(false); expect(f.request).toHaveBeenCalledTimes(1); expect(f.request.mock.calls[0][0]).toBe('POST'); expect(f.values.size).toBe(0);
  });
  it('retains lost ACK body/ID, blocks changed submissions, and recovers with GET only', async () => {
    let original: SupportInput | undefined;
    const f = fixture((method, _path, body) => { if (method === 'POST') { original = body as SupportInput; throw new OrafoApiError(0, { code: 'network', message: '失响' }); } return { item: stored(original!) }; });
    await expect(f.journal.submit(draft)).rejects.toThrow('失响');
    const pending = await f.journal.read(); expect(pending?.input).toEqual(original);
    await expect(f.journal.submit({ ...draft, body: '较新输入' })).rejects.toThrow('上一次反馈');
    expect(f.request).toHaveBeenCalledTimes(1);
    const recovered = await f.journal.recover(); expect(recovered.item.requestId).toBe(original?.requestId); expect(f.values.size).toBe(0);
    expect(f.request.mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });
  it('keeps an unreadable or mismatched successful response pending', async () => {
    const f = fixture((_method, _path, body) => ({ item: { ...stored(body as SupportInput), body: '另一份正文' } }));
    await expect(f.journal.submit(draft)).rejects.toThrow('不一致'); expect(await f.journal.read()).not.toBeNull();
  });
  it('keeps 404/409 recovery pending without a second POST', async () => {
    const f = fixture((method) => { throw new OrafoApiError(method === 'POST' ? 409 : 404, { code: method === 'POST' ? 'conflict' : 'not_found', message: '保留原编号' }); });
    await expect(f.journal.submit(draft)).rejects.toThrow();
    await expect(f.journal.recover()).rejects.toThrow(); expect(await f.journal.read()).not.toBeNull();
    expect(f.request.mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });
  it.each([400, 401, 403, 404])('retains draft and clears only an explicit %s submission refusal', async status => {
    const f = fixture(() => { throw new OrafoApiError(status, { code: 'forbidden', message: '拒绝' }); });
    await expect(f.journal.submit(draft)).rejects.toThrow('拒绝'); expect(await f.journal.read()).toBeNull(); expect(f.request).toHaveBeenCalledTimes(1); expect(draft.body).toBe('第一行\r\n第二行');
  });
  it('does not POST when IDB or cross-window lock is unavailable', async () => {
    const fake = operationSlotFake(), request = vi.fn();
    const absent = async () => { throw new BrowserOperationSlotUnavailable(); };
    const lock = async <T,>(_name: string, _current: () => void, action: () => Promise<T>) => action();
    const noStore = new SupportFeedbackJournal(session, () => true, { slots: { ...fake.slots, compareAndSet: absent }, http: { request }, lock });
    await expect(noStore.submit(draft)).rejects.toThrow(); expect(request).not.toHaveBeenCalled();
    const noLock = new SupportFeedbackJournal(session, () => true, { slots: fake.slots, http: { request }, lock: absent });
    await expect(noLock.submit(draft)).rejects.toThrow(); expect(request).not.toHaveBeenCalled();
  });
  it('stops before POST when its window retires during persistence', async () => {
    const f = fixture(), commit = f.slots.compareAndSet;
    f.slots.compareAndSet = async (...args) => { const saved = await commit(...args); f.retire(); return saved; };
    await expect(f.journal.submit(draft)).rejects.toThrow('窗口已变化'); expect(f.request).not.toHaveBeenCalled(); expect(f.values.size).toBe(1);
  });
  it('rejects late ACK after A→B→A and leaves the original marker intact', async () => {
    let release!: (value: unknown) => void, original!: SupportInput;
    const f = fixture((_method, _path, body) => { original = body as SupportInput; return new Promise(resolve => { release = resolve; }); });
    const waiting = f.journal.submit(draft); await vi.waitFor(() => expect(release).toBeTypeOf('function'));
    activateSessionScope({ ...session, user: { ...session.user, id: id } }); activateSessionScope(session);
    release({ item: stored(original) }); await expect(waiting).rejects.toThrow('窗口已变化'); expect(f.values.size).toBe(1); expect(f.request).toHaveBeenCalledTimes(1);
  });
  it('retiring a feedback window during authentication recovery cannot dispatch another POST', async () => {
    const fake = operationSlotFake(); let live = true, resume!: (value: boolean) => void, recovering!: () => void;
    const started = new Promise<void>(resolve => { recovering = resolve; }), recovery = new Promise<boolean>(resolve => { resume = resolve; });
    const fetcher = vi.fn(async (_path: RequestInfo | URL, init?: RequestInit) => new Response(JSON.stringify(fetcher.mock.calls.length === 1 ? { code: 'unauthorized', message: '本次发送在业务受理前被拒绝' } : { item: stored(JSON.parse(String(init?.body))) }), { status: fetcher.mock.calls.length === 1 ? 401 : 201, headers: { 'Content-Type': 'application/json' } }));
    const http = createHttp({ guardSessionScope: true, fetchImpl: fetcher, recoverUnauthorized: () => { recovering(); return recovery; } }); http.setCsrf(session.csrfToken);
    const lock = async <T,>(_name: string, current: () => void, action: () => Promise<T>) => { current(); return action(); };
    const journal = new SupportFeedbackJournal(session, () => live, { slots: fake.slots, http, lock });
    const outcome = journal.submit(draft).catch(cause => cause); await started; live = false; resume(true); await outcome;
    expect(fetcher).toHaveBeenCalledTimes(1); expect(fake.values.size).toBe(1);
  });
  it('manual original-ID lookup stays read-only even when local persistence is unavailable', async () => {
    const request = vi.fn(async () => ({ item: stored(normalizeSupportInput({ ...draft, requestId: id })) }));
    const journal = new SupportFeedbackJournal(session, () => true, { slots: { read: async () => { throw new BrowserOperationSlotUnavailable(); }, compareAndSet: vi.fn() }, http: { request: request as never } });
    expect((await journal.recover(id)).retained).toBe(true); expect(request.mock.calls[0]).toEqual(['GET', `/support/feedback/requests/${id}`, undefined, undefined, { assertCurrent: expect.any(Function) }]);
  });
  it('rejects foreign-author or repeated list rows and accepts only received status', async () => {
    const item = stored(normalizeSupportInput({ ...draft, requestId: id }));
    const f = fixture(() => ({ items: [item], truncated: true })); expect((await f.journal.list()).truncated).toBe(true);
    for (const items of [[{ ...item, userId: id }], [item, item], [{ ...item, status: 'resolved' }]]) { const bad = fixture(() => ({ items, truncated: false })); await expect(bad.journal.list()).rejects.toThrow(); }
  });
  it('echoes the opaque cursor for older pages and validates nextCursor', async () => {
    const item = stored(normalizeSupportInput({ ...draft, requestId: id }));
    const f = fixture((_method, path) => {
      expect(String(path).startsWith('/support/feedback')).toBe(true);
      return { items: [item], truncated: String(path).includes('before='), nextCursor: 'next-page-token' };
    });
    const first = await f.journal.list();
    expect(first.truncated).toBe(false); expect(first.nextCursor).toBe('next-page-token');
    const second = await f.journal.list(first.nextCursor);
    expect(second.truncated).toBe(true);
    expect(f.request.mock.calls[1][1]).toBe(`/support/feedback?before=${encodeURIComponent('next-page-token')}`);
    // A legacy server without nextCursor stays readable as an empty continuation.
    const legacy = fixture(() => ({ items: [item], truncated: false }));
    expect((await legacy.journal.list()).nextCursor).toBe('');
    const bad = fixture(() => ({ items: [item], truncated: false, nextCursor: 'x'.repeat(300) }));
    await expect(bad.journal.list()).rejects.toThrow();
  });
  it('filters loaded rows by title, receipt id, request id and category', () => {
    const rows: SupportFeedback[] = [
      { ...stored(normalizeSupportInput({ ...draft, requestId: id })), id: '44444444-4444-4444-8444-444444444444', title: '画布打不开', category: 'bug' } as SupportFeedback,
      { ...stored(normalizeSupportInput({ ...draft, requestId: '55555555-5555-4555-8555-555555555555' })), id: '66666666-6666-4666-8666-666666666666', title: '积分疑问', category: 'billing' } as SupportFeedback,
    ];
    expect(filterSupportFeedback(rows, '')).toHaveLength(2);
    expect(filterSupportFeedback(rows, '画布')).toEqual([rows[0]]);
    expect(filterSupportFeedback(rows, '44444444')).toEqual([rows[0]]);
    expect(filterSupportFeedback(rows, '5555')).toEqual([rows[1]]);
    expect(filterSupportFeedback(rows, 'billing')).toEqual([rows[1]]);
    expect(filterSupportFeedback(rows, '不存在')).toEqual([]);
  });
  it('accepts real optional contact configuration and refuses unsafe mailto fields', async () => {
    expect(await fixture(() => ({ email: '', businessEmail: '' })).journal.contacts()).toEqual({ email: '', businessEmail: '' });
    expect(await fixture(() => ({ email: 'support@example.com', businessEmail: '' })).journal.contacts()).toEqual({ email: 'support@example.com', businessEmail: '' });
    for (const email of ['Display <x@example.com>', 'x@example.com?body=secret', 'x\r\ny@example.com', null]) await expect(fixture(() => ({ email, businessEmail: '' })).journal.contacts()).rejects.toThrow();
  });
});
