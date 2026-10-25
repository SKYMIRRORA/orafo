import { expect, test, type Page } from '@playwright/test';
import { recordLedger } from './help-test-fixtures';
import { memoryFixture } from './personal-memory-fixture';
const settings = (page: Page) => page.getByLabel('个人智能体设置', { exact: true });
const personal = (page: Page) => page.getByRole('dialog', { name: '个人智能体', exact: true });
const workspace = (page: Page) => personal(page).getByRole('region', { name: '小拍个人智能体工作区', exact: true });
test.afterEach(recordLedger);
async function openSettings(page: Page, ready = true) {
  if ((page.viewportSize()?.width ?? 1280) < 768) await page.getByRole('button', { name: 'Toggle Sidebar', exact: true }).click();
  await page.getByRole('button', { name: '设置', exact: true }).click();
  await page.getByRole('tab', { name: '个人智能体', exact: true }).click();
  await expect(settings(page).getByRole('textbox', { name: '助手名字', exact: true })).toBeVisible();
  if (ready) await expect(settings(page).getByRole('textbox', { name: '助手名字', exact: true })).toBeEnabled();
}
async function rememberIntent(page: Page, text: string) {
  await workspace(page).getByRole('textbox', { name: '给个人智能体的请求', exact: true }).fill(text);
  await workspace(page).getByRole('button', { name: '发送给个人智能体', exact: true }).click();
  await expect(page.getByRole('region', { name: '个人记忆审阅', exact: true })).toBeVisible();
}
test('correction-chain and CAS refusals preserve successful read state and original input', async ({ page }) => {
  const f = await memoryFixture(page, true); await openSettings(page);
  const old = settings(page).locator('.pa-memories>li').filter({ hasText: f.original.text });
  await old.getByRole('button', { name: '启用', exact: true }).click();
  await expect(settings(page).getByRole('alert')).toContainText('更正链已有启用');
  await expect(settings(page)).not.toContainText('内容还没有读出来'); await expect(settings(page).getByRole('region', { name: '下一轮怎么用', exact: true })).toBeVisible();
  const current = settings(page).locator('.pa-memories>li').filter({ hasText: f.corrected.text });
  await current.getByRole('button', { name: '编辑', exact: true }).click(); const text = settings(page).getByRole('textbox', { name: '修改个人记忆', exact: true }); await text.fill('保留当前修改'); f.failNextCAS();
  await settings(page).getByRole('button', { name: '保存修改', exact: true }).click();
  await expect(settings(page).getByRole('alert')).toContainText('版本已变化'); await expect(text).toHaveValue('保留当前修改'); await expect(settings(page)).not.toContainText('内容还没有读出来');
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for(const width of [1280,390,320]) test(`lost ACK survives close and refresh and recovers only the original command at ${width}`, async ({ page }) => {
  await page.setViewportSize({width,height:900}); const f = await memoryFixture(page); await openSettings(page); f.loseNextWrite();
  await settings(page).getByRole('textbox', { name: '新增个人记忆', exact: true }).fill('丢响应前确认的自然光偏好');
  await settings(page).getByRole('button', { name: '记住', exact: true }).click();
  await expect(settings(page).getByRole('alert')).toContainText('尚未确认'); expect(f.commands).toHaveLength(1);
  const originalID = f.commands[0].body.messageId;
  await page.reload(); await openSettings(page, false);
  await expect(settings(page)).toContainText(String(originalID));
  expect(await settings(page).getByRole('region',{name:'原个人资料操作',exact:true}).evaluate(element=>element.scrollWidth<=element.clientWidth+1)).toBe(true);
  await settings(page).getByRole('button', { name: '查询原操作', exact: true }).click();
  await expect(settings(page)).toContainText('原操作已确认完成'); expect(f.commands).toHaveLength(1);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});
test('successful mutation and failed current read remain distinct until explicit refresh', async ({ page }) => {
  const f = await memoryFixture(page, true); await openSettings(page); f.failReads(503);
  const current = settings(page).locator('.pa-memories>li').filter({ hasText: f.corrected.text });
  await current.getByRole('button', { name: '停用', exact: true }).click();
  await expect(settings(page).locator('.pa-notice')).toContainText('个人记忆已更新');
  await expect(settings(page)).toContainText('待读取 / 256');
  await expect(settings(page).locator('.pa-memories')).not.toContainText('可检索');
  await expect(settings(page).getByRole('region', { name: '下一轮怎么用', exact: true })).toHaveCount(0);
  expect(f.rows(f.session.user.id).find(value => value.id === f.corrected.id)?.status).toBe('inactive');
  const before = f.commands.length; f.failReads();
  await settings(page).getByRole('button', { name: '刷新', exact: true }).click();
  await expect(settings(page).getByRole('region', { name: '下一轮怎么用', exact: true })).toBeVisible();
  await expect(current.getByRole('button', { name: '启用', exact: true })).toBeEnabled(); expect(f.commands).toHaveLength(before);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('initial unavailable memory read is unknown and blocks natural save until explicit reread',async({page})=>{
  const f=await memoryFixture(page); f.failReads(503); await openSettings(page);
  await expect(settings(page)).toContainText('不能判断是否为空'); await expect(settings(page)).not.toContainText('还没有个人记忆');
  await settings(page).getByRole('button',{name:'打开个人智能体对话',exact:true}).click(); await rememberIntent(page,'记住：读回成功后才保存');
  const review=page.getByRole('region',{name:'个人记忆审阅',exact:true}); await expect(review.getByRole('alert')).toContainText('无法读取');
  await expect(review).not.toContainText('此范围还没有记忆'); await expect(review.getByRole('button',{name:'保存这条记忆',exact:true})).toBeDisabled(); expect(f.commands).toEqual([]);
  f.failReads(); await review.getByRole('button',{name:'重新读取',exact:true}).click(); await expect(review.getByRole('button',{name:'保存这条记忆',exact:true})).toBeEnabled(); expect(f.commands).toEqual([]);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const width of [1280, 390, 320]) test(`normal App natural remember correct cancel forget and refresh at ${width}`, async ({ page }) => {
  await page.setViewportSize({ width, height: 900 }); const f = await memoryFixture(page); await openSettings(page);
  await settings(page).getByRole('button', { name: '打开个人智能体对话', exact: true }).click();
  await workspace(page).getByRole('checkbox', { name: '使用个人记忆', exact: true }).uncheck();
  await expect(workspace(page).getByRole('checkbox', { name: '使用个人记忆', exact: true })).not.toBeChecked();
  await rememberIntent(page, '记住：我偏好自然光'); const review = page.getByRole('region', { name: '个人记忆审阅', exact: true });
  await review.getByRole('button', { name: '保存这条记忆', exact: true }).click();
  await expect(review).toHaveCount(0); expect(f.commands).toHaveLength(1); const first = f.rows(f.session.user.id)[0];
  await rememberIntent(page, '更正偏好：我偏好侧光'); await review.getByRole('combobox', { name: '选择已有个人记忆', exact: true }).selectOption(first.id);
  await review.getByRole('button', { name: '审阅更正', exact: true }).click();
  await review.getByRole('button', { name: '返回编辑', exact: true }).click(); expect(f.commands).toHaveLength(1);
  await review.getByRole('button', { name: '取消', exact: true }).click(); await expect(review).toHaveCount(0); expect(f.commands).toHaveLength(1);
  await rememberIntent(page, '更正偏好：我偏好侧光'); await review.getByRole('combobox', { name: '选择已有个人记忆', exact: true }).selectOption(first.id);
  await review.getByRole('button', { name: '审阅更正', exact: true }).click(); await review.getByRole('button', { name: '确认并执行', exact: true }).click(); await expect(review).toHaveCount(0);
  const current = f.rows(f.session.user.id).find(value => value.status === 'active')!; expect(current.supersedesId).toBe(first.id); expect(first.status).toBe('inactive'); expect(f.commands).toHaveLength(2);
  await rememberIntent(page, '忘掉：我偏好侧光'); await review.getByRole('combobox', { name: '选择已有个人记忆', exact: true }).selectOption(current.id);
  await review.getByRole('button', { name: '审阅遗忘', exact: true }).click(); await review.getByRole('button', { name: '确认并执行', exact: true }).click(); await expect(review).toHaveCount(0);
  expect(current.text).toBe(''); expect(current.status).toBe('deleted'); expect(f.commands).toHaveLength(3);
  await page.reload(); await openSettings(page); await expect(settings(page)).toContainText(first.text); await expect(settings(page)).not.toContainText('我偏好侧光');
  expect(f.ledger.writes.every(value => /personal-agent\/memories|cache\/drafts/.test(value))).toBe(true);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const kind of ['read', 'write'] as const) test(`account B rejects account A late ${kind} without changing B`, async ({ page }) => {
  const f = await memoryFixture(page, true); await openSettings(page);
  const held = kind === 'read' ? f.holdRead() : f.holdWrite();
  if (kind === 'read') await settings(page).getByRole('button', { name: '刷新', exact: true }).click();
  else await settings(page).locator('.pa-memories>li').filter({ hasText: f.corrected.text }).getByRole('button', { name: '停用', exact: true }).click();
  await held.started;
  const b = { ...f.session, user: { ...f.session.user, id: 'c1111111-1111-4111-8111-111111111111', name: '私有账号B' } }; f.setSession(b);
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage', { key: 'orafo:session-change:v1', newValue: JSON.stringify({ version: 1, source: 'personal-memory-account-b', nonce: crypto.randomUUID() }) })));
  await expect(page.getByRole('button', { name: '设置', exact: true })).toBeVisible();
  if (!(await settings(page).isVisible())) await openSettings(page);
  await expect(settings(page)).toContainText('还没有个人记忆'); held.release();
  await expect(settings(page)).not.toContainText(f.original.text); await expect(settings(page)).not.toContainText(f.corrected.text); await expect(settings(page)).not.toContainText('个人记忆已更新');
  expect(f.rows(b.user.id)).toEqual([]); expect(f.commands.every(value => value.actor === f.session.user.id)).toBe(true);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

async function journalRecords(page: Page) {
  return page.evaluate(() => Object.fromEntries(Object.entries(localStorage).filter(([key]) => key.startsWith('orafo:personal-command:v1:'))));
}
async function switchAccount(page: Page, f: Awaited<ReturnType<typeof memoryFixture>>) {
  const b = { ...f.session, user: { ...f.session.user, id:'c1111111-1111-4111-8111-111111111111', name:'私有账号B' } }; f.setSession(b);
  await page.evaluate(() => window.dispatchEvent(new StorageEvent('storage',{ key:'orafo:session-change:v1',newValue:JSON.stringify({version:1,source:'personal-command-account-b',nonce:crypto.randomUUID()}) })));
  await expect(page.getByRole('button',{name:'设置',exact:true})).toBeVisible();
  if(!(await settings(page).isVisible())) await openSettings(page);
  await expect(settings(page)).toContainText('还没有个人记忆');
  return b;
}

for (const status of [404,503]) test(`original GET${status} preserves ID through close refresh without another POST`,async({page})=>{
  const f=await memoryFixture(page); await openSettings(page); f.loseNextWrite();
  await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('原操作只读核对'); await settings(page).getByRole('button',{name:'记住',exact:true}).click();
  await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toBeVisible(); const original=await journalRecords(page); f.receiptStatus(status);
  await page.keyboard.press('Escape'); await openSettings(page,false); await settings(page).getByRole('button',{name:'查询原操作',exact:true}).click();
  await expect(settings(page)).toContainText('原编号已保留'); await page.reload(); await openSettings(page,false);
  expect(await journalRecords(page)).toEqual(original); expect(f.commands).toHaveLength(1);
  await expect(settings(page).getByRole('button',{name:'记住',exact:true})).toBeDisabled();
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for (const kind of ['profile','patch','delete']) test(`${kind} lost ACK recovers metadata after refresh without erased body or repeat mutation`,async({page})=>{
  const f=await memoryFixture(page,true), originalText=f.corrected.text; await openSettings(page); f.loseNextWrite();
  const row=settings(page).locator('.pa-memories>li').filter({hasText:f.corrected.text});
  if(kind==='profile') { await settings(page).getByRole('textbox',{name:'协作偏好',exact:true}).fill('偏好私有正文<>&🎬'); await settings(page).getByRole('button',{name:'保存偏好',exact:true}).click(); }
  else if(kind==='patch') { await row.getByRole('button',{name:'编辑',exact:true}).click(); await settings(page).getByRole('textbox',{name:'修改个人记忆',exact:true}).fill('编辑私有正文<>&🎬'); await settings(page).getByRole('button',{name:'保存修改',exact:true}).click(); }
  else { await row.getByRole('button',{name:'遗忘',exact:true}).click(); await row.getByRole('button',{name:'确认遗忘',exact:true}).click(); }
  await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toBeVisible(); const original=await journalRecords(page);
  expect(Object.values(original).join()).not.toMatch(/私有正文|当前偏好侧光|instructions|"text"|"body"/u);
  await page.reload(); await openSettings(page,false); await settings(page).getByRole('button',{name:'查询原操作',exact:true}).click();
  await expect(settings(page)).toContainText('原操作已确认完成'); expect(f.commands).toHaveLength(1); expect(await journalRecords(page)).toEqual({});
  if(kind==='delete') { await expect(settings(page)).not.toContainText(originalText); expect(f.rows(f.session.user.id).find(value=>value.id===f.corrected.id)?.text).toBe(''); }
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('natural review lost ACK closes and restores original command in settings without storing another plaintext body',async({page})=>{
  const f=await memoryFixture(page); await openSettings(page); await settings(page).getByRole('button',{name:'打开个人智能体对话',exact:true}).click();
  await rememberIntent(page,'记住：自然审阅恢复专用偏好'); f.loseNextWrite(); const review=page.getByRole('region',{name:'个人记忆审阅',exact:true});
  await review.getByRole('button',{name:'保存这条记忆',exact:true}).click(); await expect(review.getByRole('region',{name:'原个人资料操作',exact:true})).toBeVisible();
  const record=Object.values(await journalRecords(page)).join(); expect(record).not.toContain('自然审阅恢复'); const op=String(f.commands[0].body.messageId);
  await review.getByRole('button',{name:'取消',exact:true}).click(); await page.reload(); await openSettings(page,false); await expect(settings(page)).toContainText(op);
  await settings(page).getByRole('button',{name:'查询原操作',exact:true}).click(); await expect(settings(page)).toContainText('原操作已确认完成'); expect(f.commands).toHaveLength(1);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('journal quota failure occurs before POST and preserves original input',async({page})=>{
  const f=await memoryFixture(page); await openSettings(page);
  await page.evaluate(()=>{ const set=Storage.prototype.setItem; Storage.prototype.setItem=function(key,value){if(key.startsWith('orafo:personal-command:v1:'))throw new DOMException('quota','QuotaExceededError');return set.call(this,key,value);}; });
  const input=settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}); await input.fill('空间不足时保原输入'); await settings(page).getByRole('button',{name:'记住',exact:true}).click();
  await expect(settings(page).getByRole('alert')).toContainText('没有发送请求'); await expect(input).toHaveValue('空间不足时保原输入'); expect(f.commands).toEqual([]); expect(await journalRecords(page)).toEqual({});
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('late account A receipt cannot clear account B pending or the original A pointer',async({page})=>{
  const f=await memoryFixture(page); await openSettings(page); f.loseNextWrite();
  await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('A原请求私有内容'); await settings(page).getByRole('button',{name:'记住',exact:true}).click(); await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toBeVisible();
  const a=await journalRecords(page), gate=f.holdReceipt(); await settings(page).getByRole('button',{name:'查询原操作',exact:true}).click(); await gate.started;
  await switchAccount(page,f); f.loseNextWrite(); await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('B原请求私有内容'); await settings(page).getByRole('button',{name:'记住',exact:true}).click();
  await expect.poll(()=>f.commands.length).toBe(2);
  await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toContainText(String(f.commands[1].body.messageId)); const both=await journalRecords(page); expect(Object.keys(both)).toHaveLength(2); gate.release();
  await expect(settings(page)).not.toContainText('A原请求私有内容'); await expect(settings(page)).not.toContainText('原操作已确认完成'); expect(await journalRecords(page)).toEqual(both);
  for(const [key,value] of Object.entries(a)) expect(both[key]).toBe(value);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('unverified bootstrap permits no private CRUD and never reads a journal as empty success',async({page})=>{
  const f=await memoryFixture(page); await openSettings(page);
  await page.route('**/api/v1/cache/bootstrap',route=>route.fulfill({status:503,json:{code:'unavailable',message:'test unknown realm'}}));
  await page.evaluate(()=>window.dispatchEvent(new StorageEvent('storage',{key:'orafo:session-change:v1',newValue:JSON.stringify({version:1,source:'unknown-memory-realm',nonce:crypto.randomUUID()})})));
  await expect(page.getByText('当前账号或存档服务尚未核对，暂不能读写个人资料；原记录保持隔离。',{exact:true})).toBeVisible();
  await expect(settings(page).getByRole('button',{name:'记住',exact:true})).toHaveCount(0); expect(f.commands).toEqual([]);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for(const change of ['authority','data','access'] as const) test(`verified ${change} change isolates pending without rePOST or pretending absent`,async({page})=>{
  const f=await memoryFixture(page); await openSettings(page); f.loseNextWrite();
  await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('旧realm记忆原文'); await settings(page).getByRole('button',{name:'记住',exact:true}).click(); await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toBeVisible();
  const original=await journalRecords(page);
  const scope={schemaVersion:1,authorityId:change==='authority'?'cf417fb5-0d37-482d-851f-991adbf98511':'df417fb5-0d37-482d-851f-991adbf98511',dataEpoch:change==='data'?'2':'1',accessEpoch:change==='access'?'2':'1',workspaceId:f.session.workspace.id,actorId:f.session.user.id,serverTime:'2026-10-25T00:00:00Z'};
  if(change!=='access') f.setRealm(change);
  await page.route('**/api/v1/cache/bootstrap',route=>route.fulfill({json:scope}));
  await page.evaluate(()=>window.dispatchEvent(new StorageEvent('storage',{key:'orafo:session-change:v1',newValue:JSON.stringify({version:1,source:'changed-memory-realm',nonce:crypto.randomUUID()})})));
  if(change==='access') {
    await expect(settings(page)).toContainText('权限代次已变化'); await expect(settings(page).getByRole('button',{name:'记住',exact:true})).toBeDisabled(); expect(f.commands).toHaveLength(1); expect(await journalRecords(page)).toEqual(original);
  } else {
    const input=settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}); await expect(input).toBeEnabled(); await expect(settings(page)).not.toContainText('旧realm记忆原文');
    await input.fill('新realm明确创建'); f.loseNextWrite(); await settings(page).getByRole('button',{name:'记住',exact:true}).click(); await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toBeVisible();
    expect(f.commands).toHaveLength(2); const records=await journalRecords(page); expect(Object.keys(records)).toHaveLength(2); for(const[key,value]of Object.entries(original)) expect(records[key]).toBe(value);
  }
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('querying an older command from a different natural review preserves the current draft',async({page})=>{
  const f=await memoryFixture(page); await openSettings(page); await settings(page).getByRole('button',{name:'打开个人智能体对话',exact:true}).click();
  await rememberIntent(page,'记住：旧审阅已发送'); f.loseNextWrite(); const review=page.getByRole('region',{name:'个人记忆审阅',exact:true});
  await review.getByRole('button',{name:'保存这条记忆',exact:true}).click(); await expect(review.getByRole('region',{name:'原个人资料操作',exact:true})).toBeVisible(); await review.getByRole('button',{name:'取消',exact:true}).click();
  const current='记住：另一份尚未保存的新审阅'; await rememberIntent(page,current); await review.getByRole('button',{name:'查询原操作',exact:true}).click();
  await expect(review).toBeVisible(); await expect(review).toContainText(current); await review.getByRole('button',{name:'返回对话，保留输入',exact:true}).click();
  await expect(workspace(page).getByRole('textbox',{name:'给个人智能体的请求',exact:true})).toHaveValue(current); expect(f.commands).toHaveLength(1);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

for(const kind of ['profile','memory']) test(`querying ${kind} receipt preserves the other unsaved authoring input`,async({page})=>{
  const f=await memoryFixture(page); await openSettings(page);
  const memory=settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}), profile=settings(page).getByRole('textbox',{name:'协作偏好',exact:true});
  await memory.fill('未保存的记忆输入'); await profile.fill('未保存的协作偏好输入'); f.loseNextWrite();
  await settings(page).getByRole('button',{name:kind==='profile'?'保存偏好':'记住',exact:true}).click(); await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toBeVisible();
  await settings(page).getByRole('button',{name:'查询原操作',exact:true}).click(); await expect(settings(page)).toContainText('原操作已确认完成');
  await expect(kind==='profile'?memory:profile).toHaveValue(kind==='profile'?'未保存的记忆输入':'未保存的协作偏好输入'); expect(f.commands).toHaveLength(1);
  expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

