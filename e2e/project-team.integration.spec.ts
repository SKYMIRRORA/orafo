import { readFileSync } from 'node:fs';
import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { expect, test, type BrowserContext, type Page } from '@playwright/test';

type FixtureUser = { id: string; name: string; password: string; role: string };
type Fixture = { projectId: string; branchId: string; targetId: string; workspaceId: string; plans: string[]; users: FixtureUser[]; solo: { projectId: string; branchId: string; targetId: string; planId: string; user: FixtureUser } };
const evidence = path.resolve(process.env.ORAFO_TEAM_EVIDENCE || '.local/project-team-verification/browser-r3');
const fixture = JSON.parse(readFileSync(process.env.ORAFO_TEAM_FIXTURE || path.join(evidence, 'fixture.json'), 'utf8')) as Fixture;
const origin = process.env.ORAFO_TEAM_ORIGIN || 'http://localhost:5296';
const dialog = (page: Page) => page.getByRole('dialog', { name: '项目协作', exact: true });
const apiPath = `/api/v1/projects/${fixture.projectId}`;

async function login(context: BrowserContext, role: string) {
  const user = fixture.users.find(user => user.role === role); if (!user) throw new Error(`Missing ${role} fixture identity`);
  const response = await context.request.post(`${origin}/api/v1/auth/login`, { data: { name: user.name, password: user.password } });
  expect(response.ok(), `Isolated ${role} login`).toBe(true); return user;
}
async function open(page: Page) {
  await page.goto(`${origin}/#editor/${fixture.projectId}`, { waitUntil: 'domcontentloaded' });
  await page.getByRole('button', { name: '项目协作', exact: true }).click();
  await expect(dialog(page)).toBeVisible(); await expect(dialog(page).getByRole('button', { name: '重新读取协作', exact: true })).toBeVisible();
  await expect(dialog(page).getByText('正在读取项目事项', { exact: true })).toHaveCount(0);
}
async function fresh(page: Page) {
  const response = page.waitForResponse(response => response.url().includes(`/projects/${fixture.projectId}/team?`) && response.ok());
  await dialog(page).getByRole('button', { name: '重新读取协作', exact: true }).click(); await response;
}
async function selectItem(page: Page, title: string) {
  await dialog(page).getByRole('tab', { name: /全部分工/ }).click();
  await dialog(page).locator('.pc-item').filter({ has: page.getByText(title, { exact: true }) }).click();
  await expect(dialog(page).getByRole('article', { name: '事项详情', exact: true }).getByRole('heading', { name: title, exact: true })).toBeVisible();
}
async function snapshot(page: Page) { const response = await page.request.get(`${origin}${apiPath}?branchId=${fixture.branchId}`); expect(response.ok()).toBe(true); return response.json(); }
async function runIds(page: Page) { const response = await page.request.get(`${origin}${apiPath}/team/executions?branchId=${fixture.branchId}`); expect(response.ok()).toBe(true); const body = await response.json(); return (body.plans ?? []).flatMap((plan: { tasks: { runId: string }[] }) => plan.tasks.map(task => task.runId)).sort(); }
async function geometry(page: Page, width: number) {
  await page.setViewportSize({ width, height: 900 });
  await dialog(page).locator('.project-collaboration').evaluate(node => { node.scrollTop = 0; });
  await expect.poll(async () => dialog(page).evaluate(node => node.scrollWidth <= node.clientWidth + 1)).toBe(true);
  await expect.poll(async () => { const bounds = await dialog(page).boundingBox(); return bounds ? Math.ceil(bounds.x + bounds.width) : Infinity; }).toBeLessThanOrEqual(width + 1);
  const bounds = await dialog(page).boundingBox(); expect(bounds).toBeTruthy(); expect(bounds!.x).toBeGreaterThanOrEqual(0); expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(width + 1);
  await page.screenshot({ path: path.join(evidence, `project-team-${width}.png`) });
  return bounds;
}

test('three real members assign, recover original ACK, submit and review a fixed result; agent binding stays original', async ({ browser }) => {
  await mkdir(evidence, { recursive: true });
  const contexts: BrowserContext[] = [], pages: Page[] = [], errors: string[] = [], writes: { role: string; path: string; action?: string }[] = [];
  const users = new Map<string, Fixture['users'][number]>();
  try {
    for (const role of ['owner','editor','reviewer']) {
      const context = await browser.newContext({ viewport: { width: 1440, height: 900 } }); contexts.push(context); users.set(role, await login(context, role));
      const page = await context.newPage(); pages.push(page); page.on('pageerror', error => errors.push(`${role}: ${error.message}`));
      page.on('request', request => { if (request.method() !== 'GET' && request.url().includes('/api/v1/')) { let body: { action?: string } = {}; try { body = request.postDataJSON() || {}; } catch { /* multipart and non-JSON records are still counted */ } writes.push({ role, path: new URL(request.url()).pathname, ...(body.action ? { action: body.action } : {}) }); } });
      await open(page);
    }
    const [owner, editor, reviewer] = pages, ownerUser = users.get('owner')!, editorUser = users.get('editor')!, reviewerUser = users.get('reviewer')!;
    const beforeRuns = await runIds(owner), beforeOverview = await (await owner.request.get(`${origin}${apiPath}/overview`)).json();
    const original = await snapshot(owner), target = original.entities.find((row: { id: string }) => row.id === fixture.targetId); expect(target).toBeTruthy();
    const title = `三人协作专项 ${Date.now()}`;
    let dropped = false;
    await contexts[0].route(`**/api/v1/projects/${fixture.projectId}/team/commands`, async route => {
      const body = route.request().postDataJSON() as { action: string; title?: string };
      if (!dropped && body.action === 'create' && body.title === title) { const response = await route.fetch(); expect(response.ok()).toBe(true); dropped = true; await route.abort('failed'); }
      else await route.continue();
    });
    await dialog(owner).getByRole('button', { name: '安排工作', exact: true }).click();
    const form = dialog(owner).getByRole('form', { name: '安排工作', exact: true });
    await form.getByRole('textbox', { name: '事项标题', exact: true }).fill(title);
    await form.getByRole('textbox', { name: '事项目标', exact: true }).fill('把第三镜正式内容交给指定审核人检查，前两镜和声音保持原工程；本次只验收协作，不调用模型。');
    await form.getByRole('combobox', { name: '事项负责人', exact: true }).selectOption(editorUser.id);
    const reviewers = form.getByRole('group', { name: '审核人', exact: true });
    await reviewers.getByRole('checkbox', { name: reviewerUser.name, exact: true }).check(); await reviewers.getByRole('checkbox', { name: `${ownerUser.name}（我）`, exact: true }).uncheck();
    await form.getByRole('group', { name: /本次目标/ }).locator('label').filter({ hasText: target.title }).getByRole('checkbox').check();
    await form.getByRole('button', { name: '分派工作', exact: true }).click();
    await expect(dialog(owner).getByText('上一次操作待核对', { exact: true })).toBeVisible(); await expect.poll(() => dropped).toBe(true);
    const durable = await owner.evaluate(async () => {
      const db = await new Promise<IDBDatabase>((resolve, reject) => { const request = indexedDB.open('orafo:browser-operation-slots:v1', 1); request.onerror = () => reject(request.error); request.onsuccess = () => resolve(request.result); });
      try {
        return await new Promise<{ key: string; raw: string }[]>((resolve, reject) => {
          const tx = db.transaction('slots', 'readonly'), store = tx.objectStore('slots'), rows: { key: string; raw: string }[] = [], request = store.openCursor();
          request.onsuccess = () => { const cursor = request.result; if (!cursor) return; if (String(cursor.key).startsWith('orafo:project-team-command:v1:') && typeof cursor.value?.raw === 'string') rows.push({ key: String(cursor.key), raw: cursor.value.raw }); cursor.continue(); };
          tx.oncomplete = () => resolve(rows); tx.onerror = () => reject(tx.error); tx.onabort = () => reject(tx.error);
        });
      } finally { db.close(); }
    });
    expect(durable).toHaveLength(1); expect(durable[0].raw).not.toContain('事项目标'); expect(durable[0].raw).not.toContain(title);
    // A stale renderer's empty projection cannot make the durable unknown disappear.
    await owner.evaluate(key => localStorage.setItem(key + ':idb-projection:v1', JSON.stringify({ version: 1, raw: null })), durable[0].key);
    const secondOwner = await contexts[0].newPage(); await open(secondOwner);
    await expect(dialog(secondOwner).getByText('上一次操作待核对', { exact: true })).toBeVisible();
    await expect(dialog(secondOwner).locator('.pc-recovery code')).toHaveText(JSON.parse(durable[0].raw).commandId);
    await secondOwner.close();
    await owner.reload({ waitUntil: 'domcontentloaded' }); await owner.getByRole('button', { name: '项目协作', exact: true }).click();
    await expect(dialog(owner).getByRole('textbox', { name: '事项标题', exact: true })).toHaveValue(title);
    await dialog(owner).getByRole('button', { name: '读取原回执', exact: true }).click();
    await expect(dialog(owner).getByText('已读取原操作回执，没有重新提交。', { exact: true })).toBeVisible();
    expect(writes.filter(row => row.role === 'owner' && row.action === 'create')).toHaveLength(1);
    await selectItem(owner, title);
    await dialog(owner).getByRole('textbox', { name: '事项说明与审核意见', exact: true }).fill('其他成员更新前填写的旧安排，焦点刷新须保留原基线。');
    const originalNote = await dialog(owner).getByRole('textbox', { name: '事项说明与审核意见', exact: true }).elementHandle(); expect(originalNote).toBeTruthy();
    await dialog(owner).getByRole('button', { name: '查看项目协作帮助', exact: true }).click();
    const help = owner.getByRole('dialog', { name: '帮助中心', exact: true }); await expect(help).toBeVisible();
    await expect(help.getByRole('main', { name: '帮助正文', exact: true }).getByRole('heading', { name: '项目协作与智能体分工', exact: true })).toBeInViewport();
    await help.getByRole('button', { name: '关闭帮助', exact: true }).click();
    await expect(dialog(owner).getByRole('article', { name: '事项详情', exact: true }).getByRole('heading', { name: title, exact: true })).toBeVisible();
    await expect(dialog(owner).getByRole('tab', { name: /全部分工/ })).toHaveAttribute('aria-selected', 'true');
    await expect(dialog(owner).getByRole('textbox', { name: '事项说明与审核意见', exact: true })).toHaveValue('其他成员更新前填写的旧安排，焦点刷新须保留原基线。');
    expect(await originalNote!.evaluate(node => node.isConnected && node === document.querySelector('.project-collaboration textarea[aria-label="事项说明与审核意见"]'))).toBe(true);
    await fresh(editor); await selectItem(editor, title); await dialog(editor).getByRole('button', { name: '接收工作', exact: true }).click();
    await expect(dialog(editor).getByText('已接收工作，没有启动模型。', { exact: true })).toBeVisible();
    await fresh(owner); await expect(dialog(owner).locator('.pc-stale')).toBeVisible();
    await expect(dialog(owner).getByRole('textbox', { name: '事项说明与审核意见', exact: true })).toHaveValue('其他成员更新前填写的旧安排，焦点刷新须保留原基线。');
    await dialog(owner).locator('summary').filter({ hasText: /^调整责任安排$/ }).click(); await expect(dialog(owner).getByRole('button', { name: '确认新的安排', exact: true })).toBeDisabled();
    await dialog(owner).locator('summary').filter({ hasText: /^调整责任安排$/ }).click();
    await dialog(editor).getByRole('button', { name: '读取原计划', exact: true }).click();
    const plans = dialog(editor).getByRole('combobox', { name: '绑定原执行任务', exact: true }); await expect.poll(async () => plans.locator('option').count()).toBeGreaterThan(2);
    await plans.selectOption({ index: 1 }); await dialog(editor).getByRole('button', { name: '关联', exact: true }).click(); await expect(dialog(editor).getByText('原任务已关联，没有新增执行。', { exact: true })).toBeVisible();
    expect(await runIds(owner)).toEqual(beforeRuns);
    await dialog(editor).locator('summary').filter({ hasText: /^提交固定成果$/ }).click();
    await dialog(editor).getByRole('group', { name: /正式成果/ }).locator('label').filter({ hasText: target.title }).getByRole('checkbox').check();
    await dialog(editor).getByRole('textbox', { name: '事项说明与审核意见', exact: true }).fill('请检查已保存的第三镜固定内容，原生产执行未改。');
    await dialog(editor).getByRole('button', { name: '提交这一版', exact: true }).click();
    await expect(dialog(editor).getByText('这一版成果已提交，指定审核人可查看。', { exact: true })).toBeVisible();
    await fresh(reviewer); await selectItem(reviewer, title);
    await expect(dialog(reviewer).getByRole('button', { name: '安排工作', exact: true })).toHaveCount(0);
    await dialog(reviewer).locator('.pc-previews summary').filter({ hasText: `查看${target.title} v${target.revision}` }).click();
    await expect(dialog(reviewer).locator('.pc-previews pre').first()).not.toBeEmpty();
    await dialog(reviewer).getByRole('textbox', { name: '事项说明与审核意见', exact: true }).fill('已检查本次固定成果。这里只批准事项结果，不批准整项目交付。');
    await dialog(reviewer).getByRole('button', { name: '通过这一版', exact: true }).click();
    await expect(dialog(reviewer).getByText('已登记这一版成果的审核决定。', { exact: true })).toBeVisible();
    await fresh(owner); await selectItem(owner, title);
    await expect(dialog(owner).getByRole('article', { name: '事项详情', exact: true }).locator('.pc-state')).toHaveText('已完成');
    const afterOverview = await (await owner.request.get(`${origin}${apiPath}/overview`)).json();
    expect(afterOverview.phase).toEqual(beforeOverview.phase); expect(await runIds(owner)).toEqual(beforeRuns);
    const widths = []; for (const width of [1440,390,320]) widths.push({ width, bounds: await geometry(owner,width) });
    await owner.setViewportSize({ width: 1440, height: 900 });
    await dialog(owner).getByRole('tab', { name: '智能体协助', exact: true }).click();
    await expect(dialog(owner).getByRole('button', { name: '打开文字返工', exact: true })).toBeEnabled();
    await expect(dialog(owner).getByText('下方多岗协作处理公开网页和 Python 素材研究。先固定输入、读取报价，再明确确认执行；不会自动制作整部作品。', { exact: true })).toBeVisible();
    await expect(dialog(owner).locator('.ew-section').filter({ hasText: '多智能体协作' }).locator(':scope > summary')).toBeVisible();
    await dialog(owner).getByRole('button', { name: 'Close', exact: true }).click();
    const draftBox = owner.getByRole('textbox', { name: '给创作助手的要求', exact: true });
    await expect(draftBox).toBeVisible(); const text = '弹窗关闭后保留的原创作想法，尚未发送。'; await draftBox.fill(text); await owner.getByRole('button', { name: '项目协作', exact: true }).click(); await dialog(owner).getByRole('button', { name: 'Close', exact: true }).click(); await expect(draftBox).toHaveValue(text);
    expect(writes.filter(row => row.path.startsWith('/api/v1/runtime/') && row.path !== '/api/v1/runtime/')).toEqual([]);
    expect(errors).toEqual([]);
    await writeFile(path.join(evidence, 'project-team-ui-verification.json'), JSON.stringify({ title, widths, teamWrites: writes.filter(row => row.path.endsWith('/team/commands')), otherWrites: writes.filter(row => !row.path.endsWith('/team/commands')), pageErrors: errors, beforeRuns, afterRuns: await runIds(owner), phaseBefore: beforeOverview.phase, phaseAfter: afterOverview.phase, lostCreateAckRecoveredByOriginalGet: true, durableUnknownSurvivedStaleRendererProjection: true, exactHelpHeadingAndOriginalDomDraftRestored: true, staleDraftBlockedAfterOtherMemberAction: true, reviewerReadSameVersionManuscript: true }, null, 2));
  } finally { for (const context of contexts) await context.close(); }
});

test('one real person links two existing agent tasks without creating new Runs and reaches the original creation entry', async ({ browser }) => {
  const { solo } = fixture; expect(solo).toBeTruthy();
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const response = await context.request.post(`${origin}/api/v1/auth/login`, { data: { name: solo.user.name, password: solo.user.password } }); expect(response.ok()).toBe(true);
  const page = await context.newPage(), errors: string[] = [], runtimeWrites: string[] = []; page.on('pageerror', error => errors.push(error.message)); page.on('request', request => { if (request.method() !== 'GET' && request.url().includes('/api/v1/runtime/')) runtimeWrites.push(request.url()); });
  try {
    await page.goto(`${origin}/#editor/${solo.projectId}`, { waitUntil: 'domcontentloaded' }); await page.getByRole('button', { name: '项目协作', exact: true }).click();
    await expect(dialog(page).getByText('我的项目', { exact: false })).toBeVisible();
    await expect(dialog(page).getByRole('tab', { name: /待我处理/ })).toHaveAttribute('aria-selected', 'true');
    const initial = await (await page.request.get(`${origin}/api/v1/projects/${solo.projectId}/team/executions?branchId=${solo.branchId}`)).json();
    expect(initial.plans).toHaveLength(1); expect(initial.plans[0].tasks).toHaveLength(2); const runs = initial.plans[0].tasks.map((task: { runId: string }) => task.runId).sort();
    const original = await (await page.request.get(`${origin}/api/v1/projects/${solo.projectId}?branchId=${solo.branchId}`)).json(), target = original.entities.find((row: { id: string }) => row.id === solo.targetId);
    await dialog(page).getByRole('button', { name: '安排工作', exact: true }).click(); const form = dialog(page).getByRole('form', { name: '安排工作', exact: true });
    const soloTitle = `一个人的双任务制作 ${Date.now()}`; await form.getByRole('textbox', { name: '事项标题', exact: true }).fill(soloTitle); await form.getByRole('textbox', { name: '事项目标', exact: true }).fill('把已有的两个制作任务连到当前工作，逐项读取真实状态；不开始新模型。');
    await form.getByRole('group', { name: /本次目标/ }).locator('label').filter({ hasText: target.title }).getByRole('checkbox').check(); await form.getByRole('button', { name: '分派工作', exact: true }).click();
    await expect(dialog(page).getByText('工作已分派，接收后由负责人决定怎样制作。', { exact: true })).toBeVisible();
    await selectItem(page, soloTitle); await dialog(page).getByRole('button', { name: '接收工作', exact: true }).click(); await expect(dialog(page).getByText('已接收工作，没有启动模型。', { exact: true })).toBeVisible(); const choice = dialog(page).getByRole('combobox', { name: '绑定原执行任务', exact: true }); await expect(choice.locator('option')).toHaveCount(3);
    for (const index of [1,2]) { await choice.selectOption({ index }); await dialog(page).getByRole('button', { name: '关联', exact: true }).click(); await expect(dialog(page).getByText('原任务已关联，没有新增执行。', { exact: true })).toBeVisible(); }
    await expect(dialog(page).locator('.pc-execution')).toHaveCount(2);
    const after = await (await page.request.get(`${origin}/api/v1/projects/${solo.projectId}/team/executions?branchId=${solo.branchId}`)).json(); expect(after.plans[0].tasks.map((task: { runId: string }) => task.runId).sort()).toEqual(runs);
    await page.screenshot({ path: path.join(evidence, 'project-team-solo-1440.png') });
    await dialog(page).getByRole('tab', { name: '智能体协助', exact: true }).click(); await expect(dialog(page).getByText(/下方多岗协作处理公开网页和 Python 素材研究/)).toBeVisible();
    await dialog(page).getByRole('button', { name: '打开文字返工', exact: true }).click(); await expect(page.getByRole('dialog', { name: '文字返工与审校', exact: true })).toBeVisible();
    expect(runtimeWrites).toEqual([]); expect(errors).toEqual([]);
    await writeFile(path.join(evidence,'project-team-solo-verification.json'),JSON.stringify({ originalPlanId: solo.planId, originalRunIds: runs, boundTasks: 2, runtimeWrites, pageErrors: errors, actualSingleMemberWorkspace: true, originalCreativeEntryOpened: true },null,2));
  } finally { await context.close(); }
});
