"use client";

import { useEffect, useMemo, useRef, useState } from 'react';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { BoundedImageAutomationJournal, boundedImageRunPhase, type BoundedImagePlan } from '@/lib/orafo/bounded-image-automation';
import { cacheScopeKey, type CacheScope } from '@/lib/orafo/cache/scope';
import { getImageBatch, validateImageBatchReceipt, type ImageBatchRequest } from '@/lib/orafo/runtime-image-batch';
import { ImageBatchNotSentError } from '@/lib/orafo/image-batch-journal';
import { cancelRun, getRun, type RunRow } from '@/lib/orafo/runtime';
import { shownError } from '@/lib/orafo/shown-error';
import './bounded-image-automation.css';

type Props={open:boolean;onClose:()=>void;projectId:string;branchId:string;scope:CacheScope|null;targets:{id:string;title:string}[];initialTargetId:string;isCurrent:()=>boolean;onPrepare:(targetId:string,count:number)=>Promise<{request:ImageBatchRequest;title:string}>;onExecute:(request:ImageBatchRequest)=>Promise<void>;onRefresh:()=>Promise<unknown>};
const labels={review:'完整计划待批准',submitted:'原批次执行与自动核对中',paused:'已暂停，需核对原任务',finished:'本批原任务已结束',rejected:'本批未通过原准入',not_sent:'本批确认未派发'};
const matchesOriginalRun=(request:ImageBatchRequest,index:number,run:RunRow)=>run.id===request.items[index]?.id&&run.scope.projectId===request.projectId&&run.scope.branchId===request.branchId&&run.scope.objectIds?.length===1&&run.scope.objectIds[0]===request.targetObjectId&&run.modality==='image'&&run.goal===request.items[index].goal;
export function BoundedImageAutomation(props:Props){
 const [plan,setPlan]=useState<BoundedImagePlan|null>(null),[target,setTarget]=useState(props.initialTargetId),[count,setCount]=useState(2),[approved,setApproved]=useState(false),[busy,setBusy]=useState(false),[error,setError]=useState(''),[ready,setReady]=useState(false);
 const live=useRef(props);live.current=props;const lock=useRef(false),epoch=useRef(0),mounted=useRef(true);
 const realm=props.scope?cacheScopeKey(props.scope):'unverified';
 const current=()=>mounted.current&&live.current.open&&live.current.isCurrent();
 const journal=useMemo(()=>new BoundedImageAutomationJournal({projectId:props.projectId,branchId:props.branchId,getScope:()=>live.current.scope,isCurrent:current}),[realm,props.projectId,props.branchId]);
 useEffect(()=>{mounted.current=true;return()=>{mounted.current=false;epoch.current++;};},[]);
 useEffect(()=>{
  const token=++epoch.current;setApproved(false);setError('');setReady(false);setPlan(null);setTarget(props.targets.some(item=>item.id===props.initialTargetId)?props.initialTargetId:props.targets[0]?.id??'');
  if(!props.open||!props.scope)return;
  void journal.read().then(state=>{if(current()&&token===epoch.current){setPlan(state.active);setReady(true);}}).catch(cause=>{if(current()&&token===epoch.current)setError(shownError(cause,'原自动计划暂不可读取，没有发送。'));});
  return()=>{epoch.current++;};
 },[journal,props.open]);
 const perform=async(work:()=>Promise<void>)=>{if(lock.current||!current())return;lock.current=true;setBusy(true);setError('');try{await work();}catch(cause){if(current())setError(shownError(cause,'此操作尚未确认，原计划保留。'));}finally{lock.current=false;if(current())setBusy(false);}};
 const inspect=async(original:BoundedImagePlan)=>{
  const token=epoch.current,valid=()=>current()&&token===epoch.current;
  const raw=await getImageBatch(original.request.batchId,original.request.projectId,original.request.branchId);if(!valid())return;
  const receipt=await validateImageBatchReceipt(raw,original.request,original.requestDigest);if(!valid())return;
  if(receipt.state==='rejected'){setPlan(await journal.observe(original.id,'rejected',[],receipt.message||'原批次未接单，没有创建子任务。'));return;}
  const runs=await Promise.all(receipt.children.map(child=>getRun(child.runId)));if(!valid())return;
  if(runs.some((run,index)=>!matchesOriginalRun(original.request,index,run)))throw new Error('原子任务的身份或固定范围不一致，没有继续核对。');
  const phase=boundedImageRunPhase(runs),unknown=phase==='paused',finished=phase==='finished';
  const next=await journal.observe(original.id,phase,runs.map(run=>({id:run.id,state:run.state})),unknown?'原任务结果待核对。自动跟踪已暂停；已接单的原批次仍可能执行，只读取原编号，不再创建任务。':finished?'原任务均已结束。结果仍是待审候选，费用与交付以原账本和文件回执为准。':'按原编号自动读取进度，不追加调用或自动采用。');
  if(valid()){setPlan(next);if(finished)await live.current.onRefresh();}
 };
 useEffect(()=>{
  if(!props.open||plan?.phase!=='submitted'||busy)return;
  const timer=setTimeout(()=>{void perform(async()=>{try{await inspect(plan);}catch(cause){if(current())setPlan(await journal.observe(plan.id,'paused',plan.runs,shownError(cause,'原批次暂不可读取，已暂停。请核对原编号，不会重发。')));}});},2500);
  return()=>clearTimeout(timer);
 },[props.open,plan,busy,journal]);
 const prepare=()=>perform(async()=>{const made=await live.current.onPrepare(target,count);if(!current())return;const saved=await journal.prepare(made.request,made.title);if(current()){setPlan(saved);setApproved(false);}});
 const execute=()=>perform(async()=>{
  if(!plan||plan.phase!=='review'||!approved)return;
  const original=await journal.claim(plan.id);if(!current())return;setPlan(original);setApproved(false);
  try{await live.current.onExecute(original.request);if(current())await inspect(original);}
  catch(cause){if(current())setPlan(await journal.observe(original.id,cause instanceof ImageBatchNotSentError?'not_sent':'paused',[],shownError(cause,'派发结果暂不可确认，只能核对原批次，不会自动重新发送。')));}
 });
 const recover=()=>perform(async()=>{if(!plan||plan.phase==='review')return;try{await inspect(plan);}catch(cause){if(current())setPlan(await journal.observe(plan.id,'paused',plan.runs,shownError(cause,'原批次仍未读到，原身份保留，不会重发。')));}});
 const stop=()=>perform(async()=>{
  if(!plan||plan.phase!=='submitted')return;
  const rows=await Promise.all(plan.request.items.map(item=>getRun(item.id)));if(!current())return;
  if(rows.some((run,index)=>!matchesOriginalRun(plan.request,index,run)))throw new Error('原任务范围无法核对，没有发送停止操作。');
  if(boundedImageRunPhase(rows)==='paused'){setPlan(await journal.observe(plan.id,'paused',plan.runs,'原任务结果待核对，只能读取原编号，没有发送停止或重新生成。'));return;}
  for(const run of rows){if(!current())return;if(['queued','running'].includes(run.state))await cancelRun(run);}
  if(current())await inspect(plan);
 });
 const canPrepare=ready&&(!plan||['review','finished','rejected','not_sent'].includes(plan.phase));
 return <Dialog open={props.open} onOpenChange={open=>{if(!open)props.onClose();}}><DialogContent className="canvas-surface bounded-automation-dialog"><DialogHeader><DialogTitle>有界自动出图计划</DialogTitle><DialogDescription>先核对单张卡片的完整范围和总报价，再批准自动执行本批2至4张图片。普通分镜与图像卡可用，剧本、人物场景专用制作、视频和音频保留原入口。</DialogDescription></DialogHeader>
  {!props.scope&&<p role="status">当前账号和数据服务尚未核对，没有读取或执行计划。</p>}
  {error&&<p role="alert">{error}</p>}{!ready&&props.scope&&<button type="button" disabled={busy} onClick={()=>{void perform(async()=>{const saved=await journal.read();if(current()){setPlan(saved.active);setReady(true);}});}}>重新读取原计划</button>}
  {canPrepare&&<div className="bounded-automation-prepare"><label>已有分镜或图像卡<select aria-label="自动出图目标" value={target} disabled={busy} onChange={event=>setTarget(event.target.value)}><option value="">选择已有节点</option>{props.targets.map(item=><option key={item.id} value={item.id}>{item.title}</option>)}</select></label><label>本批图片<select aria-label="自动出图张数" value={count} disabled={busy} onChange={event=>setCount(Number(event.target.value))}>{[2,3,4].map(number=><option value={number} key={number}>{number} 张</option>)}</select></label><button type="button" disabled={busy||!target} onClick={()=>{void prepare();}}>{plan?'重新准备并保留旧计划':'保存材料并读取完整报价'}</button></div>}
  {ready&&!props.targets.length&&!plan&&<p>当前没有可用的普通分镜或图像卡。先在画布保存节点与描述，再准备自动计划。</p>}
  {plan&&<section className="bounded-automation-plan" aria-label="已保存的有界自动计划"><h3>{labels[plan.phase]}</h3><p>{plan.title} · {plan.request.items.length} 张 · 完整报价 {plan.request.expectedQuote.credits} 积分</p><ul>{plan.request.expectedQuote.lines.map((line,index)=><li key={index}>{line.model} · {line.calls} 次 × {line.perCall} 积分 = {line.credits} 积分</li>)}</ul><p>价目 {plan.request.expectedQuote.version}。{plan.request.expectedQuote.estimate?'本批包含估算，请核对原报价。':'本批按完整固定报价批准。'}</p><details><summary>核对固定描述、引用与原编号</summary><pre>{plan.request.items[0].goal}</pre><p>尺寸 {plan.request.items[0].size} · 引用 {plan.request.items[0].referenceAssetIds?.length??0} 份 · 原节点修订 {plan.request.items[0].referenceFence?.target?.entityRevision??'未记录'}</p><code>批次 {plan.request.batchId}</code>{plan.request.items.map((item,index)=><code key={item.id}>第{index+1}张 {item.id}</code>)}</details>{plan.message&&<p role="status">{plan.message}</p>}
   {plan.runs.length>0&&<ul aria-label="原子任务状态">{plan.runs.map((run,index)=><li key={run.id}>第{index+1}张 · {({queued:'排队中',running:'执行中',succeeded:'任务成功，候选待审',failed:'任务失败',cancelled:'已取消',interrupted:'中断待核对',waiting_external:'结果待核对',waiting_input:'等待输入',waiting_approval:'等待批准',paused:'已暂停'} as Record<string,string>)[run.state]??'状态待核对'}</li>)}</ul>}
   {plan.phase==='review'&&<><label className="bounded-automation-approval"><input type="checkbox" checked={approved} disabled={busy} onChange={event=>setApproved(event.target.checked)}/>我已核对本批 {plan.request.items.length} 次图片调用和总报价，批准按本批 {plan.request.expectedQuote.credits} 积分报价执行；不包含新计划或自动采用。</label><button type="button" className="primary-button" disabled={busy||!approved} onClick={()=>{void execute();}}>批准总报价并自动出图</button></>}
   {!['review','not_sent'].includes(plan.phase)&&<button type="button" disabled={busy} onClick={()=>{void recover();}}>只核对原批次与子任务</button>}{plan.phase==='submitted'&&<button type="button" disabled={busy} onClick={()=>{void stop();}}>停止本批已知运行</button>}
  </section>}
  <p className="bounded-automation-note">最多4次调用，批准前不生成。刷新仅恢复原编号；结果未知时暂停，不自动换号、扩费、改原稿或采用。计划保存在当前账号与数据服务的本浏览器，原任务与费用仍由服务端记录。</p>
 </DialogContent></Dialog>;
}
