import { expect, test, type Page } from '@playwright/test';
import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { prepare, ids } from './help-test-fixtures';
import type { NodeConversation } from '../web/lib/orafo/node-conversation-history';
import type { RunRow } from '../web/lib/orafo/runtime';
import type { ScriptSetterSavedBrief } from '../web/lib/orafo/script-setter-client';
import type { ScriptSetterSelectionV2 } from '../web/lib/orafo/script-setter-v2';

const root = '/api/v1/runtime/script-setter/v2';
const conversations = '/api/v1/runtime/node-conversations';
const projectCommands = `/api/v1/projects/${ids.project}/commands`;
const now = '2026-10-28T10:00:00Z';
const candidate = '合成原Run候选正文';
const changedDocument = '本机新改正文：必须保留，原Run候选不能覆盖。';
const evidence = path.resolve(process.env.ORAFO_SCRIPT_SETTER_RECOVERY_EVIDENCE ?? '.local/script-setter-recovery');
const scope = { projectId: ids.project, branchId: ids.branch, scriptEntityId: ids.story };
type Call = { method: string; path: string; body?: Record<string, unknown> };
type Preview = Pick<ScriptSetterSavedBrief, 'selection' | 'digest' | 'compilerVersion' | 'compiledText' | 'constraints' | 'sourcePins'>;
type Submission = { key: string; value: { commandId: string; runId: string; scopeKey: string; state: string; sourceHash: string } };
type Run = RunRow & { nodeConversation: { threadId: string; turnId: string } };
type LockWindow = Window & { releaseRecoveryLock?: () => void };

function exactQuery(url: URL, expected: Record<string, string>) {
  expect([...url.searchParams.keys()].sort()).toEqual(Object.keys(expected).sort());
  expect(Object.fromEntries(url.searchParams)).toEqual(expected);
}
function objectBody(value: unknown): Record<string, unknown> {
  expect(value).not.toBeNull();
  expect(typeof value).toBe('object');
  expect(Array.isArray(value)).toBe(false);
  return value as Record<string, unknown>;
}
async function submissions(page: Page): Promise<Submission[]> {
  return page.evaluate(() => Object.keys(localStorage)
    .filter(key => key.startsWith('orafo:script-setter-submission:v2:'))
    .map(key => ({ key, value: JSON.parse(localStorage.getItem(key)!) })));
}
async function applications(page: Page) {
  return page.evaluate(() => Object.keys(localStorage)
    .filter(key => key.startsWith('orafo:script-setter-application:v2:'))
    .map(key => ({ key, value: JSON.parse(localStorage.getItem(key)!) })));
}

for (const changed of [false, true]) {
  const caseName = changed ? 'changed-document' : 'unchanged-document';
  test(`original Run recovery ${changed ? 'stops before apply when the local document changes' : 'applies once when the local document stays unchanged'}`, async ({ page, context }) => {
    await mkdir(evidence, { recursive: true });
    const lockPage = await context.newPage();
    const calls: Call[] = [], unexpected: string[] = [], errors: string[] = [];
    let brief: ScriptSetterSavedBrief | null = null;
    let preview: Preview | null = null;
    let head: NodeConversation | null = null;
    let run: Run | null = null;
    let releaseRun!: () => void;
    const runGate = new Promise<void>(resolve => { releaseRun = resolve; });
    const observations: Record<string, unknown> = {
      scope: 'Actual App/Workbench UI with native localStorage/WebLock and exact synthetic HTTP; no real backend, Attempt, provider or fee acceptance.',
      changed,
    };
    page.on('pageerror', error => errors.push(error.message));
    const fixture = await prepare(page, { project: true, mutateSnapshot(snapshot) {
      // Retain an existing real shot so the host need not invent an unpersisted
      // default target. Both remaining objects keep their original fixture IDs.
      snapshot.entities = snapshot.entities.filter(entity => entity.id === ids.story || entity.id === ids.shot1);
      snapshot.boardItems = snapshot.boardItems.filter(item => item.entityId === ids.story || item.entityId === ids.shot1);
    } });
    const server = structuredClone(fixture.snapshot);
    const originalDocument = server.entities.find(entity => entity.id === ids.story)!.content;
    expect(typeof originalDocument).toBe('string');
    const actor = fixture.session.user.id;
    const postCount = (pathname: string) => calls.filter(call => call.method === 'POST' && call.path === pathname).length;
    await page.route('**/api/v1/**', async route => {
      const request = route.request(), url = new URL(request.url()), pathname = url.pathname, method = request.method();
      const body = request.postData() ? objectBody(request.postDataJSON()) : undefined;
      const tracked = pathname.startsWith(root) || pathname.startsWith(conversations) || pathname.startsWith('/api/v1/runtime/runs') || pathname === projectCommands;
      if (tracked) calls.push({ method, path: pathname + url.search, ...(body ? { body } : {}) });
      const reject = () => {
        unexpected.push(`${method} ${pathname}${url.search}`);
        return route.abort('blockedbyclient');
      };
      if (pathname === `/api/v1/projects/${ids.project}` && method === 'GET' && !url.search) return route.fulfill({ json: server });
      if (pathname === '/api/v1/runtime/capabilities' && method === 'GET' && !url.search) return route.fulfill({ json: { capabilities: [{ id: 'text.generate', modality: 'text', available: true }] } });
      if (pathname === `${root}/preview` && method === 'POST' && !url.search && body) {
        expect(Object.keys(body).sort()).toEqual([...Object.keys(scope), 'selection'].sort());
        expect(body).toMatchObject(scope);
        preview = {
          selection: body.selection as ScriptSetterSelectionV2,
          digest: 'a'.repeat(64), compilerVersion: 'v2.1', compiledText: '合成预览，只写一场，无真实模型。',
          constraints: [{ id: 'one-scene', scope: 'scene', rule: '一场', check: '人工', status: 'needs_review' }],
          sourcePins: [{ kind: 'script', id: ids.story, revision: 1, digest: 'b'.repeat(64) }],
        };
        return route.fulfill({ json: preview });
      }
      if (pathname === `${root}/brief` && method === 'GET') {
        exactQuery(url, scope);
        return route.fulfill({ json: { brief } });
      }
      if (pathname === `${root}/brief` && method === 'POST' && !url.search && body) {
        expect(Object.keys(body).sort()).toEqual([...Object.keys(scope), 'commandId', 'expectedRevision', 'selection', 'previewDigest'].sort());
        expect(body).toMatchObject({ ...scope, expectedRevision: 0, previewDigest: preview!.digest, selection: preview!.selection });
        expect(brief).toBeNull();
        brief = { ...preview!, ...scope, id: 'e1111111-1111-4111-8111-111111111111', commandId: String(body.commandId), actorId: actor, revision: 1, updatedAt: now };
        return route.fulfill({ json: { brief } });
      }
      if (pathname === conversations && method === 'POST' && !url.search && body) {
        expect(Object.keys(body).sort()).toEqual(['id', 'projectId', 'branchId', 'targetObjectId'].sort());
        expect(body).toMatchObject({ projectId: ids.project, branchId: ids.branch, targetObjectId: ids.story });
        expect(head).toBeNull();
        head = { id: String(body.id), workspaceId: fixture.session.workspace.id, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.story, targetTitle: '故事', targetKind: 'script', title: '合成原话题', headOrder: '0', sourceAvailable: true, readOnly: false, coverage: 'complete', createdAt: now, updatedAt: now };
        return route.fulfill({ json: { conversation: head } });
      }
      if (pathname === conversations && method === 'GET') {
        const target = url.searchParams.get('targetObjectId');
        if (target !== null && target !== ids.story && target !== ids.shot1) return reject();
        exactQuery(url, { projectId: ids.project, branchId: ids.branch, ...(target ? { targetObjectId: target } : {}) });
        return route.fulfill({ json: { conversations: head && (!target || target === ids.story) ? [head] : [], nextCursor: null } });
      }
      if (head && pathname === `${conversations}/${head.id}` && method === 'GET' && !url.search) return route.fulfill({ json: { conversation: head, turns: [], olderCursor: null } });
      if (head && run && pathname === `${conversations}/${head.id}/turns/by-run/${run.id}` && method === 'GET' && !url.search) {
        return route.fulfill({ status: 404, json: { code: 'not_found', message: 'Synthetic paused Run has no completed conversation turn' } });
      }
      if (pathname === '/api/v1/runtime/runs' && method === 'POST' && !url.search && body) {
        expect(run).toBeNull();
        expect(Object.keys(body).sort()).toEqual(['id', 'projectId', 'branchId', 'targetObjectId', 'goal', 'nodeConversation', 'modality', 'mode', 'scriptSetter', 'budget'].sort());
        const briefRef = { id: brief!.id, revision: 1, digest: brief!.digest };
        expect(body).toMatchObject({ projectId: ids.project, branchId: ids.branch, targetObjectId: ids.story, modality: 'text', mode: 'delegate', scriptSetter: { schemaVersion: 2, briefRef }, budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 12000, maxDurationSeconds: 300 } });
        expect(body.nodeConversation).toMatchObject({ threadId: head!.id, baseHead: '0' });
        expect(typeof body.goal).toBe('string');
        run = {
          id: String(body.id), state: 'waiting_input', planRevision: 1, modality: 'text', goal: String(body.goal),
          scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.story] },
          nodeConversation: { threadId: head!.id, turnId: String(body.id) },
          scriptSetter: { schemaVersion: 2, briefRef, brief: brief!, sources: [{ kind: 'script', id: ids.story, revision: 1, title: '故事', content: String(originalDocument), properties: {} }], requestGoal: String(body.goal), requestDigest: 'c'.repeat(64), inputDigest: 'd'.repeat(64), recentMessages: [] },
          createdAt: now, updatedAt: now,
        };
        await runGate;
        return route.fulfill({ status: 202, json: run });
      }
      if (run && pathname === `/api/v1/runtime/runs/${run.id}` && method === 'GET' && !url.search) return route.fulfill({ json: run });
      if (pathname === `${root}/apply` && method === 'POST' && !url.search && body) {
        expect(Object.keys(body).sort()).toEqual([...Object.keys(scope), 'commandId', 'runId', 'briefRef'].sort());
        expect(body).toMatchObject({ ...scope, runId: run!.id, briefRef: run!.scriptSetter!.briefRef });
        const script = server.entities.find(entity => entity.id === ids.story)!;
        observations.syntheticServerDocumentAtApply = script.content;
        script.content = candidate; script.revision++; server.project.revision++;
        return route.fulfill({ json: { application: { ...body, actorId: actor, result: { commandId: body.commandId, projectRevision: server.project.revision, revisions: { [ids.story]: script.revision }, changes: [], eventId: 1, branchId: ids.branch } } } });
      }
      // The user's real editor save is deliberately left unsaved by the original
      // strict helper. It records and aborts this one exact project command.
      // It is reported as a write attempt, never hidden as zero writes.
      if (pathname === projectCommands && method === 'POST' && !url.search) return route.fallback();
      // Known catalog/draft and ordinary App GETs go through the shared exact
      // fixture. It rejects unknown GETs and every other mutation.
      return route.fallback();
    });
    try {
      await page.getByRole('tab', { name: '工作流', exact: true }).click();
      await page.getByRole('button', { name: /^剧本 脚本生成器(?:，已选中)?$/ }).click();
      await page.getByRole('button', { name: '打开剧本设定器', exact: true }).click();
      const setter = () => page.getByRole('dialog', { name: '剧本设定器', exact: true });
      await setter().getByRole('button', { name: '解析预览', exact: true }).click();
      await expect(setter().getByRole('button', { name: '写一场分镜', exact: true })).toBeEnabled();
      await setter().getByRole('button', { name: '写一场分镜', exact: true }).click();
      await expect.poll(() => postCount('/api/v1/runtime/runs')).toBe(1);
      releaseRun();
      await expect(setter().getByText('写作已受理，可在文字创作记录查看。设定草稿仍保留。', { exact: true })).toBeVisible();
      await expect.poll(async () => page.evaluate(async () => (await navigator.locks.query()).held?.filter(lock => lock.name?.startsWith('orafo:script-setter-submit:')).length ?? 0)).toBe(0);
      const original = await submissions(page);
      expect(original).toHaveLength(1);
      expect(original[0].value).toMatchObject({ runId: run!.id, state: 'accepted' });
      observations.originalSubmission = original[0];
      const lockName = `orafo:script-setter-application:${JSON.stringify([...JSON.parse(original[0].value.scopeKey), run!.id])}`;
      await lockPage.route('**/__script-setter-recovery-lock', route => route.fulfill({ contentType: 'text/html', body: '<!doctype html><title>Owned recovery lock holder</title>' }));
      await lockPage.goto('/__script-setter-recovery-lock');
      await lockPage.evaluate(async name => {
        let ready!: () => void, unlock!: () => void;
        const held = new Promise<void>(resolve => { ready = resolve; });
        const gate = new Promise<void>(resolve => { unlock = resolve; });
        (window as LockWindow).releaseRecoveryLock = unlock;
        void navigator.locks.request(name, async () => { ready(); await gate; });
        await held;
      }, lockName);
      run!.state = 'succeeded';
      await setter().getByRole('button', { name: '核对原写作结果', exact: true }).click();
      await expect.poll(async () => page.evaluate(async name => (await navigator.locks.query()).pending?.some(lock => lock.name === name) ?? false, lockName)).toBe(true);
      const locks = await page.evaluate(() => navigator.locks.query());
      const held = locks.held!.find(lock => lock.name === lockName)!;
      const pending = locks.pending!.find(lock => lock.name === lockName)!;
      expect(held.mode).toBe('exclusive'); expect(pending.mode).toBe('exclusive');
      expect(held.clientId).not.toBe(pending.clientId);
      observations.nativeHeldAndPending = locks;
      await setter().getByRole('button', { name: '关闭剧本设定', exact: true }).click();
      await page.getByRole('button', { name: '故事', exact: true }).click();
      await page.getByRole('button', { name: '编辑文稿', exact: true }).click();
      const document = page.getByRole('textbox', { name: '编辑完整剧本文稿', exact: true });
      await expect(document).toHaveValue(String(originalDocument));
      if (changed) {
        await document.fill(changedDocument);
        await expect(document).toHaveValue(changedDocument);
        await expect.poll(() => fixture.ledger.writes).toEqual([`POST ${projectCommands}`]);
      }
      observations.documentBeforeUnlock = await document.inputValue();
      expect(postCount(`${root}/apply`)).toBe(0);
      await page.screenshot({ path: path.join(evidence, `${caseName}-before-unlock.png`) });
      await lockPage.evaluate(() => (window as LockWindow).releaseRecoveryLock!());
      // Wait for the actual recovery callback to retire, including its outer
      // submission lock; absence of a POST alone is not a completion signal.
      await expect.poll(async () => page.evaluate(async () => {
        const state = await navigator.locks.query();
        return [...state.held ?? [], ...state.pending ?? []].filter(lock => lock.name?.startsWith('orafo:script-setter-')).length;
      })).toBe(0);
      expect(postCount('/api/v1/runtime/runs')).toBe(1);
      expect(postCount(`${root}/brief`)).toBe(1);
      expect(postCount(`${root}/apply`)).toBe(changed ? 0 : 1);
      expect(fixture.ledger.writes).toEqual(changed ? [`POST ${projectCommands}`] : []);
      expect(fixture.ledger.unhandled).toEqual([]);
      expect(fixture.ledger.pageErrors).toEqual([]);
      expect(fixture.ledger.popups).toBe(0); expect(fixture.ledger.externalNavigation).toEqual([]);
      expect(unexpected).toEqual([]); expect(errors).toEqual([]);
      const final = await submissions(page);
      expect(final).toHaveLength(1);
      expect(final[0].value).toMatchObject({ commandId: original[0].value.commandId, runId: original[0].value.runId, sourceHash: original[0].value.sourceHash });
      if (changed) {
        expect(final).toEqual(original);
        expect(await applications(page)).toEqual([]);
        await expect(document).toHaveValue(changedDocument);
      } else {
        expect(final[0].value.state).toBe('resolved');
        const applied = await applications(page);
        expect(applied).toHaveLength(1);
        expect(applied[0].value).toMatchObject({ state: 'applied', request: { runId: run!.id, ...scope, briefRef: run!.scriptSetter!.briefRef } });
      }
      observations.finalSubmission = final;
      observations.finalApplications = await applications(page);
      observations.documentAfterRecovery = await document.inputValue();
      await page.screenshot({ path: path.join(evidence, `${caseName}-after-recovery.png`) });
    } finally {
      releaseRun();
      await lockPage.evaluate(() => (window as LockWindow).releaseRecoveryLock?.()).catch(() => {});
      await writeFile(path.join(evidence, `${caseName}.json`), JSON.stringify({ ...observations, calls, helper: fixture.ledger, unexpected, errors }, null, 2));
    }
  });
}
