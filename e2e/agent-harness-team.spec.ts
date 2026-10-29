import {writeFile} from 'node:fs/promises';
import {expect,test,type Locator,type Page} from '@playwright/test';
import type {TeamItem,TeamSnapshot} from '../web/lib/orafo/project-collaboration';
import {evidence,ids,prepare,recordLedger} from './help-test-fixtures';

// Actual App bundle over static HTTP, with strict browser API fixtures. The
// prepare/admit responses below are UI protocol fixtures, not PostgreSQL or
// model-execution evidence. Returning to an item must never bind by itself.
const title='专项原文稿',itemTitle='保留原对白的局部修订';
const original='本页原有要求：保留人物称呼和最后一行🎬。\n这一段尚未提交，也不能被事项目标覆盖。';
const mainDraft='项目协作前未发送的助手草稿。';
const itemId='a3417fb5-0d37-482d-851f-991adbf98511';
const taskId='a4417fb5-0d37-482d-851f-991adbf98511';
const runId='a5417fb5-0d37-482d-851f-991adbf98511';
const otherId='a6417fb5-0d37-482d-851f-991adbf98511';
const inputDigest='a'.repeat(64),policyDigest='b'.repeat(64);
const drama=(page:Page)=>page.getByRole('dialog',{name:'文字返工与审校',exact:true});
const teamDialog=(page:Page)=>page.getByRole('dialog',{name:'项目协作',exact:true});
const context=(page:Page)=>drama(page).getByRole('region',{name:'本次项目事项范围',exact:true});
const instruction=(page:Page)=>drama(page).getByRole('textbox',{name:'文字返工要求',exact:true});

async function setup(page:Page){
 const f=await prepare(page,{project:true,savedDraft:mainDraft,startPath:'/#home',mutateSnapshot:s=>{
  const entity=s.entities.find(row=>row.id===ids.story)!;entity.type='script';entity.title=title;entity.content='林岚：把那封信留下。\n原稿最后一行。';
 }});
 const originalRevision=f.snapshot.entities.find(row=>row.id===ids.story)!.revision;
 const item:TeamItem={id:itemId,revision:1,cycle:1,title:itemTitle,goal:'把第一句对白改得简短，保留结尾与人物关系。',createdBy:f.session.user.id,assigneeId:f.session.user.id,reviewerIds:[],targets:[{kind:'entity',id:ids.story,revision:originalRevision}],protected:[{kind:'entity',id:ids.char1,revision:f.snapshot.entities.find(row=>row.id===ids.char1)!.revision}],dependsOn:[],dueDate:'',completion:'reviewed',acceptance:'accepted',state:'accepted',cancelled:false,executions:[]};
 const team:TeamSnapshot={projectId:ids.project,branchId:ids.branch,items:[item],members:[{id:f.session.user.id,name:f.session.user.name,role:'owner'},{id:otherId,name:'另一位编辑',role:'editor'}],coverage:{limit:200,returned:1,truncated:false},sharingBoundary:'只有正式成果和有限摘要共享；原作者执行范围保持。'};
 const reads:string[]=[],allowedWrites:{method:string;path:string;body:Record<string,any>}[]=[];
 let allowPreparation=false,allowAdmission=false,plan:any=null;
 await page.route(`**/api/v1/projects/${ids.project}/team**`,async route=>{
  const request=route.request(),url=new URL(request.url()),path=url.pathname;
  if(request.method()!=='GET'){f.ledger.writes.push(`${request.method()} ${path}`);return route.abort('blockedbyclient');}
  if(url.searchParams.get('branchId')!==ids.branch||url.searchParams.getAll('branchId').length!==1||[...url.searchParams.keys()].some(k=>k!=='branchId')||![`/api/v1/projects/${ids.project}/team`,`/api/v1/projects/${ids.project}/team/executions`].includes(path)){f.ledger.unhandled.push(path+url.search);return route.abort('blockedbyclient');}
  reads.push(path+url.search);f.ledger.reads.push(path+url.search);
  return route.fulfill({json:path.endsWith('/executions')?{plans:plan?[{planId:plan.id,actorId:f.session.user.id,profile:'drama-agents-v1',state:'queued',tasks:[{taskId,role:'episode_writer',name:'局部返工',generation:1,runId,state:'queued'}]}]:[],coverage:{limit:50,returned:plan?1:0,truncated:false}}:team});
 });
 const limits={inputTokenLimit:200000,outputTokenLimit:4096,maxModelSteps:3,maxToolCalls:8,maxContextBytes:1000000,maxContextItems:16,maxObservationFrames:0,maxAudioSeconds:0,deadlineMs:900000,maxSchemaRepairRounds:0,maxSemanticReworkRounds:1};
 const policy={projectId:ids.project,branchId:ids.branch,targetObjectId:ids.story,taskType:'episode.revise',roleId:'episode_writer',roleRevision:1,available:true,policyDigest,definitionSource:'legacy_builtin',limits,memoryPolicy:{mode:'disabled'},knowledgePolicy:{mode:'disabled'}};
 await page.route('**/api/v1/runtime/**',async route=>{
  const request=route.request(),url=new URL(request.url()),path=url.pathname,base='/api/v1/runtime/drama-agents/v1';
  const bad=()=>{f.ledger.unhandled.push(`${request.method()} ${path}${url.search}`);return route.abort('blockedbyclient');};
  if(request.method()==='GET'){
   if(!path.startsWith(base)&&path!=='/api/v1/runtime/plans')return route.fallback();
   if(url.searchParams.get('projectId')!==ids.project||url.searchParams.get('branchId')!==ids.branch)return bad();
   reads.push(path+url.search);f.ledger.reads.push(path+url.search);
   if(path==='/api/v1/runtime/plans')return route.fulfill({json:{plans:plan?[plan]:[]}});
   if(path===`${base}/prepare-policy`&&url.searchParams.get('targetObjectId')===ids.story&&url.searchParams.get('taskType')==='episode.revise')return route.fulfill({json:policy});
   if(path===`${base}/memories`&&url.searchParams.get('targetObjectId')===ids.story&&url.searchParams.get('limit')==='30'&&[...url.searchParams.keys()].every(key=>['projectId','branchId','targetObjectId','limit'].includes(key)))return route.fulfill({json:{items:[],nextCursor:'',hasMore:false}});
   // Dedicated plan reads have no query in the actual client, handled below.
   return bad();
  }
  const body=request.postDataJSON() as Record<string,any>;
  if(request.method()!=='POST'||body.projectId!==ids.project||body.branchId!==ids.branch)return bad();
  if(path===`${base}/plans/prepare`&&allowPreparation){
   allowedWrites.push({method:'POST',path,body});
   return route.fulfill({json:{commandId:body.commandId,inputDigest,request:body,frozen:{objectId:ids.story,objectRevision:body.expectedObjectRevision},resources:[],roleId:'episode_writer',configurationId:'static-fixture-only',approvalRequired:'explicit',inputVector:{},preparationPolicy:policy}});
  }
  if(path===`${base}/plans`&&allowAdmission&&allowedWrites.length===1&&body.prepareCommandId===allowedWrites[0].body.commandId&&body.expectedInputDigest===inputDigest){
   allowedWrites.push({method:'POST',path,body});
   const spec={roleId:'episode_writer',targetObjectId:ids.story,goal:allowedWrites[0].body.goal};
   plan={id:body.commandId,revision:1,state:'queued',scope:{workspaceId:f.session.workspace.id,actorId:f.session.user.id,projectId:ids.project,branchId:ids.branch},domainProfile:{kind:'drama-agents-v1'},spec:{goal:spec.goal,tasks:[spec]},tasks:[{id:taskId,revision:1,generation:1,runId,state:'queued',spec}],artifacts:[],handoffs:[]};
   return route.fulfill({json:{commandId:body.commandId,planId:plan.id,taskId,generation:1,runId,inputDigest}});
  }
  f.ledger.writes.push(`${request.method()} ${path}`);return route.abort('blockedbyclient');
 });
 // Exact read-only original IDs; do not let a broad fixture manufacture plans.
 await page.route('**/api/v1/runtime/drama-agents/v1/plans/*',async route=>{
  const request=route.request(),path=new URL(request.url()).pathname;
  if(request.method()==='GET'&&plan&&path===`/api/v1/runtime/drama-agents/v1/plans/${plan.id}`){reads.push(path);f.ledger.reads.push(path);return route.fulfill({json:plan});}
  return route.fallback();
 });
 await page.route('**/api/v1/runtime/drama-agents/v1/plans/*/findings',async route=>{
  const request=route.request(),path=new URL(request.url()).pathname;
  if(request.method()==='GET'&&plan&&path===`/api/v1/runtime/drama-agents/v1/plans/${plan.id}/findings`){reads.push(path);f.ledger.reads.push(path);return route.fulfill({json:{findings:[]}});}
  return route.fallback();
 });
 await page.goto(`/#editor/${ids.project}`,{waitUntil:'networkidle'});
 await expect(page.getByRole('textbox',{name:'给创作助手的要求',exact:true})).toHaveValue(mainDraft);
 return{...f,item,team,reads,allowedWrites,originalRevision,allowPrepare:()=>{allowPreparation=true;},allowAdmit:()=>{allowAdmission=true;},getPlan:()=>plan};
}
async function openText(page:Page){
 // The workbench restores its last local view after reload. Enter through the
 // normal editor only when that existing view has not already reopened it.
 if(!await drama(page).isVisible()){
  const script=page.getByRole('dialog',{name:`剧本编辑器 · ${title}`,exact:true});
  if(!await script.isVisible())await page.getByRole('button',{name:title,exact:true}).last().click();
  await script.getByRole('button',{name:'文字返工',exact:true}).click();
 }
 await expect(drama(page)).toBeVisible();await expect(instruction(page)).toBeEnabled();
}
async function establishDraft(page:Page){
 await openText(page);await instruction(page).fill(original);
 await drama(page).getByRole('button',{name:'返回文稿',exact:true}).click();
 const script=page.getByRole('dialog',{name:`剧本编辑器 · ${title}`,exact:true});
 await script.getByRole('button',{name:'返回画布',exact:true}).click();
}
async function openFromItem(page:Page){
 await page.getByRole('button',{name:'项目协作',exact:true}).click();
 await expect(teamDialog(page)).toBeVisible();
 await teamDialog(page).locator('.pc-list button').filter({hasText:itemTitle}).click();
 await teamDialog(page).getByRole('button',{name:'打开本事项的文字准备',exact:true}).click();
 await expect(context(page)).toBeVisible();await expect(instruction(page)).toHaveValue(original);
}
async function contained(page:Page,dialog:Locator,width:number){
 await expect.poll(()=>dialog.evaluate(element=>{const b=element.getBoundingClientRect();return b.left>=-1&&b.top>=-1&&b.right<=innerWidth+1&&b.bottom<=innerHeight+1&&element.scrollWidth<=element.clientWidth+1;})).toBe(true);
 expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);
 const bounds=await dialog.boundingBox();expect(bounds!.width).toBeLessThanOrEqual(width+1);return bounds;
}
function clean(f:Awaited<ReturnType<typeof setup>>){expect(f.ledger.writes).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);expect(f.ledger.popups).toBe(0);expect(f.ledger.externalNavigation).toEqual([]);}
test.afterEach(recordLedger);

for(const width of[1440,390,320])test(`accepted script item keeps its draft, requires inclusion, and returns to the original task at ${width}`,async({page},info)=>{
 const f=await setup(page);await establishDraft(page);await page.setViewportSize({width,height:900});
 await openFromItem(page);const bounds=await contained(page,drama(page),width);
 expect(f.allowedWrites).toEqual([]);
 await drama(page).getByRole('button',{name:'准备并核对执行范围',exact:true}).click();
 await expect(drama(page).getByRole('alert')).toContainText('先核对并加入');expect(f.allowedWrites).toEqual([]);
 const beforeInclude=f.reads.length;
 await context(page).getByRole('button',{name:'核对并加入这次准备',exact:true}).click();
 await expect(context(page).getByRole('button',{name:'重新核对本次事项范围',exact:true})).toBeVisible();
 await expect.poll(()=>f.reads.slice(beforeInclude).filter(s=>s.startsWith(`/api/v1/projects/${ids.project}/team?`)).length).toBeGreaterThan(0);
 await expect(instruction(page)).toHaveValue(original);expect(f.allowedWrites).toEqual([]);
 f.allowPrepare();await drama(page).getByRole('button',{name:'准备并核对执行范围',exact:true}).click();
 await expect(drama(page).getByLabel('文字执行确认')).toBeVisible();
 expect(f.allowedWrites).toHaveLength(1);expect(f.allowedWrites[0].body.goal).toContain(f.item.goal);expect(f.allowedWrites[0].body.goal).toContain(original);expect(f.allowedWrites[0].body.goal).toContain('保持不变');
 await expect(instruction(page)).toHaveValue(original);await expect(drama(page).getByRole('button',{name:'确认并执行文字任务',exact:true})).toBeDisabled();
 await page.screenshot({path:info.outputPath(`item-prepared-${width}.png`)});
 f.allowAdmit();await drama(page).getByRole('checkbox',{name:'确认以上原稿、要求与调用额度'}).check();
 await drama(page).getByRole('button',{name:'确认并执行文字任务',exact:true}).click();
 await expect(context(page).getByRole('button',{name:'回到事项关联此次原任务',exact:true})).toBeVisible();
 const writesBeforeReturn=f.allowedWrites.length;expect(writesBeforeReturn).toBe(2);
 await context(page).getByRole('button',{name:'回到事项关联此次原任务',exact:true}).click();
 await expect(teamDialog(page)).toBeVisible();
 await expect(teamDialog(page).getByText('已返回原事项并选中本次原任务。核对当前安排后，明确点击“关联”；没有新增执行或提交成果。',{exact:true})).toBeVisible();
 await expect(teamDialog(page).getByRole('combobox',{name:'绑定原执行任务',exact:true})).toHaveValue(`${f.getPlan().id}:${taskId}:1`);
 await expect(teamDialog(page).getByRole('button',{name:'关联',exact:true})).toBeEnabled();
 expect(f.allowedWrites).toHaveLength(writesBeforeReturn);expect(f.item.executions).toEqual([]);
 await contained(page,teamDialog(page),width);await page.screenshot({path:info.outputPath(`item-return-${width}.png`)});
 await teamDialog(page).getByRole('button',{name:'Close',exact:true}).click();
 await expect(page.getByRole('textbox',{name:'给创作助手的要求',exact:true})).toHaveValue(mainDraft);
 clean(f);await writeFile(`${evidence}/team-creative-${width}.json`,JSON.stringify({scope:'actual App static HTTP / mocked API only; no PG or model evidence',width,bounds,reads:f.reads,allowedWrites:f.allowedWrites,returnDidNotPost:true,ledger:f.ledger},null,2));
});

for(const change of['reassigned','target revision'] as const)test(`reloaded item navigation rechecks ${change} before preparing`,async({page},info)=>{
 const f=await setup(page);await establishDraft(page);await openFromItem(page);
 await context(page).getByRole('button',{name:'核对并加入这次准备',exact:true}).click();
 await expect(context(page).getByRole('button',{name:'重新核对本次事项范围',exact:true})).toBeVisible();
 await expect(instruction(page)).toHaveValue(original);
 // A real reload drops component state; only this browser's saved draft and
 // item navigation survive. No admission or approval is restored.
 await page.reload({waitUntil:'networkidle'});await openText(page);
 await expect(context(page)).toBeVisible();await expect(instruction(page)).toHaveValue(original);
 const before=f.reads.length;
 if(change==='reassigned'){f.item.assigneeId=otherId;f.item.revision++;f.item.acceptance='pending';}
 else f.snapshot.entities.find(row=>row.id===ids.story)!.revision++;
 f.allowPrepare();await drama(page).getByRole('button',{name:'准备并核对执行范围',exact:true}).click();
 await expect(drama(page).getByRole('alert')).toContainText(change==='reassigned'?'事项或目标':'目标或保护对象已改版');
 await expect.poll(()=>f.reads.slice(before).some(s=>s.startsWith(`/api/v1/projects/${ids.project}/team?`))).toBe(true);
 expect(f.allowedWrites).toEqual([]);await expect(instruction(page)).toHaveValue(original);await expect(drama(page).getByLabel('文字执行确认')).toHaveCount(0);
 clean(f);await page.screenshot({path:info.outputPath(`reloaded-${change.replace(' ','-')}.png`)});
 await writeFile(`${evidence}/team-reloaded-${change.replace(' ','-')}.json`,JSON.stringify({scope:'actual App static HTTP / mocked API only',change,reads:f.reads.slice(before),allowedWrites:f.allowedWrites,ledger:f.ledger},null,2));
});
