import { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowLeft, ArchiveRestore, FolderInput, RefreshCw, Trash2 } from 'lucide-react';
import { useSession } from './auth-gate';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from './ui/dialog';
import { OriginalAssetDetail } from './asset-library';
import AssetTrashPanel from './asset-trash';
import { AssetReuseDialog } from './asset-reuse';
import { api, OrafoApiError } from '@/lib/orafo/http';
import { getSnapshot, listProjectRows } from '@/lib/orafo/projects';
import { changeAssetTrash, listAssetTrash, pendingAssetTrash, recoverAssetTrash } from '@/lib/orafo/asset-trash';
import { initialOrganizationRules, loadOrganizationPending, organizationPendingKey, organizationRequest, parseOrganizationTags, prepareOrganization, readOrganization, storeOrganizationPending, submitOrganization, type MetadataValues, type OrganizationBatch, type OrganizationPreview, type OrganizationRequest, type OrganizationRules, type OrganizationUndoPreview } from '@/lib/orafo/asset-management';
import type { ProjectRow, Snapshot } from '@/lib/orafo/types';
import type { StorageFile } from '@/lib/orafo/storage-space';
import {listPage, searchWords, selectPage} from '@/lib/orafo/workspace-list';
import {WorkspacePager, WorkspaceLoading} from './workspace-list-controls';
import {useOriginalReadRecovery} from '@/lib/orafo/use-original-read-recovery';
import './asset-management.css';

type Metadata = MetadataValues & {assetId:string;revision:number};
type FileRow = StorageFile & {metadata?:Metadata};
const message = (reason:unknown) => reason instanceof Error ? reason.message : '读取失败，请重试';
const endpoint = (id:string) => `/projects/${encodeURIComponent(id)}`;

export default function AssetManagement({onBack,onOpenProject}:{onBack:()=>void;onOpenProject:(id:string)=>void}) {
 const {session}=useSession();
 const identity={workspaceId:session.workspace.id,userId:session.user.id};
 const writable=session.role==='owner'||session.role==='editor';
 const [mode,setMode]=useState<'organize'|'trash'>('organize');
 const [projects,setProjects]=useState<ProjectRow[]>([]),[projectId,setProjectId]=useState('');
 const [snapshot,setSnapshot]=useState<Snapshot|null>(null),[files,setFiles]=useState<FileRow[]>([]);
 const [selected,setSelected]=useState<string[]>([]),[rules,setRules]=useState<OrganizationRules>(()=>structuredClone(initialOrganizationRules)),[tags,setTags]=useState('');
 const [preview,setPreview]=useState<OrganizationPreview|null>(null),[undo,setUndo]=useState<OrganizationUndoPreview|null>(null);
 const [history,setHistory]=useState<OrganizationBatch[]>([]),[historyCursor,setHistoryCursor]=useState('');
 const [pending,setPending]=useState<OrganizationRequest|null>(()=>{try{return loadOrganizationPending(session)}catch{return null}});
 const [recoveryBlocked]=useState(()=>{try{loadOrganizationPending(session);return false}catch{return true}});
 const [canRetry,setCanRetry]=useState(false);
 const [loading,setLoading]=useState(false),[busy,setBusy]=useState(false),[error,setError]=useState(''),[notice,setNotice]=useState(''),[version,setVersion]=useState(0);
 const [detail,setDetail]=useState<FileRow|null>(null),[reuse,setReuse]=useState<FileRow|null>(null),[trash,setTrash]=useState<FileRow|null>(null);
 const [query,setQuery]=useState(''),[order,setOrder]=useState('name'),[page,setPage]=useState(1);
 const matched=useMemo(()=>files.filter(file=>searchWords([file.name,file.metadata?.displayName,file.metadata?.purpose,...file.metadata?.tags??[]].join(' '),query)).sort((a,b)=>order==='newest'?b.createdAt.localeCompare(a.createdAt):(a.metadata?.displayName||a.name).localeCompare(b.metadata?.displayName||b.name,'zh-CN')),[files,query,order]);
 const visible=listPage(matched,page);
 useEffect(()=>setPage(1),[query,order,projectId]);
 const epoch=useRef(0),lock=useRef(false);
 const refresh=()=>{setNotice('');setVersion(value=>value+1)};
 useEffect(()=>{let cancelled=false;listProjectRows('active').then(rows=>{if(!cancelled){setProjects(rows);setProjectId(current=>rows.some(row=>row.id===current)?current:rows[0]?.id??'')}}).catch(reason=>{if(!cancelled)setError(message(reason))});return()=>{cancelled=true}},[identity.workspaceId,identity.userId]);
 useEffect(()=>{
  const turn=++epoch.current;setSelected([]);setPreview(null);setUndo(null);setDetail(null);setReuse(null);setTrash(null);setError('');setFiles([]);setSnapshot(null);setHistory([]);setHistoryCursor('');
  if(!projectId)return;
  setLoading(true);
  async function read(){
   const [snap,metadata,batches]=await Promise.all([getSnapshot(projectId),api.request<{items:Metadata[]}>('GET',`${endpoint(projectId)}/asset-metadata`),api.request<{items:OrganizationBatch[];nextCursor?:string}>('GET',`${endpoint(projectId)}/asset-organization/batches`)]);
   const removed=new Set<string>();let cursor='';let pages=0;
   do{const page=await listAssetTrash(identity,cursor);page.items.forEach(item=>removed.add(item.assetId));cursor=page.nextCursor;if(++pages>200)throw new Error('回收站记录过多，本页未完整读取，请稍后重试')}while(cursor);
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
 function toggle(id:string){setSelected(current=>current.includes(id)?current.filter(value=>value!==id):current.length<2000?[...current,id]:current);setPreview(null);setUndo(null)}
 async function prepare(){if(!snapshot||lock.current||pending)return;lock.current=true;setBusy(true);setError('');try{const value=await prepareOrganization(projectId,snapshot.project.branchId,selected,{...rules,tags:{...rules.tags,values:parseOrganizationTags(tags)}});setPreview(value);setUndo(null)}catch(reason){setError(message(reason))}finally{lock.current=false;setBusy(false)}}
 function forgetLocal(){try{sessionStorage.removeItem(organizationPendingKey(session))}catch{/* A confirmed server receipt remains authoritative if local cleanup is unavailable. */}}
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
 const disabled=busy||loading||!!pending||recoveryBlocked;
 const changes=undo?.items??preview?.items??[];
 return <section className="asset-management" aria-label="资产管理">
  <header className="asset-management-heading"><div><button type="button" onClick={onBack}><ArrowLeft size={15}/>返回资产</button><h1>管理资产</h1><p>整理显示名称、标签与用途，或把原件复用到另一个项目。</p></div><button type="button" disabled={busy||loading} onClick={refresh} aria-label="刷新资产管理"><RefreshCw size={17}/></button></header>
  <nav className="asset-management-tabs" aria-label="资产管理分类"><button type="button" aria-current={mode==='organize'?'page':undefined} onClick={()=>{setNotice('');setMode('organize')}}>资料整理</button><button type="button" aria-current={mode==='trash'?'page':undefined} onClick={()=>{setNotice('');setMode('trash')}}><Trash2 size={15}/>回收站</button></nav>
  {mode==='trash'?<AssetTrashPanel onChanged={refresh}/>:<>
   {recoveryBlocked&&<p className="asset-management-error" role="alert">原批次恢复记录无法核对，已暂停新的整理。请保留浏览器记录，核对原请求后再处理。</p>}
   {pending&&<div className="asset-management-pending" role="status"><span>原批次尚待确认 <code>{pending.commandId}</code></span><button type="button" disabled={busy} onClick={()=>void recover()}>查询原批次</button>{canRetry&&<button type="button" disabled={busy} onClick={()=>void retryOriginal()}>重试原批次</button>}</div>}
   {error&&<p className="asset-management-error" role="alert">{error}</p>}{notice&&<p role="status" className="asset-management-notice">{notice}</p>}
   <div className="asset-management-project"><label htmlFor="asset-management-project">项目</label><select id="asset-management-project" value={projectId} disabled={disabled} onChange={event=>setProjectId(event.target.value)}>{!projects.length&&<option value="">暂无活动项目</option>}{projects.map(project=><option value={project.id} key={project.id}>{project.name}</option>)}</select><span>{selected.length?`已选择 ${selected.length} 份`:`${files.length} 份原件`}</span></div>
   <div className="asset-management-search"><label>搜索原件<input type="search" value={query} onChange={event=>setQuery(event.target.value)} placeholder="名称、标签或用途"/></label><label>排序<select value={order} onChange={event=>setOrder(event.target.value)}><option value="name">名称</option><option value="newest">最近新增</option></select></label>{query&&<button type="button" onClick={()=>setQuery('')}>清除搜索</button>}{!!selected.length&&<button type="button" disabled={disabled} onClick={()=>{setSelected([]);setPreview(null);setUndo(null)}}>清除已选 {selected.length} 项</button>}<p role="status">匹配 {matched.length} 项，每页50项。每批最多选择2,000项，翻页保留已选。</p></div>
   {loading?<WorkspaceLoading label="正在读取项目原件与资料"/>:files.length?<div className="asset-management-files"><div className="asset-management-list-heading"><label><input type="checkbox" aria-label="选择本页原件" disabled={disabled||!writable||!visible.items.length} checked={!!visible.items.length&&visible.items.every(file=>selected.includes(file.id))} onChange={event=>{setSelected(current=>selectPage(current,visible.items.map(file=>file.id),event.target.checked));setPreview(null);setUndo(null)}}/>显示名称 / 原文件名</label><span>操作</span></div>{visible.items.map(file=><div className="asset-management-row" key={file.id}><label><input type="checkbox" aria-label={`选择 ${file.name}`} disabled={disabled||!writable||selected.length>=2000&&!selected.includes(file.id)} title={selected.length>=2000&&!selected.includes(file.id)?'本批已选满2,000项，请先提交本批或减少选择':undefined} checked={selected.includes(file.id)} onChange={()=>toggle(file.id)}/><span><strong>{file.metadata?.displayName||file.name}</strong><small>{file.name}</small>{!!file.metadata?.tags?.length&&<em>{file.metadata.tags.join(' · ')}</em>}{file.metadata?.purpose&&<small>{file.metadata.purpose}</small>}</span></label><div><button type="button" onClick={()=>setDetail(file)}>详情</button>{writable&&<><button type="button" disabled={disabled} onClick={()=>setReuse(file)} aria-label={`复用 ${file.name}`}><FolderInput size={15}/><span>复用</span></button><button type="button" disabled={disabled} onClick={()=>{setTrash(file);setError('')}} aria-label={`移入回收站 ${file.name}`}><Trash2 size={15}/></button></>}</div></div>)}</div>:!error&&<div className="asset-management-empty"><h2>这个项目还没有原件</h2><p>上传原件后，可以在这里整理资料或跨项目复用。</p></div>}
   {!!files.length&&!matched.length&&<p role="status">没有匹配的原件。更换关键词或清除搜索。</p>}
   <WorkspacePager {...visible} onPage={next=>{setPage(next);document.querySelector('.asset-management-files')?.scrollTo({top:0})}} disabled={disabled}/>
   {writable&&!!files.length&&<form className="asset-management-rules" onSubmit={event=>{event.preventDefault();void prepare()}}><h2>批量整理</h2><p>选择原件后先查看差异。整理只修改资料，原文件名、原件内容和采用状态保持不变。</p><fieldset disabled={disabled}><div className="asset-management-rule"><label htmlFor="asset-name-mode">显示名称</label><select id="asset-name-mode" value={rules.name.mode} onChange={event=>changeRules({...rules,name:{...rules.name,mode:event.target.value as OrganizationRules['name']['mode']}})}><option value="keep">保持</option><option value="prefix">添加前缀</option><option value="suffix">添加后缀</option><option value="number">按序编号</option></select>{rules.name.mode!=='keep'&&<input aria-label="名称文字" placeholder={rules.name.mode==='number'?'编号前缀':'要添加的文字'} maxLength={300} value={rules.name.text} onChange={event=>changeRules({...rules,name:{...rules.name,text:event.target.value}})}/>}</div>{rules.name.mode==='number'&&<div className="asset-management-rule"><label htmlFor="asset-number-start">起始序号</label><input id="asset-number-start" type="number" min={0} max={999999999} value={rules.name.start} onChange={event=>changeRules({...rules,name:{...rules.name,start:Number(event.target.value)}})}/><label htmlFor="asset-number-digits">位数</label><input id="asset-number-digits" type="number" min={1} max={9} value={rules.name.digits} onChange={event=>changeRules({...rules,name:{...rules.name,digits:Number(event.target.value)}})}/></div>}<div className="asset-management-rule"><label htmlFor="asset-tag-mode">标签</label><select id="asset-tag-mode" value={rules.tags.mode} onChange={event=>changeRules({...rules,tags:{...rules.tags,mode:event.target.value as OrganizationRules['tags']['mode']}})}><option value="keep">保持</option><option value="add">添加</option><option value="remove">移除指定标签</option><option value="replace">替换全部标签</option></select>{rules.tags.mode!=='keep'&&<input aria-label="标签内容" placeholder="用逗号分隔，替换时留空会清空" value={tags} onChange={event=>{setTags(event.target.value);setPreview(null);setUndo(null)}}/>}</div><div className="asset-management-rule"><label htmlFor="asset-purpose-mode">用途</label><select id="asset-purpose-mode" value={rules.purpose.mode} onChange={event=>changeRules({...rules,purpose:{...rules.purpose,mode:event.target.value as OrganizationRules['purpose']['mode']}})}><option value="keep">保持</option><option value="set">设为</option><option value="clear">清空</option></select>{rules.purpose.mode==='set'&&<input aria-label="用途内容" maxLength={500} placeholder="这批原件的用途" value={rules.purpose.value} onChange={event=>changeRules({...rules,purpose:{...rules.purpose,value:event.target.value}})}/>}</div><button type="submit" className="primary-button" disabled={!selected.length}>{busy?'正在核对…':'预览整理'}</button></fieldset></form>}
   {!!history.length&&<section className="asset-management-history"><h2>整理记录</h2><p>撤销会重新核对资料修订，后来修改过的字段会受保护。</p>{history.map(batch=><div key={batch.commandId}><span>{new Date(batch.createdAt).toLocaleString('zh-CN')} · {batch.assetIds.length} 份原件<small>{batch.commandId}</small></span>{batch.undoneBy?<span>已撤销</span>:writable&&<button type="button" disabled={disabled} onClick={()=>void prepareUndo(batch)}><ArchiveRestore size={15}/>预览撤销</button>}</div>)}{historyCursor&&<button type="button" disabled={disabled} onClick={()=>void moreHistory()}>更多记录</button>}</section>}
  </>}
  <Dialog open={!!preview||!!undo} onOpenChange={open=>{if(!open&&!busy){setPreview(null);setUndo(null)}}}><DialogContent className="asset-management-preview" onPointerDownOutside={event=>event.preventDefault()}><DialogHeader><DialogTitle>{undo?'核对撤销差异':'核对整理差异'}</DialogTitle><DialogDescription>确认后按这份预览和修订保存。资料有新变化时，本次操作会停止。</DialogDescription></DialogHeader><div className="asset-management-differences">{preview?.warnings?.map((warning,index)=><p key={index}>{warning}</p>)}{undo?.conflicts?.map((conflict,index)=><p key={index}>{conflict.field}：{conflict.reason}</p>)}{changes.map(item=><article key={item.assetId}><strong>{item.originalName}</strong><div><span>原资料</span><p>{item.before.displayName}<br/>{item.before.tags?.join(' · ')||'无标签'}<br/>{item.before.purpose||'无用途'}</p></div><div><span>保存为</span><p>{item.after.displayName}<br/>{item.after.tags?.join(' · ')||'无标签'}<br/>{item.after.purpose||'无用途'}</p></div></article>)}</div>{error&&<p className="asset-management-error" role="alert">{error}</p>}<footer><button type="button" disabled={busy} onClick={()=>{setPreview(null);setUndo(null)}}>返回修改</button><button type="button" className="primary-button" disabled={busy||!!pending||!!preview?.noChange||!!undo&&!undo.canUndo} onClick={()=>void apply()}>{busy?'正在保存…':undo?'确认撤销':'确认整理'}</button></footer></DialogContent></Dialog>
  <Dialog open={!!detail} onOpenChange={open=>{if(!open)setDetail(null)}}><DialogContent className="asset-preview-dialog">{detail&&<OriginalAssetDetail file={detail} onOpenProject={onOpenProject}/>}</DialogContent></Dialog>
  {reuse&&<AssetReuseDialog file={reuse} open onOpenChange={open=>{if(!open)setReuse(null)}} onReused={()=>setNotice('复用已保存到目标项目，候选尚未采用。')}/>}
  <Dialog open={!!trash} onOpenChange={open=>{if(!open&&!busy)setTrash(null)}}><DialogContent className="asset-management-confirm" onPointerDownOutside={event=>event.preventDefault()} onEscapeKeyDown={event=>event.preventDefault()}><DialogHeader><DialogTitle>移入回收站？</DialogTitle><DialogDescription>「{trash?.metadata?.displayName||trash?.name}」将从管理列表收起。原件与存储配额保留，可以还原。正在使用或无法核实引用的原件会拒绝移入。</DialogDescription></DialogHeader>{error&&<p className="asset-management-error" role="alert">{error}</p>}<footer><button type="button" disabled={busy} onClick={()=>setTrash(null)}>保留原件</button><button type="button" className="primary-button" disabled={busy} onClick={()=>void moveToTrash()}>{busy?'正在核对…':trash&&pendingAssetTrash(identity,trash.id)?'查询原回执':'确认移入'}</button></footer></DialogContent></Dialog>
 </section>;
}
