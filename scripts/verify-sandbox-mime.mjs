import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { sandboxTestConfig as c } from './sandbox-test-env.mjs';

// Dedicated synthetic project only. No models, services, environment or DB edits.
const started = Date.now(), deadline = started + 120_000;
const directory = path.join(c.root, 'evidence/sandbox-mime-20261018', new Date(started).toISOString().replaceAll(':', '-'));
mkdirSync(directory, { recursive: true });
const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const requests = [], checks = [];
const summary = { startedAt: new Date(started).toISOString(), status: 'running', paidProviderCalls: 0, sourceVerifierSHA256: sha(readFileSync(new URL(import.meta.url))), checks, requests };
let cookie = '', csrf = '';
async function raw(route, { method = 'GET', body, form, expected = [200] } = {}) {
  assert.ok(Date.now() < deadline, 'MIME acceptance has a total two minute deadline');
  const response = await fetch(`http://127.0.0.1:${c.apiPort}/api/v1${route}`, { method, redirect: 'manual', signal: AbortSignal.timeout(Math.min(10000, Math.max(1, deadline - Date.now()))), headers: { Origin: `http://localhost:${c.webPort}`, ...(cookie ? { Cookie: cookie } : {}), ...(csrf ? { 'X-CSRF-Token': csrf } : {}), ...(body ? { 'Content-Type': 'application/json' } : {}), ...(form || method === 'POST' && route === '/projects' ? { 'Idempotency-Key': randomUUID() } : {}) }, body: form ?? (body ? JSON.stringify(body) : undefined) });
  requests.push({ method, route, status: response.status });
  assert.ok(expected.includes(response.status), `${method} ${route} returned ${response.status}`);
  return response;
}
const json = async (route, options) => (await raw(route, options)).json();
function fixture(name, mime, original) {
  const destination = path.join(directory, name);
  copyFileSync(original, destination);
  const bytes = readFileSync(destination);
  return { name, mime, path: destination, size: bytes.length, sha256: sha(bytes) };
}
async function upload(project, file) {
  const form = new FormData(); form.set('branchId', project.branchId);
  form.set('file', new Blob([readFileSync(file.path)], { type: file.mime }), file.name);
  const result = await json(`/projects/${project.id}/assets`, { method: 'POST', form, expected: [201] });
  assert.equal(result.asset.sha256, file.sha256); assert.equal(Number(result.asset.size), file.size);
  return result.asset;
}
async function inspect(project, name, files, sources, sheet) {
  const input = { id: randomUUID(), sessionId: randomUUID(), projectId: project.id, branchId: project.branchId, assetIds: sources.map(source => source.id), purpose: 'technical-inspect' };
  const accepted = await json('/runtime/sandbox/inspections', { method: 'POST', body: input, expected: [202] });
  assert.equal(accepted.run.id, input.id);
  summary[name] = { runId: input.id, files: files.map(({ path: _path, ...file }) => file) };
  let run;
  while (Date.now() < deadline) {
    run = await json(`/runtime/runs/${input.id}`);
    if (['succeeded', 'failed', 'cancelled', 'interrupted', 'waiting_input'].includes(run.state)) break;
    await new Promise(resolve => setTimeout(resolve, 600));
  }
  assert.equal(run?.state, 'succeeded', `${name} original Run must actually succeed: ${run?.reason ?? run?.state}`);
  const metadata = await json(`/runtime/runs/${input.id}/sandbox`);
  assert.equal(metadata.inspection.runId, input.id); assert.equal(metadata.inspection.state, 'succeeded');
  assert.equal(metadata.resources.length, 2);
  let report;
  const artifacts = [];
  for (const resource of metadata.resources) {
    assert.equal(resource.url, `/api/v1/runtime/runs/${input.id}/sandbox/resources/${resource.slot}`);
    const response = await raw(`/runtime/runs/${input.id}/sandbox/resources/${resource.slot}`);
    const bytes = Buffer.from(await response.arrayBuffer());
    assert.equal(bytes.length, resource.size); assert.equal(sha(bytes), resource.sha256);
    if (resource.slot === 'report') {
      assert.equal(resource.mediaType, 'application/json'); report = JSON.parse(bytes);
      assert.equal(report.schemaVersion, 1); assert.equal(report.profile, 'media-inspect-v1');
      assert.deepEqual(report.contactSheet, sheet);
    } else {
      assert.equal(resource.slot, 'contact-sheet'); assert.equal(resource.mediaType, 'image/png');
      assert.equal(bytes.subarray(0, 8).toString('hex'), '89504e470d0a1a0a');
      assert.equal(bytes.readUInt32BE(16), sheet.width); assert.equal(bytes.readUInt32BE(20), sheet.height);
    }
    writeFileSync(path.join(directory, `${name}-${resource.slot}.${resource.slot === 'report' ? 'json' : 'png'}`), bytes);
    artifacts.push(resource);
  }
  assert.equal(report.files.length, files.length);
  for (const [index, observation] of report.files.entries()) {
    assert.equal(observation.assetId, sources[index].id); assert.equal(observation.sha256, files[index].sha256);
    assert.equal(observation.mediaType, files[index].mime); assert.equal(observation.bytes, files[index].size);
    if (name === 'images') {
      assert.equal(observation.width, 720); assert.equal(observation.height, 272);
      assert.equal(observation.durationMs, 0); assert.equal(observation.videoStreams, 1); assert.equal(observation.audioStreams, 0);
    } else {
      assert.equal(observation.width, 0); assert.equal(observation.height, 0);
      assert.equal(observation.durationMs, 700); assert.equal(observation.videoStreams, 0); assert.equal(observation.audioStreams, 1);
    }
  }
  assert.deepEqual(await json(`/runtime/runs/${input.id}/sandbox`), metadata);
  summary[name].artifacts = artifacts;
  checks.push({ id: `${name}-real-inspection-integrity-dimensions-streams-reread`, status: 'passed', runId: input.id });
}
try {
  assert.equal(c.apiPort, 8797);
  const png = fixture('fixture.png', 'image/png', path.join(c.root, 'evidence/sandbox-cli-mcp-20261018/2026-10-18T09-49-53.799Z/cli-contact-sheet.png'));
  const jpegPath = path.join(directory, 'fixture.jpg');
  const converted = spawnSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-nostdin', '-i', png.path, '-frames:v', '1', '-q:v', '2', jpegPath], { encoding: 'utf8', windowsHide: true, timeout: 15000 });
  assert.equal(converted.status, 0, 'Trusted host ffmpeg converts the existing synthetic PNG into JPEG');
  const jpg = { name: 'fixture.jpg', mime: 'image/jpeg', path: jpegPath, size: readFileSync(jpegPath).length, sha256: sha(readFileSync(jpegPath)) };
  const audio = [1, 2, 3].map(index => fixture(`line-${index}.wav`, 'audio/wav', path.join(c.directory, 'fixtures', `line-${index}.wav`)));
  const response = await raw('/auth/login', { method: 'POST', body: { name: '沙箱完整链路验收', password: 'sandbox-test-pass-20261018' } });
  cookie = response.headers.getSetCookie().map(value => value.split(';')[0]).join('; ');
  csrf = (await response.json()).csrfToken;
  if (!csrf) csrf = (await json('/auth/session')).csrfToken;
  assert.ok(cookie && csrf);
  const created = await json('/projects', { method: 'POST', expected: [200, 201], body: { name: `沙箱 MIME 边界验收 ${started}`, kind: 'narrative', description: '独立合成PNG/JPEG与WAV技术检查，不调用模型' } });
  const snapshot = await json(`/projects/${created.id}`);
  const project = { id: created.id, branchId: snapshot.project.branchId }; summary.project = project;
  const files = [png, jpg, ...audio], assets = [];
  for (const file of files) assets.push(await upload(project, file));
  const before = await json(`/projects/${project.id}`);
  await inspect(project, 'images', files.slice(0, 2), assets.slice(0, 2), { width: 480, height: 136, columns: 2, rows: 1, frames: 2 });
  await inspect(project, 'audio', audio, assets.slice(2), { width: 240, height: 136, columns: 1, rows: 1, frames: 0 });
  assert.deepEqual(await json(`/projects/${project.id}`), before);
  checks.push({ id: 'project-unchanged-no-Take-or-adoption', status: 'passed', snapshotSHA256: sha(Buffer.from(JSON.stringify(before))) });
  summary.uiBoundary = { evidence: 'source review only; this script does not claim a CUA visit', sourceSHA256: sha(readFileSync(path.join(c.root, 'web/components/assistant/sandbox-inspection.tsx'))), audioOnlyBehavior: 'audio-only branch hides contact-sheet img/link and labels the only resource link 音频技术报告; no waveform claim' };
  summary.status = 'passed';
} catch (error) { summary.status = 'failed'; summary.error = error.message; process.exitCode = 1; }
finally {
  summary.finishedAt = new Date().toISOString(); summary.elapsedMs = Date.now() - started;
  const serialized = JSON.stringify(summary, null, 2);
  for (const secret of [cookie, csrf]) if (secret) assert.equal(serialized.includes(secret), false, 'Authentication material must stay out of evidence');
  writeFileSync(path.join(directory, 'result.json'), serialized);
  console.log(JSON.stringify({ status: summary.status, checks: checks.length, elapsedMs: summary.elapsedMs, error: summary.error, evidence: path.relative(c.root, path.join(directory, 'result.json')) }));
}
