import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

const BASE = 'http://127.0.0.1:5297', API = '/api/v1/developer/creative-team';
type Fixture = { api: string; isolatedSchema: boolean; providerConfigured: boolean; schema: string; personaId: string; controlToken: string; session: { user: { id: string }; workspace: { id: string } }; cookie: { name: string; value: string; domain: string; path: string; httpOnly: boolean; sameSite: 'Lax' } };
type View = { headRevision: number; activationRevision: number; enabled: boolean; activeRef: { revision: number; digest: string } | null; versions: { revision: number; state: string; document: { professionalPrompt: string } }[] };
function fixture(): Fixture {
 const value = JSON.parse(readFileSync(resolve('.local/agent-management-live/ui/fixture/fixture.json'), 'utf8')) as Fixture;
 expect(value.api).toBe('http://127.0.0.1:8887'); expect(value.isolatedSchema).toBe(true); expect(value.providerConfigured).toBe(false); expect(value.schema).toMatch(/^http_[a-f0-9]+$/); return value;
}
const directory = (page: Page) => page.getByRole('region', { name: '系统智能体目录', exact: true });
const center = (page: Page) => page.getByRole('region', { name: '创作团队中心', exact: true });
async function view(api: APIRequestContext, personaId: string): Promise<View> {
 const response = await api.get(`${API}/documents?kind=definition&key=${encodeURIComponent(personaId)}`); expect(response.ok()).toBe(true); return response.json();
}
async function counts(api: APIRequestContext, f: Fixture) {
 const response = await api.get(`${f.api}/__agent-management-fixture/state`, { headers: { 'X-Fixture-Control': f.controlToken } }); expect(response.ok()).toBe(true); return response.json();
}
async function idle(page: Page) { await expect(center(page).getByRole('button', { name: '读取版本', exact: true })).toBeEnabled(); }
async function openRole(page: Page, personaId: string) {
 await directory(page).getByRole('button', { name: '职责目录', exact: true }).click();
 await directory(page).getByRole('searchbox', { name: '搜索系统智能体', exact: true }).fill(personaId);
 await expect(directory(page).locator('.sad-agent-row')).toHaveCount(1);
 await directory(page).locator('.sad-agent-row').click();
 await directory(page).getByRole('button', { name: '管理此岗位', exact: true }).click();
 await expect(center(page).locator('.ct-editor-head')).toContainText(personaId);
 await expect(center(page).getByRole('button', { name: '保存新修订', exact: true })).toBeEnabled();
 await idle(page);
}
async function action(page: Page, name: string) {
 const method = name === '读取版本' ? 'GET' : 'POST';
 const receipt = page.waitForResponse(response => response.request().method() === method && new URL(response.url()).pathname.startsWith(`${API}/documents`));
 await center(page).getByRole('button', { name, exact: true }).click();
 const response = await receipt; expect(response.ok(), `${name}: ${response.status()}`).toBe(true);
 await idle(page);
}
async function confirm(page: Page) { await center(page).getByRole('checkbox', { name: '已核对此修订与生效范围', exact: true }).check(); }
async function contained(page: Page) {
 await expect.poll(() => directory(page).evaluate(node => {
  const box = node.getBoundingClientRect(), prompt = node.querySelector<HTMLTextAreaElement>('textarea[aria-label="专业系统提示词"]');
  return { document: document.documentElement.scrollWidth <= innerWidth + 1, section: box.left >= -1 && box.right <= innerWidth + 1, prompt: !prompt || prompt.getBoundingClientRect().right <= innerWidth + 1 };
 })).toEqual({ document: true, section: true, prompt: true });
}

test('system directory manages the chosen role through real revisions, activation and revocation', async ({ page, context }, info) => {
 expect(info.project.use.baseURL).toBe(BASE);
 const f = fixture(); await context.addCookies([f.cookie]);
 const baseline = await counts(context.request, f); expect(baseline.runs).toBe(0); expect(baseline.attempts).toBe(0);
 const writes: { path: string; body: Record<string, unknown> }[] = [], errors: string[] = [];
 page.on('pageerror', error => errors.push(error.message));
 page.on('request', request => { if (request.method() === 'POST' && new URL(request.url()).pathname.startsWith('/api/v1/')) writes.push({ path: new URL(request.url()).pathname, body: request.postDataJSON() }); });
 await page.goto('/#developer/agents');
 await expect(directory(page).getByRole('heading', { name: '系统智能体', exact: true })).toBeVisible();
 await openRole(page, f.personaId);
 expect(writes).toEqual([]);
 const before = await view(context.request, f.personaId);
 const prompt = () => center(page).getByRole('textbox', { name: '专业系统提示词', exact: true });
 const savedPrompt = `${await prompt().inputValue()}\n\n系统智能体页面真实保存标准。先保留原文事实，再逐项核对交付。`;
 await prompt().fill(savedPrompt);
 await directory(page).getByRole('button', { name: '职责目录', exact: true }).click();
 await directory(page).getByRole('button', { name: '配置管理', exact: true }).click();
 await expect(prompt()).toHaveValue(savedPrompt); expect(writes).toEqual([]);
 await action(page, '保存新修订');
 const saved = await view(context.request, f.personaId); expect(saved.headRevision).toBe(before.headRevision + 1); expect(saved.versions[0].document.professionalPrompt).toBe(savedPrompt); expect(saved.enabled).toBe(before.enabled); expect(saved.activeRef).toEqual(before.activeRef);
 await action(page, '校验合同'); await expect(center(page).getByRole('region', { name: '原维护回执' })).toContainText('合同校验通过');
 await action(page, '零模型试装配'); await expect(center(page).getByRole('region', { name: '原维护回执' })).toContainText('满足当前装配条件');
 await expect(center(page).getByRole('button', { name: '启用此修订', exact: true })).toBeDisabled();
 await confirm(page); await action(page, '启用此修订');
 const active = await view(context.request, f.personaId); expect(active.enabled).toBe(true); expect(active.activeRef?.revision).toBe(saved.headRevision);
 await confirm(page); await action(page, '停止新派发'); expect((await view(context.request, f.personaId)).enabled).toBe(false);
 await confirm(page); await action(page, '启用此修订');
 const reactivated = await view(context.request, f.personaId); expect(reactivated.enabled).toBe(true); expect(reactivated.activationRevision).toBeGreaterThan(active.activationRevision);
 await action(page, '读取版本'); await expect(prompt()).toHaveValue(savedPrompt);
 await page.reload(); await openRole(page, f.personaId); await expect(prompt()).toHaveValue(savedPrompt);
 for (const width of [1440, 390, 320]) {
  await page.setViewportSize({ width, height: width === 320 ? 568 : 900 }); await contained(page);
  await center(page).locator('.ct-editor-head').scrollIntoViewIfNeeded(); await page.screenshot({ path: info.outputPath(`agent-editor-${width}.png`) });
  await center(page).getByRole('complementary', { name: '版本与原操作', exact: true }).scrollIntoViewIfNeeded(); await page.screenshot({ path: info.outputPath(`agent-versions-${width}.png`) });
  await directory(page).getByRole('button', { name: '职责目录', exact: true }).click(); await directory(page).locator('.sad-heading').scrollIntoViewIfNeeded(); await page.screenshot({ path: info.outputPath(`agent-directory-${width}.png`) });
  await directory(page).getByRole('button', { name: '配置管理', exact: true }).click(); await expect(prompt()).toHaveValue(savedPrompt);
 }
 await page.setViewportSize({ width: 1440, height: 1000 });
 await openRole(page, 'producer');
 await action(page, '保存新修订'); await confirm(page);
 await expect(center(page).getByRole('button', { name: '启用此修订', exact: true })).toBeDisabled();
 await expect(center(page).locator('.ct-versions')).toContainText('执行适配器尚未接入');
 const producer = await view(context.request, 'producer'); expect(producer.enabled).toBe(false); expect(producer.versions[0].state).toBe('draft');
 expect(writes.filter(row => row.path.includes('/producer/actions') && row.body.action === 'activate')).toEqual([]);
 await openRole(page, f.personaId);
 const unsent = `${savedPrompt}\n撤权前仍未保存的草稿。`;
 await prompt().fill(unsent);
 const beforeRevocation = await counts(context.request, f), writeCount = writes.length;
 const revoked = await context.request.post(`${f.api}/__agent-management-fixture/revoke`, { headers: { 'X-Fixture-Control': f.controlToken } }); expect(revoked.ok()).toBe(true);
 await center(page).getByRole('button', { name: '保存新修订', exact: true }).click();
 await expect(directory(page)).toHaveCount(0);
 const denied = await context.request.get(`${API}/documents?kind=definition&key=${f.personaId}`); expect(denied.status()).toBe(403);
 expect(writes).toHaveLength(writeCount);
 expect(await page.evaluate(marker => Object.entries(localStorage).some(([key, value]) => key.includes('creative-team:v1:') && value.includes(marker)), '撤权前仍未保存的草稿。')).toBe(true);
 const after = await counts(context.request, f); expect(after.documents).toBe(beforeRevocation.documents); expect(after.revisions).toBe(beforeRevocation.revisions); expect(after.commands).toBe(beforeRevocation.commands); expect(after.runs).toBe(0); expect(after.attempts).toBe(0); expect(errors).toEqual([]);
 await info.attach('real-maintenance-proof.json', { body: JSON.stringify({ role: f.personaId, revision: saved.headRevision, before: baseline, after, actions: writes.map(row => ({ path: row.path, action: row.body.action ?? 'save', commandId: row.body.commandId })) }), contentType: 'application/json' });
});
