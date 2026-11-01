"use client";

import { useEffect, useRef, useState } from "react";
import { ArrowUpRight, AudioLines, Check, ChevronDown, FileText, HardDrive, Image as ImageIcon, LoaderCircle, Pause, RefreshCw, Search, Upload, Video, X } from "lucide-react";
import { getBilling, type BillingAccount } from "@/lib/orafo/billing";
import { listProjectRows } from "@/lib/orafo/projects";
import { projectListPhaseFromError, projectListState, type ProjectListPhase } from "@/lib/orafo/project-list-state";
import { libraryError, listLibraryUploads, uploadLibraryFile, type LibraryUpload, type LibraryUploadListing, type LibraryUploadProgress } from "@/lib/orafo/media-library";
import { cancelOriginalStorageUpload, listStorageFiles, readOriginalStorageUpload, storageBytes, storageCapacity, storageExactBytes, storageUploadExpired, validateStorageUploads, type StorageFile, type StorageFiles, type StorageFileFilter } from "@/lib/orafo/storage-space";
import { presentMeterWidthStyle } from "@/lib/orafo/missing-not-zero";
import { readArchiveImportOperationById, type ArchiveImportOperation } from "@/lib/orafo/project-archive-import";
import type { ProjectRow, Session } from "@/lib/orafo/types";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "./ui/dialog";
import { OriginalAssetDetail } from "./asset-library";
import "./account-card-theme.css";
import {WorkspaceLoading} from "./workspace-list-controls";
import "./storage-space.css";
import {readStorageView,saveStorageView,storageScrollParent,type StorageView} from "@/lib/orafo/storage-view";

const statusNames: Record<string, string> = { uploading: "等待继续上传", checking: "服务端检查中", completed: "已完成", failed: "失败", cancelled: "已取消", expired: "已过期" };
const emptyFilter: StorageFileFilter = { media: "all", query: "", order: "size" };

function FileIcon({ mime }: { mime: string }) {
  const Icon = mime.startsWith("image/") ? ImageIcon : mime.startsWith("video/") ? Video : mime.startsWith("audio/") ? AudioLines : FileText;
  return <Icon size={20} strokeWidth={1.5} aria-hidden="true" />;
}
function dateTime(value?: string | null) {
  if (!value || !Number.isFinite(Date.parse(value))) return "时间未记录";
  return new Date(value).toLocaleString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" });
}

export default function StorageSpace({ session, onAssets, onOpenProject, onMembership }: {
  session: Session; onAssets: () => void; onOpenProject: (id: string) => void; onMembership?: () => void;
}) {
  const identity = `${session.workspace.id}:${session.user.id}`;
  const initialView=useRef(readStorageView(identity)).current;
  const restoreView=useRef<StorageView|null>(initialView),root=useRef<HTMLElement>(null);
  const [billing, setBilling] = useState<BillingAccount | null>(null);
  const [billingError, setBillingError] = useState(false);
  const [billingAt, setBillingAt] = useState<string | null>(null);
  const [version, setVersion] = useState(0);
  const [tab, setTab] = useState<"files" | "uploads">(initialView.tab);
  const [filter, setFilter] = useState<StorageFileFilter>(initialView.filter);
  const [search, setSearch] = useState(initialView.search);
  const [files, setFiles] = useState<StorageFiles | null>(null);
  const [fileRows, setFileRows] = useState<StorageFile[]>([]);
  const [selectedFile, setSelectedFile] = useState<StorageFile | null>(null);
  const [filesBusy, setFilesBusy] = useState(true);
  const [filesError, setFilesError] = useState("");
  const filesGeneration = useRef(0);
  const filesRequestKey = useRef("");
  const [projects, setProjects] = useState<ProjectRow[]>([]);
  const [listPhase, setListPhase] = useState<ProjectListPhase>("loading");
  const [projectId, setProjectId] = useState(initialView.projectId);
  const [uploads, setUploads] = useState<LibraryUploadListing | null>(null);
  const [uploadsBusy, setUploadsBusy] = useState(false);
  const uploadsRequestKey = useRef("");
  const [uploadError, setUploadError] = useState("");
  const [uploadActionError, setUploadActionError] = useState("");
  const [uploadNotice, setUploadNotice] = useState("");
  const [activeUpload, setActiveUpload] = useState<LibraryUpload | null>(null);
  const [cancelTarget, setCancelTarget] = useState<LibraryUpload | null>(null);
  const [operation, setOperation] = useState<"resume" | "cancel" | null>(null);
  const [progress, setProgress] = useState<LibraryUploadProgress | null>(null);
  const [importChecks, setImportChecks] = useState<Record<string, { busy: boolean; error: string; operation: ArchiveImportOperation | null }>>({});
  const fileInput = useRef<HTMLInputElement>(null);
  const controller = useRef<AbortController | null>(null);
  const operationLock = useRef(false);
  const lifecycle = useRef(0);
  const writable = session.role === "owner" || session.role === "editor";

  useEffect(() => {
    lifecycle.current++;
    setBilling(null); setBillingAt(null); setBillingError(false); setFiles(null); setFileRows([]); setSelectedFile(null);
    setProjects([]); setListPhase("loading"); setProjectId(""); setUploads(null); setActiveUpload(null); setCancelTarget(null);
    setUploadError(""); setUploadActionError(""); setUploadNotice(""); setOperation(null); setProgress(null);
    const remembered=readStorageView(identity);restoreView.current=remembered;setSearch(remembered.search);setFilter(remembered.filter);setTab(remembered.tab);setProjectId(remembered.projectId);operationLock.current = false;
    return () => { lifecycle.current++; controller.current?.abort(); operationLock.current = false; };
  }, [identity]);

  useEffect(() => {
    let current = true;
    setBillingError(false);
    void getBilling().then(value => { if (current) { setBilling(value); setBillingAt(new Date().toISOString()); } }).catch(() => { if (current) setBillingError(true); });
    return () => { current = false; };
  }, [identity, version]);

  useEffect(() => {
    const generation = ++filesGeneration.current;
    const requestKey = JSON.stringify([identity, filter]);
    setFilesBusy(true); setFilesError("");
    if (filesRequestKey.current !== requestKey) { setFileRows([]); setFiles(null); }
    filesRequestKey.current = requestKey;
    void (async()=>{
      let value=await listStorageFiles(filter);if(value.scope.workspaceId!==session.workspace.id)throw new Error("返回的工作室范围无法核对");const rows=[...value.items];let pageCount=1;
      const remembered=restoreView.current;
      if(remembered&&JSON.stringify(remembered.filter)===JSON.stringify(filter)){
        while(value.nextCursor&&pageCount<remembered.pages){if(generation!==filesGeneration.current)return null;value=await listStorageFiles(filter,value.nextCursor);if(value.scope.workspaceId!==session.workspace.id)throw new Error("返回的工作室范围无法核对");rows.push(...value.items.filter(item=>!rows.some(old=>old.id===item.id)));pageCount++}
      }
      return {...value,items:rows};
    })().then(value => {
      if(!value)return;
      if (value.scope.workspaceId !== session.workspace.id) throw new Error("返回的工作室范围无法核对，请刷新后重试。");
      if (generation === filesGeneration.current) { setFiles(value); setFileRows(value.items); }
    }).catch(error => { if (generation === filesGeneration.current) setFilesError(libraryError(error)); })
      .finally(() => { if (generation === filesGeneration.current) setFilesBusy(false); });
    return () => { filesGeneration.current++; };
  }, [identity, filter, version]);

  useEffect(() => {
    let current = true;
    setListPhase("loading");
    void listProjectRows("active").then(value => {
      if (current) { setProjects(value); setListPhase("ready"); setProjectId(previous => value.some(item => item.id === previous) ? previous : value[0]?.id ?? ""); }
    }).catch(cause => { if (current) { setProjects([]); setListPhase(projectListPhaseFromError(cause)); } });
    return () => { current = false; };
  }, [identity, version]);

  const selectedProject = projects.find(project => project.id === projectId);
  const listEmpty = projectListState({ phase: listPhase, count: projects.length, query: "" });
  useEffect(() => {
    let current = true;
    setUploadError("");
    const requestKey = JSON.stringify([identity, selectedProject?.id, selectedProject?.branchId]);
    if (uploadsRequestKey.current !== requestKey) setUploads(null);
    uploadsRequestKey.current = requestKey;
    if (tab !== "uploads" || !selectedProject) { setUploadsBusy(false); return; }
    setUploadsBusy(true);
    void listLibraryUploads(selectedProject.id, selectedProject.branchId).then(value => { if (current) setUploads(validateStorageUploads(value, selectedProject.id, selectedProject.branchId)); })
      .catch(error => { if (current) setUploadError(libraryError(error)); }).finally(() => { if (current) setUploadsBusy(false); });
    return () => { current = false; };
  }, [identity, tab, selectedProject?.id, selectedProject?.branchId, version]);

  const summary = files?.summary;
  const capacity = storageCapacity(summary ? { storageUsedBytes: summary.usedBytes, storageReservedBytes: summary.reservedBytes, storageBytesEffective: summary.limitBytes, storageBytes: billing?.capacity?.storageBytes } : billing?.capacity);
  const updatedAt = summary?.asOf ?? billingAt;
  const percent = capacity.percent;
  const refresh = () => setVersion(value => value + 1);
  const rememberUpload = (item: LibraryUpload) => setUploads(previous => previous ? { ...previous, items: previous.items.map(old => old.id === item.id ? item : old) } : previous);

  // W05：从待核对列表直接 GET 原导入操作；不编造文件信息，因此不自动续传，
  // 续传仍须在工程菜单重选原 ZIP 沿原意图。
  async function checkImport(operationId: string, name: string) {
    setImportChecks(previous => ({ ...previous, [operationId]: { busy: true, error: "", operation: previous[operationId]?.operation ?? null } }));
    try {
      const operation = await readArchiveImportOperationById(operationId, name);
      setImportChecks(previous => ({ ...previous, [operationId]: { busy: false, error: "", operation } }));
    } catch (error) {
      setImportChecks(previous => ({ ...previous, [operationId]: { busy: false, error: libraryError(error), operation: previous[operationId]?.operation ?? null } }));
    }
  }

  async function moreFiles() {
    if (!files?.nextCursor || filesBusy) return;
    const generation = filesGeneration.current;
    setFilesBusy(true); setFilesError("");
    try {
      const value = await listStorageFiles(filter, files.nextCursor);
      if (value.scope.workspaceId !== session.workspace.id) throw new Error("返回的工作室范围无法核对，请刷新后重试。");
      if (generation !== filesGeneration.current) return;
      setFiles(value); setFileRows(previous => [...previous, ...value.items.filter(item => !previous.some(old => old.id === item.id))]);
    } catch (error) { if (generation === filesGeneration.current) setFilesError(libraryError(error)); }
    finally { if (generation === filesGeneration.current) setFilesBusy(false); }
  }

  useEffect(()=>{
    const remembered=restoreView.current;if(filesBusy||!files||!remembered)return;
    restoreView.current=null;
    const frame=requestAnimationFrame(()=>storageScrollParent(root.current)?.scrollTo({top:remembered.scrollTop,behavior:'instant'}));return()=>cancelAnimationFrame(frame);
  },[filesBusy,files]);
  function openProject(id:string){
    saveStorageView(identity,{tab,filter,search,projectId,pages:Math.max(1,Math.ceil(fileRows.length/50)),scrollTop:storageScrollParent(root.current)?.scrollTop||0});
    onOpenProject(id);
  }

  async function resume(file: File) {
    if (!activeUpload || !selectedProject || operationLock.current || !writable || activeUpload.projectId !== selectedProject.id || activeUpload.branchId !== selectedProject.branchId) return;
    operationLock.current = true;
    const item = activeUpload, epoch = lifecycle.current;
    const abort = new AbortController(); controller.current = abort;
    setOperation("resume"); setUploadActionError(""); setUploadNotice("");
    try {
      const latest = await readOriginalStorageUpload(item);
      if (abort.signal.aborted || epoch !== lifecycle.current) return;
      rememberUpload(latest);
      if (latest.state === "completed") {
        if (!latest.result?.asset?.id || !latest.result?.take?.id) throw new Error("原上传已完成，但原件记录尚无法核对，请刷新。");
        setUploadNotice("原上传已完成，已找回同一原件，没有再次上传。"); refresh(); return;
      }
      if (storageUploadExpired(latest) || latest.state !== "uploading") throw new Error(latest.state === "checking" ? "原上传仍在服务端检查，请刷新查看原记录；不会重复提交。" : "原上传已结束或过期，不能继续这次上传。");
      const completed = await uploadLibraryFile({ file, projectId: item.projectId, branchId: item.branchId, session, resume: latest, signal: abort.signal,
        onProgress: value => { if (epoch === lifecycle.current) { setProgress(value); if (value.session) rememberUpload(value.session); } } });
      if (epoch === lifecycle.current) { rememberUpload(completed); setUploadNotice("原件已保存到项目，尚未自动采用。"); refresh(); }
    } catch (error) {
      if (epoch === lifecycle.current) {
        if (abort.signal.aborted) setUploadNotice("上传已暂停，已确认的分片仍保留。重选原文件可继续。");
        else {
          const recovered = await readOriginalStorageUpload(item).catch(() => null);
          if (epoch !== lifecycle.current) return;
          if (recovered) rememberUpload(recovered);
          if (recovered?.state === "completed" && recovered.result?.asset?.id && recovered.result?.take?.id) setUploadNotice("响应中断后已找回原上传的完成记录，没有再次上传。");
          else setUploadActionError(`${libraryError(error)}${recovered ? ` 原上传状态：${statusNames[recovered.state] || recovered.state}。` : " 原上传结果暂无法确认，请刷新同一记录。"}`);
        }
        refresh();
      }
    } finally {
      if (epoch === lifecycle.current) { setOperation(null); setProgress(null); setActiveUpload(null); operationLock.current = false; }
      if (controller.current === abort) controller.current = null;
    }
  }

  async function cancel() {
    const item = cancelTarget;
    if (!item || operationLock.current || !writable || !selectedProject || item.projectId !== selectedProject.id || item.branchId !== selectedProject.branchId) return;
    operationLock.current = true;
    const epoch = lifecycle.current;
    setOperation("cancel"); setUploadActionError(""); setUploadNotice("");
    try {
      const latest = await cancelOriginalStorageUpload(item);
      if (epoch !== lifecycle.current) return;
      rememberUpload(latest);
      setUploadNotice(latest.state === "cancelled" ? "原上传已取消，正在重新读取工作室配额。" : latest.state === "completed" ? "原件已完成登记，取消操作没有删除它。" : `原上传当前为${storageUploadExpired(latest) && ["uploading", "checking"].includes(latest.state) ? "已过期" : statusNames[latest.state] || latest.state}，已按原记录回读。`);
      setCancelTarget(null); refresh();
    } catch (error) { if (epoch === lifecycle.current) setUploadActionError(`${libraryError(error)} 请刷新查看原上传状态；不会自动新建上传。`); }
    finally { if (epoch === lifecycle.current) { setOperation(null); operationLock.current = false; } }
  }

  return <section ref={root} className="storage-space account-card-surface" aria-label="工作室存储空间">
    <header className="storage-heading"><div><h1>存储空间</h1><p>{session.workspace.name}</p></div><div><button type="button" className="storage-text-button" onClick={onAssets}>查看资产<ArrowUpRight size={15} /></button><button type="button" className="storage-icon-button" aria-label="刷新存储空间" onClick={refresh} disabled={filesBusy || !!operation}><RefreshCw size={17} className={filesBusy ? "storage-spin" : ""} /></button></div></header>
    <section className="storage-capacity account-surface-card" aria-label="工作室配额">
      <div className="storage-capacity-top"><span><HardDrive size={17} />工作室存储</span><span>{capacity.limit !== null ? `生效上限 ${storageBytes(capacity.limit)}` : "正在读取配额"}</span></div>
      <div className={`storage-meter${capacity.over ? " is-over" : ""}`} role="img" aria-label={capacity.known ? `已占用${storageBytes(capacity.used)}，上传预留${storageBytes(capacity.reserved)}，可用${storageBytes(capacity.available)}` : "空间配额暂未读取完整"}><span className="storage-meter-used" style={presentMeterWidthStyle(capacity.usedPercent ?? (capacity.total != null && capacity.limit === 0 ? 100 : null))} /><span className="storage-meter-reserved" style={presentMeterWidthStyle(capacity.reservedPercent)} /></div>
      <dl className="storage-numbers"><div><dt><i className="storage-dot-used" />已占用</dt><dd title={storageExactBytes(capacity.used)}>{storageBytes(capacity.used)}</dd></div><div><dt><i className="storage-dot-reserved" />上传预留</dt><dd title={storageExactBytes(capacity.reserved)}>{storageBytes(capacity.reserved)}</dd></div><div><dt><i className="storage-dot-free" />可用</dt><dd title={storageExactBytes(capacity.available)}>{storageBytes(capacity.available)}</dd></div></dl>
      {capacity.over ? <p className="storage-warning" role="status">当前超出 {storageBytes(capacity.over)}。已保存作品仍可查看；新的上传以服务端配额检查为准。{onMembership && <button onClick={onMembership}>查看会员权益</button>}</p> : percent !== null && percent >= 80 ? <p className="storage-warning" role="status">已占用与上传预留合计达到 {Math.floor(percent)}%，上传前请留意可用空间。</p> : null}
      {billingError && !summary && <p className="storage-warning" role="alert">配额暂时无法读取。<button type="button" onClick={refresh}>重试</button></p>}
      <div className="storage-capacity-bottom"><span>{updatedAt ? `更新于 ${dateTime(updatedAt)}` : "配额未读取"}</span><details><summary>统计口径<ChevronDown size={12} /></summary><p>已占用按工作室已登记原件的字节统计；预留包含未过期上传的完整文件大小，以及工程导入结果未明时保留的素材空间；与已传输字节不同。这里显示产品配额，不代表本机磁盘实际占用。{capacity.nominal !== null && capacity.nominal !== capacity.limit ? `会员标称空间 ${storageBytes(capacity.nominal)}，当前按生效上限执行。` : ""}</p></details></div>
    </section>

    {!!summary?.archiveReservedBytes && <p className="storage-warning" role="status">完整工程导入有 {storageBytes(summary.archiveReservedBytes)} 未结预留，已计入上方预留空间。发布结果不明时不会自动释放或删除素材。</p>}
    {!!files?.archiveImports?.length && <details className="storage-warning"><summary>本人的待核对工程导入（最近 50 条）</summary><p>直接核对原操作只做只读查询，不会自动续传或新建导入。需要继续时在工程菜单打开「导入完整工程」，重选原来的同名同大小 ZIP，保持原操作 ID；其他成员的操作身份不会列在这里。</p>{files.archiveImports.map(item => { const check = importChecks[item.operationId]; return <div key={item.operationId} className="storage-import-row"><p style={{ overflowWrap: 'anywhere' }}>{item.name} · {item.state === 'not_published' ? '尚未发布，预留已释放' : `待核对，预留 ${storageBytes(item.reservedBytes)}`}<br />原操作：{item.operationId}</p>{check?.operation?.state === 'committed' && check.operation.projectId ? <p role="status">原导入已完成，可回到原项目。<button type="button" onClick={() => onOpenProject(check.operation!.projectId!)}>打开原项目</button></p> : check?.operation ? <p role="status">原操作状态：{{ reserved: '已预留', publishing: '发布中', awaiting_reconciliation: '仍待核对', not_published: '尚未发布，预留已释放', committed: '已完成导入' }[check.operation.state]}，预留 {storageBytes(check.operation.reservedBytes)}。继续导入请在工程菜单重选原 ZIP。</p> : check?.error ? <p role="alert">{check.error}</p> : null}<button type="button" className="storage-text-button" disabled={check?.busy} onClick={() => void checkImport(item.operationId, item.name)}>{check?.busy ? '正在核对' : '核对原操作'}</button></div>; })}</details>}
    <div className="storage-tabs" role="group" aria-label="空间明细"><button type="button" aria-pressed={tab === "files"} onClick={() => setTab("files")}>文件占用</button><button type="button" aria-pressed={tab === "uploads"} onClick={() => setTab("uploads")}>我的上传</button></div>
    {tab === "files" ? <div className="storage-files account-surface-card">
      <form className="storage-file-toolbar" onSubmit={event => { event.preventDefault(); setFilter(value => ({ ...value, query: search.trim() })); }}><label className="storage-search"><Search size={16} /><span className="sr-only">搜索存储文件</span><input aria-label="搜索存储文件" value={search} onChange={event => setSearch(event.target.value)} placeholder="搜索文件名称" />{search && <button type="button" aria-label="清除文件搜索" onClick={() => { setSearch(""); setFilter(value => ({ ...value, query: "" })); }}><X size={14} /></button>}</label><button type="submit" className="storage-search-submit">搜索</button><label><span className="sr-only">文件媒体类型</span><select value={filter.media} onChange={event => setFilter(value => ({ ...value, media: event.target.value }))}>{[["all", "全部类型"], ["image", "图片"], ["video", "视频"], ["audio", "音频"], ["text", "文字"], ["other", "其他"]].map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label><label><span className="sr-only">文件占用排序</span><select value={filter.order} onChange={event => setFilter(value => ({ ...value, order: event.target.value as StorageFileFilter["order"] }))}><option value="size">文件从大到小</option><option value="newest">最近新增</option><option value="name">名称排序</option></select></label></form>
      {files && <p className="storage-scope">当前工作室，含归档项目。{filter.query || filter.media !== "all" ? `筛选结果 ${files.filtered.count} 份原件，占用 ${storageBytes(files.filtered.bytes)}` : `共 ${files.summary.fileCount} 份已登记原件`}。同一原件的多处引用不重复列出。</p>}
      {filesError && <div className="storage-error" role="alert"><span>文件明细读取失败：{filesError}{fileRows.length > 0 && "下方保留上次读取的原件和统计，请留意更新时间。"}</span><button type="button" onClick={refresh}>重新读取</button></div>}
      {filesBusy && !fileRows.length ? <WorkspaceLoading label="正在读取已登记原件"/> : fileRows.length ? <><div className="storage-file-list"><div className="storage-file-columns" aria-hidden="true"><span>文件 / 所属项目</span><span>登记大小</span><span>新增时间</span><span /></div>{fileRows.map(item => <div className="storage-file-row" key={item.id}><button type="button" className="storage-file-name storage-file-preview" onClick={() => setSelectedFile(item)} aria-label={`预览原件：${item.name || "未命名原件"}`}><FileIcon mime={item.mimeType} /><span><strong title={item.name}>{item.name || "未命名原件"}</strong><span>{item.projectName || "所属项目未记录"}{item.projectStatus === "archived" ? " · 已归档" : ""}</span></span></button><span title={storageExactBytes(item.size)}>{storageBytes(item.size)}</span><time dateTime={item.createdAt}>{dateTime(item.createdAt)}</time>{item.projectId ? <button type="button" className="storage-file-open" onClick={() => openProject(item.projectId)} aria-label={`回到项目：${item.projectName}`}><ArrowUpRight size={16} /></button> : <span />}</div>)}</div>{files?.nextCursor && <button type="button" className="storage-more" disabled={filesBusy} onClick={() => void moreFiles()}>{filesBusy ? "正在读取…" : "加载更多原件"}</button>}<p className="storage-scope">已显示 {fileRows.length} 份原件。未采用不等于可删除，清理前仍需核对运行与历史引用。</p></> : !filesError && <div className="storage-empty"><HardDrive size={32} strokeWidth={1.2} /><h2>{filter.query || filter.media !== "all" ? "没有符合条件的文件" : "还没有已登记原件"}</h2><p>{filter.query || filter.media !== "all" ? "试试其他名称或类型。" : "前往资产页，为项目上传第一份材料。"}</p><button type="button" onClick={() => { if (filter.query || filter.media !== "all") { setSearch(""); setFilter(emptyFilter); } else onAssets(); }}>{filter.query || filter.media !== "all" ? "清除筛选" : "查看资产"}</button></div>}
    </div> : <div className="storage-uploads account-surface-card"><div className="storage-upload-heading"><div><h2>按项目查看原上传</h2><p>这里只显示本人在所选活动项目分支最近的上传，最多 200 条；不代表工作室全部预留。</p></div><label><span className="sr-only">上传所属项目</span><select value={projectId} disabled={!!operation || listPhase !== "ready" || !projects.length} onChange={event => { setProjectId(event.target.value); setUploadNotice(""); setUploadActionError(""); setActiveUpload(null); }}><option value="" disabled>{listPhase === "loading" ? "正在读取项目…" : listPhase === "unauthorized" ? "登录已失效" : listPhase === "forbidden" ? "没有权限" : listPhase === "error" ? "项目读不出来" : "选择项目"}</option>{projects.map(project => <option key={project.id} value={project.id}>{project.name}</option>)}</select></label></div>
      {listPhase === "loading" && listEmpty && <p className="storage-upload-notice" role="status">{listEmpty.title}</p>}
      {listPhase === "unauthorized" && listEmpty && <div className="storage-error" role="alert">{listEmpty.title}</div>}
      {listPhase === "forbidden" && listEmpty && <div className="storage-error" role="alert">{listEmpty.title}。这不是空列表，也不是读取失败。</div>}
      {listPhase === "error" && listEmpty && <div className="storage-error" role="alert"><span>{listEmpty.title}</span><button type="button" onClick={refresh}>{listEmpty.action ?? "再试一次"}</button></div>}
      {uploadError && <div className="storage-error" role="alert"><span>{uploadError}{uploads?.items.length ? " 下方保留上次读取的原上传记录，操作前仍会核对服务端状态。" : ""}</span><button type="button" disabled={!!operation} onClick={refresh}>刷新原记录</button></div>}
      {uploadActionError && <div className="storage-error" role="alert"><span>{uploadActionError}</span><button type="button" disabled={!!operation} onClick={() => { setUploadActionError(""); refresh(); }}>刷新原记录</button></div>}
      {uploadNotice && <p className="storage-upload-notice" role="status"><Check size={15} />{uploadNotice}</p>}
      {uploadsBusy ? <WorkspaceLoading label="正在读取原上传"/> : uploads?.items.length ? <div className="storage-upload-list">{uploads.items.map(item => <div className="storage-upload-row" key={item.id}><div className="storage-file-name"><Upload size={19} /><div><strong>{item.name}</strong><span>{storageUploadExpired(item) && ["uploading", "checking"].includes(item.state) ? "已过期" : statusNames[item.state] || item.state} · 文件 {storageBytes(item.size)}{item.state === "uploading" ? ` · 已传输 ${storageBytes(item.receivedBytes)}` : ""}</span></div></div><div className="storage-upload-actions">{operation === "resume" && activeUpload?.id === item.id ? <button type="button" onClick={() => controller.current?.abort()}><Pause size={14} />暂停</button> : writable && item.state === "uploading" && !storageUploadExpired(item) ? <button type="button" disabled={!!operation} onClick={() => { setActiveUpload(item); if (fileInput.current) { fileInput.current.value = ""; fileInput.current.click(); } }}>重选原文件继续</button> : null}{writable && ["uploading", "checking"].includes(item.state) && !storageUploadExpired(item) && <button type="button" disabled={!!operation} onClick={() => setCancelTarget(item)}>取消上传</button>}</div>{activeUpload?.id === item.id && progress && <p className="storage-upload-progress" role="status">{progress.phase === "hashing" ? "核对原文件" : progress.phase === "checking" ? "服务端检查" : "上传中"} {progress.total > 0 ? `${Math.floor(progress.bytes / progress.total * 100)}%` : ""}</p>}</div>)}</div> : !uploadError && listPhase === "ready" && <div className="storage-empty"><Upload size={30} strokeWidth={1.2} /><h2>{projects.length ? "这个项目还没有本人上传记录" : (listEmpty?.title ?? "先从一个项目开始")}</h2><p>其他成员的上传和不在当前范围的记录不会在这里显示。</p><button type="button" onClick={onAssets}>前往资产</button></div>}
      <input className="sr-only" type="file" ref={fileInput} aria-label="选择待恢复上传的原文件" onChange={event => { const file = event.target.files?.[0]; if (file) void resume(file); }} />
    </div>}
    <Dialog open={!!selectedFile} onOpenChange={open => { if (!open) setSelectedFile(null); }}><DialogContent className="asset-preview-dialog">{selectedFile && <OriginalAssetDetail file={selectedFile} onOpenProject={id => { setSelectedFile(null); openProject(id); }} />}</DialogContent></Dialog>
    <Dialog open={!!cancelTarget} onOpenChange={open => { if (!open && !operation) setCancelTarget(null); }}><DialogContent className="storage-cancel-dialog" onPointerDownOutside={event => event.preventDefault()} onEscapeKeyDown={event => event.preventDefault()}><DialogHeader><DialogTitle>取消这次上传？</DialogTitle><DialogDescription>取消「{cancelTarget?.name}」后不能继续这次上传。已经登记的原件不会删除，预留空间以服务端回读为准。</DialogDescription></DialogHeader>{uploadActionError && <p className="storage-warning" role="alert">{uploadActionError}</p>}<div className="storage-cancel-actions"><button type="button" disabled={!!operation} onClick={() => setCancelTarget(null)}>保留上传</button><button type="button" className="primary-button" disabled={!!operation} onClick={() => void cancel()}>{operation === "cancel" ? "正在核对原记录…" : "确认取消上传"}</button></div></DialogContent></Dialog>
  </section>;
}
