import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { mkdtemp, readFile, rm, writeFile, readdir, symlink, chmod, mkdir, unlink } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, dirname, resolve } from 'node:path';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { setTimeout as delay } from 'node:timers/promises';
import { createClient, normalizeBase, createMultipart, readSession, saveSession, removeSession, redact } from '../src/client.mjs';

async function server(t, handler) {
  const instance = createServer(handler);
  await new Promise(resolve => instance.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise(resolve => { instance.closeAllConnections(); instance.close(resolve); }));
  return `http://127.0.0.1:${instance.address().port}`;
}

test('bearer requests preserve payload/query and do not send CSRF or cookies', async t => {
  let request;
  const url = await server(t, async (req, res) => {
    const parts = []; for await (const part of req) parts.push(part);
    request = { path: req.url, headers: req.headers, data: JSON.parse(Buffer.concat(parts)) };
    res.setHeader('Content-Type', 'application/json'); res.end('{"id":"original-run"}');
  });
  const client = createClient({ baseUrl: url, token: 'private-token', session: { base: normalizeBase(url), cookie: 'orafo_session=other', csrfToken: 'csrf' } });
  assert.deepEqual(await client.request('POST', '/runtime/runs', { body: { id: 'original-run', goal: '中文' }, query: { tag: ['a', 'b'] } }), { id: 'original-run' });
  assert.equal(request.headers.authorization, 'Bearer private-token');
  assert.equal(request.headers.cookie, undefined);
  assert.equal(request.headers['x-csrf-token'], undefined);
  assert.equal(request.path, '/api/v1/runtime/runs?tag=a&tag=b');
  assert.equal(request.data.goal, '中文');
});

test('session credentials only reach their saved origin and include CSRF on writes', async t => {
  const seen = [];
  const url = await server(t, (req, res) => { seen.push(req.headers); res.setHeader('Content-Type', 'application/json'); res.end('{}'); });
  const session = { base: normalizeBase(url), cookie: 'orafo_session=saved', csrfToken: 'csrf-value' };
  await createClient({ baseUrl: url, token: '', session }).request('POST', '/projects', { body: {} });
  assert.equal(seen[0].cookie, session.cookie);
  assert.equal(seen[0]['x-csrf-token'], session.csrfToken);
  await createClient({ baseUrl: url, token: '', session: { ...session, base: 'https://other.test/api/v1' } }).request('GET', '/projects');
  assert.equal(seen[1].cookie, undefined);
});

test('network ambiguity never retries a write', async t => {
  let calls = 0;
  const url = await server(t, req => { calls++; req.socket.destroy(); });
  await assert.rejects(createClient({ baseUrl: url, token: '' }).request('POST', '/runtime/runs', { body: { id: 'stable' } }), error => error.code === 'unknown_outcome' && error.exitCode === 3);
  assert.equal(calls, 1);
});

test('redirects are refused without forwarding a bearer to a second server', async t => {
  let leaks = 0;
  const other = await server(t, (_req, res) => { leaks++; res.end('oops'); });
  const url = await server(t, (_req, res) => { res.writeHead(307, { Location: `${other}/api/v1/projects` }); res.end(); });
  await assert.rejects(createClient({ baseUrl: url, token: 'private' }).request('GET', '/projects'), error => error.status === 307);
  assert.equal(leaks, 0);
});

test('path validation rejects credential exfiltration and URL normalization escapes', async () => {
  const client = createClient({ token: 'private', fetchImpl: () => { throw new Error('must not fetch'); } });
  for (const path of ['https://evil.test', '//evil.test', '/runtime/../other', '/runtime/%2e%2e/other', '/runtime/\\evil', '/runtime/runs?q=1']) await assert.rejects(client.request('GET', path), error => error.code === 'invalid_path');
  assert.throws(() => normalizeBase('http://user:password@localhost:8790'), error => error.code === 'invalid_url');
});

test('multipart uploads and exact binary downloads work without overwriting existing files', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-cli-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const input = join(directory, '原图.png'), output = join(directory, 'result.zip');
  const bytes = Buffer.from([0, 255, 4, 8, 128]);
  await writeFile(input, bytes);
  let upload;
  const url = await server(t, async (req, res) => {
    const parts = []; for await (const part of req) parts.push(part);
    upload = Buffer.concat(parts);
    res.setHeader('Content-Type', 'application/zip'); res.end(bytes);
  });
  const result = await createClient({ baseUrl: url, token: '' }).request('POST', '/projects/import', { form: await createMultipart(['name=中文'], [`file=@${input}`]), output });
  assert.equal(result.bytes, bytes.length);
  assert.ok(upload.includes(bytes));
  assert.ok(upload.includes(Buffer.from('中文')));
  assert.deepEqual(await readFile(output), bytes);
  await assert.rejects(createClient({ baseUrl: url, token: '' }).request('POST', '/projects/import', { output }), error => error.code === 'EEXIST');
});

test('server error secrets are redacted and stored sessions round-trip', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-session-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  await saveSession({ base: 'http://localhost:8790/api/v1', cookie: 'secret', csrfToken: 'secret-csrf' }, path);
  assert.equal((await readSession(path)).cookie, 'secret');
  assert.equal(await readSession(join(directory, 'missing')), null);
  const url = await server(t, (_req, res) => { res.writeHead(403, { 'Content-Type': 'application/json' }); res.end(JSON.stringify({ error: { code: 'AUTH_REVOKED', message: 'denied private-token', details: { token: 'private-token' } } })); });
  await assert.rejects(createClient({ baseUrl: url, token: 'private-token' }).request('POST', '/runtime/runs'), error => !JSON.stringify(error).includes('private-token') && error.code === 'AUTH_REVOKED');
  assert.deepEqual(redact({ token: 'x', user: { password: 'p' } }), { token: '[REDACTED]', user: { password: '[REDACTED]' } });
});

test('URL controls, malformed escapes, and multiply encoded traversal never reach HTTP', async () => {
  let calls = 0;
  const client = createClient({ token: '', fetchImpl: async () => { calls++; return Response.json({}); } });
  for (const path of ['/runtime/\truns', '/runtime/%00/runs', '/runtime/%ZZ', '/runtime/%252e%252e/auth/tokens', '/runtime/%252f/auth/tokens']) {
    await assert.rejects(client.request('GET', path), error => error.code === 'invalid_path', path);
  }
  assert.equal(calls, 0);
});

test('invalid local request settings are definite errors before dispatch', async () => {
  let calls = 0;
  const fetchImpl = async () => { calls++; return Response.json({}); };
  for (const timeoutMs of [-1, NaN, Infinity, 1.5, '100', 4_294_967_296]) {
    assert.throws(() => createClient({ token: '', timeoutMs, fetchImpl }), error => error.code === 'invalid_argument');
  }
  const client = createClient({ token: '', fetchImpl });
  for (const headers of [{ 'Content-Length': '100' }, { 'Transfer-Encoding': 'chunked' }, { 'Proxy-Authorization': 'private' }]) {
    await assert.rejects(client.request('POST', '/projects', { body: {}, headers }), error => error.code === 'reserved_header');
  }
  await assert.rejects(client.request('POST', '/projects', { body: {}, signal: {} }), error => error.code === 'invalid_argument');
  assert.equal(calls, 0);
});

test('all server error metadata is redacted and secrets from nested inputs stay private', async () => {
  const secret = 'nested-password-value';
  const client = createClient({ token: '', fetchImpl: async () => Response.json({ error: { code: secret, message: 'denied', requestId: secret, currentRevision: secret, details: { echoed: secret } } }, { status: 400 }) });
  await assert.rejects(client.request('POST', '/projects', { body: { config: { password: secret } } }), error => !JSON.stringify(error).includes(secret));
});

test('oversized response bodies are bounded and oversized successful writes keep original identity', async () => {
  const fetchImpl = async () => new Response(JSON.stringify({ result: 'x'.repeat(200) }), { headers: { 'Content-Type': 'application/json' } });
  const client = createClient({ token: '', fetchImpl, maxResponseBytes: 64 });
  await assert.rejects(client.request('GET', '/projects'), error => error.code === 'response_too_large');
  await assert.rejects(client.request('POST', '/runtime/runs', { body: { id: 'keep-original-id' } }), error => error.code === 'unknown_outcome' && error.exitCode === 3 && error.details.runId === 'keep-original-id');
});

test('pre-aborted calls never dispatch; in-flight cancellation keeps write ambiguity', async () => {
  let calls = 0;
  const controller = new AbortController(); controller.abort();
  const client = createClient({ token: '', fetchImpl: async () => { calls++; return Response.json({}); } });
  await assert.rejects(client.request('POST', '/projects', { body: {}, signal: controller.signal }), error => error.code === 'request_cancelled' && error.outcome !== 'unknown');
  assert.equal(calls, 0);
  const active = new AbortController();
  const waiting = createClient({ token: '', fetchImpl: (_url, { signal }) => new Promise((_resolve, reject) => signal.addEventListener('abort', () => reject(signal.reason), { once: true })) });
  const request = waiting.request('POST', '/runtime/runs', { body: { id: 'stable-abort' }, signal: active.signal });
  setTimeout(() => active.abort(), 5);
  await assert.rejects(request, error => error.code === 'unknown_outcome' && error.details.runId === 'stable-abort');
});

test('downloads stream without buffering and interrupted downloads leave no partial file', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-download-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const output = join(directory, 'stream.bin');
  const bytes = Buffer.from([0, 255, 3, 4]);
  const response = new Response(bytes, { headers: { 'Content-Type': 'application/octet-stream' } });
  response.arrayBuffer = () => { throw new Error('must stream'); };
  const client = createClient({ token: '', fetchImpl: async () => response });
  assert.equal((await client.request('GET', '/assets/file', { output })).bytes, 4);
  assert.deepEqual(await readFile(output), bytes);
  const badOutput = join(directory, 'broken.bin');
  const interrupted = new ReadableStream({ start(controller) { controller.enqueue(bytes); setTimeout(() => controller.error(new Error('connection closed')), 5); } });
  await assert.rejects(createClient({ token: '', fetchImpl: async () => new Response(interrupted) }).request('GET', '/assets/file', { output: badOutput }), error => error.code === 'bad_response');
  assert.deepEqual(await readdir(directory), ['stream.bin']);
});

test('a dangling output symlink is refused before a write is sent', { skip: process.platform === 'win32' }, async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-output-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const output = join(directory, 'dangling');
  await symlink(join(directory, 'missing'), output);
  let calls = 0;
  await assert.rejects(createClient({ token: '', fetchImpl: async () => { calls++; return Response.json({}); } }).request('POST', '/projects', { body: {}, output }), error => error.code === 'EEXIST');
  assert.equal(calls, 0);
});

test('session shape and size are checked before credentials can be reused', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-session-invalid-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  for (const content of ['null', '[]', '{}', JSON.stringify({ base: 'http://localhost:8790/api/v1', cookie: 'orafo_session=x', csrfToken: '\r\ninvalid' }), ' '.repeat(70_000)]) {
    await writeFile(path, content, { mode: 0o600 });
    await assert.rejects(readSession(path), error => error.code === 'session_invalid');
  }
});

test('logout only removes the session it authenticated with', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-session-race-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  const old = { base: 'http://localhost:8790/api/v1', cookie: 'orafo_session=old', csrfToken: 'csrf-old' };
  const current = { ...old, cookie: 'orafo_session=current' };
  await saveSession(old, path);
  await saveSession(current, path);
  await removeSession(path, old);
  assert.deepEqual(await readSession(path), current);
});

test('session files with public permissions or symbolic links are refused', { skip: process.platform === 'win32' }, async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-session-permissions-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  await saveSession({ base: 'http://localhost:8790/api/v1', cookie: 'orafo_session=x', csrfToken: 'csrf' }, path);
  await chmod(path, 0o644);
  await assert.rejects(readSession(path), error => error.code === 'session_invalid');
  await chmod(path, 0o600);
  const linked = join(directory, 'linked.json'); await symlink(path, linked);
  await assert.rejects(readSession(linked), error => error.code === 'session_invalid');
});

test('dry runs use the actual request validation and reveal no credentials or binary contents', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-preview-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const client = createClient({ token: 'private-bearer', fetchImpl: () => assert.fail('dry run dispatched HTTP') });
  const preview = await client.request('POST', '/projects', { body: { nested: { password: 'private-password' }, name: 'Review me' }, query: { api_token: 'private-query' }, headers: { 'Idempotency-Key': 'original-operation' }, output: join(directory, 'result.json'), dryRun: true });
  assert.equal(preview.request.method, 'POST');
  assert.equal(preview.request.path, '/api/v1/projects');
  assert.equal(preview.request.body.name, 'Review me');
  assert.equal(preview.authentication, 'bearer');
  assert.equal(preview.request.headers.authorization, undefined);
  assert.ok(!JSON.stringify(preview).includes('private-'));
  assert.deepEqual(await readdir(directory), []);
  const rawPreview = await client.request('POST', '/upload', { rawBody: Buffer.from('binary-private-bytes'), dryRun: true });
  assert.deepEqual(rawPreview.request.bodySummary, { type: 'raw', bytes: 20, contentType: 'application/octet-stream' });
  assert.ok(!JSON.stringify(rawPreview).includes('binary-private-bytes'));
  await assert.rejects(client.request('GET', '/projects', { body: {}, dryRun: true }), error => error.code === 'invalid_body');
  await assert.rejects(client.request('POST', '/projects', { query: { bad: {} }, dryRun: true }), error => error.code === 'invalid_argument');
});

test('a competing output writer cannot be overwritten after ORAFO has completed a write', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-output-race-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const output = join(directory, 'result.bin');
  const client = createClient({ token: '', fetchImpl: async () => { await writeFile(output, 'keep my content'); return new Response('result'); } });
  await assert.rejects(client.request('POST', '/runtime/runs', { body: { id: 'original-output-race' }, output }), error => error.code === 'output_write_failed' && error.exitCode === 3 && error.outcome === 'succeeded' && error.status === 200 && error.details.runId === 'original-output-race');
  assert.equal(await readFile(output, 'utf8'), 'keep my content');
  assert.deepEqual(await readdir(directory), ['result.bin']);
});

test('download limits apply while streaming and a rejected write leaves no file', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-output-limits-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const output = join(directory, 'result.bin');
  const body = new ReadableStream({ start(controller) { controller.enqueue(new Uint8Array(5)); controller.enqueue(new Uint8Array(5)); controller.close(); } });
  await assert.rejects(createClient({ token: '', maxDownloadBytes: 8, fetchImpl: async () => new Response(body) }).request('GET', '/assets/file', { output }), error => error.code === 'response_too_large');
  assert.deepEqual(await readdir(directory), []);
  await assert.rejects(createClient({ token: '', fetchImpl: async () => Response.json({ error: { code: 'permission_denied' } }, { status: 403 }) }).request('POST', '/exports', { output }), error => error.code === 'permission_denied' && error.status === 403 && error.outcome !== 'unknown');
  assert.deepEqual(await readdir(directory), []);
});

test('JSON control downloads redact credentials and echoed request secrets before atomically saving', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-control-output-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const output = join(directory, 'session.json');
  const secret = 'configured-account-secret';
  const password = 'submitted-password-secret';
  const client = createClient({ token: secret, fetchImpl: async () => new Response(JSON.stringify({ token: 'issued-token-secret', csrfToken: 'csrf-secret', password: 'response-password-secret', accountEcho: secret, submittedEcho: password, ok: true }), { headers: { 'Content-Type': 'Application/JSON; charset=utf-8' } }) });
  const result = await client.request('POST', '/auth/login', { body: { password }, output });
  const saved = await readFile(output, 'utf8');
  assert.deepEqual(JSON.parse(saved), { token: '[REDACTED]', csrfToken: '[REDACTED]', password: '[REDACTED]', accountEcho: '[REDACTED]', submittedEcho: '[REDACTED]', ok: true });
  assert.equal(result.bytes, Buffer.byteLength(saved));
  assert.equal(result.status, 200);
  assert.deepEqual(await readdir(directory), ['session.json']);
});

test('JSON artifact attachments preserve exact export bytes while credential routes cannot disguise control responses as attachments', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-json-artifact-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  // Exports can contain author-defined fields named token and numeric source
  // text. Redacting or reserializing these bytes would corrupt an artifact.
  const artifact = Buffer.from('{\n "token": "fictional-story-token", "revision": 9007199254740993\n}\n');
  const exportClient = createClient({ token: '', fetchImpl: async () => new Response(artifact, { headers: { 'Content-Type': 'application/json', 'Content-Disposition': 'Attachment; filename="project.json"' } }) });
  const artifactPath = join(directory, 'project.json');
  await exportClient.request('GET', '/projects/one/export', { output: artifactPath });
  assert.deepEqual(await readFile(artifactPath), artifact);
  for (const [index, [route, contentType]] of [['/auth/session', 'application/json'], ['/%61uth/tokens', 'application/json'], ['/invitations/accept', 'application/json'], ['/workspaces/original/switch', 'application/json'], ['/auth/session', 'application/octet-stream']].entries()) {
    const output = join(directory, `control-${index}.json`);
    const client = createClient({ token: '', fetchImpl: async () => new Response('{"token":"issued-secret","csrfToken":"csrf-secret","name":"creator"}', { headers: { 'Content-Type': contentType, 'Content-Disposition': 'attachment; filename="session.json"' } }) });
    await client.request('POST', route, { output });
    assert.deepEqual(JSON.parse(await readFile(output, 'utf8')), { token: '[REDACTED]', csrfToken: '[REDACTED]', name: 'creator' });
  }
});

test('JSON lease proof downloads remain usable while auth credentials with the same bytes stay hidden', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-lease-output-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = '/projects/project/edit-leases/timeline/timeline';
  for (const [index, auth] of ['', 'lease-proof-value'].entries()) {
    const output = join(directory, `${index}.json`);
    const client = createClient({ token: auth, fetchImpl: async () => Response.json({ proof: { token: 'lease-proof-value', generation: 2 }, token: 'issued-account-secret' }) });
    await client.request('POST', path, { body: { proof: { token: 'lease-proof-value', generation: 1 } }, output });
    const saved = JSON.parse(await readFile(output, 'utf8'));
    assert.equal(saved.proof.token, auth ? '[REDACTED]' : 'lease-proof-value');
    assert.equal(saved.token, '[REDACTED]');
  }
});

test('billing callback signature is a secret in previews, errors and saved successful control responses', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-billing-proof-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const signature = 'short-lived-signature-proof';
  const headers = { 'X-Billing-Signature': signature, 'X-Billing-Timestamp': '1792303200' };
  const preview = await createClient({ token: '', fetchImpl: () => assert.fail('dry run dispatched') }).request('POST', '/billing/payment-webhook', { body: {}, headers, dryRun: true });
  assert.ok(!JSON.stringify(preview).includes(signature));
  assert.equal(preview.request.headers['x-billing-signature'], '[REDACTED]');
  const success = createClient({ token: '', fetchImpl: async () => Response.json({ echo: signature, 'X-Billing-Signature': signature, signature: 'business-content-signature' }) });
  const output = join(directory, 'receipt.json');
  await success.request('POST', '/billing/payment-webhook', { body: {}, headers, output });
  assert.deepEqual(JSON.parse(await readFile(output, 'utf8')), { echo: '[REDACTED]', 'X-Billing-Signature': '[REDACTED]', signature: 'business-content-signature' });
  const rejected = createClient({ token: '', fetchImpl: async () => Response.json({ code: 'invalid_signature', message: `Rejected ${signature}`, details: { echo: signature } }, { status: 401 }) });
  await assert.rejects(rejected.request('POST', '/billing/payment-webhook', { body: {}, headers }), error => error.status === 401 && !JSON.stringify({ message: error.message, details: error.details }).includes(signature));
});

test('invalid or oversized JSON control downloads retain write identity and leave no partial destination', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-invalid-control-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const cases = [
    { bytes: Buffer.from('{') },
    { bytes: Buffer.from([123, 34, 120, 34, 58, 34, 255, 34, 125]) },
    { bytes: Buffer.from('{"n":9007199254740993}') },
    { bytes: Buffer.from('{"n":1e999}') },
    { bytes: Buffer.alloc(0) },
    { bytes: Buffer.from('{"value":"too much JSON"}'), maxResponseBytes: 8 },
  ];
  for (const [index, fixture] of cases.entries()) {
    let calls = 0;
    const client = createClient({ token: '', ...(fixture.maxResponseBytes ? { maxResponseBytes: fixture.maxResponseBytes } : {}), fetchImpl: async () => { calls++; return new Response(fixture.bytes, { headers: { 'Content-Type': 'application/json' } }); } });
    await assert.rejects(client.request('POST', '/runtime/runs', { body: { id: `original-${index}` }, output: join(directory, 'result.json') }), error => error.code === 'unknown_outcome' && error.exitCode === 3 && error.outcome === 'unknown' && error.details.runId === `original-${index}`);
    assert.equal(calls, 1);
    assert.deepEqual(await readdir(directory), []);
  }
});

test('cancelled JSON control downloads clean the original output and retain the admitted Run identity', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-cancel-control-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const controller = new AbortController();
  let cancelled = false;
  const client = createClient({ token: '', fetchImpl: async () => new Response(new ReadableStream({ start(stream) { stream.enqueue(Buffer.from('{')); controller.abort(); }, cancel() { cancelled = true; } }), { headers: { 'Content-Type': 'application/json' } }) });
  await assert.rejects(client.request('POST', '/runtime/runs', { body: { id: 'original-json-cancel' }, signal: controller.signal, output: join(directory, 'result.json') }), error => error.code === 'unknown_outcome' && error.details.runId === 'original-json-cancel');
  assert.equal(cancelled, true);
  assert.deepEqual(await readdir(directory), []);
});

test('ambiguous writes retain exact personal, production, billing and experiment identities without replacing IDs or retrying', async () => {
  const cases = [
    ['/runtime/personal/conversations/conversation-original/messages', { id: 'message-original', runId: 'run-original', text: 'Hello' }, { conversationId: 'conversation-original', messageId: 'message-original', runId: 'run-original' }],
    ['/runtime/personal/conversations', { id: 'conversation-original' }, { conversationId: 'conversation-original' }],
    ['/runtime/personal/conversations/conversation-original/proposals/proposal-original/confirm', { messageId: 'decision-original' }, { conversationId: 'conversation-original', proposalId: 'proposal-original', messageId: 'decision-original' }],
    ['/runtime/plans', { requestId: 'request-original' }, { requestId: 'request-original' }],
    ['/runtime/plans/plan-original/inputs', { messageId: 'input-original' }, { planId: 'plan-original', messageId: 'input-original' }],
    ['/billing/orders', { requestKey: 'purchase-original' }, { requestKey: 'purchase-original' }],
    ['/billing/orders/order-original/cancel', {}, { orderId: 'order-original' }],
    ['/runtime/experiments/plans', { id: 'plan-original' }, { planId: 'plan-original' }],
    ['/runtime/experiments/accept', { commandId: 'command-original', experimentId: 'experiment-original', planId: 'plan-original' }, { commandId: 'command-original', experimentId: 'experiment-original', planId: 'plan-original' }],
    ['/runtime/prompt-authoring/previews', { id: 'preview-original' }, { previewId: 'preview-original' }],
    ['/runtime/speech-documents/assemble', { id: 'run-original' }, { runId: 'run-original' }],
    ['/projects', { id: 'entity-id-is-not-a-run' }, {}],
  ];
  for (const [path, body, expected] of cases) {
    let calls = 0;
    const client = createClient({ token: '', fetchImpl: async () => { calls++; throw new Error('connection closed after write'); } });
    await assert.rejects(client.request('POST', path, { body }), error => { assert.equal(error.code, 'unknown_outcome'); assert.equal(error.exitCode, 3); assert.deepEqual(error.details, expected); return true; });
    assert.equal(calls, 1);
  }
});

test('cancelling after response headers still cancels a stalled body without losing write identity', async () => {
  const controller = new AbortController();
  let cancelled = false;
  const client = createClient({ token: '', fetchImpl: async () => new Response(new ReadableStream({ start(stream) { stream.enqueue(Buffer.from('{')); }, cancel() { cancelled = true; } }), { headers: { 'Content-Type': 'application/json' } }) });
  const request = client.request('POST', '/runtime/runs', { body: { id: 'original-stalled-body' }, signal: controller.signal });
  setTimeout(() => controller.abort(), 5);
  await assert.rejects(request, error => error.code === 'unknown_outcome' && error.details.runId === 'original-stalled-body');
  assert.equal(cancelled, true);
});

test('session updates serialize and never leave locks, partial JSON, or mixed credentials', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-session-concurrent-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  await Promise.all(Array.from({ length: 12 }, (_, index) => saveSession({ base: 'http://localhost:8790/api/v1', cookie: `orafo_session=${index}`, csrfToken: `csrf-${index}` }, path)));
  const result = await readSession(path);
  assert.equal(result.csrfToken, `csrf-${result.cookie.split('=')[1]}`);
  assert.deepEqual(await readdir(directory), ['session.json']);
});

test('private session preparation stays outside a held lock and an old logout cannot remove its replacement', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-session-prepared-'));
  assert.equal(dirname(directory), resolve(tmpdir()));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  const old = { base: 'http://localhost:8790/api/v1', cookie: 'orafo_session=old', csrfToken: 'old-csrf' };
  const current = { ...old, cookie: 'orafo_session=current', csrfToken: 'current-csrf' };
  await saveSession(old, path);
  // A real live-owner file lock prevents publication while preparation runs.
  await writeFile(`${path}.lock`, JSON.stringify({ pid: process.pid }), { mode: 0o600 });
  const saving = saveSession(current, path).then(() => null, error => error);
  let logout;
  try {
    let prepared;
    const deadline = Date.now() + 30_000;
    while (!prepared && Date.now() < deadline) {
      for (const name of await readdir(directory)) {
        if (!name.endsWith('.tmp')) continue;
        const candidate = join(directory, name);
        const bytes = await readFile(candidate, 'utf8').catch(() => '');
        if (bytes === `${JSON.stringify(current)}\n`) prepared = candidate;
      }
      if (!prepared) await delay(20);
    }
    assert.ok(prepared, 'the private candidate must be complete before acquiring the publication lock');
    assert.deepEqual(await readSession(prepared), current); // Includes strict native Windows ACL validation.
    assert.deepEqual(JSON.parse(await readFile(path, 'utf8')), old);
    logout = removeSession(path, old).then(result => ({ result }), error => ({ error }));
  } finally {
    await unlink(`${path}.lock`).catch(error => { if (error.code !== 'ENOENT') throw error; });
    const error = await saving;
    if (error) throw error;
    if (logout) {
      const result = await logout;
      if (result.error) throw result.error;
    }
  }
  assert.deepEqual(await readSession(path), current);
  assert.deepEqual(await readdir(directory), ['session.json']);
});

test('real session writer processes preserve paired credentials and clean failed private candidates', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-session-processes-'));
  assert.equal(dirname(directory), resolve(tmpdir()));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  const module = new URL('../src/client.mjs', import.meta.url).href;
  const source = `
    import { saveSession } from ${JSON.stringify(module)};
    const [path, index, expectedFailure] = process.argv.slice(1);
    try {
      await saveSession({ base: 'http://localhost:8790/api/v1', cookie: 'orafo_session=' + index, csrfToken: 'csrf-' + index }, path);
      if (expectedFailure) throw new Error('invalid destination was accepted');
      process.stdout.write('saved');
    } catch (error) {
      if (expectedFailure && error.code === 'session_invalid') process.stdout.write(error.code);
      else throw error;
    }
  `;
  const run = (target, index, expectedFailure = '') => promisify(execFile)(process.execPath,
    ['--input-type=module', '--eval', source, target, String(index), expectedFailure],
    { windowsHide: true, timeout: 60_000, maxBuffer: 1024 });
  const writers = await Promise.all([0, 1, 2].map(index => run(path, index)));
  assert.deepEqual(writers.map(result => result.stdout), ['saved', 'saved', 'saved']);
  const current = await readSession(path);
  assert.equal(current.csrfToken, `csrf-${current.cookie.split('=')[1]}`);
  assert.deepEqual(await readdir(directory), ['session.json']);
  const blocked = join(directory, 'blocked');
  await mkdir(blocked);
  assert.equal((await run(blocked, 'failed', 'expected')).stdout, 'session_invalid');
  assert.deepEqual(await readSession(path), current);
  assert.deepEqual((await readdir(directory)).sort(), ['blocked', 'session.json']);
  assert.deepEqual(await readdir(blocked), []);
});

test('request limits reject JSON, raw Blob, and multipart content before preview or HTTP', async () => {
  const client = createClient({ token: '', maxRequestBytes: 16, fetchImpl: () => assert.fail('oversized request was dispatched') });
  const form = new FormData(); form.append('file', new Blob(['oversized content']), 'input.bin');
  for (const options of [{ body: { value: 'oversized content' } }, { rawBody: new Blob(['oversized content']) }, { form }]) {
    await assert.rejects(client.request('POST', '/upload', options), error => error.code === 'request_too_large');
    await assert.rejects(client.request('POST', '/upload', { ...options, dryRun: true }), error => error.code === 'request_too_large');
  }
});

test('cookie values echoed without the cookie name are still redacted from errors', async () => {
  const client = createClient({ token: '', baseUrl: 'http://localhost:8790', session: { base: 'http://localhost:8790/api/v1', cookie: 'orafo_session=private-cookie-value', csrfToken: 'csrf-value' }, fetchImpl: async () => Response.json({ error: { code: 'refused', message: 'private-cookie-value' } }, { status: 403 }) });
  await assert.rejects(client.request('GET', '/projects'), error => !error.message.includes('private-cookie-value'));
});

test('result filtering keeps caller-owned lease proofs usable without exposing authentication', () => {
  const client = createClient({ token: 'auth-private' });
  const value = { proof: { token: 'lease-proof-value', generation: 2 }, token: 'access-secret', csrfToken: 'csrf-secret', message: 'echo auth-private' };
  const lease = client.sanitizeResult(value, '/projects/project/edit-leases/timeline/timeline');
  assert.equal(lease.proof.token, 'lease-proof-value');
  assert.equal(lease.token, '[REDACTED]');
  assert.equal(lease.csrfToken, '[REDACTED]');
  assert.ok(!JSON.stringify(lease).includes('auth-private'));
  assert.equal(client.sanitizeResult(value, '/auth/tokens').proof.token, '[REDACTED]');
  assert.equal(client.sanitizeResult({ proof: { token: 'auth-private' } }, '/api/v1/projects/p/edit-leases/timeline/t').proof.token, '[REDACTED]');
  assert.equal(client.sanitize({ token: 'business-token' }).token, 'business-token');
});

test('Windows sessions have private native ACLs and public grants are refused', { skip: process.platform !== 'win32' }, async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-windows-acl-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, "session [review] 'literal'.json");
  const value = { base: 'http://localhost:8790/api/v1', cookie: 'orafo_session=private-test-cookie', csrfToken: 'private-test-csrf' };
  await saveSession(value, path);
  assert.deepEqual(await readSession(path), value);
  const executable = join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'WindowsPowerShell', 'v1.0', 'powershell.exe');
  await promisify(execFile)(executable, ['-NoLogo', '-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', `
$ErrorActionPreference = 'Stop'
$path = [Environment]::GetEnvironmentVariable('ORAFO_ACL_TEST_PATH', 'Process')
$acl = [IO.File]::GetAccessControl($path)
$everyone = New-Object Security.Principal.SecurityIdentifier('S-1-1-0')
$rule = New-Object Security.AccessControl.FileSystemAccessRule($everyone, 'Read', 'Allow')
$acl.AddAccessRule($rule)
[IO.File]::SetAccessControl($path, $acl)
`], { windowsHide: true, env: { ...process.env, ORAFO_ACL_TEST_PATH: path } });
  await assert.rejects(readSession(path), error => error.code === 'session_invalid');
  await promisify(execFile)(executable, ['-NoLogo', '-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', `
$ErrorActionPreference = 'Stop'
$path = [Environment]::GetEnvironmentVariable('ORAFO_ACL_TEST_PATH', 'Process')
$acl = [IO.File]::GetAccessControl($path)
$acl.SetSecurityDescriptorSddlForm('D:NO_ACCESS_CONTROL', [Security.AccessControl.AccessControlSections]::Access)
[IO.File]::SetAccessControl($path, $acl)
`], { windowsHide: true, env: { ...process.env, ORAFO_ACL_TEST_PATH: path } });
  await assert.rejects(readSession(path), error => error.code === 'session_invalid');
  await saveSession(value, path);
  assert.deepEqual(await readSession(path), value);
});

test('an empty JSON success is an incomplete write receipt while an explicit no-content response is valid', async () => {
  const client = createClient({ token: '', fetchImpl: async () => new Response(null, { status: 200, headers: { 'Content-Type': 'application/json' } }) });
  await assert.rejects(client.request('POST', '/runtime/runs', { body: { id: 'empty-original-run' } }), error => error.code === 'unknown_outcome' && error.exitCode === 3 && error.details.runId === 'empty-original-run');
  await assert.rejects(client.request('GET', '/projects'), error => error.code === 'bad_response');
  assert.deepEqual(await createClient({ token: '', fetchImpl: async () => new Response(null, { status: 204, headers: { 'Content-Type': 'application/json' } }) }).request('POST', '/auth/logout'), { status: 204 });
});

test('concurrent session writers recover a dead process lock without deleting a replacement lock', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-session-recovery-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  await writeFile(`${path}.lock`, JSON.stringify({ pid: 2_147_483_647 }), { mode: 0o600 });
  await Promise.all(Array.from({ length: 3 }, (_, index) => saveSession({ base: 'http://localhost:8790/api/v1', cookie: `orafo_session=${index}`, csrfToken: `csrf-${index}` }, path)));
  const current = await readSession(path);
  assert.equal(current.csrfToken, `csrf-${current.cookie.split('=')[1]}`);
  assert.deepEqual(await readdir(directory), ['session.json']);
});

test('invalid UTF-8 cannot be accepted as a successful JSON write receipt', async () => {
  const bytes = Buffer.concat([Buffer.from('{"id":"utf8-original","state":"'), Buffer.from([0xc3, 0x28]), Buffer.from('"}')]);
  const client = createClient({ token: '', fetchImpl: async () => new Response(bytes, { headers: { 'Content-Type': 'application/json' } }) });
  await assert.rejects(client.request('POST', '/runtime/runs', { body: { id: 'utf8-original' } }), error => error.code === 'unknown_outcome' && error.details.runId === 'utf8-original');
  await assert.rejects(client.request('GET', '/projects'), error => error.code === 'bad_response');
});

test('invalid-session logout clears malformed state while preserving a concurrent successful login', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-session-null-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  await writeFile(path, '{broken', { mode: 0o600 });
  assert.equal(await removeSession(path, null), true);
  assert.equal(await readSession(path), null);
  assert.equal(await removeSession(path, null), false);
  const current = { base: 'http://localhost:8790/api/v1', cookie: 'orafo_session=new-login', csrfToken: 'new-csrf' };
  await saveSession(current, path);
  assert.equal(await removeSession(path, null), false);
  assert.deepEqual(await readSession(path), current);
});

test('deep or circular API metadata cannot crash credential filtering or JSON output', () => {
  const client = createClient({ token: 'deep-private-token' });
  const value = {};
  let cursor = value;
  for (let depth = 0; depth < 4_000; depth++) cursor = cursor.child = {};
  cursor.password = 'hidden';
  assert.doesNotThrow(() => JSON.stringify(client.sanitizeResult(value, '/projects')));
  const circular = { password: 'private' }; circular.self = circular;
  assert.doesNotThrow(() => JSON.stringify(client.sanitizeResult(circular, '/projects')));
  const withOwnProto = JSON.parse('{"__proto__":{"password":"hidden"}}');
  const filtered = client.sanitizeResult(withOwnProto, '/projects');
  assert.equal(Object.getPrototypeOf(filtered), Object.prototype);
  assert.equal(Object.getOwnPropertyDescriptor(filtered, '__proto__').value.password, '[REDACTED]');
});

test('SDK JSON inputs cannot silently change nonfinite numbers, unsafe revisions, or excessive nesting', async () => {
  const client = createClient({ token: '', fetchImpl: () => assert.fail('invalid JSON input reached HTTP') });
  for (const revision of [NaN, Infinity, -Infinity, Number.MAX_SAFE_INTEGER + 1]) {
    await assert.rejects(client.request('POST', '/projects', { body: { revision } }), error => error.code === 'invalid_body');
  }
  const body = {}; let cursor = body;
  for (let depth = 0; depth < 110; depth++) cursor = cursor.child = {};
  await assert.rejects(client.request('POST', '/projects', { body }), error => error.code === 'invalid_body');
});

test('local usage failures exit 2 before dispatch while an HTTP invalid_argument remains a server failure', async () => {
  let calls = 0;
  const client = createClient({ token: '', fetchImpl: async () => { calls++; return Response.json({ error: { code: 'invalid_argument', message: 'server rejected' } }, { status: 400 }); } });
  assert.throws(() => createClient({ token: '', timeoutMs: 2_147_483_648 }), error => error.code === 'invalid_argument' && error.exitCode === 2);
  await assert.rejects(client.request('POST', '/runtime/../projects', { body: {} }), error => error.code === 'invalid_path' && error.exitCode === 2);
  await assert.rejects(client.request('POST', '/projects', { body: { bad: NaN } }), error => error.code === 'invalid_body' && error.exitCode === 2);
  assert.equal(calls, 0);
  await assert.rejects(client.request('POST', '/projects', { body: {} }), error => error.code === 'invalid_argument' && error.status === 400 && (error.exitCode ?? 1) === 1);
  assert.equal(calls, 1);
});

test('remote plaintext HTTP is refused before authentication can leave the machine', () => {
  for (const baseUrl of ['http://remote.example', 'http://192.168.1.10:8790', 'http://localhost.evil.example', 'http://127.0.0.1.evil.example']) {
    assert.throws(() => createClient({ baseUrl, token: 'keep-private', fetchImpl: () => assert.fail('insecure request was dispatched') }), error => error.code === 'insecure_transport' && error.exitCode === 2);
  }
});

test('HTTPS, canonical loopback HTTP, and explicitly permitted remote HTTP remain callable', async () => {
  const urls = [];
  for (const [baseUrl, allowInsecureHttp] of [['https://remote.example', false], ['http://localhost:8790', false], ['http://127.12.34.56:8790', false], ['http://[::1]:8790', false], ['http://remote.example', true]]) {
    const client = createClient({ baseUrl, token: 'test-auth', allowInsecureHttp, fetchImpl: async url => { urls.push(url.href); return Response.json({ ok: true }); } });
    assert.deepEqual(await client.request('GET', '/auth/session'), { ok: true });
  }
  assert.equal(urls.length, 5);
});

test('response numbers cannot turn into null or change revision precision after a write', async () => {
  for (const literal of ['1e999', '-1e999', '9007199254740993']) {
    const client = createClient({ token: '', fetchImpl: async () => new Response(`{"id":"original-number-run","revision":${literal}}`, { headers: { 'Content-Type': 'application/json' } }) });
    await assert.rejects(client.request('GET', '/projects'), error => error.code === 'bad_response' && error.exitCode === 1);
    await assert.rejects(client.request('POST', '/runtime/runs', { body: { id: 'original-number-run' } }), error => error.code === 'unknown_outcome' && error.exitCode === 3 && error.details.runId === 'original-number-run');
  }
});

test('unsupported numbers in JSON errors preserve HTTP write certainty', async () => {
  for (const status of [400, 500]) {
    const client = createClient({ token: '', fetchImpl: async () => new Response('{"error":{"code":"revision_conflict","currentRevision":9007199254740993}}', { status, headers: { 'Content-Type': 'application/json' } }) });
    await assert.rejects(client.request('POST', '/runtime/runs', { body: { id: 'original-error-number-run' } }), error => error.status === status && (status === 400 ? error.code === 'bad_response' && error.exitCode === 1 && error.outcome !== 'unknown' : error.code === 'unknown_outcome' && error.exitCode === 3 && error.details.runId === 'original-error-number-run'));
  }
});

test('response number validation retains ordinary numbers and deeply nested JSON unchanged', async () => {
  const text = `${'{"child":'.repeat(2_000)}{"revision":9007199254740991,"fraction":0.125,"negative":-4}${'}'.repeat(2_000)}`;
  const result = await createClient({ token: '', fetchImpl: async () => new Response(text, { headers: { 'Content-Type': 'application/json' } }) }).request('GET', '/projects');
  let cursor = result;
  for (let depth = 0; depth < 2_000; depth++) cursor = cursor.child;
  assert.deepEqual(cursor, { revision: Number.MAX_SAFE_INTEGER, fraction: 0.125, negative: -4 });
});
