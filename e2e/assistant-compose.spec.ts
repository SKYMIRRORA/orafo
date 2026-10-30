import { expect, test, type Page } from '@playwright/test';
const input = (page: Page) => page.getByRole('textbox', {name:'给创作助手的要求',exact:true});
const more = (page: Page) => page.getByRole('button', {name:'更多创作入口',exact:true});
const events = (page: Page) => page.getByLabel('实际回调');
async function ready(page: Page, width = 390) {
 const unexpected: string[] = [], errors: string[] = [];
 page.on('pageerror', error => errors.push(error.message));
 await page.route('**/api/**', route => {
  if(route.request().method()==='GET' && new URL(route.request().url()).pathname==='/api/v1/runtime/capabilities') return route.fulfill({json:{capabilities:[]}});
  unexpected.push(`${route.request().method()} ${new URL(route.request().url()).pathname}`); return route.abort();
 });
 await page.goto('/'); await expect(input(page)).toHaveValue('保留尚未发送的创作要求');
 await page.locator('.fixture-host').evaluate((element, size) => { (element as HTMLElement).style.width = `${size}px`; }, width);
 return {unexpected,errors};
}

for(const width of [270,320,390]) test(`${width}px embedded composer retains six controls on one row and every moved action`, async({page}) => {
 const ledger = await ready(page,width);
 const geometry = await page.locator('.workspace-compose-controls').evaluate(element => {
  const bounds=element.getBoundingClientRect(); const buttons=[...element.querySelectorAll('button')].map(button=>({name:button.getAttribute('aria-label'),rect:button.getBoundingClientRect().toJSON()}));
  return {left:bounds.left,right:bounds.right,buttons};
 });
 expect(geometry.buttons).toHaveLength(6);
 expect(Math.max(...geometry.buttons.map(button=>button.rect.top))-Math.min(...geometry.buttons.map(button=>button.rect.top))).toBeLessThanOrEqual(4);
 for(const button of geometry.buttons){ expect(button.rect.left,button.name!).toBeGreaterThanOrEqual(geometry.left-1); expect(button.rect.right,button.name!).toBeLessThanOrEqual(geometry.right+1); }
 await more(page).click();
 for(const name of ['引用节点','打开剧本','按当前章节做制作准备','定位当前节点','编辑描述','选择技能','查看制作进度']) await expect(page.getByRole('menuitem',{name,exact:true})).toBeVisible();
 await expect(page.getByRole('menuitemradio',{name:/手动生成/})).toHaveAttribute('aria-checked','true');
 const permission = await page.getByRole('menuitemradio',{name:/手动生成/}).evaluate(element => {
  const indicator = element.querySelector(':scope > span:first-child')!.getBoundingClientRect();
  const icon = element.querySelector(':scope > svg')!.getBoundingClientRect();
  const text = element.querySelector(':scope > span:last-child')!.getBoundingClientRect();
  return {indicatorRight:indicator.right,iconLeft:icon.left,iconRight:icon.right,textLeft:text.left};
 });
 expect(permission.indicatorRight).toBeLessThanOrEqual(permission.iconLeft);
 expect(permission.iconRight).toBeLessThanOrEqual(permission.textLeft);
 await expect(page.getByRole('menuitemradio',{name:/自动准备偏好/})).toBeDisabled();
 await page.getByRole('menuitem',{name:'查看制作进度',exact:true}).click(); await expect(events(page)).toHaveText('progress');
 await expect(input(page)).toHaveValue('保留尚未发送的创作要求');
 await page.screenshot({path:`.local/assistant-compose/compose-${width}.png`,fullPage:true});
 expect(ledger).toEqual({unexpected:[],errors:[]});
});

test('keyboard reaches moved actions, references insert without sending, and creation skills retain their native handler', async({page}) => {
 const ledger=await ready(page,320);
 await input(page).focus(); await input(page).press('End');
 await more(page).focus(); await page.keyboard.press('Enter'); await expect(page.getByRole('menuitem',{name:'引用节点',exact:true})).toBeVisible(); await page.keyboard.press('Home'); await page.keyboard.press('Enter');
 await expect(input(page)).toBeFocused(); await expect(input(page)).toHaveValue('保留尚未发送的创作要求 @');
 await page.keyboard.press('Enter'); await expect(input(page)).toHaveValue('保留尚未发送的创作要求 @雨夜车站 '); await expect(events(page)).toHaveText('mention:reference-node');
 await more(page).click(); await page.getByRole('menuitem',{name:'选择技能',exact:true}).click();
 await expect(page.getByRole('textbox',{name:'搜索技能',exact:true})).toBeVisible();
 await page.getByRole('textbox',{name:'搜索技能',exact:true}).fill('对白');
 await page.getByRole('option').filter({hasText:'对白打磨'}).click();
 await expect(events(page)).toHaveText('mention:reference-node\nskill:script-rewrite');
 await expect(input(page)).toHaveValue('保留尚未发送的创作要求 @雨夜车站 ');
 await more(page).focus(); await page.keyboard.press('Enter'); await page.keyboard.press('Escape'); await expect(more(page)).toBeFocused();
 expect(ledger).toEqual({unexpected:[],errors:[]});
});

test('a closing skill picker cannot take focus back from a newer composer action', async({page}) => {
 await page.clock.install({time:new Date('2026-10-27T00:00:00Z')});
 const ledger=await ready(page,320);
 await more(page).click();
 await page.getByRole('menuitem',{name:'选择技能',exact:true}).click();
 const search=page.getByRole('textbox',{name:'搜索技能',exact:true});
 await expect(search).toBeVisible(); await search.fill('对白');
 const skill=page.getByRole('option').filter({hasText:'对白打磨'});
 await expect(skill).toBeVisible();
 // Hold the close callbacks so a later explicit focus can precede them.
 await page.clock.pauseAt(new Date('2026-10-27T01:00:00Z'));
 await skill.click({force:true});
 await expect(events(page)).toHaveText('skill:script-rewrite');
 await more(page).focus(); await expect(more(page)).toBeFocused();
 await page.clock.runFor(1);
 await expect(more(page)).toBeFocused();
 await page.clock.resume();
 await more(page).press('Enter');
 await expect(page.getByRole('menuitem',{name:'引用节点',exact:true})).toBeFocused();
 await page.keyboard.press('Escape'); await expect(more(page)).toBeFocused();
 await page.getByRole('button',{name:'选择技能',exact:true}).click();
 await expect(search).toBeVisible(); await search.focus();
 await page.keyboard.press('Escape');
 await expect(page.getByRole('button',{name:'选择技能',exact:true})).toBeFocused();
 await expect(input(page)).toHaveValue('保留尚未发送的创作要求');
 expect(ledger).toEqual({unexpected:[],errors:[]});
});

test('busy cancellation, private draft restrictions and generation confirmation survive menu consolidation', async({page}) => {
 const ledger=await ready(page);
 await expect(page.getByRole('button',{name:'生成画面',exact:true})).toBeDisabled();
 await page.getByRole('button',{name:'切换草稿权限',exact:true}).click(); await expect(input(page)).toBeDisabled(); await expect(page.getByRole('button',{name:'发送创作要求',exact:true})).toBeDisabled();
 await page.getByRole('button',{name:'切换草稿权限',exact:true}).click(); await expect(input(page)).toBeEnabled();
 await page.getByRole('button',{name:'切换运行状态',exact:true}).click();
 await expect(page.getByRole('button',{name:'全能创作',exact:true})).toBeDisabled(); await expect(page.getByRole('button',{name:'选择技能',exact:true})).toBeDisabled();
 await more(page).click(); await expect(page.getByRole('menuitem',{name:'选择技能',exact:true})).toBeDisabled(); await expect(page.getByRole('menuitemradio',{name:/自动准备偏好/})).toBeDisabled(); await page.keyboard.press('Escape');
 await page.getByRole('button',{name:'停止创作',exact:true}).click(); await expect(events(page)).toHaveText('cancel');
 await page.getByRole('button',{name:'切换运行状态',exact:true}).click(); await input(page).press('Enter'); await expect(events(page)).toHaveText('cancel\nsend');
 expect(ledger).toEqual({unexpected:[],errors:[]});
});
