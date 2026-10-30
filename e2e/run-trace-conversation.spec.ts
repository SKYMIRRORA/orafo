import { expect, test, type Page } from '@playwright/test';
import { ids, prepare, recordLedger } from './help-test-fixtures';

const threadId = 'd0e18000-0000-4000-8000-000000000001', turnId = 'd0e18000-0000-4000-8000-000000000002', runId = turnId;
const otherId = 'd0e18000-0000-4000-8000-000000000004';
const draft = '尚未发送的原要求🎬\n保留原句与人物细节，不拿原轮重派。';
test.afterEach(recordLedger);
async function setup(page: Page, failure?: 'changed' | 'denied' | 'delayed') {
  const f = await prepare(page, { project: true, savedDraft: draft, startPath: '/#home' });
  const head = { id: threadId, workspaceId: f.session.workspace.id, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.story, targetTitle: '故事', targetKind: 'script', title: '原任务的保存话题', headOrder: '10', sourceAvailable: true, readOnly: false, coverage: 'complete', createdAt: '2026-10-25T00:00:00Z', updatedAt: '2026-10-25T00:00:00Z' };
  const run = { id: runId, revision: 1, planRevision: 1, modality: 'text', state: 'succeeded', goal: '原轮输入', scope: { workspaceId: f.session.workspace.id, actorId: f.session.user.id, projectId: ids.project, branchId: ids.branch, objectIds: [ids.story] }, nodeConversation: { threadId, turnId }, result: { text: JSON.stringify({ reply: '原轮已保存的回答🎬', proposal: null, issues: [] }) }, createdAt: head.createdAt, updatedAt: head.updatedAt };
  const original = { id: turnId, conversationId: threadId, historyOrder: '1', kind: 'run', instruction: '原轮已保存的要求', creativeMode: 'general', runId, run, createdAt: head.createdAt };
  let traceReads = 0, turnReads = 0, release!: () => void;
  const held = new Promise<void>(resolve => { release = resolve; });
  await page.route('**/api/v1/runtime/**', async route => {
    const path = new URL(route.request().url()).pathname;
    if (route.request().method() !== 'GET') return route.fallback();
    if (path === '/api/v1/runtime/node-conversations') return route.fulfill({ json: { conversations: [head], nextCursor: null } });
    if (path === `/api/v1/runtime/node-conversations/${threadId}`) return route.fulfill({ json: { conversation: head, turns: traceReads >= 2 ? [{ id: otherId, conversationId: threadId, historyOrder: '10', kind: 'client_notice', instruction: '较新的另一轮', notice: { kind: 'general_prerequisite', text: '另一轮不代替原轮', issues: [] }, createdAt: head.createdAt }] : [original], olderCursor: 'older-original' } });
    if (path === `/api/v1/runtime/node-conversations/${threadId}/turns/by-run/${runId}`) {
      turnReads++; if (failure === 'delayed') await held;
      return failure === 'denied' ? route.fulfill({ status: 403, json: { code: 'AUTH_REVOKED', message: '隔离夹具撤权' } }) : route.fulfill({ json: { turn: original } });
    }
    if (path === `/api/v1/runtime/runs/${runId}`) return route.fulfill({ json: run });
    if (path === `/api/v1/runtime/runs/${runId}/trace`) {
      traceReads++;
      return route.fulfill({ json: { schemaVersion: 1, identity: { ...run.scope, objectIds: undefined, runId }, run: { revision: 1, state: 'succeeded', modality: 'text', createdAt: head.createdAt }, source: { available: true, readOnly: false, targets: [{ entityId: ids.story, revision: 1 }] }, nodeConversation: { threadId, turnId: failure === 'changed' && traceReads > 1 ? otherId : turnId }, outputs: [], omissions: [] } });
    }
    if (path === `/api/v1/runtime/runs/${runId}/attempts`) return route.fulfill({ json: { attempts: [] } });
    if (path === `/api/v1/runtime/runs/${runId}/events`) return route.fulfill({ json: { events: [] } });
    return route.fallback();
  });
  await page.goto(`/#editor/${ids.project}`); await page.waitForLoadState('networkidle');
  await page.getByRole('button', { name: '故事', exact: true }).click();
  const script = page.locator('.script-editor-dialog:visible');
  await expect(script.getByRole('textbox', { name: '剧本创作指令', exact: true })).toHaveValue(draft);
  await script.getByRole('tab', { name: '节点记录', exact: true }).click();
  await script.getByRole('button', { name: '查看证明', exact: true }).click();
  const trace = page.getByRole('dialog', { name: '原任务去向', exact: true });
  await expect(trace.getByRole('button', { name: '打开原会话', exact: true })).toBeVisible();
  return { ...f, script, trace, counts: () => ({ traceReads, turnReads }), release };
}

for (const width of [1280, 390, 320]) test(`ordinary App opens the exact older original turn and preserves the unsent draft at ${width}`, async ({ page }, info) => {
  await page.setViewportSize({ width, height: 840 }); const f = await setup(page);
  await f.trace.getByRole('button', { name: '打开原会话', exact: true }).click();
  await expect(f.trace).toHaveCount(0); await expect(f.script).toHaveCount(0);
  const reply = page.locator(`.workspace-assistant:visible [data-message-id="${turnId}:reply"].is-focused`);
  await expect(reply).toContainText('原轮已保存的回答'); await expect(reply.locator('.workspace-message-copy')).toBeInViewport({ ratio: 1 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.screenshot({ path: info.outputPath(`original-conversation-${width}.png`) });
  expect(f.counts()).toEqual({ traceReads: 2, turnReads: 1 });
  await page.getByRole('button', { name: '故事', exact: true }).click();
  await expect(page.locator('.script-editor-dialog:visible').getByRole('textbox', { name: '剧本创作指令', exact: true })).toHaveValue(draft);
  expect(f.ledger.writes).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});

test('a changed original turn refuses navigation and retains the editor and draft', async ({ page }) => {
  const f = await setup(page, 'changed'); await f.trace.getByRole('button', { name: '打开原会话', exact: true }).click();
  await expect(f.trace.getByRole('alert')).toContainText('原位置未能核实'); expect(f.counts().turnReads).toBe(0);
  await f.trace.getByRole('button', { name: 'Close', exact: true }).click();
  await expect(f.script.getByRole('textbox', { name: '剧本创作指令', exact: true })).toHaveValue(draft); expect(f.ledger.writes).toEqual([]);
});

test('loss of original-turn authority closes private trace while retaining the unsent draft', async ({ page }) => {
  const f = await setup(page, 'denied'); await f.trace.getByRole('button', { name: '打开原会话', exact: true }).click();
  await expect(f.trace).toHaveCount(0); await expect(f.script.getByRole('textbox', { name: '剧本创作指令', exact: true })).toHaveValue(draft);
  await expect(f.script).not.toContainText('原轮已保存的回答'); expect(f.ledger.writes).toEqual([]);
});

test('closing the dialog during its original GET refuses a late navigation', async ({ page }) => {
  const f = await setup(page, 'delayed'); await f.trace.getByRole('button', { name: '打开原会话', exact: true }).click();
  await expect.poll(() => f.counts().turnReads).toBe(1);
  await f.trace.getByRole('button', { name: 'Close', exact: true }).click(); f.release();
  await page.waitForLoadState('networkidle');
  await expect(f.script).toBeVisible(); await expect(f.script.getByRole('textbox', { name: '剧本创作指令', exact: true })).toHaveValue(draft); expect(f.ledger.writes).toEqual([]);
});
