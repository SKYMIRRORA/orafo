import { expect,test,type Page } from '@playwright/test';
import { ids,prepare,recordLedger } from './help-test-fixtures';
import type { DramaCompletion } from '../web/lib/orafo/drama-completion';

const id=(n:number)=>`92000000-0000-4000-8000-${String(n).padStart(12,'0')}`, title='完成证据专项原文稿';
test.afterEach(recordLedger);
for(const width of [1440,390,320])test(`ordinary App reads original completion evidence without dispatch at ${width}`,async({page},info)=>{
 const f=await prepare(page,{project:true,developer:false,startPath:'/#home',mutateSnapshot:s=>{const e=s.entities.find(row=>row.id===ids.story)!;e.type='script';e.title=title;e.content='保留原稿与未发送要求。';}});
 const task={id:id(11),generation:2,revision:3,runId:id(12),state:'delivered',spec:{localId:'writer',roleId:'episode_writer',targetObjectId:ids.story,goal:'只读原证据',dependsOn:[],recipe:'episode.revise'},frozen:{objectId:ids.story,objectRevision:2}};
 const plan={id:id(10),revision:2,runId:id(20),scope:{workspaceId:f.session.workspace.id,actorId:f.session.user.id,projectId:ids.project,branchId:ids.branch,objectIds:[ids.story]},domainProfile:{kind:'drama-agents-v1'},state:'succeeded',spec:{goal:'原文字计划',tasks:[task.spec]},tasks:[task],artifacts:[],handoffs:[],inputs:[]};
 const report={schemaVersion:1,planId:plan.id,planRevision:2,coverage:'current_generations',tasks:[{taskId:task.id,generation:2,runId:task.runId,taskType:'episode.revise',taskState:'delivered',runState:'succeeded',artifacts:[{artifactId:id(13),contractPassed:true,disposition:'delivered',reviews:[],adoptions:[{commandId:id(14),kind:'script',state:'pending'}],consumers:[{taskId:id(15),generation:1,kind:'context_accepted',receiptId:id(16)}]}],gaps:['independent_review_not_recorded','adoption_not_recorded','downstream_read_not_recorded']}]};
 let reads=0,posts=0,reject=false;
 await page.route('**/api/v1/runtime/**',async route=>{
  const request=route.request(),url=new URL(request.url()),base='/api/v1/runtime/drama-agents/v1';
  if(request.method()!=='GET'){posts++;return route.fallback();}
  if(url.pathname==='/api/v1/runtime/plans')return route.fulfill({json:{plans:[plan],restrictedProfessionalPlans:0}});
  if(url.pathname===`${base}/plans/${plan.id}`)return route.fulfill({json:plan});
  if(url.pathname===`${base}/plans/${plan.id}/completion`){reads++;return reject?route.fulfill({status:403,json:{error:{code:'AUTH_REVOKED',message:'当前原任务权限已失效'}}}):route.fulfill({json:report});}
  if(url.pathname===`${base}/plans/${plan.id}/findings`)return route.fulfill({json:{findings:[]}});
  if(url.pathname===`${base}/memories`)return route.fulfill({json:{items:[],nextCursor:'',hasMore:false}});
  return route.fallback();
 });
 await page.setViewportSize({width,height:900});await page.goto(`/#editor/${ids.project}`,{waitUntil:'networkidle'});
 await page.getByRole('button',{name:title,exact:true}).last().click();
 await page.getByRole('dialog',{name:`剧本编辑器 · ${title}`,exact:true}).getByRole('button',{name:'文字返工',exact:true}).click();
 const dialog=page.getByRole('dialog',{name:'文字返工与审校',exact:true});
 await dialog.getByRole('combobox',{name:'原制作计划',exact:true}).selectOption(plan.id);
 const section=dialog.locator('.drama-completion');await section.getByText('完成证据与剩余关口',{exact:true}).click();
 expect(reads).toBe(0);await section.getByRole('button',{name:'读取完成证据',exact:true}).click();
 await expect(section).toContainText('运行成功只说明原执行状态');await expect(section).toContainText('原采用回执待核对');await expect(section).toContainText('仅上下文签收');
 expect(reads).toBe(1);expect(posts).toBe(0);
 await expect.poll(()=>section.evaluate(e=>e.scrollWidth<=e.clientWidth+1)).toBe(true);
 await page.screenshot({path:info.outputPath(`completion-${width}.png`)});
 reject=true;await section.getByRole('button',{name:'读取完成证据',exact:true}).click();await expect(section).toContainText('当前原任务权限已失效');await expect(section).not.toContainText('运行成功只说明原执行状态');
 expect(posts).toBe(0);expect(f.ledger.writes).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});

// Strict ordinary-App fixtures test which source the UI consumes. The completed
// GET below represents the original server-verified receipt projection exercised
// separately by PostgreSQL tests; model-cited IDs are deliberately independent.
async function directorEvidenceContrast(page:Page,modelCites:boolean){
 const contrastTitle='导演回执与软提示对照',digest='d'.repeat(64),documentId=id(90),requirementId=id(91),sceneId=id(92);
 const scriptDocument={id:documentId,entityId:ids.story,revision:1,document:{schemaVersion:1,blocks:[{id:id(93),kind:'scene',sceneId,text:'内景·书房·日',contentRevision:1},{id:id(94),kind:'action',sceneId,text:'她将信封推到来客面前。',contentRevision:1}],scenes:[{id:sceneId,headingBlockId:id(93),number:'01'}],requirements:[],proposals:[]}};
 const f=await prepare(page,{project:true,developer:false,startPath:'/#home',mutateSnapshot:s=>{
  const story=s.entities.find(row=>row.id===ids.story)!;story.type='script';story.title=contrastTitle;story.content=scriptDocument.document.blocks.map(block=>block.text).join('\n\n');
  s.scripts=[scriptDocument];
 }});
 // Retain the real existing shot nodes: removing all of them creates a local
 // blank placeholder which has no server-side draft identity.
 const entityRevision=f.snapshot.entities.find(row=>row.id===ids.story)!.revision;
 const prior={id:id(61),generation:1,revision:2,runId:id(62),state:'delivered',spec:{localId:'director-prior',roleId:'director',targetObjectId:ids.story,goal:'原导演规划',dependsOn:[] as string[],recipe:'shot.plan'},frozen:{objectId:ids.story,objectRevision:entityRevision}};
 const revised={...prior,id:id(64),runId:id(65),spec:{...prior.spec,localId:'director-revise',goal:'依据固定先验候选修订镜头',dependsOn:[prior.spec.localId],recipe:'shot.revise'}};
 const payload={kind:'shot_plan',shots:[{shotId:'local-shot',framing:'近景',cameraRegion:'桌面南侧',cameraPath:'固定机位',actorRequirements:['伸手后停顿'],mustBeVisible:['信封与手'],audioRoute:'silence',audioInputRefIds:[],hardConstraints:[],softTargets:[],forbiddenResults:[],executionBlockers:[]}],openDecisions:[],...(modelCites?{evidence:{sourceRefIds:['candidate-source'],readReceiptIds:['model-cited-only-not-a-server-receipt']}}:{})};
 const priorArtifact={id:id(63),taskId:prior.id,generation:1,runId:prior.runId,kind:'drama.role.result',contractPassed:true,disposition:'delivered',sourceRevision:entityRevision,report:{schemaVersion:1,taskType:'shot.plan',inputDigest:digest,payload:{...payload,evidence:{sourceRefIds:['script-source'],readReceiptIds:['prior-script-read']}},unresolved:[]}};
 const revisedArtifact={...priorArtifact,id:id(66),taskId:revised.id,runId:revised.runId,report:{...priorArtifact.report,taskType:'shot.revise',payload}};
 const plan={id:id(60),revision:4,runId:id(80),scope:{workspaceId:f.session.workspace.id,actorId:f.session.user.id,projectId:ids.project,branchId:ids.branch,objectIds:[ids.story]},domainProfile:{kind:'drama-agents-v1'},state:'succeeded',spec:{goal:'原导演修订证据',tasks:[prior.spec,revised.spec]},tasks:[prior,revised],artifacts:[priorArtifact,revisedArtifact],handoffs:[],inputs:[]};
 const candidate={planId:plan.id,artifactId:revisedArtifact.id,taskId:revised.id,generation:1,runId:revised.runId,sourceEntityId:ids.story,sourceDocumentId:documentId,expectedEntityRevision:entityRevision,expectedDocumentRevision:scriptDocument.revision,expectedDocumentDigest:digest,requirementChoices:[{id:requirementId,revision:1,text:'本场原始分镜需求',disposition:'active',anchor:{sceneId}}],payload,shots:[{shotId:'local-shot',proposalId:id(67),title:'信封与停手',description:'手移到信封上方，停顿。',durationSeconds:4}],adoptable:true,blockers:[],adoption:null};
 const completion:DramaCompletion={schemaVersion:1,planId:plan.id,planRevision:plan.revision,coverage:'current_generations',tasks:[
  {taskId:prior.id,generation:1,runId:prior.runId,taskType:'shot.plan',taskState:'delivered',runState:'succeeded',artifacts:[{artifactId:priorArtifact.id,contractPassed:true,disposition:'delivered',reviews:[],adoptions:[],consumers:modelCites?[]:[{taskId:revised.id,generation:1,kind:'read',receiptId:'strict-original-director-read'}]}],gaps:['adoption_not_recorded']},
  {taskId:revised.id,generation:1,runId:revised.runId,taskType:'shot.revise',taskState:'delivered',runState:'succeeded',artifacts:[{artifactId:revisedArtifact.id,contractPassed:true,disposition:'delivered',reviews:[],adoptions:[],consumers:[]}],gaps:['adoption_not_recorded']},
 ]};
 let completionReads=0,mutations=0;
 await page.route('**/api/v1/runtime/**',async route=>{
  const request=route.request(),url=new URL(request.url()),base='/api/v1/runtime/drama-agents/v1';
  if(request.method()!=='GET'){mutations++;return route.fallback();}
  if(url.pathname==='/api/v1/runtime/plans')return route.fulfill({json:{plans:[plan],restrictedProfessionalPlans:0}});
  if(url.pathname===`${base}/plans/${plan.id}`)return route.fulfill({json:plan});
  if(url.pathname===`${base}/plans/${plan.id}/completion`){completionReads++;return route.fulfill({json:completion});}
  if(url.pathname===`${base}/plans/${plan.id}/findings`)return route.fulfill({json:{findings:[]}});
  if(url.pathname===`${base}/plans/${plan.id}/shot-candidates/${candidate.artifactId}`)return route.fulfill({json:{candidate}});
  if(url.pathname===`${base}/memories`)return route.fulfill({json:{items:[],nextCursor:'',hasMore:false}});
  return route.fallback();
 });
 await page.goto(`/#editor/${ids.project}`,{waitUntil:'networkidle'});
 await page.getByRole('button',{name:contrastTitle,exact:true}).last().click();
 await page.getByRole('dialog',{name:`剧本编辑器 · ${contrastTitle}`,exact:true}).getByRole('button',{name:'文字返工',exact:true}).click();
 const dialog=page.getByRole('dialog',{name:'文字返工与审校',exact:true});
 await dialog.getByRole('combobox',{name:'原制作计划',exact:true}).selectOption(plan.id);
 await dialog.locator(`[data-artifact-id="${revisedArtifact.id}"]`).getByRole('button',{name:'查看导演分镜',exact:true}).click();
 await expect(dialog.getByLabel('导演分镜候选',{exact:true})).toBeVisible();
 return{...f,dialog,plan,requirementId,completionReads:()=>completionReads,mutations:()=>mutations};
}

for(const modelCites of [true,false])test(`ordinary App keeps ${modelCites?'model-cited IDs without server read':'original server read without model citations'} separate from completion and adopt controls`,async({page},info)=>{
 const f=await directorEvidenceContrast(page,modelCites),soft=f.dialog.getByTestId('shot-revise-read-evidence');
 await expect(soft).toContainText(modelCites?'结果已引用 candidate-source':'结果未同时引用 candidate-source');
 const completion=f.dialog.locator('.drama-completion');await completion.getByText('完成证据与剩余关口',{exact:true}).click();
 expect(f.completionReads()).toBe(0);await completion.getByRole('button',{name:'读取完成证据',exact:true}).click();
 const producer=completion.locator('article').filter({has:page.getByRole('heading',{name:'导演分镜规划 · 第 1 代',exact:true})});
 if(modelCites){await expect(producer).toContainText('尚未记录读取或签收');await expect(producer).not.toContainText('已查到完整读取所用回执');await expect(completion).not.toContainText('model-cited-only-not-a-server-receipt');}
 else{await expect(producer).toContainText('已查到完整读取所用回执');await producer.getByText('已查到完整读取所用回执',{exact:true}).click();await expect(producer).toContainText('strict-original-director-read');}
 expect(f.completionReads()).toBe(1);
 const adoption=f.dialog.getByRole('region',{name:'人工采用导演分镜',exact:true}),warning=adoption.getByTestId('shot-revise-adopt-evidence-warning');
 if(modelCites)await expect(warning).toHaveCount(0);else{await expect(warning).toContainText('采用前提示');await expect(warning).toContainText('不是服务端门禁');}
 await adoption.getByRole('combobox',{name:'分镜来源需求',exact:true}).selectOption(f.requirementId);
 const confirmation=adoption.getByRole('checkbox',{name:'我已核对完整导演规划、来源需求及执行阻塞，明确保存为普通镜头编排。',exact:true});
 await expect(confirmation).toBeEnabled();await confirmation.check();await expect(adoption.getByRole('button',{name:'采用导演分镜并保存',exact:true})).toBeEnabled();
 // Verify the reminder changes neither readiness nor authorization. Do not
 // invoke the final adoption command: every unexpected HTTP write must fail.
 for(const width of [1440,320]){
  await page.setViewportSize({width,height:900});await adoption.scrollIntoViewIfNeeded();await expect(confirmation).toBeEnabled();await expect(adoption.getByRole('button',{name:'采用导演分镜并保存',exact:true})).toBeEnabled();
  expect(await f.dialog.evaluate(element=>{const body=element.querySelector('.drama-workspace-body')!;return body.scrollWidth<=body.clientWidth+1;})).toBe(true);
  await page.screenshot({path:info.outputPath(`director-soft-${modelCites?'cited':'missing'}-${width}.png`)});
 }
 expect(f.mutations()).toBe(0);expect(f.ledger.writes).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);expect(f.ledger.popups).toBe(0);expect(f.ledger.externalNavigation).toEqual([]);
});
