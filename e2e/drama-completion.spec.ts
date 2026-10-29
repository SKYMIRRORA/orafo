import { expect,test } from '@playwright/test';
import { ids,prepare,recordLedger } from './help-test-fixtures';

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
