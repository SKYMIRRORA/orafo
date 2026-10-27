import { expect, type Page, type Route } from '@playwright/test';
import { prepare } from './help-test-fixtures';

export async function managementFixture(page: Page) {
  const base = await prepare(page, { startPath: '/#account', savedDraft: '' });
  let currentSession = base.session;
  const identity = () => `${currentSession.workspace.id}:${currentSession.user.id}`;
  const now = new Date().toISOString(), expires = new Date(Date.parse(now) + 72 * 3_600_000).toISOString();
  const owner = { id: '17417fb5-0d37-482d-851f-991adbf98511', userId: base.session.user.id, name: base.session.user.name, role: 'owner', revision: 1, disabledAt: null as string | null, createdAt: now };
  const target = { ...owner, id: '28417fb5-0d37-482d-851f-991adbf98511', userId: '39417fb5-0d37-482d-851f-991adbf98511', name: '跨项目创作审核成员与很长的中文显示名称', role: 'viewer', revision: 7 };
  const members = [owner, target, { ...owner, id: '48417fb5-0d37-482d-851f-991adbf98511', userId: '59417fb5-0d37-482d-851f-991adbf98511', name: '已停用的审核成员', role: 'reviewer', revision: 3, disabledAt: now }];
  type Key = { id: string; name: string; scope: 'read' | 'write'; expiresAt: string; revokedAt: string | null; createdAt: string };
  type Invitation = { id: string; workspaceId: string; createdBy: string; role: string; status: string; createdAt: string; expiresAt: string };
  const keys: Key[] = [{ id: '68417fb5-0d37-482d-851f-991adbf98511', name: '旧只读自动化密钥', scope: 'read', expiresAt: expires, revokedAt: null, createdAt: now }];
  const keyOwners = new Map([[keys[0].id, identity()]]);
  const invitations: Invitation[] = [];
  const writes: { method: string; path: string; body: Record<string, unknown> | null }[] = [];
  const oneTimeValues: string[] = [];
  const failures = new Map<string, { kind: 'lost' | 'conflict' | 'unavailable'; remaining: number }>();
  type Gate = { started: () => void; wait: Promise<void> };
  const gates = new Map<string, Gate>();
  const reply = async (route: Route, json: unknown, status = 200) => {
    const key = `${route.request().method()} ${new URL(route.request().url()).pathname}`;
    const gate = gates.get(key); if (gate) { gates.delete(key); gate.started(); await gate.wait; }
    return route.fulfill({ status, json });
  };
  const handle = async (route: Route) => {
    const request = route.request(), path = new URL(request.url()).pathname, method = request.method(), key = `${method} ${path}`;
    if (path === '/api/v1/auth/session' || path === '/api/v1/auth/profile' || path === '/api/v1/auth/status') return route.fallback();
    if (method === 'GET') base.ledger.reads.push(path);
    else { base.ledger.writes.push(key); writes.push({ method, path, body: method === 'DELETE' ? null : request.postDataJSON() }); }
    const headers = request.headers();
    if (headers['x-orafo-actor-id'] && headers['x-orafo-actor-id'] !== currentSession.user.id || headers['x-orafo-workspace-id'] && headers['x-orafo-workspace-id'] !== currentSession.workspace.id) return reply(route, { code: 'auth_scope_changed', message: '当前账号与工作室已变化' }, 409);
    const ownerAction = method === 'PATCH' && path.startsWith('/api/v1/members/') || path.startsWith('/api/v1/invitations') || method === 'POST' && path === '/api/v1/auth/tokens';
    if (ownerAction && currentSession.role !== 'owner') return reply(route, { code: 'forbidden', message: '当前权限只允许查看成员和管理本人的既有密钥' }, 403);
    const pendingFailure = failures.get(key), failure = pendingFailure?.kind;
    if (pendingFailure && --pendingFailure.remaining <= 0) failures.delete(key);
    if (failure === 'unavailable') return reply(route, { code: 'dependency_unavailable', message: '隔离夹具：暂时无法读取，请重试' }, 503);
    if (path === '/api/v1/members' && method === 'GET') return reply(route, { items: currentSession.workspace.id === base.session.workspace.id ? structuredClone(members) : [] });
    if (path.startsWith('/api/v1/members/')) {
      const member = currentSession.workspace.id === base.session.workspace.id ? members.find(item => item.id === path.split('/').at(-1)) : undefined;
      if (!member) return reply(route, { code: 'not_found', message: '成员不存在' }, 404);
      if (method === 'GET') return reply(route, structuredClone(member));
      if (method === 'PATCH') {
        const body = request.postDataJSON();
        if (failure === 'conflict' || body.expectedRevision !== member.revision) return reply(route, { code: 'revision_conflict', message: '原成员版本已变化，请重新读取', currentRevision: member.revision }, 409);
        if (member.role === 'owner') return reply(route, { code: body.disabled ? 'last_owner' : 'forbidden', message: '工作室必须保留至少一位启用的所有者' }, 409);
        if (body.role !== undefined) member.role = body.role;
        if (body.disabled !== undefined) member.disabledAt = body.disabled ? now : null;
        member.revision++;
        if (failure === 'lost') return route.abort('failed');
        return reply(route, structuredClone(member));
      }
    }
    if (path === '/api/v1/auth/tokens' && method === 'GET') return reply(route, { items: structuredClone(keys.filter(item => keyOwners.get(item.id) === identity())) });
    if (path === '/api/v1/auth/tokens' && method === 'POST') {
      const body = request.postDataJSON(), id = body.clientRequestId;
      if (typeof id !== 'string') return reply(route, { code: 'invalid_argument', message: '测试要求先冻结原请求标识' }, 400);
      const existing = keys.find(item => item.id === id);
      if (existing) return keyOwners.get(existing.id) === identity() && existing.name === body.name && existing.scope === body.scope ? reply(route, { ...existing, replayed: true }) : reply(route, { code: 'idempotency_conflict', message: '原编号与请求不一致' }, 409);
      const item: Key = { id, name: body.name, scope: body.scope, expiresAt: expires, revokedAt: null, createdAt: now };
      keys.unshift(item); keyOwners.set(id, identity());
      if (failure === 'lost') return route.abort('failed');
      const token = `fixture-only-key-${id}`; oneTimeValues.push(token);
      return reply(route, { ...item, token, replayed: false }, 201);
    }
    if (path.startsWith('/api/v1/auth/tokens/')) {
      const item = keys.find(item => item.id === path.split('/').at(-1) && keyOwners.get(item.id) === identity());
      if (!item) return reply(route, { code: 'not_found', message: '密钥不存在' }, 404);
      if (method === 'GET') return reply(route, structuredClone(item));
      if (method === 'DELETE') { item.revokedAt = now; return reply(route, { revoked: true }); }
    }
    if (path === '/api/v1/invitations' && method === 'GET') return reply(route, { items: structuredClone(invitations.filter(item => item.workspaceId === currentSession.workspace.id)) });
    if (path === '/api/v1/invitations' && method === 'POST') {
      const body = request.postDataJSON(), id = body.clientRequestId;
      if (typeof id !== 'string') return reply(route, { code: 'invalid_argument', message: '测试要求先冻结原邀请标识' }, 400);
      const existing = invitations.find(item => item.id === id);
      if (existing) return existing.workspaceId === currentSession.workspace.id && existing.createdBy === currentSession.user.id && existing.role === body.role ? reply(route, { invitation: existing, replayed: true }) : reply(route, { code: 'idempotency_conflict', message: '原邀请编号与请求不一致' }, 409);
      const item = { id, workspaceId: currentSession.workspace.id, createdBy: currentSession.user.id, role: body.role, status: 'active', createdAt: now, expiresAt: expires };
      invitations.unshift(item);
      if (failure === 'lost') return route.abort('failed');
      const token = `fixture-only-invite-${id}`; oneTimeValues.push(token);
      return reply(route, { invitation: item, token, acceptUrl: `/invite#token=${token}`, replayed: false }, 201);
    }
    if (path.startsWith('/api/v1/invitations/')) {
      const item = invitations.find(item => item.id === path.split('/').at(-1) && item.workspaceId === currentSession.workspace.id);
      if (!item) return reply(route, { code: 'not_found', message: '邀请不存在' }, 404);
      if (method === 'GET') return reply(route, structuredClone(item));
      if (method === 'DELETE') { item.status = 'revoked'; return reply(route, structuredClone(item)); }
    }
    return route.fallback();
  };
  await page.route('**/api/v1/members**', handle);
  await page.route('**/api/v1/auth/tokens**', handle);
  await page.route('**/api/v1/invitations**', handle);
  await expect(page.locator('.account-management-list')).toBeVisible();
  return { ...base, owner, target, members, keys, invitations, writes, oneTimeValues,
    setSession(session: typeof currentSession) { currentSession = session; base.setSession(session); },
    failNext(method: string, path: string, failure: 'lost' | 'conflict' | 'unavailable', count = 1) { failures.set(`${method} ${path}`, { kind: failure, remaining: count }); },
    delayNext(method: string, path: string) {
      let start!: () => void, finish!: () => void;
      const started = new Promise<void>(resolve => { start = resolve; }), wait = new Promise<void>(resolve => { finish = resolve; });
      gates.set(`${method} ${path}`, { started: start, wait });
      return { started, release: finish };
    },
  };
}
