import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { createHash, randomBytes, randomUUID } from 'node:crypto';
import { closeSync, copyFileSync, existsSync, mkdirSync, openSync, readFileSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { readLocalEnv } from './init-local-env.mjs';
import { sandboxServiceTestEnv, sandboxTestConfig } from './sandbox-test-env.mjs';

// Explicitly opt in with --live. The real TEXT key exists only in this Node
// process; API/worker receive an unrelated one-use local proxy credential.
// This script never initializes or rewrites .env.local or another service.
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const LIMITS = Object.freeze({ calls: 8, durationMs: 120_000, outputTokens: 4096, requestBytes: 192 * 1024, responseBytes: 1024 * 1024 });
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const hash = bytes => createHash('sha256').update(bytes).digest('hex');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
const checked = (command, args, options = {}) => {
  const r = spawnSync(command, args, { cwd: root, encoding: 'utf8', windowsHide: true, ...options });
  if (r.status !== 0) throw new Error(`${path.basename(command)} ${args[0]} failed; private diagnostics excluded`);
  return r.stdout.trim();
};
async function boundedBody(stream, maximum) {
  const chunks = []; let size = 0;
  for await (const chunk of stream) {
    size += chunk.length;
    if (size > maximum) throw new Error('BODY_LIMIT');
    chunks.push(chunk);
  }
  return Buffer.concat(chunks);
}
const toolSummary = message => (message?.tool_calls ?? []).map(call => {
  let args; try { args = JSON.parse(call.function?.arguments ?? '{}'); } catch { args = null; }
  return { id: call.id, name: call.function?.name, runId: args?.runId, assetIds: Array.isArray(args?.assetIds) ? args.assetIds : undefined };
});
async function textProxy({ endpoint, key, model, send = fetch, clock = Date.now, limits = LIMITS }) {
  const credential = randomBytes(32).toString('hex'), calls = [], rejected = [], seen = new Set(), controller = new AbortController();
  let deadline = 0, enabled = true, timer;
  const server = createServer(async (req, res) => {
    const reject = (status, code) => { rejected.push({ status, code }); res.writeHead(status, { 'Content-Type': 'application/json' }); res.end(JSON.stringify({ error: { code, message: 'Bounded live TEXT request rejected locally; not dispatched' } })); };
    try {
      if (req.method !== 'POST' || req.url !== '/v1/chat/completions' || req.headers.authorization !== `Bearer ${credential}`) return reject(403, 'LOCAL_PROXY_DENIED');
      if (!enabled || !deadline || clock() >= deadline || calls.length >= limits.calls) return reject(429, 'LIVE_TEXT_BUDGET_EXHAUSTED');
      const body = JSON.parse((await boundedBody(req, limits.requestBytes)).toString('utf8'));
      const operationId = req.headers['x-client-request-id'];
      if (typeof operationId !== 'string' || !operationId || seen.has(operationId)) return reject(409, 'NO_AUTOMATIC_REPLAY');
      if (body.model !== model || body.stream !== false || !Array.isArray(body.messages) || body.thinking?.type !== 'disabled' || body.tool_choice && body.tool_choice !== 'auto') return reject(400, 'TEXT_REQUEST_SCOPE_MISMATCH');
      const requestedTokens = body.max_tokens ?? body.max_completion_tokens;
      if (!Number.isSafeInteger(requestedTokens) || requestedTokens < 1 || requestedTokens > limits.outputTokens) return reject(400, 'TEXT_OUTPUT_LIMIT');
      // Normalize only the token parameter to the existing MiniMax protocol;
      // messages, tool definitions and the real model choice pass unchanged.
      delete body.max_completion_tokens; body.max_tokens = requestedTokens;
      seen.add(operationId);
      const call = { operationId, dispatchedAt: new Date(clock()).toISOString(), requestedOutputTokens: requestedTokens,
        messageRoles: body.messages.map(m => m.role), availableTools: (body.tools ?? []).map(t => t.function?.name),
        toolReplies: body.messages.filter(m => m.role === 'tool').map(m => {
          let v = {}; try { v = JSON.parse(m.content); } catch { /* no arbitrary content in evidence */ }
          return { toolCallId: m.tool_call_id, runId: v.runId, operationId: v.operationId, state: v.state,
            ready: v.ready, supportedMeasurements: v.supportedMeasurements, unsupportedAnalyses: v.unsupportedAnalyses,
            report: v.report, resource: v.resource, visibleAssets: Array.isArray(v.assets) ? v.assets.length : undefined };
        }) };
      calls.push(call); // Count BEFORE fetch, including unknown network outcomes.
      try {
        const response = await send(endpoint, { method: 'POST', redirect: 'manual', headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${key}`, 'X-Client-Request-Id': operationId }, body: JSON.stringify(body), signal: controller.signal });
        const bytes = await boundedBody(response.body, limits.responseBytes);
        call.httpStatus = response.status; call.responseSHA256 = hash(bytes);
        let result; try { result = JSON.parse(bytes); } catch { /* raw failures never emitted */ }
        call.providerRequestId = String(result?.id ?? response.headers.get('x-request-id') ?? '').slice(0, 160);
        call.finishReason = result?.choices?.[0]?.finish_reason;
        call.usage = result?.usage ? { promptTokens: result.usage.prompt_tokens, completionTokens: result.usage.completion_tokens, totalTokens: result.usage.total_tokens } : undefined;
        call.selectedTools = toolSummary(result?.choices?.[0]?.message);
        call.assistantText = typeof result?.choices?.[0]?.message?.content === 'string' ? result.choices[0].message.content.slice(0, 12_000) : undefined;
        // Never follow provider redirects or expose its arbitrary error body.
        if (response.status >= 300 && response.status < 400) return reject(502, 'PROVIDER_REDIRECT_REJECTED');
        res.writeHead(response.status, { 'Content-Type': 'application/json' }); res.end(bytes);
      } catch {
        call.outcome = 'unknown_no_retry';
        reject(502, 'TEXT_NETWORK_OUTCOME_UNKNOWN');
      } finally { call.finishedAt = new Date(clock()).toISOString(); }
    } catch { reject(400, 'INVALID_BOUNDED_TEXT_REQUEST'); }
  });
  server.requestTimeout = 15_000;
  await new Promise((resolve, reject) => { server.once('error', reject); server.listen(0, '127.0.0.1', resolve); });
  return { url: `http://127.0.0.1:${server.address().port}/v1/chat/completions`, credential, calls, rejected,
    arm() { if (deadline) throw new Error('Live model window already armed'); deadline = clock() + limits.durationMs; timer = setTimeout(() => { enabled = false; controller.abort(); }, limits.durationMs); return deadline; },
    disable() { enabled = false; controller.abort(); clearTimeout(timer); },
    async close() { this.disable(); server.closeAllConnections(); await new Promise(resolve => server.close(resolve)); } };
}
function existingTextConfiguration() {
  if (process.env.NODE_TLS_REJECT_UNAUTHORIZED === '0') throw new Error('SKIP: insecure Node TLS override present; no request sent');
  if (!existsSync(path.join(root, 'backend/.env.local'))) throw new Error('SKIP: existing local TEXT configuration absent; no request sent');
  const local = readLocalEnv();
  let endpoint; try { endpoint = new URL(local.ORAFO_TEXT_ENDPOINT); } catch { throw new Error('SKIP: existing TEXT endpoint absent; no request sent'); }
  const hosts = ['api.minimaxi.com', 'api.minimax.cn', 'api.minimax.io'];
  if (endpoint.protocol !== 'https:' || !hosts.includes(endpoint.hostname) || endpoint.port || endpoint.username || endpoint.password || endpoint.search || endpoint.hash || endpoint.pathname !== '/v1/chat/completions' || local.ORAFO_TEXT_MODEL !== 'MiniMax-M3' || !local.ORAFO_TEXT_API_KEY) throw new Error('SKIP: existing MiniMax HTTPS TEXT hostname/model/path does not match the verified channel; no request sent');
  return { endpoint: endpoint.href, key: local.ORAFO_TEXT_API_KEY, model: local.ORAFO_TEXT_MODEL, hostname: endpoint.hostname };
}
async function selfTest() {
  let actual = 0, now = 1000;
  const p = await textProxy({ endpoint: 'https://not-contacted.invalid/v1/chat/completions', key: 'test-not-real', model: 'MiniMax-M3', clock: () => now, send: async (_url, opts) => {
    actual++; assert.equal(JSON.parse(opts.body).max_tokens, 64); assert.equal(opts.redirect, 'manual');
    return new Response(JSON.stringify({ id: `fake-${actual}`, choices: [{ finish_reason: 'stop', message: { content: 'offline guard test' } }] }), { status: 200 });
  } });
  try {
    p.arm();
    const request = (id, changes = {}) => fetch(p.url, { method: 'POST', headers: { Authorization: `Bearer ${p.credential}`, 'X-Client-Request-Id': id }, body: JSON.stringify({ model: 'MiniMax-M3', stream: false, thinking: { type: 'disabled' }, max_tokens: 64, messages: [{ role: 'user', content: 'offline' }], ...changes }) });
    assert.equal((await request('wrong-model', { model: 'image-01' })).status, 400);
    assert.equal((await request('excess-tokens', { max_tokens: 4097 })).status, 400);
    assert.equal((await request('forced', { tool_choice: 'required' })).status, 400);
    assert.equal((await request('one')).status, 200); assert.equal((await request('one')).status, 409);
    for (let n = 2; n <= 8; n++) assert.equal((await request(String(n))).status, 200);
    assert.equal((await request('nine')).status, 429); assert.equal(actual, 8);
    now += LIMITS.durationMs + 1; assert.equal((await request('late')).status, 429); assert.equal(actual, 8);
  } finally { await p.close(); }
  // Check time independently of call capacity: removing the deadline guard must
  // fail this test even while all eight request slots remain available.
  let expiredCalls = 0;
  const expired = await textProxy({ endpoint: 'https://not-contacted.invalid', key: 'test-not-real', model: 'MiniMax-M3', clock: () => now,
    send: async () => { expiredCalls++; return new Response('{}'); } });
  try {
    expired.arm(); now += LIMITS.durationMs + 1;
    const response = await fetch(expired.url, { method: 'POST', headers: { Authorization: `Bearer ${expired.credential}`, 'X-Client-Request-Id': 'expired-with-free-slots' }, body: JSON.stringify({ model: 'MiniMax-M3', stream: false, thinking: { type: 'disabled' }, max_tokens: 64, messages: [] }) });
    assert.equal(response.status, 429); assert.equal(expiredCalls, 0); assert.equal(expired.calls.length, 0);
  } finally { await expired.close(); }
  console.log('Live TEXT guards passed: model/scope/token/replay/eight-call/independent-deadline; zero external requests');
}
async function live() {
  const cfg = existingTextConfiguration(); // All validation precedes external requests/service mutations.
  const identity = `${Date.now()}-${randomBytes(3).toString('hex')}`, database = `sandbox_live_text_${identity.replaceAll('-', '_')}`;
  const namespace = `orafo-sandbox-live-text-${identity}`, directory = path.join(root, '.local/sandbox-live-text-20261018', identity), evidence = path.join(root, 'evidence/sandbox-integration-20261018/live-text');
  mkdirSync(directory, { recursive: true }); mkdirSync(evidence, { recursive: true });
  const summary = { startedAt: new Date().toISOString(), status: 'running', identity, database, namespace, limits: LIMITS, syntheticMedia: true,
    realModel: { provider: 'MiniMax', hostname: cfg.hostname, model: cfg.model, thinking: 'disabled', credentialsPersisted: false }, checks: [], requests: [], children: [] };
  let proxy, apiPort, cookie = '', csrf = '', phase = 'prepare isolated services', liveDeadline = Infinity;
  const children = [], runIds = new Set(), discussionRunIds = [];
  const db = sql => JSON.parse(checked('docker', ['exec', sandboxTestConfig.container, 'psql', '-U', 'sandbox_test', '-d', database, '-At', '-c', sql]));
  const proof = project => {
    assert.match(project, uuid);
    // Private discussion Runs intentionally have no runtime_runs.project_id.
    // Bind the count to this exact original parent, never its project column.
    for (const id of discussionRunIds) assert.match(id, uuid);
    const attempts = discussionRunIds.length ? `(SELECT count(*) FROM runtime_attempts WHERE run_id IN(${discussionRunIds.map(id => `'${id}'`).join(',')}))` : '0';
    return db(`SELECT json_build_object('takes',(SELECT count(*) FROM takes WHERE project_id='${project}'),'inspections',(SELECT COALESCE(json_agg(json_build_object('runId',i.run_id,'operationId',i.operation_id,'parentRunId',i.parent_run_id,'toolCallId',i.tool_call_id,'dispatchCount',i.dispatch_count,'state',i.state,'profileDigest',i.profile_digest)),'[]'::json) FROM sandbox_inspections i JOIN runtime_runs r ON r.id=i.run_id WHERE r.project_id='${project}'),'artifacts',(SELECT count(*) FROM sandbox_artifacts a JOIN runtime_runs r ON r.id=a.run_id WHERE r.project_id='${project}'),'modelAttempts',${attempts})`);
  };
  async function raw(route, { method = 'GET', body, multipart, expected = [200], cleanup = false } = {}) {
    if (!cleanup && Date.now() >= liveDeadline) throw new Error('120-second live window exhausted; original identities retained');
    const headers = { Origin: `http://localhost:${apiPort}`, ...(cookie ? { Cookie: cookie } : {}), ...(csrf ? { 'X-CSRF-Token': csrf } : {}) };
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    if (multipart || route === '/projects' && method === 'POST') headers['Idempotency-Key'] = randomUUID();
    const response = await fetch(`http://127.0.0.1:${apiPort}/api/v1${route}`, { method, headers, redirect: 'manual', body: multipart ?? (body === undefined ? undefined : JSON.stringify(body)), signal: AbortSignal.timeout(cleanup ? 5000 : Math.max(1, Math.min(15_000, liveDeadline - Date.now()))) });
    summary.requests.push({ method, route, status: response.status });
    if (!expected.includes(response.status)) throw new Error(`HTTP ${response.status} at ${route}; original request not retried`);
    return response;
  }
  const api = async (route, options) => (await raw(route, options)).json();
  async function settle(id) {
    assert.match(id, uuid);
    while (Date.now() < liveDeadline) {
      const run = await api(`/runtime/runs/${id}`);
      if (['succeeded', 'failed', 'cancelled', 'interrupted', 'waiting_input'].includes(run.state)) return run;
      await delay(300);
    }
    throw new Error('120-second live window exhausted; no new Run or retry submitted');
  }
  try {
    const owned = JSON.parse(checked('docker', ['inspect', sandboxTestConfig.container]))[0];
    assert.equal(owned.Config.Labels[sandboxTestConfig.owner], sandboxTestConfig.ownerId); assert.equal(owned.State.Running, true);
    const binding = owned.NetworkSettings.Ports['5432/tcp']; assert.equal(binding[0].HostIp, '127.0.0.1'); assert.equal(binding[0].HostPort, '55443');
    checked('docker', ['exec', sandboxTestConfig.container, 'createdb', '-U', 'sandbox_test', database]);
    checked('docker', ['exec', 'orafo-v1-temporal-1', 'temporal', 'operator', 'namespace', 'create', namespace, '--address', '127.0.0.1:7233']);
    const manifest = JSON.parse(readFileSync(path.join(sandboxTestConfig.directory, 'processes.json'), 'utf8'));
    assert.equal(manifest.owner, sandboxTestConfig.owner); assert.equal(manifest.ownerId, sandboxTestConfig.ownerId);
    const bin = path.join(directory, 'bin'); mkdirSync(bin);
    summary.binaries = manifest.children.map(({ name, executable }) => {
      assert.ok(['api', 'worker'].includes(name)); assert.ok(path.resolve(executable).startsWith(path.join(sandboxTestConfig.directory, 'bin') + path.sep));
      const destination = path.join(bin, `${name}.exe`), bytes = readFileSync(executable); copyFileSync(executable, destination);
      assert.equal(hash(readFileSync(destination)), hash(bytes)); return { name, executable: destination, sha256: hash(bytes) };
    });
    assert.deepEqual(summary.binaries.map(b => b.name).sort(), ['api', 'worker']);
    proxy = await textProxy(cfg);
    // Reserve/verify an ephemeral loopback port, then start only our API there.
    const reservation = createServer(); await new Promise(resolve => reservation.listen(0, '127.0.0.1', resolve)); apiPort = reservation.address().port; await new Promise(resolve => reservation.close(resolve));
    const pgSecret = JSON.parse(readFileSync(path.join(sandboxTestConfig.directory, 'private.json'), 'utf8')).password;
    const hostVariables = new Set(['path', 'systemroot', 'windir', 'comspec', 'temp', 'tmp', 'localappdata', 'appdata', 'userprofile', 'homedrive', 'homepath', 'username', 'userdomain', 'pathext', 'number_of_processors', 'processor_architecture', 'programfiles', 'programfiles(x86)', 'programdata']);
    const env = Object.fromEntries(Object.entries(process.env).filter(([k]) => hostVariables.has(k.toLowerCase())));
    Object.assign(env, { DATABASE_URL: `postgres://sandbox_test:${encodeURIComponent(pgSecret)}@127.0.0.1:55443/${database}?sslmode=disable&pool_max_conns=8`, ORAFO_PROFILE: 'test', ORAFO_DEV_MEMBERSHIP_USER: '', ORAFO_DEV_CAP_IMAGES: '0', ORAFO_API_ADDR: `127.0.0.1:${apiPort}`, ORAFO_ALLOWED_ORIGINS: `http://localhost:${apiPort}`, ORAFO_DATA_DIR: path.join(directory, 'assets'), ORAFO_MIGRATIONS_DIR: path.join(root, 'backend/migrations'), TEMPORAL_ADDRESS: '127.0.0.1:7240', TEMPORAL_NAMESPACE: namespace, ORAFO_ALLOW_HTTP_PROVIDER: 'true', ORAFO_TEXT_ENDPOINT: proxy.url, ORAFO_TEXT_MODEL: cfg.model, ORAFO_TEXT_API_KEY: proxy.credential, ORAFO_TEXT_TOKEN_PARAMETER: 'max_tokens', ORAFO_TEXT_THINKING: 'disabled', ...sandboxServiceTestEnv() });
    summary.profileDigest = env.ORAFO_SANDBOX_PROFILE_DIGEST; summary.apiPort = apiPort;
    for (const binary of summary.binaries) {
      const fd = openSync(path.join(directory, `${binary.name}.log`), 'a', 0o600);
      const child = spawn(binary.executable, [], { cwd: path.join(root, 'backend'), env, windowsHide: true, stdio: ['ignore', fd, fd] }); closeSync(fd);
      children.push({ ...binary, child }); summary.children.push({ name: binary.name, pid: child.pid, executable: binary.executable });
    }
    writeFileSync(path.join(directory, 'processes.json'), JSON.stringify({ owner: identity, children: summary.children, namespace, database, apiPort }, null, 2));
    let ready = false;
    for (let i = 0; i < 80; i++) {
      if (children.some(c => c.child.exitCode !== null)) throw new Error('Owned API/worker exited during readiness; private logs retained');
      try { if ((await fetch(`http://127.0.0.1:${apiPort}/health/ready`, { signal: AbortSignal.timeout(500) })).ok) { ready = true; break; } } catch { /* readiness only */ }
      await delay(250);
    }
    if (!ready) throw new Error('Owned API readiness deadline; existing services untouched');
    phase = 'authenticate new synthetic account';
    const response = await raw('/auth/setup', { method: 'POST', expected: [201], body: { name: `live-text-${identity}`, password: randomBytes(24).toString('hex') } });
    cookie = response.headers.getSetCookie().map(v => v.split(';')[0]).join('; '); csrf = (await response.json()).csrfToken;
    assert.ok(cookie && csrf);
    const created = await api('/projects', { method: 'POST', expected: [200, 201], body: { name: `MiniMax真实自主素材检查 ${identity}`, kind: 'narrative', description: '独立合成项目，仅技术检查，无生成和采用。' } });
    summary.projectId = created.id; assert.match(created.id, uuid);
    const branch = (await api(`/projects/${created.id}`)).project.branchId; assert.match(branch, uuid);
    const fixtures = JSON.parse(readFileSync(path.join(sandboxTestConfig.directory, 'fixtures/manifest.json'), 'utf8')).files, sources = [];
    assert.equal(fixtures.length, 9);
    for (const file of fixtures) {
      const expectedPath = path.join(sandboxTestConfig.directory, 'fixtures', file.name); assert.equal(path.resolve(file.path), expectedPath);
      const bytes = readFileSync(expectedPath); assert.equal(hash(bytes), file.sha256); assert.equal(bytes.length, file.size);
      const form = new FormData(); form.set('branchId', branch); form.set('file', new Blob([bytes], { type: file.mime }), file.name);
      const upload = await api(`/projects/${created.id}/assets`, { method: 'POST', multipart: form, expected: [201] });
      assert.equal(upload.asset.sha256, file.sha256); sources.push({ ...file, id: upload.asset.id });
    }
    const before = await api(`/projects/${created.id}`), baseline = proof(created.id);
    summary.uploadBaseline = baseline; assert.equal(baseline.inspections.length, 0);
    const conversationId = randomUUID(), runId = randomUUID(); runIds.add(runId); discussionRunIds.push(runId);
    summary.conversationId = conversationId; summary.parentRunId = runId;
    await api('/runtime/personal/conversations', { method: 'POST', expected: [200, 201], body: { id: conversationId, title: '真实模型自主选择素材检查工具' } });
    const prompt = '请检查当前项目全部9项素材的视频和配音技术信息，生成镜头接触表与技术报告。请先读取实际素材信息，使用合适的已提供工具完成检查，并根据真实回执说明状态和报告入口。不要生成新的图像、音视频，不要编辑或采用作品。';
    summary.userRequest = prompt;
    phase = 'real bounded MiniMax autonomous tool loop'; liveDeadline = proxy.arm(); summary.liveStartedAt = new Date().toISOString();
    await api(`/runtime/personal/conversations/${conversationId}/messages`, { method: 'POST', expected: [202], body: { id: randomUUID(), runId, text: prompt, projectId: created.id, branchId: branch, useMemories: false } });
    const parent = await settle(runId); summary.parentResult = { state: parent.state, text: parent.result?.text, error: parent.error };
    assert.equal(parent.state, 'succeeded', 'real parent must finish successfully; no fixed response or retry');
    const selected = proxy.calls.flatMap(c => c.selectedTools ?? []).filter(t => t.name === 'sandbox_inspect');
    summary.selectedSandboxToolCalls = selected;
    if (selected.length !== 1) throw new Error(`Real model selected sandbox_inspect ${selected.length} times; no forced response or retry`);
    const actual = proof(created.id); summary.databaseProof = actual;
    assert.equal(actual.inspections.length, 1, 'one actual child required');
    const inspection = actual.inspections[0]; runIds.add(inspection.runId); summary.childRunId = inspection.runId;
    assert.equal(inspection.parentRunId, runId); assert.equal(inspection.toolCallId, selected[0].id);
    phase = 'actual original child and independently checked report bytes';
    const child = await settle(inspection.runId); assert.equal(child.state, 'succeeded');
    const details = await api(`/runtime/runs/${inspection.runId}/sandbox`); assert.equal(details.inspection.state, 'succeeded'); assert.equal(details.inspection.sources.length, 9); assert.equal(details.resources.length, 2);
    const sourceMap = new Map(sources.map(s => [s.id, s])); summary.artifacts = []; let actualReport;
    for (const resource of details.resources) {
      const file = await raw(`/runtime/runs/${inspection.runId}/sandbox/resources/${resource.slot}`), bytes = Buffer.from(await file.arrayBuffer());
      assert.equal(hash(bytes), resource.sha256); assert.equal(bytes.length, resource.size); assert.match(file.headers.get('cache-control'), /no-store/); assert.equal(file.headers.get('x-content-type-options'), 'nosniff');
      if (resource.slot === 'report') {
        assert.match(file.headers.get('content-type'), /^application\/json/);
        const report = JSON.parse(bytes); actualReport = report; assert.equal(report.files.length, 9); assert.equal(report.profile, 'media-inspect-v1');
        assert.deepEqual(report.contactSheet, { width: 720, height: 272, columns: 3, rows: 2, frames: 6 });
        for (const item of report.files) { const src = sourceMap.get(item.assetId); assert.ok(src); assert.equal(item.sha256, src.sha256); assert.equal(item.bytes, src.size); assert.equal(item.mediaType, src.mime); assert.equal(item.durationMs, src.kind === 'video' ? 1000 : 700); assert.equal(item.videoStreams, src.kind === 'video' ? 1 : 0); assert.equal(item.audioStreams, src.kind === 'audio' ? 1 : 0); }
      } else {
        assert.equal(resource.slot, 'contact-sheet'); assert.match(file.headers.get('content-type'), /^image\/png/); assert.equal(bytes.subarray(0, 8).toString('hex'), '89504e470d0a1a0a'); assert.equal(bytes.readUInt32BE(16), 720); assert.equal(bytes.readUInt32BE(20), 272);
      }
      writeFileSync(path.join(evidence, `${identity}-${resource.slot}${resource.slot === 'report' ? '.json' : '.png'}`), bytes);
      summary.artifacts.push({ slot: resource.slot, mediaType: resource.mediaType, size: resource.size, sha256: resource.sha256 });
    }
    phase = 'same conversation autonomously reads the completed original report';
    const followupRunId = randomUUID(); runIds.add(followupRunId); discussionRunIds.push(followupRunId); summary.followupRunId = followupRunId;
    const followup = '刚才的素材检查已经完成。请读取同一项检查的原技术报告，逐文件给出视频尺寸、时长和音轨数量；音频请列时长和音轨数量。只引用报告中已有字段，不新增检查，不推测配音或剧情对应。';
    summary.followupUserRequest = followup;
    await api(`/runtime/personal/conversations/${conversationId}/messages`, { method: 'POST', expected: [202], body: { id: randomUUID(), runId: followupRunId, text: followup, projectId: created.id, branchId: branch, useMemories: false } });
    const finalAnswer = await settle(followupRunId); assert.equal(finalAnswer.state, 'succeeded');
    summary.followupResult = { state: finalAnswer.state, text: finalAnswer.result?.text, error: finalAnswer.error };
    const reportCalls = proxy.calls.flatMap(c => c.selectedTools ?? []).filter(t => t.name === 'sandbox_report_read');
    assert.ok(reportCalls.some(call => call.runId === inspection.runId), 'real model must select original report reader');
    const completedReplies = proxy.calls.flatMap(c => c.toolReplies).filter(r => r.runId === inspection.runId && r.ready === true && r.report);
    assert.ok(completedReplies.length > 0, 'a subsequent real model request must consume ready=true original report');
    for (const reply of completedReplies) { assert.equal(reply.operationId, inspection.operationId); assert.deepEqual(reply.report, actualReport); }
    assert.equal(proxy.calls.flatMap(c => c.selectedTools ?? []).filter(t => t.name === 'sandbox_inspect').length, 1, 'followup must not start another inspection');
    for (const source of sources) assert.ok(finalAnswer.result.text.includes(source.id) || finalAnswer.result.text.includes(source.name), `final answer must identify source ${source.name}`);
    summary.completedReportConsumedByModel = true; summary.answerFactAssessment = 'requires manual numeric and unsupported-claim review of preserved answer';
    assert.deepEqual(await api(`/projects/${created.id}`), before);
    summary.finalDatabaseProof = proof(created.id); assert.equal(summary.finalDatabaseProof.takes, baseline.takes); assert.equal(summary.finalDatabaseProof.inspections.length, 1); assert.equal(summary.finalDatabaseProof.inspections[0].dispatchCount, 1); assert.equal(summary.finalDatabaseProof.inspections[0].profileDigest, summary.profileDigest); assert.equal(summary.finalDatabaseProof.artifacts, 2); assert.equal(summary.finalDatabaseProof.modelAttempts, proxy.calls.length);
    summary.checks.push('real-model-autonomous-tool-selection', 'one-original-child-one-dispatch', 'real-runsc-json-png-source-integrity', 'same-conversation-actual-original-report-consumed', 'unchanged-project-no-new-takes', 'only-bounded-text-provider');
    summary.liveDurationMs = Date.now() - Date.parse(summary.liveStartedAt); summary.status = 'passed';
  } catch (error) {
    summary.status = 'failed'; summary.failure = { phase, type: error.name, message: String(error.message).split('\n')[0].slice(0, 350) }; process.exitCode = 1;
  } finally {
    proxy?.disable(); // No external request may start during cleanup.
    if (summary.projectId) {
      try { for (const child of proof(summary.projectId).inspections) runIds.add(child.runId); } catch { /* evidence records uncertainty */ }
      summary.cleanup = [];
      for (const runId of runIds) {
        try {
          const run = await api(`/runtime/runs/${runId}`, { cleanup: true });
          if (!['succeeded', 'failed', 'cancelled'].includes(run.state)) await api(`/runtime/runs/${runId}/inputs`, { method: 'POST', expected: [202], cleanup: true, body: { messageId: randomUUID(), kind: 'cancel', expectedPlanRevision: run.planRevision } });
          summary.cleanup.push({ runId, observedState: run.state });
        } catch { summary.cleanup.push({ runId, state: 'cancel_uncertain_original_identity_retained' }); }
      }
    }
    summary.processCleanup = [];
    for (const owned of children.reverse()) {
      if (owned.child.exitCode !== null) { summary.processCleanup.push({ name: owned.name, pid: owned.child.pid, terminationProven: true, alreadyExited: true }); continue; }
      const quote = v => `'${String(v).replaceAll("'", "''")}'`;
      try {
        // Unique per-invocation executable path prevents PID reuse from touching
        // another stack. No name-based taskkill or shared-service cleanup.
        checked('powershell.exe', ['-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', `$taskProcess = Get-CimInstance Win32_Process -Filter 'ProcessId = ${owned.child.pid}'; if ($null -eq $taskProcess) { exit 0 }; if ($taskProcess.ExecutablePath -ne ${quote(owned.executable)}) { exit 12 }; $taskHandle = Get-Process -Id ${owned.child.pid} -ErrorAction Stop; Stop-Process -Id ${owned.child.pid} -ErrorAction Stop; if (-not $taskHandle.WaitForExit(5000)) { exit 13 }`]);
        summary.processCleanup.push({ name: owned.name, pid: owned.child.pid, terminationProven: true });
      } catch { summary.cleanupFailure = 'Owned process identity/stop failed; no unrelated process was stopped'; summary.status = 'failed'; process.exitCode = 1; }
    }
    if (proxy) { summary.modelCalls = proxy.calls; summary.rejectedProxyRequests = proxy.rejected; summary.externalModelRequests = proxy.calls.length; await proxy.close(); }
    summary.finishedAt = new Date().toISOString(); summary.scriptSHA256 = hash(readFileSync(fileURLToPath(import.meta.url)));
    const filename = `${identity}-summary.json`; writeFileSync(path.join(evidence, filename), JSON.stringify(summary, null, 2));
    console.log(JSON.stringify({ status: summary.status, externalTextRequests: summary.externalModelRequests ?? 0, failure: summary.failure, evidence: path.join(evidence, filename), namespace, database, ownedProcessesStopped: !summary.cleanupFailure }));
  }
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    if (process.argv.includes('--self-test')) await selfTest();
    else if (process.argv.includes('--live')) await live();
    else console.log('Opt in with --live to reuse the existing verified MiniMax TEXT channel (max8/120s/4096tokens). --self-test makes zero external requests.');
  } catch (error) { console.error(String(error.message).split('\n')[0]); process.exitCode = error.message.startsWith('SKIP:') ? 2 : 1; }
}
