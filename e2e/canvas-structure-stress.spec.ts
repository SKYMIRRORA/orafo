import { mkdir,writeFile,readFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import os from 'node:os';
import path from 'node:path';
import { expect,test,type Page } from '@playwright/test';
import { prepare } from './help-test-fixtures';
import { canvasStructureStressSnapshot } from './canvas-structure-stress.fixture';
import { snapshotToProject } from '../web/lib/orafo/mapping';
import { collectGraph,graphEdges,facingAnchors,edgePath } from '../web/lib/studio';
const evidence=path.resolve(process.env.ORAFO_CANVAS_STRESS_EVIDENCE??'.local/canvas-structure-stress');
const draft='未发送的原创作要求：结构压力测试结束后继续编辑，不能发出生成。';
const stats=(values:number[])=>{const sorted=[...values].sort((a,b)=>a-b);return {count:values.length,p50:sorted[Math.ceil(values.length*.5)-1],p95:sorted[Math.ceil(values.length*.95)-1],max:sorted.at(-1)};};
async function installSampler(page:Page){await page.evaluate(()=>{
 const state=(window as any).__canvasStress={samples:[] as any[],frames:[] as number[],longTasks:[] as any[],pending:null as any,lastRAF:0,active:false};
 const raf=(time:number)=>{if(state.active&&state.lastRAF)state.frames.push(time-state.lastRAF);state.lastRAF=time;requestAnimationFrame(raf);};requestAnimationFrame(raf);
 try{new PerformanceObserver(list=>{if(state.active)state.longTasks.push(...list.getEntries().map(e=>({start:e.startTime,duration:e.duration})));}).observe({entryTypes:['longtask']});}catch{}
 const selected=()=>[...document.querySelectorAll('.graph-node.free-node-selected')].map(e=>(e as HTMLElement).dataset.node).sort().join(',');
 state.arm=(kind:string,warmup:boolean,expectedId:string)=>{if(state.pending)throw Error('Previous sample still pending');state.pending={kind,warmup,expectedId,beforeTransform:(document.querySelector('.canvas-world') as HTMLElement).style.transform,beforeSelected:selected()};};
 const input=(event:Event)=>{const p=state.pending;if(!p||p.start!==undefined||!event.isTrusted)return;const target=event.target as Element;if(p.kind==='wheel'&&event.type==='wheel'&&target.closest('.free-stage')||p.kind==='selection'&&event.type==='pointerdown'&&target.closest('.graph-node')){p.start=performance.now();p.trusted=true;p.target={tag:target.tagName,nodeId:target.closest<HTMLElement>('[data-node]')?.dataset.node,heading:!!target.closest('.node-name'),interactive:!!target.closest('button,a,input,textarea,select,audio,video,.node-try,.node-talk,.node-candidates,.node-port,.node-add,.node-run'),path:event.composedPath().filter((item):item is Element=>item instanceof Element).slice(0,8).map(item=>({tag:item.tagName,class:item.getAttribute('class'),nodeId:(item as HTMLElement).dataset.node}))};const previousRAF=state.lastRAF;requestAnimationFrame(time=>{p.inputFrameSpan=time-previousRAF;});}};
 window.addEventListener('wheel',input,true);window.addEventListener('pointerdown',input,true);
 new MutationObserver(()=>{const p=state.pending;if(!p||p.start===undefined||p.dom!==undefined)return;const selection=selected(),changed=p.kind==='wheel'?(document.querySelector('.canvas-world') as HTMLElement).style.transform!==p.beforeTransform:selection!==p.beforeSelected;if(!changed)return;p.dom=performance.now();p.selectedAfter=selection;requestAnimationFrame(()=>requestAnimationFrame(()=>{state.samples.push({...p,inputToDOM:p.dom-p.start,inputToSecondRAF:performance.now()-p.start});state.pending=null;}));}).observe(document.querySelector('.free-workspace')!,{subtree:true,attributes:true,attributeFilter:['style','class']});
 });}
async function geometry(page:Page){return page.evaluate(()=>{
 const stage=document.querySelector('.free-stage') as HTMLElement,box=stage.getBoundingClientRect();const nodes=[...document.querySelectorAll<HTMLElement>('.graph-node[data-node]')];
 return {stage:{x:box.x,y:box.y,width:box.width,height:box.height,display:getComputedStyle(stage).display,visibility:getComputedStyle(stage).visibility},nodes:nodes.length,nodeKinds:Object.fromEntries(['script','character','shot'].map(kind=>[kind,document.querySelectorAll(`.graph-${kind}[data-node]`).length])),paths:document.querySelectorAll('svg.graph-edges > path').length,laidOutNodes:nodes.filter(e=>!!e.getClientRects().length&&getComputedStyle(e).visibility==='visible').length,visibleNodes:nodes.filter(e=>{const r=e.getBoundingClientRect();return r.right>box.left&&r.left<box.right&&r.bottom>box.top&&r.top<box.bottom;}).length,bodyOverflow:document.documentElement.scrollWidth-innerWidth};
 });}
async function selectTargets(page:Page){return page.evaluate(()=>[...document.querySelectorAll<HTMLElement>('.graph-node .node-name strong')].map(e=>{const r=e.getBoundingClientRect(),node=e.closest<HTMLElement>('[data-node]')!;return {id:node.dataset.node!,selected:node.classList.contains('free-node-selected'),x:r.x+Math.min(r.width,100)/2,y:r.y+r.height/2};}).filter(p=>{const hit=document.elementFromPoint(p.x,p.y);return p.x>20&&p.y>104&&p.x<innerWidth-25&&p.y<innerHeight-45&&hit?.closest<HTMLElement>('[data-node]')?.dataset.node===p.id&&!!hit.closest('.node-name')&&!hit.closest('button,a,input,textarea,select');}));}
for(const width of [1280,390,320])test(`production ordinary App: 200 nodes and 500 paths, ${width}px`,async({page,browser})=>{
 await page.setViewportSize({width,height:840});
 const requested=canvasStructureStressSnapshot();expect(requested.entities).toHaveLength(200);expect(requested.relations).toHaveLength(460);
 const {snapshot,ledger}=await prepare(page,{project:true,savedDraft:draft,snapshot:requested});const original=JSON.stringify(snapshot);
 await expect(page.getByRole('textbox',{name:'给创作助手的要求',exact:true})).toHaveValue(draft);
 await page.getByRole('tab',{name:'工作流',exact:true}).click();await page.evaluate(()=>document.fonts.ready);
 await expect(page.locator('.graph-node[data-node]')).toHaveCount(200);await expect(page.locator('svg.graph-edges > path')).toHaveCount(500);
 expect((await page.locator('.graph-node[data-node]').evaluateAll(nodes=>nodes.map(node=>(node as HTMLElement).dataset.node!).sort()))).toEqual(snapshot.entities.map(entity=>entity.id).sort());
 const mapped=snapshotToProject(snapshot),expectedNodes=new Map(collectGraph(mapped.project).map(node=>[node.id,node]));expect(mapped.index.virtual.script).toBeUndefined();expect(mapped.project.script.id).toBe(snapshot.entities[0].id);
 const expectedPaths=graphEdges(mapped.project).map(edge=>{const anchors=facingAnchors(expectedNodes.get(edge.from)!,expectedNodes.get(edge.to)!);return {...edge,d:edgePath(anchors.start,anchors.end)};});expect(expectedPaths).toHaveLength(500);expect(new Set(expectedPaths.map(edge=>edge.d)).size).toBe(500);
 const paths=()=>page.locator('svg.graph-edges > path').evaluateAll(nodes=>nodes.map(node=>node.getAttribute('d')!).sort());expect(await paths()).toEqual(expectedPaths.map(edge=>edge.d).sort());
 const before=await geometry(page);expect(before.nodeKinds).toEqual({script:1,character:40,shot:159});
 const targets=(await selectTargets(page)).filter(target=>!target.selected).slice(0,2),canInteract=before.stage.width>0&&before.stage.height>0&&before.stage.display!=='none'&&before.stage.visibility==='visible'&&targets.length===2;
 let raw:any={samples:[],frames:[],longTasks:[]};
 if(canInteract){
  const profiling=process.env.ORAFO_CANVAS_STRESS_PROFILE==='1',cdp=profiling?await page.context().newCDPSession(page):null;
  if(cdp){await cdp.send('Profiler.enable');await cdp.send('Profiler.start');}
  await installSampler(page);await page.evaluate(()=>{(window as any).__canvasStress.active=true;});
  try{for(let cycle=0;cycle<56;cycle++)for(const kind of ['wheel','selection']){
   const target=kind==='selection'?(await selectTargets(page)).find(target=>target.id===targets[cycle%2].id&&!target.selected):targets[0];expect(target).toBeDefined();
   await page.mouse.move(target!.x,target!.y);
   if(kind==='selection')expect(await page.evaluate(({x,y,id})=>{const hit=document.elementFromPoint(x,y);return hit?.closest<HTMLElement>('[data-node]')?.dataset.node===id&&!!hit.closest('.node-name')&&!hit.closest('button,a,input,textarea,select');},target!)).toBe(true);
   await page.evaluate(({kind,warmup,id})=>(window as any).__canvasStress.arm(kind,warmup,id),{kind,warmup:cycle<8,id:target!.id});
   if(kind==='wheel')await page.mouse.wheel(cycle%2?8:-8,cycle%2?6:-6);
   else await page.mouse.click(target!.x,target!.y);
   try{await page.waitForFunction(()=>(window as any).__canvasStress.pending===null,null,{timeout:10000});}catch(error){await mkdir(evidence,{recursive:true});await writeFile(path.join(evidence,`incomplete-${width}.json`),JSON.stringify({cycle,kind,targets,before,current:await geometry(page),sampler:await page.evaluate(()=>(window as any).__canvasStress)},null,2));throw error;}
   expect(await page.locator('.graph-node[data-node]').count()).toBe(200);expect(await page.locator('svg.graph-edges > path').count()).toBe(500);
  }}catch(error){await mkdir(evidence,{recursive:true});await writeFile(path.join(evidence,`failed-round-${width}.json`),JSON.stringify({targets,before,current:await geometry(page),sampler:await page.evaluate(()=>(window as any).__canvasStress)},null,2));throw error;}
  raw=await page.evaluate(()=>{const s=(window as any).__canvasStress;s.active=false;return {samples:s.samples,frames:s.frames,longTasks:s.longTasks};});
  await mkdir(evidence,{recursive:true});await writeFile(path.join(evidence,`samples-${width}.json`),JSON.stringify(raw,null,2));
  if(cdp){await mkdir(evidence,{recursive:true});await writeFile(path.join(evidence,`cpu-${width}.json`),JSON.stringify((await cdp.send('Profiler.stop')).profile));await cdp.detach();}
  for(const kind of ['wheel','selection'])expect(raw.samples.filter((s:any)=>s.kind===kind&&!s.warmup)).toHaveLength(48);
  for(const sample of raw.samples.filter((s:any)=>s.kind==='selection')){expect(sample.trusted).toBe(true);expect(sample.target).toMatchObject({nodeId:sample.expectedId,heading:true,interactive:false});expect(sample.target.path.length).toBeGreaterThan(1);expect(sample.selectedAfter).toBe(sample.expectedId);}
 }
 const after=await geometry(page);expect(await paths()).toEqual(expectedPaths.map(edge=>edge.d).sort());await expect(page.getByRole('textbox',{name:'给创作助手的要求',exact:true})).toHaveValue(draft);expect(JSON.stringify(snapshot)).toBe(original);expect(ledger.writes).toEqual([]);expect(ledger.unhandled).toEqual([]);expect(ledger.pageErrors).toEqual([]);expect(ledger.externalNavigation).toEqual([]);
 const measured=raw.samples.filter((s:any)=>!s.warmup),summary=Object.fromEntries(['wheel','selection'].map(kind=>[kind,Object.fromEntries(['inputToDOM','inputToSecondRAF','inputFrameSpan'].map(metric=>[metric,stats(measured.filter((s:any)=>s.kind===kind).map((s:any)=>s[metric]))]))]));
 const index=await readFile(path.join(process.env.ORAFO_CANVAS_STRESS_DIST!,'index.html'));
 const receipt={productionSourceBaseline:process.env.ORAFO_CANVAS_STRESS_SOURCE??null,harnessHead:execFileSync('git',['rev-parse','HEAD'],{encoding:'utf8'}).trim(),browser:browser.version(),profiling:process.env.ORAFO_CANVAS_STRESS_PROFILE==='1',resourceControl:'No CPU/GPU throttling or competing-workload isolation; desktop mouse at narrow CSS widths, not physical mobile.',platform:{node:process.version,os:os.release(),cpu:os.cpus()[0]?.model,logicalCPUs:os.cpus().length,totalMemory:os.totalmem()},productionIndexSHA256:createHash('sha256').update(index).digest('hex'),width,before,after,targets,canInteract,limitation:canInteract?null:'This viewport does not expose two actual unobstructed canvas nodes; no forced canvas or substitute selection samples.',method:'8 warmup pairs, then 48 wheel + 48 trusted pointer selections alternating the same two entity IDs. Each heading is re-hit-tested after pointer movement; the real composed path must exclude controls and the committed selected ID must match. Any bad hit fails the round, no samples trimmed. Browser capture to observed transform/selection mutation, then second RAF; RAF opportunities are not GPU present or C08/media/deployment acceptance. Nearest-rank p95.',summary,raw,...ledger};
 await mkdir(evidence,{recursive:true});await writeFile(path.join(evidence,`stress-${width}.json`),JSON.stringify(receipt,null,2));await page.screenshot({path:path.join(evidence,`stress-${width}.png`)});
 console.log(JSON.stringify({width,before,canInteract,summary}));
});
