"use client";
import './studio-sidebar-support.css';

import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { Code2, BookOpen, Box, Bot, ClipboardList, Compass, FolderOpen, HelpCircle, Images, LayoutDashboard, LayoutTemplate, Mail, PanelLeft, Plus, Settings2, Sparkles, ListChecks, Users } from 'lucide-react';
import { Sidebar, SidebarContent, SidebarFooter, SidebarHeader, SidebarProvider, useSidebar } from '@/components/ui/sidebar';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { BRAND_NAME, BRAND_MARK_LETTER } from '@/lib/brand';

const COLLAPSE_SETTLE_MS = 150;
const SIDEBAR_AUTO_COLLAPSE = 1024;
const SIDEBAR_COOKIE = 'sidebar_state';
const NAV = [
 { id: 'home', name: '首页', icon: LayoutDashboard },
 { id: 'projects', name: '项目', icon: FolderOpen },
 { id: 'explore', name: '创意示例', icon: Compass },
] as const;

type StudioView = 'assets' | 'asset-management' | 'account' | 'storage' | 'home' | 'projects' | 'explore' | 'editor' | 'tools' | 'skills' | 'skill' | 'developer' | 'features' | 'knowledge' | 'director' | 'messages' | 'creative-admin' | 'bot';

function readSidebarPreference() {
 if (typeof document === 'undefined') return true;
 const match = document.cookie.match(new RegExp(`(?:^|; )${SIDEBAR_COOKIE}=([^;]*)`));
 return match ? match[1] === 'true' : true;
}

export function StudioShell({ className, children }: { className?: string; children: ReactNode }) {
 const [open, setOpen] = useState(true);
 const preference = useRef(true);

 useEffect(() => {
  preference.current = readSidebarPreference();
  const mql = window.matchMedia(`(max-width: ${SIDEBAR_AUTO_COLLAPSE - 1}px)`);
  const apply = () => setOpen(mql.matches ? false : preference.current);
  apply();
  mql.addEventListener('change', apply);
  return () => mql.removeEventListener('change', apply);
 }, []);

 return (
  <SidebarProvider
   className={className}
   open={open}
   onOpenChange={next => {
    preference.current = next;
    setOpen(next);
   }}
   style={{ '--sidebar-width': '220px', '--sidebar-width-icon': '56px' } as CSSProperties}
  >
   {children}
  </SidebarProvider>
 );
}

export function StudioSidebar(props: {
 view: StudioView;
 onNavigate: (view: StudioView) => void;
 onNew: () => void;
 onHelp: () => void;
 onAccount: () => void;
 onAssets: () => void;
 onCanvas: () => void;
 assetView?: boolean;
 workspaceName?: string;
 unreadMessages?: number;
 developer?: boolean;
 owner?: boolean;
}) {
 return (
  <Sidebar className="studio-sidebar" collapsible="icon">
   <StudioSidebarBody {...props} />
  </Sidebar>
 );
}

function StudioSidebarBody(props: {
 view: StudioView;
 onNavigate: (view: StudioView) => void;
 onNew: () => void;
 onHelp: () => void;
 onAccount: () => void;
 onAssets: () => void;
 onCanvas: () => void;
 assetView?: boolean;
 workspaceName?: string;
 unreadMessages?: number;
 developer?: boolean;
 owner?: boolean;
}) {
 const { state, toggleSidebar, isMobile } = useSidebar();
 const collapsed = !isMobile && state === 'collapsed';
 const [settled, setSettled] = useState(collapsed);
 const everWide = useRef(!collapsed);
 if (!collapsed) everWide.current = true;

 useEffect(() => {
  if (!collapsed) {
   setSettled(false);
   return;
  }
  const timer = window.setTimeout(() => setSettled(true), COLLAPSE_SETTLE_MS);
  return () => window.clearTimeout(timer);
 }, [collapsed]);

 const wide = !collapsed || !settled;
 const glyph = wide ? 16 : 18;
 const tip = !wide;
 const shell = [
  'studio-sidebar-shell',
  wide ? 'is-wide' : 'is-rail',
  collapsed && wide ? 'is-fading' : '',
  !wide && everWide.current ? 'is-rail-in' : '',
 ].filter(Boolean).join(' ');

 return (
  <div className={shell} style={collapsed && wide ? { width: 'var(--sidebar-width)', flexShrink: 0, alignSelf: 'flex-start' } : undefined}>
   <SidebarHeader className="side-brand">
    {wide && (
     <button type="button" className="brand-home" onClick={() => props.onNavigate('home')} aria-label={`${BRAND_NAME} 首页`}>
      <span className="brand-mark"><svg width="27" height="27" viewBox="0 0 28 28" fill="none" aria-hidden="true"><path d="M12 3 2 14l10 11 10-11L12 3Z" stroke="currentColor" strokeWidth="1.7"/><path d="M16 3 6 14l10 11 10-11L16 3Z" stroke="currentColor" strokeWidth="1.7"/></svg></span>
      <span className="brand-name">{BRAND_NAME}</span>
     </button>
    )}
    {!isMobile && (
     <RailButton className="sidebar-toggle" label={wide ? '收起侧边栏' : '展开侧边栏'} expanded={!collapsed} onClick={toggleSidebar} tip>
      {!wide && <span className="rail-mark" aria-hidden="true">{BRAND_MARK_LETTER}</span>}
      <PanelLeft className="panel-icon" size={glyph} />
     </RailButton>
    )}
   </SidebarHeader>
   <SidebarContent className="side-content">
    <div className="new-project">
     <RailButton label="新建创作" onClick={props.onNew} tip={tip}>
      <Plus size={glyph} />
      {wide && <span>新建创作</span>}
     </RailButton>
    </div>
    <nav className="side-nav" aria-label="主导航">
     {NAV.slice(0, 2).map(item => (
      <RailButton
       key={item.id}
       label={item.name}
       active={props.view === item.id}
       onClick={() => props.onNavigate(item.id)}
       tip={tip}
       tipDetail={item.id === 'home' ? '工作室总览与最近创作入口' : '按工程浏览与打开项目'}
      >
       <item.icon size={glyph} />
       {wide && <span>{item.name}</span>}
      </RailButton>
     ))}
     <RailButton label="素材库" active={props.assetView} onClick={props.onAssets} tip={tip} tipDetail="工作室级素材与资产，与画布内「项目素材」不同"><Images size={glyph}/>{wide && <span>素材库</span>}</RailButton>
     {wide && <span className="side-section-label">创作</span>}
     <RailButton label="新建空白画布" onClick={props.onCanvas} tip={tip} tipDetail="创建一个新的空白项目；已有项目从项目列表打开；与侧栏素材库、项目内素材分列"><LayoutTemplate size={glyph}/>{wide && <span>新建空白画布</span>}</RailButton>
     <RailButton label="助手 Bot" active={props.view === 'bot'} onClick={() => props.onNavigate('bot')} tip={tip} tipDetail="个人助手：对话 + 任务板状态机（本地 P0-C）"><Bot size={glyph}/></RailButton>
     <RailButton label="创作管理员" active={props.view === 'creative-admin'} onClick={() => props.onNavigate('creative-admin')} tip={tip} tipDetail="用一句话说目标，看四态进度与行动历史；不替代个人助手"><ClipboardList size={glyph}/>{wide && <span>创作管理员</span>}</RailButton>
     <RailButton label="3D导演台" active={props.view === 'director'} onClick={() => props.onNavigate('director')} tip={tip} tipDetail="素模站位与机位预览，支持几何 OBJ 与全景背景副本"><Box size={glyph}/>{wide && <span>3D导演台</span>}</RailButton>
     <RailButton label="创作资源" active={props.view === 'tools' || props.view === 'skills' || props.view === 'skill'} onClick={() => props.onNavigate('skills')} tip={tip} tipDetail="技能/专用工具/插件连接合集；创作团队在开发者中心，不在此执行"><Sparkles size={glyph}/>{wide && <span>创作资源</span>}</RailButton>
     {wide && <span className="side-section-label">浏览</span>}
     <RailButton label="创作知识库" active={props.view === 'knowledge'} onClick={() => props.onNavigate('knowledge')} tip={tip} tipDetail="方法、规范与参考文档；与创意示例、创作者社区、创作资源分列"><BookOpen size={glyph}/>{wide && <span>创作知识库</span>}</RailButton>
     <RailButton label="创意示例" active={props.view === 'explore' && !props.assetView} onClick={() => props.onNavigate('explore')} tip={tip} tipDetail="浏览平台创意示例；社区作品见创作者社区。不等于知识库"><Compass size={glyph}/>{wide && <span>创意示例</span>}</RailButton>
     <RailButton label="创作者社区" active={false} onClick={() => { history.pushState(null, '', '#community'); window.dispatchEvent(new HashChangeEvent('hashchange')); }} tip={tip} tipDetail="看公开作品与做法，也可发布；不等于创意示例或创作知识库"><Users size={glyph}/>{wide && <span>创作者社区</span>}</RailButton>
    </nav>
   </SidebarContent>
   <SidebarFooter className="side-footer">
    {props.developer === true && <RailButton label="功能与进度" active={props.view === 'features'} onClick={() => props.onNavigate('features')} tip={tip} tipDetail="仅开发者会话可见；所有者身份不能进入"><ListChecks size={glyph}/>{wide && <span>功能与进度</span>}</RailButton>}
    {props.developer === true && <RailButton label="开发者中心" active={props.view === 'developer'} onClick={() => props.onNavigate('developer')} tip={tip} tipDetail="传输/智囊团/模型/参数台等；需开发者会话，非所有者特权"><Code2 size={glyph}/>{wide && <span>开发者中心</span>}</RailButton>}
    <RailButton label={props.unreadMessages ? `消息，${props.unreadMessages} 条未读` : '消息'} active={props.view === 'messages'} onClick={() => props.onNavigate('messages')} tip={tip} tipDetail="工作室通知与平台消息；与画布内协作评论分列">
     <Mail size={glyph} />
     {wide && <span>消息</span>}
     {(props.unreadMessages ?? 0) > 0 && (wide ? <span className="side-unread">{props.unreadMessages! > 99 ? '99+' : props.unreadMessages}</span> : <i className="side-unread-dot" />)}
    </RailButton>
    <RailButton label="帮助" onClick={props.onHelp} tip={tip} tipDetail="使用说明与支持入口；不等于创作知识库">
     <HelpCircle size={glyph} />
     {wide && <span>帮助</span>}
    </RailButton>
    <RailButton label="设置" onClick={props.onAccount} tip={tip} tipDetail="工作室与账户设置；账单在会员入口，个人中心另有对话偏好">
     <Settings2 size={glyph} />
     {wide && <span>{props.workspaceName || '我的工作室'}</span>}
    </RailButton>
   </SidebarFooter>
  </div>
 );
}

function RailButton({
 className,
 label,
 tipDetail,
 active,
 expanded,
 onClick,
 tip,
 children,
}: {
 className?: string;
 label: string;
 tipDetail?: string;
 active?: boolean;
 expanded?: boolean;
 onClick: () => void;
 tip?: boolean;
 children: ReactNode;
}) {
 // tipDetail stays hover-only (Tooltip); never always-on chrome. aria-label stays short.
 const showTip = Boolean(tip || tipDetail);
 const button = (
  <button
   type="button"
   className={[className, active ? 'active' : ''].filter(Boolean).join(' ') || undefined}
   aria-label={label}
   title={!showTip ? tipDetail : undefined}
   aria-current={active ? 'page' : undefined}
   aria-expanded={expanded}
   onClick={onClick}
  >
   {children}
  </button>
 );
 if (!showTip) return button;
 return (
  <Tooltip delayDuration={180}>
   <TooltipTrigger asChild>{button}</TooltipTrigger>
   <TooltipContent side="right" sideOffset={10}>
    <div className="side-tip">
     <strong>{label}</strong>
     {tipDetail && <span>{tipDetail}</span>}
    </div>
   </TooltipContent>
  </Tooltip>
 );
}
