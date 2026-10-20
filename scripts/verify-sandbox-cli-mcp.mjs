import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import path from 'node:path';
import { sandboxTestConfig as config } from './sandbox-test-env.mjs';

// This verifier never starts media work or changes a project. Authentication
// uses one disposable read-only key in child process memory, revoked in finally.
const base = 'http://127.0.0.1:8797';
assert.equal(config.apiPort, 8797);
const root = config.root;
const bin = path.join(root, 'packages/cli/bin/orafo.mjs');
const directory = path.join(root, 'evidence/sandbox-cli-mcp-20261018', new Date().toISOString().replaceAll(':', '-'));
mkdirSync(directory, { recursive: true });
const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const ids = {
  metadata: 'get.runtime.runs.by-runID.sandbox',
  resource: 'get.runtime.runs.by-runID.sandbox.resources.by-slot',
  create: 'post.runtime.sandbox.inspections',
};
const checks = [], requests = [];
const summary = { startedAt: new Date().toISOString(), api: base, authentication: 'disposable read-only access key; memory only; revoked in finally', status: 'running', createsInspection: false, paidProviderCalls: 0, checks, requests, retainedConventionalSkips: [
  'POSIX dangling output symlink refusal (not exercised by this Windows sandbox check)',
  'POSIX public/symbolic session-file refusal (no session file is used here)',
  'full CLI live media generation/adoption/branch suite (this script covers sandbox reads only)',
  'full MCP live generation/adoption/import suite (this script covers sandbox reads only)',
] };
summary.verifierSHA256 = sha(readFileSync(new URL(import.meta.url)));
let cookie = '', csrf = '', token = '', tokenId = '', mcp, rejectMcp;
const secrets = [];
const children = new Set();
let trapCount = 0;
const trap = createServer((_request, response) => { trapCount++; response.writeHead(500, { 'content-type': 'application/json' }); response.end('{"code":"unexpected_dispatch"}'); });
await new Promise(resolve => trap.listen(0, '127.0.0.1', resolve));
const trapBase = `http://127.0.0.1:${trap.address().port}`;
const safe = text => { for (const value of secrets) assert.equal(String(text).includes(value), false, 'Authentication material must stay out of transcripts'); };
async function check(id, action) {
  try { const evidence = await action(); checks.push({ id, status: 'passed', ...evidence }); }
  catch (error) { safe(error.message); checks.push({ id, status: 'failed', error: error.message }); }
}
async function raw(route, options = {}) {
  const method = options.method ?? 'GET';
  const response = await fetch(`${base}/api/v1${route}`, { method, redirect: 'manual', signal: AbortSignal.timeout(15000), headers: { Origin: `http://localhost:${config.webPort}`, ...(cookie ? { Cookie: cookie } : {}), ...(csrf ? { 'X-CSRF-Token': csrf } : {}), ...(options.body ? { 'Content-Type': 'application/json' } : {}) }, ...(options.body ? { body: JSON.stringify(options.body) } : {}) });
  requests.push({ method, route, status: response.status });
  assert.ok((options.expected ?? [200]).includes(response.status), `Dedicated API ${method} ${route} returned HTTP ${response.status}`);
  return response;
}
const json = async (route, options) => (await raw(route, options)).json();
function childEnv(target) {
  const env = { ...process.env, ORAFO_BASE_URL: target, ORAFO_API_TOKEN: token, ORAFO_SESSION_FILE: path.join(directory, 'unused-session.json') };
  for (const key of Object.keys(env)) if (/ORAFO_LOGIN|TOKEN|API_KEY|SECRET|PASSWORD|COOKIE|CSRF/.test(key)) delete env[key];
  env.ORAFO_API_TOKEN = token;
  return env;
}
async function cli(args, { body, target = base, expectCode = 0 } = {}) {
  const child = spawn(process.execPath, [bin, ...args, '--base-url', target], { cwd: root, env: childEnv(target), windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'] });
  children.add(child);
  let stdout = '', stderr = '';
  child.stdout.setEncoding('utf8').on('data', chunk => { stdout += chunk; if (stdout.length > 2 << 20) child.kill(); });
  child.stderr.setEncoding('utf8').on('data', chunk => { stderr += chunk; });
  const timer = setTimeout(() => child.kill(), 30000);
  child.stdin.on('error', () => {}); child.stdin.end(body === undefined ? undefined : JSON.stringify(body));
  const { code, signal } = await new Promise((resolve, reject) => { child.once('error', reject); child.once('close', (code, signal) => resolve({ code, signal })); }).finally(() => { clearTimeout(timer); children.delete(child); });
  safe(stdout); safe(stderr);
  assert.equal(signal, null, 'CLI must finish within the verification deadline');
  assert.equal(stderr, '', 'CLI stderr must remain quiet');
  const envelope = JSON.parse(stdout);
  assert.equal(code, expectCode, `CLI ${args.slice(0, 3).join(' ')} exit code`);
  assert.equal(envelope.ok, expectCode === 0, 'CLI envelope must match its exit code');
  return envelope;
}
async function startMcp(target = base) {
  const child = spawn(process.execPath, [bin, 'mcp', '--base-url', target], { cwd: root, env: childEnv(target), windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'] });
  children.add(child);
  let sequence = 0, buffer = '', transcript = '', errors = '';
  const pending = new Map();
  const rejectAll = error => { for (const entry of pending.values()) { clearTimeout(entry.timer); entry.reject(error); } pending.clear(); };
  rejectMcp = rejectAll;
  child.stdout.setEncoding('utf8').on('data', chunk => {
    transcript += chunk; buffer += chunk;
    if (buffer.length > 2 << 20) { rejectAll(new Error('MCP frame exceeds verification limit')); child.kill(); return; }
    while (buffer.includes('\n')) {
      const index = buffer.indexOf('\n'), line = buffer.slice(0, index); buffer = buffer.slice(index + 1);
      if (!line.trim()) continue;
      let reply; try { reply = JSON.parse(line); } catch { rejectAll(new Error('MCP emitted an invalid JSON-RPC frame')); return; }
      const entry = pending.get(reply.id);
      if (!entry || reply.jsonrpc !== '2.0') { rejectAll(new Error('MCP emitted an unsolicited response')); return; }
      pending.delete(reply.id); clearTimeout(entry.timer); entry.resolve(reply);
    }
  });
  child.stderr.setEncoding('utf8').on('data', chunk => { errors += chunk; });
  child.stdin.on('error', () => rejectAll(new Error('MCP input closed unexpectedly')));
  const closed = new Promise((resolve, reject) => { child.once('error', reject); child.once('close', (code, signal) => { rejectAll(new Error('MCP closed with pending requests')); resolve({ code, signal }); }); });
  const request = (method, params) => new Promise((resolve, reject) => {
    const id = ++sequence, timer = setTimeout(() => { pending.delete(id); reject(new Error(`MCP ${method} timed out`)); }, 30000);
    pending.set(id, { resolve, reject, timer }); child.stdin.write(`${JSON.stringify({ jsonrpc: '2.0', id, method, params })}\n`);
  });
  const initialized = await request('initialize', { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'sandbox-cli-mcp-verifier', version: '1' } });
  assert.equal(initialized.result?.serverInfo?.name, 'orafo-cli');
  child.stdin.write(`${JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' })}\n`);
  return { request, async close() {
    child.stdin.end(); const timer = setTimeout(() => child.kill(), 10000);
    const result = await closed.finally(() => { clearTimeout(timer); children.delete(child); });
    safe(transcript); safe(errors); assert.equal(errors, ''); assert.equal(buffer.trim(), ''); assert.equal(result.signal, null); assert.equal(result.code, 0);
  } };
}
async function mcpTool(connection, name, args, expectError = false) {
  const reply = await connection.request('tools/call', { name, arguments: args });
  assert.equal(reply.error, undefined, 'MCP protocol itself must accept the request');
  assert.equal(!!reply.result?.isError, expectError);
  return reply.result.structuredContent;
}
function verifyFile(filename, resource) {
  const bytes = readFileSync(filename), actual = sha(bytes);
  const result = { slot: resource.slot, file: path.relative(root, filename).replaceAll('\\', '/'), bytes: bytes.length, sha256: actual, expectedBytes: resource.size, expectedSha256: resource.sha256 };
  if (resource.slot === 'contact-sheet') assert.equal(bytes.subarray(0, 8).toString('hex'), '89504e470d0a1a0a');
  else assert.equal(JSON.parse(bytes).profile, 'media-inspect-v1');
  assert.equal(actual, resource.sha256, `${resource.slot} must retain exact source bytes (actual ${actual}, expected ${resource.sha256}, bytes ${bytes.length}/${resource.size})`);
  assert.equal(bytes.length, resource.size);
  return result;
}

try {
  const login = await raw('/auth/login', { method: 'POST', body: { name: '沙箱完整链路验收', password: 'sandbox-test-pass-20261018' } });
  cookie = login.headers.getSetCookie().map(value => value.split(';')[0]).join('; ');
  const session = await login.json(); csrf = session.csrfToken;
  assert.ok(cookie && csrf);
  const key = await json('/auth/tokens', { method: 'POST', body: { name: `sandbox-cli-mcp-${randomUUID()}`, scope: 'read' }, expected: [201] });
  token = key.token; tokenId = key.id;
  assert.ok(typeof token === 'string' && token.length > 10 && tokenId);
  secrets.push(cookie, csrf, token, ...cookie.split(';').map(item => item.trim().split('=').slice(1).join('=')));
  const chainDirectory = path.join(root, 'evidence/sandbox-integration-20261018');
  const prior = readdirSync(chainDirectory).filter(name => /^api-chain-.*\.json$/.test(name)).sort().reverse().map(name => JSON.parse(readFileSync(path.join(chainDirectory, name)))).find(value => value.status === 'passed' && value.api === base);
  assert.ok(prior?.runId, 'An existing successful synthetic Run is required; verifier never creates one');
  const original = await json(`/runtime/runs/${prior.runId}`), metadata = await json(`/runtime/runs/${prior.runId}/sandbox`);
  assert.equal(original.state, 'succeeded'); assert.equal(metadata.inspection.runId, original.id); assert.equal(metadata.resources.length, 2);
  summary.runId = original.id; summary.projectId = original.scope.projectId;
  const snapshotBefore = await json(`/projects/${original.scope.projectId}`);
  const noProjectWrites = sha(Buffer.from(JSON.stringify(snapshotBefore)));
  await check('cli-catalog-discovers-three-registered-routes-offline', async () => {
    const found = (await cli(['operations', 'list', '--search', 'sandbox', '--all'])).data;
    assert.equal(found.total, 3); assert.deepEqual(found.items.map(item => item.operationId).sort(), Object.values(ids).sort()); assert.ok(found.items.every(item => item.registeredRoute));
    return { operations: found.items.map(({ operationId, method, path }) => ({ operationId, method, path })) };
  });
  await check('cli-reads-original-run-and-sandbox', async () => {
    assert.equal((await cli(['runtime', 'get', original.id])).data.id, original.id);
    assert.deepEqual((await cli(['api', 'call', ids.metadata, '--path', `runID=${original.id}`])).data, metadata);
    return { runId: original.id };
  });
  for (const resource of metadata.resources) await check(`cli-downloads-exact-${resource.slot}`, async () => {
    const filename = path.join(directory, `cli-${resource.slot}.${resource.slot === 'report' ? 'json' : 'png'}`);
    await cli(['api', 'call', ids.resource, '--path', `runID=${original.id}`, '--path', `slot=${resource.slot}`, '--output', filename]);
    return verifyFile(filename, resource);
  });
  mcp = await startMcp();
  await check('mcp-stdio-discovers-same-three-registered-routes', async () => {
    const found = await mcpTool(mcp, 'orafo_operations', { search: 'sandbox', limit: 20 });
    assert.equal(found.total, 3); assert.deepEqual(found.operations.map(item => item.operationId).sort(), Object.values(ids).sort()); assert.ok(found.operations.every(item => item.registeredRoute)); return { count: found.total };
  });
  await check('mcp-stdio-reads-original-run-and-sandbox', async () => {
    assert.equal((await mcpTool(mcp, 'orafo_call', { operationId: 'get.runtime.runs.by-runID', pathParameters: { runID: original.id } })).id, original.id);
    assert.deepEqual(await mcpTool(mcp, 'orafo_call', { operationId: ids.metadata, pathParameters: { runID: original.id } }), metadata); return { runId: original.id };
  });
  for (const resource of metadata.resources) await check(`mcp-stdio-downloads-exact-${resource.slot}`, async () => {
    const filename = path.join(directory, `mcp-${resource.slot}.${resource.slot === 'report' ? 'json' : 'png'}`);
    await mcpTool(mcp, 'orafo_call', { operationId: ids.resource, pathParameters: { runID: original.id, slot: resource.slot }, output: filename });
    return verifyFile(filename, resource);
  });
  await mcp.close(); mcp = null;
  const invalid = { id: randomUUID(), sessionId: randomUUID(), projectId: original.scope.projectId, branchId: original.scope.branchId, assetIds: [original.sandboxInspection.assetIds[0]], purpose: 'technical-inspect', command: 'arbitrary command must never dispatch' };
  await check('cli-unknown-command-field-rejected-with-zero-http-dispatch', async () => {
    const before = trapCount, rejected = await cli(['api', 'call', ids.create, '--data', '-'], { body: invalid, target: trapBase, expectCode: 2 });
    assert.equal(trapCount, before); assert.equal(rejected.error.code, 'contract_violation'); return { dispatched: 0, exitCode: 2, errorCode: 'contract_violation' };
  });
  mcp = await startMcp(trapBase);
  await check('mcp-unknown-command-field-rejected-with-zero-http-dispatch', async () => {
    const before = trapCount, rejected = await mcpTool(mcp, 'orafo_call', { operationId: ids.create, body: invalid }, true);
    assert.equal(trapCount, before); assert.equal(rejected.code, 'contract_violation'); return { dispatched: 0, errorCode: 'contract_violation' };
  });
  await mcp.close(); mcp = null;
  await check('synthetic-project-remains-byte-for-byte-unchanged', async () => { assert.equal(sha(Buffer.from(JSON.stringify(await json(`/projects/${original.scope.projectId}`)))), noProjectWrites); return { projectDigest: noProjectWrites, takeDelta: 0 }; });
} catch (error) { safe(error.message); summary.error = error.message; }
finally {
  if (mcp) await mcp.close().catch(() => { summary.cleanupError = 'MCP process cleanup failed'; });
  rejectMcp?.(new Error('Verification completed'));
  for (const child of children) child.kill();
  await new Promise(resolve => trap.close(resolve));
  if (tokenId) { try { const revoked = await json(`/auth/tokens/${encodeURIComponent(tokenId)}`, { method: 'DELETE' }); assert.equal(revoked.revoked, true); summary.readOnlyKeyRevoked = true; } catch { summary.cleanupError = 'Read-only test key revocation failed'; } }
  if (cookie) await raw('/auth/logout', { method: 'POST', expected: [200, 204] }).catch(() => {});
  summary.finishedAt = new Date().toISOString(); summary.status = !summary.error && !summary.cleanupError && checks.length === 11 && checks.every(item => item.status === 'passed') ? 'passed' : 'failed';
  const filename = path.join(directory, 'result.json'); const encoded = JSON.stringify(summary, null, 2); safe(encoded); writeFileSync(filename, encoded);
  console.log(JSON.stringify({ status: summary.status, passed: checks.filter(item => item.status === 'passed').length, failed: checks.filter(item => item.status === 'failed').map(item => item.id), error: summary.error, evidence: path.relative(root, filename).replaceAll('\\', '/') }));
  if (summary.status !== 'passed') process.exitCode = 1;
}
