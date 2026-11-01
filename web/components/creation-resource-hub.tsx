"use client";

import type { ReactNode } from 'react';
import { ChevronDown, Grid2X2, Plug, Sparkles } from 'lucide-react';
import { skills as catalogSkills, type Project, type Skill } from '@/lib/studio';
import type { NewProjectInput } from '@/lib/orafo/store';
import SkillLibrary from './skill-library';
import LocalTools from './local-tools';
import type { ToolDirectoryNavigationRequest } from './creative-tool-directory';
import './creation-resource-hub.css';

export type CreationResourcePane = 'skills' | 'tools' | 'connections';
export function CreationResourceSelector({ pane, onChange }: { pane: CreationResourcePane; onChange: (pane: CreationResourcePane) => void }) {
  const Icon = pane === 'skills' ? Sparkles : pane === 'tools' ? Grid2X2 : Plug;
  return <label className="crh-resource-select"><Icon className="crh-resource-mark" size={14} aria-hidden="true" /><select aria-label="创作资源类型" value={pane} onChange={event => onChange(event.target.value as CreationResourcePane)}><option value="skills">创作技能</option><option value="tools">创作工具</option><option value="connections">插件与连接</option></select><ChevronDown size={13} aria-hidden="true" /></label>;
}

export default function CreationResourceHub({ pane, filter, query, starred, onOpenSkill, onUseSkill, onStarSkill, onClearQuery, onResetFilters, onCreate, onProjects, navigationRequest, renderCreativeTool }: {
  pane: CreationResourcePane;
  filter: string;
  query: string;
  onResetFilters?: () => void;
  starred: string[];
  onOpenSkill: (skill: Skill) => void;
  onUseSkill: (skill: Skill) => void;
  onStarSkill: (id: string) => void;
  onClearQuery?: () => void;
  onCreate: (input: NewProjectInput, isCurrent: () => boolean) => Promise<Project | undefined>;
  onProjects: () => void;
  navigationRequest?: ToolDirectoryNavigationRequest;
  renderCreativeTool?: (id: string) => ReactNode;
}) {
  return <section className="creation-resource-hub crh" aria-label="创作资源">
    <details><summary>资源目录说明</summary><p className="crh-entry-note" role="note">技能是可试用的创作模板与流程；工具是本机创作能力目录；插件与连接只管理外接服务。开发者中心里的「创作团队」配置成员权限，不在此列表执行。</p></details>
    <div hidden={pane !== 'skills'}>
      <SkillLibrary embedded skills={catalogSkills} filter={filter} query={query} starred={starred} onOpen={onOpenSkill} onTry={onUseSkill} onStar={onStarSkill} onClearQuery={onClearQuery} onResetFilters={onResetFilters} />
    </div>
    <div hidden={pane === 'skills'}><LocalTools renderCreativeTool={renderCreativeTool} embedded active={pane !== 'skills'} pane={pane === 'connections' ? 'connections' : 'tools'} navigationRequest={navigationRequest} onCreate={onCreate} onProjects={onProjects} /></div>
  </section>;
}
