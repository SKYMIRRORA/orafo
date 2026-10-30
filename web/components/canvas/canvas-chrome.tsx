"use client";

import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Arrange, Assets, Modules, SmartEdit, AudioLines, BookOpen, ChevronDown, ChevronRight, CircleHelp, Clapperboard, Copy, Download, Film, FolderOpen, Hand, History, Image as ImageIcon, Keyboard, Layers, Maximize2, Minus, MoreHorizontal, MousePointer2, Play, Plus, Redo2, Scissors, ScrollText, Search, Settings2, Sparkles, SquarePlay, Trash2, Type, Undo2, Upload, X } from './canvas-icons';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { Kbd } from '@/components/ui/kbd';
import { useFunctionHelp } from '@/components/function-help';

function Tool({ label, hint, active, onClick, children }: { label: string; hint?: string; active?: boolean; onClick: () => void; children: ReactNode }) {
 return (
  <Tooltip delayDuration={180}>
   <TooltipTrigger asChild>
    <button aria-label={label} aria-pressed={active} className={active ? 'selected-tool' : ''} onClick={onClick}>{children}</button>
   </TooltipTrigger>
   <TooltipContent side="top" sideOffset={12} className="canvas-tooltip">{label}{hint && <Kbd>{hint}</Kbd>}</TooltipContent>
  </Tooltip>
 );
}

export function CanvasProjectBar({ title, onBack, onHome, onCreate, onDelete, onTitle, onSettings, onModules, onArrange, onUndo, onRedo, canUndo, canRedo, onGenerateEmpty, onHelp, onTutorial, onImport, onArchiveImport, onExport }: { title: string; onBack: () => void; onHome?: () => void; onCreate?: () => void; onDelete?: () => void; onTitle: (value: string) => void; onSettings: () => void; onModules: () => void; onArrange: () => void; onUndo: () => void; onRedo: () => void; canUndo: boolean; canRedo: boolean; onGenerateEmpty: () => void; onHelp: () => void; onTutorial: () => void; onImport: () => void; onArchiveImport?: () => void; onExport: () => void }) {
 const openTutorial = useFunctionHelp('canvas', onTutorial);
 const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad|iPod/.test(navigator.platform);
 return (
  <header className="canvas-project-bar">
   <DropdownMenu>
    <DropdownMenuTrigger className="canvas-home-button" aria-label="项目菜单">
     <svg className="canvas-home-mark" width="16" height="16" viewBox="0 0 28 28" fill="none" aria-hidden="true"><path d="M12 3 2 14l10 11 10-11L12 3Z" stroke="currentColor" strokeWidth="2.2"/><path d="M16 3 6 14l10 11 10-11L16 3Z" stroke="currentColor" strokeWidth="2.2"/></svg>
     <ChevronDown className="canvas-home-chevron" size={12} />
    </DropdownMenuTrigger>
    <DropdownMenuContent align="start" sideOffset={8} className="canvas-menu canvas-home-menu">
     <DropdownMenuItem onSelect={onHome ?? onBack}>回到主页</DropdownMenuItem>
     <DropdownMenuItem onSelect={onBack}>全部项目</DropdownMenuItem>
     <DropdownMenuSeparator />
     <DropdownMenuItem disabled={!onCreate} onSelect={() => onCreate?.()}>创建新项目</DropdownMenuItem>
     <DropdownMenuSeparator />
     <DropdownMenuItem disabled={!onDelete} onSelect={() => onDelete?.()}>删除项目</DropdownMenuItem>
    </DropdownMenuContent>
   </DropdownMenu>
   <nav className="canvas-nav-crumb" aria-label="当前位置">
    <button type="button" className="canvas-nav-crumb-link" onClick={onHome ?? onBack}>创作空间</button>
    <ChevronRight size={12} aria-hidden="true" />
    <button type="button" className="canvas-nav-crumb-link" onClick={onBack}>全部项目</button>
    <ChevronRight size={12} aria-hidden="true" />
   </nav>
   <span className="bar-divider" />
   <input aria-label="项目名称" value={title} maxLength={60} onChange={event => onTitle(event.target.value)} onBlur={() => { if (!title.trim()) onTitle('未命名项目'); }} />
   <button type="button" className="canvas-icon" disabled={!canUndo} aria-label="撤销" onClick={onUndo}><Undo2 size={14} /></button>
   <button type="button" className="canvas-icon" disabled={!canRedo} aria-label="重做" onClick={onRedo}><Redo2 size={14} /></button>
   <DropdownMenu>
    <DropdownMenuTrigger className="canvas-more" aria-label="项目更多操作"><MoreHorizontal size={16} /></DropdownMenuTrigger>
    <DropdownMenuContent align="start" className="canvas-menu canvas-chrome-menu">
     <DropdownMenuItem onSelect={onSettings}><Settings2 />设置</DropdownMenuItem>
     <DropdownMenuItem onSelect={onModules}><Modules />制作</DropdownMenuItem>
     <DropdownMenuItem onSelect={onArrange}><Arrange />整理</DropdownMenuItem>
     <DropdownMenuItem onSelect={onGenerateEmpty}><Sparkles />生成空画面</DropdownMenuItem>
     <DropdownMenuItem onSelect={onHelp}><Keyboard />快捷键<Kbd>?</Kbd></DropdownMenuItem>
     <DropdownMenuItem aria-label="查看创作帮助" onSelect={openTutorial}><BookOpen />使用教程</DropdownMenuItem>
     <DropdownMenuSeparator />
     <DropdownMenuItem disabled={!canUndo} onSelect={onUndo}><Undo2 />撤销<Kbd>{mac ? '⌘Z' : 'Ctrl+Z'}</Kbd></DropdownMenuItem>
     <DropdownMenuItem disabled={!canRedo} onSelect={onRedo}><Redo2 />重做<Kbd>{mac ? '⇧⌘Z' : 'Ctrl+Shift+Z'}</Kbd></DropdownMenuItem>
     <DropdownMenuSeparator />
     {onArchiveImport && <DropdownMenuItem onSelect={onArchiveImport}><FolderOpen />导入完整工程</DropdownMenuItem>}<DropdownMenuItem onSelect={onImport}><FolderOpen />导入 JSON 草稿</DropdownMenuItem>
     <DropdownMenuItem onSelect={onExport}><Download />导出 JSON 草稿</DropdownMenuItem>
    </DropdownMenuContent>
   </DropdownMenu>
  </header>
 );
}

export function CanvasBoardSwitch({ boards, activeId, onSelect, onAdd, onRename, onDelete }: {
 boards: { id: string; name: string }[];
 activeId: string;
 onSelect: (id: string) => void;
 onAdd: () => void;
 onRename?: (id: string, name: string) => void;
 onDelete?: (id: string) => void;
}) {
 const active = boards.find(board => board.id === activeId) ?? boards[0];
 const [renamingId, setRenamingId] = useState<string | null>(null);
 const [draftName, setDraftName] = useState('');
 const commitRename = () => {
  if (!renamingId || !onRename) { setRenamingId(null); return; }
  const next = draftName.trim();
  if (!next) { setRenamingId(null); return; }
  onRename(renamingId, next);
  setRenamingId(null);
 };
 return <DropdownMenu onOpenChange={open => { if (!open) setRenamingId(null); }}>
  <DropdownMenuTrigger className="canvas-board-switch" aria-label={`当前画布，${active?.name ?? '画布 1'}`}><Layers size={14} /><span>{active?.name ?? '画布 1'}</span><ChevronDown size={14} /></DropdownMenuTrigger>
  <DropdownMenuContent align="start" className="canvas-menu canvas-chrome-menu canvas-board-menu">
   {boards.map(board => renamingId === board.id ? (
    <div key={board.id} className="canvas-board-rename" role="menuitem" onKeyDown={event => event.stopPropagation()}>
     <input
      aria-label="画布名称"
      value={draftName}
      maxLength={40}
      autoFocus
      onChange={event => setDraftName(event.target.value)}
      onKeyDown={event => {
       event.stopPropagation();
       if (event.key === 'Enter') { event.preventDefault(); commitRename(); }
       if (event.key === 'Escape') { event.preventDefault(); setRenamingId(null); }
      }}
      onBlur={commitRename}
     />
    </div>
   ) : (
    <DropdownMenuItem
     key={board.id}
     className="canvas-board-item"
     onSelect={event => {
      if (renamingId) { event.preventDefault(); return; }
      onSelect(board.id);
     }}
    >
     <span className="canvas-board-item-name">{board.name}</span>
     {onRename && <button
      type="button"
      className="canvas-board-item-action"
      aria-label={`重命名 ${board.name}`}
      title="重命名"
      onClick={event => {
       event.preventDefault();
       event.stopPropagation();
       setRenamingId(board.id);
       setDraftName(board.name);
      }}
      onPointerDown={event => event.stopPropagation()}
     >改名</button>}
     {onDelete && boards.length > 1 && <button
      type="button"
      className="canvas-board-item-action is-danger"
      aria-label={`删除 ${board.name}`}
      title="删除"
      onClick={event => {
       event.preventDefault();
       event.stopPropagation();
       if (!window.confirm(`删除画布「${board.name}」？该画布上的节点会留在其余画布中。`)) return;
       onDelete(board.id);
      }}
      onPointerDown={event => event.stopPropagation()}
     ><Trash2 size={13} /></button>}
    </DropdownMenuItem>
   ))}
   <DropdownMenuSeparator />
   <DropdownMenuItem onSelect={onAdd}><Plus size={14} />添加画布</DropdownMenuItem>
  </DropdownMenuContent>
 </DropdownMenu>;
}

export function CanvasHelpMenu({ onTutorial, onShortcuts, onActivity }: { onTutorial: () => void; onShortcuts: () => void; onActivity?: () => void }) {
 const openTutorial = useFunctionHelp('canvas', onTutorial);
 return <DropdownMenu>
  <DropdownMenuTrigger asChild><button type="button" aria-label="帮助与教程" title="帮助与教程"><CircleHelp size={16} /></button></DropdownMenuTrigger>
  <DropdownMenuContent side="top" align="end" sideOffset={12} className="canvas-menu canvas-help-menu canvas-chrome-menu">
   <DropdownMenuItem aria-label="查看创作帮助" onSelect={openTutorial}><BookOpen />使用教程</DropdownMenuItem>
   <DropdownMenuItem onSelect={onShortcuts}><Keyboard />画布快捷键<Kbd>?</Kbd></DropdownMenuItem>
   {onActivity && <><DropdownMenuSeparator /><DropdownMenuItem onSelect={onActivity}><History />创作记录</DropdownMenuItem></>}
  </DropdownMenuContent>
 </DropdownMenu>;
}

export function CanvasTopActions({ progress, onPreview, onExport }: { progress?: ReactNode; onPreview: () => void; onExport: () => void }) {
 return (
  <div className="canvas-top-actions" onFocusCapture={event => {
   const rail = event.currentTarget, target = event.target;
   if (!(target instanceof HTMLElement)) return;
   const reveal = () => {
    if (!rail.isConnected || !target.isConnected || document.activeElement !== target || !rail.contains(target) || rail.scrollWidth <= rail.clientWidth) return;
    const frame = rail.getBoundingClientRect(), control = target.getBoundingClientRect();
    if (!frame.width || !control.width) return;
    const left = frame.left + rail.clientLeft, right = left + rail.clientWidth;
    if (control.left < left) rail.scrollLeft += control.left - left - 4;
    else if (control.right > right) rail.scrollLeft += control.right - right + 4;
   };
   reveal();
   // Native focus scrolling may finish after focusin. Keep its target fully
   // inside this rail without scrolling the surrounding project or page.
   queueMicrotask(reveal);
  }}>
   {progress}
   <Tooltip delayDuration={180}><TooltipTrigger asChild><button className="canvas-preview" onClick={onPreview}><Play size={14} />预览</button></TooltipTrigger><TooltipContent>预览分镜</TooltipContent></Tooltip>
   <Tooltip delayDuration={180}><TooltipTrigger asChild><button className="canvas-export" aria-label="导出" onClick={onExport}><Download size={15} /><span>导出</span></button></TooltipTrigger><TooltipContent>导出项目备份</TooltipContent></Tooltip>
  </div>
 );
}

export type CanvasAddAction = 'text' | 'image' | 'video' | 'edit' | 'director' | 'frames' | 'audio' | 'sticker' | 'font' | 'scene' | 'script' | 'script-original' | 'script-adapt' | 'library' | 'assets' | 'upload' | 'history';

export function CanvasAddMenu({ onPick, onClose }: { onPick: (action: CanvasAddAction) => void; onClose: () => void }) {
 const [query, setQuery] = useState('');
 const [searching, setSearching] = useState(false);
 const [section, setSection] = useState<'script' | 'library' | null>(null);
 const q = query.trim();
 const show = (label: string) => !q || label.includes(q);
 useEffect(() => {
  const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') onClose(); };
  window.addEventListener('keydown', onKey);
  return () => window.removeEventListener('keydown', onKey);
 }, [onClose]);
 const item = (action: CanvasAddAction, label: string, Icon: typeof Type, badge?: 'beta' | 'new' | 'sd') => show(label) ? <button type="button" role="menuitem" key={action} onClick={() => onPick(action)}><Icon size={18} strokeWidth={1.6} /><span>{label}</span>{badge === 'beta' && <em className="is-beta">Beta</em>}{badge === 'new' && <em className="is-new">NEW</em>}{badge === 'sd' && <em className="is-model"><i aria-hidden="true" />SD 2.5</em>}</button> : null;
 const scriptOpen = section === 'script' || (!!q && ['打开剧本', '剧本原创', '故事改编'].some(label => label.includes(q)));
 const libraryOpen = section === 'library' || (!!q && ['打开素材库', '画布资产'].some(label => label.includes(q)));
 return <div className="canvas-add-menu" role="menu" aria-label="添加节点">
  <header>
   {searching ? <input aria-label="搜索节点" placeholder="搜索节点" value={query} autoFocus onChange={event => setQuery(event.target.value)} onKeyDown={event => event.stopPropagation()} /> : <strong>添加节点</strong>}
   <button type="button" aria-label={searching ? '关闭搜索' : '搜索节点'} onClick={() => { setSearching(value => !value); if (searching) setQuery(''); }}><Search size={15} /></button>
  </header>
  <div className="canvas-add-list">
   {item('text', '文本', Type)}
   {item('image', '图片', ImageIcon)}
   {item('video', '视频', SquarePlay)}
   {item('edit', '智能剪辑', SmartEdit, 'beta')}
   {item('director', '导演台', Clapperboard, 'new')}
   {item('frames', '逐帧拉片', Film, 'sd')}
   {item('audio', '音频', AudioLines)}
   {(show('脚本') || scriptOpen) && <button type="button" role="menuitem" aria-expanded={scriptOpen} onClick={() => setSection(value => value === 'script' ? null : 'script')}><ScrollText size={18} strokeWidth={1.6} /><span>脚本</span><ChevronRight className="canvas-add-chevron" size={16} /></button>}
   {scriptOpen && <div className="canvas-add-sub">
    {item('script', '打开剧本', ScrollText)}
    {item('script-original', '剧本原创', Sparkles)}
    {item('script-adapt', '故事改编', BookOpen)}
   </div>}
   {(show('素材库') || libraryOpen) && <button type="button" role="menuitem" aria-expanded={libraryOpen} onClick={() => setSection(value => value === 'library' ? null : 'library')}><FolderOpen size={18} strokeWidth={1.6} /><span>素材库</span><ChevronRight className="canvas-add-chevron" size={16} /></button>}
   {libraryOpen && <div className="canvas-add-sub">
    {item('library', '打开素材库', FolderOpen)}
    {item('assets', '画布资产', Assets)}
   </div>}
   {(show('上传') || show('从生成历史选择') || !q) && <p>添加资源</p>}
   {item('upload', '上传', Upload)}
   {item('history', '从生成历史选择', History)}
  </div>
 </div>;
}

export function CanvasToolDock({ tool, onTool, onAdd, extras }: { tool: 'select' | 'hand'; onTool: (tool: 'select' | 'hand') => void; onAdd: (action: CanvasAddAction) => void; extras?: ReactNode }) {
 const [open, setOpen] = useState(false);
 const dock = useRef<HTMLDivElement>(null);
 const close = () => setOpen(false);
 useEffect(() => {
  if (!open) return;
  const outside = (event: PointerEvent) => {
   if (event.target instanceof Node && dock.current?.contains(event.target)) return;
   setOpen(false);
  };
  window.addEventListener('pointerdown', outside, true);
  return () => window.removeEventListener('pointerdown', outside, true);
 }, [open]);
 return (
  <div ref={dock} className={`canvas-tool-dock${open ? ' menu-open' : ''}`}>
   <Tool label="选择" hint="V" active={tool === 'select'} onClick={() => onTool('select')}><MousePointer2 size={16} /></Tool>
   <Tool label="拖动" hint="H" active={tool === 'hand'} onClick={() => onTool('hand')}><Hand size={16} /></Tool>
   <span />
   <button type="button" aria-label="添加节点" aria-expanded={open} aria-haspopup="menu" title="添加节点" onClick={() => setOpen(value => !value)}><Plus size={16} /></button>
   {open && <CanvasAddMenu onPick={action => { close(); onAdd(action); }} onClose={close} />}
   {extras}
  </div>
 );
}

export function CanvasPlaceMenu({ x, y, onPick, onClose }: { x: number; y: number; onPick: (action: CanvasAddAction) => void; onClose: () => void }) {
 return (
  <div className="canvas-place" style={{ left: x, top: y }}>
   <CanvasAddMenu onPick={onPick} onClose={onClose} />
  </div>
 );
}

export function CanvasSelectionBar({ count, onAlign, onDistribute, onCopy, onPaste, canPaste, onDelete, onClear }: {
 count: number;
 onAlign: (edge: 'left' | 'center' | 'right' | 'top' | 'middle' | 'bottom') => void;
 onDistribute: (axis: 'x' | 'y') => void;
 onCopy: () => void;
 onPaste: () => void;
 canPaste: boolean;
 onDelete: () => void;
 onClear: () => void;
}) {
 return (
  <div className="canvas-selection-bar" role="toolbar" aria-label={`已选 ${count} 个节点`}>
   <strong>{count} 个节点</strong>
   <span />
   <button type="button" aria-label="左对齐" title="左对齐" disabled={count < 2} onClick={() => onAlign('left')}>左</button>
   <button type="button" aria-label="水平居中" title="水平居中" disabled={count < 2} onClick={() => onAlign('center')}>中</button>
   <button type="button" aria-label="右对齐" title="右对齐" disabled={count < 2} onClick={() => onAlign('right')}>右</button>
   <button type="button" aria-label="顶对齐" title="顶对齐" disabled={count < 2} onClick={() => onAlign('top')}>上</button>
   <button type="button" aria-label="垂直居中" title="垂直居中" disabled={count < 2} onClick={() => onAlign('middle')}>中</button>
   <button type="button" aria-label="底对齐" title="底对齐" disabled={count < 2} onClick={() => onAlign('bottom')}>下</button>
   <button type="button" aria-label="水平等距" title="水平等距" disabled={count < 3} onClick={() => onDistribute('x')}>横等距</button>
   <button type="button" aria-label="垂直等距" title="垂直等距" disabled={count < 3} onClick={() => onDistribute('y')}>纵等距</button>
   <span />
   <button type="button" aria-label="复制选中节点" title="复制" onClick={onCopy}><Copy size={14} /></button>
   <button type="button" aria-label="粘贴节点" title="粘贴" disabled={!canPaste} onClick={onPaste}>粘贴</button>
   <button type="button" aria-label="删除选中节点" title="删除" onClick={onDelete}><Trash2 size={14} /></button>
   <button type="button" aria-label="取消选择" title="取消选择" onClick={onClear}><X size={14} /></button>
  </div>
 );
}

export function CanvasZoom({ zoom, onZoom, onFit }: { zoom: number; onZoom: (delta: number) => void; onFit: () => void }) {
 return (
  <div className="canvas-zoom">
   <button aria-label="缩小画布" onClick={() => onZoom(-10)}><Minus size={14} /></button>
   <button className="zoom-value" onClick={onFit} title="适应全部画面">{zoom}%</button>
   <button aria-label="放大画布" onClick={() => onZoom(10)}><Plus size={14} /></button>
   <span />
   <Tooltip delayDuration={180}><TooltipTrigger asChild><button aria-label="适应全部画面" onClick={onFit}><Maximize2 size={13} /></button></TooltipTrigger><TooltipContent>适应 <Kbd>F</Kbd></TooltipContent></Tooltip>
  </div>
 );
}
