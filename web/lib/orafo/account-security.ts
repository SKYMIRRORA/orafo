import { z } from 'zod';
import { api } from './http';

const pendingSchema = z.object({ requestId: z.string().uuid(), kind: z.enum(['password', 'revoke_sessions']) }).strict();
const receiptSchema = pendingSchema.extend({ revokedSessions: z.number().int().nonnegative() });
const sessionsSchema = z.object({
  sessions: z.array(z.object({ id: z.string().uuid(), workspaceId: z.string().uuid(), createdAt: z.string().datetime({ offset: true }), expiresAt: z.string().datetime({ offset: true }), current: z.boolean() }).strict()).max(100),
  truncated: z.boolean(),
}).strict();
export type PendingAccountSecurity = z.infer<typeof pendingSchema>;
export type AccountSecurityReceipt = z.infer<typeof receiptSchema>;
export type AccountSessions = z.infer<typeof sessionsSchema>;
export function parsePendingAccountSecurity(value: unknown): PendingAccountSecurity | null {
  const result = pendingSchema.safeParse(value); return result.success ? result.data : null;
}
export function parseAccountSecurityReceipt(value: unknown, original: PendingAccountSecurity): AccountSecurityReceipt {
  const result = receiptSchema.parse(value);
  if (result.requestId !== original.requestId || result.kind !== original.kind) throw new Error('服务回执与原操作编号不一致，请保留原编号查询。');
  return result;
}
export async function readAccountSessions(): Promise<AccountSessions> {
  return sessionsSchema.parse(await api.request<unknown>('GET', '/auth/security/sessions'));
}
export async function readAccountSecurityReceipt(original: PendingAccountSecurity): Promise<AccountSecurityReceipt> {
  return parseAccountSecurityReceipt(await api.request<unknown>('GET', `/auth/security/commands/${encodeURIComponent(original.requestId)}`), original);
}
export async function writeAccountSecurity(original: PendingAccountSecurity, fields: { currentPassword: string; newPassword: string } | { targetSessionId?: string }): Promise<AccountSecurityReceipt> {
  return parseAccountSecurityReceipt(await api.request<unknown>('POST', original.kind === 'password' ? '/auth/security/password' : '/auth/security/revoke-sessions', { requestId: original.requestId, ...fields }), original);
}
