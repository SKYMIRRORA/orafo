import { useEffect, useRef, useState } from 'react';
import { api, OrafoApiError, type Http } from './http';

export type UserProfile = { userId: string; loginName: string; displayName: string; revision: number; updatedAt: string | null };
type Transport = Pick<Http, 'request'>;
const eventName = 'orafo:user-profile-updated';

export function profileNameError(name: string): string | null {
 const value = name.trim();
 if (Array.from(value).length < 1 || Array.from(value).length > 40) return '显示名称需要1至40个字符';
 if (/[\p{Cc}\p{Cf}]/u.test(value)) return '显示名称不能包含换行或不可见控制字符';
 return null;
}
function checkedProfile(value: UserProfile, userId: string): UserProfile {
 if (!value || value.userId !== userId || typeof value.loginName !== 'string' || typeof value.displayName !== 'string' || !Number.isSafeInteger(value.revision) || value.revision < 0 || !(value.updatedAt === null || typeof value.updatedAt === 'string')) throw new Error('返回的个人资料身份或版本无法核对，请重新读取');
 return value;
}
export async function readUserProfile(userId: string, transport: Transport = api) {
 return checkedProfile(await transport.request<UserProfile>('GET', '/auth/profile'), userId);
}
export class ProfileSaveError extends Error {
 constructor(message: string, readonly latest: UserProfile | null) { super(message); this.name = 'ProfileSaveError'; }
}
export async function saveUserProfile(current: UserProfile, displayName: string, transport: Transport = api) {
 const invalid = profileNameError(displayName);
 if (invalid) throw new ProfileSaveError(invalid, null);
 const normalized = displayName.trim();
 try {
  const saved = checkedProfile(await transport.request<UserProfile>('PUT', '/auth/profile', { displayName: normalized, expectedRevision: current.revision }), current.userId);
  if (saved.revision !== current.revision + 1 || saved.displayName !== normalized || saved.loginName !== current.loginName) throw new Error('保存回执与这次修改不一致');
  return { profile: saved, recovered: false };
 } catch (error) {
  const latest = await readUserProfile(current.userId, transport).catch(() => null);
  if (latest && latest.revision === current.revision + 1 && latest.displayName === normalized && latest.loginName === current.loginName) return { profile: latest, recovered: true };
  if (error instanceof OrafoApiError && error.status === 404) throw new ProfileSaveError('当前服务尚未接入显示名称编辑，输入已保留。', latest);
  if (latest && latest.revision !== current.revision) throw new ProfileSaveError('显示名称已在其他页面更新。已保留你的输入，请核对最新名称后再保存。', latest);
  throw new ProfileSaveError('保存结果暂未确认，输入已保留。请重新读取原资料后再决定。', latest);
 }
}
export function announceUserProfile(profile: UserProfile) {
 window.dispatchEvent(new CustomEvent(eventName, { detail: profile }));
}
export function useUserProfile(userId: string) {
 const [profile, setProfile] = useState<UserProfile | null>(null);
 const [error, setError] = useState('');
 const [version, setVersion] = useState(0);
 const epoch = useRef(0);
 useEffect(() => {
  const turn = ++epoch.current;
  setError('');
  void readUserProfile(userId).then(value => { if (turn === epoch.current) setProfile(value); }).catch(reason => {
   if (turn === epoch.current) { setProfile(null); setError(reason instanceof OrafoApiError && reason.status === 404 ? '当前服务尚未接入显示名称编辑。' : '个人资料暂时无法读取，请重试。'); }
  });
  return () => { epoch.current++; };
 }, [userId, version]);
 useEffect(() => {
  const updated = (event: Event) => {
   try { const value = checkedProfile((event as CustomEvent<UserProfile>).detail, userId); epoch.current++; setProfile(value); setError(''); } catch { /* Another account's update does not change this identity. */ }
  };
  window.addEventListener(eventName, updated);
  return () => window.removeEventListener(eventName, updated);
 }, [userId]);
 return { profile: profile?.userId === userId ? profile : null, error, refresh: () => setVersion(value => value + 1) };
}
