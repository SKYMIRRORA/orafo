import { readFile, writeFile } from 'node:fs/promises';
import { expect,test,type Page } from '@playwright/test';
import { evidence,ids,prepare,recordLedger } from './help-test-fixtures';

const thread='d0e18000-0000-4000-8000-000000000001',target=ids.story;
const uuid=(n:number)=>`d0e19000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const original='尚未发送的原要求，不进入消息导出。🎬\n继续保留原光标位置和人物细节。';
const head={id:thread,workspaceId:'be5a394e-780c-4c2a-b8c1-c96ddf2b9459',projectId:ids.project,branchId:ids.branch,targetObjectId:target,targetTitle:'故事',targetKind:'script',title:'可导出的服务端消息',headOrder:'200',sourceAvailable:true,readOnly:false,coverage:'complete',createdAt:'2026-10-25T00:00:00Z',updatedAt:'2026-10-25T00:00:00Z'};
const turn=(n:number)=>({id:uuid(n),conversationId:thread,historyOrder:String(n),kind:'client_notice',instruction:`第${n}条用户原文🎬`,createdAt:head.createdAt,notice:{kind:'general_prerequisite',text:`第${n}条可见提示\n保留原换行`,issues:[]}});
test.afterEach(recordLedger);
async function setup(page:Page,options:{failOlder?:boolean;hold?:boolean}={}){
 // Only this suite's explicitly held export GET ignores cancellation, proving
 // late real response completion cannot revive a closed original host.
 if(options.hold)await page.addInitScript(()=>{const original=window.fetch;window.fetch=(input,init)=>{const url=new URL(typeof input==='string'?input:input instanceof URL?input.href:input.url,location.href);return original(input,url.pathname.startsWith('/api/v1/runtime/node-conversations/')&&url.searchParams.get('limit')==='100'?{...init,signal:undefined}:init);};});
 const prepared=await prepare(page,{project:true,savedDraft:original});let release:()=>void=()=>{};
 const held=new Promise<void>(resolve=>{release=resolve;});const reads:string[]=[];
 await page.route('**/api/v1/runtime/node-conversations**',async route=>{
  const request=route.request(),url=new URL(request.url());if(request.method()!=='GET')return route.fallback();
  reads.push(url.pathname+url.search);
  if(url.pathname==='/api/v1/runtime/node-conversations')return route.fulfill({json:{q:url.searchParams.get('q')??'',conversations:[head],nextCursor:null}});
  if(url.pathname===`/api/v1/runtime/node-conversations/${thread}`){
   const exporting=url.searchParams.has('limit'),older=url.searchParams.get('cursor')==='export-older';
   if(exporting&&options.hold)await held;
   if(older&&options.failOlder)return route.fulfill({status:503,json:{code:'UNAVAILABLE',message:'original older page unavailable'}});
   return route.fulfill({json:{conversation:{...head,headOrder:older?'201':'200'},turns:older?Array.from({length:75},(_,i)=>turn(i+1)):exporting?Array.from({length:60},(_,i)=>turn(i+76)):[turn(134),turn(135)],olderCursor:older?null:'export-older',snapshotExpiresAt:'2026-10-25T01:00:00Z'}});
  }
  return route.fallback();
 });
 await page.reload();await page.getByRole('button',{name:'故事',exact:true}).click();
 const dialog=page.locator('.script-editor-dialog:visible'),input=dialog.getByRole('textbox',{name:'剧本创作指令',exact:true});
 await expect(dialog.getByRole('button',{name:'导出消息 JSON',exact:true})).toBeVisible();await expect(input).toHaveValue(original);
 return{...prepared,dialog,input,reads,release};
}
async function editingState(input:import('@playwright/test').Locator){return input.evaluate(element=>{const n=element as HTMLTextAreaElement;return{value:n.value,start:n.selectionStart,end:n.selectionEnd,direction:n.selectionDirection,scroll:n.scrollTop};});}
for(const width of [1280,390,320])test(`ordinary saved conversation exports the complete bounded JSON without changing its draft at ${width}`,async({page},info)=>{
 await page.setViewportSize({width,height:840});const f=await setup(page);
 await f.input.focus();await f.input.evaluate(element=>{const n=element as HTMLTextAreaElement;n.setSelectionRange(3,17,'forward');n.scrollTop=15;});const before=await editingState(f.input);
 const downloading=page.waitForEvent('download');await f.dialog.getByRole('button',{name:'导出消息 JSON',exact:true}).click();const download=await downloading;
 expect(download.suggestedFilename()).toBe(`conversation-${thread}.json`);const path=await download.path();expect(path).toBeTruthy();const raw=await readFile(path!,'utf8'),value=JSON.parse(raw);
 expect(value.manifest.throughSeq).toBe('135');expect(value.manifest.observedHeadOrder).toBe('200');expect(value.manifest.turnCount).toBe(135);expect(value.manifest.messageCount).toBe(270);expect(value.turns[0].historyOrder).toBe('1');expect(value.turns.at(-1).historyOrder).toBe('135');expect(raw).not.toContain(original);expect(raw).not.toContain('csrfToken');
 expect(await editingState(f.input)).toEqual(before);expect(f.reads.filter(p=>p.includes('limit=100'))).toHaveLength(2);expect(f.ledger.writes).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
 await writeFile(`${evidence}/node-export-${width}.json`,JSON.stringify({width,download:download.suggestedFilename(),manifest:value.manifest,unchanged:before,reads:f.reads,ledger:f.ledger},null,2));await page.screenshot({path:info.outputPath(`node-export-${width}.png`)});
});
test('Markdown exports literal original text and its coverage manifest',async({page})=>{
 const f=await setup(page),downloading=page.waitForEvent('download');await f.dialog.getByRole('button',{name:'导出消息 Markdown',exact:true}).click();const download=await downloading,raw=await readFile((await download.path())!,'utf8');expect(download.suggestedFilename()).toBe(`conversation-${thread}.md`);expect(raw).toContain('第1条用户原文🎬');expect(raw).toContain('第135条可见提示');expect(raw).toContain('"throughSeq": "135"');expect(raw).not.toContain(original);expect(f.ledger.writes).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
test('an unavailable original older page produces no download and preserves the current editor',async({page})=>{
 const f=await setup(page,{failOlder:true});const downloads:string[]=[];page.on('download',d=>downloads.push(d.suggestedFilename()));const before=await editingState(f.input);
 await f.dialog.getByRole('button',{name:'导出消息 JSON',exact:true}).click();await expect(f.dialog.getByRole('alert').filter({hasText:'本次导出未完成'})).toBeVisible();expect(downloads).toEqual([]);expect(await editingState(f.input)).toEqual(before);expect(f.ledger.writes).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
test('closing the original editor while its export GET waits cannot start a late download',async({page})=>{
 const f=await setup(page,{hold:true});const downloads:string[]=[];page.on('download',d=>downloads.push(d.suggestedFilename()));await f.dialog.getByRole('button',{name:'导出消息 JSON',exact:true}).click();await expect.poll(()=>f.reads.some(p=>p.includes('limit=100'))).toBe(true);
 await page.keyboard.press('Escape');await expect(f.dialog).not.toBeVisible();const response=page.waitForResponse(r=>r.url().includes(`/runtime/node-conversations/${thread}?limit=100`));f.release();await(await response).finished();await page.evaluate(()=>new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));expect(downloads).toEqual([]);expect(f.reads.filter(p=>p.includes('limit=100'))).toHaveLength(1);await page.getByRole('button',{name:'故事',exact:true}).click();await expect(page.locator('.script-editor-dialog:visible').getByRole('textbox',{name:'剧本创作指令',exact:true})).toHaveValue(original);expect(f.ledger.writes).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
for(const reopen of[false,true])test(`workflow hidden host invalidates pending export${reopen?' even after reopening':''}`,async({page})=>{
 const f=await setup(page,{hold:true});await page.keyboard.press('Escape');await expect(f.dialog).toBeHidden();await page.getByRole('tab',{name:'工作流',exact:true}).click();const reopenButton=page.getByRole('button',{name:'打开创作对话',exact:true});if(await reopenButton.isVisible())await reopenButton.click();const host=page.locator('.workspace-assistant:visible');await host.getByRole('button',{name:'对话记录',exact:true}).click();await page.getByRole('button',{name:/可导出的服务端消息/}).click();await expect(host.getByRole('button',{name:'导出消息 JSON',exact:true})).toBeVisible();
 const downloads:string[]=[];page.on('download',d=>downloads.push(d.suggestedFilename()));await host.getByRole('button',{name:'导出消息 JSON',exact:true}).click();await expect.poll(()=>f.reads.filter(p=>p.includes('limit=100')).length).toBe(1);await host.getByRole('button',{name:'收起对话浮窗',exact:true}).click();await expect(host).toBeHidden();if(reopen)await reopenButton.click();
 const response=page.waitForResponse(r=>r.url().includes(`/runtime/node-conversations/${thread}?limit=100`));f.release();await(await response).finished();await page.evaluate(()=>new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));expect(f.reads.filter(p=>p.includes('limit=100'))).toHaveLength(1);expect(downloads).toEqual([]);expect(f.ledger.writes).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
