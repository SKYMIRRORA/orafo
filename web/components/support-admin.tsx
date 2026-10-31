import {useEffect,useRef,useState} from 'react';
import {useOriginalReadRecovery} from '@/lib/orafo/use-original-read-recovery';
import {api,OrafoApiError} from '@/lib/orafo/http';
import {getSessionScope} from '@/lib/orafo/session-scope';
import type {Session} from '@/lib/orafo/types';
import {SupportThread} from './support-thread';
import type {SupportFeedback} from '@/lib/orafo/support-feedback';
import { shownError } from '@/lib/orafo/shown-error';

export type SupportProcessing={operationId:string;feedbackId:string;revision:number;state:'received'|'processing'|'needs_information'|'resolved';reply:string;updatedAt:string};
type Channels={email:string;businessEmail:string;revision:number};
type ProgressInput=Omit<SupportProcessing,'revision'|'updatedAt'>&{expectedRevision:number};
type Pending={kind:'channels';body:Channels}|{kind:'progress';body:ProgressInput};
export const supportStateLabels={received:'已受理',processing:'处理中',needs_information:'待补充',resolved:'已解决'};

/** Writes are explicitly initiated by the owner; uncertainty only reads the original. */
export function SupportAdmin({session,mode,onSaved}:{session:Session;mode:'contact'|'feedback';onSaved?:()=>void}){
 const identity=`${session.workspace.id}:${session.user.id}`,key=`orafo:support-admin:v1:${identity}`;
 const epoch=getSessionScope().generation,live=useRef(true),locked=useRef(false);
 const current=()=>{const scope=getSessionScope();return live.current&&scope.phase==='active'&&scope.identity===identity&&scope.generation===epoch};
 const [pending,setPending]=useState<Pending|null>(null),[blocked,setBlocked]=useState(false),[busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState('');
 const [channels,setChannels]=useState<Channels|null>(null),[email,setEmail]=useState(''),[businessEmail,setBusinessEmail]=useState('');
 const [items,setItems]=useState<(SupportFeedback&{processing?:SupportProcessing})[]>([]),[cursor,setCursor]=useState(''),[query,setQuery]=useState('');
 const [selected,setSelected]=useState<SupportFeedback&{processing?:SupportProcessing}|null>(null),[state,setState]=useState<SupportProcessing['state']>('processing'),[reply,setReply]=useState('');
 const fail=(cause:unknown)=>shownError(cause,'暂时无法核对，输入和原编号保持。');
 useEffect(()=>{live.current=true;try{const raw=sessionStorage.getItem(key);if(raw){const value=JSON.parse(raw);if(!value||!['channels','progress'].includes(value.kind)||!value.body)throw Error();setPending(value)}}catch{setBlocked(true);setError('本机原处理记录无法读取，已暂停新保存。请保留浏览器记录。')}return()=>{live.current=false}},[key]);
 async function load(more=false){if(locked.current)return;locked.current=true;setBusy(true);setError('');try{
  if(mode==='contact'){const result=await api.request<Channels>('GET','/support/contact');if(!current())return;if(!Number.isSafeInteger(result.revision)||result.revision<0)throw Error('当前服务还未提供联系渠道配置，请更新后重新读取。');setChannels(result);setEmail(result.email);setBusinessEmail(result.businessEmail)}
  else{const params=new URLSearchParams();if(query.trim())params.set('q',query.trim());if(more&&cursor)params.set('before',cursor);const result=await api.request<{items:(SupportFeedback&{processing?:SupportProcessing})[];nextCursor?:string}>('GET','/support/feedback/manage'+(params.size?'?'+params.toString():''));if(!current())return;if(!Array.isArray(result.items)||result.items.length>100)throw Error('反馈管理列表无法核对');setItems(old=>more?[...old,...result.items.filter(item=>!old.some(row=>row.id===item.id))]:result.items);setCursor(result.nextCursor||'')}
 }catch(cause){if(current())setError(fail(cause))}finally{locked.current=false;if(current())setBusy(false)}}
 useEffect(()=>{void load()},[mode]);
 function clear(entry:Pending){if(sessionStorage.getItem(key)!==JSON.stringify(entry))throw new Error('另一个窗口有新的操作，原记录仍保留。');sessionStorage.removeItem(key);setPending(null)}
 async function recover(){if(!pending||locked.current)return;locked.current=true;setBusy(true);setError('');try{
  if(pending.kind==='channels'){const result=await api.request<Channels>('GET','/support/contact');if(!current())return;if(result.revision!==pending.body.revision+1||result.email!==pending.body.email||result.businessEmail!==pending.body.businessEmail)throw Error('原联系渠道保存尚未确认，请保留原输入并核对当前配置。');setChannels(result)}
  else{const result=await api.request<SupportProcessing>('GET',`/support/feedback/processing/${pending.body.operationId}`);if(!current())return;if(result.operationId!==pending.body.operationId||result.feedbackId!==pending.body.feedbackId||result.state!==pending.body.state||result.reply!==pending.body.reply||result.revision!==pending.body.expectedRevision+1)throw Error('原处理回执与输入不一致，请保留原编号。')}
  clear(pending);onSaved?.();setNotice('已找回原保存回执，没有再次提交。')
 }catch(cause){if(current())setError(fail(cause))}finally{locked.current=false;if(current())setBusy(false)}}
 async function save(entry:Pending){if(locked.current||pending||blocked||!current())return;try{if(sessionStorage.getItem(key))throw Error('本机已有待核对操作，请重新打开并查询原编号。');sessionStorage.setItem(key,JSON.stringify(entry));setPending(entry)}catch(cause){setError(fail(cause));return}
  locked.current=true;setBusy(true);setError('');try{const result=await api.request<Channels|SupportProcessing>(entry.kind==='channels'?'PATCH':'POST',entry.kind==='channels'?'/support/contact':'/support/feedback/processing',entry.body);if(!current())return;
   if(entry.kind==='channels'){const row=result as Channels;if(row.revision!==entry.body.revision+1||row.email!==entry.body.email||row.businessEmail!==entry.body.businessEmail)throw Error('保存回执未完整核对');setChannels(row)}else{const row=result as SupportProcessing;if(row.operationId!==entry.body.operationId||row.feedbackId!==entry.body.feedbackId||row.revision!==entry.body.expectedRevision+1||row.state!==entry.body.state||row.reply!==entry.body.reply)throw Error('处理回执未完整核对');setItems(old=>old.map(item=>item.id===row.feedbackId?{...item,processing:row}:item));setSelected(old=>old?.id===row.feedbackId?{...old,processing:row}:old)}
   clear(entry);onSaved?.();setNotice('已保存到站内。没有发送邮件或向外部联系人推送。')
  }catch(cause){if(current()){if(cause instanceof OrafoApiError&&[400,403,409,422].includes(cause.status)){try{clear(entry)}catch{/* Preserve conflicting local intent. */}}setError(fail(cause))}}finally{locked.current=false;if(current())setBusy(false)}
 }
 useOriginalReadRecovery(pending?key+JSON.stringify(pending):null,recover);
 return <section className="help-support-admin"><h2>{mode==='contact'?'配置工作室联系渠道':'反馈处理台'}</h2><p>仅当前工作室所有者可管理。原受理正文保持；回复显示在站内，不自动外发。</p>{error&&<p role="alert">{error}</p>}{notice&&<p role="status">{notice}</p>}{pending&&<div role="status"><p>原保存结果待核对，不能提交替代操作。</p>{pending.kind==='progress'&&<code>{pending.body.operationId}</code>}<button type="button" disabled={busy} onClick={()=>void recover()}>查询原保存</button></div>}
 {mode==='contact'?<form onSubmit={event=>{event.preventDefault();if(channels)void save({kind:'channels',body:{email:email.trim(),businessEmail:businessEmail.trim(),revision:channels.revision}})}}><label>支持邮箱<input type="email" maxLength={254} disabled={busy||!channels} value={email} onChange={event=>setEmail(event.target.value)}/></label><label>商务邮箱<input type="email" maxLength={254} value={businessEmail} onChange={event=>setBusinessEmail(event.target.value)}/></label><p>填写实际由工作室管理的邮箱。留空保存会关闭对应入口。</p><button type="submit" disabled={busy||!channels||!!pending||blocked}>保存联系渠道</button><button type="button" disabled={busy} onClick={()=>void load()}>重新读取配置</button></form>:<>
 <form onSubmit={event=>{event.preventDefault();void load()}}><label>搜索工作室反馈<input type="search" maxLength={120} value={query} onChange={event=>setQuery(event.target.value)}/></label><button type="submit" disabled={busy}>查询反馈</button></form><ol>{items.map(item=><li key={item.id}><button type="button" disabled={busy||!!pending} onClick={()=>{setSelected(item);setState(item.processing?.state||'processing');setReply(item.processing?.reply||'')}}>{item.title} · {supportStateLabels[item.processing?.state||'received']}</button></li>)}</ol>{cursor&&<button type="button" disabled={busy} onClick={()=>void load(true)}>加载更早反馈</button>}
 {selected&&<form onSubmit={event=>{event.preventDefault();void save({kind:'progress',body:{operationId:crypto.randomUUID(),feedbackId:selected.id,expectedRevision:selected.processing?.revision||0,state,reply}})}}><h3>{selected.title}</h3><p>{selected.body}</p><p>原受理：{selected.id} · 当前处理版本 {selected.processing?.revision||0}</p><label>处理状态<select value={state} onChange={event=>setState(event.target.value as typeof state)}>{Object.entries(supportStateLabels).map(([id,label])=><option key={id} value={id}>{label}</option>)}</select></label><label>站内回复<textarea maxLength={6000} rows={4} value={reply} onChange={event=>setReply(event.target.value)}/></label><button type="submit" disabled={busy||!!pending||blocked}>保存处理与站内回复</button></form>}
 {selected&&<SupportThread session={session} feedbackId={selected.id}/>}
 </>}</section>;
}
