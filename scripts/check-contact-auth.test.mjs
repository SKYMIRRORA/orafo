import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import http from 'node:http';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import test from 'node:test';
import { checkContactAuth, ContactAuthCheckError, parseArguments } from './check-contact-auth.mjs';

const exec = promisify(execFile);
const command = fileURLToPath(new URL('./check-contact-auth.mjs', import.meta.url));
const flags = { password: true, email: false, phone: false };
const secret = 'private-contact@example.test +8613800138000 synthetic-cookie-secret';
const matches = (code, endpoint, status) => error => {
  assert.ok(error instanceof ContactAuthCheckError);
  assert.equal(error.code, code); assert.equal(error.path, endpoint); assert.equal(error.status, status);
  assert.ok(!JSON.stringify({ ...error, message: error.message }).includes(secret));
  return true;
};

function json(res, status, value) {
  res.writeHead(status, { 'Content-Type': 'application/json' }); res.end(JSON.stringify(value));
}

async function fixture(t, handler) {
  const calls = [];
  const server = http.createServer((req, res) => {
    calls.push({ method: req.method, path: req.url, cookie: req.headers.cookie, authorization: req.headers.authorization });
    handler(req, res);
  });
  await new Promise((resolve, reject) => { server.once('error', reject); server.listen(0, '127.0.0.1', resolve); });
  t.after(() => new Promise(resolve => { server.closeAllConnections(); server.close(resolve); }));
  return { baseUrl: `http://127.0.0.1:${server.address().port}/api/v1`, calls };
}

function onlyAnonymousGets(calls, paths) {
  assert.deepEqual(calls.map(({ method, path }) => ({ method, path })), paths.map(path => ({ method: 'GET', path })));
  for (const call of calls) { assert.equal(call.cookie, undefined); assert.equal(call.authorization, undefined); }
}

test('health 200 cannot hide an old API with missing contact-auth routes', async t => {
  const f = await fixture(t, (req, res) => req.url === '/health/version'
    ? json(res, 200, { migration: 'available', commit: 'abcdef1234567' })
    : json(res, 404, { code: 'not_found', message: secret }));
  assert.equal((await fetch(new URL('/health/version', f.baseUrl))).status, 200);
  await assert.rejects(checkContactAuth({ baseUrl: f.baseUrl }), matches('UNEXPECTED_STATUS', '/auth/methods', 404));
  onlyAnonymousGets(f.calls, ['/health/version', '/api/v1/auth/methods']);
});

test('default-disabled methods and anonymous contacts 401 pass without claiming authenticated verification', async t => {
  const f = await fixture(t, (req, res) => req.url.endsWith('/methods')
    ? json(res, 200, { ...flags, ignoredPrivateField: secret }) : json(res, 401, { code: 'unauthenticated', message: secret }));
  const result = await checkContactAuth({ baseUrl: f.baseUrl + '/', expectDisabled: true });
  assert.deepEqual(result, {
    methods: { path: '/auth/methods', status: 200, ...flags }, contacts: { path: '/auth/contacts', status: 401 },
    authenticatedContacts: 'not_checked', codeSending: 'not_checked',
  });
  assert.ok(!JSON.stringify(result).includes(secret));
  onlyAnonymousGets(f.calls, ['/api/v1/auth/methods', '/api/v1/auth/contacts']);
});

test('enabled sites remain valid unless the caller explicitly requires both channels disabled', async t => {
  const f = await fixture(t, (req, res) => req.url.endsWith('/methods') ? json(res, 200, { ...flags, email: true }) : json(res, 401, {}));
  assert.equal((await checkContactAuth({ baseUrl: f.baseUrl })).methods.email, true);
  await assert.rejects(checkContactAuth({ baseUrl: f.baseUrl, expectDisabled: true }), matches('METHODS_ENABLED', '/auth/methods', 200));
  onlyAnonymousGets(f.calls, ['/api/v1/auth/methods', '/api/v1/auth/contacts', '/api/v1/auth/methods']);
});

test('methods DTO requires actual booleans and password true', async t => {
  for (const value of [null, [], {}, { ...flags, password: false }, { ...flags, password: 'true' }, { ...flags, email: 'false' }, { ...flags, phone: null }]) {
    await t.test(JSON.stringify(value), async sub => {
      const f = await fixture(sub, (_req, res) => json(res, 200, value));
      await assert.rejects(checkContactAuth({ baseUrl: f.baseUrl }), matches('INVALID_METHODS', '/auth/methods', 200));
      onlyAnonymousGets(f.calls, ['/api/v1/auth/methods']);
    });
  }
});

test('malformed JSON is rejected with a fixed safe error', async t => {
  const f = await fixture(t, (_req, res) => { res.writeHead(200); res.end(secret); });
  await assert.rejects(checkContactAuth({ baseUrl: f.baseUrl }), matches('INVALID_METHODS', '/auth/methods', 200));
  onlyAnonymousGets(f.calls, ['/api/v1/auth/methods']);
});

for (const status of [404, 200]) {
  test(`anonymous contacts ${status} is rejected and its sensitive body never enters errors or CLI output`, async t => {
    const f = await fixture(t, (req, res) => req.url.endsWith('/methods') ? json(res, 200, flags) : json(res, status, { items: [secret], message: secret }));
    await assert.rejects(checkContactAuth({ baseUrl: f.baseUrl }), matches('UNEXPECTED_STATUS', '/auth/contacts', status));
    await assert.rejects(exec(process.execPath, [command, '--base-url', f.baseUrl], { windowsHide: true }), error => {
      assert.equal(error.code, 1); assert.equal(error.stdout, '');
      assert.ok(error.stderr.includes(`/auth/contacts; status: ${status}`)); assert.ok(!error.stderr.includes(secret)); return true;
    });
    onlyAnonymousGets(f.calls, ['/api/v1/auth/methods', '/api/v1/auth/contacts', '/api/v1/auth/methods', '/api/v1/auth/contacts']);
  });
}

test('redirects are not followed for either endpoint', async t => {
  for (const endpoint of ['/methods', '/contacts']) {
    await t.test(endpoint, async sub => {
      const f = await fixture(sub, (req, res) => {
        if (req.url.endsWith(endpoint)) { res.writeHead(302, { Location: '/sensitive-target?secret=' + encodeURIComponent(secret) }); res.end(); }
        else json(res, 200, flags);
      });
      await assert.rejects(checkContactAuth({ baseUrl: f.baseUrl }), matches('UNEXPECTED_STATUS', '/auth' + endpoint, 302));
      onlyAnonymousGets(f.calls, endpoint === '/methods' ? ['/api/v1/auth/methods'] : ['/api/v1/auth/methods', '/api/v1/auth/contacts']);
    });
  }
});

test('a stalled response body is cancelled within the explicit timeout', async t => {
  const f = await fixture(t, (_req, res) => { res.writeHead(200, { 'Content-Type': 'application/json' }); res.flushHeaders(); res.write('{'); });
  await assert.rejects(checkContactAuth({ baseUrl: f.baseUrl, timeoutMs: 100 }), matches('REQUEST_TIMEOUT', '/auth/methods', 200));
  onlyAnonymousGets(f.calls, ['/api/v1/auth/methods']);
});

test('both declared and streamed oversized responses are bounded', async t => {
  for (const declared of [true, false]) {
    await t.test(String(declared), async sub => {
      const f = await fixture(sub, (_req, res) => {
        res.writeHead(200, declared ? { 'Content-Length': 20 * 1024 } : {}); res.end('x'.repeat(20 * 1024));
      });
      await assert.rejects(checkContactAuth({ baseUrl: f.baseUrl }), matches('RESPONSE_TOO_LARGE', '/auth/methods', 200));
      onlyAnonymousGets(f.calls, ['/api/v1/auth/methods']);
    });
  }
});

test('CLI has an explicit URL, optional disabled expectation, and safe successful output', async t => {
  const f = await fixture(t, (req, res) => req.url.endsWith('/methods') ? json(res, 200, flags) : json(res, 401, { message: secret }));
  const result = await exec(process.execPath, [command, '--base-url', f.baseUrl, '--expect-disabled'], { windowsHide: true });
  assert.equal(result.stderr, ''); assert.equal(JSON.parse(result.stdout).authenticatedContacts, 'not_checked'); assert.ok(!result.stdout.includes(secret));
  onlyAnonymousGets(f.calls, ['/api/v1/auth/methods', '/api/v1/auth/contacts']);
  assert.deepEqual(parseArguments(['--expect-disabled', '--base-url', f.baseUrl]), { baseUrl: f.baseUrl, expectDisabled: true });
  for (const argv of [[], ['--base-url'], ['--base-url', f.baseUrl, '--unknown'], ['--base-url', f.baseUrl, '--expect-disabled', '--expect-disabled']]) {
    assert.throws(() => parseArguments(argv), matches('INVALID_ARGUMENTS', '/api/v1', null));
  }
});

test('credentials, query, fragment and wrong API roots are rejected before any HTTP request', async t => {
  const f = await fixture(t, (_req, res) => json(res, 200, flags));
  const origin = new URL(f.baseUrl).origin;
  for (const baseUrl of [f.baseUrl + '?private=' + secret, f.baseUrl + '?', f.baseUrl + '#', f.baseUrl + '#private', origin.replace('://', '://user:synthetic-secret@') + '/api/v1', origin + '/wrong', 'file:///api/v1']) {
    await assert.rejects(checkContactAuth({ baseUrl }), error => {
      assert.equal(error.code, 'INVALID_BASE_URL'); assert.ok(!error.message.includes(secret)); assert.ok(!error.message.includes('synthetic-secret')); return true;
    });
  }
  assert.deepEqual(f.calls, []);
});
