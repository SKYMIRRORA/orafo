import {readOperationSlot} from './browser-operation-slots-fixture';
import { test,expect,type Page } from '@playwright/test';
import { mkdir,writeFile } from 'node:fs/promises';
import { memoryFixture } from './personal-memory-fixture';
import { recordLedger } from './help-test-fixtures';
const settings=(page:Page)=>page.getByLabel('个人智能体设置',{exact:true});
function gate(){let release!:()=>void;const waiting=new Promise<void>(resolve=>{release=resolve;});return {waiting,release};}
async function open(page:Page){await page.getByRole('button',{name:'设置',exact:true}).click();await page.getByRole('tab',{name:'个人智能体',exact:true}).click();await expect(settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true})).toBeEnabled();}
test.afterEach(recordLedger);

test('two real tabs serialize queued prepares and retain the first committed IDB identity',async({page,context},info)=>{
 const a=await memoryFixture(page),other=await context.newPage(),b=await memoryFixture(other);await open(page);await open(other);
 await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('A first');await settings(other).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('B second');
 a.loseNextWrite();b.loseNextWrite();const ack=a.holdWrite(),holder=await holdNativeSlot(other,defaultSlot);
 try{
  await settings(page).getByRole('button',{name:'记住',exact:true}).click();await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(x=>x.name===name).length??0,defaultSlot)).toBe(1);
  await settings(other).getByRole('button',{name:'记住',exact:true}).click();await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(x=>x.name===name).length??0,defaultSlot)).toBe(2);
  await holder.release();await ack.started;await expect(settings(other).getByRole('alert')).toContainText('原个人资料操作尚未核对');
  const raw=await readOperationSlot(other,defaultSlot);expect(JSON.parse(raw!).messageId).toBe(a.commands[0].body.messageId);expect(a.commands).toHaveLength(1);expect(b.commands).toEqual([]);
  await mkdir('.local/operation-slots/browser-evidence',{recursive:true});await writeFile(info.outputPath('native-queued-IDB.json'),JSON.stringify({browser:context.browser()?.version(),raw,a:a.commands,b:b.commands},null,2));
  expect(a.ledger.unhandled).toEqual([]);expect(b.ledger.unhandled).toEqual([]);expect(a.ledger.pageErrors).toEqual([]);expect(b.ledger.pageErrors).toEqual([]);
 }finally{ack.release();await holder.release();await other.close();}
});

test('missing native gate rejects new POST and original GET confirms while retaining metadata safely',async({page})=>{
  const f=await memoryFixture(page);await open(page);f.loseNextWrite();
  await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('原操作只读保留');await settings(page).getByRole('button',{name:'记住',exact:true}).click();
  await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toBeVisible();const before=await page.evaluate(()=>Object.fromEntries(Object.entries(localStorage).filter(([key])=>key.startsWith('orafo:personal-command:v1:'))));
  await page.evaluate(()=>Object.defineProperty(navigator,'locks',{configurable:true,value:undefined}));
  await settings(page).getByRole('button',{name:'查询原操作',exact:true}).click();await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toContainText('已查询确认完成');
  expect(await page.evaluate(()=>Object.fromEntries(Object.entries(localStorage).filter(([key])=>key.startsWith('orafo:personal-command:v1:'))))).toEqual(before);expect(f.commands).toHaveLength(1);await expect(settings(page).getByRole('button',{name:'记住',exact:true})).toBeDisabled();
  expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
test('missing native gate with no pending metadata fails before persisting or sending',async({page})=>{
  const f=await memoryFixture(page);await open(page);await page.evaluate(()=>Object.defineProperty(navigator,'locks',{configurable:true,value:undefined}));
  const input=settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true});await input.fill('不具备安全门时保原输入');await settings(page).getByRole('button',{name:'记住',exact:true}).click();await expect(settings(page).getByRole('alert')).toContainText('没有发送请求');
  await expect(input).toHaveValue('不具备安全门时保原输入');expect(f.commands).toHaveLength(0);expect(await page.evaluate(()=>Object.keys(localStorage).filter(key=>key.startsWith('orafo:personal-command:v1:')))).toEqual([]);
  expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});

async function holdNativeSlot(page:Page,name:string){
  const pending=Promise.allSettled([page.evaluate(name=>navigator.locks.request(name,{mode:'exclusive'},async()=>{
    const testWindow=window as unknown as {__crossHeld?:boolean;__crossRelease?:()=>void};testWindow.__crossHeld=true;
    await new Promise<void>(resolve=>{testWindow.__crossRelease=resolve;});
  }),name)]);
  await page.waitForFunction(()=>(window as unknown as {__crossHeld?:boolean}).__crossHeld===true);
  return{release:async()=>{await page.evaluate(()=>(window as unknown as {__crossRelease:()=>void}).__crossRelease());await pending;}};
}
const defaultSlot='orafo:personal-command:v1:df417fb5-0d37-482d-851f-991adbf98511:1:be5a394e-780c-4c2a-b8c1-c96ddf2b9459:fa417fb5-0d37-482d-851f-991adbf98511';
for(const phase of ['prepare','clear']) test(`closing while ${phase} waits on another real tab lock never changes original pointer or dispatches later`,async({page,context})=>{
  const f=await memoryFixture(page),other=await context.newPage();await memoryFixture(other);await open(page);
  let original:string|null=null;
  if(phase==='clear'){
    f.loseNextWrite();await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('关闭查询时保留原ID');await settings(page).getByRole('button',{name:'记住',exact:true}).click();await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toBeVisible();
    original=await readOperationSlot(other,defaultSlot);
  }
  const holder=await holdNativeSlot(other,defaultSlot);
  try{
    if(phase==='prepare'){await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('等待安全门期间关闭');await settings(page).getByRole('button',{name:'记住',exact:true}).click();}
    else await settings(page).getByRole('button',{name:'查询原操作',exact:true}).click();
    await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(lock=>lock.name===name).length??0,defaultSlot)).toBe(1);
    if(phase==='clear')expect(f.ledger.reads.some(path=>path.includes('/personal-agent/commands/'))).toBe(true);
    await page.keyboard.press('Escape');await expect(settings(page)).toHaveCount(0);await holder.release();
    await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(lock=>lock.name===name).length??0,defaultSlot)).toBe(0);
    expect(await readOperationSlot(other,defaultSlot)).toBe(original);expect(f.commands).toHaveLength(phase==='clear'?1:0);
    expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
  }finally{await holder.release();await other.close();}
});
