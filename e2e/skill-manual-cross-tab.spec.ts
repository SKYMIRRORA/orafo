import {readOperationSlot} from './browser-operation-slots-fixture';
import { test,expect,type Page } from '@playwright/test';
import { writeFile,mkdir } from 'node:fs/promises';
import { randomUUID } from 'node:crypto';
import { manualSkillFixture as fixture } from './skill-manual-fixture';
import { recordLedger } from './help-test-fixtures';
const dialog=(page:Page)=>page.getByRole('dialog',{name:'用于你的创作',exact:true}),idea=(page:Page)=>page.locator('#skill-idea');
async function open(page:Page,text='双标签页同一份手动Skill要求'){
  await page.evaluate(()=>{location.hash='#skill/story-short';});await page.locator('.skill-detail').getByRole('button',{name:'使用此 Skill',exact:true}).click();await idea(page).fill(text);
}
function gate(){let release!:()=>void;const waiting=new Promise<void>(resolve=>{release=resolve;});return{waiting,release};}
test.afterEach(recordLedger);

test('two real Skill tabs queue prepares and query only the first committed IDB operation',async({page,context},info)=>{
 const a=await fixture(page,true),other=await context.newPage(),b=await fixture(other,true);await open(page);await open(other);a.pause();const holder=await holdSlot(other,slot);
 try{
  await dialog(page).getByRole('button',{name:'创建项目并使用',exact:true}).click();await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(x=>x.name===name).length??0,slot)).toBe(1);
  await dialog(other).getByRole('button',{name:'创建项目并使用',exact:true}).click();await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(x=>x.name===name).length??0,slot)).toBe(2);
  await holder.release();await expect.poll(()=>a.posts.length).toBe(1);await expect.poll(()=>b.gets.length).toBe(1);
  const raw=await readOperationSlot(other,slot);expect(JSON.parse(raw!).operationId).toBe(a.posts[0].operationId);expect(b.posts).toEqual([]);expect(b.gets).toEqual(['/api/v1/project-creation-requests/'+a.posts[0].operationId]);
  await writeFile(info.outputPath('native-queued-IDB.json'),JSON.stringify({browser:context.browser()?.version(),raw,posts:[...a.posts,...b.posts],gets:b.gets},null,2));
  expect(a.ledger.unhandled).toEqual([]);expect(b.ledger.unhandled).toEqual([]);expect(a.ledger.pageErrors).toEqual([]);expect(b.ledger.pageErrors).toEqual([]);
 }finally{a.release();b.release();await holder.release();await other.close();}
});

test('missing Skill gate preserves input and sends no project creation',async({page})=>{
  const f=await fixture(page);await open(page,'缺少安全门时保留的要求');await page.evaluate(()=>Object.defineProperty(navigator,'locks',{configurable:true,value:undefined}));
  await dialog(page).getByRole('button',{name:'创建项目并使用',exact:true}).click();await expect(page.getByText('当前浏览器无法安全协调多个标签页，没有发送请求；已保存的原操作仍可查询。',{exact:true})).toBeVisible();
  await expect(idea(page)).toHaveValue('缺少安全门时保留的要求');expect(f.posts).toHaveLength(0);expect(await page.evaluate(()=>Object.keys(localStorage).filter(key=>key.startsWith('orafo:skill-manual-project:v2:')))).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
test('missing Skill gate still queries and opens original project while safely retaining its pointer',async({page})=>{
  const f=await fixture(page,true);await open(page,'缺少门仍查询原工程');await dialog(page).getByRole('button',{name:'创建项目并使用',exact:true}).click();
  await expect.poll(()=>f.posts.length).toBe(1);await expect(dialog(page).getByRole('button',{name:'查询原创建并打开',exact:true})).toBeEnabled();const before=await page.evaluate(()=>Object.fromEntries(Object.entries(localStorage).filter(([key])=>key.startsWith('orafo:skill-manual-project:v2:'))));
  await page.evaluate(()=>Object.defineProperty(navigator,'locks',{configurable:true,value:undefined}));await dialog(page).getByRole('button',{name:'查询原创建并打开',exact:true}).click();
  await expect(page.locator('.free-workspace:visible')).toBeVisible();await expect(page.getByText('原工程已查询确认，本浏览器暂不能安全清除本机创建标识；原编号继续保留，没有重新创建。',{exact:true})).toBeVisible();
  expect(await page.evaluate(()=>Object.fromEntries(Object.entries(localStorage).filter(([key])=>key.startsWith('orafo:skill-manual-project:v2:'))))).toEqual(before);expect(f.posts).toHaveLength(1);expect(f.gets).toEqual([`/api/v1/project-creation-requests/${f.posts[0].operationId}`]);expect(f.commands).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
async function holdSlot(page:Page,name:string){
  const pending=Promise.allSettled([page.evaluate(name=>navigator.locks.request(name,{mode:'exclusive'},async()=>{
    const w=window as unknown as {__skillHeld?:boolean;__skillRelease?:()=>void};w.__skillHeld=true;await new Promise<void>(resolve=>{w.__skillRelease=resolve;});
  }),name)]);await page.waitForFunction(()=>(window as unknown as {__skillHeld?:boolean}).__skillHeld===true);
  return{release:async()=>{await page.evaluate(()=>(window as unknown as {__skillRelease:()=>void}).__skillRelease());await pending;}};
}
const slot='orafo:skill-manual-project:v2:df417fb5-0d37-482d-851f-991adbf98511:1:be5a394e-780c-4c2a-b8c1-c96ddf2b9459:fa417fb5-0d37-482d-851f-991adbf98511';
for(const phase of ['prepare','clear'])test(`closing Skill tab while ${phase} is queued never creates later or clears original pointer`,async({page,context})=>{
  const f=await fixture(page,true),other=await context.newPage();await fixture(other);await open(page,'关闭等待中的手动Skill');let before:string|null=null;
  if(phase==='clear'){await dialog(page).getByRole('button',{name:'创建项目并使用',exact:true}).click();await expect.poll(()=>f.posts.length).toBe(1);await expect(dialog(page).getByRole('button',{name:'查询原创建并打开',exact:true})).toBeEnabled();before=await readOperationSlot(other,slot);}
  let holder:Awaited<ReturnType<typeof holdSlot>>;
  if(phase==='clear'){
    const receipt=f.holdReceipt();await dialog(page).getByRole('button',{name:'查询原创建并打开',exact:true}).click();await receipt.started;
    holder=await holdSlot(other,slot);receipt.release();
  }else{holder=await holdSlot(other,slot);await dialog(page).getByRole('button',{name:'创建项目并使用',exact:true}).click();}
  try{
    await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(lock=>lock.name===name).length??0,slot)).toBe(1);
    if(phase==='clear')expect(f.gets).toEqual([`/api/v1/project-creation-requests/${f.posts[0].operationId}`]);
    await page.close();await holder.release();await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(lock=>lock.name===name).length??0,slot)).toBe(0);
    expect(await readOperationSlot(other,slot)).toBe(before);expect(f.posts).toHaveLength(phase==='clear'?1:0);expect(f.commands).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
  }finally{await holder.release();await other.close();}
});
