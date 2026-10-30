import { mkdir, writeFile } from 'node:fs/promises';
import { randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { expect, test, type ElementHandle, type Locator, type Page, type TestInfo } from '@playwright/test';
import { ids, snapshotFixture } from '../web/lib/orafo/fixtures';
import type { Snapshot } from '../web/lib/orafo/types';

const evidence = process.env.ORAFO_HELP_EVIDENCE ? resolve(process.env.ORAFO_HELP_EVIDENCE) : fileURLToPath(new URL('../.local/help-links-20261024/browser-evidence/', import.meta.url));
const catalog = JSON.parse(readFileSync(new URL('../docs/help/catalog.json', import.meta.url), 'utf8')) as { id: string; title: string; file: string }[];
const actions = JSON.parse(readFileSync(new URL('../docs/help/actions.json', import.meta.url), 'utf8')) as Record<string, { label: string; project: boolean }>;
const scriptSetterCatalog = JSON.parse(readFileSync(new URL('../backend/internal/harness/script_setter_catalog.json', import.meta.url), 'utf8'));
const memberSource = JSON.parse(readFileSync(new URL('../backend/internal/creativeteam/catalog.json', import.meta.url), 'utf8')) as { personas: { personaId: string; name: string; title: string; purpose: string; professionalPrompt: string }[] };
const helpMember = memberSource.personas.find(member => member.personaId === 'director')!;
if (!helpMember) throw new Error('The tracked director source is required for the read-only member help fixture.');
// Explicit synthetic DTOs for viewing one existing role. Names and professional
// text come from tracked source; these receipts grant no runtime or write path.
// Do not depend on an ignored Go-export file left by another browser suite.
const helpMemberCatalog = {
  personas: [{ personaId: helpMember.personaId, name: helpMember.name, title: helpMember.title, available: false, availabilityReason: '隔离帮助只读夹具：未开放岗位执行', definition: {
    personaId: helpMember.personaId, roleId: helpMember.personaId, displayName: helpMember.name, purpose: helpMember.purpose, professionalPrompt: helpMember.professionalPrompt,
    operationIds: [], limits: { inputTokenLimit: 200000, outputTokenLimit: 4000, maxModelSteps: 8, maxToolCalls: 32, maxContextBytes: 131072, maxContextItems: 16, maxObservationFrames: 0, maxAudioSeconds: 0, deadlineMs: 600000, maxSchemaRepairRounds: 0, maxSemanticReworkRounds: 4 },
    modelPolicy: { mode: 'workspace_default', method: 'text.generate' }, contextPolicy: { mode: 'frozen_inputs', includeRequiredInputs: true, includeAcceptedHandoffs: true },
    knowledgePolicy: { mode: 'disabled' }, memoryPolicy: { mode: 'disabled' }, qualityChecklist: [],
  } }],
  specialtyProfiles: [], recipeTemplates: [],
  runtime: { profile: 'synthetic-read-only-help', revision: 1, digest: 'a'.repeat(64), roles: [{ roleId: helpMember.personaId, roleRevision: 1, available: false, availabilityReason: '隔离帮助只读夹具' }], tasks: [], operations: [] },
  policy: '隔离帮助只读夹具：只有精确GET，无执行、启用、保存或模型能力。',
};
const homeDraft = '首页尚未发送的构想，返回后继续修改这一句。';
const projectDraft = '工程里尚未发送的问题，保留人物与镜头。';
const scriptDraft = '这份剧本创作指令尚未发送，请保留原句和光标。';
const secondProjectId = '11111111-1111-4111-8111-111111111112';
const secondBranchId = '22222222-2222-4222-8222-222222222223';
const session = {
  role: 'owner', developer: false,
  user: { id: 'fa417fb5-0d37-482d-851f-991adbf98511', name: '帮助入口验收用户', role: 'owner' },
  workspace: { id: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: '隔离帮助入口验收', role: 'owner' },
  csrfToken: 'help-entry-fixture-only',
};
type Ledger = { reads: string[]; writes: string[]; unhandled: string[]; documents: string[]; popups: number; pageErrors: string[]; externalNavigation: string[] };
const ledgers = new WeakMap<Page, Ledger>();
type Draft = { handle: ElementHandle<HTMLInputElement | HTMLTextAreaElement>; value: string; start: number; end: number; scroll: number };
const help = (page: Page) => page.getByRole('dialog', { name: '帮助中心', exact: true });
const reader = (page: Page) => help(page).getByRole('main', { name: '帮助正文', exact: true });
const original = (page: Page) => page.getByRole('button', { name: '返回原创作', exact: true });
const returnHelp = (page: Page) => page.getByRole('button', { name: '返回帮助', exact: true });

function projectFixture(): Snapshot {
  const snapshot = snapshotFixture();
  snapshot.project.name = '帮助入口只读工程';
  snapshot.assets = []; snapshot.takes = []; snapshot.clips = [];
  // A saved empty picture track is sufficient for viewing an existing timeline;
  // opening help must not assemble missing tracks or clips through commands.
  snapshot.tracks = [{ id: '7f571910-2a44-4c20-a474-d3457fded8cb', kind: 'video', name: '画面', order: 0, revision: 1 }];
  snapshot.entities = snapshot.entities.filter(entity => !['reference', 'image'].includes(entity.type));
  const retained = new Set(snapshot.entities.map(entity => entity.id));
  snapshot.boardItems = snapshot.boardItems.filter(item => retained.has(item.entityId));
  return snapshot;
}

async function prepare(page: Page, options: { project?: boolean; listedProject?: boolean; twoProjects?: boolean; unavailable?: 403 | 404; role?: 'owner' | 'editor' | 'viewer'; developer?: boolean; startPath?: string; snapshot?: Snapshot; mutateSnapshot?: (snapshot: Snapshot) => void; managedMessages?: unknown[]; runtimeCapabilities?: { id: string; available: boolean; model?: string }[]; savedDraft?: string | ((scope: Record<string, string | null>) => string) } = {}) {
  await mkdir(evidence, { recursive: true });
  const snapshot = options.snapshot ? structuredClone(options.snapshot) : projectFixture();
  options.mutateSnapshot?.(snapshot);
  const role = options.role ?? 'owner';
  let currentSession = { ...session, role, developer: options.developer === true, user: { ...session.user, role }, workspace: { ...session.workspace, role } };
  const remap = new Map([[ids.project, secondProjectId], [ids.branch, secondBranchId]]);
  const second = JSON.parse(JSON.stringify(snapshot).replace(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi, value => {
    if (!remap.has(value)) remap.set(value, (0xe0000000 + remap.size).toString(16) + value.slice(8));
    return remap.get(value)!;
  })) as Snapshot;
  second.project.name = '另一个只读工程';
  const snapshots = options.twoProjects ? [snapshot, second] : [snapshot];
  type DelayedRead = { projectId: string; start: () => void; wait: Promise<void>; finish: () => void };
  let delayed: DelayedRead | undefined;
  const delayNextSnapshot = (projectId = ids.project) => {
    if (delayed) throw new Error('A delayed read is already pending');
    let start!: () => void, release!: () => void, finish!: () => void, received = false;
    const started = new Promise<void>(resolve => { start = () => { received = true; resolve(); }; });
    const wait = new Promise<void>(resolve => { release = resolve; });
    const completed = new Promise<void>(resolve => { finish = resolve; });
    delayed = { projectId, start, wait, finish };
    return { started, release, completed, get received() { return received; } };
  };
  const ledger: Ledger = { reads: [], writes: [], unhandled: [], documents: [], popups: 0, pageErrors: [], externalNavigation: [] };
  const configuredBaseURL = test.info().project.use.baseURL;
  if (typeof configuredBaseURL !== 'string') throw new Error('A loopback test baseURL is required.');
  const allowedOrigin = new URL(configuredBaseURL).origin;
  ledgers.set(page, ledger);
  await page.addInitScript(identity => { Object.defineProperty(window, '__helpEntryPageIdentity', { value: identity }); }, randomUUID());
  page.on('popup', popup => { ledger.popups++; void popup.close(); });
  page.on('pageerror', error => ledger.pageErrors.push(error.message));
  page.on('framenavigated', frame => { if (frame === page.mainFrame() && frame.url() !== 'about:blank' && new URL(frame.url()).origin !== allowedOrigin) ledger.externalNavigation.push(frame.url()); });
  page.on('request', request => { if (request.isNavigationRequest() && request.frame() === page.mainFrame()) ledger.documents.push(request.url()); });
  await page.route('**/__orafo/dev-session', route => route.abort('blockedbyclient'));
  await page.route('**/api/v1/**', async route => {
    const request = route.request(), url = new URL(request.url()), pathname = url.pathname;
    if (request.method() !== 'GET') { ledger.writes.push(`${request.method()} ${pathname}`); return route.abort('blockedbyclient'); }
    ledger.reads.push(pathname + url.search);
    if (pathname === '/api/v1/layer-animations/capabilities' && url.search === '') {
      return route.fulfill({ json: { available: false, reason: '隔离帮助夹具：未配置图层动画渲染器', engine: '', execution: 'local-media-operation', limits: { maxDurationTick: 0, maxPixels: 0, maxLayers: 0, maxTracks: 0, fps: [] } } });
    }
    if (pathname === '/api/v1/runtime/member-tools' && url.search === '') {
      return route.fulfill({ status: 503, json: { code: 'fixture_member_registry_unavailable', message: '隔离帮助只读夹具：动态工具目录未接入，保留已注册工具的旧版读取方式' } });
    }
    if (pathname === '/api/v1/cache/bootstrap' || pathname === '/api/v1/cache/drafts') {
      const scope = { schemaVersion: 1, authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', accessEpoch: '1', workspaceId: currentSession.workspace.id, actorId: currentSession.user.id, serverTime: '2026-10-25T00:00:00Z' };
      if (pathname === '/api/v1/cache/bootstrap') return route.fulfill({ json: scope });
      if (pathname === '/api/v1/cache/drafts') {
        const target = Object.fromEntries(['kind', 'projectId', 'branchId', 'targetObjectId', 'threadId'].flatMap(key => url.searchParams.has(key) ? [[key, url.searchParams.get(key)]] : []));
        const project = snapshots.find(value => value.project.id === target.projectId && value.project.branchId === target.branchId);
        if (![...url.searchParams.keys()].every(key => ['authorityId', 'dataEpoch', 'kind', 'projectId', 'branchId', 'targetObjectId', 'threadId'].includes(key)) || url.searchParams.get('authorityId') !== scope.authorityId || url.searchParams.get('dataEpoch') !== scope.dataEpoch || target.kind !== 'personal' && target.kind !== 'node' || target.kind === 'node' && (!project || !project.entities.some(entity => entity.id === target.targetObjectId))) {
          ledger.unhandled.push(pathname + url.search); return route.abort('blockedbyclient');
        }
        if (options.savedDraft === undefined) return route.fulfill({ json: { draft: null } });
        const text = typeof options.savedDraft === 'function' ? options.savedDraft(target) : options.savedDraft;
        return route.fulfill({ json: { draft: { ...scope, id: 'cf417fb5-0d37-482d-851f-991adbf98511', deviceId: 'af417fb5-0d37-482d-851f-991adbf98511', revision: '1', scope: target, text, classification: 'user_input', sourceRefs: [], updatedAt: scope.serverTime } } });
      }
    }
    const project = snapshots.find(value => pathname === `/api/v1/projects/${value.project.id}`);
    if (project) {
      if (options.unavailable && project === snapshot) return route.fulfill({ status: options.unavailable, json: { code: options.unavailable === 403 ? 'forbidden' : 'not_found', message: '隔离夹具：工程不可读取' } });
      const gate = delayed?.projectId === project.project.id ? delayed : undefined;
      if (gate) { delayed = undefined; gate.start(); await gate.wait; }
      try { await route.fulfill({ json: project }); } finally { gate?.finish(); }
      return;
    }
    if (pathname === '/api/v1/runtime/runs') {
      if (!snapshots.some(value => url.searchParams.get('projectId') === value.project.id && url.searchParams.get('branchId') === value.project.branchId)) { ledger.unhandled.push(pathname + url.search); return route.abort('blockedbyclient'); }
      return route.fulfill({ json: { runs: [] } });
    }
    if (pathname === '/api/v1/runtime/script-setter/v2/catalog' && !url.search) return route.fulfill({ json: scriptSetterCatalog });
    if (['/api/v1/runtime/script-setter/v2/draft', '/api/v1/runtime/script-setter/v2/brief'].includes(pathname)) {
      const isDraft = pathname.endsWith('/draft');
      const keys = isDraft ? ['projectId', 'branchId', 'scriptEntityId', 'authorityId', 'dataEpoch'] : ['projectId', 'branchId', 'scriptEntityId'];
      const target = snapshots.find(value => value.project.id === url.searchParams.get('projectId') && value.project.branchId === url.searchParams.get('branchId'));
      const script = target?.entities.find(entity => entity.type === 'script') ?? target?.entities.find(entity => entity.type === 'text');
      if (!target || !script || script.id !== url.searchParams.get('scriptEntityId') || [...url.searchParams.keys()].length !== keys.length || keys.some(key => !url.searchParams.has(key)) || isDraft && (url.searchParams.get('authorityId') !== 'df417fb5-0d37-482d-851f-991adbf98511' || url.searchParams.get('dataEpoch') !== '1')) { ledger.unhandled.push(pathname + url.search); return route.abort('blockedbyclient'); }
      return route.fulfill({ json: isDraft ? { draft: null } : { brief: null } });
    }
    if (pathname === '/api/v1/developer/creative-team/catalog' || pathname === '/api/v1/developer/creative-team/documents') {
      if (!currentSession.developer) return route.fulfill({ status: 403, json: { code: 'forbidden', message: '隔离帮助夹具：当前身份没有开发者权限' } });
      if (pathname.endsWith('/catalog') && !url.search) return route.fulfill({ json: helpMemberCatalog });
      const expected = { kind: 'definition', key: helpMember.personaId, limit: '20' };
      if (pathname.endsWith('/documents') && [...url.searchParams.keys()].length === 3 && Object.entries(expected).every(([key, value]) => url.searchParams.get(key) === value)) {
        return route.fulfill({ json: { kind: 'definition', key: helpMember.personaId, workspaceId: currentSession.workspace.id, headRevision: 0, activationRevision: 0, activeRef: null, enabled: false, versions: [], coverage: 'synthetic read-only help; no saved or active revision' } });
      }
      ledger.unhandled.push(pathname + url.search); return route.abort('blockedbyclient');
    }
    if (pathname === '/api/v1/runtime/personal/conversations' && url.searchParams.has('personaId')) {
      if (!currentSession.developer || [...url.searchParams.keys()].length !== 1 || url.searchParams.get('personaId') !== helpMember.personaId) { ledger.unhandled.push(pathname + url.search); return route.abort('blockedbyclient'); }
      return route.fulfill({ json: { personaId: helpMember.personaId, memberConversationsVersion: 1, conversations: [], nextCursor: null } });
    }
    if (pathname === '/api/v1/developer/console/observations' && !currentSession.developer) {
      return route.fulfill({ status: 403, json: { code: 'forbidden', message: '隔离夹具：当前浏览器身份没有开发者观测权限' } });
    }
    const bodies: Record<string, unknown> = {
      '/api/v1/auth/status': { needsSetup: false }, '/api/v1/auth/session': currentSession,
      '/api/v1/auth/authoring': {revision:0,preferences:{theme:'dark',watermark:{enabled:false,text:'',position:'bottom-right',opacity:0.3}},skills:[],plugins:[]},
      '/api/v1/auth/profile': { userId: currentSession.user.id, loginName: currentSession.user.name, displayName: currentSession.user.name, revision: 0, updatedAt: null },
      // The ordinary account page reads contacts even while both code-login channels are off.
      '/api/v1/auth/methods': { password: true, email: false, phone: false },
      '/api/v1/auth/contacts': { items: [] },
      '/api/v1/auth/security/sessions': { sessions: [], truncated: false },
      '/api/v1/projects/page': { projects: (options.project || options.listedProject) && !options.unavailable ? snapshots.map(value => value.project) : [], hasMore: false },
      '/api/v1/runtime/capabilities': { capabilities: options.runtimeCapabilities ?? [] },
      // Explicit synthetic receipts for the current tool directory. No engine
      // or real API is used by these read-only help journeys.
      '/api/v1/creative-video/capabilities': { items: [{ id: 'video-smoothing', available: false, reason: '隔离帮助夹具：未配置专用引擎', engine: '' }, { id: 'video-upscaler', available: false, reason: '隔离帮助夹具：未配置专用引擎', engine: '' }], limits: { maxInputBytes: 104857600, maxDurationMs: 30000, maxInputPixels: 2073600, maxOutputPixels: 8294400, maxOutputFrames: 1800, maxProcessedPixels: 2000000000, wallSeconds: 600, maxOutputBytes: 104857600 }, execution: 'local-media-operation' },
      '/api/v1/runtime/usage': { caps: { images: null }, used: { images: 0, videoSeconds: 0, speechSeconds: 0, textTokens: 0 }, project: null },
      [`/api/v1/projects/${ids.project}/spending`]: {projectId:ids.project,settledCredits:0,heldCredits:0,releasedCredits:0,operations:0,asOf:'2026-10-28T00:00:00Z',scope:'runtime-attempts-and-transcription'},
      '/api/v1/messages/unread': { count: 0 }, '/api/v1/messages': { items: [], unread: 0, truncated: false },
      '/api/v1/messages/manage': { items: options.managedMessages ?? [], readers: 1, truncated: false },
      '/api/v1/runtime/personal/conversations': { conversations: [], nextCursor: null },
      '/api/v1/billing': { plans: [], paymentReady: false, balance: 0, subscriptionCredits: 0, topupCredits: 0, subscription: null, orders: [], planIntent: null, planIntentRevision: 0, settledCredits: 0, redemptionConfigured: false },
      '/api/v1/account/preferences': { revision: 0, appearance: 'dark', watermarkShow: true, watermarkText: 'AI生成', pluginIds: [], pluginsAllDisabled: false, budgetEnabled: false, budgetThreshold: 1000, generation: 'manual' },
      '/api/v1/personal-agent/profile': { name: '小拍', instructions: '', revision: 1 },
      '/api/v1/personal-agent/memories': { memories: [] },
      '/api/v1/runtime/node-conversations': { conversations: [], nextCursor: null },
      '/api/v1/uploads': { items: [], quota: { limits: { image: 10000, video: 10000, audio: 10000, text: 10000 }, usedBytes: 0, reservedBytes: 0, limitBytes: 10000 } },
      '/api/v1/knowledge/memes': { items: [], updatedAt: '2026-10-24T00:00:00Z', refresh: { state: 'idle', message: '' }, sources: [], automation: { enabled: false, intervalMinutes: 30 }, truncated: false },
      '/api/v1/members': { items: [{ id: currentSession.user.id, name: currentSession.user.name, role, revision: 1, disabled: false }] },
      '/api/v1/invitations': { items: [] },
      '/api/v1/workspace/audit': { items: [] },
      // ActivityNotices also loads the console snapshot. This is one explicit
      // known GET, not an unhandled-request exception or a live API fallback.
      '/api/v1/developer/console/observations': { coverage: 'bounded_sample', serverObservedAt: new Date().toISOString(), heartbeatStaleSeconds: 60, runLimit: 100, attemptLimit: 1000, runs: [], workers: [], backupStatus: 'uncollected' },
      [`/api/v1/projects/${ids.project}/creation-process`]: { items: [], watermark: { asOf: '2026-10-24T00:00:00Z', projectRevision: snapshot.project.revision, commandCount: 0, runCount: 0, eventCount: 0, attemptCount: 0, privateScope: 'current-author', complete: true, omissions: [], runSequences: {} } },
      [`/api/v1/projects/${ids.project}/creation-versions`]: { items: [] },
      [`/api/v1/projects/${ids.project}/creation-shares`]: { items: [] },
    };
    if (Object.hasOwn(bodies, pathname)) return route.fulfill({ json: bodies[pathname] });
    ledger.unhandled.push(pathname + url.search);
    return route.abort('blockedbyclient');
  });
  if (options.startPath !== undefined && (!options.startPath.startsWith('/') || new URL(options.startPath, allowedOrigin).origin !== allowedOrigin)) throw new Error('startPath must stay on the isolated test origin.');
  await page.goto(options.startPath ?? (options.project ? `/#editor/${ids.project}` : '/#home'), { waitUntil: 'domcontentloaded' });
  if (options.startPath === undefined) {
    if (options.project && !options.unavailable) await expect(page.locator('.free-workspace:visible')).toBeVisible();
    else if (!options.unavailable) await expect(page.getByRole('textbox', { name: '你的创作想法', exact: true })).toBeVisible();
  }
  const identity = await page.evaluate(() => (window as Window & { __helpEntryPageIdentity: string }).__helpEntryPageIdentity);
  return { ledger, snapshot, identity, delayNextSnapshot, session: currentSession, setSession(next: typeof currentSession) { currentSession = next; } };
}

export async function recordLedger({ page }: { page: Page }, testInfo: TestInfo, suffix = '') {
  const ledger = ledgers.get(page);
  if (!ledger) return;
  await mkdir(evidence, { recursive: true });
  const evidenceId = `${testInfo.testId}${suffix ? `-${suffix}` : ''}`.replace(/[^a-zA-Z0-9_-]/g, '-');
  await writeFile(`${evidence}/entry-ledger-${evidenceId}.json`, JSON.stringify({ title: testInfo.title, status: testInfo.status, ...ledger }, null, 2));
  if (testInfo.status !== 'passed' && !page.isClosed()) {
    const geometry = await page.evaluate(() => [...document.querySelectorAll<HTMLElement>('[role="dialog"], [role="alertdialog"], [role="alert"], nav[aria-label="帮助功能返回"]')].map(element => {
      const rect = element.getBoundingClientRect(), style = getComputedStyle(element);
      const ancestors = []; let parent: HTMLElement | null = element;
      while (parent && ancestors.length < 7) { ancestors.push({ tag: parent.tagName, role: parent.getAttribute('role'), className: parent.className, ariaHidden: parent.getAttribute('aria-hidden'), inert: parent.inert, display: getComputedStyle(parent).display }); parent = parent.parentElement; }
      return { tag: element.tagName, className: element.className, role: element.getAttribute('role'), text: element.getAttribute('role') === 'alert' ? element.textContent : undefined, modal: element.getAttribute('aria-modal'), label: element.getAttribute('aria-label'), state: element.getAttribute('data-state'), rect: { x: rect.x, y: rect.y, width: rect.width, height: rect.height }, display: style.display, visibility: style.visibility, pointerEvents: style.pointerEvents, ancestors };
    }));
    await writeFile(`${evidence}/entry-modal-geometry-${evidenceId}.json`, JSON.stringify(geometry, null, 2));
  }
}

async function settle(dialog: Locator) {
  await expect(dialog).toBeVisible();
  await dialog.evaluate(async element => { await Promise.all(element.getAnimations({ subtree: true }).filter(animation => animation.effect?.getTiming().iterations !== Infinity).map(animation => animation.finished.catch(() => undefined))); });
}

async function openHelp(page: Page) {
  await page.getByRole('button', { name: '打开个人中心', exact: true }).click();
  await page.getByRole('dialog', { name: '个人中心菜单', exact: true }).getByRole('button', { name: '帮助与反馈', exact: true }).click();
  await settle(help(page));
}

async function entry(page: Page, id: string) {
  const article = catalog.find(item => readFileSync(new URL(`../docs/help/${item.file}`, import.meta.url), 'utf8').includes(`](#orafo-open/${id})`));
  expect(article, `An actual Markdown entry exists for ${id}`).toBeTruthy();
  const menu = help(page).getByRole('button', { name: '打开文档目录', exact: true });
  if (await menu.isVisible()) await menu.click();
  await page.getByRole('navigation', { name: '帮助文档目录', exact: true }).getByRole('button', { name: article!.title, exact: true }).click();
  await expect(reader(page).getByRole('heading', { level: 1, name: article!.title, exact: true })).toBeVisible();
  const link = reader(page).locator(`[data-help-action="${id}"]`).first();
  await expect(link).toHaveRole('link');
  await expect(link).toHaveAttribute('type', 'button');
  await link.scrollIntoViewIfNeeded();
  const scroll = await reader(page).evaluate(element => element.scrollTop);
  return { link, article: article!, scroll };
}

async function launch(page: Page, id: string) {
  const source = await entry(page, id);
  await source.link.click();
  await expect(help(page)).toBeHidden();
  await expect(returnHelp(page)).toBeVisible();
  await expect(original(page)).toBeVisible();
  return source;
}

async function expectReading(page: Page, source: Awaited<ReturnType<typeof entry>>) {
  await settle(help(page));
  await expect(reader(page).getByRole('heading', { level: 1, name: source.article.title, exact: true })).toBeAttached();
  await expect.poll(() => reader(page).evaluate(element => element.scrollTop)).toBe(source.scroll);
  expect(await help(page).evaluate(element => element.contains(document.activeElement))).toBe(true);
}

async function capture(field: Locator, value: string): Promise<Draft> {
  // A server-backed unsent draft can already hold this exact text. Capturing
  // its DOM/caret must not manufacture a new edit and automatic draft PUT.
  await expect(field).toBeEditable();
  if (await field.inputValue() !== value) await field.fill(value);
  await field.focus();
  const start = Math.min(3, value.length), end = Math.min(9, value.length);
  await field.evaluate((element, range) => { (element as HTMLInputElement).setSelectionRange(...range); }, [start, end] as [number, number]);
  const handle = await field.elementHandle() as ElementHandle<HTMLInputElement | HTMLTextAreaElement>;
  return { handle, value, start, end, scroll: await field.evaluate(element => element.scrollTop) };
}

async function expectDraft(field: Locator, saved: Draft, focused = true) {
  await expect(field.page().getByRole('navigation', { name: '帮助功能返回', exact: true })).toHaveCount(0);
  expect(await saved.handle.evaluate(element => element.isConnected), 'Original draft DOM remains mounted').toBe(true);
  expect(await field.evaluate((element, previous) => element === previous, saved.handle)).toBe(true);
  await expect(field).toHaveValue(saved.value);
  if (focused) await expect(field).toBeFocused();
  expect(await field.evaluate(element => ({ start: (element as HTMLInputElement).selectionStart, end: (element as HTMLInputElement).selectionEnd, scroll: element.scrollTop }))).toEqual({ start: saved.start, end: saved.end, scroll: saved.scroll });
}

async function proof(page: Page, name: string, prepared: Awaited<ReturnType<typeof prepare>>, extra: Record<string, unknown> = {}) {
  expect(prepared.ledger.writes).toEqual([]);
  expect(prepared.ledger.unhandled).toEqual([]);
  expect(prepared.ledger.popups).toBe(0);
  expect(prepared.ledger.pageErrors).toEqual([]);
  expect(prepared.ledger.externalNavigation).toEqual([]);
  expect(prepared.ledger.documents).toHaveLength(1);
  expect(await page.evaluate(() => (window as Window & { __helpEntryPageIdentity: string }).__helpEntryPageIdentity)).toBe(prepared.identity);
  await writeFile(`${evidence}/${name}.json`, JSON.stringify({ ...prepared.ledger, samePageInstance: true, finalHash: new URL(page.url()).hash, ...extra }, null, 2));
}

async function expectDestination(page: Page, id: string) {
  const selectors: Record<string, string> = {
    'nav.home': '.new-studio-home', 'nav.projects': '.dashboard',
    'nav.assets': '.project-asset-library', 'nav.skills': '.skill-library',
    'nav.knowledge': '.knowledge-library', 'nav.examples': '.inspiration-card',
    'nav.director': '.director-shelf-grid', 'nav.messages': '.platform-messages',
    'open.hooks': '.hook-settings', 'project.timeline': '.film-timeline',
    'project.history': '.generation-history-dialog', 'project.progress': '.progress-drawer',
    'project.shortcuts': '.canvas-shortcut-panel',
  };
  if (selectors[id]) {
    await expect(page.locator(`${selectors[id]}:visible`).first()).toBeVisible();
    if (id === 'nav.projects') expect(new URL(page.url()).hash).toBe('#projects');
    return;
  }
  if (id === 'nav.tools' || id === 'nav.connections') {
    await expect(page.getByRole('searchbox', { name: id === 'nav.tools' ? '搜索创作工具' : '搜索插件与连接', exact: true })).toBeVisible(); return;
  }
  if (id === 'open.settings') { await expect(page.getByRole('tablist', { name: '设置分区', exact: true })).toBeVisible(); return; }
  if (id === 'open.personal-settings') { await expect(page.getByRole('textbox', { name: '协作偏好', exact: true })).toBeVisible(); return; }
  const dialogs: Record<string, string> = { 'open.notifications': '创作动态', 'open.new-project': '新建', 'open.import-archive': '导入完整工程', 'open.team': '工作室成员' };
  if (dialogs[id]) { await expect(page.getByRole('dialog', { name: dialogs[id], exact: true })).toBeVisible(); return; }
  const billing: Record<string, string> = { 'open.membership': '会员订阅', 'open.topup': '积分加油包', 'open.orders': '订阅与订单' };
  if (billing[id]) {
    await expect(page.getByRole('dialog', { name: '会员与积分中心', exact: true })).toBeVisible();
    await expect(page.getByRole('navigation', { name: '会员中心导航', exact: true }).getByRole('button', { name: billing[id], exact: true })).toHaveAttribute('aria-pressed', 'true'); return;
  }
  const skills: Record<string, string> = { 'skill.dialogue': '对白打磨', 'skill.cast': '角色与视觉设定', 'skill.storyboard': '导演分镜' };
  if (skills[id]) { await expect(page.getByRole('heading', { level: 1, name: skills[id], exact: true })).toBeVisible(); return; }
  const views: Record<string, string> = { 'project.workflow': 'workflow', 'project.storyboard': 'dialogue', 'project.assets': 'assets', 'project.records': 'activity' };
  if (views[id]) { await expect(page.locator('.free-workspace:visible')).toHaveAttribute('data-view', views[id]); return; }
  if (id === 'project.script') { await expect(page.getByRole('textbox', { name: '剧本创作指令', exact: true })).toBeVisible(); return; }
  throw new Error(`No concrete destination assertion exists for registered action: ${id}`);
}

async function newProjectReturnLayout(page: Page) {
  const dialog = page.getByRole('dialog', { name: '新建', exact: true });
  await settle(dialog);
  const controls = page.getByRole('navigation', { name: '帮助功能返回', exact: true });
  const submit = dialog.getByRole('button', { name: '进入创作工作台', exact: true });
  await expect(controls).toBeVisible();
  await expect(submit).toBeVisible();
  const [bar, cta, modal] = await Promise.all([controls.boundingBox(), submit.boundingBox(), dialog.boundingBox()]);
  expect(bar).not.toBeNull(); expect(cta).not.toBeNull(); expect(modal).not.toBeNull();
  const overlap = Math.max(0, Math.min(bar!.x + bar!.width, cta!.x + cta!.width) - Math.max(bar!.x, cta!.x)) * Math.max(0, Math.min(bar!.y + bar!.height, cta!.y + cta!.height) - Math.max(bar!.y, cta!.y));
  expect(overlap, 'Help return controls must not cover the original creation CTA').toBe(0);
  expect(bar!.x).toBeGreaterThanOrEqual(modal!.x);
  expect(bar!.y).toBeGreaterThanOrEqual(modal!.y);
  expect(bar!.x + bar!.width).toBeLessThanOrEqual(modal!.x + modal!.width);
  expect(bar!.y + bar!.height).toBeLessThanOrEqual(modal!.y + modal!.height);
  await page.screenshot({ path: `${evidence}/entry-new-project-target.png` });
  return { controls: bar, cta, dialog: modal, overlap };
}

export { evidence, catalog, actions, homeDraft, projectDraft, scriptDraft, secondProjectId, ids, helpMember, prepare, help, reader, original, returnHelp, settle, openHelp, entry, launch, expectReading, capture, expectDraft, proof, expectDestination, newProjectReturnLayout };
export async function openWorkbenchHelp(page: Page) {
  const trigger = page.locator('.free-workspace:visible [data-help-topic]:visible').first();
  await expect(trigger).toHaveRole('button');
  await trigger.click();
  await settle(help(page));
}
