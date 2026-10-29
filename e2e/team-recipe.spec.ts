import { readFileSync } from 'node:fs';
import { mkdir, writeFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { prepare } from './help-test-fixtures';
import { parseTeamCatalog, type TeamRecipe } from '../web/lib/orafo/creative-team-center';

// Exported from the actual Go defaults, never a second hand-written catalog.
const catalog = parseTeamCatalog(JSON.parse(readFileSync('.local/team-recipe-ui/catalog.json', 'utf8')));
const base = '/api/v1/developer/creative-team';
const clock = '2026-10-29T00:00:00Z';
const digest = (revision: number) => String(revision).repeat(64);

test('a new recipe slot can select a fixed usable definition and save without invalid keys or handoff policy', async ({ page }) => {
  const f = await prepare(page, { developer: true, startPath: '/#home', savedDraft: '' });
  const writes: { path: string; body: Record<string, any> }[] = [], unhandled: string[] = [];
  let saved: TeamRecipe | null = null;
  await page.route('**/api/v1/developer/creative-team/**', async route => {
    const request = route.request(), url = new URL(request.url());
    const fail = () => { unhandled.push(`${request.method()} ${url.pathname}${url.search}`); return route.fulfill({ status: 500, json: { code: 'recipe_fixture_unknown', message: '未登记的请求' } }); };
    if (request.method() === 'GET' && url.pathname === `${base}/catalog` && !url.search) return route.fulfill({ json: catalog });
    if (request.method() === 'GET' && url.pathname === `${base}/documents` && ['key,kind,limit', 'cursor,key,kind,limit'].includes([...url.searchParams.keys()].sort().join(','))) {
      const kind = url.searchParams.get('kind'), key = url.searchParams.get('key');
      if (kind === 'definition' && catalog.personas.some(persona => persona.personaId === key)) {
        const definition = catalog.personas.find(persona => persona.personaId === key)!.definition;
        const paged = key === 'art', cursor = url.searchParams.get('cursor');
        if (cursor && (!paged || cursor !== 'older-art-versions')) return fail();
        const versions = paged ? cursor ? [2, 1] : [4, 3] : [4, 3, 2, 1];
        return route.fulfill({ json: { kind, key, workspaceId: f.session.workspace.id, headRevision: 4, activationRevision: 1, enabled: true, activeRef: { kind, id: key, revision: 1, digest: digest(1) }, versions: versions.map(revision => ({ kind, key, revision, digest: digest(revision), document: definition, state: ({ 1: 'active', 2: 'staged', 3: 'draft', 4: 'retired' } as Record<number, string>)[revision], createdBy: f.session.user.id, createdAt: clock })), ...(paged && !cursor ? { nextCursor: 'older-art-versions' } : {}), coverage: paged && !cursor ? 'partial' : 'all' } });
      }
      if (kind === 'recipe' && key === 'short_drama') return route.fulfill({ json: { kind, key, workspaceId: f.session.workspace.id, headRevision: saved ? 1 : 0, activationRevision: 0, enabled: false, activeRef: null, versions: saved ? [{ kind, key, revision: 1, digest: 'a'.repeat(64), document: saved, state: 'draft', createdBy: f.session.user.id, createdAt: clock }] : [], coverage: 'all' } });
      return fail();
    }
    if (request.method() === 'POST' && url.pathname === `${base}/documents`) {
      const body = request.postDataJSON(); writes.push({ path: url.pathname, body });
      expect(body.kind).toBe('recipe'); expect(body.key).toBe('short_drama'); expect(body.expectedRevision).toBe(0);
      const slots = (body.document as TeamRecipe).slots;
      expect(new Set(slots.map(slot => slot.slotId)).size).toBe(slots.length);
      for (const slot of slots) {
        expect(slot.slotId).toMatch(/^[a-z][a-z0-9_]{0,79}$/);
        expect(slot.handoffStrategy).toBe('accepted_only');
        expect(slot.definitionRef).toEqual({ kind: 'definition', id: slot.personaId, revision: 2, digest: digest(2) });
        expect(slot.taskTypes.length).toBeGreaterThan(0);
      }
      expect(new Set(slots.flatMap(slot => slot.taskTypes)).size).toBe(slots.flatMap(slot => slot.taskTypes).length);
      saved = body.document;
      return route.fulfill({ json: { commandId: body.commandId, kind: 'recipe', key: 'short_drama', action: 'save', ref: { kind: 'recipe', id: 'short_drama', revision: 1, digest: 'a'.repeat(64) }, state: 'draft', headRevision: 1, activationRevision: 0, enabled: false } });
    }
    return fail();
  });
  await page.goto('/#developer/creative-team/manage');
  const center = page.getByRole('region', { name: '创作团队中心', exact: true });
  await expect(center.getByRole('button', { name: '配方 8', exact: true })).toBeVisible();
  await center.getByRole('button', { name: '配方 8', exact: true }).click();
  await center.getByRole('button', { name: '短剧与漫剧', exact: false }).click();
  await expect(center.getByRole('button', { name: '增加按需职责槽', exact: true })).toBeEnabled();
  await center.getByRole('button', { name: '增加按需职责槽', exact: true }).click();
  const slots = center.locator('.ct-slot');
  await expect(slots).toHaveCount(3);
  const added = slots.nth(2);
  await expect(added.locator('h3')).toHaveText(/^[a-z][a-z0-9_]{0,79}$/);
  await expect(added.getByLabel('交接策略', { exact: true })).toHaveValue('accepted_only');
  await added.getByLabel('本团队成员名', { exact: true }).fill('本工程美术');
  await added.getByRole('combobox').first().selectOption('art');
  await expect(added.getByLabel('本团队成员名', { exact: true })).toHaveValue('本工程美术');
  await expect(added.getByLabel('任务类型（每行一项）', { exact: true })).not.toHaveValue('');
  for (let index = 0; index < 3; index++) {
    const slot = slots.nth(index);
    await slot.getByRole('button', { name: '读取该岗已保存版本', exact: true }).click();
    const picker = slot.getByRole('combobox', { name: /固定定义修订/ });
    await expect(picker.locator('option[value="3"]')).toHaveJSProperty('disabled', true);
    await expect(picker.locator('option[value="4"]')).toHaveJSProperty('disabled', true);
    if (index === 2) await slot.getByRole('button', { name: '继续读取该岗版本', exact: true }).click();
    await expect(picker.locator('option[value="2"]')).toHaveJSProperty('disabled', false);
    await picker.selectOption('2');
  }
  await center.getByRole('button', { name: '保存新修订', exact: true }).click();
  await expect(center).toContainText('新修订已保存');
  expect(writes).toHaveLength(1); expect(unhandled).toEqual([]); expect(f.ledger.unhandled).toEqual([]); expect(f.ledger.pageErrors).toEqual([]);
  await mkdir('.local/team-recipe-ui', { recursive: true });
  await writeFile('.local/team-recipe-ui/saved-recipe.json', JSON.stringify(saved, null, 2));
  await page.reload();
  await center.getByRole('button', { name: '配方 8', exact: true }).click();
  await center.getByRole('button', { name: '短剧与漫剧', exact: false }).click();
  await expect(center.locator('.ct-slot')).toHaveCount(3);
  expect(writes).toHaveLength(1);
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    await center.getByRole('button', { name: '增加按需职责槽', exact: true }).scrollIntoViewIfNeeded();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await page.screenshot({ path: `.local/team-recipe-ui/recipe-${width}.png` });
  }
});
