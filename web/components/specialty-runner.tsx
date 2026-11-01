'use client';
import {useEffect,useMemo,useRef,useState,useSyncExternalStore} from 'react';
import {z} from 'zod';
import {useSession} from './auth-gate';
import {EditorDraftStatus} from './editor-draft-status';
import {useCacheScope,cacheScopeNamespace} from '@/lib/orafo/cache';
import {useEditorDraft} from '@/lib/orafo/use-editor-draft';
import {getSnapshot,listProjectRows} from '@/lib/orafo/projects';
import {projectListPhaseFromError,projectListState,type ProjectListPhase} from '@/lib/orafo/project-list-state';
import { shownError } from '@/lib/orafo/shown-error';
import {SpecialtyRunnerClient,specialtyTasks,type SpecialtyTask,type SpecialtySelection,type SpecialtySources,type SpecialtyPrepared,type SpecialtyAdmission,type SpecialtyOperation} from '@/lib/orafo/specialty-runner';
import {getSessionScope,onSessionScope} from '@/lib/orafo/session-scope';
import type {Snapshot} from '@/lib/orafo/types';
import './specialty-runner.css';

export default function SpecialtyRunner({personaId,active,onManage}:{personaId:string;active:boolean;onManage:()=>void}){
 const {session}=useSession(),cache=useCacheScope(),sessionScope=useSyncExternalStore(onSessionScope,getSessionScope,getSessionScope);
 if(!session.developer||!specialtyTasks.some(row=>row.personaId===personaId))return null;
 const namespace=cache?cacheScopeNamespace(cache):null;
 return <section className="specialty-runner" aria-label="成员专项检查"><header><h2>专项检查</h2><p>选择原稿、正式交付或本人原评价，准备一次有明确来源的检查。结果仍需人工核对。</p></header>{namespace?<SpecialtyProjects key={`${namespace}:${personaId}:${sessionScope.generation}`} personaId={personaId} namespace={namespace} active={active} onManage={onManage}/>:<p role="status">正在核对当前账号与数据服务。</p>}</section>;
}
function SpecialtyProjects({personaId,namespace,active,onManage}:{personaId:string;namespace:string;active:boolean;onManage:()=>void}){
 const [projects,setProjects]=useState<{id:string;name:string}[]>([]),[projectId,setProject]=useState(''),[snapshot,setSnapshot]=useState<Snapshot|null>(null),[target,setTarget]=useState(''),[listPhase,setListPhase]=useState<ProjectListPhase>('loading'),[error,setError]=useState(''),[reload,setReload]=useState(0);
 useEffect(()=>{if(!active)return;let live=true;setListPhase('loading');setError('');setProjects([]);listProjectRows('active').then(rows=>{if(live){setProjects(rows);setListPhase('ready');}}).catch(cause=>{if(live){setProjects([]);setListPhase(projectListPhaseFromError(cause));setError(shownError(cause,'项目列表暂不可读，请重新读取。'));}});return()=>{live=false;};},[active,reload]);
 useEffect(()=>{let live=true;setSnapshot(null);setTarget('');if(!active||!projectId)return;getSnapshot(projectId).then(value=>{if(live&&value.project.id===projectId)setSnapshot(value);}).catch(()=>{if(live)setError('原工程读取失败，保留原编号后重新读取。');});return()=>{live=false;};},[projectId,reload,active]);
 const listEmpty=projectListState({phase:listPhase,count:projects.length,query:''});
 return <><div className="specialty-source-picker"><label>原工程<select aria-label="专项原工程" value={projectId} disabled={listPhase!=='ready'} onChange={event=>setProject(event.target.value)}><option value="">{listPhase==='loading'?'正在读取项目…':listPhase==='unauthorized'?'登录已失效':listPhase==='forbidden'?'没有权限':listPhase==='error'?'项目读不出来':'选择工程'}</option>{projects.map(row=><option key={row.id} value={row.id}>{row.name}</option>)}</select></label><label>原对象<select aria-label="专项原对象" value={target} disabled={!snapshot||listPhase!=='ready'} onChange={event=>setTarget(event.target.value)}><option value="">选择已保存对象</option>{snapshot?.entities.map(row=><option key={row.id} value={row.id}>{row.title||row.type} · {row.id.slice(0,8)}</option>)}</select></label>{listPhase==='error'&&<button type="button" onClick={()=>setReload(x=>x+1)}>{listEmpty?.action??'再试一次'}</button>}{listPhase==='ready'&&<button type="button" onClick={()=>setReload(x=>x+1)}>重新读取工程</button>}</div>
 {listPhase==='loading'&&listEmpty&&<p role="status">{listEmpty.title}</p>}
 {listPhase==='unauthorized'&&listEmpty&&<p role="alert">{listEmpty.title}</p>}
 {listPhase==='forbidden'&&listEmpty&&<p role="alert">{listEmpty.title}。这不是空列表，也不是读取失败。</p>}
 {listPhase==='error'&&listEmpty&&<p role="alert">{listEmpty.title}{error?` ${error}`:''}</p>}
 {listPhase==='ready'&&listEmpty&&<p role="status">{listEmpty.title}</p>}
 {listPhase==='ready'&&error&&!listEmpty&&<p role="alert">{error}</p>}
 {listPhase==='ready'&&snapshot&&target&&<SpecialtyForm key={`${namespace}:${projectId}:${snapshot.project.branchId}:${target}:${personaId}`} namespace={namespace} personaId={personaId} active={active} snapshot={snapshot} target={target} onManage={onManage}/>}</>;
}
const draftSchema=z.object({taskType:z.string(),goal:z.string().max(8000),blockId:z.string(),order:z.string(),factIds:z.array(z.string()),change:z.string().max(2000),deliveryId:z.string(),reopenedId:z.string(),evaluations:z.array(z.string()),deidentified:z.boolean()}).strict();
type Draft=z.infer<typeof draftSchema>;
const parseDraft=(value:unknown)=>{const parsed=draftSchema.safeParse(value);return parsed.success?parsed.data:null;};
function SpecialtyForm({namespace,personaId,active,snapshot,target,onManage}:{namespace:string;personaId:string;active:boolean;snapshot:Snapshot;target:string;onManage:()=>void}){
 const {session,refreshDeveloperAccess}=useSession(),tasks=specialtyTasks.filter(x=>x.personaId===personaId);
 const scope=useMemo(()=>({namespace,workspaceId:session.workspace.id,userId:session.user.id,projectId:snapshot.project.id,branchId:snapshot.project.branchId!,targetId:target,personaId}),[namespace,session.workspace.id,session.user.id,snapshot.project.id,snapshot.project.branchId,target,personaId]);
 const alive=useRef(true),activity=useRef({active,epoch:0});
 if(activity.current.active!==active)activity.current={active,epoch:activity.current.epoch+1};
 const epoch=activity.current.epoch;
 useEffect(()=>{alive.current=true;return()=>{alive.current=false;};},[]);
 const isCurrent=()=>alive.current&&activity.current.active&&activity.current.epoch===epoch;
 const client=useMemo(()=>new SpecialtyRunnerClient(scope,{assertCurrent:()=>{if(!alive.current||!activity.current.active||activity.current.epoch!==epoch)throw new Error('已离开原专项，原编号保留。');}}),[scope,epoch]);
 const local=useEditorDraft([namespace,scope.projectId,scope.branchId,target,personaId,'specialty-form'],parseDraft);
 const form:Draft=local.snapshot.value??{taskType:tasks[0].taskType,goal:'',blockId:'',order:'',factIds:[],change:'',deliveryId:'',reopenedId:'',evaluations:[],deidentified:false};
 const task=tasks.find(x=>x.taskType===form.taskType),type=(task??tasks[0]).taskType;
 const [sources,setSources]=useState<SpecialtySources|null>(null),[reload,setReload]=useState(0),[error,setError]=useState(''),[notice,setNotice]=useState(''),[busy,setBusy]=useState(false),[prepared,setPrepared]=useState<SpecialtyPrepared|null>(null),[admitted,setAdmission]=useState<SpecialtyAdmission|null>(null),[confirmed,setConfirmed]=useState(false),[ops,setOps]=useState<SpecialtyOperation[]>([]),[result,setResult]=useState<unknown>(null);
 const lock=useRef(false);
 useEffect(()=>{if(!active)return;let live=true;setSources(null);setPrepared(null);setConfirmed(false);void client.sources(type).then(value=>{if(live)setSources(value);}).catch(reason=>{if(live)setError(shownError(reason,'专业任务暂时无法读取，请重新核对。'));});void client.operations().then(rows=>{if(live)setOps(rows);}).catch(reason=>{if(live)setError(shownError(reason,'专业任务暂时无法读取，请重新核对。'));});return()=>{live=false;};},[client,type,reload,active]);
 function change(next:Partial<Draft>){local.client.setValue({...form,...next});setPrepared(null);setConfirmed(false);setError('');}
 async function perform(action:()=>Promise<void>){if(lock.current||!isCurrent())return;lock.current=true;setBusy(true);setError('');setNotice('');try{if(!await refreshDeveloperAccess())throw new Error('开发者权限已失效，请恢复权限后重新核对。');if(!isCurrent())return;await action();}catch(reason){if(isCurrent())setError(shownError(reason,'专业任务暂时无法读取，请重新核对。'));}finally{if(isCurrent()){try{const rows=await client.operations();if(isCurrent())setOps(rows);}catch{/* Preserve the original operation on authority failure. */}if(isCurrent())setBusy(false);}else if(alive.current)setBusy(false);lock.current=false;}}
 function selection():SpecialtySelection{
  if(!sources||!sources.available||!task)throw new Error('须先读取此专项的实际来源。');
  if(task.kind==='canon'){
   if(!form.blockId||form.order.trim()===''||!/^\d+$/.test(form.order))throw new Error('请选择原稿故事点，并明确填写故事时间顺序。');
   return {profileRef:sources.profileRef,canon:{storyPoint:{blockId:form.blockId,order:Number(form.order)},factIds:form.factIds,...(type==='canon.change_impact'?{proposedChange:form.change}:{})}};
  }
  if(task.kind==='delivery')return {profileRef:sources.profileRef,delivery:{deliveryRevisionId:form.deliveryId,...(type==='delivery.reopen.review'?{reopenedProjectId:form.reopenedId}:{})}};
  if(!form.deidentified)throw new Error('须先在原评价中确认本次材料已去敏。');
  return {profileRef:sources.profileRef,evaluation:{evaluationIds:form.evaluations,deidentifiedConfirmed:true}};
 }
 async function prepare(){local.client.flush();if(!local.client.getSnapshot().saved)throw new Error('输入尚未保存，请保留原文后再试。');const value=await client.prepare(type,selection(),form.goal,snapshot);if(isCurrent()){setPrepared(value);setConfirmed(false);setNotice('来源和限额已固定，请核对后另行确认运行。');}}
 const unavailable=busy||ops.some(row=>row.state==='pending')||!active;
 return <div className="specialty-form"><EditorDraftStatus snapshot={local.snapshot} onRestore={id=>{local.client.restore(id);setPrepared(null);setConfirmed(false);}}/><label>本次专项<select aria-label="本次专项" value={type} disabled={unavailable} onChange={event=>change({taskType:event.target.value,blockId:'',factIds:[],deliveryId:'',reopenedId:'',evaluations:[]})}>{tasks.map(row=><option key={row.taskType} value={row.taskType}>{row.label}</option>)}</select></label>
 <div className="specialty-source-status"><p>{sources?`实际来源 ${sources.coverage.returned} 项${sources.coverage.complete?'':'，列表未完整读取'}`:'正在核对原来源。'}</p>{sources&&!sources.available&&<p>当前来源尚不能准备本专项。<small>{sources.blockingCodes.join('、')}</small></p>}<button type="button" disabled={busy} onClick={()=>setReload(x=>x+1)}>重新核对来源</button><button type="button" onClick={onManage}>维护原岗位工具与限额</button></div>
 {task?.kind==='canon'&&sources?.canon&&<fieldset disabled={unavailable}><legend>固定故事点与正史断言</legend><label>原稿故事点<select aria-label="专项故事点" value={form.blockId} onChange={e=>change({blockId:e.target.value})}><option value="">请选择原稿块</option>{sources.canon.blocks.map(row=><option key={row.blockId} value={row.blockId}>{row.label}</option>)}</select></label><label>作者声明的故事时间顺序<input aria-label="专项故事时间" type="number" min="0" max="1000000" value={form.order} onChange={e=>change({order:e.target.value})}/></label><p>顺序仅表达本次作者声明，系统不会从集数或叙述顺序推断角色已经知情。</p>{sources.canon.facts.map(row=><label className="specialty-check" key={row.id}><input type="checkbox" checked={form.factIds.includes(row.id)} onChange={e=>change({factIds:e.target.checked?[...form.factIds,row.id]:form.factIds.filter(x=>x!==row.id)})}/>{row.claim}</label>)}{type==='canon.change_impact'&&<label>本次拟议变更<textarea aria-label="专项拟议变更" maxLength={2000} value={form.change} onChange={e=>change({change:e.target.value})}/></label>}</fieldset>}
 {task?.kind==='delivery'&&sources?.delivery&&<fieldset disabled={unavailable}><legend>固定交付与实际回开来源</legend><label>正式交付版本<select aria-label="专项正式交付" value={form.deliveryId} onChange={e=>change({deliveryId:e.target.value})}><option value="">请选择正式版本</option>{sources.delivery.revisions.map(row=><option key={row.id} value={row.id}>第 {row.ordinal} 版 · {row.id.slice(0,8)}</option>)}</select></label>{type==='delivery.reopen.review'&&<label>实际回开工程<select aria-label="专项回开工程" value={form.reopenedId} onChange={e=>change({reopenedId:e.target.value})}><option value="">请选择原导入记录对应工程</option>{sources.delivery.reopenedProjects.map(row=><option key={row.projectId} value={row.projectId}>{row.name} · 来源修订 {row.sourceRevision}</option>)}</select></label>}<p>文件、时长与兼容证据按原交付读取。模型建议不等于实际播放或外部软件验收。</p></fieldset>}
 {task?.kind==='evaluation'&&sources?.evaluation&&<fieldset disabled={unavailable}><legend>本人原例与固定版本</legend>{sources.evaluation.items.length===0&&<p>此范围没有可选的本人原评价。</p>}{sources.evaluation.items.map(row=><label className="specialty-check" key={row.evaluationId}><input type="checkbox" checked={form.evaluations.includes(row.evaluationId)} onChange={e=>change({evaluations:e.target.checked?[...form.evaluations,row.evaluationId]:form.evaluations.filter(x=>x!==row.evaluationId)})}/><span>定义 {row.definitionRef.id} · 修订 {row.definitionRef.revision}<small>原任务 {row.taskId.slice(0,8)} · {row.verdict} · {row.score} 分</small></span></label>)}<label className="specialty-check"><input type="checkbox" checked={form.deidentified} onChange={e=>change({deidentified:e.target.checked})}/>我已在原评价中确认本次材料已去敏，并明确选入本次检查。</label><p>版本比较需要同输入、不同固定版本的两份原评价。不据不完整样本推断因果，也不会自动发布配置。</p></fieldset>}
 <label>本次要求<textarea aria-label="专项本次要求" value={form.goal} maxLength={8000} disabled={unavailable} onChange={e=>change({goal:e.target.value})}/></label><button type="button" disabled={unavailable||!sources?.available||!form.goal.trim()} onClick={()=>void perform(prepare)}>固定来源并准备专项</button>
 {prepared&&<section className="specialty-confirm" aria-label="专项运行确认"><h3>核对本次执行范围</h3><p>{prepared.approvalRequired}</p><dl><dt>岗位固定版本</dt><dd>{prepared.preparationPolicy.definitionRef.id} · {prepared.preparationPolicy.definitionRef.revision}</dd><dt>专项固定版本</dt><dd>{prepared.preparationPolicy.specialtyProfileRef.id} · {prepared.preparationPolicy.specialtyProfileRef.revision}</dd></dl><p>最多 {prepared.request.budget.maxSteps} 次文字调用，每次最多 {prepared.request.budget.maxOutputTokens} 输出 token。</p><label className="specialty-check"><input type="checkbox" checked={confirmed} disabled={unavailable} onChange={e=>setConfirmed(e.target.checked)}/>我已核对固定来源和执行上限，明确批准本次专项文字运行。</label><button type="button" disabled={unavailable||!confirmed} onClick={()=>void perform(async()=>{const reply=await client.admit(prepared);if(isCurrent()){setAdmission(reply);setConfirmed(false);setPrepared(null);setNotice('原专项已受理，可按原编号读取执行与候选。');}})}>确认运行本次专项</button></section>}
 {error&&<p role="alert">{error}</p>}{notice&&<p role="status">{notice}</p>}
 <section aria-label="专项原操作历史"><h3>原操作与恢复</h3>{ops.length===0?<p>此范围尚无专项操作。</p>:<ul>{ops.map(row=><li key={row.id}><span>{row.kind==='prepare'?'固定来源':'确认运行'} · {row.state==='pending'?'结果待核对':row.state==='accepted'?'已接收':'未受理'}<code>{row.id}</code></span>{row.state!=='rejected'&&<button type="button" disabled={busy||!active} onClick={()=>void perform(async()=>{const value=await client.recover(row.id);if(!isCurrent())return;if(value.prepared){setPrepared(value.prepared);setConfirmed(false);}if(value.admission)setAdmission(value.admission);setNotice('已沿原编号恢复；未新增运行请求。');})}>查询原操作</button>}</li>)}</ul>}</section>
 {admitted&&<section aria-label="专项原运行"><h3>原运行与候选</h3><p>Run <code>{admitted.runId}</code></p><button type="button" disabled={busy||!active} onClick={()=>void perform(async()=>{const value=await client.plan(admitted.planId);if(isCurrent())setResult(value);})}>读取原运行和结果</button>{result!==null&&<details open><summary>原执行、实际读取与待审结果</summary><pre>{JSON.stringify(result,null,2)}</pre></details>}</section>}
 </div>;
}
