"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useSession } from "@/components/auth-gate";
import type { Project } from "@/lib/studio";
import { FunctionHelp } from "@/components/function-help";
import { adoptWorkspaceAnchorTake, anchorAcceptsAsset, anchorReferenceScopeAllowed, collectWorkspaceAnchors, createWorkspaceAnchor, inspectAnchorOperation, listAnchorOperations, readAnchorSnapshot, resolveWorkspaceAnchorSelection, reuseWorkspaceAnchorMedia, safeAnchorError, updateWorkspaceAnchor, uploadWorkspaceAnchor, type AnchorContext, type AnchorKind, type AnchorSnapshot, type AnchorOperation, type WorkspaceAnchor } from "@/lib/orafo/workspace-anchors";
import { readAnchorReferences, referenceStatusLabel, removeAnchorReference, removeShotPropReference, saveAnchorReference, shotPropReferenceRows, type ReferenceState } from "@/lib/orafo/reference-bindings";
import { adoptVoiceSample, cancelVoiceAudition, createVoiceVersion, initializeVoiceProfile, readVoiceProfile, saveVoiceSample, startVoiceAudition, type VoiceState } from "@/lib/orafo/voice-profiles";
import { NovelEpisodePropSources } from "./novel-episode-props";
import "./workspace-anchors.css";

export type WorkspaceAnchorsProps = { project: Project; selectedId: string; initialTargetId?: string; branchId: string; onBeforeMutation?: () => Promise<unknown>; onRefresh?: () => Promise<void>; onFocus: (id: string) => void };
type Perform = (message: string, action: () => Promise<unknown>) => Promise<void>;
const LABELS = { prop: "道具", pose: "站位图", voice: "声线参考" };

export function WorkspaceAnchors(props: WorkspaceAnchorsProps) {
  const { session } = useSession();
  const ctx = useMemo<AnchorContext>(() => ({ session, projectId: props.project.id, branchId: props.branchId, onBeforeMutation: props.onBeforeMutation }), [session, props.project.id, props.branchId, props.onBeforeMutation]);
  const [snapshot, setSnapshot] = useState<AnchorSnapshot | null>(null);
  const [references, setReferences] = useState<ReferenceState>({ bindings: [], resolved: [], unavailable: false });
  const [chosenId, setChosenId] = useState("");
  const requestedSelection = useRef<string | null>(null);
  const previousAnchor = useRef<WorkspaceAnchor | null>(null);
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [epoch, setEpoch] = useState(0);
  const [operations, setOperations] = useState<AnchorOperation[]>([]);
  const [kind, setKind] = useState<AnchorKind>("prop");
  const [title, setTitle] = useState("");
  const [content, setContent] = useState("");
  const reload = useCallback(async () => {
    const current = await readAnchorSnapshot(ctx);
    const refs = await readAnchorReferences(ctx, current);
    setSnapshot(current); setReferences(refs); setEpoch(value => value + 1); setOperations(listAnchorOperations(ctx).slice().reverse());
  }, [ctx]);
  useEffect(() => { let alive = true; readAnchorSnapshot(ctx).then(async current => { const refs = await readAnchorReferences(ctx, current); if (alive) { setSnapshot(current); setReferences(refs); } }).catch(() => { if (alive) setError("创作参考暂时取不到，请刷新后重试。"); }); return () => { alive = false; }; }, [ctx]);
  const anchors = snapshot ? collectWorkspaceAnchors(snapshot) : [];
  useEffect(() => {
    if (!snapshot || requestedSelection.current === props.selectedId) return;
    requestedSelection.current = props.selectedId;
    if (anchors.some(anchor => anchor.id === props.selectedId) || !snapshot.entities.some(entity => entity.id === props.selectedId)) setChosenId(props.selectedId);
    else if (!chosenId) setChosenId(anchors[0]?.id ?? "");
  }, [props.selectedId, snapshot, anchors, chosenId]);
  const selection = resolveWorkspaceAnchorSelection(anchors, chosenId, previousAnchor.current);
  const anchor = selection.anchor;
  if (anchor) previousAnchor.current = anchor;
  const targetId = props.initialTargetId || props.selectedId;
  const targetShot = snapshot?.entities.find(entity => entity.id === targetId && entity.type === "shot");
  const shotBindings = snapshot && targetShot ? shotPropReferenceRows(snapshot, references.bindings, targetShot.id) : [];
  useEffect(() => { setOperations(listAnchorOperations(ctx).slice().reverse()); }, [ctx]);
  const perform: Perform = async (message, action) => {
    if (busyRef.current) return;
    busyRef.current = true;
    setBusy(true); setNotice(""); setError("");
    try { const result = await action(); await props.onRefresh?.(); await reload(); setNotice(result && typeof result === "object" && "notice" in result && typeof result.notice === "string" ? result.notice : message); }
    catch (cause) { setError(safeAnchorError(cause).message); try { await reload(); } catch { /* Keep the current draft and operation identity. */ } }
    finally { setOperations(listAnchorOperations(ctx).slice().reverse()); busyRef.current = false; setBusy(false); }
  };
  return <section className="workspace-anchors" aria-label="创作参考">
    <header className="anchors-head"><div><h2>创作参考</h2><p>保存真实道具、站位参考图和声音资料，并明确引用的版本。</p></div><FunctionHelp topic="references" compact /><button type="button" disabled={busy} onClick={() => void perform("资料已刷新", reload)}>刷新资料</button></header>
    {error && <p className="anchors-error" role="alert">{error}</p>}{notice && <p className="anchors-notice" role="status">{notice}</p>}
    <NovelEpisodePropSources ctx={ctx} anchors={anchors} busy={busy} epoch={epoch} perform={perform} onSelect={setChosenId} />
    {targetShot && <section className="anchor-bindings" aria-label="本镜道具参考"><h3>{targetShot.title} · 道具参考</h3><details className="anchors-tip"><summary>本镜道具引用说明</summary><p className="anchors-hint">选择道具、采用真实图片，再确认固定引用。只有本镜已确认的固定道具图片会用于准备；这不代表道具画面已通过视觉审校。改版或未确认的引用需先核对。</p></details>{shotBindings.length ? shotBindings.map(({ binding, sourceTitle, sourceExists, takeId, assetId, sha256 }) => { return <article key={binding.id}><strong>{sourceTitle}</strong><span>{referenceStatusLabel(binding, references)}</span><p style={{ overflowWrap: "anywhere" }}>{binding.spec.role === "object" && binding.spec.versionPolicy === "fixed" && binding.spec.status === "confirmed" ? "已确认固定道具参考" : "尚不满足本镜制作引用条件"} · 原素材版本 {takeId || "未固定"}</p>{assetId && <p style={{ overflowWrap: "anywhere" }}>固定原件 {assetId}<br />SHA-256 {sha256 || "校验值缺失"}</p>}{!sourceExists && binding.spec.status !== "removed" && <p className="anchors-error">原道具来源已移除，无法用于本镜准备；请核对并解除失效引用。</p>}<button type="button" disabled={busy || !sourceExists} onClick={() => setChosenId(binding.spec.sourceEntityId)}>核对道具 {sourceTitle}</button>{binding.spec.status !== "removed" && <button type="button" disabled={busy} onClick={() => void perform("已解除本镜道具引用，原素材保留", () => removeShotPropReference(ctx, targetShot.id, binding.id, binding.revision))}>解除本镜引用 {sourceTitle}</button>}</article>; }) : <p className="anchors-hint">本镜尚未保存道具引用。下方选择已有道具，或建立一个道具对象。</p>}</section>}
    <details className="anchors-create"><summary>新建创作参考</summary><form onSubmit={event => { event.preventDefault(); void perform("参考对象已建立", async () => { const id = await createWorkspaceAnchor(ctx, { kind, title, content }); setChosenId(id); setTitle(""); setContent(""); }); }}><fieldset disabled={busy}><label>类型<select value={kind} onChange={event => setKind(event.target.value as AnchorKind)}>{Object.entries(LABELS).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label><label>名称<input aria-label="新参考名称" value={title} maxLength={80} onChange={event => setTitle(event.target.value)} /></label><label>说明<textarea aria-label="新参考说明" value={content} maxLength={24000} onChange={event => setContent(event.target.value)} /></label><details className="anchors-tip"><summary>新建参考说明</summary><p className="anchors-hint">站位图保存图片与说明；声线参考保存音频与系统声线配置，不会克隆上传的声音。</p></details><button type="submit" disabled={!title.trim()}>建立参考对象</button></fieldset></form></details>
    {selection.missing && <p className="anchors-error" role="alert">已选参考来源不可用，保留原对象身份与未保存草稿。不会自动改用其他道具；请主动选择其他对象后再编辑。</p>}
    {anchors.length > 0 || anchor ? <><nav className="anchors-list" aria-label="参考对象">{anchors.map(item => <button type="button" key={item.id} aria-pressed={item.id === anchor?.id} disabled={busy} onClick={() => setChosenId(item.id)}><small>{LABELS[item.kind]}</small><strong>{item.title}</strong><span>{item.takes.some(take => take.selected) ? "有已采用素材" : "尚未采用素材"}</span></button>)}</nav>{anchor && snapshot && <>
      <AnchorEditor key={anchor.id} anchor={anchor} ctx={ctx} snapshot={snapshot} busy={busy || selection.missing} perform={perform} onFocus={props.onFocus} />
      {anchor.kind === "voice" && <VoiceEditor key={`voice:${anchor.id}`} anchor={anchor} ctx={ctx} busy={busy || selection.missing} perform={perform} epoch={epoch} />}
      <ReferenceEditor key={`ref:${anchor.id}:${targetId}`} anchor={anchor} snapshot={snapshot} ctx={ctx} state={references} initialTarget={targetId} busy={busy || selection.missing} perform={perform} onFocus={props.onFocus} />
    </>}</> : <p className="anchors-empty">还没有道具、站位图或声线参考。新建对象后，可以上传或选择当前项目的真实素材。</p>}
    {operations.length > 0 && <details className="anchor-operations"><summary>参考操作记录 · {operations.length}</summary><details className="anchors-tip"><summary>操作记录说明</summary><p className="anchors-hint">未知结果只查询原操作，不会自动重发。记录保存在当前浏览器与账户下。</p></details>{operations.map(operation => <article key={operation.id}><span>{({ submitting: "提交中", accepted: "已收到回执", unknown: "结果待核对", rejected: "未完成", running: "试听处理中", confirmed: "已核对" })[operation.state]}</span><small>{operation.type === "voice.audition" ? "声音试听" : operation.kind === "upload" ? "上传素材" : operation.type.startsWith("reference.") ? "版本引用" : operation.type.startsWith("speech.") ? "声线配置" : "参考资料"} · {operation.id.slice(0, 8)}</small><button type="button" disabled={busy} onClick={() => void perform("原操作已查询", async () => ({ notice: await inspectAnchorOperation(ctx, operation) }))}>查询原操作</button>{operation.kind === "voice-run" && ["submitting", "unknown", "running"].includes(operation.state) && <button type="button" disabled={busy} onClick={() => void perform("已请求取消，请查询原试听状态", () => cancelVoiceAudition(ctx, operation))}>取消试听</button>}</article>)}</details>}
  </section>;
}

function AnchorEditor({ anchor, ctx, snapshot, busy, perform, onFocus }: { anchor: WorkspaceAnchor; ctx: AnchorContext; snapshot: AnchorSnapshot; busy: boolean; perform: Perform; onFocus: (id: string) => void }) {
  const [title, setTitle] = useState(anchor.title);
  const [content, setContent] = useState(anchor.content);
  const [revision, setRevision] = useState(anchor.revision);
  const [dirty, setDirty] = useState(false);
  const [sourceTakeId, setSourceTakeId] = useState("");
  useEffect(() => { if (!dirty) { setTitle(anchor.title); setContent(anchor.content); setRevision(anchor.revision); } }, [anchor.title, anchor.content, anchor.revision, dirty]);
  const choices = snapshot.takes.filter(take => take.status !== "rejected" && take.entityId !== anchor.id).flatMap(take => { const asset = snapshot.assets.find(asset => asset.id === take.assetId); const source = snapshot.entities.find(entity => entity.id === take.entityId); return source && asset && (asset as { projectId?: string }).projectId === ctx.projectId && anchorAcceptsAsset("prop", asset) && /^[a-f0-9]{64}$/i.test(asset.sha256 ?? "") ? [{ take, asset, source }] : []; });
  return <section className="anchor-editor" aria-label={`${LABELS[anchor.kind]}资料`}><header><h3>{anchor.title}</h3><button type="button" onClick={() => onFocus(anchor.id)}>定位画布</button></header><form onSubmit={event => { event.preventDefault(); void perform("参考说明已保存", async () => { await updateWorkspaceAnchor(ctx, anchor.id, { title, content, revision }); setDirty(false); }); }}><fieldset disabled={busy}><label>名称<input value={title} maxLength={80} onChange={event => { setTitle(event.target.value); setDirty(true); }} /></label><label>{anchor.kind === "pose" ? "站位图说明" : "参考说明"}<textarea value={content} maxLength={24000} onChange={event => { setContent(event.target.value); setDirty(true); }} /></label>{revision !== anchor.revision && dirty && <p className="anchors-error">保存版本已变化，你的草稿仍在。请复制草稿并核对当前资料后继续。</p>}<button type="submit" disabled={!dirty || !title.trim()}>保存说明</button></fieldset></form>
    <div className="anchor-media-actions"><label className="anchor-upload">上传{anchor.kind === "voice" ? "音频" : "图片"}<input aria-label="上传参考素材" type="file" disabled={busy} accept={anchor.kind === "voice" ? "audio/*" : "image/png,image/jpeg"} onChange={event => { const file = event.target.files?.[0]; event.target.value = ""; if (file) void perform("素材已上传为候选，请核对后采用", () => uploadWorkspaceAnchor(ctx, anchor.id, file, file.name)); }} /></label>{anchor.kind === "prop" && <><label>从当前项目选择原素材<select aria-label="选择已有参考素材" value={sourceTakeId} disabled={busy} onChange={event => setSourceTakeId(event.target.value)}><option value="">选择有原候选的图片</option>{choices.map(({ take, asset, source }) => <option key={take.id} value={take.id}>{source.title} · {asset.name || asset.id.slice(0, 8)} · {take.selected ? "已采用来源" : "来源候选"} · {take.id.slice(0, 8)}</option>)}</select></label><button type="button" disabled={busy || !sourceTakeId} onClick={() => void perform("已关联同一原件为本道具候选，请核对后采用", () => reuseWorkspaceAnchorMedia(ctx, anchor.id, sourceTakeId))}>关联为道具候选</button></>}</div>
    <div className="anchor-media-grid">{anchor.takes.map(take => <article key={take.id}>{anchor.kind === "voice" ? <audio controls preload="none" src={take.url} /> : <img src={take.url} alt={`${anchor.title}候选`} loading="lazy" />}<p>{take.asset.name || anchor.title}</p><small>{take.asset.width && take.asset.height ? `${take.asset.width} × ${take.asset.height}` : take.asset.durationMs ? `${(take.asset.durationMs / 1000).toFixed(1)}秒` : "媒体信息尚未记录"}</small><small style={{ overflowWrap: "anywhere" }}>原件 {take.asset.id} · 候选 {take.id}{take.asset.sha256 && <> · SHA-256 {take.asset.sha256}</>}</small><button type="button" disabled={busy || take.selected} onClick={() => void perform("已采用为当前参考素材", () => adoptWorkspaceAnchorTake(ctx, anchor.id, take.id))}>{take.selected ? "已采用参考素材" : "采用为参考素材"}</button></article>)}</div>{!anchor.takes.length && <p className="anchors-hint">对象已保存，尚无匹配的媒体候选。创建对象与获得可用素材是两个步骤。</p>}
  </section>;
}

function ReferenceEditor({ anchor, snapshot, ctx, state, initialTarget, busy, perform, onFocus }: { anchor: WorkspaceAnchor; snapshot: AnchorSnapshot; ctx: AnchorContext; state: ReferenceState; initialTarget: string; busy: boolean; perform: Perform; onFocus: (id: string) => void }) {
  const [targetId, setTargetId] = useState(initialTarget === anchor.id ? "" : initialTarget);
  const [role, setRole] = useState<"object" | "composition" | "audio" | "text">(({ prop: "object", pose: "composition", voice: "audio" } as const)[anchor.kind]);
  const [policy, setPolicy] = useState<"fixed" | "current">("fixed");
  const [name, setName] = useState(anchor.title);
  const [explanation, setExplanation] = useState("");
  const [editingId, setEditingId] = useState<string | undefined>();
  const [editingRevision, setEditingRevision] = useState<number | undefined>();
  const [sourceRevision, setSourceRevision] = useState(anchor.revision);
  const [dirty, setDirty] = useState(false);
  useEffect(() => { if (!dirty && !editingId) setSourceRevision(anchor.revision); }, [anchor.revision, dirty, editingId]);
  const media = anchor.takes.find(take => take.selected);
  const sourceProjectId = (media?.asset as { projectId?: string } | undefined)?.projectId;
  const foreign = !!sourceProjectId && sourceProjectId !== ctx.projectId;
  const scopeAllowed = anchorReferenceScopeAllowed(ctx.projectId, sourceProjectId, snapshot.entities.find(entity => entity.id === targetId)?.type, role, policy);
  const bindings = state.bindings.filter(binding => binding.spec.sourceEntityId === anchor.id);
  const targets = snapshot.entities.filter(entity => entity.id !== anchor.id);
  return <section className="anchor-reference-editor" aria-label="版本引用"><h3>版本引用</h3><details className="anchors-tip"><summary>版本引用说明</summary><p className="anchors-hint">这里保存道具、站位图和音频的版本化制作引用。当前生成通道若不支持引用类型，会明确拒绝执行，目标节点的文字任务也可能因此被拒绝。解析有效只代表来源可用，不表示系统已看过画面、听过音频或将其用于生成。</p></details>{foreign && <details className="anchors-tip"><summary>跨工程原件说明</summary><p className="anchors-hint">原著跨工程原件仅用于本集具体镜头的固定道具画面引用。请选择镜头、道具画面和固定版本；不会保存为全项目或跟随当前版本的引用。</p></details>}{state.unavailable && <p className="anchors-error">解析状态暂时取不到，已保存的引用仍保留。</p>}<form onSubmit={event => { event.preventDefault(); if (!scopeAllowed) return; void perform(editingId ? "版本引用已更新" : "版本引用已保存", async () => { await saveAnchorReference(ctx, { sourceId: anchor.id, sourceRevision, targetId, role, policy, name, explanation, takeId: media?.id, bindingId: editingId, bindingRevision: editingRevision }); setEditingId(undefined); setEditingRevision(undefined); setDirty(false); }); }} onChange={() => setDirty(true)}><fieldset disabled={busy}><label>引用到<select aria-label="参考目标节点" value={targetId} onChange={event => setTargetId(event.target.value)}><option value="">选择已保存的目标节点</option>{targets.map(entity => <option key={entity.id} value={entity.id} disabled={foreign && entity.type !== "shot"}>{entity.title}</option>)}</select></label><label>用途<select value={role} onChange={event => setRole(event.target.value as typeof role)}><option value={({ prop: "object", pose: "composition", voice: "audio" } as const)[anchor.kind]}>{anchor.kind === "prop" ? "道具画面" : anchor.kind === "pose" ? "站位与构图" : "音频参考"}</option>{anchor.kind !== "voice" && <option value="text" disabled={foreign}>文字说明</option>}</select></label><label>版本策略<select value={policy} onChange={event => setPolicy(event.target.value as typeof policy)}><option value="fixed">固定本次核对的版本</option><option value="current" disabled={foreign}>跟随来源当前采用版本</option></select></label><label>引用名称<input value={name} maxLength={100} onChange={event => setName(event.target.value)} /></label><label>用途说明<textarea value={explanation} maxLength={4000} onChange={event => setExplanation(event.target.value)} /></label><p className="anchors-hint">{role === "text" ? "将引用当前已保存的文字说明。" : media ? `将引用已采用素材：${media.asset.name || anchor.title}` : "先核对并采用一份参考素材，才可建立媒体引用。"}</p>{sourceRevision !== anchor.revision && <p className="anchors-error">来源在编辑期间已变化。请核对当前已保存说明和采用素材，再继续。<button type="button" onClick={() => setSourceRevision(anchor.revision)}>已核对当前来源</button></p>}<button type="submit" disabled={!scopeAllowed || sourceRevision !== anchor.revision || !targetId || !name.trim() || role !== "text" && !media}>{editingId ? "确认更新此引用" : "确认保存引用"}</button>{editingId && <button type="button" onClick={() => { setEditingId(undefined); setEditingRevision(undefined); }}>取消编辑引用</button>}</fieldset></form>
    <div className="anchor-bindings">{bindings.map(binding => { const target = snapshot.entities.find(entity => entity.id === binding.spec.targetEntityId); const resolved = state.resolved.find(item => item.bindingId === binding.id); return <article key={binding.id}><strong>{binding.spec.name}</strong><span>{referenceStatusLabel(binding, state)}</span><p>{binding.spec.versionPolicy === "fixed" ? "固定版本" : "跟随当前版本"} · 来源修订 {binding.spec.sourceRevision} · {target?.title || "目标已移除"}</p>{resolved?.source?.takeId && <small>素材版本 {resolved.source.takeId.slice(0, 8)}</small>}<div><button type="button" disabled={!target} onClick={() => target && onFocus(target.id)}>定位目标</button>{binding.spec.status !== "removed" && <><button type="button" disabled={busy} onClick={() => { setEditingId(binding.id); setEditingRevision(binding.revision); setSourceRevision(anchor.revision); setDirty(true); setTargetId(binding.spec.targetEntityId ?? ""); setRole(binding.spec.role as typeof role); setPolicy(binding.spec.versionPolicy); setName(binding.spec.name); setExplanation(binding.spec.explanation); }}>核对并编辑引用</button><button type="button" disabled={busy} onClick={() => void perform("引用已解除，原素材保留", () => removeAnchorReference(ctx, anchor.id, binding.id, binding.revision))}>解除引用</button></>}</div></article>; })}</div>
  </section>;
}

function VoiceEditor({ anchor, ctx, busy, perform, epoch }: { anchor: WorkspaceAnchor; ctx: AnchorContext; busy: boolean; perform: Perform; epoch: number }) {
  const [state, setState] = useState<VoiceState | null>(null);
  const [loadError, setLoadError] = useState(false);
  const [configName, setConfigName] = useState(anchor.title);
  const [systemVoice, setSystemVoice] = useState("");
  const [roleId, setRoleId] = useState("");
  const [versionId, setVersionId] = useState("");
  const [segmentId, setSegmentId] = useState("");
  const [text, setText] = useState("");
  const [draftRevision, setDraftRevision] = useState<number | null>(null);
  const [dirty, setDirty] = useState(false);
  useEffect(() => { if (!dirty) setDraftRevision(state?.speechDocument?.revision ?? null); }, [state, dirty]);
  useEffect(() => { let alive = true; readVoiceProfile(ctx, anchor.id).then(value => { if (alive) { setState(value); setLoadError(false); setSystemVoice(previous => value.catalog.voices.includes(previous) ? previous : value.catalog.defaultVoice && value.catalog.voices.includes(value.catalog.defaultVoice) ? value.catalog.defaultVoice : value.catalog.voices[0] ?? ""); } }).catch(() => { if (alive) setLoadError(true); }); return () => { alive = false; }; }, [ctx, anchor.id, epoch]);
  if (loadError) return <p className="anchors-error">声线配置暂时取不到，请刷新资料后重试。</p>;
  if (!state) return <p className="anchors-hint">正在读取真实声线目录…</p>;
  const doc = state.speechDocument;
  const segment = doc?.document.segments.find(segment => segment.id === segmentId);
  const sampleDirty = !segment || text !== segment.text || versionId !== segment.voiceVersionId;
  const staleDraft = dirty && draftRevision !== doc?.revision;
  const active = listAnchorOperations(ctx).some(operation => operation.kind === "voice-run" && operation.targetId === anchor.id && ["submitting", "unknown", "running"].includes(operation.state));
  const digest = state.segmentStates?.find(item => item.id === segmentId)?.digest;
  return <section className="anchor-voice-editor" aria-label="系统声线配置"><h3>系统声线配置与短试听</h3><details className="anchors-tip"><summary>系统声线说明</summary><p className="anchors-hint">这里选择供应商实际提供的系统声线，配置版本保存后不可改写。上传的音频只作参考，不会克隆为系统声线。</p></details>{!state.catalog.available && <p className="anchors-error">当前逐句声线尚未配置。可以保存参考说明与上传音频；配置可用后再建立声线版本和试听。</p>}{!doc ? <button type="button" disabled={busy} onClick={() => void perform("逐句文档已建立", () => initializeVoiceProfile(ctx, anchor.id))}>建立逐句声线文档</button> : <>
    <form onSubmit={event => { event.preventDefault(); void perform("已保存新的声线配置版本", async () => { const id = await createVoiceVersion(ctx, anchor.id, { revision: doc.revision, name: configName, voice: systemVoice, language: "Chinese", ...(roleId ? { roleId } : {}) }); setVersionId(id); }); }}><fieldset disabled={busy || !state.catalog.available}><label>配置名<input value={configName} maxLength={100} onChange={event => setConfigName(event.target.value)} /></label><label>声音角色<select value={roleId} onChange={event => setRoleId(event.target.value)}><option value="">新声音角色</option>{Array.from(new Map(doc.document.voices.map(voice => [voice.roleId, voice])).values()).map(voice => <option key={voice.roleId} value={voice.roleId}>{voice.name}</option>)}</select></label><label>实际系统声线<select aria-label="实际系统声线" value={systemVoice} onChange={event => setSystemVoice(event.target.value)}>{state.catalog.voices.map(voice => <option value={voice} key={voice}>{voice}</option>)}</select></label><p className="anchors-hint">{state.catalog.provider} · {state.catalog.model} · 中文</p><button type="submit" disabled={!systemVoice || !configName.trim()}>保存为新声线版本</button></fieldset></form>
    <ul className="anchor-voice-versions">{doc.document.voices.map(voice => <li key={voice.id}>{voice.name} · v{voice.version} · {voice.voice} · {voice.language}</li>)}</ul>
    <form onSubmit={event => { event.preventDefault(); void perform("试听句文已保存", async () => { const id = await saveVoiceSample(ctx, anchor.id, { revision: draftRevision ?? doc.revision, ...(segmentId ? { segmentId } : {}), voiceVersionId: versionId, text }); setSegmentId(id); setDirty(false); }); }}><fieldset disabled={busy}><label>已保存的句段<select aria-label="试听句段" value={segmentId} onChange={event => { const selected = doc.document.segments.find(item => item.id === event.target.value); setSegmentId(selected?.id ?? ""); setText(selected?.text ?? ""); setDraftRevision(doc.revision); setDirty(false); if (selected) setVersionId(selected.voiceVersionId); }}><option value="">新试听句段</option>{doc.document.segments.map(item => <option value={item.id} key={item.id}>{item.text.slice(0, 35)}</option>)}</select></label><label>采用的声线配置<select aria-label="试听声线版本" value={versionId} onChange={event => { setVersionId(event.target.value); setDirty(true); }}><option value="">选择已保存版本</option>{doc.document.voices.map(voice => <option value={voice.id} key={voice.id}>{voice.name} · v{voice.version} · {voice.voice}</option>)}</select></label><label>试听文字<textarea aria-label="试听文字" value={text} maxLength={1200} onChange={event => { setText(event.target.value); setDirty(true); }} /></label><details className="anchors-tip"><summary>试听说明</summary><p className="anchors-hint">每次仅制作当前已保存句段的一份声音，最多600字。先保存，再明确开始试听。</p></details>{staleDraft && <p className="anchors-error">文档在编辑期间已更新。当前保存句文：{segment?.text || "未保存此句段"}<button type="button" onClick={() => setDraftRevision(doc.revision)}>已核对当前句文，保留草稿继续</button></p>}<button type="submit" disabled={staleDraft || !versionId || !text.trim() || !!segment?.locked}>保存试听文字</button><button type="button" disabled={!state.catalog.available || sampleDirty || !!segment?.locked || !!segment?.readingNeedsConfirmation || active} onClick={() => segment && void perform("试听已提交，可在参考操作记录查询原任务", () => startVoiceAudition(ctx, anchor.id, segment.id, doc.revision))}>开始本句试听</button></fieldset></form>
    <div className="anchor-media-grid">{state.candidates.map(candidate => { const current = !!segment && candidate.provenance?.speechDocumentId === doc.id && candidate.provenance?.speechSegmentId === segment.id && candidate.provenance?.speechDigest === digest; const adopted = current && segment.selectedTakeId === candidate.id && !segment.selectionNeedsReview; return <article key={candidate.id}><audio controls preload="none" src={`/api/v1/assets/${candidate.assetId}/file`} /><small>{candidate.durationMs > 0 ? `${(candidate.durationMs / 1000).toFixed(1)}秒` : "时长尚未记录"} · {current ? "匹配当前保存句文与声线" : "其他句文或旧版本，仅供试听"}</small><button type="button" disabled={busy || !current || adopted || sampleDirty} onClick={() => segment && void perform("已采用为本句音频，参考原件选择与画面未改动", () => adoptVoiceSample(ctx, anchor.id, segment.id, candidate.id, doc.revision))}>{adopted ? "本句已采用" : "采用为本句音频"}</button></article>; })}</div>
  </>}</section>;
}
