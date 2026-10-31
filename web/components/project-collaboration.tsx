import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ArrowLeft, ArrowUpRight, Check, ChevronRight, ClipboardCheck, Clock3, LoaderCircle, Network, Plus, RefreshCw, ShieldCheck, Users } from 'lucide-react';
import { useSession } from './auth-gate';
import { CollaborationExecution } from './assistant/collaboration-execution';
import { LocalProductionWorkbench, type LocalProductionSelection } from './local-production-workbench';
import { executionState } from './assistant/execution-workbench';
import { EditorDraftStatus } from './editor-draft-status';
import { FunctionHelp } from './function-help';
import { api, OrafoApiError } from '@/lib/orafo/http';
import { shownError } from '@/lib/orafo/shown-error';
import { cacheScopeNamespace, useCacheScope, type CacheScope } from '@/lib/orafo/cache';
import { getSessionScope } from '@/lib/orafo/session-scope';
import { useExecutionFormDraft } from '@/lib/orafo/use-execution-form-draft';
import type { Snapshot } from '@/lib/orafo/types';
import { ROLE_LABEL } from '@/lib/orafo/account-access';
import { readScriptContent } from '@/lib/orafo/script-content';
import { createTeamCreativeNavigation, teamCreativeIdentityMatches, teamCreativeNavigationProblem, teamCreativeTargetProblem, type TeamCreativeNavigation, type TeamCreativeReturn } from '@/lib/orafo/project-team-creative';
import { ProjectTaskEvidence } from './project-task-evidence';
import { emptyTeamFormDraft, parseTeamFormDraft, readProjectTeam, readProjectTeamExecutions, teamNeedsMe, teamReferenceOptions, teamRefKey, teamSelectionStale, TeamCommandJournal, TEAM_COMMAND_NOTICE, TEAM_STATE, type TeamCommand, type TeamExecutionPlan, type TeamItem, type TeamPending, type TeamRef, type TeamReferenceOption, type TeamSnapshot } from '@/lib/orafo/project-collaboration';
import { refreshSuccessNotice } from '@/lib/orafo/refresh-fail-success';
import './project-collaboration.css';

export type ProjectCollaborationProps = { projectId: string; branchId: string; projectName: string; scriptTargetId?: string; returnRequest?: TeamCreativeReturn; onOpenCreative?: (navigation?: TeamCreativeNavigation) => void; onFocus?: (id: string) => void; beforePrepare?: () => Promise<void> };
type TeamTab = 'mine' | 'all' | 'agents';
const date = (value: string) => value && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' }) : '未安排';
const problem = (error: unknown) => error instanceof OrafoApiError ? error.status === 403 ? '当前身份不能做这一步，输入已保留。请核对成员权限。' : error.status === 409 ? '事项或成果版本已变化，输入已保留。请重新读取并核对差异。' : error.status === 400 ? '事项资料没有通过检查，输入已保留。请核对成员、目标和成果版本。' : error.status === 401 ? '请恢复原账号登录，再读取原操作。' : '原操作尚需核对，请保留输入并读取原编号。' : shownError(error, '事项暂时没有读出来，请保留输入后重读。');
const kindName: Record<TeamRef['kind'], string> = { entity: '内容', scriptDocument: '剧本', take: '候选素材', asset: '素材', clip: '时间线片段' };

/** Identity changes remount the view; drafts and original operations remain in their own namespace. */
export function ProjectCollaboration(props: ProjectCollaborationProps) {
  const verified = useCacheScope(), { session } = useSession();
  if (!verified) return <div className="project-collaboration"><p role="status">正在核对当前账号与数据服务，原输入仍保留。</p></div>;
  return <CollaborationScope key={`${cacheScopeNamespace(verified)}:${getSessionScope().generation}:${props.projectId}:${props.branchId}`} {...props} verified={verified} userId={session.user.id} role={session.role} />;
}

function ReferencePicker({ label, options, selected, onChange, disabled, exclude = [] }: { label: string; options: TeamReferenceOption[]; selected: string[]; onChange: (keys: string[]) => void; disabled?: boolean; exclude?: string[] }) {
  const stale = selected.filter(key => !options.some(option => option.key === key));
  return <fieldset className="pc-ref-picker" disabled={disabled}><legend>{label}<span>{selected.length ? `已选 ${selected.length}` : '未选择'}</span></legend>{!!stale.length && <p className="pc-error">{stale.length} 项原选择已变化，请明确移除后重选当前版本。<button type="button" onClick={() => onChange(selected.filter(key => !stale.includes(key)))}>移除已变化选择</button></p>}<div>{options.filter(option => !exclude.includes(option.key)).map(option => <label key={option.key}><input type="checkbox" checked={selected.includes(option.key)} onChange={event => onChange(event.target.checked ? [...selected, option.key] : selected.filter(key => key !== option.key))} /><span>{option.label}<small>{kindName[option.ref.kind]}，v{option.ref.revision}</small></span></label>)}{!options.length && <p>还没有可选的正式内容。先在工程中保存内容，再读取。</p>}</div></fieldset>;
}

/** Read the saved object at the submitted version; never substitute a newer manuscript. */
function SubmissionPreview({ refs, snapshot, current }: { refs: TeamRef[]; snapshot: Snapshot; current: boolean }) {
  if (!current) return <p className="pc-muted">提交来源已变化，须重新提交后核对正文或媒体。</p>;
  return <div className="pc-previews" aria-label="固定成果内容">{refs.map(ref => {
    const entity = ref.kind === 'entity' ? snapshot.entities.find(row => row.id === ref.id && row.revision === ref.revision) : undefined;
    if (entity) { const content = readScriptContent(entity.content).text; return <details key={teamRefKey(ref)}><summary>查看{entity.title || '正式内容'} v{ref.revision}</summary>{content ? <pre>{content}</pre> : <p className="pc-muted">这项内容没有可读正文，请在原工程查看其结构或素材。</p>}</details>; }
    const script = ref.kind === 'scriptDocument' ? snapshot.scripts?.find(row => row.id === ref.id && (row as { revision?: number }).revision === ref.revision) as ({ document?: unknown } | undefined) : undefined;
    if (script?.document && typeof script.document === 'object') { const doc = script.document as { blocks?: { text?: unknown }[] }; if (Array.isArray(doc.blocks) && doc.blocks.every(block => typeof block.text === 'string')) return <details key={teamRefKey(ref)}><summary>查看正式剧本 v{ref.revision}</summary><pre>{doc.blocks.map(block => block.text).join('\n\n')}</pre><details><summary>原文档结构</summary><pre>{JSON.stringify(script.document, null, 2)}</pre></details></details>; }
    const clip = ref.kind === 'clip' ? snapshot.clips?.find(row => row.id === ref.id && row.revision === ref.revision) : undefined;
    const take = ref.kind === 'take' ? snapshot.takes.find(row => row.id === ref.id && row.revision === ref.revision) : clip ? snapshot.takes.find(row => row.id === clip.takeId) : undefined;
    const asset = snapshot.assets.find(row => row.id === (take?.assetId || (ref.kind === 'asset' ? ref.id : '')));
    if (asset?.sha256 && (ref.kind !== 'asset' || !ref.sha256 || ref.sha256 === asset.sha256)) { const url = `/api/v1/assets/${encodeURIComponent(asset.id)}/file`; return <details key={teamRefKey(ref)}><summary>查看{asset.name || '正式素材'} v{ref.revision}</summary>{clip && <p className="pc-muted">片段源入点 {clip.sourceInTick ?? 0}ms，时长 {clip.durationTick ?? 0}ms；下方播放源文件，完整剪辑效果仍须回原时间线核对。</p>}{asset.mimeType?.startsWith('image/') ? <img src={url} alt={asset.name || '本次提交的正式素材'} /> : asset.mimeType?.startsWith('video/') ? <video src={url} controls preload="metadata" /> : asset.mimeType?.startsWith('audio/') ? <audio src={url} controls preload="metadata" /> : <a href={url} target="_blank" rel="noreferrer">打开正式文件</a>}</details>; }
    return <p key={teamRefKey(ref)} className="pc-muted">这项固定版本尚无可读预览，请到原工程核对；当前预览不构成该项实看证明。</p>;
  })}</div>;
}

function CollaborationScope({ verified, userId, role, ...props }: ProjectCollaborationProps & { verified: CacheScope; userId: string; role: string }) {
  const scope = useMemo(() => ({ projectId: props.projectId, branchId: props.branchId }), [props.projectId, props.branchId]);
  const namespace = cacheScopeNamespace(verified), verifiedRef = useRef<CacheScope | null>(verified); verifiedRef.current = verified;
  const journal = useMemo(() => new TeamCommandJournal({ getScope: () => verifiedRef.current, project: scope }), [namespace, scope]);
  const draft = useExecutionFormDraft(namespace, scope, ['project-team'], 'assignment', parseTeamFormDraft, emptyTeamFormDraft);
  const form = draft.value;
  const [team, setTeam] = useState<TeamSnapshot>(), [snapshot, setSnapshot] = useState<Snapshot>(), [tab, setTab] = useState<TeamTab>('mine'), [busy, setBusy] = useState(false), [loaded, setLoaded] = useState(false), [error, setError] = useState(''), [notice, setNotice] = useState(''), [pending, setPending] = useState<TeamPending | null>(null), [plans, setPlans] = useState<TeamExecutionPlan[]>([]), [executionError, setExecutionError] = useState(''), [selectedExecution, setSelectedExecution] = useState('');
  const [localSelection, setLocalSelection] = useState<LocalProductionSelection>();
  const alive = useRef(true), busyRef = useRef(false), readEpoch = useRef(0), executionEpoch = useRef(0), pendingEpoch = useRef(0), epoch = getSessionScope().generation;
  const current = useCallback(() => alive.current && getSessionScope().generation === epoch && getSessionScope().phase === 'active', [epoch]);
  useEffect(() => { alive.current = true; verifiedRef.current = verified; return () => { alive.current = false; verifiedRef.current = null; readEpoch.current++; pendingEpoch.current++; }; }, []);
  const syncPending = useCallback(async () => { if (!current()) return; const reading = ++pendingEpoch.current; try { const entry = await journal.read(); if (current() && reading === pendingEpoch.current) setPending(entry); } catch (cause) { if (current() && reading === pendingEpoch.current) setError(problem(cause)); } }, [journal, current]);
  useEffect(() => { void syncPending(); const changed = () => { void syncPending(); }; window.addEventListener('storage', changed); window.addEventListener(TEAM_COMMAND_NOTICE, changed); return () => { window.removeEventListener('storage', changed); window.removeEventListener(TEAM_COMMAND_NOTICE, changed); }; }, [syncPending]);
  const refresh = useCallback(async () => {
    const reading = ++readEpoch.current;
    try {
      const [next, original] = await Promise.all([readProjectTeam(scope), api.request<Snapshot>('GET', `/projects/${scope.projectId}?${new URLSearchParams({ branchId: scope.branchId })}`)]);
      if (!current() || reading !== readEpoch.current) return;
      if (original.project.id !== scope.projectId || original.project.branchId !== scope.branchId) throw new Error('当前工程分支已变化，请返回工程重新打开协作。');
      setTeam(next); setSnapshot(original); setLoaded(true);
    } catch (cause) { if (current() && reading === readEpoch.current) { setTeam(undefined); setSnapshot(undefined); setLoaded(false); throw cause; } }
  }, [scope, current]);
  const refreshExecutions = useCallback(async (): Promise<boolean> => {
    const reading = ++executionEpoch.current;
    try {
      const result = await readProjectTeamExecutions(scope);
      if (!current() || reading !== executionEpoch.current) return false;
      setPlans(result.plans.filter(plan => plan.actorId === userId));
      setExecutionError(result.coverage.truncated ? '这里只列最近一部分原计划，未显示的历史不代表不存在。' : '');
      return true;
    } catch (cause) {
      if (current() && reading === executionEpoch.current) {
        // Keep prior plans — honest prior state; do not wipe to empty beside the error.
        setExecutionError(problem(cause));
      }
      return false;
    }
  }, [scope, current, userId]);
  useEffect(() => { let cancelled = false; queueMicrotask(() => { if (cancelled) return; void refresh().catch(cause => { if (current()) setError(problem(cause)); }); void refreshExecutions(); }); return () => { cancelled = true; }; }, [refresh, refreshExecutions, current]);
  useEffect(() => { const check = () => { if (document.visibilityState !== 'visible' || busyRef.current) return; void refresh().catch(cause => { if (current()) setError(problem(cause)); }); void refreshExecutions(); }; window.addEventListener('focus', check); document.addEventListener('visibilitychange', check); return () => { window.removeEventListener('focus', check); document.removeEventListener('visibilitychange', check); }; }, [refresh, refreshExecutions, current]);
  const perform = async (action: () => Promise<void>) => {
    if (busyRef.current || !current()) return; busyRef.current = true; setBusy(true); setError(''); setNotice('');
    try { await action(); } catch (cause) { if (current()) setError(problem(cause)); }
    finally { busyRef.current = false; if (current()) { setBusy(false); void syncPending(); } }
  };
  const command = async (body: Omit<TeamCommand, 'commandId' | 'branchId'>, success: string) => {
    const receipt = await journal.execute({ commandId: crypto.randomUUID(), branchId: scope.branchId, ...body });
    if (!current()) return;
    draft.set('selectedId', receipt.item.id); draft.set('selectedRevision', receipt.item.revision); draft.set('selectedRoundId', receipt.item.submission?.roundId || ''); setNotice(success); await refresh();
  };
  const options = snapshot ? teamReferenceOptions(snapshot) : [], optionMap = new Map(options.map(option => [option.key, option]));
  const selected = team?.items.find(item => item.id === form.selectedId), people = team?.members ?? [], editors = people.filter(member => member.role === 'owner' || member.role === 'editor');
  const selectionStale = !!selected && teamSelectionStale(selected, form.selectedRevision, form.selectedRoundId);
  const currentRole = people.find(member => member.id === userId)?.role ?? role;
  const canEdit = currentRole === 'owner' || currentRole === 'editor', disabled = busy || !!pending || !loaded, itemDisabled = disabled || selectionStale;
  const mine = team?.items.filter(item => teamNeedsMe(item, userId)) ?? [], visible = tab === 'mine' ? mine : team?.items ?? [];
  const memberName = (id: string) => people.find(member => member.id === id)?.name || (id === userId ? '我' : '原成员');
  const refLabel = (ref: TeamRef) => optionMap.get(teamRefKey(ref))?.label || kindName[ref.kind];
  const resolveRefs = (keys: string[]) => keys.map(key => { const option = optionMap.get(key); if (!option) throw new Error('选择的正式内容已变化，请重新读取并核对。'); return option.ref; });
  const pickItem = (item: TeamItem) => { draft.set('selectedId', item.id); draft.set('selectedRevision', item.revision); draft.set('selectedRoundId', item.submission?.roundId || ''); draft.set('creating', false); draft.set('reassignFor', ''); setSelectedExecution(''); };
  const itemCommand = (action: TeamCommand['action'], fields: Partial<TeamCommand> | (() => Partial<TeamCommand>) = {}, success = '事项已更新。') => selected && perform(async () => { if (selectionStale) throw new Error('事项或审核版本已变化，旧输入仍保留；请先核对当前这一版。'); await command({ action, itemId: selected.id, expectedRevision: form.selectedRevision, ...(typeof fields === 'function' ? fields() : fields) }, success); });
  const taskChoices = plans.flatMap(plan => plan.tasks.map(task => ({ key: `${plan.planId}:${task.taskId}:${task.generation}`, label: `${task.name || task.role}，${executionState(task.state)}`, planId: plan.planId, ...task })));
  const consumedReturn = useRef('');
  useEffect(() => {
    const request = props.returnRequest;
    if (!request || consumedReturn.current === request.id || !team || !current()) return;
    consumedReturn.current = request.id;
    if (request.navigation.actorId !== userId || !teamCreativeIdentityMatches(request.navigation, verifiedRef.current, scope)) { setError('返回事项的账号或工程已变化，原草稿保留，请回原范围核对。'); return; }
    const item = team.items.find(row => row.id === request.navigation.itemId);
    if (!item) { setError(team.coverage.truncated ? '原事项未出现在当前读取范围，请核对历史覆盖。' : '当前未能读取原事项，请核对权限。'); return; }
    draft.set('selectedId', item.id); draft.set('selectedRevision', request.navigation.itemRevision);
    draft.set('selectedRoundId', item.submission?.roundId || ''); draft.set('creating', false); setTab('mine');
    if (request.execution) setSelectedExecution(`${request.execution.planId}:${request.execution.taskId}:${request.execution.generation}`);
    setNotice(request.execution ? '已返回原事项并选中本次原任务。核对当前安排后，明确点击“关联”；没有新增执行或提交成果。' : '已返回原事项，输入与固定安排保留。');
  }, [props.returnRequest, team, scope, current, userId, draft.set]);
  const creativeTargetProblem = selected && snapshot && props.scriptTargetId ? teamCreativeTargetProblem(selected, snapshot, props.scriptTargetId) : '当前项目没有可核对的剧本入口。';
  const openItemCreative = () => selected && props.onOpenCreative && perform(async () => {
    if (selectionStale || !snapshot || !props.scriptTargetId) throw new Error('先核对当前事项和剧本版本，原输入保留。');
    const navigation = createTeamCreativeNavigation(verified, scope, selected);
    const [fresh, basis] = await Promise.all([readProjectTeam(scope), api.request<Snapshot>('GET', `/projects/${scope.projectId}?${new URLSearchParams({ branchId: scope.branchId })}`)]);
    if (!current()) return;
    const problem = teamCreativeNavigationProblem(navigation, verifiedRef.current, scope, fresh, basis, props.scriptTargetId);
    if (problem) throw new Error(problem);
    props.onOpenCreative!(navigation);
  });

  return <section className="project-collaboration" aria-label="项目协作" ref={draft.root}>
    <div className="pc-context"><span><Users size={14} />{people.length > 1 ? `${people.length} 位成员` : '我的项目'}<i />{props.projectName}</span><FunctionHelp topic="project-collaboration" compact /><button type="button" aria-label="重新读取协作" disabled={busy} onClick={() => void perform(async () => { await refresh(); const executionsOk = await refreshExecutions(); const next = refreshSuccessNotice([{ ok: true }, { ok: executionsOk }], '已读取当前事项和原执行状态。'); if (next) setNotice(next); })}><RefreshCw size={14} />读取</button></div>
    <p className="pc-boundary">工作室成员共同查看正式工程。自己的草稿、对话和私人制作记忆保持原范围。</p>
    <div className="pc-toolbar"><div className="pc-tabs" role="tablist" aria-label="协作视图">{([['mine', '待我处理', mine.length], ['all', '全部分工', team?.items.length ?? 0], ['agents', '智能体协助', undefined]] as const).map(([key, label, count]) => <button type="button" key={key} role="tab" aria-selected={tab === key} onClick={() => setTab(key)}>{label}{count !== undefined && <span>{count}</span>}</button>)}</div>{canEdit && <button className="pc-primary" type="button" disabled={disabled} onClick={() => { draft.set('creating', !form.creating); setTab('all'); }}><Plus size={14} />安排工作</button>}</div>
    {error && <p className="pc-error" role="alert">{error}</p>}{notice && <p className="pc-notice" role="status">{notice}</p>}
    {pending && <div className="pc-recovery" role="status"><div><strong>上一次操作待核对</strong><p>原输入保留，只读取原回执。</p><code>{pending.commandId}</code></div><button type="button" disabled={busy} onClick={() => void perform(async () => { const receipt = await journal.recover(); if (!current()) return; draft.set('selectedId', receipt.item.id); draft.set('selectedRevision', receipt.item.revision); draft.set('selectedRoundId', receipt.item.submission?.roundId || ''); await refresh(); setNotice(receipt.localPendingRetained ? '已读取原操作回执；本机记录仍待核对，恢复后请再次读取，勿重复提交。' : '已读取原操作回执，没有重新提交。'); })}>读取原回执</button></div>}
    {!loaded && !error && <div className="pc-empty"><LoaderCircle className="pc-spin" size={20} /><p>正在读取项目事项</p></div>}
    {form.creating && canEdit && tab !== 'agents' && <form className="pc-create" aria-label="安排工作" onSubmit={event => { event.preventDefault(); void perform(async () => { await command({ action: 'create', expectedRevision: 0, title: form.title.trim(), goal: form.goal.trim(), assigneeId: form.assigneeId || userId, reviewerIds: form.reviewerIds.length ? form.reviewerIds : [userId], targets: resolveRefs(form.targetKeys), protected: resolveRefs(form.protectedKeys), dueDate: form.dueDate, dependsOn: form.dependsOn, completion: form.completion }, '工作已分派，接收后由负责人决定怎样制作。'); if (current()) draft.set('creating', false); }); }}>
      <div className="pc-section-heading"><h3>安排一件工作</h3><button type="button" onClick={() => draft.set('creating', false)}>收起</button></div>
      <label>要交什么<input aria-label="事项标题" required maxLength={200} value={form.title} onChange={event => draft.set('title', event.target.value)} placeholder="例如，只修改第三镜的递物动作" /></label>
      <label>目标与完成标准<textarea data-draft-field="team-goal" aria-label="事项目标" required maxLength={2000} value={form.goal} onChange={event => draft.set('goal', event.target.value)} placeholder="写清要改什么、保留什么，以及交给谁检查" /></label>
      <div className="pc-form-grid"><label>负责人<select aria-label="事项负责人" value={form.assigneeId || userId} onChange={event => draft.set('assigneeId', event.target.value)}>{editors.map(member => <option key={member.id} value={member.id}>{member.name}{member.id === userId ? '（我）' : ''}</option>)}</select></label><label>截止日期<input aria-label="事项截止日期" type="date" value={form.dueDate} onChange={event => draft.set('dueDate', event.target.value)} /></label></div>
      <fieldset className="pc-people"><legend>审核人</legend>{people.filter(member => member.role !== 'viewer').map(member => <label key={member.id}><input type="checkbox" checked={(form.reviewerIds.length ? form.reviewerIds : [userId]).includes(member.id)} onChange={event => { const old = form.reviewerIds.length ? form.reviewerIds : [userId]; draft.set('reviewerIds', event.target.checked ? [...new Set([...old, member.id])] : old.filter(id => id !== member.id)); }} />{member.name}{member.id === userId ? '（我）' : ''}</label>)}</fieldset>
      <ReferencePicker label="本次目标" options={options} selected={form.targetKeys} disabled={disabled} exclude={form.protectedKeys} onChange={keys => draft.set('targetKeys', keys)} />
      <details className="pc-advanced"><summary>保护范围、依赖与验收</summary><ReferencePicker label="保持不变" options={options} selected={form.protectedKeys} exclude={form.targetKeys} disabled={disabled} onChange={keys => draft.set('protectedKeys', keys)} /><fieldset className="pc-people"><legend>前置工作</legend>{team?.items.filter(item => !item.cancelled).map(item => <label key={item.id}><input type="checkbox" checked={form.dependsOn.includes(item.id)} onChange={event => draft.set('dependsOn', event.target.checked ? [...form.dependsOn, item.id] : form.dependsOn.filter(id => id !== item.id))} />{item.title}</label>)}{!team?.items.length && <p>当前没有前置事项</p>}</fieldset><label>怎样算完成<select aria-label="事项完成方式" value={form.completion} onChange={event => draft.set('completion', event.target.value as 'reviewed' | 'used')}><option value="reviewed">指定审核人通过固定成果</option><option value="used">审核通过，并在目标内容中实际使用</option></select></label><p className="pc-muted">实际使用取原素材绑定或时间线记录。不会因为智能体执行成功就完成事项。</p></details>
      <EditorDraftStatus snapshot={draft.snapshot} onRestore={draft.restore} /><button type="submit" className="pc-primary" disabled={disabled || !form.title.trim() || !form.goal.trim() || !form.targetKeys.length}>分派工作</button>
    </form>}
    {tab !== 'agents' && loaded && <div className={`pc-workspace${selected ? ' pc-has-selection' : ''}${!visible.length ? ' pc-empty-workspace' : ''}`}>
      <div className="pc-list" aria-label={tab === 'mine' ? '待我处理的事项' : '全部事项'}>{visible.length ? visible.map(item => <button type="button" className={`pc-item${selected?.id === item.id ? ' is-selected' : ''}`} key={item.id} onClick={() => pickItem(item)}><div><span className={`pc-state pc-state-${item.state}`}>{TEAM_STATE[item.state] || '待核对'}</span><span className="pc-assignee">{memberName(item.assigneeId)}</span></div><strong>{item.title}</strong><p>{item.blockedReason || item.goal}</p><footer><span><Clock3 size={12} />{date(item.dueDate)}</span><span>v{item.revision}</span><ChevronRight size={14} /></footer></button>) : <div className="pc-empty"><ClipboardCheck size={24} /><h3>{tab === 'mine' ? '暂时没有需要我处理的工作' : '从一件具体工作开始'}</h3><p>{tab === 'mine' ? '可以查看全部分工，或让智能体协助当前创作。' : '指定负责人、要交的成果和审核人。一个人也可以按此继续。'}</p>{tab === 'mine' && <button type="button" onClick={() => setTab('all')}>查看全部分工</button>}</div>}</div>
      {selected ? <article key={selected.id} className="pc-detail" aria-label="事项详情"><button type="button" className="pc-detail-back" onClick={() => draft.set('selectedId', '')}><ArrowLeft size={14} />返回事项</button><div className="pc-section-heading"><h3>{selected.title}</h3><span className={`pc-state pc-state-${selected.state}`}>{TEAM_STATE[selected.state] || '待核对'}</span></div><p className="pc-goal">{selected.goal}</p><dl className="pc-facts"><div><dt>负责人</dt><dd>{memberName(selected.assigneeId)}</dd></div><div><dt>审核</dt><dd>{selected.reviewerIds.map(memberName).join('、') || '尚未指定'}</dd></div><div><dt>期限</dt><dd>{date(selected.dueDate)}</dd></div><div><dt>完成条件</dt><dd>{selected.completion === 'used' ? '审核并实际使用' : '审核固定成果'}</dd></div></dl>
        {selected.blockedReason && <p className="pc-error" role="status">{selected.blockedReason}</p>}
        <ProjectTaskEvidence item={selected} />
        {selected.assigneeId === userId && canEdit && selected.acceptance === 'accepted' && !selected.cancelled && selected.state !== 'completed' && <section className="pc-creative-entry" aria-label="沿事项请求智能体协助"><div><h4>请智能体协助这一步</h4><p>{creativeTargetProblem || '携带当前事项、剧本和保护版本进入原文字准备页。原要求草稿保留，打开不会执行。'}</p></div><button type="button" className="pc-primary" disabled={itemDisabled || !!creativeTargetProblem || !props.onOpenCreative} onClick={() => void openItemCreative()}>打开本事项的文字准备<ArrowUpRight size={14} /></button></section>}
        {selectionStale && <div className="pc-stale" role="status"><p>事项或审核版本已变化，原输入仍保留。请先查看当前成果和安排，再决定是否继续。</p><button type="button" disabled={disabled} onClick={() => { draft.set('selectedRevision', selected.revision); draft.set('selectedRoundId', selected.submission?.roundId || ''); draft.set('reassignFor', ''); setNotice('已明确选择当前这一版，请重新核对旧意见与成果选择。'); }}>我已核对当前这一版</button></div>}
        <div className="pc-actions">{selected.assigneeId === userId && ['pending', 'declined'].includes(selected.acceptance) && !selected.cancelled && <button type="button" className="pc-primary" disabled={itemDisabled} onClick={() => void itemCommand('accept', {}, '已接收工作，没有启动模型。')}><Check size={14} />接收工作</button>}{selected.assigneeId === userId && !selected.cancelled && !selected.submission && selected.state !== 'completed' && <button type="button" disabled={itemDisabled || !form.note.trim()} onClick={() => void itemCommand('decline', { note: form.note }, '已退回工作，原成果和执行仍保留。')}>退回并说明</button>}<button type="button" onClick={() => setTab('agents')}>智能体协助<ArrowUpRight size={14} /></button></div>
        <div className="pc-targets"><h4>本次目标</h4>{selected.targets.map(ref => <button type="button" key={teamRefKey(ref)} disabled={!props.onFocus || ref.kind !== 'entity'} onClick={() => props.onFocus?.(ref.id)}>{refLabel(ref)}<small>v{ref.revision}</small></button>)}</div>
        {!!selected.protected.length && <div className="pc-protected"><ShieldCheck size={14} /><div><strong>保持不变</strong><p>{selected.protected.map(ref => `${refLabel(ref)} v${ref.revision}`).join('、')}</p></div></div>}
        {!!selected.dependsOn.length && <p className="pc-muted">前置工作：{selected.dependsOn.map(id => team?.items.find(item => item.id === id)?.title || '原事项').join('、')}</p>}
        {selected.submission && <section className="pc-submission"><h4>本次提交<span>{selected.submission.current ? '固定版本' : '来源已变化'}</span></h4><p>{selected.submission.note || '已提交正式工程成果'}</p>{selected.submission.refs.map(ref => <p className="pc-ref-line" key={teamRefKey(ref)}>{refLabel(ref)}<small>{kindName[ref.kind]} v{ref.revision}</small></p>)}{snapshot && <SubmissionPreview refs={selected.submission.refs} snapshot={snapshot} current={selected.submission.current} />}<p className="pc-muted">{selected.submission.used ? `已查到实际使用${selected.submission.usageIds.length ? `，${selected.submission.usageIds.length} 处` : ''}` : '尚未查到当前目标的实际使用'}</p><div className="pc-reviewers">{selected.reviewerIds.map(id => { const decision = selected.submission!.decisions.find(row => row.reviewerId === id)?.decision; return <span key={id}>{memberName(id)}<small>{decision === 'approved' ? '已通过' : decision === 'changes_requested' ? '要求修改' : '待审核'}</small></span>; })}</div>{selected.reviewerIds.includes(userId) && !selected.cancelled && <div className="pc-actions"><button type="button" className="pc-primary" disabled={itemDisabled || !selected.submission.current} onClick={() => void itemCommand('decide', { decision: 'approved', note: form.note }, '已登记这一版成果的审核决定。')}>通过这一版</button><button type="button" disabled={itemDisabled || !selected.submission.current} onClick={() => void itemCommand('decide', { decision: 'changes_requested', note: form.note }, '已记录修改要求，原提交版本保留。')}>要求修改</button></div>}</section>}
        {selected.assigneeId === userId && canEdit && !selected.cancelled && <details className="pc-submit"><summary>{selected.submission ? '提交修改后的成果' : '提交固定成果'}</summary><p className="pc-muted">选择工程中已经保存的内容或素材。私人智能体候选须沿原采用入口保存为合法成果后再提交。</p><ReferencePicker label="正式成果" options={options} selected={form.submissionKeys} onChange={keys => draft.set('submissionKeys', keys)} disabled={itemDisabled} /><button type="button" className="pc-primary" disabled={itemDisabled || !form.submissionKeys.length || selected.acceptance !== 'accepted'} onClick={() => void itemCommand('submit', () => ({ submission: { refs: resolveRefs(form.submissionKeys), note: form.note } }), '这一版成果已提交，指定审核人可查看。')}>提交这一版</button>{selected.acceptance !== 'accepted' && <p className="pc-muted">先接收这件工作，再提交成果。</p>}</details>}
        <label className="pc-note">说明与审核意见<textarea data-draft-field="team-note" aria-label="事项说明与审核意见" maxLength={500} value={form.note} onChange={event => draft.set('note', event.target.value)} placeholder="退回原因、交付说明或本轮需要修改的地方" /></label>
        <section className="pc-executions"><div className="pc-section-heading"><h4>原执行状态</h4><button type="button" disabled={busy} onClick={() => void refreshExecutions()}>读取原计划</button></div>{selected.executions.length ? selected.executions.map(execution => <div className="pc-execution" key={`${execution.planId}:${execution.taskId}:${execution.generation}`}><Network size={14} /><span>{execution.name || execution.role || '原任务'}<small>第{execution.generation}代{execution.available ? `，${executionState(execution.state)}` : '，原执行详情不可用'}</small></span>{execution.actorId === userId && execution.profile === "production-v1" && execution.available && execution.runId && <button type="button" disabled={busy} onClick={() => setLocalSelection({ id: crypto.randomUUID(), task: { planId: execution.planId, taskId: execution.taskId, generation: execution.generation, runId: execution.runId! } })}>查看本地结果</button>}</div>) : <p className="pc-muted">可绑定自己的原制作任务；绑定只记录关联，不启动或重派。</p>}{canEdit && selected.assigneeId === userId && selected.acceptance === 'accepted' && !selected.cancelled && <div className="pc-bind"><label>选择我的原任务<select aria-label="绑定原执行任务" value={selectedExecution} disabled={itemDisabled} onChange={event => setSelectedExecution(event.target.value)}><option value="">选择已经存在的任务</option>{taskChoices.map(task => <option key={task.key} value={task.key}>{task.label}，第{task.generation}代</option>)}</select></label><button type="button" disabled={itemDisabled || !selectedExecution} onClick={() => { const task = taskChoices.find(row => row.key === selectedExecution); if (task) void itemCommand('bindExecution', { execution: { planId: task.planId, taskId: task.taskId, generation: task.generation } }, '原任务已关联，没有新增执行。'); }}>关联</button></div>}{executionError && <p className="pc-muted">{executionError}</p>}</section>
        {canEdit && !selected.cancelled && <details className="pc-advanced" onToggle={event => { if (!event.currentTarget.open || form.reassignFor === selected.id) return; draft.set('reassignFor', selected.id); draft.set('reassignId', selected.assigneeId); draft.set('reassignTargetKeys', selected.targets.map(teamRefKey)); draft.set('reassignProtectedKeys', selected.protected.map(teamRefKey)); draft.set('reassignReviewerIds', selected.reviewerIds); }}><summary>调整责任安排</summary><p className="pc-muted">重新核对当前版本和保护范围，并在上方补充原因。旧提交仍保历史，接收人须重新确认。</p><label>重新安排给<select aria-label="改派负责人" value={form.reassignId} onChange={event => draft.set('reassignId', event.target.value)}><option value="">选择编辑成员</option>{editors.map(member => <option key={member.id} value={member.id}>{member.name}</option>)}</select></label><ReferencePicker label="重新确认目标" options={options} selected={form.reassignTargetKeys} exclude={form.reassignProtectedKeys} onChange={keys => draft.set('reassignTargetKeys', keys)} disabled={itemDisabled} /><ReferencePicker label="重新确认保护范围" options={options} selected={form.reassignProtectedKeys} exclude={form.reassignTargetKeys} onChange={keys => draft.set('reassignProtectedKeys', keys)} disabled={itemDisabled} /><fieldset className="pc-people"><legend>重新确认审核人</legend>{people.filter(member => member.role !== 'viewer').map(member => <label key={member.id}><input type="checkbox" checked={form.reassignReviewerIds.includes(member.id)} onChange={event => draft.set('reassignReviewerIds', event.target.checked ? [...form.reassignReviewerIds, member.id] : form.reassignReviewerIds.filter(id => id !== member.id))} />{member.name}</label>)}</fieldset><div className="pc-actions"><button type="button" disabled={itemDisabled || !form.reassignId || !form.note.trim() || !form.reassignTargetKeys.length || !form.reassignReviewerIds.length} onClick={() => void perform(async () => { await command({ action: 'reassign', itemId: selected.id, expectedRevision: form.selectedRevision, assigneeId: form.reassignId, reviewerIds: form.reassignReviewerIds, targets: resolveRefs(form.reassignTargetKeys), protected: resolveRefs(form.reassignProtectedKeys), note: form.note }, '责任与新范围已重新安排，原任务和费用身份保持原记录。'); })}>确认新的安排</button><button type="button" disabled={itemDisabled || !form.note.trim()} onClick={() => void itemCommand('cancel', { note: form.note }, '事项已取消，原执行的停止状态仍须按原任务核对。')}>取消事项</button></div><p className="pc-muted">改派不接管原运行。取消事项也不会自动取消已发送请求或退款。</p></details>}
      </article> : visible.length > 0 && <div className="pc-detail-placeholder"><ClipboardCheck size={24} /><p>选择事项查看目标、成果与下一步。</p></div>}
    </div>}
    {tab === 'agents' && <div className="pc-agents"><section className="pc-creative-entry"><div><h3>一起完成当前创作</h3><p>编剧、审校与导演沿原文字返工流程准备和执行。由人核对候选并采用，实际岗位能力与费用按当前配置。</p></div><button type="button" className="pc-primary" disabled={!props.onOpenCreative} onClick={() => props.onOpenCreative?.()}>打开文字返工<ArrowUpRight size={14} /></button></section><div className="pc-agent-scope"><Network size={15} /><p>下方多岗协作处理公开网页和 Python 素材研究。先固定输入、读取报价，再明确确认执行；不会自动制作整部作品。</p></div>{snapshot && <div className="execution-workbench"><CollaborationExecution namespace={namespace} scope={scope} draftScope={['project-team-research']} assets={snapshot.assets} beforePrepare={props.beforePrepare} /></div>}<section className="pc-own-plans"><div className="pc-section-heading"><h4>我的原制作计划</h4><button type="button" disabled={busy} onClick={() => void refreshExecutions()}>读取原状态</button></div>{plans.length ? plans.map(plan => <article key={plan.planId}><strong>{plan.profile || '制作计划'}<small>{executionState(plan.state)}</small></strong>{plan.tasks.map(task => <p key={task.taskId}>{task.name || task.role}<span>第{task.generation}代，{executionState(task.state)}</span>{plan.profile === "production-v1" && <button type="button" disabled={busy} onClick={() => setLocalSelection({ id: crypto.randomUUID(), task: { planId: plan.planId, taskId: task.taskId, generation: task.generation, runId: task.runId } })}>查看本地结果</button>}</p>)}</article>) : !executionError && <p className="pc-muted">还没有读到可关联的原计划。打开既有创作入口后，再回来读取；查看这里不会创建任务。</p>}{executionError && <p className="pc-muted">{executionError}</p>}</section></div>}
    <LocalProductionWorkbench verified={verified} project={scope} snapshot={snapshot} canWrite={canEdit} visible={tab === 'agents'} selection={localSelection} onClose={() => setLocalSelection(undefined)} beforeStart={props.beforePrepare} onChanged={refreshExecutions} />
    {team?.coverage.truncated && <p className="pc-muted">当前显示最近 {team.coverage.returned} 件工作，历史范围尚未完整读取。</p>}
    {draft.positionError && <p role="alert" className="pc-error">{draft.positionError}</p>}
  </section>;
}
