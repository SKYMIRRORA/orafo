'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { EditorDraftStatus } from '@/components/editor-draft-status';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { StoryStateClient, emptyStoryState, rebindStoryStateAnchors, storyBlockAnchor, storyStateSchema, storyStateStaleConfirmNotice, type StoryState, type StoryStateContext, type StoryStateScope } from '@/lib/orafo/story-state';
import './story-state.css';
import {StorySeriesLauncher} from './story-series';

type Form={kind:'fact'|'knowledge'|'obligation';id:string;text:string;block:string;otherBlock:string;factId:string;subject:string;knowledge:'known'|'believed'|'suspected'|'unknown';order:string;useOrder:string;plan:string;disposition:'tracking'|'open'|'cancelled'|'completed';reason:string};
type Draft={basisRevision:number;state:StoryState;form:Form};
const blank=():Form=>({kind:'fact',id:'',text:'',block:'',otherBlock:'',factId:'',subject:'audience',knowledge:'known',order:'',useOrder:'',plan:'',disposition:'tracking',reason:''});
function parseDraft(v:unknown):Draft|null{
  const x=v as Draft;
  return x&&Number.isSafeInteger(x.basisRevision)&&x.basisRevision>0&&storyStateSchema.safeParse(x.state).success&&x.form&&['fact','knowledge','obligation'].includes(x.form.kind)&&Object.values(x.form).every(v=>typeof v==='string')?x:null;
}
const labels:Record<string,string>={current:'原文锚匹配',needs_review:'需复核',awaiting_payoff:'待回收',tracking:'跟踪中',open:'有意开放',cancelled:'已取消',completed:'已登记实稿回收',known:'已知',believed:'相信',suspected:'怀疑',unknown:'未知'};
type Props=StoryStateScope&{draftScope:readonly string[];beforeSave?:()=>Promise<unknown>};

export function StoryStateLauncher(props:Props){
  const [open,setOpen]=useState(false);
  return <><button type="button" className="script-preparation-trigger" onClick={()=>setOpen(true)}>故事状态</button><Dialog open={open} onOpenChange={setOpen}><DialogContent className="story-state-dialog canvas-surface" style={{translate:'none',transform:'none'}}><DialogTitle>故事状态与伏笔</DialogTitle><DialogDescription>把事实、人物知情和观众线索放回原文，检查修改后需要复核的地方。</DialogDescription>{open&&<StoryStatePanel key={props.draftScope.join(':')} {...props}/>}</DialogContent></Dialog></>;
}
export function StoryStatePanel(props:Props){
  const client=useMemo(()=>new StoryStateClient(props),[props.projectId,props.branchId,props.entityId]);
  const local=useEditorDraft([...props.draftScope,'story-state'],parseDraft);
  const [context,setContext]=useState<StoryStateContext|null>(null),[state,setState]=useState<StoryState>(emptyStoryState),[form,setForm]=useState<Form>(blank),[basis,setBasis]=useState(0);
  const [busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState(''),[pending,setPending]=useState(false);
  const alive=useRef(true),started=useRef(false),contextRef=useRef(context),lock=useRef(false);
  contextRef.current=context;
  useEffect(()=>{alive.current=true;return()=>{alive.current=false;};},[]);
  async function load(first=false){
    const next=await client.read(),hasPending=!!await client.pending();if(!alive.current)return;
    setContext(next);setPending(hasPending);
    if(first){const draft=local.client.getSnapshot().value;setState(draft?.state??next.document.storyState??emptyStoryState());setForm(draft?.form??blank());setBasis(draft?.basisRevision??next.revision);}
  }
  function perform(action:()=>Promise<void>){if(lock.current)return;lock.current=true;setBusy(true);setError('');setNotice('');void action().catch(e=>{if(alive.current)setError(e instanceof Error?e.message:'暂时无法读取，请保留当前输入。');}).finally(()=>{lock.current=false;if(alive.current){setBusy(false);void client.pending().then(v=>{if(alive.current)setPending(!!v);}).catch(()=>{});}});}
  useEffect(()=>{if(started.current)return;started.current=true;perform(()=>load(true));},[client]);
  function draft(next:StoryState,nextForm:Form=form,nextBasis=basis){setState(next);setForm(nextForm);setBasis(nextBasis);if(nextBasis)local.client.setValue({basisRevision:nextBasis,state:next,form:nextForm});}
  function change(patch:Partial<Form>){draft(state,{...form,...patch});}
  const dirty=!!context&&JSON.stringify(state)!==JSON.stringify(context.document.storyState??emptyStoryState());
  const formPending=Object.entries(form).some(([key,value])=>!['kind','subject','knowledge','disposition'].includes(key)&&value!=='');
  const stale=!!context&&basis!==context.revision;
  function blockSelect(label:string,key:'block'|'otherBlock',optional=false){return <label>{label}<select aria-label={label} value={form[key]} onChange={e=>change({[key]:e.target.value})}><option value="">{optional?'暂不登记':'明确选择原文段落'}</option>{context?.document.blocks.filter(b=>b.text.trim()&&Array.from(b.text).length<=4000).map((b,i)=><option key={b.id} value={b.id}>{i+1}. {b.text.slice(0,80)}</option>)}</select></label>;}
  function add(){if(!context)return;perform(async()=>{
    const original=context,anchor=await storyBlockAnchor(original,form.block),id=form.id||crypto.randomUUID();let next:StoryState;
    if(form.kind==='fact'){
      if(!form.text.trim())throw new Error('请写明这一条世界事实。');
      next={...state,facts:[...state.facts.filter(v=>v.id!==id),{id,claim:form.text,evidence:[anchor,...(state.facts.find(v=>v.id===id)?.evidence.slice(1)??[])]}]};
    }else if(form.kind==='knowledge'){
      if(!state.facts.some(v=>v.id===form.factId))throw new Error('请先登记并选择对应事实。');
      const other=form.otherBlock?await storyBlockAnchor(original,form.otherBlock):null;
      const number=(text:string)=>{if(!/^\d+$/.test(text)||Number(text)>1000000)throw new Error('故事时点须为0至1,000,000的整数，也可留空待核对。');return Number(text);};
      const old=state.knowledge.find(v=>v.id===id),uses=[...(other?[other]:[]),...(old?.uses.slice(1)??[])];
      const useOrders=other&&form.useOrder!==''?[number(form.useOrder),...(old?.useOrders?.slice(1)??[])]:!other?old?.useOrders?.slice(1):undefined;
      next={...state,knowledge:[...state.knowledge.filter(v=>v.id!==id),{id,factId:form.factId,subjectKind:form.subject==='audience'?'audience':'character',...(form.subject==='audience'?{}:{subjectId:form.subject}),state:form.knowledge,acquiredAt:anchor,uses,...(form.order!==''?{acquiredOrder:number(form.order)}:{}),...(useOrders&&useOrders.length===uses.length?{useOrders}:{})}]};
    }else{
      if(!form.text.trim())throw new Error('请写明观众期待解释的承诺。');
      if(form.disposition!=='tracking'&&!form.reason.trim())throw new Error('请说明开放、取消或完成的依据。');
      const payoff=form.otherBlock?await storyBlockAnchor(original,form.otherBlock):null;
      if(form.disposition==='completed'&&!payoff)throw new Error('完成回收必须选择实际回收正文，计划不能代替。');
      const old=state.obligations.find(v=>v.id===id);
      next={...state,obligations:[...state.obligations.filter(v=>v.id!==id),{id,promise:form.text,setup:[anchor,...(old?.setup.slice(1)??[])],payoffPlan:form.plan,payoff:[...(payoff?[payoff]:[]),...(old?.payoff.slice(1)??[])],disposition:form.disposition,reason:form.reason}]};
    }
    if(!alive.current||contextRef.current!==original)return;
    draft(storyStateSchema.parse(next),{...blank(),kind:form.kind});setNotice('已放入本机草稿，请核对后保存到工程。');
  });}
  function remove(kind:Form['kind'],id:string){if(kind==='fact'&&state.knowledge.some(k=>k.factId===id)){setError('这条事实仍被认知记录引用，请先处理对应认知。');return;}draft({...state,...(kind==='fact'?{facts:state.facts.filter(v=>v.id!==id)}:kind==='knowledge'?{knowledge:state.knowledge.filter(v=>v.id!==id)}:{obligations:state.obligations.filter(v=>v.id!==id)})});}
  function edit(kind:Form['kind'],id:string){let next={...blank(),kind,id};
    if(kind==='fact'){const v=state.facts.find(v=>v.id===id)!;next={...next,text:v.claim,block:v.evidence[0].blockId};}
    if(kind==='knowledge'){const v=state.knowledge.find(v=>v.id===id)!;next={...next,factId:v.factId,subject:v.subjectId??'audience',knowledge:v.state,block:v.acquiredAt.blockId,otherBlock:v.uses[0]?.blockId??'',order:v.acquiredOrder===undefined?'':String(v.acquiredOrder),useOrder:v.useOrders?.[0]===undefined?'':String(v.useOrders[0])};}
    if(kind==='obligation'){const v=state.obligations.find(v=>v.id===id)!;next={...next,text:v.promise,block:v.setup[0].blockId,otherBlock:v.payoff[0]?.blockId??'',plan:v.payoffPlan,disposition:v.disposition,reason:v.reason};}
    draft(state,next);setNotice('本表单修改第一条依据，其余已登记依据全部保留。明确选中的原文会重新绑定，旧版本仍可追溯。');
  }
  async function save(){if(!context||stale)return;if(formPending)throw new Error('先把当前条目加入草稿，或明确取消这项编辑。');await props.beforeSave?.();await client.save(context,state);if(!alive.current)return;local.client.setValue(null);const next=await client.read();if(!alive.current)return;setContext(next);setState(next.document.storyState??emptyStoryState());setBasis(next.revision);setNotice('故事状态已保存，正文没有改写。');}
  const badge=(kind:'facts'|'knowledge'|'obligations',id:string)=>dirty?'草稿待保存':labels[context?.projection[kind].find(v=>v.id===id)?.state??'']??'待核对';
  return <section className="story-state-panel" aria-label="故事状态工作面">
    <StorySeriesLauncher projectId={props.projectId} branchId={props.branchId} entityId={props.entityId} draftScope={props.draftScope} beforeSave={props.beforeSave}/>
    <div className="story-state-actions"><button type="button" disabled={busy} onClick={()=>perform(()=>load(!context))}>重新读取已保存检查</button>{pending&&<button type="button" disabled={busy} onClick={()=>perform(async()=>{await client.recover();await load();setNotice('原保存回执已核对，没有重新发送。');})}>查询原保存</button>}{busy&&<span role="status">正在核对…</span>}</div>
    {error&&<p role="alert">{error}</p>}{notice&&<p role="status">{notice}</p>}
    <p className="story-state-note">原文锚匹配只表示版本一致。事实、角色信念与观众是否理解需要分别审阅；本页不产生模型调用。</p>
    <EditorDraftStatus snapshot={local.snapshot} onRestore={id=>{local.client.restore(id);const v=local.client.getSnapshot().value;if(v){setState(v.state);setBasis(v.basisRevision);setForm(v.form);}}}/>
    {context&&<><p>当前剧本修订 {context.revision} · {state.facts.length} 条事实 · {state.knowledge.length} 条认知 · {state.obligations.length} 条伏笔</p>
      {stale&&<p role="alert">工程已更新，本机草稿仍保留。请逐项核对来源后<button type="button" disabled={busy||pending} onClick={()=>perform(async()=>{const result=await rebindStoryStateAnchors(state,context);if(!alive.current)return;draft(result.state,form,context.revision);setNotice(storyStateStaleConfirmNotice(result));})}>确认以当前稿继续核对</button>。</p>}
      {context.projection.issues.length>0&&<section className="story-state-issues" aria-label="已保存版本待复核项"><h3>已保存版本需核对</h3><ul>{context.projection.issues.map((v,i)=><li key={`${v.recordId}:${i}`}><span>{v.message}</span><small>{v.blockId?`原文块 ${v.blockId.slice(0,8)}`:''}</small></li>)}</ul></section>}
      <div className="story-state-columns"><div className="story-state-records">
        <section><h3>世界事实</h3>{!state.facts.length&&<p>登记正文实际支持的事实；人物的误认写到认知里。</p>}{state.facts.map(v=><article key={v.id}><header><strong>{v.claim}</strong><span>{badge('facts',v.id)}</span></header>{v.evidence.map((a,i)=><blockquote key={i}>{a.quote}</blockquote>)}<button type="button" disabled={busy} onClick={()=>edit('fact',v.id)}>编辑与重选依据</button><button type="button" disabled={busy||pending} onClick={()=>remove('fact',v.id)}>移除</button></article>)}</section>
        <section><h3>人物与观众认知</h3>{!state.knowledge.length&&<p>区分相信、怀疑、未知与已经知道。</p>}{state.knowledge.map(v=><article key={v.id}><header><strong>{v.subjectKind==='audience'?'观众':context.characters.find(c=>c.id===v.subjectId)?.title??'原人物已不在当前稿'}</strong><span>{labels[v.state]} · {badge('knowledge',v.id)}</span></header><p>{state.facts.find(f=>f.id===v.factId)?.claim}</p><blockquote>{v.acquiredAt.quote}</blockquote><p>故事知情时点 {v.acquiredOrder??'待登记'}；使用时点 {v.useOrders?.join('、')||'待登记'}</p><button type="button" disabled={busy} onClick={()=>edit('knowledge',v.id)}>编辑与重选依据</button><button type="button" disabled={busy||pending} onClick={()=>remove('knowledge',v.id)}>移除</button></article>)}</section>
        <section><h3>伏笔与回收</h3>{!state.obligations.length&&<p>计划与实际回收分别记录，有意开放须留下理由。</p>}{state.obligations.map(v=><article key={v.id}><header><strong>{v.promise}</strong><span>{badge('obligations',v.id)}</span></header><blockquote>{v.setup[0].quote}</blockquote><p>回收计划：{v.payoffPlan||'待定'}</p>{v.payoff.map((a,i)=><blockquote key={i}>实际回收：{a.quote}</blockquote>)}<p>{labels[v.disposition]}{v.reason&&` · ${v.reason}`}</p><button type="button" disabled={busy} onClick={()=>edit('obligation',v.id)}>编辑与重选依据</button><button type="button" disabled={busy||pending} onClick={()=>remove('obligation',v.id)}>移除</button></article>)}</section>
      </div><form className="story-state-form" onSubmit={e=>{e.preventDefault();add();}}>
        <h3>{form.id?'修改已登记条目':'登记一条故事状态'}</h3><fieldset disabled={busy||pending}><label>条目类型<select aria-label="条目类型" value={form.kind} onChange={e=>draft(state,{...blank(),kind:e.target.value as Form['kind']})}><option value="fact">世界事实</option><option value="knowledge">人物或观众认知</option><option value="obligation">伏笔与承诺</option></select></label>
        {form.kind!=='knowledge'&&<label>{form.kind==='fact'?'事实内容':'期待解释的承诺'}<textarea aria-label={form.kind==='fact'?'事实内容':'期待解释的承诺'} value={form.text} maxLength={2000} onChange={e=>change({text:e.target.value})}/></label>}
        {form.kind==='knowledge'&&<><label>对应事实<select aria-label="对应事实" value={form.factId} onChange={e=>change({factId:e.target.value})}><option value="">选择已登记事实</option>{state.facts.map(v=><option key={v.id} value={v.id}>{v.claim}</option>)}</select></label><label>认知主体<select aria-label="认知主体" value={form.subject} onChange={e=>change({subject:e.target.value})}><option value="audience">观众</option>{context.characters.map(v=><option key={v.id} value={v.id}>{v.title}</option>)}</select></label><label>认知状态<select aria-label="认知状态" value={form.knowledge} onChange={e=>change({knowledge:e.target.value as Form['knowledge']})}>{['known','believed','suspected','unknown'].map(v=><option key={v} value={v}>{labels[v]}</option>)}</select></label></>}
        {blockSelect(form.kind==='fact'?'事实依据':form.kind==='knowledge'?'知情或信念变化依据':'伏笔埋设依据','block')}
        {form.block&&<blockquote>{context.document.blocks.find(v=>v.id===form.block)?.text??'原文块已移除，请重新选择'}</blockquote>}
        {form.kind==='knowledge'&&<>{blockSelect('使用这条信息的正文','otherBlock',true)}<p>故事时点与叙述先后分开。倒叙或闪回按事件实际先后填写；不填保留待核对。</p><label>知情故事时点<input aria-label="知情故事时点" inputMode="numeric" value={form.order} onChange={e=>change({order:e.target.value})}/></label><label>使用故事时点<input aria-label="使用故事时点" inputMode="numeric" value={form.useOrder} onChange={e=>change({useOrder:e.target.value})}/></label></>}
        {form.kind==='obligation'&&<><label>回收计划<textarea aria-label="回收计划" value={form.plan} maxLength={2000} onChange={e=>change({plan:e.target.value})}/></label>{blockSelect('实际回收正文','otherBlock',true)}<label>处置<select aria-label="处置" value={form.disposition} onChange={e=>change({disposition:e.target.value as Form['disposition']})}>{['tracking','open','cancelled','completed'].map(v=><option key={v} value={v}>{labels[v]}</option>)}</select></label><label>处置依据<textarea aria-label="处置依据" value={form.reason} maxLength={1000} onChange={e=>change({reason:e.target.value})}/></label></>}
        <button type="submit" disabled={busy||pending||!form.block}>{form.id?'更新本机草稿':'加入本机草稿'}</button>{formPending&&<button type="button" onClick={()=>draft(state,blank())}>取消这项编辑</button>}</fieldset>
      </form></div><footer className="story-state-actions"><button type="button" disabled={busy||pending||stale||formPending||!dirty} onClick={()=>perform(save)}>保存故事状态到工程</button><span>{pending?'原保存结果待核对，先查询原编号':formPending?'当前条目尚未加入草稿，请先处理':dirty?'草稿保留在本机，尚未保存到工程':'已保存版本'}</span></footer>
    </>}
  </section>;
}
