import { useEffect,useRef,useState,useSyncExternalStore } from 'react';
import { changeSetCommand,previewChangeSet,type ChangeSetPlan } from '@/lib/orafo/changeset';
import type { TimelineCommandScope } from '@/lib/orafo/timeline-command-journal';
import type { ReplaceCandidate } from '@/lib/orafo/replace-take';
import type { PlannedCommand } from '@/lib/orafo/diff';
import { getSessionScope,onSessionScope } from '@/lib/orafo/session-scope';
import { shownError } from '@/lib/orafo/shown-error';
import './change-set-preview.css';

const subscribeSession=(listener:()=>void)=>onSessionScope(()=>listener());

export function ChangeSetPreview({scope,usageId,candidates,disabled=false,onApply}:{scope:TimelineCommandScope;usageId:string;candidates:ReplaceCandidate[];disabled?:boolean;onApply:(commands:PlannedCommand[])=>Promise<void>}){
 const [take,setTake]=useState(''),[evidence,setEvidence]=useState('只替换这一处，按当前入点和时长对应'),[plan,setPlan]=useState<ChangeSetPlan|null>(null),[confirmed,setConfirmed]=useState(false),[busy,setBusy]=useState(false),[submitted,setSubmitted]=useState(false),[error,setError]=useState('');
 const session=useSyncExternalStore(subscribeSession,getSessionScope,getSessionScope),active=session.phase==='active'&&session.identity===`${scope.workspaceId}:${scope.actorId}`;disabled=disabled||!active;
 const basis=JSON.stringify([scope,session.generation,usageId,take,evidence,candidates.map(candidate=>candidate.takeId)]),current=useRef(basis),sequence=useRef(0),planBasis=useRef('');current.current=basis;
 useEffect(()=>{sequence.current++;setPlan(null);setConfirmed(false);setError('');setSubmitted(false);setBusy(false);},[basis]);
 useEffect(()=>()=>{sequence.current++;},[]);
 async function preview(){if(disabled)return;const at=current.current,epoch=++sequence.current;setBusy(true);setError('');setPlan(null);setConfirmed(false);try{const result=await previewChangeSet(scope,{schemaVersion:1,kind:'timeline_usage_take_replace',branchId:scope.branchId,usageId,newTakeId:take,evidence:evidence.trim()});if(epoch===sequence.current&&at===current.current){planBasis.current=at;setPlan(result);}}catch(reason){if(epoch===sequence.current)setError(shownError(reason, '局部变更预览暂时无法核对。'));}finally{if(epoch===sequence.current)setBusy(false);}}
 async function apply(){if(!plan||disabled||busy||submitted||!confirmed||planBasis.current!==basis)return;const command=changeSetCommand(plan,scope,confirmed);setSubmitted(true);setConfirmed(false);setBusy(true);setError('');try{await onApply([command]);}catch(reason){setError(shownError(reason, '局部变更尚未应用，原时间线保留。'));}finally{setBusy(false);}}
 return <details className="change-set-preview" aria-label="局部变更提案"><summary>预览局部变更与保护范围</summary><p>只替换当前片段。先查看正式版本会改什么、保留什么，再由你确认应用。</p>
  <label>替换候选<select aria-label="局部变更替换候选" value={take} disabled={disabled||busy||submitted} onChange={event=>setTake(event.target.value)}><option value="">选择本节点原候选</option>{candidates.map(candidate=><option key={candidate.takeId} value={candidate.takeId}>{candidate.takeId}</option>)}</select></label>
  <label>本次范围依据<textarea aria-label="局部变更范围依据" value={evidence} maxLength={1000} disabled={disabled||busy||submitted} onChange={event=>setEvidence(event.target.value)}/></label>
  <button type="button" disabled={disabled||busy||submitted||!take||!evidence.trim()} onClick={()=>void preview()}>{busy?'正在核对原版本':'预览修改与影响'}</button>
  {error&&<p role="alert">{error}</p>}
  {plan&&<div className="change-set-result" aria-label="局部变更预览结果"><h4>本次只改这处画面候选</h4><dl><dt>当前候选</dt><dd>{plan.oldMedia.takeId}</dd><dt>替换候选</dt><dd>{plan.newMedia.takeId}</dd><dt>来源执行</dt><dd>{plan.newMedia.sourceRunId||'此原件未附生成 Run；不推断已执行模型'}</dd></dl>
   <p>片段位置、时长、音量与独立使用保持。字幕正文和时码保持；相关转录来源沿原规则标为待复核。新候选内含声音随原件变化，仍需试听。</p>
   <details><summary>固定读取 {plan.readSet.length} 项，保护 {plan.protectSet.length} 项</summary><ul>{plan.protectSet.map(item=><li key={`${item.resourceType}:${item.resourceId}`}>{item.resourceType} · <code>{item.resourceId}</code> · 修订 {item.revision}</li>)}</ul></details>
   <h4>哪些内容需要重新核对</h4><ul>{plan.impacts.map(item=><li key={`${item.resourceType}:${item.resourceId}`}><strong>{item.state==='must_review'?'待复核':'本次保留'}</strong> {item.reason}<small>{item.path.join(' → ')}</small></li>)}</ul>
   <label className="change-set-confirm"><input type="checkbox" checked={confirmed} disabled={disabled||busy||submitted} onChange={event=>setConfirmed(event.target.checked)}/>我已核对修改、保护范围与待复核项，明确应用到这一处片段。</label>
   <button type="button" disabled={disabled||busy||submitted||!confirmed} onClick={()=>void apply()}>确认应用这处局部变更</button>
  </div>}
  {submitted&&<p role="status">请在剪辑历史核对原操作和回执；本页已停止再次提交。</p>}
  <p className="change-set-boundary">首批仅适配同速普通媒体片段。带变换、运动、淡变或动态包装的分支会明确停下；此预览不代替画面和声音验收。</p>
 </details>;
}
