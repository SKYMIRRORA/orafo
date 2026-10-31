"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Check, ChevronLeft, ChevronRight, Clapperboard, FileText, Focus, ImageIcon, ImageOff, LayoutGrid, LoaderCircle, MapPin, MessageSquare, Music2, Play, Plus, RefreshCw, Search, Upload, UserRound, Video, X } from "lucide-react";
import { useSession } from "@/components/auth-gate";
import { FunctionHelp, useHelpPreservedOperation } from "@/components/function-help";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { Project } from "@/lib/studio";
import type { Candidate } from "@/lib/orafo/mapping";
import { filterWorkspaceAssets, snapshotWorkspaceMedia, workspaceAssetReferences, workspaceAssetWarnings, type WorkspaceAsset, type WorkspaceAssetReference } from "@/lib/orafo/workspace-assets";
import { honestPixelSizeClaim, type HonestPixelSizeClaim } from "@/lib/orafo/file-pixel-size-honesty";
import type { MediaComposeRequest } from "@/lib/orafo/model-catalog";
import { MediaStudio } from "@/components/canvas/media-studio";
import { cancelLibraryUpload, finishLibraryUpload, libraryAssetSourceProject, libraryError, listLibraryUploads, loadLibrarySnapshot, loadLibraryUsage, readLibraryText, setLibraryPurpose, uploadLibraryFile, type LibraryMedia, type LibraryPurpose, type LibrarySnapshot, type LibraryUpload, type LibraryUploadProgress, type LibraryUsage } from "@/lib/orafo/media-library";
import { excerptBodyDataProps, excerptBodyPreviewNote } from '@/lib/orafo/excerpt-full-text-claim-honesty';
import "./workspace-assets.css";

type AssetKind = WorkspaceAsset["kind"];
const kindNames: Record<AssetKind, string> = { script:"剧本", character:"角色", scene:"场景", shot:"分镜", poster:"图文", prop:"道具", voice:"音色参考", reference:"参考素材", audio:"音频素材", video:"视频素材", text:"文字素材", other:"其他素材" };
const mediaNames: Record<LibraryMedia, string> = { text:"文字", image:"图片", audio:"音频", video:"视频" };
const kindIcons = { script:FileText, character:UserRound, scene:MapPin, shot:Clapperboard, poster:ImageIcon, prop:ImageIcon, voice:Music2, reference:ImageIcon, audio:Music2, video:Video, text:FileText, other:LayoutGrid };
const formatTime = (time?: number) => time && Number.isFinite(time) ? new Intl.DateTimeFormat("zh-CN", { timeZone:"Asia/Singapore", month:"numeric", day:"numeric", hour:"2-digit", minute:"2-digit" }).format(time) : "时间未记录";
const duration = (ms?: number) => ms && ms > 0 ? `${Math.floor(ms / 60000)}:${String(Math.floor(ms / 1000) % 60).padStart(2,"0")}` : "时长未记录";
const sourceName = (asset: WorkspaceAsset) => asset.origin === "upload" ? `上传${mediaNames[asset.media]}` : asset.origin === "generated" ? "生成结果" : "来源未记录";
const assetPixelClaim = (asset: Pick<WorkspaceAsset, "width" | "height">, natural?: { width: number; height: number } | null): HonestPixelSizeClaim => honestPixelSizeClaim({
  recorded: asset.width && asset.height ? { width: asset.width, height: asset.height } : null,
  natural: natural ?? null,
});
const uploadStateNames: Record<LibraryUpload["state"],string> = { uploading:"等待继续传输", checking:"等待完成校验", completed:"已登记素材", failed:"校验失败", cancelled:"已取消", expired:"已过期" };
const purposes: { value: LibraryPurpose; name:string }[] = [{value:"general",name:"普通素材"},{value:"voice",name:"音色参考"},{value:"prop",name:"道具参考"},{value:"blocking",name:"站位参考"}];

function ReferenceThumbnail({reference,index}:{reference:WorkspaceAssetReference;index:number}) {
  const [failed,setFailed]=useState(false);
  return <figure>{reference.media==="image"&&!failed?<img src={reference.url} alt={reference.title||`参考素材 ${index+1}`} loading="lazy" onError={()=>setFailed(true)}/>:<div className="workspace-asset-reference-missing">{reference.media==="audio"?<Music2 size={18}/>:reference.media==="video"?<Video size={18}/>:reference.media==="text"?<FileText size={18}/>:<ImageOff size={18}/>}<span>{failed?"原件暂不可读":reference.media?mediaNames[reference.media]:"媒体类型未记录"}</span></div>}<figcaption>{reference.title||`参考素材 ${index+1}`}<small>{reference.title?"来自项目真实素材":"名称未记录"}</small></figcaption></figure>;
}

function InlineVideo({asset,onPlay,onError}:{asset:WorkspaceAsset;onPlay:(element:HTMLVideoElement)=>void;onError:()=>void}) {
  const video=useRef<HTMLVideoElement>(null);
  const [playing,setPlaying]=useState(false);
  return <div className="workspace-inline-video"><video ref={video} controls playsInline preload="metadata" src={asset.url} aria-label={`播放${asset.title}`} onPlay={event=>{setPlaying(true);onPlay(event.currentTarget);}} onPause={()=>setPlaying(false)} onEnded={()=>setPlaying(false)} onError={()=>{setPlaying(false);onError();}}/>{!playing&&<button type="button" className="workspace-video-play" aria-label={`播放${asset.title}`} onClick={()=>{if(video.current)void video.current.play().catch(onError);}}><Play size={20} fill="currentColor"/></button>}</div>;
}

export type WorkspaceAssetsProps = {
  variant?: "page" | "rail";
  railCollapsed?: boolean;
  onToggleRail?: () => void;
  project: Project; candidates: Record<string,Candidate[]>; cancelledRunIds?: Record<string,string[]>; selectedId: string; locatedId?: string;
  onFocus: (cardId:string)=>void; onAdopt?: (candidate:Candidate)=>void; onOpenScript:()=>void; onOpenPoster?:(id:string)=>void;
  onRefresh?:()=>Promise<void>;
  onPreviewChange?: (open: boolean) => void;
  ratio?: string;
  onRatio?: (ratio: string) => void;
  onCompose?: (request: MediaComposeRequest) => void;
  canDictate?: boolean;
  onToggleProjectReference?: (asset: WorkspaceAsset) => Promise<void>;
  projectReferenceSourceCounts?: Record<string, number>;
  projectReferenceAssetIds?: string[];
  projectReferenceSourceProjects?: Record<string, string>;
  referenceBusy?: boolean;
};

export function ProjectAssetReferenceAction({ asset, projectId, sourceProjectId, count = 0, referenced, busy, onToggle }: {
  asset: WorkspaceAsset; projectId: string; sourceProjectId?: string; count?: number; referenced: boolean; busy?: boolean; onToggle: (asset: WorkspaceAsset) => Promise<void>;
}) {
  const removing = count > 1 || referenced;
  const allowed = !sourceProjectId || sourceProjectId === projectId || removing;
  return <div className="workspace-asset-preview-actions"><button type="button" disabled={busy || !allowed} onClick={() => { if (allowed) void onToggle(asset); }}>{count > 1 ? `解除此原件的${count}处项目参考` : referenced ? "解除此原件的项目参考" : "设为项目参考"}</button></div>;
}

function RailChips<T extends string>({ label, value, options, onChange }: { label: string; value: T; options: { id: T; name: string }[]; onChange: (id: T) => void }) {
  return <div className="workspace-rail-chips" role="group" aria-label={label}>{options.map(option => <button type="button" key={option.id} aria-pressed={value === option.id} onClick={() => onChange(option.id)}>{option.name}</button>)}</div>;
}

function AssetRail({ assets, selectedId, locatedId, openId, cancelledRunIds, mediaErrors, loading, query, adoption, collapsed, uploadBusy, onQuery, onAdoption, onOpen, onFocus, onTalk, onMeasure, onBroken, onUpload, onRefresh, onToggle }: {
  assets: WorkspaceAsset[]; selectedId: string; locatedId?: string; openId?: string | null; cancelledRunIds?: Record<string, string[]>; mediaErrors: Record<string, boolean>; loading: boolean;
  query: string; adoption: "all" | "adopted" | "unadopted"; collapsed?: boolean; uploadBusy: boolean;
  onQuery: (value: string) => void; onAdoption: (value: "all" | "adopted" | "unadopted") => void; onOpen: (id: string) => void; onFocus: (cardId: string) => void; onTalk?: () => void;
  onMeasure: (id: string, image: HTMLImageElement) => void; onBroken: (id: string) => void; onUpload: () => void; onRefresh: () => void; onToggle?: () => void;
}) {
  const [textFilter, setTextFilter] = useState<"all" | "script" | "other">("all");
  const [imageFilter, setImageFilter] = useState<"all" | "character" | "scene" | "prop" | "other">("all");
  const [videoFilter, setVideoFilter] = useState<"all" | "shot" | "other">("all");
  const [audioFilter, setAudioFilter] = useState<"all" | "voice" | "other">("all");
  const [searchOpen, setSearchOpen] = useState(query.trim().length > 0);
  if (collapsed) return <button type="button" className="workspace-rail-reopen" onClick={onToggle}>项目素材</button>;
  const texts = assets.filter(asset => asset.media === "text");
  const audios = assets.filter(asset => asset.media === "audio");
  const images = assets.filter(asset => asset.media === "image");
  const videos = assets.filter(asset => asset.media === "video");
  const shownTexts = texts.filter(asset => textFilter === "all" || (textFilter === "script" ? asset.kind === "script" : asset.kind !== "script"));
  const shownAudios = audios.filter(asset => audioFilter === "all" || (audioFilter === "voice" ? asset.kind === "voice" : asset.kind !== "voice"));
  const shownImages = images.filter(asset => imageFilter === "all" || (imageFilter === "other" ? !["character", "scene", "prop"].includes(asset.kind) : asset.kind === imageFilter));
  const shownVideos = videos.filter(asset => videoFilter === "all" || (videoFilter === "shot" ? asset.kind === "shot" : asset.kind !== "shot"));
  const thumb = (asset: WorkspaceAsset, playable = false) => {
    const marks = workspaceAssetWarnings(asset, cancelledRunIds);
    return <article key={asset.id} data-rail-card={asset.cardId} className={`${selectedId === asset.cardId ? "is-selected" : ""}${locatedId === asset.cardId ? " is-located" : ""}${openId === asset.id ? " is-open" : ""}`}>
      <button type="button" className="workspace-rail-thumb" aria-label={`预览${asset.title}`} onClick={() => onOpen(asset.id)}>
        {mediaErrors[asset.id] ? <span className="workspace-rail-missing"><ImageOff size={16} />暂不可读</span> : asset.media === "image" ? <img src={asset.url} alt="" loading="lazy" onLoad={event => onMeasure(asset.id, event.currentTarget)} onError={() => onBroken(asset.id)} /> : asset.media === "video" ? <video muted playsInline preload="metadata" src={asset.url} onError={() => onBroken(asset.id)} /> : null}
        {playable && <span className="workspace-rail-play"><Play size={14} fill="currentColor" /></span>}
        {asset.media === "video" && <span className="workspace-rail-time">{duration(asset.durationMs)}</span>}
        {asset.adopted && <span className="workspace-rail-badge">已采用</span>}
        {marks.length > 0 && <span className="workspace-rail-warn" title={marks.join("、")} />}
      </button>
      <div className="workspace-rail-caption"><span title={asset.title}>{asset.title}</span>{asset.canFocus !== false && <button type="button" aria-label={`定位${asset.title}到画布`} onClick={() => onFocus(asset.cardId)}><Focus size={12} /></button>}</div>
    </article>;
  };
  return <div className="workspace-rail-stack">
    <header className="workspace-rail-head">
      <div>{onToggle && <button type="button" aria-label="收起项目素材" onClick={onToggle}><ChevronLeft size={16} /></button>}<h1>项目素材</h1></div>
      <div>
        <FunctionHelp topic="project-assets" compact />
        <button type="button" aria-label="搜索项目素材" aria-pressed={searchOpen} onClick={() => setSearchOpen(open => !open)}><Search size={15} /></button>
        <button type="button" aria-label="上传素材" disabled={loading || uploadBusy} onClick={onUpload}><Plus size={16} /></button>
        <button type="button" aria-label="刷新项目素材" disabled={loading || uploadBusy} onClick={onRefresh}>{loading ? <LoaderCircle size={14} className="animate-spin" /> : <RefreshCw size={14} />}</button>
      </div>
    </header>
    {searchOpen && <label className="workspace-rail-search"><span className="sr-only">搜索项目素材</span><input value={query} onChange={event => onQuery(event.target.value)} placeholder="搜索名称、描述或用途" />{query && <button type="button" aria-label="清除搜索" onClick={() => onQuery("")}><X size={13} /></button>}</label>}
    {(searchOpen || adoption !== "all") && <div className="workspace-rail-adoption" role="group" aria-label="采用状态">
      <button type="button" aria-pressed={adoption === "all"} onClick={() => onAdoption("all")}>全部</button>
      <button type="button" aria-pressed={adoption === "adopted"} onClick={() => onAdoption("adopted")}>已采用</button>
      <button type="button" aria-pressed={adoption === "unadopted"} onClick={() => onAdoption("unadopted")}>未采用</button>
    </div>}
    <div className="workspace-rail-body">
      <div className="workspace-rail-written">
        <section aria-label="文本素材">
          <header><strong>文本</strong><span>{texts.length}</span><RailChips label="文本分类" value={textFilter} onChange={setTextFilter} options={[{ id: "all", name: "全部" }, { id: "script", name: "剧本" }, { id: "other", name: "其他" }]} /></header>
          {shownTexts.length ? shownTexts.map(asset => <div data-rail-card={asset.cardId} className={`workspace-rail-file${selectedId === asset.cardId ? " is-selected" : ""}${locatedId === asset.cardId ? " is-located" : ""}${openId === asset.id ? " is-open" : ""}`} key={asset.id}><button type="button" onClick={() => onOpen(asset.id)}><FileText size={14} /><span>{asset.title}</span><small>{asset.kind === "script" ? "剧本" : "文本"}</small></button>{asset.kind === "script" && onTalk && <button type="button" className="workspace-rail-talk" onClick={onTalk}><MessageSquare size={12} />对话</button>}{asset.canFocus !== false && <button type="button" aria-label={`定位${asset.title}到画布`} onClick={() => onFocus(asset.cardId)}><Focus size={12} /></button>}</div>) : <p>{loading ? "正在读取" : "还没有文本"}</p>}
        </section>
        <section aria-label="音频素材">
          <header><strong>音频</strong><span>{audios.length}</span><RailChips label="音频分类" value={audioFilter} onChange={setAudioFilter} options={[{ id: "all", name: "全部" }, { id: "voice", name: "音色" }, { id: "other", name: "其他" }]} /></header>
          {shownAudios.length ? shownAudios.map(asset => <div data-rail-card={asset.cardId} className={`workspace-rail-file${selectedId === asset.cardId ? " is-selected" : ""}${locatedId === asset.cardId ? " is-located" : ""}${openId === asset.id ? " is-open" : ""}`} key={asset.id}><button type="button" onClick={() => onOpen(asset.id)}><Music2 size={14} /><span>{asset.title}</span><time>{duration(asset.durationMs)}</time></button>{asset.canFocus !== false && <button type="button" aria-label={`定位${asset.title}到画布`} onClick={() => onFocus(asset.cardId)}><Focus size={12} /></button>}</div>) : <p>{loading ? "正在读取" : "还没有音频"}</p>}
        </section>
      </div>
      <div className="workspace-rail-visual">
        <section aria-label="图片素材">
          <header><strong>图片</strong><span>{images.length}</span><RailChips label="图片分类" value={imageFilter} onChange={setImageFilter} options={[{ id: "all", name: "全部" }, { id: "character", name: "角色" }, { id: "scene", name: "场景" }, { id: "prop", name: "道具" }, { id: "other", name: "其他" }]} /></header>
          {shownImages.length ? <div className="workspace-rail-images">{shownImages.map(asset => thumb(asset))}</div> : <p>{loading ? "正在读取" : "还没有图片"}</p>}
        </section>
        <section aria-label="视频素材">
          <header><strong>视频</strong><span>{videos.length}</span><RailChips label="视频分类" value={videoFilter} onChange={setVideoFilter} options={[{ id: "all", name: "全部" }, { id: "shot", name: "视频片段" }, { id: "other", name: "其他" }]} /></header>
          {shownVideos.length ? <div className="workspace-rail-videos">{shownVideos.map(asset => thumb(asset, true))}</div> : <p>{loading ? "正在读取" : "还没有视频"}</p>}
        </section>
      </div>
    </div>
  </div>;
}

function RailPreview({ asset, text, mediaError, references, size, sizeLabel, versions, versionIndex, warnings, purposeValue, purposeBusy, usage, usageBusy, usageError, candidate, ratio, onRatio, onCompose, canDictate, onClose, onVersion, onFocus, onEdit, onAdopt, onPurpose, onUsage, onCopy, onPlay, onMeasure, onBroken }: {
  asset: WorkspaceAsset; text?: { text: string; truncated: boolean; error?: boolean }; mediaError?: boolean; references: WorkspaceAssetReference[];
  size?: { width: number; height: number }; sizeLabel?: string; versions: WorkspaceAsset[]; versionIndex: number; warnings: string[];
  purposeValue: LibraryPurpose; purposeBusy: boolean; usage: LibraryUsage | null; usageBusy: boolean; usageError: string; candidate?: Candidate;
  ratio?: string; onRatio?: (ratio: string) => void; onCompose?: (request: MediaComposeRequest) => void; canDictate?: boolean;
  onClose: () => void; onVersion: (id: string) => void; onFocus: () => void; onEdit?: () => void; onAdopt?: () => void;
  onPurpose: (value: LibraryPurpose) => void; onUsage: () => void; onCopy: () => void; onPlay: (element: HTMLMediaElement) => void;
  onMeasure: (image: HTMLImageElement) => void; onBroken: () => void;
}) {
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => { if (event.key === "Escape") onClose(); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  const prompt = asset.sourcePrompt || asset.prompt || "";
  const studio = asset.media === "image" || asset.media === "video" || asset.media === "audio";
  const studioLabel = asset.kind === "voice" ? "音色" : asset.kind === "prop" ? "道具" : mediaNames[asset.media];
  return <aside className={`workspace-rail-preview${studio ? " is-studio" : ""}`} data-studio={asset.media} aria-label="素材预览">
    <header>
      <button type="button" className="workspace-rail-back" onClick={onClose}><ChevronLeft size={16} />返回素材</button>
      <div className="workspace-rail-preview-title">{studio && <span className="workspace-rail-kind">{studioLabel}</span>}<h2 title={asset.title}>{asset.title}</h2></div>
      {versions.length > 1 && <div className="workspace-rail-versions" aria-label="候选切换"><button type="button" aria-label="上一个候选" disabled={versionIndex <= 0} onClick={() => onVersion(versions[versionIndex - 1].id)}><ChevronLeft size={14} /></button><span>{versionIndex + 1}/{versions.length}</span><button type="button" aria-label="下一个候选" disabled={versionIndex >= versions.length - 1} onClick={() => onVersion(versions[versionIndex + 1].id)}><ChevronRight size={14} /></button></div>}
      <FunctionHelp topic="project-assets" compact />
      <button type="button" aria-label="关闭预览" onClick={onClose}><X size={16} /></button>
    </header>
    {studio ? <MediaStudio readOnly={!onCompose} docked kind={asset.media as "image" | "video" | "audio"} title={asset.title} url={asset.url} prompt={prompt} mediaError={mediaError} references={references} meta={`${kindNames[asset.kind]}${asset.media === "audio" || asset.media === "video" ? ` · ${duration(asset.durationMs)}` : ""}${size ? ` · ${size.width} × ${size.height}${sizeLabel ? ` ${sizeLabel}` : ""}` : ""} · ${asset.adopted ? "已采用" : asset.takeId ? "候选" : "原件"}`} ratio={asset.media === "image" ? ratio : undefined} onRatio={onRatio} canDictate={canDictate} onSubmit={request => onCompose?.({ ...request, cardId: asset.cardId, canFocus: asset.canFocus !== false })} onPlay={onPlay} onMeasure={onMeasure} onBroken={onBroken}>
      {asset.old && <p className="workspace-asset-source-note">这份图片基于较早的描述生成，采用前请与当前节点核对。</p>}
      {warnings.length > 0 && <p className="workspace-asset-source-note">{warnings.join(" · ")}</p>}
      <div className="workspace-asset-preview-actions">
        {asset.canFocus !== false ? <button type="button" onClick={onFocus}><Focus size={14} />定位画布</button> : <span className="workspace-library-unmapped">素材尚未放到画布</span>}
        {onEdit && <button type="button" onClick={onEdit}>{asset.kind === "script" ? "打开剧本" : "编辑图文"}</button>}
        {asset.assetId && <a href={asset.url} target="_blank" rel="noreferrer">打开原件</a>}
        {candidate && onAdopt && <button type="button" className="workspace-asset-adopt" disabled={asset.adopted} onClick={onAdopt}>{asset.adopted ? <><Check size={14} />已采用</> : "采用这张图片"}</button>}
      </div>
      <details className="workspace-asset-source-record">
        <summary>来源与用途</summary>
        <p>{sourceName(asset)} · {formatTime(asset.createdAt)}{asset.fileName ? ` · ${asset.fileName}` : ""}</p>
        {asset.cardId && <label className="workspace-library-purpose">素材用途<select aria-label="素材用途" value={purposeValue} disabled={purposeBusy} onChange={event => onPurpose(event.target.value as LibraryPurpose)}>{purposes.filter(item => item.value === "general" || item.value === "voice" && asset.media === "audio" || (item.value === "prop" || item.value === "blocking") && asset.media === "image").map(item => <option value={item.value} key={item.value}>{item.name}</option>)}</select></label>}
        {asset.kind === "voice" && <p className="workspace-asset-source-note">这是音色参考原件，尚未作为声音输入交给视频或配音生成。</p>}
        {asset.assetId && <div className="workspace-library-usages"><button type="button" disabled={usageBusy} onClick={onUsage}>{usageBusy ? "正在读取使用位置…" : "查看实际使用位置"}</button><button type="button" onClick={onCopy}>复制素材引用</button>{usageError && <p>{usageError}</p>}{usage && <><p>{usage.items.length ? `已读取 ${usage.items.length} 条原件、位置或依赖记录` : "本次读取未找到使用位置"}{(!usage.coverage.complete || !usage.counts.complete || usage.nextCursor) && " · 读取范围不完整，不能认定其余位置没有引用"}</p>{usage.items.map(item => <div key={item.key}><strong>{item.project.name}{item.entity ? ` / ${item.entity.title}` : ""}</strong><small>{item.kind === "clip" ? "片段使用" : item.kind === "binding" ? "素材引用" : item.kind === "take" ? "候选版本" : item.kind === "asset" ? "原件登记" : item.kind === "board" ? "画布位置" : item.kind} · {item.status}{item.clip ? ` · ${item.clip.trackName}` : ""}</small></div>)}</>}</div>}
      </details>
    </MediaStudio> : <div className="workspace-rail-preview-body">
      <div className="workspace-rail-stage is-text">
        <div className="workspace-rail-preview-text">{asset.assetId ? text?.text ?? "正在读取文字原件…" : asset.prompt}{text?.truncated && <p {...excerptBodyDataProps(true)}>{excerptBodyPreviewNote("compact")}</p>}</div>
      </div>
      <p className="workspace-rail-meta">{kindNames[asset.kind]} · {asset.adopted ? "已采用" : asset.takeId ? "候选" : "原件"}</p>
      {asset.old && <p className="workspace-asset-source-note">这份图片基于较早的描述生成，采用前请与当前节点核对。</p>}
      {warnings.length > 0 && <p className="workspace-asset-source-note">{warnings.join(" · ")}</p>}
      {references.length > 0 && <div className="workspace-rail-refs" aria-label="参考素材"><span>参考</span><div className="workspace-asset-references">{references.map((reference, index) => <ReferenceThumbnail key={reference.assetId} reference={reference} index={index} />)}</div></div>}
      <div className="workspace-asset-preview-actions">
        {asset.canFocus !== false ? <button type="button" onClick={onFocus}><Focus size={14} />定位画布</button> : <span className="workspace-library-unmapped">素材尚未放到画布</span>}
        {onEdit && <button type="button" onClick={onEdit}>{asset.kind === "script" ? "打开剧本" : "编辑图文"}</button>}
        {asset.assetId && <a href={asset.url} target="_blank" rel="noreferrer">打开原件</a>}
        {candidate && onAdopt && <button type="button" className="workspace-asset-adopt" disabled={asset.adopted} onClick={onAdopt}>{asset.adopted ? <><Check size={14} />已采用</> : "采用这张图片"}</button>}
      </div>
      <details className="workspace-asset-source-record">
        <summary>来源与用途</summary>
        <p>{sourceName(asset)} · {formatTime(asset.createdAt)}{asset.fileName ? ` · ${asset.fileName}` : ""}</p>
        {asset.cardId && <label className="workspace-library-purpose">素材用途<select aria-label="素材用途" value={purposeValue} disabled={purposeBusy} onChange={event => onPurpose(event.target.value as LibraryPurpose)}>{purposes.filter(item => item.value === "general" || item.value === "voice" && asset.media === "audio" || (item.value === "prop" || item.value === "blocking") && asset.media === "image").map(item => <option value={item.value} key={item.value}>{item.name}</option>)}</select></label>}
        {asset.kind === "voice" && <p className="workspace-asset-source-note">这是音色参考原件，尚未作为声音输入交给视频或配音生成。</p>}
        {asset.assetId && <div className="workspace-library-usages"><button type="button" disabled={usageBusy} onClick={onUsage}>{usageBusy ? "正在读取使用位置…" : "查看实际使用位置"}</button><button type="button" onClick={onCopy}>复制素材引用</button>{usageError && <p>{usageError}</p>}{usage && <><p>{usage.items.length ? `已读取 ${usage.items.length} 条原件、位置或依赖记录` : "本次读取未找到使用位置"}{(!usage.coverage.complete || !usage.counts.complete || usage.nextCursor) && " · 读取范围不完整，不能认定其余位置没有引用"}</p>{usage.items.map(item => <div key={item.key}><strong>{item.project.name}{item.entity ? ` / ${item.entity.title}` : ""}</strong><small>{item.kind === "clip" ? "片段使用" : item.kind === "binding" ? "素材引用" : item.kind === "take" ? "候选版本" : item.kind === "asset" ? "原件登记" : item.kind === "board" ? "画布位置" : item.kind} · {item.status}{item.clip ? ` · ${item.clip.trackName}` : ""}</small></div>)}</>}</div>}
      </details>
    </div>}
  </aside>;
}

export function WorkspaceAssets({variant="page",railCollapsed,onToggleRail,project,candidates,cancelledRunIds,selectedId,locatedId,onFocus,onAdopt,onOpenScript,onOpenPoster,onRefresh,onPreviewChange,ratio,onRatio,onCompose,canDictate,onToggleProjectReference,projectReferenceAssetIds,projectReferenceSourceCounts,projectReferenceSourceProjects,referenceBusy}:WorkspaceAssetsProps) {
  const {session} = useSession();
  const [snapshot,setSnapshot] = useState<LibrarySnapshot|null>(null);
  const [loading,setLoading] = useState(true);
  const [error,setError] = useState("");
  const [notice,setNotice] = useState("");
  const [kind,setKind] = useState<"all"|AssetKind>("all");
  const [media,setMedia] = useState<"all"|LibraryMedia>("all");
  const [query,setQuery] = useState("");
  const [adoption,setAdoption] = useState<"all"|"adopted"|"unadopted">("all");
  const [previewId,setPreviewId] = useState<string|null>(null);
  const [dimensions,setDimensions] = useState<Record<string,{width:number;height:number}>>({});
  const [mediaErrors,setMediaErrors] = useState<Record<string,boolean>>({});
  const [texts,setTexts] = useState<Record<string,{text:string;truncated:boolean;error?:boolean}>>({});
  const [uploads,setUploads] = useState<LibraryUpload[]>([]);
  const [progress,setProgress] = useState<LibraryUploadProgress|null>(null);
  const [uploadName,setUploadName] = useState("");
  const [uploadBusy,setUploadBusy] = useState(false);
  const [usage,setUsage] = useState<LibraryUsage|null>(null);
  const [usageBusy,setUsageBusy] = useState(false);
  const [usageError,setUsageError] = useState("");
  const [purposeBusy,setPurposeBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const resumeTarget = useRef<LibraryUpload|null>(null);
  const controller = useRef<AbortController|null>(null);
  const playing = useRef<HTMLMediaElement|null>(null);
  const alive = useRef(true);
  const scope = useRef(project.id); scope.current=project.id;
  const refreshSequence=useRef(0);
  const initializedScope=useRef<string|null>(null);
  const currentPreview=useRef(previewId);currentPreview.current=previewId;
  const assets=useMemo(()=>snapshotWorkspaceMedia(project,candidates,snapshot),[project,candidates,snapshot]);
  const statusFiltered=useMemo(()=>filterWorkspaceAssets(assets,{query,adoption}),[assets,query,adoption]);
  const available=useMemo(()=>filterWorkspaceAssets(statusFiltered,{media}),[statusFiltered,media]);
  const shown=useMemo(()=>filterWorkspaceAssets(available,{kind}),[available,kind]);
  const preview=assets.find(asset=>asset.id===previewId);
  const previewOwner=preview?.assetId?(projectReferenceSourceProjects?.[preview.assetId]??libraryAssetSourceProject(snapshot,preview.assetId)):undefined;
  const foreignPreview=!!previewOwner&&previewOwner!==project.id;
  const previewCandidate=preview?.media==="image" && preview.canFocus!==false && preview.takeId ? (candidates[preview.cardId]??[]).find(candidate=>candidate.entityId===preview.cardId&&candidate.takeId===preview.takeId):undefined;
  const versions=preview ? assets.filter(asset=>asset.cardId===preview.cardId&&asset.media===preview.media&&asset.takeId):[];
  const versionIndex=versions.findIndex(asset=>asset.id===previewId);
  const warnings=preview?workspaceAssetWarnings(preview,cancelledRunIds):[];
  const references=preview?workspaceAssetReferences(preview,assets):[];
  const previewClaim=preview?assetPixelClaim(preview,dimensions[preview.id]??null):{status:"none" as const};
  const railPreview=variant==="rail"&&!railCollapsed&&!!preview;
  const scopeId=project.id;
  useEffect(()=>{onPreviewChange?.(railPreview);},[railPreview,onPreviewChange]);
  useEffect(()=>()=>{onPreviewChange?.(false);},[onPreviewChange]);

  async function refresh(refreshHost=false) {
    const seq=++refreshSequence.current;
    setLoading(true);setError("");
    try {
      if(refreshHost) await onRefresh?.();
      const next=await loadLibrarySnapshot(scopeId);
      if(!alive.current||scope.current!==scopeId||seq!==refreshSequence.current)return;
      setSnapshot(next);setUsage(null);setMediaErrors({});
      try {
        const listing=await listLibraryUploads(scopeId,next.project.branchId);
        if(alive.current&&scope.current===scopeId&&seq===refreshSequence.current)setUploads(listing.items??[]);
      } catch { if(alive.current&&scope.current===scopeId)setError("素材已载入，上传任务暂时取不到。可以刷新重试。"); }
    } catch { if(alive.current&&scope.current===scopeId)setError("全部原件暂时取不到，当前只显示已载入的节点素材。可以刷新重试。"); }
    finally {if(alive.current&&scope.current===scopeId&&seq===refreshSequence.current)setLoading(false);}
  }
  useHelpPreservedOperation(()=>{alive.current=false;controller.current?.abort();playing.current?.pause();});
  useEffect(()=>{alive.current=true;const identity=JSON.stringify([session.user.id,session.workspace.id,project.id]);if(initializedScope.current!==identity){if(initializedScope.current){controller.current?.abort();controller.current=null;}initializedScope.current=identity;setSnapshot(null);setUploads([]);setPreviewId(null);setNotice("");setPurposeBusy(false);}if(!controller.current)setUploadBusy(false);void refresh();return()=>{playing.current?.pause();};},[project.id,session.user.id,session.workspace.id]);
  useEffect(()=>{
    setUsage(null);setUsageError("");setUsageBusy(false);
    if(!preview||preview.media!=="text"||!preview.assetId||texts[preview.id])return;
    let current=true;
    void readLibraryText(preview.assetId).then(result=>{if(current)setTexts(old=>({...old,[preview.id]:result}));},()=>{if(current)setTexts(old=>({...old,[preview.id]:{text:"文字原件暂时无法读取，可以打开原件或刷新后重试。",truncated:false,error:true}}));});
    return()=>{current=false;};
  },[previewId]);

  function openPreview(id:string|null){playing.current?.pause();setPreviewId(id);}
  function play(element:HTMLMediaElement){if(playing.current!==element)playing.current?.pause();playing.current=element;}
  function measure(id:string,image:HTMLImageElement){if(image.naturalWidth&&image.naturalHeight)setDimensions(old=>old[id]?.width===image.naturalWidth&&old[id]?.height===image.naturalHeight?old:{...old,[id]:{width:image.naturalWidth,height:image.naturalHeight}});}
  function focus(asset:WorkspaceAsset){if(asset.canFocus===false)return;openPreview(null);onFocus(asset.cardId);}
  function openEditor(asset:WorkspaceAsset){openPreview(null);if(asset.kind==="script")onOpenScript();else if(asset.kind==="poster")onOpenPoster?.(asset.cardId);}
  function clearFilters(){setKind("all");setMedia("all");setQuery("");setAdoption("all");}
  function chooseFile(task?:LibraryUpload){resumeTarget.current=task??null;input.current?.click();}
  async function upload(files:File[]){
    if(!files.length||controller.current)return;
    const task=resumeTarget.current;resumeTarget.current=null;
    const abort=new AbortController();controller.current=abort;setUploadBusy(true);setNotice("");setError("");
    try {
      const current=snapshot??await loadLibrarySnapshot(scopeId);
      for(const file of task?files.slice(0,1):files){
        if(abort.signal.aborted)throw new DOMException("paused","AbortError");
        setUploadName(file.name);
        await uploadLibraryFile({file,projectId:scopeId,branchId:current.project.branchId,session,resume:task??undefined,signal:abort.signal,onProgress:next=>{
          if(!alive.current||scope.current!==scopeId)return;
          setProgress(next);
          if(next.session)setUploads(old=>[next.session!,...old.filter(item=>item.id!==next.session!.id)]);
        }});
        if(alive.current&&scope.current===scopeId){setNotice(`已登记 ${file.name}，尚未自动采用或加入成片。`);await refresh(true);}
      }
    } catch(err){if(alive.current&&scope.current===scopeId){await refresh();setError(err instanceof DOMException&&err.name==="AbortError"?"已暂停，服务端已确认的分片会保留。重新选择原文件可以继续。":libraryError(err));}}
    finally {if(controller.current===abort)controller.current=null;if(alive.current&&scope.current===scopeId){setUploadBusy(false);setProgress(null);}}
  }
  async function cancelUpload(task:LibraryUpload){
    if(progress?.session?.id===task.id)controller.current?.abort();
    try{await cancelLibraryUpload(task.id);if(!alive.current||scope.current!==scopeId)return;setNotice("这项上传已取消，原有素材保持。");await refresh();}catch(err){if(alive.current&&scope.current===scopeId)setError(libraryError(err));}
  }
  async function finishUpload(task:LibraryUpload){try{const done=await finishLibraryUpload(task.id);if(!alive.current||scope.current!==scopeId)return;setNotice(done.state==="completed"?"原件校验通过，已登记素材。":"原件仍在校验，请刷新状态。");await refresh(true);}catch(err){if(alive.current&&scope.current===scopeId){await refresh();setError(libraryError(err));}}}
  async function showUsage(){
    if(!preview?.assetId)return;
    const id=preview.id;setUsageBusy(true);setUsageError("");
    try{const result=await loadLibraryUsage(preview.assetId);if(alive.current&&scope.current===scopeId&&id===currentPreview.current)setUsage(result);}catch{if(alive.current&&scope.current===scopeId&&id===currentPreview.current)setUsageError("使用位置暂时取不到，不能据此认定素材未被使用。");}finally{if(alive.current&&id===currentPreview.current)setUsageBusy(false);}
  }
  async function changePurpose(value:LibraryPurpose){
    if(!preview?.cardId||purposeBusy)return;
    setPurposeBusy(true);setError("");
    try{await setLibraryPurpose(session,scopeId,preview.cardId,value);if(!alive.current||scope.current!==scopeId)return;setNotice("素材用途已保存；没有改变任何生成或剪辑引用。");await refresh(true);}catch(err){if(alive.current&&scope.current===scopeId)setError(libraryError(err));}finally{if(alive.current&&scope.current===scopeId)setPurposeBusy(false);}
  }
  async function copyReference(){if(!preview?.assetId)return;try{await navigator.clipboard.writeText(JSON.stringify({assetId:preview.assetId,...(preview.takeId?{takeId:preview.takeId}:{})}));setNotice("已复制这份原件与版本的引用，没有自动修改生成输入。");}catch{setError("引用暂时无法复制，可以在来源记录中查看原件与版本ID。");}}
  const activeUploads=uploads.filter(task=>task.state==="uploading"||task.state==="checking");
  const shownKinds=(Object.keys(kindNames)as AssetKind[]).filter(value=>value===kind||assets.some(asset=>asset.kind===value));
  const purposeValue:LibraryPurpose=preview?.tags?.includes("voice")?"voice":preview?.tags?.includes("prop")?"prop":preview?.tags?.includes("blocking")?"blocking":"general";
  let emptyTitle="这里还没有素材",emptyDescription="上传图片、音频、视频或文字原件，或在画布中继续创作。";
  if(query.trim()){emptyTitle="没有找到匹配素材";emptyDescription="试试名称、文件名、描述、用途或标签中的词语。";}
  else if(adoption==="adopted"){emptyTitle=kind==="all"?"还没有已采用素材":`还没有已采用的${kindNames[kind]}`;emptyDescription="可以在全部候选中检查结果。音视频的采用仍由对应创作入口处理。";}
  else if(adoption==="unadopted"){emptyTitle="还没有未采用候选";emptyDescription="这里按真实版本的采用状态筛选，与新候选的未读提示分开。";}
  else if(media!=="all"){emptyTitle=`还没有${mediaNames[media]}素材`;}
  else if(kind!=="all"){emptyTitle=`还没有${kindNames[kind]}素材`;}

  return <section className={variant === "rail" ? `workspace-assets is-rail${railPreview ? " is-previewing" : ""}` : "workspace-assets"} aria-label="项目素材">
    <input ref={input} type="file" className="sr-only" aria-label="上传项目素材文件" accept="image/png,image/jpeg,image/gif,audio/*,video/*,text/plain,.txt,.md,.wav,.mp3,.m4a,.mp4,.mov,.webm,.ogg,.flac" multiple onChange={event=>{const files=Array.from(event.target.files??[]);event.target.value="";void upload(files);}} />
    {variant !== "rail" && <div className="workspace-assets-heading"><div><h1>项目素材</h1><p>原件、候选与使用记录，来自同一个项目</p></div><div className="workspace-assets-heading-actions"><FunctionHelp topic="project-assets" compact /><span className="workspace-assets-total">{assets.length} 项素材</span><button type="button" aria-label="刷新项目素材" disabled={loading||uploadBusy} onClick={()=>{void refresh(true);}}>{loading?<LoaderCircle size={14} className="animate-spin"/>:<RefreshCw size={14}/>}</button><button type="button" className="workspace-assets-upload" disabled={loading||uploadBusy} onClick={()=>chooseFile()}><Upload size={13}/>上传素材</button></div></div>}
    {error&&<p className="workspace-library-error" role="alert">{error}</p>}{notice&&<p className="workspace-library-notice" role="status">{notice}</p>}
    {variant === "rail" && <AssetRail assets={statusFiltered} selectedId={selectedId} locatedId={locatedId} openId={previewId} cancelledRunIds={cancelledRunIds} mediaErrors={mediaErrors} loading={loading} query={query} adoption={adoption} collapsed={railCollapsed} uploadBusy={uploadBusy} onQuery={setQuery} onAdoption={setAdoption} onOpen={openPreview} onFocus={cardId => { openPreview(null); onFocus(cardId); }} onTalk={onOpenScript} onMeasure={measure} onBroken={id => setMediaErrors(old => ({ ...old, [id]: true }))} onUpload={() => chooseFile()} onRefresh={() => { void refresh(true); }} onToggle={onToggleRail} />}
    {railPreview && preview && <RailPreview asset={preview} text={texts[preview.id]} mediaError={mediaErrors[preview.id]} references={references} size={previewClaim.status==="claim"?{width:previewClaim.width,height:previewClaim.height}:undefined} sizeLabel={previewClaim.status==="claim"?previewClaim.label:undefined} versions={versions} versionIndex={versionIndex} warnings={warnings} purposeValue={purposeValue} purposeBusy={purposeBusy} usage={usage} usageBusy={usageBusy} usageError={usageError} candidate={previewCandidate} ratio={ratio} onRatio={onRatio} onCompose={onCompose} canDictate={canDictate} onClose={() => openPreview(null)} onVersion={openPreview} onFocus={() => focus(preview)} onEdit={preview.kind === "script" || preview.kind === "poster" && onOpenPoster ? () => openEditor(preview) : undefined} onAdopt={previewCandidate && onAdopt ? () => onAdopt(previewCandidate) : undefined} onPurpose={value => { void changePurpose(value); }} onUsage={() => { void showUsage(); }} onCopy={() => { void copyReference(); }} onPlay={play} onMeasure={image => measure(preview.id, image)} onBroken={() => setMediaErrors(old => ({ ...old, [preview.id]: true }))} />}
    {(uploadBusy||activeUploads.length>0)&&<section className="workspace-library-uploads" aria-label="上传任务"><header><strong>原件上传</strong><span>已确认的分片可在刷新后继续</span></header>{uploadBusy&&progress&&<div className="workspace-upload-current"><strong>{uploadName}</strong><span>{progress.phase==="hashing"?"核对本地原件":progress.phase==="checking"?"服务端校验":"传输原件"} · {Math.floor(progress.bytes/Math.max(1,progress.total)*100)}%</span><progress value={progress.bytes} max={Math.max(1,progress.total)}/><button type="button" onClick={()=>controller.current?.abort()}>暂停传输</button></div>}{activeUploads.map(task=><div className="workspace-upload-row" key={task.id}><div><strong>{task.name}</strong><small>{uploadStateNames[task.state]} · 已确认 {Math.floor(task.receivedBytes/task.size*100)}%</small></div><button type="button" disabled={uploadBusy} onClick={()=>task.state==="checking"?void finishUpload(task):chooseFile(task)}>{task.state==="checking"?"继续校验":"继续上传"}</button><button type="button" disabled={uploadBusy} onClick={()=>{void cancelUpload(task);}}>取消</button></div>)}</section>}
    {variant !== "rail" && <><nav className="workspace-assets-media" aria-label="媒体类型">{(["all","text","image","audio","video"]as const).map(value=><button type="button" key={value} aria-pressed={media===value} onClick={()=>{setMedia(value);setKind("all");}}>{value==="all"?"全部":mediaNames[value]}<span>{value==="all"?statusFiltered.length:statusFiltered.filter(asset=>asset.media===value).length}</span></button>)}</nav>
    <div className="workspace-assets-toolbar"><div className="workspace-assets-source" role="group" aria-label="采用状态"><button type="button" aria-pressed={adoption==="all"} onClick={()=>setAdoption("all")}>全部候选</button><button type="button" aria-pressed={adoption==="adopted"} onClick={()=>setAdoption("adopted")}><Check size={13}/>已采用</button><button type="button" aria-pressed={adoption==="unadopted"} onClick={()=>setAdoption("unadopted")}>未采用</button></div><label className="workspace-assets-search"><Search size={15}/><span className="sr-only">搜索项目素材</span><input value={query} onChange={event=>setQuery(event.target.value)} placeholder="搜索名称、描述或用途"/>{query&&<button type="button" aria-label="清除搜索" onClick={()=>setQuery("")}><X size={13}/></button>}</label></div>
    <nav className="workspace-assets-filters" aria-label="素材类型"><button type="button" aria-pressed={kind==="all"} onClick={()=>setKind("all")}>全部<span>{available.length}</span></button>{shownKinds.map(value=><button type="button" key={value} aria-pressed={kind===value} onClick={()=>setKind(value)}>{kindNames[value]}<span>{available.filter(asset=>asset.kind===value).length}</span></button>)}</nav>
    {shown.length?<div className="workspace-assets-grid">{shown.map(asset=>{const Icon=kindIcons[asset.kind];const marks=workspaceAssetWarnings(asset,cancelledRunIds);const sizeClaim=assetPixelClaim(asset,dimensions[asset.id]??null);const size=sizeClaim.status==="claim"?{width:sizeClaim.width,height:sizeClaim.height}:null;return <article className={`workspace-asset-card${selectedId===asset.cardId?" is-selected":""}`} data-media={asset.media} key={asset.id}>
      {asset.media==="audio"||asset.media==="video"?<div className={`workspace-asset-playable is-${asset.media}`} data-media={asset.media}><button type="button" className="workspace-asset-media-open" aria-label={`预览${asset.title}`} onClick={()=>openPreview(asset.id)}>{asset.media==="audio"?<Music2 size={27}/>:<Video size={27}/>}<span>打开大预览</span></button>{mediaErrors[asset.id]?<p>浏览器暂时不能播放这个原件</p>:asset.media==="audio"?<audio controls preload="none" src={asset.url} aria-label={`播放${asset.title}`} onPlay={event=>play(event.currentTarget)} onError={()=>setMediaErrors(old=>({...old,[asset.id]:true}))}/>:<InlineVideo asset={asset} onPlay={play} onError={()=>setMediaErrors(old=>({...old,[asset.id]:true}))}/>}<span className={`workspace-asset-status${asset.adopted?" is-adopted":""}`}>{asset.adopted?<><Check size={11}/>已采用</>:asset.takeId?"候选":"原件"}</span><span className="workspace-playable-duration">{duration(asset.durationMs)}</span></div>:<button type="button" className={`workspace-asset-thumbnail is-${asset.media}`} aria-label={`预览${asset.title}${asset.media==="image"?asset.adopted?"，已采用":"，候选":""}`} onClick={()=>openPreview(asset.id)}>{asset.media==="text"?<div className="workspace-asset-document"><span><FileText size={17}/>{asset.kind==="script"?"剧本文稿":"文字原件"}</span><p>{asset.prompt||asset.fileName||"打开阅读原件"}</p></div>:mediaErrors[asset.id]?<div className="workspace-asset-reference-missing"><ImageOff size={22}/><span>原件暂不可读</span></div>:<img src={asset.url} alt={asset.title} loading="lazy" onLoad={event=>measure(asset.id,event.currentTarget)} onError={()=>setMediaErrors(old=>({...old,[asset.id]:true}))}/>}<span className={`workspace-asset-status${asset.adopted?" is-adopted":""}`}>{asset.adopted?<><Check size={11}/>已采用</>:asset.takeId?"候选":"原件"}</span>{marks.length>0&&<span className="workspace-asset-warnings">{marks.map(mark=><span key={mark}>{mark}</span>)}</span>}{size&&<span className="workspace-asset-size">{size.width} × {size.height}</span>}</button>}
      <div className="workspace-asset-card-info"><div><span className="workspace-asset-kind"><Icon size={12}/>{kindNames[asset.kind]}{asset.usedInClips?` · 用于 ${asset.usedInClips} 处片段`:""}</span><h2 title={asset.title}>{asset.title}</h2>{asset.media!=="text"&&<p className="workspace-asset-time">{sourceName(asset)} · {formatTime(asset.createdAt)}</p>}</div>{asset.canFocus!==false&&<button type="button" aria-label={`定位${asset.title}到画布`} title="定位画布" onClick={()=>focus(asset)}><Focus size={15}/></button>}</div>
    </article>;})}</div>:<div className="workspace-assets-empty"><LayoutGrid size={28}/><h2>{loading?"正在读取项目原件":emptyTitle}</h2><p>{emptyDescription}</p>{(query||kind!=="all"||media!=="all"||adoption!=="all")&&<button type="button" onClick={clearFilters}>查看全部素材</button>}{kind==="script"&&!query&&<button type="button" onClick={onOpenScript}>打开剧本</button>}</div>}</>}
    {uploads.some(task=>["failed","cancelled","expired"].includes(task.state))&&<details className="workspace-upload-history"><summary>已停止的上传记录</summary>{uploads.filter(task=>["failed","cancelled","expired"].includes(task.state)).map(task=><p key={task.id}>{task.name}<span>{uploadStateNames[task.state]}{task.errorCode?` · ${task.errorCode}`:""}</span></p>)}</details>}
    {variant !== "rail" && <Dialog open={!!preview} onOpenChange={open=>{if(!open)openPreview(null);}}>{preview&&<DialogContent className={`canvas-surface workspace-asset-preview${preview.media==="text"?"":" is-studio"}`} data-studio={preview.media}><DialogHeader><div className="workspace-asset-preview-kind"><span>{kindNames[preview.kind]}</span><span className={preview.adopted?"is-adopted":""}>{preview.adopted?"已采用":preview.takeId?"候选 · 尚未采用":"原件 · 未关联当前方案"}</span>{warnings.map(mark=><span className="is-old" key={mark}>{mark}</span>)}</div><div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12, paddingRight: 32 }}><DialogTitle>{preview.title}</DialogTitle><FunctionHelp topic="project-assets" compact /></div><DialogDescription>{preview.media==="text"&&!preview.assetId?"当前剧本文稿":`${sourceName(preview)} · ${formatTime(preview.createdAt)}`}{previewClaim.status==="claim"?previewClaim.descriptionSuffix:""}{preview.media==="audio"||preview.media==="video"?` · ${duration(preview.durationMs)}`:""}</DialogDescription></DialogHeader>
      <div className="workspace-asset-preview-body">
      {foreignPreview&&<p className="workspace-asset-source-note">原件所属工程 {previewOwner}。原著原件仅支持本集具体镜头的固定道具引用，不新增子工程全局参考。<a href={`#editor/${previewOwner}`}>打开原著项目</a></p>}
      {onToggleProjectReference && preview.media === "image" && preview.assetId && preview.takeId && (preview.mimeType === "image/png" || preview.mimeType === "image/jpeg") && <ProjectAssetReferenceAction asset={preview} projectId={project.id} sourceProjectId={previewOwner} count={projectReferenceSourceCounts?.[preview.cardId]} referenced={!!projectReferenceAssetIds?.includes(preview.assetId)} busy={referenceBusy} onToggle={onToggleProjectReference} />}
      {versions.length>1&&<div className="workspace-asset-version-nav" aria-label="候选切换"><button type="button" aria-label="上一个候选" disabled={versionIndex<=0} onClick={()=>openPreview(versions[versionIndex-1].id)}><ChevronLeft size={15}/></button><span>候选 {versionIndex+1} / {versions.length}</span><button type="button" aria-label="下一个候选" disabled={versionIndex>=versions.length-1} onClick={()=>openPreview(versions[versionIndex+1].id)}><ChevronRight size={15}/></button></div>}
      {preview.media==="text"?<div className="workspace-asset-preview-text">{preview.assetId?texts[preview.id]?.text??"正在读取文字原件…":preview.prompt}{texts[preview.id]?.truncated&&<p className="workspace-asset-source-note" {...excerptBodyDataProps(true)}>{excerptBodyPreviewNote("compact")}</p>}</div>:<MediaStudio readOnly={!onCompose} kind={preview.media} title={preview.title} url={preview.url} prompt={preview.sourcePrompt||preview.prompt||""} mediaError={mediaErrors[preview.id]} references={references} ratio={preview.media==="image"?ratio:undefined} onRatio={onRatio} canDictate={canDictate} onSubmit={request=>onCompose?.({...request,cardId:preview.cardId,canFocus:preview.canFocus!==false})} onPlay={play} onMeasure={image=>measure(preview.id,image)} onBroken={()=>setMediaErrors(old=>({...old,[preview.id]:true}))}/>}
      {mediaErrors[preview.id]&&<p className="workspace-asset-source-note">浏览器暂时无法读取或播放此格式，可以打开原件检查。</p>}
{preview.old&&<p className="workspace-asset-source-note">这份图片基于较早的描述生成，采用前请与当前节点核对。</p>}{preview.targetUpdated&&<p className="workspace-asset-source-note">这份候选对应的目标对象已更新，采用前请核对；候选仍被保留。</p>}{warnings.includes("取消前完成")&&<p className="workspace-asset-source-note">关联的生成任务已取消，这份候选仍被保留，采用前请检查。</p>}
      {(preview.assetId||preview.takeId)&&<section className="workspace-asset-provenance" aria-label="素材来源"><div className="workspace-asset-source-summary"><span>{sourceName(preview)}</span>{preview.size&&<span>生成请求尺寸 {preview.size.replace(/x/i," × ")}</span>}{preview.fileName&&<span>原文件 {preview.fileName}</span>}</div>{preview.purpose&&<p className="workspace-asset-source-note">已登记用途 · {preview.purpose}</p>}{preview.cardId&&<label className="workspace-library-purpose">素材用途<select aria-label="素材用途" value={purposeValue} disabled={purposeBusy} onChange={event=>{void changePurpose(event.target.value as LibraryPurpose);}}>{purposes.filter(item=>item.value==="general"||item.value==="voice"&&preview.media==="audio"||(item.value==="prop"||item.value==="blocking")&&preview.media==="image").map(item=><option value={item.value} key={item.value}>{item.name}</option>)}</select></label>}{preview.kind==="voice"&&<p className="workspace-asset-source-note">这是音色参考原件，尚未作为声音输入交给视频或配音生成。</p>}
        <h3>参考素材</h3>{references.length?<div className="workspace-asset-references">{references.map((reference,index)=><ReferenceThumbnail key={reference.assetId} reference={reference} index={index}/>)}</div>:<p className="workspace-asset-source-empty">{preview.media==="image"?"参考图来源未记录":"参考素材来源未记录"}</p>}
        {preview.assetId&&<div className="workspace-library-usages"><button type="button" disabled={usageBusy} onClick={()=>{void showUsage();}}>{usageBusy?"正在读取使用位置…":"查看实际使用位置"}</button>{usageError&&<p>{usageError}</p>}{usage&&<><p>{usage.items.length?`已读取 ${usage.items.length} 条原件、位置或依赖记录`:"本次读取未找到使用位置"}{(!usage.coverage.complete||!usage.counts.complete||usage.nextCursor)&&" · 读取范围不完整，不能认定其余位置没有引用"}</p>{usage.items.map(item=><div key={item.key}><strong>{item.project.name}{item.entity?` / ${item.entity.title}`:""}</strong><small>{item.kind==="clip"?"片段使用":item.kind==="binding"?"素材引用":item.kind==="take"?"候选版本":item.kind==="asset"?"原件登记":item.kind==="board"?"画布位置":item.kind} · {item.status}{item.clip?` · ${item.clip.trackName}`:""}</small></div>)}</>}</div>}
        <details className="workspace-asset-source-record"><summary>查看来源记录</summary><dl><dt>素材文件</dt><dd>{preview.assetId||"未记录"}</dd><dt>版本记录</dt><dd>{preview.takeId||"未记录"}</dd><dt>生成任务</dt><dd>{preview.runId||"未记录"}</dd><dt>目标版本</dt><dd>{preview.targetSnapshot?`${preview.targetSnapshot.entityId} · 第 ${preview.targetSnapshot.revision} 版`:"未记录"}</dd><dt>生成模型</dt><dd>{preview.providerModel||"未记录"}</dd><dt>生成通道</dt><dd>{preview.providerAdapter||"未记录"}</dd><dt>供应商请求</dt><dd>{preview.providerRequestId||"未记录"}</dd><dt>原件校验</dt><dd>{preview.sha256||"未记录"}</dd>{references.length>0&&<><dt>参考素材</dt><dd>{references.map(reference=><span key={reference.assetId}>{reference.assetId}</span>)}</dd></>}</dl></details></section>}
      </div>
      <div className="workspace-asset-preview-actions">{preview.canFocus!==false?<button type="button" className="workspace-asset-action" onClick={()=>focus(preview)}><Focus size={14}/>定位画布</button>:<span className="workspace-library-unmapped">素材尚未放到画布</span>}{preview.kind==="script"&&!preview.assetId||preview.kind==="poster"&&onOpenPoster?<button type="button" className="workspace-asset-action" onClick={()=>openEditor(preview)}>{preview.kind==="script"?"打开剧本":"编辑图文"}</button>:null}{preview.assetId&&<><a href={preview.url} target="_blank" rel="noreferrer">打开原件</a><button type="button" onClick={()=>{void copyReference();}}>复制素材引用</button></>}{previewCandidate&&onAdopt&&<button type="button" className="workspace-asset-adopt" disabled={preview.adopted} onClick={()=>onAdopt(previewCandidate)}>{preview.adopted?<><Check size={14}/>已采用</>:"采用这张图片"}</button>}</div>
    </DialogContent>}</Dialog>}
  </section>;
}
