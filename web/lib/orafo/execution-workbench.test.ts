import { afterEach, describe, expect, it, vi } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { ExecutionWorkbench, validateExecutionResponse, VerifiedExecutionFile } from '@/components/assistant/execution-workbench';
import { rememberWorkspacePythonRequest, recordedWorkspaceContinuations, workspaceContinuation, verifyWorkspaceContinuationReceipt, WorkspaceContinuationHistory, WORKSPACE_CODE } from '@/components/assistant/workspace-execution';
import { CollaborationPreparationHistory, CollaborationRoleStatus, CollaborationRoleSummary } from '@/components/assistant/collaboration-execution';
import { affectedCollaborationTasks, approvedWebURLs, executionCommand, executionJournal, recordedCollaborations, readCollaborationRoleRuns, listWebRuns, readWebResource, COLLABORATION_LIMITS, type CollaborationTask, type CollaborationPlan, type CollaborationRequest } from './execution-workbench';
import { api, OrafoApiError, type Http } from './http';
import { pythonSHA256, pythonJournal, type PythonIntent } from './python-execution';

const id = (n: number) => `e0000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const scope = { projectId: id(1), branchId: id(2) };
const storage = () => { const data = new Map<string, string>(); return { getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => { data.set(key, value); } }; };
const transport = (request = vi.fn(), requestBlob = vi.fn()) => ({ request, requestBlob }) as Pick<Http, 'request' | 'requestBlob'>;
const webCommand = () => executionCommand('web-create', id(3), '/sandbox/web-reads', { id: id(3), sessionId: id(4), ...scope, urls: ['https://example.com/'] }, `/runs/${id(3)}`);
const webRun = () => ({ id: id(3), scope, webRead: { operationId: id(5), urls: ['https://example.com/'], profileDigest: 'a'.repeat(64) }, state: 'queued' });
const preparedCommand = () => executionCommand('collaboration-prepare', id(60), '/collaborations/prepare', { commandId: id(60), ...scope, targetObjectId: id(61), expectedObjectRevision: 1, goal: '保留原协作目标', urls: ['https://example.com/'], python: { assetIds: [id(62)], code: "print('original reviewed code')", outputs: [{ slot: 'result-json', mediaType: 'application/json' }] }, limits: { ...COLLABORATION_LIMITS } }, `/collaborations/preparations/${id(60)}`);
const preparedReceipt = () => ({ commandId: id(60), scope, request: preparedCommand().body, codeSHA256: 'a'.repeat(64), inputDigest: 'b'.repeat(64), model: 'frozen-model', quote: { maxCredits: 1860, digest: 'c'.repeat(64) }, roles: [] });
const leaseWithSuccessor = () => {
  const ownerId = id(73), workspaceID = id(72), command = executionCommand('workspace-lease', id(70), `/sandbox/workspaces/${workspaceID}/leases`, { id: id(70), ownerId, expectedRevision: 3, expectedEpoch: 1 }, `/sandbox/workspaces/${workspaceID}/commands/${id(70)}`);
  command.continuation = { kind: 'python', command: executionCommand('python-create', ownerId, '/sandbox/python-executions', { id: ownerId, sessionId: id(74), ...scope, code: WORKSPACE_CODE, assetIds: [id(75)], outputs: [{ slot: 'result-json', mediaType: 'application/json' }], workspace: { id: workspaceID, checkpointId: '', ownerId, expectedRevision: 4, leaseEpoch: 2, profileDigest: 'a'.repeat(64) } }, `/runs/${ownerId}`) };
  return command;
};
const leaseReceipt = async () => ({ command: { id: id(70), kind: 'lease', requestHash: await pythonSHA256(new TextEncoder().encode(JSON.stringify(leaseWithSuccessor().body))), response: { id: id(72), scope, revision: 4, leaseEpoch: 2, leaseOwner: id(73) } } });
afterEach(() => vi.restoreAllMocks());

describe('execution workbench durable original commands', () => {
  it('records an explicit unavailable research executor before admission without leaving an unknown pointer', async () => {
    const journal = executionJournal('research-not-configured', scope, storage()), command = preparedCommand();
    const request = vi.fn().mockRejectedValue(new OrafoApiError(503, { code: 'COLLABORATION_TOOL_UNAVAILABLE', message: '实际工具未配置，未准入模型费用' }));
    await expect(journal.submit(command, transport(request))).rejects.toThrow('未配置');
    expect(journal.read().pending).toBeUndefined();
    expect(journal.read().history).toEqual([{ ...command, rejectionCode: 'COLLABORATION_TOOL_UNAVAILABLE' }]);
    expect(request).toHaveBeenCalledTimes(1);
  });
  it('retains an unrelated 503 as unknown and sends no second research preparation', async () => {
    const journal = executionJournal('research-unknown-503', scope, storage()), command = preparedCommand();
    const request = vi.fn().mockRejectedValue(new OrafoApiError(503, { code: 'dependency_unavailable', message: '原响应尚未核对' }));
    await expect(journal.submit(command, transport(request))).rejects.toThrow();
    expect(journal.read().pending).toEqual(command);
    await expect(journal.submit({ ...command, id: id(90) }, transport(request))).rejects.toThrow('原回执');
    expect(request).toHaveBeenCalledTimes(1);
  });
  it('shares the exact workspace source with the existing Python history without replacing unknown work', async () => {
    const journal = pythonJournal('shared-owner',scope,storage()), original: PythonIntent = { ...scope,id:id(40),sessionId:id(41),assetIds:[id(42)],code:'print(1)',outputs:[{slot:'result-json',mediaType:'application/json'}] }, next: PythonIntent = { ...original,id:id(43),sessionId:id(44),workspace:{id:id(45),checkpointId:'',ownerId:id(43),expectedRevision:2,leaseEpoch:1} };
    journal.write({ pending: original,requests:[original],controls:[] }); await rememberWorkspacePythonRequest(journal,next); expect(journal.read().pending).toEqual(original); expect(journal.read().requests).toEqual([next,original]); await expect(rememberWorkspacePythonRequest(journal,{...next,code:'print(2)'})).rejects.toThrow('不可替换');
  });
  it('persists the entire original request before the only POST and recovers by exact GET', async () => {
    const local = storage(), journal = executionJournal('owner', scope, local), command = webCommand();
    const request = vi.fn(async (method: string, path: string, body?: unknown) => {
      if (method === 'POST') { expect(journal.read().pending).toEqual(command); expect(body).toEqual(command.body); throw new Error('reply lost'); }
      expect(path).toBe(command.recoveryPath); return webRun();
    });
    await expect(journal.submit(command, transport(request))).rejects.toThrow('reply lost');
    expect(journal.read().pending?.id).toBe(command.id);
    const recovered = await journal.recover(transport(request), (value, original) => validateExecutionResponse(value, original, scope, true));
    expect(recovered?.command).toEqual(command); expect(journal.read().pending).toBeUndefined(); expect(journal.read().history).toEqual([command]);
    expect(request.mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });
  it('keeps unknown original IDs on 404 and blocks every new POST', async () => {
    const journal = executionJournal('missing', scope, storage()), request = vi.fn().mockRejectedValue(new OrafoApiError(404, { code: 'NOT_FOUND', message: 'original receipt missing' })), command = webCommand();
    await expect(journal.submit(command, transport(request))).rejects.toThrow();
    await expect(journal.recover(transport(request))).rejects.toThrow();
    await expect(journal.submit({ ...command, id: id(9) }, transport(request))).rejects.toThrow('原回执');
    expect(journal.read().pending).toEqual(command); expect(request.mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });
  it('validates a successful-looking POST before removing pending', async () => {
    const journal = executionJournal('mismatch', scope, storage()), command = webCommand(), request = vi.fn(async () => ({ run: { ...webRun(), scope: { ...scope, branchId: id(20) } } }));
    await expect(journal.submit(command, transport(request), (value, original) => validateExecutionResponse(value, original, scope))).rejects.toThrow('范围');
    expect(journal.read().pending?.id).toBe(command.id);
  });
  it('serializes same-scope writers and does not replace an uncertain request', async () => {
    const local = storage(), a = executionJournal('same', scope, local), b = executionJournal('same', scope, local), request = vi.fn(async () => { await Promise.resolve(); throw new Error('lost'); });
    await Promise.allSettled([a.submit(webCommand(), transport(request)), b.submit({ ...webCommand(), id: id(30) }, transport(request))]);
    expect(request).toHaveBeenCalledTimes(1); expect(a.read().pending?.id).toBe(id(3));
  });
  it('checks lease command receipt against the full original request hash', async () => {
    const body = { id: id(7), ownerId: id(8), expectedRevision: 3, expectedEpoch: 1 }, command = executionCommand('workspace-lease', body.id, `/sandbox/workspaces/${id(6)}/leases`, body, `/sandbox/workspaces/${id(6)}/commands/${body.id}`), receipt = { command: { id: body.id, kind: 'lease', requestHash: await pythonSHA256(new TextEncoder().encode(JSON.stringify(body))), response: { id: id(6), scope } } };
    await expect(validateExecutionResponse(receipt, command, scope, true)).resolves.toBeUndefined();
    await expect(validateExecutionResponse(receipt, { ...command, body: { ...body, ownerId: id(99) } }, scope, true)).rejects.toThrow('摘要');
    await expect(validateExecutionResponse({ command: { ...receipt.command, id: id(90) } }, command, scope, true)).rejects.toThrow();
  });
  it('does not mistake later Run state or another control for the original receipt', async () => {
    const body = { messageId: id(8), kind: 'cancel', expectedPlanRevision: 2 }, command = executionCommand('web-control', body.messageId, `/runs/${id(3)}/inputs`, body, `/runs/${id(3)}/inputs`);
    await expect(validateExecutionResponse({ state: 'cancelled' }, command, scope, true)).rejects.toThrow('尚未找到');
    await expect(validateExecutionResponse({ inputs: [{ ...body, runId: id(30), receipt: 'applied' }] }, command, scope, true)).rejects.toThrow('不属于');
    await expect(validateExecutionResponse({ inputs: [{ ...body, runId: id(3), receipt: 'applied' }] }, command, scope, true)).resolves.toBeUndefined();
  });
  it('retains a lease continuation without posting it during recovery', async () => {
    const journal = executionJournal('continuation', scope, storage()), command = webCommand(); command.continuation = { kind: 'python', command: { id: id(44), body: { code: "print('exact')" } } };
    const request = vi.fn().mockRejectedValueOnce(new Error('lost')).mockResolvedValueOnce(webRun());
    await expect(journal.submit(command, transport(request))).rejects.toThrow(); const read = await journal.recover(transport(request));
    expect(read?.command.continuation).toEqual(command.continuation); expect(request.mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });
  it('records a definite pre-commit lease refusal without confusing it with unknown', async () => {
    const journal = executionJournal('refused',scope,storage()), command = executionCommand('workspace-lease',id(7),`/sandbox/workspaces/${id(6)}/leases`,{id:id(7),ownerId:id(8),expectedRevision:1,expectedEpoch:0},`/sandbox/workspaces/${id(6)}/commands/${id(7)}`), request = vi.fn().mockRejectedValue(new OrafoApiError(409,{code:'WORKSPACE_LEASE_BUSY',message:'original writer still active'}));
    await expect(journal.submit(command,transport(request))).rejects.toThrow(); expect(journal.read().pending).toBeUndefined(); expect(journal.read().history[0]).toEqual({...command,rejectionCode:'WORKSPACE_LEASE_BUSY'}); expect(request).toHaveBeenCalledTimes(1);
  });
});

describe('successful response then refresh recovery', () => {
  it('finds the original successful preparation after reload and reads only its exact ID', async () => {
    const local = storage(), command = preparedCommand(), before = executionJournal('prepared-refresh', scope, local), request = vi.fn().mockResolvedValue(preparedReceipt());
    await before.submit(command, transport(request), (value, original) => validateExecutionResponse(value, original, scope));
    const after = executionJournal('prepared-refresh', scope, local), saved = after.read();
    expect(saved.pending).toBeUndefined(); expect(recordedCollaborations(saved.history)).toEqual([command]);
    const read = await after.readRecorded(command, transport(request), (value, original) => validateExecutionResponse(value, original, scope, true));
    expect(read).toEqual(preparedReceipt()); expect(request.mock.calls.map(call => call.slice(0, 2))).toEqual([['POST', command.path], ['GET', command.recoveryPath]]);
    await expect(after.submit(command, transport(request))).rejects.toThrow('已登记'); expect(request).toHaveBeenCalledTimes(2);
  });
  it('rejects changed code or scope on historical GET without creating another preparation', async () => {
    const local = storage(), command = preparedCommand(), journal = executionJournal('prepared-mismatch', scope, local), request = vi.fn().mockResolvedValue(preparedReceipt());
    await journal.submit(command, transport(request)); request.mockClear(); request.mockResolvedValue({ ...preparedReceipt(), scope: { ...scope, branchId: id(99) } });
    await expect(journal.readRecorded(command, transport(request), (value, original) => validateExecutionResponse(value, original, scope, true))).rejects.toThrow('原请求');
    await expect(journal.readRecorded({ ...command, body: { ...(command.body as object), python: { code: 'different' } } }, transport(request))).rejects.toThrow('已变化');
    expect(request.mock.calls.map(call => call[0])).toEqual(['GET']); expect(journal.read().history).toEqual([command]);
  });
  it.each([[404, 'NOT_FOUND'], [409, 'COLLABORATION_SOURCE_CONFLICT'], [410, 'WORKSPACE_EXPIRED']])('retains the original preparation on historical GET failure %s/%s without preparing or repricing', async (status, code) => {
    const local = storage(), original = preparedCommand(), journal = executionJournal(`prepared-failure-${status}`, scope, local), request = vi.fn().mockResolvedValue(preparedReceipt());
    await journal.submit(original, transport(request)); request.mockClear(); request.mockRejectedValue(new OrafoApiError(status as number, { code: code as string, message: '原准备已失效，请保留原编号' }));
    const after = executionJournal(`prepared-failure-${status}`, scope, local);
    await expect(after.readRecorded(original, transport(request), (value, command) => validateExecutionResponse(value, command, scope, true))).rejects.toThrow('已失效');
    expect(after.read()).toEqual({ history: [original] }); expect(recordedCollaborations(after.read().history)).toEqual([original]); expect(request.mock.calls.map(call => call.slice(0, 2))).toEqual([['GET', original.recoveryPath]]);
  });
  it('blocks a second successful same-ID preparation POST from another tab even with changed payload', async () => {
    const local = storage(), a = executionJournal('same-preparation-tabs', scope, local), b = executionJournal('same-preparation-tabs', scope, local), original = preparedCommand(), request = vi.fn().mockResolvedValue(preparedReceipt());
    const results = await Promise.allSettled([a.submit(original, transport(request)), b.submit(original, transport(request))]);
    expect(results.map(result => result.status).sort()).toEqual(['fulfilled', 'rejected']); expect(request).toHaveBeenCalledTimes(1);
    await expect(b.submit({ ...original, body: { ...(original.body as object), goal: 'changed' } }, transport(request))).rejects.toThrow('已登记'); expect(a.read().history).toEqual([original]); expect(request).toHaveBeenCalledTimes(1);
  });
  it('does not offer a new admission for a preparation with an already registered admission', () => {
    const original = preparedCommand(), admission = executionCommand('collaboration-admit', id(65), '/collaborations/admit', { commandId: id(65), prepareCommandId: original.id }, `/collaborations/admissions/${id(65)}`);
    expect(recordedCollaborations([original], original)).toEqual([]); expect(recordedCollaborations([{ ...original, rejectionCode: 'COLLABORATION_INPUT_INVALID' }])).toEqual([]); expect(recordedCollaborations([original, admission], admission)).toEqual([]);
  });
  it('finds an exact original successor after successful lease response and process loss without sending it', async () => {
    const local = storage(), lease = leaseWithSuccessor(), request = vi.fn().mockResolvedValue({ workspace: (await leaseReceipt()).command.response }), before = executionJournal('lease-refresh', scope, local);
    await before.submit(lease, transport(request));
    const after = executionJournal('lease-refresh', scope, local), saved = after.read();
    expect(saved.pending).toBeUndefined(); expect(recordedWorkspaceContinuations(saved.history, scope)).toEqual([lease]); request.mockResolvedValue(await leaseReceipt());
    const result = await after.readRecorded(lease, transport(request), (value, original) => validateExecutionResponse(value, original, scope, true));
    const next = verifyWorkspaceContinuationReceipt(lease, result, scope);
    expect(next.command.id).toBe(id(73)); expect((next.command.body as PythonIntent).code).toBe(WORKSPACE_CODE); expect(request.mock.calls.map(call => call[0])).toEqual(['POST', 'GET']); expect(after.read().history).toEqual([lease]);
  });
  it('hides a successor once its exact command has been registered, including an unknown POST', async () => {
    const local = storage(), lease = leaseWithSuccessor(), journal = executionJournal('lease-unknown-next', scope, local), request = vi.fn().mockResolvedValue({});
    await journal.submit(lease, transport(request)); const next = workspaceContinuation(lease, scope); request.mockRejectedValue(new Error('successor reply lost'));
    await expect(journal.submit(next.command, transport(request))).rejects.toThrow('lost'); const after = executionJournal('lease-unknown-next', scope, local);
    expect(recordedWorkspaceContinuations(after.read().history, scope, after.read().pending)).toEqual([]); expect(after.read().pending?.id).toBe(id(73));
    await expect(after.submit(next.command, transport(request))).rejects.toThrow('原回执'); expect(request).toHaveBeenCalledTimes(2);
  });
  it('sends the original successor only once across two recovered tabs', async () => {
    const local = storage(), a = executionJournal('successor-tabs', scope, local), b = executionJournal('successor-tabs', scope, local), lease = leaseWithSuccessor(), request = vi.fn().mockResolvedValue({});
    await a.submit(lease, transport(request)); request.mockClear(); const next = workspaceContinuation(lease, scope);
    const results = await Promise.allSettled([a.submit(next.command, transport(request)), b.submit(next.command, transport(request))]);
    expect(results.map(result => result.status).sort()).toEqual(['fulfilled', 'rejected']); expect(request).toHaveBeenCalledTimes(1); expect(request.mock.calls[0]).toEqual(['POST', next.command.path, next.command.body]); expect(recordedWorkspaceContinuations(b.read().history, scope)).toEqual([]);
  });
  it('rejects cross-scope, old epoch, changed owner and mismatched lease receipts', async () => {
    const lease = leaseWithSuccessor(); expect(() => workspaceContinuation(lease, { ...scope, branchId: id(90) })).toThrow('范围');
    const wrong = structuredClone(lease); (wrong.continuation as any).command.body.workspace.leaseEpoch = 1; expect(() => workspaceContinuation(wrong, scope)).toThrow('版本');
    const wrongOwner = structuredClone(lease); (wrongOwner.continuation as any).command.body.workspace.ownerId = id(90); expect(() => workspaceContinuation(wrongOwner, scope)).toThrow('范围');
    const receipt = await leaseReceipt(); receipt.command.response.leaseEpoch = 3; expect(() => verifyWorkspaceContinuationReceipt(lease, receipt, scope)).toThrow('版本');
    expect(recordedWorkspaceContinuations([wrong, wrongOwner, { ...lease, rejectionCode: 'WORKSPACE_LEASE_BUSY' }], scope)).toEqual([]);
  });
  it('renders both original GET-only recovery controls without requests or approval', () => {
    const request = vi.spyOn(api, 'request'), read = vi.fn(), collaboration = renderToStaticMarkup(createElement(CollaborationPreparationHistory, { commands: [preparedCommand()], disabled: false, onRead: read })), workspace = renderToStaticMarkup(createElement(WorkspaceContinuationHistory, { history: [leaseWithSuccessor()], scope, disabled: false, onRead: read }));
    expect(collaboration).toContain('读取这份原准备'); expect(collaboration).toContain('保留原协作目标'); expect(collaboration).toContain(id(60)); expect(collaboration).not.toContain('按原报价批准并启动'); expect(collaboration).not.toContain('checked');
    expect(workspace).toContain('读取原租约与下一步'); expect(workspace).toContain(id(73)); expect(workspace).not.toContain('继续这一份已审阅请求'); expect(request).not.toHaveBeenCalled(); expect(read).not.toHaveBeenCalled();
  });
});

describe('public addresses and verified result bytes', () => {
  it('finds older original web Runs beyond the first page using scoped GET pagination', async () => {
    const newer = { ...webRun(), id: id(89) }, request = vi.spyOn(api, 'request').mockResolvedValueOnce({ runs: [newer], nextCursor: 'older-web' }).mockResolvedValueOnce({ runs: [webRun()] });
    await expect(listWebRuns(scope)).resolves.toEqual([newer, webRun()]); expect(request.mock.calls.map(call => call[0])).toEqual(['GET', 'GET']); expect(request.mock.calls[1][1]).toContain('cursor=older-web');
  });
  it('accepts one to four exact canonical HTTPS URLs', () => { expect(approvedWebURLs('https://example.com/\nhttps://www.iana.org/domains/reserved')).toEqual(['https://example.com/', 'https://www.iana.org/domains/reserved']); });
  it.each(['', 'https://example.com', 'http://example.com/', 'https://name:pass@example.com/', 'https://example.com/?q=private', 'https://example.com/#upload', 'https://example.com:8443/', 'https://127.0.0.1/', 'https://example.com/\nhttps://example.com/'])('rejects an unapproved address list %s', value => expect(() => approvedWebURLs(value)).toThrow());
  it('verifies actual text bytes and MIME parameters before download', async () => {
    const blob = new Blob(['<script>untrusted</script>'], { type: 'text/plain;charset=utf-8' }), resource = { slot: 'page-0-text', mediaType: 'text/plain; charset=utf-8', size: blob.size, sha256: await pythonSHA256(new Uint8Array(await blob.arrayBuffer())), url: `/api/v1/runtime/runs/${id(3)}/web-read/resources/page-0-text` }, requestBlob = vi.fn(async () => blob);
    await expect(readWebResource(webRun() as any, resource, transport(vi.fn(), requestBlob))).resolves.toBe(blob);
    await expect(readWebResource(webRun() as any, { ...resource, sha256: '0'.repeat(64) }, transport(vi.fn(), requestBlob))).rejects.toThrow('摘要');
    await expect(readWebResource(webRun() as any, { ...resource, url: 'https://other.example/private' }, transport(vi.fn(), requestBlob))).rejects.toThrow('地址');
  });
});

describe('dependency closure and honest component states', () => {
  const task = (n: number, localId: string, dependsOn: string[]): CollaborationTask => ({ id: id(n), runId: id(n + 20), revision: 1, generation: 1, state: 'delivered', spec: { localId, roleId: localId, dependsOn } });
  it('previews all BFS descendants while retaining independent tasks', () => {
    const tasks = [task(10, 'research', []), task(11, 'execute', ['research']), task(12, 'review', ['execute']), task(13, 'independent', [])];
    expect(affectedCollaborationTasks(tasks, [id(10)]).map(row => row.id)).toEqual([id(10), id(11), id(12)]);
    expect(affectedCollaborationTasks(tasks, [id(11)]).map(row => row.id)).toEqual([id(11), id(12)]);
  });
  it('renders real-scope empty UI without any request or automatic approval', () => {
    const request = vi.spyOn(api, 'request'), requestBlob = vi.spyOn(api, 'requestBlob');
    const html = renderToStaticMarkup(createElement(ExecutionWorkbench, { namespace: 'real-owner', scope, assets: [] }));
    expect(html).toContain('公开网页'); expect(html).toContain('持久工作区'); expect(html).toContain('多智能体协作'); expect(html).toContain('真实对象'); expect(html).toContain('没有可用媒体原件');
    expect(html).not.toContain('aria-label="冻结方案与报价审阅"'); expect(request).not.toHaveBeenCalled(); expect(requestBlob).not.toHaveBeenCalled();
  });
  it('gives an explicit project empty state instead of invented targets', () => {
    const html = renderToStaticMarkup(createElement(ExecutionWorkbench, { namespace: null, assets: [] }));
    expect(html).toContain('先选择项目'); expect(html).not.toContain('冻结方案并读取报价');
  });
  it('escapes resource text and never mounts untrusted HTML', () => {
    const html = renderToStaticMarkup(createElement(VerifiedExecutionFile, { blob: new Blob(['raw']), resource: { slot: '<script>BAD()</script>', mediaType: 'text/plain', sha256: 'f'.repeat(64), size: 3 } }));
    expect(html).toContain('&lt;script&gt;BAD()&lt;/script&gt;'); expect(html).not.toContain('<script>BAD()'); expect(html).not.toContain('iframe');
  });
});

describe('collaboration capacity and observed original role Runs', () => {
  const plan = (): CollaborationPlan => ({ id: id(80), runId: id(81), state: 'running', revision: 3, scope, tasks: [0, 1, 2].map(index => ({ id: id(82 + index), runId: id(85 + index), revision: 2, generation: 1, state: 'running', spec: { localId: ['researcher', 'analyst', 'reviewer'][index], roleId: ['researcher', 'analyst', 'reviewer'][index], dependsOn: index ? [index === 1 ? 'researcher' : 'analyst'] : [] } })), artifacts: [] });
  it('fits the measured 20872-byte reviewer candidate receipt and reserves twelve worst-case calls at the new defaults', () => {
    // Actual UI plan 108eba2c: candidate.read=20872 bytes; complete next Gateway request=29390 bytes.
    // The backend requires one complete tool reply <= maxContextBytes/2, without truncation.
    expect(20872).toBeGreaterThan(32768 / 2);
    expect(COLLABORATION_LIMITS.maxContextBytes).toBe(65536);
    expect(20872).toBeLessThanOrEqual(COLLABORATION_LIMITS.maxContextBytes / 2);
    expect(29390).toBeLessThanOrEqual(COLLABORATION_LIMITS.maxContextBytes);
    expect(COLLABORATION_LIMITS.maxOutputTokensPerCall).toBe(2048);
    expect(COLLABORATION_LIMITS.maxTotalTokens).toBe(2097152);
    expect(COLLABORATION_LIMITS.maxModelCalls * (COLLABORATION_LIMITS.maxContextBytes * 2 + COLLABORATION_LIMITS.maxOutputTokensPerCall)).toBeLessThanOrEqual(COLLABORATION_LIMITS.maxTotalTokens);
  });
  it('reads an older frozen 32 KiB preparation without changing its approved limits or quote', async () => {
    const original = preparedCommand(); original.body = { ...(original.body as CollaborationRequest), limits: { ...COLLABORATION_LIMITS, maxContextBytes: 32768, maxTotalTokens: 1048576 } };
    const old = { ...preparedReceipt(), request: original.body }, request = vi.fn().mockResolvedValue(old), journal = executionJournal('old-defaults', scope, storage());
    await journal.submit(original, transport(request)); const read = await journal.readRecorded(original, transport(request), (value, command) => validateExecutionResponse(value, command, scope, true));
    expect(read).toEqual(old); expect((journal.read().history[0].body as CollaborationRequest).limits.maxContextBytes).toBe(32768); expect(old.quote.maxCredits).toBe(1860); expect(request.mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });
  it('reads only the three original Run IDs and shows WaitingInput/overflow without rewriting canonical running states', async () => {
    const original = plan(), before = structuredClone(original), request = vi.fn().mockImplementation(async (_method: string, path: string) => ({ id: path.split('/').at(-1), scope, state: path.endsWith(id(87)) ? 'waiting_input' : 'succeeded', reason: path.endsWith(id(87)) ? 'COLLABORATION_TOOL_RESULT_OVERFLOW: 实际工具结果超出批准上下文' : '' }));
    const observed = await readCollaborationRoleRuns(original, scope, transport(request));
    expect(request.mock.calls.map(call => call.slice(0, 2))).toEqual(original.tasks.map(task => ['GET', `/runtime/runs/${task.runId}`])); expect(original).toEqual(before); expect(original.state).toBe('running'); expect(original.tasks.every(task => task.state === 'running')).toBe(true);
    const html = renderToStaticMarkup(createElement(CollaborationRoleStatus, { observation: observed[2] })), summary = renderToStaticMarkup(createElement(CollaborationRoleSummary, { observations: observed }));
    expect(html).toContain('原岗位：等待核对'); expect(html).toContain('COLLABORATION_TOOL_RESULT_OVERFLOW'); expect(html).not.toContain('正在执行'); expect(summary).toContain('有岗位正在等待核对或输入');
  });
  it.each(['id', 'projectId', 'branchId', 'actorId', 'workspaceId'])('rejects mismatched original role %s while preserving other observations', async field => {
    const original = plan(); original.scope = { ...scope, actorId: id(90), workspaceId: id(91) } as any;
    const request = vi.fn().mockImplementation(async (_method: string, path: string) => { const run = { id: path.split('/').at(-1), scope: { ...original.scope } as any, state: 'running' }; if (path.endsWith(id(87))) { if (field === 'id') run.id = id(99); else run.scope[field] = id(99); } return run; });
    const observed = await readCollaborationRoleRuns(original, scope, transport(request)); expect(observed[0].state).toBe('running'); expect(observed[2].state).toBeUndefined(); expect(observed[2].error).toContain('不一致'); expect(request.mock.calls.every(call => call[0] === 'GET')).toBe(true);
  });
  it('shows a failed role GET as unreadable rather than claiming it is still calculating', async () => {
    const original = plan(), request = vi.fn().mockImplementation(async (_method: string, path: string) => { if (path.endsWith(id(87))) throw new OrafoApiError(404, { code: 'NOT_FOUND', message: '原岗位暂时无法读取' }); return { id: path.split('/').at(-1), scope, state: 'succeeded' }; });
    const observed = await readCollaborationRoleRuns(original, scope, transport(request)), html = renderToStaticMarkup(createElement(CollaborationRoleStatus, { observation: observed[2] })), summary = renderToStaticMarkup(createElement(CollaborationRoleSummary, { observations: observed }));
    expect(observed[2].state).toBeUndefined(); expect(html).toContain('原岗位状态读取失败'); expect(html).not.toContain('正在执行'); expect(summary).toContain('当前无法核对全部岗位进度'); expect(original.state).toBe('running');
  });
  it('renders the 64 KiB default and observation components without requests', () => {
    const request = vi.spyOn(api, 'request'), html = renderToStaticMarkup(createElement(ExecutionWorkbench, { namespace: 'default-review', scope, assets: [] }));
    expect(html).toContain('默认上下文 64 KiB'); expect(html).toContain('2097152'); expect(html).toContain('2048'); expect(request).not.toHaveBeenCalled();
  });
});
