import { readFileSync } from 'node:fs';
import { expect, type Page } from '@playwright/test';
import type { ScriptSetterCatalog, ScriptSetterPreview, ScriptSetterSelectionV2 } from '../web/lib/orafo/script-setter-v2';

export const setterCatalog = JSON.parse(readFileSync(new URL('../backend/internal/harness/script_setter_catalog.json', import.meta.url), 'utf8')) as ScriptSetterCatalog;
export const fixtureIds = {
  project: '11111111-1111-4111-8111-111111111111', branch: '22222222-2222-4222-8222-222222222222',
  nodeA: '44444444-4444-4444-8444-444444444441', nodeB: '44444444-4444-4444-8444-444444444449',
  actorA: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1', actorB: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2',
  workspace: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1',
  authorityA: 'dddddddd-dddd-4ddd-8ddd-ddddddddddd1', authorityB: 'dddddddd-dddd-4ddd-8ddd-ddddddddddd2',
};
type DraftReceipt = {
  id: string; commandId: string; projectId: string; branchId: string; scriptEntityId: string;
  actorId: string; authorityId: string; dataEpoch: string; revision: number;
  selection: ScriptSetterSelectionV2; updatedAt: string;
};
type Write = { method: string; pathname: string; body: Record<string, unknown>; actorId: string };
export type SetterFixture = Awaited<ReturnType<typeof prepareSetter>>;
const root = '/api/v1/runtime/script-setter/v2';
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

/** A strict, private transport for the actual Workspace and draft/preview
 * clients. It exposes no model, project mutation, adoption or Runtime route. */
export async function prepareSetter(page: Page, options: { loseFirstDraftAck?: boolean; delayCatalog?: boolean } = {}) {
  const ledger = { writes: [] as Write[], reads: [] as string[], unexpected: [] as string[], pageErrors: [] as string[], external: [] as string[] };
  const drafts = new Map<string, DraftReceipt>(), receipts = new Map<string, DraftReceipt>();
  const previews: { selection: ScriptSetterSelectionV2; response: ScriptSetterPreview; actorId: string }[] = [];
  let lost = false;
  let catalogAvailable = true, releaseCatalog!: () => void;
  const catalogWait = options.delayCatalog ? new Promise<void>(resolve => { releaseCatalog = resolve; }) : Promise.resolve();
  let nextPreview: { wait: Promise<void>; started: () => void } | null = null;
  const delayNextPreview = () => {
    let start!: () => void, release!: () => void;
    const started = new Promise<void>(resolve => { start = resolve; });
    const wait = new Promise<void>(resolve => { release = resolve; });
    nextPreview = { wait, started: start };
    return { started, release };
  };
  page.on('pageerror', error => ledger.pageErrors.push(error.message));
  await page.route('**/*', route => {
    const url = new URL(route.request().url());
    if (url.origin !== 'http://127.0.0.1:5486') { ledger.external.push(url.origin + url.pathname); return route.abort('blockedbyclient'); }
    return route.continue();
  });
  await page.route('**/api/**', async route => {
    const request = route.request(), url = new URL(request.url()), pathname = url.pathname;
    const method = request.method(), headers = request.headers();
    const actorId = headers['x-orafo-actor-id'];
    const reject = () => { ledger.unexpected.push(`${method} ${pathname}${url.search}`); return route.fulfill({ status: 500, json: { code: 'unmocked_setter_request', message: '隔离设定器夹具拒绝未知请求' } }); };
    if (![fixtureIds.actorA, fixtureIds.actorB].includes(actorId) || headers['x-orafo-workspace-id'] !== fixtureIds.workspace) return reject();
    if (method === 'GET') ledger.reads.push(pathname + url.search);
    else {
      expect(headers['x-csrf-token']).toBe(`synthetic-script-setter-${actorId}`);
      ledger.writes.push({ method, pathname, body: request.postDataJSON(), actorId });
    }
    const checkScope = (scope: unknown) => {
      if (!scope || typeof scope !== 'object') return false;
      const value = scope as Record<string, unknown>;
      return value.projectId === fixtureIds.project && value.branchId === fixtureIds.branch && [fixtureIds.nodeA, fixtureIds.nodeB].includes(String(value.scriptEntityId));
    };
    const queryScope = Object.fromEntries(url.searchParams);
    const key = (value: Record<string, unknown>) => [actorId, value.authorityId, value.dataEpoch, value.projectId, value.branchId, value.scriptEntityId].join(':');
    if (method === 'GET' && pathname === `${root}/catalog` && url.search === '') {
      await catalogWait;
      return catalogAvailable ? route.fulfill({ json: setterCatalog }) : route.fulfill({ status: 404, json: { code: 'fixture_catalog_unavailable', message: '隔离目录暂不可读' } });
    }
    if (method === 'GET' && pathname === `${root}/draft`) {
      if (!checkScope(queryScope) || ![fixtureIds.authorityA, fixtureIds.authorityB].includes(queryScope.authorityId) || queryScope.dataEpoch !== '1' || [...url.searchParams.keys()].sort().join(',') !== 'authorityId,branchId,dataEpoch,projectId,scriptEntityId') return reject();
      return route.fulfill({ json: { draft: drafts.get(key(queryScope)) ?? null } });
    }
    if (method === 'PUT' && pathname === `${root}/draft` && !url.search) {
      const body = request.postDataJSON() as Record<string, unknown>;
      expect(Object.keys(body).sort()).toEqual(['authorityId', 'branchId', 'commandId', 'dataEpoch', 'expectedRevision', 'projectId', 'scriptEntityId', 'selection']);
      if (!checkScope(body) || !uuid.test(String(body.commandId)) || ![fixtureIds.authorityA, fixtureIds.authorityB].includes(String(body.authorityId)) || body.dataEpoch !== '1') return reject();
      const existing = drafts.get(key(body));
      expect(body.expectedRevision).toBe(existing?.revision ?? 0);
      const receipt: DraftReceipt = {
        id: existing?.id ?? 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1', commandId: String(body.commandId),
        projectId: fixtureIds.project, branchId: fixtureIds.branch, scriptEntityId: String(body.scriptEntityId),
        actorId, authorityId: String(body.authorityId), dataEpoch: '1', revision: Number(body.expectedRevision) + 1,
        selection: structuredClone(body.selection) as ScriptSetterSelectionV2, updatedAt: '2026-10-28T00:00:00Z',
      };
      drafts.set(key(body), receipt); receipts.set(receipt.commandId, receipt);
      if (options.loseFirstDraftAck && !lost) { lost = true; return route.fulfill({ status: 503, json: { code: 'fixture_lost_ack', message: '原草稿已保存，模拟首响丢失' } }); }
      return route.fulfill({ json: { draft: receipt } });
    }
    const operation = new RegExp(`^${root}/operations/([0-9a-f-]+)$`).exec(pathname);
    if (method === 'GET' && operation && queryScope.kind === 'draft') {
      if (!checkScope(queryScope) || [...url.searchParams.keys()].sort().join(',') !== 'authorityId,branchId,dataEpoch,kind,projectId,scriptEntityId') return reject();
      const receipt = receipts.get(operation[1]);
      if (!receipt || receipt.actorId !== actorId || receipt.authorityId !== queryScope.authorityId || receipt.scriptEntityId !== queryScope.scriptEntityId) return route.fulfill({ status: 404, json: { code: 'not_found', message: '原草稿保存尚未找到' } });
      return route.fulfill({ json: { draft: receipt } });
    }
    if (method === 'POST' && pathname === `${root}/preview` && !url.search) {
      const body = request.postDataJSON() as { projectId: string; branchId: string; scriptEntityId: string; selection: ScriptSetterSelectionV2 };
      expect(Object.keys(body).sort()).toEqual(['branchId', 'projectId', 'scriptEntityId', 'selection']);
      if (!checkScope(body)) return reject();
      const response: ScriptSetterPreview = {
        selection: structuredClone(body.selection), digest: 'a'.repeat(64), compilerVersion: setterCatalog.compilerVersion,
        compiledText: '服务端编译的原始设定：只写一场分镜，不能由浏览器改成二十集。',
        constraints: [{ id: 'output-scope', scope: 'scene', rule: '本次只写一场分镜', check: '不扩为二十集', status: 'needs_review' }],
        sourcePins: [{ kind: 'script', id: body.scriptEntityId, revision: 1, digest: 'b'.repeat(64) }],
      };
      const gate = nextPreview; nextPreview = null;
      previews.push({ selection: structuredClone(body.selection), response, actorId });
      gate?.started(); if (gate) await gate.wait;
      return route.fulfill({ json: response });
    }
    return reject();
  });
  await page.goto('/');
  await expect(page.getByRole('dialog', { name: '剧本设定器', exact: true })).toBeVisible();
  return { ledger, drafts, receipts, previews, delayNextPreview, releaseCatalog: () => releaseCatalog?.(), setCatalogAvailable: (available: boolean) => { catalogAvailable = available; } };
}

export function expectStrictFixture(fixture: SetterFixture) {
  expect(fixture.ledger.unexpected).toEqual([]);
  expect(fixture.ledger.pageErrors).toEqual([]);
  expect(fixture.ledger.external).toEqual([]);
  expect(fixture.ledger.writes.every(write => write.pathname === `${root}/draft` && write.method === 'PUT' || write.pathname === `${root}/preview` && write.method === 'POST')).toBe(true);
}
