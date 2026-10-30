"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { AlertTriangle, AudioLines, Video, ScrollText, Storyboard, FileText, Image as ImageIcon, MapPin, Play, Search, Trash2, UserRound } from "./canvas-icons";
import type { Project } from "@/lib/studio";
import { collectGraph, displayTitle } from "@/lib/studio";
import { hiddenBlankShot, scriptCardVisible } from "@/lib/orafo/canvas-start";
import { nodeOnCanvas } from "@/lib/orafo/canvas-boards";
import type { Candidate } from "@/lib/orafo/mapping";
import { loadLibrarySnapshot, type LibrarySnapshot } from "@/lib/orafo/media-library";
import { filterWorkspaceAssets, snapshotWorkspaceMedia, workspaceAssetWarnings, type WorkspaceAsset } from "@/lib/orafo/workspace-assets";
import "./canvas-asset-drawer.css";

type BoardKind = "script" | "character" | "scene" | "shot" | "poster";
type BoardFilter = "all" | BoardKind;
type AssetFilter = "all" | WorkspaceAsset["media"];

const boardNames: Record<BoardKind, string> = { script: "剧本", character: "角色", scene: "场景", shot: "分镜", poster: "图文" };
const mediaNames: Record<WorkspaceAsset["media"], string> = { image: "图片", video: "视频", audio: "音频", text: "文本" };
const boardIcons = { script: ScrollText, character: UserRound, scene: MapPin, shot: Storyboard, poster: ImageIcon };
const mediaIcons = { image: ImageIcon, video: Video, audio: AudioLines, text: FileText };

function Thumb({ url, media, icon: Icon }: { url?: string; media?: WorkspaceAsset["media"]; icon: typeof FileText }) {
  const [failed, setFailed] = useState(false);
  const visual = !!url && !failed && (media === "image" || media === "video" || !media);
  return <span className="canvas-asset-thumb">
    {visual && media === "video" ? <video muted playsInline preload="metadata" src={url} onError={() => setFailed(true)} /> : visual ? <img src={url} alt="" onError={() => setFailed(true)} /> : <Icon size={16} />}
    {media === "video" && <Play size={11} className="canvas-asset-play" fill="currentColor" />}
  </span>;
}

export function CanvasAssetDrawer({ open, project, candidates, selectedId, selectedIds, canvasStart, queryFocus = 0, onClose, onFocus, onDelete, onCopy, onPaste, canPaste, onDeleteSelected, onOpenLibrary, onInspect }: {
  open: boolean;
  project: Project;
  candidates: Record<string, Candidate[]>;
  selectedId: string;
  selectedIds?: string[];
  canvasStart: boolean;
  queryFocus?: number;
  onClose: () => void;
  onFocus: (id: string) => void;
  onDelete?: (id: string) => void;
  onCopy?: () => void;
  onPaste?: () => void;
  canPaste?: boolean;
  onDeleteSelected?: () => void;
  onOpenLibrary: () => void;
  onInspect?: () => void;
}) {
  const [tab, setTab] = useState<"board" | "assets">("board");
  const [query, setQuery] = useState("");
  const [boardFilter, setBoardFilter] = useState<BoardFilter>("all");
  const [assetFilter, setAssetFilter] = useState<AssetFilter>("all");
  const [snapshot, setSnapshot] = useState<LibrarySnapshot | null>(null);
  const [loading, setLoading] = useState(false);
  const [libraryMiss, setLibraryMiss] = useState(false);
  const searchRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      event.stopPropagation();
      onClose();
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [open, onClose]);

  useEffect(() => {
    if (!open || !queryFocus) return;
    setTab("board");
    searchRef.current?.focus();
  }, [open, queryFocus]);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    setLoading(true);
    setLibraryMiss(false);
    void loadLibrarySnapshot(project.id).then(next => {
      if (alive) setSnapshot(next);
    }, () => {
      if (alive) { setSnapshot(null); setLibraryMiss(true); }
    }).finally(() => {
      if (alive) setLoading(false);
    });
    return () => { alive = false; };
  }, [open, project.id]);

  const assets = useMemo(() => snapshotWorkspaceMedia(project, candidates, snapshot), [project, candidates, snapshot]);
  const board = useMemo(() => {
    if (canvasStart) return [];
    const posters = new Set(project.shots.filter(shot => shot.kind === "poster").map(shot => shot.id));
    return collectGraph(project).filter(node => {
      if (node.kind === "script") return scriptCardVisible(project) && nodeOnCanvas(project, node.id);
      const shot = project.shots.find(item => item.id === node.id);
      if (shot && hiddenBlankShot(project, shot)) return false;
      return nodeOnCanvas(project, node.id);
    }).map(node => {
      const kind: BoardKind = posters.has(node.id) ? "poster" : node.kind;
      const cover = assets.find(asset => asset.cardId === node.id && (asset.media === "image" || asset.media === "video") && asset.adopted)
        ?? assets.find(asset => asset.cardId === node.id && (asset.media === "image" || asset.media === "video"));
      return {
        id: node.id,
        title: displayTitle(node.title) || "未命名",
        kind,
        url: cover?.url || node.image,
        media: cover?.media ?? (node.image ? "image" as const : undefined),
      };
    });
  }, [assets, canvasStart, project]);

  if (!open) return null;

  const needle = query.trim().toLocaleLowerCase();
  const picked = new Set(selectedIds?.length ? selectedIds : [selectedId]);
  const pickedBoard = board.filter(item => picked.has(item.id) && item.kind !== "script");
  const boardRows = board.filter(item => (boardFilter === "all" || item.kind === boardFilter) && (!needle || item.title.toLocaleLowerCase().includes(needle)));
  const assetRows = filterWorkspaceAssets(assets, { query, media: assetFilter === "all" ? "all" : assetFilter });
  const boardEmpty = needle ? "没有找到匹配的节点" : boardFilter === "all" ? "画布上还没有节点" : `还没有${boardNames[boardFilter]}`;
  const assetEmpty = needle ? "没有找到匹配的素材" : assetFilter === "all" ? "还没有素材" : `还没有${mediaNames[assetFilter]}`;
  const hasFilters = Boolean(needle || boardFilter !== "all" || assetFilter !== "all");
  const clearFilters = () => { setQuery(""); setBoardFilter("all"); setAssetFilter("all"); };

  return <aside className="canvas-asset-drawer" aria-label="资产管理">
    <div className="canvas-asset-tabs" role="tablist" aria-label="资产管理分类">
      <button type="button" role="tab" aria-selected={tab === "board"} onClick={() => setTab("board")}>画布</button>
      <button type="button" role="tab" aria-selected={tab === "assets"} onClick={() => setTab("assets")}>资产</button>
    </div>
    <label className="canvas-asset-search">
      <Search size={14} />
      <span className="sr-only">搜索{tab === "board" ? "画布节点" : "项目素材"}</span>
      <input ref={searchRef} data-voice-ignore value={query} onChange={event => setQuery(event.target.value)} placeholder="搜索" />
    </label>
    {tab === "board" ? <select className="canvas-asset-filter" aria-label="节点类型" value={boardFilter} onChange={event => setBoardFilter(event.target.value as BoardFilter)}>
      <option value="all">全部节点</option>
      {(Object.keys(boardNames) as BoardKind[]).map(kind => <option key={kind} value={kind}>{boardNames[kind]}</option>)}
    </select> : <select className="canvas-asset-filter" aria-label="素材类型" value={assetFilter} onChange={event => setAssetFilter(event.target.value as AssetFilter)}>
      <option value="all">全部素材</option>
      {(Object.keys(mediaNames) as WorkspaceAsset["media"][]).map(media => <option key={media} value={media}>{mediaNames[media]}</option>)}
    </select>}
    <div className="canvas-asset-list" role="listbox" aria-label={tab === "board" ? "画布节点" : "项目素材"}>
      {tab === "board" && (boardRows.length ? boardRows.map(item => {
        const Icon = boardIcons[item.kind];
        return <div role="option" aria-selected={picked.has(item.id)} className={`canvas-asset-row${picked.has(item.id) ? " is-selected" : ""}`} key={item.id}>
          <button type="button" className="canvas-asset-open" onClick={() => onFocus(item.id)}>
            <Thumb url={item.url} media={item.media} icon={Icon} />
            <span className="canvas-asset-copy"><strong>{item.title}</strong><small>{boardNames[item.kind]}</small></span>
          </button>
          {item.kind !== "script" && <button type="button" className="canvas-asset-delete" aria-label={`删除${item.title}`} title={`删除${item.title}`} onClick={() => onDelete?.(item.id)}><Trash2 size={14} /></button>}
        </div>;
      }) : <div className="canvas-asset-empty"><p>{boardEmpty}</p>{hasFilters && <button type="button" onClick={clearFilters}>清除筛选</button>}</div>)}
      {tab === "assets" && <>
        {libraryMiss && <p className="canvas-asset-note">原件库暂时读不到，先显示画布上已有的素材。</p>}
        {loading && !assetRows.length ? <p className="canvas-asset-empty">正在读取素材</p> : assetRows.length ? assetRows.map(asset => {
          const warnings = workspaceAssetWarnings(asset);
          const Icon = mediaIcons[asset.media];
          const placed = asset.canFocus !== false && !!asset.cardId;
          return <button type="button" role="option" aria-selected={placed && selectedId === asset.cardId} className={placed && selectedId === asset.cardId ? "is-selected" : ""} key={asset.id} disabled={!placed} title={placed ? `定位${asset.title}` : "这份素材还没放到画布上"} onClick={() => onFocus(asset.cardId)}>
            <Thumb url={asset.media === "audio" || asset.media === "text" ? undefined : asset.url} media={asset.media} icon={Icon} />
            <span className="canvas-asset-copy"><strong>{asset.title || "未命名素材"}</strong><small>{mediaNames[asset.media]}{asset.adopted ? " · 已采用" : ""}</small></span>
            {warnings.length > 0 && <AlertTriangle size={13} className="canvas-asset-warn" aria-label={warnings.join("、")} />}
          </button>;
        }) : <div className="canvas-asset-empty"><p>{assetEmpty}</p>{hasFilters && <button type="button" onClick={clearFilters}>清除筛选</button>}</div>}
      </>}
    </div>
    <div className="canvas-asset-foot">
      {tab === "board" && pickedBoard.length > 0 && onCopy && <button type="button" onClick={onCopy}>{pickedBoard.length > 1 ? `复制选中的 ${pickedBoard.length} 个` : "复制"}</button>}
      {tab === "board" && canPaste && onPaste && <button type="button" onClick={onPaste}>粘贴</button>}
      {tab === "board" && pickedBoard.length > 1 && onDeleteSelected && <button type="button" className="is-danger" onClick={onDeleteSelected}>删除选中的 {pickedBoard.length} 个</button>}
      {onInspect && <button type="button" onClick={onInspect} title="打开工程素材库查看原件与使用位置">打开素材库</button>}
      {tab === "assets" && <button type="button" onClick={onOpenLibrary}>打开素材库</button>}
    </div>
  </aside>;
}
