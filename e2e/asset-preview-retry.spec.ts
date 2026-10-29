import { expect, test, type Page, type TestInfo } from '@playwright/test';

type Audit = { loads: { tag: string; src: string }[]; plays: { tag: string; src: string }[]; playEvents: string[] };
type Ledger = { media: Record<string, number>; violations: unknown[]; requests: { method: string; url: string }[] };
const violations: string[] = [], errors: string[] = [];
test.beforeEach(async ({ context, page, baseURL }) => {
 violations.length = 0; errors.length = 0;
 await context.route('**/*', route => { const request = route.request(), url = new URL(request.url()); if (url.origin !== baseURL || request.method() !== 'GET' || url.pathname.startsWith('/api/')) { violations.push(request.method() + ' ' + request.url()); return route.abort(); } return route.continue(); });
 await page.addInitScript(() => {
  const state: Audit = { loads: [], plays: [], playEvents: [] };
  Object.assign(window, { mediaRetryAudit: state });
  const load = HTMLMediaElement.prototype.load, play = HTMLMediaElement.prototype.play;
  HTMLMediaElement.prototype.load = function() { state.loads.push({ tag: this.tagName, src: this.src }); return Reflect.apply(load, this, []); };
  HTMLMediaElement.prototype.play = function() { state.plays.push({ tag: this.tagName, src: this.src }); return Reflect.apply(play, this, []); };
  document.addEventListener('play', event => { if (event.target instanceof HTMLMediaElement) state.playEvents.push(event.target.src); }, true);
 });
 page.on('pageerror', error => errors.push(error.message));
});
async function ledger(page: Page): Promise<Ledger> { return (await page.request.get('/__ledger')).json(); }
async function audit(page: Page): Promise<Audit> { return page.evaluate(() => (window as unknown as { mediaRetryAudit: Audit }).mediaRetryAudit); }
async function open(page: Page, info: TestInfo, kind: 'audio' | 'image' | 'video', always = false) {
 const caseId = `${info.testId}-${kind}-${always ? 'fail' : 'recover'}`;
 await page.goto(`/?kind=${kind}&case=${encodeURIComponent(caseId)}${always ? '&always=1' : ''}`);
 await expect(page.getByRole('heading', { name: '素材预览原生读取验收', exact: true })).toBeVisible();
 await expect(page.getByRole('button', { name: '重新读取', exact: true })).toBeVisible();
 return `/media/${kind}-a.${kind === 'image' ? 'svg' : 'wav'}?case=${encodeURIComponent(caseId)}${always ? '&always=1' : ''}`;
}
async function noPlay(page: Page) {
 expect((await audit(page)).plays).toEqual([]); expect((await audit(page)).playEvents).toEqual([]);
 for (const media of await page.locator('audio,video').all()) { expect(await media.evaluate(node => (node as HTMLMediaElement).paused)).toBe(true); expect(await media.getAttribute('autoplay')).toBeNull(); }
}
test.afterEach(async ({ page }, info) => {
 const observed = await ledger(page); await info.attach('native-media-read-ledger', { body: JSON.stringify({ audit: await audit(page), ledger: observed, violations, errors }, null, 2), contentType: 'application/json' });
 expect(violations).toEqual([]); expect(observed.violations).toEqual([]); expect(observed.requests.filter(request => request.method !== 'GET')).toEqual([]); expect(errors).toEqual([]); await noPlay(page);
});

test('audio retry actually rereads the same trusted source without playing or a business write', async ({ page, baseURL }, info) => {
 const source = await open(page, info, 'audio'), before = (await ledger(page)).media[source];
 const original = await page.locator('audio').elementHandle(); expect(original).not.toBeNull();
 await page.getByRole('button', { name: '重新读取', exact: true }).click();
 await expect.poll(async () => (await ledger(page)).media[source] ?? 0).toBeGreaterThan(before);
 await expect.poll(() => page.locator('audio').evaluate(node => ({ ready: (node as HTMLMediaElement).readyState >= 1, error: (node as HTMLMediaElement).error?.code ?? null }))).toEqual({ ready: true, error: null });
 await expect(page.getByRole('button', { name: '重新读取', exact: true })).toHaveCount(0);
 expect(await page.locator('audio').getAttribute('src')).toBe(source); expect(await page.locator('audio').evaluate(node => (node as HTMLMediaElement).currentSrc)).toBe(baseURL + source);
 const proof = await audit(page), sameNode = await original!.evaluate(node => node === document.querySelector('audio'));
 expect(sameNode ? proof.loads.filter(call => call.tag === 'AUDIO' && call.src === baseURL + source).length : 1).toBeGreaterThan(0);
 await noPlay(page);
});

test('a failed audio reread keeps an explicit further retry and each click makes one new native read', async ({ page }, info) => {
 const source = await open(page, info, 'audio', true);
 for (let click = 0; click < 2; click++) {
  const before = (await ledger(page)).media[source];
  await page.getByRole('button', { name: '重新读取', exact: true }).click();
  await expect.poll(async () => (await ledger(page)).media[source] ?? 0).toBe(before + 1);
  await expect(page.getByRole('button', { name: '重新读取', exact: true })).toBeVisible();
  await expect.poll(() => page.locator('audio').evaluate(node => (node as HTMLMediaElement).error?.code ?? null)).not.toBeNull();
 }
});

for (const kind of ['image', 'video'] as const) test(`${kind} retains the existing failed-frame remount and same-source reread`, async ({ page, baseURL }, info) => {
 const source = await open(page, info, kind), before = (await ledger(page)).media[source];
 expect(await page.locator(kind === 'image' ? 'img' : 'video').count()).toBe(0);
 await page.getByRole('button', { name: '重新读取', exact: true }).click();
 await expect.poll(async () => (await ledger(page)).media[source] ?? 0).toBeGreaterThan(before);
 const media = page.locator(kind === 'image' ? 'img' : 'video'); await expect(media).toHaveCount(1); expect(await media.getAttribute('src')).toBe(source);
 if (kind === 'image') await expect.poll(() => media.evaluate(node => (node as HTMLImageElement).complete && (node as HTMLImageElement).naturalWidth > 0)).toBe(true);
 else { await expect.poll(() => media.evaluate(node => (node as HTMLMediaElement).readyState)).toBeGreaterThanOrEqual(1); expect(await media.evaluate(node => (node as HTMLMediaElement).currentSrc)).toBe(baseURL + source); }
 await expect(page.getByRole('button', { name: '重新读取', exact: true })).toHaveCount(0);
});

test('switching the item key retires failed audio A and reads only the new original B', async ({ page, baseURL }, info) => {
 const sourceA = await open(page, info, 'audio'), original = await page.locator('audio').elementHandle(), before = (await ledger(page)).media[sourceA];
 await page.getByRole('button', { name: '音频 B', exact: true }).click();
 const sourceB = sourceA.replace('audio-a.wav', 'audio-b.wav');
 await expect.poll(async () => (await ledger(page)).media[sourceB] ?? 0).toBeGreaterThan(0);
 await expect.poll(() => page.locator('audio').evaluate(node => (node as HTMLMediaElement).readyState)).toBeGreaterThanOrEqual(1);
 expect(await original!.evaluate(node => node.isConnected)).toBe(false); expect((await ledger(page)).media[sourceA]).toBe(before);
 expect(await page.locator('audio').getAttribute('src')).toBe(sourceB); expect(await page.locator('audio').evaluate(node => (node as HTMLMediaElement).currentSrc)).toBe(baseURL + sourceB);
 await expect(page.getByRole('button', { name: '重新读取', exact: true })).toHaveCount(0);
});
