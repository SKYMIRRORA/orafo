import { api, OrafoApiError } from './http';

export type ContactMethod = 'email' | 'phone';
export type PublicLoginMethods = { password: true; email: boolean; phone: boolean };
export type LoginMethodSettings = {
  revision: number; emailEnabled: boolean; phoneEnabled: boolean; updatedAt: string;
  emailReady: boolean; phoneReady: boolean; emailReason?: string; phoneReason?: string;
};
export type LoginContact = { method: ContactMethod; address: string; verifiedAt: string };
export type ContactCodeReceipt = { challengeId: string; expiresAt: string; retryAfter: number };

export const contactMethodLabels: Record<ContactMethod, string> = { email: '邮箱', phone: '手机号' };

export function contactAddressProblem(method: ContactMethod, address: string): string {
  const value = address.trim();
  if (method === 'email') return /^[^\s<>@]+@[^\s<>@]+\.[^\s<>@]+$/.test(value) && value.length <= 254 ? '' : '请填写完整邮箱地址';
  return /^(?:1[3-9]\d{9}|\+[1-9]\d{7,14})$/.test(value) ? '' : '请填写十一位中国大陆手机号，或含国家区号的号码';
}

export function contactCodeProblem(code: string): string {
  return /^\d{6}$/.test(code) ? '' : '请填写六位数字验证码';
}

export function remainingCodeSeconds(deadline: number, now = Date.now()): number {
  return Math.max(0, Math.ceil((deadline - now) / 1000));
}

function checkedReceipt(value: ContactCodeReceipt): ContactCodeReceipt {
  if (!value || typeof value.challengeId !== 'string' || !value.challengeId || !Number.isFinite(Date.parse(value.expiresAt)) || !Number.isSafeInteger(value.retryAfter) || value.retryAfter < 1 || value.retryAfter > 3600) {
    throw new OrafoApiError(502, { code: 'bad_response', message: '验证码请求结果无法确认，请稍后重新获取。' });
  }
  return value;
}

export const getPublicLoginMethods = () => api.request<PublicLoginMethods>('GET', '/auth/methods');
export const getLoginMethodSettings = () => api.request<LoginMethodSettings>('GET', '/auth/login-settings');
export const saveLoginMethodSettings = (settings: Pick<LoginMethodSettings, 'revision' | 'emailEnabled' | 'phoneEnabled'>) => api.request<LoginMethodSettings>('PUT', '/auth/login-settings', { expectedRevision: settings.revision, emailEnabled: settings.emailEnabled, phoneEnabled: settings.phoneEnabled });
export const getLoginContacts = () => api.request<{ items: LoginContact[] }>('GET', '/auth/contacts');
export const requestLoginCode = async (method: ContactMethod, address: string) => checkedReceipt(await api.request<ContactCodeReceipt>('POST', '/auth/code/request', { method, address: address.trim() }));
export const requestContactBindingCode = async (method: ContactMethod, address: string, password: string) => checkedReceipt(await api.request<ContactCodeReceipt>('POST', '/auth/contacts/code', { method, address: address.trim(), password }));
export const bindLoginContact = (challengeId: string, code: string) => api.request<LoginContact>('POST', '/auth/contacts', { challengeId, code });
export const removeLoginContact = (method: ContactMethod, password: string) => api.request<{ removed: true }>('POST', `/auth/contacts/${method}/remove`, { password });
