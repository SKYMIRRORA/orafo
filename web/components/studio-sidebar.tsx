"use client";
import './studio-sidebar-support.css';

import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { Code2, Bot, Compass, FolderOpen, HelpCircle, LayoutDashboard, Mail, PanelLeft, Settings2, ListChecks } from 'lucide-react';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { STUDIO_PRIMARY_NAV, studioPrimaryDestination } from '@/lib/orafo/studio-navigation';
import { Sidebar, SidebarContent, SidebarFooter, SidebarHeader, SidebarProvider, useSidebar } from '@/components/ui/sidebar';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { BRAND_NAME, BRAND_MARK_LETTER } from '@/lib/brand';

const COLLAPSE_SETTLE_MS = 150;
const SIDEBAR_AUTO_COLLAPSE = 1024;
const SIDEBAR_COOKIE = 'sidebar_state';
const NAV_ICONS = { home: LayoutDashboard, projects: FolderOpen, discover: Compass, bot: Bot };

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
 const { state, toggleSidebar, isMobile, setOpenMobile } = useSidebar();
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
 const closeMobile = () => { if (isMobile) setOpenMobile(false); };
 const goTo = (view: StudioView) => { closeMobile(); props.onNavigate(view); };

 return (
  <div className={shell} style={collapsed && wide ? { width: 'var(--sidebar-width)', flexShrink: 0, alignSelf: 'flex-start' } : undefined}>
   <SidebarHeader className="side-brand">
    {wide && (
     <button type="button" className="brand-home" onClick={() => goTo('home')} aria-label={`${BRAND_NAME} 首页`}>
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
    <nav className="side-nav" aria-label="主导航">
     {STUDIO_PRIMARY_NAV.map(item => {
      const Icon = NAV_ICONS[item.id];
      return <RailButton key={item.id} label={item.name} active={studioPrimaryDestination(props.view) === item.id} onClick={() => goTo(item.target)} tip={tip}>
       <Icon size={glyph} />{wide && <span>{item.name}</span>}
      </RailButton>;
     })}
    </nav>
   </SidebarContent>
   <SidebarFooter className="side-footer">
    <DropdownMenu>
     <DropdownMenuTrigger asChild>
      <button type="button" aria-label="工作室菜单" title={wide ? undefined : '工作室菜单'}>
       <Settings2 size={glyph} />{wide && <span>{props.workspaceName || '我的工作室'}</span>}
       {(props.unreadMessages ?? 0) > 0 && <span className="side-unread">{props.unreadMessages! > 99 ? '99+' : props.unreadMessages}</span>}
      </button>
     </DropdownMenuTrigger>
     <DropdownMenuContent side={isMobile ? 'top' : 'right'} align="end">
      <DropdownMenuItem onSelect={() => goTo('messages')}><Mail />{props.unreadMessages ? `消息，${props.unreadMessages} 条未读` : '消息'}</DropdownMenuItem>
      <DropdownMenuItem onSelect={() => { closeMobile(); props.onHelp(); }}><HelpCircle />帮助</DropdownMenuItem>
      <DropdownMenuItem onSelect={() => { closeMobile(); props.onAccount(); }}><Settings2 />设置</DropdownMenuItem>
      {props.developer === true && <>
       <DropdownMenuSeparator />
       <DropdownMenuItem onSelect={() => goTo('features')}><ListChecks />功能与进度</DropdownMenuItem>
       <DropdownMenuItem onSelect={() => goTo('developer')}><Code2 />开发者中心</DropdownMenuItem>
      </>}
     </DropdownMenuContent>
    </DropdownMenu>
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
