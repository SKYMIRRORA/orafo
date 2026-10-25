import { expect,test,type Page } from '@playwright/test';
import { mkdir } from 'node:fs/promises';
const workspaceId='e0000000-0000-4000-8000-000000000010';
async function prepare(page:Page){
 const writes:string[]=[],errors:string[]=[];page.on('pageerror',e=>errors.push(e.message));
 await page.route('**/api/v1/**',async route=>{const request=route.request(),p=new URL(request.url()).pathname.replace('/api/v1','');if(request.method()!=='GET'){writes.push(`${request.method()} ${p}`);return route.abort();}const snapshot=await page.evaluate(()=>(window as any).executionDraftFixture);let body:unknown;if(p===`/projects/${snapshot.project.id}`)body=snapshot;else if(p==='/runtime/runs')body={runs:[]};else if(p==='/runtime/sandbox/workspaces')body={workspaces:[{id:workspaceId,scope:{projectId:snapshot.project.id,branchId:snapshot.project.branchId},name:'原文件工作区',revision:1,leaseEpoch:0,profileDigest:'a'.repeat(64),expiresAt:'2026-11-01T00:00:00Z'}]};else if(p===`/runtime/sandbox/workspaces/${workspaceId}/checkpoints`)body={checkpoints:[]};else if(p==='/runtime/collaborations/plans')body={plans:[]};else throw Error(`Unlisted fixture read ${p}`);return route.fulfill({json:body});});
 await page.goto('/');return {writes,errors};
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
