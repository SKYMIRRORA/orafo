import { createHash } from 'node:crypto';
import { CliError } from './client.mjs';
import { matchOperation, validateOperationRequest } from './contracts.mjs';
import { prepareGenerationPlan } from './generation-prepare.mjs';

const prefix = '/runtime/developer-agent-media/v1';
const object = value => value !== null && typeof value === 'object' && !Array.isArray(value);
const hashPattern = /^[a-f0-9]{64}$/;
const uuidPattern = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
const runStates = new Set(['queued', 'running', 'waiting_input', 'waiting_approval', 'waiting_external', 'pausing', 'paused', 'cancel_requested', 'cancelled', 'succeeded', 'failed', 'interrupted']);
const result = data => ({ handled: true, data });
function bad(message, details) { throw new CliError('invalid_argument', message, { exitCode: 2, details }); }
function id(value, name) { if (typeof value !== 'string' || !uuidPattern.test(value) || /^0{8}-0{4}-0{4}-0{4}-0{12}$/.test(value)) bad(`${name} requires the original canonical UUID.`); return value; }
function string(value, name) { if (typeof value !== 'string' || !value.trim()) bad(`${name} is required.`); return value; }
function option(options, ...names) {
  const values = names.filter(name => options[name] !== undefined).map(name => options[name]);
  if (values.some(value => value !== values[0])) bad(`${names.join('/')} disagree.`);
  return values[0];
}
function identity(flag, positional, name) { if (flag !== undefined && positional !== undefined && flag !== positional) bad(`${name} and its positional argument disagree.`); return id(flag ?? positional, name); }
function exactKeys(value, allowed, name) { if (!object(value) || Object.keys(value).some(key => !allowed.includes(key))) bad(`${name} must be an object with only its declared fields.`); }

// Same safe-integer/UTF-16 key ordering used by ImageBatchRequestDigest. It is
// an identity check for the exact request, never a locally invented approval.
export function canonicalMediaJSON(value, depth = 0) {
  if (depth > 32) bad('Media request exceeds the canonical nesting limit.');
  if (value === null || typeof value === 'boolean') return JSON.stringify(value);
  if (typeof value === 'number') { if (!Number.isSafeInteger(value)) bad('Media request numbers must be safe integers.'); return JSON.stringify(value); }
  if (typeof value === 'string') {
    for (let index = 0; index < value.length; index++) {
      const unit = value.charCodeAt(index);
      if (unit >= 0xd800 && unit <= 0xdbff) { const low = value.charCodeAt(++index); if (!(low >= 0xdc00 && low <= 0xdfff)) bad('Media request contains an unpaired surrogate.'); }
      else if (unit >= 0xdc00 && unit <= 0xdfff) bad('Media request contains an unpaired surrogate.');
    }
    return JSON.stringify(value);
  }
  if (Array.isArray(value)) return '[' + Array.from(value, entry => canonicalMediaJSON(entry, depth + 1)).join(',') + ']';
  if (object(value) && [Object.prototype, null].includes(Object.getPrototypeOf(value))) return '{' + Object.keys(value).sort().map(key => `${canonicalMediaJSON(key, depth + 1)}:${canonicalMediaJSON(value[key], depth + 1)}`).join(',') + '}';
  bad('Media requests must contain JSON values, without undefined or executable objects.');
}
export function mediaRequestDigest(value) { return createHash('sha256').update(canonicalMediaJSON(value)).digest('hex'); }

async function data(context) {
  if (context.options?.data === undefined) bad('Supply the complete original JSON with --data.');
  const value = await context.readJSON(context.options.data);
  if (!object(value)) bad('--data must be one complete JSON object.');
  return structuredClone(value);
}
function scopeOptions(context) {
  return { projectId: id(option(context.options ?? {}, 'project', 'project-id'), '--project'), branchId: id(option(context.options ?? {}, 'branch', 'branch-id'), '--branch') };
}
function sameFlagScope(context, scope) {
  for (const [key, names] of [['projectId', ['project', 'project-id']], ['branchId', ['branch', 'branch-id']]]) {
    const value = option(context.options ?? {}, ...names);
    if (value !== undefined && value !== scope[key]) bad(`The JSON ${key} differs from its command option.`);
  }
}
function contract(method, path, input = {}) {
  const matched = matchOperation(method, path);
  if (!matched) throw new CliError('schema_unavailable', 'The media workflow route has no bundled platform contract.', { exitCode: 2 });
  validateOperationRequest(matched.operation, { ...input, pathParameters: matched.pathParameters });
}
async function call(context, method, path, input = {}) { contract(method, path, input); return context.client.request(method, path, input); }
const scopeArgs = scope => `--project ${scope.projectId} --branch ${scope.branchId}`;
function invalidReceipt(writing, recovery, message = 'The media receipt does not match the original request.') {
  throw new CliError(writing ? 'unknown_outcome' : 'invalid_response', message, { exitCode: writing ? 3 : 1, ...(writing ? { outcome: 'unknown' } : {}), details: recovery });
}
async function write(context, path, input, recovery) {
  try { return await call(context, 'POST', path, input); }
  catch (error) { if (error && typeof error === 'object') error.details = { ...(error.details ?? {}), ...recovery }; throw error; }
}

function checkBatch(request, withQuote = false) {
  exactKeys(request, ['schemaVersion', 'batchId', 'projectId', 'branchId', 'targetObjectId', 'items', 'expectedQuote', 'executionPolicy'], 'Image batch');
  if (request.schemaVersion !== 1) bad('Image batch schemaVersion must be 1.');
  if (Object.hasOwn(request, 'executionPolicy') && request.executionPolicy !== 'sequential-v1') bad('Image batch executionPolicy must be sequential-v1 when present.');
  for (const field of ['batchId', 'projectId', 'branchId', 'targetObjectId']) id(request[field], field);
  if (!Array.isArray(request.items) || request.items.length < 2 || request.items.length > 4) bad('The actual image batch protocol requires 2 to 4 same-card images.');
  const identities = new Set(); let common;
  for (const item of request.items) {
    exactKeys(item, ['id', 'sessionId', 'projectId', 'branchId', 'targetObjectId', 'goal', 'modality', 'mode', 'size', 'budget', 'referenceAssetIds', 'referenceFence', 'imageCapabilityId', 'imageProvider'], 'Image batch item');
    id(item.id, 'items[].id'); if (item.sessionId !== undefined) id(item.sessionId, 'items[].sessionId');
    if (identities.has(item.id)) bad('Every image batch child must retain a distinct original Run id.'); identities.add(item.id);
    if (item.projectId !== request.projectId || item.branchId !== request.branchId || item.targetObjectId !== request.targetObjectId || item.modality !== 'image' || item.mode !== 'delegate' || item.budget?.maxSteps !== 1 || item.budget?.maxImages !== 1 || (item.budget.maxAudio ?? 0) !== 0 || (item.budget.maxVideos ?? 0) !== 0) bad('Batch children require the same original scope and one ordinary image/step each.');
    string(item.goal, 'goal'); string(item.size, 'size');
    if (item.goal.includes('\0') || Buffer.byteLength(item.goal, 'utf8') > 32000) bad('The original batch goal is invalid.');
    contract('POST', '/runtime/runs', { body: item });
    const { id: ignoredID, sessionId: ignoredSession, ...rest } = item;
    const current = canonicalMediaJSON(rest); if (common !== undefined && current !== common) bad('Batch children must have identical content and controls, except their original id/sessionId.'); common = current;
  }
  if (withQuote) { checkBatchQuote(request.expectedQuote, request.items.length); contract('POST', '/runtime/image-batches', { body: request }); }
  if (Buffer.byteLength(canonicalMediaJSON(request), 'utf8') > 256 * 1024) bad('The exact image batch request exceeds the server 256KiB bound.');
  return request;
}
function checkBatchQuote(quote, count, model) {
  const line = quote?.lines?.[0];
  if (!object(quote) || !nonblank(quote.version) || quote.estimate !== false || !Number.isSafeInteger(quote.credits) || quote.credits < 1 || !Array.isArray(quote.lines) || quote.lines.length !== 1 || !object(line) || !nonblank(line.sku) || !nonblank(line.model) || model && line.model !== model || line.calls !== count || !Number.isSafeInteger(line.perCall) || line.perCall < 1 || !Number.isSafeInteger(line.perCall * count) || line.credits !== line.perCall * count || line.credits !== quote.credits) bad('The complete batch quote must match the actual model, child count and exact total.');
  return quote;
}
const nonblank = value => typeof value === 'string' && value.trim().length > 0;
function batchRecovery(request) { return { batchId: request.batchId, runIds: request.items.map(item => item.id), resumeCommand: `orafo image-batches get ${request.batchId} ${scopeArgs(request)}` }; }
function batchReceipt(receipt, expected, writing) {
  const recovery = batchRecovery(expected);
  let original;
  try {
    original = typeof receipt?.request === 'string' ? JSON.parse(receipt.request) : receipt?.request;
    checkBatch(original, true);
    const digest = mediaRequestDigest(original);
    if (receipt.schemaVersion !== 1 || receipt.batchId !== expected.batchId || digest !== receipt.requestDigest || digest !== mediaRequestDigest(expected) || canonicalMediaJSON(receipt.quote) !== canonicalMediaJSON(original.expectedQuote) || !['accepted', 'rejected'].includes(receipt.state) || !Array.isArray(receipt.children)) throw new Error('batch identity');
    if (receipt.state === 'accepted' && (receipt.children.length !== expected.items.length || receipt.children.some((child, index) => child.ordinal !== index || child.runId !== expected.items[index].id || child.operationId !== `${child.runId}-step-0001`))) throw new Error('child membership');
    if (receipt.state === 'rejected' && receipt.children.length !== 0) throw new Error('rejected membership');
  } catch { invalidReceipt(writing, recovery); }
  return { ...receipt, recovery, admitted: receipt.state === 'accepted', providerDispatchConfirmed: false, adopted: false };
}
async function imageBatches(args, context) {
  const action = args[1];
  if (action === 'prepare') {
    const request = checkBatch(await data(context)); sameFlagScope(context, request);
    let prepared;
    try { prepared = await prepareGenerationPlan({ ...context, readJSON: async value => structuredClone(value), options: { data: request.items[0], ...(context.options?.['dry-run'] ? { 'dry-run': true } : {}) } }, 'image'); }
    catch (error) { if (error && typeof error === 'object') error.details = { ...(error.details ?? {}), ...batchRecovery(request), batchSubmitted: false }; throw error; }
    if (prepared.quote.status !== 'quoted') return { kind: 'orafo-image-batch-preview', schemaVersion: 1, request, quote: prepared.quote, ready: false, effects: { runCreated: false, batchRecorded: false } };
    const item = { ...prepared.quote.items[0], calls: request.items.length };
    let quote;
    try { quote = await call(context, 'POST', '/billing/quote', { body: { items: [item] } }); }
    catch { throw new CliError('quote_unavailable', 'The complete batch quotation was not obtained; no batch was submitted.', { exitCode: 1, details: { ...batchRecovery(request), batchSubmitted: false } }); }
    checkBatchQuote(quote, request.items.length, prepared.capability.model);
    if (request.expectedQuote && canonicalMediaJSON(request.expectedQuote) !== canonicalMediaJSON(quote)) bad('The supplied original expectedQuote changed. Recover its original batch instead of replacing its request.');
    request.expectedQuote = quote; checkBatch(request, true);
    return { kind: 'orafo-image-batch-plan', schemaVersion: 1, request, requestDigest: mediaRequestDigest(request), quoteBinding: 'server-expected-quote-on-admission', preparedAt: new Date().toISOString(), recovery: batchRecovery(request), effects: { runCreated: false, batchRecorded: false, creditsReserved: false, candidateAdopted: false } };
  }
  if (action === 'submit') {
    const plan = await data(context);
    if (plan.kind !== 'orafo-image-batch-plan' || plan.schemaVersion !== 1 || !hashPattern.test(plan.requestDigest ?? '')) bad('Submit requires the complete original image-batch preparation plan.');
    const request = checkBatch(plan.request, true); sameFlagScope(context, request);
    if (mediaRequestDigest(request) !== plan.requestDigest) bad('The prepared batch request changed; its original digest no longer matches.');
    const recovery = batchRecovery(request);
    if (context.options?.['dry-run']) return { dryRun: true, request: { method: 'POST', path: '/runtime/image-batches', body: request }, recovery };
    return batchReceipt(await write(context, '/runtime/image-batches', { body: request }, recovery), request, true);
  }
  if (action === 'get') {
    const scope = scopeOptions(context); const batchId = identity(option(context.options ?? {}, 'batch-id'), args[2], 'Batch id');
    const receipt = await call(context, 'GET', `/runtime/image-batches/${batchId}`, { query: scope });
    let request;
    try { request = typeof receipt?.request === 'string' ? JSON.parse(receipt.request) : receipt?.request; }
    catch { invalidReceipt(false, { batchId, resumeCommand: `orafo image-batches get ${batchId} ${scopeArgs(scope)}` }); }
    if (!object(request) || request.batchId !== batchId || request.projectId !== scope.projectId || request.branchId !== scope.branchId) invalidReceipt(false, { batchId, resumeCommand: `orafo image-batches get ${batchId} ${scopeArgs(scope)}` });
    return batchReceipt(receipt, request, false);
  }
}

function preparedRecovery(prepared) { return { commandId: prepared.commandId, runId: prepared.runId, resumeCommand: `orafo developer-media get ${prepared.commandId} ${scopeArgs(prepared.request)}`, runCommand: `orafo developer-media run ${prepared.runId} ${scopeArgs(prepared.request)}` }; }
function preparedPlan(prepared) { return { kind: 'orafo-developer-media-plan', schemaVersion: 1, prepared, recovery: preparedRecovery(prepared), quoteBinding: 'server-preparation-input-and-quote-digests', preparationRecorded: true, runCreated: false, candidateAdopted: false }; }
function checkPrepared(prepared, expected, writing = false) {
  const recovery = { commandId: expected.commandId, runId: expected.runId, resumeCommand: `orafo developer-media get ${expected.commandId} ${scopeArgs(expected)}` };
  if (!object(prepared) || prepared.kind !== 'agent_media/v1' || prepared.schemaVersion !== 1 || prepared.commandId !== expected.commandId || expected.runId && prepared.runId !== expected.runId || expected.personaId && prepared.personaId !== expected.personaId || !uuidPattern.test(prepared.runId ?? '') || !object(prepared.request) || prepared.request.id !== prepared.runId || prepared.request.projectId !== expected.projectId || prepared.request.branchId !== expected.branchId || prepared.request.targetObjectId !== (expected.targetObjectId ?? prepared.request.targetObjectId) || expected.modality && prepared.request.modality !== expected.modality || !hashPattern.test(prepared.inputDigest ?? '') || !hashPattern.test(prepared.quoteDigest ?? '') || !hashPattern.test(prepared.sourceDigest ?? '') || !hashPattern.test(prepared.configurationId ?? '') || !nonblank(prepared.model) || prepared.quote?.model !== prepared.model || !nonblank(prepared.quote.version) || !nonblank(prepared.quote.sku) || !Number.isSafeInteger(prepared.quote.credits) || prepared.quote.credits < 1 || !object(prepared.definitionRef) || !Number.isSafeInteger(prepared.definitionRef.revision) || prepared.definitionRef.revision < 1 || !hashPattern.test(prepared.definitionRef.digest ?? '') || !nonblank(prepared.recordedAt)) invalidReceipt(writing, recovery, 'The professional preparation does not match its original scope, IDs, configuration and quote.');
  if (!uuidPattern.test(prepared.request.targetObjectId ?? '')) invalidReceipt(writing, recovery, 'The prepared target identity is invalid.');
  return prepared;
}
async function policy(context, scope, persona) {
  const value = await call(context, 'GET', prefix + '/policy', { query: { ...scope, personaId: string(persona, 'personaId') } });
  if (value?.personaId !== persona || !Array.isArray(value.capabilities) || typeof value.enabled !== 'boolean') invalidReceipt(false, scope, 'The role media policy response is incomplete.');
  return value;
}
function policyAllows(value, intent) {
  const cap = value.capabilities.find(row => row.modality === intent.modality);
  if (value.enabled !== true || cap?.enabled !== true || cap.configured !== true || !nonblank(cap.model) || !object(value.limits)) throw new CliError('media_capability_unavailable', 'The current role definition or media channel does not authorize this preparation.', { exitCode: 1 });
  const limits = value.limits;
  if (!Number.isSafeInteger(limits.maxDurationSeconds) || limits.maxDurationSeconds < 1 || intent.modality === 'image' && (!Number.isSafeInteger(limits.maxImages) || limits.maxImages < 1) || intent.modality === 'speech' && (!Number.isSafeInteger(limits.maxSpeechCharacters) || limits.maxSpeechCharacters < 1 || Array.from(intent.speech?.text ?? '').length > limits.maxSpeechCharacters) || intent.modality === 'video' && (!Number.isSafeInteger(limits.maxVideoSeconds) || limits.maxVideoSeconds < 1 || intent.video?.durationSeconds > limits.maxVideoSeconds)) bad('The intent exceeds the actual saved professional media limits.');
}
function verifyProfessionalRun(reply, scope, runId, expected, writing = false) {
  const run = reply?.run;
  const recovery = { runId, resumeCommand: `orafo developer-media run ${runId} ${scopeArgs(scope)}` };
  const binding = run?.agentMedia;
  if (!object(run) || run.id !== runId || !runStates.has(run.state) || run.scope?.projectId !== scope.projectId || run.scope?.branchId !== scope.branchId || !Array.isArray(run.scope?.objectIds) || run.scope.objectIds.length !== 1 || !uuidPattern.test(run.scope.objectIds[0] ?? '') || expected && run.scope.objectIds[0] !== expected.request.targetObjectId || !object(binding) || binding.kind !== 'agent_media/v1' || !uuidPattern.test(binding.prepareCommandId ?? '') || !hashPattern.test(binding.inputDigest ?? '') || !hashPattern.test(binding.quoteDigest ?? '') || expected && (binding.prepareCommandId !== expected.commandId || binding.inputDigest !== expected.inputDigest || binding.quoteDigest !== expected.quoteDigest)) invalidReceipt(writing, recovery);
  return reply;
}
async function developerMedia(args, context) {
  const action = args[1];
  if (action === 'policy') return policy(context, scopeOptions(context), option(context.options ?? {}, 'persona', 'persona-id'));
  if (action === 'prepare') {
    const intent = await data(context);
    id(intent.commandId, 'commandId'); id(intent.runId, 'runId'); id(intent.projectId, 'projectId'); id(intent.branchId, 'branchId'); id(intent.targetObjectId, 'targetObjectId'); sameFlagScope(context, intent);
    contract('POST', prefix + '/prepare', { body: intent });
    const scope = { projectId: intent.projectId, branchId: intent.branchId };
    policyAllows(await policy(context, scope, intent.personaId), intent);
    const recovery = { commandId: intent.commandId, runId: intent.runId, resumeCommand: `orafo developer-media get ${intent.commandId} ${scopeArgs(scope)}` };
    if (context.options?.['dry-run']) return { dryRun: true, request: { method: 'POST', path: prefix + '/prepare', body: intent }, recovery, preparationRecorded: false, runCreated: false };
    const prepared = checkPrepared(await write(context, prefix + '/prepare', { body: intent }, recovery), intent, true);
    return preparedPlan(prepared);
  }
  if (action === 'get') {
    const scope = scopeOptions(context); const commandId = identity(option(context.options ?? {}, 'command-id'), args[2], 'Command id');
    return preparedPlan(checkPrepared(await call(context, 'GET', `${prefix}/prepares/${commandId}`, { query: scope }), { ...scope, commandId }));
  }
  if (action === 'admit') {
    const plan = await data(context);
    if (plan.kind !== 'orafo-developer-media-plan' || plan.schemaVersion !== 1 || !object(plan.prepared?.request)) bad('Admission requires the original professional-media preparation plan.');
    const expected = plan.prepared; const scope = { projectId: expected.request.projectId, branchId: expected.request.branchId };
    id(scope.projectId, 'projectId'); id(scope.branchId, 'branchId'); id(expected.commandId, 'commandId'); id(expected.runId, 'runId'); sameFlagScope(context, scope);
    checkPrepared(expected, { ...scope, commandId: expected.commandId, runId: expected.runId });
    const current = checkPrepared(await call(context, 'GET', `${prefix}/prepares/${expected.commandId}`, { query: scope }), { ...scope, commandId: expected.commandId, runId: expected.runId });
    if (canonicalMediaJSON(current) !== canonicalMediaJSON(expected)) bad('The displayed preparation is not the exact original stored preparation; admission was not sent.');
    const input = { body: { prepareCommandId: expected.commandId, inputDigest: expected.inputDigest, quoteDigest: expected.quoteDigest }, query: scope };
    contract('POST', prefix + '/admit', input);
    if (context.options?.['dry-run']) return { dryRun: true, request: { method: 'POST', path: prefix + '/admit', ...input }, recovery: preparedRecovery(expected) };
    return verifyProfessionalRun(await write(context, prefix + '/admit', input, preparedRecovery(expected)), scope, expected.runId, expected, true);
  }
  if (action === 'run') {
    const scope = scopeOptions(context); const runId = identity(option(context.options ?? {}, 'run-id', 'id'), args[2], 'Run id');
    const reply = verifyProfessionalRun(await call(context, 'GET', `${prefix}/runs/${runId}`, { query: scope }), scope, runId);
    if (!Array.isArray(reply.files) || typeof reply.retrievalAvailable !== 'boolean') invalidReceipt(false, { runId }, 'The original professional media files were not read completely.');
    for (const file of reply.files) {
      if (!uuidPattern.test(file.assetId ?? '') || !uuidPattern.test(file.takeId ?? '') || !hashPattern.test(file.sha256 ?? '') || !Number.isSafeInteger(file.size) || file.size < 1 || !/^(image|audio|video)\//.test(file.mimeType ?? '') || file.url !== `/api/v1/assets/${file.assetId}/file` || !reply.run.result?.artifactRefs?.includes(`take:${file.takeId}`)) invalidReceipt(false, { runId }, 'A media file is not bound to the original retained Take and asset.');
    }
    return { ...reply, complete: reply.run.state === 'succeeded' && reply.files.length > 0, candidateAdopted: false };
  }
}

export async function handleMediaWorkflow(args, context) {
  context = { ...context, options: context.options ?? {} };
  if (args[0] === 'image-batches') { const value = await imageBatches(args, context); if (value !== undefined) return result(value); }
  if (args[0] === 'developer-media') { const value = await developerMedia(args, context); if (value !== undefined) return result(value); }
  return undefined;
}
