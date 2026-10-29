import { writeFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { boardId, posterIds, snapshotFixture, withPoster } from '../web/lib/orafo/fixtures';
import { conversationReferenceManifest } from '../web/lib/orafo/conversation-draft-source';
import { draftProvenanceForManifest } from '../web/lib/orafo/cache/conversation-draft-sync';
import type { InputDraft } from '../web/lib/orafo/cache/input-draft';
import { evidence, ids, prepare, recordLedger } from './help-test-fixtures';

const editTitle = '智能剪辑节点 1';
const originalDescription = '沿用已有镜头和原时间线，先检查再手动剪辑。';
const unsent = '这份剪辑想法尚未发送：保留原声，先核对转场。';

for (const width of [1280, 390, 320]) test(`智能剪辑节点底部打开原时间线，保留未发输入 ${width}`, async ({ page }) => {
  await page.setViewportSize({ width, height: 840 });
  const snapshot = withPoster(snapshotFixture());
  snapshot.assets = []; snapshot.takes = []; snapshot.clips = []; snapshot.relations = [];
  snapshot.entities = snapshot.entities.filter(entity => [ids.story, posterIds.id].includes(entity.id));
  const edit = snapshot.entities.find(entity => entity.id === posterIds.id)!;
  edit.title = editTitle; edit.content = originalDescription;
  snapshot.boardItems = [{ id: boardId(posterIds.id), entityId: posterIds.id, x: 80, y: 100, revision: 1 }];
  snapshot.tracks = [{ id: '7f571910-2a44-4c20-a474-d3457fded8cb', kind: 'video', name: '画面', order: 0, revision: 1 }];
  const sourceBefore = JSON.stringify(snapshot);
  const f = await prepare(page, { project: true, snapshot, savedDraft: '' });
  const target = { kind: 'node' as const, projectId: ids.project, branchId: ids.branch, targetObjectId: posterIds.id };
  const provenance = await draftProvenanceForManifest(conversationReferenceManifest(snapshot, posterIds.id));
  const draftWrites: { requestId: string; expectedRevision: string; revision: string; scope: typeof target; text: string }[] = [];
  let acknowledgedDraft: InputDraft | null = null;
  await page.route('**/api/v1/cache/drafts**', async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.pathname !== '/api/v1/cache/drafts') return route.fallback();
    if (request.method() === 'GET') {
      const scope = Object.fromEntries(['kind', 'projectId', 'branchId', 'targetObjectId', 'threadId'].filter(key => url.searchParams.has(key)).map(key => [key, url.searchParams.get(key)]));
      if (!acknowledgedDraft || JSON.stringify(scope) !== JSON.stringify(target)) return route.fallback();
      f.ledger.reads.push(url.pathname + url.search);
      return route.fulfill({ json: { draft: acknowledgedDraft } });
    }
    // The filled, unsent input legitimately autosaves once. Every other write
    // falls through to the shared fixture's rejection and remains in its ledger.
    if (request.method() !== 'PUT') return route.fallback();
    const body = request.postDataJSON();
    f.ledger.writes.push('PUT /api/v1/cache/drafts');
    expect(draftWrites).toHaveLength(0);
    expect(Object.keys(body).sort()).toEqual(['authorityId', 'dataEpoch', 'requestId', 'expectedRevision', 'deviceId', 'scope', 'text', 'classification', 'sourceRefs'].sort());
    expect(body).toMatchObject({ authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', expectedRevision: '1', scope: target, text: unsent, ...provenance });
    expect(body.scope).toEqual(target);
    expect(body.requestId).toMatch(/^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/);
    expect(body.deviceId).toMatch(/^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/);
    expect(request.headers()['x-csrf-token']).toBe(f.session.csrfToken);
    acknowledgedDraft = {
      id: 'cf417fb5-0d37-482d-851f-991adbf98511', authorityId: body.authorityId, dataEpoch: body.dataEpoch,
      workspaceId: f.session.workspace.id, actorId: f.session.user.id,
      revision: '2', scope: body.scope, text: body.text, classification: body.classification,
      sourceRefs: body.sourceRefs, deviceId: body.deviceId, updatedAt: '2026-10-26T09:00:00Z',
    };
    draftWrites.push({ requestId: body.requestId, expectedRevision: body.expectedRevision, revision: acknowledgedDraft.revision, scope: body.scope, text: body.text });
    return route.fulfill({ json: { draft: acknowledgedDraft } });
  });
  try {
    await page.getByRole('tab', { name: '工作流', exact: true }).click();
    const opener = page.getByRole('button', { name: '打开创作对话', exact: true });
    const collapse = page.getByRole('button', { name: '收起对话浮窗', exact: true });
    if (await collapse.isVisible()) await collapse.click();
    const card = page.locator(`article.free-node[data-node="${posterIds.id}"]`);
    await expect(card).toBeVisible();
    await card.locator('.free-frame').click({ position: { x: 12, y: 12 } });
    await expect(page.getByRole('region', { name: '智能剪辑', exact: true })).toBeVisible();
    if (await opener.isVisible()) await opener.click();
    const assistant = page.getByRole('complementary', { name: '创作助手', exact: true });
    const input = assistant.getByRole('textbox', { name: '给创作助手的要求', exact: true });
    await expect(card).toHaveClass(/free-node-selected/);
    const saving = page.waitForResponse(response => response.request().method() === 'PUT' && new URL(response.url()).pathname === '/api/v1/cache/drafts');
    await input.fill(unsent);
    const saved = await saving;
    expect(saved.status()).toBe(200); await saved.finished();
    expect(await saved.json()).toEqual({ draft: acknowledgedDraft });
    await expect(assistant.locator('.input-draft-status').getByRole('status')).toHaveText('草稿已保存到服务器');
    await expect(input).toHaveValue(unsent);
    expect(draftWrites).toHaveLength(1);
    await assistant.getByRole('button', { name: '收起对话浮窗', exact: true }).click();
    await expect(card).toBeVisible();
    await card.locator('.free-frame').click({ position: { x: 12, y: 12 } });
    await expect(card).toHaveClass(/free-node-selected/);
    const panel = page.getByRole('region', { name: '智能剪辑', exact: true });
    await expect(panel).toBeVisible();
    const button = panel.getByRole('button', { name: '打开时间线', exact: true });
    await expect(button).toBeVisible();
    await expect(button).toBeEnabled();
    const box = await button.boundingBox();
    expect(box).not.toBeNull(); expect(box!.x).toBeGreaterThanOrEqual(0); expect(box!.x + box!.width).toBeLessThanOrEqual(width + 1);
    await button.click();
    const timeline = page.getByRole('region', { name: '时间线', exact: true });
    await expect(timeline).toBeVisible();
    await expect(timeline).toHaveAttribute('aria-busy', 'false');
    await page.screenshot({ path: `${evidence}/edit-node-timeline-${width}.png`, animations: 'disabled' });
    await timeline.getByRole('button', { name: '关闭', exact: true }).click();
    await expect(timeline).toBeHidden();
    await expect(panel).toBeVisible();
    await opener.click();
    await expect(assistant.getByRole('textbox', { name: '给创作助手的要求', exact: true })).toHaveValue(unsent);
    expect(JSON.stringify(f.snapshot)).toBe(sourceBefore);
    expect(draftWrites).toHaveLength(1);
    expect(f.ledger.writes).toEqual(['PUT /api/v1/cache/drafts']);
    expect(f.ledger.unhandled).toEqual([]);
    expect(f.ledger.pageErrors).toEqual([]);
    expect(f.ledger.popups).toBe(0);
    expect(f.ledger.externalNavigation).toEqual([]);
    expect(f.ledger.reads.some(url => url.startsWith(`/api/v1/projects/${ids.project}`))).toBe(true);
    await writeFile(`${evidence}/proof-${width}.json`, JSON.stringify({ width, nodeId: posterIds.id, title: editTitle, sourceUnchanged: true, unsentInputPreserved: true, draftWrites, projectGenerationAssemblyAdoptionWrites: [], button: box, ...f.ledger }, null, 2));
  } finally {
    await recordLedger({ page }, test.info());
  }
});
