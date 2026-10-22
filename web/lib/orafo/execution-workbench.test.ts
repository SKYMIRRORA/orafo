import { afterEach, describe, expect, it, vi } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { ExecutionWorkbench, validateExecutionResponse, VerifiedExecutionFile } from '@/components/assistant/execution-workbench';
import { rememberWorkspacePythonRequest } from '@/components/assistant/workspace-execution';
import { affectedCollaborationTasks, approvedWebURLs, executionCommand, executionJournal, readWebResource, type CollaborationTask } from './execution-workbench';
import { api, OrafoApiError, type Http } from './http';
import { pythonSHA256, pythonJournal, type PythonIntent } from './python-execution';

const id = (n: number) => `e0000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const scope = { projectId: id(1), branchId: id(2) };
const storage = () => { const data = new Map<string, string>(); return { getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => { data.set(key, value); } }; };
const transport = (request = vi.fn(), requestBlob = vi.fn()) => ({ request, requestBlob }) as Pick<Http, 'request' | 'requestBlob'>;
const webCommand = () => executionCommand('web-create', id(3), '/sandbox/web-reads', { id: id(3), sessionId: id(4), ...scope, urls: ['https://example.com/'] }, `/runs/${id(3)}`);
const webRun = () => ({ id: id(3), scope, webRead: { operationId: id(5), urls: ['https://example.com/'], profileDigest: 'a'.repeat(64) }, state: 'queued' });
afterEach(() => vi.restoreAllMocks());

describe('execution workbench durable original commands', () => {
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

describe('public addresses and verified result bytes', () => {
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
