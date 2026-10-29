import { expect, type BrowserContext, type Locator, type Page } from '@playwright/test';
import type { SupportFeedback, SupportInput } from '../web/lib/orafo/support-feedback';
const session = { role: 'viewer', developer: false, user: { id: 'fa417fb5-0d37-482d-851f-991adbf98511', name: '反馈夹具本人', role: 'viewer' }, workspace: { id: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: '隔离反馈工作室', role: 'viewer' }, csrfToken: 'synthetic-support-csrf' };
function gate() { let release!: () => void, started!: () => void; const wait = new Promise<void>(resolve => { release = resolve; }); const ready = new Promise<void>(resolve => { started = resolve; }); return { release, ready, started, wait }; }
export async function supportFixture(context: BrowserContext) {
  let identity = structuredClone(session), contact = { email: '', businessEmail: '' }, lostAck = false, refusal = 0, authDenied = false, listRefusal = 0, truncated = false;
  let postGate: ReturnType<typeof gate> | undefined, listGate: ReturnType<typeof gate> | undefined, contactGate: ReturnType<typeof gate> | undefined;
  const items = new Map<string, SupportFeedback>();
  const writes: { method: string; path: string; body: unknown }[] = [], reads: string[] = [], unhandled: string[] = [], errors: string[] = [], external: string[] = [];
  context.on('page', page => { page.on('pageerror', error => errors.push(error.message)); page.on('popup', popup => { external.push(popup.url()); void popup.close(); }); });
  await context.route('**/__orafo/dev-session', route => route.abort('blockedbyclient'));
  await context.route('**/__orafo/frontend-delivery', route => route.fulfill({ status: 404, json: { code: 'not_found', message: '隔离静态候选不提供共享发布回执' } }));
  await context.route('**/api/v1/**', async route => {
    const request = route.request(), path = new URL(request.url()).pathname, method = request.method(), principal = structuredClone(identity);
    const key = (id: string) => `${principal.workspace.id}:${principal.user.id}:${id}`;
    const reject = (status: number) => route.fulfill({ status, json: { code: status === 401 ? 'unauthorized' : 'forbidden', message: status === 401 ? '登录已失效' : '当前成员或凭据无权提交反馈' } });
    if (method !== 'GET') {
      const body = request.postDataJSON(); writes.push({ method, path, body });
      if (method !== 'POST' || path !== '/api/v1/support/feedback') { unhandled.push(`${method} ${path}`); return route.abort('blockedbyclient'); }
      expect(request.headers()['x-csrf-token']).toBe(principal.csrfToken);
      expect(request.headers()['x-orafo-workspace-id']).toBe(principal.workspace.id); expect(request.headers()['x-orafo-actor-id']).toBe(principal.user.id);
      if (refusal) return reject(refusal);
      const input = body as SupportInput, prior = items.get(key(input.requestId));
      if (prior && ['category', 'title', 'body', 'contact', 'projectId'].some(field => prior[field as keyof SupportInput] !== input[field as keyof SupportInput])) return route.fulfill({ status: 409, json: { code: 'conflict', message: '原编号已保存不同内容' } });
      const item: SupportFeedback = prior ?? { ...input, id: crypto.randomUUID(), userId: principal.user.id, status: 'received', createdAt: new Date().toISOString() };
      items.set(key(input.requestId), item);
      const held = postGate; if (held) { postGate = undefined; held.started(); await held.wait; }
      if (lostAck) { lostAck = false; return route.abort('connectionfailed'); }
      return route.fulfill({ status: prior ? 200 : 201, json: { item } });
    }
    reads.push(path);
    if (path === '/api/v1/support/feedback') {
      const snapshot = [...items].filter(([key]) => key.startsWith(`${principal.workspace.id}:${principal.user.id}:`)).map(([, value]) => value).reverse().slice(0, 100);
      const held = listGate; if (held) { listGate = undefined; held.started(); await held.wait; }
      if (listRefusal) return reject(listRefusal);
      return route.fulfill({ json: { items: snapshot, truncated } });
    }
    if (path.startsWith('/api/v1/support/feedback/requests/')) { const item = items.get(key(path.split('/').at(-1)!)); return route.fulfill({ status: item ? 200 : 404, json: item ? { item } : { code: 'not_found', message: '未查到这次反馈，请保留原编号' } }); }
    if (path === '/api/v1/support/contact') { const snapshot = structuredClone(contact), held = contactGate; if (held) { contactGate = undefined; held.started(); await held.wait; } return route.fulfill({ json: snapshot }); }
    if (path === '/api/v1/cache/bootstrap') return route.fulfill({ status: 503, json: { code: 'temporarily_unavailable', message: '隔离夹具不提供服务端草稿' } });
    if (path === '/api/v1/auth/session' && authDenied) return reject(401);
    const bodies: Record<string, unknown> = {
      '/api/v1/auth/status': { needsSetup: false }, '/api/v1/auth/session': principal,
      '/api/v1/auth/profile': { userId: principal.user.id, loginName: principal.user.name, displayName: principal.user.name, revision: 0, updatedAt: null },
      '/api/v1/auth/methods': { password: true, email: false, phone: false }, '/api/v1/auth/contacts': { items: [] },
      '/api/v1/projects/page': { projects: [], hasMore: false }, '/api/v1/runtime/capabilities': { capabilities: [] },
      '/api/v1/runtime/usage': { caps: { images: null }, used: { images: 0, videoSeconds: 0, speechSeconds: 0, textTokens: 0 }, project: null },
      '/api/v1/messages/unread': { count: 0 }, '/api/v1/messages': { items: [], unread: 0, truncated: false },
      '/api/v1/runtime/personal/conversations': { conversations: [], nextCursor: null }, '/api/v1/personal-agent/profile': { name: '小拍', instructions: '', revision: 1 },
      '/api/v1/billing': { plans: [], paymentReady: false, balance: 0, subscriptionCredits: 0, topupCredits: 0, subscription: null, orders: [], planIntent: null, planIntentRevision: 0, settledCredits: 0, redemptionConfigured: false },
      '/api/v1/account/preferences': { revision: 0, appearance: 'dark', watermarkShow: true, watermarkText: 'AI生成', pluginIds: [], pluginsAllDisabled: false, budgetEnabled: false, budgetThreshold: 1000, generation: 'manual' },
    };
    if (Object.hasOwn(bodies, path)) return route.fulfill({ json: bodies[path] });
    unhandled.push(`${method} ${path}`); return route.abort('blockedbyclient');
  });
  return { writes, reads, unhandled, errors, external, items,
    async goto(page: Page) { await page.goto('/#home'); await expect(page.getByRole('textbox', { name: '你的创作想法', exact: true })).toBeVisible(); },
    contacts(next: typeof contact) { contact = next; }, loseAck() { lostAck = true; }, refuse(status: number) { refusal = status; }, listRefuse(status: number) { listRefusal = status; }, denyAuth(value: boolean) { authDenied = value; }, truncate() { truncated = true; },
    holdPost() { postGate = gate(); return postGate; }, holdList() { listGate = gate(); return listGate; }, holdContact() { contactGate = gate(); return contactGate; },
    async changeSession(page: Page, other = false) { identity = other ? { ...structuredClone(session), user: { ...session.user, id: 'fa417fb5-0d37-482d-851f-991adbf98512', name: '另一位夹具用户' }, csrfToken: 'synthetic-other-csrf' } : { ...identity, csrfToken: `${identity.csrfToken}-renewed` }; await page.evaluate(() => { const key = 'orafo:session-change:v1', newValue = JSON.stringify({ version: 1, source: 'synthetic-support-test', nonce: crypto.randomUUID() }); window.dispatchEvent(new StorageEvent('storage', { key, newValue })); }); },
  };
}
export const supportDialog = (page: Page) => page.locator('[role="dialog"].help-support');
export async function openSupport(page: Page, mode: '问题反馈' | '联系我们' = '问题反馈') {
  const help = page.getByRole('dialog', { name: '帮助中心', exact: true });
  if (!await help.isVisible()) { await page.getByRole('button', { name: '打开个人中心', exact: true }).click(); await page.getByRole('dialog', { name: '个人中心菜单', exact: true }).getByRole('button', { name: '帮助与反馈', exact: true }).click(); }
  await expect(help).toBeVisible(); await help.locator('.help-docs-tabs').getByRole('button', { name: mode, exact: true }).click();
  const dialog = supportDialog(page); await expect(dialog).toBeVisible(); return dialog;
}
export async function fillFeedback(dialog: Locator, title = '画布操作需要核对', body = '先打开工程，再选择节点。\n实际没有显示预览，希望保留当前输入。') {
  await dialog.getByRole('textbox', { name: '反馈标题', exact: true }).fill(title); await dialog.getByRole('textbox', { name: '反馈说明', exact: true }).fill(body);
}
export async function bounds(page: Page, dialog: Locator) {
  const box = await dialog.boundingBox(), size = page.viewportSize()!; expect(box).not.toBeNull(); const css = await dialog.evaluate(element => { const style = getComputedStyle(element); return JSON.stringify({ left: style.left, top: style.top, transform: style.transform, translate: style.translate, width: style.width, height: style.height, margin: style.margin }); }); expect(box!.x, css).toBeGreaterThanOrEqual(-1); expect(box!.y, css).toBeGreaterThanOrEqual(-1); expect(box!.x + box!.width).toBeLessThanOrEqual(size.width + 1); expect(box!.y + box!.height).toBeLessThanOrEqual(size.height + 1);
  expect(await dialog.evaluate(element => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(1); expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1);
}
