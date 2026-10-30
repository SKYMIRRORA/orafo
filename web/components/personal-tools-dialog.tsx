import {useEffect,useRef,useState} from 'react';
import {Dialog,DialogContent,DialogDescription,DialogTitle} from './ui/dialog';
import {Tabs,TabsList,TabsTrigger,TabsContent} from './ui/tabs';
import {api,OrafoApiError} from '@/lib/orafo/http';
import {readAuthoring,saveAuthoring,parseAuthoringPackage,downloadAuthoringFile,type AuthoringDocument,type PrivateSkill,type DeclarativePlugin} from '@/lib/orafo/account-authoring';
import {acknowledgeAuthoring,authoringDocumentDigest,authoringDocumentValue as documentValue,parsePersonalToolsDraft,type AuthoringComposer,type PendingAuthoringSave,type PersonalToolsDraft} from '@/lib/orafo/personal-tools-draft';
import {cacheScopeNamespace,useCacheScope} from '@/lib/orafo/cache';
import {getSessionScope} from '@/lib/orafo/session-scope';
import {useEditorDraft} from '@/lib/orafo/use-editor-draft';
import {requireBrowserSlotLock} from '@/lib/orafo/browser-slot-lock';
import {useAccountControls} from '@/lib/orafo/use-account-controls';
import {AccountControlsStatus} from './account-controls-status';
import type {Session} from '@/lib/orafo/types';
import {CREATIVE_TOOLS} from '@/lib/orafo/creative-tools';
import './light-appearance.css';
export type PersonalToolsPane='appearance'|'watermark'|'skills'|'plugins'|'redeem'|'credits';
type Props={open:boolean;pane:PersonalToolsPane;onOpenChange:(open:boolean)=>void;session:Session;onRefresh:()=>void};
type PendingRedemption={requestId:string;code:string};
type PendingIssue={requestId:string;credits:number;expiresAt:string;maxUses:number};
const validFinancialId=(value:unknown)=>typeof value==='string'&&/^[a-f0-9]{8}-[a-f0-9]{4}-[1-8][a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/i.test(value);
const financialValue=(value:object)=>JSON.stringify(Object.fromEntries(Object.entries(value).sort(([a],[b])=>a<b?-1:a>b?1:0)));
function parseFinancialRedemption(raw:string|null):PendingRedemption|null{if(raw===null)return null;const value=JSON.parse(raw);if(!value||!validFinancialId(value.requestId)||typeof value.code!=='string'||value.code.length>100||Object.keys(value).some(key=>!['requestId','code'].includes(key)))throw new Error('原兑换记录无法完整核对，请保留记录并回到原环境查询。');return{requestId:value.requestId,code:value.code}}
function parseFinancialIssue(raw:string|null):PendingIssue|null{if(raw===null)return null;const value=JSON.parse(raw);if(!value||!validFinancialId(value.requestId)||!Number.isSafeInteger(value.credits)||value.credits<1||value.credits>5000000||typeof value.expiresAt!=='string'||!Number.isFinite(Date.parse(value.expiresAt))||!Number.isSafeInteger(value.maxUses)||value.maxUses<1||value.maxUses>100||Object.keys(value).some(key=>!['requestId','credits','expiresAt','maxUses'].includes(key)))throw new Error('原签发记录无法完整核对，请保留记录并回到原环境查询。');return{requestId:value.requestId,credits:value.credits,expiresAt:value.expiresAt,maxUses:value.maxUses}}

const emptyComposer=():AuthoringComposer=>({name:'',instruction:'',version:'1.0.0',toolId:CREATIVE_TOOLS[0]?.id??''});
function hasComposerDraft(value:AuthoringComposer){const initial=emptyComposer();return !!value.name||!!value.instruction||value.version!==initial.version||value.toolId!==initial.toolId}
export function PersonalToolsDialog(props:Props){
 const verified=useCacheScope();
 if(!verified||verified.workspaceId!==props.session.workspace.id||verified.actorId!==props.session.user.id)return <Dialog open={props.open} onOpenChange={props.onOpenChange}><DialogContent className="personal-tools"><DialogTitle>账号与创作设置</DialogTitle><DialogDescription>正在核对当前账号和存档服务，尚未读取或保存私有设置。</DialogDescription></DialogContent></Dialog>;
 const namespace=cacheScopeNamespace(verified);
 return <PersonalToolsEditor key={namespace} {...props} namespace={namespace}/>;
}
function PersonalToolsEditor({open,pane,onOpenChange,session,onRefresh,namespace}:Props&{namespace:string}){
 const scope=JSON.stringify([session.workspace.id,session.user.id]),identity=session.workspace.id+':'+session.user.id;
 const redeemFrozen=useRef<PendingRedemption|null>(null),issueFrozen=useRef<{requestId:string;credits:number;expiresAt:string;maxUses:number}|null>(null);
 const pendingKey='orafo:redemption-pending:v2:'+namespace,legacyPendingKey='orafo:redemption-pending:v1:'+scope;
 const local=useEditorDraft([namespace,'personal-authoring-editor'],parsePersonalToolsDraft);
 const [tab,setTab]=useState<PersonalToolsPane>(pane),[doc,setDoc]=useState<AuthoringDocument|null>(null),[saved,setSaved]=useState(''),[busy,setBusy]=useState(false),[message,setMessage]=useState(''),[closeRequested,setCloseRequested]=useState(false),[pendingMeta,setPendingMetaState]=useState<PendingAuthoringSave|null>(null),[comparison,setComparison]=useState<AuthoringDocument|null>(null),[importing,setImporting]=useState(0);
 const [composer,setComposerState]=useState<AuthoringComposer>(emptyComposer);
 const newName=composer.name,newInstruction=composer.instruction,pluginTool=composer.toolId,pluginVersion=composer.version;
 const [code,setCode]=useState(''),[redemption,setRedemption]=useState<PendingRedemption|null>(null),[redemptionResult,setRedemptionResult]=useState('');
 const [financialWarning,setFinancialWarning]=useState('');
 const redeemBlocked=useRef(false),financialToken=useRef<symbol|null>(null);
 const [issueCredits,setIssueCredits]=useState(1000),[issueResult,setIssueResult]=useState(''),[issueRequest,setIssueRequest]=useState('');
 const importRef=useRef<HTMLInputElement>(null),mounted=useRef(true),epoch=useRef(0),editVersion=useRef(0),locked=useRef(false),written=useRef(false);
 const docRef=useRef<AuthoringDocument|null>(null),composerRef=useRef(composer),pendingRef=useRef<PendingAuthoringSave|null>(null),opened=useRef(open);opened.current=open;
 useEffect(()=>{mounted.current=true;return()=>{mounted.current=false;epoch.current++}},[]);
 const capture=()=>({epoch:epoch.current,generation:getSessionScope().generation});
 const current=(ticket:ReturnType<typeof capture>)=>{const now=getSessionScope();return mounted.current&&opened.current&&ticket.epoch===epoch.current&&now.phase==='active'&&now.identity===identity&&now.generation===ticket.generation};
 function setPending(value:PendingAuthoringSave|null){pendingRef.current=value;setPendingMetaState(value)}
 function frame():PersonalToolsDraft|null{return docRef.current?{schemaVersion:1,document:docRef.current,pending:pendingRef.current,composer:composerRef.current}:null}
 function remember(){
  const value=frame();if(!value)return false;
  if(!written.current&&local.client.getSnapshot().value&&!local.client.checkpoint())return false;
  written.current=true;local.client.setValue(value);return local.client.getSnapshot().saved;
 }
 function change(next:AuthoringDocument){docRef.current=next;setDoc(next);editVersion.current++;remember();setMessage('')}
 function changeComposer(patch:Partial<AuthoringComposer>){const next={...composerRef.current,...patch};composerRef.current=next;setComposerState(next);editVersion.current++;remember();setMessage('')}
 const setNewName=(value:string)=>changeComposer({name:value}),setNewInstruction=(value:string)=>changeComposer({instruction:value}),setPluginTool=(value:string)=>changeComposer({toolId:value}),setPluginVersion=(value:string)=>changeComposer({version:value});
 useEffect(()=>{if(open)setTab(pane)},[open,pane]);
 useEffect(()=>{
  epoch.current++;locked.current=false;financialToken.current=null;setImporting(0);written.current=false;
  if(!open)return;
  const ticket=capture();docRef.current=null;setDoc(null);composerRef.current=emptyComposer();setComposerState(composerRef.current);setIssueResult('');setRedemptionResult('');setCloseRequested(false);setMessage('');setBusy(true);setComparison(null);
  const retained=local.client.getSnapshot().value;setPending(retained?.pending??null);
  void readAuthoring().then(value=>{if(!current(ticket))return;docRef.current=value;setDoc(value);setSaved(documentValue(value))},error=>{if(current(ticket))setMessage(error instanceof Error?error.message:'设置读取失败，可重新打开重试')}).finally(()=>{if(current(ticket))setBusy(false)});
  redeemBlocked.current=false;redeemFrozen.current=null;setRedemption(null);setCode('');issueFrozen.current=null;setIssueRequest('');setFinancialWarning('');
  try{if(localStorage.getItem(legacyPendingKey)!==null||localStorage.getItem(legacyPendingKey+':issue')!==null)setFinancialWarning('本浏览器保留旧环境的兑换或签发原记录。原字节保持，当前环境不会加载或重试；请回到原服务核对。')}catch{setFinancialWarning('旧环境原记录暂不可读取，未迁移或删除。')}
  try{const value=parseFinancialRedemption(localStorage.getItem(pendingKey));if(value){setRedemption(value);redeemFrozen.current=value;setCode(value.code)}}catch{redeemBlocked.current=true;setMessage('本浏览器当前环境的原兑换记录未能完整读取，请保留原记录并核对原请求，不会创建新兑换。')}
  try{issueFrozen.current=parseFinancialIssue(localStorage.getItem(pendingKey+':issue'));setIssueRequest(issueFrozen.current?.requestId??'');if(issueFrozen.current)setIssueCredits(issueFrozen.current.credits)}catch{setIssueRequest('unreadable');setMessage('当前环境原签发记录损坏，请保留原记录并核对管理员签发历史。')}
  return()=>{epoch.current++};
 },[open,namespace]);
 const pendingSave=!!pendingMeta;
 const dirty=!!doc&&(documentValue(doc)!==saved||hasComposerDraft(composer)),draftAvailable=!!local.snapshot.value;
 function close(next:boolean){if(!next&&(dirty||pendingRef.current||importing||financialToken.current)){setCloseRequested(true);return}if(!next){epoch.current++;opened.current=false}onOpenChange(next)}
 function discardAndClose(){
  // Unknown saves retain their original identity and candidate for read-only recovery.
  if(!pendingRef.current)local.client.setValue(null);
  epoch.current++;opened.current=false;setCloseRequested(false);onOpenChange(false);
 }
 function restoreDraft(id?:string){
  if(busy||!docRef.current)return;
  if(id)local.client.restore(id);
  const value=local.client.getSnapshot().value;if(!value)return;
  if(written.current&&!local.client.checkpoint())return;
  setComparison(docRef.current);docRef.current=value.document;setDoc(value.document);composerRef.current=value.composer;setComposerState(value.composer);setPending(value.pending);editVersion.current++;written.current=true;
  setMessage('本机创作草稿已取回到本页，未发送保存；服务端当前内容仍可比较。');
 }
 function confirm(value:AuthoringDocument,version:number,checked=false){
  const working=docRef.current;if(!working)return;
  const later=editVersion.current!==version||documentValue(working)!==documentValue(value);
  const next=acknowledgeAuthoring(working,value);docRef.current=next;setDoc(next);setSaved(documentValue(value));setPending(null);setComparison(null);
  const retained=local.client.getSnapshot().value;
  if(!written.current&&retained){
   // A read-only confirmation must not erase a separately retained draft
   // that this page has not explicitly restored into its editor.
   if(documentValue(retained.document)!==documentValue(value)||hasComposerDraft(retained.composer))local.client.setValue({...retained,document:acknowledgeAuthoring(retained.document,value),pending:null});
   else local.client.setValue(null);
  }else if(documentValue(next)===documentValue(value)&&!hasComposerDraft(composerRef.current))local.client.setValue(null);else remember();
  setMessage(later?'原保存已确认；等待期间的新编辑仍保留，请另行审阅后保存。':checked?'已核对：服务端保存的是本页内容。':'设置已保存到当前账号与工作室。');
 }
 async function persist(){
  if(!docRef.current||locked.current||busy||pendingRef.current)return;
  locked.current=true;setBusy(true);setMessage('');const ticket=capture(),sent=structuredClone(docRef.current),version=editVersion.current;
  try{
   const digest=await authoringDocumentDigest(sent);if(!current(ticket))return;
   setPending({expectedRevision:sent.revision,digest});
   if(!remember()){setPending(null);remember();setMessage('本机原保存快照未能保留，本次没有发送。请先导出本页创作草稿或恢复浏览器存储。');return}
   const value=await saveAuthoring(sent);if(!current(ticket))return;
   if(value.revision!==sent.revision+1||documentValue(value)!==documentValue(sent))throw new Error('保存回执与送出快照不一致，请保留草稿核对');
   confirm(value,version);
  }catch(error){if(current(ticket)){remember();setMessage((error instanceof Error?error.message:'保存结果待核对')+'；本页编辑保留，请先核对当前服务端版本。')}}
  finally{locked.current=false;if(current(ticket))setBusy(false)}
 }
 async function checkSave(){
  const original=pendingRef.current;if(!docRef.current||!original||busy||locked.current)return;
  locked.current=true;setBusy(true);const ticket=capture(),version=editVersion.current;
  try{
   const server=await readAuthoring();if(!current(ticket))return;const digest=await authoringDocumentDigest(server);if(!current(ticket))return;
   if(digest===original.digest&&server.revision>original.expectedRevision)confirm(server,version,true);
   else{setComparison(server);setMessage('服务端内容与原保存快照不同。本页编辑没有被替换，请比较后决定保存基线。')}
  }catch(error){if(current(ticket))setMessage(error instanceof Error?error.message:'读取失败，请重试原核对')}
  finally{locked.current=false;if(current(ticket))setBusy(false)}
 }
 function useComparedBase(){if(!comparison||!docRef.current||busy)return;const next=acknowledgeAuthoring(docRef.current,comparison);docRef.current=next;setDoc(next);setSaved(documentValue(comparison));setPending(null);editVersion.current++;remember();setMessage('已使用刚读取的版本作为保存基线，本页编辑仍保留；再次保存才会提交。')}
 function addResource(kind:'skills'|'plugins'){
  const working=docRef.current,entry=composerRef.current;if(!working)return;
  if(!entry.name.trim()||!entry.instruction.trim()){setMessage('请填写名称与完整指令');return}
  if(new TextEncoder().encode(entry.name.trim()).length>120||new TextEncoder().encode(entry.instruction).length>(kind==='skills'?65536:16384)){setMessage('名称上限120字节，技能指令64 KiB，扩展指令16 KiB；原输入已保留');return}
  if(working[kind].length>=20){setMessage('每类最多保存20项，请先整理已有资源');return}
  const base={id:crypto.randomUUID(),name:entry.name.trim(),instruction:entry.instruction};
  composerRef.current=kind==='plugins'?emptyComposer():{...entry,name:'',instruction:''};setComposerState(composerRef.current);
  change(kind==='skills'?{...working,skills:[...working.skills,base]}:{...working,plugins:[...working.plugins,{id:base.id,name:base.name,version:entry.version,toolId:entry.toolId,instructions:base.instruction}]});
 }
 const exportPackage=()=>{const working=docRef.current;if(working)downloadAuthoringFile('orafo-private-resources.json',JSON.stringify({schemaVersion:1,skills:working.skills,plugins:working.plugins},null,2))};
 const exportDraft=()=>{const value=frame();if(value)downloadAuthoringFile('orafo-personal-authoring-draft.json',JSON.stringify(value,null,2))};
 async function importPackage(file:File|undefined){
  if(!file||!docRef.current)return;const ticket=capture();setImporting(count=>count+1);
  try{
   if(file.size>512*1024)throw new Error('资源文件超过512 KiB');const raw=await file.text();if(!current(ticket))return;
   const value=parseAuthoringPackage(raw),working=docRef.current;if(!working)return;
   if(working.skills.length+value.skills.length>20||working.plugins.length+value.plugins.length>20)throw new Error('导入后每类不能超过20项，当前输入和原文件保持，请先整理后重新选择文件。');
   change({...working,skills:[...working.skills,...value.skills],plugins:[...working.plugins,...value.plugins]});setMessage('资源已加入本页草稿，请审阅后保存；未覆盖已有资源。');
  }catch(error){if(current(ticket))setMessage(error instanceof Error?error.message:'资源文件未能读取')}
  finally{if(current(ticket))setImporting(count=>Math.max(0,count-1))}
 }
 const useResource=(kind:'skill'|'plugin',resource:PrivateSkill|DeclarativePlugin)=>{const working=docRef.current;if(!working)return;if(dirty||pendingRef.current||busy){setMessage('请先保存并核对当前资源，再使用固定版本');return}window.dispatchEvent(new CustomEvent('orafo:use-private-resource',{detail:{workspaceId:session.workspace.id,userId:session.user.id,revision:working.revision,kind,id:resource.id}}));close(false)};
 function beginFinancial(){
  if(busy||locked.current||financialToken.current)return null;
  const ticket=capture();if(!current(ticket))return null;
  const token=Symbol('financial-original');financialToken.current=token;setBusy(true);setMessage('');return{ticket,token};
 }
 type FinancialOperation=NonNullable<ReturnType<typeof beginFinancial>>;
 const financialCurrent=(operation:FinancialOperation)=>financialToken.current===operation.token&&current(operation.ticket);
 function finishFinancial(operation:FinancialOperation){if(financialCurrent(operation)){financialToken.current=null;setBusy(false)}}
 async function financialSlot<T>(operation:FinancialOperation,key:string,action:()=>T):Promise<T>{
  if(!financialCurrent(operation))throw new Error('原财务操作页面或身份已变化，请只查询原请求。');
  return requireBrowserSlotLock().request('orafo:financial-slot:'+key,{mode:'exclusive'},lock=>{
   if(!lock||!financialCurrent(operation))throw new Error('原财务操作页面或身份已变化，请只查询原请求。');return action();
  });
 }
 async function freezeFinancial(operation:FinancialOperation,key:string,body:PendingRedemption|PendingIssue){
  await financialSlot(operation,key,()=>{
   // Reject malformed new input before it can poison the durable original slot.
   if(key.endsWith(':issue'))parseFinancialIssue(JSON.stringify(body));else parseFinancialRedemption(JSON.stringify(body));
   const raw=localStorage.getItem(key),existing=key.endsWith(':issue')?parseFinancialIssue(raw):parseFinancialRedemption(raw),expected=financialValue(body);
   if(existing&&financialValue(existing)!==expected)throw new Error('另一窗口已登记不同的原财务请求，请重新打开核对；本次没有发送。');
   if(!existing)localStorage.setItem(key,JSON.stringify(body));
   const observed=key.endsWith(':issue')?parseFinancialIssue(localStorage.getItem(key)):parseFinancialRedemption(localStorage.getItem(key));
   if(!observed||financialValue(observed)!==expected)throw new Error('原财务请求没有安全保存，本次没有发送。');
  });
 }
 async function clearRedemption(operation:FinancialOperation,original:PendingRedemption){
  return financialSlot(operation,pendingKey,()=>{
   if(!redeemFrozen.current||financialValue(redeemFrozen.current)!==financialValue(original))return false;
   const stored=parseFinancialRedemption(localStorage.getItem(pendingKey));
   if(stored&&financialValue(stored)!==financialValue(original))return false;
   if(stored)localStorage.removeItem(pendingKey);
   return true;
  });
 }
 function validRedemptionReceipt(value:{requestId:string;credits:number;status:string},original:PendingRedemption){if(value.requestId!==original.requestId||value.status!=='redeemed'||!Number.isSafeInteger(value.credits)||value.credits<1)throw new Error('原兑换回执无法逐项核对，请保留原请求。')}
 const redeem=async()=>{
  if(session.role!=='owner'||redeemBlocked.current)return;
  const fresh=!redeemFrozen.current&&!redemption,original=redeemFrozen.current??redemption??{requestId:crypto.randomUUID(),code:code.trim()};
  if(!original.code){setMessage('请输入权益兑换码');return}
  const operation=beginFinancial();if(!operation)return;
  try{
   await freezeFinancial(operation,pendingKey,original);if(!financialCurrent(operation))return;
   redeemFrozen.current=original;setRedemption(original);
   const result=await api.request<{requestId:string;credits:number;status:string}>('POST','/billing/redemption-requests',original);if(!financialCurrent(operation))return;validRedemptionReceipt(result,original);
   const cleared=await clearRedemption(operation,original);if(!financialCurrent(operation))return;
   setRedemptionResult('已兑换 '+result.credits+' 积分。原请求 '+original.requestId);
   if(cleared){redeemFrozen.current=null;setRedemption(null);setCode('');setMessage('兑换成功，同一码不会重复入账。')}else setMessage('原兑换已确认，另一窗口的不同原请求保持。请重新打开核对，本页未清除后继记录。');
   onRefresh();
  }catch(error){
   if(!financialCurrent(operation))return;
   if(fresh&&error instanceof OrafoApiError&&error.status===400){
    try{const cleared=await clearRedemption(operation,original);if(!financialCurrent(operation))return;if(cleared){redeemFrozen.current=null;setRedemption(null);setMessage(error.message+'；本次未兑换，可检查并修改兑换码。');return}}catch{/* Preserve the original if journal cleanup is unavailable. */}
   }
   if(financialCurrent(operation))setMessage((error instanceof Error?error.message:'兑换结果未确认')+'；请核对原请求，不能换码或重新创建请求。');
  }finally{finishFinancial(operation)}
 };
 const recoverRedemption=async()=>{
  const original=redeemFrozen.current??redemption;if(!original)return;const operation=beginFinancial();if(!operation)return;
  try{
   const result=await api.request<{requestId:string;credits:number;status:string}>('GET','/billing/redemption-requests/'+encodeURIComponent(original.requestId));if(!financialCurrent(operation))return;validRedemptionReceipt(result,original);
   const cleared=await clearRedemption(operation,original);if(!financialCurrent(operation))return;
   setRedemptionResult('原请求已兑换 '+result.credits+' 积分：'+original.requestId);
   if(cleared){redeemFrozen.current=null;setRedemption(null);setCode('');setMessage('已找回原兑换回执。')}else setMessage('原兑换已确认，另一窗口的不同原请求保持。请重新打开核对，本页未清除后继记录。');
   onRefresh();
  }catch(error){if(financialCurrent(operation))setMessage((error instanceof Error?error.message:'暂未找到原回执')+'；仍保留原请求。可明确重试同一请求，不能改码。')}
  finally{finishFinancial(operation)}
 };
 const issue=async()=>{
  if(!session.developer||session.role!=='owner')return;if(issueRequest==='unreadable'){setMessage('请先核对原签发记录，未创建新兑换码。');return}
  const body=issueFrozen.current??{requestId:crypto.randomUUID(),credits:issueCredits,expiresAt:new Date(Date.now()+7*86400000).toISOString(),maxUses:1};const operation=beginFinancial();if(!operation)return;
  try{
   await freezeFinancial(operation,pendingKey+':issue',body);if(!financialCurrent(operation))return;issueFrozen.current=body;setIssueRequest(body.requestId);
   const value=await api.request<{requestId:string;code?:string;credits:number}>('POST','/billing/redemption-codes',body);if(!financialCurrent(operation))return;
   if(value.requestId!==body.requestId||value.credits!==body.credits)throw new Error('原签发回执与冻结请求不一致，请保留原编号查询。');
   setIssueResult(previous=>previous.startsWith('ORAFO-')?previous:value.code?value.code:'此签发请求已处理。原码不会再次显示，可查询原签发记录。');setMessage('仅限当前工作室使用，原码只显示一次，请自行保存。');
  }catch(error){if(financialCurrent(operation))setMessage((error instanceof Error?error.message:'签发结果待核对')+'；保留同一签发编号与内容，不另造兑换码。')}
  finally{finishFinancial(operation)}
 };
 const checkIssue=async()=>{
  const original=issueFrozen.current;if(!original)return;const operation=beginFinancial();if(!operation)return;
  try{
   const value=await api.request<{requestId:string;credits:number;expiresAt:string}>('GET','/billing/redemption-codes/'+encodeURIComponent(original.requestId));if(!financialCurrent(operation))return;
   if(value.requestId!==original.requestId||value.credits!==original.credits)throw new Error('原签发回执与冻结请求不一致，请保留原编号查询。');
   const note='已核对原签发：'+value.credits+'积分，原请求'+original.requestId+'。原码仅首次显示。';
   setIssueResult(previous=>previous.startsWith('ORAFO-')?previous:note);setMessage(note);
  }catch(error){if(financialCurrent(operation))setMessage(error instanceof Error?error.message:'原签发仍待核对')}
  finally{finishFinancial(operation)}
 };
 return <Dialog open={open} onOpenChange={close}><DialogContent className="personal-tools"><DialogTitle>账号与创作设置</DialogTitle><DialogDescription>设置与私有资源属于当前账号和工作室。导入及打开资源不会启动生成或自动采用。</DialogDescription><Tabs value={tab} onValueChange={value=>setTab(value as PersonalToolsPane)}><TabsList aria-label="账号与创作设置分类" style={{maxWidth:'100%',overflowX:'auto'}}>{([{id:'appearance',name:'外观'},{id:'watermark',name:'水印'},{id:'skills',name:'私有技能'},{id:'plugins',name:'扩展'},{id:'redeem',name:'兑换'},{id:'credits',name:'消耗顺序'}] as const).map(item=><TabsTrigger key={item.id} value={item.id}>{item.name}</TabsTrigger>)}</TabsList><div className="personal-tools-body">
 {message&&<p role="status">{message}</p>}{busy&&!doc&&<p aria-busy="true">正在读取设置…</p>}
 {local.snapshot.error&&<p role="alert">{local.snapshot.error} 当前编辑仍保留，可以导出完整创作草稿。</p>}
 {draftAvailable&&<aside className="authoring-resource"><p>本浏览器保留了创作草稿，尚未替换当前页面。只含设置与创作指令，不含密码或兑换码。</p><button className="secondary-button" disabled={busy||!doc} onClick={()=>restoreDraft()}>取回本机创作草稿</button></aside>}
 {!!local.snapshot.alternatives.length&&<details><summary>另有 {local.snapshot.alternatives.length} 份窗口创作草稿，均已保留</summary>{local.snapshot.alternatives.map(choice=><p key={choice.id}>{new Date(choice.updatedAt).toLocaleString()}<button className="secondary-button" disabled={busy||!doc} onClick={()=>restoreDraft(choice.id)}>取回这份窗口草稿</button></p>)}</details>}
 {importing>0&&<p role="status">正在读取资源文件；关闭前会保留当前输入并确认是否停止本次导入。</p>}
 <TabsContent value="appearance"><SharedAppearanceSettings/></TabsContent>
 <TabsContent value="watermark">{doc&&<><h3>图片导出水印</h3><p>仅控制独立导出副本。预览角标使用个人中心的「AI 水印设置」，两者分别保存；原件与供应商标记保持。</p><label><span>水印状态</span><select value={doc.preferences.watermark.enabled?'on':'off'} onChange={event=>change({...doc,preferences:{...doc.preferences,watermark:{...doc.preferences.watermark,enabled:event.target.value==='on'}}})}><option value="off">关闭</option><option value="on">启用副本水印</option></select></label><label>文字<input maxLength={80} value={doc.preferences.watermark.text} onChange={event=>change({...doc,preferences:{...doc.preferences,watermark:{...doc.preferences.watermark,text:event.target.value}}})}/></label><label>位置<select value={doc.preferences.watermark.position} onChange={event=>change({...doc,preferences:{...doc.preferences,watermark:{...doc.preferences.watermark,position:event.target.value as 'bottom-left'|'bottom-right'}}})}><option value="bottom-right">右下角</option><option value="bottom-left">左下角</option></select></label><label>不透明度<input type="range" min={0.1} max={1} step={0.05} value={doc.preferences.watermark.opacity} onChange={event=>change({...doc,preferences:{...doc.preferences,watermark:{...doc.preferences.watermark,opacity:Number(event.target.value)}}})}/></label><div className="watermark-preview" aria-label="水印位置预览"><strong>原件保持</strong><span style={{[doc.preferences.watermark.position==='bottom-left'?'left':'right']:16,opacity:doc.preferences.watermark.opacity}}>{doc.preferences.watermark.enabled?doc.preferences.watermark.text:''}</span></div></>}</TabsContent>
 {(['skills','plugins'] as const).map(kind=><TabsContent key={kind} value={kind}>{doc&&<><h3>{kind==='skills'?'私有创作技能':'声明式工作流扩展'}</h3><p>{kind==='skills'?'保存完整指令，使用时创建待继续创作的工程，不自动发起模型调用。':'安装JSON资源包或编写工作流说明，调用已注册工具。不会安装脚本、浏览器权限或远程可执行代码。'}</p><div className="authoring-actions"><button className="secondary-button" onClick={()=>importRef.current?.click()}>导入资源包</button><button className="secondary-button" onClick={exportPackage}>导出本页资源</button></div><label>名称<input value={newName} maxLength={80} onChange={event=>setNewName(event.target.value)}/></label>{kind==='plugins'&&<><label>版本<input value={pluginVersion} maxLength={40} onChange={event=>setPluginVersion(event.target.value)}/></label><label>调用工具<select value={pluginTool} onChange={event=>setPluginTool(event.target.value)}>{CREATIVE_TOOLS.map(tool=><option value={tool.id} key={tool.id}>{tool.name}</option>)}</select></label></>}<label>{kind==='skills'?'完整指令（最多64 KiB）':'工作流指令（最多16 KiB）'}<textarea value={newInstruction} maxLength={kind==='skills'?65536:16384} onChange={event=>setNewInstruction(event.target.value)}/></label><button className="secondary-button" onClick={()=>addResource(kind)}>加入{kind==='skills'?'技能':'扩展'}草稿</button>{doc[kind].length===0?<p>还没有私有资源。可以编写指令或导入JSON包。</p>:doc[kind].map(resource=><article className="authoring-resource" key={resource.id}><h3>{resource.name}</h3><details><summary>查看完整指令</summary><pre style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{'instruction'in resource?resource.instruction:resource.instructions}</pre></details><div className="authoring-actions"><button className="secondary-button" disabled={dirty||pendingSave} onClick={()=>useResource(kind==='skills'?'skill':'plugin',resource)}>使用已保存版本</button><button className="secondary-button" onClick={()=>change({...doc,[kind]:doc[kind].filter(item=>item.id!==resource.id)})}>从本页移除</button></div></article>)}</>}</TabsContent>)}
 <TabsContent value="redeem"><h3>权益兑换</h3>{financialWarning&&<p role="status">{financialWarning}</p>}<p>兑换码由管理员签发，权益进入当前工作室。仅所有者可执行，同一码每人只兑换一次。</p><label>兑换码<input value={code} onChange={event=>setCode(event.target.value)} disabled={!!redemption||busy} autoComplete="off"/></label>{redemption?<><p>原请求：{redemption.requestId}</p><div className="authoring-actions"><button className="secondary-button" disabled={busy} onClick={()=>void recoverRedemption()}>查询原兑换结果</button><button className="secondary-button" disabled={busy||session.role!=='owner'} onClick={()=>void redeem()}>重试同一请求</button></div></>:<button className="primary-button" disabled={busy||redeemBlocked.current||session.role!=='owner'||!code.trim()} onClick={()=>void redeem()}>兑换到当前工作室</button>}{redemptionResult&&<div><strong>{redemption?'上一笔兑换回执':'兑换回执'}</strong><p role="status">{redemptionResult}</p></div>}{session.developer&&session.role==='owner'&&<details><summary>管理员签发单次兑换码</summary><label>积分数量<input type="number" min={1} max={1000000} value={issueCredits} disabled={!!issueRequest} onChange={event=>setIssueCredits(Number(event.target.value))}/></label><p>七天内有效、最多一次、仅当前工作室。此操作会创建真实权益凭证。</p><button className="secondary-button" disabled={busy} onClick={()=>void issue()}>{issueRequest?'重试同一签发请求':'明确签发'}</button>{issueRequest&&<button className="secondary-button" disabled={busy} onClick={()=>void checkIssue()}>查询原签发记录</button>}{issueResult&&<label>原兑换码（仅首次显示）<input readOnly value={issueResult} onFocus={event=>event.currentTarget.select()}/></label>}</details>}</TabsContent>
 <TabsContent value="credits"><h3>积分消耗规则</h3><p>系统先使用即将到期的可用积分；同一到期时间依次为今日、体验、订阅、充值积分。已冻结积分绑定原任务，不因页面设置重新分配。</p><p>此规则避免可用权益过期。可在订阅与订单查看当前余额与来源，不提供会改变原账本承诺的本机假开关。</p></TabsContent>
 {comparison&&<details><summary>比较服务端当前版本 {comparison.revision}（不替换本页）</summary><pre style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{JSON.stringify(comparison,null,2)}</pre><button className="secondary-button" disabled={busy} onClick={useComparedBase}>保留本页编辑，使用已读版本作为保存基线</button></details>}
 </div></Tabs><input ref={importRef} type="file" accept="application/json,.json" hidden onChange={event=>{const file=event.target.files?.[0];event.target.value='';void importPackage(file)}}/>
 <footer><button className="secondary-button" disabled={!doc} onClick={exportDraft}>导出完整创作草稿</button>{closeRequested?<><p>本页有未保存或待核对内容。可以继续编辑、导出资源，或明确放弃本页更改。关闭不会取消已发送的兑换或签发，原请求仍保留；首次签发的原码可能无法再次显示。</p><button className="secondary-button" onClick={()=>setCloseRequested(false)}>继续编辑</button><button className="secondary-button" onClick={discardAndClose}>放弃本页更改并关闭</button></>:<><small>{dirty?'有未保存更改':'当前已保存内容'}</small>{pendingSave?<button className="secondary-button" disabled={busy} onClick={()=>void checkSave()}>核对原保存结果</button>:<button className="primary-button" disabled={!dirty||busy||!doc} onClick={()=>void persist()}>保存设置与资源</button>}<button className="secondary-button" onClick={()=>close(false)}>关闭</button></>}</footer></DialogContent></Dialog>;
}

function SharedAppearanceSettings(){
 const {controls,client,state,captureCurrent}=useAccountControls();
 const blocked=!client||state.revision===null||state.phase==='saving'||!!state.pending;
 return <><h3>选择外观</h3><p>使用当前账号的统一外观偏好，点击后明确保存；不会从旧创作草稿覆盖外观。</p><div className="authoring-actions">{(['dark','light'] as const).map(theme=><button type="button" key={theme} className="secondary-button" aria-pressed={controls.appearance===theme} disabled={blocked} onClick={()=>{if(client)void client.save({...controls,appearance:theme},captureCurrent())}}>{theme==='dark'?'深色':'浅色'}</button>)}</div><AccountControlsStatus captureCurrent={captureCurrent}/></>;
}
