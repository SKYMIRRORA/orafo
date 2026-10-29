import { readFileSync } from 'node:fs';
import { mkdir, writeFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { prepare } from './help-test-fixtures';
import { parseTeamCatalog } from '../web/lib/orafo/creative-team-center';
import { professionalTextLimits } from '../web/lib/orafo/developer-agent-runner';

// Current Go default DTO, exported without a service or model invocation.
const catalogDTO=JSON.parse(readFileSync('.local/next-recipe/catalog.json','utf8'));
const catalog=parseTeamCatalog(catalogDTO);
const base='/api/v1/developer/creative-team',runtime='/api/v1/runtime/drama-agents/v1';
const at='2026-10-29T00:00:00Z',sha=(value:string)=>value.repeat(64);

test('ordinary member production explicitly freezes the novel slot and recovers the same prepare after reload',async({page},info)=>{
  const f=await prepare(page,{developer:true,listedProject:true,savedDraft:'',startPath:'/#home'});
  const personaId='head_writer',source=catalog.personas.find(row=>row.personaId===personaId)!;
  const target=f.snapshot.entities.find(row=>row.type==='script'||row.type==='text')!;
  expect(target).toBeTruthy();
  const definitionRef={kind:'definition' as const,id:personaId,revision:1,digest:sha('a')};
  const recipe=structuredClone(catalog.recipeTemplates.find(row=>row.workType==='novel')!);
  for(const slot of recipe.slots)slot.definitionRef={...definitionRef,id:slot.personaId};
  const selectedSlot=recipe.slots.find(slot=>slot.personaId===personaId)!;selectedSlot.slotId='novel_original_writer';
  const recipeRef={kind:'recipe' as const,id:'novel',revision:3,digest:sha('c')};
  const selection={recipeRef,slotId:selectedSlot.slotId};
  const unknown:string[]=[],writes:{path:string;body:Record<string,any>}[]=[],prepared=new Map<string,unknown>();
  let wrongPolicy=false;
  await page.route('**/api/v1/developer/creative-team/**',route=>{
    const request=route.request(),url=new URL(request.url()),kind=url.searchParams.get('kind'),key=url.searchParams.get('key');
    const fail=()=>{unknown.push(`${request.method()} ${url.pathname}${url.search}`);return route.fulfill({status:500,json:{code:'unexpected_recipe_fixture',message:'Unregistered request'}});};
    if(request.method()!=='GET')return fail();
    if(url.pathname===`${base}/catalog`&&!url.search)return route.fulfill({json:catalogDTO});
    if(url.pathname!==`${base}/documents`||[...url.searchParams.keys()].sort().join(',')!=='key,kind,limit')return fail();
    if(kind==='definition'&&key===personaId){
      const ref={...definitionRef,revision:2,digest:sha('b')};
      return route.fulfill({json:{kind,key,workspaceId:f.session.workspace.id,headRevision:2,activationRevision:2,enabled:true,activeRef:ref,versions:[{kind,key,revision:2,digest:ref.digest,document:source.definition,state:'active',createdBy:f.session.user.id,createdAt:at}],coverage:'all'}});
    }
    if(kind==='recipe'&&key==='novel')return route.fulfill({json:{kind,key,workspaceId:f.session.workspace.id,headRevision:3,activationRevision:1,enabled:true,activeRef:recipeRef,versions:[{kind,key,revision:3,digest:recipeRef.digest,document:recipe,state:'active',createdBy:f.session.user.id,createdAt:at}],coverage:'all'}});
    return fail();
  });
  await page.route('**/api/v1/runtime/personal/conversations?personaId=head_writer',route=>route.fulfill({json:{personaId,memberConversationsVersion:1,conversations:[],nextCursor:null}}));
  await page.route('**/api/v1/runtime/developer-agent-media/v1/policy?*',route=>{
    const request=route.request(),url=new URL(request.url());
    expect(request.method()).toBe('GET');expect([...url.searchParams.keys()].sort()).toEqual(['branchId','personaId','projectId']);
    expect(url.searchParams.get('projectId')).toBe(f.snapshot.project.id);expect(url.searchParams.get('branchId')).toBe(f.snapshot.project.branchId);expect(url.searchParams.get('personaId')).toBe(personaId);
    return route.fulfill({json:{personaId,definitionRef:{...definitionRef,revision:2,digest:sha('b')},enabled:true,limits:null,capabilities:[]}});
  });
  const policy=(chosen:boolean)=>({projectId:f.snapshot.project.id,branchId:f.snapshot.project.branchId,targetObjectId:target.id,taskType:'professional.head_writer',roleId:personaId,roleRevision:1,available:true,policyDigest:sha(chosen?'d':'e'),definitionSource:'creative_team',definitionRef:chosen?definitionRef:{...definitionRef,revision:2,digest:sha('b')},...(chosen?{recipeRef,slotId:wrongPolicy?'another_slot':selectedSlot.slotId,memberName:selectedSlot.memberName}:{}),limits:{...professionalTextLimits},model:'synthetic-local-only'});
  await page.route('**/api/v1/runtime/drama-agents/v1/**',route=>{
    const request=route.request(),url=new URL(request.url());
    const fail=()=>{unknown.push(`${request.method()} ${url.pathname}${url.search}`);return route.fulfill({status:500,json:{code:'unexpected_recipe_fixture',message:'Unregistered request'}});};
    if(request.method()==='GET'&&url.pathname===`${runtime}/memories`){
      expect([...url.searchParams.keys()].sort()).toEqual(['branchId','limit','projectId','targetObjectId']);
      expect(url.searchParams.get('projectId')).toBe(f.snapshot.project.id);expect(url.searchParams.get('branchId')).toBe(f.snapshot.project.branchId);expect(url.searchParams.get('targetObjectId')).toBe(target.id);expect(url.searchParams.get('limit')).toBe('30');
      return route.fulfill({json:{items:[],nextCursor:'',hasMore:false}});
    }
    if(request.method()==='GET'&&url.pathname===`${runtime}/prepare-policy`){
      const raw=url.searchParams.get('teamRecipeSelection');
      expect([...url.searchParams.keys()].sort()).toEqual(['branchId','projectId','targetObjectId','taskType',...(raw?['teamRecipeSelection']:[])].sort());
      expect(url.searchParams.get('projectId')).toBe(f.snapshot.project.id);expect(url.searchParams.get('branchId')).toBe(f.snapshot.project.branchId);expect(url.searchParams.get('targetObjectId')).toBe(target.id);expect(url.searchParams.get('taskType')).toBe('professional.head_writer');
      if(raw)expect(JSON.parse(raw)).toEqual(selection);
      return route.fulfill({json:policy(!!raw)});
    }
    if(request.method()==='POST'&&url.pathname===`${runtime}/plans/prepare`){
      const body=request.postDataJSON();writes.push({path:url.pathname,body});expect(body.teamRecipeSelection).toEqual(selection);expect(body.expectedPolicyDigest).toBe(sha('d'));
      const value={commandId:body.commandId,request:body,roleId:personaId,inputDigest:sha('f'),configurationId:'synthetic-local-only',preparationPolicy:policy(true),frozen:{objectId:target.id,objectRevision:target.revision,title:target.title,type:target.type,content:target.content??'',properties:target.properties??{}},resources:[{inputRefId:'professional-source',id:target.id,kind:'entity',revision:target.revision,digest:sha('a'),data:{content:target.content??''}}]};
      prepared.set(body.commandId,value);return route.fulfill({json:value});
    }
    const match=url.pathname.match(/\/prepares\/([a-f0-9-]+)$/);
    if(request.method()==='GET'&&match&&prepared.has(match[1])&&[...url.searchParams.keys()].sort().join(',')==='branchId,projectId')return route.fulfill({json:prepared.get(match[1])});
    return fail();
  });
  async function open(){
    await page.goto('/#developer/creative-team/head_writer');
    await page.getByRole('button',{name:'专业制作',exact:true}).click();
    const runner=page.getByRole('region',{name:'运行系统智能体',exact:true});
    await runner.getByRole('combobox',{name:'智能体运行工程',exact:true}).selectOption(f.snapshot.project.id);
    await runner.getByRole('combobox',{name:'智能体运行来源对象',exact:true}).selectOption(target.id);
    return runner;
  }
  let runner=await open();
  await runner.getByRole('textbox',{name:'智能体运行要求',exact:true}).fill('仅核对本次小说写作职责，不启动其他成员。');
  await runner.getByRole('combobox',{name:'本次团队配方',exact:true}).selectOption('novel');
  await expect(runner).toContainText(`槽位 ${selectedSlot.slotId}`);
  await expect(runner).toContainText('岗位定义 v1');
  await runner.getByRole('button',{name:'准备并核对执行范围',exact:true}).click();
  await expect(runner.getByRole('region',{name:'专业任务执行确认',exact:true})).toBeVisible();
  await expect(runner.getByRole('checkbox',{name:'确认岗位版本来源和文字调用费用范围',exact:true})).toBeEnabled();
  await expect(runner.getByRole('button',{name:'确认并运行此岗位',exact:true})).toBeDisabled();
  expect(writes).toHaveLength(1);
  await mkdir('.local/next-recipe/browser',{recursive:true});
  for(const width of [1440,390,320]){
    await page.setViewportSize({width,height:1000});
    await runner.getByRole('combobox',{name:'本次团队配方',exact:true}).scrollIntoViewIfNeeded();
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);
    await page.screenshot({path:info.outputPath(`recipe-runtime-${width}.png`),animations:'disabled'});
  }
  await page.reload();runner=await open();
  await runner.locator('summary').filter({hasText:'原操作记录（1）'}).click();
  await runner.getByRole('button',{name:'读取原准备',exact:true}).click();
  await expect(runner.getByRole('region',{name:'专业任务执行确认',exact:true})).toBeVisible();
  await expect(runner.getByRole('combobox',{name:'本次团队配方',exact:true})).toHaveValue('novel');
  await expect(runner).toContainText(`槽位 ${selectedSlot.slotId}`);
  await expect(runner.getByRole('checkbox',{name:'确认岗位版本来源和文字调用费用范围',exact:true})).not.toBeChecked();
  expect(writes).toHaveLength(1);
  await runner.getByRole('button',{name:'返回修改要求',exact:true}).click();wrongPolicy=true;
  await runner.getByRole('button',{name:'准备并核对执行范围',exact:true}).click();
  await expect(runner.getByRole('alert')).toBeVisible();expect(writes).toHaveLength(1);
  expect(unknown).toEqual([]);expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.writes).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
  await writeFile(info.outputPath('request-summary.json'),JSON.stringify({writes:writes.map(value=>({path:value.path,commandId:value.body.commandId,taskType:value.body.taskType,selection:value.body.teamRecipeSelection})),modelCalls:0,unhandled:unknown,pageErrors:f.ledger.pageErrors},null,2));
});
