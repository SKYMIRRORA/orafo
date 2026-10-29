import test from 'node:test';
import assert from 'node:assert/strict';
import { PassThrough, Readable, Writable } from 'node:stream';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { basename, dirname, join, resolve } from 'node:path';
import { tmpdir } from 'node:os';
import { runCli } from '../src/main.mjs';
import { createClient, normalizeBase, readSession, saveSession } from '../src/client.mjs';
import { prepareOperationRequest } from '../src/contracts.mjs';
import { findOperation } from '../src/catalog.mjs';
import { serveMcp } from '../src/mcp.mjs';

const operation = findOperation('POST /invitations/accept');
const userId = '41daea98-71d6-4d16-b947-1d2710d933a0';
const workspaceId = 'b8d009f9-c2fb-4ed9-a736-996cd338e365';
const baseUrl = 'http://127.0.0.1:8790';
const legacyPassword = 'Old7!';
const inviteToken = 'synthetic-invite-secret';
const request = (password, accountMode) => ({ token: inviteToken, name: 'legacy-fixture-user', password, ...(accountMode === undefined ? {} : { accountMode }) });
const rejects = body => assert.throws(() => prepareOperationRequest(operation.operationId, { body }), error => error.code === 'contract_violation' && error.exitCode === 2);

async function directory(t) {
  const path = await mkdtemp(join(tmpdir(), 'orafo-legacy-invite-'));
  assert.equal(dirname(path), resolve(tmpdir()));
  t.after(async () => {
    assert.equal(dirname(path), resolve(tmpdir()));
    assert.ok(basename(path).startsWith('orafo-legacy-invite-'));
    await rm(path, { recursive: true, force: true });
  });
  return path;
}

async function cli(args, { sessionFile, input, fetchImpl } = {}) {
  let out = '', err = '';
  const exit = await runCli(args, {
    stdout: { write: value => { out += value; } },
    stderr: { write: value => { err += value; } },
    env: { ORAFO_SESSION_FILE: sessionFile, ORAFO_API_TOKEN: '', ORAFO_BASE_URL: baseUrl },
    input, fetchImpl,
  });
  return { exit, out, err, body: out ? JSON.parse(out) : undefined };
}

test('explicit existing invitation mode preserves original short passwords and request identity offline', () => {
  assert.equal(operation.operationId, 'post.invitations.accept');
  assert.equal(operation.registeredRoute, true);
  for (const password of ['x', legacyPassword, 'long-fixture-password', 'a'.repeat(72), '密'.repeat(24)]) {
    const body = request(password, 'existing'), original = structuredClone(body);
    assert.equal(prepareOperationRequest(operation.operationId, { body }).path, '/api/v1/invitations/accept');
    assert.deepEqual(body, original);
  }
});

test('new and omitted invitation modes retain the new-account minimum and maximum', () => {
  for (const mode of ['new', undefined]) {
    for (const password of ['', legacyPassword, 'a'.repeat(9), 'a'.repeat(73)]) rejects(request(password, mode));
    for (const password of ['a'.repeat(10), 'a'.repeat(72)]) prepareOperationRequest(operation.operationId, { body: request(password, mode) });
  }
});

test('legacy invitation compatibility rejects empty, oversized, unknown-mode and unknown-field bodies', () => {
  for (const password of ['', 'a'.repeat(73), null, 5]) rejects(request(password, 'existing'));
  for (const accountMode of ['auto', 'Existing', '', null]) rejects(request('valid-fixture-password', accountMode));
  for (const field of ['password', 'token', 'name']) {
    const body = request('valid-fixture-password', 'existing'); delete body[field]; rejects(body);
  }
  rejects({ ...request(legacyPassword, 'existing'), role: 'owner' });
  rejects({ ...request(legacyPassword, 'existing'), workspaceId });
});

test('official CLI invitation dry-run accepts legacy credentials without dispatch or disclosure', async t => {
  const sessionFile = join(await directory(t), 'absent-session.json');
  let attempts = 0;
  const result = await cli(['api', 'call', operation.operationId, '--data', '-', '--dry-run'], {
    sessionFile, input: Readable.from([JSON.stringify(request(legacyPassword, 'existing'))]),
    fetchImpl: async () => { attempts++; throw new Error('must not fetch'); },
  });
  assert.equal(result.exit, 0);
  assert.equal(attempts, 0);
  assert.equal(result.body.data.request.body.password, '[REDACTED]');
  assert.equal(result.body.data.request.body.token, '[REDACTED]');
  assert.ok(!result.out.includes(legacyPassword)); assert.ok(!result.out.includes(inviteToken));
});

test('official CLI rejects invitation branch violations before any HTTP attempt', async t => {
  const sessionFile = join(await directory(t), 'absent-session.json');
  let attempts = 0;
  for (const body of [request(legacyPassword, 'new'), request(legacyPassword), request('', 'existing'), request('a'.repeat(73), 'existing'), request('valid-fixture-password', 'unknown')]) {
    const result = await cli(['api', 'call', operation.operationId, '--data', '-'], {
      sessionFile, input: Readable.from([JSON.stringify(body)]),
      fetchImpl: async () => { attempts++; throw new Error('must not fetch'); },
    });
    assert.equal(result.exit, 2);
    assert.equal(result.body.error.code, 'contract_violation');
    assert.ok(!result.out.includes(inviteToken)); assert.ok(!result.out.includes(legacyPassword));
  }
  assert.equal(attempts, 0);
});

test('normal CLI login and saved-session SDK path preserve an existing legacy password', async t => {
  const sessionFile = join(await directory(t), 'session.json');
  const issuedCookie = 'orafo_session=synthetic-private-session';
  const csrfToken = 'synthetic-private-csrf';
  let loginCalls = 0;
  const login = await cli(['auth', 'login', '--data', '-'], {
    sessionFile, input: Readable.from([JSON.stringify({ name: 'legacy-fixture-user', password: legacyPassword, workspaceId })]),
    fetchImpl: async (url, init) => {
      loginCalls++;
      assert.equal(url.pathname, '/api/v1/auth/login');
      assert.equal(init.headers.get('authorization'), null);
      assert.equal(init.headers.get('cookie'), null);
      assert.deepEqual(JSON.parse(init.body), { name: 'legacy-fixture-user', password: legacyPassword, workspaceId });
      return Response.json({ user: { id: userId, name: 'legacy-fixture-user' }, workspace: { id: workspaceId }, csrfToken }, { headers: { 'set-cookie': `${issuedCookie}; HttpOnly; SameSite=Lax; Path=/` } });
    },
  });
  assert.equal(login.exit, 0); assert.equal(loginCalls, 1);
  for (const secret of [legacyPassword, issuedCookie, csrfToken]) assert.ok(!login.out.includes(secret));
  const saved = await readSession(sessionFile);
  assert.deepEqual(saved, { base: normalizeBase(baseUrl), cookie: issuedCookie, csrfToken });
  assert.ok(!(await readFile(sessionFile, 'utf8')).includes(legacyPassword));
  let sessionCalls = 0;
  const client = createClient({ baseUrl, token: '', session: saved, fetchImpl: async (url, init) => {
    sessionCalls++;
    assert.equal(url.pathname, '/api/v1/auth/session');
    assert.equal(init.headers.get('cookie'), issuedCookie);
    assert.equal(init.headers.get('authorization'), null);
    assert.equal(init.headers.get('x-csrf-token'), null);
    return Response.json({ user: { id: userId }, workspace: { id: workspaceId } });
  } });
  assert.equal((await client.request('GET', '/auth/session')).workspace.id, workspaceId);
  assert.equal(sessionCalls, 1);
});

test('official CLI legacy invitation sends one exact body using an independent saved session and redacts echoes', async t => {
  const sessionFile = join(await directory(t), 'session.json');
  const cookie = 'orafo_session=synthetic-existing-session', csrfToken = 'synthetic-existing-csrf';
  await saveSession({ base: normalizeBase(baseUrl), cookie, csrfToken }, sessionFile);
  const body = request(legacyPassword, 'existing');
  let attempts = 0;
  const result = await cli(['api', 'call', operation.operationId, '--data', '-'], {
    sessionFile, input: Readable.from([JSON.stringify(body)]),
    fetchImpl: async (url, init) => {
      attempts++;
      assert.equal(url.pathname, '/api/v1/invitations/accept');
      assert.equal(init.headers.get('cookie'), cookie);
      assert.equal(init.headers.get('x-csrf-token'), csrfToken);
      assert.equal(init.headers.get('authorization'), null);
      assert.deepEqual(JSON.parse(init.body), body);
      return Response.json({ user: { id: userId }, workspace: { id: workspaceId }, csrfToken: 'new-private-csrf', token: inviteToken, password: legacyPassword, echo: `${legacyPassword}/${inviteToken}/${csrfToken}` });
    },
  });
  assert.equal(result.exit, 0); assert.equal(attempts, 1);
  for (const [label, secret] of [['original password', legacyPassword], ['invitation token', inviteToken], ['session cookie', cookie], ['session csrf', csrfToken], ['response csrf', 'new-private-csrf']]) assert.ok(!result.out.includes(secret), `${label} must not be visible`);
  assert.equal(result.body.data.password, '[REDACTED]');
  assert.equal(result.body.data.token, '[REDACTED]');
  assert.equal((await readSession(sessionFile)).cookie, cookie);
});

test('generic login contracts accept original passwords within one to seventy-two UTF-8 bytes without new-account rules', () => {
  const login = findOperation('POST /auth/login');
  const body = password => ({ name: 'legacy-fixture-user', password, workspaceId });
  for (const password of ['x', legacyPassword, 'a'.repeat(72), '密'.repeat(24)]) {
    const original = body(password);
    prepareOperationRequest(login.operationId, { body: original });
    assert.deepEqual(original, body(password));
  }
  for (const password of ['', 'a'.repeat(73), null, 5]) {
    assert.throws(() => prepareOperationRequest(login.operationId, { body: body(password) }), error => error.code === 'contract_violation' && error.exitCode === 2);
  }
  for (const invalid of [{ ...body(legacyPassword), role: 'owner' }, { ...body(legacyPassword), workspaceId: 'not-a-uuid' }]) {
    assert.throws(() => prepareOperationRequest(login.operationId, { body: invalid }), error => error.code === 'contract_violation' && error.exitCode === 2);
  }
});

test('registration and initial setup retain their independent new-password minimum', () => {
  for (const path of ['/auth/register', '/auth/setup']) {
    const registered = findOperation(`POST ${path}`);
    assert.ok(registered, path);
    for (const password of ['', legacyPassword, 'a'.repeat(9)]) {
      assert.throws(() => prepareOperationRequest(registered.operationId, { body: { name: 'new-fixture-user', password } }), error => error.code === 'contract_violation' && error.exitCode === 2);
    }
    prepareOperationRequest(registered.operationId, { body: { name: 'new-fixture-user', password: 'a'.repeat(10) } });
  }
});

test('official generic login CLI validates legacy input and redacts it in preview and response', async t => {
  const sessionFile = join(await directory(t), 'absent-session.json');
  const login = findOperation('POST /auth/login');
  const credentials = { name: 'legacy-fixture-user', password: legacyPassword, workspaceId };
  let attempts = 0;
  const fetchImpl = async (url, init) => {
    attempts++;
    assert.equal(url.pathname, '/api/v1/auth/login');
    assert.equal(init.headers.get('cookie'), null);
    assert.equal(init.headers.get('authorization'), null);
    assert.deepEqual(JSON.parse(init.body), credentials);
    return Response.json({ user: { id: userId }, workspace: { id: workspaceId }, csrfToken: 'private-login-csrf', password: legacyPassword, echo: legacyPassword }, { headers: { 'set-cookie': 'orafo_session=private-login-cookie; HttpOnly' } });
  };
  const preview = await cli(['api', 'call', login.operationId, '--data', '-', '--dry-run'], { sessionFile, input: Readable.from([JSON.stringify(credentials)]), fetchImpl });
  assert.equal(preview.exit, 0); assert.equal(attempts, 0);
  assert.equal(preview.body.data.request.body.password, '[REDACTED]');
  const sent = await cli(['api', 'call', login.operationId, '--data', '-'], { sessionFile, input: Readable.from([JSON.stringify(credentials)]), fetchImpl });
  assert.equal(sent.exit, 0); assert.equal(attempts, 1);
  for (const output of [preview.out, sent.out]) {
    for (const secret of [legacyPassword, 'private-login-csrf', 'private-login-cookie']) assert.ok(!output.includes(secret));
  }
  assert.equal(await readSession(sessionFile), null);
});

test('credential-token masking preserves an original edit lease proof on its own route', async t => {
  const sessionFile = join(await directory(t), 'absent-session.json');
  const proof = 'synthetic-caller-owned-lease-proof';
  const body = { proof: { token: proof, generation: 2 } };
  const result = await cli(['api', 'request', 'POST', '/projects/project/edit-leases/timeline/track', '--data', '-'], {
    sessionFile, input: Readable.from([JSON.stringify(body)]),
    fetchImpl: async () => Response.json(body),
  });
  assert.equal(result.exit, 0);
  assert.equal(result.body.data.proof.token, proof);
});

test('actual MCP invocation accepts the legacy invitation contract and hides its token echo', async () => {
  let attempts = 0;
  const proof = 'synthetic-mcp-lease-proof';
  const client = createClient({ baseUrl, token: '', fetchImpl: async (url, init) => {
    attempts++;
    if (url.pathname.endsWith('/invitations/accept')) {
      assert.deepEqual(JSON.parse(init.body), request(legacyPassword, 'existing'));
      return Response.json({ workspace: { id: workspaceId }, echo: `${legacyPassword}/${inviteToken}`, token: inviteToken });
    }
    assert.equal(url.pathname, '/api/v1/projects/project/edit-leases/timeline/track');
    return Response.json({ proof: { token: proof, generation: 2 } });
  } });
  const input = new PassThrough(), pending = new Map();
  const output = new Writable({ write(chunk, _encoding, done) {
    const reply = JSON.parse(chunk.toString()); pending.get(reply.id)?.(reply); pending.delete(reply.id); done();
  } });
  const serving = serveMcp({ client, input, output });
  const send = message => new Promise(resolve => { pending.set(message.id, resolve); input.write(JSON.stringify(message)+'\n'); });
  try {
    await send({ jsonrpc: '2.0', id: 1, method: 'initialize', params: { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'legacy-fixture', version: '1' } } });
    input.write(JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' })+'\n');
    const accepted = await send({ jsonrpc: '2.0', id: 2, method: 'tools/call', params: { name: 'orafo_call', arguments: { operationId: operation.operationId, body: request(legacyPassword, 'existing') } } });
    assert.equal(accepted.result.isError, undefined);
    assert.equal(accepted.result.structuredContent.workspace.id, workspaceId);
    assert.ok(!JSON.stringify(accepted).includes(inviteToken), 'MCP invitation token must not be visible');
    assert.ok(!JSON.stringify(accepted).includes(legacyPassword));
    const leased = await send({ jsonrpc: '2.0', id: 3, method: 'tools/call', params: { name: 'orafo_request', arguments: { method: 'POST', path: '/projects/project/edit-leases/timeline/track', body: { proof: { token: proof, generation: 2 } } } } });
    assert.equal(leased.result.structuredContent.proof.token, proof);
    assert.equal(attempts, 2);
  } finally { input.end(); await serving; }
});

const bytePasswordCases = [
  ['ascii-one', 'x'], ['ascii-nine', 'a'.repeat(9)], ['ascii-ten', 'a'.repeat(10)],
  ['ascii-72', 'a'.repeat(72)], ['ascii-73', 'a'.repeat(73)],
  ['chinese-one', '密'], ['chinese-nine-bytes', '密'.repeat(3)], ['chinese-twelve-bytes', '密'.repeat(4)],
  ['chinese-72-bytes', '密'.repeat(24)], ['chinese-75-bytes', '密'.repeat(25)],
  ['emoji-four-bytes', '🔑'], ['emoji-eight-bytes', '🔑'.repeat(2)], ['emoji-ten-bytes', '🔑'.repeat(2) + 'aa'],
  ['emoji-72-bytes', '🔑'.repeat(18)], ['emoji-73-bytes', '🔑'.repeat(18) + 'a'],
  ['decomposed-72-bytes', 'e\u0301'.repeat(24)], ['empty', ''], ['null', null], ['number', 72],
];
const passwordVariants = [
  { label: 'login', operationId: 'post.auth.login', minimum: 1, body: password => ({ name: 'byte-fixture-user', password }) },
  ...['register', 'setup'].map(action => ({ label: action, operationId: `post.auth.${action}`, minimum: 10, body: password => ({ name: 'byte-fixture-user', password }) })),
  ...['existing', 'new', undefined].map(mode => ({ label: `invitation-${mode ?? 'omitted'}`, operationId: operation.operationId, minimum: mode === 'existing' ? 1 : 10, body: password => request(password, mode) })),
  { label: 'contact-code', operationId: 'post.auth.contacts.code', minimum: 1, body: password => ({ method: 'email', address: 'byte-fixture@example.invalid', password }) },
  { label: 'contact-remove', operationId: 'post.auth.contacts.by-method.remove', minimum: 1, pathParameters: { method: 'email' }, body: password => ({ password }) },
];
const acceptedBytePassword = (value, minimum) => typeof value === 'string' && Buffer.byteLength(value, 'utf8') >= minimum && Buffer.byteLength(value, 'utf8') <= 72;
function assertNoCredentialOutput(output, password) {
  assert.equal(output.includes(inviteToken), false, 'invitation credential must remain redacted');
  if (typeof password === 'string' && password.length >= 8) assert.equal(output.includes(password), false, 'password must remain redacted');
}

test('all six password contracts preserve byte boundaries, explicit modes and original request values', () => {
  for (const variant of passwordVariants) for (const [label, password] of bytePasswordCases) {
    const body = variant.body(password), original = structuredClone(body);
    const run = () => prepareOperationRequest(variant.operationId, { body, pathParameters: variant.pathParameters });
    if (acceptedBytePassword(password, variant.minimum)) assert.doesNotThrow(run, `${variant.label}: ${label}`);
    else assert.throws(run, error => error.code === 'contract_violation', `${variant.label}: ${label}`);
    assert.deepEqual(body, original);
  }
});

test('official CLI byte-bound previews and rejected credentials make zero HTTP attempts and hide secrets', async t => {
  const sessionFile = join(await directory(t), 'absent-session.json');
  let attempts = 0;
  const fetchImpl = async () => { attempts++; throw Error('unexpected fixture dispatch'); };
  for (const variant of passwordVariants) for (const [label, password] of bytePasswordCases) {
    const accepted = acceptedBytePassword(password, variant.minimum);
    const args = ['api', 'call', variant.operationId, '--data', '-'];
    if (variant.pathParameters) args.push('--path', 'method=email');
    if (accepted) args.push('--dry-run');
    const body = variant.body(password), original = structuredClone(body);
    const result = await cli(args, { sessionFile, input: Readable.from([JSON.stringify(body)]), fetchImpl });
    assert.equal(result.exit, accepted ? 0 : 2, `${variant.label}: ${label}`);
    if (accepted) { assert.equal(result.body.data.dryRun, true); assert.equal(result.body.data.request.body.password, '[REDACTED]'); }
    else assert.equal(result.body.error.code, 'contract_violation');
    assertNoCredentialOutput(result.out + result.err, password); assert.deepEqual(body, original);
  }
  assert.equal(attempts, 0);
});

test('official MCP byte-bound previews and rejected credentials make zero HTTP attempts and hide secrets', async () => {
  let attempts = 0, id = 0;
  const client = createClient({ baseUrl, token: '', fetchImpl: async () => { attempts++; throw Error('unexpected fixture dispatch'); } });
  const input = new PassThrough(), pending = new Map();
  const output = new Writable({ write(chunk, _encoding, done) { const reply = JSON.parse(chunk.toString()); pending.get(reply.id)?.(reply); pending.delete(reply.id); done(); } });
  const serving = serveMcp({ client, input, output });
  const send = (method, params) => new Promise(resolve => { const requestId = ++id; pending.set(requestId, resolve); input.write(JSON.stringify({ jsonrpc: '2.0', id: requestId, method, params }) + '\n'); });
  try {
    await send('initialize', { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'utf8-byte-fixture', version: '1' } });
    input.write(JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' }) + '\n');
    for (const variant of passwordVariants) for (const [label, password] of bytePasswordCases) {
      const accepted = acceptedBytePassword(password, variant.minimum), body = variant.body(password), original = structuredClone(body);
      const args = { operationId: variant.operationId, body, ...(variant.pathParameters ? { pathParameters: variant.pathParameters } : {}), ...(accepted ? { dryRun: true } : {}) };
      const reply = await send('tools/call', { name: 'orafo_call', arguments: args });
      assert.equal(reply.error, undefined);
      if (accepted) { assert.equal(reply.result.isError, undefined, `${variant.label}: ${label}`); assert.equal(reply.result.structuredContent.dryRun, true); assert.equal(reply.result.structuredContent.request.body.password, '[REDACTED]'); }
      else { assert.equal(reply.result.isError, true, `${variant.label}: ${label}`); assert.equal(reply.result.structuredContent.code, 'contract_violation'); }
      assertNoCredentialOutput(JSON.stringify(reply), password); assert.deepEqual(body, original);
    }
    assert.equal(attempts, 0);
  } finally { input.end(); await serving; }
});
