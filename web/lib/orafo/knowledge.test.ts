import { describe, expect, it } from 'vitest';
import { createHttp, OrafoApiError } from './http';
import { createKnowledgeClient, effectiveMemeStatus, filterKnowledgeMemes, isCertainKnowledgeRejection, knowledgeContentMatches, knowledgeMemeSelection, knowledgeMemeModelSelection, knowledgeSingleLineList, mergeKnowledgeCatalog, parseKnowledgeSingleLineList, safeKnowledgeSourceUrl, validateKnowledgeInput, type KnowledgeMeme, type MemeImport } from './knowledge';

const now = Date.parse('2026-10-18T12:00:00Z');
const meme: KnowledgeMeme = { id: 'meme-1', title: '职场误会', summary: '上司和新人都理解错了任务', status: 'verified', observedAt: '2026-10-17T10:00:00Z', expiresAt: '2026-10-25T10:00:00Z', revision: 2, tags: ['职场'], mechanism: '信息差', characters: ['新人'], uses: ['让误解推动行动'], pitfalls: ['避免重复台词'], sources: [{ title: '原始出处', url: 'https://example.com/source' }] };

describe('knowledge freshness and creative selection', () => {
 it('round trips multiple characters and tags through single-line input values without a newline that the browser would remove', () => {
  for (const values of [['认真的实习生', '忙碌的父亲'], ['验收夹具', '原创练习']]) {
   const input = knowledgeSingleLineList(values);
   expect(input).not.toContain('\n');
   expect(input).toBe(values.join('，'));
   expect(parseKnowledgeSingleLineList(input)).toEqual(values);
  }
  expect(parseKnowledgeSingleLineList(' 新人, 父亲， 同事\n朋友 ')).toEqual(['新人', '父亲', '同事', '朋友']);
 });
 it('merges the PATCH archive before a filtered list omits it and refuses stale response revival', () => {
  const original = mergeKnowledgeCatalog({}, [meme]);
  const archived: KnowledgeMeme = { ...meme, revision: 3, status: 'archived' };
  const afterPatch = mergeKnowledgeCatalog(original, [archived]);
  expect(afterPatch[meme.id]).toBe(archived);
  expect(knowledgeMemeSelection(afterPatch[meme.id], now)).toBeNull();
  expect(filterKnowledgeMemes([afterPatch[meme.id]], '', 'all', now)).toEqual([]);
  expect(mergeKnowledgeCatalog(afterPatch, [])).toBe(afterPatch);
  expect(mergeKnowledgeCatalog(afterPatch, [meme])).toBe(afterPatch);
  expect(mergeKnowledgeCatalog(afterPatch, [{ ...meme, revision: 3 }])).toBe(afterPatch);
  expect(afterPatch[meme.id].status).toBe('archived');
  expect(original[meme.id].status).toBe('verified');
 });
 it('allows a new reviewed revision while preserving a same-revision expiry projection', () => {
  const expired = { ...meme, status: 'expired' as const };
  const cache = mergeKnowledgeCatalog({}, [expired]);
  expect(mergeKnowledgeCatalog(cache, [meme])).toBe(cache);
  const reviewed = { ...meme, revision: 3 };
  expect(mergeKnowledgeCatalog(cache, [reviewed])[meme.id]).toBe(reviewed);
 });
 it('expires a verified record at its deadline, preserving archive and failing closed on a missing date', () => {
  expect(effectiveMemeStatus(meme, now)).toBe('verified');
  expect(effectiveMemeStatus({ ...meme, expiresAt: new Date(now).toISOString() }, now)).toBe('expired');
  expect(effectiveMemeStatus({ ...meme, expiresAt: 'bad' }, now)).toBe('expired');
  expect(effectiveMemeStatus({ status: 'archived', expiresAt: 'bad' }, now)).toBe('archived');
 });
 it('searches mechanism and character together and keeps archived records out of the default list', () => {
  const archived = { ...meme, id: 'archived', status: 'archived' as const };
  expect(filterKnowledgeMemes([meme, archived], '信息差 新人', 'all', now)).toEqual([meme]);
  expect(filterKnowledgeMemes([{ ...meme, expiresAt: '2020-01-01' }], '', 'verified', now)).toEqual([]);
  expect(filterKnowledgeMemes([meme, archived], '', 'archived', now)).toEqual([archived]);
  expect(filterKnowledgeMemes([meme], '重复台词', 'all', now)).toEqual([meme]);
 });
 it('blocks expired or archived material and carries pending verification into a real creative selection', () => {
  expect(knowledgeMemeSelection({ ...meme, expiresAt: '2020-01-01' }, now)).toBeNull();
  expect(knowledgeMemeSelection({ ...meme, status: 'archived' }, now)).toBeNull();
  const selected = knowledgeMemeSelection({ ...meme, status: 'candidate' }, now);
  expect(selected).toMatchObject({ id: meme.id, status: 'candidate', mechanism: '信息差', sourceUrls: ['https://example.com/source'], expiresAt: meme.expiresAt, observedAt: meme.observedAt, revision: meme.revision });
 });
 it('accepts normal source links and rejects executable or credential-bearing URLs', () => {
  expect(safeKnowledgeSourceUrl('https://example.com/story')).toBe('https://example.com/story');
  for (const value of ['javascript:alert(1)', 'data:text/html,a', 'https://user:secret@example.com/', '/relative']) expect(safeKnowledgeSourceUrl(value)).toBeUndefined();
 });
 it('keeps readable inspiration separate from verified, currently permitted model input', () => {
  const allowed: KnowledgeMeme = { ...meme, modelInputPermission: { status: 'allowed', revision: 1, validUntil: '2026-10-19T12:00:00Z' } };
  expect(knowledgeMemeModelSelection(allowed, now)).toEqual(knowledgeMemeSelection(allowed, now));
  for (const item of [meme, { ...allowed, status: 'candidate' as const }, { ...allowed, status: 'archived' as const }, { ...allowed, modelInputPermission: { ...allowed.modelInputPermission!, status: 'revoked' as const } }, { ...allowed, modelInputPermission: { ...allowed.modelInputPermission!, status: 'unknown' as const } }]) {
   expect(knowledgeMemeModelSelection(item, now)).toBeNull();
  }
  expect(knowledgeMemeSelection(meme, now)).not.toBeNull();
  expect(knowledgeMemeSelection({ ...meme, status: 'candidate' }, now)).not.toBeNull();
 });
 it('rechecks both knowledge and permission deadlines, including exact expiry and invalid or missing dates', () => {
  const permission = { status: 'allowed' as const, revision: 1, validUntil: new Date(now + 1).toISOString() };
  expect(knowledgeMemeModelSelection({ ...meme, modelInputPermission: permission }, now)).not.toBeNull();
  expect(knowledgeMemeModelSelection({ ...meme, modelInputPermission: permission }, now + 1)).toBeNull();
  for (const validUntil of [undefined, null, 'bad', new Date(now).toISOString()]) expect(knowledgeMemeModelSelection({ ...meme, modelInputPermission: { ...permission, validUntil } }, now)).toBeNull();
  expect(knowledgeMemeModelSelection({ ...meme, expiresAt: new Date(now).toISOString(), modelInputPermission: permission }, now)).toBeNull();
 });
 it('sends an authenticated refresh exactly once after an ambiguous network error', async () => {
  const sent: { url: string; init: RequestInit }[] = [];
  const client = createKnowledgeClient(createHttp({ fetchImpl: async (input, init) => { sent.push({ url: String(input), init: init! }); throw Error('connection lost'); }, retryDelayMs: 0 }));
  await expect(client.refresh()).rejects.toThrow();
  expect(sent).toHaveLength(1);
  expect(sent[0].url).toBe('/api/v1/knowledge/memes/refresh');
  expect(sent[0].init).toMatchObject({ method: 'POST', credentials: 'same-origin', body: '{}' });
 });
 it('passes the optimistic revision when reviewing a record', async () => {
  let request: RequestInit | undefined;
  const client = createKnowledgeClient(createHttp({ fetchImpl: async (_input, init) => { request = init; return new Response(JSON.stringify(meme), { headers: { 'Content-Type': 'application/json' } }); } }));
  await client.review(meme, 'verified');
  expect(JSON.parse(String(request?.body))).toEqual({ expectedRevision: 2, status: 'verified' });
 });
 it('sends search and archive filters to the server, and reads selected IDs individually', async () => {
  const urls: string[] = [];
  const client = createKnowledgeClient(createHttp({ fetchImpl: async input => { urls.push(String(input)); return new Response('{}', { headers: { 'Content-Type': 'application/json' } }); } }));
  await client.list({ q: '信息差 新人', status: 'archived' });
  await client.get('selected-id');
  const url = new URL(urls[0], 'https://example.com');
  expect(url.searchParams.get('q')).toBe('信息差 新人');
  expect(url.searchParams.get('status')).toBe('archived');
  expect(urls[1]).toBe('/api/v1/knowledge/memes/selected-id');
 });
 it('rejects invalid import bounds before a request and accepts valid seven-day material', () => {
  const input: MemeImport = { ...meme, expiresAt: '2026-10-24T10:00:00Z' };
  expect(validateKnowledgeInput(input, now)).toBeNull();
  expect(validateKnowledgeInput({ ...input, mechanism: '字'.repeat(1001) }, now)).toContain('1000');
  expect(validateKnowledgeInput({ ...input, uses: ['字'.repeat(501)] }, now)).toContain('500');
  expect(validateKnowledgeInput({ ...input, uses: Array(17).fill('一项') }, now)).toContain('16');
  expect(validateKnowledgeInput({ ...input, observedAt: new Date(now + 301_000).toISOString() }, now)).toContain('5 分钟');
  expect(validateKnowledgeInput({ ...input, expiresAt: '2026-10-25T10:00:00Z' }, now)).toContain('7 天');
  expect(validateKnowledgeInput({ ...input, expiresAt: '2026-10-25T10:00:00Z' }, now, '2026-10-18T10:00:00Z')).toBeNull();
 });
 it('reconciles an uncertain save only when all content and the desired status match', () => {
  const input: MemeImport = { ...meme };
  expect(knowledgeContentMatches({ ...meme, revision: 3, sources: [{ ...meme.sources[0], checkedAt: '2026-10-18T12:01:00Z' }] }, input, 'verified')).toBe(true);
  expect(knowledgeContentMatches({ ...meme, status: 'candidate' }, input, 'verified')).toBe(false);
  expect(knowledgeContentMatches({ ...meme, uses: ['别人改过的内容'] }, input, 'verified')).toBe(false);
  expect(knowledgeContentMatches({ ...meme, observedAt: new Date(meme.observedAt).toISOString() }, input, 'verified')).toBe(true);
 });
 it('allows correcting definite validation refusals and preserves ambiguous timeout or server outcomes', () => {
  const error = (status: number) => new OrafoApiError(status, { code: 'test', message: 'failure' });
  for (const status of [400, 403, 409, 422]) expect(isCertainKnowledgeRejection(error(status))).toBe(true);
  for (const status of [0, 408, 500, 502, 504]) expect(isCertainKnowledgeRejection(error(status))).toBe(false);
 });
});
