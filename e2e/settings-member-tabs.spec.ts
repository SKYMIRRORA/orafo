import { expect, test, type Locator, type Page } from '@playwright/test';
import { writeFile } from 'node:fs/promises';
import { prepare, recordLedger } from './help-test-fixtures';

test.afterEach(recordLedger);

async function linkedPanel(scope: Locator, tab: Locator) {
  const id = await tab.getAttribute('id'), controls = await tab.getAttribute('aria-controls');
  expect(id).toBeTruthy(); expect(controls).toBeTruthy();
  const panel = scope.locator(`[id="${controls}"]`);
  await expect(panel).toBeVisible(); await expect(panel).toHaveAttribute('role', 'tabpanel');
  await expect(panel).toHaveAttribute('aria-labelledby', id!);
  return panel;
}
async function oneEntry(list: Locator) {
  await expect.poll(() => list.getByRole('tab').evaluateAll(nodes => nodes.filter(node => (node as HTMLButtonElement).tabIndex === 0).length)).toBe(1);
}
async function settings(page: Page) {
  await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
  await page.getByRole('button', { name: '个人中心', exact: true }).click();
  await page.getByRole('main', { name: '个人中心', exact: true }).getByRole('button', { name: '工作室设置', exact: true }).click();
  const dialog = page.locator('.account-settings:visible'); await expect(dialog).toBeVisible();
  return dialog;
}
function clean(f: Awaited<ReturnType<typeof prepare>>) {
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  expect(f.ledger.popups).toBe(0); expect(f.ledger.externalNavigation).toEqual([]);
}

for (const width of [1280, 390, 320]) for (const role of ['owner', 'editor'] as const) {
  test(`settings manual tabs preserve draft and activate explicitly for ${role} at ${width}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    const f = await prepare(page, { role }), dialog = await settings(page);
    const list = dialog.getByRole('tablist', { name: '设置分区', exact: true });
    const studio = list.getByRole('tab', { name: '工作室', exact: true }), personal = list.getByRole('tab', { name: '个人智能体', exact: true }), hooks = list.getByRole('tab', { name: 'Hooks', exact: true });
    await dialog.getByRole('button',{name:'查看设置帮助',exact:true}).focus();
    await page.keyboard.press('Tab'); await expect(studio).toBeFocused();
    await oneEntry(list); await linkedPanel(dialog, studio);
    const identityGeometry=await dialog.locator('.workspace-overview-identity').evaluate(element=>{const main=element.querySelector('.workspace-overview-identity-main')!,name=main.querySelector('strong')!,text=main.querySelector('div')!,badge=element.querySelector('small')!,style=getComputedStyle(name);const rect=(item:Element)=>{const r=item.getBoundingClientRect();return{x:r.x,y:r.y,width:r.width,height:r.height};};return{identity:rect(element),main:rect(main),text:rect(text),name:rect(name),badge:rect(badge),fontSize:parseFloat(style.fontSize),lineHeight:parseFloat(style.lineHeight),flexBasis:getComputedStyle(main).flexBasis};});
    await writeFile(info.outputPath(`settings-identity-${role}-${width}.json`),JSON.stringify(identityGeometry,null,2));
    expect(identityGeometry.name.height,'The short fixture account name stays readable within two lines').toBeLessThanOrEqual(identityGeometry.lineHeight*2);
    await personal.click(); await expect(personal).toHaveAttribute('aria-selected', 'true');
    const field = dialog.getByRole('textbox', { name: '协作偏好', exact: true });
    const draft = '键盘仅移焦点时，保留这份未保存协作偏好。'; await field.fill(draft);
    const original = await field.elementHandle(); if (!original) throw new Error('The real preference field is missing');
    const reads = [...f.ledger.reads];
    await personal.focus(); await page.keyboard.press('ArrowRight'); await expect(hooks).toBeFocused();
    await expect(personal).toHaveAttribute('aria-selected', 'true'); await linkedPanel(dialog, personal);
    await page.keyboard.press('ArrowRight'); await expect(studio).toBeFocused();
    await page.keyboard.press('End'); await expect(hooks).toBeFocused();
    await page.keyboard.press('Home'); await expect(studio).toBeFocused();
    await page.keyboard.press('ArrowLeft'); await expect(hooks).toBeFocused(); await oneEntry(list);
    await expect(field).toHaveValue(draft); expect(await original.evaluate(element => element.isConnected)).toBe(true);
    expect(f.ledger.reads).toEqual(reads); clean(f);
    await page.keyboard.press('Enter'); await expect(hooks).toHaveAttribute('aria-selected', 'true'); await linkedPanel(dialog, hooks);
    await expect(dialog.getByRole('region', { name: 'Hooks', exact: true })).toBeVisible();
    await page.keyboard.press('Home'); await expect(studio).toBeFocused();
    await page.keyboard.press('Space'); await expect(studio).toHaveAttribute('aria-selected', 'true');
    const panel = await linkedPanel(dialog, studio); await oneEntry(list);
    await studio.focus(); await page.keyboard.press('Tab'); await expect(panel).toBeFocused();
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await page.screenshot({ path: info.outputPath(`settings-tabs-${role}-${width}.png`) }); clean(f);
  });

  test(`member manual tabs keep ownership boundaries and local fields for ${role} at ${width}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height: width === 1280 ? 900 : 568 });
    const f = await prepare(page, { role });
    await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
    await page.getByRole('button', { name: '＋ 工作室成员', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: '工作室成员', exact: true }); await expect(dialog).toBeVisible();
    const list = dialog.getByRole('tablist', { name: '成员管理分区', exact: true });
    const members = list.getByRole('tab', { name: /^成员\s+1$/ }), invitations = list.getByRole('tab', { name: '邀请', exact: true });
    await expect(members).toBeVisible();
    await dialog.getByRole('button',{name:'关闭成员管理',exact:true}).focus();
    await page.keyboard.press('Tab'); await expect(members).toBeFocused();
    await oneEntry(list); await linkedPanel(dialog, members);
    const query = dialog.getByRole('textbox', { name: '搜索成员', exact: true }); await query.fill('未提交的成员筛选');
    const original = await query.elementHandle(); if (!original) throw new Error('The real member search field is missing');
    if (role === 'owner') await expect.poll(() => f.ledger.reads.includes('/api/v1/invitations')).toBe(true);
    else { await expect(invitations).toHaveCount(0); expect(f.ledger.reads.some(path => path.startsWith('/api/v1/invitations'))).toBe(false); }
    const reads = [...f.ledger.reads];
    await members.focus(); await page.keyboard.press('ArrowRight');
    await expect(role === 'owner' ? invitations : members).toBeFocused();
    await expect(members).toHaveAttribute('aria-selected', 'true'); await linkedPanel(dialog, members);
    await expect(query).toHaveValue('未提交的成员筛选'); expect(await original.evaluate(element => element.isConnected)).toBe(true);
    await page.keyboard.press('Home'); await expect(members).toBeFocused();
    await page.keyboard.press('End'); await expect(role === 'owner' ? invitations : members).toBeFocused();
    await oneEntry(list); expect(f.ledger.reads).toEqual(reads); clean(f);
    if (role === 'owner') {
      await page.keyboard.press('Enter'); await expect(invitations).toHaveAttribute('aria-selected', 'true'); await linkedPanel(dialog, invitations);
      const inviteRole = dialog.getByRole('combobox', { name: '邀请角色', exact: true }); await inviteRole.selectOption('editor');
      await invitations.focus(); await page.keyboard.press('ArrowLeft'); await expect(members).toBeFocused();
      await expect(invitations).toHaveAttribute('aria-selected', 'true'); await expect(inviteRole).toHaveValue('editor');
      await page.keyboard.press('Space'); await expect(members).toHaveAttribute('aria-selected', 'true'); await expect(query).toHaveValue('未提交的成员筛选');
      await members.focus(); await page.keyboard.press('ArrowRight'); await expect(invitations).toBeFocused(); await page.keyboard.press('Enter');
      await expect(inviteRole).toHaveValue('editor');
    } else {
      await page.keyboard.press('ArrowLeft'); await page.keyboard.press('Space'); await expect(members).toHaveAttribute('aria-selected', 'true');
      await expect(query).toHaveValue('未提交的成员筛选');
    }
    // A one-item roving group can already have focus while its queued arrow
    // navigation is still pending. Finish that event turn before testing Tab.
    await page.evaluate(()=>new Promise<void>(resolve=>window.setTimeout(resolve,0)));
    const active = list.getByRole('tab', { selected: true }); await active.focus(); await expect(active).toBeFocused(); await page.keyboard.press('Tab');
    await expect(await linkedPanel(dialog, active)).toBeFocused(); await oneEntry(list);
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await page.screenshot({ path: info.outputPath(`member-tabs-${role}-${width}.png`) }); clean(f);
  });
}
