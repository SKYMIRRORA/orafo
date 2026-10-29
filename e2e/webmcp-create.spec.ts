import { expect, test } from '@playwright/test';
import { manualSkillFixture } from './skill-manual-fixture';
import { recordLedger } from './help-test-fixtures';

test.beforeEach(async({page})=>{
 await page.addInitScript(()=>{
  const tools=new Map<string,{execute:(value:unknown)=>Promise<unknown>}>();
  Object.defineProperty(document,'modelContext',{configurable:true,value:{registerTool(tool:{name:string;execute:(value:unknown)=>Promise<unknown>},options:{signal:AbortSignal}){
   tools.set(tool.name,tool);options.signal.addEventListener('abort',()=>{if(tools.get(tool.name)===tool)tools.delete(tool.name);},{once:true});
  }}});
  (window as any).__registeredProjectTools=tools;
 });
});
test.afterEach(recordLedger);

for(const kind of ['agent','video','image','audio'])test(`registered create_local_project creates ${kind} without starting planning`,async({page})=>{
 const f=await manualSkillFixture(page);
 // Available text planning makes a missing manual mode observable. This is
 // the real App callback over a synthetic browser registration bridge, not
 // evidence of a browser's native WebMCP discovery implementation.
 await page.route('**/api/v1/runtime/capabilities',route=>route.fulfill({json:{capabilities:[{id:'text.generate',available:true}]}}));
 await expect.poll(()=>page.evaluate(()=>(window as any).__registeredProjectTools.has('create_local_project'))).toBe(true);
 const result=await page.evaluate(async kind=>await (window as any).__registeredProjectTools.get('create_local_project').execute({title:'只创建本机项目',prompt:'制作一段30秒的故事，角色穿过雨夜回家。',kind}),kind);
 expect(result).toEqual({id:f.snapshot.project.id,title:'只创建本机项目',status:'created',view:'editor'});
 await expect(page.locator('.free-workspace:visible')).toBeVisible();
 expect(f.posts).toHaveLength(1);expect(f.posts[0].body.name).toBe('只创建本机项目');
 // Initial project graph commands are part of creating the empty workspace.
 // The fixture validates that command allow-list; a planning Runtime POST is
 // a separate effect and must never follow this explicit create-only tool.
 expect(f.ledger.writes.filter(value=>!value.startsWith('POST /commands '))).toEqual(['POST /api/v1/projects']);
 expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});

test('registered project tool rejects invalid arguments before creating or planning',async({page})=>{
 const f=await manualSkillFixture(page);
 await expect.poll(()=>page.evaluate(()=>(window as any).__registeredProjectTools.has('create_local_project'))).toBe(true);
 const errors=await page.evaluate(async()=>{
  const tool=(window as any).__registeredProjectTools.get('create_local_project'),results=[];
  for(const input of [null,{title:' ',prompt:'原输入',kind:'video'},{title:'有效标题',prompt:'原输入',kind:'other'}]){
   try{await tool.execute(input);results.push('accepted');}catch(error){results.push((error as Error).message);}
  }
  return results;
 });
 expect(errors).toEqual(['需要项目参数','项目参数无效','项目参数无效']);
 expect(f.posts).toEqual([]);expect(f.commands).toEqual([]);expect(f.ledger.writes).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});

test('the real App creates a project when the browser lacks native randomUUID',async({page})=>{
 // HTTP LAN browsers may expose secure random bytes without randomUUID. The
 // fixture removes that one API before the production entry module executes;
 // it does not claim that this loopback origin is an actual LAN deployment.
 await page.addInitScript(()=>{
  Object.defineProperty(globalThis.crypto,'randomUUID',{configurable:true,writable:true,value:undefined});
  (window as any).__uuidWasMissingAtStartup=typeof globalThis.crypto.randomUUID==='undefined';
 });
 const f=await manualSkillFixture(page);
 await expect.poll(()=>page.evaluate(()=>(window as any).__registeredProjectTools.has('create_local_project'))).toBe(true);
 expect(await page.evaluate(()=>(window as any).__uuidWasMissingAtStartup)).toBe(true);
 const result=await page.evaluate(async()=>await (window as any).__registeredProjectTools.get('create_local_project').execute({title:'安全随机数兼容工程',prompt:'只创建工程，保留原输入。',kind:'video'}));
 expect(result).toEqual({id:f.snapshot.project.id,title:'安全随机数兼容工程',status:'created',view:'editor'});
 await expect(page.locator('.free-workspace:visible')).toBeVisible();
 expect(f.posts).toHaveLength(1);
 expect(f.posts[0].operationId).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
 expect(f.ledger.writes.filter(value=>!value.startsWith('POST /commands '))).toEqual(['POST /api/v1/projects']);
 expect(f.ledger.unhandled).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);
});
