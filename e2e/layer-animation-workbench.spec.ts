import { readFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { expect, test } from '@playwright/test';
import { prepare } from './help-test-fixtures';
import { ids } from '../web/lib/orafo/fixtures';

const document = { width: 1080, height: 1080, background: '#000000', elements: [{ id: 'title', type: 'rect', x: 100, y: 100, width: 100, height: 100, opacity: 1, rotation: 0, color: '#ff0000' }] };
test('original design, exact sampled frames, explicit export and reload recovery remain one animation', async ({ page }, info) => {
  const setup = await prepare(page, { listedProject: true });
  let prepares = 0, executes = 0, original: Record<string, any> | undefined, succeeded = false;
  const capability = { available: true, reason: '隔离固定Canvas动画引擎', engine: 'orafo-design-layer-linear-frames-v1', execution: 'deterministic_local_tool', limits: { maxDurationTick: 5000, maxPixels: 2073600, maxLayers: 64, maxTracks: 16, fps: [12, 24] } };
  await page.route('**/api/v1/layer-animations/capabilities', route => route.fulfill({ json: capability }));
  await page.route(`**/api/v1/projects/${ids.project}/layer-animation-designs?*`, route => {
    expect(new URL(route.request().url()).searchParams.get('branchId')).toBe(ids.branch);
    return route.fulfill({ json: { designs: [{ entityId: ids.note, title: '原分层画板', revision: 3, digest: 'a'.repeat(64), available: true, reason: '', document }] } });
  });
  const fixturePath = info.outputPath('synthetic-original-animation.mp4');
  execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-f', 'lavfi', '-i', 'color=c=black:s=1080x1080:r=12', '-f', 'lavfi', '-i', 'color=c=red:s=100x100:r=12', '-filter_complex', '[0:v][1:v]overlay=x=100+400*t/3:y=100:eval=frame', '-t', '3', '-an', '-c:v', 'libx264', '-pix_fmt', 'yuv420p', '-movflags', '+faststart', fixturePath]);
  const fixture = readFileSync(fixturePath);
  const probe = JSON.parse(execFileSync('ffprobe', ['-v', 'error', '-select_streams', 'v:0', '-show_entries', 'stream=width,height,r_frame_rate,nb_frames', '-of', 'json', fixturePath], { encoding: 'utf8' }));
  expect(probe.streams[0]).toMatchObject({ width: 1080, height: 1080, r_frame_rate: '12/1', nb_frames: '36' });
  const value = () => ({ id: original!.operationId, projectId: ids.project, branchId: ids.branch, workspaceId: setup.session.workspace.id, actorId: setup.session.user.id, state: succeeded ? 'succeeded' : 'prepared', digest: 'b'.repeat(64), spec: { request: original, design: document }, ...(succeeded ? { output: { assetId: ids.asset, takeId: ids.take, sha256: createHash('sha256').update(fixture).digest('hex'), bytes: fixture.length, url: `/api/v1/assets/${ids.asset}/file`, width: 1080, height: 1080, frames: 36, fps: 12 } } : {}) });
  await page.route(`**/api/v1/projects/${ids.project}/layer-animations**`, async route => {
    const request = route.request(), url = new URL(request.url());
    if (request.method() === 'POST' && url.pathname.endsWith('/layer-animations')) { prepares++; original = request.postDataJSON(); expect(original).toMatchObject({ schemaVersion: 1, designEntityId: ids.note, designRevision: 3, designDigest: 'a'.repeat(64), durationTick: 3000, fps: 12 }); return route.fulfill({ json: value() }); }
    if (request.method() === 'POST' && url.pathname.endsWith('/execute')) { executes++; expect(request.postDataJSON()).toEqual({ branchId: ids.branch, expectedDigest: 'b'.repeat(64) }); succeeded = true; return route.fulfill({ status: 503, json: { code: 'fixture_lost_reply', message: '原动画执行响应丢失' } }); }
    expect(request.method()).toBe('GET'); expect(url.pathname).toContain(original!.operationId); return route.fulfill({ json: value() });
  });
  await page.route(`**/api/v1/assets/${ids.asset}/file`, route => {
    const range = route.request().headers().range?.match(/^bytes=(\d+)-(\d*)$/);
    if (!range) return route.fulfill({ contentType: 'video/mp4', headers: { 'Accept-Ranges': 'bytes' }, body: fixture });
    const start = Number(range[1]), end = Math.min(range[2] ? Number(range[2]) : fixture.length - 1, fixture.length - 1);
    return route.fulfill({ status: 206, contentType: 'video/mp4', headers: { 'Content-Range': `bytes ${start}-${end}/${fixture.length}`, 'Accept-Ranges': 'bytes' }, body: fixture.subarray(start, end + 1) });
  });
  await page.goto('/#tools/layer-animation');
  const work = page.getByRole('region', { name: '画板分层动画', exact: true });
  await expect(work.getByRole('heading', { name: '让画板图层动起来', exact: true })).toBeVisible();
  await work.getByRole('combobox', { name: '所属工程', exact: true }).selectOption(ids.project);
  await work.getByRole('combobox', { name: '原设计', exact: true }).selectOption(ids.note);
  await work.getByRole('button', { name: 'title，添加关键帧', exact: true }).click();
  await work.getByRole('spinbutton', { name: 'title x', exact: true }).fill('500');
  const slider = work.getByRole('slider', { name: '预览帧', exact: true }); await slider.focus(); await slider.press('End');
  await expect(work).toContainText('第 36 / 36 帧');
  await expect.poll(() => work.locator('canvas').evaluate(node => [...(node as HTMLCanvasElement).getContext('2d')!.getImageData(495, 110, 1, 1).data])).toEqual([255, 0, 0, 255]);
  expect(prepares).toBe(0); expect(executes).toBe(0);
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 1000 : 780 });
    const prepare = work.getByRole('button', { name: '冻结这份设计和关键帧', exact: true }); await prepare.scrollIntoViewIfNeeded();
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    expect((await prepare.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await page.screenshot({ path: info.outputPath(`animation-${width}.png`), fullPage: true });
  }
  await work.getByRole('button', { name: '冻结这份设计和关键帧', exact: true }).click();
  await expect(work.getByRole('button', { name: '确认导出视频候选', exact: true })).toBeVisible(); expect(prepares).toBe(1); expect(executes).toBe(0);
  const originalId = original!.operationId;
  await work.getByRole('button', { name: '确认导出视频候选', exact: true }).click();
  await expect(work.getByRole('heading', { name: '原设计的视频候选', exact: true })).toBeVisible();
  await expect(work.locator('video')).toHaveAttribute('src', `/api/v1/assets/${ids.asset}/file`);
  const video = work.locator('video');
  await expect.poll(() => video.evaluate(node => (node as HTMLVideoElement).videoWidth)).toBe(1080);
  expect(await video.evaluate(node => (node as HTMLVideoElement).duration)).toBe(3);
  await video.evaluate(async node => { const video = node as HTMLVideoElement; video.muted = true; await video.play(); });
  await expect.poll(() => video.evaluate(node => (node as HTMLVideoElement).currentTime)).toBeGreaterThan(0.2);
  await video.evaluate(node => (node as HTMLVideoElement).pause());
  await page.reload();
  await expect(work).toContainText(originalId); await expect(work).toContainText('等待你检查和采用');
  await expect.poll(() => video.evaluate(node => (node as HTMLVideoElement).readyState)).toBeGreaterThanOrEqual(2);
  await video.evaluate(async node => {
    const video = node as HTMLVideoElement; video.muted = true;
    const frame = new Promise<void>(resolve => video.requestVideoFrameCallback(() => resolve()));
    await video.play(); await frame; video.pause();
    await new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
  });
  expect(prepares).toBe(1); expect(executes).toBe(1);
  await page.screenshot({ path: info.outputPath('animation-original-result-320.png'), fullPage: true });
  await work.getByRole('button', { name: '读取原动画任务', exact: true }).click();
  expect(prepares).toBe(1); expect(executes).toBe(1);
  expect(setup.ledger.pageErrors).toEqual([]); expect(setup.ledger.writes).toEqual([]); expect(setup.ledger.unhandled).toEqual([]);
});

test('missing local engine never offers an export dispatch', async ({ page }) => {
  const setup = await prepare(page, { listedProject: true });
  await page.route('**/api/v1/layer-animations/capabilities', route => route.fulfill({ json: { available: false, reason: '需要实际固定的Canvas运行包', engine: 'orafo-design-layer-linear-frames-v1', execution: 'deterministic_local_tool', limits: { maxDurationTick: 5000, maxPixels: 2073600, maxLayers: 64, maxTracks: 16, fps: [12, 24] } } }));
  await page.goto('/#tools/layer-animation');
  const work = page.getByRole('region', { name: '画板分层动画', exact: true });
  await expect(work).toContainText('需要实际固定的Canvas运行包');
  await expect(work.getByRole('button', { name: '冻结这份设计和关键帧', exact: true })).toBeDisabled();
  await expect(work.getByRole('button', { name: '确认导出视频候选', exact: true })).toHaveCount(0);
  expect(setup.ledger.writes).toEqual([]); expect(setup.ledger.pageErrors).toEqual([]);
});

test('reloading a draft never silently replaces its original design revision', async ({ page }) => {
  const setup = await prepare(page, { listedProject: true }); let revision = 3;
  await page.route('**/api/v1/layer-animations/capabilities', route => route.fulfill({ json: { available: true, reason: '隔离引擎已配置', engine: 'orafo-design-layer-linear-frames-v1', execution: 'deterministic_local_tool', limits: { maxDurationTick: 5000, maxPixels: 2073600, maxLayers: 64, maxTracks: 16, fps: [12, 24] } } }));
  await page.route(`**/api/v1/projects/${ids.project}/layer-animation-designs?*`, route => route.fulfill({ json: { designs: [{ entityId: ids.note, title: '原分层画板', revision, digest: (revision === 3 ? 'a' : 'c').repeat(64), available: true, reason: '', document }] } }));
  await page.goto('/#tools/layer-animation');
  const work = page.getByRole('region', { name: '画板分层动画', exact: true });
  await work.getByRole('combobox', { name: '所属工程', exact: true }).selectOption(ids.project);
  await work.getByRole('combobox', { name: '原设计', exact: true }).selectOption(ids.note);
  await work.getByRole('button', { name: 'title，添加关键帧', exact: true }).click();
  await work.getByRole('spinbutton', { name: 'title x', exact: true }).fill('500');
  const key = `orafo:layer-animation:v1:${setup.session.workspace.id}:${setup.session.user.id}:draft`;
  expect(await page.evaluate(key => JSON.parse(localStorage.getItem(key)!).source.revision, key)).toBe(3);
  revision = 4; await page.reload();
  await expect(work.getByRole('alert')).toContainText('设计已换版');
  await expect(work.getByRole('button', { name: '冻结这份设计和关键帧', exact: true })).toBeDisabled();
  expect(await page.evaluate(key => JSON.parse(localStorage.getItem(key)!).tracks[0].keyframes[1].x, key)).toBe(500);
  await expect(work.locator('canvas')).toHaveCount(0);
  await work.getByRole('button', { name: '保留旧关键帧，按当前设计重新设置', exact: true }).click();
  await expect(work.getByRole('alert')).toHaveCount(0);
  expect(await page.evaluate(key => JSON.parse(localStorage.getItem(key)!).source.revision, key)).toBe(4);
  expect(await page.evaluate(() => Object.keys(localStorage).some(key => key.includes(':draft-history:')))).toBe(true);
  expect(setup.ledger.writes).toEqual([]); expect(setup.ledger.pageErrors).toEqual([]);
});

test('cancel can reach the original operation before a held execute reply returns', async ({ page }, info) => {
  const setup = await prepare(page, { listedProject: true });
  const capability = { available: true, reason: '隔离引擎已配置', engine: 'orafo-design-layer-linear-frames-v1', execution: 'deterministic_local_tool', limits: { maxDurationTick: 5000, maxPixels: 2073600, maxLayers: 64, maxTracks: 16, fps: [12, 24] } };
  await page.route('**/api/v1/layer-animations/capabilities', route => route.fulfill({ json: capability }));
  await page.route(`**/api/v1/projects/${ids.project}/layer-animation-designs?*`, route => route.fulfill({ json: { designs: [{ entityId: ids.note, title: '原分层画板', revision: 3, digest: 'a'.repeat(64), available: true, reason: '', document }] } }));
  let original: Record<string, any> | undefined, state = 'prepared', executes = 0, cancels = 0, executeReturned = false;
  let releaseExecute!: () => void;
  const waitExecute = new Promise<void>(resolve => { releaseExecute = resolve; });
  const value = (reportedState = state) => ({ id: original!.operationId, projectId: ids.project, branchId: ids.branch, workspaceId: setup.session.workspace.id, actorId: setup.session.user.id, state: reportedState, digest: 'b'.repeat(64), spec: { request: original, design: document } });
  await page.route(`**/api/v1/projects/${ids.project}/layer-animations**`, async route => {
    const req = route.request(), url = new URL(req.url());
    if (req.method() === 'POST' && url.pathname.endsWith('/layer-animations')) { original = req.postDataJSON(); return route.fulfill({ json: value() }); }
    expect(url.pathname).toContain(original!.operationId);
    if (req.method() === 'POST' && url.pathname.endsWith('/execute')) {
      executes++; state = 'running'; const stale = value('running');
      await waitExecute;
      try { await route.fulfill({ json: stale }); executeReturned = true; } catch (error) { if (!page.isClosed()) throw error; }
      return;
    }
    if (req.method() === 'POST' && url.pathname.endsWith('/cancel')) { cancels++; expect(executeReturned).toBe(false); expect(req.postDataJSON()).toEqual({ branchId: ids.branch, expectedDigest: 'b'.repeat(64) }); state = 'cancelled'; return route.fulfill({ json: value() }); }
    expect(req.method()).toBe('GET'); return route.fulfill({ json: value() });
  });
  try {
    await page.goto('/#tools/layer-animation');
    const work = page.getByRole('region', { name: '画板分层动画', exact: true });
    await work.getByRole('combobox', { name: '所属工程', exact: true }).selectOption(ids.project);
    await work.getByRole('combobox', { name: '原设计', exact: true }).selectOption(ids.note);
    await work.getByRole('button', { name: 'title，添加关键帧', exact: true }).click();
    await work.getByRole('button', { name: '冻结这份设计和关键帧', exact: true }).click();
    await work.getByRole('button', { name: '确认导出视频候选', exact: true }).click();
    await expect.poll(() => executes).toBe(1);
    const cancel = work.getByRole('button', { name: '取消原动画任务', exact: true });
    await expect(cancel).toBeEnabled({ timeout: 3000 });
    await cancel.click(); await expect.poll(() => cancels).toBe(1);
    await expect(work).toContainText('cancelled'); expect(executeReturned).toBe(false);
    releaseExecute(); await expect.poll(() => executeReturned).toBe(true);
    await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
    await expect(work).toContainText('cancelled');
    await expect(work.getByRole('button', { name: '确认导出视频候选', exact: true })).toHaveCount(0);
    expect(executes).toBe(1); expect(cancels).toBe(1); expect(setup.ledger.writes).toEqual([]); expect(setup.ledger.pageErrors).toEqual([]);
    await page.screenshot({ path: info.outputPath('cancelled-after-late-running-response.png'), fullPage: true });
  } finally { releaseExecute(); }
});

test('a read-only member can preview an existing design but cannot freeze or export it', async ({ page }) => {
  const setup = await prepare(page, { listedProject: true, role: 'viewer' });
  await page.route('**/api/v1/layer-animations/capabilities', route => route.fulfill({ json: { available: true, reason: '隔离引擎已配置', engine: 'orafo-design-layer-linear-frames-v1', execution: 'deterministic_local_tool', limits: { maxDurationTick: 5000, maxPixels: 2073600, maxLayers: 64, maxTracks: 16, fps: [12, 24] } } }));
  await page.route(`**/api/v1/projects/${ids.project}/layer-animation-designs?*`, route => route.fulfill({ json: { designs: [{ entityId: ids.note, title: '原分层画板', revision: 3, digest: 'a'.repeat(64), available: true, reason: '', document }] } }));
  await page.goto('/#tools/layer-animation');
  const work = page.getByRole('region', { name: '画板分层动画', exact: true });
  await work.getByRole('combobox', { name: '所属工程', exact: true }).selectOption(ids.project);
  await work.getByRole('combobox', { name: '原设计', exact: true }).selectOption(ids.note);
  await work.getByRole('button', { name: 'title，添加关键帧', exact: true }).click();
  await expect(work.locator('canvas')).toBeVisible();
  await expect(work).toContainText('当前身份只读');
  await expect(work.getByRole('button', { name: '冻结这份设计和关键帧', exact: true })).toBeDisabled();
  await expect(work.getByRole('button', { name: '确认导出视频候选', exact: true })).toHaveCount(0);
  expect(setup.ledger.writes).toEqual([]); expect(setup.ledger.unhandled).toEqual([]); expect(setup.ledger.pageErrors).toEqual([]);
});

test('an undeployed animation API is shown as unavailable without a write', async ({ page }) => {
  const setup = await prepare(page, { listedProject: true });
  await page.route('**/api/v1/layer-animations/capabilities', route => route.fulfill({ status: 404, json: { code: 'not_found', message: '旧API未部署' } }));
  await page.goto('/#tools/layer-animation');
  const work = page.getByRole('region', { name: '画板分层动画', exact: true });
  await expect(work.getByRole('alert')).toContainText('当前服务尚未提供动画入口');
  await expect(work.getByRole('alert')).toContainText('核对部署版本');
  await expect(work.getByRole('button', { name: '冻结这份设计和关键帧', exact: true })).toBeDisabled();
  await expect(work.getByRole('button', { name: '确认导出视频候选', exact: true })).toHaveCount(0);
  expect(setup.ledger.writes).toEqual([]); expect(setup.ledger.unhandled).toEqual([]); expect(setup.ledger.pageErrors).toEqual([]);
});

test('a protected image failure clears the previous frame and requires an explicit reread', async ({ page }, info) => {
  const setup = await prepare(page, { listedProject: true });
  const secondId = '33333333-3333-4333-8333-333333333333';
  const imageDocument = { ...document, elements: [{ id: 'protected-image', type: 'image', x: 100, y: 100, width: 100, height: 100, rotation: 0, opacity: 1, assetId: ids.asset, url: `/api/v1/assets/${ids.asset}/file` }] };
  await page.route('**/api/v1/layer-animations/capabilities', route => route.fulfill({ json: { available: true, reason: '隔离引擎已配置', engine: 'orafo-design-layer-linear-frames-v1', execution: 'deterministic_local_tool', limits: { maxDurationTick: 5000, maxPixels: 2073600, maxLayers: 64, maxTracks: 16, fps: [12, 24] } } }));
  await page.route(`**/api/v1/projects/${ids.project}/layer-animation-designs?*`, route => route.fulfill({ json: { designs: [{ entityId: ids.note, title: '原红色画板', revision: 3, digest: 'a'.repeat(64), available: true, reason: '', document }, { entityId: secondId, title: '受保护原图画板', revision: 1, digest: 'c'.repeat(64), available: true, reason: '', document: imageDocument }] } }));
  const blue = Buffer.from(await page.evaluate(() => { const canvas = window.document.createElement('canvas'); canvas.width = canvas.height = 16; const ctx = canvas.getContext('2d')!; ctx.fillStyle = '#0000ff'; ctx.fillRect(0, 0, 16, 16); return canvas.toDataURL('image/png').split(',')[1]; }), 'base64');
  let imageReads = 0, permitted = false, releaseImage!: () => void;
  const heldImage = new Promise<void>(resolve => { releaseImage = resolve; });
  await page.route(`**/api/v1/assets/${ids.asset}/file`, async route => {
    imageReads++;
    if (!permitted) { await heldImage; return route.fulfill({ status: 403, json: { code: 'forbidden', message: '原图权限已撤回' } }); }
    return route.fulfill({ contentType: 'image/png', body: blue });
  });
  try {
    await page.goto('/#tools/layer-animation');
    const work = page.getByRole('region', { name: '画板分层动画', exact: true }), canvas = work.locator('canvas');
    await work.getByRole('combobox', { name: '所属工程', exact: true }).selectOption(ids.project);
    await work.getByRole('combobox', { name: '原设计', exact: true }).selectOption(ids.note);
    const pixel = () => canvas.evaluate(node => [...(node as HTMLCanvasElement).getContext('2d')!.getImageData(110, 110, 1, 1).data]);
    await expect.poll(pixel).toEqual([255, 0, 0, 255]);
    await work.getByRole('combobox', { name: '原设计', exact: true }).selectOption(secondId);
    await expect.poll(() => imageReads).toBe(1);
    await expect.poll(pixel).toEqual([0, 0, 0, 0]);
    releaseImage();
    const retry = work.getByRole('button', { name: '重新读取原图', exact: true });
    await expect(retry).toBeVisible();
    await expect.poll(pixel).toEqual([0, 0, 0, 0]);
    permitted = true; await retry.click();
    await expect.poll(() => imageReads).toBe(2);
    await expect.poll(pixel).toEqual([0, 0, 255, 255]);
    await expect(retry).toHaveCount(0);
    await page.screenshot({ path: info.outputPath('protected-original-image-reread.png'), fullPage: true });
    expect(setup.ledger.writes).toEqual([]); expect(setup.ledger.unhandled).toEqual([]); expect(setup.ledger.pageErrors).toEqual([]);
  } finally { releaseImage(); }
});

test('a definite local renderer busy refusal requires another explicit confirmation of the same operation', async ({ page }) => {
  const setup = await prepare(page, { listedProject: true });
  await page.route('**/api/v1/layer-animations/capabilities', route => route.fulfill({ json: { available: true, reason: '隔离引擎已配置', engine: 'orafo-design-layer-linear-frames-v1', execution: 'deterministic_local_tool', limits: { maxDurationTick: 5000, maxPixels: 2073600, maxLayers: 64, maxTracks: 16, fps: [12, 24] } } }));
  await page.route(`**/api/v1/projects/${ids.project}/layer-animation-designs?*`, route => route.fulfill({ json: { designs: [{ entityId: ids.note, title: '原分层画板', revision: 3, digest: 'a'.repeat(64), available: true, reason: '', document }] } }));
  let original: Record<string, any> | undefined, prepares = 0, executes = 0;
  const value = (state: string) => ({ id: original!.operationId, projectId: ids.project, branchId: ids.branch, workspaceId: setup.session.workspace.id, actorId: setup.session.user.id, state, digest: 'b'.repeat(64), spec: { request: original, design: document } });
  await page.route(`**/api/v1/projects/${ids.project}/layer-animations**`, async route => {
    const req = route.request(), url = new URL(req.url());
    if (req.method() === 'POST' && url.pathname.endsWith('/layer-animations')) { prepares++; original = req.postDataJSON(); return route.fulfill({ json: value('prepared') }); }
    expect(req.method()).toBe('POST'); expect(url.pathname).toBe(`/api/v1/projects/${ids.project}/layer-animations/${original!.operationId}/execute`);
    expect(req.postDataJSON()).toEqual({ branchId: ids.branch, expectedDigest: 'b'.repeat(64) });
    executes++;
    if (executes === 1) return route.fulfill({ status: 409, json: { code: 'animation_busy', message: '本机渲染器正在处理另一个动画，请稍后再次明确确认。' } });
    return route.fulfill({ json: value('running') });
  });
  await page.goto('/#tools/layer-animation');
  const work = page.getByRole('region', { name: '画板分层动画', exact: true });
  await work.getByRole('combobox', { name: '所属工程', exact: true }).selectOption(ids.project);
  await work.getByRole('combobox', { name: '原设计', exact: true }).selectOption(ids.note);
  await work.getByRole('button', { name: 'title，添加关键帧', exact: true }).click();
  await work.getByRole('button', { name: '冻结这份设计和关键帧', exact: true }).click();
  const execute = work.getByRole('button', { name: '确认导出视频候选', exact: true });
  await execute.click();
  await expect(work.getByRole('alert')).toContainText('本机渲染器正在处理另一个动画');
  await expect(execute).toBeEnabled();
  const key = `orafo:layer-animation:v1:${setup.session.workspace.id}:${setup.session.user.id}`;
  expect(await page.evaluate(key => JSON.parse(localStorage.getItem(key)!).stage, key)).toBe('prepared');
  expect(prepares).toBe(1); expect(executes).toBe(1);
  await execute.click(); await expect(work).toContainText('running');
  expect(prepares).toBe(1); expect(executes).toBe(2);
  expect(await page.evaluate(key => JSON.parse(localStorage.getItem(key)!).request.operationId, key)).toBe(original!.operationId);
  expect(setup.ledger.writes).toEqual([]); expect(setup.ledger.unhandled).toEqual([]); expect(setup.ledger.pageErrors).toEqual([]);
});
