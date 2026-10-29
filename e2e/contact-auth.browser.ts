import { expect, test, type Page } from '@playwright/test';

const session = { role: 'owner', developer: true, user: { id: 'actor-a', name: '验收创作者', role: 'owner' }, workspace: { id: 'workspace-a', name: '独立验收工作室', role: 'owner' }, csrfToken: 'synthetic-fixture-csrf' };
type State = { loggedIn: boolean; email: boolean; phone: boolean; emailReady: boolean; phoneReady: boolean; revision: number; timeOffset: number; contacts: { method: string; address: string; verifiedAt: string }[]; sent: Record<string, unknown>[]; mutations: string[]; conflict: boolean; methodsFail: boolean };
async function fixture(page: Page, mode: 'login' | 'contacts' | 'admin', configure?: (state: State) => void) {
  const state: State = { loggedIn: mode !== 'login', email: false, phone: false, emailReady: true, phoneReady: true, revision: 1, timeOffset: 0, contacts: [], sent: [], mutations: [], conflict: false, methodsFail: false };
  configure?.(state);
  await page.route('**/api/v1/**', async route => {
    const request = route.request(), endpoint = new URL(request.url()).pathname.replace('/api/v1', ''), method = request.method();
    const data = method === 'GET' ? {} : request.postDataJSON() || {};
    const reply = (body: unknown, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
    if (endpoint === '/auth/session') return state.loggedIn ? reply(session) : reply({ code: 'unauthenticated', message: '请先登录' }, 401);
    if (endpoint === '/auth/status') return reply({ needsSetup: false });
    if (endpoint === '/auth/methods') return state.methodsFail ? reply({ code: 'dependency_unavailable', message: '暂时无法读取' }, 500) : reply({ password: true, email: state.email, phone: state.phone });
    if (endpoint === '/auth/contacts' && method === 'GET') return reply({ items: state.contacts });
    if (endpoint === '/auth/login-settings') {
      if (method === 'PUT') {
        state.mutations.push(endpoint);
        if (state.conflict) { state.revision++; state.email = false; state.phone = true; return reply({ code: 'conflict', message: '配置版本已变化' }, 409); }
        expect(data.expectedRevision).toBe(state.revision); state.revision++; state.email = data.emailEnabled; state.phone = data.phoneEnabled;
      }
      return reply({ revision: state.revision, emailEnabled: state.email, phoneEnabled: state.phone, updatedAt: new Date().toISOString(), emailReady: state.emailReady, phoneReady: state.phoneReady, emailReason: state.emailReady ? '' : '发送服务尚未配置', phoneReason: state.phoneReady ? '' : '发送服务尚未配置' });
    }
    if (endpoint === '/auth/code/request' || endpoint === '/auth/contacts/code') {
      if (endpoint === '/auth/code/request' && data.address === 'rejected@example.com') return reply({ code: 'invalid_argument', message: '邮箱格式不正确' }, 400);
      if (endpoint === '/auth/contacts/code' && data.password === 'wrong-password') return reply({ code: 'contact_verification_failed', message: '当前账户密码不正确' }, 400);
      state.sent.push(data);
      return reply({ challengeId: `challenge-${state.sent.length}`, expiresAt: new Date(Date.now() + state.timeOffset + 300_000).toISOString(), retryAfter: 60 });
    }
    if (endpoint === '/auth/code/login') {
      if (data.code !== '001234') return reply({ code: 'unauthenticated', message: '验证码不正确或已失效' }, 401);
      state.loggedIn = true; return reply(session);
    }
    if (endpoint === '/auth/contacts' && method === 'POST') {
      if (data.code !== '001234') return reply({ code: 'contact_verification_failed', message: '验证码不正确或已失效' }, 400);
      state.mutations.push(endpoint);
      const latest = state.sent.at(-1)!;
      const contact = { method: String(latest.method), address: String(latest.address).toLowerCase(), verifiedAt: new Date().toISOString() };
      state.contacts = [...state.contacts.filter(item => item.method !== contact.method), contact]; return reply(contact);
    }
    if (endpoint.endsWith('/remove')) { if (data.password !== 'synthetic-password') return reply({ code: 'contact_verification_failed', message: '当前账户密码不正确' }, 400); state.mutations.push(endpoint); state.contacts = state.contacts.filter(item => !endpoint.includes(`/${item.method}/`)); return reply({ removed: true }); }
    return reply({ code: 'not_found', message: '本专项未配置此接口' }, 404);
  });
  await page.goto(`/e2e/contact-auth.html?mode=${mode}`);
  return state;
}

async function noHorizontalOverflow(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
}

test('default-off login keeps password and invitation registration and makes no code requests', async ({ page }) => {
  const state = await fixture(page, 'login');
  await expect(page.getByLabel('账户名', { exact: true })).toBeVisible();
  await expect(page.getByRole('group', { name: '登录方式' })).toHaveCount(0);
  await page.getByRole('tab', { name: '注册', exact: true }).click();
  await expect(page.getByLabel('邀请码（选填）')).toBeVisible();
  expect(state.sent).toHaveLength(0); await noHorizontalOverflow(page);
});

test('method read failure leaves password available with an explicit retry', async ({ page }) => {
  await fixture(page, 'login', state => { state.methodsFail = true; });
  await expect(page.getByText('其他登录方式暂时无法读取', { exact: false })).toBeVisible();
  await expect(page.getByLabel('账户名', { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: '重新读取', exact: true })).toBeVisible();
});

for (const width of [1280, 390, 320]) {
  test(`enabled methods work with keyboard and retain original challenge at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 700 });
    const state = await fixture(page, 'login', value => { value.email = true; value.phone = true; });
    await page.getByRole('button', { name: '邮箱验证码', exact: true }).focus(); await page.keyboard.press('Enter');
    await page.getByLabel('已绑定邮箱', { exact: true }).fill('writer+draft@example.com');
    await page.getByRole('button', { name: '获取验证码', exact: true }).click();
    await expect(page.getByRole('button', { name: /秒后重发/ })).toBeDisabled();
    expect(state.sent).toEqual([{ method: 'email', address: 'writer+draft@example.com' }]);
    await expect(page.getByText('验证码已发送。请使用已绑定此账号的地址，在五分钟内登录。', { exact: true })).toBeVisible();
    await expect(page.getByLabel('验证码', { exact: true })).toBeFocused();
    await expect(page.locator('.auth-code-destination strong')).toHaveText('writer+draft@example.com');
    await page.screenshot({ path: testInfo.outputPath(`email-login-${width}.png`), fullPage: true });
    await page.getByLabel('验证码', { exact: true }).fill('000000');
    await page.getByRole('button', { name: '登录', exact: true }).click();
    await expect(page.getByRole('alert')).toHaveText('验证码不正确或已失效');
    await page.getByLabel('验证码', { exact: true }).fill('001234'); await noHorizontalOverflow(page);
    await page.getByRole('button', { name: '登录', exact: true }).click();
    await expect(page.getByRole('heading', { name: '已登录验收账号' })).toBeVisible();
    expect(state.sent).toHaveLength(1);
  });
}

test('editing an address explicitly discards its old challenge and keeps the draft without resending', async ({ page }) => {
  await fixture(page, 'login', state => { state.phone = true; });
  await page.getByRole('button', { name: '手机验证码', exact: true }).click();
  await page.getByLabel('已绑定手机号').fill('+8613800138000');
  await page.getByRole('button', { name: '获取验证码', exact: true }).click();
  await page.getByRole('button', { name: '修改地址', exact: true }).click();
  await expect(page.getByLabel('已绑定手机号')).toBeFocused();
  await expect(page.getByLabel('已绑定手机号')).toHaveValue('+8613800138000');
  await page.getByLabel('已绑定手机号').fill('+8613900139000');
  await expect(page.getByLabel('验证码', { exact: true })).toHaveCount(0);
  await expect(page.getByRole('button', { name: /秒后重发/ })).toBeDisabled();
});

test('binding checks password, preserves plus address, replaces only after verification, and confirms removal', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  const state = await fixture(page, 'contacts', value => { value.email = true; value.contacts = [{ method: 'email', address: 'old@example.com', verifiedAt: new Date().toISOString() }]; });
  await page.getByRole('button', { name: '更换', exact: true }).click();
  await page.getByLabel('新邮箱', { exact: true }).fill('Writer+Draft@example.com');
  await page.getByRole('button', { name: '获取验证码', exact: true }).click();
  await expect(page.getByRole('alert')).toHaveText('请填写当前账户密码'); expect(state.sent).toHaveLength(0);
  await page.getByLabel('当前账户密码', { exact: true }).fill('synthetic-password');
  await page.getByRole('button', { name: '获取验证码', exact: true }).click();
  expect(state.contacts[0].address).toBe('old@example.com');
  await expect(page.getByLabel('当前账户密码', { exact: true })).toHaveCount(0);
  await page.getByLabel('验证码', { exact: true }).fill('000000');
  await page.getByRole('button', { name: '验证并绑定', exact: true }).click();
  await expect(page.getByRole('alert')).toHaveText('验证码不正确或已失效');
  await expect(page.locator('.login-code-destination strong')).toHaveText('Writer+Draft@example.com');
  await expect(page.getByLabel('验证码', { exact: true })).toHaveValue('000000');
  await expect(page.getByRole('heading', { name: '登录与安全' })).toBeVisible();
  await page.getByLabel('验证码', { exact: true }).fill('001234'); await noHorizontalOverflow(page);
  await page.getByRole('button', { name: '验证并绑定', exact: true }).click();
  await expect(page.getByText('writer+draft@example.com', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: '解除绑定', exact: true }).click();
  expect(state.mutations).toEqual(['/auth/contacts']);
  await page.getByLabel('当前账户密码', { exact: true }).fill('synthetic-password');
  await page.getByRole('button', { name: '确认解除绑定', exact: true }).click();
  await expect(page.getByText('邮箱已解除绑定。', { exact: true })).toBeVisible();
  expect(state.contacts).toHaveLength(0);
});

test('turning off phone does not require unrelated already-enabled email to be ready', async ({ page }) => {
  const state = await fixture(page, 'admin', value => { value.email = true; value.emailReady = false; value.phone = true; });
  const email = page.getByRole('checkbox', { name: /邮箱验证码登录/ }), phone = page.getByRole('checkbox', { name: /手机短信登录/ });
  await expect(email).toBeChecked(); await phone.uncheck();
  await page.getByRole('button', { name: '保存登录设置' }).click();
  await expect(page.getByText('登录方式已保存。', { exact: true })).toBeVisible();
  expect(state.email).toBe(true); expect(state.phone).toBe(false);
});

test('a wrong binding password can be corrected immediately without a send cooldown or session loss', async ({ page }) => {
  const state = await fixture(page, 'contacts', value => { value.email = true; });
  await page.getByRole('button', { name: '绑定', exact: true }).first().click();
  await page.getByLabel('新邮箱', { exact: true }).fill('writer@example.com');
  await page.getByLabel('当前账户密码', { exact: true }).fill('wrong-password');
  await page.getByRole('button', { name: '获取验证码', exact: true }).click();
  await expect(page.getByRole('alert')).toHaveText('当前账户密码不正确');
  await expect(page.getByRole('button', { name: '获取验证码', exact: true })).toBeEnabled();
  expect(state.sent).toHaveLength(0);
  await page.getByLabel('当前账户密码', { exact: true }).fill('synthetic-password');
  await page.getByRole('button', { name: '获取验证码', exact: true }).click();
  await expect(page.getByText('验证码已发送，请在五分钟内完成验证。', { exact: true })).toBeVisible();
  expect(state.sent).toHaveLength(1);
});

test('a deterministic public address rejection releases cooldown for immediate correction', async ({ page }) => {
  const state = await fixture(page, 'login', value => { value.email = true; });
  await page.getByRole('button', { name: '邮箱验证码', exact: true }).click();
  await page.getByLabel('已绑定邮箱', { exact: true }).fill('rejected@example.com');
  await page.getByRole('button', { name: '获取验证码', exact: true }).click();
  await expect(page.getByRole('alert')).toHaveText('邮箱格式不正确');
  await expect(page.getByRole('button', { name: '获取验证码', exact: true })).toBeEnabled();
  expect(state.sent).toHaveLength(0);
  await page.getByLabel('已绑定邮箱', { exact: true }).fill('writer@example.com');
  await page.getByRole('button', { name: '获取验证码', exact: true }).click();
  await expect(page.getByText('验证码已发送。请使用已绑定此账号的地址，在五分钟内登录。', { exact: true })).toBeVisible();
  expect(state.sent).toHaveLength(1);
});

for (const kind of ['network', 'provider', 'rate-limit'] as const) {
  test(`an ambiguous or limited send retains cooldown without replay: ${kind}`, async ({ page }) => {
    const binding = kind === 'network';
    const state = await fixture(page, binding ? 'contacts' : 'login', value => { value.email = true; });
    let requests = 0;
    await page.route(`**/api/v1/auth/${binding ? 'contacts/code' : 'code/request'}`, async route => {
      requests++;
      if (kind === 'network') return route.abort('failed');
      return route.fulfill({ status: kind === 'provider' ? 503 : 429, contentType: 'application/json', body: JSON.stringify({ code: kind === 'provider' ? 'dependency_unavailable' : 'rate_limited', message: '验证码发送暂时无法确认，请稍后再获取' }) });
    });
    if (binding) {
      await page.getByRole('button', { name: '绑定', exact: true }).first().click();
      await page.getByLabel('新邮箱', { exact: true }).fill('writer@example.com');
      await page.getByLabel('当前账户密码', { exact: true }).fill('synthetic-password');
    } else {
      await page.getByRole('button', { name: '邮箱验证码', exact: true }).click();
      await page.getByLabel('已绑定邮箱', { exact: true }).fill('writer@example.com');
    }
    await page.getByRole('button', { name: '获取验证码', exact: true }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(page.getByRole('button', { name: /秒后重发/ })).toBeDisabled();
    expect(requests).toBe(1); expect(state.sent).toHaveLength(0);
  });
}

test('administrator permission refresh preserves the unsaved selection while hiding controls until ready', async ({ page }) => {
  const state = await fixture(page, 'admin');
  const email = page.getByRole('checkbox', { name: /邮箱验证码登录/ });
  await email.check();
  await page.getByRole('button', { name: '重新核对管理员权限' }).click();
  await expect(email).toBeVisible(); await expect(email).toBeChecked();
  expect(state.mutations).toHaveLength(0);
  await page.getByRole('button', { name: '保存登录设置' }).click();
  await expect(page.getByText('登录方式已保存。', { exact: true })).toBeVisible();
  expect(state.email).toBe(true);
});

test('a deferred binding response cannot display private data or commit UI after another account takes over', async ({ page }) => {
  await fixture(page, 'contacts', state => { state.email = true; });
  let release!: () => void;
  const held = new Promise<void>(resolve => { release = resolve; });
  let accepted!: () => void;
  const requested = new Promise<void>(resolve => { accepted = resolve; });
  await page.route('**/api/v1/auth/contacts', async route => {
    if (route.request().method() !== 'POST') return route.fallback();
    accepted(); await held;
    return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ method: 'email', address: 'private-a@example.com', verifiedAt: new Date().toISOString() }) });
  });
  await page.getByRole('button', { name: '绑定', exact: true }).first().click();
  await page.getByLabel('新邮箱', { exact: true }).fill('private-a@example.com');
  await page.getByLabel('当前账户密码', { exact: true }).fill('synthetic-password');
  await page.getByRole('button', { name: '获取验证码', exact: true }).click();
  await expect(page.getByText('验证码已发送，请在五分钟内完成验证。', { exact: true })).toBeVisible();
  await page.getByLabel('验证码', { exact: true }).fill('001234');
  await page.getByRole('button', { name: '验证并绑定', exact: true }).click(); await requested;
  await page.getByRole('button', { name: '模拟其他账号', exact: true }).click(); release();
  await expect(page.getByText('账号已变化，请重新打开个人中心。', { exact: true })).toBeVisible();
  await expect(page.getByLabel('新邮箱', { exact: true })).toHaveCount(0);
  await expect(page.getByText('private-a@example.com', { exact: true })).toHaveCount(0);
  await expect(page.getByText('邮箱已验证并绑定。', { exact: true })).toHaveCount(0);
});

test('resending a binding code requires current password again and follows wall-clock cooldown', async ({ page }) => {
  await page.clock.install();
  const state = await fixture(page, 'contacts', value => { value.phone = true; });
  await page.getByRole('button', { name: '绑定', exact: true }).last().click();
  await page.getByLabel('新手机号').fill('+8613800138000');
  await page.getByLabel('当前账户密码', { exact: true }).fill('synthetic-password');
  await page.getByRole('button', { name: '获取验证码', exact: true }).click();
  await expect(page.getByText('验证码已发送，请在五分钟内完成验证。', { exact: true })).toBeVisible();
  await page.clock.fastForward(61_000);
  await page.getByRole('button', { name: '重新获取', exact: true }).click();
  await expect(page.getByLabel('当前账户密码', { exact: true })).toBeFocused();
  expect(state.sent).toHaveLength(1);
  await page.getByRole('button', { name: '重新发送验证码', exact: true }).click();
  await expect(page.getByRole('alert')).toHaveText('请填写当前账户密码'); expect(state.sent).toHaveLength(1);
  await page.getByLabel('当前账户密码', { exact: true }).fill('synthetic-password');
  await page.getByRole('button', { name: '重新发送验证码', exact: true }).click();
  await expect(page.getByLabel('验证码', { exact: true })).toBeFocused(); expect(state.sent).toHaveLength(2);
});

test('admin keeps CAS-conflicted choices until explicit reload and can turn off an unready channel', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 700 });
  const state = await fixture(page, 'admin', value => { value.conflict = true; });
  const email = page.getByRole('checkbox', { name: /邮箱验证码登录/ }), phone = page.getByRole('checkbox', { name: /手机短信登录/ });
  await email.check(); await page.getByRole('button', { name: '保存登录设置' }).click();
  await expect(page.getByText('设置已被其他管理员修改', { exact: false })).toBeVisible();
  await expect(email).toBeChecked(); await expect(phone).not.toBeChecked();
  await page.getByRole('button', { name: '重新读取并放弃本页修改' }).click();
  await expect(email).not.toBeChecked(); await expect(phone).toBeChecked();
  state.conflict = false; state.phoneReady = false;
  await page.getByRole('button', { name: '重新读取', exact: true }).click();
  await expect(phone).toBeEnabled(); await phone.uncheck();
  await page.getByRole('button', { name: '保存登录设置' }).click();
  await expect(page.getByText('登录方式已保存。', { exact: true })).toBeVisible(); expect(state.phone).toBe(false); await noHorizontalOverflow(page);
});

for (const width of [1280, 390, 320]) {
  test(`binding stages confirm recipient, support keyboard correction and restore focus at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 700 });
    const state = await fixture(page, 'contacts', value => { value.email = true; });
    const trigger = page.getByRole('button', { name: '绑定', exact: true }).first();
    await expect(trigger).toBeEnabled();
    await trigger.focus(); await page.keyboard.press('Enter');
    await expect(page.getByLabel('新邮箱', { exact: true })).toBeFocused();
    await page.getByLabel('新邮箱', { exact: true }).fill('writer+verification@example.com');
    await page.getByLabel('当前账户密码', { exact: true }).fill('synthetic-password');
    await expect(page.getByLabel('验证码', { exact: true })).toHaveCount(0);
    await page.screenshot({ path: testInfo.outputPath(`binding-entry-${width}.png`), fullPage: true });
    await page.getByLabel('当前账户密码', { exact: true }).press('Enter');
    await expect(page.getByLabel('验证码', { exact: true })).toBeFocused();
    await expect(page.locator('.login-code-destination strong')).toHaveText('writer+verification@example.com');
    await expect(page.getByLabel('当前账户密码', { exact: true })).toHaveCount(0);
    await noHorizontalOverflow(page);
    await page.screenshot({ path: testInfo.outputPath(`binding-verification-${width}.png`), fullPage: true });
    await page.getByRole('button', { name: '修改地址', exact: true }).click();
    await expect(page.getByLabel('新邮箱', { exact: true })).toBeFocused();
    await expect(page.getByLabel('新邮箱', { exact: true })).toHaveValue('writer+verification@example.com');
    await expect(page.getByLabel('当前账户密码', { exact: true })).toHaveValue('');
    await expect(page.getByLabel('验证码', { exact: true })).toHaveCount(0);
    expect(state.sent).toHaveLength(1); expect(state.mutations).toHaveLength(0);
    await page.getByRole('button', { name: '取消', exact: true }).click();
    await expect(trigger).toBeFocused();
  });
}

test('expired login code announces recovery and a manual resend clears the old code', async ({ page }) => {
  await page.clock.install();
  const state = await fixture(page, 'login', value => { value.email = true; });
  await page.getByRole('button', { name: '邮箱验证码', exact: true }).click();
  await page.getByLabel('已绑定邮箱', { exact: true }).fill('writer@example.com');
  await page.getByLabel('已绑定邮箱', { exact: true }).press('Enter');
  await expect(page.getByLabel('验证码', { exact: true })).toBeFocused();
  await page.getByLabel('验证码', { exact: true }).fill('001234');
  await page.clock.fastForward(301_000);
  await expect(page.getByText('验证码已过期，请重新获取。', { exact: true })).toBeVisible();
  await expect(page.getByLabel('验证码', { exact: true })).toBeDisabled();
  await expect(page.getByRole('button', { name: '登录', exact: true })).toBeDisabled();
  expect(state.loggedIn).toBe(false); expect(state.sent).toHaveLength(1);
  state.timeOffset = 301_000;
  await page.getByRole('button', { name: '重新获取', exact: true }).click();
  await expect(page.getByLabel('验证码', { exact: true })).toBeFocused();
  await expect(page.getByLabel('验证码', { exact: true })).toHaveValue('');
  await expect(page.getByRole('button', { name: '登录', exact: true })).toBeEnabled();
  expect(state.sent).toHaveLength(2);
});

test('expired binding code preserves recipient and requires a new password proof before a new send', async ({ page }) => {
  await page.clock.install();
  const state = await fixture(page, 'contacts', value => { value.phone = true; });
  await page.getByRole('button', { name: '绑定', exact: true }).last().click();
  await page.getByLabel('新手机号', { exact: true }).fill('13800138000');
  await page.getByLabel('当前账户密码', { exact: true }).fill('synthetic-password');
  await page.getByRole('button', { name: '获取验证码', exact: true }).click();
  await expect(page.getByLabel('验证码', { exact: true })).toBeFocused();
  await page.clock.fastForward(301_000);
  await expect(page.getByText('验证码已过期，请重新获取。', { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: '验证并绑定', exact: true })).toBeDisabled();
  await page.getByRole('button', { name: '重新获取', exact: true }).click();
  await expect(page.getByLabel('当前账户密码', { exact: true })).toBeFocused();
  await expect(page.getByLabel('新手机号', { exact: true })).toHaveValue('13800138000');
  await expect(page.getByLabel('当前账户密码', { exact: true })).toHaveValue('');
  expect(state.sent).toHaveLength(1); expect(state.contacts).toHaveLength(0);
  state.timeOffset = 301_000;
  await page.getByLabel('当前账户密码', { exact: true }).fill('synthetic-password');
  await page.getByLabel('当前账户密码', { exact: true }).press('Enter');
  await expect(page.getByLabel('验证码', { exact: true })).toBeFocused();
  expect(state.sent).toHaveLength(2);
});

test('admin distinguishes saved settings from pending changes and can undo without a request', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 390, height: 700 });
  const state = await fixture(page, 'admin', value => { value.emailReady = false; });
  const email = page.getByRole('checkbox', { name: /邮箱验证码登录/ }), phone = page.getByRole('checkbox', { name: /手机短信登录/ });
  await expect(email).toBeDisabled();
  await phone.check();
  await expect(page.getByText('有未保存的修改。保存后，登录入口才会更新。', { exact: true })).toBeVisible();
  await expect(page.getByText('待启用', { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: '保存登录设置', exact: true })).toBeEnabled();
  expect(state.phone).toBe(false);
  await expect(page.locator('.login-security-note')).toContainText('任一登录开关变更都会让所有未使用验证码失效');
  await page.screenshot({ path: testInfo.outputPath('admin-pending-390.png'), fullPage: true });
  await page.getByRole('button', { name: '撤销本页修改', exact: true }).click();
  await expect(page.getByRole('button', { name: '重新读取', exact: true })).toBeFocused();
  await expect(phone).not.toBeChecked();
  await expect(page.getByRole('button', { name: '保存登录设置', exact: true })).toBeDisabled();
  expect(state.mutations).toHaveLength(0); await noHorizontalOverflow(page);
});

test('already enabled but unready admin state explains effective availability and still permits disabling', async ({ page }) => {
  const state = await fixture(page, 'admin', value => { value.email = true; value.emailReady = false; });
  await expect(page.getByText('已保存启用，发送服务未就绪，登录暂不可用', { exact: true })).toBeVisible();
  const email = page.getByRole('checkbox', { name: /邮箱验证码登录/ });
  await expect(email).toBeEnabled(); await email.uncheck();
  await expect(page.getByText('待关闭', { exact: true })).toBeVisible();
  expect(state.email).toBe(true);
  await page.getByRole('button', { name: '保存登录设置', exact: true }).click();
  await expect(page.getByText('登录方式已保存。', { exact: true })).toBeVisible();
  expect(state.email).toBe(false);
});
