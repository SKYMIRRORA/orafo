"use client";

import { useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import { ArrowLeft, ArrowRight, AudioLines, BookOpen, Box, Braces, Calculator, ChartColumn, Check, ChevronRight, Clapperboard, Film, Grid2X2, Image, Layers, Megaphone, Plug, QrCode, RefreshCw, Regex, ScanLine, Search, SlidersHorizontal, Sparkles, TextSelect, UserRound, WandSparkles, X, type LucideIcon } from 'lucide-react';
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { FunctionHelp } from './function-help';
import { builtinDirectoryLabel } from '@/lib/orafo/account-controls';
import { useAccountControls } from '@/lib/orafo/use-account-controls';
import { connectionState, directoryMatches, directoryTags, type DirectoryEngine, type DirectoryTool } from '@/lib/orafo/tool-directory';
import { creativeToolCapabilityGaps, getCreativeTool } from '@/lib/orafo/creative-tools';
import type { Capability } from '@/lib/orafo/runtime';
import { resourceTagOptions } from '@/lib/orafo/resource-tags';
import { ResourceTagFilter, ResourceTags } from './resource-tags';
import './creative-tool-directory.css';

const categories = [
  { id: 'all', name: '全部工具', Icon: Grid2X2 },
  { id: 'animation', name: '动画与人物', Icon: UserRound },
  { id: 'marketing', name: '内容与营销', Icon: Megaphone },
  { id: 'video', name: '视频增强', Icon: ScanLine },
  { id: 'utilities', name: '文本与数据', Icon: Braces },
] as const;
const icons: Record<string, LucideIcon> = {
  'ai-animation': Clapperboard, 'script-to-animation': BookOpen, 'image-to-anime': WandSparkles,
  'chibi-maker': UserRound, 'ugc-video': AudioLines, 'ai-ads': Megaphone,
  'ai-film-maker': Film, 'ai-influencer': Sparkles, 'video-smoothing': Layers, 'video-upscaler': ScanLine,
  characters: UserRound, 'ugc-lipsync': AudioLines,
  'utility-text-chunk': TextSelect, 'utility-json-extract': Braces, 'utility-regex-extract': Regex,
  'utility-math': Calculator, 'utility-chart': ChartColumn, 'utility-qrcode': QrCode,
};
const groupName = (group: string) => categories.find(item => item.id === group)?.name ?? '创作工具';
const engineName = (tool: DirectoryTool) => tool.connectionName || (tool.id === 'video-smoothing' ? '视频补帧引擎' : tool.id === 'video-upscaler' ? '视频超分引擎' : `${tool.name}引擎`);
const isModelConnection = (tool: DirectoryTool) => tool.group === 'services' || tool.connectionKind === '模型服务';
const connectionCategories = [
  { id: 'all', name: '全部连接', Icon: Grid2X2 },
  { id: 'models', name: '模型服务', Icon: Sparkles },
  { id: 'engines', name: '视频引擎', Icon: Layers },
] as const;
const connectionProfiles: Record<string, { description: string }> = {
  'service-text': { description: '连接文字创作能力，为故事、对白与创作文本准备模型和使用条件。' },
  'service-image': { description: '连接图像创作能力，为人物、场景与风格画面核对模型配置。' },
  'service-video': { description: '连接视频创作能力，查看镜头与动作生成所需的模型配置。' },
  'service-audio': { description: '连接文本转语音能力，为旁白、对白与配音准备声音要求。' },
  'video-smoothing': { description: '通过专用补帧引擎提高视频帧率，处理前核对原片与目标帧率。' },
  'video-upscaler': { description: '通过专用超分引擎放大视频画面，处理前核对倍率与细节要求。' },
};

/** Capability marks describe a function, never a vendor or an installed plugin. */
function ConnectionIcon({ tool, large = false }: { tool: DirectoryTool; large?: boolean }) {
  const marks: Record<string, ReactNode> = {
    'service-text': <><path d="M12 8h16l8 8v23H12z" fill="#fff" /><path d="M28 8v9h8" fill="#b8c8ff" /><path d="M18 24h12M18 29h12M18 34h7" stroke="#4356c8" strokeWidth="2.5" strokeLinecap="round" /><path d="m30 34 9-9 4 4-9 9-6 2z" fill="#a7eff0" stroke="#4356c8" strokeWidth="1.5" /></>,
    'service-image': <><rect x="8" y="11" width="29" height="28" rx="5" fill="#ffb6cc" transform="rotate(-9 22 25)" /><rect x="12" y="9" width="29" height="29" rx="5" fill="#fff" /><circle cx="32" cy="17" r="3.5" fill="#ffc45b" /><path d="m15 33 8-11 6 7 4-5 6 9z" fill="#dc467a" /><path d="m15 33 8-11 5 6-4 5z" fill="#8b2256" /></>,
    'service-video': <><rect x="7" y="11" width="34" height="27" rx="6" fill="#fff" /><path d="m21 18 11 6.5L21 31z" fill="#7750d8" /><path d="M11 8h27M11 41h27" stroke="#c6b7fa" strokeWidth="2" strokeLinecap="round" /><path d="M11 16h2m-2 7h2m-2 8h2m23-15h2m-2 7h2m-2 8h2" stroke="#7750d8" strokeWidth="2" strokeLinecap="round" /></>,
    'service-audio': <><path d="M9 21v7m6-13v19m6-25v31m6-23v15m6-20v25m6-16v7" stroke="#fff" strokeWidth="4" strokeLinecap="round" /><path d="M27 21v7" stroke="#c8f287" strokeWidth="4" strokeLinecap="round" /></>,
    'video-smoothing': <><rect x="7" y="10" width="25" height="27" rx="4" fill="#8cc7fa" /><rect x="13" y="13" width="25" height="27" rx="4" fill="#bfdefa" /><rect x="19" y="16" width="23" height="25" rx="4" fill="#fff" /><path d="m26 23 9 5.5-9 5.5z" fill="#2678bf" /><path d="M7 39h6m-7 5h14" stroke="#fff" strokeWidth="2" strokeLinecap="round" /></>,
    'video-upscaler': <><path d="M9 20V9h11m8 0h11v11M9 28v11h11m8 0h11V28" fill="none" stroke="#fff" strokeWidth="3.5" strokeLinecap="round" strokeLinejoin="round" /><rect x="18" y="18" width="6" height="6" rx="1" fill="#fff" /><rect x="26" y="18" width="5" height="6" rx="1" fill="#ffd3a6" /><rect x="18" y="26" width="6" height="5" rx="1" fill="#ffd3a6" /><rect x="26" y="26" width="5" height="5" rx="1" fill="#fff" /></>,
  };
  return <span className={`ctd-connection-icon${large ? ' is-large' : ''}`} data-connection={tool.id}><svg viewBox="0 0 48 48" fill="none" aria-hidden="true">{marks[tool.id] ?? <path d="M14 14h20v20H14z" stroke="currentColor" strokeWidth="3" />}</svg></span>;
}

function ToolIcon({ tool, large = false }: { tool: DirectoryTool; large?: boolean }) {
  const Icon = icons[tool.id] ?? Box;
  return <span className={`ctd-icon${large ? ' is-large' : ''}`} data-tool={tool.id} data-group={tool.group}><Icon size={large ? 24 : 21} strokeWidth={1.8} aria-hidden="true" /></span>;
}

function ConnectionDetailContent({ tool, engine, state, onRefresh, onPrepare, preferenceOff = false }: {
  tool: DirectoryTool;
  engine?: DirectoryEngine;
  state: ReturnType<typeof connectionState>;
  onRefresh?: () => void;
  onPrepare: () => void;
  preferenceOff?: boolean;
}) {
  const profile = connectionProfiles[tool.id];
  const material = 'promptHint' in tool && typeof tool.promptHint === 'string' ? tool.promptHint : tool.steps[0];
  const modelConnection = isModelConnection(tool);
  const modelName = engine?.engine && engine.engine !== '当前服务' ? engine.engine : undefined;
  const notReady = !!tool.disabledReason || state.kind !== 'ready';
  const prepareButton = (className: string) => <button type="button" className={className} disabled={notReady} title={tool.disabledReason ?? (state.kind !== 'ready' ? state.description : undefined)} onClick={() => { if (!notReady) onPrepare(); }}>{tool.disabledReason ? '条件未满足' : state.kind === 'unavailable' ? '未就绪，本页不能开通' : state.kind === 'unknown' ? '状态待核对' : '准备创作工程'}<ArrowRight size={16} aria-hidden="true" /></button>;
  return <>
    <div className="cpd-topbar"><DialogClose className="cpd-back"><ArrowLeft size={15} aria-hidden="true" />插件与连接</DialogClose><FunctionHelp topic="connection-detail" /><DialogClose className="ctd-close" aria-label="关闭详情"><X size={19} /></DialogClose></div>
    <div className="cpd-content">
      <header className="cpd-header">
        <div className="cpd-heading-row"><div className="cpd-identity"><ConnectionIcon tool={tool} large /><div><DialogTitle className="cpd-title">{engineName(tool)}</DialogTitle><p className="cpd-subtitle">{tool.englishName}</p><div className="cpd-byline"><span>ORAFO</span><span>{tool.connectionKind || (modelConnection ? '模型服务' : '本地引擎')}</span></div></div></div><div className="cpd-desktop-action">{prepareButton('cpd-primary')}</div></div>
        <DialogDescription className="cpd-intro">{profile?.description || tool.summary}</DialogDescription>
        <div className="cpd-use-tags"><ResourceTags tags={directoryTags(tool)} /></div>
      </header>
      <div className="cpd-body">
        <article className="cpd-document">
          <section className="cpd-section"><h3>{engineName(tool)}</h3><p>{tool.summary}</p></section>
          <section className="cpd-section"><h3>输入与输出</h3><div className="cpd-io"><table><thead><tr><th scope="col">项目</th><th scope="col">说明</th></tr></thead><tbody><tr><th scope="row">准备材料</th><td>{material}</td></tr><tr><th scope="row">预期结果</th><td>{tool.result}</td></tr></tbody></table></div></section>
          <section className="cpd-section"><h3>使用方法</h3><ol className="cpd-workflow">{tool.steps.map((step, index) => <li key={index}>{step}</li>)}</ol></section>
          <section className="cpd-section"><h3>使用条件</h3><ul className="cpd-conditions">{tool.boundaries.map((boundary, index) => <li key={index}>{boundary}</li>)}</ul></section>
        </article>
        <aside className="cpd-sidebar" aria-label="当前连接信息">
          <section className="cpd-state" data-state={state.kind}><h3>连接状态</h3><span className="cpd-state-label"><span aria-hidden="true" />{state.label}</span><p>{state.description}</p>{state.kind !== 'ready' && <p className="cpd-side-note">本页只查看状态；开通与配置由本机服务管理员处理，本页不能开通。</p>}{onRefresh && <button type="button" onClick={onRefresh}><RefreshCw size={13} aria-hidden="true" />刷新状态</button>}</section>
          <section className="cpd-facts"><h3>配置范围</h3><p>当前工作室</p>{modelName && <><h3>{state.kind === 'unknown' ? '上次读取的配置' : modelConnection ? '当前模型' : '处理引擎'}</h3><p className="cpd-model-name">{modelName}</p></>}<h3>接入方式</h3><p>{modelConnection ? '工作室模型配置' : '本地视频处理引擎'}</p></section>
          <p className="cpd-side-note">{tool.disabledReason || tool.entryHint || '先准备材料，再在工程中确认模型、报价与生成。'}</p>
          {preferenceOff && <p className="cpd-side-note">此内置连接在个人偏好里标为未启用。仍可查看详情，不表示已安装第三方插件。</p>}
        </aside>
      </div>
    </div>
    <div className="cpd-mobile-action">{prepareButton('cpd-primary')}</div>
  </>;
}

export type ToolDirectoryNavigationRequest = { id: string; target: 'tools' | 'connections' };

/** The host supplies authoritative definitions and capability receipts. Browsing never starts work. */
export function CreativeToolDirectory<T extends DirectoryTool>({ tools, engines, engineError = '', capabilities, onRefresh, onOpen, active = true, connectionTools, connectionCategory = '本地引擎', connectionIntro = '查看视频工具依赖的引擎和使用条件。', connectionNote = '这里只展示现有引擎连接。第三方插件 unsupported：不会从外部安装或下载，可在个人中心记下内置连接偏好。', navigationRequest, embedded = false, activePane }: {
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
  navigationRequest?: ToolDirectoryNavigationRequest;
  embedded?: boolean;
  activePane?: 'tools' | 'connections';
  capabilities?: readonly Capability[];
}) {
  const {controls:pluginPreferences}=useAccountControls();
  const [internalPane, setPane] = useState<'tools' | 'connections'>('tools');
  const pane = activePane ?? internalPane;
  const [category, setCategory] = useState('all');
  const [connectionCategoryId, setConnectionCategoryId] = useState('all');
  const [query, setQuery] = useState('');
  const [selectedTag, setSelectedTag] = useState('');
  const [readyOnly, setReadyOnly] = useState(false);
  const [detail, setDetail] = useState<T>();
  const [guide, setGuide] = useState(false);
  const lastCard = useRef<HTMLButtonElement | null>(null);
  const guideTrigger = useRef<HTMLButtonElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const lastHandledId = useRef('');
  useEffect(() => {
    if (!navigationRequest?.id || lastHandledId.current === navigationRequest.id) return;
    lastHandledId.current = navigationRequest.id;
    setPane(navigationRequest.target); setSelectedTag(''); setDetail(undefined); setGuide(false);
  }, [navigationRequest?.id, navigationRequest?.target]);
  const connections = connectionTools ?? tools.filter(tool => tool.group === 'video');
  const matchesQuery = (tool: T) => {
    if (pane === 'tools') return directoryMatches(tool, query);
    const profile = connectionProfiles[tool.id];
    return directoryMatches({ ...tool, summary: [tool.summary, engineName(tool), tool.connectionKind, profile?.description].filter(Boolean).join(' ') }, query);
  };
  const paneTools = pane === 'connections' ? connections : tools;
  const tagOptions = resourceTagOptions(paneTools.map(tool => ({ tags: directoryTags(tool) })));
  const matching = paneTools.filter(tool =>
    (!selectedTag || directoryTags(tool).includes(selectedTag)) &&
    (pane === 'connections' ? connectionCategoryId === 'all' || (connectionCategoryId === 'models' ? isModelConnection(tool) : !isModelConnection(tool)) : category === 'all' || tool.group === category) && matchesQuery(tool) &&
    (pane !== 'connections' || !readyOnly || connectionState(engines?.find(engine => engine.id === tool.id), engineError).kind === 'ready'));
  const detailEngine = detail ? engines?.find(engine => engine.id === detail.id) : undefined;
  const detailState = connectionState(detailEngine, engineError);
  useEffect(() => { if (!active) { setDetail(undefined); setGuide(false); } }, [active]);
  const restoreFocus = () => requestAnimationFrame(() => {
    if (lastCard.current?.isConnected && lastCard.current.getClientRects().length) lastCard.current.focus();
  });
  const switchPane = (next: 'tools' | 'connections') => { setPane(next); setQuery(''); setSelectedTag(''); setReadyOnly(false); };
  const resetFilters = () => { setQuery(''); setSelectedTag(''); setCategory('all'); setConnectionCategoryId('all'); setReadyOnly(false); search.current?.focus(); };
  const searchControl = <label className="ctd-search"><Search size={16} aria-hidden="true" /><input ref={search} type="search" value={query} onChange={event => setQuery(event.target.value)} placeholder={pane === 'tools' ? '搜索名称、用途或标签' : '搜索名称、能力或标签'} aria-label={pane === 'tools' ? '搜索创作工具' : '搜索插件与连接'} />{query && <button type="button" aria-label="清空搜索" onClick={() => { setQuery(''); search.current?.focus(); }}><X size={14} /></button>}</label>;

  return <div className={`ctd${pane === 'connections' ? ' is-connections' : ''}`} aria-label={pane === 'connections' ? '插件与连接目录' : '创作工具目录'}>
    {!embedded && <><header className="ctd-heading">
      <div><h1>工具与插件</h1><p>探索创作工具，管理工作室的服务与连接。</p></div>
      <span ref={node => { guideTrigger.current = node?.querySelector('button') ?? null; }}><FunctionHelp topic={pane === 'connections' ? 'connections' : 'tools'} onOpen={() => setGuide(true)} /></span>
    </header>
    <div className="ctd-tabs" role="group" aria-label="资源类型">
      <button type="button" aria-pressed={pane === 'tools'} onClick={() => switchPane('tools')}><Grid2X2 size={16} aria-hidden="true" />创作工具<span>{tools.length}</span></button>
      <button type="button" aria-pressed={pane === 'connections'} onClick={() => switchPane('connections')}><Plug size={16} aria-hidden="true" />插件与连接<span>{connections.length}</span></button>
    </div>
    </>}
    {!embedded && pane === 'connections' && <section className="ctd-market-intro" aria-label="连接目录介绍"><div><h2>创作所需的模型与引擎</h2><p>{connectionIntro}</p><p className="ctd-unsupported-note" role="note">不支持从外部安装第三方插件。这里只展示本机已配置的模型与引擎连接；个人中心的 Plugin 偏好也不会下载或执行插件。</p></div>{searchControl}</section>}
    <div className="ctd-layout">
      <section className="ctd-results" aria-labelledby="ctd-results-title">
        <div className="ctd-toolbar">
          <nav className="ctd-categories" aria-label={pane === 'tools' ? '工具分类' : '连接分类'}>
            {pane === 'tools' ? categories.map(({ id, name, Icon }) => <button type="button" key={id} aria-pressed={category === id} onClick={() => setCategory(id)}><Icon size={15} aria-hidden="true" /><span>{name}</span></button>) : connectionCategories.map(({ id, name, Icon }) => {
              const count = connections.filter(tool => id === 'all' || (id === 'models' ? isModelConnection(tool) : !isModelConnection(tool))).length;
              return count > 0 && <button type="button" key={id} aria-pressed={connectionCategoryId === id} onClick={() => setConnectionCategoryId(id)}><Icon size={15} aria-hidden="true" /><span>{name}</span><small>{count}</small></button>;
            })}
          </nav>
          {embedded && <select className="ctd-category-select" aria-label={pane === 'tools' ? '工具分类' : '连接分类'} value={pane === 'tools' ? category : connectionCategoryId} onChange={event => pane === 'tools' ? setCategory(event.target.value) : setConnectionCategoryId(event.target.value)}>{(pane === 'tools' ? categories : connectionCategories).map(item => <option key={item.id} value={item.id}>{item.name}</option>)}</select>}
          {pane === 'tools' || embedded ? searchControl : <div className="ctd-connection-bar"><label><input type="checkbox" checked={readyOnly} onChange={event => setReadyOnly(event.target.checked)} />仅看可用</label>{onRefresh && <button type="button" onClick={onRefresh}><RefreshCw size={14} aria-hidden="true" />刷新状态</button>}</div>}
        </div>
        <div className={embedded ? 'crh-meta' : ''}><div className="ctd-tag-filter"><ResourceTagFilter options={tagOptions} selected={selectedTag} onSelect={setSelectedTag} label={pane === 'tools' ? '工具用途标签' : '连接用途标签'} /></div><div className="ctd-results-heading"><h2 id="ctd-results-title" className={embedded ? 'sr-only' : ''}>{pane === 'connections' ? connectionCategories.find(item => item.id === connectionCategoryId)?.name || connectionCategory : groupName(category) === '创作工具' ? '全部工具' : groupName(category)}</h2><span role="status" aria-live="polite">{matching.length} {pane === 'connections' ? '项连接' : '个工具'}</span></div>{embedded && pane === 'connections' && <div className="ctd-connection-bar"><label><input type="checkbox" checked={readyOnly} onChange={event => setReadyOnly(event.target.checked)} />仅看可用</label>{onRefresh && <button type="button" aria-label="刷新连接状态" onClick={onRefresh}><RefreshCw size={14} aria-hidden="true" /><span>刷新状态</span></button>}</div>}{embedded && <FunctionHelp topic={pane} compact />}</div>
        {engineError && pane === 'connections' && <p className="ctd-fetch-error" role="alert">暂时无法读取连接状态。{onRefresh && <button type="button" onClick={onRefresh}>重新读取</button>}</p>}
        <div className="ctd-grid">
          {matching.map(tool => {
            const isEngine = pane === 'connections';
            const state = connectionState(engines?.find(engine => engine.id === tool.id), engineError);
            const profile = isEngine ? connectionProfiles[tool.id] : undefined;
            const creative = isEngine ? undefined : getCreativeTool(tool.id);
            const gaps = creative ? creativeToolCapabilityGaps(creative, capabilities) : [];
            return <button type="button" className={`ctd-card${isEngine ? ' ctd-connection-card' : ''}`} key={tool.id} data-tool-id={tool.id} data-tool={tool.id} aria-label={`查看${isEngine ? engineName(tool) : tool.name}详情`} onClick={event => { lastCard.current = event.currentTarget; setDetail(tool); }}>
              {isEngine && <span className="ctd-connection-type">{isModelConnection(tool) ? '模型' : '引擎'}</span>}
              <div className="ctd-card-top">{isEngine ? <ConnectionIcon tool={tool} /> : <ToolIcon tool={tool} />}<div className="ctd-card-identity"><span className="ctd-card-name"><h3><strong>{isEngine ? engineName(tool) : tool.name}</strong></h3>{embedded && <ResourceTags tags={directoryTags(tool)} />}{embedded && <span className="crh-card-action" aria-hidden="true">详情</span>}</span><span className="ctd-card-publisher">{tool.englishName}</span></div>{!isEngine && <span className="ctd-card-kind" title="ORAFO 内置工具"><Box size={15} aria-hidden="true" /></span>}</div>
              <p>{profile?.description || tool.summary}</p>
              {builtinDirectoryLabel(pluginPreferences, tool.id) && <span className="ctd-status" data-state="unavailable">未启用</span>}
              {embedded ? <>
                {isEngine ? <><span className="sr-only">{isModelConnection(tool) ? '工作室模型' : '本地视频处理'}</span><span className="ctd-status" data-state={state.kind}>{state.label}</span></> : <span className={tool.group === 'video' || tool.disabledReason || gaps.length ? 'ctd-status' : 'ctd-builtin'} data-state={tool.disabledReason || gaps.length ? 'unavailable' : state.kind} title={gaps.length ? `缺少能力：${gaps.join('、')}` : undefined}>{tool.disabledReason ? '条件未满足' : gaps.length ? '缺少模型' : tool.group === 'video' ? state.label : '内置'}</span>}
              </> : <>
                <div className="ctd-use-tags"><ResourceTags tags={directoryTags(tool)} /></div>
                {isEngine ? <><div className="ctd-card-footer"><span className="ctd-connection-origin">{isModelConnection(tool) ? '工作室模型' : '本地视频处理'}</span><span className="ctd-status" data-state={state.kind}>{state.label}</span></div></> : <div className="ctd-card-footer"><div className="ctd-card-tags"><span className="ctd-tag">{groupName(tool.group)}</span><span className={tool.group === 'video' || tool.disabledReason || gaps.length ? 'ctd-status' : 'ctd-builtin'} data-state={tool.disabledReason || gaps.length ? 'unavailable' : state.kind} title={gaps.length ? `缺少能力：${gaps.join('、')}` : undefined}>{tool.disabledReason ? '条件未满足' : gaps.length ? '缺少模型' : tool.group === 'video' ? state.label : '内置'}</span></div><span>查看详情<ChevronRight size={13} aria-hidden="true" /></span></div>}
              </>}
            </button>;
          })}
        </div>
        {!matching.length && <div className="ctd-empty"><Search size={30} strokeWidth={1.3} aria-hidden="true" /><h3>{readyOnly ? '还没有可用的连接' : pane === 'connections' ? '没有找到匹配的连接' : '没有找到匹配的工具'}</h3><p>{readyOnly ? '取消筛选，查看服务的接入条件。' : '试试其他关键词、清除用途标签，或浏览全部分类。'}</p><button type="button" onClick={resetFilters}>重置筛选</button></div>}
        <p className="ctd-directory-note">{pane === 'tools' ? '本机工具直接处理材料；创作配方进入工程后，按原步骤确认制作和生成。' : connectionNote}</p>
      </section>
    </div>
    <Dialog open={!!detail} onOpenChange={open => { if (!open) setDetail(undefined); }}>
      <DialogContent className={`ctd-detail${pane === 'connections' ? ' ctd-plugin-detail' : ''}${embedded ? ' resource-theme' : ''}`} showCloseButton={false} onCloseAutoFocus={event => { event.preventDefault(); restoreFocus(); }}>
        {detail && (pane === 'connections' ? <ConnectionDetailContent tool={detail} engine={detailEngine} state={detailState} preferenceOff={builtinDirectoryLabel(pluginPreferences, detail.id) === '未启用'} onRefresh={onRefresh} onPrepare={() => { if (detail.disabledReason) return; const next = detail; setDetail(undefined); onOpen(next); }} /> : <>
          <div className="ctd-detail-top"><span>工具详情</span><FunctionHelp topic={detail.group === 'utilities' ? 'local-utility' : 'tool-detail'} /><DialogClose className="ctd-close" aria-label="关闭详情"><X size={19} /></DialogClose></div>
          <div className="ctd-detail-scroll">
            <div className="ctd-detail-identity"><ToolIcon tool={detail} large /><div><DialogTitle className="ctd-detail-title">{detail.name}</DialogTitle><span className="ctd-detail-subtitle">{detail.englishName}</span></div></div>
            <div className="ctd-detail-tags"><span>{groupName(detail.group)}</span><span>{detail.group === 'video' ? '本地处理' : 'ORAFO 内置工具'}</span></div>
            <div className="ctd-detail-use-tags"><ResourceTags tags={directoryTags(detail)} /></div>
            <DialogDescription className="ctd-detail-description">{detail.summary}</DialogDescription>
            {detail.group === 'video' && <section className="ctd-detail-section"><h3>连接状态</h3><div className="ctd-connection-detail"><span className="ctd-status" data-state={detailState.kind}>{detailState.label}</span><p>{detailState.description}</p>{detailEngine?.engine && <dl><dt>处理引擎</dt><dd>{detailEngine.engine}</dd></dl>}{onRefresh && <button type="button" className="ctd-inline-button" onClick={onRefresh}><RefreshCw size={14} />重新检查连接</button>}</div></section>}
            <section className="ctd-detail-section"><h3>你会得到</h3><p className="ctd-result"><Check size={16} aria-hidden="true" />{detail.result}</p></section>
            <section className="ctd-detail-section"><h3>使用流程</h3><ol className="ctd-steps">{detail.steps.map((step, index) => <li key={`${index}:${step}`}><span>{index + 1}</span><p>{step}</p></li>)}</ol></section>
            <section className="ctd-detail-section"><h3>开始之前</h3><ul className="ctd-boundaries">{detail.boundaries.map((boundary, index) => <li key={index}>{boundary}</li>)}</ul>{(() => { const creative = getCreativeTool(detail.id); const gaps = creative ? creativeToolCapabilityGaps(creative, capabilities) : []; return gaps.length ? <p className="ctd-capability-gap" role="status">本机还缺这些能力：{gaps.join('、')}。仍可只建空工程，生成时需先在个人中心配置对应模型。</p> : null; })()}</section>
          </div>
          <footer className="ctd-detail-actions"><p>{detail.disabledReason || detail.entryHint || (detail.group === 'video' ? '先选取视频，再核对处理条件。' : '先填写材料，创建制作工程。')}</p><button type="button" disabled={!!detail.disabledReason} onClick={() => { if (detail.disabledReason) return; const next = detail; setDetail(undefined); onOpen(next); }}>{detail.disabledReason ? '条件未满足' : '打开工具'}<ArrowRight size={16} aria-hidden="true" /></button></footer>
        </>)}
      </DialogContent>
    </Dialog>
    <Dialog open={guide} onOpenChange={setGuide}>
      <DialogContent className={`ctd-guide${embedded ? ' resource-theme' : ''}`} showCloseButton={false} onCloseAutoFocus={event => { event.preventDefault(); guideTrigger.current?.focus(); }}>
        <div className="ctd-detail-top"><BookOpen size={19} aria-hidden="true" /><FunctionHelp topic="tools" /><DialogClose className="ctd-close" aria-label="关闭使用指南"><X size={19} /></DialogClose></div>
        <DialogTitle>从工具开始创作</DialogTitle><DialogDescription>选择用途，准备材料，再到工程里完成作品。</DialogDescription>
        <ol className="ctd-guide-steps"><li><Search size={19} /><div><h3>找到合适的工具</h3><p>按用途筛选，或搜索中文、英文名称。点开卡片，先了解输出和制作流程。</p></div></li><li><Image size={19} /><div><h3>准备你的创作材料</h3><p>打开工具后填写要求。已有图片和视频可从工程素材中选择。</p></div></li><li><SlidersHorizontal size={19} /><div><h3>在工程里继续制作</h3><p>创建工程后继续编辑。模型、报价、生成和采用按原流程逐项确认。</p></div></li></ol>
      </DialogContent>
    </Dialog>
  </div>;
}
