import test from 'node:test';
import assert from 'node:assert/strict';
import { Readable } from 'node:stream';
import { mkdtemp, readFile, writeFile, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { runCli } from '../src/main.mjs';
import { CLI_VERSION } from '../src/version.mjs';
import { displayString } from '../src/identity.mjs';
import { readSession, saveSession } from '../src/client.mjs';

async function cli(args, options = {}) {
  let out = '', err = '';
  const { env, ...rest } = options;
  const exit = await runCli(args, { stdout: { write: text => { out += text; } }, stderr: { write: text => { err += text; } }, ...rest, env: { ORAFO_SESSION_FILE: join(tmpdir(), `orafo-no-session-${process.pid}.json`), ...env } });
  return { exit, out, err, body: out ? JSON.parse(out) : undefined };
}

test('CLI filters echoed payment signatures and multipart password values', async () => {
  const signature = 'a'.repeat(64);
  const signed = await cli(['api', 'request', 'POST', '/billing/payment-webhook', '--header', `X-Billing-Signature=${signature}`, '--data', '{}'], { fetchImpl: async () => new Response(JSON.stringify({ echo: signature }), { headers: { 'content-type': 'application/json' } }) });
  assert.equal(signed.exit, 0);
  assert.equal(signed.body.data.echo, '[REDACTED]');
  const form = await cli(['api', 'request', 'POST', '/test', '--form', 'password=multipart-private-value'], { fetchImpl: async () => new Response('{"echo":"multipart-private-value"}', { headers: { 'content-type': 'application/json' } }) });
  assert.equal(form.exit, 0);
  assert.equal(form.body.data.echo, '[REDACTED]');
});

test('offline help, version, discovery and schema need no credentials/server', async () => {
  const version = await cli(['--version']);
  assert.equal(version.body.data.version, CLI_VERSION);
  assert.equal(version.body.data.release, CLI_VERSION);
  assert.match(version.body.data.commit, /^[0-9a-f]{12}$/);
  assert.equal(typeof version.body.data.dirty, 'boolean');
  assert.equal(version.body.data.display, displayString({ release: CLI_VERSION, commit: version.body.data.commit, dirty: version.body.data.dirty, tagged: version.body.data.display === CLI_VERSION }));
  assert.equal((await cli(['--help'])).body.ok, true);
  const list = await cli(['operations', 'list', '--search', 'runtime capabilities']);
  assert.equal(list.body.data.items[0].operationId, 'get.runtime.capabilities');
  assert.equal((await cli(['operations', 'show', 'get.runtime.capabilities'])).body.data.method, 'GET');
  const schemas = (await cli(['schema', 'list'])).body.data;
  assert.ok(schemas.total > 1000);
  assert.equal(schemas.items.length, 50);
  const leaseSchema = await cli(['schema', 'show', 'EditLeaseProof']);
  assert.equal(leaseSchema.body.data.properties.token.type, 'string');
});

test('usage failures are JSON with nonzero exit and do not fetch', async () => {
  const fetchImpl = () => { throw new Error('must not fetch'); };
  for (const args of [['--typo'], ['operations', 'list', '--limit', 'zero'], ['api', 'call', 'missing'], ['api', 'call', 'get.projects.by-projectID'], ['--pretty=false']]) {
    const result = await cli(args, { fetchImpl });
    assert.equal(result.exit, 2);
    assert.equal(result.body.ok, false);
  }
});

test('api call validates the contract and preserves exact headers and JSON stdin', async () => {
  let request;
  const result = await cli(['api', 'call', 'post.projects', '--header', 'Idempotency-Key=stable', '--data', '-'], {
    input: Readable.from(['{"name":"中文","kind":"blank"}']),
    fetchImpl: async (url, init) => { request = { url, init }; return Response.json({ accepted: true }); },
  });
  assert.equal(result.exit, 0);
  assert.equal(request.url.pathname, '/api/v1/projects');
  assert.equal(request.init.headers.get('Idempotency-Key'), 'stable');
  assert.equal(JSON.parse(request.init.body).name, '中文');
  const id = 'd8f131b8-b1af-4c39-bb8e-73670916d442';
  const read = await cli(['api', 'call', 'get.projects.by-projectID', '--path', `projectID=${id}`, '--query', `branchId=${id}`], { fetchImpl: async (url, init) => { request = { url, init }; return Response.json({}); } });
  assert.equal(read.exit, 0);
  assert.equal(request.url.pathname, `/api/v1/projects/${id}`);
  assert.equal(request.url.searchParams.get('branchId'), id);
});

test('raw upload body remains byte exact', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-main-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'chunk.bin'); await writeFile(path, Buffer.from([0, 255, 3]));
  let request;
  const result = await cli(['api', 'request', 'PUT', '/uploads/test/chunks/0', '--body-file', path, '--content-type', 'application/octet-stream'], { fetchImpl: async (_url, init) => { request = init; return Response.json({ stored: true }); } });
  assert.equal(result.exit, 0);
  assert.deepEqual(Buffer.from(await request.body.arrayBuffer()), Buffer.from([0, 255, 3]));
  assert.equal(request.headers.get('Content-Type'), 'application/octet-stream');
});

test('login repairs a malformed session without echoing credentials and logout clears it offline', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-login-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json'); await writeFile(path, '{broken');
  const result = await cli(['auth', 'login', '--session-file', path, '--data', '-'], {
    input: Readable.from(['{"name":"tester","password":"very-secret"}']),
    fetchImpl: async () => Response.json({ user: { id: 'u' }, workspace: { id: 'w' }, csrfToken: 'csrf-secret' }, { headers: { 'Set-Cookie': 'orafo_session=cookie-secret; Path=/; HttpOnly' } }),
  });
  assert.equal(result.exit, 0);
  assert.equal(result.body.data.workspaceId, 'w');
  for (const secret of ['very-secret', 'csrf-secret', 'cookie-secret']) assert.equal(result.out.includes(secret), false);
  assert.equal(JSON.parse(await readFile(path, 'utf8')).cookie, 'orafo_session=cookie-secret');
  const logout = await cli(['auth', 'logout', '--session-file', path], { fetchImpl: async () => { throw new Error('offline'); } });
  assert.equal(logout.body.data.loggedOut, true);
  await assert.rejects(readFile(path), error => error.code === 'ENOENT');
});

test('MCP startup errors use stderr even with global options before mcp', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-mcp-start-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json'); await writeFile(path, '{broken');
  const result = await cli(['--session-file', path, 'mcp']);
  assert.equal(result.exit, 1);
  assert.equal(result.out, '');
  assert.equal(JSON.parse(result.err).error.code, 'session_invalid');
});

test('existing output path prevents the write request before dispatch', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-output-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'existing'); await writeFile(path, 'keep');
  let calls = 0;
  const result = await cli(['api', 'request', 'POST', '/runtime/runs', '--data', '{}', '--output', path], { fetchImpl: async () => { calls++; return Response.json({ id: 'unwanted' }); } });
  assert.equal(result.body.error.code, 'EEXIST');
  assert.equal(calls, 0);
  assert.equal(await readFile(path, 'utf8'), 'keep');
});

test('ambiguous HTTP writes return exit 3 without retrying', async () => {
  for (const [status, body] of [[502, '{}'], [500, '{broken'], [202, '{broken']]) {
    let calls = 0;
    const result = await cli(['api', 'request', 'POST', '/runtime/runs', '--data', '{"id":"stable"}'], { fetchImpl: async () => { calls++; return new Response(body, { status, headers: { 'Content-Type': 'application/json' } }); } });
    assert.equal(result.exit, 3);
    assert.equal(result.body.error.code, 'unknown_outcome');
    assert.equal(result.body.error.details.runId, 'stable');
    assert.equal(calls, 1);
  }
});

test('unsupported command flags, extra arguments and conflicting identities never reach HTTP', async () => {
  const cases = [
    ['projects', 'create', '--name', 'demo', '--branch', 'unintended', 'EXTRA'],
    ['generate', 'image', '--project', 'p', '--prompt', 'x', '--voice', 'ignored'],
    ['runtime', 'run', 'first', 'silently-lost'],
    ['runtime', 'run', '--project', 'p', '--prompt', 'x', '--modality', 'text', '--size', '1024x1024'],
    ['runtime', 'capabilities', '--project', 'ignored'],
    ['api', 'request', 'GET', '/projects', '--path', 'unused=ignored'],
    ['generate', 'image', '--project', 'p', '--project-id', 'other', '--prompt', 'x'],
    ['projects', 'create', '--name', 'demo', '--data', '{"name":"other","kind":"blank"}'],
    ['commands', 'send', '--data', '{}', '--scope', '{}'],
    ['generate', 'image', '--data', '{}', '--id', 'ignored'],
    ['generate', 'image', '--prompt', 'x', '--dry-run', '--wait'],
    ['auth', 'login', '--data', '{}', '--password-env', 'IGNORED'],
    ['api', 'request', 'GET', '/projects', '--header', 'X-Test=a', '--header', 'x-test=b'],
    ['entities', 'create', '--project', 'p', '--properties', '-', '--data', '-'],
    ['api', 'request', 'GET', '/projects', '--output='],
  ];
  for (const args of cases) {
    let calls = 0;
    const result = await cli(args, { fetchImpl: async () => { calls++; return Response.json({}); } });
    assert.equal(result.exit, 2, `${args.slice(0, 2).join(' ')} must reject invalid input`);
    assert.equal(calls, 0);
  }
});

test('command-specific help and bounded discovery expose only actionable options', async () => {
  const help = await cli(['generate', 'image', '--help']);
  assert.equal(help.body.data.command, 'generate image');
  assert.ok(help.body.data.options.includes('size'));
  assert.ok(!help.body.data.options.includes('voice'));
  assert.equal((await cli(['help', 'projects', 'create'])).body.data.command, 'projects create');
  const first = (await cli(['operations', 'list', '--limit', '3', '--offset', '0'])).body.data;
  const second = (await cli(['operations', 'list', '--limit', '3', '--offset', String(first.nextOffset)])).body.data;
  assert.equal(first.items.length, 3);
  assert.equal(new Set([...first.items, ...second.items].map(item => item.operationId)).size, 6);
  assert.equal((await cli(['operations', 'list', '--all'])).body.data.items.length, first.total);
});

test('dry-run uses the same request construction while dispatching no writes', async () => {
  let calls = 0;
  const fetchImpl = async () => { calls++; return Response.json({}); };
  const api = await cli(['api', 'call', 'post.projects', '--data', '{"name":"preview","kind":"blank"}', '--dry-run'], { fetchImpl });
  assert.equal(api.exit, 0);
  assert.equal(api.body.data.dryRun, true);
  assert.equal(api.body.data.request.body.name, 'preview');
  const project = await cli(['projects', 'create', '--name', 'preview', '--dry-run'], { fetchImpl });
  assert.equal(project.exit, 0);
  assert.equal(project.body.data.request.path, '/api/v1/projects');
  assert.equal(project.body.data.request.method, 'POST');
  assert.equal(calls, 0);
});

test('injected environment never falls back to an ambient account or server', async t => {
  const ambientToken = process.env.ORAFO_API_TOKEN, ambientBase = process.env.ORAFO_BASE_URL;
  t.after(() => {
    if (ambientToken === undefined) delete process.env.ORAFO_API_TOKEN; else process.env.ORAFO_API_TOKEN = ambientToken;
    if (ambientBase === undefined) delete process.env.ORAFO_BASE_URL; else process.env.ORAFO_BASE_URL = ambientBase;
  });
  process.env.ORAFO_API_TOKEN = 'ambient-test-token';
  process.env.ORAFO_BASE_URL = 'https://unintended.invalid';
  let request;
  const result = await cli(['api', 'request', 'GET', '/projects'], { env: {}, fetchImpl: async (url, init) => { request = { url, init }; return Response.json({}); } });
  assert.equal(result.exit, 0);
  assert.equal(request.url.origin, 'http://127.0.0.1:8790');
  assert.equal(request.init.headers.has('Authorization'), false);
});

test('custom password environments and credential input cannot leak through error fields', async () => {
  for (const variant of [
    { args: ['--name-env', 'CUSTOM_USER', '--password-env', 'CUSTOM_PASS'], env: { CUSTOM_USER: 'tester', CUSTOM_PASS: 'secret-from-custom-env' }, input: undefined, secret: 'secret-from-custom-env' },
    { args: ['--data', '-'], env: {}, input: Readable.from(['{"name":"tester","password":"secret-from-json"}']), secret: 'secret-from-json' },
  ]) {
    const response = await cli(['auth', 'login', ...variant.args], { env: variant.env, input: variant.input, fetchImpl: async () => Response.json({ code: `bad_${variant.secret}`, message: variant.secret, requestId: variant.secret }, { status: 403 }) });
    assert.notEqual(response.exit, 0);
    assert.equal(response.out.includes(variant.secret), false);
  }
});

test('a value named mcp does not switch ordinary CLI errors onto protocol stderr', async () => {
  const result = await cli(['api', 'request', 'POST', '/projects', '--data', 'mcp', '--unknown']);
  assert.equal(result.exit, 2);
  assert.equal(result.body.ok, false);
  assert.equal(result.err, '');
});

test('an older logout preserves a newer login and reports that the active session changed', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-logout-race-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  const before = { base: 'http://127.0.0.1:8790/api/v1', cookie: 'orafo_session=old', csrfToken: 'old-csrf' };
  const after = { ...before, cookie: 'orafo_session=new', csrfToken: 'new-csrf' };
  await saveSession(before, path);
  const result = await cli(['auth', 'logout', '--session-file', path], { fetchImpl: async (_url, init) => {
    assert.equal(init.headers.get('Cookie'), before.cookie);
    await saveSession(after, path);
    return Response.json({ signedOut: true });
  } });
  assert.equal(result.exit, 0);
  assert.equal(result.body.data.loggedOut, false);
  assert.equal(result.body.data.sessionChanged, true);
  assert.equal((await readSession(path)).cookie, after.cookie);
});

test('generic API result keeps caller-owned lease proof usable while hiding account credentials', async () => {
  const result = await cli(['api', 'request', 'POST', '/projects/project/edit-leases/timeline/track', '--data', '{}'], { env: { ORAFO_API_TOKEN: 'account-token' }, fetchImpl: async () => Response.json({ proof: { token: 'caller-owned-proof', generation: 2 }, accidental: 'account-token', csrfToken: 'must-hide' }) });
  assert.equal(result.exit, 0);
  assert.equal(result.body.data.proof.token, 'caller-owned-proof');
  assert.equal(result.out.includes('account-token'), false);
  assert.equal(result.out.includes('must-hide'), false);
});

test('login preserves explicit request and response byte limits when clearing bearer authentication', async () => {
  let calls = 0;
  const response = await cli(['auth', 'login', '--max-response-bytes', '8'], { env: { ORAFO_LOGIN_NAME: 'tester', ORAFO_LOGIN_PASSWORD: 'password' }, fetchImpl: async () => { calls++; return Response.json({ user: {}, workspace: {}, csrfToken: 'too-long-to-fit' }); } });
  assert.equal(calls, 1);
  assert.equal(response.exit, 3);
  const request = await cli(['auth', 'login', '--max-request-bytes', '8'], { env: { ORAFO_LOGIN_NAME: 'tester', ORAFO_LOGIN_PASSWORD: 'password' }, fetchImpl: async () => { calls++; return Response.json({}); } });
  assert.equal(request.exit, 2);
  assert.equal(request.body.error.code, 'request_too_large');
  assert.equal(calls, 1);
});

test('generic API success policies cannot bypass request-secret redaction', async () => {
  const password = 'request-owned-example-password';
  const result = await cli(['api', 'request', 'POST', '/auth/login', '--data', JSON.stringify({ name: 'fixture', password })], { fetchImpl: async () => Response.json({ message: password, proof: { token: 'not-a-lease' } }) });
  assert.equal(result.exit, 0);
  assert.equal(result.out.includes(password), false);
  assert.equal(result.body.data.proof.token, '[REDACTED]');
});

test('malformed global options before an MCP command still keep protocol stdout empty', async () => {
  const result = await cli(['--not-supported', 'mcp']);
  assert.equal(result.exit, 2);
  assert.equal(result.out, '');
  assert.equal(JSON.parse(result.err).ok, false);
});

test('raw upload directories and unvalidated JSON blobs are refused before dispatch', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-raw-guard-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const file = join(directory, 'body.json'); await writeFile(file, '{"name":"fixture","password":"fixture-password"}');
  let calls = 0;
  const fetchImpl = async () => { calls++; return Response.json({}); };
  for (const args of [
    ['api', 'request', 'PUT', '/uploads/part', '--body-file', directory],
    ['api', 'call', 'post.auth.login', '--body-file', file, '--content-type', 'application/json', '--dry-run'],
  ]) {
    const result = await cli(args, { fetchImpl });
    assert.equal(result.exit, 2);
    assert.equal(result.body.ok, false);
  }
  assert.equal(calls, 0);
});

test('auth and workflow output also scrub loaded cookie values outside credential fields', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-result-guard-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const path = join(directory, 'session.json');
  await saveSession({ base: 'http://127.0.0.1:8790/api/v1', cookie: 'orafo_session=private-cookie-fixture', csrfToken: 'private-csrf-fixture' }, path);
  for (const args of [['auth', 'status'], ['projects', 'list']]) {
    const result = await cli([...args, '--session-file', path], { fetchImpl: async () => Response.json({ message: 'private-cookie-fixture', detail: 'private-csrf-fixture' }) });
    assert.equal(result.exit, 0);
    assert.equal(result.out.includes('private-cookie-fixture'), false);
    assert.equal(result.out.includes('private-csrf-fixture'), false);
  }
});
