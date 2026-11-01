import { useEffect, useRef, useState } from 'react';
import { ArrowLeft, ArchiveRestore, RefreshCw, Trash2 } from 'lucide-react';
import { useSession } from './auth-gate';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from './ui/dialog';
import { OriginalAssetDetail } from './asset-library';
import AssetTrashPanel from './asset-trash';
import { AssetReuseDialog } from './asset-reuse';
import { api, OrafoApiError } from '@/lib/orafo/http';
import { getSnapshot, listProjectRows } from '@/lib/orafo/projects';
import { projectListPhaseFromError, projectListState, type ProjectListPhase } from '@/lib/orafo/project-list-state';
import { changeAssetTrash, pendingAssetTrash, recoverAssetTrash } from '@/lib/orafo/asset-trash';
import { initialOrganizationRules, loadOrganizationPending, organizationPendingKey, organizationRequest, parseOrganizationTags, prepareOrganization, readOrganization, storeOrganizationPending, submitOrganization, type MetadataValues, type OrganizationBatch, type OrganizationPreview, type OrganizationRequest, type OrganizationRules, type OrganizationUndoPreview } from '@/lib/orafo/asset-management';
import type { ProjectRow, Snapshot } from '@/lib/orafo/types';
import type { StorageFile } from '@/lib/orafo/storage-space';
import { AssetOrganizationFiles } from './asset-organization-files';
import {readTrashedAssetIds} from '@/lib/orafo/asset-catalog';
import {useOriginalReadRecovery} from '@/lib/orafo/use-original-read-recovery';
import './asset-management.css';
import { shownError } from '@/lib/orafo/shown-error';

type Metadata = MetadataValues & {assetId:string;revision:number};
type FileRow = StorageFile & {metadata?:Metadata};
const message = (reason:unknown) => shownError(reason, '读取失败，请重试');
const endpoint = (id:string) => `/projects/${encodeURIComponent(id)}`;

export default function AssetManagement({onBack,onOpenProject}:{onBack:()=>void;onOpenProject:(id:string)=>void}) {
 const {session}=useSession();
 const identity={workspaceId:session.workspace.id,userId:session.user.id};
 const writable=session.role==='owner'||session.role==='editor';
 const [mode,setMode]=useState<'organize'|'trash'>('organize');
 const [projects,setProjects]=useState<ProjectRow[]>([]),[projectId,setProjectId]=useState(''),[listPhase,setListPhase]=useState<ProjectListPhase>('loading');
 const [snapshot,setSnapshot]=useState<Snapshot|null>(null),[files,setFiles]=useState<FileRow[]>([]);
 const [selected,setSelected]=useState<string[]>([]),[rules,setRules]=useState<OrganizationRules>(()=>structuredClone(initialOrganizationRules)),[tags,setTags]=useState('');
 const [preview,setPreview]=useState<OrganizationPreview|null>(null),[undo,setUndo]=useState<OrganizationUndoPreview|null>(null);
 const [history,setHistory]=useState<OrganizationBatch[]>([]),[historyCursor,setHistoryCursor]=useState('');
 const [pending,setPending]=useState<OrganizationRequest|null>(()=>{try{return loadOrganizationPending(session)}catch{return null}});
 const [recoveryBlocked,setRecoveryBlocked]=useState(()=>{try{loadOrganizationPending(session);return false}catch{return true}});
 const [blockedHint,setBlockedHint]=useState<{commandId?:string;projectId?:string;detail:string}|null>(null);
 const [canRetry,setCanRetry]=useState(false);
 const [loading,setLoading]=useState(false),[busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState(''),[version,setVersion]=useState(0);
 const [detail,setDetail]=useState<FileRow|null>(null),[reuse,setReuse]=useState<FileRow|null>(null),[trash,setTrash]=useState<FileRow|null>(null);
 const epoch=useRef(0),lock=useRef(false);
 const refresh=()=>{setNotice('');setVersion(value=>value+1)};
 useEffect(()=>{let cancelled=false;setListPhase('loading');setProjects([]);listProjectRows('active').then(rows=>{if(!cancelled){setProjects(rows);setListPhase('ready');setProjectId(current=>rows.some(row=>row.id===current)?current:rows[0]?.id??'')}}).catch(reason=>{if(!cancelled){setListPhase(projectListPhaseFromError(reason));}});return()=>{cancelled=true}},[identity.workspaceId,identity.userId,version]);
 useEffect(()=>{
  const turn=++epoch.current;setSelected([]);setPreview(null);setUndo(null);setDetail(null);setReuse(null);setTrash(null);setError('');setFiles([]);setSnapshot(null);setHistory([]);setHistoryCursor('');
  if(!projectId)return;
  setLoading(true);
  async function read(){
   const [snap,metadata,batches]=await Promise.all([getSnapshot(projectId),api.request<{items:Metadata[]}>('GET',`${endpoint(projectId)}/asset-metadata`),api.request<{items:OrganizationBatch[];nextCursor?:string}>('GET',`${endpoint(projectId)}/asset-organization/batches`)]);
   const removed=await readTrashedAssetIds(snap.assets.map(asset=>asset.id));
   if(turn!==epoch.current)return;
   if(snap.project.id!==projectId||!Array.isArray(metadata.items))throw new Error('工程或资料范围无法核对');
   const indexed=new Map(metadata.items.map(item=>[item.assetId,item]));
   setSnapshot(snap);setFiles(snap.assets.filter(asset=>!removed.has(asset.id)).map(asset=>({id:asset.id,name:asset.name||'未命名原件',mimeType:asset.mimeType||'application/octet-stream',size:(asset as typeof asset&{size?:number}).size??Number.NaN,createdAt:(asset as typeof asset&{createdAt?:string}).createdAt||'',projectId,projectName:snap.project.name,projectStatus:snap.project.status,metadata:indexed.get(asset.id)})));
   setHistory(batches.items);setHistoryCursor(batches.nextCursor||'');
  }
  void read().catch(reason=>{if(turn===epoch.current)setError(message(reason))}).finally(()=>{if(turn===epoch.current)setLoading(false)});
  return()=>{epoch.current++};
 },[projectId,version,identity.workspaceId,identity.userId]);
 function changeRules(next:OrganizationRules){setRules(next);setPreview(null);setUndo(null)}
 async function prepare(){if(!snapshot||lock.current||pending)return;lock.current=true;setBusy(true);setError('');try{const value=await prepareOrganization(projectId,snapshot.project.branchId,selected,{...rules,tags:{...rules.tags,values:parseOrganizationTags(tags)}});setPreview(value);setUndo(null)}catch(reason){setError(message(reason))}finally{lock.current=false;setBusy(false)}}
 function forgetLocal(){try{sessionStorage.removeItem(organizationPendingKey(session))}catch{/* A confirmed server receipt remains authoritative if local cleanup is unavailable. */}}
 useEffect(()=>{
  if(!recoveryBlocked){setBlockedHint(null);return;}
  const id=/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
  try{
   const raw=sessionStorage.getItem(organizationPendingKey(session));
   if(!raw){setBlockedHint({detail:"本机没有可读取的恢复记录正文。"});return;}
   let value:unknown;
   try{value=JSON.parse(raw);}catch{setBlockedHint({detail:"本机恢复记录不是合法 JSON，无法自动核对。"});return;}
   const row=value && typeof value==="object" ? value as Record<string,unknown> : null;
   const commandId=typeof row?.commandId==="string" && id.test(row.commandId) ? row.commandId : undefined;
   const projectId=typeof row?.projectId==="string" && id.test(row.projectId) ? row.projectId : undefined;
   const foreign=typeof row?.workspaceId==="string" && row.workspaceId!==identity.workspaceId || typeof row?.actorId==="string" && row.actorId!==identity.userId;
   setBlockedHint({commandId,projectId,detail:foreign?"记录里的工作区或账号与当前登录不符。":commandId?"记录无法完整核对，但仍可读到原 commandId。":"记录损坏或字段不完整，无法自动查询。"});
  }catch{setBlockedHint({detail:"本机恢复记录暂时读不到。"});}
 },[recoveryBlocked,session,identity.workspaceId,identity.userId]);
 async function probeBlockedReceipt(){
  if(!blockedHint?.commandId||!blockedHint.projectId||lock.current)return;
  lock.current=true;setBusy(true);setError('');
  try{
   const value=await api.request<{commandId?:string;result?:{status?:string}}>("GET",`/projects/${encodeURIComponent(blockedHint.projectId)}/asset-organization/commands/${encodeURIComponent(blockedHint.commandId)}`);
   setNotice(`已查到原批次 ${value.commandId??blockedHint.commandId}${value.result?.status?`（${value.result.status}）`:""}。回执以服务端为准；确认无待处理批次后可清除本机记录。`);
  }catch(reason){setError(`${message(reason)}。查询失败不代表没有执行；可稍后重试，或确认无原批次后清除本机记录。`);}
  finally{lock.current=false;setBusy(false);}
 }
 function clearBlockedRecovery(){
  if(!window.confirm("清除本机恢复记录只会解除本页暂停，不会取消服务端已执行的批次。确认清除？"))return;
  forgetLocal();setRecoveryBlocked(false);setBlockedHint(null);setPending(null);setCanRetry(false);setError('');setNotice("已清除本机恢复记录，可以重新整理。");
 }
 function confirmed(){forgetLocal();setPending(null);setCanRetry(false);setPreview(null);setUndo(null);refresh()}
 async function writeOriginal(request:OrganizationRequest,fresh=false){
  try{await submitOrganization(request);confirmed();setNotice(request.type==='assetMetadata.undo'?'原批次可撤销的资料已还原。':'资产资料已按预览保存。')}
  catch(reason){
   let missing=false;
   try{await readOrganization(request);confirmed();setNotice('已找回原批次回执。');return}catch(readError){missing=readError instanceof OrafoApiError&&readError.status===404}
   if(fresh&&missing&&reason instanceof OrafoApiError&&[400,401,403,404,409,422].includes(reason.status)){forgetLocal();setPending(null);setCanRetry(false);setPreview(null);setUndo(null);setError(`${message(reason)}。本次请求被拒绝，请重新读取预览。`)}
   else setError(`${message(reason)}。结果尚未确认，请查询原批次；不会自动再次提交。`);
  }
 }
 async function apply(){
  if(!snapshot||(!preview&&!undo)||pending||recoveryBlocked||lock.current)return;
  const request:OrganizationRequest=undo?{commandId:crypto.randomUUID(),projectId,branchId:undo.branchId,workspaceId:identity.workspaceId,actorId:identity.userId,type:'assetMetadata.undo',assetIds:[...undo.assetIds],expectedRevisions:{...undo.expectedRevisions},payload:{batchCommandId:undo.commandId,digest:undo.digest}}:organizationRequest(session,projectId,preview!);
  try{storeOrganizationPending(session,request)}catch{setError('浏览器无法保存原批次恢复信息，尚未提交整理。');return}
  lock.current=true;setBusy(true);setError('');setPending(request);setCanRetry(false);
  try{await writeOriginal(request,true)}finally{lock.current=false;setBusy(false)}
 }
 async function recover(){if(!pending||lock.current)return;lock.current=true;setBusy(true);setError('');setCanRetry(false);try{await readOrganization(pending);confirmed();setNotice('已找回原批次回执。')}catch(reason){setCanRetry(reason instanceof OrafoApiError&&reason.status===404);setError(`${message(reason)}。暂未找到回执不代表没有执行；可以继续查询，或明确重试同一批次，原范围和修订不变。`)}finally{lock.current=false;setBusy(false)}}
 async function retryOriginal(){if(!pending||!canRetry||lock.current)return;lock.current=true;setBusy(true);setError('');setCanRetry(false);try{await writeOriginal(pending)}finally{lock.current=false;setBusy(false)}}
 async function prepareUndo(batch:OrganizationBatch){if(!snapshot||pending||lock.current)return;lock.current=true;setBusy(true);setError('');try{const value=await api.request<OrganizationUndoPreview>('POST',`${endpoint(projectId)}/asset-organization/batches/${batch.commandId}/undo-preview`,{branchId:snapshot.project.branchId});setUndo(value);setPreview(null)}catch(reason){setError(message(reason))}finally{lock.current=false;setBusy(false)}}
 async function moreHistory(){if(!historyCursor||lock.current)return;lock.current=true;setBusy(true);try{const value=await api.request<{items:OrganizationBatch[];nextCursor?:string}>('GET',`${endpoint(projectId)}/asset-organization/batches?cursor=${encodeURIComponent(historyCursor)}`);setHistory(old=>[...old,...value.items.filter(item=>!old.some(prior=>prior.commandId===item.commandId))]);setHistoryCursor(value.nextCursor||'')}catch(reason){setError(message(reason))}finally{lock.current=false;setBusy(false)}}
 async function moveToTrash(){if(!trash||lock.current)return;lock.current=true;setBusy(true);setError('');try{const operation=pendingAssetTrash(identity,trash.id);if(operation)await recoverAssetTrash(operation);else await changeAssetTrash(identity,trash.id,'trash');setTrash(null);refresh();setNotice(operation?'已找回原操作回执，当前列表已刷新。':'原件已移入回收站，仍保留原件与配额。')}catch(reason){setError(message(reason))}finally{lock.current=false;setBusy(false)}}
 useOriginalReadRecovery(pending?`${identity.workspaceId}:${identity.userId}:${pending.commandId}`:null,recover);
 const listEmpty=projectListState({phase:listPhase,count:projects.length,query:''});
 const disabled=busy||loading||!!pending||recoveryBlocked||listPhase==='loading'||listPhase==='unauthorized'||listPhase==='forbidden';
 const changes=undo?.items??preview?.items??[];
 return <section className="asset-management" aria-label="资产管理">
  <header className="asset-management-heading"><div><button type="button" onClick={onBack}><ArrowLeft size={15}/>返回资产</button><h1>管理资产</h1><p>整理显示名称、标签与用途，或把原件复用到另一个项目。</p></div><button type="button" disabled={busy||loading} onClick={refresh} aria-label="刷新资产管理"><RefreshCw size={17}/></button></header>
  <nav className="asset-management-tabs" aria-label="资产管理分类"><button type="button" aria-current={mode==='organize'?'page':undefined} onClick={()=>{setNotice('');setMode('organize')}}>资料整理</button><button type="button" aria-current={mode==='trash'?'page':undefined} onClick={()=>{setNotice('');setMode('trash')}}><Trash2 size={15}/>回收站</button></nav>
  {mode==='trash'?<AssetTrashPanel onChanged={refresh}/>:<>
   {recoveryBlocked&&<div className="asset-management-error" role="alert"><p>原批次恢复记录无法核对，已暂停新的整理。{blockedHint?.detail?` ${blockedHint.detail}`:""}</p><div className="asset-management-pending">{blockedHint?.commandId&&blockedHint.projectId&&<button type="button" disabled={busy} onClick={()=>void probeBlockedReceipt()}>查询原批次回执</button>}<button type="button" disabled={busy} onClick={clearBlockedRecovery}>清除本机恢复记录并解除暂停</button></div></div>}
   {pending&&<div className="asset-management-pending" role="status"><span>原批次尚待确认 <code>{pending.commandId}</code></span><button type="button" disabled={busy} onClick={()=>void recover()}>查询原批次</button>{canRetry&&<button type="button" disabled={busy} onClick={()=>void retryOriginal()}>重试原批次</button>}</div>}
   {error&&<p className="asset-management-error" role="alert">{error}</p>}{notice&&<p role="status" className="asset-management-notice">{notice}</p>}
   <div className="asset-management-project"><label htmlFor="asset-management-project">项目</label><select id="asset-management-project" value={projectId} disabled={disabled} onChange={event=>setProjectId(event.target.value)}>{listPhase!=='ready'||!projects.length?<option value="">{listPhase==='loading'?'正在读取项目…':listPhase==='unauthorized'?'登录已失效':listPhase==='forbidden'?'没有权限查看项目':listPhase==='error'?'项目暂时读不出来':'暂无活动项目'}</option>:null}{projects.map(project=><option value={project.id} key={project.id}>{project.name}</option>)}</select><span>{selected.length?`已选择 ${selected.length} 份`:`${files.length} 份原件`}</span></div>
   {listPhase==='unauthorized'&&listEmpty&&<p className="asset-management-error" role="alert">{listEmpty.title}</p>}
   {listPhase==='forbidden'&&listEmpty&&<p className="asset-management-error" role="alert">{listEmpty.title}。这不是空列表，也不是读取失败。</p>}
   {listPhase==='error'&&listEmpty&&<div className="asset-management-pending" role="alert"><span>{listEmpty.title}</span><button type="button" disabled={busy} onClick={refresh}>{listEmpty.action??'再试一次'}</button></div>}
   {listPhase==='ready'&&listEmpty&&<p role="status" className="asset-management-notice">{listEmpty.title}。请先创建或恢复活动项目。</p>}
   {listPhase!=='ready'?<p role="status">{listPhase==='loading'?'正在读取项目…':listPhase==='unauthorized'?'登录已失效，无法读取项目。':listPhase==='forbidden'?'当前账号没有权限查看这些项目。':'项目列表未就绪，暂不读取原件。'}</p>:loading?<p role="status">正在读取项目原件与资料…</p>:files.length?<AssetOrganizationFiles key={identity.workspaceId+':'+identity.userId+':'+projectId+':'+version} files={files} selected={selected} disabled={disabled} writable={writable} onSelected={ids=>{setSelected(ids);setPreview(null);setUndo(null)}} onDetail={setDetail} onReuse={setReuse} onTrash={file=>{setTrash(file);setError('')}}/>:!error&&<div className="asset-management-empty"><h2>这个项目还没有原件</h2><p>上传原件后，可以在这里整理资料或跨项目复用。</p></div>}
   {writable&&!!files.length&&<form className="asset-management-rules" onSubmit={event=>{event.preventDefault();void prepare()}}><h2>批量整理</h2><p>选择原件后先查看差异。整理只修改资料，原文件名、原件内容和采用状态保持不变。</p><fieldset disabled={disabled}><div className="asset-management-rule"><label htmlFor="asset-name-mode">显示名称</label><select id="asset-name-mode" value={rules.name.mode} onChange={event=>changeRules({...rules,name:{...rules.name,mode:event.target.value as OrganizationRules['name']['mode']}})}><option value="keep">保持</option><option value="prefix">添加前缀</option><option value="suffix">添加后缀</option><option value="number">按序编号</option></select>{rules.name.mode!=='keep'&&<input aria-label="名称文字" placeholder={rules.name.mode==='number'?'编号前缀':'要添加的文字'} maxLength={300} value={rules.name.text} onChange={event=>changeRules({...rules,name:{...rules.name,text:event.target.value}})}/>}</div>{rules.name.mode==='number'&&<div className="asset-management-rule"><label htmlFor="asset-number-start">起始序号</label><input id="asset-number-start" type="number" min={0} max={999999999} value={rules.name.start} onChange={event=>changeRules({...rules,name:{...rules.name,start:Number(event.target.value)}})}/><label htmlFor="asset-number-digits">位数</label><input id="asset-number-digits" type="number" min={1} max={9} value={rules.name.digits} onChange={event=>changeRules({...rules,name:{...rules.name,digits:Number(event.target.value)}})}/></div>}<div className="asset-management-rule"><label htmlFor="asset-tag-mode">标签</label><select id="asset-tag-mode" value={rules.tags.mode} onChange={event=>changeRules({...rules,tags:{...rules.tags,mode:event.target.value as OrganizationRules['tags']['mode']}})}><option value="keep">保持</option><option value="add">添加</option><option value="remove">移除指定标签</option><option value="replace">替换全部标签</option></select>{rules.tags.mode!=='keep'&&<input aria-label="标签内容" placeholder="用逗号分隔，替换时留空会清空" value={tags} onChange={event=>{setTags(event.target.value);setPreview(null);setUndo(null)}}/>}</div><div className="asset-management-rule"><label htmlFor="asset-purpose-mode">用途</label><select id="asset-purpose-mode" value={rules.purpose.mode} onChange={event=>changeRules({...rules,purpose:{...rules.purpose,mode:event.target.value as OrganizationRules['purpose']['mode']}})}><option value="keep">保持</option><option value="set">设为</option><option value="clear">清空</option></select>{rules.purpose.mode==='set'&&<input aria-label="用途内容" maxLength={500} placeholder="这批原件的用途" value={rules.purpose.value} onChange={event=>changeRules({...rules,purpose:{...rules.purpose,value:event.target.value}})}/>}</div><button type="submit" className="primary-button" disabled={!selected.length}>{busy?'正在核对…':'预览整理'}</button></fieldset></form>}
   {!!history.length&&<section className="asset-management-history"><h2>整理记录</h2><p>撤销会重新核对资料修订，后来修改过的字段会受保护。</p>{history.map(batch=><div key={batch.commandId}><span>{new Date(batch.createdAt).toLocaleString('zh-CN')} · {batch.assetIds.length} 份原件<small>{batch.commandId}</small></span>{batch.undoneBy?<span>已撤销</span>:writable&&<button type="button" disabled={disabled} onClick={()=>void prepareUndo(batch)}><ArchiveRestore size={15}/>预览撤销</button>}</div>)}{historyCursor&&<button type="button" disabled={disabled} onClick={()=>void moreHistory()}>更多记录</button>}</section>}
  </>}
  <Dialog open={!!preview||!!undo} onOpenChange={open=>{if(!open&&!busy){setPreview(null);setUndo(null)}}}><DialogContent className="asset-management-preview" onPointerDownOutside={event=>event.preventDefault()}><DialogHeader><DialogTitle>{undo?'核对撤销差异':'核对整理差异'}</DialogTitle><DialogDescription>确认后按这份预览和修订保存。资料有新变化时，本次操作会停止。</DialogDescription></DialogHeader><div className="asset-management-differences">{preview?.warnings?.map((warning,index)=><p key={index}>{warning}</p>)}{undo?.conflicts?.map((conflict,index)=><p key={index}>{conflict.field}：{conflict.reason}</p>)}{changes.map(item=><article key={item.assetId}><strong>{item.originalName}</strong><div><span>原资料</span><p>{item.before.displayName}<br/>{item.before.tags?.join(' · ')||'无标签'}<br/>{item.before.purpose||'无用途'}</p></div><div><span>保存为</span><p>{item.after.displayName}<br/>{item.after.tags?.join(' · ')||'无标签'}<br/>{item.after.purpose||'无用途'}</p></div></article>)}</div>{error&&<p className="asset-management-error" role="alert">{error}</p>}<footer><button type="button" disabled={busy} onClick={()=>{setPreview(null);setUndo(null)}}>返回修改</button><button type="button" className="primary-button" disabled={busy||!!pending||!!preview?.noChange||!!undo&&!undo.canUndo} onClick={()=>void apply()}>{busy?'正在保存…':undo?'确认撤销':'确认整理'}</button></footer></DialogContent></Dialog>
  <Dialog open={!!detail} onOpenChange={open=>{if(!open)setDetail(null)}}><DialogContent className="asset-preview-dialog">{detail&&<OriginalAssetDetail file={detail} onOpenProject={onOpenProject}/>}</DialogContent></Dialog>
  {reuse&&<AssetReuseDialog file={reuse} open onOpenChange={open=>{if(!open)setReuse(null)}} onReused={()=>setNotice('复用已保存到目标项目，候选尚未采用。')}/>}
  <Dialog open={!!trash} onOpenChange={open=>{if(!open&&!busy)setTrash(null)}}><DialogContent className="asset-management-confirm" onPointerDownOutside={event=>event.preventDefault()} onEscapeKeyDown={event=>event.preventDefault()}><DialogHeader><DialogTitle>移入回收站？</DialogTitle><DialogDescription>「{trash?.metadata?.displayName||trash?.name}」将从管理列表收起。原件与存储配额保留，可以还原。正在使用或无法核实引用的原件会拒绝移入。</DialogDescription></DialogHeader>{error&&<p className="asset-management-error" role="alert">{error}</p>}<footer><button type="button" disabled={busy} onClick={()=>setTrash(null)}>保留原件</button><button type="button" className="primary-button" disabled={busy} onClick={()=>void moveToTrash()}>{busy?'正在核对…':trash&&pendingAssetTrash(identity,trash.id)?'查询原回执':'确认移入'}</button></footer></DialogContent></Dialog>
 </section>;
}
