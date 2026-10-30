import { mkdir } from 'node:fs/promises';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { prepare } from './help-test-fixtures';
const evidence = 'evidence/billing-cards-20261021';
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
const billingState = () => ({ orders: [] as Order[], purchases: [] as Purchase[], cancelled: [] as string[], subscription: null as Subscription|null, planIntent:null as null|{tier:string;cycle:'month'|'year';updatedAt:string;revision:number},planIntentRevision:0,intentWrites:[] as {method:string;body:Record<string,unknown>}[] });

async function mockBilling(page: Page, state: ReturnType<typeof billingState>) {
 await page.route('**/api/v1/billing',route=>route.fulfill({json:{plans,paymentReady:false,balance:0,subscriptionCredits:0,topupCredits:0,subscription:state.subscription,orders:state.orders,planIntent:state.planIntent,planIntentRevision:state.planIntentRevision,capacities,unsubscribedCapacity,capacity:{...unsubscribedCapacity,memberCount:1,editorCount:0,pendingInvites:0,tokenCount:0,storageUsedBytes:0,storageReservedBytes:0,inspectInFlight:0,generationInFlight:0}}}));
 await page.route('**/api/v1/billing/plan-intent',async route=>{
  const method=route.request().method(),body=route.request().postDataJSON() as Record<string,unknown>;
  expect(['PUT','DELETE']).toContain(method);expect(body.expectedRevision).toBe(state.planIntentRevision);
  state.intentWrites.push({method,body});state.planIntentRevision++;
  if(method==='DELETE'){state.planIntent=null;return route.fulfill({json:{ok:true,planIntentRevision:state.planIntentRevision,planIntent:null}})}
  expect(['month','year']).toContain(body.cycle);expect(plans.some(plan=>plan.id===body.tier)).toBe(true);
  state.planIntent={tier:String(body.tier),cycle:body.cycle as 'month'|'year',revision:state.planIntentRevision,updatedAt:new Date().toISOString()};
  return route.fulfill({json:state.planIntent});
 });
 await page.route('**/api/v1/billing/quote',route=>route.fulfill({json:{version:'api-cost-2026-10-19',credits:19695,estimate:false,lines:[25,2310,4970,12390].map((cost,i)=>({sku:'actual-'+i,model:i===0?'image-01':'Seedance 2.0',calls:1,perCall:cost,credits:cost}))}}));
 await page.route('**/api/v1/billing/orders*',async route=>{
  if(route.request().method()==='GET')return route.fulfill({json:{items:state.orders,nextCursor:''}});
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
 // One browser evaluation samples every comparison baseline in the same frame.
 // Separate boundingBox calls can straddle the dialog's viewport-resize layout.
 const sample=()=>dialog.locator('.membership-plan').evaluateAll(columns=>columns.map(column=>{
  const box=(element:Element|null)=>{if(!element)return null;const rect=element.getBoundingClientRect();return rect.width>0&&rect.height>0?{x:rect.x,y:rect.y,width:rect.width,height:rect.height}:null;};
  return{column:box(column),cta:box(column.querySelector('.plan-cta')),pricing:box(column.querySelector('.plan-pricing'))};
 }));
 let measured=await sample(),previous='';
 await expect.poll(async()=>{
  measured=await sample();const key=JSON.stringify(measured),stable=key===previous;previous=key;
  return measured.length===5&&measured.every(value=>value.column&&value.cta&&value.pricing)&&stable;
 },{message:'all five plan baselines settle after viewport resize'}).toBe(true);
 const boxes=measured.map(value=>value.column);
 expect(boxes.every(Boolean),'all five plan columns render').toBe(true);
 expect(new Set(boxes.map(box=>Math.round(box!.y))).size,'all five plans share one comparison row').toBe(1);
 const viewport=page.viewportSize()!;
 for(const selector of ['.plan-cta','.plan-pricing']) {
  const aligned=measured.map(value=>selector==='.plan-cta'?value.cta:value.pricing);
  expect(aligned.every(Boolean),'every plan has an action and price').toBe(true);
  expect(new Set(aligned.map(box=>Math.round(box!.y))).size,`${selector} shares a comparison baseline`).toBe(1);
 }
 const button=measured[0].cta!;
 expect(button!.y+button!.height,'desktop plan action fits in the viewport').toBeLessThanOrEqual(viewport.height);
}

async function assertPlanLayout(page:Page,dialog:Locator) {
 const scroll=dialog.locator('.billing-scroll'),columns=dialog.locator('.membership-plan');
 await expect(columns.locator('.plan-cta')).toHaveCount(5);
 await expect(dialog.locator('.billing-choicebar')).toHaveCount(0);
 await assertLayout(page,dialog,'.membership-plan');
 for(const column of await columns.all()) {
  const size=await column.evaluate(el=>({client:el.clientWidth,scroll:el.scrollWidth}));
  expect(size.client,'plan has a measurable layout box').toBeGreaterThan(0);
  expect(size.scroll,'plan content fits its card').toBeLessThanOrEqual(size.client);
 }
 const width=page.viewportSize()!.width,boxes=await columns.evaluateAll(els=>els.map(el=>({x:el.getBoundingClientRect().x,y:el.getBoundingClientRect().y})));
 if(width>=700&&width<1180) {
  expect(Math.round(boxes[0].y),'tablet plans use two columns').toBe(Math.round(boxes[1].y));
  expect(boxes[2].y,'third tablet plan starts the next row').toBeGreaterThan(boxes[0].y);
 }
 if(width<=699) {
  expect(new Set(boxes.map(box=>Math.round(box.x))).size,'mobile plans use one readable column').toBe(1);
  expect(boxes.every((box,index)=>index===0||box.y>boxes[index-1].y),'mobile plan order is preserved').toBe(true);
  const closeBox=(await dialog.locator('[data-slot="dialog-close"]').boundingBox())!;
  expect(closeBox.width,'mobile close target width').toBeGreaterThanOrEqual(44);
  expect(closeBox.height,'mobile close target height').toBeGreaterThanOrEqual(44);
 }
 const lastButton=columns.last().locator('.plan-cta');
 await lastButton.scrollIntoViewIfNeeded();
 const scrollBox=(await scroll.boundingBox())!,buttonBox=(await lastButton.boundingBox())!;
 expect(buttonBox.y,'last plan action can scroll below the content top').toBeGreaterThanOrEqual(scrollBox.y);
 expect(buttonBox.y+buttonBox.height,'last plan action is reachable above the content bottom').toBeLessThanOrEqual(scrollBox.y+scrollBox.height+1);
 await scroll.evaluate(el=>{el.scrollTop=0});
}

async function capture(page:Page,path:string) {
 const heading=page.locator('.billing-scroll h2').first();
 if(await page.locator('.billing-dialog[data-billing-step="confirm"]').count()===0&&await heading.isVisible()) await heading.click();
 await page.mouse.move(1,1);
 await expect(page.locator('[data-sonner-toast]:visible'),'transient notifications clear before capturing the page').toHaveCount(0,{timeout:10000});
 await page.screenshot({animations:'disabled',path});
}

async function assertAnnualLayout(page:Page,dialog:Locator) {
 await dialog.getByRole('group',{name:'付费周期',exact:true}).getByRole('button',{name:/年付 省/}).click();
 await expect(dialog.locator('.billing-policy')).toContainText('105');
 for(const plan of plans) {
  const column=dialog.locator(`.membership-plan[data-tier="${plan.id}"]`);
  await expect(column.locator('.billing-price')).toContainText((plan.yearFen/100).toLocaleString('zh-CN'));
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
 await assertPlanLayout(page,dialog);
 await dialog.getByRole('group',{name:'付费周期',exact:true}).getByRole('button',{name:'月付',exact:true}).click();
 await expect(dialog.getByRole('group',{name:'付费周期',exact:true}).getByRole('button',{name:'月付',exact:true})).toHaveAttribute('aria-pressed','true');
 await expect(dialog.locator('.billing-policy')).toContainText('110');
}

async function captureTabs(page:Page,width:number) {
 await page.setViewportSize({width,height:width<=390?844:900});
 const dialog=page.getByRole('dialog',{name:'会员与积分中心'});
 await dialog.getByRole('button',{name:'会员订阅',exact:true}).click();
 await dialog.locator('.billing-scroll').evaluate(el=>{el.scrollTop=0});
 await expect(dialog.locator('.membership-plan')).toHaveCount(5);
 await assertAnnualLayout(page,dialog);
 await assertPlanLayout(page,dialog);
 if(width>=1180) await assertDesktopMatrix(page,dialog);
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
 await prepare(page, { savedDraft: '' });
 await mockBilling(page,state);
 await page.reload();
 await page.getByRole('button',{name:'会员中心',exact:true}).click();
 const dialog=page.getByRole('dialog',{name:'会员与积分中心'});
 await expect(dialog.locator('.membership-heading h2')).toBeVisible();
 const columns=dialog.locator('.membership-plans .membership-plan');
 await expect(columns).toHaveCount(5);
 expect(await columns.evaluateAll(els=>els.map(el=>el.getAttribute('data-tier')))).toEqual(plans.map(plan=>plan.id));
 await expect(dialog.locator('.membership-plan[data-selected="true"]')).toHaveCount(0);
 await expect(dialog.locator('.membership-plan[data-recommended="true"]')).toHaveCount(1);
 await expect(dialog.locator('.membership-plan[data-tier="yufeng"][data-recommended="true"]')).toContainText('推荐');
 await expect(dialog.locator('.realm-sculpture, .membership-atlas')).toHaveCount(0);
 for(const plan of plans) {
  const column=dialog.locator(`.membership-plan[data-tier="${plan.id}"]`);
  await expect(column).toHaveAccessibleName(plan.name);
  await expect(column.getByRole('group')).toHaveCount(3);
  await expect(column.getByRole('group',{name:`每期 ${plan.credits.toLocaleString('zh-CN')} 积分，每 31 天发放`,exact:true})).toContainText(new RegExp(`${plan.credits/10000}\\s*万`));
  await expect(column.getByRole('group',{name:`image-01 图片约 ${(plan.credits/25).toLocaleString('zh-CN')} 张`,exact:true})).toContainText((plan.credits/25).toLocaleString('zh-CN'));
  await expect(column.getByRole('group',{name:`480P 五秒视频约 ${Math.floor(plan.credits/2310).toLocaleString('zh-CN')} 段`,exact:true})).toContainText(Math.floor(plan.credits/2310).toLocaleString('zh-CN'));
  await expect(column.locator('.billing-price')).toContainText((plan.monthFen/100).toLocaleString('zh-CN'));
  const button=column.getByRole('button',{name:'登记意向（支付未开通）',exact:true});
  await expect(button).toBeEnabled();
  await button.click();
  await expect(column).toHaveAttribute('data-selected','true');
  const confirmation=dialog.getByRole('region',{name:'确认订单'});
  await expect(confirmation).toBeFocused();
  await expect(confirmation).toContainText(`${plan.name} · 月付`);
  await expect(confirmation).toContainText((plan.monthFen/100).toLocaleString('zh-CN'));
  await expect(confirmation).toContainText(plan.credits.toLocaleString('zh-CN'));
  expect(state.purchases,'selecting any plan only opens its confirmation').toHaveLength(0);
  await dialog.getByRole('button',{name:'返回选择',exact:true}).click();
  await expect(column).toHaveAttribute('data-selected','false');
 }
 await expect(dialog.locator('.membership-plan .plan-cta')).toHaveCount(5);
 const keyboardAction=dialog.locator('.membership-plan[data-tier="yishi"]').getByRole('button',{name:'登记意向（支付未开通）',exact:true});
 await keyboardAction.focus();await page.keyboard.press('Enter');
 await expect(dialog.getByRole('region',{name:'确认订单'})).toContainText('遗世 · 月付');
 expect(state.purchases,'keyboard activation opens confirmation without ordering').toHaveLength(0);
 await dialog.getByRole('button',{name:'返回选择',exact:true}).click();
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
 await dialog.locator('.billing-scroll').evaluate(el=>{el.scrollTop=0});
 await assertPlanLayout(page,dialog);
 await assertDesktopMatrix(page,dialog);
 await capture(page,`${evidence}/membership-1440.png`);
 await page.setViewportSize({width:1440,height:1200});
 await assertDesktopMatrix(page,dialog);
 await capture(page,`${evidence}/membership-overview-1440.png`);
 await page.setViewportSize({width:1440,height:900});
 await dialog.getByRole('group',{name:'付费周期',exact:true}).getByRole('button',{name:/年付 省/}).click();
 const chenghuai=dialog.locator('.membership-plan[data-tier="chenghuai"]');
 await chenghuai.getByRole('button',{name:'登记意向（支付未开通）',exact:true}).click();
 await expect(chenghuai).toHaveAttribute('data-selected','true');
 await expect(chenghuai.getByRole('button',{name:'登记意向（支付未开通）',exact:true})).toHaveAttribute('aria-pressed','true');
 await expect(dialog.getByRole('region',{name:'确认订单'})).toBeFocused();
 await dialog.getByRole('button',{name:'返回选择',exact:true}).click();
 await dialog.locator('.membership-plan[data-tier="yishi"]').getByRole('button',{name:'登记意向（支付未开通）',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'确认订单'})).toContainText('遗世 · 年付');
 await expect(dialog.getByRole('region',{name:'确认订单'})).toContainText('2,520');
 await expect(chenghuai).toHaveAttribute('data-selected','false');
 expect(state.purchases,'changing plans replaces confirmation without posting an order').toHaveLength(0);
 await dialog.getByRole('button',{name:'返回选择',exact:true}).click();
 await dialog.getByRole('group',{name:'付费周期',exact:true}).getByRole('button',{name:'月付',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'确认订单'})).toHaveCount(0);
 await expect(chenghuai).toHaveAttribute('data-selected','false');
 await chenghuai.getByRole('button',{name:'登记意向（支付未开通）',exact:true}).click();
 await dialog.getByRole('button',{name:'返回选择',exact:true}).click();
 await dialog.getByRole('button',{name:'积分加油包',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'确认订单'})).toHaveCount(0);
 await dialog.getByRole('button',{name:'会员订阅',exact:true}).click();
 await expect(dialog.locator('.membership-plan[data-selected="true"]')).toHaveCount(0);
 await chenghuai.getByRole('button',{name:'登记意向（支付未开通）',exact:true}).click();
 await page.keyboard.press('Escape');
 await expect(dialog).toBeHidden();
 await page.getByRole('button',{name:'会员中心',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'确认订单'})).toHaveCount(0);
 await expect(dialog.locator('.membership-plan[data-selected="true"]')).toHaveCount(0);
 expect(state.purchases,'explicit return, period, navigation and close keep selections cleared without ordering').toHaveLength(0);
 await dialog.getByRole('group',{name:'付费周期',exact:true}).getByRole('button',{name:/年付 省/}).click();
 await chenghuai.getByRole('button',{name:'登记意向（支付未开通）',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'确认订单'})).toContainText('1,260');
 await expect(dialog.getByRole('region',{name:'确认订单'})).toContainText('不会扣款或发放积分');
 await dialog.getByRole('button',{name:'保存意向订单（不会支付）',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'最近订单',exact:true}).getByText('待支付',{exact:true})).toBeVisible();
 expect(state.purchases).toHaveLength(1);
 expect(state.purchases[0]).toMatchObject({kind:'subscription',tier:'chenghuai',cycle:'year',credits:100000});
 expect(state.purchases[0].requestKey).toBeTruthy();
 await dialog.getByRole('button',{name:'取消订单',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'最近订单',exact:true}).getByText('已取消',{exact:true})).toBeVisible();
 expect(state.cancelled).toEqual([state.orders[0].id]);
 await dialog.getByRole('button',{name:'积分加油包',exact:true}).click();
 await expect(dialog.locator('.topup-card')).toHaveCount(7);
 await assertLayout(page,dialog,'.topup-card');
 await capture(page,`${evidence}/topup-1440.png`);
 await dialog.getByRole('spinbutton',{name:'自定义积分数量'}).fill('10001');
 await expect(dialog.locator('.custom .billing-buy')).toBeDisabled();
 await dialog.getByRole('spinbutton',{name:'自定义积分数量'}).fill('100000');
 await dialog.locator('.custom .billing-buy').click();await dialog.getByRole('button',{name:'保存意向订单（不会支付）',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'最近订单',exact:true}).getByText('待支付',{exact:true})).toBeVisible();
 expect(state.purchases).toHaveLength(2);
 expect(state.purchases[1]).toMatchObject({kind:'topup',credits:100000});
 expect(state.purchases[1].requestKey).not.toBe(state.purchases[0].requestKey);
 await page.reload();await page.getByRole('button',{name:'会员中心',exact:true}).click();
 await dialog.getByRole('button',{name:'订阅与订单',exact:true}).click();
 await expect(dialog.getByRole('region',{name:'最近订单',exact:true}).getByText('待支付',{exact:true})).toBeVisible();
 await expect(dialog.getByRole('region',{name:'最近订单',exact:true}).getByText('已取消',{exact:true})).toBeVisible();
 for(const width of [1180,1024,768,699,641]) await captureTabs(page,width);
 for(const size of [{width:1280,height:720},{width:1024,height:640},{width:320,height:568}]) {
  await page.setViewportSize(size);
  await dialog.getByRole('button',{name:'会员订阅',exact:true}).click();
  await assertPlanLayout(page,dialog);
  if(size.width>=1180) await assertDesktopMatrix(page,dialog);
  await dialog.locator('.membership-plan[data-tier="yuhua"]').getByRole('button',{name:'登记意向（支付未开通）',exact:true}).click();
  const confirmation=dialog.getByRole('region',{name:'确认订单'});
  await expect(confirmation).toBeFocused();
  await expect(confirmation).toContainText('羽化 · 月付');
  const save=confirmation.getByRole('button',{name:'保存意向订单（不会支付）',exact:true});
  await save.focus();
  const saveBox=(await save.boundingBox())!;
  expect(saveBox.y,'short-screen confirmation action is below the viewport top').toBeGreaterThanOrEqual(0);
  expect(saveBox.y+saveBox.height,'short-screen confirmation action fits the viewport').toBeLessThanOrEqual(size.height);
  await assertLayout(page,dialog,'.billing-confirm');
  await capture(page,`${evidence}/confirmation-${size.width}x${size.height}.png`);
  await confirmation.getByRole('button',{name:'返回选择',exact:true}).click();
  expect(state.purchases,'short-screen plan confirmation creates no extra order').toHaveLength(2);
 }
 const mobileContext=await browser.newContext({baseURL,viewport:{width:390,height:844},hasTouch:true,storageState:await page.context().storageState()});
 try {
  const mobile=await mobileContext.newPage(),mobileState=billingState();mobile.on('pageerror',e=>errors.push(e.message));
  await prepare(mobile, { savedDraft: '' });await mockBilling(mobile,mobileState);await mobile.reload();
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
 await expect(dialog.locator('.membership-plan[data-tier="lingxu"]').getByRole('button',{name:'当前方案',exact:true})).toBeDisabled();
 await expect(dialog.getByRole('button',{name:'查看换档说明',exact:true})).toHaveCount(4);
 const purchasesBeforeHold=state.purchases.length;
 await dialog.getByRole('button',{name:'查看换档说明',exact:true}).first().click();
 await expect(dialog).toContainText('不会创建换档订单');
 expect(state.purchases).toHaveLength(purchasesBeforeHold);
 await dialog.getByRole('button',{name:'积分加油包',exact:true}).click();
 for(const button of await dialog.locator('.topup-card .billing-buy').all()) await expect(button).toBeEnabled();
 const memberContext=await browser.newContext({baseURL,viewport:{width:390,height:844},hasTouch:true,storageState:await page.context().storageState()});
 try {
  const member=await memberContext.newPage(),memberState=billingState();member.on('pageerror',e=>errors.push(e.message));
  await prepare(member, { role: 'editor', savedDraft: '' });
  await mockBilling(member,memberState);await member.reload();
  await member.getByRole('button',{name:'会员中心',exact:true}).click();
  const memberDialog=member.getByRole('dialog',{name:'会员与积分中心'});
  await expect(memberDialog.locator('.membership-plan')).toHaveCount(5);
  await expect(memberDialog.getByRole('button',{name:'由所有者购买',exact:true})).toHaveCount(5);
  for(const button of await memberDialog.locator('.membership-plan .plan-cta').all()) await expect(button).toBeEnabled();
  await memberDialog.getByRole('button',{name:'由所有者购买',exact:true}).first().click();
  await expect(memberDialog).toContainText('只有工作室所有者可以购买会员');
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

test('expiry change plan is editable and cancellable without creating an order',async({page})=>{
 const state=billingState();state.subscription={tier:'chenghuai',cycle:'month',monthlyCredits:100000,startsAt:new Date().toISOString(),endsAt:new Date(Date.now()+86400000).toISOString()};
 await prepare(page,{savedDraft:''});await mockBilling(page,state);await page.reload();await page.getByRole('button',{name:'会员中心',exact:true}).click();const dialog=page.getByRole('dialog',{name:'会员与积分中心'});
 const choice=dialog.getByRole('combobox',{name:'到期后的方案',exact:true});
 await choice.selectOption('yufeng');await dialog.getByRole('group',{name:'预约周期',exact:true}).getByRole('button',{name:'年付',exact:true}).click();
 await dialog.getByRole('button',{name:'预约到期后的方案',exact:true}).click();await expect.poll(()=>state.planIntent?.tier).toBe('yufeng');await expect(dialog).toContainText('当前预约为到期后购买 御风（年付）');expect(state.planIntent?.cycle).toBe('year');expect(state.purchases).toHaveLength(0);
 await choice.selectOption('lingxu');await dialog.getByRole('button',{name:'预约到期后的方案',exact:true}).click();await expect.poll(()=>state.planIntent?.tier).toBe('lingxu');await expect(dialog).toContainText('当前预约为到期后购买 凌虚（年付）');
 await dialog.getByRole('button',{name:'取消预约',exact:true}).click();await expect.poll(()=>state.planIntent).toBeNull();await expect(dialog).toContainText('可以预约到期后的方案。预约不扣费，到期后仍要你确认购买。');
 expect(state.intentWrites).toEqual([{method:'PUT',body:{expectedRevision:0,tier:'yufeng',cycle:'year'}},{method:'PUT',body:{expectedRevision:1,tier:'lingxu',cycle:'year'}},{method:'DELETE',body:{expectedRevision:2}}]);expect(state.purchases).toHaveLength(0);expect(state.orders).toHaveLength(0);
});
