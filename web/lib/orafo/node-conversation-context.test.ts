import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, type Http } from './http';
import { ids, snapshotFixture } from './fixtures';
import { snapshotToProject } from './mapping';
import { canvasAssistantFingerprint, requestCanvasReply } from './canvas-assistant';
import { requestScriptReply } from './script-assistant';
import { completedNodeTurnContext, nodeConversationProject, originalNodeRunContext, scriptConversationFingerprint } from './node-conversation-context';
import { NodeConversationHistoryClient, nodeConversationContext, type NodeConversation, type NodeConversationTurn } from './node-conversation-history';
import { workspaceContextHash } from './workspace-sessions';
import type { RunRow } from './runtime';

vi.mock('./http', async importOriginal => { const original = await importOriginal<typeof import('./http')>(); return { ...original, api: { ...original.api, request: vi.fn() } }; });
const request = vi.mocked(api.request);
const THREAD = '77777777-7777-4777-8777-777777777777', BRANCH = '88888888-8888-4888-8888-888888888888';
const prefix = [{ role: 'user' as const, text: ' 原话保留空白 ' }, { role: 'agent' as const, text: ' 原回复保留空白 ' }];
afterEach(() => { request.mockReset(); vi.useRealTimers(); });

describe('workbench original-Run context integration', () => {
  it('hashes an original proposal with raw server text and scalar limits rather than the trimmed display reply', async () => {
    const project = snapshotToProject(snapshotFixture()).project, rawReply = '\n建议\n' + '🙂'.repeat(4001), instruction = '  原受理要求  ';
    const run: RunRow = { id: THREAD, state: 'succeeded', planRevision: 1, modality: 'text', goal: '', scope: { projectId: project.id, objectIds: [ids.shot1] }, result: { text: JSON.stringify({ reply: rawReply }) }, createdAt: '', updatedAt: '' };
    const turn: NodeConversationTurn = { id: THREAD, conversationId: THREAD, historyOrder: '1', kind: 'run', instruction, runId: THREAD, run, createdAt: '' };
    const canonical = completedNodeTurnContext(prefix, turn)!;
    expect(canonical.at(-2)?.text).toBe(instruction); expect(canonical.at(-1)?.text.startsWith('\n建议\n')).toBe(true); expect(Array.from(canonical.at(-1)!.text)).toHaveLength(4000);
    const head = { id: THREAD, targetKind: 'shot' } as NodeConversation;
    expect(canonical).toEqual(nodeConversationContext({ conversation: head, turns: [
      { ...turn, id: ids.story, historyOrder: '1', kind: 'legacy', legacy: { messages: prefix, author: 'unknown', sourceEntityId: ids.story, sourceRevision: 1, legacyTopicId: 'old' } },
      { ...turn, historyOrder: '2' },
    ] }));
    const fingerprint = (messages: typeof prefix) => canvasAssistantFingerprint(nodeConversationProject(project, ids.shot1, messages), ids.shot1);
    expect(await workspaceContextHash(fingerprint(canonical))).not.toBe(await workspaceContextHash(fingerprint([...prefix, { role: 'user', text: instruction.trim() }, { role: 'agent', text: rawReply.trim() }])));
    expect(completedNodeTurnContext(prefix, { ...turn, run: { ...run, state: 'running' } })).toBeNull();
  });
  it.each(['node', 'script'] as const)('recovers the admitted original ID after a lost response without counting its own new turn as an edit: %s', async kind => {
    const project = snapshotToProject(snapshotFixture()).project, originalProject = structuredClone(project), target = kind === 'script' ? project.script.id : ids.shot1;
    const contextual = nodeConversationProject(project, target, prefix);
    const fingerprint = (p: typeof project) => kind === 'script' ? scriptConversationFingerprint(p) : canvasAssistantFingerprint(p, target);
    const sourceHash = await workspaceContextHash(fingerprint(contextual));
    let persisted!: RunRow, prepared = '';
    const reply = kind === 'script' ? { reply: '仅讨论，不改原稿。', document: null, issues: [] } : { reply: '仅讨论，不改节点。', proposal: null, issues: [] };
    request.mockImplementation((async (method, path, body) => {
      if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
      if (method === 'POST') {
        const input = body as { id: string; goal?: string };
        persisted = { id: input.id, state: 'succeeded', planRevision: 1, modality: 'text', goal: input.goal ?? '', scope: { projectId: project.id, branchId: BRANCH, objectIds: [target] }, result: { text: JSON.stringify(reply) }, createdAt: '2026-10-21T00:00:00Z', updatedAt: '2026-10-21T00:00:00Z', ...{ canvasAgent: { schemaVersion: 2, mode: 'director' }, canvasConversation: { messages: prefix, available: true, truncated: false }, nodeConversation: { threadId: THREAD, turnId: input.id } } };
        throw new Error('response lost after server admission');
      }
      return persisted;
    }) as typeof api.request);
    const input = { project: contextual, branchId: BRANCH, nodeConversation: { threadId: THREAD, baseHead: '2' }, instruction: '继续讨论人物动机', mode: 'director' as const, signal: new AbortController().signal, onRunPrepared: (id: string) => { prepared = id; } };
    await expect(kind === 'script' ? requestScriptReply({ ...input, section: 'outline' }) : requestCanvasReply({ ...input, cardId: target })).rejects.toThrow();
    expect(prepared).toBe(persisted.id);
    const head: NodeConversation = { id: THREAD, workspaceId: 'workspace', projectId: project.id, branchId: BRANCH, targetObjectId: target, targetTitle: '原节点', targetKind: kind === 'script' ? 'script' : 'shot', title: '已受理原线程', headOrder: '3', sourceAvailable: true, readOnly: false, coverage: 'complete', createdAt: persisted.createdAt, updatedAt: persisted.updatedAt };
    const own: NodeConversationTurn = { id: persisted.id, conversationId: THREAD, historyOrder: '3', kind: 'run', instruction: input.instruction, runId: persisted.id, run: persisted, createdAt: persisted.createdAt };
    const http = { request: vi.fn(async (_method, path) => path.startsWith('/runtime/node-conversations?') ? { conversations: [head] } : { conversation: head, turns: [own], olderCursor: null }) } as Pick<Http, 'request'>;
    const history = new NodeConversationHistoryClient(project.id, BRANCH, 'scope', http, null); await history.initialize(target);
    expect(await workspaceContextHash(fingerprint(nodeConversationProject(project, target, nodeConversationContext(history.getSnapshot().detail))))).not.toBe(sourceHash);
    const frozen = originalNodeRunContext(persisted, kind)!;
    expect(frozen).toEqual(prefix);
    const restored = nodeConversationProject(project, target, frozen);
    expect(await workspaceContextHash(fingerprint(restored))).toBe(sourceHash);
    const writesBefore = request.mock.calls.filter(([m]) => m === 'POST').length;
    const resumeInput = { ...input, project: restored, resumeId: prepared };
    const recovered = await (kind === 'script' ? requestScriptReply({ ...resumeInput, section: 'outline' }) : requestCanvasReply({ ...resumeInput, cardId: target }));
    expect(recovered.reply).toBe(reply.reply); expect(request.mock.calls.filter(([m]) => m === 'POST')).toHaveLength(writesBefore);
    const edited = kind === 'script' ? { ...project, script: { ...project.script, prompt: '真实新稿' } } : { ...project, shots: project.shots.map(s => s.id === target ? { ...s, prompt: '真实新节点内容' } : s) };
    expect(await workspaceContextHash(fingerprint(nodeConversationProject(edited, target, frozen)))).not.toBe(sourceHash);
    expect(project).toEqual(originalProject); history.dispose();
  });

  it.each(['node', 'script'] as const)('does not submit or deliver a late callback after namespace changes while capabilities are loading: %s', async kind => {
    const project = snapshotToProject(snapshotFixture()).project;
    let resolve!: (v: unknown) => void; const pending = new Promise(r => { resolve = r; }); let current = true;
    const onRunPrepared = vi.fn(), onRunStarted = vi.fn();
    request.mockImplementation((async () => pending) as typeof api.request);
    const input = { project, instruction: '继续讨论人物动机', mode: 'director' as const, signal: new AbortController().signal, stillCurrent: () => current, onRunPrepared, onRunStarted };
    const operation = kind === 'script' ? requestScriptReply({ ...input, section: 'outline' }) : requestCanvasReply({ ...input, cardId: ids.shot1 });
    const rejected = expect(operation).rejects.toMatchObject({ name: 'AbortError' });
    current = false; resolve({ capabilities: [{ id: 'text.generate', available: true }] }); await rejected;
    expect(request.mock.calls.every(([m]) => m === 'GET')).toBe(true); expect(onRunPrepared).not.toHaveBeenCalled(); expect(onRunStarted).not.toHaveBeenCalled();
  });

  it('refuses original submission callbacks after disposal and ignores later cleanup callbacks', () => {
    const data = new Map<string, string>(), storage = { getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => { data.set(key, value); } };
    const project = snapshotToProject(snapshotFixture()).project, client = new NodeConversationHistoryClient(project.id, BRANCH, 'old-account', { request: vi.fn() } as Pick<Http, 'request'>, storage);
    client.dispose(); expect(() => client.noteRun(THREAD, ids.shot1)).toThrow('没有提交请求'); client.rejectRun(ids.shot1);
    expect(client.getSnapshot().pending).toEqual([]); expect(data.size).toBe(0);
  });
});
