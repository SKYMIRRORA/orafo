import assert from 'node:assert/strict';
import { createHash, randomUUID } from 'node:crypto';
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { sandboxTestConfig as c } from './sandbox-test-env.mjs';
import { prepareSandboxFixtures } from './sandbox-chain-fixtures.mjs';

// This opt-in acceptance script only uses the dedicated synthetic account,
// project, loopback text fixture and existing owned sandbox acceptance stack.
// Authentication and complete model messages remain in memory, never evidence.
const base = `http://127.0.0.1:${c.apiPort}/api/v1`;
const mock = `http://127.0.0.1:${c.mockPort}`;
const evidence = path.join(c.root, 'evidence/sandbox-integration-20261018');
mkdirSync(evidence, { recursive: true });
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const hash = bytes => createHash('sha256').update(bytes).digest('hex');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
let cookie = '', csrf = '', phase = 'authenticate';
const checks = [], requests = [];
const summary = { startedAt: new Date().toISOString(), status: 'running', syntheticMedia: true,
  textProvider: 'loopback planned fixture on 8806', paidProviderCalls: 0, checks, requests };

async function raw(route, { method = 'GET', body, multipart, expected = [200] } = {}) {
  const headers = { Origin: `http://localhost:${c.webPort}`, ...(cookie ? { Cookie: cookie } : {}), ...(csrf ? { 'X-CSRF-Token': csrf } : {}) };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (multipart || (method === 'POST' && route === '/projects')) headers['Idempotency-Key'] = randomUUID();
  const response = await fetch(`${base}${route}`, { method, headers, redirect: 'manual',
    body: multipart ?? (body === undefined ? undefined : JSON.stringify(body)), signal: AbortSignal.timeout(30_000) });
  requests.push({ method, route, status: response.status, at: new Date().toISOString() });
  if (!expected.includes(response.status)) {
    const error = await response.json().catch(() => ({}));
    throw new Error(`HTTP ${response.status} ${error?.error?.code ?? error?.code ?? 'unknown'} at ${route}`);
  }
  return response;
}
const api = async (route, options) => (await raw(route, options)).json();
async function authenticate() {
  const account = { name: '沙箱完整链路验收', password: 'sandbox-test-pass-20261018' };
  let response = await raw('/auth/setup', { method: 'POST', body: account, expected: [201, 400, 409] });
  if (response.status !== 201) response = await raw('/auth/login', { method: 'POST', body: account });
  cookie = response.headers.getSetCookie().map(value => value.split(';')[0]).join('; ');
  const session = await response.json(); csrf = session.csrfToken;
  if (!csrf) csrf = (await api('/auth/session')).csrfToken;
  assert.ok(cookie && csrf, 'real authenticated session required');
  const current = await api('/auth/session');
  assert.equal(current.user.name, account.name, 'dedicated synthetic account required');
}
async function configure(responses, reset) {
  const response = await fetch(`${mock}/__mock/plan`, { method: 'POST', headers: {
    'Content-Type': 'application/json', Authorization: 'Bearer personal-agent-test-only',
  }, body: JSON.stringify({ responses, reset }), signal: AbortSignal.timeout(10_000) });
  assert.equal(response.status, 200, 'dedicated fixture plan accepted');
}
async function observedModel() {
  const response = await fetch(`${mock}/__mock/requests`, { signal: AbortSignal.timeout(10_000) });
  assert.equal(response.status, 200, 'dedicated fixture request log available');
  return response.json();
}
const tool = (id, name, args = {}) => ({ requireToolMessage: name !== 'current_project_read', message: {
  role: 'assistant', content: '', tool_calls: [{ id, type: 'function', function: { name, arguments: JSON.stringify(args) } }],
} });
async function settle(id, label) {
  assert.match(id, uuid);
  const deadline = Date.now() + 180_000;
  while (Date.now() < deadline) {
    const run = await api(`/runtime/runs/${id}`);
    if (run.state === 'succeeded') return run;
    if (['failed', 'cancelled', 'interrupted', 'waiting_input'].includes(run.state)) throw new Error(`${label} stopped in ${run.state}; original identity retained`);
    await delay(500);
  }
  throw new Error(`${label} timeout; no replacement submitted`);
}
function databaseProof(projectId, conversationId) {
  assert.match(projectId, uuid); assert.match(conversationId, uuid);
  const sql = `SELECT json_build_object(
    'turns',(SELECT count(*) FROM personal_agent_turns WHERE conversation_id='${conversationId}'),
    'inspections',(SELECT count(*) FROM sandbox_inspections i JOIN runtime_runs r ON r.id=i.run_id WHERE r.project_id='${projectId}'),
    'takes',(SELECT count(*) FROM takes WHERE project_id='${projectId}'),
    'children',(SELECT COALESCE(json_agg(json_build_object('runId',i.run_id,'operationId',i.operation_id,'parentRunId',i.parent_run_id,'toolCallId',i.tool_call_id,'dispatchCount',i.dispatch_count,'state',i.state,'profileDigest',i.profile_digest)), '[]'::json) FROM sandbox_inspections i JOIN runtime_runs r ON r.id=i.run_id WHERE r.project_id='${projectId}'),
    'artifacts',(SELECT count(*) FROM sandbox_artifacts a JOIN runtime_runs r ON r.id=a.run_id WHERE r.project_id='${projectId}'),
    'containsEdges',(SELECT count(*) FROM sandbox_artifact_sources a JOIN runtime_runs r ON r.id=a.run_id WHERE r.project_id='${projectId}'),
    'modelAttempts',(SELECT count(*) FROM runtime_attempts a JOIN personal_agent_turns t ON t.run_id=a.run_id WHERE t.conversation_id='${conversationId}')
  )`;
  const result = spawnSync('docker', ['exec', c.container, 'psql', '-U', 'sandbox_test', '-d', c.database, '-At', '-c', sql], { encoding: 'utf8', windowsHide: true });
  if (result.status !== 0) throw new Error('dedicated database proof failed; diagnostics excluded');
  return JSON.parse(result.stdout.trim());
}
function modelEvidence(log) {
  return log.text.map(call => ({ operationId: call.operationId,
    messageRoles: (call.body.messages ?? []).map(message => message.role),
    availableToolNames: (call.body.tools ?? []).map(value => value.function?.name).filter(Boolean),
    toolReplies: (call.body.messages ?? []).filter(message => message.role === 'tool').map(message => {
      let value = {}; try { value = JSON.parse(message.content); } catch { /* only a whitelisted summary below */ }
      return { toolCallId: message.tool_call_id, runId: value.runId, operationId: value.operationId, state: value.state,
        ready: value.ready, report: value.ready === true ? value.report : undefined,
        resource: value.ready === true && value.resource ? { slot: value.resource.slot, mediaType: value.resource.mediaType, size: value.resource.size, sha256: value.resource.sha256 } : undefined,
        visibleAssetCount: Array.isArray(value.assets) ? value.assets.length : undefined,
        observedRuns: Array.isArray(value.runs) ? value.runs.map(run => ({ id: run.id, state: run.state, modality: run.modality })) : undefined };
    }),
  }));
}

try {
  const serviceMetadata = JSON.parse(readFileSync(path.join(c.directory, 'sandbox-service.json'), 'utf8'));
  assert.equal(serviceMetadata.url, 'http://127.0.0.1:8810', 'dedicated sandbox service required');
  assert.match(serviceMetadata.profileDigest, /^[0-9a-f]{64}$/);
  summary.declaredSandboxProfileDigest = serviceMetadata.profileDigest;
  await authenticate();
  phase = 'new synthetic project and sources';
  const created = await api('/projects', { method: 'POST', expected: [200, 201], body: {
    name: `沙箱智能体工具链 ${Date.now()}`, kind: 'narrative', description: '独立合成验收项目，不修改用户作品或已采用素材',
  } });
  const projectId = created.id;
  const initial = await api(`/projects/${projectId}`), branchId = initial.project.branchId;
  assert.match(projectId, uuid); assert.match(branchId, uuid);
  summary.projectId = projectId; summary.branchId = branchId;
  const fixtureFiles = prepareSandboxFixtures(), sources = [];
  for (const file of fixtureFiles) {
    const form = new FormData(); form.set('branchId', branchId);
    form.set('file', new Blob([readFileSync(file.path)], { type: file.mime }), file.name);
    const upload = await api(`/projects/${projectId}/assets`, { method: 'POST', multipart: form, expected: [201] });
    assert.equal(upload.asset.sha256, file.sha256); assert.equal(Number(upload.asset.size), file.size);
    sources.push(upload.asset);
  }
  const before = await api(`/projects/${projectId}`), beforeDigest = hash(Buffer.from(JSON.stringify(before)));
  const conversationId = randomUUID(), parentRunId = randomUUID(), messageId = randomUUID();
  summary.conversationId = conversationId; summary.parentRunId = parentRunId; summary.messageId = messageId;
  const baseline = databaseProof(projectId, conversationId);
  assert.equal(baseline.inspections, 0, 'new project has no inspection before the agent');
  summary.uploadBaseline = { takes: baseline.takes, inspections: baseline.inspections, artifacts: baseline.artifacts, modelAttempts: baseline.modelAttempts };
  const inspectCallId = `sandbox-agent-inspect-${randomUUID()}`;
  await api('/runtime/personal/conversations', { method: 'POST', expected: [200, 201], body: { id: conversationId, title: '真实工具检查与报告找回' } });
  const input = { id: messageId, runId: parentRunId, text: '请检查当前项目全部9项素材的视频和配音技术信息，生成镜头接触表与技术报告，不要修改或采用作品。', projectId, branchId, useMemories: false };
  const firstFinal = '素材技术检查已受理，原任务会保存技术报告与接触表；未修改或采用作品。';
  await configure([
    tool(`sandbox-agent-read-${randomUUID()}`, 'current_project_read'),
    tool(inspectCallId, 'sandbox_inspect', { assetIds: sources.map(source => source.id) }),
    tool(inspectCallId, 'sandbox_inspect', { assetIds: sources.map(source => source.id) }),
    tool(`sandbox-agent-status-${randomUUID()}`, 'current_runs_read'),
    { text: firstFinal, requireToolMessage: true },
  ], true);
  phase = 'actual personal model tool loop';
  const accepted = await api(`/runtime/personal/conversations/${conversationId}/messages`, { method: 'POST', expected: [202], body: input });
  assert.equal(accepted.turn.run.id, parentRunId);
  const parent = await settle(parentRunId, 'parent discussion');
  assert.equal(parent.result.text, firstFinal);
  const firstLog = await observedModel();
  assert.equal(firstLog.text.length, 5, 'five actual model steps include the repeated toolCall');
  assert.equal(firstLog.images.length, 0); assert.equal(firstLog.remaining, 0);
  const projected = modelEvidence(firstLog);
  assert.equal(projected[3].toolReplies.filter(reply => reply.toolCallId === inspectCallId).length, 2,
    'fourth model request must contain both actual replies to the repeated toolCall');
  const inspectReplies = projected.flatMap(call => call.toolReplies).filter(reply => reply.toolCallId === inspectCallId);
  assert.ok(inspectReplies.length >= 3, 'original tool replies persist across subsequent model steps');
  const childIds = [...new Set(inspectReplies.map(reply => reply.runId).filter(Boolean))];
  assert.equal(childIds.length, 1, 'replayed toolCall must refer to exactly the same child');
  const childRunId = childIds[0]; assert.match(childRunId, uuid);
  summary.conversationId = conversationId; summary.parentRunId = parentRunId; summary.childRunId = childRunId;
  checks.push({ id: 'actual-five-step-personal-tool-loop', status: 'passed', providerTextCalls: firstLog.text.length,
    tools: ['current_project_read', 'sandbox_inspect', 'sandbox_inspect', 'current_runs_read'], repeatedToolCallId: inspectCallId });

  phase = 'real child execution and authorized files';
  const child = await settle(childRunId, 'sandbox child');
  assert.equal(child.scope.projectId, projectId); assert.equal(child.scope.branchId, branchId);
  const details = await api(`/runtime/runs/${childRunId}/sandbox`);
  assert.equal(details.inspection.state, 'succeeded'); assert.equal(details.inspection.sources.length, 9);
  assert.equal(details.resources.length, 2); assert.match(details.inspection.operationId, uuid);
  const fixturesById = new Map(sources.map((source, index) => [source.id, fixtureFiles[index]])), artifacts = [];
  let expectedReport;
  for (const resource of details.resources) {
    const response = await raw(`/runtime/runs/${childRunId}/sandbox/resources/${resource.slot}`);
    const bytes = Buffer.from(await response.arrayBuffer());
    assert.equal(bytes.length, resource.size); assert.equal(hash(bytes), resource.sha256);
    assert.match(response.headers.get('cache-control') ?? '', /no-store/); assert.equal(response.headers.get('x-content-type-options'), 'nosniff');
    if (resource.slot === 'contact-sheet') {
      assert.equal(resource.mediaType, 'image/png'); assert.equal(bytes.subarray(0, 8).toString('hex'), '89504e470d0a1a0a');
      assert.equal(bytes.readUInt32BE(16), 720); assert.equal(bytes.readUInt32BE(20), 272);
    } else {
      assert.equal(resource.slot, 'report'); assert.equal(resource.mediaType, 'application/json');
      const report = JSON.parse(bytes); assert.equal(report.profile, 'media-inspect-v1'); assert.equal(report.files.length, 9);
      expectedReport = report;
      assert.deepEqual(report.contactSheet, { width: 720, height: 272, columns: 3, rows: 2, frames: 6 });
      for (const file of report.files) {
        const fixture = fixturesById.get(file.assetId); assert.ok(fixture);
        assert.equal(file.sha256, fixture.sha256); assert.equal(file.bytes, fixture.size); assert.equal(file.mediaType, fixture.mime);
        assert.equal(file.durationMs, fixture.kind === 'video' ? 1000 : 700);
        assert.equal(file.videoStreams, fixture.kind === 'video' ? 1 : 0); assert.equal(file.audioStreams, fixture.kind === 'audio' ? 1 : 0);
        if (fixture.kind === 'video') { assert.equal(file.width, 128); assert.equal(file.height, 96); }
      }
      summary.technicalReport = { schemaVersion: report.schemaVersion, profile: report.profile, contactSheet: report.contactSheet,
        files: report.files.map(({ assetId, sha256, mediaType, bytes: size, durationMs, width, height, videoStreams, audioStreams }) => ({ assetId, sha256, mediaType, size, durationMs, width, height, videoStreams, audioStreams })) };
    }
    artifacts.push({ slot: resource.slot, mediaType: resource.mediaType, size: resource.size, sha256: resource.sha256 });
  }
  checks.push({ id: 'real-temporal-runsc-child-and-validated-files', status: 'passed', runId: childRunId, operationId: details.inspection.operationId, artifacts });
  phase = 'message replay does not repeat effects';
  const replay = await api(`/runtime/personal/conversations/${conversationId}/messages`, { method: 'POST', expected: [202], body: input });
  assert.equal(replay.turn.run.id, parentRunId);
  assert.equal((await observedModel()).text.length, 5, 'original message replay must not create a model request');
  const originalProof = databaseProof(projectId, conversationId);
  assert.equal(originalProof.turns, 1); assert.equal(originalProof.inspections, 1); assert.equal(originalProof.children[0].dispatchCount, 1);
  assert.equal(originalProof.children[0].runId, childRunId); assert.equal(originalProof.children[0].parentRunId, parentRunId);
  assert.equal(originalProof.children[0].toolCallId, inspectCallId);
  checks.push({ id: 'same-toolcall-and-message-replay-one-child-one-dispatch', status: 'passed', database: originalProof });

  phase = 'same conversation recovers completed real report';
  const statusRunId = randomUUID(), finalReply = `已读取原检查 ${childRunId} 的真实技术报告：9项素材中6段视频各1000毫秒、128×96且各1条视频流，3段音频各700毫秒且各1条音频流；接触表为720×272、3列2行共6帧。报告含每项文件的SHA256、媒体类型和字节数。未修改或采用作品。`;
  summary.finalStatusRunId = statusRunId;
  const reportCallId = `sandbox-agent-report-${randomUUID()}`;
  await configure([{ ...tool(`sandbox-agent-final-status-${randomUUID()}`, 'current_runs_read'), requireToolMessage: false },
    tool(reportCallId, 'sandbox_report_read', { runId: childRunId }), { text: finalReply, requireToolMessage: true }], false);
  await api(`/runtime/personal/conversations/${conversationId}/messages`, { method: 'POST', expected: [202], body: {
    id: randomUUID(), runId: statusRunId, text: '查看刚才素材检查的实际状态和报告，不要新增检查。', projectId, branchId, useMemories: false,
  } });
  const finalRun = await settle(statusRunId, 'final report answer'); assert.equal(finalRun.result.text, finalReply);
  const finalLog = await observedModel(); assert.equal(finalLog.text.length, 8); assert.equal(finalLog.images.length, 0); assert.equal(finalLog.remaining, 0);
  const finalProjection = modelEvidence(finalLog), finalTool = finalProjection.at(-1).toolReplies.find(reply => reply.observedRuns);
  assert.ok(finalTool.observedRuns.some(run => run.id === childRunId && run.state === 'succeeded'), 'final answer must consume actual completed child status');
  const reportReply = finalProjection.at(-1).toolReplies.find(reply => reply.toolCallId === reportCallId);
  assert.ok(reportReply, 'final actual model request must consume the report tool reply');
  assert.equal(reportReply.ready, true); assert.equal(reportReply.runId, childRunId); assert.equal(reportReply.operationId, details.inspection.operationId);
  assert.deepEqual(reportReply.report, expectedReport, 'model must receive every actual report field unchanged');
  assert.equal(reportReply.resource.sha256, artifacts.find(artifact => artifact.slot === 'report').sha256);
  const reopened = await api(`/runtime/personal/conversations/${conversationId}`);
  assert.equal(reopened.turns.length, 2); assert.ok(reopened.turns.every(turn => turn.run.state === 'succeeded'));
  const reread = await api(`/runtime/runs/${childRunId}/sandbox`); assert.deepEqual(reread, details);
  checks.push({ id: 'continued-conversation-reads-real-completion-and-original-report', status: 'passed', finalRunId: statusRunId,
    actualFollowupTools: ['current_runs_read', 'sandbox_report_read'], reportToolReply: reportReply });
  phase = 'no project mutation or additional paid effects';
  const after = await api(`/projects/${projectId}`); assert.deepEqual(after, before, 'agent inspection must leave project snapshot unchanged');
  const proof = databaseProof(projectId, conversationId);
  summary.finalDatabaseProof = proof;
  assert.equal(proof.turns, 2, 'two personal turns expected'); assert.equal(proof.inspections, 1, 'one child inspection expected');
  assert.equal(proof.takes, baseline.takes, 'inspection must add no Take beyond the uploaded-source baseline');
  assert.equal(proof.artifacts, 2, 'exactly two report resources expected'); assert.equal(proof.containsEdges, 18, 'both report resources pin all nine sources');
  assert.equal(proof.modelAttempts, 8, 'eight fixed text attempts expected'); assert.equal(proof.children[0].dispatchCount, 1, 'one sandbox dispatch expected'); assert.equal(proof.children[0].state, 'succeeded');
  assert.equal(proof.children[0].profileDigest, summary.declaredSandboxProfileDigest, 'worker must pin this acceptance service profile');
  const finalServiceMetadata = JSON.parse(readFileSync(path.join(c.directory, 'sandbox-service.json'), 'utf8'));
  assert.equal(finalServiceMetadata.profileDigest, summary.declaredSandboxProfileDigest, 'profile must remain stable during acceptance');
  checks.push({ id: 'engineering-snapshot-unchanged-no-new-takes-one-inspection', status: 'passed', snapshotDigest: beforeDigest, newTakes: proof.takes - baseline.takes, database: proof });
  summary.modelCalls = finalProjection; summary.status = 'passed';
} catch (error) {
  summary.status = 'failed'; summary.failure = { phase, type: error.name, message: String(error.message).split('\n')[0].slice(0, 280) };
  process.exitCode = 1;
} finally {
  summary.finishedAt = new Date().toISOString();
  const filename = `agent-chain-${summary.finishedAt.replaceAll(':', '-')}.json`;
  writeFileSync(path.join(evidence, filename), JSON.stringify(summary, null, 2));
  console.log(JSON.stringify({ status: summary.status, checks: checks.map(check => check.id), failure: summary.failure, evidence: filename }));
}
