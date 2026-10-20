import { mkdir } from 'node:fs/promises';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { signIn } from './helpers';
const evidence = 'evidence/billing-editorial-20261018/final-v2';
const plans=[['chenghuai','澄怀',100000,11000,126000],['yishi','遗世',200000,22000,252000],['yufeng','御风',600000,66000,756000],['lingxu','凌虚',1200000,132000,1512000],['yuhua','羽化',2400000,264000,3024000]].map(([id,name,credits,monthFen,yearFen])=>({id:String(id),name:String(name),credits:Number(credits),monthFen:Number(monthFen),yearFen:Number(yearFen)}));
const gib = (n: number) => n * 1024 * 1024 * 1024;
const capacity = (tier: string, name: string, generation: number, per10: number, storage: number, members: number, editors: number, tokens: number, write: boolean, inspect: number) => ({
 tier, name, generationConcurrent: generation, generationPer10Min: per10,
 dictationConcurrent: tier === 'unsubscribed' ? 1 : 2, dictationPer10Min: tier === 'unsubscribed' ? 10 : 30,
 transcriptionConcurrent: tier === 'unsubscribed' ? 1 : 2, transcriptionPer10Min: tier === 'unsubscribed' ? 10 : 20,
 storageBytes: storage, storageBytesEffective: storage, members, editors, tokens, tokenWrite: write, inspectConcurrent: inspect,
});
const capacities = [
 capacity('chenghuai','澄怀',2,20,gib(20),1,0,1,false,1),
 capacity('yishi','遗世',2,30,gib(20),2,0,2,false,1),
 capacity('yufeng','御风',4,40,gib(50),3,1,4,true,1),
 capacity('lingxu','凌虚',4,60,gib(80),6,2,8,true,2),
 capacity('yuhua','羽化',6,60,gib(100),9,3,12,true,2),
];
const unsubscribedCapacity = capacity('unsubscribed','未订阅',1,10,gib(5),1,0,0,false,0);
type Purchase = { requestKey: string; kind: 'subscription'|'topup'; tier?: string; cycle?: string; credits: number };
type Order = Purchase & { id: string; status: 'pending'|'cancelled'; amountFen: number; createdAt: string };
type Subscription = { tier: string; cycle: 'month'|'year'; monthlyCredits: number; startsAt: string; endsAt: string };
const billingState = () => ({ orders: [] as Order[], purchases: [] as Purchase[], cancelled: [] as string[], subscription: null as Subscription|null });

async function mockBilling(page: Page, state: ReturnType<typeof billingState>) {
 await page.route('**/api/v1/billing',route=>route.fulfill({json:{plans,paymentReady:false,balance:0,subscriptionCredits:0,topupCredits:0,subscription:state.subscription,orders:state.orders,capacities,unsubscribedCapacity,capacity:{...unsubscribedCapacity,memberCount:1,editorCount:0,pendingInvites:0,tokenCount:0,storageUsedBytes:0,storageReservedBytes:0,inspectInFlight:0,generationInFlight:0}}}));
 await page.route('**/api/v1/billing/orders',async route=>{
  const body=route.request().postDataJSON() as Purchase, plan=plans.find(p=>p.id===body.tier);
  state.purchases.push(body);
  const amountFen=body.kind==='subscription'?Number(body.cycle==='year'?plan!.yearFen:plan!.monthFen):body.credits*120/1000;
  const order:Order={...body,id:crypto.randomUUID(),status:'pending',amountFen,createdAt:new Date().toISOString()};
  state.orders.unshift(order);await route.fulfill({status:201,json:{id:order.id,checkoutUrl:''}});
 });
 await page.route('**/api/v1/billing/orders/*/cancel',async route=>{
  const id=new URL(route.request().url()).pathname.split('/').at(-2)!;
  state.cancelled.push(id);state.orders=state.orders.map(o=>o.id===id?{...o,status:'cancelled'}:o);
  await route.fulfill({json:{ok:true}});
 });
}

async function assertLayout(page:Page,dialog:Locator,cardSelector:string) {
 await expect(dialog).toBeVisible();
 await dialog.evaluate(async el=>{
  await Promise.all(el.getAnimations({subtree:true}).filter(animation=>animation.effect?.getComputedTiming().iterations!==Infinity).map(animation=>animation.finished.catch(()=>undefined)));
 });
 expect(await dialog.evaluate(el=>el.scrollWidth<=el.clientWidth+1),'dialog horizontal overflow').toBe(true);
 expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth+1),'page horizontal overflow').toBe(true);
 for(const button of await dialog.locator(`${cardSelector} .billing-buy`).all()) {
  const box=await button.boundingBox();expect(box,'card purchase button is rendered').not.toBeNull();
  expect(box!.height,'card purchase target height').toBeGreaterThanOrEqual(44);
  expect(box!.width,'card purchase target width').toBeGreaterThanOrEqual(44);
 }
}

async function assertDesktopMatrix(page:Page,dialog:Locator) {
 const columns=await dialog.locator('.membership-plan').all();
 const boxes=await Promise.all(columns.map(column=>column.boundingBox()));
 expect(boxes.every(Boolean),'all five plan columns render').toBe(true);
 expect(new Set(boxes.map(box=>Math.round(box!.y))).size,'all five plans share one comparison row').toBe(1);
 const viewport=page.viewportSize()!;
 const button=await dialog.locator('.billing-choicebar .billing-buy').boundingBox();
 expect(button!.y+button!.height,'shared desktop purchase control fits in the viewport').toBeLessThanOrEqual(viewport.height);
}

async function previewWithSpace(page:Page,column:Locator) {
 const radio=column.getByRole('radio');
 await radio.focus();await page.keyboard.press('Space');
 await expect(radio).toBeChecked();
 await expect(column).toHaveAttribute('data-preview','true');
}

async function previewAt(column:Locator,target:Locator) {
 await target.scrollIntoViewIfNeeded();
 const hit=column.locator('.plan-hit'),hitBox=(await hit.boundingBox())!,targetBox=(await target.boundingBox())!;
 await hit.click({position:{x:targetBox.x-hitBox.x+targetBox.width/2,y:targetBox.y-hitBox.y+targetBox.height/2}});
 await expect(column.getByRole('radio')).toBeChecked();
 await expect(column).toHaveAttribute('data-preview','true');
}

async function assertChoiceLayout(page:Page,dialog:Locator) {
 const bar=dialog.locator('.billing-choicebar'),scroll=dialog.locator('.billing-scroll');
 await expect(bar).toBeVisible();
 await expect(bar.locator('.billing-buy')).toHaveCount(1);
 await expect(scroll.locator('.billing-choicebar')).toHaveCount(0);
 await expect(dialog.locator('.membership-plan .billing-buy')).toHaveCount(0);
 for(const label of await dialog.locator('.membership-plan .plan-hit').all()) {
  const box=(await label.boundingBox())!;
  expect(box.width,'whole-plan label target width').toBeGreaterThanOrEqual(44);
  expect(box.height,'whole-plan label target height').toBeGreaterThanOrEqual(44);
 }
 const size=await bar.evaluate(el=>({client:el.clientWidth,scroll:el.scrollWidth}));
 expect(size.client,'shared choice bar has a measurable layout box').toBeGreaterThan(0);
 expect(size.scroll,'shared choice bar content fits its box').toBeLessThanOrEqual(size.client);
 const scrollBox=(await scroll.boundingBox())!,barBox=(await bar.boundingBox())!;
 expect(scrollBox.y+scrollBox.height,'choice bar occupies space below the scroll region').toBeLessThanOrEqual(barBox.y);
 const last=dialog.locator('.membership-plan').last();
 await last.evaluate(el=>el.scrollIntoView({block:'center',inline:'nearest',behavior:'instant'}));
 const lastBox=(await last.boundingBox())!;
 expect(lastBox.y,'last plan can scroll below the scroll-region top').toBeGreaterThanOrEqual(scrollBox.y);
 expect(lastBox.y+lastBox.height,'last plan remains above the shared choice bar').toBeLessThanOrEqual(barBox.y);
 await scroll.evaluate(el=>{el.scrollTop=0});
 await assertLayout(page,dialog,'.billing-choicebar');
}

async function capture(page:Page,path:string) {
 const heading=page.locator('.billing-scroll h2').first();
 if(await heading.isVisible()) await heading.click();
 await page.mouse.move(1,1);
 await expect(page.locator('[data-sonner-toast]:visible'),'transient notifications clear before capturing the page').toHaveCount(0,{timeout:10000});
 await page.screenshot({animations:'disabled',path});
}

async function assertAnnualLayout(page:Page,dialog:Locator) {
 await dialog.getByRole('button',{name:/年付 省/}).click();
 await expect(dialog.locator('.billing-policy')).toContainText('105');
 for(const plan of plans) {
  const column=dialog.locator(`.membership-plan[data-tier="${plan.id}"]`);
  await previewWithSpace(page,column);
  await expect(column.locator('.billing-price')).toContainText((plan.yearFen/100).toLocaleString('zh-CN'));
  await expect(dialog.locator('.billing-choicebar')).toContainText(plan.name);
  await expect(dialog.locator('.billing-choicebar')).toContainText((plan.yearFen/100).toLocaleString('zh-CN'));
  await expect(dialog.locator('.billing-choicebar')).toContainText('年付');
  const pricing=column.locator('.plan-pricing');
  for(const [label,target] of [['plan',column],['pricing',pricing]] as const) {
   const size=await target.evaluate(el=>({scroll:el.scrollWidth,client:el.clientWidth}));
   expect(size.client,`${plan.name} annual ${label} has a measurable layout box`).toBeGreaterThan(0);
   expect(size.scroll,`${plan.name} annual ${label} content fits its box`).toBeLessThanOrEqual(size.client);
  }
  const cardBox=(await column.boundingBox())!,priceBox=(await pricing.boundingBox())!;
  expect(priceBox.x,`${plan.name} annual price stays inside the plan left edge`).toBeGreaterThanOrEqual(cardBox.x);
  expect(priceBox.x+priceBox.width,`${plan.name} annual price stays inside the plan right edge`).toBeLessThanOrEqual(cardBox.x+cardBox.width);
 }
 await assertChoiceLayout(page,dialog);
 await dialog.getByRole('button',{name:'月付',exact:true}).click();
 await expect(dialog.getByRole('button',{name:'月付',exact:true})).toHaveAttribute('aria-pressed','true');
 await expect(dialog.locator('.billing-policy')).toContainText('110');
 await previewWithSpace(page,dialog.locator('.membership-plan[data-tier="yufeng"]'));
}

async function captureTabs(page:Page,width:number) {
 await page.setViewportSize({width,height:width<=390?844:900});
 const dialog=page.getByRole('dialog',{name:'会员与积分中心'});
 await dialog.getByRole('button',{name:'会员订阅',exact:true}).click();
 await dialog.locator('.billing-scroll').evaluate(el=>{el.scrollTop=0});
 await expect(dialog.locator('.membership-plan')).toHaveCount(5);
 if([1024,390,320].includes(width)) await assertAnnualLayout(page,dialog);
 await assertChoiceLayout(page,dialog);
 if(width>=1024) await assertDesktopMatrix(page,dialog);
 await capture(page,`${evidence}/membership-${width}.png`);
 await dialog.getByRole('button',{name:'积分加油包',exact:true}).click();
 await expect(dialog.getByRole('heading',{name:'积分加油包',exact:true})).toBeVisible();
 await dialog.locator('.billing-scroll').evaluate(el=>{el.scrollTop=0});
 await assertLayout(page,dialog,'.topup-card');
 await capture(page,`${evidence}/topup-${width}.png`);
}

test('membership and topup checkout, cancellation and responsive layout',async({page,browser})=>{
 const baseURL=test.info().project.use.baseURL;
 expect(baseURL,'browser contexts use the configured isolated test origin').toBeTruthy();
 await mkdir(evidence,{recursive:true});
 const state=billingState(),errors:string[]=[];page.on('pageerror',e=>errors.push(e.message));
 await mockBilling(page,state);
 await signIn(page);
 await page.getByRole('button',{name:'会员中心',exact:true}).click();
 const dialog=page.getByRole('dialog',{name:'会员与积分中心'});
 await expect(dialog.getByRole('heading',{name:'会员订阅',exact:true})).toBeVisible();
 const columns=dialog.locator('.membership-plans .membership-plan');
 await expect(columns).toHaveCount(5);
 expect(await columns.evaluateAll(els=>els.map(el=>el.getAttribute('data-tier')))).toEqual(plans.map(plan=>plan.id));
 await expect(dialog.locator('.membership-plan[data-selected="true"]')).toHaveCount(0);
 await expect(dialog.locator('.membership-plan[data-preview="true"]')).toHaveCount(1);
 await expect(dialog.locator('.membership-plan[data-tier="yufeng"]').getByRole('radio')).toBeChecked();
 const radios=columns.getByRole('radio'),choicebar=dialog.locator('.billing-choicebar');
 await expect(radios).toHaveCount(5);
 const names=await radios.evaluateAll(inputs=>inputs.map(input=>(input as HTMLInputElement).name));
 expect(names.every(Boolean),'native plan radios have a shared non-empty group name').toBe(true);
 expect(new Set(names).size).toBe(1);
 await expect(dialog.locator('.realm-sculpture, .membership-atlas')).toHaveCount(0);
 for(const plan of plans) {
  const column=dialog.locator(`.membership-plan[data-tier="${plan.id}"]`);
  await expect(column).toHaveAccessibleName(plan.name);
  await expect(column.getByRole('group')).toHaveCount(3);
  await expect(column.getByRole('group',{name:`每期 ${plan.credits.toLocaleString('zh-CN')} 积分，每 31 天发放`,exact:true})).toContainText(new RegExp(`${plan.credits/10000}\\s*万`));
  await expect(column.getByRole('group',{name:`image-01 图片约 ${(plan.credits/25).toLocaleString('zh-CN')} 张`,exact:true})).toContainText((plan.credits/25).toLocaleString('zh-CN'));
  await expect(column.getByRole('group',{name:`480P 五秒视频约 ${Math.floor(plan.credits/2310).toLocaleString('zh-CN')} 段`,exact:true})).toContainText(Math.floor(plan.credits/2310).toLocaleString('zh-CN'));
  await expect(column.locator('.billing-price')).toContainText((plan.monthFen/100).toLocaleString('zh-CN'));
  const radio=column.getByRole('radio');
  await expect(radio).toHaveAttribute('type','radio');
  await expect(radio).toHaveAccessibleName(new RegExp(plan.name));
  await expect(radio).toBeEnabled();
  expect(await radio.evaluate(el=>el instanceof HTMLInputElement&&!!el.labels?.length),'plan preview uses a labelled native radio').toBe(true);
  await previewAt(column,column.getByRole('heading',{name:plan.name,exact:true}));
  await expect(radio).toBeChecked();
  await expect(column).toHaveAttribute('data-preview','true');
  await expect(choicebar).toContainText(plan.name);
  await expect(choicebar).toContainText((plan.monthFen/100).toLocaleString('zh-CN'));
  await expect(choicebar).toContainText(/月付|31\s*天/);
  await expect(choicebar).toContainText(new RegExp(`${plan.credits.toLocaleString('zh-CN')}|${plan.credits/10000}\\s*万`));
  expect(state.purchases,'clicking a plan label only previews it').toHaveLength(0);
 }
 await expect(dialog.locator('.membership-plan .billing-buy')).toHaveCount(0);
 await expect(choicebar.getByRole('button',{name:'选择此方案',exact:true})).toBeEnabled();
 await previewWithSpace(page,dialog.locator('.membership-plan[data-tier="yufeng"]'));
 await page.keyboard.press('ArrowRight');
 await expect(dialog.locator('.membership-plan[data-tier="lingxu"]').getByRole('radio')).toBeChecked();
 await expect(choicebar).toContainText('凌虚');
 await page.keyboard.press('ArrowRight');
 await expect(dialog.locator('.membership-plan[data-tier="yuhua"]').getByRole('radio')).toBeChecked();
 await page.keyboard.press('ArrowLeft');
 await expect(dialog.locator('.membership-plan[data-tier="lingxu"]').getByRole('radio')).toBeChecked();
 await previewWithSpace(page,dialog.locator('.membership-plan[data-tier="chenghuai"]'));
 const yishi=dialog.locator('.membership-plan[data-tier="yishi"]');
 await previewAt(yishi,yishi.locator('.plan-video'));
 await expect(dialog.locator('.membership-plan[data-tier="yishi"]').getByRole('radio')).toBeChecked();
 expect(state.purchases,'radio arrows and Space only preview plans').toHaveLength(0);
 const marks=dialog.locator('.membership-plan .plan-mark');
 await expect(marks).toHaveCount(5);
 expect(new Set(await marks.evaluateAll(els=>els.map(el=>Array.from(el.querySelectorAll('path')).map(path=>path.getAttribute('d')).join('|')))).size,'five plan emblems have distinct geometry').toBe(5);
 const comparison=dialog.locator('details.billing-comparison');
 await expect(comparison).not.toHaveAttribute('open','');
 await expect(dialog.getByRole('region',{name:'各档生成数量对比'})).toBeHidden();
 await comparison.locator('summary').filter({hasText:'查看完整用量对比'}).click();
 await expect(dialog.getByRole('region',{name:'各档生成数量对比'})).toBeVisible();
 await expect(dialog.locator('.billing-comparison tbody tr')).toHaveCount(12);
 await expect(comparison.getByRole('row',{name:'同时生成'})).toContainText('6');
 await expect(comparison.getByRole('row',{name:'密钥'})).toContainText('只读 1 把');
 await expect(comparison.getByRole('row',{name:'编辑'})).toContainText('不能邀请');
 await expect(comparison).toContainText('不能签发密钥');
 await comparison.locator('summary').click();
 await expect(dialog.locator('.billing-policy')).toContainText('110');
 expect(state.purchases,'browsing the comparison creates no orders').toHaveLength(0);
 // Capture the monthly view before changing the cycle or selecting any order.
 await previewWithSpace(page,dialog.locator('.membership-plan[data-tier="yufeng"]'));
 await dialog.locator('.billing-scroll').evaluate(el=>{el.scrollTop=0});
 await assertChoiceLayout(page,dialog);
 await assertDesktopMatrix(page,dialog);
 await capture(page,`${evidence}/membership-1440.png`);
 await dialog.getByRole('button',{name:/年付 省/}).click();
 const chenghuai=dialog.locator('.membership-plan[data-tier="chenghuai"]');
 await previewWithSpace(page,chenghuai);
 await choicebar.getByRole('button',{name:'选择此方案',exact:true}).click();
 await expect(chenghuai).toHaveAttribute('data-selected','true');
 await expect(dialog.getByRole('region',{name:'确认订单'})).toBeFocused();
 await chenghuai.getByRole('radio').focus();await page.keyboard.press('ArrowRight');
 await expect(dialog.locator('.membership-plan[data-tier="yishi"]').getByRole('radio')).toBeChecked();
 await expect(dialog.getByRole('region',{name:'确认订单'})).toHaveCount(0);
 await expect(chenghuai).toHaveAttribute('data-selected','false');
 expect(state.purchases,'changing the preview clears confirmation without posting an order').toHaveLength(0);
 await previewWithSpace(page,chenghuai);
 await choicebar.getByRole('button',{name:'选择此方案',exact:true}).click();
 await dialog.getByRole('button',{name:'月付',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'确认订单'})).toHaveCount(0);
 await expect(chenghuai).toHaveAttribute('data-selected','false');
 await dialog.getByRole('button',{name:/年付 省/}).click();
 await choicebar.getByRole('button',{name:'选择此方案',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'确认订单'})).toContainText('1,260');
 await expect(dialog.getByRole('region',{name:'确认订单'})).toContainText('不会扣款或发放积分');
 await dialog.getByRole('button',{name:'保存待支付订单'}).click();
 await expect(dialog.getByText('待支付',{exact:true})).toBeVisible();
 expect(state.purchases).toHaveLength(1);
 expect(state.purchases[0]).toMatchObject({kind:'subscription',tier:'chenghuai',cycle:'year',credits:100000});
 expect(state.purchases[0].requestKey).toBeTruthy();
 await dialog.getByRole('button',{name:'取消订单',exact:true}).click();
 await expect(dialog.getByText('已取消',{exact:true})).toBeVisible();
 expect(state.cancelled).toEqual([state.orders[0].id]);
 await dialog.getByRole('button',{name:'积分加油包',exact:true}).click();
 await expect(dialog.locator('.topup-card')).toHaveCount(7);
 await assertLayout(page,dialog,'.topup-card');
 await capture(page,`${evidence}/topup-1440.png`);
 await dialog.getByRole('spinbutton',{name:'自定义积分数量'}).fill('10001');
 await expect(dialog.locator('.custom .billing-buy')).toBeDisabled();
 await dialog.getByRole('spinbutton',{name:'自定义积分数量'}).fill('100000');
 await dialog.locator('.custom .billing-buy').click();await dialog.getByRole('button',{name:'保存待支付订单'}).click();
 await expect(dialog.getByText('待支付',{exact:true})).toBeVisible();
 expect(state.purchases).toHaveLength(2);
 expect(state.purchases[1]).toMatchObject({kind:'topup',credits:100000});
 expect(state.purchases[1].requestKey).not.toBe(state.purchases[0].requestKey);
 await page.reload();await page.getByRole('button',{name:'会员中心',exact:true}).click();
 await dialog.getByRole('button',{name:'订阅与订单',exact:true}).click();
 await expect(dialog.getByText('待支付',{exact:true})).toBeVisible();
 await expect(dialog.getByText('已取消',{exact:true})).toBeVisible();
 for(const width of [1024,768]) await captureTabs(page,width);
 const mobileContext=await browser.newContext({baseURL,viewport:{width:390,height:844},hasTouch:true,storageState:await page.context().storageState()});
 try {
  const mobile=await mobileContext.newPage(),mobileState=billingState();mobile.on('pageerror',e=>errors.push(e.message));
  await mockBilling(mobile,mobileState);await signIn(mobile);
  expect(await mobile.evaluate(()=>navigator.maxTouchPoints)).toBeGreaterThan(0);
  for(const width of [390,320]) {
   await mobile.setViewportSize({width,height:844});
   await expect(mobile.getByRole('button',{name:'会员中心',exact:true})).toBeVisible();
   expect(await mobile.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth+1),'home page horizontal overflow').toBe(true);
   await capture(mobile,`${evidence}/homepage-${width}.png`);
   await mobile.getByRole('button',{name:'会员中心',exact:true}).click();
   await captureTabs(mobile,width);
   await mobile.keyboard.press('Escape');
   await expect(mobile.getByRole('dialog',{name:'会员与积分中心'})).toBeHidden();
  }
  expect(mobileState.purchases).toHaveLength(0);
 } finally {
  await mobileContext.close();
 }
 // A current subscription prevents buying another tier while topups stay available.
 state.subscription={tier:'lingxu',cycle:'year',monthlyCredits:1200000,startsAt:new Date().toISOString(),endsAt:new Date(Date.now()+31*86400000).toISOString()};
 await page.reload();await page.getByRole('button',{name:'会员中心',exact:true}).click();
 await expect(dialog.locator('.membership-plan')).toHaveCount(5);
 await expect(dialog.locator('.membership-plan[data-tier="lingxu"]').getByRole('radio')).toBeChecked();
 await expect(choicebar.getByRole('button',{name:'当前方案',exact:true})).toBeDisabled();
 for(const radio of await dialog.locator('.membership-plan').getByRole('radio').all()) await expect(radio).toBeEnabled();
 await previewWithSpace(page,dialog.locator('.membership-plan[data-tier="chenghuai"]'));
 await expect(choicebar.getByRole('button',{name:'暂不可换档',exact:true})).toBeDisabled();
 await dialog.getByRole('button',{name:'积分加油包',exact:true}).click();
 for(const button of await dialog.locator('.topup-card .billing-buy').all()) await expect(button).toBeEnabled();
 const memberContext=await browser.newContext({baseURL,viewport:{width:390,height:844},hasTouch:true,storageState:await page.context().storageState()});
 try {
  const member=await memberContext.newPage(),memberState=billingState();member.on('pageerror',e=>errors.push(e.message));
  await member.route('**/api/v1/auth/session',async route=>{
   const response=await route.fetch();
   expect(response.ok(),'reuse the signed-in test account').toBe(true);
   const session=await response.json();
   await route.fulfill({response,json:{...session,role:'member',workspace:{...session.workspace,role:'member'}}});
  });
  await mockBilling(member,memberState);await signIn(member);
  await member.getByRole('button',{name:'会员中心',exact:true}).click();
  const memberDialog=member.getByRole('dialog',{name:'会员与积分中心'});
  await expect(memberDialog.locator('.membership-plan')).toHaveCount(5);
  for(const radio of await memberDialog.locator('.membership-plan').getByRole('radio').all()) await expect(radio).toBeEnabled();
  await expect(memberDialog.locator('.billing-choicebar').getByRole('button',{name:'由所有者购买',exact:true})).toBeDisabled();
  await previewWithSpace(member,memberDialog.locator('.membership-plan[data-tier="yuhua"]'));
  await expect(memberDialog.locator('.billing-choicebar')).toContainText('羽化');
  await expect(memberDialog.locator('.billing-choicebar .billing-buy')).toBeDisabled();
  await memberDialog.getByRole('button',{name:'积分加油包',exact:true}).click();
  await expect(memberDialog.locator('.topup-card')).toHaveCount(7);
  for(const button of await memberDialog.locator('.topup-card .billing-buy').all()) await expect(button).toBeDisabled();
  expect(memberState.purchases).toHaveLength(0);
 } finally {
  await memberContext.close();
 }
 expect(state.purchases).toHaveLength(2);
 expect(errors).toEqual([]);
});
