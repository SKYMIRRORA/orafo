"use client";

import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { ArrowDownToLine, ArrowUpRight, AudioLines, Check, SlidersHorizontal, FileText, FolderOpen, Image as ImageIcon, ImageOff, LayoutGrid, Layers, List, LoaderCircle, Pause, Play, RefreshCw, Search, Upload, Video, X } from "lucide-react";
import { toast } from "sonner";
import { useSession } from "@/components/auth-gate";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { loadAssetCatalog, selectCatalogEntries, type CatalogEntry, type CatalogResult } from "@/lib/orafo/asset-catalog";
import { cancelLibraryUpload, libraryError, libraryFileUrl, libraryMedia, listLibraryUploads, loadLibraryUsage, readLibraryText, uploadLibraryFile, type LibraryUpload, type LibraryUploadListing, type LibraryUploadProgress, type LibraryUsage } from "@/lib/orafo/media-library";
import type { StorageFile } from "@/lib/orafo/storage-space";
import type { WorkspaceAsset } from "@/lib/orafo/workspace-assets";
import { DEFAULT_ACCOUNT_CONTROLS, readAccountControls, subscribeAccountControls } from '@/lib/orafo/account-controls';
import { largePreviewFailure } from '@/lib/orafo/asset-preview-copy';
import { excerptBodyDataProps, excerptBodyPreviewNote } from '@/lib/orafo/excerpt-full-text-claim-honesty';
import { recordDownloadHandoff } from '@/lib/orafo/transfers';
import {readAuthoring,downloadWatermarkedCopy} from '@/lib/orafo/account-authoring';
import {getSessionScope} from '@/lib/orafo/session-scope';
import {WorkspaceLoading, WorkspacePager} from "./workspace-list-controls";
import {listPage} from "@/lib/orafo/workspace-list";
import { assetLibraryFilterChips, assetLibraryFilterIsActive, assetLibraryPanelFilterCount, emptyAssetLibraryFilterConditions } from '@/lib/orafo/asset-library-filter-honesty';
import "./asset-library.css";

const mediaTypes = [
  { id: "all", name: "全部", icon: Layers }, { id: "image", name: "图片", icon: ImageIcon },
  { id: "video", name: "视频", icon: Video }, { id: "audio", name: "音频", icon: AudioLines }, { id: "text", name: "文字", icon: FileText },
] as const;
const kindNames: Record<WorkspaceAsset["kind"], string> = { script: "剧本", character: "角色", scene: "场景", shot: "分镜", poster: "海报", prop: "道具", voice: "声音参考", reference: "参考素材", audio: "音频", video: "视频", text: "文字", other: "其他" };
const mediaNames = { image: "图片", video: "视频", audio: "音频", text: "文字" };
const fileAccept = "image/png,image/jpeg,image/webp,image/avif,image/gif,audio/mpeg,audio/wav,audio/mp4,audio/aac,audio/ogg,audio/flac,video/mp4,video/quicktime,video/webm,text/plain,text/markdown,.txt,.md";
const emptyCatalog: CatalogResult = { items: [], projects: [], failures: [] };

function bytes(value?: number) {
  if (value === undefined) return "大小未记录";
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`;
  if (value < 1024 * 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)} MB`;
  return `${(value / 1024 / 1024 / 1024).toFixed(1)} GB`;
}
function duration(value?: number) {
  if (!value) return "";
  const seconds = Math.round(value / 1000);
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}
function dimensions(item: DetailEntry) {
  return item.width && item.height ? `${item.width} × ${item.height}` : item.size || (item.media === "other" ? "未记录" : mediaNames[item.media]);
}

type DetailEntry = Omit<CatalogEntry, "adopted" | "media"> & { adopted?: boolean; media: WorkspaceAsset["media"] | "other" };
export function AssetArtwork({ item, large = false }: { item: DetailEntry; large?: boolean }) {
  const [failed, setFailed] = useState(false);
  const [audioVersion, setAudioVersion] = useState(0);
  const controls = useSyncExternalStore(subscribeAccountControls, readAccountControls, () => DEFAULT_ACCOUNT_CONTROLS);
  const Icon = item.media === "audio" ? AudioLines : item.media === "video" ? Video : item.media === "text" ? FileText : ImageOff;
  const mark = large && controls.watermark.show && (item.media === "image" || item.media === "video") ? <span className="asset-ai-mark">{controls.watermark.text}</span> : null;
  const framed = (node: ReactNode) => mark ? <div className="asset-artwork-frame">{node}{mark}</div> : node;
  const reread = <button type="button" className="secondary-button" onClick={() => { setFailed(false); if (item.media === "audio") setAudioVersion(value => value + 1); }}>重新读取</button>;
  if (large && item.media === "audio" && item.url) return <div className="asset-audio-player"><AudioLines size={64} strokeWidth={1} /><audio key={audioVersion} controls preload="metadata" src={item.url} onError={() => setFailed(true)} />{failed && <div role="status"><p>{largePreviewFailure("audio").message}</p>{reread}</div>}</div>;
  if (large && failed) return <div className="asset-preview-failure" role="status"><ImageOff size={36} strokeWidth={1.2} /><p>{largePreviewFailure(item.media).message}</p>{reread}</div>;
  if (item.media === "image" && item.url && !failed) return framed(<img loading="lazy" src={item.url} alt={item.title} onError={() => setFailed(true)} />);
  if (large && item.media === "video" && item.url) return framed(<video controls preload="metadata" src={item.url} onError={() => setFailed(true)} />);
  return <div className={`asset-art-placeholder asset-art-${item.media}`}><Icon size={large ? 56 : 36} strokeWidth={1.15} />{item.media === "text" ? item.prompt ? <p>{item.prompt.slice(0, 150)}</p> : null : <span>{failed ? "原件暂时无法预览" : item.media === "audio" ? "声音素材" : item.media === "video" ? "视频素材" : "预览不可用"}</span>}</div>;
}

export default function AssetLibrary({ onOpenProject, onProjects, onStorage, onManage }: { onOpenProject: (id: string, location?: {entityId?:string;takeId?:string;clip?:{trackName:string;startTick:number;durationTick:number;timebase:number}}) => void; onProjects: () => void; onStorage?: () => void; onManage?: () => void }) {
  const { session } = useSession();
  const [scope,setScope]=useState<"active"|"archived"|"all">("active");
  const [page,setPage]=useState(1);
  const [catalog, setCatalog] = useState<CatalogResult>(emptyCatalog);
  const [phase, setPhase] = useState<"loading" | "ready" | "error">("loading");
  const [refreshing, setRefreshing] = useState(false);
  const [version, setVersion] = useState(0);
  const [projectId, setProjectId] = useState("all");
  const [media, setMedia] = useState<"all" | WorkspaceAsset["media"]>("all");
  const [kind, setKind] = useState<"all" | WorkspaceAsset["kind"]>("all");
  const [adoption, setAdoption] = useState<"all" | "adopted" | "unadopted">("all");
  const [query, setQuery] = useState("");
  const [order, setOrder] = useState<"newest" | "oldest" | "name">("newest");
  const [layout, setLayout] = useState<"grid" | "list">("grid");
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [selectedKey, setSelectedKey] = useState<string | null>(null);
  const [uploadOpen, setUploadOpen] = useState(false);
  const [droppedFile, setDroppedFile] = useState<File | null>(null);
  const [dragging, setDragging] = useState(false);
  const dragDepth = useRef(0);
  const writable = session.role === "owner" || session.role === "editor";
  useEffect(() => {
    let current = true;
    setRefreshing(true);
    void loadAssetCatalog(undefined,scope).then(result => { if (current) { setCatalog(result); setPhase("ready"); } }).catch(() => { if (current) setPhase("error"); }).finally(() => { if (current) setRefreshing(false); });
    return () => { current = false; };
  }, [session.workspace.id, session.user.id, version, scope]);
  const items = useMemo(() => selectCatalogEntries(catalog.items, { projectId, media, kind, adoption, query, order }), [catalog.items, projectId, media, kind, adoption, query, order]);
  const visible=listPage(items,page,48);
  useEffect(()=>setPage(1),[scope,projectId,media,kind,adoption,query,order]);
  const uploadProjects=catalog.projects.filter(project=>!project.status||project.status==='active');
  const selected = catalog.items.find(item => item.key === selectedKey);
  const filterConditions = { projectId, media, kind, adoption, query, order };
  const filtered = assetLibraryFilterIsActive(filterConditions);
  const extraFilters = assetLibraryPanelFilterCount(filterConditions);
  const activeFilterChips = assetLibraryFilterChips(filterConditions, {
    projectName: catalog.projects.find(project => project.id === projectId)?.name,
    kindNames,
  });
  function clearFilters() {
    const cleared = emptyAssetLibraryFilterConditions();
    setQuery(cleared.query);
    setMedia(cleared.media as typeof media);
    setKind(cleared.kind as typeof kind);
    setAdoption(cleared.adoption as typeof adoption);
    setProjectId(cleared.projectId);
    setOrder(cleared.order as typeof order);
  }
  function clearFilterChip(key: (typeof activeFilterChips)[number]["key"]) {
    if (key === "query") setQuery("");
    else if (key === "media") setMedia("all");
    else if (key === "project") setProjectId("all");
    else if (key === "kind") setKind("all");
    else if (key === "adoption") setAdoption("all");
    else if (key === "order") setOrder("newest");
  }
  function openUpload(file: File | null = null) { if (!writable) return; setDroppedFile(file); setUploadOpen(true); }
  return <section className={`asset-library${dragging ? " is-dragging" : ""}`} aria-label="工作室资产" onDragEnter={event => { if (event.dataTransfer.types.includes("Files") && writable) { event.preventDefault(); dragDepth.current++; setDragging(true); } }} onDragOver={event => { if (event.dataTransfer.types.includes("Files")) event.preventDefault(); }} onDragLeave={() => { dragDepth.current = Math.max(0, dragDepth.current - 1); if (!dragDepth.current) setDragging(false); }} onDrop={event => { event.preventDefault(); dragDepth.current = 0; setDragging(false); if (event.dataTransfer.files.length > 1) toast.message("请逐个上传，每个文件都可以选择所属项目"); if (event.dataTransfer.files[0]) openUpload(event.dataTransfer.files[0]); }}>
    <header className="asset-page-heading"><div><h1>资产</h1><span className="asset-total">{phase === "loading" ? "读取中" : catalog.items.length}</span></div><button type="button" className="primary-button" disabled={!writable || phase !== "ready" || !uploadProjects.length} onClick={() => openUpload()}><Upload size={15} />上传资产</button></header>
    <div className="asset-page-body"><div className="asset-browser">
      <label className="asset-scope-select">项目范围 <select aria-label="资产项目范围" value={scope} onChange={event=>{setScope(event.target.value as typeof scope);setProjectId("all");setSelectedKey(null);setCatalog(emptyCatalog);setPhase("loading")}}><option value="active">活动项目</option><option value="archived">已归档项目（只读）</option><option value="all">活动与归档项目</option></select></label>
      <div className="asset-toolbar">
        <div className="asset-media-tabs" role="group" aria-label="资产媒体类型">{mediaTypes.map(type => <button type="button" key={type.id} aria-pressed={media === type.id} onClick={() => setMedia(type.id)}>{type.name}</button>)}</div>
        <div className="asset-toolbar-actions">{(onStorage || onManage) && <div className="asset-toolbar-links">{onStorage && <button type="button" className="asset-filter-toggle" onClick={onStorage}>存储空间</button>}{onManage && <button type="button" className="asset-filter-toggle" onClick={onManage}>整理与回收</button>}</div>}<div className="asset-search"><Search size={16} /><input aria-label="搜索资产" value={query} onChange={event => setQuery(event.target.value)} placeholder="搜索资产" /><button type="button" aria-label="清除资产搜索" disabled={!query} onClick={() => setQuery("")}><X size={14} /></button></div><button type="button" className="asset-filter-toggle" title="筛选与排序" aria-label={extraFilters ? `筛选与排序，已设置 ${extraFilters} 项` : "筛选与排序"} aria-expanded={filtersOpen} aria-controls="asset-filter-panel" onClick={() => setFiltersOpen(value => !value)}><SlidersHorizontal size={17} />{extraFilters > 0 && <span>{extraFilters}</span>}</button></div>
      </div>
      {filtersOpen && <div className="asset-filter-panel" id="asset-filter-panel"><div className="asset-filter-selects"><label><span className="sr-only">所属项目筛选</span><select value={projectId} onChange={event => setProjectId(event.target.value)}><option value="all">全部项目</option>{catalog.projects.map(project => <option key={project.id} value={project.id}>{project.name}</option>)}</select></label><label><span className="sr-only">资产用途</span><select value={kind} onChange={event => setKind(event.target.value as typeof kind)}><option value="all">全部用途</option>{Object.entries(kindNames).map(([value, name]) => <option key={value} value={value}>{name}</option>)}</select></label><label><span className="sr-only">资产采用状态</span><select value={adoption} onChange={event => setAdoption(event.target.value as typeof adoption)}><option value="all">全部状态</option><option value="adopted">已采用</option><option value="unadopted">未采用</option></select></label><label><span className="sr-only">资产排序</span><select value={order} onChange={event => setOrder(event.target.value as typeof order)}><option value="newest">最新在前</option><option value="oldest">最早在前</option><option value="name">名称排序</option></select></label></div><div className="asset-view-options"><div className="asset-layout-toggle" role="group" aria-label="资产显示方式"><button type="button" aria-label="网格视图" aria-pressed={layout === "grid"} onClick={() => setLayout("grid")}><LayoutGrid size={16} /></button><button type="button" aria-label="列表视图" aria-pressed={layout === "list"} onClick={() => setLayout("list")}><List size={17} /></button></div><button type="button" className="asset-icon-button" aria-label="刷新资产" disabled={refreshing} onClick={() => setVersion(value => value + 1)}><RefreshCw size={16} className={refreshing ? "asset-spinning" : ""} /></button></div></div>}
      {filtered && <div className="asset-active-filters" aria-label="已生效的资产筛选">{activeFilterChips.map(chip => <button type="button" key={chip.key} onClick={() => clearFilterChip(chip.key)} aria-label={`清除${chip.label}筛选`}><span>{chip.label}</span><X size={12} /></button>)}<button type="button" className="asset-clear" onClick={clearFilters}>清除筛选</button></div>}
        {phase === "error" && <div className="asset-read-error" role="alert"><span>资产读取失败，请检查服务连接后重试。{catalog.items.length > 0 && "下方保留上次读取的内容。"}</span><button type="button" onClick={() => setVersion(value => value + 1)}>重新读取</button></div>}
        {catalog.recycleUnavailable && <div className="asset-read-error" role="status"><span>当前服务尚未接入回收站。此处保留可读原件与历史，回收站分类尚未核对。</span></div>}
        {catalog.failures.length > 0 && <div className="asset-read-error" role="status"><span>{catalog.failures.length} 个项目未能读取，当前列表不完整：{catalog.failures.map(project => project.name).join("、")}</span><button type="button" disabled={refreshing} onClick={() => setVersion(value => value + 1)}>重试</button></div>}
        {phase === "loading" ? <WorkspaceLoading label="正在读取项目中的原件与候选" cards/> : items.length ? <><div className={`asset-results asset-results-${layout}`}>{visible.items.map(item => <button type="button" className="asset-tile" key={item.key} onClick={() => setSelectedKey(item.key)} aria-label={`预览${mediaNames[item.media]}：${item.title}`}><div className="asset-tile-art"><AssetArtwork key={`${item.key}:${version}`} item={item} />{item.adopted && <span className="asset-adopted-label"><Check size={11} />已采用</span>}{item.durationMs && <span className="asset-duration-label">{duration(item.durationMs)}</span>}{item.media === "video" && <span className="asset-play-label"><Play size={20} /></span>}</div><div className="asset-tile-info"><h3 title={item.title}>{item.title}</h3><p><span>{item.projectName}</span></p></div></button>)}</div><p className="asset-results-note">{items.length} 项{catalog.failures.length ? "已读取资产" : "资产"} · {scope==="active"?"当前可访问的活动项目":scope==="archived"?"已归档项目，只读查看":"活动与归档项目"}</p><WorkspacePager {...visible} onPage={setPage}/></> : phase !== "error" && <div className="asset-empty"><div className="asset-empty-symbol">{filtered ? <Search size={30} strokeWidth={1.25} /> : <Layers size={32} strokeWidth={1.25} />}</div><h3>{filtered ? "没有符合条件的资产" : catalog.projects.length ? "还没有资产" : "先创建一个项目"}</h3><p>{filtered ? "试试其他名称，或清除筛选条件。" : catalog.projects.length ? "上传原件，或在项目中开始创作。" : "资产会保存在所属项目中。"}</p>{filtered ? <button type="button" className="secondary-button" onClick={clearFilters}>清除筛选</button> : catalog.projects.length ? <button type="button" className="secondary-button" disabled={!writable} onClick={() => openUpload()}><Upload size={15} />上传第一份资产</button> : <button type="button" className="secondary-button" onClick={onProjects}><FolderOpen size={15} />前往项目</button>}</div>}
        {!writable && <p className="asset-results-note">当前身份可查看资产，上传需要项目编辑权限。</p>}
      </div>
    </div>
    {dragging && <div className="asset-drop-indicator"><Upload size={32} /><strong>松开，上传到项目</strong><span>先选择所属项目，再保存原件</span></div>}
    <Dialog open={!!selected} onOpenChange={open => { if (!open) setSelectedKey(null); }}><DialogContent className="asset-preview-dialog">{selected && <AssetDetail key={selected.key} item={selected} onOpenProject={onOpenProject} />}</DialogContent></Dialog>
    <Dialog open={uploadOpen} onOpenChange={open => { if (!open) { setUploadOpen(false); setDroppedFile(null); } }}><DialogContent className="asset-upload-dialog"><AssetUpload projects={uploadProjects} initialProject={projectId} initialFile={droppedFile} onComplete={() => setVersion(value => value + 1)} /></DialogContent></Dialog>
  </section>;
}

function AssetDetail({ item, onOpenProject, originalOnly = false }: { item: DetailEntry; onOpenProject: (id: string, location?: {entityId?:string;takeId?:string;clip?:{trackName:string;startTick:number;durationTick:number;timebase:number}}) => void; originalOnly?: boolean }) {
  const { session } = useSession();
  const [usage, setUsage] = useState<LibraryUsage | null>(null);
  const [usageError, setUsageError] = useState(false);
  const [usageVersion, setUsageVersion] = useState(0);
  const [text, setText] = useState<{ text: string; truncated: boolean } | null>(item.assetId ? null : { text: item.prompt || "", truncated: false });
  const [textError, setTextError] = useState(false);
  useEffect(() => {
    let current = true;
    if (item.assetId) {
      setUsage(null); setUsageError(false);
      void loadLibraryUsage(item.assetId).then(result => { if (current) setUsage(result); }).catch(() => { if (current) setUsageError(true); });
      if (item.media === "text") { setTextError(false); void readLibraryText(item.assetId).then(result => { if (current) setText(result); }).catch(() => { if (current) setTextError(true); }); }
    }
    return () => { current = false; };
  }, [item.assetId, item.media, usageVersion]);
  const complete = usage?.coverage.complete && usage.counts.complete && !usage.nextCursor;
  return <><DialogHeader className="asset-detail-heading"><DialogTitle>{item.title}</DialogTitle><DialogDescription>{item.projectName} / {originalOnly ? "原件" : kindNames[item.kind]}</DialogDescription></DialogHeader><div className="asset-detail-body"><div className={`asset-detail-preview asset-detail-${item.media}`}>{item.media === "other" ? <p>此格式暂不支持在线预览，可以下载原件查看。</p> : item.media === "text" ? textError ? <p role="alert">文字原件读取失败，请重试。<button type="button" onClick={() => setUsageVersion(value => value + 1)}>重新读取</button></p> : text ? <><pre>{text.text || "当前文字内容为空"}</pre>{text.truncated && <p className="asset-text-truncated" {...excerptBodyDataProps(true)}>{excerptBodyPreviewNote()}</p>}</> : <LoaderCircle className="asset-spinning" /> : <AssetArtwork item={item} large />}</div><div className="asset-detail-properties"><div className="asset-detail-status"><span className={!originalOnly && item.adopted ? "is-adopted" : ""}>{originalOnly ? "原件" : item.adopted ? <><Check size={13} />已采用</> : "未采用"}</span><span>{item.media === "other" ? item.mimeType : mediaNames[item.media]}</span></div><dl><div><dt>所属项目</dt><dd>{item.projectName}</dd></div>{!originalOnly && <div><dt>用途</dt><dd>{originalOnly ? item.purpose || "未记录" : kindNames[item.kind]}</dd></div>}{item.fileName && <div><dt>原文件</dt><dd>{item.fileName}</dd></div>}{item.mimeType && <div><dt>文件格式</dt><dd>{item.mimeType}</dd></div>}{(item.width || item.size) && <div><dt>画面尺寸</dt><dd>{dimensions(item)}</dd></div>}{item.durationMs && <div><dt>时长</dt><dd>{duration(item.durationMs)}</dd></div>}{item.fileSize !== undefined && <div><dt>文件大小</dt><dd>{bytes(item.fileSize)}</dd></div>}<div><dt>创建日期</dt><dd>{item.createdAt ? new Date(item.createdAt).toLocaleString("zh-CN") : "未记录"}</dd></div>{item.providerModel && <div><dt>生成模型</dt><dd>{item.providerModel}</dd></div>}{item.sha256 && <div><dt>文件校验</dt><dd className="asset-checksum" title={item.sha256}>{item.sha256}</dd></div>}</dl>{item.sourcePrompt && <details className="asset-source-prompt"><summary>创作提示词</summary><p>{item.sourcePrompt}</p></details>}<section className="asset-usage"><h3>原件与使用记录</h3>{!item.assetId ? <p>项目内文字，请回到原项目查看。</p> : usageError ? <p role="alert">使用记录读取失败。<button type="button" onClick={() => setUsageVersion(value => value + 1)}>重试</button></p> : !usage ? <p role="status">正在核对引用…</p> : <>{usage.items.map((use, index) => <button type="button" key={`${use.key}:${index}`} onClick={() => onOpenProject(use.project.id,{entityId:use.entity?.id,takeId:use.take?.id,clip:use.clip})}><FolderOpen size={14} /><span>{use.project.name}<small>{({ asset: "原件登记", take: "候选版本", clip: "片段使用", board: "画布位置", binding: "素材引用" } as Record<string, string>)[use.kind] || "关联记录"}{(use.entity?.title || use.clip?.trackName) ? ` · ${use.entity?.title || use.clip?.trackName}` : ""}</small></span><ArrowUpRight size={14} /></button>)}{!usage.items.length && <p>{complete ? "未返回原件或使用记录" : "本次读取中没有关联记录"}</p>}{!complete && <p>当前引用记录未完整返回，请回原项目继续核对。</p>}</>}</section><div className="asset-detail-actions"><button type="button" className="primary-button" onClick={() => onOpenProject(item.projectId)}><ArrowUpRight size={15} />打开所属项目</button>{item.assetId && item.url && <a className="secondary-button" href={item.url} download={item.fileName || item.title} onClick={() => { recordDownloadHandoff({ workspaceId: session.workspace.id, userId: session.user.id }, { projectId: item.projectId, name: item.fileName || item.title, size: item.fileSize, source: "asset",assetId:item.assetId }); }}><ArrowDownToLine size={15} />下载原件</a>}</div>{item.assetId&&<button type="button" className="secondary-button" onClick={()=>{if(item.media!=='image'){toast.message('水印副本目前支持图片，视频和音频保持原件。');return}const scope=getSessionScope();void readAuthoring().then(async document=>{if(getSessionScope().generation!==scope.generation||getSessionScope().identity!==scope.identity)return;const config=document.preferences.watermark;if(!config.enabled||!config.text.trim()){window.dispatchEvent(new CustomEvent('orafo:open-personal-tools',{detail:{pane:'watermark'}}));return}await downloadWatermarkedCopy(libraryFileUrl(item.assetId!),item.fileName||item.title,config)}).catch(error=>toast.error(error instanceof Error?error.message:'副本未能导出，原件保持'))}}>导出水印副本</button>}<p className="asset-detail-footnote">{originalOnly ? "采用状态请回所属项目核对。此处只查看原件。" : "此处查看不会改变采用状态。"}</p></div></div></>;
}

export function OriginalAssetDetail({ file, onOpenProject }: { file: StorageFile; onOpenProject: (id: string, location?: {entityId?:string;takeId?:string;clip?:{trackName:string;startTick:number;durationTick:number;timebase:number}}) => void }) {
  const media = libraryMedia(file.mimeType) ?? "other";
  const item: DetailEntry = { id: file.id, key: file.id, assetId: file.id, cardId: "", title: file.name || "未命名原件", kind: "other", media, url: libraryFileUrl(file.id), projectId: file.projectId, projectName: file.projectName, branchId: "", fileName: file.name, fileSize: file.size, mimeType: file.mimeType, createdAt: Number.isFinite(Date.parse(file.createdAt)) ? Date.parse(file.createdAt) : undefined };
  return <AssetDetail key={file.id} item={item} onOpenProject={onOpenProject} originalOnly />;
}

function AssetUpload({ projects, initialProject, initialFile, onComplete }: { projects: CatalogResult["projects"]; initialProject: string; initialFile: File | null; onComplete: () => void }) {
  const { session } = useSession();
  const [projectId, setProjectId] = useState(projects.some(project => project.id === initialProject) ? initialProject : projects.length === 1 ? projects[0].id : "");
  const [file, setFile] = useState<File | null>(initialFile);
  const [listing, setListing] = useState<LibraryUploadListing | null>(null);
  const [listingError, setListingError] = useState(false);
  const [version, setVersion] = useState(0);
  const [resume, setResume] = useState<LibraryUpload | undefined>();
  const [progress, setProgress] = useState<LibraryUploadProgress | null>(null);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const controller = useRef<AbortController | null>(null);
  const mounted = useRef(true);
  const fileInput = useRef<HTMLInputElement>(null);
  const project = projects.find(project => project.id === projectId);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; controller.current?.abort(); }; }, []);
  useEffect(() => {
    let current = true; setListing(null); setListingError(false);
    if (project) void listLibraryUploads(project.id, project.branchId).then(result => { if (current) setListing(result); }).catch(() => { if (current) setListingError(true); });
    return () => { current = false; };
  }, [project?.id, project?.branchId, version]);
  async function upload() {
    if (!file || !project || busy) return;
    const abort = new AbortController(); controller.current = abort; setBusy(true); setError(""); setNotice("");
    try {
      await uploadLibraryFile({ file, projectId: project.id, branchId: project.branchId, session, resume, signal: abort.signal, onProgress: value => { if (mounted.current) { setProgress(value); if (value.session) setResume(value.session); } } });
      onComplete();
      if (mounted.current) { setNotice("原件已保存到项目，尚未自动采用。"); setFile(null); setResume(undefined); setProgress(null); setVersion(value => value + 1); }
    } catch (cause) {
      if (mounted.current) { if (abort.signal.aborted) setNotice("已暂停。已确认的分片保留，继续时会核对原文件。"); else setError(libraryError(cause)); setVersion(value => value + 1); }
    } finally { if (mounted.current) setBusy(false); controller.current = null; }
  }
  async function cancel(item: LibraryUpload) {
    setBusy(true); setError("");
    try { await cancelLibraryUpload(item.id); if (mounted.current) { if (resume?.id === item.id) { setResume(undefined); setProgress(null); } setVersion(value => value + 1); setNotice("这项上传已取消。"); } }
    catch (cause) { if (mounted.current) setError(libraryError(cause)); }
    finally { if (mounted.current) setBusy(false); }
  }
  const pending = listing?.items.filter(item => item.state === "uploading" || item.state === "checking") || [];
  const percent = progress ? Math.min(100, Math.round(progress.bytes / Math.max(1, progress.total) * 100)) : 0;
  return <><DialogHeader><DialogTitle>上传资产</DialogTitle><DialogDescription>将原件保存到项目，刷新后仍可找回。</DialogDescription></DialogHeader><div className="asset-upload-form"><label className="asset-project-select">所属项目<select value={projectId} disabled={busy} onChange={event => { setProjectId(event.target.value); setResume(undefined); setProgress(null); setError(""); setNotice(""); }}><option value="">选择一个项目</option>{projects.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label><button type="button" className="asset-file-picker" disabled={busy} onClick={() => fileInput.current?.click()}><Upload size={26} strokeWidth={1.3} /><strong>{file ? file.name : resume ? `选择原文件：${resume.name}` : "选择文件"}</strong><span>{file ? bytes(file.size) : "图片、音频、视频、TXT 或 Markdown"}</span></button><input ref={fileInput} type="file" className="sr-only" accept={fileAccept} onChange={event => { setFile(event.target.files?.[0] || null); setProgress(null); setError(""); setNotice(""); event.target.value = ""; }} />{project && !listing && <p className="asset-upload-note">{listingError ? <><span>上传限制读取失败。</span><button type="button" onClick={() => setVersion(value => value + 1)}>重试</button></> : "正在读取上传限制…"}</p>}{listing && <p className="asset-upload-note">单文件上限：{(["image", "audio", "video", "text"] as const).map(kind => `${mediaNames[kind]} ${bytes(listing.quota.limits[kind])}`).join(" / ")}<br />已用 {bytes(listing.quota.usedBytes)}，空间上限 {bytes(listing.quota.limitBytes)}。</p>}{resume && <p className="asset-upload-note">继续原上传：{resume.name}。必须选择内容、文件名均相同的原文件。</p>}{progress && <div className="asset-upload-progress" role="status"><div><span>{busy ? { hashing: "核对原文件", uploading: "上传中", checking: "校验原件" }[progress.phase] : "上传已暂停"}</span><span>{percent}%</span></div><progress value={progress.bytes} max={progress.total} /></div>}{error && <p role="alert" className="asset-upload-error">{error}</p>}{notice && <p role="status" className="asset-upload-notice">{notice}</p>}<div className="asset-upload-actions">{busy ? <button type="button" className="secondary-button" onClick={() => controller.current?.abort()} disabled={!controller.current}><Pause size={15} />暂停上传</button> : <button type="button" className="primary-button" disabled={!file || !project || !listing} onClick={() => void upload()}><Upload size={15} />{resume ? "继续原上传" : "保存到项目"}</button>}</div>{pending.length > 0 && <section className="asset-pending-uploads"><h3>未完成的上传</h3>{pending.map(item => <div key={item.id}><div><strong>{item.name}</strong><small>{bytes(item.receivedBytes)} / {bytes(item.size)}</small></div><button type="button" disabled={busy} onClick={() => { setResume(item); setFile(null); setProgress(null); setError(""); fileInput.current?.click(); }}>选择原件继续</button><button type="button" disabled={busy} aria-label={`取消上传 ${item.name}`} onClick={() => void cancel(item)}><X size={15} /></button></div>)}</section>}<p className="asset-upload-note">关闭弹窗会暂停上传，已确认的分片保留。文字作为参考保存，不替换剧本。</p></div></>;
}
