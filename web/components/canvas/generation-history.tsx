"use client";

import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { ArrowDownUp, ArrowUpRight, AudioLines, Check, ChevronDown, Film, Grid2X2, Grid3X3, Image as ImageIcon, Layers3, LoaderCircle, Search, X } from "lucide-react";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { FunctionHelp } from "@/components/function-help";
import type { Project } from "@/lib/studio";
import type { Candidate } from "@/lib/orafo/mapping";
import { loadLibrarySnapshot, type LibrarySnapshot } from "@/lib/orafo/media-library";
import { filterWorkspaceAssets, snapshotWorkspaceMedia, type WorkspaceAsset } from "@/lib/orafo/workspace-assets";
import { generationHistoryCounts, generationHistoryGroups, type HistoryMedia, type HistoryOrder } from "@/lib/orafo/canvas-shortcuts";
import "./generation-history.css";

const mediaOptions = [
  { id: "all", label: "全部", Icon: Layers3 },
  { id: "image", label: "图片", Icon: ImageIcon },
  { id: "video", label: "视频", Icon: Film },
  { id: "audio", label: "音频", Icon: AudioLines },
] as const;

const mediaNames = { image: "图片", video: "视频", audio: "音频", text: "文本" };

function columnsFor(width: number, density: number) {
  const [minimum, maximum] = width < 540 ? [2, 4] : width < 860 ? [3, 6] : width < 1200 ? [4, 8] : [4, 12];
  return Math.round(minimum + (maximum - minimum) * density / 100);
}

function durationLabel(milliseconds?: number) {
  if (!milliseconds || !Number.isFinite(milliseconds) || milliseconds <= 0) return "";
  const seconds = Math.max(1, Math.round(milliseconds / 1000));
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

function HistoryPreview({ asset }: { asset: WorkspaceAsset }) {
  const [failedUrl, setFailedUrl] = useState<string | null>(null);
  const failed = failedUrl === asset.url;
  const duration = durationLabel(asset.durationMs);
  const canLocate = asset.canFocus !== false && Boolean(asset.cardId);

  return <span className={`generation-history-frame is-${asset.media}`}>
    {asset.media === "image" && !failed
      ? <img src={asset.url} alt="" loading="lazy" onError={() => setFailedUrl(asset.url)} />
      : asset.media === "video" && !failed
        ? <video src={asset.url} muted playsInline preload="metadata" onError={() => setFailedUrl(asset.url)} />
        : <span className="generation-history-placeholder">
          {asset.media === "audio" ? <AudioLines size={32} strokeWidth={1.3} /> : asset.media === "video" ? <Film size={30} strokeWidth={1.3} /> : <ImageIcon size={30} strokeWidth={1.3} />}
          <span>{asset.media === "audio" ? asset.title || "音频" : "预览暂不可用"}</span>
        </span>}
    {asset.adopted && <span className="generation-history-adopted" title="已采用"><Check size={12} strokeWidth={2.2} /><span className="sr-only">已采用</span></span>}
    {(asset.media === "video" || asset.media === "audio") && <span className="generation-history-media-badge">
      {asset.media === "video" ? <Film size={12} /> : <AudioLines size={12} />}
      {duration || mediaNames[asset.media]}
    </span>}
    <span className="generation-history-card-overlay">
      <strong>{asset.title || "未命名素材"}</strong>
      <span>{canLocate ? <><ArrowUpRight size={13} />定位节点</> : "未挂到画布节点"}</span>
    </span>
  </span>;
}

export function GenerationHistoryDialog({ open, onOpenChange, project, candidates, onOpenAsset, onOpenRun }: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  project: Project;
  candidates: Record<string, Candidate[]>;
  onOpenAsset: (asset: WorkspaceAsset) => void;
  onOpenRun?: (runId: string, takeId?: string) => void;
}) {
  const [media, setMedia] = useState<HistoryMedia>("all");
  const [order, setOrder] = useState<HistoryOrder>("desc");
  const [density, setDensity] = useState(62);
  const [query, setQuery] = useState("");
  const [adoptedOnly, setAdoptedOnly] = useState(false);
  const [library, setLibrary] = useState<{ projectId: string; snapshot: LibrarySnapshot } | null>(null);
  const [loading, setLoading] = useState(false);
  const [libraryMiss, setLibraryMiss] = useState(false);
  const [retry, setRetry] = useState(0);
  const [container, setContainer] = useState<HTMLDivElement | null>(null);
  const [containerWidth, setContainerWidth] = useState(1440);
  const [previewId, setPreviewId] = useState<string | null>(null);
  useEffect(() => { setPreviewId(null); }, [open, project.id]);
  const locating = useRef(false);

  useEffect(() => {
    if (!open) return;
    let alive = true;
    const projectId = project.id;
    setLoading(true);
    setLibraryMiss(false);
    void loadLibrarySnapshot(projectId).then(snapshot => {
      if (!alive) return;
      if (snapshot.project.id !== projectId) {
        setLibrary(null);
        setLibraryMiss(true);
        return;
      }
      setLibrary({ projectId, snapshot });
    }, () => {
      if (alive) { setLibrary(null); setLibraryMiss(true); }
    }).finally(() => { if (alive) setLoading(false); });
    return () => { alive = false; };
  }, [open, project.id, retry]);

  useEffect(() => {
    if (!container || !open) return;
    const measure = () => setContainerWidth(container.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(container);
    return () => observer.disconnect();
  }, [container, open]);

  const snapshot = library?.projectId === project.id ? library.snapshot : null;
  const assets = useMemo(() => snapshotWorkspaceMedia(project, candidates, snapshot), [project, candidates, snapshot]);
  const previewAsset = assets.find(asset => asset.id === previewId);
  const total = generationHistoryCounts(assets).all;
  const filtered = useMemo(() => filterWorkspaceAssets(assets, { query, adoptedOnly }), [assets, query, adoptedOnly]);
  const counts = generationHistoryCounts(filtered);
  const groups = generationHistoryGroups(filtered, media, order);
  const visibleCount = counts[media];
  const columns = columnsFor(containerWidth, density);
  const hasFilters = Boolean(query.trim() || adoptedOnly || media !== "all");

  function clearFilters() {
    setMedia("all");
    setQuery("");
    setAdoptedOnly(false);
  }

  return <Dialog open={open} onOpenChange={onOpenChange}>
    <DialogContent className="canvas-surface generation-history-dialog" showCloseButton={false}
      onOpenAutoFocus={() => { locating.current = false; }}
      onCloseAutoFocus={event => {
        event.preventDefault();
        if (!locating.current) document.querySelector<HTMLButtonElement>('button[aria-label="生成历史"]')?.focus({ preventScroll: true });
        locating.current = false;
      }}
      onKeyDown={event => event.stopPropagation()}>
      <div className="generation-history-header">
        <div style={{ display: "flex", alignItems: "center", gap: 12 }}><DialogTitle className="generation-history-title">生成历史</DialogTitle><FunctionHelp topic="history" compact /></div>
        <label className="generation-history-density" title={`网格密度，每行 ${columns} 项`}>
          <Grid2X2 size={16} aria-hidden />
          <span className="sr-only">网格密度</span>
          <input aria-label="网格密度" aria-valuetext={`每行 ${columns} 项`} type="range" min={0} max={100} step={1} value={density} onChange={event => setDensity(Number(event.target.value))} />
          <Grid3X3 size={16} aria-hidden />
        </label>
        <DialogClose asChild><button type="button" className="generation-history-close" aria-label="关闭生成历史"><X size={21} strokeWidth={1.5} /></button></DialogClose>
      </div>
      <DialogDescription className="sr-only">当前项目的图片、视频和音频记录。可调整网格密度、按媒体筛选或搜索。已挂节点的素材可点击定位；未挂节点的记录仍可在此回看，有原任务入口时可另行查看。</DialogDescription>
      <div className="generation-history-toolbar">
        <span className="generation-history-scope">本画布</span>
        <div className="generation-history-media" role="group" aria-label="媒体类型">
          {mediaOptions.map(({ id, label, Icon }) => <button type="button" key={id} aria-pressed={media === id} onClick={() => setMedia(id)}>
            <Icon size={14} aria-hidden /><span>{label}</span><small>{counts[id]}</small>
          </button>)}
        </div>
        <label className="generation-history-search">
          <Search size={15} aria-hidden />
          <input data-voice-ignore aria-label="搜索生成记录" value={query} onChange={event => setQuery(event.target.value)} placeholder="搜索名称或提示词" />
        </label>
        <button type="button" className="generation-history-adoption" aria-pressed={adoptedOnly} onClick={() => setAdoptedOnly(value => !value)}><Check size={15} />仅已采用</button>
        <label className="generation-history-sort">
          <ArrowDownUp size={15} aria-hidden />
          <select aria-label="时间排序" value={order} onChange={event => setOrder(event.target.value as HistoryOrder)}>
            <option value="desc">时间倒序</option>
            <option value="asc">时间正序</option>
          </select>
          <ChevronDown size={12} aria-hidden />
        </label>
      </div>
      {libraryMiss && <div className="generation-history-notice" role="status"><span>原件库暂时没有读出来，先显示画布上已有的素材。</span><button type="button" disabled={loading} onClick={() => setRetry(value => value + 1)}>{loading ? "读取中" : "重新读取"}</button></div>}
      {previewAsset && <section className="generation-history-preview" aria-label="未挂载素材预览"><header><strong>{previewAsset.title || '未命名素材'}</strong><button type="button" onClick={() => setPreviewId(null)}>关闭预览</button></header>{previewAsset.media === 'video' ? <video src={previewAsset.url} controls playsInline preload="metadata" /> : previewAsset.media === 'audio' ? <audio src={previewAsset.url} controls preload="metadata" /> : <HistoryPreview asset={previewAsset} />}<p>此素材未挂到当前画布节点，预览不会采用或新建节点。</p></section>}
      <div ref={setContainer} className="generation-history-body" tabIndex={0} aria-label="生成记录" aria-busy={loading} style={{ "--history-columns": columns } as CSSProperties}>
        {loading && !total ? <div className="generation-history-empty" role="status"><LoaderCircle size={28} className="generation-history-spinner" /><strong>正在读取生成记录</strong><p>本画布的图片、视频和音频会显示在这里。</p></div>
          : groups.length === 0 ? <div className="generation-history-empty">
            <span className="generation-history-empty-icon">{hasFilters ? <Search size={28} strokeWidth={1.3} /> : <ImageIcon size={30} strokeWidth={1.3} />}</span>
            <strong>{hasFilters ? "没有找到匹配的素材" : "还没有生成记录"}</strong>
            <p>{hasFilters ? "换个关键词，或看看其他类型的素材。" : "在画布里生成或上传图片、视频和音频后，可以在这里回看。"}</p>
            {hasFilters && <button type="button" className="generation-history-reset" onClick={clearFilters}>清除筛选</button>}
          </div>
            : groups.map(group => <section className="generation-history-group" key={group.date} aria-label={group.date}>
              <h3><span>{group.date}</span><small>{group.items.length} 项</small></h3>
              <div className="generation-history-grid">
                {group.items.map(asset => <div className="generation-history-entry" key={asset.id}><button type="button" className="generation-history-card"
                  aria-label={`${asset.title || "未命名素材"} · ${mediaNames[asset.media]}${asset.adopted ? " · 已采用" : ""}${asset.canFocus !== false && asset.cardId ? " · 定位画布节点" : " · 未挂到画布节点"}`}
                  title={`${asset.title || "未命名素材"} · ${mediaNames[asset.media]}`}
                  onClick={() => { locating.current = asset.canFocus !== false && Boolean(asset.cardId); if (locating.current) onOpenAsset(asset); else setPreviewId(asset.id); }}>
                  <HistoryPreview asset={asset} />
                </button>{asset.runId && asset.takeId && onOpenRun && <button type="button" className="generation-history-trace" data-trace-run={asset.runId} data-trace-take={asset.takeId} onClick={() => onOpenRun(asset.runId!, asset.takeId)}>查看原任务去向</button>}</div>)}
              </div>
            </section>)}
      </div>
      <div className="generation-history-footer"><span>{hasFilters ? `显示 ${visibleCount} / ${total} 项` : `共 ${total} 项`}<i />仅本画布</span><span>{loading && total > 0 ? "正在更新记录…" : "有节点的素材可定位；未挂载素材可预览或查看原任务"}</span></div>
    </DialogContent>
  </Dialog>;
}
