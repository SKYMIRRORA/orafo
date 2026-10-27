import { randomUUID } from 'node:crypto';
import { setTimeout as delay } from 'node:timers/promises';
import { CliError } from './client.mjs';
import { creativeCommandDefinitions } from './workflow-registry.mjs';

export const MAX_WAIT_TIMER_MS = 2_147_483_647;
export const workflowOptions = [...new Set(creativeCommandDefinitions().flatMap(item => item.options))];
// Preserve the original SDK export. Complete per-command flag types are
// discovered through commands/registry, which also include all and dry-run.
export const workflowBooleanOptions = ['wait', 'replace-selected'];
export const workflowHelp = `Creative workflows:
  projects list | create --name NAME [--kind narrative] | get PROJECT_ID
  entities list|get|create|update --project ID [--entity ID] [--type shot] [--title TEXT]
  runtime capabilities | tools | skills | usage [--project ID]
  runtime list --project ID [--branch ID] [--limit 1..100] [--cursor CURSOR] | --all
  runtime run --data @request.json [--wait]
  runtime get|inspect|events|inputs|attempts RUN_ID [--after SEQ]
  runtime input RUN_ID --data @input.json
  runtime cancel RUN_ID [--message-id UUID] [--expected-plan-revision N]
  runtime wait RUN_ID [--wait-timeout 120000] [--poll-interval 1000]
  generate text|image|video|speech --project ID --prompt TEXT [--entity ID] [--wait]
    image: --size 1024x1024 [--reference-asset-ids '["asset-id"]']
    video: --duration-seconds 4 --ratio 16:9 --resolution 768P
    pinned reference: --entity ID --reference-inputs JSON --expected-reference-model MODEL
      --expected-brief-digest SHA256 (from the reviewed GET /runtime/reference-inputs response)
    speech (also audio/tts): --text TEXT [--voice VOICE] [--language Chinese]
  candidates list --project ID [--entity ID]
  candidates select TAKE_ID --project ID [--replace-selected] | clear --entity ID --project ID
  commands send --project ID --data @command.json
  generate prepare image|video|speech|text --project ID --prompt TEXT
  tasks prepare|submit|inspect|recover|list (private original-request journal)
  image-batches prepare|submit|get (2..4 same-card images, exact whole-batch quote)
  developer-media policy|prepare|get|admit|run (original developer media admission)
  uploads upload|resume --upload-id UUID --source-file FILE --project ID --branch ID
  uploads list|get|cancel | assets download ASSET_ID --project ID --branch ID --output NEW_FILE
  exports plan|create|get|cancel|download|subtitles --project ID --branch ID --schema-version 2..6
  exports project --project ID --branch ID --format zip --output NEW_FILE
  events read --project ID --stream project|collaboration [--cursor INT64_STRING]
  workflows list --all | show "COMMAND ACTION" | coverage
JSON options accept inline JSON, @file, or - (stdin). Generation creates candidates;
adoption is explicit. Cross-media replacement requires --replace-selected. Adoption changes
the card selection; existing timeline clips retain their takes. Waiting uses GET only;
failed or cancelled runs exit nonzero, and paused or uncertain runs return a resume command.`;

const terminal = new Set(['succeeded', 'failed', 'cancelled']);
const attention = new Set(['waiting_input', 'waiting_approval', 'waiting_external', 'paused', 'interrupted']);
const runStates = new Set([...terminal, ...attention, 'queued', 'running', 'pausing', 'cancel_requested']);
export const MAX_RUN_LIST_PAGES = 100;
export const MAX_RUN_LIST_ITEMS = 10000;
export const MAX_RUN_LIST_BYTES = 16 * 1024 * 1024;
const encoded = value => encodeURIComponent(value);
const result = data => ({ handled: true, data });

function problem(message, code = 'INVALID_ARGUMENT', details) {
  return new CliError(code, message, { exitCode: code === 'INVALID_ARGUMENT' ? 2 : 1, ...(details ? { details } : {}) });
}

function option(options, ...keys) {
  const values = keys.filter(key => options[key] !== undefined);
  if (values.some(key => options[key] !== options[values[0]])) throw problem(`${values.map(key => `--${key}`).join(' and ')} disagree.`);
  return values.length ? options[values[0]] : undefined;
}

function identity(flag, positional, label) {
  if (flag !== undefined && positional !== undefined && flag !== positional) throw problem(`${label} and its positional argument disagree.`);
  return flag ?? positional;
}

function assignField(body, key, value, label = key) {
  if (value === undefined) return;
  if (body[key] !== undefined) throw problem(`${label} is supplied in both --data and an option.`);
  body[key] = value;
}

function allowedFields(body, fields, label) {
  const unknown = Object.keys(body).filter(key => !fields.includes(key));
  if (unknown.length) throw problem(`${label} does not accept ${unknown.join(', ')}.`);
}

function string(value, label) {
  if (typeof value !== 'string' || !value.trim()) throw problem(`${label} is required.`);
  return value;
}

function number(value, label, fallback, min = 0) {
  if (value === undefined) return fallback;
  if (value === '' || typeof value === 'boolean') throw problem(`${label} must be an integer >= ${min}.`);
  const parsed = Number(value);
  if (!Number.isSafeInteger(parsed) || parsed < min) throw problem(`${label} must be an integer >= ${min}.`);
  return parsed;
}

async function json(context, value, fallback) {
  if (value === undefined) return fallback;
  return context.readJSON(value);
}

function object(value, label) {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw problem(`${label} must be a JSON object.`);
  return value;
}

function projectID(options, fallback) {
  return string(identity(option(options, 'project', 'project-id'), fallback, '--project'), '--project');
}

function branchID(options) {
  const value = option(options, 'branch', 'branch-id');
  return value === undefined ? undefined : string(value, 'Branch id');
}
function entityID(options, fallback) {
  const value = identity(option(options, 'entity', 'entity-id', 'target', 'target-object-id'), fallback, 'Entity id');
  return value === undefined ? undefined : string(value, 'Entity id');
}
function runID(options, fallback) { return string(identity(option(options, 'run-id', 'id'), fallback, 'Run id'), 'Run id'); }
function queryBranch(options) { return branchID(options) ? { branchId: branchID(options) } : {}; }
function unwrapRun(value) { return value?.run ?? value; }

async function snapshot(context, id) {
  const saved = await context.client.request('GET', `/projects/${encoded(id)}`, { query: queryBranch(context.options) });
  if (saved?.project?.id !== id || branchID(context.options) && saved.project.branchId !== branchID(context.options)) throw problem('The returned project snapshot does not match the requested scope.', 'SCOPE_MISMATCH');
  return saved;
}

async function resolvedBranch(context, project) {
  return branchID(context.options) ?? string((await snapshot(context, project)).project?.branchId, 'Project branch id');
}

function verifyRunScope(context, run, id) {
  if (!run || typeof run !== 'object' || Array.isArray(run) || typeof run.id !== 'string' || !run.id) throw problem('The original run receipt is missing its identity; query that same run again.', 'RUN_RECEIPT_INVALID', recovery(id));
  if (run.id !== id) throw problem('The returned run id differs from the requested run.', 'SCOPE_MISMATCH', recovery(id));
  if (!runStates.has(run.state)) throw problem('The original run receipt has an unknown or missing state; do not infer completion.', 'RUN_RECEIPT_INVALID', recovery(id));
  const project = context.expectedRunScope?.projectId ?? option(context.options, 'project', 'project-id');
  const branch = context.expectedRunScope?.branchId ?? branchID(context.options);
  if (project && run?.scope?.projectId !== project || branch && run?.scope?.branchId !== branch) throw problem('The run is outside the requested project or branch.', 'SCOPE_MISMATCH', recovery(id));
  const target = context.expectedRunScope?.targetObjectId;
  if (target && (!Array.isArray(run.scope?.objectIds) || run.scope.objectIds.length !== 1 || run.scope.objectIds[0] !== target)) throw problem('The accepted run target differs from the submitted target.', 'SCOPE_MISMATCH', recovery(id));
  return run;
}

async function readRun(context, id) {
  try { return verifyRunScope(context, unwrapRun(await context.client.request('GET', `/runtime/runs/${encoded(id)}`, context.signal ? { signal: context.signal } : undefined)), id); }
  catch (error) {
    if (error && typeof error === 'object') error.details = { ...(error.details ?? {}), ...recovery(id) };
    throw error;
  }
}

function recovery(id) { return { runId: id, resumeCommand: `orafo runtime wait ${id}` }; }

// Keep the caller's durable operation identity available after a lost response. No
// mutation is retried here: an unknown provider outcome must be inspected first.
async function mutate(context, path, body, details = {}, headers) {
  try { return await context.client.request('POST', path, { body, ...(headers ? { headers } : {}) }); }
  catch (error) {
    if (error && typeof error === 'object') error.details = { ...(error.details ?? {}), ...details };
    throw error;
  }
}

function waitSettings(options) {
  const settings = {
    timeout: number(options['wait-timeout'], '--wait-timeout', 120000),
    interval: number(options['poll-interval'], '--poll-interval', 1000, 1),
  };
  // Node converts larger timer delays to 1 ms. Reject before the first read or
  // generation dispatch so a long requested interval cannot become rapid polls.
  if (settings.timeout > MAX_WAIT_TIMER_MS || settings.interval > MAX_WAIT_TIMER_MS) throw problem(`Wait timeout and poll interval must not exceed ${MAX_WAIT_TIMER_MS} ms.`);
  return settings;
}

export async function waitForRun(context, id, initial) {
  const options = context.options ?? {};
  context = { ...context, options };
  const { timeout, interval } = waitSettings(options);
  const started = Date.now();
  let run = initial;
  while (true) {
    if (context.signal?.aborted) throw problem('Waiting was cancelled; the platform run was not cancelled.', 'request_cancelled', recovery(id));
    if (!run) run = await readRun(context, id);
    else verifyRunScope(context, run, id);
    if (context.signal?.aborted) throw problem('Waiting was cancelled; the platform run was not cancelled.', 'request_cancelled', recovery(id));
    if (terminal.has(run?.state)) {
      const finished = { run, complete: true, ...recovery(id) };
      if (run.state !== 'succeeded') throw problem(`Run ${run.state}; inspect the original run before deciding the next action.`, run.state === 'failed' ? 'RUN_FAILED' : 'RUN_CANCELLED', finished);
      return finished;
    }
    if (attention.has(run?.state)) return { run, complete: false, needsAttention: true, ...recovery(id) };
    const remaining = timeout - (Date.now() - started);
    if (remaining <= 0) throw problem('Run is still pending; resume waiting with the same run id.', 'RUN_WAIT_TIMEOUT', { run, ...recovery(id) });
    try { await delay(Math.min(interval, remaining), undefined, context.signal ? { signal: context.signal } : undefined); }
    catch (error) {
      if (context.signal?.aborted) throw problem('Waiting was cancelled; the platform run was not cancelled.', 'request_cancelled', recovery(id));
      throw error;
    }
    run = undefined;
  }
}

export async function prepareGeneration(context, modality, prompt) {
  const options = context.options ?? {};
  context = { ...context, options };
  if (options.wait) waitSettings(options);
  const supplied = options.data !== undefined;
  let body, capability;
  if (supplied) {
    body = { ...object(await json(context, options.data), '--data') };
    if (modality && body.modality && body.modality !== modality) throw problem('The generation subcommand and --data modality disagree.');
    if (modality && !body.modality) body.modality = modality;
    body.id = identity(option(options, 'id', 'run-id'), body.id, 'Run id') ?? randomUUID();
    if (option(options, 'project', 'project-id') !== undefined) body.projectId = projectID(options, body.projectId);
    if (branchID(options) !== undefined) body.branchId = identity(branchID(options), body.branchId, 'Branch id');
  } else {
    modality = modality ?? options.modality ?? 'text';
    if (modality === 'audio' || modality === 'tts') modality = 'speech';
    if (!['text', 'image', 'speech', 'video'].includes(modality)) throw problem('Choose text, image, video, or speech.');
    const goal = string(identity(option(options, 'goal', 'prompt', 'text'), prompt, 'Prompt'), '--prompt');
    const project = projectID(options);
    body = {
      id: option(options, 'id', 'run-id') ?? randomUUID(),
      projectId: project,
      branchId: await resolvedBranch(context, project),
      ...(entityID(options) ? { targetObjectId: entityID(options) } : {}),
      goal,
      modality,
      mode: options.mode ?? 'delegate',
      budget: { maxSteps: 1, ...(modality === 'image' ? { maxImages: 1 } : {}), ...(modality === 'video' ? { maxVideos: 1 } : {}), ...(modality === 'speech' ? { maxAudio: 1 } : {}) },
    };
    if (options['session-id']) body.sessionId = options['session-id'];
    if (options['skill-ref']) body.skillRef = options['skill-ref'];
    if (options.budget !== undefined) body.budget = object(await json(context, options.budget), '--budget');
    for (const [flag, key] of [['max-steps', 'maxSteps'], ['max-images', 'maxImages'], ['max-audio', 'maxAudio'], ['max-videos', 'maxVideos'], ['max-output-tokens', 'maxOutputTokens'], ['max-duration-seconds', 'maxDurationSeconds']]) {
      if (options[flag] !== undefined) body.budget[key] = number(options[flag], `--${flag}`);
    }
    if (options['reference-inputs'] !== undefined) body.referenceInputs = await json(context, options['reference-inputs']);
    if (options['reference-asset-ids'] !== undefined) body.referenceAssetIds = await json(context, options['reference-asset-ids']);
    if (body.referenceInputs !== undefined && !Array.isArray(body.referenceInputs)) throw problem('--reference-inputs must be a JSON array.');
    if (body.referenceInputs?.length) {
      if (!['image', 'video'].includes(modality)) throw problem('Pinned reference inputs are supported only for image or video generation.');
      if (body.referenceInputs.length !== 1 || !body.targetObjectId || body.mode !== 'delegate' || body.budget.maxSteps !== 1 || body.skillRef) throw problem('Pinned reference generation requires exactly one input, one --entity target, delegate mode, and maxSteps 1 without a skill.');
      body.expectedReferenceModel = string(options['expected-reference-model'], '--expected-reference-model from the reviewed GET /runtime/reference-inputs response');
      body.expectedBriefDigest = string(options['expected-brief-digest'], '--expected-brief-digest from the reviewed GET /runtime/reference-inputs response');
      if (!/^[0-9a-f]{64}$/.test(body.expectedBriefDigest)) throw problem('--expected-brief-digest must be the 64-character lowercase SHA256 returned by the reviewed reference-inputs response.');
    } else if (options['expected-reference-model'] !== undefined || options['expected-brief-digest'] !== undefined) throw problem('Reference review model and digest require nonempty --reference-inputs.');
    if (body.referenceAssetIds !== undefined && (!Array.isArray(body.referenceAssetIds) || body.referenceAssetIds.length < 1 || body.referenceAssetIds.length > 3 || body.referenceAssetIds.some(id => typeof id !== 'string' || !id))) throw problem('--reference-asset-ids must contain 1 to 3 asset ids.');
    const capabilities = await context.client.request('GET', '/runtime/capabilities');
    const capabilityID = modality === 'speech' ? 'audio.tts'
      : modality === 'image' && options['image-edit'] !== undefined ? 'image.edit'
      : modality === 'image' && body.referenceAssetIds ? 'image.multireference'
      : body.referenceInputs?.length && modality === 'video' ? 'video.first_frame'
      : body.referenceInputs?.length && modality === 'image' ? 'image.reference'
      : `${modality}.generate`;
    capability = capabilities.capabilities?.find(row => row.id === capabilityID && row.available);
    if (!capability) throw problem(`${capabilityID} is not available on this platform.`, 'CAPABILITY_UNAVAILABLE');
    if (body.referenceInputs?.length && capability.model !== undefined && capability.model !== body.expectedReferenceModel) throw problem('The reference model differs from the reviewed model. Review GET /runtime/reference-inputs again before generation.', 'REFERENCE_MODEL_CONFLICT');
    if (modality === 'image') {
      body.size = options.size ?? '1024x1024';
      if (body.referenceAssetIds && !capabilities.capabilities?.some(row => row.id === 'image.multireference' && row.available)) throw problem('image.multireference is not available on this platform.', 'CAPABILITY_UNAVAILABLE');
      if (options['image-edit'] !== undefined) {
        if (!capabilities.capabilities?.some(row => row.id === 'image.edit' && row.available)) throw problem('image.edit is not available on this platform.', 'CAPABILITY_UNAVAILABLE');
        if (body.referenceAssetIds || body.referenceInputs) throw problem('Image edit cannot be combined with reference inputs.');
        const edit = object(await json(context, options['image-edit']), '--image-edit');
        if (Object.keys(edit).some(key => !['sourceAssetId', 'sourceTakeId', 'maskAssetId'].includes(key))) throw problem('--image-edit accepts sourceAssetId, sourceTakeId, and maskAssetId only.');
        if (['budget', 'max-steps', 'max-images', 'max-audio', 'max-videos', 'max-output-tokens', 'max-duration-seconds'].some(key => options[key] !== undefined)) throw problem('Image edit uses a fixed verified budget; custom budget options are not supported.');
        body.imageEdit = Object.fromEntries(['sourceAssetId', 'sourceTakeId', 'maskAssetId'].map(key => [key, string(edit[key], key)]));
        body.admissionVersion = 1;
        body.sessionId ??= body.id;
        body.budget = { maxSteps: 1, maxImages: 1, maxAudio: 0, maxVideos: 0, maxOutputTokens: 500, maxDurationSeconds: 900 };
      }
    }
    if (modality === 'video') {
      const durationSeconds = number(option(options, 'duration-seconds', 'duration'), '--duration-seconds', capability.parameters?.durationSeconds?.default ?? (capability.model === 'MiniMax-H3-Max' ? 5 : 4), 1);
      const ratio = options.ratio ?? capability.parameters?.ratio?.default ?? '16:9';
      if (ratio === 'adaptive' && !body.referenceInputs?.length) throw problem('adaptive video requires existing pinned referenceInputs; provide --reference-inputs or choose a supported ratio.');
      body.video = { durationSeconds, resolution: options.resolution ?? '768P', ratio };
      for (const [key, value] of Object.entries(body.video)) {
        const control = capability.parameters?.[key];
        if (control?.options && !control.options.includes(value)) throw problem(`Video ${key} is not supported by the configured capability.`);
        if (control?.minimum !== undefined && value < control.minimum || control?.maximum !== undefined && value > control.maximum) throw problem(`Video ${key} is outside the configured capability range.`);
      }
    }
    if (modality === 'speech') {
      const text = options.text ?? goal;
      if (!text.trim() || Array.from(text).length > 600) throw problem('Speech text must contain 1 to 600 characters.');
      const voice = options.voice ?? capability.parameters?.voice?.default;
      body.speech = { text, voice: string(voice, '--voice or the live audio.tts default voice'), language: options.language ?? 'Chinese' };
    }
  }
  string(body.projectId, 'projectId');
  string(body.goal, 'goal');
  if (Buffer.byteLength(body.goal, 'utf8') > 32000) throw problem('goal must be at most 32000 UTF-8 bytes.');
  string(body.id, 'Run id');
  return { request: body, ...(capability ? { capability } : {}) };
}

async function createRun(context, modality, prompt) {
  const { request: body } = await prepareGeneration(context, modality, prompt);
  const id = body.id;
  const expectedRunScope = { projectId: body.projectId, ...(body.branchId ? { branchId: body.branchId } : {}), ...(body.targetObjectId ? { targetObjectId: body.targetObjectId } : {}) };
  const scopedContext = { ...context, expectedRunScope };
  const data = await mutate(context, '/runtime/runs', body, { ...recovery(id), ...expectedRunScope });
  if (context.options?.['dry-run']) return data;
  try { verifyRunScope(scopedContext, unwrapRun(data), id); }
  catch (cause) {
    const error = problem('The generation receipt cannot be matched to the submitted run. Query the original id before any further action.', 'unknown_outcome', { ...recovery(id), ...expectedRunScope, receiptProblem: cause.code });
    error.exitCode = 3; error.outcome = 'unknown';
    throw error;
  }
  return context.options?.wait ? waitForRun(scopedContext, id, unwrapRun(data)) : data;
}

function runCursor(value, label) {
  if (value === undefined) return undefined;
  if (typeof value !== 'string' || !value || Buffer.byteLength(value, 'utf8') > 1024 || /[\u0000-\u0020\u007f]/.test(value)) throw problem(`${label} must be a nonempty opaque cursor of at most 1024 UTF-8 bytes.`);
  return value;
}

export async function listRunPages(context) {
  const options = context.options ?? {};
  context = { ...context, options };
  const project = projectID(options);
  const limit = number(options.limit, '--limit', 100, 1);
  if (limit > 100) throw problem('--limit cannot exceed 100.');
  const initialCursor = runCursor(options.cursor, '--cursor');
  if (options.all !== undefined && typeof options.all !== 'boolean') throw problem('--all must be a boolean.');
  if (context.signal?.aborted) throw problem('Run listing was cancelled; no platform task was cancelled.', 'request_cancelled');
  const branch = await resolvedBranch(context, project);
  const seenCursors = new Set(initialCursor ? [initialCursor] : []), seenRuns = new Set(), runs = [];
  let cursor = initialCursor, totalBytes = 0;
  for (let pageNumber = 1; pageNumber <= MAX_RUN_LIST_PAGES; pageNumber++) {
    if (context.signal?.aborted) throw problem('Run listing was cancelled; no platform task was cancelled.', 'request_cancelled');
    const page = await context.client.request('GET', '/runtime/runs', { query: { projectId: project, branchId: branch, ...(options.limit !== undefined ? { limit } : {}), ...(cursor ? { cursor } : {}) }, ...(context.signal ? { signal: context.signal } : {}) });
    const invalid = () => problem('The original run page is incomplete or does not advance. Read the original scope again; no task was started.', 'RUN_PAGE_INVALID', { projectId: project, branchId: branch });
    if (!page || typeof page !== 'object' || Array.isArray(page) || !Array.isArray(page.runs) || page.runs.length > limit) throw invalid();
    let next;
    try { next = page.nextCursor === '' ? undefined : runCursor(page.nextCursor, 'Returned nextCursor'); } catch { throw invalid(); }
    if (next && (!page.runs.length || seenCursors.has(next))) throw invalid();
    for (const run of page.runs) {
      if (!run || typeof run !== 'object' || Array.isArray(run) || typeof run.id !== 'string' || !run.id || run.scope?.projectId !== project || run.scope?.branchId !== branch || seenRuns.has(run.id)) throw invalid();
      seenRuns.add(run.id);
    }
    if (!options.all) return page;
    const pageBytes = Buffer.byteLength(JSON.stringify(page.runs), 'utf8');
    if (totalBytes + pageBytes > MAX_RUN_LIST_BYTES) throw problem('Run history exceeds the bounded all-pages byte limit; read explicit cursor pages instead.', 'RUN_LIST_LIMIT', { projectId: project, branchId: branch, pageCursor: cursor ?? null, pagesRead: pageNumber - 1, itemsRead: runs.length, maxBytes: MAX_RUN_LIST_BYTES });
    totalBytes += pageBytes;
    runs.push(...page.runs);
    if (!next) return { runs, complete: true, pagesRead: pageNumber, scope: { projectId: project, branchId: branch }, ...(initialCursor ? { startingCursor: initialCursor } : {}) };
    if (pageNumber === MAX_RUN_LIST_PAGES || runs.length >= MAX_RUN_LIST_ITEMS) throw problem('Run history exceeds the bounded all-pages view; continue with cursor pages.', 'RUN_LIST_LIMIT', { projectId: project, branchId: branch, nextCursor: next, pagesRead: pageNumber, itemsRead: runs.length });
    seenCursors.add(next); cursor = next;
  }
}

async function commandEnvelope(context, project, source, saved) {
  if (source.projectId && source.projectId !== project) throw problem('The command projectId and --project disagree.');
  const body = { ...source, projectId: project };
  body.commandId = identity(context.options['command-id'], body.commandId, 'Command id') ?? randomUUID();
  body.correlationId = identity(context.options['correlation-id'], body.correlationId, 'Correlation id') ?? randomUUID();
  if (branchID(context.options) !== undefined) body.branchId = identity(branchID(context.options), body.branchId, 'Branch id');
  body.schemaVersion ??= 1;
  if (!body.workspaceId || !body.actor) {
    const session = await context.client.request('GET', '/auth/session');
    body.workspaceId ??= string(session.workspace?.id, 'Authenticated workspace id');
    body.actor ??= { kind: 'user', id: string(session.user?.id, 'Authenticated actor id') };
  }
  if (!body.branchId) {
    saved ??= await snapshot(context, project);
    body.branchId = string(saved.project?.branchId, 'Project branch id');
  }
  if (!body.scope) throw problem('Command scope is required; pass --scope or include scope in --data.');
  if (!body.expectedRevisions) throw problem('Command expectedRevisions are required; provide the revisions read from the project snapshot.');
  string(body.type, 'Command type');
  if (body.type.startsWith('asset.')) throw problem('asset.* commands require the verified upload/import endpoints.');
  return body;
}

async function sendCommand(context, project, source, saved) {
  const body = await commandEnvelope(context, project, source, saved);
  return mutate(context, `/projects/${encoded(project)}/commands`, body, { commandId: body.commandId, projectId: project, branchId: body.branchId, resumeCommand: `orafo projects get ${project} --branch ${body.branchId}` });
}

async function entities(args, context) {
  const options = context.options;
  const action = args[1] ?? 'list';
  if (!['list', 'get', 'create', 'update'].includes(action)) return undefined;
  const project = projectID(options);
  const source = ['create', 'update'].includes(action) ? { ...object(await json(context, options.data, {}), '--data') } : {};
  allowedFields(source, action === 'create' ? ['id', 'type', 'title', 'content', 'properties', 'x', 'y'] : ['id', 'title', 'content', 'properties'], `entity.${action}`);
  if (action === 'update' && options.type !== undefined) throw problem('Entity type is immutable; --type is accepted only for list or create.');
  const saved = await snapshot(context, project);
  if (action === 'list') return { items: (saved.entities ?? []).filter(row => !options.type || row.type === options.type) };
  const requestedId = identity(entityID(options, args[2]), options.id, 'Entity id');
  const id = identity(requestedId, source.id, 'Entity id') ?? (action === 'create' ? randomUUID() : undefined);
  string(id, 'Entity id');
  const entity = saved.entities?.find(row => row.id === id);
  if (action === 'get') {
    if (!entity) throw problem('Entity is not present in this project branch.', 'NOT_FOUND');
    return entity;
  }
  if (action === 'update' && !entity) throw problem('Entity is not present in this project branch.', 'NOT_FOUND');
  if (action === 'create' && entity) throw problem('Entity already exists in this project branch.', 'CONFLICT');
  const payload = { ...source, id };
  for (const key of ['type', 'title', 'content']) assignField(payload, key, options[key], `--${key}`);
  if (action === 'create') {
    payload.type ??= 'shot';
    payload.title ??= 'Untitled';
    for (const key of ['x', 'y']) {
      assignField(payload, key, options[key] === undefined ? undefined : Number(options[key]), `--${key}`);
      if (payload[key] !== undefined && (typeof payload[key] !== 'number' || !Number.isFinite(payload[key]) || options[key] === '')) throw problem('Entity position must be finite numbers.');
    }
  }
  assignField(payload, 'properties', await json(context, options.properties), '--properties');
  if (payload.properties !== undefined) payload.properties = { ...(action === 'update' ? entity.properties ?? {} : {}), ...object(payload.properties, 'properties') };
  if (action === 'update' && Object.keys(payload).length === 1) throw problem('Entity update requires title, content, or properties.');
  return sendCommand(context, project, { type: `entity.${action}`, scope: { entityIds: [id] }, expectedRevisions: action === 'create' ? {} : { [id]: entity.revision }, payload }, saved);
}

async function candidates(args, context) {
  const options = context.options;
  const action = args[1] ?? 'list';
  if (!['list', 'select', 'adopt', 'clear'].includes(action)) return undefined;
  const project = projectID(options);
  const saved = await snapshot(context, project);
  const target = entityID(options);
  const rows = (saved.takes ?? []).filter(row => !target || row.entityId === target);
  if (action === 'list') return { takes: rows.filter(row => !options.status || row.status === options.status), assets: saved.assets ?? [] };
  const takeId = identity(option(options, 'take', 'take-id'), action === 'clear' ? undefined : args[2], 'Take id');
  const take = saved.takes?.find(row => row.id === takeId);
  const entityId = action === 'clear' ? string(identity(target, args[2], 'Entity id'), 'Entity id') : string(take?.entityId, 'A take in this project branch');
  if (target && target !== entityId) throw problem('The requested take belongs to another entity.');
  const entity = saved.entities?.find(row => row.id === entityId);
  if (!entity) throw problem('The take target is not present in this project branch.', 'NOT_FOUND');
  if (action !== 'clear' && !options['replace-selected']) {
    const category = row => {
      const mime = saved.assets?.find(asset => asset.id === row.assetId)?.mimeType;
      return /^audio\//.test(mime) ? 'audio' : /^(image|video)\//.test(mime) ? 'visual' : undefined;
    };
    const replaced = (saved.takes ?? []).filter(row => row.entityId === entityId && row.selected && row.id !== take.id);
    if (replaced.some(row => !category(row) || !category(take) || category(row) !== category(take))) throw problem('Selecting this take would clear an adopted take of another or unknown media kind. Inspect the selected takes and use --replace-selected only to explicitly replace them.', 'SELECTION_REPLACEMENT_REQUIRED', { takeId: take.id, replacedTakeIds: replaced.map(row => row.id) });
  }
  const expectedRevisions = { [entityId]: entity.revision };
  if (action === 'clear') for (const row of saved.takes ?? []) { if (row.entityId === entityId && row.selected) expectedRevisions[row.id] = row.revision; }
  else expectedRevisions[take.id] = take.revision;
  return sendCommand(context, project, { type: action === 'clear' ? 'take.clear' : 'take.select', scope: { entityIds: [entityId] }, expectedRevisions, payload: action === 'clear' ? { entityId } : { id: take.id } }, saved);
}

async function runtime(args, context) {
  const options = context.options;
  const action = args[1];
  if (['capabilities', 'tools', 'skills', 'usage'].includes(action)) return context.client.request('GET', `/runtime/${action}`, { query: option(options, 'project', 'project-id') ? { projectId: projectID(options) } : {} });
  if (action === 'list') {
    return listRunPages(context);
  }
  if (action === 'run' || action === 'create') return createRun(context, undefined, args[2]);
  if (!['get', 'inspect', 'events', 'inputs', 'attempts', 'input', 'cancel', 'wait'].includes(action)) return undefined;
  const id = runID(options, args[2]);
  const path = `/runtime/runs/${encoded(id)}`;
  if (action === 'wait') return waitForRun(context, id);
  if (['get', 'inspect'].includes(action)) return readRun(context, id);
  const scopedRun = option(options, 'project', 'project-id') !== undefined || branchID(options) !== undefined ? await readRun(context, id) : undefined;
  if (['events', 'inputs', 'attempts'].includes(action)) return context.client.request('GET', `${path}/${action}`, { query: action === 'events' && options.after !== undefined ? { after: number(options.after, '--after') } : {} });
  const body = { ...object(await json(context, options.data, {}), '--data') };
  body.messageId = identity(options['message-id'], body.messageId, 'Message id') ?? randomUUID();
  if (action === 'cancel') {
    if (body.kind !== undefined && body.kind !== 'cancel') throw problem('runtime cancel cannot submit a different input kind.');
    body.kind = 'cancel';
  } else assignField(body, 'kind', options.kind, '--kind');
  string(body.kind, 'Input kind');
  assignField(body, 'text', options.text, '--text');
  assignField(body, 'expectedPlanRevision', options['expected-plan-revision'] === undefined ? undefined : number(options['expected-plan-revision'], '--expected-plan-revision', undefined, 1), '--expected-plan-revision');
  if (body.expectedPlanRevision === undefined) {
    const run = scopedRun ?? await readRun(context, id);
    body.expectedPlanRevision = run.planRevision;
  }
  number(body.expectedPlanRevision, 'expectedPlanRevision', undefined, 1);
  return mutate(context, `${path}/inputs`, body, { messageId: body.messageId, ...recovery(id) });
}

export async function handleWorkflow(args, context) {
  const options = context.options ?? {};
  context = { ...context, options };
  const group = args[0];
  if (group === 'projects' || group === 'project') {
    const action = args[1] ?? 'list';
    if (action === 'list') return result(await context.client.request('GET', '/projects'));
    if (action === 'get' || action === 'inspect') return result(await snapshot(context, projectID(options, args[2])));
    if (action === 'create') {
      const body = { ...object(await json(context, options.data, {}), '--data') };
      allowedFields(body, ['name', 'kind', 'description'], 'Project creation');
      assignField(body, 'name', identity(options.name, args[2], '--name'), '--name');
      string(body.name, '--name');
      assignField(body, 'kind', options.kind, '--kind');
      assignField(body, 'description', options.description, '--description');
      body.kind ??= 'narrative';
      body.description ??= '';
      const operationId = options['operation-id'] ?? randomUUID();
      return result(await mutate(context, '/projects', body, { operationId, resumeCommand: `orafo projects receipt ${operationId}` }, { 'Idempotency-Key': operationId }));
    }
    if (action === 'receipt') return result(await context.client.request('GET', `/project-creation-requests/${encoded(string(identity(options['operation-id'], args[2], 'Operation id'), 'Operation id'))}`));
  }
  if (group === 'generate') {
    const modality = args[1] === 'audio' || args[1] === 'tts' ? 'speech' : args[1];
    if (!['text', 'image', 'video', 'speech'].includes(modality)) throw problem('generate requires text, image, video, or speech.');
    return result(await createRun(context, modality, args.slice(2).join(' ') || undefined));
  }
  if (group === 'runtime' || group === 'runs' || group === 'run') {
    const data = await runtime(args, context);
    if (data !== undefined) return result(data);
  }
  if (group === 'entities' || group === 'entity') {
    const data = await entities(args, context);
    if (data !== undefined) return result(data);
  }
  if (group === 'candidates' || group === 'takes') {
    const data = await candidates(args, context);
    if (data !== undefined) return result(data);
  }
  if ((group === 'commands' || group === 'command') && args[1] === 'send') {
    const body = { ...object(await json(context, options.data, {}), '--data') };
    assignField(body, 'type', options.type, '--type');
    assignField(body, 'payload', await json(context, options.payload), '--payload');
    assignField(body, 'scope', await json(context, options.scope), '--scope');
    assignField(body, 'expectedRevisions', await json(context, options['expected-revisions']), '--expected-revisions');
    body.branchId ??= branchID(options);
    return result(await sendCommand(context, projectID(options, body.projectId), body));
  }
  return { handled: false };
}
