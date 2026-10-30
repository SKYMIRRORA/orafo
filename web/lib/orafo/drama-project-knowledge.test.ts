import { describe, expect, it, vi } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { DramaProjectKnowledgeClient, projectKnowledgeDigest, projectKnowledgeFrameKey, projectKnowledgeGoalKey, type ProjectKnowledgePreview, type ProjectKnowledgeSource } from './drama-project-knowledge';
import { OrafoApiError } from './http';
import type { DramaScope } from './drama-production';
import { ProjectKnowledgeBatch, ProjectKnowledgeUsageView } from '@/components/canvas/drama-project-knowledge';
import { KnowledgePermissionClient, knowledgePermissionOperationsForCard, type KnowledgeMeme } from './knowledge';
import { CreativeTeamKnowledgeTrace } from '@/components/creative-team-center';
import { KnowledgeModelInput } from '@/components/knowledge-library';

const id = (n: number) => `93000000-0000-4000-8000-${String(n).padStart(12, '0')}`, sha = (letter: string) => letter.repeat(64);
const scope: DramaScope = { workspaceId: id(1), userId: id(2), projectId: id(3), branchId: id(4), targetId: id(5) };
const ref = { knowledgeId: id(6), revision: 4, documentDigest: sha('a'), permissionRevision: 2, permissionDigest: sha('b') };
const source: ProjectKnowledgeSource = { reference: ref, document: { id: ref.knowledgeId, revision: ref.revision, title: 'CARD_BODY_CANARY', summary: '用停手表达犹豫。', mechanism: '可见行动', uses: ['手伸到信封前停住。'], pitfalls: ['不照搬原对白。'], characters: ['犹豫的人'], tags: [], status: 'verified', observedAt: '2026-10-25T00:00:00Z', verifiedAt: '2026-10-25T00:01:00Z', expiresAt: '2999-10-25T00:00:00Z', sources: [{ title: '出处', url: 'https://example.com/original', checkedAt: '2026-10-25T00:01:00Z' }], modelInputPermission: { status: 'allowed', revision: 2, basis: 'PERMISSION_BASIS_CANARY', validUntil: '2999-10-24T00:00:00Z', grantedBy: id(2), grantedAt: '2026-10-25T00:02:00Z', sourceDigest: sha('c') } } };
function harness() {
  const values = new Map<string, string>(), requests: { method: string; path: string; body?: any }[] = [];
  const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };
  const previews = new Map<string, ProjectKnowledgePreview>(); let lost = false, unavailable = false, foreign = false, invalidSource = false;
  const request = vi.fn(async (method: string, path: string, body?: any): Promise<unknown> => {
    requests.push({ method, path, body });
    if (path.includes('/knowledge-sources?')) return { projectId: foreign ? id(33) : scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: 'episode.draft', sources: invalidSource ? [{ ...source, document: { ...source.document, modelInputPermission: undefined } }] : [source], truncated: true, hasMore: true, nextCursor: undefined, caps: { maxEntries: 3, maxCharacters: 12000 } };
    if (method === 'POST') {
      expect([...values.values()].some(value => value.includes(body.id) && value.includes('"state":"pending"'))).toBe(true);
      const preview: ProjectKnowledgePreview = { projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: body.taskType, queryDigest: await projectKnowledgeDigest(body.goal), selection: { schemaVersion: 1, pin: { id: body.id, digest: sha('d') }, entries: body.entries, inherited: false }, sources: [source], usable: true, caps: { maxEntries: 3, maxCharacters: 12000 }, blockingCodes: [], createdAt: '2026-10-25T00:03:00Z' };
      previews.set(body.id, preview); if (lost) throw new OrafoApiError(0, { code: 'network', message: 'lost original response' }); return preview;
    }
    const preview = previews.get(path.split('/knowledge-previews/')[1]?.split('?')[0]);
    if (!preview) throw new OrafoApiError(404, { code: 'not_found', message: 'not observed' });
    return unavailable ? { ...preview, sources: [], usable: false, blockingCodes: ['knowledge_permission_unavailable'] } : preview;
  });
  const client = () => new DramaProjectKnowledgeClient(scope, { http: { request: request as never }, storage });
  return { values, requests, storage, request, previews, client, setLost: () => { lost = true; }, setUnavailable: () => { unavailable = true; }, setForeign: () => { foreign = true; }, setInvalidSource: () => { invalidSource = true; } };
}

describe('fixed knowledge references and original preview recovery', () => {
  it('retains a registered professional task in the original knowledge preview and GET recovery', async () => {
    const h = harness(); h.setLost(); await expect(h.client().preview('professional.script_reviewer', 'tone', [ref])).rejects.toThrow('lost');
    const operation = h.client().operations()[0], restored = await h.client().recover(operation);
    expect(restored.taskType).toBe('professional.script_reviewer'); expect(h.requests.map(row => row.method)).toEqual(['POST', 'GET']);
    expect(h.requests[1].path).toContain('taskType=professional.script_reviewer');
  });
  it.each(['professional.fake_role', 'professional.episode_writer.extra', 'image.generate'])('refuses sources and preview for unregistered context task %s before HTTP', async task => {
    const h = harness(); await expect(h.client().sources(task as never)).rejects.toThrow('已注册'); await expect(h.client().preview(task as never, 'tone', [ref])).rejects.toThrow('已注册'); expect(h.requests).toEqual([]);
  });
  it('reads only scoped server sources, preserves truncation, and does not infer permission from verified', async () => {
    const h = harness(); expect((await h.client().sources('episode.draft', '  停手  ')).truncated).toBe(true);
    expect(h.requests[0].path).toContain('targetObjectId=' + scope.targetId); expect(h.requests[0].path).toContain('query=%E5%81%9C%E6%89%8B');
    h.setForeign(); await expect(h.client().sources('episode.draft')).rejects.toThrow('工程');
    const other = harness(); other.setInvalidSource(); await expect(other.client().sources('episode.draft')).rejects.toThrow('许可');
    expect(h.requests.every(row => row.method === 'GET')).toBe(true);
  });
  it('durably records exact metadata before dispatch, then recovers the original task/query/refs only by GET', async () => {
    const h = harness(); h.setLost(); const before = h.client();
    await expect(before.preview('episode.draft', '  GOAL_CANARY 停手  ', [ref])).rejects.toThrow('lost');
    const operation = before.operations()[0], serialized = [...h.values.values()].join('');
    expect(operation.queryDigest).toBe(await projectKnowledgeDigest('GOAL_CANARY 停手'));
    for (const body of ['GOAL_CANARY', 'CARD_BODY_CANARY', 'PERMISSION_BASIS_CANARY', '用停手表达']) expect(serialized).not.toContain(body);
    expect(operation.entries).toEqual([ref]);
    await expect(h.client().preview('script.audit', '新要求', [ref])).rejects.toThrow('原 ID');
    const recovered = await h.client().recover(operation); expect(recovered.selection.pin.id).toBe(operation.id);
    expect(h.requests.map(row => row.method)).toEqual(['POST', 'GET']); expect(h.requests[1].path).toContain('taskType=episode.draft'); expect(h.requests[1].path).toContain('queryDigest=' + operation.queryDigest);
  });
  it.each(['throws', 'drops', 'alters'] as const)('blocks POST when durable original metadata storage %s', async fault => {
    const h = harness(), client = new DramaProjectKnowledgeClient(scope, { http: { request: h.request as never }, storage: { ...h.storage, setItem(key, value) { if (fault === 'throws') throw Error('quota'); if (fault === 'alters') h.storage.setItem(key, value.replace('episode.draft', 'script.audit')); } } });
    await expect(client.preview('episode.draft', '原要求', [ref])).rejects.toThrow('身份'); expect(h.request).not.toHaveBeenCalled();
  });
  it('does not reinterpret a missing preview as permission to POST a replacement', async () => {
    const h = harness(); h.setLost(); const client = h.client(); await expect(client.preview('episode.draft', '原要求', [ref])).rejects.toThrow(); const original = client.operations()[0]; h.previews.clear();
    await expect(client.recover(original)).rejects.toThrow('不能证明'); await expect(client.preview('episode.draft', '另要求', [ref])).rejects.toThrow('待核对'); expect(h.requests.map(row => row.method)).toEqual(['POST', 'GET']);
  });
  it('keeps invalidated original references without bodies and rejects a changed permission digest', async () => {
    const h = harness(), client = h.client(), value = await client.preview('episode.draft', '原要求', [ref]); h.setUnavailable(); const original = client.operations()[0], old = await client.recover(original);
    expect(old.usable).toBe(false); expect(old.sources).toEqual([]); expect(old.selection).toEqual(value.selection);
    const forged = { ...old, selection: { ...old.selection, entries: [{ ...ref, permissionDigest: sha('e') }] } }; h.request.mockResolvedValueOnce(forged);
    await expect(client.recover(client.operations()[0])).rejects.toThrow('工程');
  });
  it('does not share original preview identities across author, target or branch journals', async () => {
    const h = harness(), original = h.client(); await original.preview('episode.draft', '原要求', [ref]);
    for (const patch of [{ userId: id(20) }, { targetId: id(21) }, { branchId: id(22) }]) { const other = new DramaProjectKnowledgeClient({ ...scope, ...patch }, { http: { request: h.request as never }, storage: h.storage }); expect(other.operations()).toEqual([]); await expect(other.recover(original.operations()[0])).rejects.toThrow('工程'); }
    expect(projectKnowledgeFrameKey(scope, 'episode.draft', '原要求', 'source-a')).not.toBe(projectKnowledgeFrameKey(scope, 'episode.draft', '原要求', 'source-b'));
    expect(projectKnowledgeGoalKey('episode.draft', '  原要求  ')).toBe(projectKnowledgeGoalKey('episode.draft', '原要求'));
  });
  it('reads original preview from server history metadata without a local journal or current goal', async () => {
    const h = harness(), preview = await h.client().preview('episode.draft', '原要求', [ref]); h.values.clear(); const metadata = { pin: preview.selection.pin, taskType: 'episode.draft', queryDigest: preview.queryDigest, targetObjectId: scope.targetId, usable: true };
    const result = await h.client().originalPreview(metadata, { ...preview.selection, inherited: true }); expect(result.selection.inherited).toBe(false); expect(h.client().operations()).toEqual([]); expect(h.requests.at(-1)?.method).toBe('GET');
    await expect(h.client().originalPreview({ ...metadata, targetObjectId: id(88) }, preview.selection)).rejects.toThrow('工程');
  });
  it('reads the original Runtime run-step operation identities for both actually dispatched steps', async () => {
    const h = harness(), planId = id(30), taskId = id(31), runId = id(32);
    const raw = { planId, taskId, runId, generation: 1, knowledgeSelections: [], knowledgeInvalidated: false, knowledgePayloadDeleted: false, previews: [], usages: [1, 2].map(step => ({ operationId: `${runId}-step-${String(step).padStart(4, '0')}`, step, attemptStatus: 'succeeded', usageCertainty: 'reported', selections: [], knowledgeIds: [] })) };
    h.request.mockResolvedValueOnce(raw);
    expect((await h.client().usage(planId, taskId, 1, runId)).usages).toEqual(raw.usages);
    expect(h.request).toHaveBeenCalledWith('GET', expect.stringContaining(`/plans/${planId}/tasks/${taskId}/generations/1/knowledge-usage?`));
  });
  it.each(['foreign-run', 'different-step', 'zero-step', 'over-limit', 'uuid-only', 'unpadded'] as const)('rejects knowledge usage with %s operation identity instead of borrowing another dispatch', async fault => {
    const h = harness(), planId = id(30), taskId = id(31), runId = id(32);
    const operationId = fault === 'foreign-run' ? `${id(99)}-step-0001` : fault === 'different-step' ? `${runId}-step-0002` : fault === 'uuid-only' ? id(33) : fault === 'unpadded' ? `${runId}-step-1` : `${runId}-step-${fault === 'zero-step' ? '0000' : '0065'}`;
    h.request.mockResolvedValueOnce({ planId, taskId, runId, generation: 1, knowledgeSelections: [], knowledgeInvalidated: false, knowledgePayloadDeleted: false, previews: [], usages: [{ operationId, step: fault === 'zero-step' ? 0 : fault === 'over-limit' ? 65 : 1, attemptStatus: 'succeeded', usageCertainty: 'reported', selections: [], knowledgeIds: [] }] });
    await expect(h.client().usage(planId, taskId, 1, runId)).rejects.toThrow();
    expect(h.request).toHaveBeenCalledTimes(1);
  });
  it('does not silently trim a duplicated source or a group larger than three', async () => {
    const h = harness(); await expect(h.client().preview('episode.draft', '原要求', [ref, ref])).rejects.toThrow('回执');
    await expect(h.client().preview('episode.draft', '原要求', [ref, ref, ref, ref])).rejects.toThrow('回执'); expect(h.request).not.toHaveBeenCalled();
  });
});

describe('knowledge reference presentation', () => {
  it('shows the complete curated source, explicit model purpose and expiry without claiming the webpage was read', async () => {
    const h = harness(), preview = await h.client().preview('episode.draft', '原要求', [ref]), html = renderToStaticMarkup(createElement(ProjectKnowledgeBatch, { preview }));
    expect(html).toContain('CARD_BODY_CANARY'); expect(html).toContain('PERMISSION_BASIS_CANARY'); expect(html).toContain('链接不表示网页已被读取'); expect(html).toContain(ref.permissionDigest);
  });
  it('keeps inherited and not-dispatched evidence distinct from actual knowledge injection', () => {
    const html = renderToStaticMarkup(createElement(ProjectKnowledgeUsageView, { usage: { planId: id(30), taskId: id(31), runId: id(32), generation: 1, knowledgeInvalidated: true, knowledgePayloadDeleted: true, knowledgeSelections: [{ schemaVersion: 1, pin: { id: id(33), digest: sha('d') }, entries: [ref], inherited: true }], previews: [], usages: [{ operationId: id(34), step: 1, attemptStatus: 'failed', usageCertainty: 'not_dispatched', knowledgeIds: [ref.knowledgeId], selections: [] }] } }));
    expect(html).toContain('不再次注入正文'); expect(html).toContain('未派发，不称已发送'); expect(html).toContain('派生正文已清除'); expect(html).not.toContain('CARD_BODY_CANARY');
  });
  it('shows developer-only metadata without promoting selection to sending or knowledge purge to memory purge', () => {
    const selection = renderToStaticMarkup(createElement(CreativeTeamKnowledgeTrace, { entry: { id: id(55), kind: 'knowledge_selection', at: '2026-10-25T00:00:00Z', state: 'selected_not_usage', knowledgeIds: [ref.knowledgeId], knowledgePreviewIds: [id(56)], knowledgePayloadDeleted: true } }));
    expect(selection).toContain('不表示已发送'); expect(selection).toContain('不再次注入'); expect(selection).toContain('知识派生正文已清除'); expect(selection).not.toContain('记忆正文');
    const attempt = renderToStaticMarkup(createElement(CreativeTeamKnowledgeTrace, { entry: { id: id(57), kind: 'knowledge_usage', at: '2026-10-25T00:00:00Z', state: 'failed', usageCertainty: 'not_dispatched', payloadDeleted: true } }));
    expect(attempt).toContain('本次未派发'); expect(attempt).toContain('知识派生正文已清除'); expect(attempt).not.toContain('CARD_BODY_CANARY');
  });
  it('does not grant model-input permission to a verified old card or expose management to a read-only member', () => {
    const card = { ...source.document, modelInputPermission: undefined } as KnowledgeMeme;
    const html = renderToStaticMarkup(createElement(KnowledgeModelInput, { meme: card, namespace: `${scope.workspaceId}:${scope.userId}`, canManage: false, onUpdated: () => {} }));
    expect(html).toContain('模型输入许可未确认'); expect(html).toContain('不授予改编'); expect(html).not.toContain('允许本条模型输入');
  });
});

describe('original knowledge model-input permission commands', () => {
  const namespace = `${scope.workspaceId}:${scope.userId}`;
  const card: KnowledgeMeme = { ...source.document, tags: [], characters: [], modelInputPermission: undefined };
  function setup() {
    const values = new Map<string, string>(), calls: { method: string; path: string; body?: any }[] = [], receipts = new Map<string, unknown>(); let lost = false, current = namespace;
    const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };
    const request = vi.fn(async (method: string, path: string, body?: any) => {
      calls.push({ method, path, body });
      if (method === 'POST') { expect([...values.values()].some(value => value.includes(body.commandId) && value.includes('"state":"pending"'))).toBe(true); const receipt = { commandId: body.commandId, knowledgeId: card.id, action: body.action, sourceRevision: body.expectedRevision + 1, permissionRevision: body.expectedPermissionRevision + 1, status: body.action === 'grant' ? 'allowed' : 'revoked', sourceDigest: sha('a'), createdAt: '2026-10-25T00:00:00Z' }; receipts.set(body.commandId, receipt); if (lost) throw new OrafoApiError(0, { code: 'network', message: 'lost original permission receipt' }); return receipt; }
      const receipt = receipts.get(path.split('/commands/')[1]); if (!receipt) throw new OrafoApiError(404, { code: 'not_found', message: 'not observed' }); return receipt;
    });
    const client = () => new KnowledgePermissionClient(namespace, { http: { request: request as never }, storage, current: () => current });
    return { values, calls, storage, request, receipts, client, lost: () => { lost = true; }, switchActor: () => { current = `${scope.workspaceId}:${id(99)}`; } };
  }
  it('persists both original CAS values before grant, keeps explanation out of storage and recovers by original GET only', async () => {
    const h = setup(); h.lost(); const client = h.client(); await expect(client.command(card, 'grant', { basis: 'PRIVATE_LICENSE_BASIS', validUntil: '2999-10-24T00:00:00Z' })).rejects.toThrow('lost');
    const original = client.operations()[0]; expect(original.expectedRevision).toBe(card.revision); expect(original.expectedPermissionRevision).toBe(0); expect([...h.values.values()].join('')).not.toContain('PRIVATE_LICENSE_BASIS');
    await expect(client.command(card, 'withdraw')).rejects.toThrow('原 ID'); await client.recover(original); expect(h.calls.map(value => value.method)).toEqual(['POST', 'GET']); expect(h.calls[1].path).toContain(`/model-input/commands/${original.commandId}`);
  });
  it('keeps a pending original operation visible after switching to another knowledge card', async () => {
    const h = setup(); h.lost(); const client = h.client(); await expect(client.command(card, 'withdraw')).rejects.toThrow(); const operation = client.operations()[0];
    expect(knowledgePermissionOperationsForCard(client.operations(), id(88))).toEqual([operation]);
    await client.recover(operation); expect(knowledgePermissionOperationsForCard(client.operations(), id(88))).toEqual([]); expect(knowledgePermissionOperationsForCard(client.operations(), card.id)).toHaveLength(1); expect(h.calls.map(value => value.method)).toEqual(['POST', 'GET']);
  });
  it('preserves unknown after a missing receipt and rejects a foreign actor or source receipt', async () => {
    const h = setup(); h.lost(); const client = h.client(); await expect(client.command(card, 'withdraw')).rejects.toThrow(); const operation = client.operations()[0]; h.receipts.clear();
    await expect(client.recover(operation)).rejects.toThrow('不能证明'); expect(client.operations()[0].state).toBe('pending');
    h.request.mockResolvedValueOnce({ commandId: operation.commandId, knowledgeId: id(88), action: 'withdraw', sourceRevision: card.revision + 1, permissionRevision: 1, status: 'revoked', sourceDigest: sha('a'), createdAt: '2026-10-25T00:00:00Z' }); await expect(client.recover(operation)).rejects.toThrow('回执');
    h.switchActor(); await expect(client.recover(operation)).rejects.toThrow('账户'); expect(h.calls.filter(value => value.method === 'POST')).toHaveLength(1);
  });
  it.each(['throws', 'drops'] as const)('does not grant when original permission journal %s', async fault => {
    const h = setup(), client = new KnowledgePermissionClient(namespace, { http: { request: h.request as never }, storage: { ...h.storage, setItem() { if (fault === 'throws') throw Error('quota'); } } });
    await expect(client.command(card, 'withdraw')).rejects.toThrow('尚未发送'); expect(h.request).not.toHaveBeenCalled();
  });
});
