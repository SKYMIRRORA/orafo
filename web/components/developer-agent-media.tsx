import { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowUpRight, Download, FileImage, LoaderCircle, RefreshCw, Settings2, Volume2, Video } from 'lucide-react';
import { useSession } from './auth-gate';
import { OrafoApiError } from '@/lib/orafo/http';
import { getSnapshot } from '@/lib/orafo/projects';
import { readFirstFrameVideoReadiness, type FirstFrameVideoReview } from '@/lib/orafo/first-frame-video';
import { agentMediaError, agentMediaScopeKey, DeveloperAgentMediaClient, mediaFileURL, mediaParameterDefault, mediaParameterOptions, mediaUnresolved, type AgentMediaCapability, type AgentMediaDraft, type AgentMediaExecution, type AgentMediaInput, type AgentMediaModality, type AgentMediaOperation, type AgentMediaPolicy, type AgentMediaPrepared, type AgentMediaScope } from '@/lib/orafo/developer-agent-media';
import type { Snapshot } from '@/lib/orafo/types';
import { AiPreviewFrame } from '@/components/ai-preview-mark';
import './developer-agent-media.css';

type Props = { scope: AgentMediaScope | null; sourceRevision?: number; snapshot: Snapshot | null; active?: boolean; onManagePersona: (personaId: string) => void; onOpenProject: (projectId: string) => void; onSourceRefresh: (snapshot: Snapshot) => void };
const labels = { image: '图像制作', speech: '配音制作', video: '视频制作' };
const products = { image: '1 张图像', speech: '1 段配音', video: '1 段视频' };
const icons = { image: FileImage, speech: Volume2, video: Video };
const states: Record<string, string> = { queued: '排队中', running: '制作中', succeeded: '原运行已完成', failed: '未完成', cancelled: '已取消', interrupted: '结果待核对', waiting_input: '等待核对原结果', waiting_external: '结果待核对', preparing: '准备提交中', prepare_unknown: '原准备结果待核对', prepared: '已准备，未制作', admitting: '制作提交中', admit_unknown: '原接单结果待核对', accepted: '已受理', rejected: '已拒绝' };
const terminal = ['succeeded', 'failed', 'cancelled', 'interrupted'];
const controlTerminal = ['succeeded', 'failed', 'cancelled'];
const emptyDraft: AgentMediaDraft = { goal: '', size: '', voice: '', language: 'Chinese', sampleRate: '', format: '', videoMode: 'text', durationSeconds: '', resolution: '', ratio: '', referenceAssetIds: [] };
const choices = (capability: AgentMediaCapability, key: string) => { const options = mediaParameterOptions(capability, key); const fallback = mediaParameterDefault(capability, key); return options.length ? options : fallback ? [fallback] : []; };
const defaults = (capability: AgentMediaCapability): AgentMediaDraft => ({ ...emptyDraft, size: mediaParameterDefault(capability, 'size'), voice: mediaParameterDefault(capability, 'voice'), language: mediaParameterDefault(capability, 'language') === 'English' ? 'English' : 'Chinese', sampleRate: mediaParameterDefault(capability, 'sampleRate'), format: mediaParameterDefault(capability, 'format'), videoMode: capability.videoModes?.includes('text') ? 'text' : 'first_frame', durationSeconds: mediaParameterDefault(capability, 'durationSeconds'), resolution: mediaParameterDefault(capability, 'resolution'), ratio: mediaParameterDefault(capability, 'ratio') });

export default function DeveloperAgentMedia(props: Props) {
  const { session } = useSession();
  if (session.developer !== true) return null;
  return <MediaWorkspace key={`${session.workspace.id}:${session.user.id}`} {...props} />;
}

function MediaWorkspace({ scope, sourceRevision, snapshot, active = true, onManagePersona, onOpenProject, onSourceRefresh }: Props) {
  const { session, refreshDeveloperAccess } = useSession();
  const [policy, setPolicy] = useState<AgentMediaPolicy | null>(null), [modality, setModality] = useState<AgentMediaModality>('image');
  const [draft, setDraft] = useState<AgentMediaDraft>(emptyDraft), [persisted, setPersisted] = useState(true);
  const [prepared, setPrepared] = useState<AgentMediaPrepared | null>(null), [confirmed, setConfirmed] = useState(false);
  const [execution, setExecution] = useState<AgentMediaExecution | null>(null), [selectedRun, setSelectedRun] = useState('');
  const [operations, setOperations] = useState<AgentMediaOperation[]>([]), [frame, setFrame] = useState<FirstFrameVideoReview | null>(null);
  const [busy, setBusy] = useState(''), [error, setError] = useState(''), [denied, setDenied] = useState(false), [refresh, setRefresh] = useState(0);
  const [broken, setBroken] = useState<string[]>([]);
  const recovered = useRef<{ key: string; modality: AgentMediaModality; value: { prepared?: AgentMediaPrepared; execution?: AgentMediaExecution } } | null>(null);
  const alive = useRef(true), deniedRef = useRef(false), clientEpoch = useRef(0), actionEpoch = useRef(0), locked = useRef(false), ram = useRef(new Map<string, AgentMediaDraft>());
  const identity = `${session.workspace.id}:${session.user.id}`, identityNow = useRef(identity); identityNow.current = session.developer === true ? identity : '';
  const key = scope ? agentMediaScopeKey(scope) : '', current = useRef(scope); current.current = alive.current && !deniedRef.current && session.developer === true ? scope : null;
  const authorize = useRef(async () => true);
  function rejectAccess() { deniedRef.current = true; current.current = null; setDenied(true); setPolicy(null); setPrepared(null); setExecution(null); setFrame(null); setConfirmed(false); void refreshDeveloperAccess().catch(() => undefined); }
  authorize.current = async () => { const before = identityNow.current; const allowed = await refreshDeveloperAccess(); if (!allowed || before !== identityNow.current || !alive.current) { if (alive.current) rejectAccess(); return false; } return true; };
  const client = useMemo(() => { const epoch = ++clientEpoch.current; return scope ? new DeveloperAgentMediaClient(scope, { current: () => alive.current && !deniedRef.current && epoch === clientEpoch.current ? current.current : null, authorize: () => authorize.current(), onDenied: rejectAccess }) : null; }, [key]);
  const capability = policy?.capabilities.find(row => row.modality === modality);
  const original = operations.find(row => row.runId === (prepared?.runId ?? selectedRun));
  const pending = operations.some(mediaUnresolved);
  const canRetrieve = !!execution?.retrievalAvailable && (!original?.retrieval || ['applied', 'rejected'].includes(original.retrieval.state) && execution.run.planRevision > original.retrieval.expectedPlanRevision);
  const editable = !busy && !prepared && !pending;
  const enabled = !!policy?.enabled && !!policy.definitionRef && !!policy.limits && !!capability?.configured && !!capability.enabled;
  const preparedCurrent = !!prepared && enabled && prepared.definitionRef.revision === policy?.definitionRef?.revision && prepared.definitionRef.digest === policy?.definitionRef?.digest && prepared.model === capability?.model && original?.sourceRevision === sourceRevision;
  const visible = !!scope && policy?.personaId === scope.personaId && policy.capabilities.length > 0;
  const frameMode = modality === 'video' && draft.videoMode === 'first_frame';
  const controls = frameMode && frame ? { ...capability!, parameters: frame.capability.parameters ?? {} } : capability;
  const source = snapshot?.entities.find(row => row.id === scope?.targetId);
  const maxReferences = Math.max(0, Math.min(3, capability?.parameters.referenceImages?.maximum ?? capability?.parameters.references?.maximum ?? 0));
  const references = snapshot?.assets.filter(row => ['image/png', 'image/jpeg'].includes(row.mimeType ?? '')) ?? [];
  const goalLimit = modality === 'speech' ? policy?.limits?.maxSpeechCharacters || 600 : Math.min(12000, capability?.parameters.prompt?.maxLength ?? 2000);

  useEffect(() => { alive.current = true; current.current = deniedRef.current ? null : scope; return () => { alive.current = false; current.current = null; }; }, []);
  useEffect(() => { actionEpoch.current++; locked.current = false; recovered.current = null; setBusy(''); setPolicy(null); setPrepared(null); setExecution(null); setSelectedRun(''); setFrame(null); setConfirmed(false); setOperations([]); setError(''); setBroken([]); }, [client]);
  useEffect(() => {
    if (!client || !active) return;
    let live = true;
    void (async () => { if (!await authorize.current()) return; const next = await client.policy(); if (live && alive.current && !deniedRef.current) { setPolicy(next); setOperations(client.operations()); setModality(previous => next.capabilities.some(row => row.modality === previous) ? previous : next.capabilities[0]?.modality ?? 'image'); } })().catch(caught => { if (live && alive.current) { if (caught instanceof OrafoApiError && [401, 403].includes(caught.status)) rejectAccess(); else setError(agentMediaError(caught)); } });
    return () => { live = false; };
  }, [client, active, refresh]);
  useEffect(() => {
    if (!client || !capability) return;
    try { setDraft(ram.current.get(`${key}:${modality}`) ?? client.draft(modality) ?? defaults(capability)); setOperations(client.operations()); setPersisted(true); }
    catch (caught) { setError(agentMediaError(caught)); setPersisted(false); }
    setPrepared(null); setExecution(null); setSelectedRun(''); setFrame(null); setConfirmed(false); setBroken([]);
    if (recovered.current?.key === key && recovered.current.modality === modality) { applyRecovered(recovered.current.value); recovered.current = null; }
  }, [client, modality, capability?.operationId]);
  useEffect(() => { setConfirmed(false); setFrame(null); }, [sourceRevision]);
  useEffect(() => { setConfirmed(false); }, [policy?.definitionRef?.revision, policy?.definitionRef?.digest, capability?.enabled, capability?.model]);

  function edit(patch: Partial<AgentMediaDraft>) {
    const next = { ...draft, ...patch }; setDraft(next); setError(''); setConfirmed(false);
    if (!client) return; ram.current.set(`${key}:${modality}`, next);
    try { client.saveDraft(modality, next); setPersisted(true); } catch (caught) { setPersisted(false); setError(agentMediaError(caught)); }
    if (patch.videoMode) setFrame(null);
  }
  function stillHere(before: string, epoch: number) { return alive.current && !deniedRef.current && current.current && agentMediaScopeKey(current.current) === before && clientEpoch.current === epoch; }
  async function perform(label: string, work: (before: string, epoch: number) => Promise<void>) {
    if (!client || locked.current) return;
    const before = key, epoch = clientEpoch.current, action = ++actionEpoch.current; locked.current = true; setBusy(label); setError('');
    try { await work(before, epoch); }
    catch (caught) { if (stillHere(before, epoch)) { if (caught instanceof OrafoApiError && [401, 403].includes(caught.status)) rejectAccess(); else setError(agentMediaError(caught)); } }
    finally { if (actionEpoch.current === action) { locked.current = false; if (stillHere(before, epoch)) { try { setOperations(client.operations()); } catch (caught) { setError(agentMediaError(caught)); } setBusy(''); } } }
  }
  async function readFrame(before: string, epoch: number) {
    if (!scope) return;
    const result = await readFirstFrameVideoReadiness({ projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId });
    if (!stillHere(before, epoch)) return;
    if (!result.ready) { setFrame(null); throw new Error(result.message); }
    setFrame(result.review);
  }
  async function prepare(before: string, epoch: number) {
    if (!client || !scope || !policy || !capability || !sourceRevision) return;
    if (!await authorize.current()) return;
    const fresh = await getSnapshot(scope.projectId); if (!stillHere(before, epoch)) return;
    const entity = fresh.entities.find(row => row.id === scope.targetId);
    if (fresh.project.branchId !== scope.branchId || !entity || entity.revision !== sourceRevision) { onSourceRefresh(fresh); throw new Error('来源已变化，请核对上方当前来源后重新准备媒体。'); }
    const input: AgentMediaInput = { expectedRevision: sourceRevision, modality, goal: draft.goal.trim() };
    if (modality === 'image') {
      if (!choices(capability, 'size').includes(draft.size)) throw new Error('请核对当前模型公布的实际尺寸。');
      if (draft.referenceAssetIds.length > maxReferences || draft.referenceAssetIds.some(id => !references.some(row => row.id === id))) throw new Error('当前模型或来源不接受这些参考图，请明确调整后再准备。');
      input.size = draft.size; if (draft.referenceAssetIds.length) input.referenceAssetIds = [...draft.referenceAssetIds];
    } else if (modality === 'speech') {
      if (!draft.voice || !choices(capability, 'voice').includes(draft.voice)) throw new Error('当前模型尚无可核对的声线，请读取配置。');
      if (['sampleRate', 'format'].some(key => { const value = draft[key as 'sampleRate' | 'format']; return value && !choices(capability, key).includes(value); }) || capability.parameters.language && !choices(capability, 'language').includes(draft.language)) throw new Error('声音参数已变化，请明确选择当前声线、语种与声音格式。');
      if (Array.from(draft.goal.trim()).length > (policy.limits?.maxSpeechCharacters ?? 0)) throw new Error('朗读正文超过已保存的配音字数上限。');
      input.speech = { text: draft.goal.trim(), voice: draft.voice, language: draft.language, ...(draft.sampleRate ? { sampleRate: Number(draft.sampleRate) } : {}), ...(draft.format ? { format: draft.format } : {}) };
    } else {
      if (!capability.videoModes?.includes(draft.videoMode)) throw new Error('当前模型没有开放所选视频模式。');
      let videoControls = controls;
      if (frameMode) {
        if (!frame) throw new Error('先明确核对本次固定首帧。');
        const result = await readFirstFrameVideoReadiness(frame.scope); if (!stillHere(before, epoch)) return;
        if (!result.ready) throw new Error(result.message);
        if (JSON.stringify(result.review.selection) !== JSON.stringify(frame.selection) || result.review.briefDigest !== frame.briefDigest || result.review.sourceMap.sha256 !== frame.sourceMap.sha256 || result.review.model !== frame.model) { setFrame(result.review); throw new Error('首帧或需求已变化，请重新核对实际首帧与参数。'); }
        input.referenceInputs = [result.review.selection]; input.expectedBriefDigest = result.review.briefDigest; input.expectedReferenceModel = result.review.model;
        videoControls = { ...capability, parameters: result.review.capability.parameters ?? {} };
      }
      const seconds = Number(draft.durationSeconds), duration = videoControls?.parameters.durationSeconds;
      if (!Number.isSafeInteger(seconds) || !duration || typeof duration.minimum !== 'number' || typeof duration.maximum !== 'number' || seconds < duration.minimum || seconds > Math.min(duration.maximum, policy.limits?.maxVideoSeconds ?? 0) || duration.options?.length && !duration.options.map(String).includes(String(seconds))) throw new Error('时长不在当前模型与已保存限额内，请明确选择实际秒数。');
      if (!videoControls || !choices(videoControls, 'resolution').includes(draft.resolution) || !choices(videoControls, 'ratio').includes(draft.ratio)) throw new Error('请明确选择当前模式支持的分辨率与画幅。');
      input.video = { durationSeconds: seconds, resolution: draft.resolution, ratio: draft.ratio };
    }
    const value = await client.prepare(input, policy); if (stillHere(before, epoch)) { setPrepared(value); setExecution(null); setSelectedRun(''); setConfirmed(false); }
  }
  async function admit(before: string, epoch: number) { if (!client || !prepared || !confirmed || !preparedCurrent) return; const value = await client.admit(prepared); if (stillHere(before, epoch)) { setSelectedRun(value.run.id); setExecution(value); setPrepared(null); setConfirmed(false); } }
  async function readRun(before: string, epoch: number) { if (!client || !original) return; const value = await client.readRun(original); if (stillHere(before, epoch)) setExecution(value); }
  function applyRecovered(value: { prepared?: AgentMediaPrepared; execution?: AgentMediaExecution }) { setConfirmed(false); if (value.prepared) { setPrepared(value.prepared); setSelectedRun(''); setExecution(null); } if (value.execution) { setPrepared(null); setSelectedRun(value.execution.run.id); setExecution(value.execution); } }
  async function recover(operation: AgentMediaOperation, before: string, epoch: number) { if (!client) return; const value = await client.recover(operation); if (!stillHere(before, epoch)) return; if (operation.modality === modality) applyRecovered(value); else { recovered.current = { key, modality: operation.modality, value }; setModality(operation.modality); } }
  useEffect(() => {
    if (!active || !client || !execution || !original || denied || terminal.includes(execution.run.state) && (execution.run.state !== 'succeeded' || execution.files.length > 0)) return;
    const timer = window.setTimeout(() => { if (!locked.current) void perform('读取原媒体状态', readRun); }, 3000);
    return () => window.clearTimeout(timer);
  }, [active, client, execution, original, denied]);

  if (denied) return <section className="developer-agent-media dam-denied" role="alert"><h2>开发者权限已失效</h2><p>原媒体要求与身份保留在原账号下；当前没有再次发送。重新取得权限后可继续核对原任务。返回总览再进入本页可再次核对。</p></section>;
  if (!client || !scope) {
    return <section className="developer-agent-media" aria-label="同岗位媒体制作">
      <div className="dam-status" role="status">
        <h2>同岗位媒体制作</h2>
        <p>先在上方选择工程与来源对象后，才能核对媒体授权并制作。未选择来源时不显示占位能力。</p>
      </div>
    </section>;
  }
  if (!policy || !capability || !visible) {
    const unauthorized = !!policy && (policy.personaId !== scope.personaId || policy.capabilities.length === 0);
    return <section className="developer-agent-media" aria-label="同岗位媒体制作">
      {error
        ? <div className="dam-status dam-status-error" role="alert"><h2>未能读取媒体授权</h2><p>{error}</p><button type="button" className="dam-inline" disabled={!!busy} onClick={() => setRefresh(value => value + 1)}><RefreshCw size={14} />重新读取媒体授权</button></div>
        : unauthorized
          ? <div className="dam-status" role="status"><h2>当前岗位未开通媒体制作</h2><p>媒体授权与岗位不一致，或尚未开通同岗位媒体制作。本页不显示占位能力。</p><button type="button" className="dam-inline" disabled={!!busy} onClick={() => setRefresh(value => value + 1)}><RefreshCw size={14} />重新读取媒体授权</button></div>
          : <div className="dam-status" role="status"><p><LoaderCircle size={15} />正在读取媒体授权…</p></div>}
    </section>;
  }
  const modeParameters = controls?.parameters;
  const field = (label: string, name: keyof AgentMediaDraft, parameter: string, values = controls ? choices(controls, parameter) : []) => <label className="dam-field">{label}<select aria-label={`媒体${label}`} disabled={!editable} value={typeof draft[name] === 'string' && values.includes(String(draft[name])) ? String(draft[name]) : ''} onChange={event => edit({ [name]: event.target.value })}><option value="">请选择实际参数</option>{values.map(value => <option key={value} value={value}>{value === 'Chinese' ? '中文' : value === 'English' ? '英文' : value === 'adaptive' ? '跟随首帧' : value}</option>)}</select></label>;
  return <section className="developer-agent-media" aria-label="同岗位媒体制作">
    <header className="dam-heading"><div><h3>同岗位媒体制作</h3><p>使用上方同一工程与来源。媒体单独准备、核价和确认，结果进入原工程候选。</p></div><button type="button" onClick={() => onManagePersona(scope.personaId)}><Settings2 size={14} />媒体授权与限额</button></header>
    <div className="dam-modes" role="group" aria-label="媒体制作类型">{policy.capabilities.map(row => { const Icon = icons[row.modality]; return <button type="button" key={row.modality} aria-pressed={modality === row.modality} disabled={!!busy || !!prepared || pending} onClick={() => setModality(row.modality)}><Icon size={15} />{labels[row.modality]}</button>; })}</div>
    {busy && <p className="dam-feedback" role="status"><LoaderCircle size={14} />{busy}</p>}{error && <p className="dam-error" role="alert">{error}</p>}
    <div className="dam-layout"><div className="dam-inputs"><dl className="dam-facts"><div><dt>服务端模型</dt><dd>{capability.model || '尚未配置'}</dd></div><div><dt>岗位媒体授权</dt><dd>{enabled ? `已启用 v${policy.definitionRef!.revision}` : '尚未启用此项制作'}</dd></div><div><dt>实际来源</dt><dd>{source?.title || scope.targetId} · v{sourceRevision}</dd></div></dl>
      {!enabled && <p className="dam-note">{capability.reason || '先在配置中明确勾选媒体操作、设置独立限额，再保存、校验、试装配并启用。'}{!capability.configured && ' 当前媒体渠道未配置，不能提交制作。'}</p>}
      <label className="dam-field">{modality === 'speech' ? '准确朗读正文' : modality === 'image' ? '本次画面要求' : '本次场面与动作'}<textarea aria-label="媒体制作要求" rows={5} maxLength={goalLimit} value={draft.goal} disabled={!editable} onChange={event => edit({ goal: event.target.value })} placeholder={modality === 'speech' ? '只填写需要说出的原句，岗位专业提示词不会作为台词朗读。' : '说明这次需要制作的内容；来源以所选工程对象为准。'} /></label>
      {modality === 'speech' && typeof source?.content === 'string' && source.content.trim() && <button type="button" className="dam-inline" disabled={!editable || Array.from(source.content.trim()).length > goalLimit} onClick={() => edit({ goal: (source.content as string).trim() })}>明确使用来源文字作为台词</button>}
      {modality === 'image' && <>{field('图像尺寸', 'size', 'size', choices(capability, 'size'))}{(maxReferences > 0 || draft.referenceAssetIds.length > 0) && <fieldset className="dam-references" disabled={!editable}><legend>参考图 · 当前最多 {maxReferences} 张</legend>{references.map(asset => <label key={asset.id}><input type="checkbox" aria-label={`使用参考图 ${asset.name || asset.id}`} checked={draft.referenceAssetIds.includes(asset.id)} disabled={!draft.referenceAssetIds.includes(asset.id) && draft.referenceAssetIds.length >= maxReferences} onChange={event => edit({ referenceAssetIds: event.target.checked ? [...draft.referenceAssetIds, asset.id] : draft.referenceAssetIds.filter(id => id !== asset.id) })} /><img src={`/api/v1/assets/${asset.id}/file`} alt={asset.name || '工程参考图'} loading="lazy" /><span>{asset.name || asset.id}</span></label>)}{!references.length && <p>当前工程没有可用图片原件，需先在工程中添加。</p>}</fieldset>}</>}
      {modality === 'speech' && <div className="dam-fields">{field('声线', 'voice', 'voice', choices(capability, 'voice'))}{field('语种', 'language', 'language', choices(capability, 'language').length ? choices(capability, 'language') : ['Chinese', 'English'])}{capability.parameters.sampleRate && field('采样率', 'sampleRate', 'sampleRate', choices(capability, 'sampleRate'))}{capability.parameters.format && field('声音格式', 'format', 'format', choices(capability, 'format'))}</div>}
      {modality === 'video' && <><label className="dam-field">视频模式<select aria-label="媒体视频模式" disabled={!editable} value={capability.videoModes?.includes(draft.videoMode) ? draft.videoMode : ''} onChange={event => edit({ videoMode: event.target.value as AgentMediaDraft['videoMode'] })}><option value="">选择当前渠道模式</option>{capability.videoModes?.map(mode => <option key={mode} value={mode}>{mode === 'text' ? '文字生成视频' : '固定首帧生成视频'}</option>)}</select></label>{frameMode && <div className="dam-frame"><button type="button" disabled={!editable} onClick={() => void perform('核对当前固定首帧', readFrame)}><RefreshCw size={14} />核对固定首帧</button>{frame ? <figure><img src={`/api/v1/assets/${frame.source.assetId}/file`} alt="本次已确认固定首帧" /><figcaption>固定 Take {frame.source.takeId} · v{frame.source.takeRevision}<br />{frame.sourceMap.width} × {frame.sourceMap.height}</figcaption></figure> : <p>必须已有确认的固定首帧引用；这里不会自动绑定或采用图片。<button type="button" className="dam-inline" onClick={() => onOpenProject(scope.projectId)}>打开工程核对首帧</button></p>}</div>}<div className="dam-fields">{modeParameters?.durationSeconds?.options?.length ? field('视频秒数', 'durationSeconds', 'durationSeconds') : <label className="dam-field">视频秒数<input aria-label="媒体视频秒数" type="number" step={1} min={modeParameters?.durationSeconds?.minimum} max={Math.min(modeParameters?.durationSeconds?.maximum ?? 0, policy.limits?.maxVideoSeconds ?? 0)} disabled={!editable} value={draft.durationSeconds} onChange={event => edit({ durationSeconds: event.target.value })} /></label>}{field('视频分辨率', 'resolution', 'resolution')}{field('视频画幅', 'ratio', 'ratio')}</div></>}
      {!persisted && <p className="dam-error" role="alert">要求仍在本页，但无法可靠保存原身份；本次不会发送，请先复制保留要求。</p>}
      {!prepared && <button type="button" className="dam-primary" disabled={!enabled || !sourceRevision || !draft.goal.trim() || !persisted || !!busy || pending} onClick={() => void perform('准备实际输入与积分', prepare)}>准备媒体输入与报价</button>}
    </div><aside className="dam-review" aria-label="媒体制作确认"><h4>先核对，再制作</h4>{prepared ? <><p className="dam-price">本次 {products[prepared.request.modality]} · <strong>{prepared.quote.credits} 积分</strong></p><dl className="dam-facts"><div><dt>模型</dt><dd>{prepared.model}</dd></div><div><dt>价目版本</dt><dd>{prepared.quote.version}</dd></div><div><dt>计费项目</dt><dd>{prepared.quote.sku}</dd></div><div><dt>固定岗位</dt><dd>{prepared.definitionRef.id} · v{prepared.definitionRef.revision}</dd></div><div><dt>固定来源修订</dt><dd>v{original?.sourceRevision}</dd></div></dl><details className="dam-details" open><summary>实际发送内容与参数</summary><pre>{JSON.stringify(prepared.request, null, 2)}</pre></details><details className="dam-details"><summary>原制作身份与摘要</summary><pre>{JSON.stringify({ commandId: prepared.commandId, runId: prepared.runId, definitionRef: prepared.definitionRef, inputDigest: prepared.inputDigest, quoteDigest: prepared.quoteDigest, configurationId: prepared.configurationId }, null, 2)}</pre></details><p className="dam-note">准备没有调用媒体供应商。确认后按本次固定报价进入原账本；结果仍需审阅，不自动采用或发布。</p>{!preparedCurrent && <p className="dam-error">来源、岗位或模型已变化或正在核对，请返回修改并重新准备。</p>}<label className="dam-check"><input type="checkbox" aria-label="确认媒体实际输入参数和精确积分" disabled={!preparedCurrent || !!busy || pending} checked={confirmed} onChange={event => setConfirmed(event.target.checked)} /><span>已核对实际输入、模型、参数与 {prepared.quote.credits} 积分</span></label><button type="button" className="dam-primary" disabled={!preparedCurrent || !confirmed || !!busy || pending} onClick={() => void perform('明确提交本次媒体制作', admit)}>确认制作{products[prepared.request.modality]} · {prepared.quote.credits}积分</button><button type="button" disabled={!!busy || pending} onClick={() => { setPrepared(null); setConfirmed(false); }}>返回修改要求</button></> : <p className="dam-note">先读取当前媒体授权与渠道，再准备本次实际输入和精确积分。保存岗位配置不会启动制作。</p>}<button type="button" className="dam-inline" disabled={!!busy} onClick={() => setRefresh(value => value + 1)}><RefreshCw size={14} />重新读取媒体能力</button></aside></div>
    {execution && original && <section className="dam-execution" aria-label="原媒体运行与文件"><header><div><h4>原媒体运行与文件</h4><p>{states[execution.run.state] || execution.run.state}</p></div><div className="dam-run-controls">{!controlTerminal.includes(execution.run.state) && <><button type="button" disabled={!!busy} onClick={() => void perform('发送暂停控制', async (before, epoch) => { const accepted = await client.control(original, 'pause'); if (!stillHere(before, epoch)) return; if (!accepted) { setError('原任务已经结束，没有重复发送控制。'); return; } await readRun(before, epoch); })}>暂停后续</button><button type="button" disabled={!!busy} onClick={() => void perform('发送停止控制', async (before, epoch) => { const accepted = await client.control(original, 'cancel'); if (!stillHere(before, epoch)) return; if (!accepted) { setError('原任务已经结束，没有重复发送控制。'); return; } await readRun(before, epoch); })}>停止后续</button></>}<button type="button" disabled={!!busy} onClick={() => void perform('只读核对原媒体运行', readRun)}><RefreshCw size={14} />读取原媒体任务</button></div></header><p className="dam-identity">{execution.run.id}</p>{execution.run.reason && <p className="dam-note">原运行原因：{execution.run.reason}</p>}{!execution.files.length && <p className="dam-note">尚无可核对的真实文件回执。结果未知时只读取原运行，不更换编号重派。</p>}{execution.files.map(file => <article className="dam-file" key={`${file.takeId}:${file.assetId}`}><div className="dam-file-preview">{broken.includes(file.assetId) ? <p>浏览器暂时无法读取原件，请核对原任务；没有重新制作。</p> : file.mimeType.startsWith('image/') ? <AiPreviewFrame media="image"><img src={mediaFileURL(file)} alt="本次真实图片候选" onError={() => setBroken(value => [...value, file.assetId])} /></AiPreviewFrame> : file.mimeType.startsWith('audio/') ? <audio src={mediaFileURL(file)} controls preload="metadata" onError={() => setBroken(value => [...value, file.assetId])} /> : <AiPreviewFrame media="video"><video src={mediaFileURL(file)} controls playsInline preload="metadata" onError={() => setBroken(value => [...value, file.assetId])} /></AiPreviewFrame>}</div><p>{file.mimeType}{file.width && file.height ? ` · ${file.width} × ${file.height}` : ''}{file.durationMs ? ` · ${(file.durationMs / 1000).toFixed(2)} 秒` : ''}{file.size ? ` · ${file.size.toLocaleString()} 字节` : ''}</p><p className="dam-note">待审候选，尚未采用。文件成功返回不代表已完成内容质量审阅。</p><a href={mediaFileURL(file)} download={file.name || `media-${file.assetId}`}><Download size={14} />下载真实原件</a><details className="dam-details"><summary>文件与原件摘要</summary><pre>{JSON.stringify({ assetId: file.assetId, takeId: file.takeId, sha256: file.sha256 }, null, 2)}</pre></details></article>)}{(execution.retrievalAvailable || original.retrieval) && <button type="button" disabled={!!busy} onClick={() => void perform('明确核对原票据取回', async (before, epoch) => { const next = await client.retrieve(original, execution); if (stillHere(before, epoch)) setExecution(next); })}>{canRetrieve ? '取回原结果' : '核对原取回请求'}</button>}<div className="dam-result-actions"><button type="button" onClick={() => onOpenProject(scope.projectId)}><ArrowUpRight size={14} />打开原工程审阅候选</button><button type="button" onClick={() => onManagePersona(scope.personaId)}>去配置中停止新派发</button></div><p className="dam-note">「去配置中停止新派发」只关掉后续新任务；已在跑的原运行要用上方「暂停后续 / 停止后续」。不重派未知请求，也不自动采用文件。</p></section>}
    {operations.length > 0 && <details className="dam-journal" open={pending}><summary>原媒体操作记录（{operations.length}）{pending ? ' · 有结果待核对' : ''}</summary>{[...operations].reverse().map(operation => <article key={operation.commandId}><div><strong>{labels[operation.modality]} · {states[operation.state]}</strong><small>{operation.runId}</small></div><button type="button" disabled={!!busy || operation.state === 'rejected'} onClick={() => void perform('仅GET核对原媒体身份', (before, epoch) => recover(operation, before, epoch))}>读取原媒体操作</button></article>)}<p>原身份与摘要单独保存；操作记录不保存来源正文或完整准备回执。</p></details>}
  </section>;
}
