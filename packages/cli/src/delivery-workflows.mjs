import { constants } from 'node:fs';
import { lstat, open } from 'node:fs/promises';
import { basename, resolve } from 'node:path';
import { createHash } from 'node:crypto';
import { CliError } from './client.mjs';

const CHUNK_SIZE = 8 * 1024 * 1024;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const SHA = /^[0-9a-f]{64}$/;
const uploadStates = new Set(['uploading', 'checking', 'completed', 'failed', 'cancelled', 'expired']);
const renderStates = new Set(['queued', 'running', 'succeeded', 'failed', 'cancelled', 'rejected']);
const result = data => ({ handled: true, data });
const hash = bytes => createHash('sha256').update(bytes).digest('hex');
const invalid = message => new CliError('invalid_argument', message, { exitCode: 2 });
const fail = (code, message, details) => new CliError(code, message, { exitCode: 1, ...(details ? { details } : {}) });

function value(options, ...keys) {
  const present = keys.filter(key => options[key] !== undefined);
  if (present.some(key => options[key] !== options[present[0]])) throw invalid(`${present.join(', ')} must agree.`);
  return options[present[0]];
}
function text(input, label) {
  if (typeof input !== 'string' || !input.trim()) throw invalid(`${label} is required.`);
  return input;
}
function uuid(input, label) {
  if (!UUID.test(text(input, label))) throw invalid(`${label} must be an explicit UUID.`);
  return input;
}
function id(options, key, positional) {
  const named = options[key];
  if (named !== undefined && positional !== undefined && named !== positional) throw invalid(`--${key} and the positional identity disagree.`);
  return uuid(named ?? positional, `--${key}`);
}
function scope(options) {
  return { projectId: uuid(value(options, 'project', 'project-id'), '--project'), branchId: uuid(value(options, 'branch', 'branch-id'), '--branch') };
}
function digest(input, label = '--expected-plan-digest') {
  if (!SHA.test(text(input, label))) throw invalid(`${label} must be a lowercase SHA-256 digest.`);
  return input;
}
function integer(input, label, minimum = 1) {
  if (input === undefined) return undefined;
  if (input === '' || typeof input === 'boolean' || !Number.isSafeInteger(Number(input)) || Number(input) < minimum) throw invalid(`${label} must be an integer >= ${minimum}.`);
  return Number(input);
}
function active(context) {
  if (context.signal?.aborted) throw fail('cancelled', 'The local operation was cancelled; no platform cancel was submitted.');
}
function originalError(error, identity, recovery) {
  if (!(error instanceof Error)) return error;
  error.details = { ...(error.details ?? {}), ...identity, ...(recovery ? { recovery } : {}) };
  if (recovery) error.recovery = recovery;
  return error;
}
async function request(context, method, path, input, identity, recovery) {
  active(context);
  try {
    return await context.client.request(method, path, { ...input, ...(context.signal ? { signal: context.signal } : {}) });
  } catch (error) { throw originalError(error, identity, recovery); }
}
function acknowledgement(message, identity, recovery) {
  return new CliError('unknown_outcome', message, { outcome: 'unknown', exitCode: 3, details: { ...identity, recovery }, recovery });
}

function uploadRecovery(s, uploadId) {
  return { command: ['uploads', 'get', uploadId], options: { project: s.projectId, branch: s.branchId }, note: 'Read the same upload ID. Resume only with the original unchanged source file; never allocate a replacement ID for an uncertain write.' };
}
function checkUpload(session, s, uploadId, manifest) {
  if (!session || session.id !== uploadId || session.projectId !== s.projectId || session.branchId !== s.branchId) throw fail('scope_mismatch', 'The upload receipt does not match the requested original identity.', { ...s, uploadId });
  if (!uploadStates.has(session.state) || session.chunkSize !== CHUNK_SIZE || !Array.isArray(session.parts) || !Number.isSafeInteger(session.size) || session.size < 1 || !SHA.test(session.sha256)) throw fail('invalid_response', 'The upload receipt is incomplete or has an unsupported chunk format.', { ...s, uploadId });
  if (manifest) {
    if (session.importBatchId || session.importBatchItemId || session.relativePath) throw fail('idempotency_conflict', 'This upload belongs to a separate import workflow; use that original import receipt.', { ...s, uploadId });
    for (const [key, expected] of Object.entries(manifest.input)) {
      if ((session[key] ?? '') !== (expected ?? '')) throw fail('idempotency_conflict', `The original upload has different ${key}; no bytes were sent.`, { ...s, uploadId });
    }
  }
  const seen = new Set();
  let received = 0;
  for (const part of session.parts) {
    const expectedSize = Math.min(CHUNK_SIZE, session.size - part.part * CHUNK_SIZE);
    if (!Number.isSafeInteger(part.part) || part.part < 0 || seen.has(part.part) || expectedSize <= 0 || part.size !== expectedSize || !SHA.test(part.sha256) || manifest && part.sha256 !== manifest.parts[part.part]?.sha256) throw fail('checksum_mismatch', 'The stored upload parts do not match the original file.', { ...s, uploadId });
    seen.add(part.part);
    received += part.size;
  }
  if (received !== session.receivedBytes) throw fail('invalid_response', 'The upload receipt has inconsistent received bytes.', { ...s, uploadId });
  if (session.state === 'completed') {
    const a = session.result?.asset;
    const t = session.result?.take;
    if (!a || !UUID.test(a.id) || a.projectId !== s.projectId || a.sha256 !== session.sha256 || a.size !== session.size || !t || !UUID.test(t.id) || t.assetId !== a.id || session.entityId && t.entityId !== session.entityId || t.projectId !== undefined && t.projectId !== s.projectId || t.branchId !== undefined && t.branchId !== s.branchId) throw fail('invalid_response', 'The completed upload has no verified original asset and candidate take.', { ...s, uploadId });
  }
  return session;
}
function usableUpload(session, s) {
  if (['failed', 'cancelled', 'expired'].includes(session.state)) throw fail('upload_not_resumable', `The original upload is ${session.state}; it was not restarted.`, { ...s, uploadId: session.id, state: session.state, serverCode: session.errorCode });
  return session;
}
function sameFile(a, b) {
  return a.isFile() && b.isFile() && a.dev === b.dev && a.ino === b.ino && a.size === b.size && a.mtimeMs === b.mtimeMs && a.ctimeMs === b.ctimeMs;
}
async function sourceFile(path) {
  const absolute = resolve(text(path, '--source-file'));
  const before = await lstat(absolute);
  if (!before.isFile() || before.isSymbolicLink()) throw invalid('--source-file must name a regular file, not a directory or symbolic link.');
  const file = await open(absolute, constants.O_RDONLY | (constants.O_NOFOLLOW ?? 0));
  const actual = await file.stat();
  if (!sameFile(before, actual) || actual.size < 1 || !Number.isSafeInteger(actual.size)) {
    await file.close();
    throw fail('source_changed', 'The source is empty or changed while opening it.');
  }
  return { file, path: absolute, stat: actual };
}
async function unchanged(source) {
  if (!sameFile(source.stat, await source.file.stat()) || !sameFile(source.stat, await lstat(source.path))) throw fail('source_changed', 'The original source file changed; the upload was stopped before completion.');
}
async function readPart(source, offset, length, context) {
  active(context);
  const bytes = Buffer.allocUnsafe(length);
  let read = 0;
  while (read < length) {
    const next = await source.file.read(bytes, read, length - read, offset + read);
    if (!next.bytesRead) throw fail('source_changed', 'The source file became shorter during upload.');
    read += next.bytesRead;
    active(context);
  }
  return bytes;
}
async function fileManifest(source, context) {
  const sha = createHash('sha256');
  const parts = [];
  for (let offset = 0; offset < source.stat.size; offset += CHUNK_SIZE) {
    const bytes = await readPart(source, offset, Math.min(CHUNK_SIZE, source.stat.size - offset), context);
    sha.update(bytes);
    parts.push({ part: parts.length, size: bytes.length, sha256: hash(bytes) });
  }
  await unchanged(source);
  return { sha256: sha.digest('hex'), parts };
}
async function upload(context, action, s) {
  const options = context.options;
  const uploadId = uuid(options['upload-id'], '--upload-id');
  const kind = text(options.kind, '--kind');
  if (!['brand-svg', 'image', 'audio', 'video', 'text'].includes(kind)) throw invalid('--kind must be brand-svg, image, audio, video, or text.');
  const mimeType = text(options['content-type'], '--content-type');
  if (!/^[a-zA-Z0-9!#$&^_.+-]+\/[a-zA-Z0-9!#$&^_.+-]+$/.test(mimeType)) throw invalid('--content-type must be an explicit MIME type without parameters.');
  const source = await sourceFile(options['source-file']);
  const recovery = uploadRecovery(s, uploadId);
  const identity = { ...s, uploadId };
  try {
    const calculated = await fileManifest(source, context);
    const name = options.name === undefined ? basename(source.path) : text(options.name, '--name');
    if (/[\\/]/.test(name) || Buffer.byteLength(name) > 300) throw invalid('--name must be a filename of at most 300 UTF-8 bytes.');
    const entityId = value(options, 'entity', 'entity-id', 'target', 'target-object-id');
    const input = { id: uploadId, ...s, ...(entityId === undefined ? {} : { entityId: uuid(entityId, '--entity') }), name, kind, mimeType, size: source.stat.size, sha256: calculated.sha256 };
    const manifest = { ...calculated, input };
    if (context.options['dry-run']) return result({ dryRun: true, action, ...identity, input, parts: calculated.parts, recovery, note: 'The local file was read and hashed. No upload session, part, completion, or adoption was submitted.' });
    let saved = await request(context, action === 'resume' ? 'GET' : 'POST', action === 'resume' ? `/uploads/${uploadId}` : '/uploads', action === 'resume' ? {} : { body: input }, identity, recovery);
    try { saved = checkUpload(saved, s, uploadId, manifest); }
    catch (error) { if (action !== 'resume') throw acknowledgement('The upload create response could not be verified. Read the original upload before continuing.', identity, recovery); throw error; }
    usableUpload(saved, s);
    if (saved.state !== 'uploading') return result({ ...saved, recovery });
    const known = new Set(saved.parts.map(part => part.part));
    for (const part of calculated.parts) {
      if (known.has(part.part)) continue;
      await unchanged(source);
      const bytes = await readPart(source, part.part * CHUNK_SIZE, part.size, context);
      if (hash(bytes) !== part.sha256) throw fail('source_changed', 'The source bytes changed after hashing; no changed part was sent.', identity);
      const next = await request(context, 'PUT', `/uploads/${uploadId}/parts/${part.part}`, { rawBody: bytes, contentType: 'application/octet-stream', query: { sha256: part.sha256 } }, { ...identity, part: part.part }, recovery);
      try {
        saved = checkUpload(next, s, uploadId, manifest);
        const acknowledged = new Set(saved.parts.map(item => item.part));
        if (!acknowledged.has(part.part) || [...known].some(previous => !acknowledged.has(previous))) throw fail('invalid_response', 'The accepted or previously confirmed part was missing from the receipt.');
        known.add(part.part);
      } catch { throw acknowledgement('The part acknowledgement could not be verified. Read the original upload; do not send another part yet.', { ...identity, part: part.part }, recovery); }
      usableUpload(saved, s);
      if (saved.state !== 'uploading') return result({ ...saved, recovery });
    }
    // Recheck every byte, including already stored parts, before publishing a candidate.
    if ((await fileManifest(source, context)).sha256 !== input.sha256) throw fail('source_changed', 'The original source changed; completion was not submitted.', identity);
    const completed = await request(context, 'POST', `/uploads/${uploadId}/complete`, {}, identity, recovery);
    try {
      checkUpload(completed, s, uploadId, manifest);
      if (!['checking', 'completed'].includes(completed.state)) throw fail('invalid_response', 'Completion did not return a completed or checking receipt.');
    } catch { throw acknowledgement('The upload completion response could not be verified. Read the original upload ID; never repeat completion under a new ID.', identity, recovery); }
    return result({ ...completed, recovery });
  } catch (error) { throw originalError(error, identity, recovery); }
  finally { await source.file.close(); }
}

async function snapshot(context, s) {
  const saved = await request(context, 'GET', `/projects/${s.projectId}`, { query: { branchId: s.branchId } }, s);
  if (saved?.project?.id !== s.projectId || saved.project.branchId !== s.branchId || !Array.isArray(saved.assets)) throw fail('scope_mismatch', 'The returned project snapshot does not match the requested scope.', s);
  return saved;
}
function output(options) { return resolve(text(options.output, '--output')); }
async function checkedDownload(context, s, assetId, destination) {
  const saved = await snapshot(context, s);
  const asset = saved.assets.find(item => item.id === assetId);
  if (!asset || asset.projectId !== s.projectId || !Number.isSafeInteger(asset.size) || asset.size < 0 || !SHA.test(asset.sha256)) throw fail('scope_mismatch', 'The requested immutable asset is absent from this project snapshot or lacks integrity metadata.', { ...s, assetId });
  if (context.options['dry-run']) return { dryRun: true, ...s, assetId, file: destination, sha256: asset.sha256, size: asset.size, note: 'No local file was written.' };
  const downloaded = await request(context, 'GET', `/assets/${assetId}/file`, { output: destination }, { ...s, assetId });
  if (downloaded?.file !== destination || downloaded.bytes !== asset.size) throw fail('checksum_mismatch', 'The downloaded file length did not match the immutable asset. Retain it for inspection; it was not marked verified.', { ...s, assetId, file: downloaded?.file ?? destination });
  const source = await sourceFile(destination);
  try {
    const manifest = await fileManifest(source, context);
    if (manifest.sha256 !== asset.sha256) throw fail('checksum_mismatch', 'The downloaded bytes did not match the immutable asset SHA-256. Retain the file for inspection.', { ...s, assetId, file: destination });
    return { ...downloaded, ...s, assetId, sha256: manifest.sha256, verified: true };
  } finally { await source.file.close(); }
}
function renderIdentity(options, s, positional) {
  const exportId = id(options, 'export-id', positional);
  const schemaVersion = integer(options['schema-version'], '--schema-version');
  if (![2, 3, 4, 5, 6].includes(schemaVersion)) throw invalid('--schema-version must explicitly be 2, 3, 4, 5, or 6.');
  const expectedPlanDigest = digest(options['expected-plan-digest']);
  return { ...s, exportId, schemaVersion, expectedPlanDigest };
}
function renderRecovery(v) {
  return { command: ['exports', 'get', v.exportId], options: { project: v.projectId, branch: v.branchId, 'schema-version': v.schemaVersion, 'expected-plan-digest': v.expectedPlanDigest }, note: 'Read this original export ID. Do not submit a replacement export, change versions, or adopt anything automatically.' };
}
function checkRender(saved, v) {
  if (!saved || saved.id !== v.exportId || saved.branchId !== v.branchId || saved.planDigest !== v.expectedPlanDigest || !renderStates.has(saved.status) || saved.schemaVersion !== undefined && saved.schemaVersion !== v.schemaVersion || saved.projectId !== undefined && saved.projectId !== v.projectId) throw fail('scope_mismatch', 'The export receipt does not match the original export, branch, version, and plan digest.', v);
  if (saved.status === 'succeeded' && !UUID.test(saved.assetId)) throw fail('invalid_response', 'The successful export has no immutable output asset identity.', v);
  return saved;
}
async function readRender(context, v) {
  return checkRender(await request(context, 'GET', `/projects/${v.projectId}/render/${v.exportId}`, {}, v, renderRecovery(v)), v);
}
function renderOptions(options) {
  const result = {};
  if (options.mode !== undefined) {
    if (!['final', 'animatic'].includes(options.mode)) throw invalid('--mode must be final or animatic.');
    result.mode = options.mode;
  }
  for (const key of ['width', 'height']) if (options[key] !== undefined) result[key] = integer(options[key], `--${key}`);
  return result;
}

export async function handleDeliveryWorkflow(args, context) {
  const [family, action, positional] = args;
  if (!['uploads', 'assets', 'exports'].includes(family)) return { handled: false };
  const actions = { uploads: ['list', 'get', 'upload', 'resume', 'cancel'], assets: ['download'], exports: ['project', 'plan', 'create', 'get', 'cancel', 'download', 'subtitles'] };
  if (!actions[family].includes(action)) throw invalid(`Unknown ${family} workflow action.`);
  const options = context.options ?? {};
  if (options.source !== undefined || options.file !== undefined) throw invalid('File workflows use --source-file only.');
  const s = scope(options);
  if (family === 'uploads') {
    if (['upload', 'resume'].includes(action)) return upload(context, action, s);
    if (action === 'list') {
      const listing = await request(context, 'GET', '/uploads', { query: s }, s);
      // Accept older empty-list responses while preserving the server's bounded coverage.
      if (!listing || listing.items !== null && !Array.isArray(listing.items)) throw fail('invalid_response', 'The upload listing is malformed.', s);
      for (const item of listing.items ?? []) checkUpload(item, s, uuid(item?.id, 'upload receipt ID'));
      return result({ ...listing, items: listing.items ?? [], coverage: { maximumItems: 200, completeHistory: false, note: 'The server exposes the latest 200 sessions without a pagination cursor. Query a known original upload ID for recovery.' } });
    }
    const uploadId = id(options, 'upload-id', positional);
    const recovery = uploadRecovery(s, uploadId);
    const saved = checkUpload(await request(context, 'GET', `/uploads/${uploadId}`, {}, { ...s, uploadId }, recovery), s, uploadId);
    if (action === 'get') return result({ ...saved, recovery });
    if (action === 'cancel') {
      if (options['dry-run']) return result({ dryRun: true, ...s, uploadId, state: saved.state, recovery });
      const cancelled = await request(context, 'POST', `/uploads/${uploadId}/cancel`, {}, { ...s, uploadId }, recovery);
      try { checkUpload(cancelled, s, uploadId); }
      catch { throw acknowledgement('The cancellation response could not be verified. Read the same original upload ID.', { ...s, uploadId }, recovery); }
      return result({ ...cancelled, recovery });
    }
    throw invalid('Unknown uploads workflow action.');
  }
  if (family === 'assets') {
    if (action !== 'download') throw invalid('Unknown assets workflow action.');
    return result(await checkedDownload(context, s, id(options, 'asset-id', positional), output(options)));
  }
  if (action === 'project') {
    const format = text(options.format, '--format');
    if (!['zip', 'json', 'srt', 'vtt'].includes(format)) throw invalid('--format must be zip, json, srt, or vtt.');
    const destination = output(options);
    if (options['dry-run']) return result({ dryRun: true, ...s, format, file: destination, note: 'No local file was written. Project exports read the current consistent snapshot when downloaded; they do not freeze a render receipt.' });
    return result({ ...await request(context, 'GET', `/projects/${s.projectId}/export`, { query: { format, branchId: s.branchId }, output: destination }, s), ...s, format, snapshot: 'current-at-download' });
  }
  if (action === 'plan') {
    const version = integer(options['schema-version'], '--schema-version');
    if (![2, 3, 4, 5, 6].includes(version)) throw invalid('--schema-version must explicitly be 2, 3, 4, 5, or 6.');
    const query = { branchId: s.branchId, ...renderOptions(options) };
    for (const [flag, name] of [['expected-project-revision', 'projectRevision'], ['expected-branch-revision', 'branchHeadRevision'], ['expected-timeline-revision', 'timelineRevision']]) if (options[flag] !== undefined) query[name] = integer(options[flag], `--${flag}`);
    const saved = await request(context, 'GET', `/projects/${s.projectId}/render-plan${version === 2 ? '' : `/v${version}`}`, { query }, s);
    const plan = saved?.plan;
    if (plan?.schemaVersion !== version || plan.scope?.projectId !== s.projectId || plan.scope.branchId !== s.branchId || !SHA.test(plan.planDigest)) throw fail('scope_mismatch', 'The render plan does not match the requested project, branch, and version.', s);
    for (const [key, expected] of Object.entries(query)) {
      if (key === 'branchId') continue;
      const actual = key.endsWith('Revision') ? plan.scope[key] : plan.output?.[key];
      if (actual !== expected) throw fail('render_plan_changed', 'The returned render plan does not match the requested revisions or output options.', s);
    }
    return result(saved);
  }
  const v = renderIdentity(options, s, positional);
  const recovery = renderRecovery(v);
  if (action === 'create') {
    const body = { id: v.exportId, schemaVersion: v.schemaVersion, branchId: s.branchId, expectedPlanDigest: v.expectedPlanDigest, ...renderOptions(options) };
    if (options['dry-run']) return result({ dryRun: true, ...v, body, recovery });
    const saved = await request(context, 'POST', `/projects/${s.projectId}/render`, { body }, v, recovery);
    try { checkRender(saved, v); }
    catch { throw acknowledgement('The export acceptance could not be verified. Read the original export ID before another action.', v, recovery); }
    return result({ ...saved, recovery });
  }
  if (action === 'subtitles' && v.schemaVersion === 6) throw invalid('Fixed render subtitles support versions 2 through 5. V6 has no equivalent endpoint; no current-branch subtitle fallback was used.');
  const saved = await readRender(context, v);
  if (action === 'get') return result({ ...saved, recovery });
  if (action === 'cancel') {
    const actorId = uuid(options.actor, '--actor');
    const workspaceId = uuid(options.workspace, '--workspace');
    if (saved.actorId !== undefined && saved.actorId !== actorId || saved.workspaceId !== undefined && saved.workspaceId !== workspaceId) throw fail('scope_mismatch', 'Cancellation must use the original actor and workspace.', v);
    const body = { ...(v.schemaVersion < 5 ? { schemaVersion: v.schemaVersion } : {}), actorId, workspaceId, branchId: s.branchId, expectedPlanDigest: v.expectedPlanDigest };
    if (options['dry-run']) return result({ dryRun: true, ...v, body, recovery });
    const route = v.schemaVersion === 6 ? 'render-v6' : v.schemaVersion === 5 ? 'render' : 'render-legacy';
    const cancelled = await request(context, 'POST', `/projects/${s.projectId}/${route}/${v.exportId}/cancel`, { body }, v, recovery);
    try { checkRender(cancelled, v); }
    catch { throw acknowledgement('The export cancellation response could not be verified. Read the original export ID.', v, recovery); }
    return result({ ...cancelled, recovery });
  }
  if (action === 'download') {
    if (saved.status !== 'succeeded') throw fail('export_not_ready', `The original export is ${saved.status}; no output was downloaded.`, v);
    return result({ ...await checkedDownload(context, s, saved.assetId, output(options)), exportId: v.exportId, planDigest: v.expectedPlanDigest, recovery });
  }
  if (action === 'subtitles') {
    const destination = output(options);
    if (options['dry-run']) return result({ dryRun: true, ...v, file: destination, recovery });
    return result({ ...await request(context, 'GET', `/projects/${s.projectId}/render/${v.exportId}/subtitles`, { query: { branchId: s.branchId, expectedPlanDigest: v.expectedPlanDigest }, output: destination }, v, recovery), exportId: v.exportId, planDigest: v.expectedPlanDigest });
  }
  throw invalid('Unknown exports workflow action.');
}
