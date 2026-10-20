import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { mkdtemp, readFile, realpath, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const enabled = process.env.ORAFO_CLI_LIVE === '1';
const base = 'http://127.0.0.1:8791';
const mock = 'http://127.0.0.1:8799';
const bin = fileURLToPath(new URL('../bin/orafo.mjs', import.meta.url));

test('live test-profile CLI: sessions, branch isolation, safe writes, generation outcomes, adoption and PNG download', { skip: !enabled, timeout: 240000 }, async () => {
  const temporaryRoot = await realpath(tmpdir());
  const directory = await mkdtemp(join(temporaryRoot, 'orafo-cli-live-'));
  const sessionFile = join(directory, 'session.json');
  const marker = `[CLI验收] ${randomUUID()}`;
  const imageEntity = randomUUID();
  let loggedIn = false;

  async function invoke(args, { input, token } = {}) {
    const env = { ...process.env, ORAFO_BASE_URL: base, ORAFO_SESSION_FILE: sessionFile };
    for (const name of ['ORAFO_API_TOKEN', 'ORAFO_LOGIN_NAME', 'ORAFO_LOGIN_PASSWORD']) delete env[name];
    if (token) env.ORAFO_API_TOKEN = token;
    const child = spawn(process.execPath, [bin, ...args, '--base-url', base, '--session-file', sessionFile], { env, stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true });
    let stdout = '';
    let stderr = '';
    child.stdout.setEncoding('utf8').on('data', value => { stdout += value; });
    child.stderr.setEncoding('utf8').on('data', value => { stderr += value; });
    const timer = setTimeout(() => child.kill(), 150000);
    const closed = new Promise((fulfill, reject) => {
      child.once('error', reject);
      child.once('close', (exit, signal) => fulfill({ exit, signal }));
    });
    child.stdin.on('error', () => {});
    child.stdin.end(input === undefined ? undefined : JSON.stringify(input));
    let status;
    try { status = await closed; }
    finally { clearTimeout(timer); }
    assert.equal(status.signal, null, 'CLI subprocess must finish before its deadline');
    assert.equal(stderr, '', 'CLI subprocess must not write diagnostic noise or secrets');
    let json;
    try { json = JSON.parse(stdout); }
    catch { throw new Error('CLI subprocess must return one JSON envelope'); }
    if (token) assert.equal(stdout.includes(token), false, 'Bearer token must never appear in CLI output');
    return { ...status, json };
  }

  async function cli(args, options) {
    const response = await invoke(args, options);
    if (response.exit !== 0 || !response.json.ok) throw new Error(`CLI ${args.slice(0, 2).join(' ')} failed (${response.json.error?.code ?? response.exit}): ${response.json.error?.message ?? 'no error envelope'}`);
    return response.json.data;
  }

  async function issueToken(scope) {
    // Fixture setup keeps the one-time token in memory. All tested platform
    // actions run through actual CLI subprocesses, whose stdout hides secrets.
    const session = JSON.parse(await readFile(sessionFile, 'utf8'));
    const response = await fetch(`${base}/api/v1/auth/tokens`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Cookie: session.cookie, 'X-CSRF-Token': session.csrfToken },
      body: JSON.stringify({ name: `${marker} ${scope}`, scope }),
      signal: AbortSignal.timeout(10000),
    });
    assert.equal(response.status, 201, 'Test token provisioning must succeed');
    const record = await response.json();
    assert.ok(typeof record.id === 'string' && typeof record.token === 'string' && record.token.length > 10, 'Token provisioning must return an identity and one-time credential');
    return record;
  }

  try {
    // This suite is deliberately pinned to the isolated local test profile.
    // Read the shared mock log without clearing another test's evidence.
    const mockResponse = await fetch(`${mock}/__mock/requests`, { signal: AbortSignal.timeout(5000) });
    assert.equal(mockResponse.status, 200, 'Local mock provider must be running');
    const mockLog = await mockResponse.json();
    assert.ok(Array.isArray(mockLog.text) && Array.isArray(mockLog.minimax));
    const login = await cli(['auth', 'login', '--data', '-'], { input: { name: '测试工作室', password: 'orafo-test-pass' } });
    assert.equal(login.authenticated, true);
    loggedIn = true;
    assert.equal((await cli(['auth', 'status'])).mode, 'session');
    const capability = await cli(['runtime', 'capabilities']);
    assert.equal(capability.capabilities.find(item => item.id === 'text.generate')?.model, 'MiniMax-M3', 'Generation must use the priced synthetic model in the isolated test profile');
    assert.equal(capability.capabilities.find(item => item.id === 'image.generate')?.available, true);

    const created = await cli(['projects', 'create', '--name', marker, '--kind', 'blank']);
    const projectId = created.id;
    assert.match(projectId, /^[0-9a-f-]{36}$/);
    assert.equal(created.name, marker);
    const projectFlags = ['--project', projectId];
    const initial = await cli(['projects', 'get', projectId]);
    assert.equal(initial.project.id, projectId);
    const branchId = initial.project.branchId;
    assert.match(branchId, /^[0-9a-f-]{36}$/);
    const forkId = randomUUID();
    await cli(['commands', 'send', '--data', '-'], { input: {
      projectId, branchId, type: 'branch.create', scope: { entityIds: [] },
      expectedRevisions: { [branchId]: initial.project.branchHeadRevision },
      payload: { id: forkId, name: `${marker} alternate` },
    } });
    const fork = await cli(['projects', 'get', projectId, '--branch', forkId]);
    assert.equal(fork.project.branchId, forkId);
    assert.equal(fork.project.defaultBranchId, branchId);

    const rejectedRunIds = [];
    for (const buildArguments of [
      id => ['runtime', 'run', '--data', '-', '--id', id],
      () => ['generate', 'text', '--data', '-', '--prompt', `${marker} conflicting flag`],
    ]) {
      const id = randomUUID();
      rejectedRunIds.push(id);
      const rejected = await invoke(buildArguments(id), { input: {
        id, projectId, branchId, goal: `${marker} forbidden raw override ${id}`, modality: 'text', mode: 'delegate',
        budget: { maxSteps: 1, maxOutputTokens: 500, maxDurationSeconds: 30 },
      } });
      assert.equal(rejected.exit, 2, 'Raw JSON and recipe flags must fail before creating a run');
      assert.equal(rejected.json.error.code, 'invalid_argument');
    }
    const invalidWaitId = randomUUID();
    rejectedRunIds.push(invalidWaitId);
    const invalidWait = await invoke(['generate', 'image', ...projectFlags, '--branch', branchId, '--id', invalidWaitId, '--prompt', `${marker} invalid wait`, '--wait', '--wait-timeout', '-1']);
    assert.equal(invalidWait.exit, 2, 'Invalid wait settings must fail before generation');
    const missingReviewId = randomUUID();
    rejectedRunIds.push(missingReviewId);
    const missingReview = await invoke(['generate', 'video', ...projectFlags, '--branch', branchId, '--entity', imageEntity, '--id', missingReviewId, '--prompt', `${marker} unreviewed first frame`, '--reference-inputs', JSON.stringify([{ bindingId: randomUUID(), expectedRevision: 1 }])]);
    assert.equal(missingReview.exit, 2, 'Pinned reference generation must require the caller-reviewed model and digest before submission');
    assert.ok(missingReview.json.error.message.includes('--expected-reference-model'));
    for (const id of rejectedRunIds) {
      const absent = await invoke(['runtime', 'get', id]);
      assert.equal(absent.json.ok, false);
      assert.equal(absent.json.error.status, 404, 'Rejected writes must leave no durable run');
    }

    const dryRunId = randomUUID();
    const preview = await cli(['generate', 'image', ...projectFlags, '--branch', branchId, '--id', dryRunId, '--prompt', `${marker} dry run`, '--dry-run']);
    assert.equal(preview.dryRun, true);
    assert.equal(preview.request.method, 'POST');
    assert.equal(preview.request.body.id, dryRunId);
    assert.equal(preview.request.body.branchId, branchId);
    const dryRunAbsent = await invoke(['runtime', 'get', dryRunId]);
    assert.equal(dryRunAbsent.json.error.status, 404, 'Dry run must never create a durable run');

    const readToken = await issueToken('read');
    const writeToken = await issueToken('write');
    assert.equal((await cli(['auth', 'status'], { token: readToken.token })).mode, 'bearer');
    assert.equal((await cli(['projects', 'get', projectId], { token: readToken.token })).project.id, projectId);
    const denied = await invoke(['entities', 'create', ...projectFlags, '--entity', randomUUID(), '--title', `${marker} denied`], { token: readToken.token });
    assert.notEqual(denied.exit, 0);
    assert.equal(denied.json.ok, false);
    assert.equal(denied.json.error.status, 403);

    await cli(['entities', 'create', ...projectFlags, '--entity', imageEntity, '--type', 'shot', '--title', `${marker} image`], { token: writeToken.token });
    const textPrompt = `${marker} text. Reply briefly about a quiet studio.`;
    const text = await cli(['generate', 'text', ...projectFlags, '--prompt', textPrompt, '--wait', '--wait-timeout', '120000', '--poll-interval', '100'], { token: writeToken.token });
    assert.equal(text.complete, true);
    assert.equal(text.run.state, 'succeeded');
    assert.equal(text.run.result.text, 'ok');
    assert.equal(text.run.scope.projectId, projectId);
    assert.equal(text.run.scope.branchId, branchId, 'Default generation must pin the project branch');
    const forkText = await cli(['generate', 'text', ...projectFlags, '--branch', forkId, '--prompt', `${marker} alternate text`, '--wait', '--wait-timeout', '120000', '--poll-interval', '100'], { token: writeToken.token });
    assert.equal(forkText.run.scope.branchId, forkId);
    const mainRuns = await cli(['runtime', 'list', ...projectFlags]);
    assert.ok(mainRuns.runs.some(item => item.id === text.run.id));
    assert.equal(mainRuns.runs.some(item => item.id === forkText.run.id), false, 'Default listing must not mix alternate branch runs');
    assert.ok(mainRuns.runs.every(item => item.scope.branchId === branchId));
    const forkRuns = await cli(['runtime', 'list', ...projectFlags, '--branch', forkId]);
    assert.deepEqual(forkRuns.runs.map(item => item.id), [forkText.run.id]);
    const wrongScope = await invoke(['runtime', 'events', text.run.id, ...projectFlags, '--branch', forkId]);
    assert.equal(wrongScope.exit, 1);
    assert.equal(wrongScope.json.error.code, 'SCOPE_MISMATCH');
    assert.equal(wrongScope.json.error.details.runId, text.run.id);
    const imagePrompt = `${marker} image. A blue ceramic cup in soft studio light.`;
    const image = await cli(['generate', 'image', ...projectFlags, '--entity', imageEntity, '--prompt', imagePrompt, '--size', '1024x1024', '--wait', '--wait-timeout', '120000', '--poll-interval', '100'], { token: writeToken.token });
    assert.equal(image.complete, true);
    assert.equal(image.run.state, 'succeeded');
    assert.equal(image.run.scope.projectId, projectId);
    assert.equal(image.run.scope.branchId, branchId);
    assert.deepEqual(image.run.scope.objectIds, [imageEntity]);

    const events = await cli(['runtime', 'events', image.run.id, '--after', '0']);
    assert.ok(Array.isArray(events.events) && events.events.length > 0);
    assert.ok(events.events.every(item => item.runId === image.run.id));
    const inputs = await cli(['runtime', 'inputs', image.run.id]);
    assert.ok(Array.isArray(inputs.inputs));
    const beforeAdoption = await cli(['projects', 'get', projectId]);
    const candidate = beforeAdoption.takes.find(item => item.entityId === imageEntity);
    assert.ok(candidate, 'Generated image must be recorded as a project take');
    assert.equal(candidate.selected, false, 'Generation must leave the image unadopted');
    const candidateAsset = beforeAdoption.assets.find(item => item.id === candidate.assetId);
    assert.equal(candidateAsset.mimeType, 'image/png');
    await cli(['candidates', 'select', candidate.id, ...projectFlags]);
    const adopted = await cli(['projects', 'get', projectId], { token: readToken.token });
    assert.equal(adopted.takes.find(item => item.id === candidate.id).selected, true);

    const failedId = randomUUID();
    const failedPrompt = `${marker} [[fail]] confirmed provider rejection`;
    const failed = await invoke(['generate', 'image', ...projectFlags, '--branch', branchId, '--entity', imageEntity, '--id', failedId, '--prompt', failedPrompt, '--wait', '--wait-timeout', '120000', '--poll-interval', '100'], { token: writeToken.token });
    assert.equal(failed.exit, 1, 'A completed failed run must not report CLI success');
    assert.equal(failed.json.ok, false);
    assert.equal(failed.json.error.code, 'RUN_FAILED');
    assert.equal(failed.json.error.details.runId, failedId);
    assert.equal(failed.json.error.details.run.id, failedId);
    assert.equal(failed.json.error.details.run.state, 'failed');
    assert.equal(failed.json.error.details.complete, true);
    assert.ok(failed.json.error.details.resumeCommand.includes(failedId));
    const originalFailure = await cli(['runtime', 'get', failedId, ...projectFlags, '--branch', branchId]);
    assert.equal(originalFailure.state, 'failed', 'Failure recovery must inspect the original run');
    const afterFailure = await cli(['projects', 'get', projectId]);
    assert.equal(afterFailure.takes.find(item => item.id === candidate.id).selected, true);

    const output = join(directory, 'generated-image.png');
    const download = await cli(['api', 'request', 'GET', `/assets/${candidate.assetId}/file`, '--output', output], { token: readToken.token });
    assert.equal(download.file, output);
    assert.ok(download.bytes > 24);
    assert.match(download.contentType, /^image\/png/);
    const png = await readFile(output);
    assert.deepEqual([...png.subarray(0, 8)], [137, 80, 78, 71, 13, 10, 26, 10]);
    assert.equal(png.toString('ascii', 12, 16), 'IHDR');
    assert.equal(png.readUInt32BE(16), 1024);
    assert.equal(png.readUInt32BE(20), 1024);
    const observed = await (await fetch(`${mock}/__mock/requests`, { signal: AbortSignal.timeout(5000) })).json();
    assert.ok(observed.text.some(item => item.prompt.includes(textPrompt)), 'The local text mock must receive this unique request');
    assert.ok(observed.minimax.some(item => item.prompt.includes(imagePrompt)), 'The local image mock must receive this unique request');
    assert.ok(observed.minimax.some(item => item.prompt.includes(failedPrompt)), 'Failure validation must reach the local image mock');
    assert.equal(observed.text.some(item => item.prompt.includes(`${marker} forbidden raw override`)), false, 'Rejected raw writes must never reach a provider');
    assert.equal(observed.minimax.some(item => item.prompt.includes(`${marker} invalid wait`) || item.prompt.includes(`${marker} dry run`)), false, 'Invalid wait settings and dry runs must never reach a provider');
  } finally {
    try {
      if (loggedIn) {
        // Find by this suite's random name even if a token response was lost.
        // Do not revoke credentials or change projects created by other tests.
        const tokens = await cli(['api', 'request', 'GET', '/auth/tokens']);
        for (const token of tokens.items ?? []) if (token.name === `${marker} read` || token.name === `${marker} write`) {
          const revoked = await cli(['api', 'request', 'DELETE', `/auth/tokens/${token.id}`]);
          assert.equal(revoked.revoked, true);
        }
        const logout = await cli(['auth', 'logout']);
        assert.equal(logout.serverSessionRevoked, true);
      }
    } finally {
      assert.equal(dirname(resolve(directory)), resolve(temporaryRoot), 'Cleanup must stay in the explicit temporary root');
      await rm(directory, { recursive: true, force: true });
    }
  }
});
