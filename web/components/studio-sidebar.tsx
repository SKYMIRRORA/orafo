"use client";
import './studio-sidebar-support.css';

import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { Code2, BookOpen, Box, Compass, FolderOpen, HelpCircle, Images, LayoutDashboard, LayoutTemplate, Library, Mail, PanelLeft, Plus, Settings2, Sparkles, ListChecks, Users } from 'lucide-react';
import { Sidebar, SidebarContent, SidebarFooter, SidebarHeader, SidebarProvider, useSidebar } from '@/components/ui/sidebar';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';

const COLLAPSE_SETTLE_MS = 150;
const SIDEBAR_AUTO_COLLAPSE = 1024;
const SIDEBAR_COOKIE = 'sidebar_state';
const NAV = [
 { id: 'home', name: '首页', icon: LayoutDashboard },
 { id: 'projects', name: '项目', icon: FolderOpen },
 { id: 'explore', name: '灵感广场', icon: Compass },
] as const;

type StudioView = 'assets' | 'asset-management' | 'account' | 'storage' | 'home' | 'projects' | 'explore' | 'editor' | 'tools' | 'skills' | 'skill' | 'developer' | 'features' | 'knowledge' | 'director' | 'messages';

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
 onProjectAssets: () => void;
 onAssets: () => void;
 onCanvas: () => void;
 projectAssetView?: boolean;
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
 onProjectAssets: () => void;
 onAssets: () => void;
 onCanvas: () => void;
 projectAssetView?: boolean;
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
     <button type="button" className="brand-home" onClick={() => props.onNavigate('home')} aria-label="ORAFO 首页">
      <span className="brand-mark"><svg width="27" height="27" viewBox="0 0 28 28" fill="none" aria-hidden="true"><path d="M12 3 2 14l10 11 10-11L12 3Z" stroke="currentColor" strokeWidth="1.7"/><path d="M16 3 6 14l10 11 10-11L16 3Z" stroke="currentColor" strokeWidth="1.7"/></svg></span>
      <span className="brand-name">ORAFO</span>
     </button>
    )}
    {!isMobile && (
     <RailButton className="sidebar-toggle" label={wide ? '收起侧边栏' : '展开侧边栏'} expanded={!collapsed} onClick={toggleSidebar} tip>
      {!wide && <span className="rail-mark" aria-hidden="true">O</span>}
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
      >
       <item.icon size={glyph} />
       {wide && <span>{item.name}</span>}
      </RailButton>
     ))}
     <RailButton label="素材库" active={props.assetView} onClick={props.onAssets} tip={tip} tipDetail="工作室级素材与资产，与项目素材库不同"><Images size={glyph}/>{wide && <span>素材库</span>}</RailButton>
     <RailButton label="项目素材" active={props.projectAssetView} onClick={props.onProjectAssets} tip={tip} tipDetail="当前或最近项目的素材库；固定入口，不经过灵感广场"><Library size={glyph}/>{wide && <span>项目素材</span>}</RailButton>
     {wide && <span className="side-section-label">创作</span>}
     <RailButton label="画布工作台" onClick={props.onCanvas} tip={tip} tipDetail="打开新建对话框，确认后再进入画布"><LayoutTemplate size={glyph}/>{wide && <span>画布工作台</span>}</RailButton>
     <RailButton label="3D导演台" active={props.view === 'director'} onClick={() => props.onNavigate('director')} tip={tip}><Box size={glyph}/>{wide && <span>3D导演台</span>}</RailButton>
     <RailButton label="创作资源" active={props.view === 'tools' || props.view === 'skills' || props.view === 'skill'} onClick={() => props.onNavigate('skills')} tip={tip} tipDetail="技能与专用工具合集入口；与灵感广场、知识库分列"><Sparkles size={glyph}/>{wide && <span>创作资源</span>}</RailButton>
     {wide && <span className="side-section-label">探索</span>}
     <RailButton label="创作知识库" active={props.view === 'knowledge'} onClick={() => props.onNavigate('knowledge')} tip={tip} tipDetail="方法、规范与参考文档"><BookOpen size={glyph}/>{wide && <span>创作知识库</span>}</RailButton>
     <RailButton label="灵感广场" active={props.view === 'explore' && !props.assetView && !props.projectAssetView} onClick={() => props.onNavigate('explore')} tip={tip} tipDetail="浏览案例与灵感，不等于知识库"><Compass size={glyph}/>{wide && <span>灵感广场</span>}</RailButton>
     <RailButton label="创作者社区" active={false} onClick={() => { history.pushState(null, '', '#community'); window.dispatchEvent(new HashChangeEvent('hashchange')); }} tip={tip} tipDetail="看公开作品与做法，也可以发布自己的"><Users size={glyph}/>{wide && <span>创作者社区</span>}</RailButton>
    </nav>
   </SidebarContent>
   <SidebarFooter className="side-footer">
    {props.developer === true && <RailButton label="功能与进度" active={props.view === 'features'} onClick={() => props.onNavigate('features')} tip={tip} tipDetail="仅开发者会话可见；所有者身份不能进入"><ListChecks size={glyph}/>{wide && <span>功能与进度</span>}</RailButton>}
    {props.developer === true && <RailButton label="开发者中心" active={props.view === 'developer'} onClick={() => props.onNavigate('developer')} tip={tip} tipDetail="传输/智囊团/模型/参数台等；需开发者会话，非所有者特权"><Code2 size={glyph}/>{wide && <span>开发者中心</span>}</RailButton>}
    <RailButton label={props.unreadMessages ? `消息，${props.unreadMessages} 条未读` : '消息'} active={props.view === 'messages'} onClick={() => props.onNavigate('messages')} tip={tip}>
     <Mail size={glyph} />
     {wide && <span>消息</span>}
     {(props.unreadMessages ?? 0) > 0 && (wide ? <span className="side-unread">{props.unreadMessages! > 99 ? '99+' : props.unreadMessages}</span> : <i className="side-unread-dot" />)}
    </RailButton>
    <RailButton label="帮助" onClick={props.onHelp} tip={tip}>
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
 const button = (
  <button
   type="button"
   className={[className, active ? 'active' : ''].filter(Boolean).join(' ') || undefined}
   aria-label={tipDetail ? `${label}：${tipDetail}` : label}
   title={!tip ? tipDetail : undefined}
   aria-current={active ? 'page' : undefined}
   aria-expanded={expanded}
   onClick={onClick}
  >
   {children}
  </button>
 );
 if (!tip) return button;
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
