import { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowUpRight, FileText, LoaderCircle, Play, RefreshCw, Settings2, ShieldCheck } from 'lucide-react';
import { useSession } from './auth-gate';
import DeveloperAgentMedia from './developer-agent-media';
import { api, OrafoApiError } from '@/lib/orafo/http';
import { getSnapshot, listProjectRows } from '@/lib/orafo/projects';
import { parseTeamDocument, type TeamDocumentView } from '@/lib/orafo/creative-team-center';
import { agentRunError, DeveloperAgentRunClient, parseAgentRunCatalog, professionalTask, type AgentRunAdmission, type AgentRunCatalog, type AgentRunExecution, type AgentRunNavigation, type AgentRunOperation, type AgentRunPrepared, type AgentRunScope } from '@/lib/orafo/developer-agent-runner';
import type { ProjectRow, Snapshot } from '@/lib/orafo/types';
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
  const [catalog, setCatalog] = useState<AgentRunCatalog | null>(null), [projects, setProjects] = useState<ProjectRow[]>([]);
  const [projectId, setProjectId] = useState(''), [targetId, setTargetId] = useState('');
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null), [configuration, setConfiguration] = useState<TeamDocumentView | null>(null);
  const [goal, setGoal] = useState(''), [persisted, setPersisted] = useState(true);
  const [prepared, setPrepared] = useState<AgentRunPrepared | null>(null), [confirmed, setConfirmed] = useState(false);
  const [admission, setAdmission] = useState<AgentRunAdmission | null>(null), [execution, setExecution] = useState<AgentRunExecution | null>(null);
  const [operations, setOperations] = useState<AgentRunOperation[]>([]), [busy, setBusy] = useState(''), [error, setError] = useState('');
  const [denied, setDenied] = useState(false), [refresh, setRefresh] = useState(0), [loadingSource, setLoadingSource] = useState(false);
  const alive = useRef(true), deniedRef = useRef(false), actionLock = useRef(false), actionEpoch = useRef(0), projectEpoch = useRef(0), clientEpoch = useRef(0);
  const ramDrafts = useRef(new Map<string, string>()), heading = useRef<HTMLHeadingElement>(null);
  const source = snapshot?.entities.find(row => row.id === targetId);
  const scope: AgentRunScope | null = snapshot && source ? { userId: session.user.id, workspaceId: session.workspace.id, projectId: snapshot.project.id, branchId: snapshot.project.branchId, personaId, targetId } : null;
  const current = useRef<AgentRunScope | null>(scope); current.current = alive.current && !deniedRef.current && session.developer === true ? scope : null;
  const identity = `${session.workspace.id}:${session.user.id}`;
  const identityNow = useRef(identity); identityNow.current = session.developer === true ? identity : '';
  function rejectAccess() { deniedRef.current = true; current.current = null; setDenied(true); setPrepared(null); setExecution(null); setSnapshot(null); setConfiguration(null); setConfirmed(false); void refreshDeveloperAccess().catch(() => undefined); }
  const authorize = useRef(async () => true);
  authorize.current = async () => { const before = identityNow.current; const allowed = await refreshDeveloperAccess(); if (!allowed || identityNow.current !== before || !alive.current) { if (alive.current) rejectAccess(); return false; } return true; };
  const client = useMemo(() => {
    const epoch = ++clientEpoch.current;
    return scope ? new DeveloperAgentRunClient(scope, { current: () => alive.current && !deniedRef.current && clientEpoch.current === epoch ? current.current : null, authorize: () => authorize.current(), onDenied: rejectAccess }) : null;
  }, [scopeKey(scope)]);
  const persona = catalog?.personas.find(row => row.personaId === personaId), task = catalog ? professionalTask(catalog, personaId) : undefined;
  const pending = operations.some(row => ['pending', 'unknown'].includes(row.state));
  const ready = !!configuration?.enabled && !!configuration.activeRef && !!task?.available;
  const preparedCurrent = !!prepared && ready && configuration?.activeRef?.revision === prepared.preparationPolicy.definitionRef.revision && configuration?.activeRef?.digest === prepared.preparationPolicy.definitionRef.digest && source?.revision === prepared.frozen.objectRevision;

  useEffect(() => { alive.current = true; return () => { alive.current = false; current.current = null; projectEpoch.current++; }; }, []);
  useEffect(() => {
    if (personaId !== selectionRequest.personaId) { setPersonaId(selectionRequest.personaId); setPrepared(null); setAdmission(null); setExecution(null); setConfirmed(false); }
    if (active) requestAnimationFrame(() => heading.current?.focus({ preventScroll: true }));
  }, [selectionRequest.id]);
  useEffect(() => {
    let live = true;
    void (async () => {
      if (!await authorize.current()) return;
      const [raw, rows] = await Promise.all([api.request('GET', '/developer/creative-team/catalog'), listProjectRows('active')]);
      if (live && alive.current && !deniedRef.current) { setCatalog(parseAgentRunCatalog(raw)); setProjects(rows); }
    })().catch(caught => { if (live && alive.current) { if (caught instanceof OrafoApiError && [401, 403].includes(caught.status)) rejectAccess(); else setError(agentRunError(caught)); } });
    return () => { live = false; };
  }, []);
  useEffect(() => {
    if (!active) return;
    let live = true; setConfiguration(null);
    void api.request('GET', `/developer/creative-team/documents?${new URLSearchParams({ kind: 'definition', key: personaId, limit: '20' })}`).then(raw => {
      if (live && alive.current && !deniedRef.current) setConfiguration(parseTeamDocument(raw, { userId: session.user.id, workspaceId: session.workspace.id }, 'definition', personaId));
    }).catch(caught => { if (live && alive.current) { if (caught instanceof OrafoApiError && [401, 403].includes(caught.status)) rejectAccess(); else setError(agentRunError(caught)); } });
    return () => { live = false; };
  }, [personaId, refresh, active]);
  useEffect(() => {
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
    actionEpoch.current++; actionLock.current = false; setBusy('');
    setPrepared(null); setAdmission(null); setExecution(null); setConfirmed(false); setOperations([]); setError(''); setPersisted(true);
    if (!client) { setGoal(''); return; }
    try { const key = scopeKey(client.scope); setGoal(ramDrafts.current.get(key) ?? client.draft()?.goal ?? ''); setOperations(client.operations()); }
    catch (caught) { setPersisted(false); setError(agentRunError(caught)); }
  }, [client]);
  useEffect(() => { setConfirmed(false); }, [configuration?.activeRef?.revision, configuration?.activeRef?.digest, configuration?.enabled]);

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
    if (!client || !configuration?.activeRef || !ready) return;
    if (!await authorize.current()) return;
    const before = scopeKey(client.scope), oldRevision = source?.revision;
    const fresh = await getSnapshot(client.scope.projectId); if (!stillHere(before)) return;
    const target = fresh.entities.find(row => row.id === client.scope.targetId);
    if (fresh.project.branchId !== client.scope.branchId || !target || target.revision !== oldRevision) { setSnapshot(fresh); throw new Error('来源已变化，请核对当前来源后重新准备。'); }
    const next = await client.prepare(fresh, goal, configuration.activeRef);
    if (stillHere(before)) { setPrepared(next); setAdmission(null); setExecution(null); setConfirmed(false); }
  }
  async function execute() {
    if (!client || !prepared || !confirmed) return;
    const before = scopeKey(client.scope), original = prepared;
    const next = await client.admit(original); if (!stillHere(before)) return;
    setAdmission(next); setPrepared(null); setConfirmed(false);
    const result = await client.execution(next); if (stillHere(before)) setExecution(result);
  }
  async function readExecution() {
    if (!client || !admission) return;
    const before = scopeKey(client.scope), next = await client.execution(admission);
    if (stillHere(before)) setExecution(next);
  }
  async function recover(operation: AgentRunOperation) {
    if (!client) return;
    const before = scopeKey(client.scope), value = await client.recover(operation); if (!stillHere(before)) return;
    setConfirmed(false);
    if (value.prepared) { setPrepared(value.prepared); setAdmission(null); setExecution(null); }
    if (value.admission) { setAdmission(value.admission); setPrepared(null); const next = await client.execution(value.admission); if (stillHere(before)) setExecution(next); }
  }
  useEffect(() => {
    if (!active || denied || !client || !admission || execution && terminal.includes(execution.run.state)) return;
    const timer = window.setTimeout(() => { if (!actionLock.current) void perform('读取原运行', readExecution); }, 3000);
    return () => window.clearTimeout(timer);
  }, [active, denied, client, admission, execution]);

  if (denied) return <section className="developer-agent-runner dar-denied" role="alert"><ShieldCheck size={22} /><h2>开发者权限已失效</h2><p>原要求与操作身份保留在原账号下。重新取得权限后，可查询原任务继续核对。</p></section>;
  const frozen = prepared?.frozen;
  const frozenRef = prepared?.preparationPolicy.definitionRef ?? configuration?.activeRef;
  const sourceValue = frozen ?? (source ? { title: source.title, type: source.type, revision: source.revision, content: source.content ?? '', properties: source.properties ?? {}, assets: snapshot?.takes.filter(take => take.entityId === source.id).map(take => snapshot.assets.find(asset => asset.id === take.assetId)).filter(Boolean) } : null);
  return <section className="developer-agent-runner" aria-label="运行系统智能体">
    <header className="dar-heading"><div><h2 ref={heading} tabIndex={-1}>运行{persona?.title || '此岗位'}</h2><p>读取工程中的真实来源，生成此岗位的文字专业方案或审阅。</p></div><button type="button" onClick={() => onManagePersona(personaId)}><Settings2 size={15} />管理此岗位</button></header>
    {busy && <p className="dar-feedback" role="status"><LoaderCircle size={15} />{busy}</p>}{error && <p className="dar-feedback dar-error" role="alert">{error}</p>}
    <div className="dar-layout">
      <div className="dar-request">
        <section className="dar-section"><h3>工程与读取来源</h3><label className="dar-field">用于哪个工程<select aria-label="智能体运行工程" value={projectId} disabled={!!busy || !!prepared || pending} onChange={event => setProjectId(event.target.value)}><option value="">选择已有工程</option>{projects.map(row => <option key={row.id} value={row.id}>{row.name}</option>)}</select></label>
          {!projects.length && catalog && <p className="dar-note">当前没有可用工程。先创建工程并加入实际内容，再运行此岗位。</p>}
          {loadingSource && <p className="dar-note" role="status">正在读取工程来源…</p>}
          {snapshot && <><label className="dar-field">读取哪个对象<select aria-label="智能体运行来源对象" value={targetId} disabled={!!busy || !!prepared || pending} onChange={event => setTargetId(event.target.value)}><option value="">选择本分支的真实对象</option>{snapshot.entities.map(row => <option key={row.id} value={row.id}>{row.title || '未命名对象'} · {row.type} · v{row.revision}</option>)}</select></label>{!snapshot.entities.length && <p className="dar-note">此工程还没有来源对象。<button type="button" onClick={() => onOpenProject(projectId)}>打开工程添加真实输入</button></p>}</>}
          {sourceValue && <details className="dar-source"><summary><FileText size={15} />{prepared ? '本次固定的来源快照' : '核对将读取的文字、属性与素材元信息'}</summary><pre>{format(sourceValue)}</pre><p>素材元信息不代表已经看过图像、听过声音或生成媒体。</p></details>}
        </section>
        <section className="dar-section"><h3>本次专业任务</h3><p className="dar-task-name">{task?.displayName || (catalog ? '当前服务尚未接入此岗位的专业文字任务' : '正在读取服务端任务目录…')}</p>{task && <p className="dar-note">{task.available ? '只生成文字分析、方案或审阅，结果需要人工核对。' : task.availabilityReason || '当前任务不可运行。'}</p>}
          <label className="dar-field">本次要求<textarea aria-label="智能体运行要求" value={prepared?.request.goal ?? goal} maxLength={4000} rows={7} disabled={!client || !!busy || !!prepared || pending} onChange={event => editGoal(event.target.value)} placeholder="说明希望这个岗位解决什么问题。读取来源以所选工程对象为准。" /></label>
          {!persisted && <p className="dar-error" role="alert">要求仍在当前页面，但原操作身份无法可靠保存；本次不会发送。请先复制保留要求。</p>}
          {!prepared && <button type="button" className="dar-primary" disabled={!client || !ready || !goal.trim() || !persisted || !!busy || pending} onClick={() => void perform('准备并核对执行范围', prepare)}>准备并核对执行范围</button>}
        </section>
      </div>
      <aside className="dar-review" aria-label="岗位版本与运行确认"><h3>本次使用的岗位</h3><dl className="dar-facts"><div><dt>岗位</dt><dd>{persona?.name || personaId}{persona?.title && ` · ${persona.title}`}</dd></div><div><dt>生效配置</dt><dd>{frozenRef ? `v${frozenRef.revision}${!configuration?.enabled && !prepared ? ' · 已停止新派发' : ''}` : configuration ? '尚未显式启用' : '正在读取'}</dd></div><div><dt>任务范围</dt><dd>专业文字任务</dd></div></dl>
        {frozenRef && <details className="dar-source"><summary>固定岗位与来源身份</summary><pre>{format({ definitionRef: frozenRef, projectId: scope?.projectId, branchId: scope?.branchId, targetObjectId: scope?.targetId, objectRevision: prepared?.frozen.objectRevision ?? source?.revision, inputDigest: prepared?.inputDigest })}</pre></details>}
        {!ready && <p className="dar-note">{configuration?.activeRef && !configuration.enabled ? '此岗位已停止新派发。' : '运行前须在配置页保存、校验、试装配并明确启用该岗。'}<button type="button" onClick={() => onManagePersona(personaId)}>去配置页核对</button></p>}
        <button type="button" className="dar-text-button" disabled={!!busy || !!prepared} onClick={() => setRefresh(value => value + 1)}><RefreshCw size={14} />读取当前生效配置</button>
        {prepared ? <div className="dar-confirm" role="region" aria-label="专业任务执行确认"><h3>核对后再运行</h3><dl className="dar-facts"><div><dt>固定来源</dt><dd>{prepared.frozen.title || prepared.frozen.objectId} · v{prepared.frozen.objectRevision}</dd></div><div><dt>最多文字调用</dt><dd>{prepared.request.budget.maxSteps} 次</dd></div><div><dt>每次输出上限</dt><dd>{prepared.request.budget.maxOutputTokens.toLocaleString()} token</dd></div><div><dt>任务时限</dt><dd>{prepared.request.budget.maxDurationSeconds} 秒</dd></div><div><dt>文字模型</dt><dd>{prepared.model || prepared.preparationPolicy.model || '沿已配置的原文字服务'}</dd></div>{prepared.priceVersion && <div><dt>价目版本</dt><dd>{prepared.priceVersion}</dd></div>}</dl>{!preparedCurrent && <p className="dar-error">当前来源或生效配置已变化或正在核对，请返回修改并重新准备。</p>}<p className="dar-cost-note">按实际文字服务用量结算。以上调用、token和时长上限不构成积分硬上限；准备不会调用模型。</p><label className="dar-check"><input type="checkbox" aria-label="确认岗位版本来源和文字调用费用范围" checked={confirmed} disabled={!preparedCurrent || !!busy || pending} onChange={event => setConfirmed(event.target.checked)} /><span>已核对岗位版本、来源、要求及文字调用费用范围</span></label><button type="button" className="dar-primary" disabled={!preparedCurrent || !confirmed || !!busy || pending} onClick={() => void perform('明确运行此岗位', execute)}><Play size={15} />确认并运行此岗位</button><button type="button" disabled={!!busy || pending} onClick={() => { setPrepared(null); setConfirmed(false); }}>返回修改要求</button></div> : <p className="dar-note">准备后会固定本次来源、岗位修订及实际调用上限。保存配置不会自动运行。</p>}
      </aside>
    </div>
    <DeveloperAgentMedia scope={scope} sourceRevision={source?.revision} snapshot={snapshot} active={active} onManagePersona={onManagePersona} onOpenProject={onOpenProject} onSourceRefresh={setSnapshot} />
    {admission && <section className="dar-execution" aria-label="原智能体运行结果"><header><div><h3>原任务与结果</h3><p>{execution ? states[execution.run.state] || execution.run.state : '原任务已受理，等待读取实际状态'}</p></div><button type="button" disabled={!!busy} onClick={() => void perform('读取原运行', readExecution)}><RefreshCw size={15} />读取原任务</button></header><dl className="dar-facts dar-run-facts"><div><dt>原运行</dt><dd>{admission.runId}</dd></div><div><dt>任务代次</dt><dd>第 {admission.generation} 代{execution && ` · ${states[execution.task.state] || execution.task.state}`}</dd></div></dl>{execution?.run.reason && <p className="dar-note">{execution.run.reason}</p>}{execution?.results.map(row => <article className="dar-result" key={row.artifactId}><h4>此岗位的专业文字结果</h4><p className="dar-note">尚未采用；文字建议不代表完成了媒体制作、发布或实际观察。</p><StructuredValue value={row.result.payload} />{row.result.unresolved.length > 0 && <section className="dar-unresolved"><h4>仍待核对</h4><ul>{row.result.unresolved.map((value, index) => <li key={index}>{value}</li>)}</ul></section>}<details className="dar-source"><summary>完整原结果与来源摘要</summary><pre>{format(row.result)}</pre></details></article>)}{execution && !execution.results.length && <p className="dar-note">原计划尚未返回通过合同核对的完整专业结果。仅显示实际状态，没有补写示例结果。</p>}{execution?.reports.filter(row => !row.contractPassed).map(row => <details className="dar-source" key={row.artifactId}><summary>原任务报告 · 合同未通过</summary><pre>{format(row.report)}</pre></details>)}<div className="dar-execution-actions"><button type="button" onClick={() => onOpenProject(projectId)}><ArrowUpRight size={15} />打开原工程</button><button type="button" onClick={() => onManagePersona(personaId)}>去配置中停止新派发</button></div><p className="dar-note">停止新派发不取消旧运行，不重派结果未知的请求，也不改变原费用与采用。</p></section>}
    {operations.length > 0 && <details className="dar-journal" open={pending}><summary>原操作记录（{operations.length}）{pending ? ' · 有结果待核对' : ''}</summary>{[...operations].reverse().map(row => <article key={row.id}><div><strong>{row.kind === 'prepare' ? '准备' : '明确运行'} · {states[row.state] || row.state}</strong><small>{row.id}</small></div><button type="button" disabled={!!busy || row.state === 'rejected'} onClick={() => void perform('只读核对原操作', () => recover(row))}>{row.kind === 'prepare' ? '读取原准备' : '读取原任务'}</button></article>)}<p>只查询原身份；结果未知或未找到时不会换ID再次派发。</p></details>}
  </section>;
}

function StructuredValue({ value }: { value: unknown }) {
  if (value === null || value === undefined) return <p className="dar-note">未提供</p>;
  if (typeof value !== 'object') return <p className="dar-result-text">{String(value)}</p>;
  if (Array.isArray(value)) return <ol className="dar-result-list">{value.map((item, index) => <li key={index}><StructuredValue value={item} /></li>)}</ol>;
  return <dl className="dar-result-fields">{Object.entries(value).map(([key, item]) => <div key={key}><dt>{key}</dt><dd><StructuredValue value={item} /></dd></div>)}</dl>;
}
