import {writeFile} from 'node:fs/promises';
import {expect,test,type Page} from '@playwright/test';
import {evidence,ids,prepare,recordLedger} from './help-test-fixtures';

// Real App over isolated static HTTP; every API here is an explicit UI fixture.
// Validation POSTs are counted separately from original prepare/admit calls.
// These tests do not claim PostgreSQL, provider dispatch or content quality.
const title='计划专项原文稿',original='这份原要求尚未发送。保留最后一行和人物称呼🎬。';
const stepGoal='只修订开头的三句对白，保留原稿结尾。',planGoal='先提出局部修订候选，再决定如何独立审校。';
const digest='a'.repeat(64),validationDigest='b'.repeat(64);
const dialog=(page:Page)=>page.getByRole('dialog',{name:'文字返工与审校',exact:true});
const planPanel=(page:Page)=>dialog(page).getByRole('region',{name:'有限文字任务计划',exact:true});
const originalField=(page:Page)=>dialog(page).getByRole('textbox',{name:'文字返工要求',exact:true});
async function setup(page:Page,recoverOriginal=false){
 const f=await prepare(page,{project:true,savedDraft:'主工作台未发送草稿',startPath:'/#home',mutateSnapshot:s=>{const e=s.entities.find(row=>row.id===ids.story)!;e.type='script';e.title=title;e.content='林岚：把信留下。\n必须保留的原稿结尾。';}});
 const validationPosts:Record<string,any>[]=[],preparePosts:Record<string,any>[]=[];
 let wrongScope=false,allowPrepare=false;
 const limits={inputTokenLimit:200000,outputTokenLimit:4096,maxModelSteps:3,maxToolCalls:8,maxContextBytes:1000000,maxContextItems:16,maxObservationFrames:0,maxAudioSeconds:0,deadlineMs:900000,maxSchemaRepairRounds:0,maxSemanticReworkRounds:1};
 const policy={projectId:ids.project,branchId:ids.branch,targetObjectId:ids.story,taskType:'episode.revise',roleId:'episode_writer',roleRevision:1,available:true,policyDigest:digest,definitionSource:'legacy_builtin',configurationId:'static-plan-only',limits,memoryPolicy:{mode:'disabled'},knowledgePolicy:{mode:'disabled'}};
 const recoveryId='a9417fb5-0d37-482d-851f-991adbf98511';
 const recoveryBody={commandId:recoveryId,projectId:ids.project,branchId:ids.branch,targetObjectId:ids.story,expectedObjectRevision:2,taskType:'episode.revise',goal:'只恢复原普通文字准备，不能被空计划编辑区清除。',expectedPolicyDigest:digest,budget:{maxSteps:3,maxImages:0,maxAudio:0,maxVideos:0,maxOutputTokens:4096,maxDurationSeconds:900},limits};
 const recovered={commandId:recoveryId,inputDigest:digest,configurationId:'static-plan-only',roleId:'episode_writer',request:recoveryBody,preparationPolicy:policy,frozen:{objectId:ids.story,objectRevision:2},resources:[],inputVector:{},approvalRequired:'explicit'};
 await page.route('**/api/v1/runtime/**',async route=>{
  const request=route.request(),url=new URL(request.url()),path=url.pathname,base='/api/v1/runtime/drama-agents/v1';
  if(!path.startsWith(base)&&path!=='/api/v1/runtime/plans')return route.fallback();
  const deny=()=>{f.ledger.unhandled.push(`${request.method()} ${path}${url.search}`);return route.abort('blockedbyclient');};
  if(request.method()==='GET'){
   f.ledger.reads.push(path+url.search);
   if(url.searchParams.get('projectId')!==ids.project||url.searchParams.get('branchId')!==ids.branch)return deny();
   if(path==='/api/v1/runtime/plans')return route.fulfill({json:{plans:[]}});
   if(path===`${base}/memories`&&url.searchParams.get('targetObjectId')===ids.story)return route.fulfill({json:{items:[],nextCursor:'',hasMore:false}});
   if(path===`${base}/prepare-policy`&&url.searchParams.get('targetObjectId')===ids.story&&url.searchParams.get('taskType')==='episode.revise')return route.fulfill({json:policy});
   if(recoverOriginal&&path===`${base}/prepares/${recoveryId}`)return route.fulfill({json:recovered});
   return deny();
  }
  const body=request.postDataJSON() as Record<string,any>;
  if(request.method()!=='POST'||body.projectId!==ids.project||body.branchId!==ids.branch)return deny();
  if(path===`${base}/plan-proposals/validate`){
   validationPosts.push(body);
   const rows=body.steps.map((step:any,index:number)=>({localId:step.localId,taskType:step.taskType,dependsOn:step.dependsOn,status:index===0?'ready':'waiting_dependency',...(index===0?{policy}:{}),issues:index===0?[]:[{code:'DRAMA_PLAN_DEPENDENCY_PENDING',message:'上游需提供本计划原工序当前代次的真实产物'}]}));
   return route.fulfill({json:{schemaVersion:1,projectId:ids.project,branchId:ids.branch,targetObjectId:wrongScope?ids.char1:ids.story,objectRevision:body.expectedObjectRevision,proposalDigest:digest,intentDigest:'c'.repeat(64),validationDigest,configurationId:'static-plan-only',maxConcurrent:1,maxTasks:16,steps:rows}});
  }
  if(path===`${base}/plans/prepare`&&allowPrepare){
   preparePosts.push(body);
   return route.fulfill({json:{commandId:body.commandId,inputDigest:digest,configurationId:'static-plan-only',roleId:'episode_writer',request:body,preparationPolicy:policy,frozen:{objectId:ids.story,objectRevision:body.expectedObjectRevision},resources:[],inputVector:{},approvalRequired:'explicit'}});
  }
  f.ledger.writes.push(`${request.method()} ${path}`);return route.abort('blockedbyclient');
 });
 if(recoverOriginal){
  const identity=[f.session.workspace.id,f.session.user.id,ids.project,ids.branch,ids.story].join(':');
  await page.evaluate(({identity,recoveryId,recoveryBody})=>localStorage.setItem(`orafo:drama-production:v1:${identity}`,JSON.stringify({version:1,scope:identity,operations:[{id:recoveryId,kind:'prepare',state:'accepted',request:recoveryBody,createdAt:'2026-10-26T00:00:00Z'}]})),{identity,recoveryId,recoveryBody});
 }
 await page.goto(`/#editor/${ids.project}`,{waitUntil:'networkidle'});
 await openText(page,!recoverOriginal);if(!recoverOriginal)await originalField(page).fill(original);
 return{...f,validationPosts,preparePosts,recoveryBody,rejectScope:()=>{wrongScope=true;},allowPrepare:()=>{allowPrepare=true;}};
}
async function openText(page:Page,expectEnabled=true){
 if(!await dialog(page).isVisible()){
  const script=page.getByRole('dialog',{name:`剧本编辑器 · ${title}`,exact:true});
  if(!await script.isVisible())await page.getByRole('button',{name:title,exact:true}).last().click();
  await script.getByRole('button',{name:'文字返工',exact:true}).click();
 }
 await expect(dialog(page)).toBeVisible();if(expectEnabled)await expect(originalField(page)).toBeEnabled();
}
async function editPlan(page:Page){
 const panel=planPanel(page);
 await panel.getByText('编辑工序与依赖 · 1 项',{exact:true}).click();
 await panel.getByRole('textbox',{name:'计划整体目标',exact:true}).fill(planGoal);
 await panel.getByRole('textbox',{name:'第1步要求',exact:true}).fill(stepGoal);
 await panel.getByRole('button',{name:'添加工序',exact:true}).click();
 await panel.getByRole('textbox',{name:'第2步要求',exact:true}).fill('独立审核上游实际候选，不能把计划当产物。');
 await panel.getByRole('checkbox',{name:'step-1 · 局部返工',exact:true}).check();
}
function clean(f:Awaited<ReturnType<typeof setup>>){expect(f.ledger.writes).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);expect(f.ledger.popups).toBe(0);expect(f.ledger.externalNavigation).toEqual([]);}
test.afterEach(recordLedger);
for(const width of[1440,390,320])test(`explicit plan validation and selection preserve the original instruction at ${width}`,async({page},info)=>{
 const f=await setup(page);await page.setViewportSize({width,height:900});await editPlan(page);
 expect(f.validationPosts).toEqual([]);expect(f.preparePosts).toEqual([]);
 await planPanel(page).getByRole('button',{name:'核对计划（不调用模型）',exact:true}).click();
 await expect(planPanel(page).getByRole('region',{name:'计划校验结果',exact:true})).toContainText('等待上游产物');
 expect(f.validationPosts).toHaveLength(1);expect(f.preparePosts).toEqual([]);expect(f.validationPosts[0].steps[1].dependsOn).toEqual(['step-1']);
 await planPanel(page).getByRole('textbox',{name:'第1步要求',exact:true}).scrollIntoViewIfNeeded();await page.screenshot({path:info.outputPath(`task-plan-editor-${width}.png`)});
 await planPanel(page).getByRole('region',{name:'计划校验结果',exact:true}).scrollIntoViewIfNeeded();await page.screenshot({path:info.outputPath(`task-plan-review-${width}.png`)});
 await expect(planPanel(page).getByRole('button',{name:'选择这一步准备',exact:true})).toHaveCount(1);
 await planPanel(page).getByRole('button',{name:'选择这一步准备',exact:true}).click();
 await expect(dialog(page).getByRole('region',{name:'本次选中工序',exact:true})).toContainText(stepGoal);
 await expect(originalField(page)).toHaveValue(original);await expect(originalField(page)).toBeDisabled();expect(f.preparePosts).toEqual([]);
 await planPanel(page).getByRole('button',{name:'退出工序选择，恢复原要求',exact:true}).click();
 await expect(originalField(page)).toBeEnabled();await expect(originalField(page)).toHaveValue(original);await expect(dialog(page).getByRole('region',{name:'本次选中工序',exact:true})).toHaveCount(0);
 await planPanel(page).getByRole('button',{name:'选择这一步准备',exact:true}).click();f.allowPrepare();
 await dialog(page).getByRole('button',{name:'准备并核对执行范围',exact:true}).click();
 await expect(dialog(page).getByLabel('文字执行确认')).toBeVisible();expect(f.preparePosts).toHaveLength(1);
 expect(f.preparePosts[0].goal).toBe(stepGoal);expect(f.preparePosts[0].planSelection).toEqual({proposal:f.validationPosts[0],selectedLocalId:'step-1',validationDigest});
 await expect(dialog(page).getByRole('checkbox',{name:'确认以上原稿、要求与调用额度'})).not.toBeChecked();await expect(dialog(page).getByRole('button',{name:'确认并执行文字任务',exact:true})).toBeDisabled();
 await expect.poll(()=>dialog(page).evaluate(element=>{const r=element.getBoundingClientRect(),body=element.querySelector('.drama-workspace-body')!;return r.left>=-1&&r.top>=-1&&r.right<=innerWidth+1&&r.bottom<=innerHeight+1&&body.scrollWidth<=body.clientWidth+1;})).toBe(true);
 expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);
 await dialog(page).getByLabel('文字执行确认').scrollIntoViewIfNeeded();await page.screenshot({path:info.outputPath(`task-plan-${width}.png`)});clean(f);
 await writeFile(`${evidence}/task-plan-${width}.json`,JSON.stringify({scope:'actual App + strict mocked API; no PG/model evidence',width,validationPosts:f.validationPosts,preparePosts:f.preparePosts,admitPosts:0,ledger:f.ledger},null,2));
});
test('a revalidation with mismatched scope clears the old choice and does not prepare',async({page},info)=>{
 const f=await setup(page);await editPlan(page);await planPanel(page).getByRole('button',{name:'核对计划（不调用模型）',exact:true}).click();await planPanel(page).getByRole('button',{name:'选择这一步准备',exact:true}).click();
 f.rejectScope();await planPanel(page).getByRole('button',{name:'核对计划（不调用模型）',exact:true}).click();
 await expect(planPanel(page).getByRole('alert')).toContainText('无法核对');await expect(dialog(page).getByRole('region',{name:'本次选中工序',exact:true})).toHaveCount(0);
 await expect(planPanel(page).getByRole('button',{name:'选择这一步准备',exact:true})).toBeDisabled();await expect(originalField(page)).toHaveValue(original);expect(f.preparePosts).toEqual([]);expect(f.validationPosts).toHaveLength(2);clean(f);await page.screenshot({path:info.outputPath('revalidation-scope-denied.png')});
});
test('reload keeps the full proposal as history without restoring a selected step or confirmation',async({page},info)=>{
 const f=await setup(page);await editPlan(page);await planPanel(page).getByRole('button',{name:'核对计划（不调用模型）',exact:true}).click();await planPanel(page).getByRole('button',{name:'选择这一步准备',exact:true}).click();
 await page.reload({waitUntil:'networkidle'});await openText(page);
 await expect(planPanel(page).getByRole('region',{name:'计划校验结果',exact:true})).toContainText('刷新后须重新核对');await expect(planPanel(page).getByRole('button',{name:'选择这一步准备',exact:true})).toBeDisabled();
 await expect(dialog(page).getByRole('region',{name:'本次选中工序',exact:true})).toHaveCount(0);await expect(originalField(page)).toHaveValue(original);expect(f.validationPosts).toHaveLength(1);expect(f.preparePosts).toEqual([]);clean(f);await page.screenshot({path:info.outputPath('reload-plan-history.png')});
});
test('validation does not silently save or validate a local view against a different server draft',async({page},info)=>{
 const f=await setup(page);await editPlan(page);
 const changed=f.snapshot.entities.find(row=>row.id===ids.story)!;changed.content='服务端已经换版的原文稿。';changed.revision++;
 await planPanel(page).getByRole('button',{name:'核对计划（不调用模型）',exact:true}).click();
 await expect(planPanel(page).getByRole('alert')).toContainText('当前编辑稿与服务端原稿不同');
 await expect(originalField(page)).toHaveValue(original);await expect(planPanel(page).getByRole('textbox',{name:'第1步要求',exact:true})).toHaveValue(stepGoal);
 expect(f.validationPosts).toEqual([]);expect(f.preparePosts).toEqual([]);clean(f);await page.screenshot({path:info.outputPath('validation-source-mismatch.png')});
});
test('the unused plan editor preserves a recovered ordinary prepare confirmation without POST',async({page},info)=>{
 const f=await setup(page,true);await expect(originalField(page)).toHaveValue(f.recoveryBody.goal);
 await dialog(page).getByRole('button',{name:'刷新原任务',exact:true}).click();await expect(dialog(page).getByRole('button',{name:'刷新原任务',exact:true})).toBeEnabled();
 await expect(dialog(page).getByLabel('文字执行确认')).toBeVisible();await expect(originalField(page)).toBeDisabled();
 await expect(dialog(page).getByRole('checkbox',{name:'确认以上原稿、要求与调用额度'})).not.toBeChecked();
 expect(f.validationPosts).toEqual([]);expect(f.preparePosts).toEqual([]);clean(f);await page.screenshot({path:info.outputPath('ordinary-prepare-recovery.png')});
});
