import {test,expect,type Page} from '@playwright/test';
import {prepare,recordLedger} from './help-test-fixtures';

const dialog=(page:Page)=>page.getByRole('dialog',{name:'账号与创作设置',exact:true});
async function open(page:Page){await page.getByRole('button',{name:'打开个人中心',exact:true}).click();await page.getByRole('button',{name:'外观设置',exact:true}).click();await expect(dialog(page).getByRole('button',{name:'浅色',exact:true})).toBeEnabled();await dialog(page).getByRole('tab',{name:'兑换',exact:true}).click();return dialog(page)}
async function close(page:Page){await dialog(page).getByRole('button',{name:'关闭',exact:true}).click();const discard=dialog(page).getByRole('button',{name:'放弃本页更改并关闭',exact:true});if(await discard.isVisible())await discard.click();await expect(dialog(page)).toBeHidden()}
test.afterEach(recordLedger);

for(const delayed of ['POST','GET'] as const)test('late '+delayed+' redemption acknowledgement cannot erase a later unknown original',async({page})=>{
 const prepared=await prepare(page),code1='ORAFO-'+'A'.repeat(43),code2='ORAFO-'+'B'.repeat(43);let firstId='',secondId='',posts=0,holdFirstGet=delayed==='GET',started!:()=>void,release!:()=>void;
 const startedPromise=new Promise<void>(resolve=>{started=resolve}),gate=new Promise<void>(resolve=>{release=resolve});
 await page.route('**/api/v1/billing/redemption-requests**',async route=>{
  const request=route.request();
  if(request.method()==='GET'){
   if(holdFirstGet){holdFirstGet=false;started();await gate}
   return route.fulfill({json:{requestId:firstId,credits:10,status:'redeemed'}});
  }
  posts++;const body=request.postDataJSON();
  if(body.code===code1){if(!firstId)firstId=body.requestId;expect(body.requestId).toBe(firstId);if(posts===1){if(delayed==='POST'){started();await gate}else return route.abort('failed')}return route.fulfill({json:{requestId:firstId,credits:10,status:'redeemed'}})}
  expect(body.code).toBe(code2);secondId=body.requestId;return route.abort('failed');
 });
 const panel=await open(page);await panel.getByLabel('兑换码',{exact:true}).fill(code1);await panel.getByRole('button',{name:'兑换到当前工作室',exact:true}).click();
 if(delayed==='GET'){await expect(panel.getByRole('button',{name:'查询原兑换结果',exact:true})).toBeEnabled();await panel.getByRole('button',{name:'查询原兑换结果',exact:true}).click()}
 await startedPromise;await close(page);const reopened=await open(page);
 await reopened.getByRole('button',{name:'重试同一请求',exact:true}).click();await expect(reopened.getByRole('button',{name:'兑换到当前工作室',exact:true})).toBeVisible();
 await reopened.getByLabel('兑换码',{exact:true}).fill(code2);await reopened.getByRole('button',{name:'兑换到当前工作室',exact:true}).click();await expect(reopened.getByRole('button',{name:'查询原兑换结果',exact:true})).toBeEnabled();expect(secondId).not.toBe(firstId);
 const oldResponse=page.waitForResponse(response=>response.url().includes('/billing/redemption-requests')&&response.request().method()===delayed&&response.status()===200);release();await oldResponse;
 await expect(reopened.getByText('原请求：'+secondId,{exact:true})).toBeVisible();
 await expect.poll(()=>page.evaluate(id=>Object.entries(localStorage).some(([key,raw])=>key.startsWith('orafo:redemption-pending:')&&raw.includes(id)),secondId)).toBe(true);
 expect(posts).toBe(3);expect(prepared.ledger.writes).toEqual([]);expect(prepared.ledger.unhandled).toEqual([]);expect(prepared.ledger.pageErrors).toEqual([]);
 // Preserve the actual unknown-operation notice for visual review as well as IDs.
 for(const width of [1440,320]){await page.setViewportSize({width,height:900});await reopened.getByText('原请求：'+secondId,{exact:true}).scrollIntoViewIfNeeded();await page.screenshot({path:test.info().outputPath(`financial-pending-${width}.png`)});}
});

test('legacy financial IDs remain untouched and are never replayed into the current data authority',async({page})=>{
 const prepared=await prepare(page);const legacyKey='orafo:redemption-pending:v1:'+JSON.stringify([prepared.session.workspace.id,prepared.session.user.id]);
 const legacy=JSON.stringify({requestId:'36554de2-a033-4ea8-8cf0-6a7d9dad9224',code:'ORAFO-'+'L'.repeat(43)});
 await page.evaluate(({key,value})=>localStorage.setItem(key,value),{key:legacyKey,value:legacy});const panel=await open(page);
 await expect(panel.getByText(/旧环境的兑换或签发原记录/)).toBeVisible();await expect(panel.getByRole('button',{name:'重试同一请求',exact:true})).toHaveCount(0);
 expect(await page.evaluate(key=>localStorage.getItem(key),legacyKey)).toBe(legacy);expect(prepared.ledger.writes).toEqual([]);expect(prepared.ledger.unhandled).toEqual([]);
});

test('late issuer POST and metadata GET cannot unlock or overwrite a newer operation',async({page})=>{
 const prepared=await prepare(page,{developer:true});let body:Record<string,unknown>|null=null,posts=0,gets=0;
 let releasePost!:()=>void,postStarted!:()=>void,releaseGet1!:()=>void,get1Started!:()=>void,releaseGet2!:()=>void,get2Started!:()=>void;
 const postGate=new Promise<void>(resolve=>{releasePost=resolve}),postReady=new Promise<void>(resolve=>{postStarted=resolve});
 const get1Gate=new Promise<void>(resolve=>{releaseGet1=resolve}),get1Ready=new Promise<void>(resolve=>{get1Started=resolve});
 const get2Gate=new Promise<void>(resolve=>{releaseGet2=resolve}),get2Ready=new Promise<void>(resolve=>{get2Started=resolve});
 await page.route('**/api/v1/billing/redemption-codes**',async route=>{
  if(route.request().method()==='POST'){
   posts++;const current=route.request().postDataJSON();if(!body)body=current;else expect(current).toEqual(body);
   if(posts===1){postStarted();await postGate;return route.fulfill({json:{...body,code:'ORAFO-'+'F'.repeat(43),uses:0}})}
   return route.fulfill({json:{...body,uses:0}});
  }
  gets++;if(gets===1){get1Started();await get1Gate}else{get2Started();await get2Gate}
  return route.fulfill({json:{...body,uses:0}});
 });
 const panel=await open(page);await panel.getByText('管理员签发单次兑换码',{exact:true}).click();await panel.getByRole('button',{name:'明确签发',exact:true}).click();await postReady;
 await close(page);let reopened=await open(page);await reopened.getByText('管理员签发单次兑换码',{exact:true}).click();await reopened.getByRole('button',{name:'重试同一签发请求',exact:true}).click();
 await expect(reopened.getByRole('button',{name:'查询原签发记录',exact:true})).toBeEnabled();await reopened.getByRole('button',{name:'查询原签发记录',exact:true}).click();await get1Ready;
 const oldPost=page.waitForResponse(response=>response.url().includes('/billing/redemption-codes')&&response.request().method()==='POST'&&response.status()===200);releasePost();await oldPost;
 await expect(reopened.getByRole('button',{name:'查询原签发记录',exact:true})).toBeDisabled();await expect(reopened.locator('input[readonly]')).not.toHaveValue('ORAFO-'+'F'.repeat(43));
 await close(page);reopened=await open(page);await reopened.getByText('管理员签发单次兑换码',{exact:true}).click();await reopened.getByRole('button',{name:'查询原签发记录',exact:true}).click();await get2Ready;
 const oldGet=page.waitForResponse(response=>response.url().includes('/billing/redemption-codes/')&&response.request().method()==='GET'&&response.status()===200);releaseGet1();await oldGet;
 await expect(reopened.getByRole('button',{name:'查询原签发记录',exact:true})).toBeDisabled();releaseGet2();
 await expect(reopened.getByRole('button',{name:'查询原签发记录',exact:true})).toBeEnabled();expect(posts).toBe(2);expect(gets).toBe(2);
 expect(prepared.ledger.writes).toEqual([]);expect(prepared.ledger.unhandled).toEqual([]);expect(prepared.ledger.pageErrors).toEqual([]);
});
