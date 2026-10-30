"use client";

import { useEffect, useId, useMemo, useRef, useState, type CSSProperties, type KeyboardEvent } from "react";
import { Check, ChevronDown, ChevronLeft, ChevronRight, Grid2X2, Grid3X3, LayoutPanelLeft, LocateFixed, Plus, Search, UserRound, UserRoundPlus, X } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { FunctionHelp } from "@/components/function-help";
import type { Project } from "@/lib/studio";
import type { Candidate } from "@/lib/orafo/mapping";
import { characterLookBoundaryNote, characterLooks, filterCharacterLooks, type CharacterLook } from "@/lib/orafo/canvas-shortcuts";
import "./character-look.css";

type LookStatus = "all" | "ready" | "empty" | "linked";
type LookTab = "mine" | "official";

function Portrait({ look }: { look: CharacterLook }) {
  const [failedUrl, setFailedUrl] = useState<string | null>(null);
  return <span className="character-library-portrait">
    {look.url && failedUrl !== look.url ? <img src={look.url} alt="" loading="lazy" onError={() => setFailedUrl(look.url)} /> : <span className="character-library-missing">
      <UserRound size={38} strokeWidth={1} aria-hidden />
      <small>{look.url ? "造型图片暂时无法显示" : "等待第一张造型"}</small>
    </span>}
  </span>;
}

function EmptyPortraits() {
  return <svg className="character-library-empty-art" viewBox="0 0 220 150" fill="none" aria-hidden>
    <rect x="25" y="28" width="76" height="108" rx="15" transform="rotate(-11 25 28)" />
    <rect x="124" y="13" width="76" height="108" rx="15" transform="rotate(11 124 13)" />
    <rect className="is-front" x="70" y="12" width="80" height="120" rx="16" />
    <circle cx="110" cy="55" r="15" />
    <path d="M86 105V96C86 82.745 96.745 72 110 72S134 82.745 134 96V105M94 113H126M24 142H196" />
    <path className="is-accent" d="M172 84V104M162 94H182" />
  </svg>;
}

export function CharacterLookDialog({ open, onOpenChange, project, candidates, shotId, onFocus, onCreate, onUse }: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  project: Project;
  candidates: Record<string, Candidate[]>;
  shotId?: string;
  onFocus: (id: string) => void;
  onCreate: () => void;
  onUse: (id: string) => void;
}) {
  const instanceId = useId();
  const [tab, setTab] = useState<LookTab>("mine");
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState<LookStatus>("all");
  const [view, setView] = useState<"grid" | "gallery">("grid");
  const [density, setDensity] = useState(6);
  const [bodyWidth, setBodyWidth] = useState(1100);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [body, setBody] = useState<HTMLDivElement | null>(null);
  const returnFocus = useRef<HTMLElement | null>(null);
  const restoreFocus = useRef(true);
  const looks = useMemo(() => characterLooks(project, candidates), [project, candidates]);
  const currentShot = shotId ? project.shots.find(shot => shot.id === shotId) : undefined;
  const linked = useMemo(() => new Set(currentShot?.characters ?? []), [currentShot?.characters]);
  const visible = useMemo(() => filterCharacterLooks(looks, query).filter(look => {
    if (status === "ready") return Boolean(look.url);
    if (status === "empty") return !look.url;
    if (status === "linked" && currentShot) return linked.has(look.id);
    return true;
  }), [looks, query, status, linked, currentShot]);
  // Resolve the selection against the visible collection before any action can run.
  const selected = tab === "mine" ? visible.find(look => look.id === selectedId) ?? visible[0] : undefined;
  const selectedIndex = selected ? visible.findIndex(look => look.id === selected.id) : -1;
  const maxColumns = bodyWidth < 360 ? 2 : bodyWidth < 520 ? 3 : bodyWidth < 720 ? 4 : bodyWidth < 920 ? 6 : 8;
  const minColumns = maxColumns <= 3 ? 1 : 3;
  const columns = Math.max(minColumns, Math.min(maxColumns, density));
  const isLinked = Boolean(selected && linked.has(selected.id));

  const initializedProject = useRef<string | null>(null);
  useEffect(() => {
    if (initializedProject.current === project.id) return;
    initializedProject.current = project.id;
    setQuery("");
    setStatus("all");
    setSelectedId(null);
  }, [project.id]);

  useEffect(() => {
    if (tab === "mine") setSelectedId(selected?.id ?? null);
  }, [tab, selected?.id]);

  useEffect(() => {
    if (!currentShot && status === "linked") setStatus("all");
  }, [currentShot, status]);

  useEffect(() => {
    if (!open || !body) return;
    const element = body;
    setBodyWidth(element.clientWidth);
    const observer = new ResizeObserver(entries => setBodyWidth(entries[0]?.contentRect.width ?? element.clientWidth));
    observer.observe(element);
    return () => observer.disconnect();
  }, [open, body]);

  const galleryPosition = useRef<{ open: boolean; view: typeof view; selectedId: string | undefined; body: typeof body } | null>(null);
  useEffect(() => {
    const previous = galleryPosition.current;
    if (previous?.open === open && previous.view === view && previous.selectedId === selected?.id && previous.body === body) return;
    galleryPosition.current = { open, view, selectedId: selected?.id, body };
    if (open && view === "gallery" && body) body.scrollTop = 0;
  }, [open, view, selected?.id, body]);

  function changeTab(next: LookTab) {
    setTab(next);
  }

  function tabKeys(event: KeyboardEvent<HTMLButtonElement>) {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const next: LookTab = event.key === "Home" ? "mine" : event.key === "End" ? "official" : tab === "mine" ? "official" : "mine";
    changeTab(next);
    document.getElementById(`${instanceId}-${next}`)?.focus();
  }

  function stepSelection(direction: -1 | 1) {
    const next = visible[selectedIndex + direction];
    if (next) setSelectedId(next.id);
  }

  return <Dialog open={open} onOpenChange={onOpenChange}>
    <DialogContent className="canvas-surface character-library-dialog" showCloseButton={false}
      onKeyDown={event => event.stopPropagation()}
      onOpenAutoFocus={() => {
        returnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        restoreFocus.current = true;
      }}
      onEscapeKeyDown={() => { restoreFocus.current = true; }}
      onCloseAutoFocus={event => {
        event.preventDefault();
        if (restoreFocus.current) {
          const previous = returnFocus.current;
          const target = previous?.isConnected && previous !== document.body && previous !== document.documentElement ? previous : document.querySelector<HTMLButtonElement>('button[aria-label="角色造型"]');
          target?.focus({ preventScroll: true });
        }
      }}>
      <DialogTitle className="sr-only">角色造型</DialogTitle>
      <DialogDescription className="sr-only">浏览这个项目的真实人物与造型，选择后可定位到画布，或关联到当前镜头。</DialogDescription>
      <header className="character-library-header" style={{ flexWrap: "wrap", gap: 8 }}>
        <div className="character-library-tabs" role="tablist" aria-label="角色库">
          <button id={`${instanceId}-mine`} type="button" role="tab" aria-selected={tab === "mine"} aria-controls={`${instanceId}-panel`} tabIndex={tab === "mine" ? 0 : -1} onClick={() => changeTab("mine")} onKeyDown={tabKeys}>我的角色库 <span>{looks.length}</span></button>
          <i aria-hidden />
          <button id={`${instanceId}-official`} type="button" role="tab" aria-selected={tab === "official"} aria-controls={`${instanceId}-panel`} tabIndex={tab === "official" ? 0 : -1} onClick={() => changeTab("official")} onKeyDown={tabKeys}>官方角色库</button>
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 8 }}><FunctionHelp topic="references" compact /><button type="button" className="character-library-close" aria-label="关闭角色库" onClick={() => { restoreFocus.current = true; onOpenChange(false); }}><X size={20} strokeWidth={1.6} /></button></div>
      </header>

      <p className="character-library-boundary" role="note">{characterLookBoundaryNote()}</p>
      {tab === "mine" && <div className="character-library-tools">
        <label className="character-library-filter">
          <select aria-label="角色状态" value={status} onChange={event => setStatus(event.target.value as LookStatus)}>
            <option value="all">全部状态</option>
            <option value="ready">已有造型</option>
            <option value="empty">待补造型</option>
            <option value="linked" disabled={!currentShot}>当前镜头</option>
          </select>
          <ChevronDown size={12} aria-hidden />
        </label>
        <label className="character-library-search">
          <Search size={16} aria-hidden />
          <span className="sr-only">搜索人物</span>
          <input data-voice-ignore value={query} onChange={event => setQuery(event.target.value)} placeholder="搜索人物或造型说明" />
          {query && <button type="button" aria-label="清除人物搜索" onClick={() => setQuery("")}><X size={14} /></button>}
        </label>
        <div className="character-library-display">
          {view === "grid" && <label className="character-library-density" title={`每行 ${columns} 个角色`}>
            <Grid2X2 size={14} aria-hidden />
            <input type="range" aria-label="角色每行显示数量" aria-valuetext={`每行 ${columns} 个角色`} min={minColumns} max={maxColumns} step={1} value={columns} onChange={event => setDensity(Number(event.target.value))} />
            <Grid3X3 size={14} aria-hidden />
            <output>{columns}</output>
          </label>}
          <div className="character-library-view" role="group" aria-label="角色浏览方式">
            <button type="button" aria-label="网格浏览" aria-pressed={view === "grid"} onClick={() => setView("grid")}><Grid2X2 size={16} /></button>
            <button type="button" aria-label="大图浏览" aria-pressed={view === "gallery"} onClick={() => setView("gallery")}><LayoutPanelLeft size={16} /></button>
          </div>
        </div>
      </div>}

      <div ref={setBody} id={`${instanceId}-panel`} role="tabpanel" aria-labelledby={`${instanceId}-${tab}`} className={`character-library-body${tab === "official" ? " is-official" : ""}`} tabIndex={0}>
        {tab === "official" ? <div className="character-library-empty">
          <EmptyPortraits />
          <h3>让故事里的人，先有自己的模样</h3>
          <p>官方角色库还没有开放。<br />可以先在项目里创建人物，保存设定和造型，随时放进镜头。<br />没有跨项目角色历史。</p>
          <button className="character-library-empty-link" type="button" onClick={() => changeTab("mine")}>查看我的角色库 <ChevronRight size={14} /></button>
        </div> : visible.length === 0 ? <div className="character-library-empty">
          {looks.length === 0 ? <EmptyPortraits /> : <Search size={32} strokeWidth={1.1} aria-hidden />}
          <h3>{looks.length === 0 ? "从故事里的第一个人开始" : "没有找到匹配的角色"}</h3>
          <p>{looks.length === 0 ? "创建人物，写下设定，再为他添加一张造型。" : "换个关键词，或调整角色状态再看看。"}</p>
          {looks.length > 0 && <button className="character-library-empty-link" type="button" onClick={() => { setQuery(""); setStatus("all"); }}>清除筛选 <ChevronRight size={14} /></button>}
        </div> : <>
          <div className="character-library-section-label"><span>项目角色</span><small>{visible.length === looks.length ? `${looks.length} 位` : `${visible.length} / ${looks.length} 位`}</small></div>
          {view === "grid" ? <div className="character-library-grid" style={{ "--character-columns": columns } as CSSProperties}>
            {visible.map(look => <button type="button" className={`character-library-card${selected?.id === look.id ? " is-selected" : ""}`} key={look.id} aria-pressed={selected?.id === look.id} onClick={() => setSelectedId(look.id)}>
              <Portrait look={look} />
              <span className="character-library-card-copy"><strong title={look.title}>{look.title}</strong><small>{look.url ? "已有造型" : "待补造型"}{linked.has(look.id) ? " · 当前镜头" : look.linkedShots > 0 ? ` · ${look.linkedShots} 个镜头` : ""}</small></span>
              {selected?.id === look.id && <span className="character-library-selected-mark"><Check size={11} strokeWidth={2.2} aria-hidden /><span className="sr-only">已选中</span></span>}
            </button>)}
          </div> : selected && <div className="character-library-gallery">
            <div className="character-library-gallery-stage">
              <button type="button" className="character-library-step" aria-label="上一个角色" disabled={selectedIndex <= 0} onClick={() => stepSelection(-1)}><ChevronLeft size={21} /></button>
              <div className="character-library-gallery-portrait"><Portrait look={selected} /></div>
              <div className="character-library-gallery-copy">
                <small>{String(selectedIndex + 1).padStart(2, "0")} / {String(visible.length).padStart(2, "0")}</small>
                <h3>{selected.title}</h3>
                <p>{selected.prompt || "还没有造型说明。定位到画布，可以继续完善这个人物的设定。"}</p>
                <span>{selected.url ? "已有造型" : "待补造型"}{selected.takes > 1 ? ` · ${selected.takes} 张造型记录` : ""}</span>
                {selected.linkedShots > 0 && <span>已出现在 {selected.linkedShots} 个镜头</span>}
              </div>
              <button type="button" className="character-library-step" aria-label="下一个角色" disabled={selectedIndex >= visible.length - 1} onClick={() => stepSelection(1)}><ChevronRight size={21} /></button>
            </div>
            <div className="character-library-filmstrip" aria-label="选择角色">
              {visible.map(look => <button key={look.id} type="button" aria-pressed={selected.id === look.id} onClick={() => setSelectedId(look.id)}><strong>{look.title}</strong></button>)}
            </div>
          </div>}
        </>}
      </div>

      <footer className="character-library-footer">
        <button className="character-library-create" type="button" onClick={() => { restoreFocus.current = false; onCreate(); }}><UserRoundPlus size={17} strokeWidth={1.6} />创建新角色</button>
        {tab === "mine" && <div className="character-library-actions">
          {selected && <span className="character-library-current" title={selected.title}>{selected.title}</span>}
          <button type="button" className="character-library-locate" disabled={!selected} onClick={() => { if (selected) { restoreFocus.current = false; onFocus(selected.id); } }}><LocateFixed size={16} />定位到画布</button>
          <button type="button" className="character-library-use" disabled={!selected || !currentShot} title={!currentShot ? "先在画布上选中一个镜头" : undefined} onClick={() => { if (selected && currentShot) onUse(selected.id); }}>{isLinked ? <Check size={16} /> : <Plus size={16} />}{isLinked ? "从当前镜头拿下" : "放进当前镜头"}</button>
          {!currentShot && <small className="character-library-shot-hint">先在画布选中镜头，再关联角色</small>}
        </div>}
      </footer>
    </DialogContent>
  </Dialog>;
}
