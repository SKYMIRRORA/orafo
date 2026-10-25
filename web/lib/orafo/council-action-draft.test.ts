import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { CouncilActionDraftSession } from './council-action-draft';
import { activateSessionScope, clearSessionScope } from './session-scope';
import type { CacheScope } from './cache/scope';
import type { Session } from './types';
const id = (n: number) => `de000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
let realm: CacheScope, session: Session;
beforeEach(() => { session = { workspace: { id: id(1) }, user: { id: id(2) }, csrfToken: 'council-draft' } as Session; activateSessionScope(session); realm = { schemaVersion: 1, authorityId: id(3), dataEpoch: '1', accessEpoch: '1', workspaceId: id(1), actorId: id(2), serverTime: '2026-10-25T00:00:00Z' }; });
afterEach(clearSessionScope);
const store = () => new CouncilActionDraftSession(`${id(1)}:${id(2)}`, realm, () => realm);

describe('pure user action drafts across developer rechecks', () => {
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
});
