import { test,expect,type Page } from '@playwright/test';
import { mkdir,writeFile } from 'node:fs/promises';
import { memoryFixture } from './personal-memory-fixture';
import { recordLedger } from './help-test-fixtures';
const settings=(page:Page)=>page.getByLabel('个人智能体设置',{exact:true});
function gate(){let release!:()=>void;const waiting=new Promise<void>(resolve=>{release=resolve;});return {waiting,release};}
async function open(page:Page){await page.getByRole('button',{name:'设置',exact:true}).click();await page.getByRole('tab',{name:'个人智能体',exact:true}).click();await expect(settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true})).toBeEnabled();}
test.afterEach(recordLedger);

test('two real tabs cannot overwrite the pending identity while the first POST is still unknown',async({page,context},info)=>{
  const a=await memoryFixture(page), other=await context.newPage(),b=await memoryFixture(other); await open(page);await open(other);
  await page.evaluate(()=>localStorage.setItem('orafo:cross-tab-fixture-proof','shared-origin-storage'));
  expect(await other.evaluate(()=>localStorage.getItem('orafo:cross-tab-fixture-proof'))).toBe('shared-origin-storage');
  const identities=await Promise.all([page,other].map(p=>p.evaluate(()=>String((window as unknown as {__helpEntryPageIdentity:string}).__helpEntryPageIdentity))));expect(identities[0]).not.toBe(identities[1]);
  const enteredA=gate(),enteredB=gate(),releaseA=gate(),releaseB=gate(),lockRequestedB=gate(),events:string[]=[];
  await context.route('**/cross-tab-prepare-barrier?*',async route=>{
    const tab=new URL(route.request().url()).searchParams.get('tab');events.push(`${tab}:actual-localStorage-read-null`);
    (tab==='A'?enteredA:enteredB).release();await(tab==='A'?releaseA:releaseB).waiting;await route.fulfill({status:200,body:'release'});
  });
  await context.route('**/cross-tab-lock-requested?*',async route=>{events.push('B:native-lock-request');lockRequestedB.release();await route.fulfill({status:204,body:''});});
  await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('双标签页A原记忆');await settings(other).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('双标签页B原记忆');
  for(const [p,tab]of [[page,'A'],[other,'B']] as const) await p.evaluate(tab=>{
    const original=Storage.prototype.getItem;let stopped=false,inNativeCallback=false;
    Storage.prototype.getItem=function(key:string){const value=original.call(this,key),inLegacyPrepare=/\.prepare\b/u.test(new Error().stack??'');if(!stopped&&key.startsWith('orafo:personal-command:v1:')&&value===null&&(inNativeCallback||inLegacyPrepare)){stopped=true;const xhr=new XMLHttpRequest();xhr.open('GET',`/cross-tab-prepare-barrier?tab=${tab}`,false);xhr.send();}return value;};
    if(navigator.locks){const request=navigator.locks.request.bind(navigator.locks);navigator.locks.request=((name:string,options:LockOptions,callback:(lock:Lock|null)=>unknown)=>{if(tab==='B')void fetch('/cross-tab-lock-requested?tab=B');return request(name,options,lock=>{inNativeCallback=true;try{return callback(lock);}finally{inNativeCallback=false;}});}) as LockManager['request'];}
  },tab);
  const ackA=a.holdWrite(),ackB=b.holdWrite();a.loseNextWrite();b.loseNextWrite();
  const clickA=Promise.allSettled([settings(page).getByRole('button',{name:'记住',exact:true}).click()]);
  let clickB:Promise<unknown>|undefined;
  try{
    await enteredA.waiting;
    clickB=Promise.allSettled([settings(other).getByRole('button',{name:'记住',exact:true}).click()]);
    const competing=await Promise.race([enteredB.waiting.then(()=>'overlapping-empty-read'),lockRequestedB.waiting.then(()=>'native-lock-wait')]);events.push(`B:${competing}`);
    if(competing==='native-lock-wait'){
      const locks=await other.evaluate(async()=>navigator.locks.query());expect(locks.held?.some(value=>value.name?.includes('personal-command'))).toBe(true);expect(locks.pending?.some(value=>value.name?.includes('personal-command'))).toBe(true);
    }
    releaseA.release();await ackA.started;events.push('A:POST-received-ACK-held');releaseB.release();
    const outcome=await Promise.race([ackB.started.then(()=>'second-POST'),settings(other).getByRole('alert').filter({hasText:'原个人资料操作尚未核对'}).waitFor().then(()=>'pending-refusal')]);events.push(`B:${outcome}`);
    await Promise.all([clickA,clickB]);
    const slots=await page.evaluate(()=>Object.fromEntries(Object.entries(localStorage).filter(([key])=>key.startsWith('orafo:personal-command:v1:'))));
    const posts=[...a.commands,...b.commands].map(command=>({actor:command.actor,method:command.method,path:command.path,messageId:command.body.messageId,id:command.body.id}));
    const evidence={browserVersion:context.browser()?.version(),secureContext:await page.evaluate(()=>isSecureContext),twoSeparateWindows:identities,sharedOriginStorage:true,events,posts,slots};await mkdir('.local/personal-command-cross-tab/browser-evidence',{recursive:true});await writeFile(`.local/personal-command-cross-tab/browser-evidence/${info.retry}-two-tabs.json`,JSON.stringify(evidence,null,2));
    expect(posts).toHaveLength(1);expect(competing).toBe('native-lock-wait');expect(events).not.toContain('B:actual-localStorage-read-null');expect(b.commands).toHaveLength(0);expect(Object.values(slots).map(raw=>JSON.parse(raw).messageId)).toEqual([a.commands[0].body.messageId]);
    expect(a.ledger.unhandled).toEqual([]);expect(b.ledger.unhandled).toEqual([]);expect(a.ledger.pageErrors).toEqual([]);expect(b.ledger.pageErrors).toEqual([]);
  }finally{releaseA.release();releaseB.release();ackA.release();ackB.release();await Promise.allSettled([clickA,clickB]);await other.close();}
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
    original=await other.evaluate(key=>localStorage.getItem(key),defaultSlot);
  }
  const holder=await holdNativeSlot(other,defaultSlot);
  try{
    if(phase==='prepare'){await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('等待安全门期间关闭');await settings(page).getByRole('button',{name:'记住',exact:true}).click();}
    else await settings(page).getByRole('button',{name:'查询原操作',exact:true}).click();
    await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(lock=>lock.name===name).length??0,defaultSlot)).toBe(1);
    if(phase==='clear')expect(f.ledger.reads.some(path=>path.includes('/personal-agent/commands/'))).toBe(true);
    await page.keyboard.press('Escape');await expect(settings(page)).toHaveCount(0);await holder.release();
    await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(lock=>lock.name===name).length??0,defaultSlot)).toBe(0);
    expect(await other.evaluate(key=>localStorage.getItem(key),defaultSlot)).toBe(original);expect(f.commands).toHaveLength(phase==='clear'?1:0);
    expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
  }finally{await holder.release();await other.close();}
});
