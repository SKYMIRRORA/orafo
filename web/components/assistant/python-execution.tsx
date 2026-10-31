import { useExecutionFormDraft } from '@/lib/orafo/use-execution-form-draft';
import { parsePythonFormDraft } from '@/lib/orafo/execution-form-draft';
import { EditorDraftStatus } from '@/components/editor-draft-status';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ChevronDown, ChevronUp, Code2, Download, LoaderCircle, Pause, Play, RefreshCw, Square } from 'lucide-react';
import { OrafoApiError } from '@/lib/orafo/http';
import { getSnapshot } from '@/lib/orafo/projects';
import { inspectionAssets, type InspectionScope } from '@/lib/orafo/sandbox-inspection';
import type { AssetRow } from '@/lib/orafo/types';
import { assertPythonRequest, getPythonDetail, latchPythonDetail, listPythonRuns, observePythonDetails, PYTHON_OUTPUTS, PYTHON_SAMPLE, pythonCodeBytes, pythonEnvironmentPending, pythonJournal, pythonPayloadDenied, pythonResultsReadable, pythonRunActive, pythonSHA256, pythonStatus, readPythonControl, readPythonResults, recoverPythonRequest, submitPythonControl, submitPythonExecution, type PythonControl, type PythonDetail, type PythonJournalData, type PythonOutput, type PythonResult, type PythonRun } from '@/lib/orafo/python-execution';
import { firstReadShowTrueEmpty } from '@/lib/orafo/first-read-pending';
import './python-execution.css';

type Props = { namespace: string | null; scope?: InspectionScope; draftScope?: readonly string[]; assets: AssetRow[]; beforePrepare?: () => Promise<void> };
const emptyJournal = (): PythonJournalData => ({ requests: [], controls: [] });
const outputName = (slot: string) => ({ 'result-json': 'JSON 文件', 'result-text': '文字文件', 'result-image': 'PNG 图片', report: '执行报告' })[slot] ?? '结果';
const time = (value: string) => new Date(value).toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' });
function errorMessage(cause: unknown) {
  if (cause instanceof OrafoApiError) {
    if (cause.status === 401) return '登录已过期，请恢复登录后读取原任务。';
    if (cause.status === 403) return '当前账户不能读取这些素材或结果，请核对项目范围。';
    if (cause.status === 503 || /UNAVAILABLE|NOT_CONFIGURED|DISABLED/.test(cause.code)) return '离线脚本执行暂时不可用，请保留原任务编号稍后核对。';
    return '服务暂时不能核对原请求。编号已保留，没有重新提交。';
  }
  return cause instanceof Error ? cause.message : '暂时无法读取原任务。';
}

/** Everything from the program, including JSON and logs, is rendered as text. */
export function PythonExecutionResult({ result }: { result: PythonResult }) {
  const [urls, setUrls] = useState<Record<string, string>>({});
  useEffect(() => {
    const next: Record<string, string> = {};
    for (const item of result.resources) next[item.resource.slot] = URL.createObjectURL(item.blob);
    setUrls(next);
    return () => { Object.values(next).forEach(url => URL.revokeObjectURL(url)); };
  }, [result]);
  const report = result.report;
  return <div className="pe-result">
    <p className="pe-muted">执行退出码 {report.exitCode}，{report.inputs.length} 项输入，{report.outputs.length} 项输出。结果已核对字节摘要，未创建作品或自动采用。</p>
    {result.resources.filter(item => item.resource.slot !== 'report').map(item => <div key={item.resource.slot} className="pe-output">
      <strong>{outputName(item.resource.slot)}{item.dimensions ? ` · ${item.dimensions.width} × ${item.dimensions.height}` : ''}</strong>
      {item.dimensions && urls[item.resource.slot] ? <img src={urls[item.resource.slot]} alt="原脚本生成并通过核验的 PNG 结果" /> : item.text !== undefined ? <><pre>{item.text.slice(0, 16000)}</pre>{item.text.length > 16000 && <small>这里只展示前 16000 个字符，下载包含完整结果。</small>}</> : null}
    </div>)}
    <details className="pe-log"><summary>查看执行日志</summary><strong>标准输出</strong><pre>{report.stdout || '没有标准输出。'}</pre>{report.stdoutDroppedBytes > 0 && <p>日志已截断，另有 {report.stdoutDroppedBytes} 字节未保存。</p>}<strong>错误输出</strong><pre>{report.stderr || '没有错误输出。'}</pre>{report.stderrDroppedBytes > 0 && <p>错误日志已截断，另有 {report.stderrDroppedBytes} 字节未保存。</p>}</details>
    <div className="pe-downloads">{result.resources.map(item => urls[item.resource.slot] ? <a key={item.resource.slot} href={urls[item.resource.slot]} download={item.resource.slot === 'report' ? '执行报告.json' : item.resource.slot === 'result-image' ? 'result.png' : item.resource.slot === 'result-text' ? 'result.txt' : 'result.json'}><Download size={13} />下载{outputName(item.resource.slot)}</a> : null)}</div>
  </div>;
}

export function PythonExecution({ namespace, scope, assets, beforePrepare, draftScope }: Props) {
  const form = useExecutionFormDraft(namespace, scope, draftScope, 'python', parsePythonFormDraft, () => ({open:false,code:PYTHON_SAMPLE,assetIds:[],outputs:[PYTHON_OUTPUTS[0]]}));
  const {open,code,assetIds:selected,outputs}=form.value;
  const setOpen=(v:boolean|((old:boolean)=>boolean))=>form.set('open',v), setCode=(v:string)=>form.set('code',v), setSelected=(v:string[]|((old:string[])=>string[]))=>form.set('assetIds',v), setOutputs=(v:PythonOutput[]|((old:PythonOutput[])=>PythonOutput[]))=>form.set('outputs',v);
  const [reviewed,setReviewed]=useState(false);
  const [codeHash, setCodeHash] = useState(''), [runs, setRuns] = useState<PythonRun[]>([]), [details, setDetails] = useState<Record<string, PythonDetail>>({}), [results, setResults] = useState<Record<string, PythonResult>>({}), [saved, setSaved] = useState<PythonJournalData>(emptyJournal);
  const [loading, setLoading] = useState(false), [working, setWorking] = useState(false), [error, setError] = useState(''), [notice, setNotice] = useState(''), [expanded, setExpanded] = useState<string | null>(null), [reading, setReading] = useState<string | null>(null), [shown, setShown] = useState(5), [settled, setSettled] = useState(false);
  const mounted = useRef(true), busy = useRef(false), refreshVersion = useRef(0), selection = useRef<string | null>(null), readVersions = useRef(new Map<string, number>()), revoked = useRef(new Set<string>());
  const knownDetails = useRef(details); knownDetails.current = details;
  const knownResults = useRef(results); knownResults.current = results;
  const knownRuns = useRef(runs); knownRuns.current = runs;
  const journal = useMemo(() => namespace && scope ? pythonJournal(namespace, scope) : null, [namespace, scope?.projectId, scope?.branchId]);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; refreshVersion.current++; }; }, []);
  useEffect(() => { let current = true; setCodeHash(''); void pythonSHA256(new TextEncoder().encode(code)).then(hash => { if (current) setCodeHash(hash); }).catch(cause => { if (current) setError(errorMessage(cause)); }); return () => { current = false; }; }, [code]);

  const observe = useCallback((runId: string, detail: PythonDetail) => {
    const accepted = latchPythonDetail(runId, detail, revoked.current);
    if (!accepted || !mounted.current) return;
    setDetails(current => revoked.current.has(runId) && accepted.inspection.errorCode !== 'SANDBOX_SOURCE_REVOKED' ? current : { ...current, [runId]: accepted });
    if (accepted.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED') setResults(current => { const next = { ...current }; delete next[runId]; return next; });
  }, []);
  const hideDenied = useCallback((ids: string[]) => {
    ids.forEach(id => revoked.current.add(id));
    if (!mounted.current) return;
    setResults(current => { const next = { ...current }; ids.forEach(id => delete next[id]); return next; });
    setNotice('来源或读取权限已变化，旧结果与下载已隐藏。刷新页面后可重新核对项目权限。');
  }, []);
  const refresh = useCallback(async () => {
    if (!journal || !scope || !mounted.current || busy.current) return;
    const version = ++refreshVersion.current; setLoading(true);
    try {
      const rows = await listPythonRuns(scope);
      if (journal.read().pending) {
        try { const original = await recoverPythonRequest(journal, scope); if (original && !rows.some(row => row.id === original.id)) rows.unshift(original); }
        catch { if (mounted.current) setNotice('原脚本请求还需核对，完整请求与原编号已保留，没有重新提交。'); }
      }
      const environmentUpdates = await observePythonDetails(
        rows.filter(row => pythonRunActive(row) || pythonEnvironmentPending(row, knownDetails.current[row.id]) || !!knownResults.current[row.id] || row.id === selection.current).sort((a, b) => Number(b.id === selection.current) - Number(a.id === selection.current)).slice(0, 16),
        revoked.current, observe, (cause, id) => { if (pythonPayloadDenied(cause)) hideDenied([id]); else if (mounted.current && version === refreshVersion.current) setNotice('原执行环境还需核对，请继续读取原任务。'); },
      );
      const current = journal.read(), controls: PythonControl[] = [];
      for (const control of current.controls) {
        const original = rows.find(row => row.id === control.runId), detail = environmentUpdates[control.runId] ?? knownDetails.current[control.runId];
        if (original && !pythonRunActive(original) && !pythonEnvironmentPending(original, detail)) continue;
        try { const receipt = await readPythonControl(control); if (['rejected', 'superseded'].includes(receipt) || receipt === 'applied' && control.kind !== 'cancel') continue; } catch { /* An unknown input remains attached to this Run. */ }
        controls.push(control);
      }
      if (!mounted.current || version !== refreshVersion.current) return;
      if (JSON.stringify(current.controls) !== JSON.stringify(controls)) journal.write({ ...current, controls });
      setSaved({ ...current, controls }); setRuns(rows);
      setDetails(previous => { const next = { ...previous }; for (const [id, detail] of Object.entries(environmentUpdates)) if (!revoked.current.has(id) || detail.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED') next[id] = detail; return next; });
      setResults(previous => { const next = { ...previous }; for (const id of revoked.current) delete next[id]; return next; });
    } catch (cause) { if (pythonPayloadDenied(cause)) hideDenied([...knownRuns.current.map(run => run.id), ...(selection.current ? [selection.current] : [])]); if (mounted.current && version === refreshVersion.current) setError(errorMessage(cause)); }
    finally { if (mounted.current && version === refreshVersion.current) { setLoading(false); setSettled(true); } }
  }, [journal, scope?.projectId, scope?.branchId, observe, hideDenied]);
  useEffect(() => { if (journal) { try { setSaved(journal.read()); } catch (cause) { setError(errorMessage(cause)); } void refresh(); } }, [journal, refresh]);
  const watching = !!saved.pending || saved.controls.length > 0 || runs.some(run => pythonRunActive(run) || pythonEnvironmentPending(run, details[run.id])) || Object.keys(results).length > 0;
  useEffect(() => { if (!watching || loading || working) return; const timer = setTimeout(() => void refresh(), 3000); return () => clearTimeout(timer); }, [watching, loading, working, refresh, runs]);
  useEffect(() => { const focus = () => { if (document.visibilityState === 'visible') void refresh(); }; window.addEventListener('focus', focus); document.addEventListener('visibilitychange', focus); return () => { window.removeEventListener('focus', focus); document.removeEventListener('visibilitychange', focus); }; }, [refresh]);

  const start = async () => {
    if (!scope || !journal || busy.current || !reviewed) return;
    busy.current = true; refreshVersion.current++; setWorking(true); setError(''); setNotice('');
    try {
      if (journal.read().pending) throw new Error('请先核对原请求，没有重新提交。');
      await beforePrepare?.();
      const available = inspectionAssets(await getSnapshot(scope.projectId), scope);
      if (!selected.length || selected.some(id => !available.some(asset => asset.id === id))) throw new Error('所选素材已变化，请重新读取后选择。');
      const intent = { ...scope, id: crypto.randomUUID(), sessionId: crypto.randomUUID(), assetIds: [...selected], code, outputs: outputs.map(output => ({ ...output })) };
      const run = await submitPythonExecution(intent, journal);
      if (mounted.current) { setRuns(current => [run, ...current.filter(row => row.id !== run.id)]); setReviewed(false); setNotice('原脚本请求已接收。执行结果将保存在这个项目的任务中。'); }
    } catch (cause) { if (mounted.current) setError(errorMessage(cause)); }
    finally { busy.current = false; if (mounted.current) { try { setSaved(journal.read()); } catch (cause) { setError(errorMessage(cause)); } setWorking(false); void refresh(); } }
  };
  const controlRun = async (run: PythonRun, kind: PythonControl['kind']) => {
    if (!journal || busy.current) return;
    busy.current = true; refreshVersion.current++; setWorking(true); setError('');
    try { await submitPythonControl(run, kind, journal); if (mounted.current) setNotice('执行操作已接收，正在核对原任务与原环境。'); }
    catch (cause) { if (mounted.current) setError(errorMessage(cause)); }
    finally { busy.current = false; if (mounted.current) { try { setSaved(journal.read()); } catch (cause) { setError(errorMessage(cause)); } setWorking(false); void refresh(); } }
  };
  const readResult = async (run: PythonRun) => {
    if (revoked.current.has(run.id)) return;
    selection.current = run.id; setExpanded(run.id); setReading(run.id); setError('');
    const version = (readVersions.current.get(run.id) ?? 0) + 1; readVersions.current.set(run.id, version);
    const isCurrent = () => mounted.current && selection.current === run.id && readVersions.current.get(run.id) === version;
    setResults({});
    try {
      const detail = latchPythonDetail(run.id, await getPythonDetail(run), revoked.current); if (!detail) return;
      if (detail.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED') { observe(run.id, detail); return; }
      if (!isCurrent()) return;
      observe(run.id, detail);
      if (!pythonResultsReadable(detail)) throw new Error('原脚本任务尚未提供可核验的结果。');
      const result = await readPythonResults(run, detail, revoked.current);
      if (!isCurrent() || revoked.current.has(run.id)) return;
      setResults(current => !isCurrent() || revoked.current.has(run.id) ? current : { [run.id]: result });
    } catch (cause) { if (pythonPayloadDenied(cause)) hideDenied([run.id]); if (isCurrent()) setError(errorMessage(cause)); }
    finally { if (isCurrent()) setReading(current => current === run.id ? null : current); }
  };
  const bytes = pythonCodeBytes(code), disabled = working || !!saved.pending;
  return <div ref={element=>{form.root.current=element;}} className="python-execution" aria-label="离线 Python 执行">
    {form.enabled && <EditorDraftStatus snapshot={form.snapshot} onRestore={id => { form.restore(id); setReviewed(false); }} />}{form.positionError && <p role="alert">{form.positionError}</p>}
    <div className="pe-heading"><div><Code2 size={16} /><strong>离线 Python</strong></div><div><button type="button" aria-label="读取原脚本任务" disabled={!scope || loading} onClick={() => void refresh()}><RefreshCw size={14} className={loading ? 'si-spin' : ''} /></button><button type="button" aria-expanded={open} onClick={() => setOpen(value => !value)}>{open ? '收起代码' : '编写脚本'}{open ? <ChevronUp size={14} /> : <ChevronDown size={14} />}</button></div></div>
    <p className="pe-muted">审阅自己的代码后执行。无网络，不调用收费模型，结果不会自动成为作品。已提交的脚本需在对应任务中单独停止。</p>
    {!scope ? <p className="pe-muted">先选择当前项目，再选择脚本可以读取的素材。</p> : <>
      {open && <div className="pe-editor">
        <fieldset disabled={disabled}><legend>选择脚本输入</legend><p className="pe-muted">只读取所选的 1–16 项项目素材，每项最多 64 MiB，合计最多 256 MiB；不能访问其它项目或本机文件。</p><div className="pe-assets">{assets.map(asset => <label key={asset.id}><input type="checkbox" checked={selected.includes(asset.id)} disabled={!selected.includes(asset.id) && selected.length >= 16} onChange={event => { setReviewed(false); setSelected(current => event.target.checked ? [...current, asset.id] : current.filter(id => id !== asset.id)); }} /><span>{asset.name || '未命名素材'}</span></label>)}</div>{!assets.length && <p className="pe-muted">当前项目没有可作为输入的媒体文件。</p>}</fieldset>
        <label className="pe-code-label">本次执行的 Python 代码<textarea data-draft-field="python-code" aria-label="本次执行的 Python 代码" value={code} disabled={disabled} spellCheck={false} onChange={event => { setCode(event.target.value); setReviewed(false); }} /></label>
        <div className="pe-code-meta"><span>{bytes} / 32768 字节</span><span>已选 {selected.length} / 16 项输入</span></div>
        <details className="pe-environment"><summary>输入、输出与运行范围</summary><p>Python 3.13，可用 json、hashlib、csv、wave、struct、zlib 等标准库。无 GUI、tkinter、第三方包、在线安装或网络。输入清单为 /input/manifest.json；files 内的 path 指向只读素材文件。所选素材只有被代码读取才会处理。</p><p>工作目录 /work 临时可写。仅写入下方声明的 /output/result.json、result.txt 或 result.png；每项须有内容且最多 1 MiB，PNG 最多 4194304 像素。不要写入额外文件。</p><p>内存上限 1 GiB，无交换分区；最多 2 个 CPU、64 个进程；运行上限 120 秒，CPU 时间 60 秒。标准输出与错误输出分别保留前 16 KiB 原始日志，截断量记录在执行报告。</p></details>
        <fieldset disabled={disabled}><legend>声明要保存的结果</legend><div className="pe-output-options">{PYTHON_OUTPUTS.map(output => <label key={output.slot}><input type="checkbox" checked={outputs.some(value => value.slot === output.slot)} onChange={event => { setReviewed(false); setOutputs(current => event.target.checked ? PYTHON_OUTPUTS.filter(option => option.slot === output.slot || current.some(value => value.slot === option.slot)).map(option => ({ ...option })) : current.filter(value => value.slot !== output.slot)); }} />{outputName(output.slot)}</label>)}</div></fieldset>
        <p className="pe-code-hash">本次源码 SHA-256：<code>{codeHash || '正在计算'}</code></p>
        <label className="pe-review"><input type="checkbox" checked={reviewed} disabled={disabled} onChange={event => setReviewed(event.target.checked)} /><span>我已审阅这份代码、所选素材和输出声明，确认执行这一份。</span></label>
        <div className="pe-submit"><button type="button" className="si-primary" disabled={disabled || !reviewed || !selected.length || !outputs.length || !code.trim() || bytes > 32768 || !codeHash} onClick={() => void start()}>{working ? <LoaderCircle size={14} className="si-spin" /> : <Play size={14} />}保存原请求并执行</button></div>
      </div>}
      {saved.pending && <p className="pe-notice" role="status">原请求 {saved.pending.id} 还需核对。<button type="button" disabled={loading} onClick={() => void refresh()}>读取原任务</button></p>}
      {notice && <p className="pe-notice" role="status">{notice}</p>}{error && <p className="pe-error" role="alert">{error}</p>}
      <div className="pe-runs">{runs.slice(0, shown).map(run => {
        const detail = details[run.id], withdrawn = revoked.current.has(run.id) || detail?.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED', pendingControl = saved.controls.find(control => control.runId === run.id), result = results[run.id];
        const stored = saved.requests.find(request => request.id === run.id), readable = !withdrawn && (run.state === 'succeeded' || detail?.inspection.state === 'succeeded');
        return <article key={run.id} className="pe-run"><div className="pe-run-heading"><div><strong>{pendingControl?.kind === 'cancel' && pythonRunActive(run) ? '正在停止脚本' : pythonStatus(run, detail)}</strong><small>{run.sandboxInspection.assetIds.length} 项输入 · {time(run.createdAt)}</small></div><div>
          {['running', 'queued', 'waiting_external'].includes(run.state) && <button type="button" disabled={working || !!pendingControl} onClick={() => void controlRun(run, 'pause')}><Pause size={12} />暂停后续</button>}
          {['paused', 'waiting_input', 'interrupted'].includes(run.state) && <button type="button" disabled={working || !!pendingControl} onClick={() => void controlRun(run, 'resume')}><Play size={12} />继续核对原任务</button>}
          {pythonRunActive(run) && <button type="button" disabled={working || !!pendingControl} onClick={() => void controlRun(run, 'cancel')}><Square size={12} />{pendingControl?.kind === 'cancel' ? '停止中' : '停止脚本'}</button>}
          {readable && <button type="button" disabled={reading === run.id} onClick={() => { if (expanded === run.id && result) { selection.current = null; setExpanded(null); setResults({}); } else void readResult(run); }}>{reading === run.id ? <LoaderCircle size={12} className="si-spin" /> : null}{expanded === run.id && result ? '收起结果' : '读取结果'}</button>}
        </div></div><details className="pe-submitted-code"><summary>原请求与运行范围</summary><p className="pe-identity">原任务 <code>{run.id}</code><br />源码 <code>{run.sandboxInspection.python.codeSHA256}</code><br />环境 <code>{run.sandboxInspection.python.profile}</code> · 策略摘要 <code>{run.sandboxInspection.python.profileDigest}</code></p><p className="pe-muted">暂停后续不等于停止已提交的脚本。需要结束执行时，选择“停止脚本”并等待原环境核对。</p></details>
          {withdrawn ? <p className="pe-muted">来源或读取权限已变化，旧结果、日志和下载已隐藏；仍可核对原任务。</p> : <><details className="pe-submitted-code"><summary>查看已提交的代码与输出</summary>{stored ? <SubmittedCode run={run} intent={stored} /> : <p className="pe-muted">这台浏览器没有保存本次源码，服务端仅公开原源码摘要。原任务结果仍可读取。</p>}<p className="pe-muted">声明结果：{run.sandboxInspection.python.outputs.map(output => outputName(output.slot)).join('、')}</p></details>{expanded === run.id && result && <PythonExecutionResult result={result} />}</>}
          {run.state === 'failed' && <p className="pe-muted">原脚本未完成，没有发布输出文件。请保留原任务记录核对；不会自动重试。</p>}
        </article>;
      })}</div>{runs.length > shown && <button type="button" onClick={() => setShown(value => value + 5)}>读取更早的脚本任务</button>}{firstReadShowTrueEmpty({settled,count:runs.length,loading,error}) && <p className="pe-muted">脚本执行与原结果会保存在这里，刷新后只读取原任务。</p>}
    </>}
  </div>;
}

function SubmittedCode({ run, intent }: { run: PythonRun; intent: PythonJournalData['requests'][number] }) {
  const [verified, setVerified] = useState(false);
  useEffect(() => { let current = true; setVerified(false); void assertPythonRequest(run, intent).then(() => { if (current) setVerified(true); }).catch(() => undefined); return () => { current = false; }; }, [run, intent]);
  return verified ? <pre>{intent.code}</pre> : <p className="pe-muted">本机代码尚未与原任务摘要核对，暂不显示。</p>;
}
