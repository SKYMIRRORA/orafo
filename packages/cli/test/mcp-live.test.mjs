import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { mkdtemp, readFile, realpath, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const enabled = process.env.ORAFO_CLI_LIVE === '1';
const base = 'http://127.0.0.1:8791';
const mock = 'http://127.0.0.1:8799';
const bin = fileURLToPath(new URL('../bin/orafo.mjs', import.meta.url));

test('live test-profile MCP stdio: validated discovery, new project, text/image runs, adoption, binary output and multipart import', { skip: !enabled, timeout: 300000 }, async () => {
  const temporaryRoot = await realpath(tmpdir());
  const directory = await mkdtemp(join(temporaryRoot, 'orafo-mcp-live-'));
  const sessionFile = join(directory, 'private-session.json');
  const marker = `[MCP验收] ${randomUUID()}`;
  const env = { ...process.env, ORAFO_BASE_URL: base, ORAFO_SESSION_FILE: sessionFile };
  for (const name of ['ORAFO_API_TOKEN', 'ORAFO_LOGIN_NAME', 'ORAFO_LOGIN_PASSWORD']) delete env[name];
  let authenticated = false;
  let mcp;
  let transcript = '';
  let stderr = '';
  let secretValues = ['orafo-test-pass'];
  const waiting = new Map();
  let sequence = 0;

  async function cli(args, input) {
    const child = spawn(process.execPath, [bin, ...args, '--base-url', base, '--session-file', sessionFile], { env, stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true });
    let stdout = '', errors = '';
    child.stdout.setEncoding('utf8').on('data', value => { stdout += value; });
    child.stderr.setEncoding('utf8').on('data', value => { errors += value; });
    const timer = setTimeout(() => child.kill(), 120000);
    const closed = new Promise((fulfill, reject) => {
      child.once('error', reject);
      child.once('close', (code, signal) => fulfill({ code, signal }));
    });
    child.stdin.on('error', () => {});
    child.stdin.end(input === undefined ? undefined : JSON.stringify(input));
    let status;
    try { status = await closed; } finally { clearTimeout(timer); }
    assert.equal(status.signal, null, 'Fixture CLI must complete before its deadline');
    assert.equal(errors, '', 'Fixture CLI stderr must stay free of secrets and noise');
    let parsed;
    try { parsed = JSON.parse(stdout); } catch { throw new Error('Fixture CLI did not return a JSON envelope'); }
    if (status.code !== 0 || !parsed.ok) throw new Error(`Fixture CLI ${args.slice(0, 2).join(' ')} failed: ${parsed.error?.code ?? status.code}`);
    for (const value of secretValues) assert.equal(stdout.includes(value), false, 'Fixture CLI must redact authentication values');
    return parsed.data;
  }

  async function startMcp() {
    const child = spawn(process.execPath, [bin, 'mcp', '--base-url', base, '--session-file', sessionFile], { env, stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true });
    let buffered = '';
    let protocolError;
    const rejectAll = error => {
      protocolError = error;
      for (const task of waiting.values()) { clearTimeout(task.timer); task.reject(error); }
      waiting.clear();
    };
    child.stdout.setEncoding('utf8').on('data', chunk => {
      transcript += chunk;
      buffered += chunk;
      if (Buffer.byteLength(buffered) > 8 * 1024 * 1024) { rejectAll(new Error('MCP response exceeded bounded live-test buffer')); child.kill(); return; }
      while (buffered.includes('\n')) {
        const index = buffered.indexOf('\n');
        const line = buffered.slice(0, index); buffered = buffered.slice(index + 1);
        if (!line.trim()) continue;
        let reply;
        try { reply = JSON.parse(line); } catch { rejectAll(new Error('MCP stdout contained non-JSON protocol data')); child.kill(); return; }
        if (reply.jsonrpc !== '2.0') { rejectAll(new Error('MCP stdout contained an invalid protocol envelope')); child.kill(); return; }
        const task = waiting.get(reply.id);
        if (!task) { rejectAll(new Error('MCP emitted an unsolicited or duplicate response')); child.kill(); return; }
        waiting.delete(reply.id); clearTimeout(task.timer); task.resolve(reply);
      }
    });
    child.stderr.setEncoding('utf8').on('data', chunk => { stderr += chunk; });
    child.stdin.on('error', error => rejectAll(new Error(`MCP stdin failed: ${error.code}`)));
    const closed = new Promise((fulfill, reject) => {
      child.once('error', error => { rejectAll(new Error(`MCP process failed: ${error.code}`)); reject(error); });
      child.once('close', (code, signal) => { if (waiting.size) rejectAll(new Error('MCP exited with pending requests')); fulfill({ code, signal }); });
    });
    const request = (method, params) => new Promise((resolve, reject) => {
      if (protocolError) { reject(protocolError); return; }
      const id = ++sequence;
      const timer = setTimeout(() => { waiting.delete(id); reject(new Error(`MCP ${method} timed out`)); }, 30000);
      waiting.set(id, { resolve, reject, timer });
      child.stdin.write(`${JSON.stringify({ jsonrpc: '2.0', id, method, params })}\n`);
    });
    const connection = {
      request,
      async close() {
        child.stdin.end();
        const timer = setTimeout(() => child.kill(), 10000);
        let status;
        try { status = await closed; } finally { clearTimeout(timer); }
        assert.equal(status.signal, null, 'MCP must exit cleanly after EOF');
        assert.equal(status.code, 0, 'MCP must exit successfully after EOF');
        assert.equal(buffered.trim(), '', 'MCP must not leave a partial protocol frame');
        assert.equal(stderr, '', 'MCP stderr must contain no credentials or diagnostic noise');
        for (const value of secretValues) assert.equal(transcript.includes(value), false, 'MCP stdout must redact configured authentication values');
      },
    };
    try {
      const initialize = await request('initialize', { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'orafo-live-contract-test', version: '1' } });
      assert.equal(initialize.result?.serverInfo?.name, 'orafo-cli');
      child.stdin.write(`${JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' })}\n`);
      return connection;
    } catch (error) {
      // Even failed startup must close stdin and reap the actual subprocess.
      await connection.close().catch(() => {});
      throw error;
    }
  }

  async function rawCall(operationId, args = {}) {
    const reply = await mcp.request('tools/call', { name: 'orafo_call', arguments: { operationId, ...args } });
    assert.equal(reply.error, undefined, 'MCP tools/call must use a valid protocol request');
    assert.ok(reply.result && Object.hasOwn(reply.result, 'structuredContent'), 'MCP tools must return structured content');
    return reply.result;
  }
  async function call(operationId, args) {
    const result = await rawCall(operationId, args);
    if (result.isError) throw new Error(`MCP ${operationId} failed: ${result.structuredContent.code ?? 'unknown'}`);
    return result.structuredContent;
  }
  async function waitRun(runId, projectId, branchId) {
    const deadline = Date.now() + 120000;
    while (Date.now() < deadline) {
      const value = await call('get.runtime.runs.by-runID', { pathParameters: { runID: runId } });
      const run = value.run ?? value;
      assert.equal(run.id, runId);
      assert.equal(run.scope.projectId, projectId);
      assert.equal(run.scope.branchId, branchId);
      if (['succeeded', 'failed', 'cancelled', 'interrupted'].includes(run.state)) { assert.equal(run.state, 'succeeded', `Original MCP run ${runId} must succeed through the mock`); return run; }
      await delay(200);
    }
    throw new Error(`Original MCP run ${runId} remains pending; no replacement request was submitted`);
  }

  try {
    const mockBefore = await fetch(`${mock}/__mock/requests`, { signal: AbortSignal.timeout(5000) });
    assert.equal(mockBefore.status, 200, 'Only the running isolated mock provider may be used');
    const baseline = await mockBefore.json();
    assert.ok(Array.isArray(baseline.text) && Array.isArray(baseline.minimax));
    const login = await cli(['auth', 'login', '--data', '-'], { name: '测试工作室', password: 'orafo-test-pass' });
    assert.equal(login.authenticated, true);
    authenticated = true;
    const savedSession = JSON.parse(await readFile(sessionFile, 'utf8'));
    secretValues = ['orafo-test-pass', savedSession.cookie, savedSession.csrfToken, ...String(savedSession.cookie ?? '').split(';').map(item => item.trim().split('=').slice(1).join('='))].filter(value => value?.length > 8);
    mcp = await startMcp();
    const tools = await mcp.request('tools/list', {});
    assert.deepEqual(tools.result.tools.map(item => item.name).sort(), ['orafo_call', 'orafo_operation_schema', 'orafo_operations', 'orafo_read', 'orafo_request', 'orafo_schema', 'orafo_workflow_read', 'orafo_workflow_write', 'orafo_workflows']);
    const capabilities = await call('get.runtime.capabilities');
    assert.equal(capabilities.capabilities.find(item => item.id === 'text.generate')?.model, 'MiniMax-M3', 'Generation must use the priced synthetic model in the isolated test profile');
    assert.equal(capabilities.capabilities.find(item => item.id === 'image.generate')?.available, true);
    const identity = await call('get.auth.session');
    const created = await call('post.projects', { headers: { 'Idempotency-Key': randomUUID() }, body: { name: marker, kind: 'blank', actorId: identity.user.id, workspaceId: identity.workspace.id } });
    const projectId = created.id;
    assert.match(projectId, /^[a-f0-9-]{36}$/);
    assert.equal(created.name, marker);
    const snapshotArgs = { pathParameters: { projectID: projectId } };
    const initial = await call('get.projects.by-projectID', snapshotArgs);
    const branchId = initial.project.branchId;
    const imageEntity = randomUUID();
    await cli(['entities', 'create', '--project', projectId, '--branch', branchId, '--entity', imageEntity, '--type', 'shot', '--title', `${marker} image target`]);

    // Newly completed contracts are exercised through the validated MCP tool,
    // scoped only to this suite's fresh blank project where applicable.
    for (const [operationId, args, property] of [
      ['get.runtime.skills', { query: { projectId } }, 'skills'],
      ['get.runtime.tools', {}, 'tools'],
      ['get.runtime.memories', { query: { projectId } }, 'memories'],
      ['get.runtime.prompts', { query: { projectId } }, 'prompts'],
      ['get.runtime.prompt-authoring', { query: { projectId } }, 'definitions'],
    ]) assert.ok(Array.isArray((await call(operationId, args))[property]), `${operationId} must return its typed collection`);

    const invalidId = randomUUID();
    const invalidPrompt = `${marker} rejected before dispatch`;
    const invalid = await rawCall('post.runtime.runs', { body: { id: invalidId, projectId, goal: invalidPrompt, unexpected: true } });
    assert.equal(invalid.isError, true);
    assert.equal(invalid.structuredContent.code, 'contract_violation');
    const absent = await rawCall('get.runtime.runs.by-runID', { pathParameters: { runID: invalidId } });
    assert.equal(absent.isError, true);
    assert.equal(absent.structuredContent.status, 404, 'Invalid arguments must not create a durable Run');
    const dryId = randomUUID();
    const dry = await call('post.runtime.runs', { body: { id: dryId, projectId, branchId, goal: `${marker} dry run`, modality: 'image', mode: 'delegate', size: '1024x1024', budget: { maxSteps: 1, maxImages: 1 } }, dryRun: true });
    assert.equal(dry.dryRun, true);
    const dryAbsent = await rawCall('get.runtime.runs.by-runID', { pathParameters: { runID: dryId } });
    assert.equal(dryAbsent.structuredContent.status, 404);

    const textPrompt = `${marker} text. Reply briefly about a quiet studio.`;
    const textId = randomUUID();
    await call('post.runtime.runs', { body: { id: textId, projectId, branchId, goal: textPrompt, modality: 'text', mode: 'delegate', budget: { maxSteps: 1, maxOutputTokens: 512, maxDurationSeconds: 120 } } });
    const textRun = await waitRun(textId, projectId, branchId);
    assert.equal(textRun.result.text, 'ok');
    const imagePrompt = `${marker} image. A blue ceramic cup in soft studio light.`;
    const imageId = randomUUID();
    await call('post.runtime.runs', { body: { id: imageId, projectId, branchId, targetObjectId: imageEntity, goal: imagePrompt, modality: 'image', mode: 'delegate', size: '1024x1024', budget: { maxSteps: 1, maxImages: 1, maxOutputTokens: 512, maxDurationSeconds: 120 } } });
    const imageRun = await waitRun(imageId, projectId, branchId);
    assert.deepEqual(imageRun.scope.objectIds, [imageEntity]);
    const attempts = await call('get.runtime.runs.by-runID.attempts', { pathParameters: { runID: imageId } });
    assert.ok(Array.isArray(attempts.attempts) && attempts.attempts.length > 0, 'New attempts contract must return the original persisted attempt');

    const beforeAdoption = await call('get.projects.by-projectID', snapshotArgs);
    const candidate = beforeAdoption.takes.find(item => item.entityId === imageEntity);
    assert.ok(candidate, 'MCP image generation must create an actual candidate');
    assert.equal(candidate.selected, false, 'Generation must not automatically adopt its candidate');
    const asset = beforeAdoption.assets.find(item => item.id === candidate.assetId);
    assert.equal(asset.mimeType, 'image/png');
    await cli(['candidates', 'select', candidate.id, '--project', projectId, '--branch', branchId]);
    const adopted = await call('get.projects.by-projectID', snapshotArgs);
    assert.equal(adopted.takes.find(item => item.id === candidate.id).selected, true);
    const output = join(directory, 'mcp-generated.png');
    const downloaded = await call('get.assets.by-assetID.file', { pathParameters: { assetID: candidate.assetId }, output });
    assert.equal(downloaded.file, output);
    assert.match(downloaded.contentType, /^image\/png/);
    const png = await readFile(output);
    assert.deepEqual([...png.subarray(0, 8)], [137, 80, 78, 71, 13, 10, 26, 10]);
    assert.equal(png.toString('ascii', 12, 16), 'IHDR');
    assert.equal(png.readUInt32BE(16), 1024);
    assert.equal(png.readUInt32BE(20), 1024);
    const existingOutput = await rawCall('get.assets.by-assetID.file', { pathParameters: { assetID: candidate.assetId }, output });
    assert.equal(existingOutput.isError, true);
    assert.equal(existingOutput.structuredContent.code, 'EEXIST');
    assert.deepEqual(await readFile(output), png);

    // Import only the project this suite just created. This checks real local
    // multipart file handling without touching any user's existing project.
    const archive = join(directory, 'own-project.zip');
    const exported = await call('get.projects.by-projectID.export', { pathParameters: { projectID: projectId }, query: { format: 'zip', branchId }, output: archive });
    assert.equal(exported.file, archive);
    assert.equal((await readFile(archive)).readUInt32LE(0), 0x04034b50);
    const imported = await call('post.projects.import', { headers: { 'Idempotency-Key': randomUUID() }, form: [`name=${marker} imported`], files: [`file=@${archive}`] });
    const importedId = imported.id ?? imported.project?.id;
    assert.match(importedId, /^[a-f0-9-]{36}$/);
    assert.notEqual(importedId, projectId);
    const copy = await call('get.projects.by-projectID', { pathParameters: { projectID: importedId } });
    assert.equal(copy.project.name, `${marker} imported`);
    assert.ok(copy.assets.some(item => item.mimeType === 'image/png'), 'Multipart import must preserve actual PNG assets');

    const observed = await (await fetch(`${mock}/__mock/requests`, { signal: AbortSignal.timeout(5000) })).json();
    assert.ok(observed.text.some(item => item.prompt.includes(textPrompt)));
    assert.ok(observed.minimax.some(item => item.prompt.includes(imagePrompt)));
    assert.equal(observed.text.some(item => item.prompt.includes(invalidPrompt)), false);
    assert.equal(observed.minimax.some(item => item.prompt.includes(`${marker} dry run`)), false);
  } finally {
    try { if (mcp) await mcp.close(); }
    finally {
      try {
        if (authenticated) assert.equal((await cli(['auth', 'logout'])).serverSessionRevoked, true);
      } finally {
        assert.equal(dirname(resolve(directory)), resolve(temporaryRoot), 'Cleanup must stay inside this explicit temporary directory');
        await rm(directory, { recursive: true, force: true });
      }
    }
  }
});
