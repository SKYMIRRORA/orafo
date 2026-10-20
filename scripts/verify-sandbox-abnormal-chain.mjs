import assert from 'node:assert/strict';
import { createHash, randomUUID } from 'node:crypto';
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { sandboxTestConfig as c } from './sandbox-test-env.mjs';

// Only the dedicated synthetic stack is used. No fault injection, worker
// termination, paid model, arbitrary guest command or alternate operation ID.
const base = `http://127.0.0.1:${c.apiPort}/api/v1`;
const evidence = path.join(c.root, 'evidence/sandbox-integration-20261018');
mkdirSync(evidence, { recursive: true });
const started = Date.now(), deadline = started + 120_000;
const hash = value => createHash('sha256').update(value).digest('hex');
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
const summary = { startedAt: new Date(started).toISOString(), status: 'running', deadlineMs: 120_000,
  syntheticMedia: true, paidProviderCalls: 0, checks: [], requests: [], operations: [],
  uncovered: ['worker/daemon crash recovery and dropped network receipts are covered by separate tests, not injected here'] };
let cookie = '', csrf = '', phase = 'authenticate', token = '', service;
function budget(max = 8000) {
  const left = deadline - Date.now();
  if (left <= 0) throw new Error('global 120-second deadline reached; no replacement submitted');
  return Math.min(max, left);
}
async function raw(route, { method = 'GET', body, multipart, expected = [200] } = {}) {
  const headers = { Origin: `http://localhost:${c.webPort}`, ...(cookie ? { Cookie: cookie } : {}), ...(csrf ? { 'X-CSRF-Token': csrf } : {}) };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (multipart || (method === 'POST' && route === '/projects')) headers['Idempotency-Key'] = randomUUID();
  const response = await fetch(`${base}${route}`, { method, headers, redirect: 'manual',
    body: multipart ?? (body === undefined ? undefined : JSON.stringify(body)), signal: AbortSignal.timeout(budget()) });
  summary.requests.push({ method, route, status: response.status, elapsedMs: Date.now() - started });
  if (!expected.includes(response.status)) {
    const value = await response.json().catch(() => ({}));
    throw new Error(`HTTP ${response.status} ${value?.error?.code ?? value?.code ?? 'unknown'} at ${route}`);
  }
  return response;
}
const api = async (route, options) => (await raw(route, options)).json();
async function authenticate() {
  const account = { name: '沙箱完整链路验收', password: 'sandbox-test-pass-20261018' };
  const response = await raw('/auth/login', { method: 'POST', body: account });
  cookie = response.headers.getSetCookie().map(value => value.split(';')[0]).join('; ');
  const login = await response.json(); csrf = login.csrfToken;
  if (!csrf) csrf = (await api('/auth/session')).csrfToken;
  assert.ok(cookie && csrf, 'authenticated synthetic session required');
  const session = await api('/auth/session');
  assert.equal(session.user.name, account.name, 'dedicated synthetic account required');
  return session;
}
async function daemon(id) {
  assert.match(id, uuid);
  const response = await fetch(`${service.url}/v1/operations/${id}`, { headers: { Authorization: `Bearer ${token}` }, signal: AbortSignal.timeout(budget(3000)) });
  if (response.status === 404) return null;
  assert.equal(response.status, 200, 'original sandbox operation must remain queryable');
  return response.json();
}
function observation(op) {
  return op && { operationId: op.operationId, requestHash: op.requestHash, state: op.state, profileDigest: op.profileDigest,
    sealed: op.sealed, terminationProven: op.terminationProven, errorCode: op.errorCode, elapsedMs: Date.now() - started };
}
async function until(label, fn, timeoutMs = 25_000, interval = 100) {
  const localDeadline = Math.min(deadline, Date.now() + timeoutMs);
  while (Date.now() < localDeadline) {
    const value = await fn(); if (value) return value;
    await delay(Math.min(interval, Math.max(1, localDeadline - Date.now())));
  }
  throw new Error(`${label} deadline reached; original identities retained`);
}
function database(projectId) {
  assert.match(projectId, uuid);
  const sql = `SELECT json_build_object('takes',(SELECT count(*) FROM takes WHERE project_id='${projectId}'),
    'runs',(SELECT COALESCE(json_agg(json_build_object('runId',r.id,'operationId',i.operation_id,'state',r.state,'inspectionState',i.state,'dispatchCount',i.dispatch_count,'profileDigest',i.profile_digest,
      'artifacts',(SELECT count(*) FROM sandbox_artifacts a WHERE a.run_id=r.id),
      'sendCommits',(SELECT count(*) FROM runtime_events e WHERE e.run_id=r.id AND e.event_type='sandbox.send_committed'),
      'publications',(SELECT count(*) FROM runtime_events e WHERE e.run_id=r.id AND e.event_type='sandbox.report_published'))), '[]'::json)
      FROM runtime_runs r JOIN sandbox_inspections i ON i.run_id=r.id WHERE r.project_id='${projectId}'))`;
  const result = spawnSync('docker', ['exec', c.container, 'psql', '-U', 'sandbox_test', '-d', c.database, '-At', '-c', sql],
    { encoding: 'utf8', windowsHide: true, timeout: budget(5000) });
  if (result.status !== 0) throw new Error('read-only dedicated database proof unavailable; diagnostics excluded');
  return JSON.parse(result.stdout.trim());
}
async function createInspection(projectId, branchId, assetIds, label) {
  const input = { id: randomUUID(), sessionId: randomUUID(), projectId, branchId, assetIds, purpose: 'technical-inspect' };
  const result = await api('/runtime/sandbox/inspections', { method: 'POST', body: input, expected: [202] });
  assert.equal(result.run.id, input.id); assert.match(result.run.sandboxInspection.operationId, uuid);
  const ids = { label, runId: input.id, operationId: result.run.sandboxInspection.operationId };
  summary.operations.push(ids);
  return { ...ids, planRevision: result.run.planRevision };
}
async function observeRunning(ids) {
  return until(`${ids.label} genuine running observation`, async () => {
    const op = await daemon(ids.operationId);
    if (op && ['succeeded', 'failed', 'cancelled', 'unknown'].includes(op.state)) throw new Error(`${ids.label} running window missed (${op.state}); no replacement created`);
    return op?.state === 'running' ? observation(op) : null;
  }, 25_000, 20);
}
async function control(ids, kind) {
  const input = { messageId: randomUUID(), kind, expectedPlanRevision: ids.planRevision };
  const receipt = await api(`/runtime/runs/${ids.runId}/inputs`, { method: 'POST', body: input, expected: [202] });
  assert.equal(receipt.messageId, input.messageId); assert.equal(receipt.runId, ids.runId);
  return input;
}
async function readResources(ids) {
  const details = await api(`/runtime/runs/${ids.runId}/sandbox`);
  assert.equal(details.inspection.runId, ids.runId); assert.equal(details.inspection.operationId, ids.operationId);
  assert.equal(details.inspection.state, 'succeeded'); assert.equal(details.resources.length, 2);
  for (const resource of details.resources) {
    const response = await raw(`/runtime/runs/${ids.runId}/sandbox/resources/${resource.slot}`);
    const bytes = Buffer.from(await response.arrayBuffer());
    assert.equal(hash(bytes), resource.sha256); assert.equal(bytes.length, resource.size);
    if (resource.slot === 'report') assert.equal(response.headers.get('content-disposition'), 'attachment; filename="inspection-report.json"');
  }
  return details;
}

try {
  service = JSON.parse(readFileSync(path.join(c.directory, 'sandbox-service.json'), 'utf8'));
  assert.equal(service.url, 'http://127.0.0.1:8810'); assert.equal(service.testProfile, true);
  token = readFileSync(path.join(c.directory, 'sandbox-token'), 'utf8');
  assert.match(token, /^[0-9a-f]{96}$/); summary.profileDigest = service.profileDigest;
  const session = await authenticate();
  const created = await api('/projects', { method: 'POST', expected: [200, 201], body: {
    name: `沙箱异常链合成验收 ${Date.now()}`, kind: 'narrative', description: '取消、原ID恢复、来源撤回验收，仅独立合成素材',
  } });
  const projectId = created.id, initial = await api(`/projects/${projectId}`), branchId = initial.project.branchId;
  assert.match(projectId, uuid); assert.match(branchId, uuid); summary.projectId = projectId; summary.branchId = branchId;
  const manifest = JSON.parse(readFileSync(path.join(c.directory, 'fixtures/manifest.json'), 'utf8'));
  assert.equal(manifest.synthetic, true); assert.equal(manifest.paidProviders, false); assert.equal(manifest.files.length, 9);
  const sources = [];
  for (const fixture of manifest.files) {
    const bytes = readFileSync(fixture.path); assert.equal(hash(bytes), fixture.sha256);
    const form = new FormData(); form.set('branchId', branchId); form.set('file', new Blob([bytes], { type: fixture.mime }), fixture.name);
    const uploaded = await api(`/projects/${projectId}/assets`, { method: 'POST', multipart: form, expected: [201] });
    assert.equal(uploaded.asset.sha256, fixture.sha256); sources.push(uploaded.asset);
  }
  const before = await api(`/projects/${projectId}`), baseline = database(projectId), assetIds = sources.map(source => source.id);
  summary.uploadBaseline = { takes: baseline.takes, inspections: baseline.runs.length };

  phase = 'actual running cancellation and physical termination';
  const cancelled = await createInspection(projectId, branchId, assetIds, 'cancel');
  const runningBeforeCancel = await observeRunning(cancelled), cancelInput = await control(cancelled, 'cancel');
  const stop = await until('cancelled original environment proof', async () => {
    const run = await api(`/runtime/runs/${cancelled.runId}`), details = await api(`/runtime/runs/${cancelled.runId}/sandbox`), op = await daemon(cancelled.operationId);
    return run.state === 'cancelled' && details.inspection.state === 'cancelled' && op?.terminationProven ? { run, details, op } : null;
  });
  assert.equal(stop.op.operationId, cancelled.operationId); assert.equal(stop.op.profileDigest, service.profileDigest);
  assert.equal(stop.details.resources.length, 0); assert.equal(stop.details.inspection.resources.length, 0);
  const cancelReceipts = (await api(`/runtime/runs/${cancelled.runId}/inputs`)).inputs;
  assert.equal(cancelReceipts.filter(input => input.messageId === cancelInput.messageId && input.receipt === 'applied').length, 1);
  const cancelledProof = database(projectId).runs.find(run => run.runId === cancelled.runId);
  assert.equal(cancelledProof.dispatchCount, 1); assert.equal(cancelledProof.sendCommits, 1); assert.equal(cancelledProof.artifacts, 0);
  summary.checks.push({ id: 'api-cancel-after-real-running-physical-termination', status: 'passed', runningBeforeCancel,
    stop: observation(stop.op), physicalCancellationObserved: stop.op.state === 'cancelled', database: cancelledProof });

  phase = 'pause and explicit resume of the same original operation';
  const resumed = await createInspection(projectId, branchId, assetIds, 'pause-resume');
  const runningBeforePause = await observeRunning(resumed), pauseInput = await control(resumed, 'pause');
  await until('Run paused', async () => (await api(`/runtime/runs/${resumed.runId}`)).state === 'paused');
  const originalFinished = await until('paused original sandbox completes', async () => {
    const op = await daemon(resumed.operationId); return op?.state === 'succeeded' && op.terminationProven ? op : null;
  });
  const pausedDetails = await api(`/runtime/runs/${resumed.runId}/sandbox`);
  assert.equal(pausedDetails.resources.length, 0, 'pause must prevent report publication');
  const resumeInput = await control(resumed, 'resume');
  await until('original Run resumes to success', async () => {
    const run = await api(`/runtime/runs/${resumed.runId}`);
    if (['failed', 'cancelled', 'interrupted', 'waiting_input'].includes(run.state)) throw new Error(`original resume stopped ${run.state}; no replacement submitted`);
    return run.state === 'succeeded';
  });
  const details = await readResources(resumed), resumedProof = database(projectId).runs.find(run => run.runId === resumed.runId);
  assert.equal(resumedProof.dispatchCount, 1); assert.equal(resumedProof.sendCommits, 1); assert.equal(resumedProof.artifacts, 2); assert.equal(resumedProof.publications, 1);
  const receipts = (await api(`/runtime/runs/${resumed.runId}/inputs`)).inputs;
  for (const input of [pauseInput, resumeInput]) assert.equal(receipts.filter(value => value.messageId === input.messageId && value.receipt === 'applied').length, 1);
  assert.deepEqual(await api(`/projects/${projectId}`), before, 'cancel/pause/resume must not change project content');
  summary.checks.push({ id: 'explicit-resume-original-run-original-operation-one-dispatch', status: 'passed', runningBeforePause,
    originalCompletedWhilePaused: observation(originalFinished), database: resumedProof,
    resources: details.resources.map(({ slot, mediaType, size, sha256 }) => ({ slot, mediaType, size, sha256 })) });

  phase = 'source withdrawal through formal API command';
  const assetId = sources[0].id, useRoute = `/projects/${projectId}/assets/${assetId}/use-record`;
  const record = (await api(`${useRoute}?branchId=${branchId}`)).record;
  const command = { commandId: randomUUID(), correlationId: randomUUID(), type: 'assetUse.save', schemaVersion: 1,
    workspaceId: session.workspace.id, projectId, branchId, actor: { kind: 'user', id: session.user.id },
    scope: { assetIds: [assetId], entityIds: [] }, expectedRevisions: { [record.id]: record.revision },
    payload: { assetId, values: { ...record.values, restrictionsText: '撤回此前素材检查与派生产物读取授权' },
      reason: '独立合成异常验收撤回来源使用条件', confirmImported: false } };
  await api(`${useRoute}/commands`, { method: 'POST', body: command });
  const updated = (await api(`${useRoute}?branchId=${branchId}`)).record;
  assert.equal(updated.revision, record.revision + 1);
  const generations = [], denied = [];
  for (let round = 0; round < 3; round++) {
    const revoked = await api(`/runtime/runs/${resumed.runId}/sandbox`);
    assert.equal(revoked.inspection.runId, resumed.runId); assert.equal(revoked.inspection.operationId, resumed.operationId);
    assert.equal(revoked.inspection.state, 'succeeded'); assert.equal(revoked.inspection.errorCode, 'SANDBOX_SOURCE_REVOKED');
    assert.deepEqual(revoked.inspection.sources, []); assert.deepEqual(revoked.resources, []); assert.deepEqual(revoked.inspection.resources, []);
    generations.push({ round, runId: revoked.inspection.runId, operationId: revoked.inspection.operationId,
      state: revoked.inspection.state, errorCode: revoked.inspection.errorCode, sources: 0, resources: 0 });
    for (const slot of ['report', 'contact-sheet']) {
      const response = await raw(`/runtime/runs/${resumed.runId}/sandbox/resources/${slot}`, { expected: [400, 403] });
      const error = await response.json(); assert.equal(error.error?.code, 'SANDBOX_SOURCE_REVOKED');
      denied.push({ round, slot, status: response.status, errorCode: error.error.code });
    }
    if (round === 0) await api(`${useRoute}/commands`, { method: 'POST', body: command });
    await delay(100);
  }
  assert.equal((await api(`${useRoute}?branchId=${branchId}`)).record.revision, updated.revision, 'command replay must not advance source again');
  const finalProof = database(projectId); assert.equal(finalProof.takes, baseline.takes); assert.equal(finalProof.runs.length, 2);
  for (const run of finalProof.runs) { assert.equal(run.dispatchCount, 1); assert.equal(run.sendCommits, 1); assert.equal(run.profileDigest, service.profileDigest); }
  summary.checks.push({ id: 'source-revocation-safe-state-readable-artifacts-denied-no-revival', status: 'passed', commandId: command.commandId,
    oldRevision: record.revision, newRevision: updated.revision, safeReads: generations, denied, finalDatabase: finalProof });
  assert.equal(JSON.parse(readFileSync(path.join(c.directory, 'sandbox-service.json'), 'utf8')).profileDigest, service.profileDigest);
  summary.status = 'passed';
} catch (error) {
  summary.status = 'failed'; summary.failure = { phase, type: error.name, message: String(error.message).split('\n')[0].slice(0, 280) };
  process.exitCode = 1;
} finally {
  token = ''; cookie = ''; csrf = '';
  summary.finishedAt = new Date().toISOString(); summary.elapsedMs = Date.now() - started;
  const filename = `abnormal-chain-${summary.finishedAt.replaceAll(':', '-')}.json`;
  writeFileSync(path.join(evidence, filename), JSON.stringify(summary, null, 2));
  console.log(JSON.stringify({ status: summary.status, checks: summary.checks.map(value => value.id), failure: summary.failure, elapsedMs: summary.elapsedMs, evidence: filename }));
}
