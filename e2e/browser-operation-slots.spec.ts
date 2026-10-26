import { test,expect,type Page } from '@playwright/test';
import { mkdir,writeFile } from 'node:fs/promises';
import { memoryFixture } from './personal-memory-fixture';
import { manualSkillFixture } from './skill-manual-fixture';
import { recordLedger } from './help-test-fixtures';
import { failOperationSlots,readOperationSlot } from './browser-operation-slots-fixture';
const settings=(page:Page)=>page.getByLabel('个人智能体设置',{exact:true});
const dialog=(page:Page)=>page.getByRole('dialog',{name:'用于你的创作',exact:true});
const dbName='orafo:browser-operation-slots:v1';
async function memoryOpen(page:Page,pending=false){await page.getByRole('button',{name:'设置',exact:true}).click();await page.getByRole('tab',{name:'个人智能体',exact:true}).click();await expect(settings(page).getByRole('button',{name:'记住',exact:true})).toBeVisible();if(!pending)await expect(settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true})).toBeEnabled();}
async function skillOpen(page:Page){await page.evaluate(()=>{location.hash='#skill/story-short';});await page.locator('.skill-detail').getByRole('button',{name:'使用此 Skill',exact:true}).click();await page.locator('#skill-idea').fill('同一份手动Skill原要求');}
async function staleRenderer(page:Page,prefix:string){const install=(prefix:string)=>{
  // Deliberate per-renderer stale LS snapshot. Own writes remain visible, as in
  // the diagnosed browser race; IDB and native LockManager are untouched.
  const get=Storage.prototype.getItem,set=Storage.prototype.setItem,own=new Map<string,string>();
  const exact=(key:string)=>key.startsWith(prefix)&&!key.includes(':idb-projection:');
  let inNative=false;const w=window as unknown as {__staleSlotReads?:unknown[];__nativeSlotTrace?:string[]};w.__staleSlotReads=[];w.__nativeSlotTrace=[];
  Storage.prototype.getItem=function(key:string){if(exact(key)){w.__staleSlotReads!.push({key,inNative,value:own.get(key)??null});return own.get(key)??null;}return get.call(this,key);};
  Storage.prototype.setItem=function(key:string,value:string){if(exact(key))own.set(key,value);return set.call(this,key,value);};
  const native=navigator.locks.request.bind(navigator.locks);navigator.locks.request=((name:string,options:LockOptions,callback:(lock:Lock|null)=>unknown)=>native(name,options,async lock=>{w.__nativeSlotTrace!.push('enter:'+name);inNative=true;try{return await callback(lock);}finally{inNative=false;w.__nativeSlotTrace!.push('leave:'+name);}})) as LockManager['request'];
  window.addEventListener('storage',event=>event.stopImmediatePropagation(),true);
};await page.addInitScript(install,prefix);}
async function authority(page:Page){return page.evaluate(async name=>new Promise<unknown[]>((resolve,reject)=>{const open=indexedDB.open(name,1);open.onsuccess=()=>{const db=open.result;if(!db.objectStoreNames.contains('slots')){db.close();resolve([]);return;}const tx=db.transaction('slots','readonly'),request=tx.objectStore('slots').getAll();request.onsuccess=()=>{const rows=request.result;tx.oncomplete=()=>{db.close();resolve(rows);};};tx.onerror=()=>reject(tx.error);};open.onerror=()=>reject(open.error);}),dbName);}
test.afterEach(recordLedger);
for(const family of ['personal','skill'] as const)test(`${family}: a stale second renderer cannot replace the first unknown operation`,async({page,context},info)=>{
  const other=await context.newPage();await staleRenderer(other,family==='personal'?'orafo:personal-command:v1:':'orafo:skill-manual-project:v2:');
  const a=family==='personal'?await memoryFixture(page):await manualSkillFixture(page,true),b=family==='personal'?await memoryFixture(other):await manualSkillFixture(other,true);
  if(family==='personal'){await memoryOpen(page);await memoryOpen(other);await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('A原记忆');await settings(other).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('B不能覆盖A');}
  else{await skillOpen(page);await skillOpen(other);}
  if('loseNextWrite'in a)a.loseNextWrite();
  if('loseNextWrite'in b)b.loseNextWrite();
  const held='holdWrite'in a?a.holdWrite():undefined;if('pause'in a)a.pause();
  try{
    await (family==='personal'?settings(page).getByRole('button',{name:'记住',exact:true}):dialog(page).getByRole('button',{name:'创建项目并使用',exact:true})).click();
    await expect.poll(()=>('commands'in a&&family==='personal'?a.commands.length:'posts'in a?a.posts.length:0)).toBe(1);
    await (family==='personal'?settings(other).getByRole('button',{name:'记住',exact:true}):dialog(other).getByRole('button',{name:'创建项目并使用',exact:true})).click();
    if(family==='personal')await expect.poll(async()=>('commands'in b?b.commands.length:0)>0||await settings(other).getByRole('alert').filter({hasText:'原个人资料操作尚未核对'}).count()>0).toBe(true);
    else await expect.poll(()=>('posts'in b?b.posts.length:0)+('gets'in b?b.gets.length:0)).toBeGreaterThan(0);
    const writes=[...('commands'in a&&family==='personal'?a.commands:'posts'in a?a.posts:[]),...('commands'in b&&family==='personal'?b.commands:'posts'in b?b.posts:[])];
    const evidence={browserVersion:context.browser()?.version(),secure:await page.evaluate(()=>isSecureContext),family,writes,staleReads:await other.evaluate(()=>(window as unknown as {__staleSlotReads:unknown[]}).__staleSlotReads),nativeTrace:await other.evaluate(()=>(window as unknown as {__nativeSlotTrace:string[]}).__nativeSlotTrace),authority:await authority(page)};
    await mkdir('.local/operation-slots/browser-evidence',{recursive:true});await writeFile(`.local/operation-slots/browser-evidence/${process.env.ORAFO_SLOT_PHASE??'green'}-${family}.json`,JSON.stringify(evidence,null,2));
    expect(writes).toHaveLength(1);
    if(family==='personal'){
      await expect(settings(other).getByRole('button',{name:'查询原操作',exact:true})).toBeVisible();await settings(other).getByRole('button',{name:'查询原操作',exact:true}).click();
      await expect.poll(()=>b.ledger.reads.filter(path=>path.includes('/personal-agent/commands/'))).toEqual([`/api/v1/personal-agent/commands/${'commands'in a?a.commands[0].body.messageId:''}`]);
    }else expect('gets'in b?b.gets:[]).toEqual([`/api/v1/project-creation-requests/${'posts'in a?a.posts[0].operationId:''}`]);
    expect(evidence.authority).toHaveLength(1);expect(a.ledger.unhandled).toEqual([]);expect(b.ledger.unhandled).toEqual([]);expect(a.ledger.pageErrors).toEqual([]);expect(b.ledger.pageErrors).toEqual([]);
  }finally{held?.release();if('release'in a)a.release();if('release'in b)b.release();await other.close();}
});

for(const family of ['personal','skill'] as const)for(const fault of ['missing','abort','quota'] as const)test(`${family}: real IDB ${fault} preserves input and sends zero new requests`,async({page})=>{
  const f=family==='personal'?await memoryFixture(page):await manualSkillFixture(page);
  if(family==='personal'){await memoryOpen(page);await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('事务失败时保留原输入');}else await skillOpen(page);
  await failOperationSlots(page,fault);
  await (family==='personal'?settings(page).getByRole('button',{name:'记住',exact:true}):dialog(page).getByRole('button',{name:'创建项目并使用',exact:true})).click();
  await expect(page.getByText('当前浏览器无法持久核对原操作，没有发送新请求；已保存的原编号仍可查询。',{exact:true}).last()).toBeVisible();
  await expect(family==='personal'?settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}):page.locator('#skill-idea')).toHaveValue(family==='personal'?'事务失败时保留原输入':'同一份手动Skill原要求');
  expect(family==='personal'&&'commands'in f?f.commands:'posts'in f?f.posts:[]).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
for(const family of ['personal','skill'] as const)test(`${family}: unavailable IDB can query the original projection but cannot retire or redispatch it`,async({page})=>{
  const f=family==='personal'?await memoryFixture(page):await manualSkillFixture(page,true);
  if(family==='personal'){await memoryOpen(page);if('loseNextWrite'in f)f.loseNextWrite();await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('原编号只读查询');}else await skillOpen(page);
  await(family==='personal'?settings(page).getByRole('button',{name:'记住',exact:true}):dialog(page).getByRole('button',{name:'创建项目并使用',exact:true})).click();
  const recovery=family==='personal'?settings(page).getByRole('button',{name:'查询原操作',exact:true}):dialog(page).getByRole('button',{name:'查询原创建并打开',exact:true});await expect(recovery).toBeEnabled();
  const [slot]=await page.evaluate(prefix=>Object.keys(localStorage).filter(key=>key.startsWith(prefix)),family==='personal'?'orafo:personal-command:v1:':'orafo:skill-manual-project:v2:');
  const raw=await readOperationSlot(page,slot.replace(':idb-projection:v1',''));const projection=await page.evaluate(key=>localStorage.getItem(key),slot);
  await failOperationSlots(page,'missing');await recovery.click();
  await expect(page.getByText(family==='personal'?'原操作已查询确认完成，但当前浏览器无法安全协调恢复标识，原编号继续保留；不会发送新操作。':'原工程已查询确认，本浏览器暂不能安全清除本机创建标识；原编号继续保留，没有重新创建。',{exact:true}).last()).toBeVisible();
  expect(await page.evaluate(key=>localStorage.getItem(key),slot)).toBe(projection);expect(raw).toBeTruthy();expect(family==='personal'&&'commands'in f?f.commands:'posts'in f?f.posts:[]).toHaveLength(1);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
for(const family of ['personal','skill'] as const)test(`${family}: known legacy bytes survive original GET and cannot revive after a committed tombstone`,async({page})=>{
  const f=family==='personal'?await memoryFixture(page):await manualSkillFixture(page,true);
  if(family==='personal'){await memoryOpen(page);if('loseNextWrite'in f)f.loseNextWrite();await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('迁移原编号');}else await skillOpen(page);
  await(family==='personal'?settings(page).getByRole('button',{name:'记住',exact:true}):dialog(page).getByRole('button',{name:'创建项目并使用',exact:true})).click();
  await expect(family==='personal'?settings(page).getByRole('button',{name:'查询原操作',exact:true}):dialog(page).getByRole('button',{name:'查询原创建并打开',exact:true})).toBeEnabled();
  const key=await page.evaluate(prefix=>Object.keys(localStorage).find(key=>key.startsWith(prefix))!.replace(':idb-projection:v1',''),family==='personal'?'orafo:personal-command:v1:':'orafo:skill-manual-project:v2:');
  const raw=await readOperationSlot(page,key);expect(raw).toBeTruthy();
  // Isolated fixture-only conversion to a pre-IDB browser. No product code
  // deletes authority rows or migrates legacy records without validating them.
  await page.evaluate(async({name,key,raw})=>{localStorage.setItem(key,raw!);localStorage.removeItem(key+':idb-projection:v1');await new Promise<void>((resolve,reject)=>{const open=indexedDB.open(name,1);open.onsuccess=()=>{const db=open.result,tx=db.transaction('slots','readwrite');tx.objectStore('slots').delete(key);tx.oncomplete=()=>{db.close();resolve();};tx.onabort=()=>reject(tx.error);};});},{name:dbName,key,raw});
  await page.reload();if(family==='personal')await memoryOpen(page,true);else{await page.locator('.skill-detail').getByRole('button',{name:'使用此 Skill',exact:true}).click();await expect(page.locator('#skill-idea')).toHaveValue('同一份手动Skill原要求');}
  await(family==='personal'?settings(page).getByRole('button',{name:'查询原操作',exact:true}):dialog(page).getByRole('button',{name:'查询原创建并打开',exact:true})).click();
  if(family==='personal')await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toHaveCount(0);else await expect(page.locator('.free-workspace:visible')).toBeVisible();
  expect(await page.evaluate(key=>localStorage.getItem(key),key)).toBe(raw);expect(await readOperationSlot(page,key)).toBeNull();expect((await authority(page))[0]).toMatchObject({version:1,raw:null});
  await page.reload();if(family==='personal'){await memoryOpen(page);await expect(settings(page).getByRole('region',{name:'原个人资料操作',exact:true})).toHaveCount(0);}else{await page.evaluate(()=>{location.hash='#skill/story-short';});await page.locator('.skill-detail').getByRole('button',{name:'使用此 Skill',exact:true}).click();await expect(page.locator('#skill-idea')).toHaveValue('');}
  expect(family==='personal'&&'commands'in f?f.commands:'posts'in f?f.posts:[]).toHaveLength(1);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
for(const family of ['personal','skill'] as const)test(`${family}: conflicting old renderer unknown is preserved and blocks unavailable-IDB fallback`,async({page})=>{
  const f=family==='personal'?await memoryFixture(page):await manualSkillFixture(page,true);
  if(family==='personal'){await memoryOpen(page);if('loseNextWrite'in f)f.loseNextWrite();await settings(page).getByRole('textbox',{name:'新增个人记忆',exact:true}).fill('新协议原编号');}else await skillOpen(page);
  await(family==='personal'?settings(page).getByRole('button',{name:'记住',exact:true}):dialog(page).getByRole('button',{name:'创建项目并使用',exact:true})).click();
  const recovery=family==='personal'?settings(page).getByRole('button',{name:'查询原操作',exact:true}):dialog(page).getByRole('button',{name:'查询原创建并打开',exact:true});await expect(recovery).toBeEnabled();
  const before=await page.evaluate(family=>{const prefix=family==='personal'?'orafo:personal-command:v1:':'orafo:skill-manual-project:v2:',projection=Object.keys(localStorage).find(key=>key.startsWith(prefix))!,key=projection.replace(':idb-projection:v1',''),record=JSON.parse(JSON.parse(localStorage.getItem(projection)!).raw);record[family==='personal'?'messageId':'operationId']=crypto.randomUUID();const legacy=JSON.stringify(record);localStorage.setItem(key,legacy);return{key,legacy,projection,value:localStorage.getItem(projection)};},family);
  await failOperationSlots(page,'missing');await recovery.click();await expect(page.getByText(/旧.*记录与当前本机投影不一致/).last()).toBeVisible();
  expect(await page.evaluate(key=>localStorage.getItem(key),before.key)).toBe(before.legacy);expect(await page.evaluate(key=>localStorage.getItem(key),before.projection)).toBe(before.value);expect(family==='personal'&&'commands'in f?f.commands:'posts'in f?f.posts:[]).toHaveLength(1);
  expect(f.ledger.reads.filter(path=>/personal-agent\/commands|project-creation-requests/.test(path))).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
