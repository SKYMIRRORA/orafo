import {createHash} from 'node:crypto';
import {writeFile} from 'node:fs/promises';
import {expect,test,type Page,type Route} from '@playwright/test';
import {evidence,ids,prepare,recordLedger} from './help-test-fixtures';
import {failOperationSlots,readOperationSlots} from './browser-operation-slots-fixture';
const A='d0e18000-0000-4000-8000-000000000001',B='d0e18000-0000-4000-8000-000000000002';
const original='尚未发送的原要求，保留人物细节🎬\n本次归档不会提交这份草稿。';
const base={workspaceId:'be5a394e-780c-4c2a-b8c1-c96ddf2b9459',projectId:ids.project,branchId:ids.branch,targetObjectId:ids.story,targetTitle:'故事',targetKind:'script',headOrder:'0',sourceAvailable:true,readOnly:false,coverage:'complete',createdAt:'2026-10-25T00:00:00Z',updatedAt:'2026-10-25T00:00:00Z',archived:false,metadataRevision:'1'};
type Row=typeof base&{id:string;title:string};
function server(){
 const rows:Row[]=[{...base,id:A,title:'当前话题 A'},{...base,id:B,title:'另一个话题 B'}],operations=new Map<string,unknown>();
 const posts:{thread:string;input:Record<string,unknown>}[]=[],reads:string[]=[];let lost=false,hold=false,holdGET=false,failRead=0,failList=false,release=()=>{};
 const held=new Promise<void>(resolve=>{release=resolve;});
 async function handle(route:Route){
  const req=route.request(),url=new URL(req.url()),parts=url.pathname.split('/'),thread=parts[5];reads.push(`${req.method()} ${url.pathname}${url.search}`);
  if(req.method()==='POST'&&url.pathname.endsWith('/archive-operations')){
   const input=req.postDataJSON() as Record<string,unknown>;posts.push({thread,input});const row=rows.find(row=>row.id===thread)!;
   const state=row.metadataRevision===input.expectedMetadataRevision?'applied':'conflict';if(state==='applied'){row.archived=input.archived===true;row.readOnly=row.archived;row.metadataRevision=String(BigInt(row.metadataRevision)+BigInt(1));}
   const digest=createHash('sha256').update(JSON.stringify({threadId:thread,request:input})).digest('hex');
   const value={schemaVersion:1,workspaceId:row.workspaceId,actorId:'fa417fb5-0d37-482d-851f-991adbf98511',threadId:thread,request:input,requestDigest:digest,state,metadataRevision:row.metadataRevision,archived:row.archived,recordedAt:base.createdAt};operations.set(String(input.operationId),value);
   if(hold)await held;if(lost){lost=false;return route.abort('failed');}return route.fulfill(state==='conflict'?{status:409,json:{error:{code:'NODE_CONVERSATION_METADATA_CONFLICT',message:'original operation recorded'}}}:{json:value});
  }
  if(req.method()!=='GET')throw new Error(`Unexpected write ${req.method()} ${url.pathname}`);
  const actor=req.headers()['x-orafo-actor-id'];if(actor&&actor!=='fa417fb5-0d37-482d-851f-991adbf98511')return route.fulfill(url.pathname==='/api/v1/runtime/node-conversations'?{json:{q:'',archived:false,conversations:[],nextCursor:null}}:{status:404,json:{code:'not_found',message:'private original not in this account'}});
  if(url.pathname.includes('/archive-operations/')){if(holdGET)await held;if(failRead)return route.fulfill({status:failRead,json:{code:'RUNTIME_UNAVAILABLE',message:'original metadata unavailable'}});const out=operations.get(parts.at(-1)!);return route.fulfill(out?{json:out}:{status:404,json:{code:'not_found',message:'not proof of absence'}});}
  if(url.pathname==='/api/v1/runtime/node-conversations'){
   if(failList)return route.fulfill({status:503,json:{code:'RUNTIME_UNAVAILABLE',message:'list unavailable'}});const archived=url.searchParams.get('archived')==='true',q=url.searchParams.get('q')??'';return route.fulfill({json:{q,archived,conversations:rows.filter(row=>row.archived===archived&&(!q||row.title.includes(q))),nextCursor:null}});
  }
  const row=rows.find(row=>row.id===thread);if(row)return route.fulfill({json:{conversation:row,turns:[],olderCursor:null}});return route.fallback();
 }
 return{rows,operations,posts,reads,handle,release,setLost:()=>{lost=true;},setHold:()=>{hold=true;},setHoldGET:()=>{holdGET=true;},setRead:(status:number)=>{failRead=status;},setListFail:(value:boolean)=>{failList=value;}};
}
async function setup(page:Page,s=server()){
 const f=await prepare(page,{project:true,savedDraft:original,startPath:'/#home'});
 // The ordinary fixture's original actor is read from its known static session,
 // never from a user's browser. Store only this test's scope in receipts.
 await page.route('**/api/v1/runtime/node-conversations**',s.handle);
 await page.goto(`/#editor/${ids.project}`);await openStory(page);const dialog=page.locator('.script-editor-dialog:visible'),input=dialog.getByRole('textbox',{name:'剧本创作指令',exact:true});
 await expect(input).toHaveValue(original);await expect(dialog.getByRole('button',{name:'归档话题',exact:true})).toBeVisible();return{...f,s,dialog,input};
}
async function openStory(page:Page){await page.waitForLoadState('networkidle');if(!await page.locator('.script-editor-dialog:visible').isVisible())await page.getByRole('button',{name:'故事',exact:true}).click();await expect(page.locator('.script-editor-dialog:visible')).toBeVisible();}
async function history(page:Page,dialog:ReturnType<Page['locator']>){await dialog.getByRole('button',{name:'对话记录',exact:true}).click();return page.getByRole('dialog',{name:'对话记录',exact:true});}
async function settled(page:Page){await page.evaluate(()=>new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));}
async function editor(input:ReturnType<Page['locator']>){return input.evaluate(e=>{const n=e as HTMLTextAreaElement;return{value:n.value,start:n.selectionStart,end:n.selectionEnd,scroll:n.scrollTop};});}
function clean(f:Awaited<ReturnType<typeof setup>>){expect(f.ledger.writes).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);}
test.afterEach(recordLedger);
for(const width of[1280,390,320])test(`ordinary archive/open/restore preserves current unsent input at ${width}`,async({page},info)=>{
 await page.setViewportSize({width,height:840});const f=await setup(page);await f.input.focus();await f.input.evaluate(e=>{const n=e as HTMLTextAreaElement;n.setSelectionRange(2,9);n.scrollTop=12;});const before=await editor(f.input);
 await f.dialog.getByRole('button',{name:'归档话题',exact:true}).click();await expect(f.dialog.getByRole('button',{name:'恢复话题',exact:true})).toBeVisible();expect(await editor(f.input)).toEqual(before);expect(f.s.posts).toHaveLength(1);
 const pop=await history(page,f.dialog);await expect(pop.getByRole('button',{name:/当前话题 A/})).toHaveCount(0);await pop.getByRole('tab',{name:'已归档',exact:true}).click();await expect(pop.getByRole('button',{name:/当前话题 A/})).toBeVisible();const box=await pop.boundingBox();expect(box!.x).toBeGreaterThanOrEqual(0);expect(box!.x+box!.width).toBeLessThanOrEqual(width);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);await page.screenshot({path:info.outputPath(`archive-list-${width}.png`)});const count=f.s.posts.length;await pop.getByRole('button',{name:/当前话题 A/}).click();await expect(pop).toBeHidden();expect(f.s.posts).toHaveLength(count);await expect(f.input).toHaveValue(original);
 await f.dialog.getByRole('button',{name:'恢复话题',exact:true}).click();await expect(f.dialog.getByRole('button',{name:'归档话题',exact:true})).toBeVisible();expect(f.s.posts).toHaveLength(2);await expect(f.input).toHaveValue(original);clean(f);await page.screenshot({path:info.outputPath(`archive-${width}.png`)});await writeFile(`${evidence}/archive-${width}.json`,JSON.stringify({posts:f.s.posts,reads:f.s.reads,editor:await editor(f.input),ledger:f.ledger},null,2));
});
test('archiving another list row leaves the selected current topic and original input intact',async({page})=>{
 const f=await setup(page),pop=await history(page,f.dialog);await pop.getByRole('button',{name:`归档话题 ${B}`,exact:true}).click();await expect(pop.getByRole('button',{name:/另一个话题 B/})).toHaveCount(0);expect(f.s.posts[0].thread).toBe(B);await f.input.click();await expect(f.dialog.getByRole('button',{name:'归档话题',exact:true})).toBeVisible();await expect(f.input).toHaveValue(original);expect(f.s.reads.filter(p=>p===`GET /api/v1/runtime/node-conversations/${B}`)).toEqual([]);clean(f);
});
test('lost ACK survives a full refresh and recovery queries only the exact original operation',async({page})=>{
 const f=await setup(page);f.s.setLost();await f.dialog.getByRole('button',{name:'归档话题',exact:true}).click();await expect(f.dialog.getByRole('button',{name:'查询原收纳操作',exact:true})).toBeVisible();const originalOp=String(f.s.posts[0].input.operationId);await page.reload();await openStory(page);const dialog=page.locator('.script-editor-dialog:visible');await expect(dialog.getByRole('button',{name:'查询原收纳操作',exact:true})).toBeVisible();await dialog.getByRole('button',{name:'查询原收纳操作',exact:true}).click();await expect(dialog.getByRole('button',{name:'查询原收纳操作',exact:true})).toHaveCount(0);expect(f.s.posts).toHaveLength(1);expect(f.s.reads).toContain(`GET /api/v1/runtime/node-conversations/${A}/archive-operations/${originalOp}`);await expect(dialog.getByRole('textbox',{name:'剧本创作指令',exact:true})).toHaveValue(original);expect(await readOperationSlots(page,'orafo:node-archive:')).toEqual({});clean(f);
});
for(const status of[404,503])test(`original GET${status} preserves pending and sends no replacement`,async({page})=>{
 const f=await setup(page);f.s.setLost();await f.dialog.getByRole('button',{name:'归档话题',exact:true}).click();const button=f.dialog.getByRole('button',{name:'查询原收纳操作',exact:true});await expect(button).toBeVisible();const before=await readOperationSlots(page,'orafo:node-archive:');f.s.setRead(status);await button.click();await expect(button).toBeEnabled();expect(await readOperationSlots(page,'orafo:node-archive:')).toEqual(before);expect(f.s.posts).toHaveLength(1);await expect(f.input).toHaveValue(original);clean(f);
});
for(const mode of['missing','abort','quota'] as const)test(`IDB ${mode} refuses a new archive before any POST`,async({page})=>{
 const f=await setup(page);await failOperationSlots(page,mode);await f.dialog.getByRole('button',{name:'归档话题',exact:true}).click();await expect(f.dialog.getByRole('alert').filter({hasText:'没有发送'})).toBeVisible();expect(f.s.posts).toEqual([]);await expect(f.input).toHaveValue(original);clean(f);
});
test('a failed archive filter retains the original active membership without claiming an empty archive',async({page})=>{
 const f=await setup(page),pop=await history(page,f.dialog);f.s.setListFail(true);await pop.getByRole('tab',{name:'已归档',exact:true}).click();await expect(pop.getByText('本次筛选尚待读取，下方保留上次活跃列表。')).toBeVisible();await expect(pop.getByRole('button',{name:/当前话题 A/})).toBeVisible();await expect(pop.getByRole('button',{name:`归档话题 ${A}`,exact:true})).toBeDisabled();expect(f.s.posts).toEqual([]);clean(f);
});
test('closing the current editor while the actual response waits preserves the original operation for explicit GET',async({page})=>{
 const f=await setup(page);f.s.setHold();await f.dialog.getByRole('button',{name:'归档话题',exact:true}).click();await expect.poll(()=>f.s.posts.length).toBe(1);const raw=await readOperationSlots(page,'orafo:node-archive:');await page.keyboard.press('Escape');await expect(f.dialog).toBeHidden();const done=page.waitForResponse(r=>r.request().method()==='POST'&&r.url().endsWith('/archive-operations'));f.s.release();await(await done).finished();await settled(page);expect(await readOperationSlots(page,'orafo:node-archive:')).toEqual(raw);await page.getByRole('button',{name:'故事',exact:true}).click();await expect(f.dialog.getByRole('button',{name:'查询原收纳操作',exact:true})).toBeVisible();await f.dialog.getByRole('button',{name:'查询原收纳操作',exact:true}).click();await expect(f.dialog.getByRole('button',{name:'查询原收纳操作',exact:true})).toHaveCount(0);expect(f.s.posts).toHaveLength(1);clean(f);
});
test('two real browser pages with deliberately stale LS views still commit one original operation in IDB',async({page,context})=>{
 const s=server();s.setHold();const f=await setup(page,s),other=await context.newPage(),g=await setup(other,s);
 for(const p of[page,other])await p.evaluate(()=>{const original=Storage.prototype.getItem;Storage.prototype.getItem=function(key){return key.startsWith('orafo:node-archive:')?null:original.call(this,key);};});
 await Promise.all([f.dialog.getByRole('button',{name:'归档话题',exact:true}).click(),g.dialog.getByRole('button',{name:'归档话题',exact:true}).click()]);await expect.poll(()=>s.posts.length).toBe(1);await expect.poll(async()=>Object.keys(await readOperationSlots(page,'orafo:node-archive:')).length).toBe(1);
 s.release();await expect.poll(async()=>Object.keys(await readOperationSlots(page,'orafo:node-archive:')).length).toBe(0);await Promise.all([page.waitForLoadState('networkidle'),other.waitForLoadState('networkidle')]);await settled(page);expect(s.posts).toHaveLength(1);clean(f);clean(g);await other.close();
});
test('old applied archive recovery observes the current restored head instead of reapplying its historical state',async({page})=>{
 const f=await setup(page);f.s.setLost();await f.dialog.getByRole('button',{name:'归档话题',exact:true}).click();await expect(f.dialog.getByRole('button',{name:'查询原收纳操作',exact:true})).toBeVisible();f.s.rows[0].archived=false;f.s.rows[0].readOnly=false;f.s.rows[0].metadataRevision='3';await f.dialog.getByRole('button',{name:'查询原收纳操作',exact:true}).click();await expect(f.dialog.getByRole('button',{name:'查询原收纳操作',exact:true})).toHaveCount(0);await expect(f.dialog.getByRole('button',{name:'归档话题',exact:true})).toBeVisible();expect(f.s.posts).toHaveLength(1);expect(f.s.rows[0].metadataRevision).toBe('3');await expect(f.input).toHaveValue(original);clean(f);
});
for(const phase of['POST','GET'])test(`${phase} late account A response cannot clear its original ID or become account B state`,async({page})=>{
 const f=await setup(page);if(phase==='POST')f.s.setHold();else f.s.setLost();await f.dialog.getByRole('button',{name:'归档话题',exact:true}).click();await expect.poll(()=>f.s.posts.length).toBe(1);
 if(phase==='GET'){await expect(f.dialog.getByRole('button',{name:'查询原收纳操作',exact:true})).toBeVisible();f.s.setHoldGET();await f.dialog.getByRole('button',{name:'查询原收纳操作',exact:true}).click();await expect.poll(()=>f.s.reads.some(read=>read.includes('/archive-operations/'))).toBe(true);}
 const pending=await readOperationSlots(page,'orafo:node-archive:'),b={...f.session,user:{...f.session.user,id:'c1111111-1111-4111-8111-111111111111',name:'私有账号B'}};f.setSession(b);await page.evaluate(()=>window.dispatchEvent(new StorageEvent('storage',{key:'orafo:session-change:v1',newValue:JSON.stringify({version:1,source:'archive-fixture-B',nonce:crypto.randomUUID()})})));
 await expect(page.getByRole('button',{name:'设置',exact:true})).toBeVisible();const response=page.waitForResponse(r=>r.request().method()===phase&&r.url().includes('/archive-operations'));f.s.release();await(await response).finished();await settled(page);expect(await readOperationSlots(page,'orafo:node-archive:')).toEqual(pending);expect(f.s.posts).toHaveLength(1);expect(await page.getByText('原归档操作已确认，消息与原任务仍保留，运行中的任务继续。',{exact:true}).count()).toBe(0);expect(f.ledger.pageErrors).toEqual([]);expect(f.ledger.unhandled).toEqual([]);
});
test('closing while the native short gate waits prevents a delayed POST',async({page,context})=>{
 const f=await setup(page),locker=await context.newPage();await locker.route('**/*',route=>route.fulfill({contentType:'text/html',body:'<!doctype html><title>fixture lock owner</title>'}));await locker.goto('/');const key=`orafo:node-archive:v1:df417fb5-0d37-482d-851f-991adbf98511:1:${base.workspaceId}:fa417fb5-0d37-482d-851f-991adbf98511:${ids.project}:${ids.branch}`;
 await locker.evaluate(async key=>{let enter!:()=>void;const entered=new Promise<void>(r=>{enter=r;});(window as unknown as {archiveLock:Promise<unknown>;releaseArchive?:()=>void}).archiveLock=navigator.locks.request(key,async()=>{enter();await new Promise<void>(resolve=>{(window as unknown as {releaseArchive:()=>void}).releaseArchive=resolve;});});await entered;},key);
 await f.dialog.getByRole('button',{name:'归档话题',exact:true}).click();await expect.poll(()=>page.evaluate(async key=>(await navigator.locks.query()).pending?.some(lock=>lock.name===key),key)).toBe(true);await page.keyboard.press('Escape');await expect(f.dialog).toBeHidden();await locker.evaluate(async()=>{const w=window as unknown as {releaseArchive:()=>void;archiveLock:Promise<unknown>};w.releaseArchive();await w.archiveLock;});await expect.poll(()=>page.evaluate(async key=>(await navigator.locks.query()).pending?.some(lock=>lock.name===key),key)).toBe(false);await settled(page);expect(f.s.posts).toEqual([]);expect(await readOperationSlots(page,'orafo:node-archive:')).toEqual({});clean(f);await locker.close();
});
for(const reopen of[false,true])test(`hidden workflow owner cannot clear a late archive receipt${reopen?' after reopening':''}`,async({page})=>{
 const f=await setup(page);await page.keyboard.press('Escape');await expect(f.dialog).toBeHidden();await page.getByRole('tab',{name:'工作流',exact:true}).click();const opener=page.getByRole('button',{name:'打开创作对话',exact:true});if(await opener.isVisible())await opener.click();const host=page.locator('.workspace-assistant:visible');await host.getByRole('button',{name:'对话记录',exact:true}).click();await page.getByRole('button',{name:/当前话题 A/}).click();await expect(host.getByRole('button',{name:'归档话题',exact:true})).toBeVisible();f.s.setHold();await host.getByRole('button',{name:'归档话题',exact:true}).click();await expect.poll(()=>f.s.posts.length).toBe(1);const original=await readOperationSlots(page,'orafo:node-archive:');await host.getByRole('button',{name:'收起对话浮窗',exact:true}).click();await expect(host).toBeHidden();if(reopen)await opener.click();const done=page.waitForResponse(r=>r.request().method()==='POST'&&r.url().endsWith('/archive-operations'));f.s.release();await(await done).finished();await settled(page);expect(await readOperationSlots(page,'orafo:node-archive:')).toEqual(original);expect(f.s.posts).toHaveLength(1);if(!reopen)await opener.click();await expect(page.locator('.workspace-assistant:visible').getByRole('button',{name:'查询原收纳操作',exact:true})).toBeVisible();clean(f);
});
