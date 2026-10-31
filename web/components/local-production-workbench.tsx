import { useEffect, useMemo, useRef, useState } from 'react';
import { useSession } from '@/components/auth-gate';
import { EditorDraftStatus } from '@/components/editor-draft-status';
import { executionState } from '@/components/assistant/execution-workbench';
import { cacheScopeNamespace, type CacheScope } from '@/lib/orafo/cache/scope';
import { getSessionScope, onSessionScope } from '@/lib/orafo/session-scope';
import { shownError } from '@/lib/orafo/shown-error';
import { useExecutionFormDraft } from '@/lib/orafo/use-execution-form-draft';
import { LOCAL_PRODUCTION_NOTICE, LocalProductionClient, localSources, localTextSources, type LocalInspection, type LocalOperationResult, type LocalPending, type LocalProject, type LocalTaskPin, type LocalTaskView } from '@/lib/orafo/local-production';
import { assessLocalProductionAcceptance, artifactObjectiveCheckDataProps } from '@/lib/orafo/artifact-objective-check-honesty';
import {
  gateAcceptanceWithEvidenceConsistency,
  productionReceiptEvidenceSourceDataProps,
  productionReceiptFromLocalArtifact,
  type P1FReviewEvidenceSource,
} from '@/lib/orafo/production-receipt-evidence-source-honesty';
import {
  assessReviewVsProductionAxes,
  reviewVsProductionStatusDataProps,
} from '@/lib/orafo/review-vs-production-status-honesty';
import type { Snapshot } from '@/lib/orafo/types';
import './local-production-workbench.css';

export type LocalProductionSelection = { id: string; task: LocalTaskPin };
type Props = { verified: CacheScope; project: LocalProject; snapshot?: Snapshot; canWrite: boolean; visible: boolean; selection?: LocalProductionSelection; onClose: () => void; beforeStart?: () => Promise<void>; onChanged: () => Promise<void>; /** Optional P1-F review evidence — when set, receipt↔evidence consistency gates accept (A21-N05). */ reviewEvidence?: P1FReviewEvidenceSource | null };
type Draft = { noteId: string; takeId: string; planId: string };
const empty = (): Draft => ({ noteId: '', takeId: '', planId: '' });
const parseDraft = (value: unknown): Draft | null => { if (!value || typeof value !== 'object') return null; const row = value as Draft; return ['noteId', 'takeId', 'planId'].every(key => typeof row[key as keyof Draft] === 'string' && row[key as keyof Draft].length < 100) ? { noteId: row.noteId, takeId: row.takeId, planId: row.planId } : null; };
const taskName = (view: LocalTaskView) => view.task.spec.recipe === 'text.prepare' ? '文稿整理' : '素材检查';
const problem = (cause: unknown) => shownError(cause, '原结果暂时无法核对，请保留原编号后重新读取。');

function ImagePreview({ image }: { image: Blob }) {
  const [url, setURL] = useState('');
  useEffect(() => { const next = URL.createObjectURL(image); setURL(next); return () => URL.revokeObjectURL(next); }, [image]);
  return url ? <img src={url} alt="原任务实际核对的 PNG 素材" /> : <p className="pc-muted">正在准备原图片预览。</p>;
}

/** This ordinary entry only starts/reads deterministic local tools; professional paths stay separate. */
export function LocalProductionWorkbench(props: Props) {
  const { session } = useSession(), namespace = cacheScopeNamespace(props.verified);
  const epoch = useRef(getSessionScope().generation).current, alive = useRef(true), scopeRef = useRef<CacheScope | null>(props.verified), busyRef = useRef(false), readEpoch = useRef(0);
  scopeRef.current = props.verified;
  const [blocked, setBlocked] = useState(false), [busy, setBusy] = useState(false), [error, setError] = useState(''), [notice, setNotice] = useState('');
  const [pending, setPending] = useState<LocalPending | null>(null), [inspection, setInspection] = useState<LocalInspection>(), [startConfirmed, setStartConfirmed] = useState(false), [reviewed, setReviewed] = useState<Record<string, boolean>>({});
  const client = useMemo(() => new LocalProductionClient({ getScope: () => scopeRef.current, project: props.project, csrfToken: session.csrfToken }), [namespace, props.project.projectId, props.project.branchId, session.csrfToken]);
  const form = useExecutionFormDraft(namespace, props.project, ['project-local-tools'], 'local-production', parseDraft, empty);
  const current = () => alive.current && !blocked && getSessionScope().phase === 'active' && getSessionScope().generation === epoch && getSessionScope().identity === `${props.verified.workspaceId}:${props.verified.actorId}` && session.user.id === props.verified.actorId && session.workspace.id === props.verified.workspaceId;
  const syncPending = async () => { const reading = ++readEpoch.current; try { const next = await client.pending(); if (current() && reading === readEpoch.current) setPending(next); } catch (cause) { if (current() && reading === readEpoch.current) setError(problem(cause)); } };
  useEffect(() => { alive.current = true; scopeRef.current = props.verified; return () => { alive.current = false; scopeRef.current = null; readEpoch.current++; }; }, []);
  useEffect(() => onSessionScope(next => { if (next.phase !== 'active' || next.generation !== epoch) { setBlocked(true); setInspection(undefined); setReviewed({}); setStartConfirmed(false); } }), [epoch]);
  useEffect(() => { void syncPending(); const changed = () => { void syncPending(); }; window.addEventListener('storage', changed); window.addEventListener(LOCAL_PRODUCTION_NOTICE, changed); return () => { window.removeEventListener('storage', changed); window.removeEventListener(LOCAL_PRODUCTION_NOTICE, changed); }; }, [client]);

  let sources: ReturnType<typeof localSources> | undefined;
  try { if (props.snapshot) sources = localSources(props.snapshot, form.value.noteId, form.value.takeId); } catch { /* The explicit source selections below explain the missing prerequisite. */ }
  const sourceKey = JSON.stringify(sources ?? null);
  useEffect(() => { setStartConfirmed(false); }, [sourceKey]);
  const perform = async (action: () => Promise<void>) => {
    if (busyRef.current || !current()) return; busyRef.current = true; setBusy(true); setError(''); setNotice('');
    try { await action(); } catch (cause) { if (current()) { setError(problem(cause)); setReviewed({}); } }
    finally { busyRef.current = false; if (current()) { setBusy(false); void syncPending(); } }
  };
  const read = async (planId: string, pin?: LocalTaskPin) => {
    setInspection(undefined); setReviewed({}); const next = await client.inspect(planId, pin); if (!current()) return;
    setInspection(next); form.set('planId', planId);
  };
  const result = async (value: LocalOperationResult) => {
    if (!current()) return;
    form.set('planId', value.plan.id); setReviewed({}); setStartConfirmed(false);
    setNotice(value.status === 'created' ? value.sourceChanged ? '原计划已登记，但提交期间来源版本发生变化。请读取实际固定版本和结果，再逐项决定；没有自动重派、取消或签收。' : '两项本地工具已按原编号启动。结果交付后请读取并逐项核对，没有调用模型。' : value.status === 'received' ? '这次签收请求已登记，尚未确认应用。请读取同一原回执，没有再次提交。' : value.status === 'applied' ? '已签收这一项原候选。正式文稿和素材选择未改动。' : `原签收被拒绝，本次未签收。当前任务的代次与状态请重新读取。${value.reason || '原任务与候选保留。'}`);
    if (!value.sourceChanged) await read(value.plan.id); else setInspection(undefined);
    if (current()) await props.onChanged();
  };
  const consumed = useRef('');
  useEffect(() => { const selection = props.selection; if (!selection || selection.id === consumed.current || busyRef.current || !current()) return; void perform(async () => { consumed.current = selection.id; await read(selection.task.planId, selection.task); }); }, [props.selection?.id, busy]);

  if (blocked || !current()) return <p className="pc-muted" role="status">账号或工程范围已变化，原本地工具请求仍按原身份保留。请重新核对登录后再读取。</p>;
  const notes = props.snapshot ? localTextSources(props.snapshot) : [];
  const images = (props.snapshot?.takes ?? []).flatMap(take => { const asset = props.snapshot?.assets.find(row => row.id === take.assetId), target = props.snapshot?.entities.find(row => row.id === take.entityId); return asset?.mimeType === 'image/png' && asset.sha256 && target ? [{ take, asset, target }] : []; });
  const disabled = busy || !!pending || !props.canWrite;
  return <section className="pc-local-workbench" aria-label="文稿与素材本地工具" hidden={!props.visible && !props.selection && !pending} ref={form.root}>
    <header className="pc-section-heading"><div><h3>整理文稿与检查素材</h3><p className="pc-muted">原样打包已保存文稿，核对 PNG 的实际字节与登记信息。两项都是本地工具，不调用模型，不改写作品。</p></div>{props.selection && <button type="button" onClick={props.onClose}>收起结果</button>}</header>
    <EditorDraftStatus snapshot={form.snapshot} onRestore={id => { form.restore(id); setStartConfirmed(false); }} />
    {form.positionError && <p className="pc-error" role="alert">{form.positionError}</p>}
    {error && <p className="pc-error" role="alert">{error}</p>}{notice && <p className="pc-notice" role="status">{notice}</p>}
    {pending && <section className="pc-recovery" aria-label="本地工具原操作待核对"><div><strong>{pending.kind === 'create' ? '原启动请求待核对' : '原签收请求待核对'}</strong><p>只读取同一原编号。核对完成前不会启动或签收另一项。</p><code>{pending.id}</code></div><button type="button" disabled={busy} onClick={() => void perform(async () => { await result(await client.recover()); })}>读取本地工具原回执</button></section>}
    <details className="pc-local-compose"><summary>选择本次文稿与图片</summary>
      <div className="pc-form-grid"><label>已保存文稿<select aria-label="本地工具文稿" value={form.value.noteId} disabled={disabled} onChange={event => { form.set('noteId', event.target.value); setStartConfirmed(false); }}><option value="">选择工程里的文稿内容</option>{notes.map(note => <option key={note.id} value={note.id}>{note.title || '未命名文稿'} · v{note.revision}</option>)}</select></label>
      <label>图片候选<select aria-label="本地工具图片候选" value={form.value.takeId} disabled={disabled} onChange={event => { form.set('takeId', event.target.value); setStartConfirmed(false); }}><option value="">选择本方案真实关联的 PNG</option>{images.map(({ take, asset, target }) => <option key={take.id} value={take.id}>{target.title || '工程内容'} · {asset.name || 'PNG 图片'}{take.selected ? '（当前已选）' : '（未采用候选）'}</option>)}</select></label></div>
      {(!notes.length || !images.length) && <p className="pc-muted">需要工程中已保存的文稿和真实 PNG 候选。这里不会创建示例素材或把图片伪造关联到文稿。</p>}
      <p className="pc-muted">可使用“添加文本节点”保存的纯文本。结构化剧本和会话信封仍从原文稿入口处理，不把整包 JSON 当成文稿。</p>
      {sources && <p className="pc-muted">文稿 v{sources.noteRevision}；图片所在内容 v{sources.imageTargetRevision}。服务端会在启动事务中固定实际版本，结果页会显示固定来源。</p>}
      <label className="pc-local-check"><input type="checkbox" aria-label="确认启动两项本地工具" checked={startConfirmed} disabled={disabled || !sources} onChange={event => setStartConfirmed(event.target.checked)} /><span>已核对文稿与图片，启动文稿整理和素材检查两项本地任务。</span></label>
      <button type="button" className="pc-primary" disabled={disabled || !sources || !startConfirmed} onClick={() => void perform(async () => { if (!sources || !startConfirmed) return; const selected = sources; await props.beforeStart?.(); if (!current()) return; await result(await client.start(selected)); })}>开始整理与检查</button>
      {!props.canWrite && <p className="pc-muted">当前角色只能读取原结果，启动和签收仍需服务端确认制作权限。</p>}
    </details>
    {form.value.planId && <div className="pc-local-read"><code>原计划 {form.value.planId}</code><button type="button" disabled={busy} onClick={() => void perform(async () => { await read(form.value.planId); setNotice('已读取原任务与真实结果，没有启动新任务。'); })}>读取原任务与结果</button></div>}
    {inspection && <section className="pc-local-results" aria-label="本地工具实际结果"><h4>原计划：{executionState(inspection.plan.state)}</h4><p className="pc-muted">版本 {inspection.plan.revision} · 原运行 {inspection.plan.runId}</p>{inspection.tasks.map(view => {
      const name = taskName(view);
      const objective = assessLocalProductionAcceptance({
        recipe: view.task.spec.recipe,
        contractPassed: view.artifact?.contractPassed,
        checks: view.artifact?.checks,
        refs: view.artifact?.refs,
        payloadPresent: view.task.spec.recipe === 'text.prepare' ? view.text !== undefined && view.text !== null : !!view.image,
      });
      const receipt = props.reviewEvidence
        ? productionReceiptFromLocalArtifact({
            runId: view.task.runId,
            taskId: view.task.id,
            planId: view.task.planId,
            artifactId: view.artifact?.id,
            refs: view.artifact?.refs,
          })
        : undefined;
      const gated = gateAcceptanceWithEvidenceConsistency({
        objectiveAllowAcceptance: objective.allowAcceptance,
        receipt,
        evidence: props.reviewEvidence,
      });
      const canAccept = props.canWrite && !busy && !pending && view.task.state === 'delivered' && gated.allowAcceptance && !view.error;
      // A22-N02: expose orthogonal axes — status=review never implies production_done.
      const axes = assessReviewVsProductionAxes({
        botTaskStatus: props.reviewEvidence?.status,
        localProductionTaskState: view.task.state,
        claimProductionComplete: Boolean(
          props.reviewEvidence?.status === 'review' &&
            view.task.state !== 'delivered' &&
            view.task.state !== 'accepted',
        ),
      });
      return <article className="pc-local-result" key={`${view.task.id}:${view.task.generation}:${view.task.runId}`} aria-label={`${name}原任务结果`}>
        <header className="pc-section-heading"><h4>{name}</h4><span>{view.task.state === 'accepted' ? '已签收' : executionState(view.task.state)}</span></header><p className="pc-muted">第 {view.task.generation} 代 · 原任务 {view.task.id} · 原运行 {view.task.runId}</p>
        {view.task.reason && <p className="pc-muted">{view.task.reason}</p>}
        <details><summary>实际固定来源：{view.task.frozen.title || '原内容'} v{view.task.frozen.objectRevision}</summary><pre>{view.task.frozen.content}</pre></details>
        {view.artifact && <><p className="pc-muted">{view.artifact.contractPassed ? '原产物合同通过' : '原产物合同未通过'} · {view.artifact.id}</p><details><summary>原工具检查报告</summary><pre>{JSON.stringify({ report: view.artifact.report, checks: view.artifact.checks, refs: view.artifact.refs }, null, 2)}</pre></details></>}
        {objective.outcome !== 'pass' && objective.message && <p className="pc-muted" role="status" {...artifactObjectiveCheckDataProps(objective.outcome)}>{objective.message}</p>}{gated.consistency.applicable && gated.consistency.outcome !== 'consistent' && gated.consistency.message && <p className="pc-muted" role="status" {...productionReceiptEvidenceSourceDataProps(gated.consistency.outcome)}>{gated.consistency.message}</p>}{axes.outcome === 'review_as_production_done' && axes.message && <p className="pc-muted" role="status" {...reviewVsProductionStatusDataProps(axes.outcome)}>{axes.message}</p>}{view.error && <p className="pc-error" role="alert">{view.error}</p>}
        {view.text !== undefined && <details open><summary>实际文稿候选全文</summary><pre>{view.text}</pre></details>}{view.image && <ImagePreview image={view.image} />}
        {view.task.state === 'delivered' && <><label className="pc-local-check"><input type="checkbox" aria-label={`${name}签收确认`} checked={!!reviewed[view.task.id]} disabled={!canAccept} onChange={event => setReviewed(previous => ({ ...previous, [view.task.id]: event.target.checked }))} /><span>我已查看这一项的固定来源和完整结果。</span></label><button type="button" className="pc-primary" disabled={!canAccept || !reviewed[view.task.id]} onClick={() => void perform(async () => { if (!reviewed[view.task.id]) return; setReviewed({}); await result(await client.accept(inspection, view.task.id, props.reviewEvidence)); })}>签收这一项候选</button></>}
      </article>;
    })}<p className="pc-muted">签收仅登记本任务候选。正式文稿、素材采用和项目交付仍沿原入口由人确认。</p></section>}
  </section>;
}
