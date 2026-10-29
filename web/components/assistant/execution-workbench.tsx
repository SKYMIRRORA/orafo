import { useExecutionFormDraft } from '@/lib/orafo/use-execution-form-draft';
import { parseWebFormDraft } from '@/lib/orafo/execution-form-draft';
import { EditorDraftStatus } from '@/components/editor-draft-status';
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react';
import { ChevronDown, Globe2, HardDrive, LoaderCircle, Network, RefreshCw } from 'lucide-react';
import { api, OrafoApiError } from '@/lib/orafo/http';
import { executionCommand, executionJournal, listWebRuns, readWebDetail, readWebResource, sameExecutionScope, validExecutionID, approvedWebURLs, type ExecutionCommand, type WebRun, type WebDetail } from '@/lib/orafo/execution-workbench';
import { assertPythonRequest, readPythonRun, pythonSHA256, type PythonIntent, type PythonOutput, PYTHON_OUTPUTS } from '@/lib/orafo/python-execution';
import type { InspectionScope } from '@/lib/orafo/sandbox-inspection';
import type { AssetRow } from '@/lib/orafo/types';
import { WorkspaceExecution } from './workspace-execution';
import { CollaborationExecution } from './collaboration-execution';
import './execution-workbench.css';

export type ExecutionProps = { namespace: string | null; scope?: InspectionScope; draftScope?: readonly string[]; assets: AssetRow[]; beforePrepare?: () => Promise<void> };
export const executionError = (cause: unknown) => cause instanceof OrafoApiError && cause.status === 401 ? '登录已过期，请恢复登录后读取原编号。' : cause instanceof Error ? cause.message : '原请求还需核对，请保留原编号。';
export const executionState = (state: string) => ({ queued: '等待处理', running: '正在执行', waiting_external: '读取原操作中', waiting_input: '等待核对', waiting_approval: '等待审阅', paused: '已暂停', pausing: '正在暂停', interrupted: '已中断', succeeded: '已完成', cancelled: '已取消', failed: '未完成', delivered: '候选已交付', accepted: '已结案', pending: '等待依赖', unknown: '原结果待核对', claimed: '原工具已登记', settled: '原回执已回读' }[state] ?? state);
export const executionTime = (value?: string) => value ? new Date(value).toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : '';
export const asObject = (value: unknown): Record<string, any> => { if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('原回执结构无法核对。'); return value as Record<string, any>; };
export function stableExecutionJSON(value: unknown): string { if (Array.isArray(value)) return `[${value.map(stableExecutionJSON).join(',')}]`; if (value && typeof value === 'object') return `{${Object.keys(value).sort().map(key => `${JSON.stringify(key)}:${stableExecutionJSON((value as Record<string, unknown>)[key])}`).join(',')}}`; return JSON.stringify(value); }

/** Exact GET receipts, rather than later task state, resolve an uncertain POST. */
export async function validateExecutionResponse(value: unknown, command: ExecutionCommand, scope: InspectionScope, recovery = false) {
  const v = asObject(value), body = asObject(command.body);
  if (command.kind === 'web-create' || command.kind === 'python-create') {
    const run = asObject(recovery ? v : v.run);
    if (run.id !== body.id || !sameExecutionScope(asObject(run.scope) as InspectionScope, scope)) throw new Error('原任务身份或范围不一致。');
    if (command.kind === 'python-create') await assertPythonRequest(readPythonRun(run, scope, body.id), body as PythonIntent);
    else if (stableExecutionJSON(asObject(run.webRead).urls) !== stableExecutionJSON(body.urls)) throw new Error('原网页地址与已审阅地址不一致。');
  } else if (command.kind.endsWith('-control')) {
    if (!recovery && command.kind === 'collaboration-control') { if (v.id !== body.planId || !sameExecutionScope(v.scope,scope)) throw new Error('原计划控制回执不一致。'); return; }
    const input = !recovery ? v : command.kind === 'collaboration-control' ? asObject(v.input) : Array.isArray(v.inputs) ? v.inputs.find(row => row.messageId === command.id) : undefined;
    if (!input || input.messageId !== command.id || input.kind !== body.kind || !['received', 'applied', 'rejected', 'superseded'].includes(input.receipt)) throw new Error('尚未找到原操作回执；没有重复发送。');
    if (command.kind === 'web-control' && (input.runId !== command.path.split('/')[3] || input.expectedPlanRevision !== body.expectedPlanRevision)) throw new Error('原浏览操作不属于这个任务或版本。');
    if (command.kind === 'collaboration-control' && (input.planId !== body.planId || input.expectedPlanRevision !== body.expectedPlanRevision || stableExecutionJSON(input.taskIds ?? []) !== stableExecutionJSON(body.taskIds ?? []) || stableExecutionJSON(input.expectedTaskRevisions) !== stableExecutionJSON(body.expectedTaskRevisions))) throw new Error('原编排操作的范围不一致。');
  } else if (command.kind === 'collaboration-prepare') {
    if (v.commandId !== command.id || !sameExecutionScope(v.scope, scope) || stableExecutionJSON(v.request) !== stableExecutionJSON(body)) throw new Error('冻结准备与原请求不一致。');
  } else if (command.kind === 'collaboration-admit') {
    if (v.id !== command.id || !sameExecutionScope(v.scope, scope)) throw new Error('编排准入身份不一致。');
  } else if (command.kind === 'workspace-create') {
    const work = asObject(recovery ? v.workspace ?? v : v.workspace);
    if (work.id !== command.id || work.name !== body.name || !sameExecutionScope(work.scope, scope)) throw new Error('原工作区创建回执不一致。');
  } else if (command.kind.startsWith('workspace-')) {
    if (recovery) { const receipt = asObject(v.command); const kind = command.kind.slice('workspace-'.length); const original = kind === 'lease' ? { id: body.id, ownerId: body.ownerId, expectedRevision: body.expectedRevision, expectedEpoch: body.expectedEpoch } : kind === 'checkpoint' ? { id: body.id, runId: body.runId, expectedRevision: body.expectedRevision, leaseEpoch: body.leaseEpoch } : { id: body.id, checkpointId: body.checkpointId, expectedRevision: body.expectedRevision, leaseEpoch: body.leaseEpoch, ownerId: body.ownerId }; if (receipt.id !== command.id || receipt.kind !== kind || receipt.requestHash !== await pythonSHA256(new TextEncoder().encode(JSON.stringify(original)))) throw new Error('原工作区操作编号或完整请求摘要不一致。'); const response = asObject(receipt.response); if (kind === 'checkpoint' ? response.id !== command.id || response.sourceRunId !== body.runId : response.id !== command.path.split('/')[4] || !sameExecutionScope(response.scope, scope)) throw new Error('原工作区回执范围不一致。'); }
    else if (command.kind === 'workspace-checkpoint' && (asObject(v.checkpoint).id !== command.id || v.checkpoint.sourceRunId !== body.runId)) throw new Error('保存的检查点不是原任务。');
    else if (command.kind !== 'workspace-checkpoint' && !validExecutionID(asObject(v.workspace).id)) throw new Error('工作区回执身份无效。');
  }
}

export function useExecutionCommands(namespace: string | null, scope: InspectionScope | undefined, suffix: string) {
  const journal = useMemo(() => { try { return namespace && scope ? executionJournal(`${namespace}:${suffix}`, scope) : null; } catch { return null; } }, [namespace, scope?.projectId, scope?.branchId, suffix]);
  const [pending, setPending] = useState<ExecutionCommand>(), [history, setHistory] = useState<ExecutionCommand[]>([]), [working, setWorking] = useState(false), [error, setError] = useState(''), [notice, setNotice] = useState('');
  const busy = useRef(false), mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const sync = useCallback(() => { if (!journal || !mounted.current) return; try { const saved = journal.read(); setPending(saved.pending); setHistory(saved.history); } catch (cause) { setError(executionError(cause)); } }, [journal]);
  useEffect(() => { sync(); const listener = () => sync(); window.addEventListener('storage', listener); return () => window.removeEventListener('storage', listener); }, [sync]);
  const perform = useCallback(async (task: () => Promise<void>) => { if (busy.current) return; busy.current = true; setWorking(true); setError(''); try { await task(); } catch (cause) { if (mounted.current) setError(executionError(cause)); } finally { busy.current = false; if (mounted.current) { setWorking(false); sync(); } } }, [sync]);
  const submit = async <T,>(command: ExecutionCommand) => { if (!journal || !scope) throw new Error('请允许浏览器保存原请求后再提交。'); return journal.submit<T>(command, api, (value, cmd) => validateExecutionResponse(value, cmd, scope)); };
  const recover = async (apply: (command: ExecutionCommand, result: unknown) => Promise<void> | void) => { if (!journal || !scope) return; const found = await journal.recover<unknown>(api, (value, command) => validateExecutionResponse(value, command, scope, true)); if (found) { await apply(found.command, found.result); setNotice('已读取原操作回执，没有重新提交。'); } };
  const readRecorded = async <T,>(command: ExecutionCommand) => { if (!journal || !scope) throw new Error('原操作的账户范围未固定。'); return journal.readRecorded<T>(command, api, (value, original) => validateExecutionResponse(value, original, scope, true)); };
  return { journal, pending, history, working, error, notice, setError, setNotice, perform, submit, recover, readRecorded, sync };
}
export function ExecutionRecovery({ command, disabled, onRead }: { command?: ExecutionCommand; disabled: boolean; onRead: () => void }) { return command ? <div className="ew-notice" role="status"><p>原操作尚需核对，完整请求已保留。</p><code>{command.id}</code><button type="button" disabled={disabled} onClick={onRead}>只读取原回执</button></div> : null; }
export function ExecutionMessages({ error, notice }: { error?: string; notice?: string }) { return <>{notice && <p className="ew-notice" role="status">{notice}</p>}{error && <p className="ew-error" role="alert">{error}</p>}</>; }
export function ExecutionSection({ title, children, icon, description, rootRef, open, onToggle }: { open?: boolean; onToggle?: (open: boolean) => void; rootRef?: RefObject<HTMLElement | null>; title: string; children: ReactNode; icon: ReactNode; description: string }) { return <details open={open} onToggle={event=>{if(event.currentTarget.open!==open)onToggle?.(event.currentTarget.open);}} ref={element=>{if(rootRef)rootRef.current=element;}} className="ew-section"><summary>{icon}<span>{title}</span><ChevronDown size={15} /></summary><p className="ew-muted">{description}</p>{children}</details>; }
export function ExecutionWorkbench(props: ExecutionProps) { return <div className="execution-workbench" aria-label="浏览、工作区与协作执行"><WebExecution {...props} /><WorkspaceExecution {...props} /><CollaborationExecution {...props} /></div>; }

export function ExecutionCodeEditor({ assets, selected, onSelected, code, onCode, outputs, onOutputs, disabled = false }: { assets: AssetRow[]; selected: string[]; onSelected: (ids: string[]) => void; code: string; onCode: (code: string) => void; outputs: PythonOutput[]; onOutputs: (outputs: PythonOutput[]) => void; disabled?: boolean }) {
  return <fieldset className="ew-code-editor" disabled={disabled}><legend>明确审阅本次 Python</legend><p>可读取的项目素材</p><div className="ew-choices">{assets.map(asset => <label key={asset.id}><input type="checkbox" checked={selected.includes(asset.id)} disabled={!selected.includes(asset.id) && selected.length >= 16} onChange={e => onSelected(e.target.checked ? [...selected, asset.id] : selected.filter(id => id !== asset.id))} />{asset.name || '未命名素材'}</label>)}</div>{!assets.length && <p className="ew-muted">当前项目没有可用媒体原件，请先上传素材。</p>}<label>实际执行代码<textarea data-draft-field="execution-code" aria-label="工作区与协作 Python 代码" spellCheck={false} value={code} onChange={e => onCode(e.target.value)} /></label><small>{new TextEncoder().encode(code).length} / 32768 字节；无网 Python，输入只读。</small><div className="ew-choices">{PYTHON_OUTPUTS.map(option => <label key={option.slot}><input type="checkbox" checked={outputs.some(v => v.slot === option.slot)} onChange={e => onOutputs(e.target.checked ? PYTHON_OUTPUTS.filter(v => v.slot === option.slot || outputs.some(o => o.slot === v.slot)).map(v => ({ ...v })) : outputs.filter(v => v.slot !== option.slot))} />{option.slot === 'result-json' ? 'JSON' : option.slot === 'result-text' ? '文字' : 'PNG'}</label>)}</div><p className="ew-muted">输出只写 /output/result.json、result.txt、result.png 中已声明的文件，每项最多 1 MiB。检查点文件在 /input/workspace/，只读；工作区不保存进程内存。</p></fieldset>;
}

function WebExecution({ namespace, scope, beforePrepare, draftScope }: ExecutionProps) {
  const form=useExecutionFormDraft(namespace,scope,draftScope,'web',parseWebFormDraft,()=>({urls:'',expanded:false}));
  const {urls}=form.value,setURLs=(value:string)=>form.set('urls',value);
  const commands = useExecutionCommands(namespace, scope, 'web'), [reviewed, setReviewed] = useState(false), [runs, setRuns] = useState<WebRun[]>([]), [detail, setDetail] = useState<WebDetail>(), [selected, setSelected] = useState<WebRun>(), [files, setFiles] = useState<{ resource: WebDetail['resources'][number]; blob: Blob }[]>([]);
  const version = useRef(0), selectedRef = useRef<WebRun | undefined>(undefined), resultVersion = useRef(0); selectedRef.current = selected;
  const refresh = useCallback(async () => {
    if (!scope) return;
    const current = ++version.current, original = selectedRef.current, result = resultVersion.current;
    const isCurrent = () => current === version.current && result === resultVersion.current && selectedRef.current?.id === original?.id;
    try {
      const rows = await listWebRuns(scope);
      if (!isCurrent()) return;
      if (original) {
        const actual = await readWebDetail(original);
        if (!isCurrent()) return;
        setDetail(actual);
        if (actual.state !== 'succeeded') { resultVersion.current++; setFiles([]); }
      }
      setRuns(rows);
    } catch (cause) {
      if (!isCurrent()) return;
      resultVersion.current++; setFiles([]); setDetail(undefined); throw cause;
    }
  }, [scope?.projectId, scope?.branchId]);
  useEffect(() => { if (scope) void refresh().catch(cause => commands.setError(executionError(cause))); return () => { version.current++; resultVersion.current++; }; }, [refresh]);
  const openRun = async (run: WebRun) => {
    // An explicit read supersedes any background observation begun before it,
    // including observations of this same Run.
    version.current++;
    const current = ++resultVersion.current;
    selectedRef.current = run; setSelected(run); setFiles([]); setDetail(undefined);
    try {
      const d = await readWebDetail(run);
      if (current !== resultVersion.current) return;
      setDetail(d);
      if (d.state !== 'succeeded') return;
      const verified = [];
      for (const resource of d.resources) {
        if (current !== resultVersion.current) return;
        verified.push({ resource, blob: await readWebResource(run, resource) });
      }
      if (current === resultVersion.current) setFiles(verified);
    } catch (cause) {
      if (current === resultVersion.current) throw cause;
    }
  };
  useEffect(() => { if (!scope || commands.working || !files.length && !runs.some(run => !['succeeded', 'failed', 'cancelled'].includes(run.state))) return; const timer = setTimeout(() => void refresh().catch(cause => commands.setError(executionError(cause))), 4000); return () => clearTimeout(timer); }, [runs, files, commands.working, refresh]);
  useEffect(() => { const check = () => { if (document.visibilityState === 'visible') void refresh().catch(cause => commands.setError(executionError(cause))); }; window.addEventListener('focus',check); document.addEventListener('visibilitychange',check); return () => { window.removeEventListener('focus',check); document.removeEventListener('visibilitychange',check); }; },[refresh]);
  const submit = () => commands.perform(async () => { if (!scope || !reviewed) return; const approved = approvedWebURLs(urls); await beforePrepare?.(); const id = crypto.randomUUID(), body = { id, sessionId: crypto.randomUUID(), ...scope, urls: approved }; await commands.submit(executionCommand('web-create', id, '/sandbox/web-reads', body, `/runs/${id}`)); setReviewed(false); commands.setNotice('公开网页原任务已接收。'); await refresh(); });
  const control = (run: WebRun, kind: string) => commands.perform(async () => { const id = crypto.randomUUID(), body = { messageId: id, kind, expectedPlanRevision: run.planRevision }; await commands.submit(executionCommand('web-control', id, `/runs/${run.id}/inputs`, body, `/runs/${run.id}/inputs`)); await refresh(); });
  return <ExecutionSection open={form.value.expanded} onToggle={value=>form.set('expanded',value)} rootRef={form.root} title="公开网页" icon={<Globe2 size={17} />} description="读取明确指定的公开页面，保存正文与截图。网页内容只作资料，不会执行页面里的指令。">{form.enabled && <EditorDraftStatus snapshot={form.snapshot} onRestore={id => { form.restore(id); setReviewed(false); }} />}{form.positionError && <p role="alert">{form.positionError}</p>}{!scope ? <p className="ew-muted">先选择项目，再读取公开网页。</p> : <><label>公开 HTTPS 地址，一行一个<textarea data-draft-field="web-urls" aria-label="公开网页地址" value={urls} onChange={e => { setURLs(e.target.value); setReviewed(false); }} placeholder="https://example.com/" /></label><p className="ew-muted">限 1–4 个地址；不接受登录、凭据、查询参数、片段或文件上传。</p><label className="ew-review"><input type="checkbox" checked={reviewed} onChange={e => setReviewed(e.target.checked)} />我已核对这些公开地址，允许本次联网读取。</label><div className="ew-actions"><button type="button" className="ew-primary" disabled={!reviewed || commands.working || !!commands.pending} onClick={submit}>保存原请求并读取</button><button type="button" disabled={commands.working} onClick={() => void commands.perform(refresh)}><RefreshCw size={14} />读取原任务</button></div><ExecutionRecovery command={commands.pending} disabled={commands.working} onRead={() => void commands.perform(async () => { await commands.recover(async (command, result) => { if (command.kind === 'web-create') await openRun(result as WebRun); }); await refresh(); })} /><ExecutionMessages {...commands} />{!runs.length && <p className="ew-muted">还没有公开网页任务，已有任务会按原编号恢复。</p>}<div className="ew-history">{runs.map(run => <article key={run.id}><div className="ew-row"><strong>{executionState(run.state)}</strong><small>{executionTime(run.createdAt)}</small></div><p className="ew-wrap">{run.webRead.urls.join('\n')}</p><div className="ew-actions"><button type="button" disabled={commands.working} onClick={() => void commands.perform(() => openRun(run))}>读取原结果</button>{['queued', 'running', 'waiting_external'].includes(run.state) && <button type="button" disabled={commands.working || !!commands.pending} onClick={() => control(run, 'pause')}>暂停后续</button>}{['paused', 'waiting_input', 'interrupted'].includes(run.state) && <button type="button" disabled={commands.working || !!commands.pending} onClick={() => control(run, 'resume')}>继续核对</button>}{!['succeeded', 'failed', 'cancelled'].includes(run.state) && <button type="button" disabled={commands.working || !!commands.pending} onClick={() => control(run, 'cancel')}>停止浏览</button>}</div><details><summary>原任务身份</summary><code>{run.id}</code><p>环境摘要 <code>{run.webRead.profileDigest}</code></p></details></article>)}</div>{selected && detail && <div className="ew-result"><strong>原浏览结果：{executionState(detail.state)}</strong><button type="button" disabled={commands.working} onClick={() => void commands.perform(() => openRun(selected))}>再次读取这个原结果</button><p className="ew-muted">派发 {detail.dispatchCount} 次；{detail.terminationProven ? '执行环境已确认终止' : '执行环境终止尚需核对'}。{detail.errorCode && ` ${detail.errorCode}`}</p>{detail.pages?.map((page, index) => <div key={index}><h4>{page.title || page.url || '原页面'}</h4><pre>{page.text}</pre></div>)}<div className="ew-files">{files.map(file => <VerifiedExecutionFile key={file.resource.slot} {...file} />)}</div></div>}</>}</ExecutionSection>;
}

export function VerifiedExecutionFile({ blob, resource }: { blob: Blob; resource: { slot: string; mediaType: string; sha256: string; size: number } }) {
  const [url, setURL] = useState(''); useEffect(() => { const value = URL.createObjectURL(blob); setURL(value); return () => URL.revokeObjectURL(value); }, [blob]);
  return <div className="ew-file">{resource.mediaType === 'image/png' && url && <img src={url} alt="通过原字节 SHA-256 核验的网页截图" />}<strong>{resource.slot}</strong><small>{resource.size.toLocaleString()} 字节，SHA-256 已核对</small><code>{resource.sha256}</code>{url && <a href={url} download={`${resource.slot}.${resource.mediaType === 'image/png' ? 'png' : resource.mediaType.startsWith('application/json') ? 'json' : 'txt'}`}>下载原文件</a>}</div>;
}
