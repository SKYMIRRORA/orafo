"use client";

import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { Activity, ArrowDownUp, BookOpen, Box, BrainCircuit, Compass, FolderOpen, HelpCircle, Images, LayoutDashboard, Mail, PanelsTopLeft, PanelLeft, Plus, ScanLine, Settings2, Sparkles, X } from 'lucide-react';
import { Sidebar, SidebarContent, SidebarFooter, SidebarHeader, SidebarProvider, useSidebar } from '@/components/ui/sidebar';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import './studio-sidebar.css';

const SIDEBAR_AUTO_COLLAPSE = 1024;
const SIDEBAR_COOKIE = 'sidebar_state';
type StudioView = 'tools' | 'account' | 'storage' | 'transfers' | 'help' | 'feedback' | 'contact' | 'assets' | 'home' | 'projects' | 'explore' | 'editor' | 'skills' | 'skill' | 'console' | 'knowledge' | 'director' | 'messages' | 'council';
type StudioSidebarProps = {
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
 owner?: boolean;
};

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
  <SidebarProvider className={className} open={open} onOpenChange={next => {
   preference.current = next;
   setOpen(next);
  }} style={{ '--sidebar-width': '232px', '--sidebar-width-icon': '64px' } as CSSProperties}>
   {children}
  </SidebarProvider>
 );
}

export function StudioSidebar(props: StudioSidebarProps) {
 return <Sidebar className="studio-sidebar" collapsible="icon"><StudioSidebarBody {...props} /></Sidebar>;
}

function StudioSidebarBody(props: StudioSidebarProps) {
 const { state, toggleSidebar, isMobile, setOpenMobile } = useSidebar();
 const collapsed = !isMobile && state === 'collapsed';
 const workspaceName = props.workspaceName || '我的工作室';
 const unread = Math.max(0, Math.floor(props.unreadMessages || 0));
 const act = (action: () => void) => () => {
  if (isMobile) setOpenMobile(false);
  action();
 };
 const navigate = (view: StudioView) => act(() => props.onNavigate(view));
 const item = (label: string, icon: ReactNode, action: () => void, active = false) => (
  <NavButton label={label} collapsed={collapsed} active={active} onClick={action}>
   {icon}<span className="sn-label">{label}</span>
  </NavButton>
 );
 return (
  <div className="sn-shell" data-collapsed={collapsed}>
   <SidebarHeader className="sn-header">
    {!collapsed && <button type="button" className="sn-brand" onClick={navigate('home')} aria-label="ORAFO 首页">
     <svg width="22" height="22" viewBox="0 0 28 28" fill="none" aria-hidden="true"><path d="M12 3 2 14l10 11 10-11L12 3Z" stroke="currentColor" strokeWidth="1.7"/><path d="M16 3 6 14l10 11 10-11L16 3Z" stroke="currentColor" strokeWidth="1.7"/></svg>
     <span>ORAFO</span>
    </button>}
    <NavButton className="sn-toggle" label={isMobile ? '关闭导航' : collapsed ? '展开侧边栏' : '收起侧边栏'} collapsed={collapsed} expanded={isMobile ? undefined : !collapsed} onClick={isMobile ? () => setOpenMobile(false) : toggleSidebar}>
     {isMobile ? <X size={18} /> : <PanelLeft size={18} />}
    </NavButton>
   </SidebarHeader>
   <div className="sn-create">
    <NavButton label="新建创作" collapsed={collapsed} onClick={act(props.onNew)}><Plus size={16} /><span className="sn-label">新建创作</span></NavButton>
   </div>
   <SidebarContent className="sn-content">
    <nav aria-label="主导航" className="sn-nav">
     <div className="sn-group" role="group" aria-label="我的创作">
      {item('首页', <LayoutDashboard />, navigate('home'), props.view === 'home')}
      {item('项目', <FolderOpen />, navigate('projects'), props.view === 'projects')}
      {item('资产', <Images />, act(props.onAssets), props.view === 'assets' || !!props.assetView)}
      {item('传输台', <ArrowDownUp />, navigate('transfers'), props.view === 'transfers')}
     </div>
     <div className="sn-group" role="group" aria-label="创作工具">
      <span className="sn-section" aria-hidden="true">创作</span>
      {item('画布工作台', <PanelsTopLeft />, act(props.onCanvas), props.view === 'editor')}
      {item('3D导演台', <Box />, navigate('director'), props.view === 'director')}
      {item('创作工具', <ScanLine />, navigate('tools'), props.view === 'tools')}
      {item('创作技能', <Sparkles />, navigate('skills'), props.view === 'skills' || props.view === 'skill')}
     </div>
     <div className="sn-group" role="group" aria-label="探索与学习">
      <span className="sn-section" aria-hidden="true">探索</span>
      {item('灵感广场', <Compass />, navigate('explore'), props.view === 'explore' && !props.assetView)}
      {item('创作知识库', <BookOpen />, navigate('knowledge'), props.view === 'knowledge')}
     </div>
     <div className="sn-group" role="group" aria-label="工作室管理">
      <span className="sn-section" aria-hidden="true">工作室</span>
      {props.owner && item('智囊团', <BrainCircuit />, navigate('council'), props.view === 'council')}
      {item('参数台', <Activity />, navigate('console'), props.view === 'console')}
     </div>
    </nav>
   </SidebarContent>
   <SidebarFooter className="sn-footer">
    <div className="sn-utilities">
     <NavButton label={unread ? `消息，${unread} 条未读` : '消息'} collapsed={collapsed} active={props.view === 'messages'} onClick={navigate('messages')}>
      <span className="sn-icon"><Mail size={18} />{unread > 0 && collapsed && <i className="sn-unread-dot" />}</span>
      <span className="sn-label">消息</span>
      {unread > 0 && !collapsed && <span className="sn-unread">{unread > 99 ? '99+' : unread}</span>}
     </NavButton>
     {item('帮助', <HelpCircle />, act(props.onHelp), ['help', 'feedback', 'contact'].includes(props.view))}
    </div>
    <NavButton className="sn-workspace" label={`工作室设置：${workspaceName}`} collapsed={collapsed} onClick={act(props.onAccount)}>
     <Settings2 size={16} />
     <span className="sn-workspace-label">{workspaceName}</span>
    </NavButton>
   </SidebarFooter>
  </div>
 );
}

function NavButton({ className, label, active, expanded, onClick, collapsed, children }: {
 className?: string;
 label: string;
 active?: boolean;
 expanded?: boolean;
 onClick: () => void;
 collapsed: boolean;
 children: ReactNode;
}) {
 const button = <button type="button" className={['sn-button', className].filter(Boolean).join(' ')} aria-label={label} aria-current={active ? 'page' : undefined} aria-expanded={expanded} onClick={onClick}>{children}</button>;
 return collapsed ? <Tooltip delayDuration={180}><TooltipTrigger asChild>{button}</TooltipTrigger><TooltipContent side="right" sideOffset={10}>{label}</TooltipContent></Tooltip> : button;
}
