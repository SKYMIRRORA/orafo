"use client";

import { useRef, useState } from 'react';
import { ArrowUp, BookOpen, ChevronRight, Info, Play, Search, Settings2, X } from 'lucide-react';
import { useSession } from './auth-gate';
import CreativeTeamCenter, { type TeamConfigurationNavigation } from './creative-team-center';
import DeveloperAgentRunner from './developer-agent-runner';
import type { AgentRunNavigation } from '@/lib/orafo/developer-agent-runner';
import { ResourceTagFilter, ResourceTags } from './resource-tags';
import { resourceTagOptions } from '@/lib/orafo/resource-tags';
import { filterSystemAgents, SYSTEM_AGENT_CATALOG, SYSTEM_AGENT_CATALOG_REVISION, systemAgentTags, type SystemAgentDefinition } from '@/lib/orafo/developer-agent-catalog';
import './developer-agent-directory.css';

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
 const [selection, setSelection] = useState(SYSTEM_AGENT_CATALOG[0]?.personaId ?? '');
 const [pane, setPane] = useState<'directory' | 'management' | 'run'>('directory');
 const [managementRequest, setManagementRequest] = useState<TeamConfigurationNavigation | null>(null);
 const [runRequest, setRunRequest] = useState<AgentRunNavigation | null>(null);
 const search = useRef<HTMLInputElement>(null);
 const listHeading = useRef<HTMLHeadingElement>(null);
 const detailHeading = useRef<HTMLHeadingElement>(null);
 const searched = filterSystemAgents(SYSTEM_AGENT_CATALOG, query);
 const visible = filterSystemAgents(searched, '', tag);
 const options = resourceTagOptions(searched.map(agent => ({ tags: systemAgentTags(agent.personaId) })));
 const selected = visible.find(agent => agent.personaId === selection) ?? visible[0];

 function choose(agent: SystemAgentDefinition) {
  setSelection(agent.personaId);
  if (window.matchMedia('(max-width: 760px)').matches) requestAnimationFrame(() => {
   detailHeading.current?.focus({ preventScroll: true });
   detailHeading.current?.scrollIntoView({ block: 'start' });
  });
 }
 function reset() { setQuery(''); setTag(''); search.current?.focus(); }
 function manage(personaId: string) {
  setManagementRequest({ id: crypto.randomUUID(), personaId });
  setPane('management');
 }
 function run(personaId: string) { setRunRequest({ id: crypto.randomUUID(), personaId }); setPane('run'); }

 return <section className="system-agent-directory" aria-label="系统智能体目录">
  <div className="sad-content">
   <header className="sad-heading"><h1>系统智能体</h1><p>按职责和用途查找智能体，维护本工作室的专业配置。</p></header>
   <nav className="sad-tabs" aria-label="系统智能体分区"><button type="button" aria-current={pane === 'directory' ? 'page' : undefined} onClick={() => setPane('directory')}><BookOpen size={16} aria-hidden="true" />职责目录</button><button type="button" aria-current={pane === 'management' ? 'page' : undefined} onClick={() => managementRequest ? setPane('management') : manage(selected?.personaId ?? SYSTEM_AGENT_CATALOG[0].personaId)}><Settings2 size={16} aria-hidden="true" />配置管理</button><button type="button" aria-current={pane === 'run' ? 'page' : undefined} onClick={() => runRequest ? setPane('run') : run(selected?.personaId ?? SYSTEM_AGENT_CATALOG[0].personaId)}><Play size={16} aria-hidden="true" />运行岗位</button></nav>
   <div className="sad-notice"><Info size={17} aria-hidden="true" /><p><strong>配置由开发者维护</strong><span>职责目录展示内置规则。配置管理读取当前工作室修订；保存后仍需校验、试装配和明确启用，才会改变新的任务。</span></p></div>
   <div hidden={pane !== 'directory'}>
   <div className="sad-toolbar">
    <label className="sad-search"><Search size={17} aria-hidden="true" /><input ref={search} type="search" aria-label="搜索系统智能体" value={query} placeholder="搜索岗位、姓名或用途" onChange={event => setQuery(event.target.value)} />{query && <button type="button" aria-label="清空智能体搜索" onClick={() => { setQuery(''); search.current?.focus(); }}><X size={15} aria-hidden="true" /></button>}</label>
    <ResourceTagFilter options={options} selected={tag} onSelect={setTag} label="智能体用途" />
   </div>
   {!visible.length ? <div className="sad-empty" role="status"><Search size={28} strokeWidth={1.5} aria-hidden="true" /><h2>没有匹配的智能体</h2><p>换个职责关键词，或清除筛选后继续查看。</p><button type="button" onClick={reset}>清除筛选</button></div> : <div className="sad-layout">
    <aside className="sad-directory" aria-label="系统岗位列表">
     <div className="sad-directory-heading"><h2 ref={listHeading} tabIndex={-1}>岗位</h2><span>选择查看职责</span></div>
     <ul className="sad-agent-list">{visible.map(agent => <li key={agent.personaId}><button type="button" className="sad-agent-row" aria-current={selected?.personaId === agent.personaId ? 'true' : undefined} onClick={() => choose(agent)}>
      <span className="sad-agent-identity"><strong>{agent.title}</strong><span>{agent.name}</span><ChevronRight size={15} aria-hidden="true" /></span>
      <ResourceTags tags={systemAgentTags(agent.personaId)} />
     </button></li>)}</ul>
    </aside>
    {selected && <article className="sad-detail" aria-label={`${selected.title}岗位详情`} key={selected.personaId}>
     <button type="button" className="sad-back-to-list" onClick={() => { listHeading.current?.focus({ preventScroll: true }); listHeading.current?.scrollIntoView({ block: 'start' }); }}><ArrowUp size={14} aria-hidden="true" />返回岗位列表</button>
     <header className="sad-detail-heading"><span className="sad-persona-name">{selected.name}</span><h2 ref={detailHeading} tabIndex={-1}>{selected.title}</h2><ResourceTags tags={systemAgentTags(selected.personaId)} /></header>
     <div className="sad-detail-actions"><button type="button" className="sad-manage-agent" onClick={() => manage(selected.personaId)}><Settings2 size={15} aria-hidden="true" />管理此岗位<ChevronRight size={15} aria-hidden="true" /></button><button type="button" className="sad-run-agent" onClick={() => run(selected.personaId)}><Play size={15} aria-hidden="true" />运行此岗位</button></div>
     <section className="sad-purpose"><h3>负责什么</h3><p>{selected.purpose}</p></section>
     <details className="sad-rules" open><summary><BookOpen size={17} aria-hidden="true" /><span>岗位专业规则</span><ChevronRight size={16} aria-hidden="true" /></summary><div className="sad-rule-body"><p>{selected.professionalPrompt}</p></div></details>
     {selected.specialtyProfiles.length > 0 && <section className="sad-specialties"><h3>专项方法</h3>{selected.specialtyProfiles.map(profile => <details className="sad-rules sad-specialty" key={profile.id}><summary><span>{profile.title}</span><ChevronRight size={16} aria-hidden="true" /></summary><div className="sad-rule-body"><p>{profile.professionalPrompt}</p>{profile.qualityChecklist.length > 0 && <><h4>检查要点</h4><ul>{profile.qualityChecklist.map((item, index) => <li key={`${index}:${item}`}>{item}</li>)}</ul></>}</div></details>)}</section>}
     <footer className="sad-definition-source"><span>内置定义</span><dl><div><dt>岗位标识</dt><dd>{selected.personaId}</dd></div><div><dt>目录版本</dt><dd>{SYSTEM_AGENT_CATALOG_REVISION}</dd></div></dl></footer>
    </article>}
   </div>}
   </div>
   {managementRequest && <div className="sad-management-panel" hidden={pane !== 'management'}><CreativeTeamCenter onOpenProject={onOpenProject} selectionRequest={managementRequest} onRunPersona={run} embedded /></div>}
   {runRequest && <div className="sad-run-panel" hidden={pane !== 'run'}><DeveloperAgentRunner selectionRequest={runRequest} active={pane === 'run'} onManagePersona={manage} onOpenProject={onOpenProject} /></div>}
  </div>
 </section>;
}
