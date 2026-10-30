"use client";

import { useEffect, useRef, useState } from 'react';
import { Check, FileArchive, LoaderCircle, Upload } from 'lucide-react';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { FunctionHelp, useHelpPreservedOperation } from './function-help';
import { MAX_PROJECT_ARCHIVE_BYTES,readArchiveImportOperationById,type ArchiveImportOperation } from '@/lib/orafo/project-archive-import';
import { ProjectArchiveImportEntry, type ArchiveImportEntryState } from '@/lib/orafo/project-archive-import-entry';
import { shownError } from '@/lib/orafo/shown-error';
import './project-archive-import.css';
import {getSessionScope} from '@/lib/orafo/session-scope';

type Props = { recoveryOperationId?:string; open: boolean; onOpenChange: (open: boolean) => void; scopeKey: string; onImported: (id: string) => Promise<void> | void };
type ContentProps = {
  state: ArchiveImportEntryState; file: { name: string; size: number } | null; name: string; busy: string; error: string;
  onFile: (file?: File) => void; onName: (name: string) => void; onSubmit: () => void; onRead: () => void; onOpen: () => void; onClose: () => void;
  onInspect?: () => void;
};
const fileSize = (bytes: number) => bytes >= 1024 * 1024 ? `${(bytes / 1024 / 1024).toFixed(1)} MB` : `${Math.ceil(bytes / 1024)} KB`;

export function ProjectArchiveImport(props: Props) {
  // Closing drops file bytes and asynchronous continuations. Only metadata is restored on reopening.
  return !props.open?null:props.recoveryOperationId?<ArchiveImportRecovery key={`${props.scopeKey}:${props.recoveryOperationId}`} {...props} operationId={props.recoveryOperationId}/>:<ArchiveImportScope key={props.scopeKey} {...props} />;
}

/** Storage recovery never constructs the ZIP entry or reads/writes its local journal. */
function ArchiveImportRecovery({open,onOpenChange,scopeKey,onImported,operationId}:Props&{operationId:string}){
 const [operation,setOperation]=useState<ArchiveImportOperation|null>(null),[busy,setBusy]=useState(false),[error,setError]=useState('');
 const lifetime=useRef({active:true,generation:getSessionScope().generation}),lock=useRef(false);
 const current=()=>{const scope=getSessionScope();return lifetime.current.active&&scope.identity===scopeKey&&scope.generation===lifetime.current.generation&&scope.phase==='active'};
 const read=async()=>{if(lock.current||!current())return;lock.current=true;setBusy(true);setError('');try{const found=await readArchiveImportOperationById(operationId);if(current())setOperation(found)}catch(cause){if(current())setError(shownError(cause,'原操作暂时无法核对，请保留原编号；没有再次导入。'))}finally{lock.current=false;if(current())setBusy(false)}};
 useEffect(()=>{lifetime.current.active=true;void read();return()=>{lifetime.current.active=false}},[]);
 const openProject=async()=>{if(lock.current||!current()||operation?.state!=='committed'||!operation.projectId)return;lock.current=true;setBusy(true);setError('');try{await onImported(operation.projectId);if(current())onOpenChange(false)}catch{if(current())setError('原工程暂时无法打开，请稍后再次核对；没有重新导入。')}finally{lock.current=false;if(current())setBusy(false)}};
 const labels:Record<ArchiveImportOperation['state'],string>={reserved:'已保留素材空间',publishing:'原导入处理中',awaiting_reconciliation:'原导入结果待核对',not_published:'尚未发布，预留已释放',committed:'工程已导入'};
 return <Dialog open={open} onOpenChange={next=>{if(!next&&!lock.current)onOpenChange(false)}}><DialogContent className="project-archive-import canvas-surface" showCloseButton={!busy} onEscapeKeyDown={event=>{if(lock.current)event.preventDefault()}} onPointerDownOutside={event=>{if(lock.current)event.preventDefault()}}><DialogHeader><DialogTitle>核对原工程导入</DialogTitle><DialogDescription>只查询所选原操作，保留已有的本机导入记录。</DialogDescription></DialogHeader><div className="project-archive-import-form"><p className="project-archive-import-note" style={{overflowWrap:'anywhere'}}>原操作：{operationId}</p>{operation&&<div className="project-archive-import-pending" role="status"><strong>{labels[operation.state]}</strong><p>{operation.name}</p>{operation.state==='committed'?<p style={{overflowWrap:'anywhere'}}>原工程：{operation.projectId}</p>:<p>当前保留 {fileSize(operation.reservedBytes)} 素材空间。没有重新导入或自动续传。</p>}</div>}{operation?.state!=='committed'&&<p className="project-archive-import-note">继续导入仍需原浏览器保存的核对记录与原 ZIP。此处不重建记录；本机记录缺失时，请保留原操作编号核对。</p>}{error&&<p className="project-archive-import-error" role="alert">{error}</p>}<footer><button type="button" disabled={busy} onClick={()=>onOpenChange(false)}>关闭</button><button type="button" disabled={busy} onClick={()=>void read()}>{busy?'正在查询原操作…':'重新查询原操作'}</button>{operation?.state==='committed'&&<button type="button" className="is-primary" disabled={busy} onClick={()=>void openProject()}>打开原工程</button>}</footer></div></DialogContent></Dialog>
}

function ArchiveImportScope({ open, onOpenChange, scopeKey, onImported }: Props) {
  const entry = useRef<ProjectArchiveImportEntry | null>(null);
  if (!entry.current) entry.current = new ProjectArchiveImportEntry(scopeKey);
  const [state, setState] = useState<ArchiveImportEntryState>(entry.current.state);
  const [file, setFile] = useState<File | null>(null), [name, setName] = useState('');
  const [busy, setBusy] = useState(''), [error, setError] = useState('');
  const alive = useRef(true), epoch = useRef(0), lock = useRef<symbol | null>(null);
  const initialized = useRef(false);
  useHelpPreservedOperation(() => { alive.current = false; epoch.current++; });
  const restore = () => {
    if (lock.current) return;
    setError('');
    try { const next = entry.current!.restore(); setState(next); if (next.pending) setName(next.pending.name); }
    catch (error) { setState(entry.current!.state); setError(shownError(error, '原导入记录暂时无法核对，没有开始新的导入。')); }
  };
  useEffect(() => { alive.current = true; if (!initialized.current) { initialized.current = true; restore(); } if (!lock.current) setBusy(''); }, []);

  const selectFile = (next?: File) => {
    if (lock.current || state.receipt) return;
    setError(''); setFile(null);
    if (!next) return;
    if (!/\.zip$/i.test(next.name) || next.size <= 0 || next.size > MAX_PROJECT_ARCHIVE_BYTES) { setError('请选择大于 0 且不超过 1 GB 的完整工程 ZIP。'); return; }
    if (state.pending && (next.name !== state.pending.fileName || next.size !== state.pending.fileSize)) { setError('请选择原来同名、同大小的 ZIP，继续核对同一次导入。'); return; }
    setFile(next);
    if (!state.pending && !name.trim()) setName([...next.name.replace(/\.zip$/i, '').replace(/-完整工程$/, '')].slice(0, 80).join(''));
  };
  const submit = async () => {
    if (lock.current || !state.ready || state.receipt || !file) return;
    const owner = Symbol('import'), turn = epoch.current; lock.current = owner; setBusy(state.pending ? 'inspect' : 'import'); setError('');
    const current = () => alive.current && epoch.current === turn;
    try { await entry.current!.submit(file, name, current, setState); if (current() && entry.current!.state.receipt) setFile(null); }
    catch (error) { if (current()) setError(shownError(error, '导入结果尚未确认。请重新选择原 ZIP，核对同一次导入；不会自动创建另一份工程。')); }
    finally { if (lock.current === owner) { lock.current = null; if (alive.current) setBusy(''); } }
  };
  const openProject = async () => {
    if (lock.current || !state.receipt) return;
    const owner = Symbol('open'), turn = epoch.current; lock.current = owner; setBusy('open'); setError('');
    try { await onImported(state.receipt.projectId); if (alive.current && epoch.current === turn) onOpenChange(false); }
    catch { if (alive.current && epoch.current === turn) setError('工程已导入，但暂时无法打开。可以再次打开，工程不会重新导入。'); }
    finally { if (lock.current === owner) { lock.current = null; if (alive.current) setBusy(''); } }
  };
  const inspect = async () => {
    if (lock.current || !state.pending) return;
    const owner = Symbol('read'), turn = epoch.current; lock.current = owner; setBusy('read'); setError('');
    const current = () => alive.current && epoch.current === turn;
    try { await entry.current!.inspect(current, setState); if (current() && entry.current!.state.receipt) setFile(null); }
    catch (error) { if (current()) setError(shownError(error, '原导入状态暂时无法读取，请保留原 ID；没有重新提交。')); }
    finally { if (lock.current === owner) { lock.current = null; if (alive.current) setBusy(''); } }
  };
  const close = () => { if (!lock.current) onOpenChange(false); };

  return <Dialog open={open} onOpenChange={next => { if (!next) close(); }}><DialogContent className="project-archive-import canvas-surface" showCloseButton={!busy} onEscapeKeyDown={event => { if (lock.current) event.preventDefault(); }} onPointerDownOutside={event => { if (lock.current) event.preventDefault(); }}>
    <DialogHeader><div style={{display:'flex',alignItems:'center',justifyContent:'space-between',gap:8,paddingRight:32}}><DialogTitle>导入完整工程</DialogTitle><FunctionHelp topic="import-archive" /></div><DialogDescription>把保存的稿件、画布和原素材带回工作室，继续创作。</DialogDescription></DialogHeader>
    <ProjectArchiveImportContent state={state} file={file} name={name} busy={busy} error={error} onFile={selectFile} onName={value => { if (!lock.current && !state.pending) setName(value); }} onSubmit={() => void submit()} onRead={restore} onInspect={() => void inspect()} onOpen={() => void openProject()} onClose={close} />
  </DialogContent></Dialog>;
}

/** The dialog's actual content is also rendered without a portal in its SSR checks. */
export function ProjectArchiveImportContent({ state, file, name, busy, error, onFile, onName, onSubmit, onRead, onInspect, onOpen, onClose }: ContentProps) {
  return <form className="project-archive-import-form" onSubmit={event => { event.preventDefault(); if (!busy && !state.receipt) onSubmit(); }}>
    {state.receipt ? <div className="project-archive-import-result" role="status"><Check size={24} /><div><h3>工程已导入</h3><p>稿件与素材已保存到新工程。打开后可继续编辑。</p><p className="project-archive-import-note">没有启动生成任务或重新采用素材。</p></div></div> : <>
      <p className="project-archive-import-note">请选择「下载完整工程」得到的 ZIP，最大 1 GB。只读分享包不能作为可编辑工程回开；JSON 项目请使用原来的导入入口。</p>
      {state.pending && <div className="project-archive-import-pending" role="status"><strong>原导入结果待核对</strong><p>先查询原操作；已导入的工程可以直接打开。若尚未完成，重新选择原 ZIP 后可明确继续同一次导入。</p><span>{state.pending.fileName} · {fileSize(state.pending.fileSize)}</span><p style={{overflowWrap:'anywhere'}}>原操作：{state.pending.operationId}</p>{onInspect && <button type="button" disabled={!!busy} onClick={onInspect}>{busy === 'read' ? '正在查询…' : '查询原操作'}</button>}{state.operation && <p>{state.operation.state === 'not_published' ? '已确认尚未进入素材发布，本次预留已释放。' : `原导入尚未完成，保留 ${fileSize(state.operation.reservedBytes)} 素材预留；不会自动删除原件或重建工程。`}</p>}</div>}
      <fieldset disabled={!!busy || !state.ready}>
        <label className="project-archive-import-file"><Upload size={17} /><span>{state.pending ? '重新选择原 ZIP' : '选择 ZIP 文件'}</span><input type="file" accept="application/zip,application/x-zip-compressed,.zip" aria-label={state.pending ? '重新选择原 ZIP' : '选择完整工程 ZIP'} onChange={event => { onFile(event.target.files?.[0]); event.target.value = ''; }} /></label>
        {file && <div className="project-archive-import-selected"><FileArchive size={20} /><div><strong>{file.name}</strong><small>{fileSize(file.size)}</small></div></div>}
        <label className="project-archive-import-name">工程名称<input type="text" value={state.pending?.name ?? name} maxLength={80} readOnly={!!state.pending} onChange={event => onName(event.target.value)} placeholder="给这份工程取个名字" /></label>
      </fieldset>
      <p className="project-archive-import-note">确认后只导入工程，不自动生成、不派创作任务。</p>
    </>}
    {error && <p className="project-archive-import-error" role="alert">{error}</p>}
    {state.cleanupWarning && <p className="project-archive-import-note">工程已导入。本机核对记录暂未清理，重新打开此入口时仍请核对原导入。</p>}
    <footer><button type="button" disabled={!!busy} onClick={onClose}>{state.receipt ? '完成' : '关闭'}</button>{state.receipt ? <button type="button" className="is-primary" disabled={!!busy} onClick={onOpen}>{(busy === 'open') && <LoaderCircle size={16} className="is-spinning" />}打开工程</button> : !state.ready ? <button type="button" disabled={!!busy} onClick={onRead}>重新读取原记录</button> : <button type="submit" className="is-primary" disabled={!!busy || !file || !name.trim() || [...name.trim()].length > 80}>{(busy === 'import' || busy === 'inspect') && <LoaderCircle size={16} className="is-spinning" />}{busy === 'inspect' ? '正在核对' : busy === 'import' ? '正在导入' : state.pending ? '核对原导入' : '确认导入'}</button>}</footer>
  </form>;
}
