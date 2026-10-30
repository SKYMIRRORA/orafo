import {expect,test} from '@playwright/test';
import {prepare} from './help-test-fixtures';
import {snapshotFixture} from '../web/lib/orafo/fixtures';
import {openSupport} from './support-feedback-fixtures';
for(const width of [1440,390,320])test(`asset organization searches and pages explicit selections at ${width}`,async({page})=>{
 await page.setViewportSize({width,height:700});const snapshot=snapshotFixture();snapshot.assets=Array.from({length:2101},(_,i)=>({id:`a0000000-0000-4000-8000-${String(i+1).padStart(12,'0')}`,name:`原件-${String(i).padStart(4,'0')}.txt`,mimeType:'text/plain',size:1}));snapshot.project.name='大列表验收工程';
 const prepared=await prepare(page,{listedProject:true,snapshot});
 const expectedAssets=new Set(snapshot.assets.map(item=>item.id));
 await page.route('**/api/v1/assets/trash/status?*',route=>{expect(route.request().method()).toBe('GET');const url=new URL(route.request().url());expect([...url.searchParams.keys()]).toEqual(['ids']);const ids=url.searchParams.get('ids')!.split(',');expect(ids.length).toBeGreaterThan(0);expect(ids.length).toBeLessThanOrEqual(100);expect(new Set(ids).size).toBe(ids.length);for(const id of ids)expect(expectedAssets.has(id)).toBe(true);return route.fulfill({json:{workspaceId:prepared.session.workspace.id,states:ids.map(assetId=>({assetId,trashed:false}))}})});
 await page.route('**/api/v1/projects/*/asset-metadata',route=>route.fulfill({json:{items:[]}}));
 await page.route('**/api/v1/projects/*/asset-organization/batches',route=>route.fulfill({json:{items:[],nextCursor:''}}));
 await page.goto('/#asset-management');await expect(page.locator('.asset-management-row')).toHaveCount(50);
 await page.getByRole('checkbox',{name:'选择本页原件',exact:true}).check();await expect(page.locator('.asset-management-project')).toContainText('已选择 50 份');
 await page.getByRole('button',{name:'下一页原件',exact:true}).click();await expect(page.locator('.asset-management-row').first()).toContainText('原件-0050.txt');await expect(page.getByRole('checkbox',{name:'选择本页原件',exact:true})).not.toBeChecked();
 await page.getByRole('searchbox',{name:'查找原件名称',exact:true}).fill('原件-2100');await expect(page.locator('.asset-management-row')).toHaveCount(1);await expect(page.locator('.asset-management-project')).toContainText('已选择 50 份');
 await page.getByRole('checkbox',{name:'选择本页原件',exact:true}).check();await expect(page.locator('.asset-management-project')).toContainText('已选择 51 份');expect(prepared.ledger.writes).toEqual([]);expect(prepared.ledger.unhandled).toEqual([]);expect(prepared.ledger.pageErrors).toEqual([]);
 expect(await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth)).toBeLessThanOrEqual(1);
});

test('owner configures real contact fields and processes an original feedback with a supplementary thread',async({page})=>{
 await page.setViewportSize({width:320,height:700});await prepare(page,{savedDraft:''});
 const actorId='fa417fb5-0d37-482d-851f-991adbf98511',feedbackId='a0000000-0000-4000-8000-000000000001';
 const feedback={id:feedbackId,userId:actorId,requestId:'a0000000-0000-4000-8000-000000000002',category:'bug',title:'原反馈待处理',body:'原受理正文保持',contact:'',projectId:'',status:'received',createdAt:new Date().toISOString(),processing:undefined as unknown};
 let channels={email:'',businessEmail:'',revision:0};const writes:{path:string;body:Record<string,unknown>}[]=[],followups:unknown[]=[];
 await page.route('**/api/v1/support/**',async route=>{const url=new URL(route.request().url()),method=route.request().method(),path=url.pathname;const json=(value:unknown)=>route.fulfill({json:value});
  if(method==='GET'&&path==='/api/v1/support/contact')return json(channels);
  if(method==='GET'&&(path==='/api/v1/support/feedback'||path==='/api/v1/support/feedback/manage'))return json({items:[feedback],truncated:false,nextCursor:''});
  if(method==='GET'&&path.endsWith('/followups'))return json({items:followups});
  const body=route.request().postDataJSON();writes.push({path,body});
  if(method==='PATCH'&&path==='/api/v1/support/contact'){expect(body.revision).toBe(channels.revision);channels={...body,revision:channels.revision+1};return json(channels)}
  if(method==='POST'&&path==='/api/v1/support/feedback/processing'){expect(body.feedbackId).toBe(feedbackId);expect(body.expectedRevision).toBe(0);const result={...body,revision:1,updatedAt:new Date().toISOString()};feedback.processing=result;return json(result)}
  if(method==='POST'&&path.endsWith('/followups')){expect(body.feedbackId).toBe(feedbackId);const result={...body,actorId,createdAt:new Date().toISOString()};followups.push(result);return json(result)}
  throw Error('Undeclared support request '+method+' '+path);
 });
 let dialog=await openSupport(page,'联系我们');await dialog.getByRole('textbox',{name:'支持邮箱',exact:true}).fill('support@example.test');await dialog.getByRole('button',{name:'保存联系渠道',exact:true}).click();await expect(dialog.getByRole('link',{name:'support@example.test',exact:true})).toHaveAttribute('href','mailto:support@example.test');
 await dialog.locator('.help-support-tabs').getByRole('button',{name:'问题反馈',exact:true}).click();const admin=dialog.locator('.help-support-admin');await admin.getByRole('button',{name:'原反馈待处理 · 已受理',exact:true}).click();await admin.getByRole('combobox',{name:'处理状态',exact:true}).selectOption('needs_information');await admin.getByRole('textbox',{name:'站内回复',exact:true}).fill('请补充重现步骤');await admin.getByRole('button',{name:'保存处理与站内回复',exact:true}).click();await expect(dialog.locator('.help-support-reply')).toContainText('请补充重现步骤');
 await dialog.locator('.help-support-history').getByText('查看反馈内容与原编号',{exact:true}).click();await dialog.locator('.help-support-history').getByRole('button',{name:'查看与补充原反馈',exact:true}).click();const thread=dialog.locator('.help-support-history .help-support-thread');await thread.getByRole('textbox',{name:'补充原反馈',exact:true}).fill('材料线索：story.txt。第二步发生。');await thread.getByRole('button',{name:'提交补充说明',exact:true}).click();await expect(thread).toContainText('材料线索：story.txt。第二步发生。');expect(followups).toHaveLength(1);expect(writes).toHaveLength(3);expect(feedback.body).toBe('原受理正文保持');
 expect(await dialog.evaluate(element=>element.scrollWidth-element.clientWidth)).toBeLessThanOrEqual(1);
});

test('unknown message create resumes with original GET only and keeps the saved draft unpublished',async({page})=>{
 await prepare(page,{startPath:'/#messages',savedDraft:''});
 const requestId='a0000000-0000-4000-8000-000000000031',id='a0000000-0000-4000-8000-000000000032';
 const draft={kind:'notice',title:'原消息待核对',summary:'原摘要',body:'原正文\r\n第二行',modelId:'',replacementModelId:'',subject:'studio',action:'none',pinned:false,startsAt:'',endsAt:'',publish:false};
 const original={...draft,body:'原正文\n第二行',id,revision:1,status:'draft',createdAt:new Date().toISOString(),updatedAt:new Date().toISOString(),publishedAt:'',read:false,readCount:0};let reads=0;const writes:string[]=[];
 await page.route('**/api/v1/messages**',route=>{const request=route.request(),path=new URL(request.url()).pathname;if(request.method()!=='GET'){writes.push(request.method()+' '+path);return route.abort('blockedbyclient')};if(path==='/api/v1/messages/requests/'+requestId){reads++;return route.fulfill({json:original})}return route.fallback()});
 await page.evaluate(({draft,requestId})=>sessionStorage.setItem('orafo.messages.pending.be5a394e-780c-4c2a-b8c1-c96ddf2b9459:fa417fb5-0d37-482d-851f-991adbf98511',JSON.stringify({kind:'create',draft,expectedRevision:0,clientRequestId:requestId})),{draft,requestId});
 await page.reload();await expect(page.getByText('已找回原草稿。请检查内容，再明确发布。',{exact:true})).toBeVisible();
 expect(reads).toBe(1);expect(writes).toEqual([]);expect(await page.evaluate(()=>sessionStorage.getItem('orafo.messages.pending.be5a394e-780c-4c2a-b8c1-c96ddf2b9459:fa417fb5-0d37-482d-851f-991adbf98511'))).toBeNull();
});

test('archived original to project and back restores fresh storage filters loaded pages and scroll',async({page})=>{
 const snapshot=snapshotFixture();snapshot.project.name='归档工程';snapshot.project.status='archived';await prepare(page,{listedProject:true,snapshot,startPath:'/#storage',savedDraft:''});
 const items=Array.from({length:55},(_,i)=>({id:'a0000000-0000-4000-8000-'+String(i+1).padStart(12,'0'),name:'归档原件-'+String(i).padStart(3,'0')+'.txt',mimeType:'text/plain',size:1,createdAt:'2026-10-28T00:00:00Z',projectId:snapshot.project.id,projectName:snapshot.project.name,projectStatus:'archived'}));let reads=0;const writes:string[]=[];
 await page.route('**/api/v1/storage/files?*',route=>{reads++;const more=new URL(route.request().url()).searchParams.has('cursor');return route.fulfill({json:{items:more?items.slice(50):items.slice(0,50),nextCursor:more?'':items[49].id,scope:{workspaceId:'be5a394e-780c-4c2a-b8c1-c96ddf2b9459',includesArchived:true},summary:{usedBytes:55,reservedBytes:0,limitBytes:100000,fileCount:55,asOf:'2026-10-28T00:00:00Z'},filtered:{count:55,bytes:55},archiveImports:[]}})});
 page.on('request',request=>{if(new URL(request.url()).pathname.startsWith('/api/v1/')&&request.method()!=='GET')writes.push(request.method()+' '+new URL(request.url()).pathname)});
 await page.reload();await expect(page.locator('.storage-file-row')).toHaveCount(50);await page.getByRole('textbox',{name:'搜索存储文件',exact:true}).fill('归档原件');await page.locator('.storage-file-toolbar').getByRole('button',{name:'搜索',exact:true}).click();await page.getByRole('combobox',{name:'文件占用排序',exact:true}).selectOption('name');await expect(page.locator('.storage-file-row')).toHaveCount(50);await page.getByRole('button',{name:'加载更多原件',exact:true}).click();await expect(page.locator('.storage-file-row')).toHaveCount(55);
 await page.locator('.storage-file-row').nth(52).scrollIntoViewIfNeeded();await page.locator('.storage-file-row').nth(52).getByRole('button',{name:'回到项目：归档工程',exact:true}).click();await expect(page).toHaveURL(new RegExp('#editor/'+snapshot.project.id));const before=reads;
 await page.goBack();await expect(page).toHaveURL(/#storage$/);await expect(page.locator('.storage-file-row')).toHaveCount(55);await expect(page.getByRole('textbox',{name:'搜索存储文件',exact:true})).toHaveValue('归档原件');await expect(page.getByRole('combobox',{name:'文件占用排序',exact:true})).toHaveValue('name');await expect.poll(()=>page.locator('.storage-space').evaluate(root=>{for(let node=root.parentElement;node;node=node.parentElement)if(/auto|scroll/.test(getComputedStyle(node).overflowY))return node.scrollTop;return document.scrollingElement?.scrollTop||0})).toBeGreaterThan(1000);expect(reads-before).toBeGreaterThanOrEqual(2);expect(writes).toEqual([]);
});
