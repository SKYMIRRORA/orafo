import { useExecutionFormDraft } from '@/lib/orafo/use-execution-form-draft';
import { parseWorkspaceFormDraft } from '@/lib/orafo/execution-form-draft';
import { EditorDraftStatus } from '@/components/editor-draft-status';
import { useCallback, useEffect, useRef, useState } from 'react';
import { HardDrive, RefreshCw } from 'lucide-react';
import { api } from '@/lib/orafo/http';
import { getSnapshot } from '@/lib/orafo/projects';
import { inspectionAssets } from '@/lib/orafo/sandbox-inspection';
import { executionCommand, validExecutionID, sameExecutionScope, listExecutionWorkspaces, listExecutionCheckpoints, type ExecutionCommand, type ExecutionWorkspace, type Checkpoint } from '@/lib/orafo/execution-workbench';
import type { InspectionScope } from '@/lib/orafo/sandbox-inspection';
import { listPythonRuns, getPythonRun, getPythonDetail, readPythonResults, PYTHON_OUTPUTS, pythonSHA256, pythonCodeBytes, pythonJournal, validatePythonIntent, withPythonRequestLock, type PythonJournal, type PythonIntent, type PythonRun, type PythonResult, type PythonOutput } from '@/lib/orafo/python-execution';
import { PythonExecutionResult } from './python-execution';
import { ExecutionSection, ExecutionMessages, ExecutionRecovery, ExecutionCodeEditor, useExecutionCommands, executionError, executionTime, executionState, stableExecutionJSON, asObject, type ExecutionProps } from './execution-workbench';

export const WORKSPACE_CODE = `import json
from pathlib import Path

base = Path('/input/workspace/result.json')
result = json.loads(base.read_text()) if base.exists() else {'count': 0}
result['count'] = result.get('count', 0) + 1
Path('/output/result.json').write_text(json.dumps(result, ensure_ascii=False), encoding='utf-8')
`;
type Continuation = { kind: 'python' | 'restore' | 'checkpoint'; command: ExecutionCommand };

/** A lease receipt can recover only its exact, not-yet-registered successor. */
export function workspaceContinuation(lease: ExecutionCommand, scope: InspectionScope): Continuation {
  const body = asObject(lease.body), next = asObject(lease.continuation) as Continuation, command = asObject(next.command) as ExecutionCommand, request = asObject(command.body), workspaceID = lease.path.split('/')[4];
  if (lease.kind !== 'workspace-lease' || lease.rejectionCode || !validExecutionID(workspaceID) || !validExecutionID(command.id) || command.id === lease.id || lease.path !== `/runtime/sandbox/workspaces/${workspaceID}/leases` || lease.recoveryPath !== `/runtime/sandbox/workspaces/${workspaceID}/commands/${lease.id}` || body.id !== lease.id || request.id !== command.id || !Number.isSafeInteger(body.expectedRevision) || !Number.isSafeInteger(body.expectedEpoch)) throw new Error('原租约与下一步身份无法核对。');
  const binding = next.kind === 'python' ? asObject(request.workspace) : request;
  if (binding.expectedRevision !== body.expectedRevision + 1 || binding.leaseEpoch !== body.expectedEpoch + 1) throw new Error('原租约与下一步版本无法核对。');
  if (next.kind === 'python') {
    if (command.kind !== 'python-create' || command.path !== '/runtime/sandbox/python-executions' || command.recoveryPath !== `/runtime/runs/${command.id}` || !sameExecutionScope(request as InspectionScope, scope) || binding.id !== workspaceID || binding.ownerId !== body.ownerId || request.id !== body.ownerId) throw new Error('原代码与租约范围无法核对。');
    validatePythonIntent(request as PythonIntent);
  } else if (next.kind === 'restore' || next.kind === 'checkpoint') {
    const suffix = next.kind === 'restore' ? 'restore' : 'checkpoints';
    if (command.kind !== `workspace-${next.kind}` || command.path !== `/runtime/sandbox/workspaces/${workspaceID}/${suffix}` || command.recoveryPath !== `/runtime/sandbox/workspaces/${workspaceID}/commands/${command.id}` || (next.kind === 'restore' ? request.ownerId : request.runId) !== body.ownerId) throw new Error('原工作区下一步范围无法核对。');
  } else throw new Error('原租约下一步类型无效。');
  return next;
}
export function recordedWorkspaceContinuations(history: ExecutionCommand[], scope: InspectionScope, pending?: ExecutionCommand) {
  const registered = new Set(history.map(row => row.id));
  return history.filter(row => {
    if (row.kind !== 'workspace-lease' || !row.continuation || row.rejectionCode || row.id === pending?.id) return false;
    try { return !registered.has(workspaceContinuation(row, scope).command.id); } catch { return false; }
  }).reverse();
}

export function verifyWorkspaceContinuationReceipt(lease: ExecutionCommand, value: unknown, scope: InspectionScope) {
  const next = workspaceContinuation(lease, scope), response = asObject(asObject(asObject(value).command).response), request = asObject(next.command.body), binding = next.kind === 'python' ? asObject(request.workspace) : request, original = asObject(lease.body);
  if (response.leaseOwner !== original.ownerId || response.revision !== binding.expectedRevision || response.leaseEpoch !== binding.leaseEpoch || !sameExecutionScope(response.scope, scope)) throw new Error('原租约回执与下一步版本不一致。');
  return next;
}
export function WorkspaceContinuationHistory({ history, scope, pending, disabled, onRead }: { history: ExecutionCommand[]; scope: InspectionScope; pending?: ExecutionCommand; disabled: boolean; onRead: (command: ExecutionCommand) => void }) {
  const originals = recordedWorkspaceContinuations(history, scope, pending);
  return originals.length ? <section aria-label="原租约后的待继续请求"><h4>原租约后的下一步</h4><p className="ew-muted">租约已登记，下一步还未登记。先读取原租约回执，再审阅保留的原请求。</p><div className="ew-history">{originals.map(command => <article key={command.id}><small>{executionTime(command.createdAt)}</small><code>原租约 {command.id}</code><code>原下一步 {workspaceContinuation(command, scope).command.id}</code><button type="button" disabled={disabled} onClick={() => onRead(command)}>读取原租约与下一步</button></article>)}</div></section> : null;
}

export async function rememberWorkspacePythonRequest(journal: PythonJournal, intent: PythonIntent) {
  validatePythonIntent(intent);
  return withPythonRequestLock(journal.key,async () => { const saved = journal.read(), original = saved.requests.find(row => row.id === intent.id); if (original) { if (stableExecutionJSON(original) !== stableExecutionJSON(intent)) throw new Error('原代码记录不可替换。'); return; } journal.write({ ...saved, requests: [JSON.parse(JSON.stringify(intent)) as PythonIntent, ...saved.requests].slice(0,40) }); });
}

export function WorkspaceExecution({ namespace, scope, assets, beforePrepare, draftScope }: ExecutionProps) {
  const form=useExecutionFormDraft(namespace,scope,draftScope,'workspace',parseWorkspaceFormDraft,()=>({expanded:false,codeOpen:false,name:'',workspaceId:'',sourceRunId:'',assetIds:[],code:WORKSPACE_CODE,outputs:[PYTHON_OUTPUTS[0]]}));
  const {name,workspaceId:selectedID,sourceRunId:sourceRun,assetIds:selectedAssets,code,outputs}=form.value;
  const setName=(v:string)=>form.set('name',v),setSelectedID=(v:string)=>form.set('workspaceId',v),setSourceRun=(v:string)=>form.set('sourceRunId',v),setSelectedAssets=(v:string[])=>form.set('assetIds',v),setCode=(v:string)=>form.set('code',v),setOutputs=(v:PythonOutput[]|((old:PythonOutput[])=>PythonOutput[]))=>form.set('outputs',v);
  const commands = useExecutionCommands(namespace, scope, 'workspace'), [workspaces, setWorkspaces] = useState<ExecutionWorkspace[]>([]), [checkpoints, setCheckpoints] = useState<Checkpoint[]>([]), [runs, setRuns] = useState<PythonRun[]>([]), [reviewed, setReviewed] = useState(false), [codeHash, setCodeHash] = useState(''), [ready, setReady] = useState<Continuation>(), [result, setResult] = useState<PythonResult>();
  const version = useRef(0), denied = useRef(new Set<string>()), resultRun = useRef<PythonRun | undefined>(undefined), resultVersion = useRef(0), work = workspaces.find(row => row.id === selectedID), base = checkpoints.find(cp => cp.id === work?.activeCheckpointId);
  const refresh = useCallback(async () => {
    if (!scope) return;
    const current = ++version.current, original = resultRun.current, result = resultVersion.current;
    const isCurrent = () => current === version.current && result === resultVersion.current && resultRun.current?.id === original?.id;
    try {
      const [rows, python] = await Promise.all([listExecutionWorkspaces(scope), listPythonRuns(scope)]);
      const cps = selectedID ? await listExecutionCheckpoints(selectedID) : [];
      if (!isCurrent()) return;
      if (original) {
        const d = await getPythonDetail(original);
        if (!isCurrent()) return;
        if (d.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED' || d.inspection.state !== 'succeeded') {
          // Only an explicit withdrawal permanently denies this exact Run.
          // A pending environment may become readable on a later observation.
          if (d.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED') denied.current.add(original.id);
          resultVersion.current++; setResult(undefined);
        }
      }
      setWorkspaces(rows); setRuns(python); setCheckpoints(cps);
    } catch (cause) {
      if (!isCurrent()) return;
      resultVersion.current++; setResult(undefined); throw cause;
    }
  }, [scope?.projectId, scope?.branchId, selectedID]);
  useEffect(() => { if (scope) void refresh().catch(cause => commands.setError(executionError(cause))); return () => { version.current++; resultVersion.current++; }; }, [refresh]);
  useEffect(() => { let current = true; setCodeHash(''); void pythonSHA256(new TextEncoder().encode(code)).then(hash => { if (current) setCodeHash(hash); }).catch(cause => commands.setError(executionError(cause))); return () => { current = false; }; }, [code]);
  useEffect(() => { if (commands.working || !result && !runs.some(run => !['succeeded', 'failed', 'cancelled'].includes(run.state))) return; const timer = setTimeout(() => void refresh().catch(cause => commands.setError(executionError(cause))), 4000); return () => clearTimeout(timer); }, [runs, result, commands.working, refresh]);
  useEffect(() => { const check = () => { if (document.visibilityState === 'visible') void refresh().catch(cause => commands.setError(executionError(cause))); }; window.addEventListener('focus',check); document.addEventListener('visibilitychange',check); return () => { window.removeEventListener('focus',check); document.removeEventListener('visibilitychange',check); }; },[refresh]);
  const readOriginalResult = (run: PythonRun) => commands.perform(async () => {
    if (denied.current.has(run.id)) throw new Error('原来源已撤回，结果与下载已隐藏。');
    version.current++;
    const v = ++resultVersion.current;
    resultRun.current = run; setResult(undefined);
    try {
      const d = await getPythonDetail(run);
      if (v !== resultVersion.current) return;
      const next = await readPythonResults(run,d,denied.current);
      if (v === resultVersion.current && !denied.current.has(run.id)) setResult(next);
    } catch (cause) {
      if (v === resultVersion.current) throw cause;
    }
  });
  const freshWorkspace = async (id: string) => { const v = await api.request<{ workspace: ExecutionWorkspace }>('GET', `/runtime/sandbox/workspaces/${id}`); if (!scope || v.workspace.id !== id || v.workspace.scope.projectId !== scope.projectId || v.workspace.scope.branchId !== scope.branchId) throw new Error('工作区的原项目范围无法核对。'); return v.workspace; };
  const finishContinuation = async (next: Continuation) => { if (!commands.journal || commands.journal.read().history.some(row => row.id === next.command.id)) { setReady(undefined); throw new Error('这份原请求已登记，请只读取原回执。'); } if (next.kind === 'python') { if (!namespace || !scope) throw new Error('原代码的账户范围未固定。'); await rememberWorkspacePythonRequest(pythonJournal(namespace,scope),next.command.body as PythonIntent); } await commands.submit(next.command); setReady(undefined); setReviewed(false); commands.setNotice(next.kind === 'python' ? '原代码已接入新 Run，工作区输入保持只读。' : next.kind === 'restore' ? '当前文件 base 已恢复，没有启动或重放任何任务。' : '原成功任务的文件检查点已保存。'); await refresh(); };
  const leaseThen = async (current: ExecutionWorkspace, ownerId: string, next: Continuation) => {
    const id = crypto.randomUUID(), command = executionCommand('workspace-lease', id, `/sandbox/workspaces/${current.id}/leases`, { id, ownerId, expectedRevision: current.revision, expectedEpoch: current.leaseEpoch }, `/sandbox/workspaces/${current.id}/commands/${id}`);
    command.continuation = next;
    const receipt = await commands.submit<{ workspace: ExecutionWorkspace }>(command);
    const expected = asObject(next.command.body), expectedLease = next.kind === 'python' ? asObject(expected.workspace) : expected;
    if (receipt.workspace.leaseOwner !== ownerId || receipt.workspace.revision !== expectedLease.expectedRevision || receipt.workspace.leaseEpoch !== expectedLease.leaseEpoch) throw new Error('原租约版本无法与下一步核对。');
    setReady(next); await finishContinuation(next);
  };
  const create = () => commands.perform(async () => { if (!scope || !name.trim()) return; const id = crypto.randomUUID(); const response = await commands.submit<{ workspace: ExecutionWorkspace }>(executionCommand('workspace-create', id, '/sandbox/workspaces', { id, ...scope, name: name.trim() }, `/sandbox/workspaces/${id}`)); setSelectedID(response.workspace.id); setName(''); setWorkspaces(rows => [response.workspace, ...rows.filter(row => row.id !== id)]); commands.setNotice('文件工作区已创建。'); });
  const start = () => commands.perform(async () => {
    if (!scope || !work || !reviewed || !codeHash || pythonCodeBytes(code) > 32768) return;
    await beforePrepare?.(); const available = inspectionAssets(await getSnapshot(scope.projectId), scope), current = await freshWorkspace(work.id), bases = await listExecutionCheckpoints(work.id), checkpoint = bases.find(cp => cp.id === current.activeCheckpointId);
    if (!selectedAssets.length || selectedAssets.some(id => !available.some(asset => asset.id === id)) || !outputs.length || !code.trim()) throw new Error('代码、原件或输出声明已变化，请重新核对。');
    if (checkpoint?.sources.some(source => !selectedAssets.includes(source.assetId))) throw new Error('请保留当前检查点的全部原素材，来源不能从后续任务中移除。');
    const id = crypto.randomUUID(), body: PythonIntent = { id, sessionId: crypto.randomUUID(), ...scope, assetIds: [...selectedAssets], code, outputs: outputs.map(v => ({ ...v })), workspace: { id: current.id, checkpointId: current.activeCheckpointId ?? '', expectedRevision: current.revision + 1, leaseEpoch: current.leaseEpoch + 1, ownerId: id, profileDigest: current.profileDigest, ...(checkpoint ? { checkpointSHA256: checkpoint.sha256 } : {}) } };
    await leaseThen(current, id, { kind: 'python', command: executionCommand('python-create', id, '/sandbox/python-executions', body, `/runs/${id}`) });
  });
  const save = () => commands.perform(async () => {
    if (!scope || !work || !sourceRun) return; const original = await getPythonRun(sourceRun, scope), current = await freshWorkspace(work.id); if (original.state !== 'succeeded') throw new Error('只能保存已成功完成的原 Python Run。');
    const id = crypto.randomUUID(), existing = original.sandboxInspection.python.workspace;
    if (existing) {
      if (existing.id !== current.id || existing.expectedRevision !== current.revision || existing.leaseEpoch !== current.leaseEpoch || current.leaseOwner !== original.id) throw new Error('原任务的工作区版本或租约已失效，不能改名另存。');
      await finishContinuation({ kind: 'checkpoint', command: executionCommand('workspace-checkpoint', id, `/sandbox/workspaces/${current.id}/checkpoints`, { id, runId: original.id, expectedRevision: current.revision, leaseEpoch: current.leaseEpoch }, `/sandbox/workspaces/${current.id}/commands/${id}`) });
    } else {
      if (current.activeCheckpointId) throw new Error('已有 base 的工作区只接受从当前 base 执行的后续结果。');
      await leaseThen(current, original.id, { kind: 'checkpoint', command: executionCommand('workspace-checkpoint', id, `/sandbox/workspaces/${current.id}/checkpoints`, { id, runId: original.id, expectedRevision: current.revision + 1, leaseEpoch: current.leaseEpoch + 1 }, `/sandbox/workspaces/${current.id}/commands/${id}`) });
    }
  });
  const restore = (checkpoint: Checkpoint) => commands.perform(async () => { if (!work) return; const current = await freshWorkspace(work.id), id = crypto.randomUUID(); await leaseThen(current, checkpoint.sourceRunId, { kind: 'restore', command: executionCommand('workspace-restore', id, `/sandbox/workspaces/${current.id}/restore`, { id, checkpointId: checkpoint.id, expectedRevision: current.revision + 1, leaseEpoch: current.leaseEpoch + 1, ownerId: checkpoint.sourceRunId }, `/sandbox/workspaces/${current.id}/commands/${id}`) }); });
  const recover = () => commands.perform(async () => { await commands.recover(async (command, value) => { if (command.continuation && scope) { setReady(verifyWorkspaceContinuationReceipt(command, value, scope)); commands.setNotice('原租约已找到。请审阅已保存请求后，明确继续下一步。'); } else { setReady(undefined); } }); await refresh(); });
  const readContinuation = (command: ExecutionCommand) => commands.perform(async () => { if (!scope || !commands.journal) return; const found = recordedWorkspaceContinuations(commands.journal.read().history, scope, commands.journal.read().pending).find(row => row.id === command.id); if (!found) throw new Error('这份下一步已登记，请只读取原回执。'); const value = await commands.readRecorded(command), next = verifyWorkspaceContinuationReceipt(command, value, scope); const current = await freshWorkspace(command.path.split('/')[4]), expected = asObject(next.command.body), binding = next.kind === 'python' ? asObject(expected.workspace) : expected; if (current.revision !== binding.expectedRevision || current.leaseEpoch !== binding.leaseEpoch || current.leaseOwner !== asObject(command.body).ownerId || !current.leaseExpiresAt || Date.parse(current.leaseExpiresAt) <= Date.now()) throw new Error('原租约已失效，保留原请求但不能继续提交。'); setReady(next); setSelectedID(current.id); commands.setNotice('已核对原租约回执。请审阅完整原请求，明确继续尚未登记的下一步。'); });
  const eligible = runs.filter(run => run.state === 'succeeded' && (run.sandboxInspection.python.workspace?.id === work?.id || !work?.activeCheckpointId && !run.sandboxInspection.python.workspace));
  const disabled = commands.working || !!commands.pending || !!ready;
  return <ExecutionSection open={form.value.expanded} onToggle={value=>form.set('expanded',value)} rootRef={form.root} title="持久工作区" icon={<HardDrive size={17} />} description="把成功脚本的文件显式保存为检查点，在新任务中只读接续；恢复只改变文件 base。">{form.enabled && <EditorDraftStatus snapshot={form.snapshot} onRestore={id => { form.restore(id); setReviewed(false); }} />}{form.positionError && <p role="alert">{form.positionError}</p>}{!scope ? <p className="ew-muted">先选择项目，再创建文件工作区。</p> : <><div className="ew-inline"><label>工作区名称<input data-draft-field="workspace-name" aria-label="工作区名称" value={name} maxLength={80} onChange={e => setName(e.target.value)} /></label><button type="button" disabled={disabled || !name.trim()} onClick={create}>创建工作区</button></div><div className="ew-inline"><label>当前文件工作区<select aria-label="当前文件工作区" value={selectedID} disabled={disabled} onChange={e => { setSelectedID(e.target.value); setCheckpoints([]); setReviewed(false); setResult(undefined); }}><option value="">选择工作区</option>{workspaces.map(row => <option key={row.id} value={row.id}>{row.name}</option>)}</select></label><button type="button" disabled={commands.working} onClick={() => void commands.perform(refresh)}><RefreshCw size={14} />读取原记录</button></div>{!workspaces.length && <p className="ew-muted">当前项目还没有文件工作区。</p>}<ExecutionRecovery command={commands.pending} disabled={commands.working} onRead={recover} /><ExecutionMessages {...commands} /><WorkspaceContinuationHistory history={commands.history} scope={scope} pending={commands.pending} disabled={commands.working || !!commands.pending || !!ready} onRead={readContinuation} />{ready && <div className="ew-notice"><p>原租约后的下一步尚未提交，请核对下面这份已保存的完整请求。</p><pre>{JSON.stringify(ready.command.body, null, 2)}</pre><button type="button" disabled={commands.working || !!commands.pending} onClick={() => void commands.perform(() => finishContinuation(ready))}>继续这一份已审阅请求</button><button type="button" disabled={commands.working} onClick={() => setReady(undefined)}>收起原请求</button></div>}{work && <><div className="ew-workspace-meta"><strong>{work.name}</strong><span>版本 {work.revision}，租约代次 {work.leaseEpoch}</span><small>保留至 {executionTime(work.expiresAt)}；最多 10 个检查点</small><code>{work.id}</code><small>当前 base：{work.activeCheckpointId || '空工作区'}</small></div><div className="ew-history">{checkpoints.map(cp => <article key={cp.id}><div className="ew-row"><strong>{cp.id === work.activeCheckpointId ? '当前文件 base' : '已保存检查点'}</strong><small>{executionTime(cp.createdAt)}</small></div><code>{cp.id}</code><p>{cp.files.map(file => `${file.slot} ${file.size}字节`).join('，')}</p><details><summary>来源、环境与文件摘要</summary><pre>{JSON.stringify(cp, null, 2)}</pre></details><button type="button" disabled={disabled} onClick={() => restore(cp)}>恢复这个检查点</button></article>)}</div>{!checkpoints.length && <p className="ew-muted">空工作区可以保存一次既有成功脚本结果，或执行下方明确提交的新代码。</p>}<div className="ew-inline"><label>保存成功 Python 的原结果<select aria-label="保存检查点的原 Python Run" value={sourceRun} disabled={disabled} onChange={e => setSourceRun(e.target.value)}><option value="">选择成功原任务</option>{eligible.map(run => <option key={run.id} value={run.id}>{executionTime(run.createdAt)} · {run.id.slice(0, 8)}</option>)}</select></label><button type="button" disabled={disabled || !sourceRun} onClick={save}>显式保存检查点</button></div><details className="ew-compose" open={form.value.codeOpen} onToggle={event=>{if(event.currentTarget.open!==form.value.codeOpen)form.set('codeOpen',event.currentTarget.open);}}><summary>从当前工作区执行新 Python</summary><p className="ew-muted">{base ? `当前 base 有 ${base.files.length} 项只读文件，原 ${base.sources.length} 项来源必须保留。` : '当前没有检查点文件，新脚本从空工作区开始。'} 每个新任务独立运行，确认保存后才更新 base。默认示例只递增 JSON 的 count 字段；没有 count 时从 0 开始。</p><ExecutionCodeEditor assets={assets} selected={selectedAssets} onSelected={ids => { setSelectedAssets(ids); setReviewed(false); }} code={code} onCode={v => { setCode(v); setReviewed(false); }} outputs={outputs} onOutputs={v => { setOutputs(v); setReviewed(false); }} disabled={disabled} /><p className="ew-hash">代码 SHA-256 <code>{codeHash || '正在核验'}</code></p><label className="ew-review"><input type="checkbox" checked={reviewed} disabled={disabled} onChange={e => setReviewed(e.target.checked)} />我已审阅这份代码、原件、当前 base 和输出，确认执行这一份。</label><button type="button" className="ew-primary" disabled={disabled || !reviewed || !selectedAssets.length || !outputs.length || !codeHash || pythonCodeBytes(code) > 32768} onClick={start}>取得租约并执行原代码</button></details><details><summary>当前项目的原 Python 任务与结果</summary>{runs.map(run => <div className="ew-run-line" key={run.id}><span>{executionState(run.state)} · {executionTime(run.createdAt)}</span><code>{run.id}</code>{run.state === 'succeeded' && <button type="button" disabled={commands.working} onClick={() => readOriginalResult(run)}>核验并读取原结果</button>}</div>)}</details>{result && <PythonExecutionResult result={result} />}</>}</>}</ExecutionSection>;
}
