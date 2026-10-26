import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { setTimeout as delay } from 'node:timers/promises';
import { createClient, normalizeBase } from '../src/client.mjs';

async function fixture(t, handler, config = {}) {
  const calls = [];
  const server = createServer((req, res) => { calls.push({ method: req.method, url: req.url, headers: req.headers }); handler(req, res); });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise(resolve => { server.closeAllConnections(); server.close(resolve); }));
  const baseUrl = `http://127.0.0.1:${server.address().port}`;
  return { calls, baseUrl, client: createClient({ baseUrl, token: 'private-token', ...config }) };
}
const start = res => res.writeHead(200, { 'content-type': 'text/event-stream; charset=utf-8' });
const stream = (maxEvents = 10, durationMs = 1000) => ({ eventStream: { maxEvents, durationMs } });

test('SSE decodes split UTF-8/BOM, CRLF and CR, multiline data, comments, retry and id reset', async t => {
  const wire = Buffer.from('\ufeff: connected\r\nretry: 250\r\nid: 9007199254740993\r\nevent: change\r\ndata: {"text":\r\ndata: "中文"}\r\n\r\nid:\r\ndata: one\rdata: two\r\r');
  const f = await fixture(t, (req, res) => {
    start(res);
    (async () => { for (const byte of wire) { if (res.destroyed) return; res.write(Buffer.from([byte])); await new Promise(resolve => setImmediate(resolve)); } })().catch(error => res.destroy(error));
  });
  const out = await f.client.request('GET', '/events', stream(2));
  assert.deepEqual(out.events, [{ event: 'change', id: '9007199254740993', data: { text: '中文' } }, { event: 'message', id: '', data: 'one\ntwo' }]);
  assert.equal(out.retryMs, 250); assert.equal(out.lastEventId, '');
  assert.equal(out.stopReason, 'event-limit'); assert.equal(out.continuation.cursor, null);
  assert.equal(out.coverage.completeHistory, false); assert.equal(f.calls[0].headers.accept, 'text/event-stream');
});

test('SSE empty data dispatches, empty blocks do not, NUL ids and invalid retry are ignored', async t => {
  const f = await fixture(t, (req, res) => { start(res); res.end('id: 3\n\n: ignored\nretry: nonsense\nid: bad\0id\ndata:\n\n'); });
  const out = await f.client.request('GET', '/events', stream());
  assert.deepEqual(out.events, [{ event: 'message', id: '3', data: '' }]);
  assert.equal(out.lastEventId, '3'); assert.equal(out.retryMs, undefined); assert.equal(out.stopReason, 'eof');
});

test('EOF discards an incomplete event and retains only the last committed cursor', async t => {
  const f = await fixture(t, (req, res) => { start(res); res.end('id: 7\ndata: complete\n\nid: 8\ndata: incomplete'); });
  const out = await f.client.request('GET', '/events', stream());
  assert.equal(out.events.length, 1); assert.equal(out.lastEventId, '7');
  assert.equal(out.coverage.completeHistory, false); assert.equal(out.continuation.automaticReconnect, false);
});

test('an endless heartbeat stream ends normally at the declared window and closes its reader', async t => {
  let closed = false;
  const f = await fixture(t, (req, res) => {
    start(res); res.write(': hello\n\n');
    const heartbeat = setInterval(() => res.write(': beat\n\n'), 10);
    res.once('close', () => { clearInterval(heartbeat); closed = true; });
  }, { timeoutMs: 20 });
  // The ordinary transport deadline retains its bounded header budget plus the
  // explicit event window instead of racing and failing an intentional read.
  const out = await f.client.request('GET', '/events', stream(100, 60));
  assert.equal(out.stopReason, 'time-limit'); assert.deepEqual(out.events, []);
  await delay(15); assert.equal(closed, true); assert.equal(f.calls.length, 1);
});

test('event count limit closes a never-ending stream without requesting a retry', async t => {
  const f = await fixture(t, (req, res) => { start(res); res.write('id: 1\ndata: first\n\nid: 2\ndata: second\n\nid: 3\ndata: third\n\n'); });
  const out = await f.client.request('GET', '/events', stream(2));
  assert.deepEqual(out.events.map(event => event.id), ['1', '2']); assert.equal(out.lastEventId, '2'); assert.equal(f.calls.length, 1);
});

test('SSE byte limits include comments and incomplete frames', async t => {
  const f = await fixture(t, (req, res) => { start(res); res.write(`:${'x'.repeat(200)}\n\n`); }, { maxResponseBytes: 64 });
  await assert.rejects(f.client.request('GET', '/events', stream()), error => error.code === 'response_too_large');
  assert.equal(f.calls.length, 1);
});

test('external cancellation is an error and never a successful empty bounded history', async t => {
  const f = await fixture(t, (req, res) => { start(res); res.write(': hello\n\n'); });
  await assert.rejects(f.client.request('GET', '/events', { ...stream(), signal: AbortSignal.timeout(40) }), error => error.code === 'request_cancelled');
  assert.deepEqual(f.calls.map(call => call.method), ['GET']);
});

for (const bytes of [Buffer.from([0xff]), Buffer.from('data: '), Buffer.from('data: 9007199254740993\n\n')]) test(`invalid completed UTF-8 or unsafe JSON number is not accepted (${bytes.toString('hex').slice(0, 18)})`, async t => {
  const payload = bytes.toString() === 'data: ' ? Buffer.concat([bytes, Buffer.from([0xe4, 0xb8])]) : bytes;
  const f = await fixture(t, (req, res) => { start(res); res.end(payload); });
  await assert.rejects(f.client.request('GET', '/events', stream()), error => error.code === 'bad_response');
});

test('a JSON control response is refused as a successful SSE read', async t => {
  const f = await fixture(t, (req, res) => { res.writeHead(200, { 'content-type': 'application/json' }); res.end('{}'); });
  await assert.rejects(f.client.request('GET', '/events', stream()), error => error.code === 'unexpected_content_type');
});

test('SSE without explicit bounds is rejected immediately rather than hanging or exporting an endless file', async t => {
  const f = await fixture(t, (req, res) => { start(res); res.write(': no EOF\n\n'); });
  await assert.rejects(f.client.request('GET', '/events'), error => error.code === 'event_stream_options_required');
  assert.equal(f.calls.length, 1);
});

test('declared event-stream bytes over the response limit fail before waiting for its body', async t => {
  const f = await fixture(t, (req, res) => { res.writeHead(200, { 'content-type': 'text/event-stream', 'content-length': '99999' }); res.write(': hello\n\n'); }, { maxResponseBytes: 64 });
  await assert.rejects(f.client.request('GET', '/events', stream()), error => error.code === 'response_too_large');
});

test('HTTP permission failures preserve the original structured error', async t => {
  const f = await fixture(t, (req, res) => { res.writeHead(403, { 'content-type': 'application/json' }); res.end('{"error":{"code":"forbidden","message":"Revoked"}}'); });
  await assert.rejects(f.client.request('GET', '/events', stream()), error => error.code === 'forbidden' && error.status === 403);
});

test('SSE reuses bearer/cookie origin filtering, exact Last-Event-ID, and secret redaction', async t => {
  const f = await fixture(t, (req, res) => { start(res); res.end('id: 9007199254740993\ndata: {"password":"private-response-secret","echo":"private-token"}\n\n'); });
  const out = await f.client.request('GET', '/events', { ...stream(), headers: { 'Last-Event-ID': '9007199254740992' } });
  assert.equal(f.calls[0].headers.authorization, 'Bearer private-token');
  assert.equal(f.calls[0].headers['last-event-id'], '9007199254740992');
  assert.equal(out.events[0].data.password, '[REDACTED]'); assert.equal(out.events[0].data.echo, '[REDACTED]');
  const session = { base: normalizeBase(f.baseUrl), cookie: 'orafo_session=session-value', csrfToken: 'csrf-value' };
  await createClient({ baseUrl: f.baseUrl, token: '', session }).request('GET', '/events', stream());
  assert.equal(f.calls[1].headers.cookie, session.cookie); assert.equal(f.calls[1].headers['x-csrf-token'], undefined);
  await createClient({ baseUrl: f.baseUrl, token: '', session: { ...session, base: 'https://elsewhere.test/api/v1' } }).request('GET', '/events', stream());
  assert.equal(f.calls[2].headers.cookie, undefined);
});

test('SSE redirects are never followed to another origin', async t => {
  const f = await fixture(t, (req, res) => { res.writeHead(302, { location: 'https://elsewhere.test/events' }); res.end(); });
  await assert.rejects(f.client.request('GET', '/events', stream()), error => error.code === 'http_302');
  assert.equal(f.calls.length, 1);
});

test('malformed options and non-GET, output, raw and body conflicts fail before dispatch', async () => {
  let calls = 0;
  const client = createClient({ baseUrl: 'http://127.0.0.1:8790', fetchImpl: () => { calls++; throw new Error('no dispatch'); } });
  for (const options of [null, [], { maxEvents: 0 }, { maxEvents: 1001 }, { durationMs: 0 }, { durationMs: 60001 }, { durationMs: '1' }, { unknown: 1 }]) await assert.rejects(client.request('GET', '/events', { eventStream: options }), error => error.code === 'invalid_argument');
  for (const options of [{ output: 'output.sse' }, { raw: true }, { body: {} }, { rawBody: Buffer.from('a') }, { form: new FormData() }, { contentType: 'text/plain' }]) await assert.rejects(client.request('GET', '/events', { ...stream(), ...options }), error => error.code === 'invalid_argument');
  await assert.rejects(client.request('POST', '/events', stream()), error => error.code === 'invalid_argument');
  const preview = await client.request('GET', '/events', { eventStream: {}, dryRun: true });
  assert.deepEqual(preview.request.eventStream, { maxEvents: 100, durationMs: 1000 }); assert.equal(calls, 0);
});
