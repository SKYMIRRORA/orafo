"use client";

import {useEffect,useRef,useState} from 'react';
import {EditorDraftStatus} from '@/components/editor-draft-status';
import {useEditorDraft} from '@/lib/orafo/use-editor-draft';
import {dramaTaskLabel,type DramaScope,type DramaTaskType} from '@/lib/orafo/drama-production';
import {dramaPlanTaskTypes,parseDramaTaskPlanDraft,selectDramaTaskPlanStep,type DramaTaskPlanChoice,type DramaTaskPlanDraft,type DramaTaskPlanProposal,type DramaTaskPlanReport,type DramaTaskPlanStep} from '@/lib/orafo/drama-task-plan';
import {dramaSurfaceScopeNote} from '@/lib/orafo/drama-surface-honesty';

export type DramaTaskPlanOutput={taskId:string;generation:number;artifactId:string;label:string};
type Props={scope:DramaScope;contextKey:string;basisKey:string;initialGoal:string;initialTaskType:DramaTaskType;disabled:boolean;outputs:DramaTaskPlanOutput[];
 onValidate:(draft:DramaTaskPlanDraft)=>Promise<{proposal:DramaTaskPlanProposal;report:DramaTaskPlanReport}>;
 onSelection:(choice:DramaTaskPlanChoice|null)=>void};
const statusNames={ready:'可准备',waiting_dependency:'等待上游产物',needs_input:'需要补充',completed:'已有原产物',unavailable:'当前不可用'};
const fieldStyle={display:'grid',gap:8,minWidth:0,margin:'12px 0'} as const;

// This surface edits a device-local proposal. Selecting a step only changes the
// next explicit prepare action; it never calls prepare/admit from an effect.
export function DramaTaskPlanPanel(props:Props){
 const local=useEditorDraft([props.scope.workspaceId,props.scope.userId,props.scope.projectId,props.scope.branchId,props.scope.targetId,'drama-task-plan',props.contextKey||'without-item'],parseDramaTaskPlanDraft);
 const empty=():DramaTaskPlanDraft=>({version:1,goal:props.initialGoal,steps:[{localId:'step-1',taskType:props.initialTaskType,goal:props.initialGoal,dependsOn:[]}]});
 const value=local.snapshot.value??empty();
 const [validated,setValidated]=useState<{proposal:DramaTaskPlanProposal;report:DramaTaskPlanReport}|null>(null);
 const [selected,setSelected]=useState(''),[busy,setBusy]=useState(false),[error,setError]=useState('');
 const alive=useRef(true),epoch=useRef(0),callbacks=useRef(props);callbacks.current=props;
 const originalBasis=useRef(props.basisKey);
 const editKey=JSON.stringify([value.goal,value.steps]),previousEdit=useRef(editKey);
 useEffect(()=>{alive.current=true;return()=>{alive.current=false;epoch.current++;};},[]);
 useEffect(()=>{if(originalBasis.current===props.basisKey)return;originalBasis.current=props.basisKey;epoch.current++;setValidated(null);setSelected('');if(selected)callbacks.current.onSelection(null);setBusy(false);},[props.basisKey]);
 useEffect(()=>{if(previousEdit.current===editKey)return;previousEdit.current=editKey;epoch.current++;setValidated(null);setSelected('');if(selected)callbacks.current.onSelection(null);setBusy(false);},[editKey]);
 const disabled=props.disabled||busy;
 function change(next:DramaTaskPlanDraft){
  epoch.current++;local.client.setValue({...next,lastValidated:value.lastValidated});setValidated(null);setSelected('');setError('');props.onSelection(null);
 }
 function changeStep(id:string,patch:Partial<DramaTaskPlanStep>){change({...value,steps:value.steps.map(step=>step.localId===id?{...step,...patch}:step)});}
 async function validate(){
  if(disabled)return;
  if(local.snapshot.error){setError('本机计划草稿尚未可靠保存，请保留页面；没有核对或准备任务。');return;}
  const generation=++epoch.current;setBusy(true);setError('');setSelected('');setValidated(null);props.onSelection(null);
  const draft=structuredClone(value);
  local.client.setValue(draft);local.client.flush();
  if(!local.client.getSnapshot().saved){setBusy(false);setError('本机计划草稿未能保存，没有提交校验；原要求保留。');return;}
  try{
   const result=await props.onValidate(draft);
   if(!alive.current||epoch.current!==generation)return;
   local.client.setValue({...draft,lastValidated:result});local.client.flush();
   if(!local.client.getSnapshot().saved)throw new Error('校验已返回，但完整计划未能可靠保存；请保留页面并重新核对，没有准备任务。');
   setValidated(result);
  }catch(cause){if(alive.current&&epoch.current===generation)setError(cause instanceof Error?cause.message:'计划暂时无法核对，原草稿保留。');}
  finally{if(alive.current&&epoch.current===generation)setBusy(false);}
 }
 const report=validated?.report??value.lastValidated?.report;
 return <section className="drama-task-compose" aria-label="有限文字任务计划" style={{minWidth:0,overflowWrap:'anywhere'}}>
  <h3>计划与缺项</h3><p className="drama-note">逐项写清要做什么，再核对现有原稿和能力。最多16项，串行处理；每次只准备选中一步，随后仍需确认本次额度。校验不调用模型，也不保存原稿。目标与每步要求各限8,000字节，过长时保留草稿并提示缩短。</p>
  <p className="drama-note" role="note">{dramaSurfaceScopeNote()}</p>
  <EditorDraftStatus snapshot={local.snapshot} onRestore={disabled?undefined:id=>{epoch.current++;local.client.restore(id);setValidated(null);setSelected('');props.onSelection(null);}}/>
  <details><summary>编辑工序与依赖 · {value.steps.length} 项</summary>
   <label style={fieldStyle}>整体目标<textarea aria-label="计划整体目标" rows={2} maxLength={8000} value={value.goal} disabled={disabled} style={{width:'100%',minWidth:0}} onChange={event=>change({...value,goal:event.target.value})}/></label>
   {value.steps.map((step,index)=><fieldset key={step.localId} style={{minWidth:0,border:'1px solid var(--line, #343a3a)',borderRadius:6,padding:12,margin:'12px 0'}}>
    <legend>第{index+1}步 · {step.localId}</legend>
    <label style={fieldStyle}>工作类型<select aria-label={`第${index+1}步工作类型`} value={step.taskType} disabled={disabled} style={{width:'100%',minWidth:0}} onChange={event=>changeStep(step.localId,{taskType:event.target.value as DramaTaskType})}>{dramaPlanTaskTypes.map(type=><option key={type} value={type}>{dramaTaskLabel(type)}</option>)}</select></label>
    <label style={fieldStyle}>这一步的要求<textarea aria-label={`第${index+1}步要求`} rows={3} maxLength={8000} value={step.goal} disabled={disabled} style={{width:'100%',minWidth:0}} onChange={event=>changeStep(step.localId,{goal:event.target.value})}/></label>
    <fieldset style={{minWidth:0,border:0,padding:0}}><legend>依赖哪些工序</legend>{value.steps.filter(row=>row.localId!==step.localId).map(row=><label key={row.localId} style={{display:'flex',gap:8,alignItems:'flex-start',margin:'8px 0',fontSize:14}}><input type="checkbox" disabled={disabled} checked={step.dependsOn.includes(row.localId)} onChange={event=>changeStep(step.localId,{dependsOn:event.target.checked?[...step.dependsOn,row.localId]:step.dependsOn.filter(id=>id!==row.localId)})}/>{row.localId} · {dramaTaskLabel(row.taskType)}</label>)}{value.steps.length===1&&<p className="drama-note">当前只有这一步。</p>}</fieldset>
    {props.outputs.length>0&&<label style={fieldStyle}>请求核对这一步的既有产物<select aria-label={`第${index+1}步原产物`} value={step.outputRef?.artifactId??''} disabled={disabled} style={{width:'100%',minWidth:0}} onChange={event=>{const output=props.outputs.find(row=>row.artifactId===event.target.value);changeStep(step.localId,{outputRef:output?{taskId:output.taskId,generation:output.generation,artifactId:output.artifactId}:undefined});}}><option value="">尚未提供原产物</option>{step.outputRef&&!props.outputs.some(row=>row.artifactId===step.outputRef!.artifactId)&&<option value={step.outputRef.artifactId}>原选择当前不可读 · {step.outputRef.artifactId.slice(0,8)}</option>}{props.outputs.map(output=><option key={output.artifactId} value={output.artifactId}>{output.label} · 第{output.generation}代</option>)}</select><span className="drama-note">服务端还会核对原计划、工序与当前代次；选择记录不等于证明完成。</span></label>}
    {value.steps.length>1&&<><button type="button" disabled={disabled||value.steps.some(row=>row.dependsOn.includes(step.localId))} onClick={()=>change({...value,steps:value.steps.filter(row=>row.localId!==step.localId)})}>移除此步</button>{value.steps.some(row=>row.dependsOn.includes(step.localId))&&<p className="drama-note">仍有工序依赖这一步；先明确调整下游依赖，再移除。</p>}</>}
   </fieldset>)}
   <button type="button" disabled={disabled||value.steps.length>=16} onClick={()=>{let n=1;while(value.steps.some(step=>step.localId===`step-${n}`))n++;change({...value,steps:[...value.steps,{localId:`step-${n}`,taskType:'script.audit',goal:'',dependsOn:[]}]});}}>添加工序</button>
  </details>
  <button type="button" disabled={disabled||!!local.snapshot.error} onClick={()=>void validate()}>{busy?'正在核对计划…':'核对计划（不调用模型）'}</button>
  {error&&<p role="alert" className="drama-note">{error}</p>}
  {report&&<section aria-label="计划校验结果" style={{marginTop:16}}>
   <p className="drama-note">{validated?'本次校验只确认结构、当前来源和接入条件，不代表内容质量或整项任务已完成。':'这是上次保存的校验结果。刷新后须重新核对，不恢复上次选择或额度确认。'}</p>
   <ol style={{paddingLeft:24}}>{report.steps.map(step=><li key={step.localId} style={{margin:'16px 0'}}><strong>{step.localId} · {dramaTaskLabel(step.taskType)} · {statusNames[step.status]}</strong><p className="drama-note">依赖：{step.dependsOn.join('、')||'无'}{step.policy&&`；${step.policy.memberName||'当前岗位'}，修订${step.policy.roleRevision}`}</p>{step.issues.map((issue,index)=><p key={`${issue.code}:${index}`} className="drama-note">{issue.message}</p>)}{step.status==='ready'&&<button type="button" disabled={disabled||!validated} onClick={()=>{if(!validated)return;const choice=selectDramaTaskPlanStep(validated.proposal,validated.report,step.localId);setSelected(step.localId);props.onSelection(choice);}}>{selected===step.localId?'已选中，待明确准备':'选择这一步准备'}</button>}</li>)}</ol>
   {selected&&<button type="button" disabled={disabled} onClick={()=>{setSelected('');props.onSelection(null);}}>退出工序选择，恢复原要求</button>}
  </section>}
 </section>;
}
