import { constants } from 'node:fs';
import { mkdir, open, readFile, rename, unlink, lstat, readdir } from 'node:fs/promises';
import { resolve, join, dirname, parse, sep, toNamespacedPath } from 'node:path';
import { homedir } from 'node:os';
import { randomUUID, createHash } from 'node:crypto';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { setTimeout as delay } from 'node:timers/promises';
import { CliError, normalizeBase } from './client.mjs';
import { matchOperation, validateOperationRequest } from './contracts.mjs';
import { waitForRun, MAX_WAIT_TIMER_MS } from './workflows.mjs';

export const MAX_INTENT_BYTES = 2 * 1024 * 1024 + 64 * 1024;
export const MAX_INTENT_LIST_SCAN = 1000;
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const digestPattern = /^[a-f0-9]{64}$/;
const states = new Set(['prepared', 'dispatch_claimed', 'receipt_observed', 'unknown', 'submission_refused']);
const runStates = new Set(['queued', 'running', 'waiting_input', 'waiting_approval', 'waiting_external', 'pausing', 'paused', 'cancel_requested', 'cancelled', 'succeeded', 'failed', 'interrupted']);
const execFileAsync = promisify(execFile);
const hash = value => createHash('sha256').update(value).digest('hex');
const object = value => value !== null && typeof value === 'object' && !Array.isArray(value);
const fail = (code, message, details, extra = {}) => { throw new CliError(code, message, { exitCode: code === 'invalid_argument' ? 2 : 1, ...(details ? { details } : {}), ...extra }); };
const identifier = (value, label) => { if (typeof value !== 'string' || !uuid.test(value)) fail('invalid_argument', `${label} must be an explicit UUID.`); return value; };
const cancelled = signal => { if (signal?.aborted) fail('request_cancelled', 'The local intent operation was cancelled; no platform cancellation was submitted.'); };
export const defaultIntentDirectory = () => join(homedir(), '.orafo', 'intents');

// Sorting keys binds JSON values, not transport whitespace. Values and array
// order remain exact; no defaults, credentials, approval or quote are added.
function canonical(value, depth = 0) {
  if (depth > 100) fail('intent_invalid', 'Intent JSON nesting exceeds the supported limit.');
  if (value === null || typeof value === 'boolean') return JSON.stringify(value);
  if (typeof value === 'string') { if (!value.isWellFormed()) fail('intent_invalid', 'Intent text must contain well-formed Unicode.'); return JSON.stringify(value); }
  if (typeof value === 'number' && Number.isFinite(value) && (!Number.isInteger(value) || Number.isSafeInteger(value))) return JSON.stringify(value);
  if (Array.isArray(value)) return `[${value.map(item => canonical(item, depth + 1)).join(',')}]`;
  if (object(value) && [null, Object.prototype].includes(Object.getPrototypeOf(value))) return `{${Object.keys(value).sort().map(key => `${JSON.stringify(key)}:${canonical(value[key], depth + 1)}`).join(',')}}`;
  fail('intent_invalid', 'An intent must contain only bounded JSON values.');
}

const WINDOWS_PRIVATE = `
$ErrorActionPreference = 'Stop'
try {
  $path = [Environment]::GetEnvironmentVariable('ORAFO_INTENT_PRIVATE_PATH', 'Process')
  $mode = [Environment]::GetEnvironmentVariable('ORAFO_INTENT_PRIVATE_MODE', 'Process')
  $user = [Security.Principal.WindowsIdentity]::GetCurrent().User
  $allowed = @($user.Value, 'S-1-5-18', 'S-1-5-32-544')
  $attributes = [IO.File]::GetAttributes($path)
  if ($attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'unsafe link' }
  if ($mode -eq 'protect') {
    $acl = if ($attributes -band [IO.FileAttributes]::Directory) { New-Object Security.AccessControl.DirectorySecurity } else { New-Object Security.AccessControl.FileSecurity }
    $acl.SetOwner($user)
    $acl.SetAccessRuleProtection($true, $false)
    foreach ($sid in $allowed) {
      $identity = New-Object Security.Principal.SecurityIdentifier($sid)
      $inherit = if ($attributes -band [IO.FileAttributes]::Directory) { [Security.AccessControl.InheritanceFlags]'ContainerInherit,ObjectInherit' } else { [Security.AccessControl.InheritanceFlags]::None }
      $rule = New-Object Security.AccessControl.FileSystemAccessRule($identity, 'FullControl', $inherit, [Security.AccessControl.PropagationFlags]::None, 'Allow')
      $acl.AddAccessRule($rule)
    }
    if ($attributes -band [IO.FileAttributes]::Directory) { [IO.Directory]::SetAccessControl($path, $acl) } else { [IO.File]::SetAccessControl($path, $acl) }
  }
  $actual = if ($attributes -band [IO.FileAttributes]::Directory) { [IO.Directory]::GetAccessControl($path) } else { [IO.File]::GetAccessControl($path) }
  $descriptor = [Security.AccessControl.RawSecurityDescriptor]::new($actual.GetSecurityDescriptorBinaryForm(), 0)
  if ($null -eq $descriptor.DiscretionaryAcl) { throw 'unrestricted access' }
  if ($actual.GetOwner([Security.Principal.SecurityIdentifier]).Value -ne $user.Value) { throw 'unsafe owner' }
  foreach ($rule in $actual.GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])) {
    if ($rule.AccessControlType -eq 'Allow' -and $allowed -notcontains $rule.IdentityReference.Value) { throw 'unsafe access' }
  }
  [Console]::Out.Write('private')
} catch { [Console]::Error.Write('intent_permission_check_failed'); exit 1 }
`;

async function privatePermissions(file, info, protect = false) {
  if (process.platform !== 'win32') {
    if ((info.mode & 0o077) !== 0 || process.getuid && info.uid !== process.getuid()) fail('intent_permissions', 'The local intent path is not private to its owner.');
    return;
  }
  try {
    const executable = resolve(process.env.SystemRoot || 'C:\\Windows', 'System32/WindowsPowerShell/v1.0/powershell.exe');
    const result = await execFileAsync(executable, ['-NoLogo', '-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', WINDOWS_PRIVATE], { windowsHide: true, timeout: 30000, maxBuffer: 1024, env: { ...process.env, ORAFO_INTENT_PRIVATE_PATH: toNamespacedPath(file), ORAFO_INTENT_PRIVATE_MODE: protect ? 'protect' : 'check' } });
    if (result.stdout !== 'private') throw new Error('not private');
  } catch { fail('intent_permissions', 'The local intent owner and private Windows ACL could not be verified.'); }
}

async function privateCreatedFile(file, handle) {
  const created = await handle.stat();
  const same = info => info.isFile() && !info.isSymbolicLink() && info.nlink === 1 && info.size === 0 && info.dev === created.dev && info.ino === created.ino;
  if (!same(created) || !same(await lstat(file))) fail('intent_file_unsafe', 'The new private intent file changed before its first write.');
  // Windows ignores the POSIX creation mode and elevated tokens can default
  // to a group owner. Pin the current-user owner and protected ACL while the
  // file is still empty, including locks and stale-lock recovery claims.
  await privatePermissions(file, created, true);
  if (!same(await handle.stat()) || !same(await lstat(file))) fail('intent_file_unsafe', 'The new private intent file changed while its owner was protected.');
}

async function noLinkedDirectories(directory) {
  const root = parse(directory).root;
  let cursor = root;
  for (const component of directory.slice(root.length).split(sep).filter(Boolean)) {
    cursor = join(cursor, component);
    let info;
    try { info = await lstat(cursor); } catch (error) { if (error.code === 'ENOENT') return; throw error; }
    if (!info.isDirectory() || info.isSymbolicLink()) fail('intent_path_unsafe', 'The intent directory ancestry must contain only real directories.');
  }
}

async function privateDirectory(directory, create) {
  await noLinkedDirectories(directory);
  let created = false;
  if (create) {
    try { await mkdir(directory, { mode: 0o700 }); created = true; }
    catch (error) {
      if (error.code === 'ENOENT') { await mkdir(dirname(directory), { recursive: true, mode: 0o700 }); await noLinkedDirectories(directory); try { await mkdir(directory, { mode: 0o700 }); created = true; } catch (reason) { if (reason.code !== 'EEXIST') throw reason; } }
      else if (error.code !== 'EEXIST') throw error;
    }
  }
  let info;
  try { info = await lstat(directory); } catch (error) { if (!create && error.code === 'ENOENT') return false; throw error; }
  if (!info.isDirectory() || info.isSymbolicLink()) fail('intent_path_unsafe', 'The intent directory must be a real directory.');
  await privatePermissions(directory, info, created);
  const after = await lstat(directory);
  if (info.dev !== after.dev || info.ino !== after.ino || after.isSymbolicLink()) fail('intent_path_unsafe', 'The private intent directory changed while it was checked.');
  return true;
}

async function secureJSON(file, maximum = MAX_INTENT_BYTES) {
  let handle;
  try {
    const entry = await lstat(file);
    if (!entry.isFile() || entry.isSymbolicLink() || entry.nlink !== 1 || entry.size > maximum) fail('intent_file_unsafe', 'The intent must be one bounded regular private file without links.');
    await privatePermissions(file, entry);
    handle = await open(file, constants.O_RDONLY | (constants.O_NOFOLLOW ?? 0));
    const info = await handle.stat(), checked = await lstat(file);
    if (!info.isFile() || info.nlink !== 1 || info.size > maximum || info.dev !== entry.dev || info.ino !== entry.ino || checked.dev !== info.dev || checked.ino !== info.ino || checked.isSymbolicLink()) fail('intent_file_unsafe', 'The local intent file changed while being checked.');
    const bytes = Buffer.alloc(maximum + 1);
    let length = 0;
    while (length < bytes.length) { const part = await handle.read(bytes, length, bytes.length - length, length); if (!part.bytesRead) break; length += part.bytesRead; }
    if (length > maximum) fail('intent_file_unsafe', 'The local intent file exceeds the byte limit.');
    try { return JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes.subarray(0, length))); }
    catch { fail('intent_corrupt', 'The local intent is not valid bounded UTF-8 JSON.'); }
  } finally { await handle?.close(); }
}

async function atomicJSON(file, value) {
  const encoded = Buffer.from(canonical(value) + '\n');
  if (encoded.length > MAX_INTENT_BYTES) fail('intent_too_large', 'The local intent exceeds its byte limit.');
  try { const existing = await lstat(file); if (!existing.isFile() || existing.isSymbolicLink() || existing.nlink !== 1) fail('intent_file_unsafe', 'Refusing to replace a linked or non-regular intent file.'); }
  catch (error) { if (error.code !== 'ENOENT') throw error; }
  const temporary = `${file}.${randomUUID()}.tmp`;
  let handle;
  try {
    handle = await open(temporary, 'wx', 0o600);
    await privateCreatedFile(temporary, handle);
    await handle.writeFile(encoded); await handle.sync(); await handle.close(); handle = undefined;
    await rename(temporary, file);
    if (process.platform !== 'win32') { const directory = await open(dirname(file), 'r'); try { await directory.sync(); } finally { await directory.close(); } }
  } finally { await handle?.close(); await unlink(temporary).catch(error => { if (error.code !== 'ENOENT') throw error; }); }
}

async function withLock(file, operation, signal) {
  const lock = `${file}.lock`, token = randomUUID(), start = Date.now();
  let handle, owned;
  while (!handle) {
    cancelled(signal);
    try {
      handle = await open(lock, 'wx', 0o600); owned = await handle.stat();
      await privateCreatedFile(lock, handle);
      await handle.writeFile(JSON.stringify({ version: 1, pid: process.pid, token })); await handle.sync();
    } catch (error) {
      if (handle) { await handle.close(); await unlink(lock).catch(() => {}); throw error; }
      if (error.code !== 'EEXIST') throw error;
      let observed, inspected;
      try { inspected = await lstat(lock); observed = await secureJSON(lock, 1024); }
      catch (reason) {
        let stale = reason.code === 'ENOENT';
        if (!stale && ['intent_permissions', 'intent_file_unsafe'].includes(reason.code) && inspected) {
          // Native Windows ACL inspection runs in another process by pathname.
          // Its legitimate owner can release or replace this lock meanwhile.
          // Replacement after a successful ACL check also trips secureJSON's
          // inode fence. Retry only a proven stale lock observation; unchanged
          // link/owner/DACL failures stay errors, and records never use this.
          try { const current = await lstat(lock); stale = current.dev !== inspected.dev || current.ino !== inspected.ino; }
          catch (checked) { stale = checked.code === 'ENOENT'; }
        }
        if (stale) {
          if (Date.now() - start > 10000) fail('intent_busy', 'The original lock kept changing; no submission was sent.');
          continue;
        }
        if (Date.now() - start > 3000) throw reason;
      }
      if (observed && Number.isSafeInteger(observed.pid) && observed.pid > 0 && typeof observed.token === 'string') {
        let dead = false;
        try { process.kill(observed.pid, 0); } catch (reason) { dead = reason.code === 'ESRCH'; }
        if (dead) {
          let reaper;
          const claim = `${lock}.reap`;
          try {
            reaper = await open(claim, 'wx', 0o600);
            await privateCreatedFile(claim, reaper);
            await reaper.writeFile(JSON.stringify({ version: 1, pid: process.pid, token, staleOwner: observed.pid })); await reaper.sync();
            const current = await secureJSON(lock, 1024);
            if (current.pid === observed.pid && current.token === observed.token) await unlink(lock);
          } catch (reason) {
            if (!['ENOENT', 'EEXIST'].includes(reason.code)) throw reason;
            if (reason.code === 'EEXIST') {
              if (Date.now() - start > 10000) fail('intent_busy', 'The stale-lock recovery claim is busy; preserve it for inspection. No submission was sent.');
              await delay(20, undefined, signal ? { signal } : undefined);
            }
          }
          finally { await reaper?.close(); if (reaper) await unlink(claim).catch(() => {}); }
          continue;
        }
      }
      if (Date.now() - start > 10000) fail('intent_busy', 'Another process holds this intent; no submission was sent.');
      await delay(20, undefined, signal ? { signal } : undefined);
    }
  }
  const assertOwner = async () => {
    const info = await lstat(lock), content = JSON.parse(await readFile(lock, 'utf8'));
    if (info.isSymbolicLink() || info.dev !== owned.dev || info.ino !== owned.ino || content.token !== token) fail('intent_lock_lost', 'The intent lock ownership changed; no new submission is allowed.');
  };
  try { await assertOwner(); return await operation(assertOwner); }
  finally { await handle.close(); await assertOwner(); await unlink(lock); }
}

function requestBody(client, input) {
  if (!object(input)) fail('invalid_argument', 'Prepare requires one complete original Run JSON request.');
  const encoded = canonical(input);
  if (Buffer.byteLength(encoded) > 2 * 1024 * 1024) fail('intent_too_large', 'The original Run request exceeds 2 MiB.');
  const request = JSON.parse(encoded);
  identifier(request.id, 'Original Run id'); identifier(request.projectId, 'Project id'); identifier(request.branchId, 'Explicit frozen branch id');
  if (request.targetObjectId !== undefined) identifier(request.targetObjectId, 'Target id');
  const operation = matchOperation('POST', '/runtime/runs');
  if (!operation) fail('schema_unavailable', 'The original Run contract is unavailable.');
  validateOperationRequest(operation.operation, { body: request });
  if (canonical(client.sanitizeResult(request, '/runtime/runs')) !== encoded) fail('intent_secret_material', 'A local intent cannot persist credentials or secret-bearing request material.');
  return { request, requestDigest: hash(encoded) };
}

export function createIntentStore({ client, directory = defaultIntentDirectory() } = {}) {
  if (!client || typeof client.request !== 'function' || typeof client.sanitizeResult !== 'function' || typeof client.base !== 'string') fail('invalid_argument', 'A configured authenticated ORAFO client is required.');
  if (typeof directory !== 'string' || !directory.trim()) fail('invalid_argument', 'The private intent directory must be explicit.');
  directory = resolve(directory);
  const base = normalizeBase(client.base);
  async function account(signal) {
    cancelled(signal);
    if (!['session', 'bearer'].includes(client.authMode)) fail('intent_auth_required', 'Verify an authenticated account before accessing local intents.');
    const session = await client.request('GET', '/auth/session', signal ? { signal } : undefined);
    const binding = { base, workspaceId: identifier(session?.workspace?.id, 'Verified workspace id'), userId: identifier(session?.user?.id, 'Verified account id') };
    return { binding, key: hash(canonical(binding)) };
  }
  async function accountDirectory(identity, create) {
    if (!(await privateDirectory(directory, create))) return undefined;
    const location = join(directory, identity.key);
    if (!(await privateDirectory(location, create))) return undefined;
    return location;
  }
  async function scopeCheck(identity, request, { signal, targetRequired = false } = {}) {
    const query = { branchId: request.branchId };
    const saved = await client.request('GET', `/projects/${encodeURIComponent(request.projectId)}`, { query, ...(signal ? { signal } : {}) });
    if (saved?.project?.id !== request.projectId || saved.project.branchId !== request.branchId || saved.project.workspaceId !== identity.binding.workspaceId) fail('intent_scope_mismatch', 'The current project is outside the original server, account, workspace or branch.');
    const target = request.targetObjectId ? saved.entities?.find(entity => entity.id === request.targetObjectId) : undefined;
    if (targetRequired && request.targetObjectId && (!target || !Number.isSafeInteger(target.revision) || target.revision < 1)) fail('intent_scope_mismatch', 'The original target is no longer current in this project branch.');
    return { projectId: request.projectId, branchId: request.branchId, ...(request.targetObjectId ? { targetObjectId: request.targetObjectId } : {}), ...(target ? { targetRevision: target.revision } : {}) };
  }
  function validateRecord(record, identity, id) {
    const fields = ['kind', 'schemaVersion', 'intentId', 'binding', 'scope', 'request', 'requestDigest', 'localState', 'revision', 'submission', 'createdAt', 'updatedAt'];
    if (!object(record) || Object.keys(record).length !== fields.length || Object.keys(record).some(key => !fields.includes(key)) || !Number.isFinite(Date.parse(record.createdAt)) || !Number.isFinite(Date.parse(record.updatedAt))) fail('intent_corrupt', 'The local intent envelope is incomplete or has unknown authority fields.');
    if (!object(record) || record.kind !== 'orafo-local-intent' || record.schemaVersion !== 1 || record.intentId !== id || canonical(record.binding) !== canonical(identity.binding) || !states.has(record.localState) || !Number.isSafeInteger(record.revision) || record.revision < 1 || !digestPattern.test(record.requestDigest ?? '')) fail('intent_corrupt', 'The local intent identity or binding is invalid.');
    const checked = requestBody(client, record.request);
    if (checked.requestDigest !== record.requestDigest || record.scope?.projectId !== checked.request.projectId || record.scope?.branchId !== checked.request.branchId || record.scope?.targetObjectId !== checked.request.targetObjectId) fail('intent_corrupt', 'The immutable request digest or original scope changed.');
    if (record.localState === 'prepared' ? record.submission !== null : !object(record.submission) || !uuid.test(record.submission.attemptId ?? '')) fail('intent_corrupt', 'The local submission marker is incomplete.');
    if (Object.keys(record.scope).some(key => !['projectId', 'branchId', 'targetObjectId', 'targetRevision'].includes(key)) || record.scope.targetRevision !== undefined && (!Number.isSafeInteger(record.scope.targetRevision) || record.scope.targetRevision < 1)) fail('intent_corrupt', 'The local source scope is invalid.');
    if (record.submission && (Object.keys(record.submission).some(key => !['attemptId', 'claimedAt', 'observedState', 'observedAt', 'errorCode'].includes(key)) || !Number.isFinite(Date.parse(record.submission.claimedAt)))) fail('intent_corrupt', 'The local submission contains unknown authority fields.');
    return record;
  }
  async function loaded(identity, intentId) {
    const id = identifier(intentId, 'Intent id').toLowerCase();
    const location = await accountDirectory(identity, false);
    if (!location) fail('intent_not_found', 'No intent is stored for this verified server and account.');
    const file = join(location, `${id}.json`);
    let record;
    try { record = validateRecord(await secureJSON(file), identity, id); }
    catch (error) { if (error.code === 'ENOENT') fail('intent_not_found', 'No intent is stored for this verified server and account.'); throw error; }
    try { await verifyRunIndex(location, record); }
    catch (error) { if (error.code === 'ENOENT') fail('intent_corrupt', 'The durable original-Run binding is missing; local state cannot be reset.'); throw error; }
    return { id, file, record };
  }
  const runIndexPath = (location, record) => join(location, `run-${record.request.id.toLowerCase()}.json`);
  const runIndex = record => ({ kind: 'orafo-local-run-binding', schemaVersion: 1, runId: record.request.id, intentId: record.intentId, requestDigest: record.requestDigest, binding: record.binding });
  async function verifyRunIndex(location, record) {
    const value = await secureJSON(runIndexPath(location, record), 4096);
    if (canonical(value) !== canonical(runIndex(record))) fail('intent_conflict', 'This original Run is already bound to another intent or immutable request.');
  }
  function expectedScope(record, options) {
    if (options.projectId && options.projectId !== record.scope.projectId || options.branchId && options.branchId !== record.scope.branchId) fail('intent_scope_mismatch', 'The requested scope differs from this exact local intent.');
  }
  function observedRun(record, value) {
    const run = value?.run ?? value, request = record.request;
    const targets = request.targetObjectId ? [request.targetObjectId] : [];
    if (!object(run) || run.id !== request.id || !runStates.has(run.state) || run.scope?.projectId !== request.projectId || run.scope?.branchId !== request.branchId || run.scope?.workspaceId !== record.binding.workspaceId || run.goal !== request.goal || run.modality !== (request.modality || 'text') || run.mode !== (request.mode || 'discuss') || !Array.isArray(run.scope.objectIds) || run.scope.objectIds.length !== targets.length || targets.some((id, index) => run.scope.objectIds[index] !== id)) fail('intent_receipt_mismatch', 'The original Run receipt does not match this intent; do not submit another Run.', { intentId: record.intentId, runId: request.id });
    return run;
  }
  function safeErrorCode(error) {
    const code = typeof error?.code === 'string' && /^[A-Za-z0-9_.:-]{1,100}$/.test(error.code) ? error.code : 'request_failed';
    return client.sanitizeResult({ code }, '/runtime/runs').code === code ? code : 'request_failed';
  }
  const store = {
    directory,
    async prepare({ intentId, request: input, dryRun = false, signal } = {}) {
      const id = identifier(intentId, 'Intent id').toLowerCase();
      const checked = requestBody(client, input), identity = await account(signal);
      const scope = await scopeCheck(identity, checked.request, { signal, targetRequired: true });
      const stamp = new Date().toISOString();
      const record = { kind: 'orafo-local-intent', schemaVersion: 1, intentId: id, binding: identity.binding, scope, ...checked, localState: 'prepared', revision: 1, submission: null, createdAt: stamp, updatedAt: stamp };
      if (dryRun) return { dryRun: true, record, effects: { localIntentWritten: false, runCreated: false, approvalRestored: false } };
      const location = await accountDirectory(identity, true), file = join(location, `${id}.json`);
      return withLock(file, async () => {
        let previous;
        try { previous = await secureJSON(file); } catch (error) { if (error.code !== 'ENOENT') throw error; }
        if (previous !== undefined) {
          const existing = validateRecord(previous, identity, id);
          if (existing.requestDigest !== record.requestDigest) fail('intent_conflict', 'This intent id already binds a different immutable request; it cannot be overwritten.');
          try { await verifyRunIndex(location, existing); } catch (error) { if (error.code === 'ENOENT') fail('intent_corrupt', 'The existing original-Run binding is missing; the intent cannot be reset.'); throw error; }
          return { record: existing, existing: true, effects: { localIntentWritten: false, runCreated: false, approvalRestored: false } };
        }
        // Intent lock always precedes Run-index lock. The durable index is
        // written first, so a crash can only require the same preparation to
        // finish; it cannot authorize a second intent for the same Run.
        const index = runIndexPath(location, record);
        await withLock(index, async () => {
          try { await verifyRunIndex(location, record); }
          catch (error) { if (error.code !== 'ENOENT') throw error; await atomicJSON(index, runIndex(record)); }
          await atomicJSON(file, record);
        }, signal);
        return { record, existing: false, effects: { localIntentWritten: true, runCreated: false, approvalRestored: false } };
      }, signal);
    },
    async inspect({ intentId, projectId, branchId, signal } = {}) {
      const identity = await account(signal), item = await loaded(identity, intentId);
      expectedScope(item.record, { projectId, branchId }); await scopeCheck(identity, item.record.request, { signal });
      return { record: item.record, authority: 'local-intent-only', approvalRestored: false, platformStateAuthoritative: false };
    },
    async submit({ intentId, expectedRequestDigest, dryRun = false, signal } = {}) {
      if (!digestPattern.test(expectedRequestDigest ?? '')) fail('invalid_argument', 'Explicit submission requires the original expected-request-digest.');
      const identity = await account(signal), item = await loaded(identity, intentId);
      if (item.record.requestDigest !== expectedRequestDigest) fail('intent_digest_conflict', 'The reviewed request digest differs; no submission was sent.');
      const liveScope = await scopeCheck(identity, item.record.request, { signal, targetRequired: true });
      if (item.record.scope.targetRevision !== liveScope.targetRevision) fail('intent_source_changed', 'The prepared target revision changed; review the current source before any new preparation.');
      if (dryRun) return { dryRun: true, record: item.record, request: { method: 'POST', path: '/runtime/runs', body: item.record.request }, effects: { localIntentWritten: false, runCreated: false, approvalRestored: false } };
      let claimed;
      await withLock(item.file, async () => {
        claimed = validateRecord(await secureJSON(item.file), identity, item.id);
        if (claimed.requestDigest !== expectedRequestDigest) fail('intent_digest_conflict', 'The reviewed request changed; no submission was sent.');
        if (claimed.localState !== 'prepared') fail('intent_read_only_recovery', 'This intent has already entered submission. Only inspect or recover its original Run; no automatic resend is permitted.', { intentId: item.id, runId: claimed.request.id, localState: claimed.localState });
        cancelled(signal);
        claimed = { ...claimed, revision: claimed.revision + 1, localState: 'dispatch_claimed', submission: { attemptId: randomUUID(), claimedAt: new Date().toISOString() }, updatedAt: new Date().toISOString() };
        await atomicJSON(item.file, claimed);
      }, signal);
      let run, failure;
      try { run = observedRun(claimed, await client.request('POST', '/runtime/runs', { body: claimed.request, ...(signal ? { signal } : {}) })); }
      catch (error) { failure = error; }
      const refused = failure && (failure.confirmedNotDispatched === true || Number.isInteger(failure.status) && failure.status >= 400 && failure.status < 500);
      const state = failure ? refused ? 'submission_refused' : 'unknown' : 'receipt_observed';
      try {
        await withLock(item.file, async () => {
          const current = validateRecord(await secureJSON(item.file), identity, item.id);
          if (current.submission?.attemptId !== claimed.submission.attemptId || current.requestDigest !== expectedRequestDigest || current.localState !== 'dispatch_claimed') fail('intent_conflict', 'The original local submission marker changed; use original Run reads.');
          await atomicJSON(item.file, { ...current, localState: state, revision: current.revision + 1, updatedAt: new Date().toISOString(), submission: { ...current.submission, ...(run ? { observedState: run.state, observedAt: new Date().toISOString() } : { errorCode: safeErrorCode(failure) }) } });
        });
      } catch { fail('unknown_outcome', 'The original submission may have reached ORAFO but its local outcome could not be recorded. Only read the original Run.', { intentId: item.id, runId: claimed.request.id, requestDigest: expectedRequestDigest }, { exitCode: 3, outcome: 'unknown' }); }
      if (failure) fail(refused ? 'intent_submission_refused' : 'unknown_outcome', refused ? 'The original submission was refused; the same intent will not resend automatically.' : 'The original submission outcome is unknown. Recover only the stored Run id.', { intentId: item.id, runId: claimed.request.id, requestDigest: expectedRequestDigest, causeCode: failure.code ?? 'request_failed' }, { exitCode: refused ? 1 : 3, outcome: refused ? 'refused' : 'unknown' });
      return { intentId: item.id, runId: claimed.request.id, run, localState: state, approvalRestored: false, candidateAdopted: false };
    },
    async recover({ intentId, projectId, branchId, wait = false, waitTimeout = 120000, pollInterval = 1000, signal } = {}) {
      if (typeof wait !== 'boolean' || !Number.isSafeInteger(waitTimeout) || waitTimeout < 0 || waitTimeout > MAX_WAIT_TIMER_MS || !Number.isSafeInteger(pollInterval) || pollInterval < 1 || pollInterval > MAX_WAIT_TIMER_MS) fail('invalid_argument', `Recovery wait controls require a boolean, a timeout of 0..${MAX_WAIT_TIMER_MS} ms and a poll interval of 1..${MAX_WAIT_TIMER_MS} ms.`);
      const identity = await account(signal), item = await loaded(identity, intentId);
      expectedScope(item.record, { projectId, branchId }); await scopeCheck(identity, item.record.request, { signal });
      const run = observedRun(item.record, await client.request('GET', `/runtime/runs/${encodeURIComponent(item.record.request.id)}`, signal ? { signal } : undefined));
      const result = wait ? await waitForRun({ client: { request: async (method, path, options) => observedRun(item.record, await client.request(method, path, options)) }, options: { 'wait-timeout': waitTimeout, 'poll-interval': pollInterval }, expectedRunScope: item.record.scope, signal }, item.record.request.id, run) : { run, complete: run.state === 'succeeded', needsAttention: ['waiting_input', 'waiting_approval', 'waiting_external', 'paused', 'interrupted'].includes(run.state) };
      return { intentId: item.id, runId: item.record.request.id, ...result, journalUpdated: false, approvalRestored: false, localState: item.record.localState };
    },
    async list({ projectId, branchId, limit = 25, cursor, signal } = {}) {
      if (!Number.isSafeInteger(limit) || limit < 1 || limit > 100) fail('invalid_argument', 'Local intent page limit must be between 1 and 100.');
      if (projectId !== undefined) identifier(projectId, 'Project id'); if (branchId !== undefined) identifier(branchId, 'Branch id');
      const identity = await account(signal), location = await accountDirectory(identity, false);
      let after = '';
      if (cursor !== undefined) {
        try { if (typeof cursor !== 'string' || !/^[A-Za-z0-9_-]{1,1024}$/.test(cursor) || Buffer.from(cursor, 'base64url').toString('base64url') !== cursor) throw new Error('bad cursor'); const value = JSON.parse(Buffer.from(cursor, 'base64url').toString('utf8')); if (!object(value) || Object.keys(value).sort().join(',') !== 'binding,last,version' || value.version !== 1 || value.binding !== identity.key || !uuid.test(value.last) || value.last !== value.last.toLowerCase()) throw new Error('bad cursor'); after = value.last; }
        catch { fail('invalid_argument', 'The local intent cursor is invalid or belongs to another account.'); }
      }
      if (!location) return { intents: [], nextCursor: null, authority: 'local-intent-only' };
      const entries = (await readdir(location, { withFileTypes: true })).filter(entry => /^[a-f0-9-]{36}\.json$/.test(entry.name));
      if (entries.length > MAX_INTENT_LIST_SCAN) fail('intent_listing_limit', 'The local account journal exceeds the bounded scan; inspect an original intent id explicitly.');
      const ids = entries.map(entry => entry.name.slice(0, -5)).filter(id => id > after).sort(), visible = [], scopes = new Map();
      for (const id of ids) {
        cancelled(signal);
        const item = await loaded(identity, id), r = item.record;
        if (projectId && r.scope.projectId !== projectId || branchId && r.scope.branchId !== branchId) continue;
        const key = `${r.scope.projectId}/${r.scope.branchId}`;
        if (!scopes.has(key)) {
          try { await scopeCheck(identity, r.request, { signal }); scopes.set(key, true); }
          catch (error) { if ([403, 404].includes(error.status)) scopes.set(key, false); else throw error; }
        }
        if (!scopes.get(key)) continue;
        if (visible.length === limit) return { intents: visible, nextCursor: Buffer.from(JSON.stringify({ version: 1, binding: identity.key, last: visible.at(-1).intentId })).toString('base64url'), authority: 'local-intent-only' };
        visible.push({ intentId: r.intentId, runId: r.request.id, scope: r.scope, requestDigest: r.requestDigest, localState: r.localState, createdAt: r.createdAt, updatedAt: r.updatedAt });
      }
      return { intents: visible, nextCursor: null, authority: 'local-intent-only' };
    },
  };
  return store;
}
