import { createHash } from 'node:crypto';
import { expect, test, type Route } from '@playwright/test';
import { prepare, ids, recordLedger } from './help-test-fixtures';
import { methodLearningEvidenceReference } from '../web/lib/orafo/method-learning-evidence';
import { methodCommandHash, typedMethodInstallCommand } from '../web/lib/orafo/method-reuse-center';
import { teamJSON } from '../web/lib/orafo/creative-team-center';

const id = (n: number) => `ad000000-0000-4000-8000-${String(n).padStart(12, '0')}`, hash = (v: string) => v.repeat(64), at = '2026-10-29T00:00:00.000Z';
const sha = (value: string) => createHash('sha256').update(value).digest('hex');
test.afterEach(recordLedger);

test('ordinary method authorship preserves private learning pins, original unknown operation and separate installation', async ({ page }, info) => {
  const f = await prepare(page, { developer: true, listedProject: true, savedDraft: '', startPath: `/#editor/${ids.project}` });
  const unknown: string[] = [], writes: { path: string; body: Record<string, any> }[] = [], recoveries: string[] = [], authorOps = new Map<string, any>(), methodOps = new Map<string, any>();
  let published: any = null, install: any = null, lost = true, sourceAvailable = true;
  const definitionRef = { kind: 'definition', id: 'episode_writer', revision: 1, digest: hash('a') };
  const caseBody = { schemaVersion: 1, kind: 'creative_team_case_candidate', caseId: id(1), revisionId: id(2), createdAt: at, scope: { workspaceId: f.session.workspace.id, projectId: ids.project, branchId: ids.branch, target: 'generation' }, origin: { planId: id(3), taskId: id(4), generation: 1, runId: id(5), definitionRef, inputDigest: hash('b'), sourceDigest: hash('c'), evaluationCommandId: id(1) }, rubric: { version: 1, criteria: ['grounding'], failureClass: 'missing_evidence' }, observed: { verdict: 'needs_revision', score: 1, readReceiptIds: [], sourceReferences: [], knownArtifacts: [], unknownAttempts: 0, observedAt: at, loadedEntries: 0, coverage: { returned: 0, hasMore: false, completeForQuery: true } }, gaps: ['input_reference_only', 'full_agent_adapter_missing', 'history_snapshot_unverified'], modelCalled: false, state: 'candidate' };
  const candidate = { ...caseBody, digest: sha(teamJSON(caseBody)) };
  const sourcePage = (skillId: string | null) => ({ sources: skillId || !published ? [] : [{ id: published.id, title: published.title, sourceNamespace: 'project', availableVersions: 1 }], versions: skillId && published && skillId === published.id ? [published] : [], nextCursor: '' });
  const reject = (route: Route) => { const r = route.request(), u = new URL(r.url()); unknown.push(`${r.method()} ${u.pathname}${u.search}`); return route.fulfill({ status: 500, json: { error: { code: 'unhandled_learning_fixture' } } }); };
  async function handler(route: Route) {
    const request = route.request(), u = new URL(request.url()), path = u.pathname, method = request.method();
    const correctProject = () => u.searchParams.get('projectId') === ids.project;
    if (method === 'GET' && path === '/api/v1/runtime/skills/catalog' && correctProject() && [...u.searchParams.keys()].every(k => ['projectId', 'skillId'].includes(k))) return route.fulfill({ json: { ...sourcePage(u.searchParams.get('skillId')), hasMore: false } });
    if (method === 'GET' && path === '/api/v1/runtime/skill-authoring/operations' && correctProject() && u.searchParams.size === 1) return route.fulfill({ json: { items: [...authorOps.values()], nextCursor: '' } });
    const author = path.match(/^\/api\/v1\/runtime\/skill-authoring\/operations\/([a-f0-9-]+)$/);
    if (method === 'GET' && author && correctProject() && u.searchParams.size === 1 && authorOps.has(author[1])) { recoveries.push(author[1]); return route.fulfill({ json: authorOps.get(author[1]) }); }
    if (method === 'POST' && path === '/api/v1/runtime/skill-authoring/preview') {
      const c = request.postDataJSON(); expect(c).toMatchObject({ schemaVersion: 1, workspaceId: f.session.workspace.id, projectId: ids.project, actorId: f.session.user.id, kind: 'version.save' });
      expect(c.save.skill.learningEvidenceRef).toBeUndefined(); expect(c.save.learningEvidence).toMatchObject({ authorId: f.session.user.id, projectId: ids.project, branchId: ids.branch, deidentifiedConfirmed: true, reuseRightsConfirmed: true });
      expect(c.save.learningEvidence.sources).toEqual([{ evaluationId: id(1), taskId: id(4), generation: 1, runId: id(5), definitionRef, inputDigest: hash('b'), sourceDigest: hash('c') }]);
      const ref = await methodLearningEvidenceReference(c.operationId, c.save.learningEvidence);
      const skill = { ...c.save.skill, learningEvidenceRef: ref, verification: 'deterministic_validation_only_live_unverified', requiredInputs: ['goal'] };
      const validation = { valid: true, checks: [{ name: 'positive', passed: true, message: '原正例编译通过' }, { name: 'negative', passed: true, message: '原缺失目标反例拒绝' }], missingCapabilities: [], providerCalls: 0, verification: 'deterministic_validation_only' };
      const digest = hash('d');
      return route.fulfill({ json: { schemaVersion: 1, operation: c, skill, validation, source: null, beforeStatus: '', ready: true, blockers: [], digest, canonicalRequest: JSON.stringify({ ...c, previewDigest: digest }), learningCheck: { verification: 'zero_provider_deterministic_contract_validation_only', sourceCount: 1, evidenceDigest: ref!.digest, validationDigest: hash('e') } } });
    }
    if (method === 'POST' && path === '/api/v1/runtime/skill-authoring/operations') {
      const c = request.postDataJSON(); expect(c.kind).toBe('version.save'); expect(c.previewDigest).toBe(hash('d')); expect(c.save.skill.status).toBe('published');
      expect(authorOps.has(c.operationId)).toBe(false); writes.push({ path, body: c });
      const ref = await methodLearningEvidenceReference(c.operationId, c.save.learningEvidence);
      published = { ...c.save.skill, learningEvidenceRef: ref, verification: 'deterministic_validation_only_live_unverified', requiredInputs: ['goal'] };
      const canonicalRequest = JSON.stringify(c), receipt = { schemaVersion: 1, requestHash: sha(canonicalRequest), request: c, canonicalRequest, result: { operationId: c.operationId, kind: c.kind, version: { id: published.id, version: published.version, status: published.status, definitionSha256: hash('f') }, beforeStatus: '', source: null, createdAt: at } };
      authorOps.set(c.operationId, receipt); if (lost) { lost = false; return route.abort('connectionreset'); } return route.fulfill({ json: receipt });
    }
    if (method === 'GET' && path === '/api/v1/runtime/method-installs/sources' && correctProject() && [...u.searchParams.keys()].every(k => ['projectId', 'skillId'].includes(k))) return route.fulfill({ json: sourcePage(u.searchParams.get('skillId')) });
    if (method === 'GET' && path === '/api/v1/runtime/method-installs' && correctProject() && u.searchParams.size === 1) return route.fulfill({ json: { installs: install ? [{ install, selected: published, dependencies: [], blockers: sourceAvailable ? [] : ['原学习来源或本项目复用条件暂不可用；原方法及历史仍保留。'], usable: sourceAvailable && install.status === 'enabled', historicalRuns: 0 }] : [], nextCursor: '' } });
    if (method === 'GET' && path === '/api/v1/runtime/method-installs/preview' && correctProject() && [...u.searchParams.keys()].sort().join(',') === 'installId,kind,projectId,targetRef') {
      const kind = u.searchParams.get('kind'), installId = u.searchParams.get('installId'), targetRef = u.searchParams.get('targetRef');
      expect(['install.add', 'install.enable']).toContain(kind); expect(published).not.toBeNull(); expect(targetRef).toBe(`${published.id}@${published.version}`);
      return route.fulfill({ json: { schema: 1, installId, projectId: ids.project, actorId: f.session.user.id, kind, ...(install ? { install } : {}), targetRef, target: published, dependencies: [], differences: [], ready: sourceAvailable, writable: true, blockers: sourceAvailable ? [] : ['学习来源暂不可用'], warnings: [], expectedRevision: install?.revision ?? 0, digest: hash('a') } });
    }
    if (method === 'POST' && path === '/api/v1/runtime/method-installs/commands') {
      const c = typedMethodInstallCommand(request.postDataJSON()); expect(c.projectId).toBe(ids.project); expect(c.expectedRevision).toBe(install?.revision ?? 0); expect(['install.add', 'install.enable']).toContain(c.kind); expect(sourceAvailable).toBe(true); writes.push({ path, body: c });
      const status = c.kind === 'install.add' ? 'disabled' : 'enabled'; install = { id: c.installId, workspaceId: f.session.workspace.id, projectId: ids.project, sourceNamespace: 'project', skillId: published.id, selectedVersion: published.version, status, revision: c.expectedRevision + 1, dependencyLockId: id(20), createdBy: f.session.user.id, updatedBy: f.session.user.id, createdAt: at, updatedAt: at };
      const receipt = { commandId: c.commandId, actorId: f.session.user.id, projectId: ids.project, kind: c.kind, installId: c.installId, revision: install.revision, status, selectedVersion: published.version, dependencyLockId: id(20), createdAt: at, requestProof: { schemaVersion: 1, workspaceId: f.session.workspace.id, projectId: ids.project, actorId: f.session.user.id, requestHash: await methodCommandHash(c), request: c } }; methodOps.set(c.commandId, receipt); return route.fulfill({ json: receipt });
    }
    const original = path.match(/^\/api\/v1\/runtime\/method-installs\/commands\/([a-f0-9-]+)$/);
    if (method === 'GET' && original && correctProject() && u.searchParams.size === 1 && methodOps.has(original[1])) return route.fulfill({ json: methodOps.get(original[1]) });
    return reject(route);
  }
  await page.route('**/api/v1/runtime/skill-authoring/**', handler); await page.route('**/api/v1/runtime/skills/catalog?**', handler); await page.route('**/api/v1/runtime/method-installs**', handler);
  async function assertDialogFits(dialog: ReturnType<typeof page.getByRole>) {
    await expect(dialog).toBeVisible();
    await expect.poll(() => dialog.evaluate(element => {
      const rect = element.getBoundingClientRect();
      return rect.left >= 0 && rect.top >= 0 && rect.right <= innerWidth + 1 && rect.bottom <= innerHeight + 1 && element.scrollWidth <= element.clientWidth + 2;
    })).toBe(true);
  }
  async function open() {
    await page.goto(`/#editor/${ids.project}`, { waitUntil: 'networkidle' });
    await page.reload({ waitUntil: 'networkidle' });
    await page.getByRole('button', { name: '项目方法复用', exact: true }).click();
    const reuse = page.getByRole('dialog', { name: '项目方法复用', exact: true });
    await assertDialogFits(reuse);
    const authorEntry = reuse.getByRole('button', { name: '编写与发布方法版本', exact: true });
    await expect(authorEntry).toBeInViewport();
    await authorEntry.click();
    const author = page.getByRole('dialog', { name: '编写与发布固定方法版本', exact: true });
    await assertDialogFits(author);
    return author;
  }
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 900 });
    await open();
    await page.screenshot({ animations: 'disabled', path: info.outputPath(`learning-author-entry-${width}.png`), fullPage: true });
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  let dialog = await open(); await dialog.getByRole('textbox', { name: '新方法固定ID', exact: true }).fill('project.learning-app'); await dialog.getByRole('textbox', { name: '新方法版本号', exact: true }).fill('1.0.0'); await dialog.getByRole('textbox', { name: '新方法名称', exact: true }).fill('有原例边界的私有方法'); await dialog.getByRole('textbox', { name: '新方法用途', exact: true }).fill('仅在本次明确资料与目标内形成候选'); await dialog.getByRole('textbox', { name: '新方法说明', exact: true }).fill('先核对已经提供的材料，缺证据时保留未定项，不臆造来源。'); await dialog.getByRole('textbox', { name: '新方法不适用情形', exact: true }).fill('没有获准材料时不作确定判断'); await dialog.getByRole('combobox', { name: '新方法保存状态', exact: true }).selectOption('published');
  await dialog.getByRole('textbox', { name: '方法学习候选元数据', exact: true }).fill(JSON.stringify(candidate)); await dialog.getByRole('button', { name: '明确选入此原评价引用', exact: true }).click(); await expect(dialog).toContainText('已明确选择 1 份原评价'); expect(writes).toHaveLength(0);
  const deidentified = '我已去除方法说明和样例中的私密信息，不将原客户素材或原评论带入方法。', rights = '我有权将这份新写的方法说明和样例在本项目内复用，确认原来源仍可用于本次目的。';
  await dialog.getByRole('checkbox', { name: deidentified, exact: true }).check(); await dialog.getByRole('checkbox', { name: rights, exact: true }).check(); await page.reload({ waitUntil: 'networkidle' }); dialog = await open(); await expect(dialog).toContainText(id(1)); await expect(dialog.getByRole('checkbox', { name: deidentified, exact: true })).toBeChecked(); await expect(dialog.getByRole('textbox', { name: '新方法说明', exact: true })).toHaveValue('先核对已经提供的材料，缺证据时保留未定项，不臆造来源。');
  await dialog.getByRole('button', { name: '校验并预览这一个作者操作', exact: true }).click(); await expect(dialog).toContainText('实际正反例编译，未调用模型'); await dialog.getByRole('checkbox', { name: '确认作者固定版本操作', exact: true }).check(); await expect(dialog.getByRole('button', { name: '确认保存这一个作者操作', exact: true })).toBeDisabled(); await dialog.getByRole('checkbox', { name: '明确发布此方法新版本', exact: true }).check(); await dialog.getByRole('button', { name: '确认保存这一个作者操作', exact: true }).click(); await expect.poll(() => writes.length).toBe(1); await expect(dialog).toContainText('尚未完整核对');
  const originalId = String(writes[0].body.operationId); await page.reload({ waitUntil: 'networkidle' }); dialog = await open(); await expect(dialog.getByRole('button', { name: '校验并预览这一个作者操作', exact: true })).toBeDisabled(); await dialog.getByRole('button', { name: '查询原作者操作', exact: true }).click(); await expect(dialog).toContainText('原作者操作已完整回读，没有再次提交'); expect(writes).toHaveLength(1); expect(recoveries).toContain(originalId);
  expect(JSON.stringify(published)).not.toContain(id(1)); expect(JSON.stringify(published)).not.toContain('deidentifiedConfirmed'); await page.keyboard.press('Escape');
  const reuse = page.getByRole('dialog', { name: '项目方法复用', exact: true }); await reuse.getByRole('button', { name: '重新读取项目方法', exact: true }).click(); await reuse.locator('.method-reuse-source-list button').filter({ hasText: '有原例边界的私有方法' }).click(); await reuse.getByRole('combobox', { name: '方法复用固定版本', exact: true }).selectOption('1.0.0');
  for (const [preview, confirm] of [['预览添加此固定版本', '确认添加此固定版本'], ['预览启用原版本', '确认启用原固定版本']]) { await reuse.getByRole('button', { name: preview, exact: true }).click(); await reuse.getByRole('checkbox', { name: '确认方法变更差异与依赖', exact: true }).check(); await reuse.getByRole('button', { name: confirm, exact: true }).click(); await expect(reuse).toContainText('已保存并从原命令完整回读'); }
  expect(writes.map(row => row.body.kind)).toEqual(['version.save', 'install.add', 'install.enable']); sourceAvailable = false; await reuse.getByRole('button', { name: '重新读取项目方法', exact: true }).click(); await expect(reuse).toContainText('当前未准入运行'); await expect(reuse).toContainText('原学习来源或本项目复用条件暂不可用');
  for (const width of [1440, 390, 320]) { await page.setViewportSize({ width, height: 1000 }); await expect.poll(() => reuse.evaluate(element => element.scrollWidth <= element.clientWidth + 2)).toBe(true); await page.screenshot({ animations: 'disabled', path: info.outputPath(`learning-method-${width}.png`), fullPage: true }); }
  expect(writes).toHaveLength(3); expect(unknown).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.writes).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
});
