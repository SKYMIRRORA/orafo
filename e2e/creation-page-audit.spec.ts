import { mkdir, readFile } from 'node:fs/promises';
import { execFileSync } from 'node:child_process';
import { expect, test, type Page } from '@playwright/test';
import { prepare, ids, recordLedger, evidence } from './help-test-fixtures';
import { snapshotFixture } from '../web/lib/orafo/fixtures';
import { createHash } from 'node:crypto';

const scriptText = '# 故事大纲\r\n\r\n🎬原句 A+B 保留。\r\n\r\n# 分集剧本\r\n\r\n' + '夜航的细节保持。\r\n'.repeat(100) + '第二处 A+B。';
const ledgers = new WeakMap<Page,Awaited<ReturnType<typeof prepare>>['ledger']>();
let syntheticVideo: Buffer | undefined;
async function syntheticMovie(_page: Page) {
 if (syntheticVideo) return syntheticVideo;
 // Only generated bars with indexed keyframes; no user's media or model is involved.
 await mkdir(evidence,{recursive:true});const file=`${evidence}/synthetic-review.mp4`;
 execFileSync(process.env.ORAFO_MEDIA_REVIEW_FFMPEG ?? 'ffmpeg',['-nostdin','-v','error','-y','-f','lavfi','-i','testsrc2=size=160x90:rate=20','-t','2','-c:v','libx264','-pix_fmt','yuv420p','-g','10','-an','-movflags','+faststart',file],{windowsHide:true});
 syntheticVideo=await readFile(file);return syntheticVideo;
}
async function setup(page:Page) {
 const snapshot=snapshotFixture();snapshot.assets=[];snapshot.takes=[];
 snapshot.entities.find(entity=>entity.id===ids.story)!.content=JSON.stringify({format:'orafo-script-v1',text:scriptText,messages:[]});
 const track='bf000000-0000-4000-8000-000000000001';
 snapshot.tracks=[{id:track,kind:'video',name:'画面',revision:1}];
 snapshot.clips=Array.from({length:60},(_,index)=>({id:`bf000000-0000-4000-8000-${String(index+100).padStart(12,'0')}`,entityId:ids.shot1,trackId:track,kind:'placeholder',revision:1,startTick:index*10000,durationTick:10000,sourceInTick:0,volume:1,timebase:1000}));
 const f=await prepare(page,{snapshot,project:true,savedDraft:''});ledgers.set(page,f.ledger);return f;
}
async function openScript(page:Page) {
 await page.getByRole('tab',{name:'工作流',exact:true}).click();
 await page.getByRole('button',{name:'更多创作入口',exact:true}).click();
 await page.getByRole('menuitem',{name:'打开剧本',exact:true}).click();
 const editor=page.getByRole('dialog',{name:/^剧本编辑器/});await expect(editor).toBeVisible();return editor;
}
for(const transition of ['leave','ABA'] as const)test(`合入上传文字${transition}：原件读取迟到不在切页后创建节点或写命令`,async({page})=>{
 const f=await setup(page);await page.getByRole('tab',{name:'工作流',exact:true}).click();const before=await page.locator('.free-workspace [data-node]').evaluateAll(nodes=>nodes.map(node=>node.getAttribute('data-node')).sort());
 await page.evaluate(()=>{const read=File.prototype.text;(window as any).__uploadReadStarted=false;File.prototype.text=async function(){const value=await read.call(this);if(this.name==='late-text.md'){(window as any).__uploadReadStarted=true;await new Promise<void>(resolve=>{(window as any).__releaseUploadText=resolve;});(window as any).__uploadReadReleased=true;}return value;};});
 await page.getByRole('button',{name:'添加节点',exact:true}).click();const chooser=page.waitForEvent('filechooser');await page.getByRole('menuitem',{name:'上传',exact:true}).click();await(await chooser).setFiles({name:'late-text.md',mimeType:'text/plain',buffer:Buffer.from('保持原始文字\r\n不创建迟到节点。')});await expect.poll(()=>page.evaluate(()=>(window as any).__uploadReadStarted)).toBe(true);
 await page.evaluate(()=>{location.hash='#home';});await expect(page.getByRole('textbox',{name:'你的创作想法',exact:true})).toBeVisible();if(transition==='ABA'){await page.evaluate(id=>{location.hash=`#editor/${id}`;},ids.project);await page.getByRole('tab',{name:'工作流',exact:true}).click();}
 await page.evaluate(()=>(window as any).__releaseUploadText());await expect.poll(()=>page.evaluate(()=>(window as any).__uploadReadReleased)).toBe(true);await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));await expect(page.getByText('文字已放进文本节点',{exact:true})).toHaveCount(0);expect(f.ledger.writes).toEqual([]);
 if(transition==='leave'){await page.evaluate(id=>{location.hash=`#editor/${id}`;},ids.project);await page.getByRole('tab',{name:'工作流',exact:true}).click();}expect(await page.locator('.free-workspace [data-node]').evaluateAll(nodes=>nodes.map(node=>node.getAttribute('data-node')).sort())).toEqual(before);
});
async function noOverflow(page:Page,selector:string) {
 expect(await page.locator(selector).evaluate(element=>element.getBoundingClientRect().width)).toBeLessThanOrEqual(page.viewportSize()!.width+1);
 expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize()!.width+1);
}
test.afterEach(async({page},info)=>{await recordLedger({page},info);const ledger=ledgers.get(page);if(ledger){expect(ledger.writes).toEqual([]);expect(ledger.unhandled).toEqual([]);expect(ledger.pageErrors).toEqual([]);}});

for(const width of [1440,390,320]) test(`创作导航${width}：原稿查找、三百章检索与时间线精确选择不写数据`,async({page})=>{
 await page.setViewportSize({width,height:900});await setup(page);const editor=await openScript(page);
 await page.evaluate(()=>{const original=Element.prototype.scrollIntoView;(window as any).__scriptFindScroll=[];Element.prototype.scrollIntoView=function(options){if(this.id.startsWith('script-heading-'))(window as any).__scriptFindScroll.push(this.id);original.call(this,options);};});
 await editor.getByRole('button',{name:'在文稿中查找',exact:true}).click();await editor.getByRole('textbox',{name:'查找文稿内容',exact:true}).fill('A+B');await editor.getByRole('button',{name:'下一处匹配',exact:true}).click();
 await expect(editor.locator('.script-editor-find')).toContainText('1 / 2');await expect(editor.locator('#script-heading-2')).toContainText('原句 A+B');await expect.poll(()=>page.evaluate(()=>(window as any).__scriptFindScroll.at(-1))).toBe('script-heading-2');
 await editor.getByRole('button',{name:'下一处匹配',exact:true}).click();await expect(editor.locator('.script-editor-find')).toContainText('2 / 2');await expect(editor.locator('#script-heading-6')).toContainText('第二处 A+B');await expect.poll(()=>page.evaluate(()=>(window as any).__scriptFindScroll.at(-1))).toBe('script-heading-6');await expect(editor.locator('.script-find-notice')).toContainText('已定位到所在段落');
 await editor.getByRole('button',{name:'关闭查找',exact:true}).click();await editor.getByRole('button',{name:'编辑文稿',exact:true}).click();
 const manuscript=editor.getByRole('textbox',{name:'编辑完整剧本文稿',exact:true});
 await manuscript.evaluate((node:HTMLTextAreaElement)=>{node.focus();node.setSelectionRange(5,9);});await editor.getByRole('button',{name:'在文稿中查找',exact:true}).click();await editor.getByRole('textbox',{name:'查找文稿内容',exact:true}).fill('A+B');await editor.getByRole('button',{name:'下一处匹配',exact:true}).click();
 expect(await manuscript.evaluate((node:HTMLTextAreaElement)=>node.value.slice(node.selectionStart,node.selectionEnd))).toBe('A+B');
 await editor.getByRole('button',{name:'下一处匹配',exact:true}).click();expect(await manuscript.evaluate((node:HTMLTextAreaElement)=>node.value.slice(node.selectionStart,node.selectionEnd))).toBe('A+B');expect(await manuscript.inputValue()).toBe(scriptText.replace(/\r\n/g,'\n'));await editor.getByRole('button',{name:'关闭查找',exact:true}).click();expect(await manuscript.evaluate((node:HTMLTextAreaElement)=>[node.selectionStart,node.selectionEnd])).toEqual([5,9]);
 await noOverflow(page,'.script-editor-dialog');await mkdir(evidence,{recursive:true});await page.screenshot({path:`${evidence}/script-${width}.png`});
 await editor.getByRole('button',{name:'小说改编',exact:true}).click();const novel=page.getByRole('dialog',{name:'小说改编工作区',exact:true});
 expect(await novel.locator('.novel-topbar h1').evaluate(element=>element.getBoundingClientRect().height <= parseFloat(getComputedStyle(element).lineHeight)+1)).toBe(true);
 await novel.getByRole('button',{name:'粘贴原著',exact:true}).click();await novel.getByLabel('小说名称',{exact:true}).fill('导航测试原著');
 const source=Array.from({length:300},(_,index)=>`第${index+1}章 夜航${index+1}\n第${index+1}章原文保持。`).join('\n\n');await novel.getByLabel('粘贴原著全文',{exact:true}).fill(source);await novel.getByRole('button',{name:'预览章节',exact:true}).click();
 const query=novel.getByRole('searchbox',{name:'按目录序号或名称查找章节',exact:true});await query.fill('夜航299');await expect(novel.locator('.novel-chapters button')).toHaveCount(1);await novel.locator('.novel-chapters button').click();await expect(novel.locator('.novel-chapter-reader h3')).toContainText('夜航299');
 await query.fill('不存在');await expect(novel.locator('.novel-chapters')).toContainText('没有匹配章节');await expect(novel.locator('.novel-chapter-reader h3')).toContainText('夜航299');await noOverflow(page,'.novel-workspace-dialog');await page.screenshot({path:`${evidence}/novel-${width}.png`});
 await novel.getByRole('button',{name:'返回画布',exact:true}).click();await editor.getByRole('button',{name:'返回画布',exact:true}).click();await page.getByRole('button',{name:'预览',exact:true}).click();
 const timeline=page.getByRole('region',{name:'时间线',exact:true});await expect(timeline).toBeVisible();await timeline.getByRole('combobox',{name:'时间轴缩放',exact:true}).selectOption('8');
 await timeline.getByRole('searchbox',{name:'查找时间线片段或字幕',exact:true}).fill('bf000000-0000-4000-8000-000000000159');
 const picker=timeline.getByRole('combobox',{name:'定位时间线片段或字幕',exact:true});await expect(picker.locator('option')).toHaveCount(2);await picker.selectOption('picture:bf000000-0000-4000-8000-000000000159');
 await expect(timeline.getByRole('spinbutton',{name:'播放头秒数',exact:true})).toHaveValue('590');await expect(timeline.locator('[data-timeline-usage="bf000000-0000-4000-8000-000000000159"]')).toHaveAttribute('aria-pressed','true');
 await noOverflow(page,'.film-timeline');await page.screenshot({path:`${evidence}/timeline-${width}.png`});
});

for(const width of [1440,390,320]) test(`创作目录${width}：坏图保入口与技能空结果一键恢复`,async({page})=>{
 await page.setViewportSize({width,height:900});await page.route('**/images/**',route=>route.abort('failed'));
 const f=await prepare(page,{listedProject:true,startPath:'/#home'});ledgers.set(page,f.ledger);
 await page.locator('.home-discover-toggle').click();await expect(page.locator('.resilient-image-fallback').first()).toBeVisible();
 await expect(page.getByRole('button',{name:'开始创作',exact:true})).toBeVisible();await noOverflow(page,'.new-studio-home');
 await page.goto('/#skills');await page.getByRole('searchbox',{name:'搜索创作技能',exact:true}).fill('肯定不存在的技能关键词');
 await expect(page.getByRole('heading',{name:'没有匹配的技能',exact:true})).toBeVisible();await page.getByRole('button',{name:'查看全部技能',exact:true}).click();
 await expect(page.getByRole('searchbox',{name:'搜索创作技能',exact:true})).toHaveValue('');await expect(page.locator('.skill-library .skill-row').first()).toBeVisible();
 await expect(page.locator('.skill-library .resilient-image-fallback').first()).toBeVisible();await noOverflow(page,'.skill-library');await mkdir(evidence,{recursive:true});await page.screenshot({path:`${evidence}/skills-${width}.png`});
});

test('未挂画布的历史素材打开同窗预览，原候选不采用',async({page})=>{
 await page.setViewportSize({width:390,height:900});const f=await setup(page);
 const asset='cf000000-0000-4000-8000-000000000001',take='cf000000-0000-4000-8000-000000000002';
 f.snapshot.assets.push({id:asset,mimeType:'image/png'});f.snapshot.takes.push({id:take,entityId:ids.hidden,assetId:asset,selected:false,revision:1});
 await page.route(`**/api/v1/assets/${asset}/file*`,route=>{f.ledger.reads.push(new URL(route.request().url()).pathname);return route.fulfill({contentType:'image/png',body:Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLbtAAAAABJRU5ErkJggg==','base64')});});
 await page.getByRole('tab',{name:'工作流',exact:true}).click();await page.getByRole('button',{name:'生成历史',exact:true}).click();
 const history=page.getByRole('dialog',{name:'生成历史',exact:true});await history.getByRole('button',{name:/未摆放的图.*未挂到画布节点/}).click();
 const preview=history.getByRole('region',{name:'未挂载素材预览',exact:true});await expect(preview).toBeVisible();await expect(preview).toContainText('预览不会采用或新建节点');await expect(preview.locator('img')).toBeVisible();
 expect(f.snapshot.takes.find(row=>row.id===take)?.selected).toBe(false);await noOverflow(page,'.generation-history-dialog');
});

async function automationSetup(page:Page,options:{lost?:boolean;changedQuote?:boolean}={}){
 const f=await setup(page);f.snapshot.referenceBindings=[];f.snapshot.relations=[];
 const admitted:Record<string,any>[]=[],quotes:Record<string,any>[]=[],reads:string[]=[];let unknown=false,quoteChanged=false,invalidStop=false;
 await page.route('**/api/v1/runtime/capabilities',route=>route.fulfill({json:{capabilities:[{id:'image.generate',available:true,model:'image-01'}]}}));
 await page.route('**/api/v1/billing/quote',async route=>{
  expect(route.request().method()).toBe('POST');const body=route.request().postDataJSON();quotes.push(body);
  const calls=body.items.reduce((total:number,item:{calls:number})=>total+item.calls,0),perCall=quoteChanged?30:25;
  await route.fulfill({json:{version:'api-cost-2026-10-19',credits:calls*perCall,estimate:false,lines:[{sku:'image.01',model:'image-01',calls,perCall,credits:calls*perCall}]}});
 });
 const canonical=(value:any):string=>value===null||typeof value!=='object'?JSON.stringify(value):Array.isArray(value)?`[${value.map(canonical).join(',')}]`:`{${Object.keys(value).sort().map(key=>`${JSON.stringify(key)}:${canonical(value[key])}`).join(',')}}`;
 const rows=()=>admitted.flatMap(body=>body.items.map((item:any,index:number)=>({id:item.id,scope:{projectId:ids.project,branchId:ids.branch,objectIds:[body.targetObjectId]},modality:'image',planRevision:1,goal:item.goal,size:item.size,referenceAssetIds:item.referenceAssetIds??[],referenceFence:item.referenceFence,imageCapabilityId:item.imageCapabilityId,state:unknown&&index===0?'waiting_external':'queued',createdAt:'2026-10-28T00:00:00Z',updatedAt:'2026-10-28T00:00:00Z'})));
 await page.route('**/api/v1/runtime/image-batches**',async route=>{
  const request=route.request(),url=new URL(request.url());
  if(request.method()==='POST'){const body=request.postDataJSON();expect(body.items.length).toBeGreaterThanOrEqual(2);expect(body.items.length).toBeLessThanOrEqual(4);expect(body.expectedQuote.credits).toBe(body.items.length*25);expect(admitted).toHaveLength(0);admitted.push(body);if(options.lost)return route.abort('failed');}
  else{expect(request.method()).toBe('GET');reads.push(url.pathname);expect(url.searchParams.get('projectId')).toBe(ids.project);expect(url.searchParams.get('branchId')).toBe(ids.branch);}
  const body=admitted.find(row=>request.method()==='POST'||url.pathname.endsWith(row.batchId));expect(body).toBeTruthy();
  await route.fulfill({json:{schemaVersion:1,batchId:body.batchId,requestDigest:createHash('sha256').update(canonical(body)).digest('hex'),state:'accepted',request:body,quote:body.expectedQuote,children:body.items.map((item:any,ordinal:number)=>({ordinal,runId:item.id,operationId:`${item.id}-step-0001`}))}});
 });
 await page.route('**/api/v1/runtime/runs**',async route=>{
  expect(route.request().method()).toBe('GET');const url=new URL(route.request().url());reads.push(url.pathname);
  if(url.pathname==='/api/v1/runtime/runs')return route.fulfill({json:{runs:rows()}});
  const row=rows().find(item=>url.pathname.endsWith(item.id));expect(row).toBeTruthy();return route.fulfill({json:invalidStop?{...row,modality:'text',goal:'其他原文',scope:{...row!.scope,objectIds:[row!.scope.objectIds[0],ids.char1]}}:row});
 });
 await page.reload();return{f,admitted,quotes,reads,setUnknown:()=>{unknown=true;},setChangedQuote:()=>{quoteChanged=true;},setInvalidStop:()=>{invalidStop=true;}};
}
async function openAutomation(page:Page){
 await page.getByRole('button',{name:'创作助手全局设置',exact:true}).click();await page.getByRole('button',{name:'准备自动出图计划',exact:true}).click();const dialog=page.getByRole('dialog',{name:'有界自动出图计划',exact:true});await expect(dialog).toBeVisible();return dialog;
}
for(const width of [1440,390,320])test(`有界自动${width}：完整报价后单批四张，未知暂停且刷新仅原编号GET`,async({page})=>{
 await page.setViewportSize({width,height:900});const h=await automationSetup(page);let dialog=await openAutomation(page);
 await dialog.getByRole('combobox',{name:'自动出图目标',exact:true}).selectOption(ids.shot2);await dialog.getByRole('combobox',{name:'自动出图张数',exact:true}).selectOption('4');await dialog.getByRole('button',{name:'保存材料并读取完整报价',exact:true}).click();
 await expect(dialog.getByRole('heading',{name:'完整计划待批准',exact:true})).toBeVisible();await expect(dialog).toContainText('完整报价 100 积分');expect(h.admitted).toHaveLength(0);await expect(dialog.getByRole('button',{name:'批准总报价并自动出图',exact:true})).toBeDisabled();
 await dialog.getByRole('checkbox').check();await dialog.getByRole('button',{name:'批准总报价并自动出图',exact:true}).click();await expect(dialog.getByRole('button',{name:'只核对原批次与子任务',exact:true})).toBeEnabled();await expect(dialog).toContainText('原批次执行与自动核对中');expect(h.admitted).toHaveLength(1);const batch=h.admitted[0];expect(new Set(batch.items.map((item:any)=>item.id)).size).toBe(4);expect(batch.items[0].referenceFence.target.entityId).toBe(ids.shot2);
 h.setUnknown();await dialog.getByRole('button',{name:'只核对原批次与子任务',exact:true}).click();await expect(dialog.getByRole('heading',{name:'已暂停，需核对原任务',exact:true})).toBeVisible();await expect(dialog.getByRole('button',{name:/重新准备/})).toHaveCount(0);await noOverflow(page,'.bounded-automation-dialog');await page.screenshot({path:`${evidence}/automation-${width}.png`});
 await page.reload();dialog=await openAutomation(page);await expect(dialog.getByRole('heading',{name:'已暂停，需核对原任务',exact:true})).toBeVisible();await dialog.getByRole('button',{name:'只核对原批次与子任务',exact:true}).click();expect(h.admitted).toHaveLength(1);expect(h.reads.filter(path=>path.endsWith(batch.batchId)).length).toBeGreaterThan(0);expect(h.f.snapshot.takes).toEqual([]);
});
for(const issue of ['lost','changedQuote'] as const)test(`有界自动${issue}：丢响应不重POST，变价不派发`,async({page})=>{
 const h=await automationSetup(page,{[issue]:true});let dialog=await openAutomation(page);await dialog.getByRole('combobox',{name:'自动出图目标',exact:true}).selectOption(ids.shot2);await dialog.getByRole('button',{name:'保存材料并读取完整报价',exact:true}).click();await expect(dialog.getByRole('heading',{name:'完整计划待批准',exact:true})).toBeVisible();if(issue==='changedQuote')h.setChangedQuote();await dialog.getByRole('checkbox').check();await dialog.getByRole('button',{name:'批准总报价并自动出图',exact:true}).click();
 await expect(dialog.getByRole('heading',{name:issue==='lost'?'已暂停，需核对原任务':'本批确认未派发',exact:true})).toBeVisible();expect(h.admitted).toHaveLength(issue==='lost'?1:0);
 if(issue==='lost'){const batch=h.admitted[0];await page.reload();dialog=await openAutomation(page);await expect(dialog.getByRole('heading',{name:'已暂停，需核对原任务',exact:true})).toBeVisible();await dialog.getByRole('button',{name:'只核对原批次与子任务',exact:true}).click();await expect(dialog).toContainText('原批次执行与自动核对中');expect(h.admitted).toHaveLength(1);expect(h.reads).toContain(`/api/v1/runtime/image-batches/${batch.batchId}`);}
 else await expect(dialog).toContainText('完整总报价已变化');
});
test('有界自动停止前逐项核对原Run，异常范围不给取消写请求',async({page})=>{
 const h=await automationSetup(page),dialog=await openAutomation(page);await dialog.getByRole('combobox',{name:'自动出图目标',exact:true}).selectOption(ids.shot2);await dialog.getByRole('button',{name:'保存材料并读取完整报价',exact:true}).click();await expect(dialog.getByRole('heading',{name:'完整计划待批准',exact:true})).toBeVisible();await dialog.getByRole('checkbox').check();await dialog.getByRole('button',{name:'批准总报价并自动出图',exact:true}).click();await expect(dialog.getByRole('button',{name:'停止本批已知运行',exact:true})).toBeEnabled();h.setInvalidStop();await dialog.getByRole('button',{name:'停止本批已知运行',exact:true}).click();await expect(dialog.getByRole('alert')).toContainText('没有发送停止操作');expect(h.admitted).toHaveLength(1);
});

for (const width of [1440,390,320]) for (const tool of ['video-smoothing','ugc-lipsync'] as const) test(`媒体审阅${tool}-${width}：原件预览与原回执候选同步播放保持只读`,async({page})=>{
 const bytes=await syntheticMovie(page);await page.setViewportSize({width,height:900});const f=await setup(page);
 const sourceId='df000000-0000-4000-8000-000000000001',candidateId='df000000-0000-4000-8000-000000000002',audioId='df000000-0000-4000-8000-000000000003',operationId='df000000-0000-4000-8000-000000000004';
 f.snapshot.assets.push({id:sourceId,mimeType:'video/mp4',name:'同名片段.mp4',width:160,height:90,durationMs:2000},{id:candidateId,mimeType:'video/mp4',name:'同名片段.mp4',width:160,height:90,durationMs:2000},{id:audioId,mimeType:'audio/wav',name:'原口播.wav',durationMs:2000});
 for(const [index,asset] of [sourceId,candidateId,audioId].entries())f.snapshot.takes.push({id:`df000000-0000-4000-8000-${String(index+10).padStart(12,'0')}`,entityId:ids.shot1,assetId:asset,selected:false,revision:1});
 const wav=Buffer.alloc(44+64000);wav.write('RIFF');wav.writeUInt32LE(wav.length-8,4);wav.write('WAVEfmt ',8);wav.writeUInt32LE(16,16);wav.writeUInt16LE(1,20);wav.writeUInt16LE(1,22);wav.writeUInt32LE(16000,24);wav.writeUInt32LE(32000,28);wav.writeUInt16LE(2,32);wav.writeUInt16LE(16,34);wav.write('data',36);wav.writeUInt32LE(64000,40);
 for(const assetId of [sourceId,candidateId,audioId])await page.route(`**/api/v1/assets/${assetId}/file*`,route=>{f.ledger.reads.push(new URL(route.request().url()).pathname);const body=assetId===audioId?wav:bytes,contentType=assetId===audioId?'audio/wav':'video/mp4',range=/bytes=(\d+)-(\d*)/.exec(route.request().headers().range ?? ''); if(range){const start=Number(range[1]),end=range[2]?Math.min(Number(range[2]),body.length-1):body.length-1;return route.fulfill({status:206,contentType,headers:{'accept-ranges':'bytes','content-range':`bytes ${start}-${end}/${body.length}`},body:body.subarray(start,end+1)});}return route.fulfill({contentType,headers:{'accept-ranges':'bytes'},body});});
 await page.route('**/api/v1/ugc-lipsync/capabilities',route=>{f.ledger.reads.push('/api/v1/ugc-lipsync/capabilities');return route.fulfill({json:{available:false,reason:'合成媒体只读审阅夹具',engine:'fixture',execution:'local-media-operation',limits:{maxDurationMs:10000,maxInputPixels:921600}}});});
 await page.goto(`/#tools/${tool}`);
 if(tool==='video-smoothing'){
  await page.getByRole('combobox',{name:'所属工程',exact:true}).selectOption(ids.project);await page.getByRole('combobox',{name:'视频原件',exact:true}).selectOption(sourceId);const source=page.getByRole('region',{name:'选中原视频预览',exact:true});await expect(source).toContainText(sourceId);await expect(source).toContainText('同名片段.mp4');
 }else{
  await page.getByRole('combobox',{name:'素材所属工程',exact:true}).selectOption(ids.project);await page.getByRole('combobox',{name:'人物视频原件',exact:true}).selectOption(sourceId);await page.getByRole('combobox',{name:'口播音频原件',exact:true}).selectOption(audioId);await expect(page.getByRole('region',{name:'选中原口播试听',exact:true}).locator('audio')).toHaveAttribute('controls','');
 }
 const stamp='2026-10-28T00:00:00Z',digest='a'.repeat(64),facts={width:160,height:90,durationMs:2000,frames:40,fpsNumerator:20,fpsDenominator:1,audioStreams:0},output={assetId:candidateId,takeId:'df000000-0000-4000-8000-000000000011',sha256:digest,size:bytes.length,facts:tool==='ugc-lipsync'?{...facts,audioStreams:1}:facts,url:`/api/v1/assets/${candidateId}/file`};
 const source=(assetId:string,audio:boolean)=>({actorId:f.session.user.id,workspaceId:f.session.workspace.id,projectId:ids.project,branchId:ids.branch,entityId:ids.shot1,entityRevision:1,takeId:`df000000-0000-4000-8000-${String(audio?12:10).padStart(12,'0')}`,takeRevision:1,assetId,sha256:digest,size:audio?wav.length:bytes.length,mimeType:audio?'audio/wav':'video/mp4'});
 const receipt={id:operationId,projectId:ids.project,branchId:ids.branch,actorId:f.session.user.id,workspaceId:f.session.workspace.id,state:'succeeded',digest,engine:'synthetic-read-only-fixture',profileDigest:digest,createdAt:stamp,updatedAt:stamp,output,...(tool==='ugc-lipsync'?{video:source(sourceId,false),audio:source(audioId,true),videoFacts:facts,audioFacts:{durationMs:2000,sampleRate:16000,channels:1}}:{kind:tool,source:source(sourceId,false),sourceFacts:facts,targetFps:60})};
 await page.route(`**/api/v1/projects/${ids.project}/${tool==='ugc-lipsync'?'ugc-lipsync':'video-enhancements'}/${operationId}?*`,route=>{f.ledger.reads.push(new URL(route.request().url()).pathname);return route.fulfill({json:receipt});});
 const storageKey=tool==='ugc-lipsync'?`orafo:creative-lipsync:v1:${f.session.workspace.id}:${f.session.user.id}`:`orafo:creative-video:v1:${f.session.workspace.id}:${f.session.user.id}:${tool}`;
 const pending={operationId,projectId:ids.project,branchId:ids.branch,...(tool==='ugc-lipsync'?{videoAssetId:sourceId,audioAssetId:audioId}:{sourceAssetId:sourceId,kind:tool,targetFps:60})};
 await page.evaluate(([key,value])=>localStorage.setItem(key,JSON.stringify(value)),[storageKey,pending] as const);await page.reload();
 const comparison=page.getByRole('region',{name:'原片与候选对照',exact:true});await expect(comparison).toBeVisible();const videos=comparison.locator('video');await expect(videos).toHaveCount(2);await expect(comparison.getByRole('button',{name:'同步播放两段视频',exact:true})).toBeEnabled();
 await comparison.getByRole('button',{name:'同步播放两段视频',exact:true}).click();await expect.poll(()=>videos.evaluateAll(nodes=>nodes.every(node=>!(node as HTMLVideoElement).paused))).toBe(true);
 await expect.poll(()=>videos.first().evaluate((node:HTMLVideoElement)=>node.currentTime)).toBeGreaterThan(0.1);await comparison.getByRole('button',{name:'暂停对照',exact:true}).click();await expect.poll(()=>videos.evaluateAll(nodes=>nodes.every(node=>(node as HTMLVideoElement).paused))).toBe(true);
 await comparison.getByRole('slider',{name:'对照播放位置',exact:true}).evaluate((node:HTMLInputElement)=>{Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value')!.set!.call(node,'0.5');node.dispatchEvent(new Event('input',{bubbles:true}));});
 await expect.poll(()=>videos.evaluateAll(nodes=>Math.max(...nodes.map(node=>Math.abs((node as HTMLVideoElement).currentTime-.5))))).toBeLessThan(.15);await noOverflow(page,'.ct-media-comparison');
 await mkdir(evidence,{recursive:true});await page.screenshot({path:`${evidence}/media-${tool}-${width}.png`});expect(f.snapshot.takes.every(take=>!take.selected)).toBe(true);
});
