import { describe, expect, it } from 'vitest';
import { OrafoApiError } from './http';
import { profileNameError, readUserProfile, saveUserProfile, ProfileSaveError, type UserProfile } from './user-profile';

const original: UserProfile = { userId: 'u1', loginName: '原登录名', displayName: '原显示名', revision: 4, updatedAt: null };
describe('independent user display profile', () => {
 it('checks Unicode character length and invisible controls', () => {
  expect(profileNameError('中'.repeat(40))).toBeNull();
  for (const value of ['', '  ', '中'.repeat(41), '名\n称', '名\u202e称']) expect(profileNameError(value)).not.toBeNull();
 });
 it('rejects cross-user readback', async () => {
  await expect(readUserProfile('other', { request: async () => original as never })).rejects.toThrow('身份');
 });
 it('sends only display name and CAS without editing login identity', async () => {
  let input: unknown;
  const result = await saveUserProfile(original, ' 新昵称 ', { request: async (_method, _path, body) => { input = body; return { ...original, displayName: '新昵称', revision: 5 } as never; } });
  expect(input).toEqual({ displayName: '新昵称', expectedRevision: 4 });
  expect(result.recovered).toBe(false);
 });
 it('recovers a lost response only from the exact next revision and desired value', async () => {
  const calls: string[] = [];
  const result = await saveUserProfile(original, '新昵称', { request: async method => { calls.push(method); if (method === 'PUT') throw new Error('network'); return { ...original, displayName: '新昵称', revision: 5 } as never; } });
  expect(result.recovered).toBe(true); expect(calls).toEqual(['PUT', 'GET']);
 });
 it('retains a conflict with newer different data instead of claiming success or retrying PUT', async () => {
  for (const latest of [{ ...original, displayName: '另一个名称', revision: 5 }, { ...original, displayName: '新昵称', revision: 6 }]) {
   const calls: string[] = [];
   const promise = saveUserProfile(original, '新昵称', { request: async method => { calls.push(method); if (method === 'PUT') throw new OrafoApiError(409, { code: 'revision_conflict', message: 'changed' }); return latest as never; } });
   await expect(promise).rejects.toBeInstanceOf(ProfileSaveError); expect(calls).toEqual(['PUT', 'GET']);
  }
 });
 it('does not claim a successful save on an old server', async () => {
  await expect(saveUserProfile(original, '新昵称', { request: async () => { throw new OrafoApiError(404, { code: 'not_found', message: 'missing' }); } })).rejects.toThrow('尚未接入');
 });
});
