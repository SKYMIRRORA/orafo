import assert from 'node:assert/strict';
import test from 'node:test';
import { createServer } from 'node:http';
import { once } from 'node:events';
import { PassThrough, Writable } from 'node:stream';
import { spawn } from 'node:child_process';
import { mkdtemp, rm, lstat, readdir, readFile } from 'node:fs/promises';
import { join, resolve, basename } from 'node:path';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { runCli } from '../src/main.mjs';
import { serveMcp } from '../src/mcp.mjs';
import { createClient } from '../src/client.mjs';

const ids = { intent: '90000000-0000-4000-8000-000000000001', run: '90000000-0000-4000-8000-000000000002', project: '90000000-0000-4000-8000-000000000003', branch: '90000000-0000-4000-8000-000000000004', target: '90000000-0000-4000-8000-000000000005', workspace: '90000000-0000-4000-8000-000000000006', user: '90000000-0000-4000-8000-000000000007' };
const token = 'LOCAL_INTENT_HTTP_FIXTURE_KEY_NOT_REAL';
const request = { id: ids.run, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.target, goal: '  完整原文🙂\n第二行  ', budget: { maxSteps: 1 } };
const bin = fileURLToPath(new URL('../bin/orafo.mjs', import.meta.url));

async function environment(t) {
  const root = await mkdtemp(join(tmpdir(), 'orafo-intent-entry-'));
  assert.ok(resolve(root).startsWith(resolve(tmpdir()) + '\\') || resolve(root).startsWith(resolve(tmpdir()) + '/'));
  assert.ok(basename(root).startsWith('orafo-intent-entry-'));
  const state = { posts: 0, unknown: false, runs: new Map(), requests: [] };
  const server = createServer(async (incoming, response) => {
    try {
      assert.equal(incoming.headers.authorization, `Bearer ${token}`);
      const url = new URL(incoming.url, 'http://127.0.0.1');
      const chunks = []; for await (const chunk of incoming) chunks.push(chunk);
      const body = chunks.length ? JSON.parse(Buffer.concat(chunks).toString('utf8')) : undefined;
      state.requests.push({ method: incoming.method, path: url.pathname, body });
      const send = (value, status = 200) => { response.writeHead(status, { 'content-type': 'application/json' }); response.end(JSON.stringify(value)); };
      if (url.pathname === '/api/v1/auth/session') return send({ user: { id: ids.user }, workspace: { id: ids.workspace }, csrfToken: 'HTTP_SESSION_MUST_NOT_BE_SAVED' });
      if (url.pathname === `/api/v1/projects/${ids.project}`) {
        assert.equal(url.searchParams.get('branchId'), ids.branch);
        return send({ project: { id: ids.project, branchId: ids.branch, workspaceId: ids.workspace }, entities: [{ id: ids.target, revision: 4 }] });
      }
      if (url.pathname === '/api/v1/runtime/runs' && incoming.method === 'POST') {
        state.posts++;
        // Real Go createRunRequest defaults: http.go leaves Goal untouched,
        // defaults an empty modality to text and an empty mode to discuss.
        const run = { id: body.id, state: 'queued', planRevision: 1, goal: body.goal, modality: body.modality || 'text', mode: body.mode || 'discuss', scope: { workspaceId: ids.workspace, projectId: body.projectId, branchId: body.branchId, objectIds: body.targetObjectId ? [body.targetObjectId] : [] } };
        state.runs.set(run.id, run);
        if (state.unknown) { response.destroy(); return; }
        return send(run, 202);
      }
      const match = url.pathname.match(/^\/api\/v1\/runtime\/runs\/([^/]+)$/);
      if (match && incoming.method === 'GET') return state.runs.has(match[1]) ? send(state.runs.get(match[1])) : send({ error: { code: 'not_found', message: 'The original is not visible.' } }, 404);
      send({ error: { code: 'unexpected_fixture_request', message: 'This test has no such operation.' } }, 404);
    } catch { response.writeHead(500, { 'content-type': 'application/json' }); response.end('{"error":{"code":"fixture_assertion"}}'); }
  });
  server.listen(0, '127.0.0.1'); await once(server, 'listening');
  t.after(async () => { server.closeAllConnections(); await new Promise(resolve => server.close(resolve)); await rm(root, { recursive: true, force: true }); });
  const baseUrl = `http://127.0.0.1:${server.address().port}`, directory = join(root, 'journal');
  const env = { ...Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('ORAFO_'))), ORAFO_BASE_URL: baseUrl, ORAFO_API_TOKEN: token, ORAFO_INTENT_DIR: directory };
  const client = createClient({ baseUrl, token });
  const cli = async args => {
    let output = '', stderr = '';
    const exitCode = await runCli(args, { env, stdout: { write: value => { output += value; } }, stderr: { write: value => { stderr += value; } } });
    assert.equal(stderr, ''); return { exitCode, body: JSON.parse(output), output };
  };
  const childCli = async args => {
    const child = spawn(process.execPath, [bin, ...args], { windowsHide: true, env, stdio: ['ignore', 'pipe', 'pipe'] });
    let output = '', stderr = ''; child.stdout.on('data', bytes => { output += bytes; }); child.stderr.on('data', bytes => { stderr += bytes; });
    const [exitCode, signal] = await once(child, 'close'); assert.equal(signal, null); assert.equal(stderr, '');
    return { exitCode, body: JSON.parse(output), pid: child.pid };
  };
  const journalBytes = async () => {
    const account = (await readdir(directory))[0], folder = join(directory, account);
    return Promise.all((await readdir(folder)).sort().map(async file => [file, (await readFile(join(folder, file))).toString('utf8')]));
  };
  return { root, directory, env, state, client, cli, childCli, journalBytes };
}

async function mcpSession(client, directory, action) {
  const input = new PassThrough(), waiting = new Map();
  const output = new Writable({ write(chunk, encoding, done) { const message = JSON.parse(chunk.toString()); const pending = waiting.get(message.id); waiting.delete(message.id); pending?.(message); done(); } });
  const serving = serveMcp({ client, input, output, intentDirectory: directory });
  const send = request => new Promise(resolve => { waiting.set(request.id, resolve); input.write(JSON.stringify(request) + '\n'); });
  const call = (id, tool, command, options = {}, args = []) => send({ jsonrpc: '2.0', id, method: 'tools/call', params: { name: tool, arguments: { command, options, arguments: args } } });
  try {
    await send({ jsonrpc: '2.0', id: 0, method: 'initialize', params: { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'real-http-intent-entry-test', version: '1' } } });
    input.write(JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' }) + '\n');
    return await action(call);
  } finally { input.end(); await serving; }
}

test('public CLI and fresh bin processes persist, submit and recover one original Run across process restarts', { timeout: 90000 }, async t => {
  const f = await environment(t);
  const prepared = await f.cli(['tasks', 'prepare', '--intent-id', ids.intent, '--data', JSON.stringify(request)]);
  assert.equal(prepared.exitCode, 0); const digest = prepared.body.data.record.requestDigest;
  assert.equal(prepared.body.data.record.request.modality, undefined); assert.equal(prepared.body.data.record.request.mode, undefined);
  assert.equal(prepared.body.data.record.request.goal, request.goal); assert.equal(f.state.posts, 0);
  const inspected = await f.childCli(['tasks', 'inspect', ids.intent]); assert.equal(inspected.exitCode, 0); assert.notEqual(inspected.pid, process.pid);
  assert.equal(inspected.body.data.record.requestDigest, digest); assert.equal(inspected.body.data.approvalRestored, false);
  const accepted = await f.childCli(['tasks', 'submit', ids.intent, '--expected-request-digest', digest]);
  assert.equal(accepted.exitCode, 0); assert.equal(accepted.body.data.run.id, ids.run);
  assert.equal(accepted.body.data.run.modality, 'text'); assert.equal(accepted.body.data.run.mode, 'discuss'); assert.equal(accepted.body.data.run.goal, request.goal);
  assert.notEqual(accepted.pid, inspected.pid); assert.equal(f.state.posts, 1);
  f.state.runs.get(ids.run).state = 'succeeded'; const bytes = await f.journalBytes(), before = f.state.requests.length;
  const recovered = await f.childCli(['tasks', 'recover', ids.intent, '--wait', '--wait-timeout', '0']);
  assert.equal(recovered.exitCode, 0); assert.equal(recovered.body.data.runId, ids.run); assert.equal(recovered.body.data.complete, true);
  assert.equal(recovered.body.data.journalUpdated, false); assert.ok(f.state.requests.slice(before).every(row => row.method === 'GET'));
  assert.deepEqual(await f.journalBytes(), bytes); assert.ok(!JSON.stringify(bytes).includes(token));
  const repeated = await f.cli(['tasks', 'submit', ids.intent, '--expected-request-digest', digest]);
  assert.equal(repeated.body.error.code, 'intent_read_only_recovery'); assert.equal(f.state.posts, 1);
});

test('public MCP uses its fixed directory and preserves unknown intent and Run identities over a real lost HTTP acknowledgement', { timeout: 90000 }, async t => {
  const f = await environment(t); f.state.unknown = true;
  await mcpSession(f.client, f.directory, async call => {
    const before = f.state.requests.length;
    const override = await call(1, 'orafo_workflow_write', 'tasks prepare', { 'intent-id': ids.intent, data: request, 'intent-dir': join(f.root, 'forbidden-override') });
    assert.equal(override.result.isError, true); assert.equal(f.state.requests.length, before);
    await assert.rejects(lstat(join(f.root, 'forbidden-override')), { code: 'ENOENT' });
    const wrongMode = await call(2, 'orafo_workflow_read', 'tasks prepare', { 'intent-id': ids.intent, data: request });
    assert.equal(wrongMode.result.isError, true); assert.equal(f.state.requests.length, before);
    const prepared = await call(3, 'orafo_workflow_write', 'tasks prepare', { 'intent-id': ids.intent, data: request });
    assert.ok(!prepared.result.isError); const digest = prepared.result.structuredContent.record.requestDigest;
    const submitted = await call(4, 'orafo_workflow_write', 'tasks submit', { 'expected-request-digest': digest }, [ids.intent]);
    assert.equal(submitted.result.isError, true); const error = submitted.result.structuredContent;
    assert.equal(error.code, 'unknown_outcome'); assert.equal(error.exitCode, 3); assert.equal(error.outcome, 'unknown');
    assert.equal(error.details.intentId, ids.intent); assert.equal(error.details.runId, ids.run); assert.equal(f.state.posts, 1);
    assert.ok(!JSON.stringify(submitted).includes(token));
    const bytes = await f.journalBytes(); f.state.unknown = false; f.state.runs.get(ids.run).state = 'succeeded';
    const recovered = await call(5, 'orafo_workflow_read', 'tasks recover', {}, [ids.intent]);
    assert.ok(!recovered.result.isError); assert.equal(recovered.result.structuredContent.complete, true);
    assert.equal(recovered.result.structuredContent.localState, 'unknown'); assert.equal(recovered.result.structuredContent.journalUpdated, false);
    const rejectedReplay = await call(6, 'orafo_workflow_write', 'tasks submit', { 'expected-request-digest': digest }, [ids.intent]);
    assert.equal(rejectedReplay.result.structuredContent.code, 'intent_read_only_recovery'); assert.equal(f.state.posts, 1);
    assert.deepEqual(await f.journalBytes(), bytes);
  });
});

test('a fresh public CLI process reports the original intent and Run after a lost HTTP acknowledgement and cannot replay it', { timeout: 90000 }, async t => {
  const f = await environment(t);
  const prepared = await f.cli(['tasks', 'prepare', '--intent-id', ids.intent, '--data', JSON.stringify(request)]);
  assert.equal(prepared.exitCode, 0); const digest = prepared.body.data.record.requestDigest;
  f.state.unknown = true;
  const submitted = await f.childCli(['tasks', 'submit', ids.intent, '--expected-request-digest', digest]);
  assert.equal(submitted.exitCode, 3); assert.equal(submitted.body.error.code, 'unknown_outcome');
  assert.equal(submitted.body.error.outcome, 'unknown'); assert.equal(submitted.body.error.details.intentId, ids.intent);
  assert.equal(submitted.body.error.details.runId, ids.run); assert.ok(!JSON.stringify(submitted.body).includes(token));
  const bytes = await f.journalBytes(); f.state.unknown = false; f.state.runs.get(ids.run).state = 'succeeded';
  const recovered = await f.childCli(['tasks', 'recover', ids.intent]);
  assert.equal(recovered.exitCode, 0); assert.equal(recovered.body.data.complete, true);
  assert.equal(recovered.body.data.localState, 'unknown'); assert.equal(recovered.body.data.journalUpdated, false);
  const refused = await f.cli(['tasks', 'submit', ids.intent, '--expected-request-digest', digest]);
  assert.equal(refused.body.error.code, 'intent_read_only_recovery'); assert.equal(f.state.posts, 1);
  assert.deepEqual(await f.journalBytes(), bytes);
});

test('CLI and MCP prepare dry-run leave the configured journal absent and make no Run POST', { timeout: 60000 }, async t => {
  const f = await environment(t);
  const preview = await f.cli(['tasks', 'prepare', '--intent-id', ids.intent, '--data', JSON.stringify(request), '--dry-run']);
  assert.equal(preview.exitCode, 0); assert.equal(preview.body.data.dryRun, true);
  await assert.rejects(lstat(f.directory), { code: 'ENOENT' });
  await mcpSession(f.client, f.directory, async call => {
    const result = await call(1, 'orafo_workflow_write', 'tasks prepare', { 'intent-id': ids.intent, data: request, 'dry-run': true });
    assert.ok(!result.result.isError); assert.equal(result.result.structuredContent.dryRun, true);
  });
  await assert.rejects(lstat(f.directory), { code: 'ENOENT' }); assert.equal(f.state.posts, 0);
  assert.ok(f.state.requests.every(row => row.method === 'GET'));
});
