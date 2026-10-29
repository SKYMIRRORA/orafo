import { expect, test, type Page } from '@playwright/test';
import { snapshotToProject } from '../web/lib/orafo/mapping';
import { ids, prepare, recordLedger } from './help-test-fixtures';

test.afterEach(recordLedger);
const assistant = (page: Page) => page.getByRole('complementary', { name: '创作助手', exact: true });

test('an empty-shot project keeps unsent input locally across reload without requesting a fictional server node', async ({ page }, info) => {
  const fixture = await prepare(page, {
    project: true, developer: false, startPath: '/#home',
    mutateSnapshot(snapshot) {
      // Exercise the real empty-project mapping path, rather than supplying a
      // fake server entity or allowing its non-existent draft URL in the fixture.
      snapshot.entities = snapshot.entities.filter(entity => !['shot', 'design'].includes(entity.type));
      const retained = new Set(snapshot.entities.map(entity => entity.id));
      snapshot.boardItems = snapshot.boardItems.filter(item => retained.has(item.entityId));
      snapshot.relations = snapshot.relations.filter(relation => retained.has(relation.sourceId) && retained.has(relation.targetId));
    },
  });
  const virtual = snapshotToProject(fixture.snapshot).index.virtual.shot;
  expect(virtual).toBeTruthy();
  expect(fixture.snapshot.entities.some(entity => entity.id === virtual)).toBe(false);
  expect(fixture.snapshot.entities.some(entity => ['shot', 'design'].includes(entity.type))).toBe(false);

  async function openInput() {
    await expect(page.locator('.free-workspace:visible')).toBeVisible();
    await page.getByRole('tab', { name: '工作流', exact: true }).click();
    await expect(page.locator(`[data-node="${virtual}"].free-node-selected`)).toBeVisible();
    const input = assistant(page).getByRole('textbox', { name: '给创作助手的要求', exact: true });
    await expect(input).toBeEnabled();
    return input;
  }

  await page.goto(`/#editor/${ids.project}`, { waitUntil: 'networkidle' });
  const original = '  尚未发送的本机要求\n保留空格与中文 😀  ';
  await (await openInput()).fill(original);
  await expect(assistant(page)).toContainText('本机已保存');
  await expect(assistant(page)).not.toContainText('草稿已保存到服务器');
  await expect(assistant(page).getByRole('button', { name: '发送创作要求', exact: true })).toBeDisabled();
  // Reload immediately after the edit: local persistence must not depend on a
  // server debounce, pagehide write, or a successful call for the virtual ID.
  await page.reload({ waitUntil: 'networkidle' });
  const restored = await openInput();
  await expect(restored).toHaveValue(original);
  const edited = original + '\n\n重载后继续编辑，仍未发送。';
  await restored.fill(edited);
  await page.reload({ waitUntil: 'networkidle' });
  await expect(await openInput()).toHaveValue(edited);
  await expect(assistant(page)).toContainText('本机已保存');
  await expect(assistant(page)).not.toContainText('草稿已保存到服务器');
  await expect(assistant(page).getByRole('button', { name: '发送创作要求', exact: true })).toBeDisabled();
  await page.screenshot({ path: info.outputPath('virtual-node-local-input.png') });

  const draftReads = fixture.ledger.reads.map(read => new URL(read, 'http://fixture.invalid')).filter(url => url.pathname === '/api/v1/cache/drafts');
  expect(draftReads.filter(url => url.searchParams.get('targetObjectId') === virtual)).toEqual([]);
  // The existing real script still follows its original remote-draft scope.
  expect(draftReads.some(url => url.searchParams.get('targetObjectId') === ids.story)).toBe(true);
  expect(fixture.ledger.writes).toEqual([]);
  expect(fixture.ledger.unhandled).toEqual([]);
  expect(fixture.ledger.pageErrors).toEqual([]);
  expect(fixture.ledger.popups).toBe(0);
  expect(fixture.ledger.externalNavigation).toEqual([]);
});
