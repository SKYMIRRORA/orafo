import{test,expect,type Page}from'@playwright/test';import{prepare,launch,original,returnHelp,expectReading,help,proof}from'./help-test-fixtures';import{defaultAuthoring,type AuthoringDocument}from'../web/lib/orafo/account-authoring';import{mkdir}from'node:fs/promises';
const evidence=process.env.ORAFO_HELP_EVIDENCE!;
async function openTools(page:Page){await page.getByRole('button',{name:'打开个人中心',exact:true}).click();await page.getByRole('button',{name:'外观设置',exact:true}).click();const dialog=page.getByRole('dialog',{name:'账号与创作设置',exact:true});await expect(dialog).toBeVisible();return dialog}
for(const width of [1440,390,320])test(`private authoring and light appearance ${width}`,async({page})=>{
 await page.setViewportSize({width,height:900});const prepared=await prepare(page);let saved:AuthoringDocument=defaultAuthoring();const writes:unknown[]=[];
 let appearance={revision:0,appearance:'dark',watermarkShow:true,watermarkText:'AI生成',pluginIds:[],pluginsAllDisabled:false,budgetEnabled:false,budgetThreshold:1000,generation:'manual'};const appearanceWrites:unknown[]=[];await page.route('**/api/v1/account/preferences',async route=>{if(route.request().method()==='GET')return route.fulfill({json:appearance});const body=route.request().postDataJSON();expect(body.expectedRevision).toBe(appearance.revision);appearanceWrites.push(body);appearance={...body.preferences,revision:appearance.revision+1};return route.fulfill({json:appearance})});
 await page.route('**/api/v1/auth/authoring',async route=>{if(route.request().method()==='GET')return route.fulfill({json:saved});if(route.request().method()!=='PUT')throw new Error('unexpected authoring action');const value=route.request().postDataJSON();expect(value.expectedRevision).toBe(saved.revision);writes.push(value);saved={revision:saved.revision+1,preferences:value.preferences,skills:value.skills,plugins:value.plugins};return route.fulfill({json:saved})});
 const dialog=await openTools(page);await dialog.getByRole('button',{name:'浅色',exact:true}).click();await expect(page.locator('html')).toHaveAttribute('data-theme','light');await expect.poll(()=>appearance.appearance).toBe('light');expect(appearanceWrites).toHaveLength(1);
 await dialog.getByRole('tab',{name:'私有技能',exact:true}).click();const instruction='原文\r\n“保护原句不能改变”\r\n最后一行';await dialog.locator('input[type=file]').count().then(()=>{});await page.locator('input[type=file][accept="application/json,.json"]').last().setInputFiles({name:'private.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify({schemaVersion:1,skills:[{name:'本人方法',instruction}],plugins:[]}),'utf8')});await expect(dialog.getByRole('heading',{name:'本人方法',exact:true})).toBeVisible();await dialog.getByRole('button',{name:'保存设置与资源',exact:true}).click();await expect.poll(()=>saved.skills.length).toBe(1);expect(saved.skills[0].instruction).toBe(instruction);expect(writes).toHaveLength(1);
 await mkdir(evidence,{recursive:true});await page.screenshot({path:`${evidence}/private-skills-light-${width}.png`});const box=await dialog.boundingBox();expect(box).not.toBeNull();expect(box!.x).toBeGreaterThanOrEqual(0);expect(box!.x+box!.width).toBeLessThanOrEqual(width+1);expect(prepared.ledger.writes).toEqual([]);expect(prepared.ledger.unhandled).toEqual([]);expect(prepared.ledger.pageErrors).toEqual([]);
});
test('lost authoring response is read back without repeating the write',async({page})=>{
 const prepared=await prepare(page);let saved=defaultAuthoring(),writes=0;await page.route('**/api/v1/auth/authoring',async route=>{if(route.request().method()==='GET')return route.fulfill({json:saved});const value=route.request().postDataJSON();writes++;saved={revision:1,preferences:value.preferences,skills:value.skills,plugins:value.plugins};return route.abort('failed')});const dialog=await openTools(page);await dialog.getByRole('tab',{name:'私有技能',exact:true}).click();await dialog.getByLabel('名称',{exact:true}).fill('丢回执的原技能');await dialog.getByLabel('完整指令（最多64 KiB）',{exact:true}).fill('保留原始指令');await dialog.getByRole('button',{name:'加入技能草稿',exact:true}).click();await dialog.getByRole('button',{name:'保存设置与资源',exact:true}).click();await dialog.getByRole('button',{name:'核对原保存结果',exact:true}).click();await expect(dialog.getByText('已核对：服务端保存的是本页内容。',{exact:true})).toBeVisible();expect(writes).toBe(1);expect(prepared.ledger.writes).toEqual([]);expect(prepared.ledger.unhandled).toEqual([]);
});
test('redemption issuer retries the exact frozen body after a lost response',async({page})=>{
 const prepared=await prepare(page,{developer:true});const requests:unknown[]=[];await page.route('**/api/v1/billing/redemption-codes',async route=>{requests.push(route.request().postDataJSON());if(requests.length===1)return route.abort('failed');return route.fulfill({json:{credits:1000,expiresAt:new Date().toISOString(),maxUses:1,uses:0,requestId:route.request().postDataJSON().requestId}})});const dialog=await openTools(page);await dialog.getByRole('tab',{name:'兑换',exact:true}).click();await dialog.getByText('管理员签发单次兑换码',{exact:true}).click();await dialog.getByRole('button',{name:'明确签发',exact:true}).click();await dialog.getByRole('button',{name:'重试同一签发请求',exact:true}).click();await expect.poll(()=>requests.length).toBe(2);expect(requests[1]).toEqual(requests[0]);expect(prepared.ledger.writes).toEqual([]);expect(prepared.ledger.unhandled).toEqual([]);
});

test('private workflow help frames retain their own saved resource and original DOM',async({page})=>{
 const prepared=await prepare(page);
 const resourceA={id:'f0000000-0000-4000-8000-000000000061',name:'原窗口扩展 A',version:'1.2.3',toolId:'script-to-animation',instructions:['原窗口 A 的固定版本指令。','“这句原文保持。”',...Array.from({length:28},(_,i)=>`原窗口材料 ${i+1}`)].join('\r\n')};
 const resourceB={id:'f0000000-0000-4000-8000-000000000062',name:'帮助目标扩展 B',version:'4.5.6',toolId:'script-to-animation',instructions:'目标窗口 B 的完整指令。\r\n“不能替换原窗口 A。”'};
 const saved:AuthoringDocument={...defaultAuthoring(),revision:7,plugins:[resourceA,resourceB]};
 const reads:string[]=[];
 await page.route('**/api/v1/auth/authoring',route=>{
  const request=route.request(),url=new URL(request.url());
  expect(request.method()).toBe('GET');expect(url.pathname).toBe('/api/v1/auth/authoring');expect(url.search).toBe('');
  expect(request.headers()['x-orafo-workspace-id']).toBe(prepared.session.workspace.id);expect(request.headers()['x-orafo-actor-id']).toBe(prepared.session.user.id);
  reads.push(url.pathname);return route.fulfill({json:saved});
 });
 const useSavedPlugin=async(name:string)=>{
  const dialog=await openTools(page);await dialog.getByRole('tab',{name:'扩展',exact:true}).click();
  const item=dialog.getByRole('article').filter({has:page.getByRole('heading',{name,exact:true})});
  await expect(item).toHaveCount(1);const use=item.getByRole('button',{name:'使用已保存版本',exact:true});await expect(use).toBeEnabled();await use.click();await expect(dialog).toBeHidden();
 };
 const activeFrame=()=>page.locator('[data-help-frame]:not([inert])');
 const title=(resource:typeof resourceA|typeof resourceB)=>`工作流扩展：${resource.name} · ${resource.version}`;
 await useSavedPlugin(resourceA.name);await expect(activeFrame()).toHaveCount(1);const originId=await activeFrame().getAttribute('data-help-frame');expect(originId).toBeTruthy();
 const originFrame=page.locator(`[data-help-frame="${originId}"]`);await expect(originFrame.getByText(title(resourceA),{exact:true})).toBeVisible();
 await originFrame.getByText('查看并复制完整指令',{exact:true}).click();const originInstruction=originFrame.getByRole('textbox',{name:'扩展完整指令',exact:true});
 await expect(originInstruction).toHaveValue(resourceA.instructions.replace(/\r\n/g,'\n'));const originalNode=await originInstruction.elementHandle();expect(originalNode).not.toBeNull();
 await originInstruction.evaluate((element:HTMLTextAreaElement)=>{element.focus();element.setSelectionRange(3,11);element.scrollTop=64;});
 const caret=await originInstruction.evaluate((element:HTMLTextAreaElement)=>({start:element.selectionStart,end:element.selectionEnd,scroll:element.scrollTop}));
 await page.getByRole('button',{name:'帮助：使用说明与支持入口；不等于创作知识库',exact:true}).click();const article=await launch(page,'nav.tools');
 await expect(activeFrame()).toHaveCount(1);expect(await activeFrame().getAttribute('data-help-frame')).not.toBe(originId);
 // The pre-fix App renders A's outer global state in this unrelated target.
 await expect(activeFrame().getByText(title(resourceA),{exact:true})).toHaveCount(0);
 await useSavedPlugin(resourceB.name);await expect(activeFrame().getByText(title(resourceB),{exact:true})).toBeVisible();await activeFrame().getByText('查看并复制完整指令',{exact:true}).click();
 await expect(activeFrame().getByRole('textbox',{name:'扩展完整指令',exact:true})).toHaveValue(resourceB.instructions.replace(/\r\n/g,'\n'));
 await page.screenshot({path:`${evidence}/private-resource-help-target.png`});await activeFrame().getByRole('button',{name:'关闭说明',exact:true}).click();await expect(activeFrame().getByText(title(resourceB),{exact:true})).toHaveCount(0);
 await returnHelp(page).click();await expectReading(page,article);await help(page).getByRole('button',{name:'关闭帮助',exact:true}).click();await original(page).click();
 await expect(originFrame.getByText(title(resourceA),{exact:true})).toBeVisible();await expect(originInstruction).toHaveValue(resourceA.instructions.replace(/\r\n/g,'\n'));await expect(originInstruction).toBeFocused();
 expect(await originInstruction.evaluate((element,previous)=>element===previous,originalNode)).toBe(true);expect(await originInstruction.evaluate((element:HTMLTextAreaElement)=>({start:element.selectionStart,end:element.selectionEnd,scroll:element.scrollTop}))).toEqual(caret);
 await expect(page.getByRole('navigation',{name:'帮助功能返回',exact:true})).toHaveCount(0);expect(reads).toHaveLength(4);expect(saved.revision).toBe(7);expect(saved.plugins[0]).toEqual(resourceA);
 await page.screenshot({path:`${evidence}/private-resource-help-origin.png`});await proof(page,'private-resource-help-frame-context',prepared,{authoringRevision:saved.revision,originVersion:resourceA.version,targetVersion:resourceB.version,authoringReads:reads,originalFrameId:originId,sameOriginalInstructionDOM:true});
});
