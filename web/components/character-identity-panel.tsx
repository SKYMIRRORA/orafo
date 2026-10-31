"use client";

import { useEffect, useRef, useState } from 'react';
import { Check, LoaderCircle, Plus, RefreshCw, UserRound } from 'lucide-react';
import { z } from 'zod';
import { bindCharacterIdentity, getCharacterIdentities, getCharacterIdentityBinding, readCharacterIdentityBinding, readCharacterIdentitySave, saveCharacterIdentity, validateCharacterIdentityBindingRequest, validateCharacterIdentitySave, type CharacterIdentity, type CharacterIdentityBinding, type CharacterIdentityInvariants, type CharacterIdentityVersion } from '@/lib/orafo/character-identity';
import { claimCreativeToolOperation, CreativeToolNotSubmittedError, releaseCreativeToolOperation } from '@/lib/orafo/creative-tools';
import { OrafoApiError } from '@/lib/orafo/http';
import { getSnapshot } from '@/lib/orafo/projects';
import { shownError } from '@/lib/orafo/shown-error';
import { sameNameReadOptionLabel } from '@/lib/orafo/same-name-read-select';
import type { Snapshot } from '@/lib/orafo/types';
import type { Project } from '@/lib/studio';
import { CreativeMediaSourcePicker, type CreativeMediaSelection } from './creative-media-source';
import { CharacterIdentityGeneration } from './character-identity-generation';
import './character-identity-panel.css';

const uuid = z.string().uuid();
const saveInputSchema = z.unknown().transform(value => validateCharacterIdentitySave(value));
const saveJournalSchema = z.object({ operationId: uuid, kind: z.literal('save'), request: saveInputSchema }).strict().refine(value => value.operationId === value.request.requestId);
const bindInputSchema = z.unknown().transform(value => validateCharacterIdentityBindingRequest(value));
const bindJournalSchema = z.object({ operationId: uuid, identityId: uuid, kind: z.literal('bind'), request: bindInputSchema }).strict().refine(value => value.operationId === value.request.requestId);
type SaveJournal = z.infer<typeof saveJournalSchema>;
type BindJournal = z.infer<typeof bindJournalSchema>;
const imageFields = [{ key: 'baseline', label: '人物基准原图', kind: 'image' as const }];
const invariantLabels = { face: '五官与脸型', hair: '发型与发色', body: '体型与比例', marks: '必须保留的识别点' } as const;
const emptyInvariants = (): CharacterIdentityInvariants => ({ face: '', hair: '', body: '', marks: '' });
const emptySource = (projectId = ''): CreativeMediaSelection => ({ projectId, branchId: '', sources: {} });

export type CharacterIdentityPanelProps = { namespace: string; projects: Project[]; writable: boolean; onOpenProject: (id: string) => void; onAssets: () => void; initialProjectId?: string };

export function CharacterIdentityPanel({ namespace, projects, writable, onOpenProject, onAssets, initialProjectId }: CharacterIdentityPanelProps) {
  const [items, setItems] = useState<CharacterIdentity[]>([]);
  const [identityId, setIdentityId] = useState('');
  const [versionId, setVersionId] = useState('');
  const [name, setName] = useState('');
  const [source, setSource] = useState<CreativeMediaSelection>(emptySource(initialProjectId));
  const [invariants, setInvariants] = useState<CharacterIdentityInvariants>(emptyInvariants);
  const [reviewNote, setReviewNote] = useState('');
  const [reviewed, setReviewed] = useState(false);
  const [pendingSave, setPendingSave] = useState<SaveJournal>();
  const [pendingBind, setPendingBind] = useState<BindJournal>();
  const [targetProjectId, setTargetProjectId] = useState(initialProjectId ?? '');
  const [target, setTarget] = useState<Snapshot>();
  const [targetEntityId, setTargetEntityId] = useState('');
  const [binding, setBinding] = useState<CharacterIdentityBinding>();
  const [loading, setLoading] = useState(true);
  const [targetLoading, setTargetLoading] = useState(false);
  const [bindingLoading, setBindingLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [bindBusy, setBindBusy] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const [error, setError] = useState('');
  const [targetError, setTargetError] = useState('');
  const [status, setStatus] = useState('');
  const [refresh, setRefresh] = useState(0);
  const [targetRefresh, setTargetRefresh] = useState(0);
  const saveKey = `orafo:creative-character-save:v1:${namespace}`;
  const bindKey = `orafo:creative-character-bind:v1:${namespace}`;
  const scope = useRef(namespace); scope.current = namespace;
  const mounted = useRef(true); const saveLock = useRef(false); const bindLock = useRef(false);
  const active = (key: string) => mounted.current && scope.current === key;
  const identity = items.find(item => item.id === identityId);
  const version = identity?.versions.find(item => item.id === versionId);
  const locked = busy || bindBusy || !!pendingSave || !!pendingBind || blocked;

  function selectVersion(item: CharacterIdentity, selected?: CharacterIdentityVersion) {
    const next = selected ?? item.versions.find(value => value.id === item.latestVersionId) ?? item.versions[item.versions.length - 1];
    setIdentityId(item.id); setVersionId(next?.id ?? ''); setName(next?.name ?? item.name);
    setInvariants(next?.invariants ?? emptyInvariants()); setReviewNote(''); setReviewed(false);
    setSource(next ? { projectId: next.source.projectId, branchId: next.source.branchId, sources: { baseline: { assetId: next.source.assetId, entityId: next.source.entityId, takeId: next.source.takeId } } } : emptySource());
    setStatus('');
  }
  function saved(item: CharacterIdentity) {
    setItems(previous => [item, ...previous.filter(value => value.id !== item.id)]);
    selectVersion(item); setStatus('人物基准版本已保存，可选择工程并绑定这一版。');
  }
  function resetForm() {
    if (locked) return;
    setIdentityId(''); setVersionId(''); setName(''); setInvariants(emptyInvariants()); setSource(emptySource(initialProjectId)); setReviewed(false); setReviewNote(''); setStatus(''); setError('');
  }

  useEffect(() => {
    let live = true; mounted.current = true; setLoading(true); setError('');
    void getCharacterIdentities().then(value => { if (live) setItems(value.items); }).catch(cause => { if (live) setError(shownError(cause, '人物库暂时无法读取，请重新读取。')); }).finally(() => { if (live) setLoading(false); });
    return () => { live = false; mounted.current = false; };
  }, [namespace, refresh]);

  useEffect(() => {
    let live = true; saveLock.current = false; bindLock.current = false;
    setPendingSave(undefined); setPendingBind(undefined); setBusy(false); setBindBusy(false); setBlocked(false); setItems([]); setIdentityId(''); setVersionId(''); setName(''); setSource(emptySource(initialProjectId)); setInvariants(emptyInvariants()); setReviewNote(''); setReviewed(false); setTargetProjectId(initialProjectId ?? ''); setTargetEntityId(''); setStatus('');
    try {
      const rawSave = localStorage.getItem(saveKey);
      if (rawSave) {
        if (rawSave.length > 50_000) throw new Error('原人物保存记录无法核对，请保留记录。');
        const original = saveJournalSchema.parse(JSON.parse(rawSave));
        setPendingSave(original); setBusy(true); saveLock.current = true;
        void readCharacterIdentitySave(original.request).then(async item => {
          if (!live) return;
          if (item.id !== original.request.identityId) throw new Error('原人物保存回执身份不一致，请保留原记录。');
          saved(item);
          await releaseCreativeToolOperation(saveKey, original.operationId);
          if (live) setPendingSave(undefined);
        }).catch(cause => { if (live) setError(shownError(cause, '原人物保存结果待核对，请读取原记录。')); }).finally(() => { if (live) { setBusy(false); saveLock.current = false; } });
      }
      const rawBind = localStorage.getItem(bindKey);
      if (rawBind) {
        if (rawBind.length > 30_000) throw new Error('原人物绑定记录无法核对，请保留记录。');
        const original = bindJournalSchema.parse(JSON.parse(rawBind));
        setPendingBind(original); setBindBusy(true); bindLock.current = true;
        setTargetProjectId(original.request.projectId); setTargetEntityId(original.request.targetEntityId);
        void readCharacterIdentityBinding(original.identityId, original.request).then(async result => {
          if (!live) return;
          assertBinding(result, original); setBinding(result);
          setIdentityId(result.identityId); setVersionId(result.versionId); setName(result.version.name); setInvariants(result.version.invariants);
          setSource({ projectId: result.version.source.projectId, branchId: result.version.source.branchId, sources: { baseline: { assetId: result.version.source.assetId, entityId: result.version.source.entityId, takeId: result.version.source.takeId } } });
          await releaseCreativeToolOperation(bindKey, original.operationId);
          if (live) { setPendingBind(undefined); setStatus('原人物绑定已找回，版本保持原身份。'); }
        }).catch(cause => { if (live) setTargetError(shownError(cause, '原人物绑定结果待核对，请读取原记录。')); }).finally(() => { if (live) { setBindBusy(false); bindLock.current = false; } });
      }
    } catch (cause) { setBlocked(true); setError(shownError(cause, '本浏览器的原人物操作无法核对。')); }
    return () => { live = false; };
  }, [saveKey, bindKey]);

  useEffect(() => {
    let live = true; setTarget(undefined); setBinding(undefined); setTargetError(''); setTargetLoading(false);
    if (!targetProjectId) return;
    setTargetLoading(true);
    void getSnapshot(targetProjectId).then(value => { if (live) setTarget(value); }).catch(cause => { if (live) setTargetError(shownError(cause, '目标工程暂时无法读取。')); }).finally(() => { if (live) setTargetLoading(false); });
    return () => { live = false; };
  }, [targetProjectId, targetRefresh, namespace]);

  useEffect(() => {
    let live = true; setBinding(undefined); setBindingLoading(false);
    if (!target || !targetEntityId || !target.entities.some(entity => entity.id === targetEntityId && entity.type === 'character')) return;
    setBindingLoading(true); setTargetError('');
    void getCharacterIdentityBinding(target.project.id, target.project.branchId, targetEntityId).then(value => {
      if (!live) return;
      if (value.projectId !== target.project.id || value.branchId !== target.project.branchId || value.targetEntityId !== targetEntityId) throw new Error('目标人物绑定身份不一致，请重新读取。');
      setBinding(value);
    }).catch(cause => { if (live && !(cause instanceof OrafoApiError && cause.status === 404)) setTargetError(shownError(cause, '当前人物绑定无法读取，请重读目标工程。')); }).finally(() => { if (live) setBindingLoading(false); });
    return () => { live = false; };
  }, [target, targetEntityId]);

  async function save(recover = false) {
    if (saveLock.current || blocked || (!recover && (!writable || !reviewed || pendingSave))) return;
    const key = namespace; saveLock.current = true; setBusy(true); setError(''); setStatus('');
    let original = pendingSave;
    try {
      if (!recover) {
        const baseline = source.sources.baseline;
        const requestId = crypto.randomUUID();
        original = saveJournalSchema.parse({ operationId: requestId, kind: 'save', request: { requestId, identityId: identity?.id ?? crypto.randomUUID(), expectedRevision: identity?.revision ?? 0, name, sourceProjectId: source.projectId, sourceBranchId: source.branchId, sourceEntityId: baseline?.entityId, sourceTakeId: baseline?.takeId, invariants, reviewConfirmed: true, reviewNote } });
        await claimCreativeToolOperation(saveKey, original);
        if (!active(key)) { await releaseCreativeToolOperation(saveKey, original.operationId); return; }
        if (active(key)) setPendingSave(original);
      }
      if (!original) return;
      const result = recover ? await readCharacterIdentitySave(original.request) : await saveCharacterIdentity(original.request);
      if (result.id !== original.request.identityId) throw new Error('原人物保存回执身份不一致，请保留原记录。');
      if (!active(key)) return;
      saved(result);
      if (!await releaseCreativeToolOperation(saveKey, original.operationId)) throw new Error('原保存记录已变化，请重新读取人物库。');
      setPendingSave(undefined);
    } catch (cause) {
      if (cause instanceof CreativeToolNotSubmittedError && original) {
        try { if (await releaseCreativeToolOperation(saveKey, original.operationId) && active(key)) setPendingSave(undefined); } catch { /* Preserve a changed journal. */ }
      }
      if (active(key)) setError(shownError(cause, '人物保存结果待核对，请读取原记录。'));
    } finally { if (active(key)) { setBusy(false); saveLock.current = false; } }
  }

  async function bind(recover = false) {
    if (bindLock.current || blocked || (!recover && (!writable || !version || !target || !targetEntityId || pendingBind || targetError || targetLoading || bindingLoading))) return;
    const key = namespace; bindLock.current = true; setBindBusy(true); setTargetError(''); setStatus('');
    let original = pendingBind;
    try {
      if (!recover && version && target && identity) {
        const requestId = crypto.randomUUID();
        original = bindJournalSchema.parse({ operationId: requestId, kind: 'bind', identityId: identity.id, request: { requestId, versionId: version.id, projectId: target.project.id, branchId: target.project.branchId, targetEntityId, ...(binding ? { expectedBindingId: binding.id } : {}) } });
        await claimCreativeToolOperation(bindKey, original);
        if (!active(key)) { await releaseCreativeToolOperation(bindKey, original.operationId); return; }
        if (active(key)) setPendingBind(original);
      }
      if (!original) return;
      const result = recover ? await readCharacterIdentityBinding(original.identityId, original.request) : await bindCharacterIdentity(original.identityId, original.request);
      assertBinding(result, original);
      if (!active(key)) return;
      setBinding(result);
      if (!await releaseCreativeToolOperation(bindKey, original.operationId)) throw new Error('原绑定记录已变化，请读取原记录。');
      setPendingBind(undefined); setStatus('这一版本已绑定到目标人物。参考原图未自动采用。');
    } catch (cause) {
      if (cause instanceof CreativeToolNotSubmittedError && original) {
        try { if (await releaseCreativeToolOperation(bindKey, original.operationId) && active(key)) setPendingBind(undefined); } catch { /* Preserve a changed journal. */ }
      }
      if (active(key)) setTargetError(shownError(cause, '人物绑定结果待核对，请读取原记录。'));
    } finally { if (active(key)) { setBindBusy(false); bindLock.current = false; } }
  }

  const currentBinding = !!binding && binding.identityId === identityId && binding.versionId === versionId;
  const targetEntities = target?.entities.filter(entity => entity.type === 'character') ?? [];
  return <div className="cip-panel">
    <div className="cip-library"><UserRound size={18} /><label>人物库<select aria-label="选择已保存人物" value={identityId} disabled={loading || locked} onChange={event => { const next = items.find(item => item.id === event.target.value); if (next) selectVersion(next); else resetForm(); }}><option value="">{loading ? '正在读取人物库…' : '新建人物基准'}</option>{items.map(item => <option key={item.id} value={item.id}>{sameNameReadOptionLabel({ options: items.map(row => ({ id: row.id, name: row.name })), id: item.id, name: item.name })} · {item.versions.length} 个版本</option>)}</select></label><button type="button" className="ct-text-button" disabled={locked} onClick={resetForm}><Plus size={15} />新建</button><button type="button" className="cip-icon-button" aria-label="重新读取人物库" disabled={loading || locked} onClick={() => setRefresh(value => value + 1)}><RefreshCw size={15} /></button></div>
    {!loading && !items.length && <p className="ct-note">还没有保存的人物。选一张已授权原图，写下长期保留的特征，即可建立第一个版本。</p>}
    {identity && <div className="cip-version-line"><label>查看基准版本<select value={versionId} disabled={locked} onChange={event => { const next = identity.versions.find(item => item.id === event.target.value); if (next) selectVersion(identity, next); }}>{identity.versions.map(item => <option key={item.id} value={item.id}>第 {item.number} 版{item.id === identity.latestVersionId ? ' · 最新' : ''}</option>)}</select></label><p>修改并保存会产生新版本，已绑定工程继续使用原版。</p></div>}
    <form className="cip-baseline" onSubmit={event => { event.preventDefault(); void save(); }}>
      <fieldset className="ct-inputs" disabled={locked || !writable || loading}>
        <label>人物名称<input required maxLength={100} value={name} placeholder="例如：林夏" onChange={event => { setName(event.target.value); setReviewed(false); }} /></label>
        <CreativeMediaSourcePicker projects={projects} fields={imageFields} value={source} disabled={locked || !writable} onAssets={onAssets} onChange={value => { setSource(value); setReviewed(false); }} />
        {source.sources.baseline?.assetId && <figure className="cip-baseline-image"><img src={`/api/v1/assets/${source.sources.baseline.assetId}/file`} alt={`${name || '人物'}的基准原图`} /><figcaption>基准原图 · 保存时固定文件与来源身份</figcaption></figure>}
        <div className="cip-invariants"><h2>长期保留的特征</h2><p>服装、表情和场景留给每次创作填写。</p>{(Object.keys(invariantLabels) as (keyof CharacterIdentityInvariants)[]).map(key => <label key={key}>{invariantLabels[key]}<textarea required rows={2} maxLength={1000} value={invariants[key]} placeholder={key === 'face' ? '例如：偏长鹅蛋脸，深棕瞳色，左眉尾有细小缺口' : '写清需要跨图保留的具体特征'} onChange={event => { setInvariants(previous => ({ ...previous, [key]: event.target.value })); setReviewed(false); }} /></label>)}</div>
        <label>本版核对记录<textarea required rows={2} maxLength={1000} value={reviewNote} placeholder="记录已核对的原图特征、变更原因，或已知不适用的角度。" onChange={event => { setReviewNote(event.target.value); setReviewed(false); }} /></label>
        <label className="cip-confirm"><input type="checkbox" required checked={reviewed} onChange={event => setReviewed(event.target.checked)} /><span>我已核对基准图与保留项，并确认拥有使用授权。</span></label>
      </fieldset>
      {!pendingSave && <button className="primary-button" type="submit" disabled={locked || loading || !writable || !reviewed || !name.trim() || !source.branchId || !source.sources.baseline?.takeId}>{busy && <LoaderCircle size={16} className="ct-spin" />}{identity ? '保存为新版本' : '建立人物基准'}</button>}
    </form>
    {pendingSave && <div className="ct-pending"><p>正在核对「{pendingSave.request.name}」的原保存请求。</p><button type="button" className="secondary-button" disabled={busy} onClick={() => { void save(true); }}><RefreshCw size={15} />{busy ? '正在读取…' : '读取原保存结果'}</button><small>保存 {pendingSave.operationId}</small></div>}
    {error && <p className="ct-error" role="alert">{error}</p>}
    {version && <section className="cip-binding"><h2>在工程中使用第 {version.number} 版</h2><p className="ct-note">将固定版本绑定到一个人物节点。跨工程时，原图以真实参考原件复用并计入目标工作室存储。</p><fieldset className="ct-inputs" disabled={locked || !writable}>
      <label>目标工程<select value={targetProjectId} onChange={event => { setTargetProjectId(event.target.value); setTargetEntityId(''); setBinding(undefined); }}><option value="">选择已有工程</option>{targetProjectId && !projects.some(project => project.id === targetProjectId) && <option value={targetProjectId}>{target?.project.name || '当前制作工程'}</option>}{projects.map(project => <option key={project.id} value={project.id}>{sameNameReadOptionLabel({ options: projects.map(row => ({ id: row.id, name: row.title })), id: project.id, name: project.title, emptyFallback: '未命名项目' })}</option>)}</select></label>
      <label>目标人物节点<select value={targetEntityId} disabled={!target || targetLoading} onChange={event => setTargetEntityId(event.target.value)}><option value="">{targetLoading ? '正在读取人物节点…' : '选择人物节点'}</option>{targetEntities.map(entity => <option key={entity.id} value={entity.id}>{sameNameReadOptionLabel({ options: targetEntities.map(row => ({ id: row.id, name: row.title })), id: entity.id, name: entity.title, emptyFallback: '未命名人物' })}</option>)}</select></label>
    </fieldset>
      {target && !targetLoading && !targetEntities.length && <p className="ct-note">这个工程还没有人物节点。<button type="button" className="ct-text-button" onClick={() => onOpenProject(target.project.id)}>回工程添加人物</button></p>}
      {binding && <div className="cip-bound"><Check size={15} /><p>当前节点绑定「{binding.version.name}」第 {binding.version.number} 版。{!currentBinding && '重新绑定将更新后续创作使用的版本。'}</p></div>}
      {!pendingBind && <button type="button" className="secondary-button" disabled={locked || !writable || targetLoading || bindingLoading || !targetEntityId || !target || !!targetError || currentBinding} onClick={() => { void bind(); }}>{currentBinding ? '当前版本已绑定' : binding ? '改绑到这一版' : '绑定这一版到人物'}</button>}
      {pendingBind && <div className="ct-pending"><button type="button" className="secondary-button" disabled={bindBusy} onClick={() => { void bind(true); }}><RefreshCw size={15} />{bindBusy ? '正在读取…' : '读取原绑定结果'}</button><small>绑定 {pendingBind.operationId}</small></div>}
      {targetError && <p className="ct-error" role="alert">{targetError}{!pendingBind && <button type="button" className="ct-text-button" onClick={() => setTargetRefresh(value => value + 1)}>重读目标工程</button>}</p>}
      {currentBinding && binding && <div className="cip-binding-next"><p className="ct-note">固定版本与参考图已准备好。后续候选仍需逐张核对人物特征。</p><button type="button" className="ct-text-button" onClick={() => onOpenProject(binding.projectId)}>打开目标工程</button></div>}
    </section>}
    <CharacterIdentityGeneration namespace={namespace} binding={currentBinding ? binding : undefined} writable={writable} onOpenProject={onOpenProject} />
    {status && <p className="cip-status" role="status"><Check size={15} />{status}</p>}
    {!writable && <p className="ct-note">当前账户可查看人物库，保存版本与工程绑定需要编辑权限。</p>}
  </div>;
}

function assertBinding(value: CharacterIdentityBinding, original: BindJournal) {
  if (value.identityId !== original.identityId || value.versionId !== original.request.versionId || value.projectId !== original.request.projectId || value.branchId !== original.request.branchId || value.targetEntityId !== original.request.targetEntityId) throw new Error('原人物绑定回执与请求不一致，请保留原记录。');
}
