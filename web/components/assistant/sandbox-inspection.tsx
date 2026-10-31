import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Check, ChevronDown, ChevronUp, Download, FileCheck2, LoaderCircle, Play, RefreshCw, Square } from 'lucide-react';
import { OrafoApiError } from '@/lib/orafo/http';
import { getSnapshot } from '@/lib/orafo/projects';
import type { AssetRow } from '@/lib/orafo/types';
import type { PersonalRuntimeScope } from '@/lib/orafo/personal-agent-runtime';
import { cancelInspection, getInspectionDetail, getInspectionReport, getInspectionRun, inspectionActive, inspectionAssets, inspectionError, inspectionFailure, inspectionJournal, inspectionNeedsEnvironmentCheck, inspectionResultAvailable, inspectionResultsReadable, inspectionStatus, latchInspectionDetail, listInspections, mergeInspectionDetails, observeInspectionDetails, readInspectionControl, resumeInspection, submitInspection, type InspectionControl, type InspectionDetail, type InspectionJournal, type InspectionReport, type InspectionRun, type InspectionScope } from '@/lib/orafo/sandbox-inspection';
import { firstReadShowTrueEmpty } from '@/lib/orafo/first-read-pending';
import './sandbox-inspection.css';
import { PythonExecution } from './python-execution';
import { ExecutionWorkbench } from './execution-workbench';

type Props = { namespace: string | null; scope?: PersonalRuntimeScope; draftScope?: readonly string[]; projectTitle?: string; open: boolean; onToggle: () => void; beforePrepare?: (scope?: PersonalRuntimeScope) => Promise<void> };
const time = (value: string) => { const date = new Date(value); return Number.isNaN(date.getTime()) ? '' : date.toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' }); };
const refused = (error: unknown) => error instanceof OrafoApiError && error.status >= 400 && error.status < 500;

export function SandboxInspection({ namespace, scope, projectTitle, open, onToggle, beforePrepare, draftScope }: Props) {
  const [resolved, setResolved] = useState<InspectionScope | null>(null);
  const [assets, setAssets] = useState<AssetRow[]>([]);
  const [selected, setSelected] = useState<string[]>([]);
  const [runs, setRuns] = useState<InspectionRun[]>([]);
  const [loading, setLoading] = useState(false);
  const [working, setWorking] = useState(false);
  const [runsSettled, setRunsSettled] = useState(false);
  const [assetsSettled, setAssetsSettled] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [pending, setPending] = useState<InspectionJournal>({ controls: [] });
  const [expanded, setExpanded] = useState<string | null>(null);
  const [details, setDetails] = useState<Record<string, InspectionDetail>>({});
  const [reports, setReports] = useState<Record<string, InspectionReport>>({});
  const [reading, setReading] = useState<string | null>(null);
  const [shown, setShown] = useState(10);
  const mounted = useRef(true), busy = useRef(false), readVersion = useRef(0);
  const knownDetails = useRef(details); knownDetails.current = details;
  const expandedRun = useRef(expanded); expandedRun.current = expanded;
  const revokedRuns = useRef(new Set<string>());
  const resultReadVersions = useRef(new Map<string, number>());
  const journal = useMemo(() => namespace && resolved ? inspectionJournal(namespace, resolved) : null, [namespace, resolved]);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; readVersion.current++; }; }, []);

  const refresh = useCallback(async () => {
    if (!resolved || !journal || !mounted.current || busy.current) return;
    const version = ++readVersion.current;
    setLoading(true);
    try {
      const rows = await listInspections(resolved);
      const saved = journal.read();
      let message = '';
      if (saved.submission) {
        let original = rows.find(row => row.id === saved.submission!.id);
        if (!original) {
          try { original = await getInspectionRun(saved.submission.id, resolved); rows.unshift(original); }
          catch { message = '原检查请求还需核对，编号已保留。没有重新提交。'; }
        }
        if (original) {
          if (original.sandboxInspection.assetIds.length !== saved.submission.assetIds.length || original.sandboxInspection.assetIds.some((assetId, index) => assetId !== saved.submission!.assetIds[index])) throw new Error('原检查任务与所选素材不一致。');
          delete saved.submission;
        }
      }
      const environments = { ...knownDetails.current };
      const environmentUpdates = await observeInspectionDetails(
        rows.filter(row => inspectionNeedsEnvironmentCheck(row, environments[row.id]) || row.id === expandedRun.current && inspectionResultsReadable(environments[row.id])).sort((a, b) => Number(b.id === expandedRun.current) - Number(a.id === expandedRun.current)).slice(0, 16),
        revokedRuns.current,
        (id, observed) => { if (mounted.current) { setDetails(current => mergeInspectionDetails(current, { [id]: observed }, revokedRuns.current)); setReports(current => { const next = { ...current }; delete next[id]; return next; }); } },
        () => { message = '原任务已保留，执行环境状态还需核对。请继续读取原任务。'; },
      );
      Object.assign(environments, environmentUpdates);
      const remaining = [];
      for (const control of saved.controls) {
        const original = rows.find(row => row.id === control.runId);
        if (original && !inspectionActive(original) && !inspectionNeedsEnvironmentCheck(original, environments[original.id])) continue;
        try {
          const receipt = await readInspectionControl(control);
          if (receipt === 'rejected' || receipt === 'superseded') { message = '原执行操作没有生效，请核对原任务的最新状态。'; continue; }
          if (control.kind === 'resume' && receipt === 'applied') continue;
        } catch { message = '原执行操作的回执还需核对，没有重复发送。'; }
        remaining.push(control);
      }
      if (!mounted.current || version !== readVersion.current) return;
      saved.controls = remaining; journal.write(saved); setPending(saved); setRuns(rows); setDetails(current => mergeInspectionDetails(current, environmentUpdates, revokedRuns.current));
      setReports(current => { const next = { ...current }; for (const [id, detail] of Object.entries(environmentUpdates)) if (!inspectionResultsReadable(detail)) delete next[id]; for (const id of revokedRuns.current) delete next[id]; return next; });
      setError(message);
    } catch (cause) { if (mounted.current && version === readVersion.current) setError(inspectionError(cause)); }
    finally { if (mounted.current && version === readVersion.current) { setLoading(false); setRunsSettled(true); } }
  }, [resolved, journal]);

  useEffect(() => {
    if (!scope?.projectId || !namespace) return;
    let current = true;
    setLoading(true); setAssetsSettled(false);
    void getSnapshot(scope.projectId).then(snapshot => {
      if (!current) return;
      const target = { projectId: scope.projectId, branchId: scope.branchId ?? snapshot.project.branchId };
      const available = inspectionAssets(snapshot, target);
      setResolved(target); setAssets(available); setError('');
    }).catch(cause => { if (current) setError(inspectionError(cause)); }).finally(() => { if (current) { setLoading(false); setAssetsSettled(true); } });
    return () => { current = false; };
  }, [scope?.projectId, scope?.branchId, namespace]);
  useEffect(() => { if (journal) { setPending(journal.read()); void refresh(); } }, [journal, refresh]);
  const watching = runs.some(run => inspectionActive(run) || inspectionNeedsEnvironmentCheck(run, details[run.id])) || !!pending.submission || pending.controls.length > 0 || !!expanded && inspectionResultsReadable(details[expanded]);
  useEffect(() => {
    if (!watching || working || loading) return;
    const timer = setTimeout(() => void refresh(), 3000);
    return () => clearTimeout(timer);
  }, [watching, working, loading, refresh, runs]);
  useEffect(() => {
    const read = () => { if (document.visibilityState === 'visible') void refresh(); };
    window.addEventListener('focus', read); document.addEventListener('visibilitychange', read);
    return () => { window.removeEventListener('focus', read); document.removeEventListener('visibilitychange', read); };
  }, [refresh]);

  const start = async () => {
    if (!resolved || !journal || !selected.length || busy.current || journal.read().submission) return;
    busy.current = true; readVersion.current++; setWorking(true); setError(''); setNotice('');
    let submitted = false;
    try {
      await beforePrepare?.(scope);
      const snapshot = await getSnapshot(resolved.projectId);
      const available = inspectionAssets(snapshot, resolved);
      if (selected.some(id => !available.some(asset => asset.id === id))) throw new Error('所选素材已变化，请重新读取后选择。');
      const intent = { ...resolved, id: crypto.randomUUID(), sessionId: crypto.randomUUID(), assetIds: [...selected], purpose: 'technical-inspect' as const };
      const saved = journal.read(); saved.submission = intent; journal.write(saved); submitted = true;
      if (mounted.current) setPending(saved);
      try {
        const accepted = await submitInspection(intent);
        const latest = journal.read(); if (latest.submission?.id === intent.id) delete latest.submission; journal.write(latest);
        if (mounted.current) { setPending(latest); setRuns(rows => [accepted, ...rows.filter(row => row.id !== accepted.id)]); setSelected([]); setExpanded(accepted.id); setNotice('检查请求已接收。离开后可在这个项目的任务中找回。'); }
      } catch (cause) {
        if (refused(cause)) { const latest = journal.read(); if (latest.submission?.id === intent.id) delete latest.submission; journal.write(latest); if (mounted.current) setPending(latest); }
        throw cause;
      }
    } catch (cause) {
      if (mounted.current) setError(!submitted && cause instanceof Error && !(cause instanceof OrafoApiError) ? cause.message : submitted && !refused(cause) ? `${inspectionError(cause)} 检查请求的接收结果还需核对，原编号已保留。` : inspectionError(cause));
    } finally { busy.current = false; if (mounted.current) { setWorking(false); void refresh(); } }
  };
  const controlRun = async (run: InspectionRun, kind: InspectionControl['kind']) => {
    if (!journal || busy.current || journal.read().controls.some(row => row.runId === run.id)) return;
    busy.current = true; readVersion.current++; setWorking(true); setError('');
    const control = { ...resolved!, runId: run.id, messageId: crypto.randomUUID(), kind };
    const saved = journal.read(); saved.controls.push(control); journal.write(saved); setPending(saved);
    try { await (kind === 'cancel' ? cancelInspection(run, control) : resumeInspection(run, control)); if (mounted.current) setNotice(kind === 'cancel' ? '停止请求已接收，正在核对原任务。' : '继续核对请求已接收，沿原任务读取结果。'); }
    catch (cause) {
      if (refused(cause)) { const latest = journal.read(); latest.controls = latest.controls.filter(row => row.messageId !== control.messageId); journal.write(latest); if (mounted.current) setPending(latest); }
      if (mounted.current) setError(refused(cause) ? inspectionError(cause) : '执行操作的回执还需核对，原编号已保留。');
    } finally { busy.current = false; if (mounted.current) { setWorking(false); void refresh(); } }
  };
  const readResult = async (run: InspectionRun) => {
    if (revokedRuns.current.has(run.id)) return;
    const version = (resultReadVersions.current.get(run.id) ?? 0) + 1;
    resultReadVersions.current.set(run.id, version);
    const isCurrent = () => mounted.current && resultReadVersions.current.get(run.id) === version;
    setExpanded(run.id); setReading(run.id); setError('');
    setDetails(current => { const next = { ...current }; delete next[run.id]; return next; });
    try {
      const result = latchInspectionDetail(run.id, await getInspectionDetail(run), revokedRuns.current);
      if (!result) return;
      if (!inspectionResultsReadable(result)) {
        const revoked = result.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED';
        if (mounted.current && (isCurrent() || revoked)) { setDetails(current => mergeInspectionDetails(current, { [run.id]: result }, revokedRuns.current)); setReports(current => { const next = { ...current }; delete next[run.id]; return next; }); }
        if (revoked) { if (mounted.current) setNotice('来源已变化，旧报告与接触表已隐藏。原任务状态仍可核对。'); return; }
        if (!isCurrent()) return;
        throw new Error('检查结果尚未提供可核验的附件。');
      }
      if (!isCurrent()) return;
      const report = await getInspectionReport(run);
      if (!isCurrent() || revokedRuns.current.has(run.id)) return;
      setDetails(current => mergeInspectionDetails(current, { [run.id]: result }, revokedRuns.current));
      setReports(current => !isCurrent() || revokedRuns.current.has(run.id) ? current : { ...current, [run.id]: report });
    }
    catch (cause) { if (isCurrent()) setError(cause instanceof OrafoApiError ? inspectionError(cause) : cause instanceof Error ? cause.message : '检查结果暂时无法读取。'); }
    finally { if (isCurrent()) setReading(current => current === run.id ? null : current); }
  };

  return <section className="sandbox-inspection" aria-label="项目素材检查">
    <div className="si-heading"><div><FileCheck2 size={16} /><strong>素材检查</strong></div><div><button type="button" aria-label="读取原素材检查任务" disabled={loading || !resolved} onClick={() => void refresh()}><RefreshCw size={14} className={loading ? 'si-spin' : ''} /></button><button type="button" aria-expanded={open} onClick={onToggle}>{open ? '收起选择' : '选择素材'}{open ? <ChevronUp size={14} /> : <ChevronDown size={14} />}</button></div></div>
    <p className="si-muted">已提交的检查需在对应任务中单独停止。</p>
    <p className="si-muted">有限技术测量与视频首帧，不能代表全片理解或创作质量通过。</p>
    {!scope?.projectId ? <p className="si-muted">在下方“本次范围”选一个项目，再选择需要检查的素材。</p> : <>
      {open && <div className="si-selection"><p>检查{projectTitle ? `「${projectTitle}」的` : '当前项目的'}文件信息，并保存检查报告与接触表。</p>{assets.length ? <div className="si-assets" role="group" aria-label="选择待检查素材">{assets.map(asset => <label key={asset.id}><input type="checkbox" aria-label={`检查素材 ${asset.name || asset.id}`} checked={selected.includes(asset.id)} disabled={working || !!pending.submission || !selected.includes(asset.id) && selected.length >= 16} onChange={event => setSelected(ids => event.target.checked ? [...ids, asset.id] : ids.filter(id => id !== asset.id))} /><span>{asset.name || '未命名素材'}<small>{asset.mimeType?.startsWith('image/') ? '图片' : asset.mimeType?.startsWith('video/') ? '视频' : '音频'}</small></span>{selected.includes(asset.id) && <Check size={13} />}</label>)}</div> : loading ? <p className="si-muted">正在读取素材…</p> : firstReadShowTrueEmpty({settled: assetsSettled, count: assets.length, loading, error}) && <p className="si-muted">当前项目还没有可检查的图片、视频或音频。</p>}<div className="si-selection-bottom"><small>已选 {selected.length} / 16 项</small><button type="button" className="si-primary" disabled={!resolved || !selected.length || working || !!pending.submission} onClick={() => void start()}>{working ? <LoaderCircle size={14} className="si-spin" /> : <FileCheck2 size={14} />}开始检查</button></div></div>}
      {pending.submission && <p className="si-notice" role="status">原检查请求还需核对。<button type="button" disabled={loading} onClick={() => void refresh()}>读取原任务</button></p>}
      {notice && <p className="si-notice" role="status">{notice}</p>}
      {error && <p className="si-error" role="alert">{error}</p>}
      <div className="si-runs">{runs.slice(0, shown).map(run => {
        const pendingControl = pending.controls.find(row => row.runId === run.id), cancelling = pendingControl?.kind === 'cancel', result = details[run.id], isOpen = expanded === run.id;
        const sourceRevoked = revokedRuns.current.has(run.id) || result?.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED';
        const canReadResult = inspectionResultAvailable(run, result, sourceRevoked);
        const audioOnly = run.sandboxInspection.sources.length > 0 && run.sandboxInspection.sources.every(source => source.mediaType.startsWith('audio/'));
        return <article key={run.id} className="si-run">
          <div className="si-run-heading"><div><strong>{inspectionStatus(run, cancelling, result)}</strong><small>{run.sandboxInspection.assetIds.length} 项素材 · {time(run.createdAt)}</small></div><div>
            {['waiting_input', 'interrupted', 'paused'].includes(run.state) && <button type="button" aria-label="继续核对原素材检查" disabled={working || !!pendingControl} onClick={() => void controlRun(run, 'resume')}>{pendingControl?.kind === 'resume' ? <LoaderCircle size={12} className="si-spin" /> : <Play size={12} />}{pendingControl?.kind === 'resume' ? '正在核对' : '继续核对原检查'}</button>}
            {inspectionActive(run) && <button type="button" aria-label="停止素材检查" disabled={working || !!pendingControl} onClick={() => void controlRun(run, 'cancel')}><Square size={12} />{cancelling ? '停止中' : '停止'}</button>}
            {canReadResult && <button type="button" disabled={reading === run.id} onClick={() => isOpen && inspectionResultsReadable(result) ? setExpanded(null) : void readResult(run)}>{reading === run.id ? <LoaderCircle size={13} className="si-spin" /> : isOpen && inspectionResultsReadable(result) ? <ChevronUp size={13} /> : <ChevronDown size={13} />}{isOpen && inspectionResultsReadable(result) ? '收起结果' : '查看结果'}</button>}
          </div></div>
          {(run.state === 'failed' || run.state === 'interrupted') && <p className="si-muted">{inspectionFailure(run.reason)}</p>}
          {sourceRevoked && <p className="si-muted">来源已变化，旧报告与接触表已隐藏。原任务状态仍可核对。</p>}
          {isOpen && !sourceRevoked && result && inspectionResultsReadable(result) && <div className="si-result">
            <p className="si-muted">这里只提供有限技术测量；接触表展示视频首帧，不是全片审阅。</p>
            <ul className="si-report-files">{reports[run.id]?.files.map(file => <li key={file.assetId}><strong>{run.sandboxInspection.sources.find(source => source.assetId === file.assetId)?.name || '原素材'}</strong><span>{file.width > 0 && file.height > 0 ? `${file.width} × ${file.height}` : '音频'}{file.durationMs > 0 ? ` · ${(file.durationMs / 1000).toFixed(2)} 秒` : ''}{file.audioStreams > 0 ? ` · ${file.audioStreams} 条音轨` : ''}</span></li>)}</ul>
            {!audioOnly && result.resources.filter(resource => resource.slot === 'contact-sheet').map(resource => <a key={resource.slot} href={resource.url} target="_blank" rel="noopener noreferrer" aria-label="打开素材接触表"><img src={resource.url} alt="本次素材检查的接触表" loading="lazy" /></a>)}
            <div>{result.resources.filter(resource => !audioOnly || resource.slot === 'report').map(resource => <a key={resource.slot} href={resource.url} download={resource.slot === 'report' ? '素材检查报告.json' : '素材接触表.png'}><Download size={13} />{resource.slot === 'report' ? audioOnly ? '音频技术报告' : '检查报告' : '接触表'}</a>)}</div>
          </div>}
        </article>;
      })}{firstReadShowTrueEmpty({settled:runsSettled,count:runs.length,loading,error}) && <p className="si-muted">完成的检查会保存在这里，刷新后可以继续查看。</p>}{runs.length > shown && <button type="button" className="si-more" onClick={() => setShown(value => value + 10)}>读取更早的检查</button>}</div>
    </>}
    <PythonExecution draftScope={draftScope} key={`${namespace}:${resolved?.projectId}:${resolved?.branchId}`} namespace={namespace} scope={resolved ?? undefined} assets={assets} beforePrepare={() => beforePrepare?.(scope) ?? Promise.resolve()} />
    <ExecutionWorkbench draftScope={draftScope} key={`extended:${namespace}:${resolved?.projectId}:${resolved?.branchId}`} namespace={namespace} scope={resolved ?? undefined} assets={assets} beforePrepare={() => beforePrepare?.(scope) ?? Promise.resolve()} />
  </section>;
}
