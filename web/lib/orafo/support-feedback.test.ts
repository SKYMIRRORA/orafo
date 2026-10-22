import { describe, expect, it, vi } from 'vitest';
import { createSupportFeedbackClient, readSupportFeedback, validateSupportFeedback, type SupportFeedback, type SupportFeedbackInput } from './support-feedback';
import { createHttp, OrafoApiError } from './http';

const id = '11111111-1111-4111-8111-111111111111';
const input: SupportFeedbackInput = { requestId: id, category: 'bug', title: '画布打不开', body: '进入项目后一直显示加载' };
const item: SupportFeedback = { ...input, id: '22222222-2222-4222-8222-222222222222', userId: '33333333-3333-4333-8333-333333333333', status: 'received', createdAt: '2026-10-21T23:00:00Z' };

describe('support feedback contracts', () => {
 it('validates content and keeps received distinct from resolved', () => {
  expect(validateSupportFeedback(input)).toBe('');
  expect(validateSupportFeedback({ ...input, title: ' ' })).toContain('标题');
  expect(validateSupportFeedback({ ...input, body: '字'.repeat(6001) })).toContain('6000');
  expect(validateSupportFeedback({ ...input, contact: '字'.repeat(201) })).toContain('200');
  expect(validateSupportFeedback({ ...input, body: '\u0000' })).toContain('无效');
  expect(readSupportFeedback(item)).toEqual(item);
  expect(readSupportFeedback({ ...item, status: 'resolved' })).toBeNull();
  expect(readSupportFeedback({ ...item, createdAt: 'bad' })).toBeNull();
 });

 it('submits once, unwraps the actual receipt and recovers through a GET', async () => {
  const fetchImpl = vi.fn<typeof fetch>().mockResolvedValue(new Response(JSON.stringify({ item }), { status: 201, headers: { 'Content-Type': 'application/json' } }));
  const client = createSupportFeedbackClient(createHttp({ fetchImpl }));
  expect(await client.submit(input)).toEqual(item);
  expect(fetchImpl.mock.calls).toHaveLength(1);
  expect(fetchImpl.mock.calls[0][1]?.method).toBe('POST');
  expect(JSON.parse(fetchImpl.mock.calls[0][1]?.body as string).requestId).toBe(id);
  fetchImpl.mockResolvedValue(new Response(JSON.stringify({ item }), { status: 200, headers: { 'Content-Type': 'application/json' } }));
  expect(await client.recover(id)).toEqual(item);
  expect(fetchImpl.mock.calls[1][0]).toBe(`/api/v1/support/feedback/requests/${id}`);
  expect(fetchImpl.mock.calls[1][1]?.method).toBe('GET');
 });

 it('does not replay a write after a lost response or accept a foreign receipt', async () => {
  const fetchImpl = vi.fn<typeof fetch>().mockRejectedValue(new TypeError('connection lost'));
  const client = createSupportFeedbackClient(createHttp({ fetchImpl }));
  await expect(client.submit(input)).rejects.toMatchObject({ status: 0 });
  expect(fetchImpl).toHaveBeenCalledTimes(1);
  fetchImpl.mockResolvedValue(new Response(JSON.stringify({ item: { ...item, requestId: item.id } }), { status: 201, headers: { 'Content-Type': 'application/json' } }));
  await expect(client.submit(input)).rejects.toMatchObject({ code: 'bad_response' });
  fetchImpl.mockResolvedValue(new Response(JSON.stringify({ item: { ...item, body: 'different content' } }), { status: 201, headers: { 'Content-Type': 'application/json' } }));
  await expect(client.submit(input)).rejects.toMatchObject({ code: 'bad_response' });
 });

 it('keeps truncation and rejects malformed list or contact responses', async () => {
  const request = vi.fn().mockResolvedValue({ items: [item], truncated: true });
  const client = createSupportFeedbackClient({ request });
  expect(await client.list()).toEqual({ items: [item], truncated: true });
  request.mockResolvedValue({ items: [{ ...item, status: 'done' }], truncated: false });
  await expect(client.list()).rejects.toBeInstanceOf(OrafoApiError);
  request.mockResolvedValue({ email: '', businessEmail: '' });
  expect(await client.contact()).toEqual({ email: '', businessEmail: '' });
 });
});
