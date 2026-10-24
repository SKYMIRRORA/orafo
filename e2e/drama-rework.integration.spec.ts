import { randomUUID } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

// Run only against TestDramaReworkBrowserFixturePG + compiled local web. The
// supplier is a local deterministic HTTP peer; persistence and Runtime are real.
const BASE='http://127.0.0.1:5276';
const ORIGINAL='她看见封口破损，停在桌边。';
const REVISED='她掀起信封，盯住破损的封口，伸出的手停在桌边。';
function faultSQL(sql:string){
 const fixture=JSON.parse(readFileSync(resolve('.local/integration-verification/g3-browser/ready.json'),'utf8'));
 expect(fixture.api).toBe('http://127.0.0.1:8876');expect(fixture.isolatedSchema).toBe(true);expect(fixture.schema).toMatch(/^http_[0-9a-f]{8}$/);
 return execFileSync('C:/Users/qianye/Documents/ChatGPT/orafo/.local/auth-pg-isolated-20261023/runtime/pgsql/bin/psql.exe',['postgres://orafo_integration@127.0.0.1:55631/orafo_integration?sslmode=disable','-X','-v','ON_ERROR_STOP=1','-A','-t','-c',`SET search_path TO ${fixture.schema}; ${sql}`],{encoding:'utf8',windowsHide:true}).trim();
}
async function request(api:APIRequestContext,path:string,method='GET',data?:unknown){
 const session=await (await api.get('/api/v1/auth/session')).json();
 return api.fetch(`/api/v1${path}`,{method,headers:{Origin:BASE,'X-CSRF-Token':session.csrfToken},...(data===undefined?{}:{data})});
}
async function call(api:APIRequestContext,path:string,method='GET',data?:unknown){const r=await request(api,path,method,data);const body=await r.json();expect(r.ok(),`${method} ${path}: ${r.status()} ${JSON.stringify(body)}`).toBe(true);return body;}
async function command(api:APIRequestContext,p:any,type:string,payload:any,ids:string[],revisions:Record<string,number>={}){
 const session=await (await api.get('/api/v1/auth/session')).json();const id=randomUUID();return call(api,`/projects/${p.id}/commands`,'POST',{schemaVersion:1,commandId:id,correlationId:id,type,workspaceId:session.workspace.id,projectId:p.id,branchId:p.branchId,actor:{kind:'user',id:session.user.id},scope:{entityIds:ids},expectedRevisions:revisions,payload});
}
async function prepareAndRun(page:Page){await page.getByRole('button',{name:'准备并核对执行范围',exact:true}).click();await expect(page.getByLabel('文字执行确认')).toBeVisible();await page.getByRole('checkbox',{name:'确认以上原稿、要求与调用额度'}).check();await page.getByRole('button',{name:'确认并执行文字任务',exact:true}).click();await expect(page.getByRole('button',{name:'刷新原任务',exact:true})).toBeEnabled();}
async function refresh(page:Page){await page.getByRole('button',{name:'刷新原任务',exact:true}).click();await expect(page.getByRole('button',{name:'刷新原任务',exact:true})).toBeEnabled();}
async function handoff(page:Page){await expect(page.getByRole('button',{name:'交给审校',exact:true})).toBeVisible();await page.getByRole('button',{name:'交给审校',exact:true}).click();await expect(page.getByRole('button',{name:'刷新原任务',exact:true})).toBeEnabled();}
async function readyCandidate(page:Page,api:APIRequestContext){
 const name=`G3文字回套-${randomUUID().slice(0,8)}`;
 const p=await call(api,'/projects','POST',{name,kind:'blank',description:'实际隔离回套验收'});
 const entity=randomUUID(),doc=randomUUID(),block=randomUUID(),empty=randomUUID(),keep=randomUUID();
 await command(api,p,'entity.create',{id:entity,type:'script',title:name,content:ORIGINAL,properties:{},x:240,y:120},[entity]);
 await command(api,p,'script.initialize',{id:doc,entityId:entity,blocks:[{id:block,kind:'raw',text:ORIGINAL,lineage:[randomUUID()]},{id:empty,kind:'raw',text:''},{id:keep,kind:'raw',text:'这一段和空块应完整保留。'}],scenes:[]},[entity],{[entity]:1});
 const before=await call(api,`/projects/${p.id}`);
 await page.goto(`/#editor/${p.id}`);
 await page.getByRole('button',{name,exact:true}).last().click();
 await page.getByRole('button',{name:'文字返工',exact:true}).click();
 await expect(page.getByRole('dialog',{name:'文字返工与审校',exact:true})).toBeVisible();
 for(const width of [1440,390,320]){await page.setViewportSize({width,height:900});await expect.poll(()=>page.getByRole('dialog',{name:'文字返工与审校',exact:true}).evaluate(el=>{const r=el.getBoundingClientRect(),body=el.querySelector('.drama-workspace-body')!,s=getComputedStyle(el);return r.left>=0&&r.top>=0&&r.right<=innerWidth+1&&r.bottom<=innerHeight+1&&body.scrollWidth<=body.clientWidth+1? 'contained':JSON.stringify({left:r.left,right:r.right,top:r.top,bottom:r.bottom,width:innerWidth,height:innerHeight,scroll:body.scrollWidth,client:body.clientWidth,cssWidth:s.width,minWidth:s.minWidth,transition:s.transition,animation:s.animation});})).toBe('contained');}
 await page.setViewportSize({width:1440,height:900});
 await page.getByLabel('文字工作类型').selectOption('episode.draft');await prepareAndRun(page);
 let plan:any;
 await expect.poll(async()=>{const v=await call(api,`/runtime/plans?projectId=${p.id}&branchId=${p.branchId}`);const summary=v.plans.find((v:any)=>v.domainProfile?.kind==='drama-agents-v1');if(summary)plan=await call(api,`/runtime/drama-agents/v1/plans/${summary.id}`);return plan?.artifacts?.some((v:any)=>v.report.taskType==='episode.draft');},{timeout:20000}).toBe(true);
 const writer=plan.tasks[0].id;
 await refresh(page);await page.getByRole('button',{name:'查看差异候选',exact:true}).last().click();
 await page.getByLabel('文字工作类型').selectOption('script.audit');await prepareAndRun(page);await handoff(page);
 await expect.poll(async()=>{const v=await call(api,`/runtime/drama-agents/v1/plans/${plan.id}/findings`);return v.findings.length;}).toBe(1);
 await refresh(page);await page.getByLabel('文字工作类型').selectOption('episode.revise');
 await page.getByRole('checkbox',{name:/EPISODE_UNFILMABLE_ACTION/}).check();await prepareAndRun(page);
 await expect.poll(async()=>{plan=await call(api,`/runtime/drama-agents/v1/plans/${plan.id}`);return plan.artifacts.some((v:any)=>v.taskId===writer&&v.generation===2&&v.report.taskType==='episode.revise');}).toBe(true);
 await refresh(page);await page.locator('.drama-task-artifact').filter({hasText:'局部返工'}).getByRole('button',{name:'查看差异候选'}).click();
 await expect(page.getByLabel('原候选差异')).toContainText(ORIGINAL);await expect(page.getByLabel('原候选差异')).toContainText(REVISED);
 await expect(page.getByRole('button',{name:'采用到原稿并保存'})).toBeDisabled();
 await prepareAndRun(page);await handoff(page);
 await expect.poll(async()=>{const v=await call(api,`/runtime/drama-agents/v1/plans/${plan.id}/findings`);return v.findings[0]?.resolved;}).toBe(true);
 await refresh(page);await page.locator('.drama-task-artifact').filter({hasText:'局部返工'}).getByRole('button',{name:'查看差异候选'}).click();
 await expect(page.getByLabel('原审校结论')).toContainText('可提交人工采用');
 const afterReview=await call(api,`/projects/${p.id}`);expect(afterReview.scripts.find((v:any)=>v.id===doc).document).toEqual(before.scripts.find((v:any)=>v.id===doc).document);
 const artifact=plan.artifacts.find((v:any)=>v.taskId===writer&&v.generation===2);
 let read=await call(api,`/runtime/drama-agents/v1/plans/${plan.id}/candidates/${artifact.id}`);
 // Task contract acceptance remains distinct from human canonical adoption.
 plan=await call(api,`/runtime/drama-agents/v1/plans/${plan.id}`);const review=read.reviews.find((v:any)=>v.eligible),reviewTask=plan.tasks.find((v:any)=>v.id===review.taskId);
 await call(api,`/runtime/drama-agents/v1/plans/${plan.id}/inputs`,'POST',{messageId:randomUUID(),kind:'accept',taskIds:[reviewTask.id],expectedPlanRevision:plan.revision,expectedTaskRevisions:{[reviewTask.id]:reviewTask.revision}});
 await expect.poll(async()=>{plan=await call(api,`/runtime/drama-agents/v1/plans/${plan.id}`);return plan.artifacts.find((v:any)=>v.id===review.artifactId)?.disposition;}).toBe('accepted');
 read=await call(api,`/runtime/drama-agents/v1/plans/${plan.id}/candidates/${artifact.id}`);expect(read.reviews.find((v:any)=>v.artifactId===review.artifactId).eligible).toBe(true);
 await refresh(page);
 return {p,entity,doc,block,empty,keep,before,plan,writer,artifact,read};
}
test.beforeEach(async({context},info)=>{test.skip(info.project.use.baseURL!==BASE,'Run the dedicated isolated drama-rework.integration.config.ts and native PG fixture.');const r=await context.request.post('/api/v1/auth/setup',{headers:{Origin:BASE},data:{name:'G3隔离验收',password:'g3-isolated-only-password'}});if(r.status()===409)expect((await context.request.post('/api/v1/auth/login',{headers:{Origin:BASE},data:{name:'G3隔离验收',password:'g3-isolated-only-password'}})).ok()).toBe(true);else expect(r.status()).toBe(201);});

test('original task rework → full candidate → real independent review → explicit adoption, lost response and refresh',async({page,context,browser})=>{
 const f=await readyCandidate(page,context.request);
 const entity=f.before.entities.find((v:any)=>v.id===f.entity),doc=f.before.scripts.find((v:any)=>v.id===f.doc);
 const inBody={commandId:randomUUID(),reviewArtifactId:f.read.reviews.find((v:any)=>v.eligible).artifactId,expectedEntityRevision:entity.revision,expectedDocumentRevision:doc.revision,expectedDocumentDigest:f.read.candidate.baseDocumentDigest,editLeases:[]};
 const path=`/runtime/drama-agents/v1/plans/${f.plan.id}/candidates/${f.artifact.id}/adopt`;
 for(const bad of [{...inBody,expectedEntityRevision:entity.revision+1},{...inBody,reviewArtifactId:f.artifact.id}])expect((await request(context.request,path,'POST',bad)).status()).toBe(409);
 const outsider=await browser.newContext();await outsider.request.post(`${BASE}/api/v1/auth/register`,{headers:{Origin:BASE},data:{name:`G3另账号-${randomUUID().slice(0,8)}`,password:'g3-isolated-only-password'}});
 expect((await outsider.request.get(`${BASE}/api/v1/runtime/drama-agents/v1/plans/${f.plan.id}/candidates/${f.artifact.id}`)).status()).toBe(404);await outsider.close();
 let posted=0,adoptedBody:any;
 faultSQL(`CREATE FUNCTION g3_adoption_fault() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.type='script.save' AND NEW.correlation_id::text='${f.plan.id}' THEN RAISE EXCEPTION 'isolated adoption command failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER g3_adoption_fault BEFORE INSERT ON commands FOR EACH ROW EXECUTE FUNCTION g3_adoption_fault();`);
 await page.route('**/drama-agents/v1/plans/*/candidates/*/adopt',async route=>{posted++;adoptedBody=route.request().postDataJSON();
  const failed=await route.fetch();expect(failed.ok()).toBe(false);faultSQL('DROP TRIGGER g3_adoption_fault ON commands; DROP FUNCTION g3_adoption_fault();');
  expect(faultSQL(`SELECT (SELECT count(*) FROM drama_script_adoptions WHERE command_id='${adoptedBody.commandId}')+(SELECT count(*) FROM commands WHERE id='${adoptedBody.commandId}');`).split('\n').at(-1)).toBe('0');
  const untouched=await call(context.request,`/projects/${f.p.id}`);expect(untouched.scripts.find((v:any)=>v.id===f.doc).document).toEqual(doc.document);
  const [response,concurrent]=await Promise.all([route.fetch(),request(context.request,path,'POST',adoptedBody)]);expect(response.ok(),await response.text()).toBe(true);expect(concurrent.ok(),await concurrent.text()).toBe(true);await route.abort('failed');});
 await page.getByRole('checkbox',{name:'我已核对完整候选、差异和独立复验结论，采用到当前原稿。'}).check();
 await page.getByRole('button',{name:'采用到原稿并保存',exact:true}).click();
 await expect(page.getByText(/原操作待核对/)).toBeVisible();
 await page.getByRole('button',{name:'查询原操作',exact:true}).click();
 await expect(page.getByText('本次人工采用已完成服务端回读',{exact:true})).toBeVisible();expect(posted).toBe(1);
 const saved=await call(context.request,`/projects/${f.p.id}`);const canonical=saved.scripts.find((v:any)=>v.id===f.doc);
 expect(canonical.revision).toBe(doc.revision+1);expect(canonical.document.blocks[0].text).toBe(REVISED);expect(canonical.document.blocks[0].id).toBe(f.block);
 expect(canonical.document.blocks[0].lineage).toEqual(doc.document.blocks[0].lineage);expect(canonical.document.blocks.slice(1)).toEqual(doc.document.blocks.slice(1));expect(canonical.document.scenes).toEqual(doc.document.scenes);
 expect((await call(context.request,path,'POST',adoptedBody)).replayed).toBe(true);
 expect((await request(context.request,path,'POST',{...adoptedBody,reviewArtifactId:f.artifact.id})).status()).toBe(409);
 expect((await request(context.request,path,'POST',{...adoptedBody,expectedDocumentDigest:'a'.repeat(64)})).status()).toBe(409);
 expect((await call(context.request,`/projects/${f.p.id}`)).scripts.find((v:any)=>v.id===f.doc).revision).toBe(canonical.revision);
 const original=await call(context.request,`/runtime/drama-agents/v1/plans/${f.plan.id}`);expect(original.tasks.find((v:any)=>v.id===f.writer).generation).toBe(2);expect(original.artifacts.filter((v:any)=>v.taskId===f.writer)).toHaveLength(2);
 await page.screenshot({path:test.info().outputPath('adoption-recovered-desktop.png'),fullPage:true});
 const savedEntity=saved.entities.find((v:any)=>v.id===f.entity);
 await command(context.request,f.p,'script.save',{id:f.doc,blocks:canonical.document.blocks.map((v:any,i:number)=>i===0?{...v,text:'采用后的人工新稿仍应保留。'}:v),scenes:canonical.document.scenes},[f.entity],{[f.entity]:savedEntity.revision,[f.doc]:canonical.revision});
 const writes:string[]=[];page.on('request',req=>{if(req.method()==='POST'&&req.url().includes('/drama-agents/'))writes.push(req.url());});
 await page.reload();await page.getByRole('button',{name:f.p.name,exact:true}).last().click();await page.getByRole('button',{name:'文字返工',exact:true}).click();await page.getByLabel('原制作计划').selectOption(f.plan.id);await refresh(page);
 await page.locator('.drama-task-artifact').filter({hasText:'局部返工'}).getByRole('button',{name:'查看差异候选'}).click();
 await expect(page.getByLabel('原候选差异')).toContainText('已人工采用');
 await expect(page.getByRole('button',{name:'采用到原稿并保存'})).toHaveCount(0);
 await page.screenshot({path:test.info().outputPath('adoption-history-after-manual-edit.png'),fullPage:true});
 const recalled=await call(context.request,`/runtime/drama-agents/v1/plans/${f.plan.id}/candidates/${f.artifact.id}`);expect(recalled.adoption.commandId).toBe(adoptedBody.commandId);expect(recalled.adoption.artifactId).toBe(f.artifact.id);
 await page.locator('.drama-task-artifact').filter({hasText:'草拟全文'}).getByRole('button',{name:'查看差异候选'}).click();
 await page.getByRole('button',{name:'查询原操作',exact:true}).click();
 await expect(page.getByLabel('原候选差异')).toContainText('尚未采用');
 await expect(page.getByText('本次人工采用已完成服务端回读',{exact:true})).toHaveCount(0);
 await page.locator('.drama-task-artifact').filter({hasText:'局部返工'}).getByRole('button',{name:'查看差异候选'}).click();
 await expect(page.getByLabel('原候选差异')).toContainText('已人工采用');
 expect((await call(context.request,`/projects/${f.p.id}`)).scripts.find((v:any)=>v.id===f.doc).document.blocks[0].text).toBe('采用后的人工新稿仍应保留。');
 expect(writes).toEqual([]);
 await test.info().attach('original-identities.json',{body:JSON.stringify({planId:f.plan.id,writerTaskId:f.writer,generation:2,scriptDocumentId:f.doc,artifactId:f.artifact.id,adoptionCommandId:adoptedBody.commandId}),contentType:'application/json'});
});

test('manual edit wins over a reviewed stale candidate and preserves the current canonical draft',async({page,context})=>{
 const f=await readyCandidate(page,context.request);const old=f.before.scripts.find((v:any)=>v.id===f.doc),entity=f.before.entities.find((v:any)=>v.id===f.entity);
 const blocks=old.document.blocks.map((v:any,i:number)=>i===0?{...v,text:'人工新稿必须保留。'}:v);
 await command(context.request,f.p,'script.save',{id:f.doc,blocks,scenes:old.document.scenes},[f.entity],{[f.entity]:entity.revision,[f.doc]:old.revision});
 const response=await request(context.request,`/runtime/drama-agents/v1/plans/${f.plan.id}/candidates/${f.artifact.id}/adopt`,'POST',{commandId:randomUUID(),reviewArtifactId:f.read.reviews.find((v:any)=>v.eligible).artifactId,expectedEntityRevision:entity.revision,expectedDocumentRevision:old.revision,expectedDocumentDigest:f.read.candidate.baseDocumentDigest});expect(response.status()).toBe(409);
 await page.getByRole('checkbox',{name:'我已核对完整候选、差异和独立复验结论，采用到当前原稿。'}).check();await page.getByRole('button',{name:'采用到原稿并保存'}).click();
 await expect(page.getByRole('alert')).toContainText(/不同|变化|换版/);
 const saved=await call(context.request,`/projects/${f.p.id}`);expect(saved.scripts.find((v:any)=>v.id===f.doc).document.blocks[0].text).toBe('人工新稿必须保留。');
});
