import { expect, test, type Page } from '@playwright/test';
import { prepare, recordLedger } from './help-test-fixtures';

const message = {
  id: '4f66f608-4638-4c20-884e-470713a734d2', kind: 'notice', title: '原消息标题', summary: '原消息摘要',
  body: '原消息正文。', modelId: '', replacementModelId: '', subject: 'studio', action: 'none', pinned: false,
  publishedAt: '', read: false, revision: 7, status: 'draft', createdAt: '2026-10-26T00:00:00Z', updatedAt: '2026-10-26T00:00:00Z', readCount: 0,
};
const edited = { title: '还没保存的标题', summary: '切到其他页面也要保留这段摘要。', body: '这份未提交的消息正文需要原样找回。\n\n来源、换行和标点都保留。' };

async function route(page: Page, hash: string) {
  await page.evaluate(next => { location.hash = next; }, hash);
  await expect.poll(() => new URL(page.url()).hash).toBe(hash);
}

async function expectDraft(page: Page) {
  const composer = page.locator('.platform-messages');
  await expect(composer.getByRole('textbox', { name: '标题', exact: true })).toHaveValue(edited.title);
  await expect(composer.getByRole('textbox', { name: '摘要', exact: true })).toHaveValue(edited.summary);
  await expect(composer.getByRole('textbox', { name: '正文', exact: true })).toHaveValue(edited.body);
}

for (const width of [1280, 390, 320]) {
  for (const editing of [false, true]) {
    test(`普通消息${editing ? '原版本编辑' : '新建'}跨页保稿 ${width}`, async ({ page }, testInfo) => {
      await page.setViewportSize({ width, height: 840 });
      const fixture = await prepare(page, { startPath: '/#messages', savedDraft: '', managedMessages: editing ? [message] : [] });
      try {
        const root = page.locator('.platform-messages');
        await expect(root).toBeVisible();
        if (editing) {
          await root.getByRole('button', { name: /发布管理/ }).click();
          await root.locator('.platform-message-row').filter({ hasText: message.title }).click();
          await root.getByRole('button', { name: '编辑消息', exact: true }).click();
        } else await root.getByRole('button', { name: '写消息', exact: true }).click();
        await root.getByRole('textbox', { name: '标题', exact: true }).fill(edited.title);
        await root.getByRole('textbox', { name: '摘要', exact: true }).fill(edited.summary);
        await root.getByRole('textbox', { name: '正文', exact: true }).fill(edited.body);
        await route(page, '#projects');
        await expect(root).toHaveCount(0);
        await route(page, '#messages');
        await expectDraft(page);
        expect(fixture.ledger.writes).toEqual([]);
        expect(fixture.ledger.unhandled).toEqual([]);
        expect(fixture.ledger.pageErrors).toEqual([]);
      } finally { await recordLedger({ page }, testInfo); }
    });
  }
}

test('普通消息草稿按账号隔离，切回本人恢复原输入', async ({ page }, testInfo) => {
  const fixture = await prepare(page, { startPath: '/#messages', savedDraft: '' });
  const accountA = fixture.session;
  const accountB = { ...accountA, user: { ...accountA.user, id: 'aa417fb5-0d37-482d-851f-991adbf98511', name: '另一个账号' }, workspace: { ...accountA.workspace, id: 'bb5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: '另一个工作室' }, csrfToken: 'message-draft-account-b' };
  const switchAccount = async (session: typeof accountA) => {
    fixture.setSession(session);
    const read = page.waitForResponse(response => new URL(response.url()).pathname === '/api/v1/auth/session' && response.status() === 200);
    await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'isolated-other-window', nonce: crypto.randomUUID() }) })));
    await read;
  };
  try {
    let root = page.locator('.platform-messages');
    await root.getByRole('button', { name: '写消息', exact: true }).click();
    await root.getByRole('textbox', { name: '标题', exact: true }).fill(edited.title);
    await root.getByRole('textbox', { name: '摘要', exact: true }).fill(edited.summary);
    await root.getByRole('textbox', { name: '正文', exact: true }).fill(edited.body);
    await route(page, '#projects');
    await switchAccount(accountB);
    await route(page, '#messages');
    root = page.locator('.platform-messages');
    await expect(root).toBeVisible();
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveCount(0);
    await root.getByRole('button', { name: '写消息', exact: true }).click();
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveValue('');
    await root.getByRole('textbox', { name: '标题', exact: true }).fill('账号B自己的草稿');
    await route(page, '#projects');
    await switchAccount(accountA);
    await route(page, '#messages');
    await expectDraft(page);
    await route(page, '#projects');
    await switchAccount(accountB);
    await route(page, '#messages');
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveValue('账号B自己的草稿');
    expect(fixture.ledger.writes).toEqual([]);
    expect(fixture.ledger.unhandled).toEqual([]);
    expect(fixture.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, testInfo); }
});

test('本机存储不可写时，普通消息跨页仍保留本窗口草稿', async ({ page }, testInfo) => {
  await page.addInitScript(() => {
    const original = Storage.prototype.setItem;
    Storage.prototype.setItem = function(key, value) {
      if (key.startsWith('orafo:editor-draft:v1:')) throw new DOMException('Isolated draft storage is full', 'QuotaExceededError');
      return original.call(this, key, value);
    };
  });
  const fixture = await prepare(page, { startPath: '/#messages', savedDraft: '' });
  try {
    const root = page.locator('.platform-messages');
    await root.getByRole('button', { name: '写消息', exact: true }).click();
    await root.getByRole('textbox', { name: '标题', exact: true }).fill(edited.title);
    await root.getByRole('textbox', { name: '摘要', exact: true }).fill(edited.summary);
    await root.getByRole('textbox', { name: '正文', exact: true }).fill(edited.body);
    await route(page, '#projects');
    await expect(root).toHaveCount(0);
    await route(page, '#messages');
    await expectDraft(page);
    expect(fixture.ledger.writes).toEqual([]);
    expect(fixture.ledger.unhandled).toEqual([]);
    expect(fixture.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, testInfo); }
});

test('找回旧版本编辑不会把原CAS版本升级为后来服务端版本', async ({ page }, testInfo) => {
  const fixture = await prepare(page, { startPath: '/#messages', savedDraft: '' });
  let revision = message.revision;
  const patches: Record<string, unknown>[] = [];
  await page.route('**/api/v1/messages/manage', async request => {
    if (request.request().method() !== 'GET') return request.fallback();
    fixture.ledger.reads.push('/api/v1/messages/manage');
    return request.fulfill({ json: { items: [{ ...message, revision }], readers: 1, truncated: false } });
  });
  await page.route(`**/api/v1/messages/${message.id}`, async request => {
    if (request.request().method() !== 'PATCH') return request.fallback();
    fixture.ledger.writes.push(`PATCH /api/v1/messages/${message.id}`);
    patches.push(request.request().postDataJSON());
    return request.fulfill({ status: 409, json: { code: 'revision_conflict', message: '原消息已被其他窗口修改' } });
  });
  try {
    const root = page.locator('.platform-messages');
    await root.getByRole('button', { name: '刷新消息', exact: true }).click();
    await root.getByRole('button', { name: /发布管理/ }).click();
    await root.locator('.platform-message-row').filter({ hasText: message.title }).click();
    await root.getByRole('button', { name: '编辑消息', exact: true }).click();
    await root.getByRole('textbox', { name: '标题', exact: true }).fill(edited.title);
    await root.getByRole('textbox', { name: '摘要', exact: true }).fill(edited.summary);
    await root.getByRole('textbox', { name: '正文', exact: true }).fill(edited.body);
    await route(page, '#projects');
    revision = 9;
    await route(page, '#messages');
    await expectDraft(page);
    expect(patches).toEqual([]);
    await root.getByRole('button', { name: '保存草稿', exact: true }).click();
    await expect.poll(() => patches.length).toBe(1);
    expect(patches[0]).toMatchObject({ expectedRevision: 7, title: edited.title, summary: edited.summary, body: edited.body });
    await expect(root.getByText(/请核对原消息版本/)).toBeVisible();
    await expectDraft(page);
    expect(fixture.ledger.writes).toEqual([`PATCH /api/v1/messages/${message.id}`]);
    expect(fixture.ledger.unhandled).toEqual([]);
    expect(fixture.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, testInfo); }
});

test('未确认的原提交优先找回，不因本机草稿自动保存或发布', async ({ page }, testInfo) => {
  const fixture = await prepare(page, { startPath: '/#messages', savedDraft: '' });
  try {
    const root = page.locator('.platform-messages');
    await root.getByRole('button', { name: '写消息', exact: true }).click();
    await root.getByRole('textbox', { name: '标题', exact: true }).fill('尚未提交的本机输入');
    await route(page, '#projects');
    const pending = { kind: 'create', expectedRevision: 0, clientRequestId: 'cc417fb5-0d37-482d-851f-991adbf98511', draft: { kind: 'notice', title: '原提交仍需核对', summary: '这次提交的结果尚未确认。', body: '恢复仍沿原请求标识，不重新发送。', modelId: '', replacementModelId: '', subject: 'studio', action: 'none', pinned: false, startsAt: '', endsAt: '', publish: false } };
    const journalKey = `orafo.messages.pending.${fixture.session.workspace.id}:${fixture.session.user.id}`;
    await page.evaluate(({ key, value }) => sessionStorage.setItem(key, JSON.stringify(value)), { key: journalKey, value: pending });
    await route(page, '#messages');
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveValue(pending.draft.title);
    await expect(root.getByText('上次提交的结果尚未核对。请先找回原记录，避免重复保存或发布。')).toBeVisible();
    await expect(root.getByRole('button', { name: '保存草稿', exact: true })).toBeDisabled();
    expect(await page.evaluate(key => JSON.parse(sessionStorage.getItem(key)!), journalKey)).toEqual(pending);
    expect(fixture.ledger.writes).toEqual([]);
    expect(fixture.ledger.unhandled).toEqual([]);
    expect(fixture.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, testInfo); }
});

test('明确丢弃才清理自己的本机消息草稿', async ({ page }, testInfo) => {
  const fixture = await prepare(page, { startPath: '/#messages', savedDraft: '' });
  try {
    const root = page.locator('.platform-messages');
    await root.getByRole('button', { name: '写消息', exact: true }).click();
    await root.getByRole('textbox', { name: '标题', exact: true }).fill(edited.title);
    await root.getByRole('button', { name: '关闭编辑', exact: true }).click();
    const dialog = page.getByRole('alertdialog', { name: '保留这次编辑？', exact: true });
    await expect(dialog).toBeVisible();
    await dialog.getByRole('button', { name: '继续编辑', exact: true }).click();
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveValue(edited.title);
    await root.getByRole('button', { name: '关闭编辑', exact: true }).click();
    await dialog.getByRole('button', { name: '丢弃并离开', exact: true }).click();
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveCount(0);
    await route(page, '#projects');
    await route(page, '#messages');
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveCount(0);
    await root.getByRole('button', { name: '写消息', exact: true }).click();
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveValue('');
    expect(fixture.ledger.writes).toEqual([]);
    expect(fixture.ledger.unhandled).toEqual([]);
    expect(fixture.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, testInfo); }
});

test('刷新恢复本机输入，保持零自动提交', async ({ page }, testInfo) => {
  const fixture = await prepare(page, { startPath: '/#messages', savedDraft: '' });
  try {
    const root = page.locator('.platform-messages');
    await root.getByRole('button', { name: '写消息', exact: true }).click();
    await root.getByRole('textbox', { name: '标题', exact: true }).fill(edited.title);
    await root.getByRole('textbox', { name: '摘要', exact: true }).fill(edited.summary);
    await root.getByRole('textbox', { name: '正文', exact: true }).fill(edited.body);
    page.once('dialog', dialog => dialog.accept());
    await page.reload({ waitUntil: 'domcontentloaded' });
    await expectDraft(page);
    expect(fixture.ledger.writes).toEqual([]);
    expect(fixture.ledger.unhandled).toEqual([]);
    expect(fixture.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, testInfo); }
});

test('失去消息管理权限立即隐藏旧编辑，恢复本人权限后仍保稿', async ({ page }, testInfo) => {
  const fixture = await prepare(page, { startPath: '/#messages', savedDraft: '' });
  const owner = fixture.session;
  const verifySession = async (session: typeof owner) => {
    fixture.setSession(session);
    const response = page.waitForResponse(value => new URL(value.url()).pathname === '/api/v1/auth/session' && value.status() === 200);
    await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'isolated-permission-change', nonce: crypto.randomUUID() }) })));
    await response;
  };
  try {
    const root = page.locator('.platform-messages');
    await root.getByRole('button', { name: '写消息', exact: true }).click();
    await root.getByRole('textbox', { name: '标题', exact: true }).fill(edited.title);
    await root.getByRole('textbox', { name: '摘要', exact: true }).fill(edited.summary);
    await root.getByRole('textbox', { name: '正文', exact: true }).fill(edited.body);
    await verifySession({ ...owner, role: 'editor', user: { ...owner.user, role: 'editor' }, workspace: { ...owner.workspace, role: 'editor' } });
    await expect(root).toBeVisible();
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveCount(0);
    await expect(root.getByRole('button', { name: /写消息|发布管理|保存草稿|发布消息/ })).toHaveCount(0);
    await verifySession(owner);
    await expectDraft(page);
    expect(fixture.ledger.writes).toEqual([]);
    expect(fixture.ledger.unhandled).toEqual([]);
    expect(fixture.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, testInfo); }
});

test('核对已保存的原更新后清理原草稿，临时提交标识不令旧稿复活', async ({ page }, testInfo) => {
  const managed = { ...message };
  const fixture = await prepare(page, { startPath: '/#messages', savedDraft: '', managedMessages: [managed] });
  await page.route(`**/api/v1/messages/${message.id}`, async request => {
    if (request.request().method() !== 'GET') return request.fallback();
    fixture.ledger.reads.push(`/api/v1/messages/${message.id}`);
    Object.assign(managed, edited, { revision: 8 });
    return request.fulfill({ json: managed });
  });
  try {
    const root = page.locator('.platform-messages');
    await root.getByRole('button', { name: /发布管理/ }).click();
    await root.locator('.platform-message-row').filter({ hasText: message.title }).click();
    await root.getByRole('button', { name: '编辑消息', exact: true }).click();
    await root.getByRole('textbox', { name: '标题', exact: true }).fill(edited.title);
    await root.getByRole('textbox', { name: '摘要', exact: true }).fill(edited.summary);
    await root.getByRole('textbox', { name: '正文', exact: true }).fill(edited.body);
    await route(page, '#projects');
    const pending = { kind: 'update', id: message.id, expectedRevision: 7, clientRequestId: 'dd417fb5-0d37-482d-851f-991adbf98511', draft: { kind: 'notice', ...edited, modelId: '', replacementModelId: '', subject: 'studio', action: 'none', pinned: false, startsAt: '', endsAt: '', publish: false } };
    const key = `orafo.messages.pending.${fixture.session.workspace.id}:${fixture.session.user.id}`;
    await page.evaluate(({ key, pending }) => sessionStorage.setItem(key, JSON.stringify(pending)), { key, pending });
    await route(page, '#messages');
    await expectDraft(page);
    await root.getByRole('button', { name: '核对原消息状态', exact: true }).click();
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveCount(0);
    await expect.poll(() => page.evaluate(key => sessionStorage.getItem(key), key)).toBeNull();
    await route(page, '#projects');
    await route(page, '#messages');
    await expect(root.getByRole('textbox', { name: '标题', exact: true })).toHaveCount(0);
    expect(fixture.ledger.reads).toContain(`/api/v1/messages/${message.id}`);
    expect(fixture.ledger.writes).toEqual([]);
    expect(fixture.ledger.unhandled).toEqual([]);
    expect(fixture.ledger.pageErrors).toEqual([]);
  } finally { await recordLedger({ page }, testInfo); }
});
