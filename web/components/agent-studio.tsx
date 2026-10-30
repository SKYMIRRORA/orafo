"use client";

import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { ArrowLeft, BookOpen, Braces, MessageSquare, Play, Settings2, ShieldCheck, Wrench } from 'lucide-react';
import { useSession } from './auth-gate';
import DeveloperAgentRunner from './developer-agent-runner';
import SpecialtyRunner from './specialty-runner';
import { specialtyTasks } from '@/lib/orafo/specialty-runner';
import { PersonalAgentWorkspace } from './assistant/personal-agent-workspace';
import { usePersonalAgentRuntime } from '@/lib/orafo/use-personal-agent-runtime';
import { useLocalConversationDraft } from '@/lib/orafo/use-local-conversation-draft';
import { cacheScopeNamespace, useCacheScope } from '@/lib/orafo/cache';
import { listProjectRows } from '@/lib/orafo/projects';
import { agentCardLine, agentMark, agentTone } from '@/lib/orafo/agent-presentation';
import { systemAgentTags, type SystemAgentDefinition } from '@/lib/orafo/developer-agent-catalog';
import { ResourceTags } from './resource-tags';
import './agent-studio.css';

export type AgentConfigurationSection = 'prompt' | 'tools' | 'parameters' | 'all';
type StudioTab = 'configuration' | 'conversation' | 'production' | 'specialty';
export type AgentStudioProps = {
  agent: SystemAgentDefinition;
  onBack: () => void;
  onOpenProject: (id: string) => void;
  backLabel?: string;
  initialTab?: StudioTab;
  renderConfiguration: (section: AgentConfigurationSection, onRun: () => void) => ReactNode;
};

/** Both directories open this same persona workspace; private history remains actor scoped. */
export default function AgentStudio(props: AgentStudioProps) {
  const { session } = useSession();
  if (session.developer !== true) return null;
  return <MemberStudio key={`${session.workspace.id}:${session.user.id}:${props.agent.personaId}`} {...props} />;
}

function MemberStudio({ agent, onBack, onOpenProject, backLabel = '全部智能体', initialTab = 'configuration', renderConfiguration }: AgentStudioProps) {
  const { refreshDeveloperAccess } = useSession();
  const verifiedScope = useCacheScope();
  const namespace = verifiedScope ? cacheScopeNamespace(verifiedScope) : null;
  const memberNamespace = namespace ? `${namespace}:member:${agent.personaId}` : null;
  const [tab, setTab] = useState<StudioTab>(initialTab);
  const [specialtyOpened, setSpecialtyOpened] = useState(initialTab === 'specialty');
  const [section, setSection] = useState<AgentConfigurationSection>('prompt');
  const [productionOpened, setProductionOpened] = useState(initialTab === 'production');
  const [projects, setProjects] = useState<{ id: string; title: string }[]>([]);
  const [projectsReady, setProjectsReady] = useState(false);
  const [projectError, setProjectError] = useState('');
  const [projectReload, setProjectReload] = useState(0);
  const draftRef = useRef<ReturnType<typeof useLocalConversationDraft>['client'] | null>(null);
  const runtime = usePersonalAgentRuntime(namespace, id => {
    const store = draftRef.current;
    if (store?.scope.namespace === memberNamespace && store.scope.threadId === 'new') store.copyToThread(id);
  }, agent.personaId);
  const localDraft = useLocalConversationDraft({ namespace: memberNamespace ?? 'unverified', threadId: runtime.currentConversationId ?? 'new', surface: 'personal' }, undefined, !!memberNamespace);
  draftRef.current = localDraft.client;
  const runRequest = useMemo(() => ({ id: crypto.randomUUID(), personaId: agent.personaId }), [agent.personaId]);
  const heading = useRef<HTMLHeadingElement>(null);
  const [ground, ink] = agentTone(agent.personaId);
  const configured = tab === 'configuration';

  useEffect(() => { heading.current?.focus({ preventScroll: true }); }, []);
  useEffect(() => { runtime.setPolling(tab !== 'production' && tab !== 'specialty'); }, [tab, runtime.setPolling]);
  useEffect(() => {
    if (!namespace) return;
    let alive = true;
    setProjectError(''); setProjectsReady(false);
    listProjectRows('active').then(rows => { if (alive) { setProjects(rows.map(row => ({ id: row.id, title: row.name }))); setProjectsReady(true); } }).catch(() => {
      if (alive) { setProjects([]); setProjectsReady(true); setProjectError('项目列表暂时没有读出来。可先讨论，或重新读取后选择项目。'); }
    });
    return () => { alive = false; };
  }, [namespace, projectReload]);

  const openProduction = () => { setProductionOpened(true); setTab('production'); };
  const chooseSection = (next: AgentConfigurationSection) => { setSection(next); setTab('configuration'); };
  const beforeSend = async () => {
    localDraft.client.flush();
    if (!localDraft.client.getSnapshot().saved) throw new Error('请求草稿尚未保存，请保留原文后重试。');
    if (!await refreshDeveloperAccess()) throw new Error('开发者权限已失效，请恢复权限后重新读取。');
  };
  const onDraftSubmit = (text: string) => {
    const source = localDraft.client, receipt = source.captureSubmission(text);
    return () => { source.clearAccepted(receipt); const current = draftRef.current; if (current?.scope.namespace === source.scope.namespace) current.clearAccepted(receipt); };
  };

  return <article className={`agent-studio${configured ? ' is-configuring' : ''}`} data-studio-view={tab} aria-label={`${agent.title}详情`}>
    <div className="as-layout">
      <aside className="as-sidebar" aria-label="成员与工作导航">
        <button type="button" className="as-back" onClick={onBack}><ArrowLeft size={16} aria-hidden="true" />{backLabel}</button>
        <header className="as-header">
          <span className="as-avatar" style={{ background: ground, color: ink }} aria-hidden="true">{agentMark(agent.name)}</span>
          <div className="as-heading"><h1 ref={heading} tabIndex={-1}>{agent.name}</h1><span>{agent.title}</span></div>
        </header>
        <p className="as-role-purpose">{agentCardLine(agent.personaId, agent.purpose)}</p>
        <ResourceTags tags={systemAgentTags(agent.personaId)} />
        <nav className="as-navigation" aria-label="成员工作区">
          <button type="button" aria-current={configured && section === 'prompt' ? 'page' : undefined} onClick={() => chooseSection('prompt')}><BookOpen size={16} aria-hidden="true" />提示词</button>
          <button type="button" aria-current={configured && section === 'tools' ? 'page' : undefined} onClick={() => chooseSection('tools')}><Wrench size={16} aria-hidden="true" />工具</button>
          <button type="button" aria-current={configured && section === 'parameters' ? 'page' : undefined} onClick={() => chooseSection('parameters')}><Braces size={16} aria-hidden="true" />参数</button>
          <button type="button" aria-current={tab === 'conversation' ? 'page' : undefined} onClick={() => setTab('conversation')}><MessageSquare size={16} aria-hidden="true" />对话与历史</button>
          <button type="button" aria-current={tab === 'production' ? 'page' : undefined} onClick={openProduction}><Play size={16} aria-hidden="true" />专业制作</button>
          {specialtyTasks.some(row => row.personaId === agent.personaId) && <button type="button" aria-current={tab === 'specialty' ? 'page' : undefined} onClick={() => { setSpecialtyOpened(true); setTab('specialty'); }}><ShieldCheck size={16} aria-hidden="true" />专项检查</button>}
        </nav>
        <span className="as-access"><ShieldCheck size={14} aria-hidden="true" />需服务端开发者会话</span>
      </aside>
      <div className="as-main">
    <div className={`as-workspace${configured ? ' has-preview' : ''}`}>
      <div className="as-configuration" hidden={!configured}>
        <header className="as-section-heading"><h2>{section === 'tools' ? '工具与合同' : section === 'parameters' ? '运行参数与来源' : '专业提示与职责'}</h2><p>{section === 'tools' ? '核对岗位可用工具与合同绑定。保存为独立修订后，须明确启用才会影响新派发；停止新派发不取消已在跑的原运行。' : section === 'parameters' ? '设定任务范围、执行上限与参考来源。此处改动须保存修订并启用后生效，不会自动采用结果。' : '编辑专业系统提示、职责与交付标准。内容先落在本页草稿，保存后生成可核对的修订号。'}</p></header>
        {renderConfiguration(section, openProduction)}
        {section === 'prompt' && agent.specialtyProfiles.length > 0 && <section className="as-specialties" aria-label="岗位专项参考"><h2>权威目录中的专项参考</h2><p className="as-specialty-lead">只读对照系统岗位定义；实际执行以已启用的保存修订为准，不以本页展开内容直接派发。</p>{agent.specialtyProfiles.map(profile => <details key={profile.id}><summary>{profile.title}</summary><p>{profile.professionalPrompt}</p>{profile.qualityChecklist.length > 0 && <ul>{profile.qualityChecklist.map(item => <li key={item}>{item}</li>)}</ul>}</details>)}</section>}
      </div>
      <section className="as-conversation" hidden={tab === 'production' || tab === 'specialty'} aria-label="成员对话与执行">
        {projectError && <div className="as-project-error" role="status"><p>{projectError}</p><button type="button" onClick={() => setProjectReload(n => n + 1)}>重新读取项目</button></div>}
        {!namespace ? <div className="as-unverified" role="status"><Settings2 size={24} aria-hidden="true" /><p>正在核对当前账号与工作室范围。</p><p>核对通过后才能读取此岗位的私有对话与草稿；owner 身份本身不开放开发者工具。</p></div> : <PersonalAgentWorkspace controller={runtime} projects={projects} projectsReady={projectsReady} namespace={memberNamespace} name={agent.name} member={{ personaId: agent.personaId, title: agent.title }} compact={configured} onExpand={configured ? () => setTab('conversation') : undefined} sendingUnavailable={runtime.error?.includes('当前服务尚未支持')} draft={localDraft.snapshot.text} onDraftChange={localDraft.client.setText} onDraftSubmit={onDraftSubmit} draftStatus={{ snapshot: localDraft.snapshot, onRestore: localDraft.client.restore, onConfirmSources: localDraft.client.confirmSources }} beforeSend={beforeSend} onOpenProject={onOpenProject} />}
      </section>
    </div>
    {productionOpened && <div className="as-production" hidden={tab !== 'production'}><DeveloperAgentRunner selectionRequest={runRequest} active={tab === 'production'} onManagePersona={() => chooseSection('prompt')} onOpenProject={onOpenProject} /></div>}
    {specialtyOpened && <div className="as-production" hidden={tab !== 'specialty'}><SpecialtyRunner personaId={agent.personaId} active={tab === 'specialty'} onManage={() => chooseSection('tools')} /></div>}
      </div>
    </div>
  </article>;
}
