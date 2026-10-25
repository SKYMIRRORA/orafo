"use client";

import { Grid2X2, Plug, Search, Sparkles, X } from 'lucide-react';
import { skillFilters, skills as catalogSkills, type Project, type Skill } from '@/lib/studio';
import type { NewProjectInput } from '@/lib/orafo/store';
import { LOCAL_TOOLS, LOCAL_CONNECTION_TOOLS } from '@/lib/orafo/local-tool-catalog';
import { LOCAL_UTILITIES } from '@/lib/orafo/local-utility-catalog';
import { FunctionHelp } from './function-help';
import SkillLibrary from './skill-library';
import LocalTools from './local-tools';
import type { ToolDirectoryNavigationRequest } from './creative-tool-directory';
import './creation-resource-hub.css';

export type CreationResourcePane = 'skills' | 'tools' | 'connections';
const panes = [
  { id: 'skills', name: '创作技能', Icon: Sparkles },
  { id: 'tools', name: '创作工具', Icon: Grid2X2 },
  { id: 'connections', name: '插件与连接', Icon: Plug },
] as const;

export default function CreationResourceHub({ pane, onPaneChange, filter, onFilterChange, query, onQueryChange, starred, onOpenSkill, onUseSkill, onStarSkill, onCreate, onProjects, navigationRequest }: {
  pane: CreationResourcePane;
  onPaneChange: (pane: CreationResourcePane) => void;
  filter: string;
  onFilterChange: (filter: string) => void;
  query: string;
  onQueryChange: (query: string) => void;
  starred: string[];
  onOpenSkill: (skill: Skill) => void;
  onUseSkill: (skill: Skill) => void;
  onStarSkill: (id: string) => void;
  onCreate: (input: NewProjectInput, isCurrent: () => boolean) => Promise<Project | undefined>;
  onProjects: () => void;
  navigationRequest?: ToolDirectoryNavigationRequest;
}) {
  const counts = { skills: catalogSkills.length, tools: LOCAL_TOOLS.length + LOCAL_UTILITIES.length, connections: LOCAL_CONNECTION_TOOLS.length };
  return <section className="creation-resource-hub crh" aria-label="创作资源">
    <header className="crh-heading"><div><h1>创作资源</h1><p>从一个技能或工具开始，把想法带进作品。</p></div><FunctionHelp topic={pane} /></header>
    <nav className="crh-panes" aria-label="创作资源类型">{panes.map(({ id, name, Icon }) => <button type="button" key={id} aria-pressed={pane === id} onClick={() => { if (pane !== id) onPaneChange(id); }}><Icon size={16} aria-hidden="true" /><span>{name}</span><small>{counts[id]}</small></button>)}</nav>
    <div hidden={pane !== 'skills'}>
      <div className="crh-toolbar"><nav className="crh-categories" aria-label="技能分类">{skillFilters.map(item => <button type="button" key={item.id} aria-pressed={filter === item.id} onClick={() => onFilterChange(item.id)}>{item.name}</button>)}</nav><label className="crh-search"><Search size={15} aria-hidden="true" /><input type="search" value={query} onChange={event => onQueryChange(event.target.value)} placeholder="搜索技能、用途或标签" aria-label="搜索创作技能" />{query && <button type="button" aria-label="清空技能搜索" onClick={() => onQueryChange('')}><X size={14} /></button>}</label></div>
      <SkillLibrary embedded skills={catalogSkills} filter={filter} query={query} starred={starred} onOpen={onOpenSkill} onTry={onUseSkill} onStar={onStarSkill} />
    </div>
    <div hidden={pane === 'skills'}><LocalTools embedded active={pane !== 'skills'} pane={pane === 'connections' ? 'connections' : 'tools'} navigationRequest={navigationRequest} onCreate={onCreate} onProjects={onProjects} /></div>
  </section>;
}
