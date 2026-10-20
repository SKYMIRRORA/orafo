import assert from 'node:assert/strict';
import { createHash, randomUUID } from 'node:crypto';
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { sandboxTestConfig as c } from './sandbox-test-env.mjs';
import { prepareSandboxFixtures } from './sandbox-chain-fixtures.mjs';

const base = `http://127.0.0.1:${c.apiPort}/api/v1`;
const evidence = path.join(c.root, 'evidence/sandbox-integration-20261018');
mkdirSync(evidence, { recursive: true });
let cookie = '', csrf = '';
const requests = [], checks = [];
const sha = b => createHash('sha256').update(b).digest('hex');
async function raw(route, { method = 'GET', body, multipart, expected = [200] } = {}) {
  const headers = { Origin: `http://localhost:${c.webPort}`, ...(cookie ? { Cookie: cookie } : {}), ...(csrf ? { 'X-CSRF-Token': csrf } : {}) };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (method === 'POST' && route === '/projects') headers['Idempotency-Key'] = randomUUID();
  if (multipart) headers['Idempotency-Key'] = randomUUID();
  const r = await fetch(`${base}${route}`, { method, headers, redirect: 'manual', body: multipart ?? (body === undefined ? undefined : JSON.stringify(body)) });
  requests.push({ method, route, status: r.status, at: new Date().toISOString() });
  if (!expected.includes(r.status)) {
    const failure = await r.json().catch(() => ({}));
    throw new Error(`${method} ${route}: HTTP ${r.status}, code ${failure?.error?.code ?? failure?.code ?? 'unknown'}`);
  }
  return r;
}
async function api(route, options) { return (await raw(route, options)).json(); }
async function authenticate() {
  const account = { name: '沙箱完整链路验收', password: 'sandbox-test-pass-20261018' };
  let r = await raw('/auth/setup', { method: 'POST', body: account, expected: [201, 400, 409] });
  if (r.status !== 201) r = await raw('/auth/login', { method: 'POST', body: account });
  cookie = r.headers.getSetCookie().map(v => v.split(';')[0]).join('; ');
  assert.ok(cookie, 'session cookie must come from real API');
  const session = await r.json(); csrf = session.csrfToken;
  if (!csrf) csrf = (await api('/auth/session')).csrfToken;
  assert.ok(csrf, 'real authenticated CSRF token required');
  return session;
}
async function project(name) {
  const p = await api('/projects', { method: 'POST', body: { name, kind: 'narrative', description: '独立沙箱验收项目，固定测试素材，无付费生成' }, expected: [201, 200] });
  const snapshot = await api(`/projects/${p.id}`);
  return { id: p.id, branchId: snapshot.project.branchId };
}
async function upload(p, file) {
  const form = new FormData();
  form.set('branchId', p.branchId);
  form.set('file', new Blob([readFileSync(file.path)], { type: file.mime }), file.name);
  const result = await api(`/projects/${p.id}/assets`, { method: 'POST', multipart: form, expected: [201] });
  assert.equal(result.asset.sha256, file.sha256);
  assert.equal(Number(result.asset.size), file.size);
  return result.asset;
}
async function settle(id) {
  const deadline = Date.now() + 180_000;
  let run;
  while (Date.now() < deadline) {
    run = await api(`/runtime/runs/${id}`);
    if (['succeeded', 'failed', 'cancelled', 'interrupted'].includes(run.state)) return run;
    if (run.state === 'waiting_input') throw new Error(`original inspection ${id} is waiting: ${run.lastError?.code ?? 'unknown'}`);
    await new Promise(resolve => setTimeout(resolve, 750));
  }
  throw new Error(`Original inspection timeout in ${run?.state ?? 'unknown'}; no replacement sent`);
}
const summary = { startedAt: new Date().toISOString(), syntheticMedia: true, paidProviderCalls: 0, api: `http://127.0.0.1:${c.apiPort}`, checks, requests, status: 'running' };
try {
  await authenticate();
  const p = await project(`沙箱完整链路 ${Date.now()}`);
  const sources = [];
  const fixtureFiles = prepareSandboxFixtures();
  for (const file of fixtureFiles) sources.push(await upload(p, file));
  const before = await api(`/projects/${p.id}`);
  const input = { id: randomUUID(), sessionId: randomUUID(), projectId: p.id, branchId: p.branchId, assetIds: sources.map(a => a.id), purpose: 'technical-inspect' };
  summary.projectId = p.id; summary.runId = input.id;
  const accepted = await Promise.all([api('/runtime/sandbox/inspections', { method: 'POST', body: input, expected: [202] }), api('/runtime/sandbox/inspections', { method: 'POST', body: input, expected: [202] })]);
  assert.ok(accepted.every(a => a.run.id === input.id));
  checks.push({ id: 'parallel-identical-admission', status: 'passed', runId: input.id });
  await raw('/runtime/sandbox/inspections', { method: 'POST', body: { ...input, assetIds: [...input.assetIds].reverse() }, expected: [409] });
  checks.push({ id: 'same-id-different-input-conflict', status: 'passed' });
  const run = await settle(input.id);
  assert.equal(run.state, 'succeeded', 'actual Run must succeed before reading result');
  const result = await api(`/runtime/runs/${input.id}/sandbox`);
  assert.equal(result.inspection.runId, input.id);
  assert.equal(result.inspection.sources.length, 9);
  assert.equal(result.resources.length, 2, 'only report and contact sheet are published');
  const artifacts = [];
  for (const resource of result.resources) {
    const response = await raw(`/runtime/runs/${input.id}/sandbox/resources/${resource.slot}`);
    const bytes = Buffer.from(await response.arrayBuffer());
    assert.equal(bytes.length, resource.size);
    assert.equal(sha(bytes), resource.sha256);
    assert.match(response.headers.get('cache-control') ?? '', /no-store/);
    assert.equal(response.headers.get('x-content-type-options'), 'nosniff');
    if (resource.mediaType === 'image/png') {
      assert.equal(bytes.subarray(0, 8).toString('hex'), '89504e470d0a1a0a');
      assert.ok(bytes.readUInt32BE(16) > 0 && bytes.readUInt32BE(20) > 0);
      writeFileSync(path.join(evidence, 'contact-sheet.png'), bytes);
    } else {
      const report = JSON.parse(bytes);
      assert.equal(report.schemaVersion, 1);
      assert.equal(report.profile, 'media-inspect-v1');
      assert.equal(report.files.length, 9);
      assert.deepEqual(report.contactSheet, { width: 720, height: 272, columns: 3, rows: 2, frames: 6 });
      for (const [index, item] of report.files.entries()) {
        assert.equal(item.assetId, sources[index].id);
        assert.equal(item.sha256, fixtureFiles[index].sha256);
        assert.equal(item.bytes, fixtureFiles[index].size);
        if (index < 6) {
          assert.equal(item.durationMs, 1000);
          assert.equal(item.width, 128); assert.equal(item.height, 96);
          assert.equal(item.videoStreams, 1); assert.equal(item.audioStreams, 0);
        } else {
          assert.equal(item.durationMs, 700);
          assert.equal(item.videoStreams, 0); assert.equal(item.audioStreams, 1);
        }
      }
      writeFileSync(path.join(evidence, 'technical-report.json'), JSON.stringify(report, null, 2));
    }
    artifacts.push({ slot: resource.slot, size: resource.size, sha256: resource.sha256, mediaType: resource.mediaType });
  }
  checks.push({ id: 'actual-isolated-output-and-authorized-retrieval', status: 'passed', artifacts });
  const after = await api(`/projects/${p.id}`);
  assert.deepEqual(after, before, 'inspection may not modify project entities, media, adoption or timeline');
  checks.push({ id: 'project-snapshot-unchanged', status: 'passed', beforeDigest: sha(Buffer.from(JSON.stringify(before))) });
  const reread = await api(`/runtime/runs/${input.id}/sandbox`);
  assert.deepEqual(reread, result);
  checks.push({ id: 'original-run-durable-reread', status: 'passed' });
  const outsider = await project(`沙箱隔离反例 ${Date.now()}`);
  await raw('/runtime/sandbox/inspections', { method: 'POST', body: { ...input, id: randomUUID(), projectId: outsider.id, branchId: outsider.branchId }, expected: [400, 403, 404, 409] });
  checks.push({ id: 'cross-project-source-rejected', status: 'passed' });
  await raw('/runtime/sandbox/inspections', { method: 'POST', body: { ...input, id: randomUUID(), command: 'echo unsafe' }, expected: [400] });
  await raw('/runtime/sandbox/inspections', { method: 'POST', body: { ...input, id: randomUUID(), assetIds: [sources[0].id, sources[0].id] }, expected: [400] });
  await raw(`/runtime/runs/${input.id}/sandbox/resources/unknown`, { expected: [400, 404] });
  checks.push({ id: 'arbitrary-command-duplicate-input-and-unknown-slot-rejected', status: 'passed' });
  summary.status = 'passed';
  summary.operationId = result.inspection.operationId;
} catch (error) {
  summary.status = 'failed'; summary.error = error.message; process.exitCode = 1;
} finally {
  summary.finishedAt = new Date().toISOString();
  const filename = `api-chain-${summary.finishedAt.replaceAll(':', '-')}.json`;
  writeFileSync(path.join(evidence, filename), JSON.stringify(summary, null, 2));
  console.log(JSON.stringify({ status: summary.status, checks: checks.map(x => x.id), error: summary.error, evidence: filename }));
}
