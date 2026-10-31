"use client";

import type { MouseEvent, ReactNode } from 'react';
import { ChevronDown, LayoutTemplate, Plus } from 'lucide-react';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { isKnowledgeDestination, studioPrimaryDestination } from '@/lib/orafo/studio-navigation';
import './studio-secondary-nav.css';

type SecondaryView = 'knowledge' | 'explore' | 'assets' | 'creative-admin' | 'skills' | 'projects' | 'director';

// Normal clicks preserve the private shell's existing route actions. Native
// links also support copied URLs, browser history and modified/new-tab clicks.
function SecondaryLink({ href, active, onNavigate, title, children }: {
  href: string;
  active?: boolean;
  onNavigate?: () => void;
  title?: string;
  children: ReactNode;
}) {
  const follow = (event: MouseEvent<HTMLAnchorElement>) => {
    if (!onNavigate || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    onNavigate();
  };
  return <a href={href} aria-current={active ? 'page' : undefined} title={title} onClick={follow}>{children}</a>;
}

export function StudioSecondaryNav({ view, onNavigate, onCommunity, onNew, onBlank }: {
  view: string;
  onNavigate?: (view: SecondaryView) => void;
  onCommunity?: () => void;
  onNew?: () => void;
  onBlank?: () => void;
}) {
  const destination = studioPrimaryDestination(view);
  const action = (next: SecondaryView) => onNavigate ? () => onNavigate(next) : undefined;
  if (destination === 'home') return <div className="studio-secondary-nav">
    <DropdownMenu>
      <DropdownMenuTrigger asChild><button type="button" className="secondary-button" aria-label="首页新建菜单" disabled={!onNew && !onBlank}><Plus size={16} />新建<ChevronDown size={16} /></button></DropdownMenuTrigger>
      <DropdownMenuContent align="start">
        <DropdownMenuItem onSelect={onNew} disabled={!onNew}><Plus />新建创作</DropdownMenuItem>
        <DropdownMenuItem onSelect={onBlank} disabled={!onBlank}><LayoutTemplate />空白画布</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  </div>;
  // Keep WEB3's legacy workspace-scoped director link under projects. Opening
  // a project's director overlay still belongs to its CanvasAddMenu action.
  if (view === 'projects' || view === 'director') return <div className="studio-secondary-nav">
    <nav aria-label="项目二级导航">
      <SecondaryLink href="#projects" active={view === 'projects'} onNavigate={action('projects')}>{view === 'director' ? '返回项目' : '项目'}</SecondaryLink>
      <SecondaryLink href="#director" active={view === 'director'} onNavigate={action('director')} title="工作室范围的独立导演台；项目内导演台从画布添加菜单打开">3D导演台</SecondaryLink>
    </nav>
  </div>;
  if (destination !== 'discover') return null;
  const knowledge = isKnowledgeDestination(view === 'discover' ? 'knowledge' : view);
  return <div className="studio-secondary-nav studio-discover-nav">
    <nav aria-label="发现二级导航">
      <SecondaryLink href="#knowledge" active={knowledge} onNavigate={action('knowledge')}>知识库</SecondaryLink>
      <SecondaryLink href="#explore" active={view === 'explore'} onNavigate={action('explore')}>创意示例</SecondaryLink>
      <SecondaryLink href="#community" active={view === 'community'} onNavigate={onCommunity}>社区</SecondaryLink>
      <SecondaryLink href="#assets" active={view === 'assets' || view === 'asset-management'} onNavigate={action('assets')}>素材</SecondaryLink>
      <SecondaryLink href="#creative-admin" active={view === 'creative-admin'} onNavigate={action('creative-admin')}>创作管理员</SecondaryLink>
    </nav>
    {knowledge && <nav aria-label="知识库二级导航">
      <SecondaryLink href="#knowledge" active={view === 'knowledge' || view === 'discover'} onNavigate={action('knowledge')}>知识文档</SecondaryLink>
      <SecondaryLink href="#skills" active={view !== 'knowledge' && view !== 'discover'} onNavigate={action('skills')}>创作资源</SecondaryLink>
    </nav>}
  </div>;
}
