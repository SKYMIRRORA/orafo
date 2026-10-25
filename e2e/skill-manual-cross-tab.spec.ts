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

test('two real Skill tabs cannot create two projects and overwrite the first original operation',async({page,context},info)=>{
  const a=await fixture(page,true),other=await context.newPage(),b=await fixture(other,true);b.snapshot.project.id=randomUUID();await open(page);await open(other);a.pause();b.pause();
  const enteredA=gate(),enteredB=gate(),releaseA=gate(),releaseB=gate(),lockB=gate(),events:string[]=[];
  await context.route('**/skill-cross-read-barrier?*',async route=>{const tab=new URL(route.request().url()).searchParams.get('tab');events.push(`${tab}:prepare-read-empty`);(tab==='A'?enteredA:enteredB).release();await(tab==='A'?releaseA:releaseB).waiting;await route.fulfill({status:200,body:'release'});});
  await context.route('**/skill-cross-lock-requested',async route=>{events.push('B:native-lock-request');lockB.release();await route.fulfill({status:204,body:''});});
  await other.route('**/api/v1/project-creation-requests/*',async route=>{const path=new URL(route.request().url()).pathname;b.gets.push(path);b.ledger.reads.push(path);await route.fulfill({status:404,json:{code:'not_found',message:'Original receipt not available in this observation'}});});
  for(const [p,tab]of [[page,'A'],[other,'B']] as const)await p.evaluate(tab=>{
    let stopped=false,inNative=false;const get=Storage.prototype.getItem;
    Storage.prototype.getItem=function(key:string){const value=get.call(this,key),legacyPrepare=/\bcreateManualSkillProject\b/u.test(new Error().stack??'');if(!stopped&&key.startsWith('orafo:skill-manual-project:v2:')&&value===null&&(legacyPrepare||inNative)){stopped=true;const xhr=new XMLHttpRequest();xhr.open('GET',`/skill-cross-read-barrier?tab=${tab}`,false);xhr.send();}return value;};
    if(navigator.locks){const request=navigator.locks.request.bind(navigator.locks);navigator.locks.request=((name:string,options:LockOptions,callback:(lock:Lock|null)=>unknown)=>{if(tab==='B')void fetch('/skill-cross-lock-requested');return request(name,options,lock=>{inNative=true;try{return callback(lock);}finally{inNative=false;}});})as LockManager['request'];}
  },tab);
  const clickA=Promise.allSettled([dialog(page).getByRole('button',{name:'创建项目并使用',exact:true}).click()]);let clickB:Promise<unknown>|undefined;
  try{
    await enteredA.waiting;clickB=Promise.allSettled([dialog(other).getByRole('button',{name:'创建项目并使用',exact:true}).click()]);
    const competing=await Promise.race([enteredB.waiting.then(()=>'overlapping-empty-read'),lockB.waiting.then(()=>'native-lock-wait')]);events.push(`B:${competing}`);
    if(competing==='native-lock-wait'){const state=await other.evaluate(async()=>navigator.locks.query());expect(state.held?.some(lock=>lock.name?.startsWith('orafo:skill-manual-project:v2:'))).toBe(true);expect(state.pending?.some(lock=>lock.name?.startsWith('orafo:skill-manual-project:v2:'))).toBe(true);}
    releaseA.release();await expect.poll(()=>a.posts.length).toBe(1);events.push('A:project-POST-received-ACK-held');releaseB.release();await expect.poll(()=>b.posts.length+b.gets.length).toBeGreaterThan(0);await Promise.all([clickA,clickB]);
    const slots=await page.evaluate(()=>Object.fromEntries(Object.entries(localStorage).filter(([key])=>key.startsWith('orafo:skill-manual-project:v2:'))));
    const evidence={browserVersion:context.browser()?.version(),events,operationIds:[...a.posts,...b.posts].map(post=>post.operationId),fixtureProjectIds:[a.snapshot.project.id,b.snapshot.project.id],secondTabOriginalGETs:b.gets,slotOperationIds:Object.values(slots).map(raw=>JSON.parse(raw).operationId)};
    await mkdir('.local/skill-manual-cross-tab/browser-evidence',{recursive:true});await writeFile(`.local/skill-manual-cross-tab/browser-evidence/${info.retry}-two-tabs.json`,JSON.stringify(evidence,null,2));
    expect(evidence.operationIds).toHaveLength(1);expect(competing).toBe('native-lock-wait');expect(events).not.toContain('B:prepare-read-empty');expect(b.gets).toEqual([`/api/v1/project-creation-requests/${a.posts[0].operationId}`]);expect(evidence.slotOperationIds).toEqual([a.posts[0].operationId]);
    expect(a.ledger.unhandled).toEqual([]);expect(b.ledger.unhandled).toEqual([]);expect(a.ledger.pageErrors).toEqual([]);expect(b.ledger.pageErrors).toEqual([]);
  }finally{releaseA.release();releaseB.release();a.release();b.release();await Promise.allSettled([clickA,clickB]);await other.close();}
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
  if(phase==='clear'){await dialog(page).getByRole('button',{name:'创建项目并使用',exact:true}).click();await expect.poll(()=>f.posts.length).toBe(1);await expect(dialog(page).getByRole('button',{name:'查询原创建并打开',exact:true})).toBeEnabled();before=await other.evaluate(key=>localStorage.getItem(key),slot);}
  let holder:Awaited<ReturnType<typeof holdSlot>>;
  if(phase==='clear'){
    const receipt=f.holdReceipt();await dialog(page).getByRole('button',{name:'查询原创建并打开',exact:true}).click();await receipt.started;
    holder=await holdSlot(other,slot);receipt.release();
  }else{holder=await holdSlot(other,slot);await dialog(page).getByRole('button',{name:'创建项目并使用',exact:true}).click();}
  try{
    await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(lock=>lock.name===name).length??0,slot)).toBe(1);
    if(phase==='clear')expect(f.gets).toEqual([`/api/v1/project-creation-requests/${f.posts[0].operationId}`]);
    await page.close();await holder.release();await expect.poll(async()=>other.evaluate(async name=>(await navigator.locks.query()).pending?.filter(lock=>lock.name===name).length??0,slot)).toBe(0);
    expect(await other.evaluate(key=>localStorage.getItem(key),slot)).toBe(before);expect(f.posts).toHaveLength(phase==='clear'?1:0);expect(f.commands).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
  }finally{await holder.release();await other.close();}
});
