import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { closeSync, mkdirSync, openSync, readFileSync, realpathSync, renameSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { sandboxServiceTestEnv, sandboxTestConfig as c, sandboxTestEnv } from './sandbox-test-env.mjs';

// Default is preparation only. --execute requires the root's final service gate.
// The recovered worker stays in the original owned receipt for final cleanup;
// this verifier exits and creates no persistent Node launcher or new service.
const execute = process.argv.includes('--execute');
const started = Date.now(), deadline = started + 360_000;
const directory = path.join(c.root, 'evidence/sandbox-worker-recovery-20261018', new Date(started).toISOString().replaceAll(':', '-'));
mkdirSync(directory, { recursive: true });
const receiptPath = path.join(c.directory, 'processes.json');
const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const quote = value => `'${String(value).replaceAll("'", "''")}'`;
const samePath = (a, b) => typeof a === 'string' && typeof b === 'string' && path.resolve(a).toLowerCase() === path.resolve(b).toLowerCase();
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const requests = [], checks = [], transitions = [];
const summary = { startedAt: new Date(started).toISOString(), mode: execute ? 'execute' : 'prepare-only', status: 'running', paidProviderCalls: 0, productTimeoutChanged: false, timeoutSeconds: 360, verifierSHA256: sha(readFileSync(new URL(import.meta.url))), requests, checks, transitions };
let cookie = '', csrf = '', sandboxToken = '', guard, killed = false, killRequested = false, replacement;
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
function checked(executable, args, options = {}) {
  const result = spawnSync(executable, args, { windowsHide: true, encoding: 'utf8', timeout: 10000, ...options });
  assert.equal(result.status, 0, `${path.basename(executable)} safety/proof command failed; credentials excluded`);
  return result.stdout.trim();
}
function processInfo(pid, allowMissing = false) {
  assert.ok(Number.isSafeInteger(pid) && pid > 1 && pid !== process.pid);
  const output = checked('powershell.exe', ['-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', `$taskProcess = Get-CimInstance Win32_Process -Filter 'ProcessId = ${pid}'; if ($null -eq $taskProcess) { ${allowMissing ? "Write-Output 'null'; exit 0" : 'exit 12'} }; $taskProcess | Select-Object ProcessId,ExecutablePath,CreationDate | ConvertTo-Json -Compress`]);
  return JSON.parse(output);
}
function readReceipt() {
  const bytes = readFileSync(receiptPath), value = JSON.parse(bytes);
  assert.equal(value.owner, 'orafo.sandbox-e2e'); assert.equal(value.ownerId, '20261018');
  assert.equal(value.apiPort, 8797); assert.equal(value.namespace, 'orafo-sandbox-e2e-20261018');
  assert.equal(c.databasePort, 55443); assert.equal(c.apiPort, 8797);
  assert.ok(Array.isArray(value.children) && value.children.length === 2);
  const worker = value.children.find(child => child.name === 'worker'), api = value.children.find(child => child.name === 'api');
  for (const child of [worker, api]) {
    assert.ok(child && Number.isSafeInteger(child.pid) && child.pid > 1);
    const relative = path.relative(path.join(c.directory, 'bin'), realpathSync(child.executable));
    assert.ok(relative && !relative.startsWith('..') && !path.isAbsolute(relative));
    assert.equal(path.basename(child.executable), `${child.name}.exe`);
  }
  assert.notEqual(worker.pid, api.pid); assert.notEqual(worker.pid, value.supervisorPid);
  return { value, worker, api, sha256: sha(bytes) };
}
function protectDatabase() {
  const container = JSON.parse(checked('docker', ['inspect', c.container]))[0];
  assert.equal(container.Config.Labels?.[c.owner], c.ownerId);
  assert.equal(container.State.Running, true);
  assert.deepEqual(container.NetworkSettings.Ports['5432/tcp'], [{ HostIp: '127.0.0.1', HostPort: '55443' }]);
}
function databaseProof(projectId, runId) {
  assert.match(projectId, uuid); assert.match(runId, uuid);
  const sql = `SELECT json_build_object('inspections',(SELECT count(*) FROM sandbox_inspections i JOIN runtime_runs r ON r.id=i.run_id WHERE r.project_id='${projectId}'),'dispatchCount',(SELECT dispatch_count FROM sandbox_inspections WHERE run_id='${runId}'),'operationId',(SELECT operation_id FROM sandbox_inspections WHERE run_id='${runId}'),'sendCommits',(SELECT count(*) FROM runtime_events WHERE run_id='${runId}' AND event_type='sandbox.send_committed'),'publications',(SELECT count(*) FROM runtime_events WHERE run_id='${runId}' AND event_type='sandbox.report_published'),'artifacts',(SELECT count(*) FROM sandbox_artifacts WHERE run_id='${runId}'),'sourceEdges',(SELECT count(*) FROM sandbox_artifact_sources WHERE run_id='${runId}'),'takes',(SELECT count(*) FROM takes WHERE project_id='${projectId}'))`;
  return JSON.parse(checked('docker', ['exec', c.container, 'psql', '-U', 'sandbox_test', '-d', c.database, '-At', '-c', sql]));
}
async function raw(route, { method = 'GET', body, form, expected = [200] } = {}) {
  assert.ok(Date.now() < deadline, 'Whole worker recovery exceeded 360 seconds; original identity is retained');
  const response = await fetch(`http://127.0.0.1:8797/api/v1${route}`, { method, redirect: 'manual', signal: AbortSignal.timeout(Math.min(10000, Math.max(1, deadline - Date.now()))), headers: { Origin: `http://localhost:${c.webPort}`, ...(cookie ? { Cookie: cookie } : {}), ...(csrf ? { 'X-CSRF-Token': csrf } : {}), ...(body ? { 'Content-Type': 'application/json' } : {}), ...(form || method === 'POST' && route === '/projects' ? { 'Idempotency-Key': randomUUID() } : {}) }, body: form ?? (body ? JSON.stringify(body) : undefined) });
  requests.push({ method, route, status: response.status, elapsedMs: Date.now() - started });
  assert.ok(expected.includes(response.status), `${method} ${route} returned ${response.status}`);
  return response;
}
const json = async (route, options) => (await raw(route, options)).json();
async function originalOperation(operationId) {
  assert.match(operationId, uuid);
  const response = await fetch(`http://127.0.0.1:8810/v1/operations/${operationId}`, { headers: { Authorization: `Bearer ${sandboxToken}` }, signal: AbortSignal.timeout(3000), redirect: 'error' });
  if (response.status === 404) return;
  assert.equal(response.status, 200, 'Only the original authenticated sandbox operation is queried');
  const operation = await response.json(); assert.equal(operation.operationId, operationId);
  return operation;
}
function armExactWorker(worker) {
  const code = `$taskInfo = Get-CimInstance Win32_Process -Filter 'ProcessId = ${worker.pid}'; if ($null -eq $taskInfo -or $taskInfo.ExecutablePath -ne ${quote(worker.executable)}) { exit 12 }; $taskHandle = Get-Process -Id ${worker.pid} -ErrorAction Stop; $null = $taskHandle.Handle; if ($taskHandle.HasExited -or $taskHandle.Path -ne ${quote(worker.executable)}) { exit 13 }; Write-Output 'READY'; $taskGate = [Console]::ReadLine(); if ($taskGate -cne 'KILL-VERIFIED-WORKER') { exit 0 }; $taskHandle.Kill(); if (-not $taskHandle.WaitForExit(5000)) { exit 14 }; Write-Output 'KILLED';`;
  const child = spawn('powershell.exe', ['-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', code], { windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'] });
  child.stdin.on('error', () => {});
  let output = '', stderr = '', readyResolve, doneResolve, reject;
  const ready = new Promise((resolve, rejectReady) => { readyResolve = resolve; reject = rejectReady; });
  const done = new Promise(resolve => { doneResolve = resolve; });
  const timer = setTimeout(() => { reject(new Error('Exact worker guard did not become ready')); child.stdin.end('ABORT\n'); }, 10000);
  child.stdout.setEncoding('utf8').on('data', chunk => { output += chunk; if (output.includes('READY')) { clearTimeout(timer); readyResolve(); } });
  child.stderr.setEncoding('utf8').on('data', chunk => { stderr += chunk; });
  child.once('error', error => { clearTimeout(timer); reject(error); doneResolve({ code: -1, stderr }); });
  child.once('close', code => { clearTimeout(timer); if (!output.includes('READY')) reject(new Error('Exact worker path/handle guard rejected the target')); doneResolve({ code, output, stderr }); });
  return { child, ready, done };
}
async function restoreWorker(original) {
  if (replacement) return;
  const current = readReceipt(); assert.equal(current.sha256, original.sha256, 'Owned service receipt changed; preserve its new owner');
  assert.equal(processInfo(original.worker.pid, true), null, 'Original worker must be gone before restoring; never launch a duplicate');
  const environment = sandboxTestEnv(sandboxServiceTestEnv());
  assert.equal(environment.TEMPORAL_NAMESPACE, c.namespace); assert.equal(environment.ORAFO_API_ADDR, '127.0.0.1:8797');
  const descriptor = openSync(path.join(directory, 'restarted-worker.log'), 'a');
  const child = spawn(original.worker.executable, [], { cwd: path.join(c.root, 'backend'), env: environment, detached: true, windowsHide: true, stdio: ['ignore', descriptor, descriptor] });
  closeSync(descriptor);
  await new Promise((resolve, reject) => { child.once('spawn', resolve); child.once('error', reject); });
  replacement = { pid: child.pid, executable: original.worker.executable, executableSHA256: sha(readFileSync(original.worker.executable)), launchedAt: new Date().toISOString(), launcherPid: process.pid, launcherExecutable: process.execPath, launcherScript: fileURLToPath(import.meta.url), launcherPersists: false };
  child.unref(); summary.replacement = replacement; summary.replacementReceiptRegistered = false;
  const receipt = structuredClone(original.value);
  receipt.children = receipt.children.map(entry => entry.name === 'worker' ? { ...entry, pid: child.pid } : entry);
  receipt.workerRecovery = { owner: c.owner, ownerId: c.ownerId, evidenceDirectory: directory, oldPid: original.worker.pid, ...replacement };
  const temporary = `${receiptPath}.worker-recovery-${process.pid}.tmp`;
  writeFileSync(temporary, JSON.stringify(receipt, null, 2)); renameSync(temporary, receiptPath);
  summary.replacementReceiptRegistered = true;
  assert.ok(samePath(processInfo(child.pid).ExecutablePath, original.worker.executable), 'Restart must use the same worker executable');
}
let original, protectedAPI, protectedSupervisor, serviceHash;
try {
  assert.equal(process.platform, 'win32'); protectDatabase();
  original = readReceipt(); protectedAPI = processInfo(original.api.pid); protectedSupervisor = processInfo(original.value.supervisorPid);
  assert.ok(samePath(protectedAPI.ExecutablePath, original.api.executable));
  const initialWorker = processInfo(original.worker.pid); assert.ok(samePath(initialWorker.ExecutablePath, original.worker.executable));
  serviceHash = sha(readFileSync(path.join(c.directory, 'sandbox-service.json')));
  const service = JSON.parse(readFileSync(path.join(c.directory, 'sandbox-service.json')));
  assert.equal(service.url, 'http://127.0.0.1:8810'); assert.equal(service.testProfile, true);
  const workflowSource = readFileSync(path.join(c.root, 'backend/internal/workflows/sandbox.go'), 'utf8');
  assert.match(workflowSource, /StartToCloseTimeout:\s*4\s*\*\s*time.Minute/); assert.doesNotMatch(workflowSource, /HeartbeatTimeout/);
  summary.oracle = { startToCloseSeconds: 240, activityMaximumAttempts: 1, heartbeatTimeoutConfigured: false, explicitOriginalRunResumeAfterInterruption: true, workflowSHA256: sha(Buffer.from(workflowSource)) };
  summary.original = { ...original.worker, executableSHA256: sha(readFileSync(original.worker.executable)), apiPid: original.api.pid, supervisorPid: original.value.supervisorPid, receiptSHA256: original.sha256, sandboxProfileDigest: service.profileDigest };
  if (!execute) summary.status = 'prepared';
  else {
    sandboxToken = sandboxServiceTestEnv().ORAFO_SANDBOX_TOKEN;
    const auth = await raw('/auth/login', { method: 'POST', body: { name: '沙箱完整链路验收', password: 'sandbox-test-pass-20261018' } });
    cookie = auth.headers.getSetCookie().map(value => value.split(';')[0]).join('; '); csrf = (await auth.json()).csrfToken;
    if (!csrf) csrf = (await json('/auth/session')).csrfToken; assert.ok(cookie && csrf);
    const project = await json('/projects', { method: 'POST', expected: [200, 201], body: { name: `沙箱 worker 中断恢复 ${started}`, kind: 'narrative', description: '独立9项合成素材；真实worker故障，原ID恢复，无模型' } });
    const snapshot = await json(`/projects/${project.id}`), scope = { projectId: project.id, branchId: snapshot.project.branchId };
    summary.scope = scope;
    const assets = [], fixtures = [...Array.from({ length: 6 }, (_, i) => ({ name: `shot-${i + 1}.mp4`, mime: 'video/mp4' })), ...Array.from({ length: 3 }, (_, i) => ({ name: `line-${i + 1}.wav`, mime: 'audio/wav' }))];
    for (const file of fixtures) {
      const bytes = readFileSync(path.join(c.directory, 'fixtures', file.name));
      const form = new FormData(); form.set('branchId', scope.branchId); form.set('file', new Blob([bytes], { type: file.mime }), file.name);
      const uploaded = await json(`/projects/${project.id}/assets`, { method: 'POST', form, expected: [201] });
      assert.equal(uploaded.asset.sha256, sha(bytes)); assets.push(uploaded.asset);
    }
    const before = await json(`/projects/${project.id}`);
    const intent = { id: randomUUID(), sessionId: randomUUID(), ...scope, assetIds: assets.map(asset => asset.id), purpose: 'technical-inspect' };
    summary.intent = intent;
    const takesBefore = databaseProof(project.id, intent.id).takes;
    summary.baselineTakes = takesBefore;
    assert.equal(readReceipt().sha256, original.sha256);
    guard = armExactWorker(original.worker); await guard.ready;
    const accepted = await json('/runtime/sandbox/inspections', { method: 'POST', body: intent, expected: [202] });
    assert.equal(accepted.run.id, intent.id); const operationId = accepted.run.sandboxInspection.operationId;
    summary.operationId = operationId;
    const observeUntil = Math.min(deadline, Date.now() + 15000);
    let running;
    while (Date.now() < observeUntil) {
      const op = await originalOperation(operationId);
      if (op?.state === 'running') { running = op; break; }
      assert.ok(!op || !['succeeded', 'failed', 'cancelled'].includes(op.state), 'Original operation finished before a real running kill could be observed; worker preserved');
      await delay(80);
    }
    assert.ok(running, 'Must observe the actual original daemon operation running before killing worker');
    assert.equal(readReceipt().sha256, original.sha256);
    summary.runningObservedAt = new Date().toISOString();
    killRequested = true;
    guard.child.stdin.end('KILL-VERIFIED-WORKER\n');
    const stopped = await guard.done; assert.equal(stopped.code, 0); assert.ok(stopped.output.includes('KILLED')); assert.equal(stopped.stderr, '');
    killed = true; summary.killedAt = new Date().toISOString();
    await restoreWorker(original);
    checks.push({ id: 'running-original-operation-exact-worker-force-kill-and-same-exe-restart', status: 'passed' });
    let finalRun, previousState, resumed = false, lastProgress = 0;
    while (Date.now() < deadline) {
      const run = await json(`/runtime/runs/${intent.id}`);
      assert.equal(run.id, intent.id); assert.equal(run.sandboxInspection.operationId, operationId);
      if (run.state !== previousState) { transitions.push({ state: run.state, elapsedMs: Date.now() - started, reason: run.reason }); previousState = run.state; }
      if (run.state === 'succeeded') { finalRun = run; break; }
      assert.ok(!['failed', 'cancelled'].includes(run.state), `Original run ended ${run.state}; no replacement inspection is allowed`);
      if (['interrupted', 'waiting_input'].includes(run.state) && !resumed) {
        resumed = true;
        const control = { runId: intent.id, messageId: randomUUID(), kind: 'resume', expectedPlanRevision: run.planRevision };
        summary.resume = { ...control, persistedBeforeSend: true, sentAt: new Date().toISOString() };
        writeFileSync(path.join(directory, 'original-resume-intent.json'), JSON.stringify(summary.resume, null, 2));
        try { await raw(`/runtime/runs/${intent.id}/inputs`, { method: 'POST', body: { messageId: control.messageId, kind: control.kind, expectedPlanRevision: control.expectedPlanRevision }, expected: [202] }); summary.resume.postResponse = 'accepted'; }
        catch { summary.resume.postResponse = 'unknown; original inputs GET only'; }
      }
      if (resumed) {
        const receipts = await json(`/runtime/runs/${intent.id}/inputs`);
        summary.resume.receipt = receipts.inputs?.find(input => input.messageId === summary.resume.messageId && input.runId === intent.id && input.kind === 'resume')?.receipt ?? 'unknown';
      }
      if (Date.now() - lastProgress > 15000) { console.log(JSON.stringify({ progress: 'waiting for actual original Run recovery', runId: intent.id, operationId, state: run.state, elapsedSeconds: Math.floor((Date.now() - started) / 1000) })); lastProgress = Date.now(); }
      await delay(1000);
    }
    assert.equal(finalRun?.state, 'succeeded', 'Original Run did not recover within 360 seconds; identity retained');
    if (summary.resume) {
      const controls = await json(`/runtime/runs/${intent.id}/inputs`);
      assert.equal(controls.inputs?.length, 1, 'Only the one saved original resume input is allowed');
      const receipt = controls.inputs[0];
      assert.equal(receipt.runId, intent.id); assert.equal(receipt.messageId, summary.resume.messageId);
      assert.equal(receipt.kind, 'resume'); assert.equal(receipt.receipt, 'applied');
      summary.resume.receipt = receipt.receipt;
      assert.equal(requests.filter(request => request.method === 'POST' && request.route === `/runtime/runs/${intent.id}/inputs`).length, 1);
    }
    const originalOp = await originalOperation(operationId); assert.equal(originalOp.state, 'succeeded');
    const detail = await json(`/runtime/runs/${intent.id}/sandbox`); assert.equal(detail.inspection.operationId, operationId); assert.equal(detail.resources.length, 2);
    summary.artifacts = [];
    for (const resource of detail.resources) {
      assert.equal(resource.url, `/api/v1/runtime/runs/${intent.id}/sandbox/resources/${resource.slot}`);
      const bytes = Buffer.from(await (await raw(`/runtime/runs/${intent.id}/sandbox/resources/${resource.slot}`)).arrayBuffer());
      assert.equal(bytes.length, resource.size); assert.equal(sha(bytes), resource.sha256);
      if (resource.slot === 'report') { const report = JSON.parse(bytes); assert.equal(report.profile, 'media-inspect-v1'); assert.equal(report.files.length, 9); assert.equal(resource.sha256, originalOp.reportSHA256); }
      else { assert.equal(resource.slot, 'contact-sheet'); assert.equal(bytes.subarray(0, 8).toString('hex'), '89504e470d0a1a0a'); assert.equal(bytes.readUInt32BE(16), 720); assert.equal(bytes.readUInt32BE(20), 272); assert.equal(resource.sha256, originalOp.contactSheetSHA256); }
      writeFileSync(path.join(directory, `${resource.slot}.${resource.slot === 'report' ? 'json' : 'png'}`), bytes); summary.artifacts.push(resource);
    }
    const proof = databaseProof(project.id, intent.id); summary.database = proof;
    assert.equal(proof.operationId, operationId); assert.equal(proof.inspections, 1); assert.equal(proof.dispatchCount, 1); assert.equal(proof.sendCommits, 1); assert.equal(proof.publications, 1); assert.equal(proof.artifacts, 2); assert.equal(proof.sourceEdges, 18); assert.equal(proof.takes, takesBefore);
    summary.takeDelta = proof.takes - takesBefore;
    assert.deepEqual(await json(`/projects/${project.id}`), before);
    checks.push({ id: 'same-run-operation-one-dispatch-send-commit-publication-two-integrity-checked-resources-no-Take', status: 'passed' });
    assert.deepEqual(processInfo(original.api.pid), protectedAPI); assert.deepEqual(processInfo(original.value.supervisorPid), protectedSupervisor);
    assert.equal(sha(readFileSync(path.join(c.directory, 'sandbox-service.json'))), serviceHash);
    checks.push({ id: 'api-mock-supervisor-and-sandbox-daemon-preserved', status: 'passed' });
    summary.status = 'passed';
  }
} catch (error) { summary.status = 'failed'; summary.error = error.message; process.exitCode = 1; }
finally {
  if (guard && !killRequested) { guard.child.stdin.end('ABORT\n'); await guard.done; }
  if (killRequested && !killed) {
    try { killed = processInfo(original.worker.pid, true) === null; }
    catch (error) { summary.killVerificationError = error.message; }
  }
  if (killed && !replacement) {
    try { await restoreWorker(original); summary.restoredInFinally = true; }
    catch (error) { summary.restoreError = error.message; }
  }
  summary.finishedAt = new Date().toISOString(); summary.elapsedMs = Date.now() - started;
  const text = JSON.stringify(summary, null, 2);
  for (const secret of [cookie, csrf, sandboxToken]) if (secret) assert.equal(text.includes(secret), false, 'Authentication material must stay out of evidence');
  writeFileSync(path.join(directory, 'result.json'), text);
  console.log(JSON.stringify({ status: summary.status, checks: checks.length, elapsedMs: summary.elapsedMs, error: summary.error, restoreError: summary.restoreError, evidence: path.relative(c.root, path.join(directory, 'result.json')) }));
}
