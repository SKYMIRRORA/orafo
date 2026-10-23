"use client";

import { useEffect, useRef, useState } from 'react';
import { ArrowRight, AudioLines, BookOpen, Box, Check, ChevronRight, Clapperboard, Film, Grid2X2, Image, Layers, Megaphone, Plug, RefreshCw, ScanLine, Search, SlidersHorizontal, Sparkles, UserRound, WandSparkles, X, type LucideIcon } from 'lucide-react';
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { connectionState, directoryMatches, type DirectoryEngine, type DirectoryTool } from '@/lib/orafo/tool-directory';
import './creative-tool-directory.css';

const categories = [
  { id: 'all', name: '全部工具', Icon: Grid2X2 },
  { id: 'animation', name: '动画与人物', Icon: UserRound },
  { id: 'marketing', name: '内容与营销', Icon: Megaphone },
  { id: 'video', name: '视频增强', Icon: ScanLine },
] as const;
const icons: Record<string, LucideIcon> = {
  'ai-animation': Clapperboard, 'script-to-animation': BookOpen, 'image-to-anime': WandSparkles,
  'chibi-maker': UserRound, 'ugc-video': AudioLines, 'ai-ads': Megaphone,
  'ai-film-maker': Film, 'ai-influencer': Sparkles, 'video-smoothing': Layers, 'video-upscaler': ScanLine,
  characters: UserRound, 'ugc-lipsync': AudioLines,
};
const groupName = (group: string) => categories.find(item => item.id === group)?.name ?? '创作工具';
const engineName = (tool: DirectoryTool) => tool.connectionName || (tool.id === 'video-smoothing' ? '视频补帧引擎' : tool.id === 'video-upscaler' ? '视频超分引擎' : `${tool.name}引擎`);

function ToolIcon({ tool, large = false }: { tool: DirectoryTool; large?: boolean }) {
  const Icon = icons[tool.id] ?? Box;
  return <span className={`ctd-icon${large ? ' is-large' : ''}`} data-group={tool.group}><Icon size={large ? 27 : 23} strokeWidth={1.6} aria-hidden="true" /></span>;
}

/** The host supplies authoritative definitions and capability receipts. Browsing never starts work. */
export function CreativeToolDirectory<T extends DirectoryTool>({ tools, engines, engineError = '', onRefresh, onOpen, active = true, connectionTools, connectionCategory = '本地引擎', connectionIntro = '查看视频工具依赖的引擎和使用条件。', connectionNote = '这里只展示现有引擎连接，暂不支持安装第三方插件。' }: {
  tools: readonly T[];
  engines?: readonly DirectoryEngine[];
  engineError?: string;
  onRefresh?: () => void;
  onOpen: (tool: T) => void;
  active?: boolean;
  connectionTools?: readonly T[];
  connectionCategory?: string;
  connectionIntro?: string;
  connectionNote?: string;
}) {
  const [pane, setPane] = useState<'tools' | 'connections'>('tools');
  const [category, setCategory] = useState('all');
  const [query, setQuery] = useState('');
  const [readyOnly, setReadyOnly] = useState(false);
  const [detail, setDetail] = useState<T>();
  const [guide, setGuide] = useState(false);
  const lastCard = useRef<HTMLButtonElement | null>(null);
  const guideTrigger = useRef<HTMLButtonElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const connections = connectionTools ?? tools.filter(tool => tool.group === 'video');
  const matching = (pane === 'connections' ? connections : tools).filter(tool =>
    (pane === 'connections' || category === 'all' || tool.group === category) && directoryMatches(tool, query) &&
    (pane !== 'connections' || !readyOnly || connectionState(engines?.find(engine => engine.id === tool.id), engineError).kind === 'ready'));
  const detailEngine = detail ? engines?.find(engine => engine.id === detail.id) : undefined;
  const detailState = connectionState(detailEngine, engineError);
  useEffect(() => { if (!active) { setDetail(undefined); setGuide(false); } }, [active]);
  const restoreFocus = () => requestAnimationFrame(() => {
    if (lastCard.current?.isConnected && lastCard.current.getClientRects().length) lastCard.current.focus();
  });
  const switchPane = (next: 'tools' | 'connections') => { setPane(next); setQuery(''); setReadyOnly(false); };
  const resetFilters = () => { setQuery(''); setCategory('all'); setReadyOnly(false); search.current?.focus(); };

  return <div className="ctd">
    <header className="ctd-heading">
      <div><h1>工具与插件</h1><p>为故事、人物和画面，找到合适的创作工具。</p></div>
      <button ref={guideTrigger} type="button" className="ctd-guide-button" onClick={() => setGuide(true)}><BookOpen size={15} aria-hidden="true" />使用指南</button>
    </header>
    <div className="ctd-tabs" role="group" aria-label="资源类型">
      <button type="button" aria-pressed={pane === 'tools'} onClick={() => switchPane('tools')}><Grid2X2 size={16} aria-hidden="true" />创作工具<span>{tools.length}</span></button>
      <button type="button" aria-pressed={pane === 'connections'} onClick={() => switchPane('connections')}><Plug size={16} aria-hidden="true" />插件与连接</button>
    </div>
    <div className="ctd-layout">
      <aside className="ctd-sidebar">
        <span className="ctd-nav-label">{pane === 'tools' ? '按用途浏览' : '连接类型'}</span>
        <nav aria-label={pane === 'tools' ? '工具分类' : '连接分类'}>
          {pane === 'tools' ? categories.map(({ id, name, Icon }) => <button type="button" key={id} aria-pressed={category === id} onClick={() => setCategory(id)}><Icon size={16} aria-hidden="true" /><span>{name}</span><small>{id === 'all' ? tools.length : tools.filter(tool => tool.group === id).length}</small></button>) : <button type="button" aria-pressed="true"><Plug size={16} aria-hidden="true" /><span>{connectionCategory}</span><small>{connections.length}</small></button>}
        </nav>
        <div className="ctd-sidebar-note"><Box size={17} strokeWidth={1.5} aria-hidden="true" /><p>{pane === 'tools' ? '从一个工具开始，\n在工程里继续创作。' : '连接状态来自\n当前工作室服务。'}</p></div>
      </aside>
      <section className="ctd-results" aria-labelledby="ctd-results-title">
        <div className="ctd-toolbar">
          <div className="ctd-results-heading"><h2 id="ctd-results-title">{pane === 'connections' ? connectionCategory : groupName(category) === '创作工具' ? '全部工具' : groupName(category)}</h2><span role="status" aria-live="polite">{matching.length} {pane === 'connections' ? '项连接' : '个工具'}</span></div>
          <label className="ctd-search"><Search size={16} aria-hidden="true" /><input ref={search} type="search" value={query} onChange={event => setQuery(event.target.value)} placeholder={pane === 'tools' ? '搜索工具名称或用途' : '搜索相关工具或用途'} aria-label={pane === 'tools' ? '搜索创作工具' : '搜索插件与连接'} />{query && <button type="button" aria-label="清空搜索" onClick={() => { setQuery(''); search.current?.focus(); }}><X size={14} /></button>}</label>
        </div>
        {pane === 'connections' && <div className="ctd-connection-bar"><p>{connectionIntro}</p><label><input type="checkbox" checked={readyOnly} onChange={event => setReadyOnly(event.target.checked)} />仅看可用</label>{onRefresh && <button type="button" onClick={onRefresh}><RefreshCw size={14} aria-hidden="true" />刷新状态</button>}</div>}
        {engineError && pane === 'connections' && <p className="ctd-fetch-error" role="alert">暂时无法读取连接状态。{onRefresh && <button type="button" onClick={onRefresh}>重新读取</button>}</p>}
        <div className="ctd-grid">
          {matching.map(tool => {
            const isEngine = pane === 'connections';
            const state = connectionState(engines?.find(engine => engine.id === tool.id), engineError);
            return <button type="button" className="ctd-card" key={tool.id} aria-label={`查看${isEngine ? engineName(tool) : tool.name}详情`} onClick={event => { lastCard.current = event.currentTarget; setDetail(tool); }}>
              <div className="ctd-card-top"><ToolIcon tool={tool} /><span className={isEngine || tool.group === 'video' || tool.disabledReason ? 'ctd-status' : 'ctd-builtin'} data-state={tool.disabledReason ? 'unavailable' : state.kind}>{!isEngine && tool.disabledReason ? '待接入' : isEngine || tool.group === 'video' ? state.label : '内置'}</span></div>
              <h3>{isEngine ? engineName(tool) : tool.name}</h3>
              <span className="ctd-card-publisher">{isEngine ? tool.connectionKind || '本地视频处理' : tool.englishName}</span>
              <p>{tool.summary}</p>
              <div className="ctd-card-footer"><span>{isEngine ? tool.connectionKind || '本地引擎' : groupName(tool.group)}</span><span>{isEngine ? '查看连接' : '查看详情'}<ChevronRight size={13} aria-hidden="true" /></span></div>
            </button>;
          })}
        </div>
        {!matching.length && <div className="ctd-empty"><Search size={30} strokeWidth={1.3} aria-hidden="true" /><h3>{readyOnly ? '还没有可用的连接' : '没有找到匹配的工具'}</h3><p>{readyOnly ? '取消筛选，查看服务的接入条件。' : '试试其他关键词，或浏览全部分类。'}</p><button type="button" onClick={resetFilters}>重置筛选</button></div>}
        <p className="ctd-directory-note">{pane === 'tools' ? '打开工具后填写材料；制作和生成仍按各工具的确认步骤进行。' : connectionNote}</p>
      </section>
    </div>
    <Dialog open={!!detail} onOpenChange={open => { if (!open) setDetail(undefined); }}>
      <DialogContent className="ctd-detail" showCloseButton={false} onCloseAutoFocus={event => { event.preventDefault(); restoreFocus(); }}>
        {detail && <>
          <div className="ctd-detail-top"><span>{pane === 'connections' ? '连接详情' : '工具详情'}</span><DialogClose className="ctd-close" aria-label="关闭详情"><X size={19} /></DialogClose></div>
          <div className="ctd-detail-scroll">
            <ToolIcon tool={detail} large />
            <DialogTitle className="ctd-detail-title">{pane === 'connections' ? engineName(detail) : detail.name}</DialogTitle>
            <span className="ctd-detail-subtitle">{detail.englishName}</span>
            <div className="ctd-detail-tags"><span>{pane === 'connections' ? detail.connectionKind || '本地引擎' : groupName(detail.group)}</span><span>{pane === 'connections' ? '当前工作室' : detail.group === 'video' ? '本地处理' : 'ORAFO 内置工具'}</span></div>
            <DialogDescription className="ctd-detail-description">{detail.summary}</DialogDescription>
            {(pane === 'connections' || detail.group === 'video') && <section className="ctd-detail-section"><h3>连接状态</h3><div className="ctd-connection-detail"><span className="ctd-status" data-state={detailState.kind}>{detailState.label}</span><p>{detailState.description}</p>{detailEngine?.engine && <dl><dt>处理引擎</dt><dd>{detailEngine.engine}</dd></dl>}{onRefresh && <button type="button" className="ctd-inline-button" onClick={onRefresh}><RefreshCw size={14} />重新检查连接</button>}</div></section>}
            <section className="ctd-detail-section"><h3>你会得到</h3><p className="ctd-result"><Check size={16} aria-hidden="true" />{detail.result}</p></section>
            <section className="ctd-detail-section"><h3>使用流程</h3><ol className="ctd-steps">{detail.steps.map((step, index) => <li key={`${index}:${step}`}><span>{index + 1}</span><p>{step}</p></li>)}</ol></section>
            <section className="ctd-detail-section"><h3>开始之前</h3><ul className="ctd-boundaries">{detail.boundaries.map((boundary, index) => <li key={index}>{boundary}</li>)}</ul></section>
          </div>
          <footer className="ctd-detail-actions"><p>{detail.disabledReason || detail.entryHint || (detail.group === 'video' ? '先选取视频，再核对处理条件。' : '先填写材料，创建制作工程。')}</p><button type="button" disabled={!!detail.disabledReason} onClick={() => { if (detail.disabledReason) return; const next = detail; setDetail(undefined); onOpen(next); }}>{detail.disabledReason ? '本机暂未接入' : pane === 'connections' ? `打开${detail.name}` : '打开工具'}<ArrowRight size={16} aria-hidden="true" /></button></footer>
        </>}
      </DialogContent>
    </Dialog>
    <Dialog open={guide} onOpenChange={setGuide}>
      <DialogContent className="ctd-guide" showCloseButton={false} onCloseAutoFocus={event => { event.preventDefault(); guideTrigger.current?.focus(); }}>
        <div className="ctd-detail-top"><BookOpen size={19} aria-hidden="true" /><DialogClose className="ctd-close" aria-label="关闭使用指南"><X size={19} /></DialogClose></div>
        <DialogTitle>从工具开始创作</DialogTitle><DialogDescription>选择用途，准备材料，再到工程里完成作品。</DialogDescription>
        <ol className="ctd-guide-steps"><li><Search size={19} /><div><h3>找到合适的工具</h3><p>按用途筛选，或搜索中文、英文名称。点开卡片，先了解输出和制作流程。</p></div></li><li><Image size={19} /><div><h3>准备你的创作材料</h3><p>打开工具后填写要求。已有图片和视频可从工程素材中选择。</p></div></li><li><SlidersHorizontal size={19} /><div><h3>在工程里继续制作</h3><p>创建工程后继续编辑。模型、报价、生成和采用按原流程逐项确认。</p></div></li></ol>
      </DialogContent>
    </Dialog>
  </div>;
}
