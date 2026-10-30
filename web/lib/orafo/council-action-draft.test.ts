import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CouncilActionDraftSession, useCouncilDraftStorage } from './council-action-draft';
import { activateSessionScope, clearSessionScope } from './session-scope';
import type { CacheScope } from './cache/scope';
import type { Session } from './types';
const id = (n: number) => `de000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
let realm: CacheScope, session: Session;
beforeEach(() => { session = { workspace: { id: id(1) }, user: { id: id(2) }, csrfToken: 'council-draft' } as Session; activateSessionScope(session); realm = { schemaVersion: 1, authorityId: id(3), dataEpoch: '1', accessEpoch: '1', workspaceId: id(1), actorId: id(2), serverTime: '2026-10-25T00:00:00Z' }; });
afterEach(clearSessionScope);
const store = () => new CouncilActionDraftSession(`${id(1)}:${id(2)}`, realm, () => realm);

describe('pure user action drafts across developer rechecks', () => {
 it('shares metadata notifications across two already-live sessions without granting draft ownership', () => {
  const a = store(), b = store(), listener = vi.fn(), stop = b.subscribe(listener);
  a.edit(id(51), id(52), 3, { verification: 'A已经保存的人工输入' });
  expect(listener).toHaveBeenCalledTimes(1);
  expect(b.getSnapshot()).toEqual(a.getSnapshot());
  expect(b.getSnapshot()[0]).not.toHaveProperty('verification');
  b.edit(id(51), id(52), 3, { verification: 'B尚未明确恢复的旧框输入' });
  b.clear(id(51), id(52));
  expect(a.read(id(51), id(52))?.verification).toBe('A已经保存的人工输入');
  stop(); a.clear(id(51), id(52)); expect(listener).toHaveBeenCalledTimes(1);
 });
 it('requires an explicit current read before another session edits, and protects its new input from old edit/cancel/ACK', () => {
  const a = store(), b = store();
  a.edit(id(61), id(62), 3, { verification: 'A原输入' });
  const old = a.getSnapshot()[0];
  // The UI calls read only after a fresh authorized original-report GET.
  b.read(id(61), id(62)); b.edit(id(61), id(62), 3, { verification: 'B明确恢复后继续输入' });
  const latest = b.getSnapshot()[0];
  a.edit(id(61), id(62), 3, { verification: 'A晚到旧框修改' });
  a.clear(id(61), id(62)); a.clear(id(61), id(62), old.version);
  a.clear(id(61), id(62), latest.version); // Merely seeing metadata is no ownership grant.
  expect(b.read(id(61), id(62))?.verification).toBe('B明确恢复后继续输入');
  b.clear(id(61), id(62)); expect(a.getSnapshot()).toEqual([]);
  expect(a.canEdit(id(61), id(62))).toBe(false);
  a.edit(id(61), id(62), 3, { verification: '旧回调不得复活已取消输入' });
  expect(b.getSnapshot()).toEqual([]);
  expect(a.begin(id(61), id(62))).toBe(true);
  expect(a.edit(id(61), id(62), 3, { verification: '明确重新打开后另写' })).toBe(true);
  a.clear(id(61), id(62));
 });
 it('keeps only explicit input fields and original baseline in document RAM, with metadata-only discovery', () => {
  const a = store(); a.edit(id(11), id(12), 3, { verification: '人工输入🙂' });
  const original = a.read(id(11), id(12))!;
  expect(Object.keys(original).sort()).toEqual(['actionId', 'baseRevision', 'reportId', 'verification', 'version']);
  expect(a.getSnapshot()[0]).not.toHaveProperty('verification'); expect(a.getSnapshot()[0]).not.toHaveProperty('status');
  const rechecked = store(); expect(rechecked.read(id(11), id(12))?.verification).toBe('人工输入🙂');
  rechecked.edit(id(11), id(12), 9, { status: 'in_progress' });
  expect(rechecked.read(id(11), id(12))).toMatchObject({ baseRevision: 3, status: 'in_progress', verification: '人工输入🙂' });
  rechecked.clear(id(11), id(12));
  rechecked.edit(id(13), id(14), 2, { status: 'deferred', title: '不可缓存的服务端正文' } as {status:'deferred'});
  expect(rechecked.read(id(13), id(14))).not.toHaveProperty('verification'); expect(rechecked.read(id(13), id(14))).not.toHaveProperty('title');
  rechecked.clear(id(13), id(14));
 });
 it.each(['authorityId', 'dataEpoch', 'accessEpoch'] as const)('does not read or write an old draft after %s changes', field => {
  const a = store(); a.edit(id(21), id(22), 3, { verification: '隔离原输入' });
  realm = { ...realm, [field]: field === 'authorityId' ? id(30) : '2' };
  expect(a.read(id(21), id(22))).toBeUndefined(); expect(a.getSnapshot()).toEqual([]);
  a.edit(id(21), id(22), 4, { verification: '晚到写入' });
  expect(store().read(id(21), id(22))).toBeUndefined();
 });
 it('does not let old A callbacks write B or delete a newer input on an older acknowledgement', () => {
  const a = store(); a.edit(id(41), id(42), 3, { verification: 'A原输入' });
  const oldVersion = a.read(id(41), id(42))!.version;
  a.edit(id(41), id(42), 3, { verification: 'A继续输入' }); a.clear(id(41), id(42), oldVersion);
  expect(a.read(id(41), id(42))!.verification).toBe('A继续输入');
  activateSessionScope({ ...session, user: { ...session.user, id: id(43) } });
  a.edit(id(41), id(42), 3, { verification: 'A晚到写入B' }); expect(a.read(id(41), id(42))).toBeUndefined();
 });
 describe('session storage persistence across a refresh', () => {
  const slots = new Map<string, string>();
  beforeEach(() => {
   slots.clear();
   useCouncilDraftStorage({ getItem: key => slots.get(key) ?? null, setItem: (key, value) => { slots.set(key, value); }, removeItem: key => { slots.delete(key); } });
  });
  afterEach(() => useCouncilDraftStorage(null));
  it('keeps the explicit edit after a fresh session is constructed, and clears it with the draft', () => {
   const a = store(); a.edit(id(71), id(72), 3, { verification: '刷新前写下的处理说明' });
   const refreshed = store();
   expect(refreshed.getSnapshot().some(item => item.reportId === id(71) && item.actionId === id(72))).toBe(true);
   expect(refreshed.read(id(71), id(72))?.verification).toBe('刷新前写下的处理说明');
   expect([...slots.keys()].some(key => key.startsWith('orafo:council-action-drafts:'))).toBe(true);
   refreshed.clear(id(71), id(72));
   expect(refreshed.read(id(71), id(72))).toBeUndefined();
   expect([...slots.values()].every(value => !value.includes(id(71)))).toBe(true);
  });
  it('ignores a corrupt slot and keeps later edits working', () => {
   const a = store(); a.edit(id(81), id(82), 3, { verification: '正常输入' });
   for (const key of [...slots.keys()]) slots.set(key, '[{"broken":true');
   const refreshed = store();
   expect(refreshed.getSnapshot().some(item => item.reportId === id(81))).toBe(true);
   expect(refreshed.read(id(81), id(82))?.verification).toBe('正常输入');
   refreshed.edit(id(81), id(82), 3, { verification: '损坏存储后的新输入' });
   expect(refreshed.read(id(81), id(82))?.verification).toBe('损坏存储后的新输入');
   refreshed.clear(id(81), id(82));
  });
 });
});
