import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import { captureFilmReceipts } from './capture-film-receipts.mjs';

const ids = { project: '00000000-0000-4000-8000-000000000001', branch: '00000000-0000-4000-8000-000000000002', workspace: '00000000-0000-4000-8000-000000000003', text: '00000000-0000-4000-8000-000000000004', image: '00000000-0000-4000-8000-000000000005' };
const hash = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
function fixture(t, options = {}) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'orafo-receipts-test-'));
  t.after(() => { if (path.dirname(directory) === os.tmpdir() && path.basename(directory).startsWith('orafo-receipts-test-')) fs.rmSync(directory, { recursive: true, force: true }); });
  const local = path.join(directory, '.local'); fs.mkdirSync(local);
  const identityFile = path.join(local, 'fixture.json'), out = path.join(local, 'new-capture');
  const password = 'private-existing-fixture-password', cookie = 'PRIVATE_SESSION_COOKIE_1234567890', csrf = 'PRIVATE_CSRF_1234567890';
  fs.writeFileSync(identityFile, JSON.stringify({ name: 'existing-fixture', password }), { mode: 0o600 });
  const scope = { projectId: ids.project, branchId: ids.branch, workspaceId: ids.workspace };
  const runs = [
    { id: ids.text, scope, modality: 'text', state: 'succeeded', step: 1, result: { text: 'complete-original-text-'.repeat(500) } },
    { id: ids.image, scope, modality: 'image', state: 'waiting_external', step: 1, reason: 'PROVIDER_OUTCOME_UNKNOWN' },
  ];
  const calls = [];
  const json = (data, status = 200, headers = {}) => new Response(JSON.stringify(data) + '\n', { status, headers: { 'content-type': 'application/json', ...headers } });
  async function fetchImpl(input, init) {
    const url = new URL(input); calls.push({ method: init.method, path: url.pathname, query: url.search });
    assert.equal(init.redirect, 'manual');
    if (init.method === 'POST') {
      assert.equal(url.pathname, '/api/v1/auth/login');
      assert.equal(JSON.parse(init.body).password, password);
      if (options.loginFailure) return json({ error: 'do not retry' }, 503);
      return json({ csrfToken: csrf, workspace: { id: ids.workspace } }, 200, { 'set-cookie': `orafo_session=${cookie}; HttpOnly; Path=/` });
    }
    assert.equal(init.method, 'GET'); assert.equal(init.headers.Cookie, `orafo_session=${cookie}`);
    if (url.pathname === `/api/v1/projects/${ids.project}`) return json({ project: { id: ids.project, branchId: ids.branch, workspaceId: ids.workspace }, assets: [] });
    if (url.pathname === '/api/v1/runtime/runs') {
      if (options.repeatCursor) return json({ runs: [], nextCursor: 'same' });
      if (options.foreign) return json({ runs: [{ ...runs[0], scope: { ...scope, branchId: ids.image } }] });
      if (options.duplicate) return json({ runs: [runs[0], runs[0]] });
      if (!url.searchParams.get('cursor')) return json({ runs: [runs[0]], nextCursor: 'second' });
      return json({ runs: [runs[1]] });
    }
    const match = /^\/api\/v1\/runtime\/runs\/([^/]+)(?:\/(attempts|inputs|events))?$/.exec(url.pathname);
    assert.ok(match, `Unexpected URL ${url.pathname}`);
    const run = runs.find(run => run.id === match[1]); assert.ok(run);
    if (!match[2]) return json(options.echoSecret ? { ...run, result: { text: password } } : run);
    if (match[2] === 'attempts') return json({ attempts: [{ runId: run.id, operationId: `${run.id}-step-0001`, status: run.state === 'succeeded' ? 'succeeded' : 'unknown_outcome' }] });
    if (match[2] === 'inputs') return json({ inputs: [] });
    const after = Number(url.searchParams.get('after'));
    const count = run.id === ids.text ? after === 0 ? 500 : 1 : 0;
    return json({ after, events: Array.from({ length: count }, (_, index) => ({ runId: run.id, eventId: `event-${after + index + 1}`, seq: after + index + 1 })) });
  }
  return { origin: 'http://localhost:5191', project: ids.project, branch: ids.branch, identityFile, out, fetchImpl, calls, runs, password, cookie, csrf };
}

test('captures all pages, complete text response and pending unknown; stores no credentials', async t => {
  const f = fixture(t), summary = await captureFilmReceipts(f);
  assert.equal(summary.runCount, 2); assert.equal(summary.textRunCount, 1); assert.equal(summary.pendingReconciliation, 1); assert.equal(summary.allObservedRunsTerminal, false);
  assert.equal(f.calls.filter(call => call.method === 'POST').length, 1);
  assert.equal(f.calls.filter(call => call.path.endsWith('/events')).length, 3);
  const handoff = JSON.parse(fs.readFileSync(path.join(f.out, 'handoff.json')));
  for (const row of handoff.rows) { const bytes = fs.readFileSync(path.join(f.out, row.canonicalFile)); assert.equal(hash(bytes), row.responseSHA256); assert.deepEqual(JSON.parse(bytes), f.runs.find(run => run.id === row.id)); }
  assert.deepEqual(handoff.pendingReconciliation, [{ runId: ids.image, originalState: 'waiting_external', reconciliation: 'pending', dispatchAllowed: false }]);
  assert.equal(handoff.fullFilmAccepted, false); assert.equal(handoff.dispatchAllowed, false);
  const manifest = JSON.parse(fs.readFileSync(path.join(f.out, 'summary.json')));
  for (const file of manifest.files) {
    const bytes = fs.readFileSync(path.join(f.out, file.path)); assert.equal(hash(bytes), file.sha256);
    for (const secret of [f.password, f.cookie, f.csrf]) assert.equal(bytes.includes(Buffer.from(secret)), false);
  }
  assert.ok(fs.existsSync(path.join(f.out, 'CAPTURE_COMPLETE')));
});

test('local login failure is never retried and cannot create a completion marker', async t => {
  const f = fixture(t, { loginFailure: true });
  await assert.rejects(captureFilmReceipts(f), /HTTP 503/);
  assert.equal(f.calls.length, 1); assert.ok(!fs.existsSync(path.join(f.out, 'CAPTURE_COMPLETE')));
});

test('repeated cursors, duplicate Runs and foreign scope reject without completed handoff', async t => {
  for (const option of ['repeatCursor', 'duplicate', 'foreign']) {
    await t.test(option, async t => {
      const f = fixture(t, { [option]: true });
      await assert.rejects(captureFilmReceipts(f), /cursor|Duplicate Run|mismatch/);
      assert.ok(!fs.existsSync(path.join(f.out, 'handoff.json'))); assert.ok(!fs.existsSync(path.join(f.out, 'CAPTURE_COMPLETE')));
      assert.equal(f.calls.filter(call => call.method !== 'GET' && call.path !== '/api/v1/auth/login').length, 0);
    });
  }
});

test('refuses existing output and non-loopback origin before any login', async t => {
  const f = fixture(t); fs.mkdirSync(f.out);
  await assert.rejects(captureFilmReceipts(f), /already exists/); assert.equal(f.calls.length, 0);
  await assert.rejects(captureFilmReceipts({ ...f, origin: 'https://example.com' }), /loopback/); assert.equal(f.calls.length, 0);
});

test('unexpected credential echo is not written to receipt files', async t => {
  const f = fixture(t, { echoSecret: true });
  await assert.rejects(captureFilmReceipts(f), /authentication secret/);
  assert.ok(!fs.existsSync(path.join(f.out, `runs/${ids.text}/run.raw.json`))); assert.ok(!fs.existsSync(path.join(f.out, 'CAPTURE_COMPLETE')));
});
