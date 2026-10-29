import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from './http';
import { appendMessagePage, messagePagePath, messagePageScope, platformMessages, readInboxMessage, readMessagePage } from './messages';

const row = { id: '11111111-1111-4111-8111-111111111111', kind: 'notice', title: 'Original', summary: 'Summary', body: 'Body', subject: 'studio', action: 'none', pinned: true, publishedAt: '2026-10-28T00:00:00Z', read: false, revision: 1 };
const scope = messagePageScope();
afterEach(() => vi.restoreAllMocks());
describe('message pagination protocol', () => {
 it('keeps legacy no-parameter paths and encodes exact server-side filters', () => {
  expect(messagePagePath('inbox')).toBe('/messages');
  expect(messagePagePath('manage')).toBe('/messages/manage');
  expect(messagePagePath('inbox', { q: ' %_中文 ', kind: 'notice', read: 'unread', limit: 20, cursor: 'abc_123' })).toBe('/messages?q=%25_%E4%B8%AD%E6%96%87&kind=notice&read=unread&limit=20&cursor=abc_123');
  expect(messagePagePath('manage', { status: 'draft' })).toBe('/messages/manage?status=draft');
 });
 it('rejects oversized or invalid queries before HTTP', () => {
  for (const query of [{ limit: 0 }, { limit: 101 }, { limit: 1.5 }, { q: 'a\0b' }, { q: '字'.repeat(201) }, { cursor: 'a='.repeat(4) }, { cursor: 'a'.repeat(1025) }]) expect(() => messagePagePath('inbox', query)).toThrow();
  expect(() => messagePagePath('inbox', { status: 'draft' })).toThrow();
 });
 it('accepts only unfiltered legacy results without claiming search or continuation', () => {
  const legacy = { items: [row], truncated: true };
  expect(readMessagePage(legacy, {}, readInboxMessage)).toMatchObject({ items: [expect.objectContaining({ id: row.id })], scopeVerified: false, nextCursor: '' });
  for (const query of [{ q: 'Body' }, { kind: 'notice' as const }, { read: 'unread' as const }, { limit: 20 }, { cursor: 'abc' }]) expect(() => readMessagePage(legacy, query, readInboxMessage)).toThrow('服务');
 });
 it('requires the echoed full scope and a bounded progressing cursor contract', () => {
  const reply = { items: [row], truncated: true, nextCursor: 'abc_123', pageScope: scope };
  expect(readMessagePage(reply, {}, readInboxMessage)).toMatchObject({ scopeVerified: true, nextCursor: 'abc_123' });
  for (const patch of [{ pageScope: { ...scope, q: 'different' } }, { pageScope: { ...scope, unknown: 1 } }, { nextCursor: '' }, { nextCursor: '??' }, { nextCursor: 'x'.repeat(1025) }, { truncated: false }]) expect(() => readMessagePage({ ...reply, ...patch }, {}, readInboxMessage)).toThrow();
 });
 it('rejects partial, duplicate or oversized pages rather than silently dropping rows', () => {
  for (const items of [[row, { ...row, body: '' }], [row, row], Array.from({ length: 101 }, () => row)]) expect(() => readMessagePage({ items, truncated: false, pageScope: scope }, {}, readInboxMessage)).toThrow();
 });
 it('appends without replacing an existing selected row or its read receipt', () => {
  const existing = [{ id: row.id, read: true, revision: 2 }];
  const next = { id: '22222222-2222-4222-8222-222222222222', read: false, revision: 1 };
  const appended = appendMessagePage(existing, [{ ...existing[0], read: false, revision: 1 }, next, next]);
  expect(appended).toEqual([existing[0], next]); expect(appended[0]).toBe(existing[0]);
 });
 it('passes a current-scope guard through the real HTTP interface and checks late replies', async () => {
  let active = true;
  const guard = () => { if (!active) throw new Error('retired'); };
  const request = vi.spyOn(api, 'request').mockImplementation(async () => { active = false; return { items: [row], unread: 1, truncated: false, pageScope: scope }; });
  await expect(platformMessages.inbox({}, guard)).rejects.toThrow('retired');
  expect(request).toHaveBeenCalledWith('GET', '/messages', undefined, undefined, { assertCurrent: guard });
  request.mockClear(); await expect(platformMessages.inbox({}, guard)).rejects.toThrow('retired'); expect(request).not.toHaveBeenCalled();
 });
 it('keeps explicit read identities and the authorization guard untouched', async () => {
  const ids = [row.id], guard = vi.fn();
  const request = vi.spyOn(api, 'request').mockResolvedValue({ unread: 0 });
  await platformMessages.read(ids, guard);
  expect(request).toHaveBeenCalledWith('POST', '/messages/read', { ids }, undefined, { assertCurrent: guard });
 });
});
