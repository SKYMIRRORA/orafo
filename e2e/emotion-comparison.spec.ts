import { createHash } from 'node:crypto';
import { mkdir,readFile,writeFile } from 'node:fs/promises';
import { expect,test,type Page } from '@playwright/test';
import { prepare,recordLedger,ids,evidence } from './help-test-fixtures';
import { snapshotFixture } from '../web/lib/orafo/fixtures';
const hash=(x:string)=>createHash('sha256').update(x).digest('hex');
const note='12345678-1234-4234-8234-000000000020', beat='12345678-1234-4234-8234-000000000011';
const raw='邮票🎬\r\n留给你。\r尾声。';
const region=(p:Page)=>p.getByRole('region',{name:'人工局部改稿比较',exact:true});
const form=(p:Page)=>p.getByRole('region',{name:'情绪创作工作区',exact:true});
const ledgers=new WeakMap<Page,Awaited<ReturnType<typeof prepare>>['ledger']>();

test('剪贴板拒绝后人工选择与下载保留原候选的实际CRLF',async({page})=>{
  await fixture(page);await open(page);await start(page);const r=region(page);
  await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async()=>{throw new DOMException('fixture denied','NotAllowedError');}}}));
  await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(r.getByRole('region',{name:'逐字修改差异'})).toBeVisible();
  await r.getByRole('button',{name:'复制待审候选',exact:true}).click();await expect(r.getByRole('button',{name:'下载待审候选文本',exact:true})).toBeVisible();
  await r.getByRole('button',{name:'选择候选并手动复制',exact:true}).click();
  await expect(r).toHaveAttribute('aria-busy','false');
  expect(await r.getByLabel('手输待审候选',{exact:true}).evaluate((node:HTMLTextAreaElement)=>node.value.slice(node.selectionStart,node.selectionEnd))).toBe(raw.replace(/\r\n|\r/g,'\n'));
  const downloaded=page.waitForEvent('download');await r.getByRole('button',{name:'下载待审候选文本',exact:true}).click();const download=await downloaded;
  expect(await readFile((await download.path())!)).toEqual(Buffer.from(raw,'utf8'));
  await expect(r.getByLabel('手输待审候选',{exact:true})).toHaveValue(raw.replace(/\r\n|\r/g,'\n'));
});

test('复制替代下载等待内ABA和撤权均阻断导出且保留候选',async({page})=>{
  const f=await fixture(page);await open(page);await start(page);const r=region(page),input=r.getByLabel('手输待审候选',{exact:true});await input.fill('候选A');
  await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async()=>{throw new DOMException('fixture denied','NotAllowedError');}}}));
  async function enableFallback(){await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(r.getByRole('region',{name:'逐字修改差异'})).toBeVisible();await r.getByRole('button',{name:'复制待审候选',exact:true}).click();await expect(r.getByRole('button',{name:'下载待审候选文本',exact:true})).toBeVisible();}
  await enableFallback();let downloads=0;page.on('download',()=>{downloads++;});
  const gate=f.delayNextSnapshot();await r.getByRole('button',{name:'下载待审候选文本',exact:true}).click();await gate.started;await input.fill('中途输入B');await input.fill('候选A');gate.release();await gate.completed;
  await expect(r).toHaveAttribute('aria-busy','false');await expect(input).toHaveValue('候选A');expect(downloads).toBe(0);await expect(r.getByRole('button',{name:'下载待审候选文本',exact:true})).toHaveCount(0);
  await enableFallback();f.revokeRead();await r.getByRole('button',{name:'下载待审候选文本',exact:true}).click();await expect(r.getByRole('alert')).toBeVisible();await expect(r).toHaveAttribute('aria-busy','false');await expect(input).toHaveValue('候选A');expect(downloads).toBe(0);
});

for(const action of ['compare','copy','start','locate'] as const)test(`编辑ABA后旧${action}结果不认领新输入`,async({page,context})=>{
  const f=await fixture(page);await context.grantPermissions(['clipboard-read','clipboard-write']);await open(page);await start(page);
  const r=region(page),input=r.getByLabel('手输待审候选',{exact:true});await input.fill('候选A');
  if(action==='copy'){
    await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(r.getByRole('region',{name:'逐字修改差异'})).toBeVisible();await expect(r).toHaveAttribute('aria-busy','false');
    await page.evaluate(()=>navigator.clipboard.writeText('本用例自有剪贴板原值'));
  }
  const gate=f.delayNextSnapshot();
  await r.getByRole('button',{name:action==='compare'?'比较当前修改':action==='copy'?'复制待审候选':action==='start'?'保留候选并另开比较':'定位引用原文',exact:true}).click();await gate.started;
  await input.fill('中途输入B');await input.fill('候选A');gate.release();await gate.completed;
  await expect(r).toHaveAttribute('aria-busy','false');await expect(input).toHaveValue('候选A');
  await expect(r.getByRole('region',{name:'逐字修改差异'})).toHaveCount(0);
  if(action==='copy'){
    expect(await page.evaluate(()=>navigator.clipboard.readText())).toBe('本用例自有剪贴板原值');
    await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(r.getByRole('region',{name:'逐字修改差异'})).toBeVisible();await expect(r).toHaveAttribute('aria-busy','false');
    await page.evaluate(()=>{const native=navigator.clipboard.writeText.bind(navigator.clipboard);Object.assign(window,{__emotionCopyIssued:false});navigator.clipboard.writeText=text=>{const pending=native(text);Object.assign(window,{__emotionCopyIssued:true});return new Promise<void>((resolve,reject)=>{Object.assign(window,{__emotionReleaseCopy:()=>pending.then(resolve,reject)});});};});
    await r.getByRole('button',{name:'复制待审候选',exact:true}).click();await expect.poll(()=>page.evaluate(()=>(window as unknown as {__emotionCopyIssued:boolean}).__emotionCopyIssued)).toBe(true);
    await input.fill('复制回执等待中的B');await input.fill('候选A');await page.evaluate(()=>(window as unknown as {__emotionReleaseCopy:()=>Promise<void>}).__emotionReleaseCopy());
    await expect(r).toHaveAttribute('aria-busy','false');await expect(input).toHaveValue('候选A');await expect(r.getByRole('region',{name:'逐字修改差异'})).toHaveCount(0);await expect(r.getByRole('status').filter({hasText:'候选已复制'})).toHaveCount(0);
    expect(await page.evaluate(()=>navigator.clipboard.readText())).toBe('候选A');
  }
  if(action==='locate')await expect(input).toBeFocused();
});
test('编辑ABA后旧另开比较的拒绝不覆盖当前输入状态',async({page})=>{
  const f=await fixture(page);await open(page);await start(page);const r=region(page),input=r.getByLabel('手输待审候选',{exact:true});await input.fill('候选A');
  let begin!:()=>void,release!:()=>void,finished!:()=>void,used=false;
  const started=new Promise<void>(resolve=>{begin=resolve;}),released=new Promise<void>(resolve=>{release=resolve;}),completed=new Promise<void>(resolve=>{finished=resolve;});
  await page.route(`**/api/v1/projects/${ids.project}*`,async route=>{
    const url=new URL(route.request().url());if(used||url.pathname!==`/api/v1/projects/${ids.project}`||route.request().method()!=='GET')return route.fallback();
    used=true;f.ledger.reads.push(url.pathname+url.search);begin();await released;
    try{await route.fulfill({status:403,json:{code:'forbidden',message:'旧另开比较的迟到拒绝'}});}finally{finished();}
  });
  await r.getByRole('button',{name:'保留候选并另开比较',exact:true}).click();await started;
  await input.fill('中途输入B');await input.fill('候选A');release();await completed;
  await expect(r).toHaveAttribute('aria-busy','false');await expect(input).toHaveValue('候选A');
  await expect(r.getByRole('alert')).toHaveCount(0);await expect(r.getByRole('region',{name:'逐字修改差异'})).toHaveCount(0);
});
async function fixture(page:Page,kind:'entity'|'raw'|'multi'='entity',sourceText=raw) {
  const snapshot=snapshotFixture(); snapshot.assets=[];snapshot.takes=[];snapshot.clips=[];snapshot.scripts=[];
  const story=snapshot.entities.find(x=>x.id===ids.story)!; story.content=JSON.stringify({format:'orafo-script-v1',text:sourceText,messages:[]});
  const block='12345678-1234-4234-8234-000000000031', script='12345678-1234-4234-8234-000000000030';
  if(kind!=='entity') snapshot.scripts=[{id:script,entityId:ids.story,revision:9,document:{schemaVersion:1,blocks:[{id:block,kind:'raw',text:sourceText,contentRevision:2},...(kind==='multi'?[{id:'12345678-1234-4234-8234-000000000032',kind:'action',text:'另一个块，保持原样。',contentRevision:4}]:[])],scenes:[]}}] as never;
  const source={kind:kind==='entity'?'entity':'script',id:kind==='entity'?ids.story:script,revision:kind==='entity'?story.revision:9,sha256:hash(kind==='multi'?sourceText+'\n\n另一个块，保持原样。':sourceText)};
  const anchor={sourceKind:source.kind,sourceId:source.id,sourceRevision:source.revision,...(kind==='entity'?{}:{blockId:block,blockRevision:2,blockSHA256:hash(sourceText)}),start:0,end:Array.from(sourceText).length,quote:sourceText,sha256:hash(sourceText)};
  const design={format:'orafo:emotion-design:v1',schemaVersion:1,ownerProjectId:ids.project,ownerBranchId:ids.branch,ownerEntityId:ids.story,source,intent:{audience:'读信的人',context:'安静阅读',medium:'text',primary:['温柔一刀'],secondary:[],aftertaste:'留下余韵',constraints:[]},beats:[{id:beat,title:'邮票背面的信',anchor,event:'收信',choice:'保留',cost:'等待',feeling:'思念'}],reveals:[]};
  snapshot.entities=snapshot.entities.filter(x=>x.id!==note);snapshot.entities.push({id:note,type:'note',title:'创作意图与关键节拍',content:JSON.stringify(design),properties:{tags:['orafo:emotion-design:v1']},revision:3});
  const f=await prepare(page,{snapshot,project:true,savedDraft:''});ledgers.set(page,f.ledger);
  let epoch='1', session=f.session, bootstrapStatus=200, readStatus=200;
  // This test explicitly changes the authority's data epoch. Its new empty
  // draft realm must be registered too; every other read/write remains denied.
  await page.route('**/api/v1/cache/drafts?*',route=>{
    const url=new URL(route.request().url()),query=url.searchParams,kind=query.get('kind');
    if(epoch!=='2'||query.get('dataEpoch')!=='2')return route.fallback();
    const expected=kind==='personal'?['authorityId','dataEpoch','kind']:['authorityId','dataEpoch','kind','projectId','branchId','targetObjectId'];
    const valid=route.request().method()==='GET'&&query.get('authorityId')==='df417fb5-0d37-482d-851f-991adbf98511'&&[...query.keys()].length===expected.length&&expected.every(key=>query.has(key))&&(kind==='personal'||kind==='node'&&query.get('projectId')===ids.project&&query.get('branchId')===ids.branch&&f.snapshot.entities.some(entity=>entity.id===query.get('targetObjectId')));
    if(!valid)return route.fallback();f.ledger.reads.push(url.pathname+url.search);return route.fulfill({json:{draft:null}});
  });
  await page.route(`**/api/v1/projects/${ids.project}*`,route=>{const url=new URL(route.request().url());if(url.pathname!==`/api/v1/projects/${ids.project}` || route.request().method()!=='GET' || readStatus===200)return route.fallback();f.ledger.reads.push(url.pathname+url.search);return route.fulfill({status:readStatus,json:{code:'forbidden',message:'fixture revoked read'}});});
  await page.route('**/api/v1/cache/bootstrap',route=>{f.ledger.reads.push('/api/v1/cache/bootstrap');return route.fulfill({status:bootstrapStatus,json:bootstrapStatus===200?{schemaVersion:1,authorityId:'df417fb5-0d37-482d-851f-991adbf98511',dataEpoch:epoch,accessEpoch:'1',workspaceId:session.workspace.id,actorId:session.user.id,serverTime:'2026-10-25T00:00:00Z'}:{code:'unavailable',message:'test fixture unavailable'}});});
  return {...f,setSession(next:typeof session){session=next;f.setSession(next);},changeEpoch(){epoch='2';},unavailable(){bootstrapStatus=503;},revokeRead(){readStatus=403;},mutateNote(){ const row=f.snapshot.entities.find(x=>x.id===note)!; row.revision++; }};
}
async function open(page:Page) {
  await expect(page.locator('.free-workspace')).toBeVisible();
  const script=page.getByRole('dialog',{name:/^剧本编辑器/});
  if(!await form(page).isVisible()) {
    if(!await script.isVisible()) {await page.getByRole('tab',{name:'工作流',exact:true}).click();await page.getByRole('button',{name:'更多创作入口',exact:true}).click();await page.getByRole('menuitem',{name:'打开剧本',exact:true}).click();}
    await script.getByRole('button',{name:'创作意图',exact:true}).click();
  }
  await expect(form(page).getByLabel('目标受众',{exact:true})).toHaveValue('读信的人');
  if(!await region(page).isVisible())await form(page).getByRole('button',{name:'比较文字修改',exact:true}).click();
  await expect(region(page).getByRole('button',{name:/^(读取比较原文|保留候选并另开比较)$/})).toBeEnabled();
}
async function start(page:Page){await region(page).getByRole('button',{name:'读取比较原文',exact:true}).click();await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue(raw.replace(/\r\n|\r/g,'\n'));}
test.afterEach(async({page},info)=>{await recordLedger({page},info);const l=ledgers.get(page);if(l){expect(l.writes).toEqual([]);expect(l.unhandled).toEqual([]);expect(l.pageErrors).toEqual([]);expect(l.popups).toBe(0);expect(l.externalNavigation).toEqual([]);}});
for(const width of [1280,390,320]) test(`只读比较、定位、关闭刷新保候选 ${width}`,async({page,context})=>{
  await page.setViewportSize({width,height:840});await fixture(page);await context.grantPermissions(['clipboard-read','clipboard-write']);await open(page);await start(page);
  const r=region(page),candidate=r.getByLabel('手输待审候选',{exact:true});await candidate.fill('邮票🎬\n只留给你。\n尾声。');
  await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(r.getByRole('region',{name:'逐字修改差异'})).toContainText('新增');
  await r.getByRole('button',{name:'复制待审候选',exact:true}).click();await expect(r.getByRole('status').filter({hasText:'候选已复制'})).toBeVisible();
  expect(await page.evaluate(()=>navigator.clipboard.readText())).toBe(process.platform==='win32'?'邮票🎬\r\n只留给你。\r\n尾声。':'邮票🎬\n只留给你。\n尾声。');
  await r.getByRole('button',{name:'定位引用原文',exact:true}).click();const located=form(page).getByLabel('用于标记的原文',{exact:true});await expect(located).toBeFocused();expect(await located.evaluate((el:HTMLTextAreaElement)=>el.value.slice(el.selectionStart,el.selectionEnd))).toBe(raw.replace(/\r\n|\r/g,'\n'));
  await r.scrollIntoViewIfNeeded();expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  await page.screenshot({path:`${evidence}/emotion-${width}.png`,fullPage:true});
  await r.getByRole('button',{name:'保留候选并返回剧本',exact:true}).click();await page.getByRole('dialog',{name:/^剧本编辑器/}).getByRole('button',{name:'创作意图',exact:true}).click();
  await form(page).getByRole('button',{name:'比较文字修改',exact:true}).click();await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('邮票🎬\n只留给你。\n尾声。');
  await page.reload();await open(page);await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('邮票🎬\n只留给你。\n尾声。');
});

for (const width of [1280,390,320]) test(`手输保护原句以真实DOM保留raw引用 ${width}`,async({page})=>{
  await page.setViewportSize({width,height:840});const f=await fixture(page);const original=JSON.stringify(f.snapshot);await open(page);await start(page);const r=region(page);
  const phrase=r.getByLabel('填写需要保护的原句',{exact:true});await phrase.fill('🎬\n留给你。');await phrase.press('Tab');await expect(r.getByRole('button',{name:'保护填写的原句',exact:true})).toBeFocused();
  await page.keyboard.press('Enter');await expect(r.getByRole('list',{name:'受保护原文'})).toContainText('🎬');
  const stored=await page.evaluate(()=>Object.keys(localStorage).filter(key=>key.startsWith('orafo:editor-draft:v1:')&&decodeURIComponent(key).includes('emotion-comparison-v1')).map(key=>JSON.parse(localStorage.getItem(key)!)).find(row=>row.value?.protected?.length)?.value);
  expect(stored.protected).toEqual([{start:2,end:9,quote:'🎬\r\n留给你。'}]);expect(stored.base.anchor.quote).toBe(raw);expect(stored.base.anchor.sha256).toBe(hash(raw));expect(stored.candidate).toBe(raw);
  await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(r.getByRole('list',{name:'受保护原文'})).toContainText('保护段未改动');
  const geometry=await r.getByRole('button',{name:'保护填写的原句',exact:true}).evaluate(element=>{const box=element.getBoundingClientRect();return{width:box.width,height:box.height,left:box.left,right:box.right,viewport:innerWidth};});expect(geometry.width).toBeGreaterThanOrEqual(44);expect(geometry.height).toBeGreaterThanOrEqual(44);expect(geometry.left).toBeGreaterThanOrEqual(0);expect(geometry.right).toBeLessThanOrEqual(geometry.viewport);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  await page.screenshot({path:`${evidence}/emotion-protection-${width}.png`,fullPage:true});
  await form(page).getByRole('button',{name:'收起文字修改比较',exact:true}).click();await form(page).getByRole('button',{name:'比较文字修改',exact:true}).click();await expect(region(page).getByLabel('填写需要保护的原句',{exact:true})).toHaveValue('🎬\n留给你。');
  await page.reload();await open(page);await expect(region(page).getByLabel('填写需要保护的原句',{exact:true})).toHaveValue('🎬\n留给你。');await expect(region(page).getByRole('list',{name:'受保护原文'})).toContainText('🎬');expect(JSON.stringify(f.snapshot)).toBe(original);
});

for(const scenario of ['missing','overlapping'] as const)test(`手输保护${scenario}拒绝且保留原句和候选`,async({page})=>{
  await fixture(page,'entity',scenario==='missing'?raw:'哈哈哈🎬');await open(page);await region(page).getByRole('button',{name:'读取比较原文',exact:true}).click();const r=region(page),candidate=r.getByLabel('手输待审候选',{exact:true});await expect(candidate).toBeVisible();await candidate.fill('独立手输候选B🎬');
  const phrase=r.getByLabel('填写需要保护的原句',{exact:true}),query=scenario==='missing'?'不存在的原句':'哈哈';await phrase.fill(query);await r.getByRole('button',{name:'保护填写的原句',exact:true}).click();await expect(r.getByRole('alert')).toContainText(scenario==='missing'?'完全匹配':'多处');await expect(phrase).toHaveValue(query);await expect(candidate).toHaveValue('独立手输候选B🎬');await expect(r.getByRole('list',{name:'受保护原文'})).toHaveCount(0);
  await form(page).getByRole('button',{name:'收起文字修改比较',exact:true}).click();await form(page).getByRole('button',{name:'比较文字修改',exact:true}).click();await expect(region(page).getByLabel('填写需要保护的原句',{exact:true})).toHaveValue(query);await page.reload();await open(page);await expect(region(page).getByLabel('填写需要保护的原句',{exact:true})).toHaveValue(query);await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('独立手输候选B🎬');
});
test('真实Ctrl+A的emoji和混合换行全选映回raw scalar保护引用',async({page})=>{
  await fixture(page);await open(page);await start(page);const r=region(page),box=r.getByLabel('比较引用原文',{exact:true});
  await box.click();await expect(box).toBeFocused();await page.keyboard.press('Control+A');
  expect(await box.evaluate((el:HTMLTextAreaElement)=>[el.selectionStart,el.selectionEnd,el.value.slice(el.selectionStart,el.selectionEnd)])).toEqual([0,raw.replace(/\r\n|\r/g,'\n').length,raw.replace(/\r\n|\r/g,'\n')]);
  await r.getByRole('button',{name:'保护当前原文选段',exact:true}).click();
  const savedRange=()=>page.evaluate(()=>Object.keys(localStorage).filter(k=>k.startsWith('orafo:editor-draft:v1:')&&decodeURIComponent(k).includes('emotion-comparison-v1')).map(k=>JSON.parse(localStorage.getItem(k)!)).find(x=>x.value?.protected?.length)?.value.protected[0]);
  expect(await savedRange()).toEqual({start:0,end:Array.from(raw).length,quote:raw});
  await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(r.getByRole('list',{name:'受保护原文'})).toContainText('保护段未改动');
  const candidate=r.getByLabel('手输待审候选',{exact:true});await candidate.fill('临时手输修改B');await candidate.fill('邮票🎬\n留给你。\n尾声。');
  // Filling the already-identical displayed LF value is not an edit event.
  // These real DOM edits explicitly replace the prior raw CR/LF candidate.
  await expect.poll(()=>page.evaluate(()=>Object.keys(localStorage).filter(key=>key.startsWith('orafo:editor-draft:v1:')&&decodeURIComponent(key).includes('emotion-comparison-v1')).map(key=>JSON.parse(localStorage.getItem(key)!)).find(row=>row.value?.protected?.length)?.value.candidate)).toBe('邮票🎬\n留给你。\n尾声。');
  await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(r.getByRole('list',{name:'受保护原文'})).toContainText('保护段已改动');
  await r.getByRole('button',{name:'复制待审候选',exact:true}).click();await expect(r.getByRole('alert')).toContainText('受保护');await expect(r.getByRole('alert')).toContainText('换行差异');await expect(r.getByRole('region',{name:'逐字修改差异'})).toContainText('␍␊');
});
test('来源撤回或权限失败不给复制回执，刷新不显示旧本机候选',async({page,context})=>{
  const f=await fixture(page);await context.grantPermissions(['clipboard-read','clipboard-write']);await open(page);await start(page);await region(page).getByLabel('手输待审候选',{exact:true}).fill('读取撤权前的本机候选');await region(page).getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(region(page).getByRole('region',{name:'逐字修改差异'})).toBeVisible();
  await page.evaluate(()=>navigator.clipboard.writeText('来源撤回用例自有原值'));const originalEntities=f.snapshot.entities;f.snapshot.entities=f.snapshot.entities.filter(entity=>entity.id!==ids.story);
  await region(page).getByRole('button',{name:'复制待审候选',exact:true}).click();await expect(region(page).getByRole('alert')).toContainText('当前作品对象已变化');await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('读取撤权前的本机候选');expect(await page.evaluate(()=>navigator.clipboard.readText())).toBe('来源撤回用例自有原值');
  f.snapshot.entities=originalEntities;await region(page).getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(region(page).getByRole('region',{name:'逐字修改差异'})).toBeVisible();f.revokeRead();
  await region(page).getByRole('button',{name:'复制待审候选',exact:true}).click();await expect(region(page).getByRole('alert')).toContainText('fixture revoked read');await expect(region(page).getByRole('status').filter({hasText:'候选已复制'})).toHaveCount(0);await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('读取撤权前的本机候选');
  await form(page).getByRole('button',{name:'收起文字修改比较',exact:true}).click();await form(page).getByRole('button',{name:'比较文字修改',exact:true}).click();await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveCount(0);
});
test('本机配额失败后收起和返回仍保留本页候选，明确提示未持久保存',async({page})=>{
  await fixture(page);await open(page);await start(page);await page.evaluate(()=>{const original=Storage.prototype.setItem;Storage.prototype.setItem=function(key,value){if(decodeURIComponent(key).includes('emotion-comparison-v1'))throw new DOMException('fixture quota','QuotaExceededError');return original.call(this,key,value);};});
  await region(page).getByLabel('手输待审候选',{exact:true}).fill('配额失败仍应保留的候选B');await expect(region(page).getByRole('alert')).toContainText('本机草稿尚未保存');
  await form(page).getByRole('button',{name:'收起文字修改比较',exact:true}).click();await form(page).getByRole('button',{name:'比较文字修改',exact:true}).click();await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('配额失败仍应保留的候选B');
});
test('超限输入不截断，失败和收起后原样保留',async({page})=>{
  await fixture(page);await open(page);await start(page);const r=region(page),value='甲'.repeat(4001);await r.getByLabel('手输待审候选',{exact:true}).fill(value);
  await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(r.getByRole('alert')).toContainText('4,000');await expect(r.getByLabel('手输待审候选',{exact:true})).toHaveValue(value);
  await form(page).getByRole('button',{name:'收起文字修改比较',exact:true}).click();await form(page).getByRole('button',{name:'比较文字修改',exact:true}).click();await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue(value);
});
test('其他窗口更新原note后旧比较拒绝，候选保留且0写',async({page})=>{
  const f=await fixture(page);await open(page);await start(page);await region(page).getByLabel('手输待审候选',{exact:true}).fill('原窗口候选');f.mutateNote();
  await region(page).getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(region(page).getByRole('alert')).toContainText('已更新');await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('原窗口候选');
});
for(const kind of ['raw','multi'] as const) test(`真实普通App读取稳定ScriptDocument块 ${kind}`,async({page})=>{
  await fixture(page,kind);await open(page);await start(page);await region(page).getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(region(page).getByRole('region',{name:'逐字修改差异'})).toContainText('逐字一致');
  if(kind==='multi')await expect(region(page)).toContainText('多块文稿仅按此稳定块只读比较');
});
test('等待读取期间后来输入不被结果或另开比较吞掉，关闭后旧结果不复活',async({page})=>{
  const f=await fixture(page);await open(page);await start(page);const r=region(page),input=r.getByLabel('手输待审候选',{exact:true});await input.fill('候选A');
  let gate=f.delayNextSnapshot();await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await gate.started;await input.fill('后来输入B');gate.release();await gate.completed;await expect(r).toHaveAttribute('aria-busy','false');await expect(input).toHaveValue('后来输入B');await expect(r.getByRole('region',{name:'逐字修改差异'})).toHaveCount(0);
  gate=f.delayNextSnapshot();await r.getByRole('button',{name:'保留候选并另开比较',exact:true}).click();await gate.started;await input.fill('等待另开时的C');gate.release();await gate.completed;await expect(r).toHaveAttribute('aria-busy','false');await expect(input).toHaveValue('等待另开时的C');
  gate=f.delayNextSnapshot();await r.getByRole('button',{name:'比较当前修改',exact:true}).click();await gate.started;await form(page).getByRole('button',{name:'收起文字修改比较',exact:true}).click();gate.release();await gate.completed;await form(page).getByRole('button',{name:'比较文字修改',exact:true}).click();await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('等待另开时的C');await expect(region(page).getByRole('region',{name:'逐字修改差异'})).toHaveCount(0);
});
test('已核realm变更封旧操作，新的realm不读旧候选',async({page})=>{
  const f=await fixture(page);await open(page);await start(page);await region(page).getByLabel('手输待审候选',{exact:true}).fill('仅属于原服务代次');f.changeEpoch();
  await region(page).getByRole('button',{name:'比较当前修改',exact:true}).click();await expect(region(page).getByRole('alert')).toContainText('代次已变化');await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('仅属于原服务代次');
  await page.reload();await open(page);await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveCount(0);
});
test('无法核对realm时不显示旧候选且不偷偷发送',async({page})=>{
  const f=await fixture(page);await open(page);await start(page);await region(page).getByLabel('手输待审候选',{exact:true}).fill('未知服务时不显示');f.unavailable();await page.reload();
  await expect(page.locator('.free-workspace')).toBeVisible();
  if(!await form(page).isVisible()){await page.getByRole('tab',{name:'工作流',exact:true}).click();await page.getByRole('button',{name:'更多创作入口',exact:true}).click();await page.getByRole('menuitem',{name:'打开剧本',exact:true}).click();await page.getByRole('dialog',{name:/^剧本编辑器/}).getByRole('button',{name:'创作意图',exact:true}).click();}
  await form(page).getByRole('button',{name:'比较文字修改',exact:true}).click();
  await expect(region(page)).toContainText('当前数据服务尚未核对');await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveCount(0);
});
test('两个真实窗口的候选分别保留，恢复不写原note或正文',async({page,context})=>{
  await fixture(page);await open(page);const other=await context.newPage();await fixture(other);await open(other);await start(page);await start(other);
  await region(page).getByLabel('手输待审候选',{exact:true}).fill('原窗口A待审稿');await region(other).getByLabel('手输待审候选',{exact:true}).fill('另一窗口B待审稿');
  await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('原窗口A待审稿');await page.reload();await open(page);await expect(region(page)).toContainText('份窗口草稿');
  await region(page).getByText(/另有.*份窗口草稿/).click();await region(page).getByRole('button',{name:'恢复这份草稿',exact:true}).first().click();await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('原窗口A待审稿');
  await other.waitForLoadState('networkidle');const l=ledgers.get(other)!;expect(l.writes).toEqual([]);expect(l.unhandled).toEqual([]);expect(l.pageErrors).toEqual([]);await other.close();
});
test('第二真实窗口原生通知A到B再回A，迟到比较不串账号且原A候选恢复',async({page,context})=>{
  const f=await fixture(page);await open(page);await start(page);await region(page).getByLabel('手输待审候选',{exact:true}).fill('A私有未保存候选');
  const other=await context.newPage(),notifier=await fixture(other);
  await page.evaluate(()=>{const notices:unknown[]=[];Object.assign(window,{__emotionStorageNotices:notices});window.addEventListener('storage',event=>{if(event.key==='orafo:session-change:v1')notices.push({trusted:event.isTrusted,key:event.key,value:JSON.parse(event.newValue!)});});});
  const gate=f.delayNextSnapshot();await region(page).getByRole('button',{name:'比较当前修改',exact:true}).click();await gate.started;
  const original=f.session,b={...original,user:{...original.user,id:'db417fb5-0d37-482d-851f-991adbf98511',name:'B比较账号'},csrfToken:'comparison-B'};
  let nextSession=page.waitForResponse(async response=>response.url().endsWith('/auth/session') && (await response.json()).user?.id===b.user.id);
  f.setSession(b);notifier.setSession(b);await other.evaluate(()=>localStorage.setItem('orafo:session-change:v1',JSON.stringify({version:1,source:'comparison-other-account-window',nonce:crypto.randomUUID()})));await nextSession;await page.evaluate(()=>new Promise<void>(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>done()))));
  await open(page);await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveCount(0);await start(page);await region(page).getByLabel('手输待审候选',{exact:true}).fill('B自己的候选');
  nextSession=page.waitForResponse(async response=>response.url().endsWith('/auth/session') && (await response.json()).user?.id===original.user.id);
  const returning={...original,csrfToken:'comparison-A-new-CSRF'};f.setSession(returning);notifier.setSession(returning);await other.evaluate(()=>localStorage.setItem('orafo:session-change:v1',JSON.stringify({version:1,source:'comparison-return-A-window',nonce:crypto.randomUUID()})));await nextSession;await page.evaluate(()=>new Promise<void>(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>done()))));
  await open(page);await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('A私有未保存候选');
  gate.release();await gate.completed;await page.waitForLoadState('networkidle');await expect(region(page).getByRole('region',{name:'逐字修改差异'})).toHaveCount(0);await expect(region(page).getByLabel('手输待审候选',{exact:true})).toHaveValue('A私有未保存候选');
  const notices=await page.evaluate(()=>(window as unknown as {__emotionStorageNotices:{trusted:boolean}[]}).__emotionStorageNotices);expect(notices).toHaveLength(2);expect(notices.every(notice=>notice.trusted)).toBe(true);
  await other.waitForLoadState('networkidle');expect(notifier.ledger.writes).toEqual([]);expect(notifier.ledger.unhandled).toEqual([]);expect(notifier.ledger.pageErrors).toEqual([]);expect(notifier.ledger.popups).toBe(0);expect(notifier.ledger.externalNavigation).toEqual([]);
  await mkdir(evidence,{recursive:true});await writeFile(`${evidence}/native-account-notices.json`,JSON.stringify({notices,notifier: notifier.ledger},null,2));await other.close();
});
