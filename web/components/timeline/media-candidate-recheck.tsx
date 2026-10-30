'use client';
import {useEffect,useLayoutEffect,useMemo,useRef,useState} from 'react';
import {z} from 'zod';
import {EditorDraftStatus} from '@/components/editor-draft-status';
import {useEditorDraft} from '@/lib/orafo/use-editor-draft';
import {shownError} from '@/lib/orafo/shown-error';
import {MediaCandidateReviewClient,mediaCandidateReviewSchema,mediaReviewHash,type MediaReview,type MediaReviewScope,type MediaReviewSource,type MediaReviewView} from '@/lib/orafo/media-candidate-review';
import {MediaCandidateRecheckClient,newMediaRecheckDocument,validateMediaRecheckForSave,mediaRecheckStatusLabel} from '@/lib/orafo/media-candidate-recheck';
import type {MediaRecheckSource,MediaRecheckObservation} from '@/lib/orafo/media-candidate-recheck-model';
import {MediaRecheckPlayer} from './media-recheck-player';

type Props=MediaReviewScope&{original:MediaReviewView;choices:MediaReviewSource['choices'];draftScope:readonly string[];readOnly?:boolean;onBack:()=>void;onSaved:(v:MediaReviewView)=>void};
const draftSchema=z.object({id:z.string().uuid(),revision:z.number().int().nonnegative().safe(),takeId:z.string(),document:mediaCandidateReviewSchema.nullable()}).strict();
type Draft=z.infer<typeof draftSchema>;
const parse=(v:unknown):Draft|null=>{const out=draftSchema.safeParse(v);return out.success?out.data:null;};
const message=(e:unknown)=>shownError(e,'复验未完成，原输入和原编号保留。');
export function MediaCandidateRecheckPanel(props:Props){
 const fixed={id:props.original.id,revision:props.original.revision,digest:props.original.digest};
 const local=useEditorDraft([...props.draftScope,'media-candidate-recheck',fixed.id,String(fixed.revision),fixed.digest],parse);
 const[draft,setDraft]=useState<Draft>(()=>local.snapshot.value??{id:crypto.randomUUID(),revision:0,takeId:'',document:null}),[source,setSource]=useState<MediaRecheckSource|null>(null),[saved,setSaved]=useState<MediaReviewView|null>(null),[busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState(''),[epoch,setEpoch]=useState(0);
 const generation=useRef(0),working=useRef(false),latest=useRef(props);latest.current=props;
 const client=useMemo(()=>new MediaCandidateReviewClient(props),[props.projectId,props.branchId]),reader=useMemo(()=>new MediaCandidateRecheckClient(props),[props.projectId,props.branchId]);
 useLayoutEffect(()=>{if(JSON.stringify(local.client.getSnapshot().value)!==JSON.stringify(draft))local.client.setValue(draft);},[draft,local.client]);
 useEffect(()=>()=>{generation.current++;},[]);
 async function load(take:string,replace=false){
  if(working.current||!take)return;const token=++generation.current;setBusy(true);setError('');setSource(null);
  try{const s=await reader.source(fixed,take);if(token!==generation.current)return;setSource(s);setSaved(null);setEpoch(x=>x+1);setDraft(old=>{return !replace&&old.document?{...old,takeId:take}:{id:crypto.randomUUID(),revision:0,takeId:take,document:newMediaRecheckDocument(s)};});}
  catch(e){if(token===generation.current)setError(message(e));}finally{if(token===generation.current)setBusy(false);}
 }
 useEffect(()=>{if(draft.takeId)void load(draft.takeId);},[]);
 const form=draft.document,r=form?.recheck,stale=!!form&&!!source&&(JSON.stringify(form.source)!==JSON.stringify(source.candidatePin)||JSON.stringify(r?.originalSnapshot)!==JSON.stringify(source.originalSnapshot));
 const disabled=!!props.readOnly||busy||!!saved||stale||!source;
 function change(fn:(d:MediaReview)=>MediaReview){if(disabled)return;setDraft(old=>old.document?{...old,document:{...fn(old.document),confirmed:false}}:old);}
 function observation(side:'original'|'candidate',value:MediaRecheckObservation){change(d=>side==='candidate'?{...d,...value}:{...d,recheck:d.recheck?{...d.recheck,originalObservation:value}:undefined});}
 async function save(){if(!form||!source||disabled||working.current)return;working.current=true;setBusy(true);setError('');const token=generation.current;
  try{const d=validateMediaRecheckForSave(form);await client.save(draft.id,draft.revision,d);const v=await reader.review(draft.id);if(token!==generation.current)return;if(await mediaReviewHash(d)!==v.digest)throw new Error('原复验已记录，但随后版本不同，请保留原编号重新读取。');setSaved(v);setDraft(old=>({...old,revision:v.revision,document:v.document}));setNotice('复验声明已保存并回读。原问题人审保留，时间线尚未修改。');}
  catch(e){if(token===generation.current)setError(message(e));}finally{working.current=false;if(token===generation.current)setBusy(false);}
 }
 async function recover(){if(working.current)return;working.current=true;setBusy(true);setError('');const token=generation.current;try{const id=await client.recover();if(token!==generation.current)return;if(!id){setNotice('没有待核对的原人审保存编号。');return;}const v=await reader.review(id);if(token!==generation.current)return;if(!v.document.recheck||v.document.recheck.originalReview.id!==fixed.id||v.document.recheck.originalReview.revision!==fixed.revision||v.document.recheck.originalReview.digest!==fixed.digest)throw new Error('原保存已核对，属于另一份人审；请从原候选记录读取。');setDraft({id:v.id,revision:v.revision,takeId:v.document.source.takeId,document:v.document});setSaved(v);setNotice('已按原编号恢复复验，没有再次保存。');}catch(e){if(token===generation.current)setError(message(e));}finally{working.current=false;if(token===generation.current)setBusy(false);}}
 return <section className="media-review-panel" aria-label="固定问题候选复验"><button type="button" disabled={busy} onClick={props.onBack}>返回原人审</button><h3>固定原问题，核对修复候选</h3><p>原人审 v{fixed.revision} 与全部原问题保留。本次须亲自核对两份媒体的对应范围，程序仅核实字节身份和播放事件，不替代你的画面、听感或品质判断。</p>
 <EditorDraftStatus snapshot={local.snapshot} onRestore={id=>{if(busy)return;local.client.restore(id);const v=local.client.getSnapshot().value;if(v){setDraft(v);setSaved(null);if(v.takeId)void load(v.takeId);}}}/>
 <label>明确选择修复候选<select aria-label="复验修复候选" value={draft.takeId} disabled={busy||!!saved} onChange={e=>{if(local.client.checkpoint())void load(e.target.value,true);}}><option value="">请选择另一份候选</option>{props.choices.filter(x=>x.takeId!==props.original.document.source.takeId).map(x=><option key={x.takeId} value={x.takeId}>{x.label||x.mimeType} · {x.takeId.slice(0,8)}</option>)}</select></label><button type="button" disabled={busy||!draft.takeId} onClick={()=>void load(draft.takeId)}>重新核对两份来源</button><button type="button" disabled={busy} onClick={()=>void recover()}>查询原复验保存编号</button>
 {source&&<p>{source.independent?'当前人与原问题人审作者不同。':'当前为原作者自检，完整支持也不会标记独立闭合。'}</p>}{stale&&<p role="alert">来源或问题已变化，旧稿保留，当前不能保存。<button type="button" disabled={busy||props.readOnly} onClick={()=>{if(local.client.checkpoint())void load(draft.takeId,true);}}>保留旧稿，为当前来源另开复验</button></p>}
 {form&&r&&<><MediaRecheckPlayer label="原问题媒体" source={r.originalSnapshot.source} window={r.originalSnapshot.window} value={r.originalObservation} epoch={epoch} disabled={disabled} onChange={v=>observation('original',v)}/>
 <MediaRecheckPlayer label="修复候选" source={form.source} window={form.window} value={{playback:form.playback,picture:form.picture,sound:form.sound}} epoch={epoch} disabled={disabled} onChange={v=>observation('candidate',v)}/>
 <fieldset className="media-review-form" disabled={disabled}><legend>明确对应范围与逐项复验</legend>{form.window.kind==='range'&&<div className="media-review-range">{(['startTick','endTick']as const).map(key=><label key={key}>{key==='startTick'?'候选核对入点（秒）':'候选核对出点（秒）'}<input aria-label={key==='startTick'?'复验候选入点':'复验候选出点'} type="number" min={0} step={0.001} value={form.window[key]/1000} onChange={e=>change(d=>{const window={...d.window,[key]:Math.round(Number(e.target.value)*1000)};return{...d,window,recheck:d.recheck?{...d.recheck,mapping:{...d.recheck.mapping,candidateWindow:window}}:undefined};})}/></label>)}</div>}
 <label>两份原件范围对应依据<textarea aria-label="复验范围映射依据" maxLength={1000} value={r.mapping.evidence} onChange={e=>change(d=>({...d,recheck:d.recheck?{...d.recheck,mapping:{...d.recheck.mapping,evidence:e.target.value}}:undefined}))}/></label>
 {r.originalSnapshot.issues.map((issue,index)=><section key={issue.issueId} className="media-review-form"><h4>原问题 {index+1}</h4><p>{issue.text}</p><label>复验判断<select aria-label={`原问题${index+1}复验判断`} value={r.resolutions[index]?.state??'unverified'} onChange={e=>change(d=>({...d,recheck:d.recheck?{...d.recheck,resolutions:d.recheck.resolutions.map((row,i)=>i===index?{...row,state:e.target.value as 'supported'|'needs_revision'|'unverified'}:row)}:undefined}))}><option value="unverified">尚未核实</option><option value="needs_revision">仍需修改</option><option value="supported">本范围支持已修复</option></select></label><label>本次依据<textarea aria-label={`原问题${index+1}复验依据`} maxLength={2000} value={r.resolutions[index]?.evidence??''} onChange={e=>change(d=>({...d,recheck:d.recheck?{...d.recheck,resolutions:d.recheck.resolutions.map((row,i)=>i===index?{...row,evidence:e.target.value}:row)}:undefined}))}/></label></section>)}
 <label>本次发现的新问题（每行一项）<textarea aria-label="复验新问题" value={form.issues.join('\n')} maxLength={6012} onChange={e=>change(d=>({...d,issues:e.target.value?e.target.value.split('\n').slice(0,12):[]}))}/></label><label>候选范围判断<select aria-label="复验候选范围判断" value={form.decision} onChange={e=>change(d=>({...d,decision:e.target.value as MediaReview['decision']}))}><option value="needs_changes">仍需修改</option><option value="usable">本范围可使用</option></select></label><label>本次理由<textarea aria-label="复验理由" maxLength={1000} value={form.reason} onChange={e=>change(d=>({...d,reason:e.target.value}))}/></label>
 <label className="media-review-check"><input aria-label="本人确认复验范围" type="checkbox" checked={form.confirmed} onChange={e=>setDraft(old=>old.document?{...old,document:{...old.document,confirmed:e.target.checked}}:old)}/>我确认本次实际核对范围和逐项判断。保存不自动采用，也不关闭其他问题或任务。</label><button type="button" disabled={!form.confirmed} onClick={()=>void save()}>保存本次人审复验</button></fieldset></>}
 {saved&&<section className="media-review-use" aria-label="已保存复验状态"><h3>{saved.recheckAssessment?mediaRecheckStatusLabel[saved.recheckAssessment.status]:'原复验状态尚未核对'}</h3><p>原编号 {saved.id} · v{saved.revision}。本结论只针对固定原问题与对应范围，不代表整体项目通过。</p><button type="button" disabled={busy} onClick={()=>props.onSaved(saved)}>回到修复候选的人审记录</button></section>}{notice&&<p role="status">{notice}</p>}{error&&<p role="alert">{error}</p>}
 </section>;
}
