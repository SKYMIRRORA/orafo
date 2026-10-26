import {writeFile} from 'node:fs/promises';
import {expect,test,type Locator} from '@playwright/test';
import type {TeamSnapshot} from '../web/lib/orafo/project-collaboration';
import {evidence,ids,prepare,recordLedger} from './help-test-fixtures';

// Ordinary App shell only: no real API, command, model, or project-team mutation.
// The provided rows match parseTeamSnapshot/readProjectTeamExecutions. Limits
// and sharingBoundary match the real team handlers (200 items / 50 plans).
const original=Array.from({length:8},(_,n)=>`第${n+1}行：项目协作打开和关闭后，保留这份未发送的助手要求🎬。`).join('\n');
async function editingState(field:Locator){return field.evaluate(element=>{const n=element as HTMLTextAreaElement;return{value:n.value,start:n.selectionStart,end:n.selectionEnd,direction:n.selectionDirection,scroll:n.scrollTop};});}
test.afterEach(recordLedger);

for(const width of[1280,390,320])test(`ordinary project collaboration shell preserves the assistant draft at ${width}`,async({page},info)=>{
 await page.setViewportSize({width,height:840});
 // Start outside the editor so these exact routes are installed before its
 // collaboration surface can mount; all other APIs keep the shared deny-list.
 const f=await prepare(page,{project:true,savedDraft:original,startPath:'/#home'}),teamReads:string[]=[];
 const team:TeamSnapshot={projectId:ids.project,branchId:ids.branch,items:[],members:[{id:f.session.user.id,name:f.session.user.name,role:f.session.role}],coverage:{limit:200,returned:0,truncated:false},sharingBoundary:'当前工作室有效成员可见；分工不授予额外权限，私人会话与原作者限定执行详情不共享。'};
 await page.route(`**/api/v1/projects/${ids.project}/team**`,async route=>{
  const request=route.request(),url=new URL(request.url()),path=url.pathname;
  if(request.method()!=='GET'){f.ledger.writes.push(`${request.method()} ${path}`);return route.abort('blockedbyclient');}
  if(url.searchParams.get('branchId')!==ids.branch||[...url.searchParams.keys()].some(key=>key!=='branchId')||url.searchParams.getAll('branchId').length!==1){f.ledger.unhandled.push(path+url.search);return route.abort('blockedbyclient');}
  if(path!==`/api/v1/projects/${ids.project}/team`&&path!==`/api/v1/projects/${ids.project}/team/executions`){f.ledger.unhandled.push(path+url.search);return route.abort('blockedbyclient');}
  teamReads.push(path+url.search);f.ledger.reads.push(path+url.search);
  return route.fulfill({json:path.endsWith('/executions')?{plans:[],coverage:{limit:50,returned:0,truncated:false}}:team});
 });
 await page.goto(`/#editor/${ids.project}`,{waitUntil:'networkidle'});
 const assistant=page.getByRole('textbox',{name:'给创作助手的要求',exact:true});
 await expect(assistant).toBeVisible();await expect(assistant).toHaveValue(original);
 await assistant.focus();await assistant.evaluate(element=>{const n=element as HTMLTextAreaElement;n.setSelectionRange(4,20,'forward');n.scrollTop=10;});
 const handle=await assistant.elementHandle(),before=await editingState(assistant),trigger=page.getByRole('button',{name:'项目协作',exact:true}),dialog=page.getByRole('dialog',{name:'项目协作',exact:true});
 await expect(trigger).toBeInViewport();await trigger.click();await expect(dialog).toBeVisible();
 await expect(dialog.getByRole('heading',{name:'暂时没有需要我处理的工作',exact:true})).toBeVisible();
 await expect.poll(()=>teamReads.some(path=>path.startsWith(`/api/v1/projects/${ids.project}/team/executions?`))).toBe(true);
 await expect.poll(()=>dialog.evaluate(element=>element.contains(document.activeElement))).toBe(true);
 await page.keyboard.press('Tab');await expect.poll(()=>dialog.evaluate(element=>element.contains(document.activeElement))).toBe(true);
 const bounds=await dialog.boundingBox();expect(bounds).not.toBeNull();expect(bounds!.x).toBeGreaterThanOrEqual(0);expect(bounds!.y).toBeGreaterThanOrEqual(0);expect(bounds!.x+bounds!.width).toBeLessThanOrEqual(width+1);expect(bounds!.y+bounds!.height).toBeLessThanOrEqual(841);
 expect(await dialog.evaluate(element=>element.scrollWidth<=element.clientWidth+1)).toBe(true);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);
 await expect(dialog.getByRole('alert')).toHaveCount(0);await page.screenshot({path:info.outputPath(`project-team-shell-${width}.png`)});
 await dialog.getByRole('button',{name:'Close',exact:true}).click();await expect(dialog).toBeHidden();
 expect(await handle!.evaluate(element=>element.isConnected)).toBe(true);expect(await editingState(assistant)).toEqual(before);
 // Original input remains keyboard-focusable; this does not claim automatic
 // restoration to a DialogTrigger, because the shell uses a controlled dialog.
 await assistant.focus();await expect(assistant).toBeFocused();expect(await editingState(assistant)).toEqual(before);
 await trigger.click();await expect(dialog).toBeVisible();await page.keyboard.press('Escape');await expect(dialog).toBeHidden();
 await expect(assistant).toHaveValue(original);expect(await handle!.evaluate(element=>element.isConnected)).toBe(true);
 expect(f.ledger.writes).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);expect(f.ledger.popups).toBe(0);expect(f.ledger.externalNavigation).toEqual([]);
 await writeFile(`${evidence}/project-team-shell-${width}.json`,JSON.stringify({width,teamReads,bounds,unchanged:before,after:await editingState(assistant),ledger:f.ledger},null,2));
});
