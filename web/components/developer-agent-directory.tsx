"use client";

import { useEffect, useMemo, useRef, useState } from 'react';
import { ChevronRight, Search, X } from 'lucide-react';
import { navigateHash } from '@/lib/orafo/community-routing';
import { useSession } from './auth-gate';
import CreativeTeamCenter, { type TeamConfigurationNavigation } from './creative-team-center';
import AgentStudio from './agent-studio';
import { agentCardLine, agentMark, agentTone } from '@/lib/orafo/agent-presentation';
import { ResourceTags } from './resource-tags';
import { resourceTagOptions } from '@/lib/orafo/resource-tags';
import { filterSystemAgents, SYSTEM_AGENT_CATALOG, systemAgentTags, type SystemAgentDefinition } from '@/lib/orafo/developer-agent-catalog';
import './developer-agent-directory.css';

function agentPageId() {
 const match = location.hash.match(/^#developer\/agents\/([^/]+)$/);
 if (!match) return '';
 let id: string;
 try { id = decodeURIComponent(match[1]); } catch { return ''; }
 return SYSTEM_AGENT_CATALOG.some(agent => agent.personaId === id) ? id : '';
}

/** The parent refreshes the developer grant; this view also rejects a stale non-developer session. */
type Props = { onOpenProject: (id: string) => void };

export default function DeveloperAgentDirectory({ onOpenProject }: Props) {
 const { session } = useSession();
 if (session.developer !== true) return null;
 return <SystemAgentDirectory key={`${session.workspace.id}:${session.user.id}`} onOpenProject={onOpenProject} />;
}

function SystemAgentDirectory({ onOpenProject }: Props) {
 const [query, setQuery] = useState('');
 const [tag, setTag] = useState('');
 const [personaId, setPersonaId] = useState(agentPageId);
 const managementRequest = useMemo<TeamConfigurationNavigation>(() => ({ id: crypto.randomUUID(), personaId }), [personaId]);
 const search = useRef<HTMLInputElement>(null);
 const listHeading = useRef<HTMLHeadingElement>(null);
 const searched = filterSystemAgents(SYSTEM_AGENT_CATALOG, query);
 const visible = filterSystemAgents(searched, '', tag);
 const options = resourceTagOptions(searched.map(agent => ({ tags: systemAgentTags(agent.personaId) })));
 const categories = resourceTagOptions(SYSTEM_AGENT_CATALOG.map(agent => ({ tags: systemAgentTags(agent.personaId) })));
 const pageAgent = SYSTEM_AGENT_CATALOG.find(agent => agent.personaId === personaId) ?? null;
 useEffect(() => {
  const sync = () => { const next = agentPageId(); setPersonaId(next); };
  window.addEventListener('hashchange', sync);
  window.addEventListener('popstate', sync);
  return () => { window.removeEventListener('hashchange', sync); window.removeEventListener('popstate', sync); };
 }, []);
 useEffect(() => {
  if (!visible.length && (query || tag)) requestAnimationFrame(() => listHeading.current?.focus({ preventScroll: true }));
 }, [visible.length, query, tag]);
 function openAgentCard(agent: SystemAgentDefinition) { navigateHash(`developer/agents/${agent.personaId}`); }
 function reset() { setQuery(''); setTag(''); search.current?.focus(); }
 function leavePage() { navigateHash('developer/agents'); }

 return <section className="system-agent-directory" aria-label="系统智能体目录">
  <div className="sad-content">
   {pageAgent && <AgentStudio key={pageAgent.personaId} agent={pageAgent} onBack={leavePage} onOpenProject={onOpenProject} renderConfiguration={(section, onRun) => <CreativeTeamCenter onOpenProject={onOpenProject} selectionRequest={managementRequest} section={section} onRunPersona={onRun} embedded />} />}
   {!pageAgent && <>
   <header className="sad-heading"><h1>智能体</h1><p>按职责查找系统岗位定义，进入工作台配置、对话与专业运行。本目录只列职责与专业档，不显示启用或可执行状态；启停在配置页按已保存修订明确操作。</p></header>
   <div className="sad-directory-layout"><aside className="sad-filter-panel" aria-label="智能体职责分类"><h2>职责分类</h2><nav><button type="button" aria-pressed={!tag} onClick={() => setTag('')}><span>全部岗位</span><small>{searched.length}</small></button>{categories.map(option => <button type="button" key={option.tag} aria-pressed={tag === option.tag} onClick={() => setTag(option.tag)}><span>{option.tag}</span><small>{options.find(row => row.tag === option.tag)?.count ?? 0}</small></button>)}</nav><p>标签只用于查找职责；不表示已启用或可派发。点开卡片进入同一岗位工作台。</p></aside><div className="sad-directory-main"><div className="sad-toolbar">
    <label className="sad-search"><Search size={14} aria-hidden="true" /><input ref={search} type="search" aria-label="搜索系统智能体" value={query} placeholder="搜索角色或岗位" onChange={event => setQuery(event.target.value)} />{query && <button type="button" aria-label="清空智能体搜索" onClick={() => { setQuery(''); search.current?.focus(); }}><X size={13} aria-hidden="true" /></button>}</label>
    <p className="sad-count" role="status">{visible.length} / {SYSTEM_AGENT_CATALOG.length} 个岗位</p>
   </div>
   <div className="sad-filter-row"><label className="sad-mobile-type"><span>职责分类</span><select aria-label="智能体用途" value={tag} onChange={event => setTag(event.target.value)}><option value="">全部岗位</option>{categories.map(option => <option key={option.tag} value={option.tag}>{option.tag}</option>)}</select></label><p>{tag || '全部职责'} · 显示 {visible.length} 个{query && <span>搜索“{query}”</span>}</p>{(tag || query) && <button type="button" onClick={reset}>重置筛选</button>}</div>
   {!visible.length ? <div className="sad-empty" role="status" aria-live="polite"><h2 ref={listHeading} tabIndex={-1}>{query ? `没有匹配「${query}」的岗位` : tag ? `「${tag}」分类下没有岗位` : '没有可显示的岗位'}</h2><p>{query || tag ? `当前筛选没有结果。清除筛选后可回到全部 ${SYSTEM_AGENT_CATALOG.length} 个系统岗位。` : '目录为空。本页不使用占位岗位。'}</p>{(query || tag) ? <button type="button" onClick={reset}>清除筛选</button> : null}</div> : <div className="sad-grid" aria-label="系统岗位列表">
    <h2 className="sad-grid-label" ref={listHeading} tabIndex={-1}>全部岗位</h2>
    {visible.map(agent => {
     const [ground, ink] = agentTone(agent.personaId);
     return <article className="sad-card" key={agent.personaId}>
      <button type="button" className="sad-card-open" aria-label={`${agent.title}，${agent.name}`} onClick={() => openAgentCard(agent)}>
       <span className="sad-card-mark" style={{ background: ground, color: ink }} aria-hidden="true">{agentMark(agent.name)}</span>
       <span className="sad-card-copy">
        <span className="sad-card-title"><strong>{agent.name}</strong><ResourceTags tags={systemAgentTags(agent.personaId)} /></span>
        <span className="sad-card-role">{agent.title}</span>
        <small>{agentCardLine(agent.personaId, agent.purpose)}</small>
       </span>
       <ChevronRight className="sad-card-action" size={15} aria-hidden="true" />
      </button>
     </article>;
    })}
   </div>}
   </div></div></>}
  </div>
 </section>;
}
