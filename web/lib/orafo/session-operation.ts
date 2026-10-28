import { api, OrafoApiError, type Http } from './http';
import { getSessionScope } from './session-scope';
type Identity = { workspaceId: string; userId: string };

/** A new explicit operation may use a restored same-actor session; an old await may not. */
export function captureSessionOperation(expected: Identity, enforce = true) {
  const original = getSessionScope(), identity = `${expected.workspaceId}:${expected.userId}`;
  return () => {
    if (!enforce) return;
    const current = getSessionScope();
    if (original.phase !== 'active' || original.identity !== identity || current.phase !== 'active' || current.identity !== identity || current.generation !== original.generation) throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '账号或工作室已变化，保留原操作编号并在原身份查询。' });
  };
}

/** Explicitly carries the client's original actor; does not alter the shared API defaults. */
export function sessionOperationHttp(expected: Identity, operation: () => (() => void) | null): Pick<Http, 'request'> {
  return { request: async <T>(method: Parameters<Http['request']>[0], path: string, body?: unknown, headers?: Record<string, string>, extra?: Parameters<Http['request']>[4]): Promise<T> => {
    const request = captureSessionOperation(expected), originalOperation = operation();
    const assertCurrent = () => { request(); originalOperation?.(); extra?.assertCurrent?.(); };
    assertCurrent();
    const result = await api.request<T>(method, path, body, { ...headers, 'X-ORAFO-Workspace-ID': expected.workspaceId, 'X-ORAFO-Actor-ID': expected.userId }, { ...extra, assertCurrent });
    assertCurrent(); return result;
  } };
}

export type SessionSignOutFrame = { epoch: number; identity: string | null; generation: number; anonymous: boolean };
export async function runSessionSignOut(expected: SessionSignOutFrame, current: () => SessionSignOutFrame, action: () => Promise<void>, apply: () => void) {
  const before = current();
  if (before.epoch !== expected.epoch || before.identity !== expected.identity || before.generation !== expected.generation) return;
  try { await action(); } catch { /* Keep the existing one-attempt sign-out behavior. */ }
  const after = current();
  if (after.epoch === expected.epoch && after.identity === expected.identity && after.anonymous) apply();
}
