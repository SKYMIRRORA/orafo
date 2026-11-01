"use client";

import { useEffect, useRef, useState } from 'react';
import { ScriptSetter, ScriptSetterWaiting, type ScriptSetterCharacterSource } from './script-setter';
import { getScriptSetterCatalog, scriptSetterErrorMessage } from '@/lib/orafo/script-setter-client';
import { useScriptSetterDraft } from '@/lib/orafo/script-setter-draft-hook';
import { scriptSetterDraftScope, type ScriptSetterDraftContext } from '@/lib/orafo/script-setter-draft';
import { getSessionScope } from '@/lib/orafo/session-scope';
import { scriptSetterSelectionKey, validateScriptSetterSelection, type ScriptSetterCatalog, type ScriptSetterConstraint, type ScriptSetterPreview, type ScriptSetterSelectionV2 } from '@/lib/orafo/script-setter-v2';
import { softPreviewSaveLabel } from '@/lib/orafo/soft-preview-save-honesty';
import { scriptSetterConfirmFollowup, scriptSetterPreviewFollowup, softPreviewFollowupLabel } from '@/lib/orafo/soft-preview-followup-honesty';

export type ScriptSetterContext = ScriptSetterDraftContext & { characters: ScriptSetterCharacterSource[] };
export type ScriptSetterSubmitResult = { accepted: boolean; runId?: string; error?: string };
export type ScriptSetterCastIntent = { key: string; scopeKey: string };
export type ScriptSetterWorkspaceProps = {
  context: ScriptSetterContext; onClose: () => void;
  onPreview: (selection: ScriptSetterSelectionV2) => Promise<ScriptSetterPreview>;
  onSubmit: (selection: ScriptSetterSelectionV2, preview: ScriptSetterPreview) => Promise<ScriptSetterSubmitResult>;
  busy?: boolean; seed?: string; onWrite?: () => void; onFromCast?: () => void; canDictate?: boolean;
  castIntent?: ScriptSetterCastIntent;
  pendingRunId?: string;
  onRecover?: (runId: string) => Promise<ScriptSetterSubmitResult>;
};
// This is a consumed UI gesture, never an approval. It contains no creator text
// and prevents closing/reopening the modal from reapplying a previous gesture.
const consumedCastIntents = new Set<string>();
const statusText = { loading: '正在读取私有设定草稿', ready: '先选设定，再解析预览', local: '设定草稿已保存在本机', saving: '正在保存私有设定草稿', saved: '设定草稿已保存到服务器', conflict: '设定草稿在别处更新，两份均已保留', uncertain: '原草稿保存结果待核对', error: '服务器草稿尚未确认，本机输入仍保留', restricted: '设定草稿权限待核对' };

function constraintView(item: ScriptSetterConstraint, selection: ScriptSetterSelectionV2, catalog: ScriptSetterCatalog) {
  const parts = item.id.split(':'), type = parts[0];
  const name = (group: string, id: string) => catalog.groups.find(g => g.id === group)?.choices.find(c => c.id === id)?.name ?? '已选设定';
  const person = (id: string) => selection.characters.find(c => c.localId === id)?.displayName || '指定人物';
  const world = (id: string) => { const index = selection.world.tracks.findIndex(t => t.id === id); return index < 0 ? '指定时空线' : `时空线${index + 1} · ${name('era', selection.world.tracks[index].eraId)}`; };
  const scopeName = (id: string) => ({ scene: '本场', episode: '单集', series: '全剧' } as Record<string, string>)[id] || (selection.characters.some(c => c.localId === id) ? person(id) : world(id));
  const scope = String(item.scope ?? '').split(/[,→]/).filter(Boolean).map(scopeName).join(String(item.scope ?? '').includes('→') ? ' → ' : '、');
  let title = '本次写作要求', rule = String(item.rule ?? '');
  if (type === 'direction') title = '创作方向';
  if (type === 'fusion') title = `辅助题材 · ${catalog.directions.find(d => d.id === parts[1])?.name ?? '已选方向'}`;
  if (type === 'audience') title = `目标受众 · ${name('audience', parts[1])}`;
  if (type === 'character') title = `${person(parts[1])} · ${name('roles', parts[2])}`;
  if (type === 'relationship') title = '人物关系 · 双强';
  if (type === 'world') { title = parts[2] ? `${world(parts[1])} · ${name('era', parts[2])}` : world(parts[1]); rule = rule.replace(`时空轨${parts[1]}`, world(parts[1])); }
  if (type === 'transition') { title = '两条时空线的关系'; rule = rule.replace('轨道关系/机制', '时空关系'); }
  if (type === 'hook') {
    title = `${selection.hooks.find(h => h.id === parts[1])?.priority === 'primary' ? '主看点' : '辅助看点'} · ${name('hooks', parts[1])}`;
    rule = rule.replace(/^primary看点/, '主看点').replace(/^support看点/, '辅助看点');
  }
  if (type === 'look') {
    const accent = parts[1] === 'accent' ? selection.look.accents[Number(parts[2])] : null;
    title = accent ? `辅助画风 · ${name('look', accent.id)}` : `主画风 · ${name('look', selection.look.primaryId)}`;
    if (accent) rule = rule.replace(`用于${accent.dimension}维度`, `用于${({ light: '光线', color: '色彩', texture: '材质', camera: '镜头' })[accent.dimension]}`);
  }
  if (type === 'structure') {
    title = `${scopeName(parts[1])}结构 · ${name('structure', parts[2])}`;
    rule = rule.replace('全series采用', '全剧采用').replace('全episode采用', '单集采用');
    const arc = selection.structure.scopes.find(s => s.scopeId === parts[1])?.characterArc;
    if (parts[2] === 'hero' && arc) rule = rule.replace(`英雄旅程作用于${arc.characterIds.join('、')}`, `英雄旅程作用于${arc.characterIds.map(person).join('、')}`);
  }
  return { title, rule, scope, status: item.status === 'deferred' ? '后续兑现' : '本场需要体现' };
}

/** Edits and previews are read/draft work. Only an explicit submit reaches the caller's original Run flow. */
export function ScriptSetterWorkspace(props: ScriptSetterWorkspaceProps) {
  const scope = JSON.stringify([...scriptSetterDraftScope(props.context), props.context.cacheScope.accessEpoch, getSessionScope().generation]);
  return <ScopedScriptSetterWorkspace key={scope} {...props} />;
}

function ScopedScriptSetterWorkspace(props: ScriptSetterWorkspaceProps) {
  const { client, snapshot } = useScriptSetterDraft(props.context);
  const [catalog, setCatalog] = useState<ScriptSetterCatalog | null>(null), [catalogError, setCatalogError] = useState<string | null>(null), [catalogEpoch, setCatalogEpoch] = useState(0);
  const [preview, setPreview] = useState<{ inputKey: string; value: ScriptSetterPreview } | null>(null), [previewBusy, setPreviewBusy] = useState(false);
  const [error, setError] = useState<string | null>(null), [sending, setSending] = useState(false), [acceptedRun, setAcceptedRun] = useState<string | null>(null);
  const [confirmedRun, setConfirmedRun] = useState<string | null>(null);
  const [recovering, setRecovering] = useState(false);
  const alive = useRef(true), previewEpoch = useRef(0), currentKey = scriptSetterSelectionKey(snapshot.selection), keyRef = useRef(currentKey); keyRef.current = currentKey;
  const seedRef = useRef<string | undefined>(undefined);
  useEffect(() => { alive.current = true; return () => { alive.current = false; previewEpoch.current++; }; }, []);
  useEffect(() => {
    let current = true; setCatalogError(null);
    getScriptSetterCatalog().then(result => { if (current) setCatalog(result); }, (cause) => { if (current) setCatalogError(scriptSetterErrorMessage(cause)); });
    return () => { current = false; };
  }, [catalogEpoch]);
  useEffect(() => {
    if (!props.seed || props.seed === seedRef.current || snapshot.status === 'loading') return;
    seedRef.current = props.seed;
    if (!client.getSnapshot().selection.creativeIdea) client.setSelection({ ...client.getSnapshot().selection, creativeIdea: props.seed });
  }, [props.seed, snapshot.status, client]);
  useEffect(() => { if (props.pendingRunId) setAcceptedRun(props.pendingRunId); }, [props.pendingRunId]);
  const change = (selection: ScriptSetterSelectionV2) => { previewEpoch.current++; setPreviewBusy(false); setError(null); setAcceptedRun(null); setConfirmedRun(null); client.setSelection(selection); };
  const issues = validateScriptSetterSelection(snapshot.selection, catalog ?? undefined);
  const blocked = issues.some(item => item.severity !== 'advisory');
  const canPreview = !!catalog && snapshot.localSaved && snapshot.status !== 'restricted' && !blocked;
  const previewReady = !!preview && preview.inputKey === currentKey;
  const parse = async () => {
    if (previewBusy || props.busy || sending) return;
    if (!canPreview) { setError(softPreviewSaveLabel('scriptSetter', 'notReady')); return; }
    const selection = structuredClone(snapshot.selection), inputKey = currentKey, epoch = ++previewEpoch.current;
    setPreviewBusy(true); setError(null); setAcceptedRun(null);
    try {
      const result = await props.onPreview(selection);
      if (!alive.current || epoch !== previewEpoch.current || keyRef.current !== inputKey) return;
      setPreview({ inputKey, value: result });
    } catch (cause) {
      if (alive.current && epoch === previewEpoch.current) {
        setPreview(null);
        const detail = scriptSetterErrorMessage(cause);
        const failure = softPreviewSaveLabel('scriptSetter', 'failure');
        setError(detail && detail !== failure ? `${failure} ${detail}` : failure);
      }
    }
    finally { if (alive.current && epoch === previewEpoch.current) setPreviewBusy(false); }
  };
  const submit = async () => {
    const gap = confirmGap;
    if (gap) { setError(gap); return; }
    if (!previewReady || !preview || sending || props.busy || !snapshot.localSaved || snapshot.status === 'restricted') return;
    const selection = structuredClone(snapshot.selection), submitted = preview.value;
    setSending(true); setError(null);
    try {
      const result = await props.onSubmit(selection, submitted);
      if (!alive.current) return;
      if (!result.accepted) setError(result.error || '这次写作尚未受理，设定草稿已保留。');
      else { setAcceptedRun(result.runId ?? ''); setConfirmedRun(result.runId ?? ''); }
      // No draft clearing here: acceptance is not completion and later edits have their own revision.
    } catch (cause) { if (alive.current) setError(scriptSetterErrorMessage(cause)); }
    finally { if (alive.current) setSending(false); }
  };
  const fromCast = () => {
    if (!props.context.characters.length) { setError('当前没有已核对的角色可绑定。请先保存并读取工程，或在角色设定中添加草稿人物。'); return; }
    const selection = structuredClone(client.getSnapshot().selection), bound = new Set(selection.characters.map(item => item.entityRef?.entityId));
    let added = false;
    for (const source of props.context.characters) {
      if (bound.has(source.id) || selection.characters.length >= 5) continue;
      let number = 1; while (selection.characters.some(item => item.localId === `person${number}`) || selection.world.tracks.some(item => item.id === `person${number}`)) number++;
      selection.characters.push({ localId: `person${number}`, displayName: source.title, entityRef: { entityId: source.id, revision: source.revision }, tagIds: [] });
      added = true;
    }
    if (!added) { if (props.context.characters.some(source => !bound.has(source.id))) setError('草稿人物已到五位，请先移除一位，或在角色设定中手动绑定现有角色。'); return; }
    change(selection);
  };
  useEffect(() => {
    const intent = props.castIntent;
    if (!intent || intent.scopeKey !== JSON.stringify(scriptSetterDraftScope(props.context)) || snapshot.status === 'loading') return;
    const key = JSON.stringify([intent.scopeKey, intent.key]);
    if (consumedCastIntents.has(key)) return;
    consumedCastIntents.add(key);
    fromCast();
  }, [props.castIntent?.key, props.castIntent?.scopeKey, snapshot.status]);
  const recover = async () => {
    const runId = props.pendingRunId || acceptedRun;
    if (!runId || !props.onRecover || recovering) return;
    setRecovering(true); setError(null);
    try { const result = await props.onRecover(runId); if (!alive.current) return; if (result.runId && result.runId !== runId) { setError('返回的原任务编号不一致，已保留原编号，没有重新生成。'); return; } if (!result.accepted) setError(result.error || '原写作结果仍待核对，已保留原任务编号。'); else { setAcceptedRun(runId); setConfirmedRun(runId); } }
    catch (cause) { if (alive.current) setError(scriptSetterErrorMessage(cause)); }
    finally { if (alive.current) setRecovering(false); }
  };
  if (!catalog) return <ScriptSetterWaiting onClose={props.onClose}>{catalogError ? <><p role="alert">{catalogError}</p><button type="button" onClick={() => setCatalogEpoch(current => current + 1)}>重新读取设定目录</button></> : <><p role="status">正在读取设定目录和私有草稿</p><div className="script-setter-loading-lines" aria-hidden="true"><i /><i /><i /></div></>}</ScriptSetterWaiting>;
  // R-1029-05 D4-01：确认按钮的禁用与提交前置同源，并常驻缺哪一步的说明。
  const confirmGap = (() => {
    if (acceptedRun !== null) return confirmedRun === acceptedRun
      ? '写作已受理，无需再次提交。'
      : '原写作结果仍待核对，请先核对原任务编号，不要重复提交。';
    const confirmFollow = scriptSetterConfirmFollowup({ previewBusy, hasPreview: !!preview, previewReady });
    if (confirmFollow === 'loading') return softPreviewFollowupLabel('scriptSetter', 'loading');
    if (confirmFollow === 'stale') return softPreviewFollowupLabel('scriptSetter', 'stale');
    if (confirmFollow === 'needParse') return '先点「解析预览」，核对设定后再写一场分镜。';
    if (sending || props.busy) return '上一次写作仍在进行。';
    if (!snapshot.localSaved) return '本机草稿保存未确认，请保留页面稍候再试。';
    if (snapshot.status === 'restricted') return '设定草稿权限待核对。';
    return null;
  })();
  const previewFollow = scriptSetterPreviewFollowup({ previewBusy, hasPreview: !!preview, previewReady, constraintCount: preview?.value.constraints.length ?? 0 });
  return <ScriptSetter catalog={catalog} selection={snapshot.selection} sources={props.context.characters} onChange={change} onClose={() => { setPreview(null); props.onClose(); }} onPreview={() => { void parse(); }} onSubmit={() => { void submit(); }} busy={props.busy || sending} previewBusy={previewBusy} previewReady={previewReady && acceptedRun === null} canPreview={canPreview} issues={issues} error={error} confirmBlockedReason={confirmGap} onWrite={props.onWrite} onFromCast={fromCast} canDictate={props.canDictate} onSpoken={text => { const old = snapshot.selection.creativeIdea ?? ''; const next = `${old}${old ? '\n' : ''}${text}`; if (Array.from(next).length > 2000) { setError('补充故事最多2000字，语音未写入，原输入已保留。'); return; } change({ ...snapshot.selection, creativeIdea: next }); }}
    status={<><p role="status" aria-live="polite">{statusText[snapshot.status]}{!snapshot.localSaved ? ' · 本机保存未确认，请保留页面' : ''}</p>{snapshot.error && <p className="script-setter-inline-issue" role="alert">{snapshot.error}</p>}{['error', 'uncertain', 'restricted'].includes(snapshot.status) && <><p className="script-setter-inline-issue">原稿和本机填写均保留。重新核对只读取原记录与当前权限，不重新生成或采用。</p><button type="button" disabled={sending || recovering} onClick={() => { void client.refresh(); }}>重新核对原草稿与权限</button></>}{snapshot.conflict && <div><button type="button" onClick={client.chooseLocal}>继续本机版本，并保留另一份</button><button type="button" onClick={client.chooseRemote}>读取服务器版本，并保留本机稿</button></div>}{snapshot.alternatives.length > 0 && <details><summary>另有 {snapshot.alternatives.length} 份窗口草稿</summary>{snapshot.alternatives.map(item => <p key={item.id}>{new Date(item.updatedAt).toLocaleString()} · {item.value.selection.creativeIdea?.slice(0, 40) || '设定草稿'} <button type="button" onClick={() => client.restore(item.id)}>恢复这份草稿</button></p>)}</details>}{(props.pendingRunId || acceptedRun) && props.onRecover && <button type="button" disabled={recovering} onClick={() => { void recover(); }}>{recovering ? '正在核对原写作结果' : '核对原写作结果'}</button>}{acceptedRun !== null && <div data-run-id={acceptedRun}><p role="status">{confirmedRun === acceptedRun ? '写作已受理，可在文字创作记录查看。设定草稿仍保留。' : '已恢复原任务编号，请先核对原写作结果。设定草稿仍保留。'}</p>{acceptedRun && <details><summary>核对原任务编号</summary><code>{acceptedRun}</code></details>}</div>}</>}
    preview={previewFollow === 'loading' ? <p className="script-setter-inline-issue" role="status">{softPreviewFollowupLabel('scriptSetter', 'loading')}</p> : previewFollow === 'empty' ? <p className="script-setter-inline-issue" role="status">{softPreviewSaveLabel('scriptSetter', 'empty')}</p> : previewFollow === 'success' && preview ? <section className="script-setter-preview-result" aria-label="设定解析结果"><b>{softPreviewSaveLabel('scriptSetter', 'success')}</b><p>共 {preview.value.constraints.length} 条约束。更改任何设定后需重新解析。尚未写入分镜。</p><details><summary>查看约束与作用范围</summary><ul>{preview.value.constraints.map((constraint, index) => { const view = constraintView(constraint, preview.value.selection, catalog); return <li key={`${constraint.id}:${index}`} data-constraint-id={constraint.id}><b>{view.title}</b><span> · {view.scope} · {view.status}</span><p>{view.rule}</p></li>; })}</ul></details></section> : previewFollow === 'stale' ? <p role="status">{softPreviewFollowupLabel('scriptSetter', 'stale')}</p> : null} />;
}
