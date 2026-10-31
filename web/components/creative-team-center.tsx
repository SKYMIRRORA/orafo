import { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowLeft, ArrowLeftRight, BookOpen, Check, ChevronRight, Clock3, FileCheck2, FlaskConical, Layers3, LoaderCircle, RefreshCw, Search, ShieldCheck, SlidersHorizontal, Users, X } from 'lucide-react';
import { useSession } from './auth-gate';
import { CreativeTeamClient, parseTeamCatalog, parseTeamComparison, parseTeamDocument, parseTeamEvaluations, parseTeamPreview, parseTeamTrace, parseTeamTraces, teamDefinitionSchema, teamError, teamJSON, teamQuery, teamRecipeSchema, type TeamAction, type TeamCatalog, type TeamComparison, type TeamDefinition, type TeamDocumentKind, type TeamDocumentView, type TeamDraft, type TeamEvaluations, type TeamIdentity, type TeamOperation, type TeamPreview, type TeamRecipe, type TeamRevision, type TeamTraceDetail, type TeamTraceList } from '@/lib/orafo/creative-team-center';
import { filterTeamPersonas, filterTeamRecipes, teamPersonaTags, teamRecipeTags } from '@/lib/orafo/creative-team-tags';
import { resourceTagOptions } from '@/lib/orafo/resource-tags';
import { ResourceTagFilter, ResourceTags } from './resource-tags';
import { TeamFixedCaseBuilder } from './creative-team-fixed-case';
import { teamFixedCaseComparison, teamFixedCaseComparisonMatches, teamFixedCaseComparisonProblem, type TeamFixedCase } from '@/lib/orafo/creative-team-fixed-case';
import { MEMBER_CONVERSATION_TOOLS } from '@/lib/orafo/creative-team-center';
import { loadTeamScopeBranches, loadTeamScopeProjects, type TeamScopeBranch, type TeamScopeProject } from '@/lib/orafo/team-scope-picker';
import { ExperimentsClient, experimentResultURL, type ExperimentDetail, type ExperimentSummary } from '@/lib/orafo/experiments';
import { newRecipeSlot, recipeDefinitionSelectable, recipeSlotTasks } from '@/lib/orafo/team-recipe-editor';
import { SYSTEM_AGENT_CATALOG } from '@/lib/orafo/developer-agent-catalog';
import { agentCardLine, agentMark, agentTone } from '@/lib/orafo/agent-presentation';
import { navigateHash } from '@/lib/orafo/community-routing';
import AgentStudio from './agent-studio';
import { listProjectRows } from '@/lib/orafo/projects';
import './creative-team-center.css';

export type TeamConfigurationNavigation = { id: string; personaId: string };
export type TeamConfigurationSection = 'prompt' | 'tools' | 'parameters' | 'all';
type Props = { onOpenProject: (id: string) => void; selectionRequest?: TeamConfigurationNavigation; embedded?: boolean; onRunPersona?: (personaId: string) => void; section?: TeamConfigurationSection };
type Selection = { kind: TeamDocumentKind; key: string };
const json = (value: unknown) => JSON.stringify(value, null, 2);
const short = (value?: string) => value ? `${value.slice(0, 10)}…` : '未记录';
const time = (value: string) => new Date(value).toLocaleString('zh-CN');
const states: Record<string, string> = { draft: '草案', validated: '已校验', staged: '已试装配', active: '生效中', retired: '已退役', disabled: '已停用', pending: '提交中', unknown: '结果待核对', confirmed: '原回执已核对', rejected: '已拒绝' };
const actions: { id: TeamAction; label: string }[] = [{ id: 'validate', label: '校验合同' }, { id: 'stage', label: '零模型试装配' }, { id: 'activate', label: '启用此修订' }, { id: 'disable', label: '停止新派发' }, { id: 'retire', label: '退役此修订' }];
const limitNames: Record<string, string> = { inputTokenLimit: '输入长度上限（Token）', outputTokenLimit: '输出长度上限（Token）', maxModelSteps: '模型执行步数', maxToolCalls: '工具调用次数', maxContextBytes: '上下文大小（字节）', maxContextItems: '上下文条数', maxObservationFrames: '可观察画面帧数', maxAudioSeconds: '可读取音频时长（秒）', deadlineMs: '任务期限（毫秒）', maxSchemaRepairRounds: '格式修复轮数', maxSemanticReworkRounds: '内容返工轮数' };
const limitGroups = [{ name: '模型与工具', keys: ['inputTokenLimit', 'outputTokenLimit', 'maxModelSteps', 'maxToolCalls'] }, { name: '上下文与素材', keys: ['maxContextBytes', 'maxContextItems', 'maxObservationFrames', 'maxAudioSeconds'] }, { name: '期限与返工', keys: ['deadlineMs', 'maxSchemaRepairRounds', 'maxSemanticReworkRounds'] }];
const toolName = (id: string) => id === 'drama.professional.input.read' ? '读取本次固定输入' : id === 'drama.writing_plan.read' ? '读取写作计划' : /^drama\.professional\..+\.submit$/.test(id) ? '提交岗位方案' : id;

export default function CreativeTeamCenter(props: Props) {
  const { session, refreshDeveloperAccess } = useSession();
  const current = useRef<TeamIdentity | null>(null);
  current.current = session.developer === true ? { userId: session.user.id, workspaceId: session.workspace.id } : null;
  if (!current.current) return null;
  const scope = { identity: current.current, current: () => current.current, recheck: refreshDeveloperAccess };
  return props.embedded ? <TeamWorkspace key={`${session.workspace.id}:${session.user.id}`} {...props} {...scope} /> : <TeamDirectory key={`${session.workspace.id}:${session.user.id}`} {...props} {...scope} />;
}

type WorkspaceScope = { identity: TeamIdentity; current: () => TeamIdentity | null; recheck: () => Promise<boolean> };
function teamPagePersona() {
  const match = location.hash.match(/^#developer\/creative-team\/([^/]+)$/);
  try { return match ? decodeURIComponent(match[1]) : ''; } catch { return ''; }
}

function TeamDirectory({ identity, current, recheck, onOpenProject }: Props & WorkspaceScope) {
  const alive = useRef(true);
  const [catalog, setCatalog] = useState<TeamCatalog | null>(null);
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);
  const [query, setQuery] = useState('');
  const [tag, setTag] = useState('');
  const [recipe, setRecipe] = useState('');
  const [personaId, setPersonaId] = useState(teamPagePersona);
  const [management, setManagement] = useState(() => location.hash === '#developer/creative-team/manage');
  const [runPersona, setRunPersona] = useState('');
  const search = useRef<HTMLInputElement>(null);
  const request = useMemo(() => ({ id: `member:${personaId}`, personaId }), [personaId]);
  const client = useMemo(() => new CreativeTeamClient(identity, { current: () => alive.current ? current() : null }), [identity.userId, identity.workspaceId]);
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);
  useEffect(() => {
    let active = true; setError('');
    void client.read<unknown>('/catalog').then(value => { if (active) setCatalog(parseTeamCatalog(value)); }).catch(caught => { if (active) setError(teamError(caught)); });
    return () => { active = false; };
  }, [client, attempt]);
  useEffect(() => {
    const sync = () => { setPersonaId(teamPagePersona()); setManagement(location.hash === '#developer/creative-team/manage'); };
    window.addEventListener('hashchange', sync); window.addEventListener('popstate', sync);
    return () => { window.removeEventListener('hashchange', sync); window.removeEventListener('popstate', sync); };
  }, []);
  const agent = SYSTEM_AGENT_CATALOG.find(row => row.personaId === personaId);
  const selectedRecipe = catalog?.recipeTemplates.find(row => row.workType === recipe);
  const members = filterTeamPersonas(catalog?.personas ?? [], query, tag).filter(row => !selectedRecipe || selectedRecipe.slots.some(slot => slot.personaId === row.personaId));
  const options = resourceTagOptions((catalog?.personas ?? []).map(row => ({ tags: teamPersonaTags(row.personaId) })));
  const back = () => { setRunPersona(''); navigateHash('developer/creative-team'); };
  const open = (id: string, production = false) => { setRunPersona(production ? id : ''); setManagement(false); navigateHash(`developer/creative-team/${id}`); };
  if (agent) return <AgentStudio key={personaId} agent={agent} onBack={back} backLabel="全部团队成员" onOpenProject={onOpenProject} initialTab={runPersona === personaId ? 'production' : 'configuration'} renderConfiguration={(section, onRun) => <CreativeTeamCenter embedded onOpenProject={onOpenProject} selectionRequest={request} section={section} onRunPersona={() => onRun()} />} />;
  if (management) return <div className="ct-management-page"><button type="button" className="ct-return" onClick={back}><ArrowLeft size={16} aria-hidden="true" />全部团队成员</button><TeamWorkspace identity={identity} current={current} recheck={recheck} onOpenProject={onOpenProject} onRunPersona={id => open(id, true)} /></div>;
  return <section className="team-member-directory" aria-label="创作团队成员">
    <header className="tmd-heading"><div><h1>创作团队</h1><p>按作品类型找到成员，配置和对话都在各自的工作台。日常试用技能与工具请打开 <a href="#skills">创作技能</a> / <a href="#tools">创作工具</a>；这里只配置团队成员与权限。</p></div><button type="button" className="tmd-manage" aria-label="团队配方与运行" onClick={() => { setManagement(true); navigateHash('developer/creative-team/manage'); }}><SlidersHorizontal size={16} aria-hidden="true" />团队配置与记录</button></header>
    <div className="tmd-directory-layout">
      <aside className="tmd-filter-panel" aria-label="团队工作类型"><h2>工作类型</h2><nav className="tmd-recipes" aria-label="按创作团队筛选"><button type="button" aria-pressed={!recipe} onClick={() => setRecipe('')}><span>全部成员</span><small>{catalog?.personas.length ?? '—'}</small></button>{catalog?.recipeTemplates.map(row => <button type="button" key={row.workType} aria-pressed={recipe === row.workType} onClick={() => setRecipe(row.workType)}><span>{row.displayName}</span><small>{new Set(row.slots.map(slot => slot.personaId)).size}</small></button>)}</nav><p>按创作环节组织班底，同一成员可以参与不同类型的作品。</p></aside>
      <div className="tmd-directory-main">
        <div className="tmd-toolbar"><label className="tmd-search"><Search size={16} aria-hidden="true" /><input ref={search} type="search" aria-label="搜索团队成员" placeholder="搜索姓名、岗位或职责" value={query} onChange={event => setQuery(event.target.value)} />{query && <button type="button" aria-label="清空成员搜索" onClick={() => { setQuery(''); search.current?.focus(); }}><X size={14} aria-hidden="true" /></button>}</label><span className="tmd-count" role="status">{catalog ? `${members.length} 位成员` : '正在读取成员'}</span></div>
        {catalog && <div className="tmd-filter-row"><label className="tmd-mobile-type"><span>工作类型</span><select aria-label="选择创作工作类型" value={recipe} onChange={event => setRecipe(event.target.value)}><option value="">全部成员</option>{catalog.recipeTemplates.map(row => <option key={row.workType} value={row.workType}>{row.displayName}</option>)}</select></label><ResourceTagFilter options={options} selected={tag} onSelect={setTag} label="成员用途" />{selectedRecipe && <p className="tmd-selected-type">{selectedRecipe.displayName}</p>}</div>}
        {error && <div className="tmd-empty" role="alert"><p>{error}</p><button type="button" onClick={() => setAttempt(value => value + 1)}>重新读取成员</button></div>}
        {!catalog && !error && <div className="tmd-loading skill-capsules" role="status" aria-label="正在读取团队成员">{[0, 1, 2, 3, 4, 5].map(row => <div key={row} className="skill-row tmd-loading-row" aria-hidden="true"><span className="skill-row-art" /><span className="skill-row-copy"><i /><i /><i /></span></div>)}</div>}
        {catalog && !members.length && <div className="tmd-empty" role="status"><Users size={24} aria-hidden="true" /><h2>{(catalog.personas?.length ?? 0) === 0 ? '暂无团队成员' : '没有匹配的成员'}</h2><p>{(catalog.personas?.length ?? 0) === 0 ? '成员资料尚未就绪，可稍后刷新重试。' : '试试其他职责关键词，或重新查看全部成员。'}</p>{(catalog.personas?.length ?? 0) > 0 && <button type="button" onClick={() => { setQuery(''); setTag(''); setRecipe(''); search.current?.focus(); }}>清除筛选</button>}</div>}
        {members.length > 0 && <div className="tmd-grid skill-capsules">{members.map(row => { const [ground, ink] = agentTone(row.personaId); const summary = agentCardLine(row.personaId, row.definition?.purpose); return <article key={row.personaId} className="tmd-member skill-row"><button type="button" className="skill-row-open tmd-member-open" onClick={() => open(row.personaId)} aria-label={`${row.name}，${row.title}，查看成员详情`}><span className="skill-row-art tmd-avatar" style={{ background: ground, color: ink }} aria-hidden="true">{agentMark(row.name)}</span><span className="skill-row-copy"><strong>{row.name}</strong><small className="tmd-role">{row.title}</small><small className="tmd-description" title={summary}>{summary}</small><ResourceTags tags={teamPersonaTags(row.personaId)} /></span></button><span className="skill-row-actions"><button type="button" className="skill-try tmd-open" onClick={() => open(row.personaId)}>打开</button></span></article>; })}</div>}
      </div>
    </div>
  </section>;
}

function TeamWorkspace({ identity, current, recheck, onOpenProject, selectionRequest, embedded = false, onRunPersona, section = 'all' }: Props & WorkspaceScope) {
  const alive = useRef(true), selectionEpoch = useRef(0), busyRef = useRef(false);
  const [denied, setDenied] = useState(false);
  const deniedRef = useRef(false);
  const [catalog, setCatalog] = useState<TeamCatalog | null>(null);
  const [selection, setSelection] = useState<Selection | null>(null);
  const [storedView, setView] = useState<TeamDocumentView | null>(null);
  const view = storedView && selection && storedView.kind === selection.kind && storedView.key === selection.key ? storedView : null;
  const [text, setText] = useState('');
  const [draft, setDraft] = useState<TeamDraft | null>(null);
  const [persisted, setPersisted] = useState(true);
  const [version, setVersion] = useState<number | null>(null);
  const [preview, setPreview] = useState<TeamPreview | null>(null);
  const [receipt, setReceipt] = useState<Record<string, unknown> | null>(null);
  const [operations, setOperations] = useState<TeamOperation[]>([]);
  const [busy, setBusy] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [query, setQuery] = useState('');
  const [tag, setTag] = useState('');
  const [kind, setKind] = useState<TeamDocumentKind>('definition');
  const [tab, setTab] = useState<'definitions' | 'traces' | 'comparison' | 'experiments'>('definitions');
  const [comparisonCase, setComparisonCase] = useState<TeamFixedCase | null>(null);
  const [confirmVersion, setConfirmVersion] = useState(false);
  const requested = useRef(selectionRequest); requested.current = selectionRequest;
  const handledNavigation = useRef('');
  const client = useMemo(() => new CreativeTeamClient(identity, { current: () => alive.current && !deniedRef.current ? current() : null, onDenied: () => { deniedRef.current = true; setDenied(true); } }), [identity.userId, identity.workspaceId]); // identity is fixed by the keyed workspace.
  useEffect(() => { alive.current = true; return () => { alive.current = false; selectionEpoch.current++; }; }, []);
  const liveSelection = useRef(selection); liveSelection.current = selection;

  const showOperations = () => { try { setOperations(client.operations().slice().reverse()); } catch (caught) { setError(teamError(caught)); } };
  async function permitted() { client.assertCurrent(); if (!await recheck()) { deniedRef.current = true; setDenied(true); throw new Error('开发者权限已失效，原草稿保留。'); } client.assertCurrent(); }
  async function perform(label: string, work: () => Promise<void>, mutation = false) {
    if (busyRef.current) return;
    busyRef.current = true; setBusy(label); setError(''); setNotice('');
    try { if (mutation) await permitted(); await work(); }
    catch (caught) { if (alive.current) setError(teamError(caught)); }
    finally { busyRef.current = false; if (alive.current && !deniedRef.current) { setBusy(''); showOperations(); } }
  }
  useEffect(() => {
    let active = true;
    void client.read<unknown>('/catalog').then(raw => {
      if (!active) return; const next = parseTeamCatalog(raw); setCatalog(next);
      const requestedPersona = requested.current?.personaId;
      const initial = requestedPersona ? next.personas.find(row => row.personaId === requestedPersona) : next.personas.find(row => row.available) ?? next.personas[0];
      setSelection(initial ? { kind: 'definition', key: initial.personaId } : null); showOperations();
    }).catch(caught => { if (active) setError(teamError(caught)); });
    return () => { active = false; };
  }, [client]);
  useEffect(() => {
    if (!catalog || !selectionRequest || handledNavigation.current === selectionRequest.id) return;
    handledNavigation.current = selectionRequest.id;
    if (!catalog.personas.some(row => row.personaId === selectionRequest.personaId)) { setSelection(null); setError('所选岗位不在当前服务目录中，请先核对目录版本。'); return; }
    setTab('definitions'); setKind('definition'); setQuery(''); setTag('');
    setSelection({ kind: 'definition', key: selectionRequest.personaId });
  }, [catalog, selectionRequest?.id, selectionRequest?.personaId]);
  async function readDocument(selected: Selection, cursor?: string) {
    return parseTeamDocument(await client.read<unknown>(`/documents?${teamQuery({ ...selected, limit: 20, cursor })}`), identity, selected.kind, selected.key);
  }
  useEffect(() => {
    if (!selection?.key || !catalog) return;
    const epoch = ++selectionEpoch.current; setView(null); setPreview(null); setReceipt(null); setVersion(null); setConfirmVersion(false); setError('');
    const saved = (() => { try { return client.draft(selection.kind, selection.key); } catch (caught) { setError(teamError(caught)); return null; } })();
    setDraft(saved); setPersisted(true);
    const initial = selection.kind === 'definition' ? catalog.personas.find(row => row.personaId === selection.key)?.definition : catalog.recipeTemplates.find(row => row.workType === selection.key);
    setText(saved?.text ?? json(initial));
    void readDocument(selection).then(next => {
      if (!alive.current || epoch !== selectionEpoch.current) return;
      setView(next); setVersion(next.versions[0]?.revision ?? null);
      if (!saved) setText(json(next.versions.find(row => row.revision === next.headRevision)?.document ?? initial));
    }).catch(caught => { if (alive.current && epoch === selectionEpoch.current) setError(teamError(caught)); });
  }, [selection?.kind, selection?.key, catalog, client]);
  const parsed = useMemo(() => { try { return JSON.parse(text) as unknown; } catch { return null; } }, [text]);
  const definition = teamDefinitionSchema.safeParse(parsed), recipe = teamRecipeSchema.safeParse(parsed);
  const selectedRevision = view?.versions.find(row => row.revision === version);
  const persona = catalog?.personas.find(row => row.personaId === selection?.key);
  const pending = operations.some(row => row.kind === selection?.kind && row.key === selection?.key && ['pending', 'unknown'].includes(row.state));
  const selectionCurrent = (expected: Selection) => liveSelection.current?.kind === expected.kind && liveSelection.current.key === expected.key;
  function change(value: unknown) {
    const next = typeof value === 'string' ? value : json(value); setText(next); setPreview(null); setReceipt(null); setConfirmVersion(false);
    if (!selection) return;
    try { const saved = client.saveDraft(selection.kind, selection.key, draft?.baseRevision ?? view?.headRevision ?? 0, next); setDraft(saved); setPersisted(true); }
    catch (caught) { setPersisted(false); setError(teamError(caught)); }
  }
  async function reload(selected: Selection) { const next = await readDocument(selected); if (selectionCurrent(selected)) { setView(next); if (!version) setVersion(next.versions[0]?.revision ?? null); } return next; }
  const save = () => { if (!selection || !view || parsed === null) return; const selected = { ...selection }, before = text;
    void perform('正在保存不可变修订', async () => {
      const original = client.saveDraft(selected.kind, selected.key, draft?.baseRevision ?? view.headRevision, before); setDraft(original); setPersisted(true);
      const result = await client.mutate<Record<string, unknown>>(selected.kind, selected.key, '/documents', { ...selected, expectedRevision: original.baseRevision, document: JSON.parse(original.text) });
      if (!selectionCurrent(selected)) return;
      setReceipt(result.value); const next = await reload(selected);
      if (client.clearDraft(original)) { setDraft(null); setText(json(next.versions.find(row => row.revision === next.headRevision)?.document ?? JSON.parse(before))); }
      setVersion(next.headRevision); setNotice('新修订已保存。校验、试装配与启用分别记录。');
    }, true);
  };
  const action = (id: TeamAction) => { if (!selection || !view || !selectedRevision) return; const selected = { ...selection }, row = selectedRevision;
    void perform(actions.find(value => value.id === id)?.label ?? id, async () => {
      const result = await client.mutate<Record<string, unknown>>(selected.kind, selected.key, `/documents/${selected.kind}/${encodeURIComponent(selected.key)}/actions`, { action: id, revision: row.revision, digest: row.digest, expectedActivationRevision: view.activationRevision });
      if (!selectionCurrent(selected)) return; setReceipt(result.value); setConfirmVersion(false); await reload(selected);
    }, true);
  };
  const previewDraft = () => { if (!selection || parsed === null) return; const selected = { ...selection }, before = text;
    void perform('正在预览零模型装配', async () => { const result = parseTeamPreview(await client.preview({ ...selected, document: JSON.parse(before) })); if (selectionCurrent(selected) && text === before) setPreview(result); });
  };
  const readOriginalVersions = () => { if (!selection) return; const selected = { ...selection }; void perform('正在读取原版本', async () => { await reload(selected); setNotice('已读取服务端版本，本机草稿与CAS基线保留。'); }); };
  const secondaryActions = <><button type="button" disabled={!!busy || parsed === null} onClick={previewDraft}>预览草稿装配</button><button type="button" disabled={!!busy || !view} onClick={readOriginalVersions}><RefreshCw size={14} />读取版本</button></>;
  const editorActions = <div className="ct-save-actions ct-editor-actions"><button type="button" className="ct-primary" disabled={!!busy || !view || !persisted || pending || parsed === null} onClick={save}>保存新修订</button><div className="ct-desktop-actions">{secondaryActions}</div>{embedded && <details className="ct-more-actions"><summary>更多操作</summary><div className="ct-more-actions-panel">{secondaryActions}</div></details>}{!embedded && <span className="ct-action-note">保存后到版本区明确启用</span>}</div>;
  const matchingPersonas = filterTeamPersonas(catalog?.personas ?? [], query, tag);
  const matchingRecipes = filterTeamRecipes(catalog?.recipeTemplates ?? [], query, tag);
  const tagOptions = resourceTagOptions(kind === 'definition' ? (catalog?.personas ?? []).map(row => ({ tags: teamPersonaTags(row.personaId) })) : (catalog?.recipeTemplates ?? []).map(row => ({ tags: teamRecipeTags(row.workType) })));
  const visibleCount = kind === 'definition' ? matchingPersonas.length : matchingRecipes.length;
  const switchKind = (next: TeamDocumentKind) => { setKind(next); setTag(''); };
  function choose(next: Selection) { setComparisonCase(null); setSelection(next); if (kind !== next.kind) switchKind(next.kind); }
  function openCaseComparison(candidate: TeamFixedCase) {
    client.assertCurrent();
    const request = teamFixedCaseComparison(candidate);
    if (!catalog?.personas.some(row => row.personaId === request.selection.key)) throw new Error('原候选定义未在当前目录中找到。候选已保留，不能替换成其他定义或 PromptDefinition。');
    if (selection && !view) throw new Error('原配置仍在读取，请等原草稿和版本核对后再切换。候选已保留。');
    if (selection) { const saved = client.saveDraft(selection.kind, selection.key, draft?.baseRevision ?? view?.headRevision ?? 0, text); setDraft(saved); setPersisted(true); }
    setComparisonCase(candidate); setSelection(request.selection); setKind('definition'); setTab('comparison');
  }
  const readMoreVersions = () => { if (!selection || !view?.nextCursor) return; const selected = { ...selection }, cursor = view.nextCursor; void perform('正在读取更多版本', async () => { const next = await readDocument(selected, cursor); if (selectionCurrent(selected)) setView(old => old ? { ...next, versions: [...old.versions, ...next.versions.filter(row => !old.versions.some(prior => prior.revision === row.revision))] } : next); }); };
  if (denied) return <section className="creative-team-center ct-denied" role="alert"><ShieldCheck size={22} /><h1>开发者权限已失效</h1><p>原维护草稿与操作身份保留在原账号下。重新取得权限后可回到原修订继续核对。</p></section>;
  return <section className={`creative-team-center${embedded ? ' is-embedded ct-member-editor' : ''}`} aria-label="创作团队中心">
    <header className="ct-head"><div>{embedded ? <h2>岗位与团队配置</h2> : <h1>创作团队</h1>}<p>保存独立修订，核对已保存版本，再明确启用或停止新派发。</p></div><span className="ct-access"><ShieldCheck size={15} />开发者维护</span></header>
    {!embedded && <nav className="ct-tabs" aria-label="创作团队分区">{([{ id: 'definitions', name: '岗位与配方', Icon: SlidersHorizontal }, { id: 'traces', name: '运行与评价', Icon: Layers3 }, { id: 'comparison', name: '版本比较', Icon: ArrowLeftRight }, { id: 'experiments', name: '团队实验', Icon: FlaskConical }] as const).map(item => <button key={item.id} type="button" aria-current={tab === item.id ? 'page' : undefined} onClick={() => setTab(item.id)}><item.Icon size={16} />{item.name}</button>)}</nav>}
    {busy && <p className="ct-feedback" role="status"><LoaderCircle size={15} />{busy}</p>}{error && <p className="ct-feedback ct-error" role="alert">{error}</p>}{notice && <p className="ct-feedback" role="status"><Check size={15} />{notice}</p>}
    {!catalog ? <p className="ct-empty" role="status">{error ? '目录未读出。可重新打开此工具核对服务与权限。' : '正在读取真实岗位与执行目录…'}</p> : <>
      {tab === 'definitions' && <div className="ct-layout">
        {!embedded && <aside className="ct-directory"><div className="ct-directory-head"><div className="ct-kind" aria-label="配置类别"><button type="button" aria-pressed={kind === 'definition'} onClick={() => switchKind('definition')}>岗位 {catalog.personas.length}</button><button type="button" aria-pressed={kind === 'recipe'} onClick={() => switchKind('recipe')}>配方 {catalog.recipeTemplates.length}</button></div><label className="ct-search"><Search size={15} /><input aria-label="搜索岗位与配方" value={query} placeholder="姓名、职责、用途或标签" onChange={event => setQuery(event.target.value)} /></label><div className="ct-directory-tag-filter"><ResourceTagFilter options={tagOptions} selected={tag} onSelect={setTag} label={kind === 'definition' ? '按岗位用途筛选' : '按配方用途筛选'} /></div><p className="ct-directory-count" role="status" aria-live="polite">{visibleCount} {kind === 'definition' ? '个岗位' : '份配方'}</p></div>
          <table className="ct-directory-table"><caption className="ct-sr-only">职责目录，执行状态来自真实注册目录</caption><thead><tr><th scope="col">{kind === 'definition' ? '成员与职责' : '作品配方'}</th><th scope="col">执行</th></tr></thead><tbody>{kind === 'definition' ? matchingPersonas.map(row => <tr key={row.personaId} data-selected={selection?.kind === 'definition' && selection.key === row.personaId}><td><button type="button" onClick={() => choose({ kind: 'definition', key: row.personaId })} aria-current={selection?.key === row.personaId ? 'true' : undefined}><strong>{row.name}<span>{row.title}</span></strong><span className="ct-row-tags"><ResourceTags tags={teamPersonaTags(row.personaId)} /></span><small>{row.personaId}</small></button></td><td><span className={`ct-dot ${row.available ? 'is-ready' : ''}`}>{row.available ? '已接入' : '待接入'}</span></td></tr>) : matchingRecipes.map(row => <tr key={row.workType} data-selected={selection?.kind === 'recipe' && selection.key === row.workType}><td><button type="button" onClick={() => choose({ kind: 'recipe', key: row.workType })}><strong>{row.displayName}</strong><span className="ct-row-tags"><ResourceTags tags={teamRecipeTags(row.workType)} /></span><small>{row.workType}</small></button></td><td>{row.slots.length} 槽</td></tr>)}</tbody></table>
          {!visibleCount && <div className="ct-directory-empty"><p>没有找到匹配的{kind === 'definition' ? '岗位' : '配方'}，试试其他用途或关键词。</p><button type="button" onClick={() => { setQuery(''); setTag(''); }}>重置筛选</button></div>}
          <p className="ct-directory-note">标签帮助查找职责；执行状态以当前注册目录为准。名字与专业档不授予工具权限。</p>
        </aside>}
        <main className="ct-editor" aria-label="专业配置编辑区">
          {selection && <><header className="ct-editor-head"><div><p>{selection.kind === 'definition' ? '岗位定义' : '团队配方'}</p><h2>{selection.kind === 'definition' ? `${persona?.name ?? ''} ${persona?.title ?? selection.key}` : catalog.recipeTemplates.find(row => row.workType === selection.key)?.displayName ?? selection.key}</h2></div><span className="ct-mono">{selection.key}</span></header>
            <dl className="ct-capabilities"><div><dt>可配置</dt><dd>专业草案</dd></div><div><dt>实际可执行</dt><dd>{selection.kind === 'definition' ? persona?.available ? '已接原任务合同' : '适配器尚未接入' : '以试装配回执为准'}</dd></div><div><dt>实测质量</dt><dd>到运行页核对证据</dd></div><div><dt>当前生效</dt><dd>{view ? view.enabled && view.activeRef ? `配置 v${view.activeRef.revision}` : view.activeRef ? '已停止新派发' : selection.kind === 'definition' && persona?.available ? '内置原定义' : '尚无生效配置' : '正在读取'}</dd></div></dl>
            {selection.kind === 'definition' && onRunPersona && !embedded && <div className="ct-save-actions"><button type="button" disabled={!!busy || !persona?.available} onClick={() => onRunPersona(selection.key)}>运行此岗位</button><span className="ct-muted">运行会另选工程、准备并确认；不包含这里未保存的草案。</span></div>}
            {!persona?.available && selection.kind === 'definition' && <p className="ct-note">{persona?.availabilityReason || '此专业可以编辑草案，当前不能通过配置获得执行能力。'}</p>}
            {draft && <p className="ct-note">本机草稿基于配置 v{draft.baseRevision}。{view && draft.baseRevision !== view.headRevision ? '服务端已有新修订；保留原CAS草稿，保存会核对冲突。' : '切换页面后可从原账号继续。'}</p>}
            {!persisted && <p className="ct-error" role="alert">当前修改只在本页，未能可靠保存。请复制草稿，恢复存储后再保存修订。</p>}
            {embedded && editorActions}
            <fieldset disabled={!!busy || !view}><legend className="ct-sr-only">{selection.kind === 'definition' ? '岗位专业内容' : '团队配方内容'}</legend>{selection.kind === 'definition' && definition.success ? <DefinitionEditor value={definition.data} catalog={catalog} onChange={change} section={section} /> : selection.kind === 'recipe' && recipe.success ? <RecipeEditor key={selection.key} value={recipe.data} catalog={catalog} client={client} onChange={change} /> : <label className="ct-field">配置正文需要核对<textarea aria-label="配置JSON草稿" className="ct-code" value={text} onChange={event => change(event.target.value)} /><span>保留原草稿，修正完整JSON后再保存。</span></label>}</fieldset>
            {!embedded && editorActions}
            {preview && <section className="ct-preview" aria-label="零模型上下文预览"><h3><BookOpen size={17} />草稿装配预览</h3><ValidationReport report={preview.report} /><p>{preview.evidence}</p><details open><summary>公共执行政策</summary><pre>{preview.publicPolicy}</pre></details>{preview.professionalPrompt && <details open><summary>岗位专业段</summary><pre>{preview.professionalPrompt}</pre></details>}<p>任务 {preview.taskTypes.join('、') || '尚不可用'}；工具 {preview.operationIds.join('、') || '无'}。本次未调用模型。</p></section>}
            {selection.kind === 'definition' && (section === 'all' || section === 'prompt') && catalog.specialtyProfiles.filter(row => row.personaId === selection.key).map(profile => <details className="ct-specialty" key={profile.id}><summary>{profile.title} · 专业档 {profile.id}</summary><p>独立专业档，当前注册与评测状态以服务端为准。</p><pre>{profile.professionalPrompt}</pre><ul>{profile.qualityChecklist.map((value, index) => <li key={index}>{value}</li>)}</ul></details>)}
          </>}
        </main>
        <aside className="ct-versions" aria-label="版本与原操作"><details className="ct-version-disclosure" open={embedded ? undefined : true}><summary>版本与启用</summary><div className="ct-version-body">{embedded && <p className="ct-action-note">保存后核对新修订，再明确启用。</p>}<h2>版本活动</h2>{view && <><dl className="ct-version-meta"><div><dt>配置修订</dt><dd>v{view.headRevision}</dd></div><div><dt>启用指针修订</dt><dd>{view.activationRevision}</dd></div><div><dt>旧岗位合同修订</dt><dd>{persona?.definition.roleId ? catalog.runtime.roles.find(row => row.roleId === persona.definition.roleId)?.roleRevision ?? '未注册' : selection?.kind === 'recipe' ? '由各槽位固定' : '未注册'}</dd></div><div><dt>Gateway配置ID</dt><dd>在原运行中查看</dd></div></dl><ol className="ct-version-list">{view.versions.map(row => <li key={row.revision}><button type="button" aria-pressed={version === row.revision} onClick={() => { setVersion(row.revision); setConfirmVersion(false); setReceipt(null); }}><strong>v{row.revision}<span>{states[row.state] ?? row.state}</span></strong><small>{time(row.createdAt)}</small><small>{short(row.digest)}</small></button></li>)}</ol>{view.nextCursor && <button type="button" disabled={!!busy} onClick={() => selection && void perform('正在读取更多版本', async () => { const next = await readDocument(selection, view.nextCursor); if (selectionCurrent(selection)) setView(old => old ? { ...next, versions: [...old.versions, ...next.versions.filter(row => !old.versions.some(prior => prior.revision === row.revision))] } : next); })}>继续读取版本</button>}<p className="ct-muted">{view.coverage}</p></>}
          {selectedRevision && <><p className="ct-note">以下动作针对已保存 v{selectedRevision.revision}，不包含本机未保存修改。</p><button type="button" disabled={!!busy} onClick={() => { change(selectedRevision.document); setDraft(client.saveDraft(selection!.kind, selection!.key, view!.headRevision, json(selectedRevision.document))); setPersisted(true); }}>以此版本起草</button><label className="ct-check"><input type="checkbox" checked={confirmVersion} onChange={event => setConfirmVersion(event.target.checked)} />已核对此修订与生效范围</label>{selection?.kind === 'definition' && !persona?.available && <p className="ct-muted">此岗位可保存草案并核对合同；执行适配器尚未接入，不能启用为可执行岗位。</p>}<div className="ct-version-actions">{actions.map(item => <button type="button" key={item.id} disabled={!!busy || pending || (item.id === 'activate' && selection?.kind === 'definition' && !persona?.available) || (['activate', 'disable', 'retire'].includes(item.id) && !confirmVersion)} onClick={() => action(item.id)}>{item.id === 'activate' && view?.activeRef && selectedRevision.revision < view.activeRef.revision ? '回滚到此修订' : item.label}</button>)}</div></>}
          {receipt && <section className="ct-receipt" aria-label="原维护回执"><h3><FileCheck2 size={16} />原维护回执</h3><p>动作 {String(receipt.action ?? receipt.kind)} · {states[String(receipt.state)] ?? String(receipt.status ?? receipt.state)}</p><small>{String(receipt.commandId)}</small>{!!receipt.report && <ValidationReport report={receipt.report as TeamPreview['report']} />}</section>}
          <details className="ct-command-list" open={pending}><summary><Clock3 size={15} />原操作记录 ({operations.length})</summary>{operations.length ? operations.map(row => <article key={row.commandId}><strong>{row.key}</strong><span>{String(row.request.action ?? (row.kind === 'evaluation' ? '人工评价' : '保存修订'))} · {states[row.state]}</span><small>{row.commandId}</small><button type="button" disabled={!!busy} onClick={() => void perform('正在查询原操作', async () => { const value = await client.recover(row); setReceipt(value as Record<string, unknown>); if (selection && row.kind === selection.kind && row.key === selection.key) await reload(selection); setNotice('只读核对原操作，没有重新提交。'); })}>查询原操作</button></article>) : <p className="ct-muted">尚无本机维护操作。</p>}</details>
        </div></details></aside>
      </div>}
      {tab === 'traces' && <TracePanel client={client} onOpenProject={onOpenProject} perform={perform} busy={!!busy} onOperations={showOperations} onComparison={openCaseComparison} />}
      {tab === 'experiments' && <ExperimentPanel perform={perform} busy={!!busy} />}
      {tab === 'comparison' && <ComparisonPanel client={client} selection={selection} view={view} perform={perform} busy={!!busy} candidate={comparisonCase} onReadVersions={readMoreVersions} onClearCandidate={() => setComparisonCase(null)} />}
    </>}
  </section>;
}

function ValidationReport({ report }: { report: TeamPreview['report'] }) {
  return <div className="ct-validation"><p>{report.valid ? '合同校验通过' : '合同需修正'} · {report.executable ? '满足当前装配条件' : '当前不可执行'}</p>{report.issues.length > 0 && <ul>{report.issues.map((issue, index) => <li key={index}><strong>{issue.path || issue.code}</strong> {issue.message}</li>)}</ul>}</div>;
}
function DefinitionEditor({ value, catalog, onChange, section = 'all' }: { value: TeamDefinition; catalog: TeamCatalog; onChange: (value: TeamDefinition) => void; section?: TeamConfigurationSection }) {
  const set = (patch: Partial<TeamDefinition>) => onChange({ ...value, ...patch });
  const tools = catalog.runtime.operations.filter(row => value.roleId && row.allowedRoles.includes(value.roleId));
  const mediaNames: Record<string, { label: string; key: 'maxImages' | 'maxSpeechCharacters' | 'maxVideoSeconds'; maximum: number; unit: string }> = { 'drama.media.image.create': { label: '图像制作', key: 'maxImages', maximum: 1, unit: '张' }, 'drama.media.speech.create': { label: '配音制作', key: 'maxSpeechCharacters', maximum: 600, unit: '字' }, 'drama.media.video.create': { label: '视频制作', key: 'maxVideoSeconds', maximum: 30, unit: '秒' } };
  const mediaTools = tools.filter(tool => mediaNames[tool.operationId]);
  const textTools = tools.filter(tool => !mediaNames[tool.operationId]);
  const emptyMediaLimits = { maxImages: 0, maxSpeechCharacters: 0, maxVideoSeconds: 0, maxDurationSeconds: 0 };
  const mediaLimits = value.mediaLimits ?? emptyMediaLimits;
  const anyMedia = mediaTools.some(tool => value.operationIds.includes(tool.operationId));
  const conversationPolicy = value.conversationPolicy ?? { toolIds: MEMBER_CONVERSATION_TOOLS.slice(0, 7).map(tool => tool.id), maxSteps: 6 };
  const mediaDeadline = Math.max(0, Math.min(1800, Math.floor((value.limits.deadlineMs ?? 0) / 1000)));
  function toggleMedia(operationId: string, checked: boolean) {
    const operationIds = checked ? [...new Set([...value.operationIds, operationId])] : value.operationIds.filter(id => id !== operationId);
    const next = { ...mediaLimits, ...(!checked ? { [mediaNames[operationId].key]: 0 } : {}) };
    set({ operationIds, mediaLimits: mediaTools.some(tool => operationIds.includes(tool.operationId)) ? next : undefined });
  }
  return <div className="ct-fields" data-config-section={section}><section className="ct-config-group" data-config-group="prompt"><label className="ct-field">专业系统提示词<textarea className="ct-prompt" aria-label="专业系统提示词" value={value.professionalPrompt} maxLength={60000} onChange={event => set({ professionalPrompt: event.target.value })} /><span>描述这个成员的职责、工作方法和交付要求。公共执行政策和输出合同由服务端固定。</span></label><details className="ct-prompt-details"><summary>成员资料与交付要求</summary><div className="ct-config-group"><div className="ct-two-fields"><label className="ct-field">成员显示名<input value={value.displayName} maxLength={100} onChange={event => set({ displayName: event.target.value })} /></label><label className="ct-field">实际岗位合同<input value={value.roleId ?? '尚未注册'} readOnly /></label></div><label className="ct-field">职责与必需产物<textarea rows={3} value={value.purpose} onChange={event => set({ purpose: event.target.value })} /></label><label className="ct-field">专业检查清单<textarea rows={4} value={value.qualityChecklist.join('\n')} onChange={event => set({ qualityChecklist: event.target.value.split('\n') })} /><span>每行一项，可包含正例、反例与返工标准。</span></label></div></details></section>
    {([{ name: '对话读取', note: '成员根据问题选择资源，读取范围仍按当前账号和项目权限核对。', tools: MEMBER_CONVERSATION_TOOLS.slice(0, 7) }, { name: '检查与制作提案', note: '检查按本轮明确范围执行；图像提案仍由你另行核对输入和报价。', tools: MEMBER_CONVERSATION_TOOLS.slice(7) }]).map(group => <section className="ct-field-section ct-tool-group" data-config-group="tools" key={group.name}><header><h3>{group.name}</h3><span>{group.tools.filter(tool => conversationPolicy.toolIds.includes(tool.id)).length} / {group.tools.length}</span></header><p className="ct-muted">{group.note}</p><div className="ct-tools">{group.tools.map(tool => <label className="ct-check ct-tool-choice" key={tool.id}><input type="checkbox" aria-label={`允许${tool.name}`} checked={conversationPolicy.toolIds.includes(tool.id)} onChange={event => set({ conversationPolicy: { ...conversationPolicy, toolIds: event.target.checked ? [...conversationPolicy.toolIds, tool.id] : conversationPolicy.toolIds.filter(id => id !== tool.id) } })} /><span><strong>{tool.name}</strong><small>{tool.description}</small></span></label>)}</div></section>)}
    <section className="ct-field-section ct-tool-group" data-config-group="tools"><header><h3>专业制作工具</h3><span>{textTools.filter(tool => value.operationIds.includes(tool.operationId)).length} / {textTools.length}</span></header><p className="ct-muted">用于专业制作任务，和上方的日常对话分别配置。</p>{textTools.length ? <div className="ct-tools">{textTools.map(tool => <div className="ct-production-tool" key={tool.operationId}><label className="ct-check ct-tool-choice"><input type="checkbox" aria-label={tool.operationId} checked={value.operationIds.includes(tool.operationId)} onChange={event => set({ operationIds: event.target.checked ? [...value.operationIds, tool.operationId] : value.operationIds.filter(id => id !== tool.operationId) })} /><span><strong>{toolName(tool.operationId)}</strong><small>{tool.sideEffect === 'read' ? '读取固定资料' : tool.sideEffect === 'proposal' ? '交付待审方案' : tool.sideEffect} · {tool.available ? '当前可用' : tool.availabilityReason || '尚不可用'}</small></span></label><details><summary>工具标识</summary><code>{tool.operationId}</code></details></div>)}</div> : <p className="ct-muted">没有可授权的已注册文字工具，不能手工添加权限。</p>}<details className="ct-task-contract"><summary>适用的制作任务</summary><p>{catalog.runtime.tasks.filter(row => row.roleId === value.roleId).map(row => row.taskType).join('、') || '该专业尚无注册任务。'}</p></details></section>
    <section className="ct-field-section" data-config-group="parameters"><h3>对话执行</h3><label className="ct-field">最多执行步数<input aria-label="成员对话最多执行步数" type="number" min={1} max={6} step={1} value={conversationPolicy.maxSteps} onChange={event => set({ conversationPolicy: { ...conversationPolicy, maxSteps: Number(event.target.value) } })} /><span>每轮最多 6 步。成员读取结果后继续选择下一步，并保留原任务与工具回执。</span></label><p className="ct-muted">对话使用工作室已配置的文字模型，不读取小拍的个人记忆。</p></section>
    <section className="ct-field-section" data-config-group="parameters"><h3>专业制作限制</h3><p className="ct-muted">使用工作室文字模型。以下配置只收紧服务端上限，按每次任务固定。</p>{[...limitGroups, { name: '其他限制', keys: Object.keys(value.limits).filter(key => !limitGroups.some(group => group.keys.includes(key))) }].filter(group => group.keys.some(key => key in value.limits)).map((group, index) => <details className="ct-parameter-group" key={group.name} open={index === 0}><summary>{group.name}<span>{group.keys.filter(key => key in value.limits).length} 项</span></summary><div className="ct-limits">{group.keys.filter(key => key in value.limits).map(key => <label className="ct-field" key={key}>{limitNames[key] ?? key}<input type="number" min={0} step={1} value={value.limits[key]} onChange={event => set({ limits: { ...value.limits, [key]: Number(event.target.value) } })} /></label>)}</div></details>)}</section>
    {mediaTools.length > 0 && <section className="ct-field-section" data-config-group="tools"><h3>媒体制作 · 独立授权</h3><p className="ct-muted">先明确勾选媒体操作，再填写对应的正数限额。旧修订不会自动获得媒体权限；保存后仍须校验、试装配并明确启用。每次制作另核模型、输入和积分，不会由文字模型自行调用。</p><div className="ct-tools">{mediaTools.map(tool => { const setting = mediaNames[tool.operationId], selected = value.operationIds.includes(tool.operationId); return <div key={tool.operationId}><label className="ct-check"><input type="checkbox" aria-label={`允许${setting.label}`} checked={selected} onChange={event => toggleMedia(tool.operationId, event.target.checked)} /><span><strong>{setting.label}</strong><small>{tool.operationId} · {tool.available ? '已接入' : tool.availabilityReason || '尚不可用'}</small></span></label><label className="ct-field">{setting.label}上限（{setting.unit}）<input type="number" aria-label={`${setting.label}上限`} min={selected ? 1 : 0} max={setting.maximum} step={1} disabled={!selected} value={mediaLimits[setting.key]} onChange={event => set({ mediaLimits: { ...mediaLimits, [setting.key]: Number(event.target.value) } })} /></label></div>; })}</div><label className="ct-field">单次媒体期限上限（秒）<input type="number" aria-label="单次媒体期限上限" min={anyMedia ? 1 : 0} max={mediaDeadline} step={1} disabled={!anyMedia} value={mediaLimits.maxDurationSeconds} onChange={event => set({ mediaLimits: { ...mediaLimits, maxDurationSeconds: Number(event.target.value) } })} /><span>当前最多{mediaDeadline}秒，同时受原执行期限和服务端1800秒硬界限约束；不扩大上方文字限额。</span></label></section>}
    <section className="ct-field-section" data-config-group="parameters"><details className="ct-parameter-group"><summary>知识、记忆与固定输入</summary><div className="ct-parameter-body"><p className="ct-muted">用于专业制作的固定输入。对话只使用已勾选的对话工具，不自动读取这些知识与制作记忆。</p><label className="ct-check"><input type="checkbox" checked={value.contextPolicy.includeRequiredInputs} onChange={event => set({ contextPolicy: { ...value.contextPolicy, includeRequiredInputs: event.target.checked } })} />包含任务必需固定输入</label><label className="ct-check"><input type="checkbox" checked={value.contextPolicy.includeAcceptedHandoffs} onChange={event => set({ contextPolicy: { ...value.contextPolicy, includeAcceptedHandoffs: event.target.checked } })} />包含已签收交接</label>
      <label className="ct-field">项目制作记忆<select aria-label="项目制作记忆策略" value={value.memoryPolicy.mode} onChange={event => set({ memoryPolicy: event.target.value === 'confirmed_project' ? { mode: 'confirmed_project', maxEntries: 8, maxCharacters: 4000 } : { mode: 'disabled' } })}><option value="disabled">不使用制作记忆</option><option value="confirmed_project">允许作者确认本项目整组偏好与经验</option></select></label>
      {value.memoryPolicy.mode === 'confirmed_project' && <div className="ct-two-fields"><label className="ct-field">检索条数上限<input aria-label="制作记忆条数上限" type="number" min={1} max={20} step={1} value={value.memoryPolicy.maxEntries ?? ''} placeholder="服务端默认" onChange={event => set({ memoryPolicy: { ...value.memoryPolicy, maxEntries: event.target.value === '' ? undefined : Number(event.target.value) } })} /></label><label className="ct-field">检索字数上限<input aria-label="制作记忆字数上限" type="number" min={1} max={8000} step={1} value={value.memoryPolicy.maxCharacters ?? ''} placeholder="服务端默认" onChange={event => set({ memoryPolicy: { ...value.memoryPolicy, maxCharacters: event.target.value === '' ? undefined : Number(event.target.value) } })} /></label></div>}
      <p className="ct-muted">只授权本项目已确认偏好与经验的整组检索入口及限额；作者仍须核对本次检索范围并确认使用。这里不保存条目正文、不授予跨项目或他人私有记忆权限。</p>
      <label className="ct-field">工作室知识参考<select aria-label="工作室知识参考策略" value={value.knowledgePolicy.mode} onChange={event => set({ knowledgePolicy: event.target.value === 'confirmed_workspace' ? { mode: 'confirmed_workspace', maxEntries: 3, maxCharacters: 12000 } : { mode: 'disabled' } })}><option value="disabled">不使用知识参考</option><option value="confirmed_workspace">允许作者确认已核验且获准模型输入的知识</option></select></label>
      {value.knowledgePolicy.mode === 'confirmed_workspace' && <div className="ct-two-fields"><label className="ct-field">知识条数上限<input aria-label="知识参考条数上限" type="number" min={1} max={3} step={1} value={value.knowledgePolicy.maxEntries ?? ''} placeholder="服务端默认" onChange={event => set({ knowledgePolicy: { ...value.knowledgePolicy, maxEntries: event.target.value === '' ? undefined : Number(event.target.value) } })} /></label><label className="ct-field">知识字数上限<input aria-label="知识参考字数上限" type="number" min={1} max={12000} step={1} value={value.knowledgePolicy.maxCharacters ?? ''} placeholder="服务端默认" onChange={event => set({ knowledgePolicy: { ...value.knowledgePolicy, maxCharacters: event.target.value === '' ? undefined : Number(event.target.value) } })} /></label></div>}
      <p className="ct-muted">知识条目仍由原工作室知识库管理。原剧本六项任务和已注册的36项专业文字任务可明确选用；专业任务还须当前开发者授权，媒体制作另按其独立输入合同。已核验不等于模型输入许可；作者须在本次任务里明确选择并确认固定版本。这里只配置入口与上限，不保存作者选择或知识正文，不授权网页抓取。</p>
    </div></details></section>
  </div>;
}
function RecipeEditor({ value, catalog, client, onChange }: { value: TeamRecipe; catalog: TeamCatalog; client: CreativeTeamClient; onChange: (value: TeamRecipe) => void }) {
  const [available, setAvailable] = useState<Record<string, TeamRevision[]>>({});
  const [cursors, setCursors] = useState<Record<string, string | undefined>>({});
  const [error, setError] = useState('');
  const set = (patch: Partial<TeamRecipe>) => onChange({ ...value, ...patch });
  const update = (index: number, patch: Partial<TeamRecipe['slots'][number]>) => set({ slots: value.slots.map((slot, i) => i === index ? { ...slot, ...patch } : slot) });
  async function load(personaId: string, cursor?: string) {
    try {
      const result = parseTeamDocument(await client.read(`/documents?${teamQuery({ kind: 'definition', key: personaId, limit: 50, cursor })}`), client.identity, 'definition', personaId);
      setAvailable(old => ({ ...old, [personaId]: cursor ? [...(old[personaId] ?? []), ...result.versions.filter(row => !old[personaId]?.some(prior => prior.revision === row.revision))] : result.versions }));
      setCursors(old => ({ ...old, [personaId]: result.nextCursor })); setError('');
    } catch (caught) { setError(teamError(caught)); }
  }
  const nextSlot = newRecipeSlot(catalog, value.slots);
  return <div className="ct-fields">
    <label className="ct-field">配方名称<input value={value.displayName} onChange={event => set({ displayName: event.target.value })} /></label>
    <label className="ct-field">作品类型与编排目的<textarea value={value.description} rows={3} onChange={event => set({ description: event.target.value })} /></label>
    <p className="ct-note">模板引用仅作说明。启用前须选择本工作室已保存、已试装配的固定定义；发布新岗位定义不会自动改旧配方。</p>
    {error && <p className="ct-error" role="alert">{error}</p>}
    {value.slots.map((slot, index) => <section className="ct-slot" key={`${index}:${slot.slotId}`}>
      <header><h3>{slot.slotId}</h3><button type="button" onClick={() => set({ slots: value.slots.filter((_, i) => i !== index) })}>移除此槽</button></header>
      <label className="ct-field">职责<select aria-label="职责" value={slot.personaId} onChange={event => {
        const id = event.target.value, previous = catalog.personas.find(row => row.personaId === slot.personaId), next = catalog.personas.find(row => row.personaId === id);
        update(index, { personaId: id, memberName: slot.memberName === previous?.name ? next?.name ?? slot.memberName : slot.memberName, definitionRef: { kind: 'definition', id, revision: 1, digest: '0'.repeat(64) }, taskTypes: recipeSlotTasks(catalog, value.slots, id, slot.slotId) });
      }}>{catalog.personas.map(persona => <option key={persona.personaId} value={persona.personaId} disabled={persona.personaId !== slot.personaId && recipeSlotTasks(catalog, value.slots, persona.personaId, slot.slotId).length === 0}>{persona.name} · {persona.title}</option>)}</select></label>
      <label className="ct-field">本团队成员名<input value={slot.memberName} onChange={event => update(index, { memberName: event.target.value })} /></label>
      <div className="ct-ref-picker">
        <button type="button" onClick={() => void load(slot.personaId)}>读取该岗已保存版本</button>
        {cursors[slot.personaId] && <button type="button" onClick={() => void load(slot.personaId, cursors[slot.personaId])}>继续读取该岗版本</button>}
        <label className="ct-field">固定定义修订<select aria-label={`槽位 ${slot.slotId} 固定定义修订`} value={available[slot.personaId]?.some(row => row.revision === slot.definitionRef.revision && row.digest === slot.definitionRef.digest) ? String(slot.definitionRef.revision) : ''} onChange={event => {
          const row = available[slot.personaId]?.find(row => row.revision === Number(event.target.value));
          if (row && recipeDefinitionSelectable(row)) update(index, { definitionRef: { kind: 'definition', id: slot.personaId, revision: row.revision, digest: row.digest } });
        }}>
          <option value="">当前引用 v{slot.definitionRef.revision}，请核对固定来源</option>
          {available[slot.personaId]?.map(row => <option key={row.revision} value={row.revision} disabled={!recipeDefinitionSelectable(row)}>v{row.revision} · {states[row.state] ?? row.state} · {short(row.digest)}</option>)}
        </select></label>
      </div>
      <small className="ct-mono">{slot.definitionRef.digest}</small>
      <label className="ct-field">任务类型（每行一项）<textarea aria-label="任务类型（每行一项）" rows={2} value={slot.taskTypes.join('\n')} onChange={event => update(index, { taskTypes: event.target.value.split('\n').filter(Boolean) })} /></label>
      <label className="ct-field">交接策略<select aria-label="交接策略" value={slot.handoffStrategy} onChange={() => update(index, { handoffStrategy: 'accepted_only' })}>
        {slot.handoffStrategy !== 'accepted_only' && <option value={slot.handoffStrategy} disabled>原策略不可用，请重新选择</option>}
        <option value="accepted_only">仅使用已签收交接</option>
      </select></label>
    </section>)}
    <button type="button" disabled={!nextSlot} onClick={() => { if (nextSlot) set({ slots: [...value.slots, nextSlot] }); }}>增加按需职责槽</button>
    {!nextSlot && <p className="ct-note">当前可执行任务已分配，或已达到36个槽位。</p>}
  </div>;
}

type Perform = (label: string, work: () => Promise<void>, mutation?: boolean) => Promise<void>;
function ScopeFields({ projectId, branchId, onProject, onBranch }: { projectId: string; branchId: string; onProject: (id: string) => void; onBranch: (id: string) => void }) {
  const [projects, setProjects] = useState<TeamScopeProject[]>([]);
  const [branches, setBranches] = useState<TeamScopeBranch[]>([]);
  const [loadError, setLoadError] = useState('');
  const [branchError, setBranchError] = useState('');
  const [manual, setManual] = useState(false);
  useEffect(() => {
    let alive = true; setLoadError('');
    void loadTeamScopeProjects().then(list => { if (alive) setProjects(list); }).catch(() => { if (alive) { setLoadError('工程列表暂时无法读取，可点「直接填写编号」使用原编号。'); setManual(true); } });
    return () => { alive = false; };
  }, []);
  useEffect(() => {
    if (!projectId) { setBranches([]); setBranchError(''); return; }
    let alive = true; setBranchError('');
    void loadTeamScopeBranches(projectId).then(list => { if (alive) { setBranches(list); setBranchError(''); } }).catch(() => { if (alive) { setBranches([]); setBranchError('原分支列表暂时无法读取，可点「直接填写编号」使用原编号。这不是空列表。'); } });
    return () => { alive = false; };
  }, [projectId]);
  if (manual) return <div className="ct-scope-fields"><label className="ct-field">原工程 ID<input value={projectId} onChange={event => onProject(event.target.value.trim())} placeholder="只读取当前作者有权访问的原工程" /></label><label className="ct-field">原分支 ID<input value={branchId} onChange={event => onBranch(event.target.value.trim())} placeholder="固定原分支" /></label></div>;
  return <div className="ct-scope-fields"><label className="ct-field">原工程<select aria-label="原工程选择" value={projectId} onChange={event => { onProject(event.target.value); const picked = projects.find(row => row.id === event.target.value); onBranch(picked?.defaultBranchId ?? ''); }}><option value="">选择当前账号有权访问的工程</option>{projects.map(project => <option key={project.id} value={project.id}>{project.name}</option>)}</select></label><label className="ct-field">原分支<select aria-label="原分支选择" value={branchId} onChange={event => onBranch(event.target.value)} disabled={!projectId || !branches.length}><option value="">{branchError ? '分支读不出来' : '固定原分支'}</option>{branches.map(branch => <option key={branch.id} value={branch.id}>{branch.name}</option>)}</select></label>{branchError ? <p className="ct-muted" role="alert">{branchError}</p> : null}{loadError ? <p className="ct-muted">{loadError}</p> : <button type="button" className="ct-text-action" onClick={() => setManual(true)}>直接填写编号</button>}</div>;
}
function Coverage({ value }: { value: TeamTraceList['coverage'] }) { return <p className="ct-muted">本页 {value.returned} 条，{value.hasMore ? '仍有后续记录' : value.completeForQuery ? '当前查询范围已读完' : '当前覆盖有限'}。范围限原作者、工程和分支。</p>; }
function TracePanel({ client, onOpenProject, perform, busy, onOperations, onComparison }: { client: CreativeTeamClient; onOpenProject: Props['onOpenProject']; perform: Perform; busy: boolean; onOperations: () => void; onComparison: (candidate: TeamFixedCase) => void }) {
  const [projectId, setProjectId] = useState(''), [branchId, setBranchId] = useState('');
  const scope = useRef(''); scope.current = `${projectId}:${branchId}`;
  const [list, setList] = useState<TeamTraceList | null>(null), [detail, setDetail] = useState<TeamTraceDetail | null>(null), [evaluations, setEvaluations] = useState<TeamEvaluations | null>(null);
  const [score, setScore] = useState(''), [verdict, setVerdict] = useState('needs_revision'), [comment, setComment] = useState(''), [artifactId, setArtifactId] = useState('');
  const [evaluationError, setEvaluationError] = useState(''), [evaluationPersisted, setEvaluationPersisted] = useState(true);
  const [fixedEvaluation, setFixedEvaluation] = useState<TeamEvaluations['evaluations'][number] | null>(null);
  const selected = useRef('');
  const evaluationKey = detail ? `${projectId}:${branchId}:${detail.trace.taskId}:${detail.trace.generation}` : '';
  useEffect(() => {
    if (!detail) return;
    try {
      const saved = client.draft('evaluation', evaluationKey);
      if (!saved) { setScore(''); setVerdict('needs_revision'); setComment(''); setArtifactId(''); return; }
      const value = JSON.parse(saved.text) as Record<string, unknown>;
      if (value.inputDigest !== detail.trace.inputDigest || teamJSON(value.definitionRef) !== teamJSON(detail.trace.definitionRef)) throw new Error('本机评价草稿对应的原输入或定义已变化，原稿保留，请先核对原任务。');
      setScore(typeof value.score === 'string' ? value.score : ''); setVerdict(typeof value.verdict === 'string' ? value.verdict : 'needs_revision'); setComment(typeof value.comment === 'string' ? value.comment : ''); setArtifactId(typeof value.artifactId === 'string' ? value.artifactId : ''); setEvaluationError(''); setEvaluationPersisted(true);
    } catch (caught) { setEvaluationError(teamError(caught)); setEvaluationPersisted(false); }
  }, [evaluationKey, detail?.trace.inputDigest, detail?.trace.definitionRef?.digest]);
  function editEvaluation(patch: Partial<{ score: string; verdict: string; comment: string; artifactId: string }>) {
    const value = { score, verdict, comment, artifactId, ...patch };
    setScore(value.score); setVerdict(value.verdict); setComment(value.comment); setArtifactId(value.artifactId);
    if (!detail) return;
    try { client.saveDraft('evaluation', evaluationKey, 0, json({ ...value, inputDigest: detail.trace.inputDigest, definitionRef: detail.trace.definitionRef })); setEvaluationError(''); setEvaluationPersisted(true); }
    catch (caught) { setEvaluationError(teamError(caught)); setEvaluationPersisted(false); }
  }
  useEffect(() => { setList(null); setDetail(null); setEvaluations(null); setFixedEvaluation(null); selected.current = ''; }, [projectId, branchId]);
  const load = (cursor?: string) => void perform('正在读取原生产任务', async () => { const original = scope.current; const next = parseTeamTraces(await client.read(`/traces?${teamQuery({ projectId, branchId, limit: 20, cursor })}`)); if (scope.current === original) setList(previous => cursor && previous ? { ...next, traces: [...previous.traces, ...next.traces] } : next); });
  const open = (taskId: string, generation: number, cursor?: string) => void perform('正在读取原代次追踪', async () => { const original = scope.current, target = `${taskId}:${generation}`; selected.current = target; const next = parseTeamTrace(await client.read(`/traces/${encodeURIComponent(taskId)}/generations/${generation}?${teamQuery({ projectId, branchId, limit: 30, cursor })}`)); if (scope.current !== original || selected.current !== target) return; if (next.trace.taskId !== taskId || next.trace.generation !== generation) throw new Error('原任务追踪身份无法核对。'); setDetail(previous => cursor && previous ? { ...next, entries: [...previous.entries, ...next.entries] } : next); if (!cursor) { setScore(''); setComment(''); setArtifactId(''); } const people = parseTeamEvaluations(await client.read(`/evaluations?${teamQuery({ projectId, branchId, limit: 50 })}`)); if (scope.current === original && selected.current === target) setEvaluations(people); });
  const evaluate = () => { if (!detail?.trace.definitionRef || !comment.trim() || score === '') return; const target = detail.trace, original = scope.current; void perform('正在保存原任务人工评价', async () => { const savedDraft = client.saveDraft('evaluation', evaluationKey, 0, json({ score, verdict, comment, artifactId, inputDigest: target.inputDigest, definitionRef: target.definitionRef })); await client.mutate('evaluation', `${target.taskId}:${target.generation}`, '/evaluations', { projectId, branchId, taskId: target.taskId, generation: target.generation, definitionRef: target.definitionRef, ...(artifactId ? { artifactId } : {}), score: Number(score), verdict, comment: comment.trim() }); if (scope.current === original && selected.current === `${target.taskId}:${target.generation}`) { setEvaluations(parseTeamEvaluations(await client.read(`/evaluations?${teamQuery({ projectId, branchId, limit: 50 })}`))); if (client.clearDraft(savedDraft)) { setComment(''); setScore(''); } } onOperations(); }, true); };
  return <section className="ct-insights" aria-label="原任务运行追踪"><header><h2>沿原任务看实际参与</h2><p>只读当前作者有权访问的元数据。开发者身份不提供他人私有正文、聊天或模型输入。</p></header><ScopeFields projectId={projectId} branchId={branchId} onProject={setProjectId} onBranch={setBranchId} /><div className="ct-save-actions"><button type="button" disabled={busy || !projectId || !branchId} onClick={() => load()}>读取原任务</button><button type="button" disabled={!projectId} onClick={() => onOpenProject(projectId)}>打开原工程</button></div>{list && <><Coverage value={list.coverage} /><div className="ct-trace-table-wrap"><table className="ct-trace-table"><thead><tr><th>岗位与原代次</th><th>定义 / 岗位合同</th><th>状态</th><th>实际记录</th></tr></thead><tbody>{list.traces.map(row => <tr key={`${row.taskId}:${row.generation}`}><td><button type="button" disabled={busy} onClick={() => open(row.taskId, row.generation)}>{row.memberName || row.roleId}<ChevronRight size={14} /><small>{row.taskType} · 第 {row.generation} 代</small></button></td><td>{row.definitionRef ? `配置 v${row.definitionRef.revision}` : row.definitionSource}<small>roleRevision {row.roleRevision}</small></td><td>{row.state}</td><td>{row.counts.tools} 工具 / {row.counts.reads} 读取 / {row.counts.artifacts} 产物</td></tr>)}</tbody></table></div>{!list.traces.length && <p className="ct-empty">此作者与分支没有可读的团队任务。没有创建演示运行。</p>}{list.coverage.hasMore && <button type="button" disabled={busy} onClick={() => load(list.coverage.nextCursor)}>继续读取任务</button>}</>}
    {detail && <section className="ct-trace-detail"><h3>{detail.trace.memberName || detail.trace.roleId} · 第 {detail.trace.generation} 代</h3><dl className="ct-trace-identities">{[['原计划', detail.trace.planId], ['原任务', detail.trace.taskId], ['原Run', detail.trace.runId], ['Gateway配置ID', detail.trace.gatewayConfigurationId], ['旧岗位合同修订', String(detail.trace.roleRevision)], ['成员', detail.trace.memberId], ['配置定义', detail.trace.definitionRef ? `${detail.trace.definitionRef.id} v${detail.trace.definitionRef.revision}` : detail.trace.definitionSource], ['团队配方', detail.trace.recipeRef ? `${detail.trace.recipeRef.id} v${detail.trace.recipeRef.revision}` : '未绑定配方'], ['同版来源摘要', detail.trace.sourceDigest], ['完整输入摘要', detail.trace.inputDigest]].map(([key, value]) => <div key={key}><dt>{key}</dt><dd>{value || '未记录'}</dd></div>)}</dl><p className="ct-note">供应商报告输入 {detail.trace.usage.inputTokens} / 输出 {detail.trace.usage.outputTokens} tokens，未知用量 {detail.trace.usage.unknownAttempts} 次。费用状态 {detail.trace.usage.costStatus}；原账本冻结 {detail.trace.usage.heldCredits ?? '未报告'} / 已结算 {detail.trace.usage.settledCredits ?? '未报告'} 积分。tokens不当金额或质量。</p><ol className="ct-trace-entries">{detail.entries.map(entry => <li key={`${entry.kind}:${entry.id}`}><time>{time(entry.at)}</time><strong>{entry.kind}</strong><span>{entry.state || entry.operationId || entry.eventType || '原记录'}</span><small>{entry.id}</small>{entry.complete !== undefined && <small>{entry.complete ? '读取覆盖完整' : '读取覆盖有限'}</small>}{entry.contractPassed !== undefined && <small>{entry.contractPassed ? '结构合同通过' : '结构合同未通过'}</small>}<CreativeTeamMemoryTrace entry={entry} /><CreativeTeamKnowledgeTrace entry={entry} /></li>)}</ol><Coverage value={detail.coverage} />{detail.coverage.hasMore && <button type="button" disabled={busy} onClick={() => open(detail.trace.taskId, detail.trace.generation, detail.coverage.nextCursor)}>继续读取本代次记录</button>}
      <form className="ct-evaluation" aria-label="原任务人工评价" onSubmit={event => { event.preventDefault(); evaluate(); }}><h3>人工评价此原代次</h3><p className="ct-muted">评价不采用产物、不关闭独立finding、不发布配置。{!detail.trace.definitionRef && '内置旧任务没有固定可评价定义，保留其原运行。'}</p>{evaluationError && <p className="ct-error" role="alert">{evaluationError}</p>}<fieldset disabled={busy || !detail.trace.definitionRef}><div className="ct-two-fields"><label className="ct-field">评分<select aria-label="人工评价评分" value={score} onChange={event => editEvaluation({ score: event.target.value })}><option value="">明确选择0–5分</option>{[0, 1, 2, 3, 4, 5].map(value => <option key={value} value={value}>{value}</option>)}</select></label><label className="ct-field">结论<select value={verdict} onChange={event => editEvaluation({ verdict: event.target.value })}><option value="pass">通过</option><option value="needs_revision">需修改</option><option value="reject">退回</option></select></label></div><label className="ct-field">绑定实际产物（可选）<select value={artifactId} onChange={event => editEvaluation({ artifactId: event.target.value })}><option value="">评价整个原代次</option>{detail.entries.filter(entry => entry.kind === 'artifact').map(entry => <option key={entry.id} value={entry.artifactId || entry.id}>{entry.artifactId || entry.id}</option>)}</select></label><label className="ct-field">评价依据<textarea aria-label="人工评价依据" maxLength={4000} rows={4} value={comment} onChange={event => editEvaluation({ comment: event.target.value })} /></label><button className="ct-primary" type="submit" disabled={!evaluationPersisted || score === '' || !comment.trim()}>保存人工评价</button></fieldset></form>
      {evaluations && <section><h3>已记录的人评</h3>{evaluations.evaluations.filter(row => row.taskId === detail.trace.taskId && row.generation === detail.trace.generation).map(row => <article className="ct-human-review" key={row.commandId}><strong>{row.score} / 5 · {row.verdict}</strong><p>{row.comment}</p><small>{time(row.createdAt)} · {row.commandId}</small><button type="button" disabled={busy} onClick={() => setFixedEvaluation(row)}>整理为固定评测候选</button></article>)}<Coverage value={evaluations.coverage} /></section>}
      {fixedEvaluation && fixedEvaluation.taskId === detail.trace.taskId && fixedEvaluation.generation === detail.trace.generation && <TeamFixedCaseBuilder key={`${projectId}:${branchId}:${fixedEvaluation.commandId}`} client={client} projectId={projectId} branchId={branchId} detail={detail} evaluation={fixedEvaluation} busy={busy} perform={perform} onComparison={onComparison} />}
    </section>}
  </section>;
}
function ExperimentPanel({ perform, busy }: { perform: Perform; busy: boolean }) {
  const [projectId, setProjectId] = useState('');
  const [projects, setProjects] = useState<TeamScopeProject[]>([]);
  const [list, setList] = useState<ExperimentSummary[] | null>(null);
  const [detail, setDetail] = useState<ExperimentDetail | null>(null);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [confirmStop, setConfirmStop] = useState(false);
  const client = useMemo(() => new ExperimentsClient(), []);
  useEffect(() => {
    let alive = true;
    void loadTeamScopeProjects().then(rows => { if (alive) setProjects(rows); }).catch(() => { if (alive) setError('工程列表暂时无法读取，请稍后重试。'); });
    return () => { alive = false; };
  }, []);
  const load = () => { if (!projectId) return; void perform('正在读取团队实验', async () => { setDetail(null); setConfirmStop(false); setList(await client.list(projectId)); }); };
  const open = (experimentId: string) => void perform('正在读取实验详情', async () => { setDetail(await client.detail(experimentId, projectId)); });
  const stop = (experiment: ExperimentDetail) => { if (!confirmStop) { setConfirmStop(true); return; } const target = `${experiment.id}:${experiment.revision}`; void perform('正在请求停止实验', async () => { const receipt = await client.stop({ commandId: crypto.randomUUID(), projectId, experimentId: experiment.id, expectedRevision: experiment.revision }) as { commandId?: string; state?: string }; setNotice(`原停止请求已提交：${String(receipt.commandId ?? '编号待核对')}（${String(receipt.state ?? '状态待核对')}）。只取消未准入样本，进行中样本保留原对账。`); setConfirmStop(false); await client.list(projectId).then(next => { if (target === `${experiment.id}:${experiment.revision}`) setList(next); }).catch(() => undefined); setDetail(null); }, true); };
  return <section className="ct-insights" aria-label="团队实验工作台"><header><h2>团队实验工作台</h2><p>只读当前作者有权访问的实验。准备、接受与评测命令仍沿原开发者流程；本面板只读取、核对原编号与请求停止。没有实验时不会创建演示数据。</p></header>
    <label className="ct-field">原工程<select aria-label="实验工程选择" value={projectId} onChange={event => { setProjectId(event.target.value); setList(null); setDetail(null); setConfirmStop(false); }}><option value="">选择当前账号有权访问的工程</option>{projects.map(project => <option key={project.id} value={project.id}>{project.name}</option>)}</select></label>
    <div className="ct-save-actions"><button type="button" disabled={busy || !projectId} onClick={load}>读取实验列表</button>{projectId && <button type="button" disabled={busy} onClick={() => load()}>重新读取</button>}</div>
    {error && <p className="ct-error" role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
    {list && <div className="ct-trace-table-wrap"><table className="ct-trace-table"><thead><tr><th>实验问题</th><th>基线/候选</th><th>样本状态</th><th>费用</th><th>操作</th></tr></thead><tbody>{list.map(row => <tr key={row.id}><td><button type="button" disabled={busy} onClick={() => open(row.id)}>{row.question}<small>v{row.revision} · {row.stopped ? '已停止' : '进行中'}</small></button></td><td><small>r{row.baselineRevision} → r{row.candidateRevision}</small></td><td>{Object.entries(row.counts).map(([state, count]) => <small key={state}>{state} {count}</small>)}</td><td>{row.costStatus}</td><td><button type="button" disabled={busy} onClick={() => open(row.id)}>读取详情</button></td></tr>)}</tbody></table>{!list.length && <p className="ct-empty">此工程没有已保存的实验。</p>}</div>}
    {detail && <section className="ct-trace-detail"><h3>{detail.question}</h3><dl className="ct-trace-identities">{[['实验编号', detail.id], ['计划编号', detail.planId], ['基线修订', detail.baselineRevision], ['候选修订', detail.candidateRevision], ['请求上限', String(detail.requestLimit)], ['输出上限', String(detail.outputTokenLimit)], ['费用状态', detail.costStatus], ['已登记评阅', detail.reviews.length ? `${detail.reviews.length} 份` : '暂无']].map(([key, value]) => <div key={key}><dt>{key}</dt><dd>{value}</dd></div>)}</dl><p className="ct-note">评测标准：{detail.rubric}</p><p className="ct-note">输入样例 {detail.inputs.length} 条{detail.repetitions ? `，重复 ${detail.repetitions} 次` : ''}。样本状态 {Object.entries(detail.counts).map(([state, count]) => `${state} ${count}`).join('、') || '尚无'}。本面板不构造 A/B 映射，不把样本结果当作采纳决定。</p>
      {!detail.stopped && <div className="ct-save-actions"><button type="button" disabled={busy} onClick={() => stop(detail)}>{confirmStop ? '再次点击确认停止（只取消未准入样本）' : '请求停止实验'}</button>{confirmStop && <button type="button" disabled={busy} onClick={() => setConfirmStop(false)}>取消</button>}</div>}
      {detail.reviews.length > 0 && <section><h3>已登记评阅</h3><ul className="ct-trace-entries">{detail.reviews.map(reviewId => <li key={reviewId}><strong>评阅 {reviewId}</strong><span><button type="button" disabled={busy} onClick={() => window.open(experimentResultURL(detail.id, reviewId, 'A', projectId), '_blank', 'noopener')}>下载 A 结果</button> <button type="button" disabled={busy} onClick={() => window.open(experimentResultURL(detail.id, reviewId, 'B', projectId), '_blank', 'noopener')}>下载 B 结果</button></span><small>下载会登记原审计记录，不改变实验状态。</small></li>)}</ul></section>}
    </section>}
  </section>;
}
function ComparisonPanel({ client, selection, view, perform, busy, candidate, onReadVersions, onClearCandidate }: { client: CreativeTeamClient; selection: Selection | null; view: TeamDocumentView | null; perform: Perform; busy: boolean; candidate: TeamFixedCase | null; onReadVersions: () => void; onClearCandidate: () => void }) {
  const [projectId, setProjectId] = useState(''), [branchId, setBranchId] = useState(''), [left, setLeft] = useState(''), [right, setRight] = useState('');
  const [value, setValue] = useState<TeamComparison | null>(null);
  useEffect(() => { if (!candidate) return; const request = teamFixedCaseComparison(candidate); setProjectId(request.projectId); setBranchId(request.branchId); setLeft(String(request.leftRevision)); setRight(''); }, [candidate?.revisionId]);
  const candidateRevision = candidate && view?.versions.find(row => row.revision === candidate.origin.definitionRef.revision);
  const candidateProblem = teamFixedCaseComparisonProblem(candidate, selection, view, projectId, branchId, left);
  const basis = `${selection?.kind}:${selection?.key}:${projectId}:${branchId}:${left}:${right}`, live = useRef(basis); live.current = basis;
  useEffect(() => { setValue(null); }, [basis]);
  const compare = (cursor?: string) => void perform('正在比较固定版本与真实观察', async () => { if (!selection || candidateProblem) return; const original = basis; const next = parseTeamComparison(await client.read(`/comparison?${teamQuery({ projectId, branchId, kind: selection.kind, key: selection.key, leftRevision: left, rightRevision: right, limit: 50, cursor })}`)); if (candidate && !teamFixedCaseComparisonMatches(candidate, next, Number(right), view?.versions.find(row => row.revision === Number(right))?.digest)) throw new Error('版本比较没有返回所选的两份原固定定义，保留候选并停止展示。'); if (live.current === original) setValue(next); });
  return <section className="ct-insights" aria-label="配置版本比较"><header><h2>比较配置，保留真实证据</h2><p>当前对象 {selection?.key || '请先选择岗位或配方'}。同一来源摘要可以并列观察；缺少固定对照不能断言配置造成质量提升。</p></header>{candidate && <section aria-label="候选带入的比较范围"><p className="ct-note">候选 {candidate.caseId} · 修订 {candidate.revisionId}，固定 {candidate.origin.definitionRef.id} v{candidate.origin.definitionRef.revision}。右侧须明确选择同一定义的另一已保存修订；此页只比较已有观察，不运行新对照，也不使用 PromptDefinition。</p>{candidateProblem && <p className="ct-error" role="alert">{candidateProblem}</p>}<button type="button" disabled={busy} onClick={onClearCandidate}>解除候选范围，保留已保存候选</button></section>}<ScopeFields projectId={projectId} branchId={branchId} onProject={setProjectId} onBranch={setBranchId} />{view?.nextCursor && <button type="button" disabled={busy} onClick={onReadVersions}>继续读取已保存版本</button>}<div className="ct-two-fields">{[{ label: '左侧修订', value: left, set: setLeft }, { label: '右侧修订', value: right, set: setRight }].map(item => <label className="ct-field" key={item.label}>{item.label}<select value={item.value} onChange={event => item.set(event.target.value)}><option value="">选择已保存修订</option>{candidate && item.label === '左侧修订' && !candidateRevision && <option value={candidate.origin.definitionRef.revision}>原候选 v{candidate.origin.definitionRef.revision}（待补读）</option>}{view?.versions.map(row => <option key={row.revision} value={row.revision}>v{row.revision} · {states[row.state] ?? row.state}</option>)}</select></label>)}</div><button type="button" disabled={busy || !!candidateProblem || !projectId || !branchId || !left || !right || left === right} onClick={() => compare()}>比较两份固定修订</button>{value && <><p className="ct-note">{value.notice}</p><Coverage value={value.coverage} />{value.coverage.hasMore && <button type="button" disabled={busy} onClick={() => compare(value.coverage.nextCursor)}>继续读取比较观察</button>}<table className="ct-comparison"><thead><tr><th>真实观察</th><th>配置 v{value.left.ref.revision}</th><th>配置 v{value.right.ref.revision}</th></tr></thead><tbody>{[{ label: '观察到的原代次', key: 'observedGenerations' }, { label: '执行成功', key: 'succeeded' }, { label: '执行失败', key: 'failed' }, { label: '未知尝试', key: 'unknownAttempts' }, { label: '人工评价份数', key: 'evaluations' }].map(row => <tr key={row.key}><th>{row.label}</th><td>{value.left[row.key as 'succeeded']}</td><td>{value.right[row.key as 'succeeded']}</td></tr>)}</tbody></table><p className="ct-muted">{value.sameObservedInputs ? '已观察输入摘要集合相同。' : '已观察输入不同或覆盖不足。'}{value.causalComparisonAllowed ? '按服务端评估范围解释比较。' : '不能作因果质量结论。'}</p><h3>配置差异</h3>{value.differences.length ? value.differences.map(row => <details className="ct-difference" key={row.field} open><summary>{row.field}</summary><div><section><h4>左侧原值</h4><pre>{json(row.left)}</pre></section><section><h4>右侧原值</h4><pre>{json(row.right)}</pre></section></div></details>) : <p>这两份修订没有报告配置字段差异。</p>}</>}</section>;
}

export function CreativeTeamMemoryTrace({ entry }: { entry: TeamTraceDetail['entries'][number] }) {
  if (!entry.kind.startsWith('memory_') && !entry.memoryIds && !entry.retrievalIds && !entry.memoryInvalidated && !entry.memoryPayloadDeleted) return null;
  return <div aria-label="制作记忆引用元数据" style={{ gridColumn: '1 / -1', minWidth: 0, overflowWrap: 'anywhere' }}><p className="ct-note">{entry.kind === 'memory_selection' ? '仅选入准备，不表示实际读取。' : `原 attempt 状态 ${entry.state || '未报告'}；用量确定性 ${entry.usageCertainty || '未报告'}。不能据此推定内容质量。`}</p>{entry.memoryPayloadDeleted ? <p className="ct-note">正文已遗忘，仅留历史身份。</p> : entry.memoryInvalidated && <p className="ct-note">原记忆已失效，不能继续派发或采用。</p>}<p className="ct-note">条目引用 {entry.memoryIds?.length ?? 0} · 检索引用 {entry.retrievalIds?.length ?? 0}</p><details><summary>原引用 ID</summary><p className="ct-note">{entry.memoryIds?.join('、') || '无条目引用'}</p><p className="ct-note">{entry.retrievalIds?.join('、') || '无检索引用'}</p></details></div>;
}

export function CreativeTeamKnowledgeTrace({ entry }: { entry: TeamTraceDetail['entries'][number] }) {
  if (!entry.kind.startsWith('knowledge_') && !entry.knowledgeIds && !entry.knowledgePreviewIds && !entry.knowledgeInvalidated && !entry.knowledgePayloadDeleted) return null;
  return <div aria-label="知识参考引用元数据" style={{ gridColumn: '1 / -1', minWidth: 0, overflowWrap: 'anywhere' }}><p className="ct-note">{entry.kind === 'knowledge_selection' ? '仅固定选入，不表示已发送给模型。继承引用只作来源追踪，不再次注入正文。' : `原 attempt 状态 ${entry.state || '未报告'}；用量确定性 ${entry.usageCertainty || '未报告'}。${entry.usageCertainty === 'not_dispatched' ? '本次未派发，不称已发送。' : '实际发送也不证明模型理解、网页读取或内容质量。'}`}</p>{entry.knowledgePayloadDeleted || entry.kind === 'knowledge_usage' && entry.payloadDeleted ? <p className="ct-note">知识派生正文已清除，仅留原引用身份。</p> : entry.knowledgeInvalidated && <p className="ct-note">原知识或模型输入许可已失效，不能继续派发或采用。</p>}<p className="ct-note">知识引用 {entry.knowledgeIds?.length ?? 0} · 原预览引用 {entry.knowledgePreviewIds?.length ?? 0}</p><details><summary>原知识引用 ID</summary><p className="ct-note">{entry.knowledgeIds?.join('、') || '无知识引用'}</p><p className="ct-note">{entry.knowledgePreviewIds?.join('、') || '无原预览引用'}</p></details></div>;
}
