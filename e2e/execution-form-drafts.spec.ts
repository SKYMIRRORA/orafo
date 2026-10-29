import { expect,test,type Page } from '@playwright/test';
import { mkdir } from 'node:fs/promises';
import { createHash } from 'node:crypto';
const workspaceId='e0000000-0000-4000-8000-000000000010';
async function prepare(page:Page,start='/'){
 const writes:string[]=[],errors:string[]=[];page.on('pageerror',e=>errors.push(e.message));
 await page.route('**/api/v1/**',async route=>{const request=route.request(),p=new URL(request.url()).pathname.replace('/api/v1','');if(request.method()!=='GET'){writes.push(`${request.method()} ${p}`);return route.abort();}const snapshot=await page.evaluate(()=>(window as any).executionDraftFixture);let body:unknown;if(p===`/projects/${snapshot.project.id}`)body=snapshot;else if(p==='/runtime/runs')body={runs:[]};else if(p==='/runtime/sandbox/workspaces')body={workspaces:[{id:workspaceId,scope:{projectId:snapshot.project.id,branchId:snapshot.project.branchId},name:'原文件工作区',revision:1,leaseEpoch:0,profileDigest:'a'.repeat(64),expiresAt:'2026-11-01T00:00:00Z'}]};else if(p===`/runtime/sandbox/workspaces/${workspaceId}/checkpoints`)body={checkpoints:[]};else if(p==='/runtime/collaborations/plans')body={plans:[]};else throw Error(`Unlisted fixture read ${p}`);return route.fulfill({json:body});});
 await page.goto(start,{waitUntil:'domcontentloaded'});return {writes,errors};
}
async function open(page:Page){const python=page.locator('.pe-heading button[aria-expanded]');if(await python.getAttribute('aria-expanded')==='false')await python.click();for(const section of await page.locator('details.ew-section').all())if(!await section.evaluate(e=>(e as HTMLDetailsElement).open))await section.locator(':scope > summary').click();await page.getByRole('combobox',{name:'当前文件工作区',exact:true}).selectOption(workspaceId);for(const preparation of await page.locator('details.ew-compose').all())if(!await preparation.evaluate(e=>(e as HTMLDetailsElement).open))await preparation.locator(':scope > summary').click();}
test('unsubmitted execution inputs survive task unmount and reload without authorizing work',async({page})=>{
 const {writes,errors}=await prepare(page);await open(page);
 const python='print("original unsent Python")\n  # keep spaces  ',urls='https://example.com/\n',goal='尚未提交的协作目标\n  保留原字节  ',code='print("original unsent collaboration")\n';
 await page.getByRole('textbox',{name:'本次执行的 Python 代码',exact:true}).fill(python);
 await page.getByRole('textbox',{name:'公开网页地址',exact:true}).fill(urls);
 await page.getByRole('textbox',{name:'协作目标',exact:true}).fill(goal);
 await page.locator('details.ew-section').nth(1).getByRole('textbox',{name:'工作区与协作 Python 代码',exact:true}).fill('print("original workspace code")\n');
 await page.locator('details.ew-section').nth(2).getByRole('textbox',{name:'工作区与协作 Python 代码',exact:true}).fill(code);
 await page.getByRole('button',{name:'收起任务',exact:true}).click();await page.getByRole('button',{name:'重新打开任务',exact:true}).click();await open(page);
 await expect(page.getByRole('textbox',{name:'本次执行的 Python 代码',exact:true})).toHaveValue(python);
 await expect(page.getByRole('textbox',{name:'公开网页地址',exact:true})).toHaveValue(urls);
 await expect(page.getByRole('textbox',{name:'协作目标',exact:true})).toHaveValue(goal);
 await expect(page.locator('details.ew-section').nth(1).getByRole('textbox',{name:'工作区与协作 Python 代码',exact:true})).toHaveValue('print("original workspace code")\n');
 await expect(page.locator('details.ew-section').nth(2).getByRole('textbox',{name:'工作区与协作 Python 代码',exact:true})).toHaveValue(code);
 await page.reload();await open(page);await expect(page.getByRole('textbox',{name:'协作目标',exact:true})).toHaveValue(goal);expect(writes).toEqual([]);expect(errors).toEqual([]);
});
test('cleared inputs stay empty after close and reload, and review permission is never recovered',async({page})=>{
 const {writes,errors}=await prepare(page);await open(page);const input=page.getByRole('textbox',{name:'本次执行的 Python 代码',exact:true});await input.fill('old code');await input.fill('');await page.getByRole('textbox',{name:'公开网页地址',exact:true}).fill('https://example.com/');await page.locator('details.ew-section').first().getByRole('checkbox').check();await page.getByRole('textbox',{name:'协作目标',exact:true}).fill('old goal');await page.getByRole('textbox',{name:'协作目标',exact:true}).fill('');await page.reload();await open(page);await expect(input).toHaveValue('');await expect(page.getByRole('textbox',{name:'协作目标',exact:true})).toHaveValue('');await expect(page.locator('details.ew-section').first().getByRole('checkbox')).not.toBeChecked();expect(writes).toEqual([]);expect(errors).toEqual([]);
});
test('accounts and original conversations stay separate while an old project GET completes late',async({page})=>{
 const {writes,errors}=await prepare(page);await open(page);const goal=page.getByRole('textbox',{name:'协作目标',exact:true});await goal.fill('private account A task A');
 let release!:()=>void,started!:()=>void;const wait=new Promise<void>(r=>{release=r;}),ready=new Promise<void>(r=>{started=r;});let delayed=true;
 await page.route('**/api/v1/projects/*',async route=>{if(!delayed)return route.fallback();delayed=false;const snapshot=await page.evaluate(()=>(window as any).executionDraftFixture);started();await wait;return route.fulfill({json:snapshot});});
 await page.getByRole('button',{name:'读取原协作计划',exact:true}).click();await ready;await page.getByRole('button',{name:'切换账号 a',exact:true}).click();await open(page);await expect(goal).toHaveValue('');await goal.fill('private B');release();await expect(goal).toHaveValue('private B');
 await page.getByRole('button',{name:'切换账号 b',exact:true}).click();await open(page);await expect(goal).toHaveValue('private account A task A');await page.getByRole('button',{name:'切换对话 task-a',exact:true}).click();await open(page);await expect(goal).toHaveValue('');await goal.fill('private account A task B');await page.getByRole('button',{name:'切换对话 task-b',exact:true}).click();await open(page);await expect(goal).toHaveValue('private account A task A');expect(writes).toEqual([]);expect(errors).toEqual([]);
});
test('matching code restores caret after reload and failed storage stays visibly unsaved',async({page})=>{
 const {writes,errors}=await prepare(page);await open(page);const code=page.getByRole('textbox',{name:'本次执行的 Python 代码',exact:true});const value=Array.from({length:60},(_,n)=>`# original line ${n}`).join('\n');await code.fill(value);await code.focus();await code.evaluate(e=>{const input=e as HTMLTextAreaElement;input.setSelectionRange(17,29,'forward');input.scrollTop=100;input.dispatchEvent(new Event('select',{bubbles:true}));});await page.reload();await expect(code).toHaveValue(value);await expect(code).toBeFocused();await expect.poll(()=>code.evaluate(e=>[(e as HTMLTextAreaElement).selectionStart,(e as HTMLTextAreaElement).selectionEnd])).toEqual([17,29]);
 await page.evaluate(()=>{Storage.prototype.setItem=()=>{throw new DOMException('fixture quota','QuotaExceededError');};});await code.fill('unsaved replacement stays in RAM');await expect(code).toHaveValue('unsaved replacement stays in RAM');await expect(page.locator('.python-execution').getByRole('alert').first()).toContainText('尚未保存');expect(writes).toEqual([]);expect(errors).toEqual([]);
});
for(const width of [1280,390,320])test(`recovered execution forms remain readable at ${width}px`,async({page})=>{
 const {writes,errors}=await prepare(page);await page.setViewportSize({width,height:840});await open(page);await page.getByRole('textbox',{name:'协作目标',exact:true}).fill('长目标：'+ '保留原代码与上下文。'.repeat(15));await page.getByRole('textbox',{name:'公开网页地址',exact:true}).fill('https://example.com/'+ 'long-path/'.repeat(10));await page.reload();
 await expect(page.getByRole('textbox',{name:'协作目标',exact:true})).toHaveValue('长目标：'+ '保留原代码与上下文。'.repeat(15));
 const bounds=await page.evaluate(()=>({scroll:document.documentElement.scrollWidth,width:innerWidth,overflow:[...document.querySelectorAll('textarea,input,select,button')].filter(e=>e.getClientRects().length).filter(e=>e.getBoundingClientRect().right>innerWidth+1||e.getBoundingClientRect().left<0).map(e=>e.outerHTML.slice(0,80))}));expect(bounds.scroll).toBeLessThanOrEqual(width);expect(bounds.overflow).toEqual([]);await page.getByRole('textbox',{name:'协作目标',exact:true}).scrollIntoViewIfNeeded();await mkdir('.local/execution-form-drafts',{recursive:true});await page.screenshot({path:`.local/execution-form-drafts/recovered-${width}.png`});expect(writes).toEqual([]);expect(errors).toEqual([]);
});

for (const outcome of ['failed', 'late-success'] as const) test(`a ${outcome} refresh of an old web Run cannot replace the newly opened result`, async ({page}) => {
 const {writes,errors}=await prepare(page);
 const snapshot=await page.evaluate(()=>(window as any).executionDraftFixture);
 const scope={projectId:snapshot.project.id,branchId:snapshot.project.branchId};
 const runs=['a','b'].map((letter,index)=>({id:`e0000000-0000-4000-8000-00000000002${index}`,state:'succeeded',planRevision:1,createdAt:'2026-10-26T00:00:00Z',scope,webRead:{operationId:`e0000000-0000-4000-8000-00000000003${index}`,urls:[`https://example.com/${letter}`],profileDigest:'a'.repeat(64)}}));
 const details=(index:number,state='succeeded')=>({runId:runs[index].id,operationId:runs[index].webRead.operationId,state,terminationProven:true,dispatchCount:1,trust:'untrusted-public-web',urls:runs[index].webRead.urls,pages:[{url:runs[index].webRead.urls[0],title:index===0?'旧任务页面':'新任务页面',text:index===0?'原任务A正文':'新任务B正文必须保留'}],resources:[]});
 await page.route('**/api/v1/runtime/runs?*',route=>route.fulfill({json:{runs}}));
 let delayOld=false,release!:()=>void,started!:()=>void;
 const delayed=new Promise<void>(resolve=>{release=resolve;}),ready=new Promise<void>(resolve=>{started=resolve;});
 await page.route('**/api/v1/runtime/runs/*/web-read',async route=>{
  const index=route.request().url().includes(runs[0].id)?0:1;
  if(index===(outcome==='failed'?0:1)&&delayOld){delayOld=false;started();await delayed;if(outcome==='failed')return route.fulfill({status:400,json:{code:'READ_FAILED',message:'旧任务读取失败'}});return route.fulfill({json:{webRead:{...details(1,'running'),pages:[{url:runs[1].webRead.urls[0],title:'已过期页面',text:'旧读取不能覆盖新结果'}]}}});}
  return route.fulfill({json:{webRead:details(index)}});
 });
 const web=page.locator('details.ew-section').first();await web.locator(':scope > summary').click();
 await web.getByRole('button',{name:'读取原任务',exact:true}).click();
 const original=(index:number)=>web.locator('.ew-history > article').nth(index).getByRole('button',{name:'读取原结果',exact:true});
 const first=outcome==='failed'?0:1;
 await expect(original(first)).toBeEnabled();await original(first).click();await expect(web.locator('.ew-result')).toContainText(first===0?'原任务A正文':'新任务B正文必须保留');
 delayOld=true;await page.evaluate(()=>window.dispatchEvent(new Event('focus')));await ready;
 await original(1).click();await expect(web.locator('.ew-result')).toContainText('新任务B正文必须保留');
 const response=page.waitForResponse(value=>value.url().includes(`${runs[first].id}/web-read`));release();await (await response).finished();await page.evaluate(()=>new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
 await expect(web.getByRole('alert')).toHaveCount(0);
 await expect(web.locator('.ew-result')).toContainText('新任务B正文必须保留');
 await expect(web.locator('.ew-result')).not.toContainText('原任务A正文');expect(writes).toEqual([]);expect(errors).toEqual([]);
});

for (const state of ['revoked', 'running'] as const) test(`an old workspace ${state} observation cannot hide or deny another Python Run`, async ({page}) => {
 const {writes,errors}=await prepare(page,'/?workbench-only');
 const snapshot=await page.evaluate(()=>(window as any).executionDraftFixture),scope={projectId:snapshot.project.id,branchId:snapshot.project.branchId};
 const source={assetId:snapshot.assets[0].id,name:'fixture.png',mediaType:'image/png',sha256:'a'.repeat(64),size:10,generation:1,useRevision:1};
 const sha=(text:string)=>createHash('sha256').update(text).digest('hex');
 const runs=[0,1].map(index=>({id:`e0000000-0000-4000-8000-00000000004${index}`,state:'succeeded',planRevision:1,createdAt:`2026-10-26T00:00:0${index}Z`,scope,sandboxInspection:{schemaVersion:1,purpose:'python-offline',assetIds:[source.assetId],sources:[source],operationId:`e0000000-0000-4000-8000-00000000005${index}`,python:{profile:'python-offline-v1',profileDigest:'b'.repeat(64),codeSHA256:'c'.repeat(64),outputs:[{slot:'result-text',mediaType:'text/plain'}]}}}));
 const text=(index:number)=>index===0?'Python原结果A':'Python新结果B必须保留';
 const resource=(index:number,slot:string,mediaType:string,body:string)=>({slot,mediaType,size:Buffer.byteLength(body),sha256:sha(body),url:`/api/v1/runtime/runs/${runs[index].id}/sandbox/resources/${slot}`});
 const output=(index:number)=>resource(index,'result-text','text/plain',text(index));
 const report=(index:number)=>JSON.stringify({schemaVersion:1,profile:'python-offline-v1',codeSHA256:'c'.repeat(64),inputs:[{assetId:source.assetId,sha256:source.sha256,mediaType:source.mediaType,bytes:source.size}],exitCode:0,stdout:'',stderr:'',stdoutDroppedBytes:0,stderrDroppedBytes:0,outputs:[{slot:'result-text',mediaType:'text/plain',bytes:output(index).size,sha256:output(index).sha256}]});
 const detail=(index:number,old=false)=>{const resources=old?[]:[resource(index,'report','application/json',report(index)),output(index)];return{inspection:{runId:runs[index].id,operationId:runs[index].sandboxInspection.operationId,purpose:'python-offline',state:old?(state==='revoked'?'failed':'running'):'succeeded',sources:old&&state==='revoked'?[]:[source],resources,...(old&&state==='revoked'?{errorCode:'SANDBOX_SOURCE_REVOKED'}:{})},resources};};
 await page.route('**/api/v1/runtime/runs?*',route=>route.fulfill({json:{runs}}));
 await page.route('**/api/v1/runtime/runs/*/sandbox/resources/*',route=>{const index=route.request().url().includes(runs[0].id)?0:1,isReport=route.request().url().endsWith('/report');return route.fulfill({contentType:isReport?'application/json':'text/plain',body:isReport?report(index):text(index)});});
 let delayOld=false,currentState=false,release!:()=>void,started!:()=>void;const delayed=new Promise<void>(resolve=>{release=resolve;}),ready=new Promise<void>(resolve=>{started=resolve;});
 await page.route('**/api/v1/runtime/runs/*/sandbox',async route=>{const index=route.request().url().includes(runs[0].id)?0:1;if(index===0&&delayOld){delayOld=false;started();await delayed;return route.fulfill({json:detail(0,true)});}return route.fulfill({json:detail(index,index===1&&currentState)});});
 const workspace=page.locator('details.ew-section').nth(1);await workspace.locator(':scope > summary').click();
 await workspace.getByRole('combobox',{name:'当前文件工作区',exact:true}).selectOption(workspaceId);
 await workspace.getByRole('button',{name:'读取原记录',exact:true}).click();
 await workspace.getByText('当前项目的原 Python 任务与结果',{exact:true}).click();
 const original=(index:number)=>workspace.locator('.ew-run-line').filter({has:page.locator('code',{hasText:runs[index].id})}).getByRole('button',{name:'核验并读取原结果',exact:true});
 await original(0).click();await expect(workspace.locator('.pe-result')).toContainText(text(0));
 delayOld=true;await page.evaluate(()=>window.dispatchEvent(new Event('focus')));await ready;
 await original(1).click();await expect(workspace.locator('.pe-result')).toContainText(text(1));
 const response=page.waitForResponse(value=>value.url().includes(`${runs[0].id}/sandbox`));release();await (await response).finished();await page.evaluate(()=>new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
 await expect(workspace.locator('.pe-result')).toContainText(text(1));
 await original(1).click();await expect(workspace.locator('.pe-result')).toContainText(text(1));
 await expect(workspace.getByRole('alert')).toHaveCount(0);
 // A current observation must still hide unreadable data. Only withdrawal is
 // permanent; a temporary running state permits a later explicit GET.
 currentState=true;const currentResponse=page.waitForResponse(value=>value.url().includes(`${runs[1].id}/sandbox`));
 await page.evaluate(()=>window.dispatchEvent(new Event('focus')));await (await currentResponse).finished();
 await expect(workspace.locator('.pe-result')).toHaveCount(0);currentState=false;
 await original(1).click();
 if(state==='revoked'){await expect(workspace.getByRole('alert')).toContainText('原来源已撤回');await expect(workspace.locator('.pe-result')).toHaveCount(0);}
 else{await expect(workspace.locator('.pe-result')).toContainText(text(1));await expect(workspace.getByRole('alert')).toHaveCount(0);}
 expect(writes).toEqual([]);expect(errors).toEqual([]);
});

test('a failed explicit web read finishing after task unmount cannot contaminate a new successful read',async({page})=>{
 const {writes,errors}=await prepare(page,'/?workbench-only');
 const snapshot=await page.evaluate(()=>(window as any).executionDraftFixture),scope={projectId:snapshot.project.id,branchId:snapshot.project.branchId};
 const run={id:'e0000000-0000-4000-8000-000000000060',state:'succeeded',planRevision:1,createdAt:'2026-10-26T00:00:00Z',scope,webRead:{operationId:'e0000000-0000-4000-8000-000000000061',urls:['https://example.com/original'],profileDigest:'a'.repeat(64)}};
 await page.route('**/api/v1/runtime/runs?*',route=>route.fulfill({json:{runs:[run]}}));
 let first=true,release!:()=>void,started!:()=>void;const delayed=new Promise<void>(resolve=>{release=resolve;}),ready=new Promise<void>(resolve=>{started=resolve;});
 await page.route('**/api/v1/runtime/runs/*/web-read',async route=>{
  if(first){first=false;started();await delayed;return route.fulfill({status:400,json:{code:'OLD_EXPLICIT_FAILED',message:'旧任务实例的读取错误'}});}
  return route.fulfill({json:{webRead:{runId:run.id,operationId:run.webRead.operationId,state:'succeeded',terminationProven:true,dispatchCount:1,trust:'untrusted-public-web',urls:run.webRead.urls,pages:[{url:run.webRead.urls[0],title:'新实例原任务',text:'新实例已成功读取，旧错误不可写入'}],resources:[]}}});
 });
 const web=page.locator('details.ew-section').first(),read=web.getByRole('button',{name:'读取原结果',exact:true});
 await web.locator(':scope > summary').click();await web.getByRole('button',{name:'读取原任务',exact:true}).click();await read.click();await ready;
 await page.getByRole('button',{name:'收起任务',exact:true}).click();await page.getByRole('button',{name:'重新打开任务',exact:true}).click();
 await expect(read).toBeVisible();await read.click();await expect(web.locator('.ew-result')).toContainText('新实例已成功读取，旧错误不可写入');
 const response=page.waitForResponse(value=>value.url().includes(`${run.id}/web-read`)&&value.status()===400);release();await (await response).finished();await page.evaluate(()=>new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
 await expect(web.locator('.ew-result')).toContainText('新实例已成功读取，旧错误不可写入');await expect(web.getByRole('alert')).toHaveCount(0);expect(writes).toEqual([]);expect(errors).toEqual([]);
});
