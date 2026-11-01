import type { TeamRecipeSelection } from '@/lib/orafo/team-recipe-selection';
import { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowUpRight, FileText, LoaderCircle, Play, RefreshCw, Settings2, ShieldCheck } from 'lucide-react';
import { useSession } from './auth-gate';
import DeveloperAgentMedia from './developer-agent-media';
import { api, OrafoApiError } from '@/lib/orafo/http';
import { getSnapshot, listProjectRows } from '@/lib/orafo/projects';
import { projectListPhaseFromError, projectListState, type ProjectListPhase } from '@/lib/orafo/project-list-state';
import { parseTeamDocument, teamRecipeSchema, teamJSON, type TeamDocumentView } from '@/lib/orafo/creative-team-center';
import { agentRunContextScope, agentRunError, DeveloperAgentRunClient, parseAgentRunCatalog, professionalTask, type AgentRunAdmission, type AgentRunCatalog, type AgentRunExecution, type AgentRunNavigation, type AgentRunOperation, type AgentRunPrepared, type AgentRunReviewSource, type AgentRunScope } from '@/lib/orafo/developer-agent-runner';
import type { ProjectRow, Snapshot } from '@/lib/orafo/types';
import type { DramaOperation } from '@/lib/orafo/drama-production';
import { useHelpPreservedOperation } from './function-help';
import { DramaProjectMemoryPanel, DramaProjectMemoryUsage, type ConfirmedProjectMemory } from './canvas/drama-project-memory';
import { DramaProjectKnowledgePanel, DramaProjectKnowledgeUsage, type ConfirmedProjectKnowledge } from './canvas/drama-project-knowledge';
import { registeredProfessionalContextTask, type ProjectContextTaskType } from '@/lib/orafo/drama-context-task';
import { projectMemoryGoalKey } from '@/lib/orafo/drama-project-memory';
import { projectKnowledgeGoalKey } from '@/lib/orafo/drama-project-knowledge';
import './developer-agent-runner.css';

type Props = { selectionRequest: AgentRunNavigation; active?: boolean; onManagePersona: (personaId: string) => void; onOpenProject: (projectId: string) => void };
const format = (value: unknown) => JSON.stringify(value, null, 2);
const states: Record<string, string> = { queued: '排队中', running: '运行中', succeeded: '已完成', failed: '未完成', blocked: '等待处理', cancelled: '已取消', interrupted: '结果待核对', waiting_input: '等待补充', waiting_approval: '等待确认', waiting_external: '结果待核对', accepted: '已受理', delivered: '候选已交付', pending: '提交结果待核对', unknown: '提交结果待核对', rejected: '已拒绝' };
const terminal = ['succeeded', 'failed', 'cancelled', 'interrupted'];
const scopeKey = (scope: AgentRunScope | null) => scope ? [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId, scope.personaId].join(':') : '';

export default function DeveloperAgentRunner(props: Props) {
  const { session } = useSession();
  if (session.developer !== true) return null;
  return <AgentRunWorkspace key={`${session.workspace.id}:${session.user.id}`} {...props} />;
}

function AgentRunWorkspace({ selectionRequest, active = true, onManagePersona, onOpenProject }: Props) {
  const { session, refreshDeveloperAccess } = useSession();
  const [personaId, setPersonaId] = useState(selectionRequest.personaId);
  const [catalog, setCatalog] = useState<AgentRunCatalog | null>(null), [projects, setProjects] = useState<ProjectRow[]>([]), [listPhase, setListPhase] = useState<ProjectListPhase>('loading');
  const [projectId, setProjectId] = useState(''), [targetId, setTargetId] = useState('');
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null), [configuration, setConfiguration] = useState<TeamDocumentView | null>(null);
  const [recipeKey,setRecipeKey]=useState(''),[recipeSlotId,setRecipeSlotId]=useState(''),[recipeDocument,setRecipeDocument]=useState<TeamDocumentView|null>(null);
  const [goal, setGoal] = useState(''), [persisted, setPersisted] = useState(true);
  const [reviewSource, setReviewSource] = useState<AgentRunReviewSource | null>(null), [handoffs, setHandoffs] = useState<DramaOperation[]>([]);
  const [memory, setMemory] = useState<ConfirmedProjectMemory | null>(null), [knowledge, setKnowledge] = useState<ConfirmedProjectKnowledge | null>(null);
  const initializedClient = useRef<DeveloperAgentRunClient | null>(null), loadedProject = useRef<string | null>(null), loadedConfiguration = useRef(''), catalogLoaded = useRef(false), handledNavigation = useRef(''), selectionBasis = useRef('');
  const [prepared, setPrepared] = useState<AgentRunPrepared | null>(null), [confirmed, setConfirmed] = useState(false);
  const [admission, setAdmission] = useState<AgentRunAdmission | null>(null), [execution, setExecution] = useState<AgentRunExecution | null>(null);
  const [operations, setOperations] = useState<AgentRunOperation[]>([]), [busy, setBusy] = useState(''), [error, setError] = useState('');
  const [denied, setDenied] = useState(false), [refresh, setRefresh] = useState(0), [loadingSource, setLoadingSource] = useState(false);
  const [catalogRefresh, setCatalogRefresh] = useState(0);
  const alive = useRef(true), deniedRef = useRef(false), actionLock = useRef(false), actionEpoch = useRef(0), projectEpoch = useRef(0), clientEpoch = useRef(0);
  const ramDrafts = useRef(new Map<string, string>()), heading = useRef<HTMLHeadingElement>(null);
  const source = snapshot?.entities.find(row => row.id === targetId);
  const scope: AgentRunScope | null = snapshot && source ? { userId: session.user.id, workspaceId: session.workspace.id, projectId: snapshot.project.id, branchId: snapshot.project.branchId, personaId, targetId } : null;
  const current = useRef<AgentRunScope | null>(scope); current.current = alive.current && !deniedRef.current && session.developer === true ? scope : null;
  const identity = `${session.workspace.id}:${session.user.id}`;
  const identityNow = useRef(identity); identityNow.current = session.developer === true ? identity : '';
  function rejectAccess() { deniedRef.current = true; current.current = null; setDenied(true); setPrepared(null); setExecution(null); setSnapshot(null); setConfiguration(null); setMemory(null); setKnowledge(null); setConfirmed(false); void refreshDeveloperAccess().catch(() => undefined); }
  const authorize = useRef(async () => true);
  authorize.current = async () => { const before = identityNow.current; const allowed = await refreshDeveloperAccess(); if (!allowed || identityNow.current !== before || !alive.current) { if (alive.current) rejectAccess(); return false; } return true; };
  const client = useMemo(() => {
    const epoch = ++clientEpoch.current;
    return scope ? new DeveloperAgentRunClient(scope, { current: () => alive.current && !deniedRef.current && clientEpoch.current === epoch ? current.current : null, authorize: () => authorize.current(), onDenied: rejectAccess }) : null;
  }, [scopeKey(scope)]);
  const persona = catalog?.personas.find(row => row.personaId === personaId), task = catalog ? professionalTask(catalog, personaId) : undefined;
  const pending = operations.some(row => ['pending', 'unknown'].includes(row.state)) || handoffs.some(row => row.state === 'pending');
  const contextScope = useMemo(() => scope ? agentRunContextScope(scope) : null, [scopeKey(scope)]);
  const activeReviewSource = scope && personaId === 'script_reviewer' && reviewSource?.projectId === scope.projectId && reviewSource.branchId === scope.branchId && reviewSource.targetId === scope.targetId ? reviewSource : null;
  const activeRecipeVersion=recipeDocument?.activeRef ? recipeDocument.versions.find(row=>row.revision===recipeDocument.activeRef!.revision&&row.digest===recipeDocument.activeRef!.digest):undefined;
  const recipeBody=teamRecipeSchema.safeParse(activeRecipeVersion?.document);
  const recipeSlots=recipeBody.success?recipeBody.data.slots.filter(slot=>slot.personaId===personaId&&slot.taskTypes.includes(`professional.${personaId}`)):[];
  const recipeSlot=recipeSlotId?recipeSlots.find(slot=>slot.slotId===recipeSlotId):recipeSlots.length===1?recipeSlots[0]:undefined;
  const recipeSelection:TeamRecipeSelection|undefined=recipeKey && recipeDocument?.key===recipeKey && recipeDocument.enabled && recipeDocument.activeRef && recipeSlot ? {recipeRef:{...recipeDocument.activeRef,kind:'recipe'},slotId:recipeSlot.slotId}:undefined;
  const selectedDefinitionRef=recipeKey?recipeSelection?recipeSlot?.definitionRef:undefined:configuration?.activeRef;
  const ready = !!configuration?.enabled && !!configuration.activeRef && !!selectedDefinitionRef && !!task?.available;
  const contextTask = useMemo(() => { if (!catalog) return null; try { return registeredProfessionalContextTask(catalog, personaId); } catch { return null; } }, [catalog, personaId]);
  const contextBasis = JSON.stringify([scopeKey(scope), source?.revision, configuration?.activeRef?.revision, configuration?.activeRef?.digest, configuration?.enabled,recipeSelection]);
  const preparedCurrent = !!prepared && !prepared.memoryInvalidated && !prepared.memoryPayloadDeleted && !prepared.knowledgeInvalidated && !prepared.knowledgePayloadDeleted && ready && selectedDefinitionRef?.revision === prepared.preparationPolicy.definitionRef.revision && selectedDefinitionRef?.digest === prepared.preparationPolicy.definitionRef.digest && teamJSON(prepared.request.teamRecipeSelection)===teamJSON(recipeSelection) && source?.revision === prepared.frozen.objectRevision;

  useHelpPreservedOperation(() => { alive.current = false; current.current = null; projectEpoch.current++; actionEpoch.current++; actionLock.current = false; });
  useEffect(() => { alive.current = true; }, []);
  useEffect(() => {
    if (handledNavigation.current === selectionRequest.id) return; handledNavigation.current = selectionRequest.id;
    if (personaId !== selectionRequest.personaId) { setPersonaId(selectionRequest.personaId); setPrepared(null); setAdmission(null); setExecution(null); setConfirmed(false); }
    if (active) requestAnimationFrame(() => heading.current?.focus({ preventScroll: true }));
  }, [selectionRequest.id]);
  useEffect(() => {
    if (catalogLoaded.current) return;
    let live = true;
    setListPhase('loading');
    void (async () => {
      if (!await authorize.current()) return;
      const [raw, rows] = await Promise.all([api.request('GET', '/developer/creative-team/catalog'), listProjectRows('active')]);
      if (live && alive.current && !deniedRef.current) { catalogLoaded.current = true; setCatalog(parseAgentRunCatalog(raw)); setProjects(rows); setListPhase('ready'); }
    })().catch(caught => { if (live && alive.current) { if (caught instanceof OrafoApiError && [401, 403].includes(caught.status)) { setListPhase('forbidden'); rejectAccess(); } else { setListPhase(projectListPhaseFromError(caught)); setError(agentRunError(caught)); } } });
    return () => { live = false; };
  }, [catalogRefresh]);
  useEffect(() => {
    if (!active) { loadedConfiguration.current = ''; return; }
    const queryKey = `${personaId}:${refresh}`; if (loadedConfiguration.current === queryKey) return;
    let live = true; setConfiguration(null);
    void api.request('GET', `/developer/creative-team/documents?${new URLSearchParams({ kind: 'definition', key: personaId, limit: '20' })}`).then(raw => {
      if (live && alive.current && !deniedRef.current) { loadedConfiguration.current = queryKey; setConfiguration(parseTeamDocument(raw, { userId: session.user.id, workspaceId: session.workspace.id }, 'definition', personaId)); }
    }).catch(caught => { if (live && alive.current) { if (caught instanceof OrafoApiError && [401, 403].includes(caught.status)) rejectAccess(); else setError(agentRunError(caught)); } });
    return () => { live = false; };
  }, [personaId, refresh, active]);
  useEffect(()=>{
    let live=true;setRecipeDocument(null);setMemory(null);setKnowledge(null);
    if(!recipeKey||!active)return;
    void (async()=>{
      const selection={kind:'recipe' as const,key:recipeKey};let cursor:string|undefined,first:TeamDocumentView|undefined;const seen=new Set<string>();
      do {
        const params=new URLSearchParams({...selection,limit:'50',...(cursor?{cursor}:{})});
        const page=parseTeamDocument(await api.request('GET',`/developer/creative-team/documents?${params}`),{userId:session.user.id,workspaceId:session.workspace.id},'recipe',recipeKey);
        if(!live||!alive.current||deniedRef.current)return;
        if(!first)first=page;else if(JSON.stringify(first.activeRef)!==JSON.stringify(page.activeRef)||first.enabled!==page.enabled)throw new Error('读取期间团队配方已换版，请重新读取。');
        else first={...first,versions:[...first.versions,...page.versions]};
        if(!first.activeRef||first.versions.some(row=>row.revision===first!.activeRef!.revision&&row.digest===first!.activeRef!.digest))break;
        cursor=page.nextCursor;if(cursor&&seen.has(cursor))throw new Error('团队版本分页回执重复，请保留当前选择后重新读取。');if(cursor)seen.add(cursor);
      }while(cursor);
      if(live&&first)setRecipeDocument(first);
    })().catch(caught=>{if(live&&alive.current){if(caught instanceof OrafoApiError&&[401,403].includes(caught.status))rejectAccess();else setError(agentRunError(caught));}});
    return()=>{live=false;};
  },[recipeKey,personaId,refresh,active]);
  useEffect(() => {
    if (loadedProject.current === projectId) return; loadedProject.current = projectId;
    const epoch = ++projectEpoch.current; setSnapshot(null); setTargetId(''); setPrepared(null); setAdmission(null); setExecution(null); setConfirmed(false);
    if (!projectId) { setLoadingSource(false); return; }
    setLoadingSource(true);
    void getSnapshot(projectId).then(value => {
      if (projectEpoch.current !== epoch || !alive.current || deniedRef.current) return;
      if (value.project.id !== projectId || !value.project.branchId) throw new Error('工程或分支身份无法核对，请重新选择。');
      setSnapshot(value);
    }).catch(caught => { if (projectEpoch.current === epoch && alive.current) { if (caught instanceof OrafoApiError && [401, 403].includes(caught.status)) rejectAccess(); else setError(agentRunError(caught)); } }).finally(() => { if (projectEpoch.current === epoch && alive.current) setLoadingSource(false); });
  }, [projectId]);
  useEffect(() => {
    if (initializedClient.current === client) return; initializedClient.current = client;
    actionEpoch.current++; actionLock.current = false; setBusy(''); setMemory(null); setKnowledge(null); setHandoffs([]);
    setReviewSource(value => scope && personaId === 'script_reviewer' && value?.projectId === scope.projectId && value.branchId === scope.branchId && value.targetId === scope.targetId ? value : null);
    setPrepared(null); setAdmission(null); setExecution(null); setConfirmed(false); setOperations([]); setError(''); setPersisted(true);
    if (!client) { setGoal(''); return; }
    try { const key = scopeKey(client.scope); setGoal(ramDrafts.current.get(key) ?? client.draft()?.goal ?? ''); setOperations(client.operations()); }
    catch (caught) { setPersisted(false); setError(agentRunError(caught)); }
  }, [client]);
  useEffect(() => { const key = JSON.stringify([contextBasis, contextTask, goal.trim()]); if (selectionBasis.current === key) return; selectionBasis.current = key; setMemory(null); setKnowledge(null); setConfirmed(false); }, [contextBasis, contextTask, goal]);
  async function readContextPolicy(taskType: ProjectContextTaskType) { if (!client || taskType !== contextTask) throw new Error('当前岗位或来源已变化，请重新选择。'); if(recipeKey&&!recipeSelection)throw new Error('请明确选择本岗位的已启用团队槽位。'); return client.policy(recipeSelection); }
  async function memoryChanged() { setPrepared(null); setConfirmed(false); setExecution(null); if (client && admission) { const before = scopeKey(client.scope), value = await client.execution(admission); if (stillHere(before)) setExecution(value); } }

  function editGoal(value: string) {
    setGoal(value); setError('');
    if (!client) return;
    ramDrafts.current.set(scopeKey(client.scope), value);
    try { client.saveDraft(value); setPersisted(true); } catch (caught) { setPersisted(false); setError(agentRunError(caught)); }
  }
  async function perform(label: string, work: () => Promise<void>) {
    if (actionLock.current || !client) return;
    const before = scopeKey(client.scope), epoch = ++actionEpoch.current; actionLock.current = true; setBusy(label); setError('');
    try { await work(); }
    catch (caught) { if (alive.current && scopeKey(current.current) === before) { if (caught instanceof OrafoApiError && [401, 403].includes(caught.status)) rejectAccess(); else setError(agentRunError(caught)); } }
    finally { if (actionEpoch.current === epoch) { actionLock.current = false; if (alive.current && scopeKey(current.current) === before) { try { setOperations(client.operations()); } catch (caught) { setError(agentRunError(caught)); } setBusy(''); } } }
  }
  function stillHere(before: string) { return alive.current && !deniedRef.current && scopeKey(current.current) === before; }
  async function prepare() {
    if (!client || !selectedDefinitionRef || !ready) return;
    if (!await authorize.current()) return;
    const before = scopeKey(client.scope), oldRevision = source?.revision;
    const fresh = await getSnapshot(client.scope.projectId); if (!stillHere(before)) return;
    const target = fresh.entities.find(row => row.id === client.scope.targetId);
    if (fresh.project.branchId !== client.scope.branchId || !target || target.revision !== oldRevision) { setSnapshot(fresh); throw new Error('来源已变化，请核对当前来源后重新准备。'); }
    const next = await client.prepare(fresh, goal, selectedDefinitionRef, { ...(recipeSelection?{teamRecipeSelection:recipeSelection}:{}), ...(memory && contextTask && memory.key === projectMemoryGoalKey(contextTask, goal.trim()) ? { memory } : {}), ...(knowledge && contextTask && knowledge.key === projectKnowledgeGoalKey(contextTask, goal.trim()) ? { knowledge } : {}), ...(activeReviewSource ? { reviewSource: activeReviewSource } : {}) });
    if (stillHere(before)) { setPrepared(next); setAdmission(null); setExecution(null); setConfirmed(false); }
  }
  async function execute() {
    if (!client || !prepared || !confirmed) return;
    const before = scopeKey(client.scope), original = prepared;
    const next = await client.admit(original); if (!stillHere(before)) return;
    setAdmission(next); setHandoffs(client.handoffOperations(next)); setPrepared(null); setConfirmed(false);
    const result = await client.execution(next); if (stillHere(before)) setExecution(result);
  }
  async function readExecution() {
    if (!client || !admission) return;
    const before = scopeKey(client.scope), next = await client.execution(admission);
    if (stillHere(before)) setExecution(next);
  }
  async function controlRun(kind: "pause" | "cancel") {
    if (!client || !admission) return;
    const before = scopeKey(client.scope);
    await perform(`发送${kind === 'pause' ? '暂停' : '停止'}控制`, async () => {
      const accepted = await client.control(admission, kind);
      if (!stillHere(before)) return;
      if (!accepted) { setError('原任务已经结束，没有重复发送控制。'); return; }
      const next = await client.execution(admission);
      if (stillHere(before)) setExecution(next);
    });
  }
  async function recover(operation: AgentRunOperation) {
    if (!client) return;
    const before = scopeKey(client.scope), value = await client.recover(operation); if (!stillHere(before)) return;
    setConfirmed(false); if (value.reviewSource) setReviewSource(value.reviewSource);
    if (value.prepared) { setRecipeKey(value.prepared.request.teamRecipeSelection?.recipeRef.id??''); setRecipeSlotId(value.prepared.request.teamRecipeSelection?.slotId??''); setPrepared(value.prepared); setAdmission(null); setExecution(null); }
    if (value.admission) { setHandoffs(client.handoffOperations(value.admission)); setAdmission(value.admission); setPrepared(null); const next = await client.execution(value.admission); if (stillHere(before)) setExecution(next); }
  }
  useEffect(() => {
    if (!active || denied || !client || !admission || execution && terminal.includes(execution.run.state)) return;
    const timer = window.setTimeout(() => { if (!actionLock.current) void perform('读取原运行', readExecution); }, 3000);
    return () => window.clearTimeout(timer);
  }, [active, denied, client, admission, execution]);

  if (denied) return <section className="developer-agent-runner dar-denied" role="alert"><ShieldCheck size={22} /><h2>开发者权限已失效</h2><p>原要求与操作身份保留在原账号下。重新取得权限后，可查询原任务继续核对。</p></section>;
  const frozen = prepared?.frozen;
  const frozenRef = prepared?.preparationPolicy.definitionRef ?? selectedDefinitionRef;
  const sourceValue = frozen ?? (source ? { title: source.title, type: source.type, revision: source.revision, content: source.content ?? '', properties: source.properties ?? {}, assets: snapshot?.takes.filter(take => take.entityId === source.id).map(take => snapshot.assets.find(asset => asset.id === take.assetId)).filter(Boolean) } : null);
  return <section className="developer-agent-runner" aria-label="运行系统智能体">
    <header className="dar-heading"><div><h2 ref={heading} tabIndex={-1}>运行{persona?.title || '此岗位'}</h2><p>读取工程中的真实来源，生成此岗位的文字专业方案或审阅。</p></div><button type="button" onClick={() => onManagePersona(personaId)}><Settings2 size={15} />管理此岗位</button></header>
    {busy && <p className="dar-feedback" role="status"><LoaderCircle size={15} />{busy}</p>}{error && <p className="dar-feedback dar-error" role="alert">{error}</p>}
    <div className="dar-layout">
      <div className="dar-request">
        <section className="dar-section"><h3>本次团队与岗位</h3><label className="dar-field">采用哪份团队配方<select aria-label="本次团队配方" value={recipeKey} disabled={!!busy||!!prepared||pending} onChange={event=>{setPrepared(null);setConfirmed(false);setRecipeSlotId('');setRecipeKey(event.target.value);}}><option value="">独立岗位，沿当前生效定义</option>{catalog?.recipeTemplates.map(recipe=><option key={recipe.workType} value={recipe.workType}>{recipe.displayName}</option>)}</select></label>{recipeKey&&recipeSlots.length>1&&<label className="dar-field">本次只运行哪个成员<select aria-label="本次团队槽位" value={recipeSlotId} disabled={!!busy||!!prepared||pending} onChange={event=>{setRecipeSlotId(event.target.value);setMemory(null);setKnowledge(null);setConfirmed(false);}}><option value="">请选择本次成员</option>{recipeSlots.map(slot=><option key={slot.slotId} value={slot.slotId}>{slot.memberName} · {slot.slotId} · 定义 v{slot.definitionRef.revision}</option>)}</select></label>}{recipeKey&&<p className="dar-note">{recipeSelection&&recipeSlot?`固定配方 v${recipeSelection.recipeRef.revision} · ${recipeSlot.memberName} · 槽位 ${recipeSlot.slotId} · 岗位定义 v${recipeSlot.definitionRef.revision}`:recipeDocument?'请核对团队已启用，并明确选择本岗位的专业文字槽位。':'正在读取所选团队的固定生效版本。'}这里只准备所选岗位一次文字任务，其他成员不会自动运行。</p>}</section>
        <section className="dar-section"><h3>工程与读取来源</h3><label className="dar-field">用于哪个工程<select aria-label="智能体运行工程" value={projectId} disabled={!!busy || !!prepared || pending || listPhase !== 'ready'} onChange={event => setProjectId(event.target.value)}><option value="">{listPhase === 'loading' ? '正在读取项目…' : listPhase === 'unauthorized' ? '登录已失效' : listPhase === 'forbidden' ? '没有权限' : listPhase === 'error' ? '项目读不出来' : '选择已有工程'}</option>{projects.map(row => <option key={row.id} value={row.id}>{row.name}</option>)}</select></label>
          {listPhase === 'loading' && !catalog && <p className="dar-note" role="status">正在读取项目与岗位目录…</p>}{listPhase === 'unauthorized' && !projects.length && <p className="dar-note" role="alert">{projectListState({ phase: listPhase, count: 0, query: '' })?.title}</p>}{listPhase === 'forbidden' && !projects.length && <p className="dar-note" role="alert">{projectListState({ phase: listPhase, count: 0, query: '' })?.title}</p>}{listPhase === 'error' && !projects.length && <p className="dar-note" role="alert">{projectListState({ phase: listPhase, count: 0, query: '' })?.title}</p>}{listPhase === 'ready' && !projects.length && catalog && <p className="dar-note">{projectListState({ phase: 'ready', count: 0, query: '' })?.title}。先创建工程并加入实际内容，再运行此岗位。</p>}
          {loadingSource && <p className="dar-note" role="status">正在读取工程来源…</p>}
          {snapshot && <><label className="dar-field">读取哪个对象<select aria-label="智能体运行来源对象" value={targetId} disabled={!!busy || !!prepared || pending} onChange={event => setTargetId(event.target.value)}><option value="">选择本分支的真实对象</option>{snapshot.entities.map(row => <option key={row.id} value={row.id}>{row.title || '未命名对象'} · {row.type} · v{row.revision}</option>)}</select></label>{!snapshot.entities.length && <p className="dar-note">此工程还没有来源对象。<button type="button" onClick={() => onOpenProject(projectId)}>打开工程添加真实输入</button></p>}</>}
          {sourceValue && <details className="dar-source"><summary><FileText size={15} />{prepared ? '本次固定的来源快照' : '核对将读取的文字、属性与素材元信息'}</summary><pre>{format(sourceValue)}</pre><p>素材元信息不代表已经看过图像、听过声音或生成媒体。</p></details>}
        </section>
        <section className="dar-section"><h3>本次专业任务</h3><p className="dar-task-name">{task?.displayName || (catalog ? '当前服务尚未接入此岗位的专业文字任务' : '正在读取服务端任务目录…')}</p>{task && <p className="dar-note">{task.available ? '只生成文字分析、方案或审阅，结果需要人工核对。' : task.availabilityReason || '当前任务不可运行。'}</p>}
          {(!task || !task.available) && <div role="status"><p className="dar-note">当前目录只表示此服务实际提供的能力。重新核验只读目录，保留要求与原操作；不会准备新任务或重发原请求。已有操作仍可在下方原操作记录查询。</p><button type="button" className="dar-secondary" disabled={!!busy} onClick={() => { catalogLoaded.current = false; setCatalogRefresh(value => value + 1); }}>重新核验岗位能力与工程列表</button></div>}
          {activeReviewSource && <section className="dar-review-source" aria-label="本次独立审稿的原候选"><h4>独立审阅原写作候选</h4><p className="dar-note">固定原计划 {activeReviewSource.planId} · 候选 {activeReviewSource.artifactId}。保留原文资料，并另读这份候选；作者的旧确认不转为新岗位批准。</p><button type="button" disabled={!!busy || !!prepared || pending} onClick={() => setReviewSource(null)}>移除本次候选关联</button></section>}
          <label className="dar-field">本次要求<textarea aria-label="智能体运行要求" value={prepared?.request.goal ?? goal} maxLength={4000} rows={7} disabled={!client || !!busy || !!prepared || pending} onChange={event => editGoal(event.target.value)} placeholder="说明希望这个岗位解决什么问题。读取来源以所选工程对象为准。" /></label>
          {!persisted && <p className="dar-error" role="alert">要求仍在当前页面，但原操作身份无法可靠保存；本次不会发送。请先复制保留要求。</p>}
          {!prepared && <button type="button" className="dar-primary" disabled={!client || !ready || !goal.trim() || !persisted || !!busy || pending} onClick={() => void perform('准备并核对执行范围', prepare)}>准备并核对执行范围</button>}
        </section>
        {scope && contextTask && <section className="dar-context" aria-label="本次专业任务的知识与制作记忆"><h3>本次参考，作者确认后才选入</h3><p className="dar-note">岗位配置只开放入口。固定本次整组来源后，才进入准备；媒体制作另行确认，不使用这里的选择。</p><DramaProjectMemoryPanel teamRecipeSelection={recipeSelection} key={`memory:${scopeKey(scope)}`} scope={contextScope!} taskType={contextTask} goal={goal.trim()} basisKey={contextBasis} disabled={!!busy || !!prepared || pending} onSelection={setMemory} onAccessDenied={rejectAccess} onMemoryChanged={memoryChanged} readPolicy={readContextPolicy} /><DramaProjectKnowledgePanel teamRecipeSelection={recipeSelection} key={`knowledge:${scopeKey(scope)}`} scope={contextScope!} taskType={contextTask} goal={goal.trim()} basisKey={contextBasis} disabled={!!busy || !!prepared || pending} onSelection={setKnowledge} onAccessDenied={rejectAccess} readPolicy={readContextPolicy} /></section>}
      </div>
      <aside className="dar-review" aria-label="岗位版本与运行确认"><h3>本次使用的岗位</h3><dl className="dar-facts"><div><dt>岗位</dt><dd>{persona?.name || personaId}{persona?.title && ` · ${persona.title}`}</dd></div><div><dt>生效配置</dt><dd>{frozenRef ? `v${frozenRef.revision}${!configuration?.enabled && !prepared ? ' · 已停止新派发' : ''}` : configuration ? '尚未显式启用' : '正在读取'}</dd></div><div><dt>任务范围</dt><dd>专业文字任务</dd></div></dl>
        {frozenRef && <details className="dar-source"><summary>固定岗位与来源身份</summary><pre>{format({ definitionRef: frozenRef, projectId: scope?.projectId, branchId: scope?.branchId, targetObjectId: scope?.targetId, objectRevision: prepared?.frozen.objectRevision ?? source?.revision, inputDigest: prepared?.inputDigest })}</pre></details>}
        {!ready && <p className="dar-note">{configuration?.activeRef && !configuration.enabled ? '此岗位已停止新派发。' : '运行前须在配置页保存、校验、试装配并明确启用该岗。'}<button type="button" onClick={() => onManagePersona(personaId)}>去配置页核对</button></p>}
        <button type="button" className="dar-text-button" disabled={!!busy || !!prepared} onClick={() => setRefresh(value => value + 1)}><RefreshCw size={14} />读取当前生效配置</button>
        {prepared ? <div className="dar-confirm" role="region" aria-label="专业任务执行确认"><h3>核对后再运行</h3><section aria-label="专业任务固定知识与记忆"><p className="dar-note">以下仅为固定引用，准备不表示已发送给模型。</p>{(prepared.memorySelections ?? []).map(value => <p className="dar-note" key={value.pin.id}>制作记忆 {value.pin.id} · {value.entries.length} 条{value.inherited ? ' · 继承来源，不再次注入正文' : ' · 本次整组确认'}</p>)}{(prepared.knowledgeSelections ?? []).map(value => <p className="dar-note" key={value.pin.id}>知识参考 {value.pin.id} · {value.entries.length} 条{value.inherited ? ' · 继承来源，不再次注入正文' : ' · 本次明确确认'}</p>)}{prepared.memoryInvalidated || prepared.memoryPayloadDeleted || prepared.knowledgeInvalidated || prepared.knowledgePayloadDeleted ? <p className="dar-error">原知识或制作记忆已失效，不能继续运行；原身份仍保留。</p> : null}</section><dl className="dar-facts"><div><dt>固定来源</dt><dd>{prepared.frozen.title || prepared.frozen.objectId} · v{prepared.frozen.objectRevision}</dd></div><div><dt>最多文字调用</dt><dd>{prepared.request.budget.maxSteps} 次</dd></div><div><dt>每次输出上限</dt><dd>{prepared.request.budget.maxOutputTokens.toLocaleString()} token</dd></div><div><dt>任务时限</dt><dd>{prepared.request.budget.maxDurationSeconds} 秒</dd></div><div><dt>文字模型</dt><dd>{prepared.model || prepared.preparationPolicy.model || '沿已配置的原文字服务'}</dd></div>{prepared.priceVersion && <div><dt>价目版本</dt><dd>{prepared.priceVersion}</dd></div>}</dl>{!preparedCurrent && <p className="dar-error">当前来源或生效配置已变化或正在核对，请返回修改并重新准备。</p>}<p className="dar-cost-note">按实际文字服务用量结算。以上调用、token和时长上限不构成积分硬上限；准备不会调用模型。</p><label className="dar-check"><input type="checkbox" aria-label="确认岗位版本来源和文字调用费用范围" checked={confirmed} disabled={!preparedCurrent || !!busy || pending} onChange={event => setConfirmed(event.target.checked)} /><span>已核对岗位版本、来源、要求及文字调用费用范围</span></label><button type="button" className="dar-primary" disabled={!preparedCurrent || !confirmed || !!busy || pending} onClick={() => void perform('明确运行此岗位', execute)}><Play size={15} />确认并运行此岗位</button><button type="button" disabled={!!busy || pending} onClick={() => { setPrepared(null); setConfirmed(false); }}>返回修改要求</button></div> : <p className="dar-note">准备后会固定本次来源、岗位修订及实际调用上限。保存配置不会自动运行。</p>}
      </aside>
    </div>
    <DeveloperAgentMedia scope={scope} sourceRevision={source?.revision} snapshot={snapshot} active={active} onManagePersona={onManagePersona} onOpenProject={onOpenProject} onSourceRefresh={setSnapshot} />
    {admission && activeReviewSource && <section className="dar-handoff" aria-label="专业岗位候选交接"><h3>交接原写作候选</h3><p className="dar-note">审稿任务已明确受理。交接会核对并签收固定候选，仅作为本次审阅上下文；签收不表示已经读取，也不是采用作品。</p>{handoffs.some(row => row.state === 'accepted' && row.request.action === 'accept_for_context') ? <p className="dar-note">原候选已签收，实际读取另查本代记录。</p> : <button type="button" disabled={!!busy || pending} onClick={() => void perform('核对并签收原候选', async () => { if (!client) return; try { await client.completeReviewHandoff(admission, activeReviewSource); } finally { if (stillHere(scopeKey(client.scope))) setHandoffs(client.handoffOperations(admission)); } await readExecution(); })}>核对并签收原候选</button>}{handoffs.map(operation => <article key={operation.id}><p className="dar-note">{String(operation.request.action)} · {states[operation.state] || operation.state} · {operation.id}</p><button type="button" disabled={!!busy} onClick={() => void perform('只读核对原交接操作', async () => { if (!client) return; await client.recoverHandoff(admission, operation); if (stillHere(scopeKey(client.scope))) setHandoffs(client.handoffOperations(admission)); })}>查询原交接操作</button></article>)}</section>}
    {scope && admission && <section className="dar-context-usage" aria-label="本代实际知识与制作记忆记录"><DramaProjectMemoryUsage key={`memory-usage:${admission.runId}`} scope={contextScope!} planId={admission.planId} taskId={admission.taskId} generation={admission.generation} runId={admission.runId} /><DramaProjectKnowledgeUsage key={`knowledge-usage:${admission.runId}`} scope={contextScope!} planId={admission.planId} taskId={admission.taskId} generation={admission.generation} runId={admission.runId} /></section>}
    {admission && <section className="dar-execution" aria-label="原智能体运行结果"><header><div><h3>原任务与结果</h3><p>{execution ? states[execution.run.state] || execution.run.state : '原任务已受理，等待读取实际状态'}</p></div><div className="dar-run-controls">{execution && !terminal.includes(execution.run.state) && <><button type="button" disabled={!!busy} onClick={() => void controlRun('pause')}>暂停后续</button><button type="button" disabled={!!busy} onClick={() => void controlRun('cancel')}>停止后续</button></>}<button type="button" disabled={!!busy} onClick={() => void perform('读取原运行', readExecution)}><RefreshCw size={15} />读取原任务</button></div></header><dl className="dar-facts dar-run-facts"><div><dt>原运行</dt><dd>{admission.runId}</dd></div><div><dt>任务代次</dt><dd>第 {admission.generation} 代{execution && ` · ${states[execution.task.state] || execution.task.state}`}</dd></div></dl>{execution?.run.reason && <p className="dar-note">{execution.run.reason}</p>}{execution?.results.map(row => <article className="dar-result" key={row.artifactId}><h4>此岗位的专业文字结果</h4><p className="dar-note">尚未采用；文字建议不代表完成了媒体制作、发布或实际观察。</p><StructuredValue value={row.result.payload} />{row.result.unresolved.length > 0 && <section className="dar-unresolved"><h4>仍待核对</h4><ul>{row.result.unresolved.map((value, index) => <li key={index}>{value}</li>)}</ul></section>}{personaId === 'episode_writer' && execution.run.state === 'succeeded' && <button type="button" disabled={!!busy || pending} onClick={() => void perform('核对原候选并准备交审', async () => { if (!client) return; const value = await client.createReviewSource(execution, row.artifactId); if (!stillHere(scopeKey(client.scope))) return; setReviewSource(value); setPersonaId('script_reviewer'); })}>交给独立审稿</button>}<details className="dar-source"><summary>完整原结果与来源摘要</summary><pre>{format(row.result)}</pre></details></article>)}{execution && !execution.results.length && <p className="dar-note">原计划尚未返回通过合同核对的完整专业结果。仅显示实际状态，没有补写示例结果。</p>}{execution?.reports.filter(row => !row.contractPassed).map(row => <details className="dar-source" key={row.artifactId}><summary>原任务报告 · 合同未通过</summary><pre>{format(row.report)}</pre></details>)}<div className="dar-execution-actions"><button type="button" onClick={() => onOpenProject(projectId)}><ArrowUpRight size={15} />打开原工程</button><button type="button" onClick={() => onManagePersona(personaId)}>去配置中停止新派发</button></div><p className="dar-note">停止新派发不取消旧运行，不重派结果未知的请求，也不改变原费用与采用。</p></section>}
    {operations.length > 0 && <details className="dar-journal" open={pending}><summary>原操作记录（{operations.length}）{pending ? ' · 有结果待核对' : ''}</summary>{[...operations].reverse().map(row => <article key={row.id}><div><strong>{row.kind === 'prepare' ? '准备' : '明确运行'} · {states[row.state] || row.state}</strong><small>{row.id}</small></div><button type="button" disabled={!!busy || row.state === 'rejected'} onClick={() => void perform('只读核对原操作', () => recover(row))}>{row.kind === 'prepare' ? '读取原准备' : '读取原任务'}</button></article>)}<p>只查询原身份；结果未知或未找到时不会换ID再次派发。</p></details>}
  </section>;
}

function StructuredValue({ value }: { value: unknown }) {
  if (value === null || value === undefined) return <p className="dar-note">未提供</p>;
  if (typeof value !== 'object') return <p className="dar-result-text">{String(value)}</p>;
  if (Array.isArray(value)) return <ol className="dar-result-list">{value.map((item, index) => <li key={index}><StructuredValue value={item} /></li>)}</ol>;
  return <dl className="dar-result-fields">{Object.entries(value).map(([key, item]) => <div key={key}><dt>{key}</dt><dd><StructuredValue value={item} /></dd></div>)}</dl>;
}
