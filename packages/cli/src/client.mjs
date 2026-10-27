import { readFile, mkdir, rename, unlink, lstat, stat, open, link } from 'node:fs/promises';
import { constants, openAsBlob } from 'node:fs';
import { dirname, resolve, basename } from 'node:path';
import { homedir } from 'node:os';
import { randomUUID } from 'node:crypto';
import { setTimeout as delay } from 'node:timers/promises';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const MAX_SESSION_BYTES = 65_536;
const SECRET_KEY = /^(?:password|token|csrf[-_]?token|authorization|proxy-authorization|cookie|set-cookie|secret|(?:x[-_])?api[-_]?key|api[-_]?token|access[-_]?token|refresh[-_]?token|client[-_]?secret|x-billing-signature)$/i;
const LEASE_PROOF_PATH = /^(?:\/api\/v1)?\/projects\/[^/]+\/edit-leases\/[^/]+\/[^/]+\/?$/;
const RESERVED_HEADERS = new Set(['authorization', 'cookie', 'x-csrf-token', 'host', 'content-length', 'transfer-encoding', 'proxy-authorization', 'connection', 'upgrade', 'expect', 'trailer', 'te']);
const USAGE_ERRORS = new Set(['invalid_argument', 'invalid_url', 'invalid_path', 'invalid_auth', 'invalid_body', 'invalid_header', 'invalid_method', 'reserved_header', 'invalid_output', 'request_too_large', 'insecure_transport', 'EEXIST']);
const execFileAsync = promisify(execFile);

// The script is fixed. The file path never appears in PowerShell source or arguments.
const WINDOWS_SESSION_ACL = `
$ErrorActionPreference = 'Stop'
try {
  $path = [Environment]::GetEnvironmentVariable('ORAFO_CLI_SESSION_PERMISSION_PATH', 'Process')
  $mode = [Environment]::GetEnvironmentVariable('ORAFO_CLI_SESSION_PERMISSION_MODE', 'Process')
  $user = [Security.Principal.WindowsIdentity]::GetCurrent().User
  $allowed = @($user.Value, 'S-1-5-18', 'S-1-5-32-544')
  $attributes = [IO.File]::GetAttributes($path)
  if (($attributes -band [IO.FileAttributes]::Directory) -or ($attributes -band [IO.FileAttributes]::ReparsePoint)) { throw 'unsafe file' }
  if ($mode -eq 'protect') {
    $acl = New-Object Security.AccessControl.FileSecurity
    $acl.SetOwner($user)
    $acl.SetAccessRuleProtection($true, $false)
    foreach ($sid in $allowed) {
      $identity = New-Object Security.Principal.SecurityIdentifier($sid)
      $rule = New-Object Security.AccessControl.FileSystemAccessRule($identity, 'FullControl', 'Allow')
      $acl.AddAccessRule($rule)
    }
    [IO.File]::SetAccessControl($path, $acl)
  }
  $actual = [IO.File]::GetAccessControl($path)
  $descriptor = [Security.AccessControl.RawSecurityDescriptor]::new($actual.GetSecurityDescriptorBinaryForm(), 0)
  if ($null -eq $descriptor.DiscretionaryAcl) { throw 'unrestricted access' }
  if ($actual.GetOwner([Security.Principal.SecurityIdentifier]).Value -ne $user.Value) { throw 'unsafe owner' }
  foreach ($rule in $actual.GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])) {
    if ($rule.AccessControlType -eq 'Allow' -and $allowed -notcontains $rule.IdentityReference.Value) { throw 'unsafe access' }
  }
  [Console]::Out.Write('{"safe":true}')
} catch {
  [Console]::Error.Write('session_permission_check_failed')
  exit 1
}`;

async function windowsSessionACL(path, mode = 'check') {
  if (process.platform !== 'win32') return;
  const executable = resolve(process.env.SystemRoot || 'C:\\Windows', 'System32', 'WindowsPowerShell', 'v1.0', 'powershell.exe');
  try {
    const { stdout } = await execFileAsync(executable, ['-NoLogo', '-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', WINDOWS_SESSION_ACL], {
      // Cold PowerShell startup can exceed ten seconds during schema/build
      // sweeps. Keep a finite bound without weakening the ACL verification.
      windowsHide: true, timeout: 30_000, maxBuffer: 1024,
      env: { ...process.env, ORAFO_CLI_SESSION_PERMISSION_PATH: path, ORAFO_CLI_SESSION_PERMISSION_MODE: mode },
    });
    if (JSON.parse(stdout).safe !== true) throw new Error('permission check failed');
  } catch { throw new CliError('session_permissions', 'Cannot secure the local ORAFO session permissions. Choose a private local session file and log in again.'); }
}

export class CliError extends Error {
  constructor(code, message, extra = {}) {
    super(message);
    this.code = code;
    Object.assign(this, extra);
    if (this.exitCode === undefined && this.status === undefined && USAGE_ERRORS.has(code)) this.exitCode = 2;
  }
}

export function normalizeBase(value = 'http://127.0.0.1:8790') {
  let url;
  try { url = new URL(value); } catch { throw new CliError('invalid_url', 'ORAFO_BASE_URL must be an absolute HTTP(S) URL.'); }
  if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password || url.search || url.hash || !['', '/', '/api/v1', '/api/v1/'].includes(url.pathname)) {
    throw new CliError('invalid_url', 'Use the server origin, optionally ending in /api/v1; credentials are supplied separately.');
  }
  return `${url.origin}/api/v1`;
}

function scrub(value, secrets, hideFields) {
  const masks = [...new Set(secrets.filter(item => typeof item === 'string' && item))].sort((a, b) => b.length - a.length);
  const scalar = item => {
    if (typeof item !== 'string') return item;
    for (const secret of masks) item = item.split(secret).join('[REDACTED]');
    return item.replace(/Bearer\s+[^\s"']+/gi, 'Bearer [REDACTED]').replace(/(orafo_session=)[^\s;,"']+/gi, '$1[REDACTED]');
  };
  if (!value || typeof value !== 'object') return scalar(value);
  const result = Array.isArray(value) ? [] : {};
  const seen = new WeakSet([value]);
  const stack = [{ source: value, target: result, depth: 0 }];
  while (stack.length) {
    const { source, target, depth } = stack.pop();
    for (const [key, item] of Object.entries(source)) {
      let replacement;
      if (hideFields && SECRET_KEY.test(key)) replacement = '[REDACTED]';
      else if (item && typeof item === 'object') {
        if (seen.has(item)) replacement = '[CIRCULAR]';
        else if (depth >= 256) replacement = '[TRUNCATED: maximum nesting]';
        else {
          replacement = Array.isArray(item) ? [] : {};
          seen.add(item);
          stack.push({ source: item, target: replacement, depth: depth + 1 });
        }
      } else replacement = scalar(item);
      Object.defineProperty(target, key, { value: replacement, enumerable: true, writable: true, configurable: true });
    }
  }
  return result;
}

export const sanitize = (value, secrets = []) => scrub(value, secrets, false);
export const redact = (value, secrets = []) => scrub(value, secrets, true);

export function sanitizeResult(value, path = '', secrets = []) {
  const result = redact(value, secrets);
  if (LEASE_PROOF_PATH.test(path) && typeof value?.proof?.token === 'string' && result?.proof && typeof result.proof === 'object') {
    result.proof.token = sanitize(value.proof.token, secrets);
  }
  return result;
}

function collectSecrets(value, secrets) {
  const pending = [value];
  const seen = new WeakSet();
  while (pending.length) {
    const current = pending.pop();
    if (!current || typeof current !== 'object' || seen.has(current)) continue;
    seen.add(current);
    for (const [key, item] of Object.entries(current)) {
      if (SECRET_KEY.test(key)) {
        for (const secret of Array.isArray(item) ? item : [item]) if (typeof secret === 'string' && secret) secrets.push(secret);
      } else pending.push(item);
    }
  }
}

function sessionValue(value) {
  if (!value || typeof value !== 'object' || Array.isArray(value) || typeof value.base !== 'string' || normalizeBase(value.base) !== value.base ||
      !['cookie', 'csrfToken'].every(key => typeof value[key] === 'string' && value[key].length > 0 && value[key].length <= 16_384 && !/[\u0000-\u001f\u007f-\uffff]/.test(value[key])) || /\s/.test(value.csrfToken)) {
    throw new CliError('session_invalid', 'The local ORAFO session is invalid; log in again.');
  }
  return { base: value.base, cookie: value.cookie, csrfToken: value.csrfToken };
}

export const defaultSessionPath = (env = process.env) => env.ORAFO_SESSION_FILE || resolve(homedir(), '.orafo', 'session.json');

export async function readSession(path = defaultSessionPath()) {
  let file;
  try {
    const entry = await lstat(path);
    if (!entry.isFile() || entry.isSymbolicLink()) throw new Error('not a regular file');
    file = await open(path, constants.O_RDONLY | (constants.O_NOFOLLOW ?? 0));
    const info = await file.stat();
    if (!info.isFile() || info.size > MAX_SESSION_BYTES || (process.platform !== 'win32' && ((info.mode & 0o077) !== 0 || (process.getuid && info.uid !== process.getuid())))) throw new Error('unsafe session file');
    await windowsSessionACL(resolve(path));
    const checked = await lstat(path);
    if (checked.dev !== info.dev || checked.ino !== info.ino) throw new Error('session changed during permission check');
    const buffer = Buffer.alloc(MAX_SESSION_BYTES + 1);
    let size = 0;
    while (size < buffer.length) {
      const { bytesRead } = await file.read(buffer, size, buffer.length - size, size);
      if (!bytesRead) break;
      size += bytesRead;
    }
    if (size > MAX_SESSION_BYTES) throw new Error('session is too large');
    return sessionValue(JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(buffer.subarray(0, size))));
  }
  catch (error) {
    if (error.code === 'ENOENT') return null;
    throw new CliError('session_invalid', 'Cannot read the local ORAFO session; log in again or set ORAFO_API_TOKEN.');
  } finally { await file?.close().catch(() => {}); }
}

async function withSessionLock(path, action) {
  const lockPath = `${path}.lock`;
  const started = Date.now();
  // A Windows file in delete-pending state can report EPERM/EBUSY instead of
  // EEXIST to a concurrent exclusive open. Keep the same bounded contention
  // handling; never treat these errors as a successful lock acquisition.
  const contention = error => error.code === 'EEXIST' || process.platform === 'win32' && ['EPERM', 'EBUSY'].includes(error.code);
  let lock;
  while (!lock) {
    try {
      lock = await open(lockPath, 'wx', 0o600);
      await lock.writeFile(JSON.stringify({ pid: process.pid }));
    } catch (error) {
      if (lock) { await lock.close().catch(() => {}); await unlink(lockPath).catch(() => {}); throw error; }
      if (!contention(error)) throw error;
      try {
        const entry = await lstat(lockPath);
        if (!entry.isFile() || entry.isSymbolicLink() || entry.size > 256) throw new CliError('session_busy', 'The session lock is unsafe; choose another session file.');
        let owner;
        try { owner = JSON.parse(await readFile(lockPath, 'utf8')); } catch { /* The owner may still be writing. */ }
        let stale = !owner && Date.now() - entry.mtimeMs > 30_000;
        if (Number.isInteger(owner?.pid) && owner.pid > 0) {
          try { process.kill(owner.pid, 0); } catch (reason) { stale = reason.code === 'ESRCH'; }
        }
        if (stale) {
          // Serialize reapers for this exact inode. A contender that observed an
          // old lock must never unlink the replacement lock acquired by another process.
          const claimPath = `${lockPath}.${entry.dev}.${entry.ino}.reap`;
          let claim;
          let recheck = false;
          try {
            claim = await open(claimPath, 'wx', 0o600);
            const current = await lstat(lockPath);
            if (current.dev === entry.dev && current.ino === entry.ino) await unlink(lockPath);
            recheck = true;
          } catch (reason) { if (reason.code === 'ENOENT') recheck = true; else if (reason.code !== 'EEXIST') throw reason; }
          finally { if (claim) { await claim.close().catch(() => {}); await unlink(claimPath).catch(() => {}); } }
          if (recheck) continue;
        }
      } catch (reason) { if (reason.code !== 'ENOENT' && !contention(reason)) throw reason; }
      if (Date.now() - started > 30_000) throw new CliError('session_busy', 'Another ORAFO process is updating this session; retry after it finishes.');
      await delay(20);
    }
  }
  try { return await action(); }
  finally { await lock.close().catch(() => {}); await unlink(lockPath).catch(() => {}); }
}

export async function saveSession(session, path = defaultSessionPath()) {
  const value = sessionValue(session);
  const serialized = `${JSON.stringify(value)}\n`;
  if (Buffer.byteLength(serialized) > MAX_SESSION_BYTES) throw new CliError('session_invalid', 'The local session exceeds the supported byte limit.');
  path = resolve(path);
  await mkdir(dirname(path), { recursive: true, mode: 0o700 });
  const temporary = `${path}.${randomUUID()}.tmp`;
  let file;
  try {
    // Each writer owns a unique private candidate. Secure and flush it before
    // contending for the shared session lock: twelve Windows ACL helpers must
    // not consume twelve serial cold starts inside the same 30-second lock wait.
    file = await open(temporary, 'wx', 0o600);
    await windowsSessionACL(temporary, 'protect');
    await file.writeFile(serialized);
    await file.sync();
    await file.close(); file = undefined;
    await withSessionLock(path, async () => {
      try {
        const entry = await lstat(path);
        if (!entry.isFile() || entry.isSymbolicLink()) throw new CliError('session_invalid', 'The session destination must be a regular file.');
      } catch (error) { if (error.code !== 'ENOENT') throw error; }
      await rename(temporary, path);
    });
  } finally { await file?.close().catch(() => {}); await unlink(temporary).catch(() => {}); }
}

export async function removeSession(path = defaultSessionPath(), expectedSession) {
  path = resolve(path);
  try { await stat(dirname(path)); } catch (error) { if (error.code === 'ENOENT') return false; throw error; }
  return withSessionLock(path, async () => {
    if (expectedSession === null) {
      try { await readSession(path); return false; }
      catch (error) { if (error.code !== 'session_invalid') throw error; }
    } else if (expectedSession !== undefined) {
      const current = await readSession(path);
      if (!current || current.base !== expectedSession?.base || current.cookie !== expectedSession?.cookie) return false;
    }
    try { await unlink(path); return true; } catch (error) { if (error.code === 'ENOENT') return false; throw error; }
  });
}

function positiveLimit(value, name, max = Number.MAX_SAFE_INTEGER) {
  if (!Number.isSafeInteger(value) || value < 1 || value > max) throw new CliError('invalid_argument', `${name} must be a positive integer no greater than ${max}.`);
  return value;
}

function serializeBody(body) {
  try {
    const payload = JSON.stringify(body, (_key, value) => {
      if (typeof value === 'number' && (!Number.isFinite(value) || (Number.isInteger(value) && !Number.isSafeInteger(value)))) throw new Error('unsafe number');
      return value;
    });
    const value = JSON.parse(payload);
    const pending = [{ item: value, depth: 0 }];
    while (pending.length) {
      const { item, depth } = pending.pop();
      if (!item || typeof item !== 'object') continue;
      if (depth > 100) throw new Error('excessive nesting');
      for (const nested of Object.values(item)) pending.push({ item: nested, depth: depth + 1 });
    }
    return { payload, value };
  } catch { throw new CliError('invalid_body', 'The request body must be valid JSON with finite, safely represented numbers and no more than 100 levels of nesting.'); }
}

function validateResponseNumbers(value) {
  const pending = [value];
  while (pending.length) {
    const item = pending.pop();
    if (typeof item === 'number' && (!Number.isFinite(item) || Number.isInteger(item) && !Number.isSafeInteger(item))) throw new Error('unsupported response number');
    if (item && typeof item === 'object') for (const nested of Object.values(item)) pending.push(nested);
  }
}

function parseResponseJSON(bytes) {
  const value = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes));
  validateResponseNumbers(value);
  return value;
}

function isJSONContentType(value) {
  return /^(?:application|text)\/(?:[a-z0-9.!#$&^_+-]+\+)?json$/i.test(value.split(';', 1)[0].trim());
}

function relativeAPIPath(path) {
  // apiURL has already rejected malformed escapes, encoded delimiters and
  // repeated encodings. Decode spelling aliases before applying route policy.
  return decodeURIComponent(path).replace(/^\/api\/v1(?=\/|$)/, '').replace(/\/+$/, '');
}

function outputPolicy(path, headers) {
  const route = relativeAPIPath(path);
  const credentialLifecycle = /^\/auth(?:\/|$)/.test(route) || /^\/invitations(?:\/|$)/.test(route) || /^\/workspaces\/[^/]+\/switch$/.test(route);
  if (credentialLifecycle) return 'json-control';
  if (!isJSONContentType(headers.get('content-type') ?? '')) return 'artifact';
  const attachment = /^\s*attachment(?:\s*;|\s*$)/i.test(headers.get('content-disposition') ?? '');
  // Explicit downloadable JSON artifacts retain exact bytes for import and
  // content hashes. Control JSON follows the normal bounded, redacted policy;
  // credential endpoints cannot override it with an attachment header.
  return attachment ? 'artifact' : 'json-control';
}

function requestIdentity(path, body, headers) {
  const identity = {};
  const route = relativeAPIPath(path);
  const payload = body && typeof body === 'object' && !Array.isArray(body) ? body : {};
  const retain = (key, value) => { if (typeof value === 'string' && value) identity[key] = value; };
  for (const key of ['commandId', 'messageId', 'operationId']) retain(key, payload[key]);
  const run = route.match(/^\/runtime\/runs\/([^/]+)(?:\/|$)/);
  if (run) retain('runId', run[1]);
  if (route === '/runtime/runs' || route === '/runtime/speech-documents/assemble') retain('runId', payload.id);
  const conversation = route.match(/^\/runtime\/personal\/conversations\/([^/]+)(?:\/|$)/);
  if (conversation) retain('conversationId', conversation[1]);
  if (route === '/runtime/personal/conversations') retain('conversationId', payload.id);
  if (/^\/runtime\/personal\/conversations\/[^/]+\/messages$/.test(route)) {
    retain('messageId', payload.id);
    retain('runId', payload.runId);
  }
  const proposal = route.match(/^\/runtime\/personal\/conversations\/[^/]+\/proposals\/([^/]+)\/(?:confirm|reject)$/);
  if (proposal) retain('proposalId', proposal[1]);
  if (route === '/runtime/plans') retain('requestId', payload.requestId);
  const productionPlan = route.match(/^\/runtime\/plans\/([^/]+)(?:\/|$)/);
  if (productionPlan) retain('planId', productionPlan[1]);
  if (route === '/billing/orders') retain('requestKey', payload.requestKey);
  const order = route.match(/^\/billing\/orders\/([^/]+)(?:\/|$)/);
  if (order) retain('orderId', order[1]);
  if (route === '/billing/payment-webhook') retain('orderId', payload.orderId);
  if (route === '/runtime/experiments/plans') retain('planId', payload.id);
  if (/^\/runtime\/experiments(?:\/|$)/.test(route)) {
    for (const key of ['experimentId', 'planId', 'reviewId', 'resultId']) retain(key, payload[key]);
  }
  if (route === '/runtime/prompt-authoring/previews') retain('previewId', payload.id);
  if (headers.has('Idempotency-Key')) retain('operationId', headers.get('Idempotency-Key'));
  return identity;
}

function apiURL(base, path) {
  if (typeof path !== 'string' || !path.startsWith('/') || path.startsWith('//') || /[\\#?\u0000-\u0020\u007f]/.test(path)) throw new CliError('invalid_path', 'Use an API path without a host, controls, query string, fragments, or traversal. Supply query parameters separately.');
  for (const segment of path.split('/')) {
    let decoded;
    try { decoded = decodeURIComponent(segment); } catch { throw new CliError('invalid_path', 'The API path contains an invalid percent escape.'); }
    if (decoded === '.' || decoded === '..' || /[/\\#?\u0000-\u0020\u007f]/.test(decoded) || /%[\da-f]{2}/i.test(decoded)) throw new CliError('invalid_path', 'Encoded traversal, delimiters, and controls are not allowed in API paths.');
  }
  const fullPath = path.startsWith('/api/v1/') || path === '/api/v1' || path.startsWith('/health/') ? path : `/api/v1${path}`;
  const url = new URL(fullPath, base);
  if (url.origin !== new URL(base).origin || (!url.pathname.startsWith('/api/v1/') && url.pathname !== '/api/v1' && !url.pathname.startsWith('/health/'))) throw new CliError('invalid_path', 'Path must stay inside the ORAFO API.');
  return url;
}

async function outputTarget(output) {
  if (typeof output !== 'string' || !output) throw new CliError('invalid_output', 'Supply a nonempty output file path.');
  const target = resolve(output);
  try {
    if (!(await stat(dirname(target))).isDirectory()) throw new Error('not a directory');
    try { await lstat(target); throw new CliError('EEXIST', 'The output file already exists; choose a new file before sending the request.'); }
    catch (error) { if (error.code !== 'ENOENT') throw error; }
  } catch (error) {
    if (error instanceof CliError) throw error;
    throw new CliError('invalid_output', 'The output parent must be an existing writable directory.');
  }
  return target;
}

async function consume(response, limit, signal, write) {
  const length = response.headers.get('content-length');
  if (length && /^\d+$/.test(length) && BigInt(length) > BigInt(limit)) {
    response.body?.cancel().catch(() => {});
    throw new CliError('response_too_large', 'The response exceeds the configured byte limit.');
  }
  if (!response.body) return write ? 0 : Buffer.alloc(0);
  const reader = response.body.getReader();
  const parts = [];
  let size = 0;
  const onAbort = () => { reader.cancel(signal.reason).catch(() => {}); };
  signal.addEventListener('abort', onAbort, { once: true });
  try {
    for (;;) {
      signal.throwIfAborted();
      const { done, value } = await reader.read();
      signal.throwIfAborted();
      if (done) break;
      size += value.byteLength;
      if (size > limit) throw new CliError('response_too_large', 'The response exceeds the configured byte limit.');
      if (write) await write(value);
      else parts.push(Buffer.from(value));
    }
    return write ? size : Buffer.concat(parts, size);
  } catch (error) { reader.cancel().catch(() => {}); throw error; }
  finally { signal.removeEventListener('abort', onAbort); reader.releaseLock(); }
}

function streamOptions(value) {
  if (value === undefined) return undefined;
  if (!value || typeof value !== 'object' || Array.isArray(value) || Object.keys(value).some(key => !['maxEvents', 'durationMs'].includes(key))) throw new CliError('invalid_argument', 'eventStream accepts maxEvents and durationMs only.');
  const options = { maxEvents: value.maxEvents ?? 100, durationMs: value.durationMs ?? 1000 };
  if (!Number.isSafeInteger(options.maxEvents) || options.maxEvents < 1 || options.maxEvents > 1000 || !Number.isSafeInteger(options.durationMs) || options.durationMs < 1 || options.durationMs > 60000) throw new CliError('invalid_argument', 'eventStream requires 1..1000 events and a 1..60000 ms window.');
  return options;
}

async function consumeEvents(response, options, maximumBytes, signal, initialId = '') {
  if (!response.body) throw new CliError('bad_response', 'The event stream has no readable body.');
  const length = response.headers.get('content-length');
  if (length && /^\d+$/.test(length) && BigInt(length) > BigInt(maximumBytes)) {
    await response.body.cancel().catch(() => {});
    throw new CliError('response_too_large', 'The event stream declares a response larger than the configured byte limit.');
  }
  const reader = response.body.getReader();
  const decoder = new TextDecoder('utf-8', { fatal: true });
  const events = [];
  let pending = '', data = [], event = '', eventId = initialId, lastEventId = initialId, retryMs, receivedBytes = 0;
  let stopped = 'eof', skipLeadingLF = false;
  let timer, abort;
  const windowEnded = new Promise(resolve => { timer = setTimeout(() => resolve({ windowEnded: true }), options.durationMs); });
  const aborted = new Promise(resolve => { abort = () => resolve({ aborted: true }); signal.addEventListener('abort', abort, { once: true }); });
  function line(text) {
    if (text === '') {
      lastEventId = eventId;
      if (data.length) {
        const raw = data.join('\n');
        let payload = raw;
        // JSON events retain exact numeric validation and field redaction. Plain
        // SSE text remains text; no raw duplicate can reveal redacted JSON fields.
        try { payload = JSON.parse(raw); }
        catch (error) { if (!(error instanceof SyntaxError)) throw error; }
        if (payload !== raw) validateResponseNumbers(payload);
        events.push({ event: event || 'message', id: eventId, data: payload });
      }
      data = []; event = '';
      return;
    }
    if (text.startsWith(':')) return;
    const colon = text.indexOf(':');
    const field = colon < 0 ? text : text.slice(0, colon);
    let value = colon < 0 ? '' : text.slice(colon + 1);
    if (value.startsWith(' ')) value = value.slice(1);
    if (field === 'data') data.push(value);
    else if (field === 'event') event = value;
    else if (field === 'id' && !value.includes('\0')) eventId = value;
    else if (field === 'retry' && /^\d+$/.test(value) && Number.isSafeInteger(Number(value))) retryMs = Number(value);
  }
  function drain() {
    if (skipLeadingLF && pending.startsWith('\n')) pending = pending.slice(1);
    skipLeadingLF = false;
    let from = 0;
    for (let at = 0; at < pending.length; at++) {
      const char = pending[at];
      if (char !== '\r' && char !== '\n') continue;
      line(pending.slice(from, at));
      if (char === '\r' && at === pending.length - 1) skipLeadingLF = true;
      if (char === '\r' && pending[at + 1] === '\n') at++;
      from = at + 1;
      if (events.length >= options.maxEvents) { pending = ''; return true; }
    }
    pending = pending.slice(from);
    return false;
  }
  try {
    while (true) {
      if (signal.aborted) throw new CliError('request_cancelled', 'The event read was cancelled; no platform cancellation was submitted.');
      const next = await Promise.race([reader.read(), windowEnded, aborted]);
      if (next.aborted) throw new CliError('request_cancelled', 'The event read was cancelled; no platform cancellation was submitted.');
      if (next.windowEnded) { stopped = 'time-limit'; break; }
      if (next.done) {
        pending += decoder.decode();
        if (drain()) stopped = 'event-limit';
        break;
      }
      receivedBytes += next.value.byteLength;
      if (receivedBytes > maximumBytes) throw new CliError('response_too_large', 'The bounded event stream exceeds the configured response byte limit.');
      pending += decoder.decode(next.value, { stream: true });
      if (drain()) { stopped = 'event-limit'; break; }
    }
    return { events, lastEventId, ...(retryMs === undefined ? {} : { retryMs }), receivedBytes, stopReason: stopped, coverage: { completeHistory: false, bounded: true }, continuation: { cursor: lastEventId || null, automaticReconnect: false, permissionRecheckRequired: true } };
  } catch (error) {
    if (signal.aborted) throw new CliError('request_cancelled', 'The event read was cancelled; no platform cancellation was submitted.');
    if (error instanceof CliError) throw error;
    throw new CliError('bad_response', 'The event stream was interrupted or contains invalid UTF-8.');
  } finally {
    clearTimeout(timer);
    signal.removeEventListener('abort', abort);
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}

export function createClient({ baseUrl, token, session, fetchImpl = fetch, timeoutMs = 30_000, maxResponseBytes = 16 * 1024 * 1024, maxDownloadBytes = 2 * 1024 * 1024 * 1024, maxRequestBytes = 256 * 1024 * 1024, allowInsecureHttp = false } = {}) {
  const base = normalizeBase(baseUrl ?? process.env.ORAFO_BASE_URL);
  if (typeof allowInsecureHttp !== 'boolean') throw new CliError('invalid_argument', 'allowInsecureHttp must be a boolean.');
  const origin = new URL(base);
  const loopback = origin.hostname === 'localhost' || ['::1', '[::1]'].includes(origin.hostname) || /^127(?:\.\d{1,3}){3}$/.test(origin.hostname);
  if (origin.protocol === 'http:' && !loopback && !allowInsecureHttp) throw new CliError('insecure_transport', 'Use HTTPS for remote ORAFO servers, or explicitly allow insecure HTTP.');
  token ??= process.env.ORAFO_API_TOKEN;
  if (token !== undefined && (typeof token !== 'string' || /[^\x21-\x7e]/.test(token))) throw new CliError('invalid_auth', 'ORAFO_API_TOKEN must contain a single HTTP bearer token.');
  if (session && (!token && session.base === base)) session = sessionValue(session);
  else session = undefined;
  positiveLimit(timeoutMs, 'timeoutMs', 2_147_483_647);
  positiveLimit(maxResponseBytes, 'maxResponseBytes'); positiveLimit(maxDownloadBytes, 'maxDownloadBytes'); positiveLimit(maxRequestBytes, 'maxRequestBytes');
  if (typeof fetchImpl !== 'function') throw new CliError('invalid_argument', 'fetchImpl must be a function.');
  const authMode = token ? 'bearer' : session?.cookie ? 'session' : 'none';
  const authSecrets = [token, session?.cookie, session?.csrfToken, session?.cookie.match(/(?:^|;\s*)orafo_session=([^;]+)/)?.[1]].filter(Boolean);
  return {
    base,
    authMode,
    sanitize: value => sanitize(value, authSecrets),
    sanitizeResult: (value, path) => sanitizeResult(value, path, authSecrets),
    async request(method, path, { body, query, output, headers: extraHeaders, form, rawBody, contentType, raw = false, signal, dryRun = false, eventStream } = {}) {
      if (typeof method !== 'string') throw new CliError('invalid_method', 'Supply an HTTP method.');
      method = method.toUpperCase();
      if (!['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'].includes(method)) throw new CliError('invalid_method', 'Unsupported HTTP method.');
      if (signal !== undefined && !(signal instanceof AbortSignal)) throw new CliError('invalid_argument', 'signal must be an AbortSignal.');
      if (signal?.aborted) throw new CliError('request_cancelled', 'The request was cancelled before sending.', { confirmedNotDispatched: true });
      const url = apiURL(base, path);
      const secrets = [token, session?.cookie, session?.csrfToken].filter(Boolean);
      const cookieToken = session?.cookie.match(/(?:^|;\s*)orafo_session=([^;]+)/)?.[1];
      if (cookieToken) secrets.push(cookieToken);
      if (query !== undefined && (!query || typeof query !== 'object' || Array.isArray(query))) throw new CliError('invalid_argument', 'Query parameters must be an object.');
      collectSecrets(query, secrets);
      for (const [key, values] of Object.entries(query ?? {})) for (const value of Array.isArray(values) ? values : [values]) {
        if (value !== undefined && value !== null && (!['string', 'number', 'boolean'].includes(typeof value) || (typeof value === 'number' && !Number.isFinite(value)))) throw new CliError('invalid_argument', 'Query values must be strings, finite numbers, booleans, or arrays of those values.');
        if (value !== undefined && value !== null) url.searchParams.append(key, String(value));
      }
      let headers;
      try { headers = new Headers(extraHeaders); } catch { throw new CliError('invalid_header', 'Request headers contain an invalid name or value.'); }
      for (const [key, value] of headers) {
        if (RESERVED_HEADERS.has(key)) throw new CliError('reserved_header', `Use ORAFO authentication and transport settings for ${key}.`);
        if (SECRET_KEY.test(key)) secrets.push(value);
      }
      if (!headers.has('Accept')) headers.set('Accept', raw || output ? '*/*' : 'application/json');
      if (token) headers.set('Authorization', `Bearer ${token}`);
      else if (session?.cookie) {
        headers.set('Cookie', session.cookie);
        if (method !== 'GET' && method !== 'HEAD') headers.set('X-CSRF-Token', session.csrfToken);
      }
      const events = streamOptions(eventStream);
      if (events && (method !== 'GET' || output !== undefined || raw || body !== undefined || form !== undefined || rawBody !== undefined || contentType !== undefined)) throw new CliError('invalid_argument', 'eventStream requires GET without output, raw response, or a request body.');
      if (events) headers.set('Accept', 'text/event-stream');
      if (raw && output !== undefined) throw new CliError('invalid_argument', 'Choose an in-memory raw response or an output file.');
      if ([body !== undefined, form !== undefined, rawBody !== undefined].filter(Boolean).length > 1) throw new CliError('invalid_body', 'Choose JSON, multipart fields, or a raw body file.');
      let payload;
      let jsonBody;
      if (form !== undefined) {
        if (!(form instanceof FormData)) throw new CliError('invalid_body', 'form must be a FormData object.');
        if (headers.has('content-type')) throw new CliError('invalid_header', 'Multipart Content-Type is set automatically with its boundary.');
        payload = form;
        for (const [key, value] of form) if (SECRET_KEY.test(key) && typeof value === 'string') secrets.push(value);
      }
      else if (rawBody !== undefined) {
        if (!(typeof rawBody === 'string' || rawBody instanceof ArrayBuffer || ArrayBuffer.isView(rawBody) || rawBody instanceof Blob)) throw new CliError('invalid_body', 'rawBody must be a string, bytes, ArrayBuffer, or Blob.');
        payload = rawBody;
        try { headers.set('Content-Type', contentType || 'application/octet-stream'); } catch { throw new CliError('invalid_header', 'Invalid raw Content-Type.'); }
      }
      else if (body !== undefined) {
        headers.set('Content-Type', 'application/json');
        const serialized = serializeBody(body); payload = serialized.payload; jsonBody = serialized.value;
        collectSecrets(jsonBody, secrets);
      }
      let requestBytes = 0;
      if (form) {
        for (const [name, value] of form) requestBytes += 256 + 3 * Buffer.byteLength(name) + (typeof value === 'string' ? Buffer.byteLength(value) : value.size + 3 * Buffer.byteLength(value.name) + Buffer.byteLength(value.type));
      } else if (payload !== undefined) requestBytes = typeof payload === 'string' ? Buffer.byteLength(payload) : payload.size ?? payload.byteLength;
      if (requestBytes > maxRequestBytes) throw new CliError('request_too_large', 'The request body exceeds the configured byte limit.');
      if (['GET', 'HEAD'].includes(method) && payload !== undefined) throw new CliError('invalid_body', 'GET/HEAD requests cannot have a body.');
      const identity = requestIdentity(url.pathname, body, headers);
      const responseSecrets = [...secrets];
      if (LEASE_PROOF_PATH.test(url.pathname) && typeof jsonBody?.proof?.token === 'string') {
        // The one business proof supplied to a lease operation must remain
        // usable. Remove only that occurrence: if the same bytes also came
        // from an auth credential, password, header or query, they stay secret.
        const at = responseSecrets.lastIndexOf(jsonBody.proof.token);
        if (at !== -1) responseSecrets.splice(at, 1);
      }
      const target = output === undefined ? undefined : await outputTarget(output);
      if (dryRun) {
        const visibleHeaders = Object.fromEntries([...headers].filter(([key]) => !['authorization', 'cookie', 'x-csrf-token'].includes(key)));
        const preview = { method, path: url.pathname, ...(query ? { query } : {}), headers: visibleHeaders, ...(jsonBody !== undefined ? { body: jsonBody } : {}), ...(target ? { output: target } : {}), ...(events ? { eventStream: events } : {}) };
        if (form) preview.bodySummary = { type: 'multipart', fields: [...form].map(([name, value]) => typeof value === 'string' ? { name, value: SECRET_KEY.test(name) ? '[REDACTED]' : value } : { name, filename: value.name, bytes: value.size, contentType: value.type }) };
        if (rawBody !== undefined) preview.bodySummary = { type: 'raw', bytes: typeof rawBody === 'string' ? Buffer.byteLength(rawBody) : rawBody.size ?? rawBody.byteLength, contentType: headers.get('content-type') };
        return { dryRun: true, request: redact(preview, secrets), authentication: authMode };
      }
      const writing = !['GET', 'HEAD', 'OPTIONS'].includes(method);
      const operationError = (code, message, extra = {}, ambiguous = writing) => new CliError(ambiguous ? 'unknown_outcome' : code, message, redact({ ...extra, exitCode: ambiguous ? 3 : 1, ...(ambiguous ? { outcome: 'unknown', details: { ...identity, ...extra.details } } : {}) }, secrets));
      let temporary, file;
      if (target) {
        temporary = `${target}.${randomUUID()}.tmp`;
        const probe = `${temporary}.probe`;
        try {
          file = await open(temporary, 'wx', 0o600);
          await link(temporary, probe);
          await unlink(probe);
        } catch {
          await file?.close().catch(() => {});
          await unlink(probe).catch(() => {}); await unlink(temporary).catch(() => {});
          throw new CliError('invalid_output', 'The output directory must support writable files and atomic hard links; the request was not sent.', { confirmedNotDispatched: true });
        }
      }
      try {
        if (signal?.aborted) throw new CliError('request_cancelled', 'The request was cancelled before sending.', { confirmedNotDispatched: true });
        const deadline = AbortSignal.timeout(Math.min(2_147_483_647, timeoutMs + (events?.durationMs ?? 0)));
        const requestSignal = signal ? AbortSignal.any([signal, deadline]) : deadline;
        let response;
        try {
          response = await fetchImpl(url, { method, headers, body: payload, redirect: 'manual', signal: requestSignal });
        } catch (error) {
          throw operationError(requestSignal.aborted ? 'request_cancelled' : 'network_error', writing ? 'The request may have reached ORAFO. Query the original run or operation before trying again.' : requestSignal.aborted ? 'The request timed out or was cancelled.' : 'Cannot reach ORAFO. Check the server URL and that npm run dev is running.');
        }
        const type = response.headers.get('content-type') ?? '';
        if (!events && response.ok && type.split(';')[0].trim().toLowerCase() === 'text/event-stream') {
          await response.body?.cancel().catch(() => {});
          throw operationError('event_stream_options_required', 'Continuous SSE reads require explicit eventStream bounds (CLI --event-limit and --event-duration-ms); use events read for scoped continuation.', { status: response.status });
        }
        if (events && response.ok) {
          if (type.split(';')[0].trim().toLowerCase() !== 'text/event-stream') {
            await response.body?.cancel().catch(() => {});
            throw operationError('unexpected_content_type', 'The requested event read did not return text/event-stream.', { status: response.status });
          }
          try {
            const initialId = headers.get('Last-Event-ID') ?? (typeof query?.cursor === 'string' ? query.cursor : '');
            return sanitizeResult(await consumeEvents(response, events, maxResponseBytes, requestSignal, initialId), url.pathname, responseSecrets);
          } catch (error) { throw operationError(error.code ?? 'bad_response', error.message, { status: response.status }); }
        }
        if (target && response.ok) {
          let size;
          try {
            if (outputPolicy(url.pathname, response.headers) === 'json-control') {
              const bytes = await consume(response, Math.min(maxResponseBytes, maxDownloadBytes), requestSignal);
              if (!bytes.length && ![204, 205].includes(response.status) && method !== 'HEAD') throw new CliError('bad_response', 'ORAFO returned an empty JSON response.');
              let value;
              if (bytes.length) {
                try { value = parseResponseJSON(bytes); }
                catch { throw new CliError('bad_response', 'ORAFO returned invalid JSON.'); }
              }
              const saved = bytes.length ? Buffer.from(JSON.stringify(sanitizeResult(value, url.pathname, responseSecrets)) + '\n') : bytes;
              if (saved.length > maxDownloadBytes) throw new CliError('response_too_large', 'The saved response exceeds the configured byte limit.');
              await file.writeFile(saved);
              size = saved.length;
            } else {
              size = await consume(response, maxDownloadBytes, requestSignal, async chunk => { try { await file.writeFile(chunk); } catch { throw new CliError('output_write_failed', 'Cannot write the downloaded file.'); } });
            }
          }
          catch (error) { throw operationError(error.code ?? 'bad_response', 'The response could not be saved completely. Query the original operation before resubmitting.', { status: response.status }); }
          try {
            await file.sync(); await file.close(); file = undefined;
            await link(temporary, target);
          } catch {
            throw new CliError('output_write_failed', 'ORAFO completed the request, but the output file could not be finalized. Query the original operation before resubmitting.', redact({ status: response.status, exitCode: writing ? 3 : 1, outcome: 'succeeded', details: identity }, secrets));
          }
          return { file: target, bytes: size, contentType: type, status: response.status };
        }
        let bytes;
        try { bytes = await consume(response, maxResponseBytes, requestSignal); }
        catch (error) {
          throw operationError(error.code === 'response_too_large' ? error.code : 'bad_response', error.code === 'response_too_large' ? 'The response exceeds the configured byte limit. Query the original operation before resubmitting.' : 'The response was interrupted. Query the original operation before resubmitting.', { status: response.status }, writing && (response.ok || response.status >= 500));
        }
        let data;
        if (isJSONContentType(type) && !bytes.length && ![204, 205].includes(response.status) && method !== 'HEAD') {
          throw operationError('bad_response', 'ORAFO returned an empty JSON response. Query the original operation before resubmitting.', { status: response.status }, writing && (response.ok || response.status >= 500));
        }
        if (isJSONContentType(type) && bytes.length) {
          try {
            data = parseResponseJSON(bytes);
          }
          catch { throw operationError('bad_response', 'ORAFO returned invalid JSON. Query the original operation before resubmitting.', { status: response.status }, writing && (response.ok || response.status >= 500)); }
        }
        if (!response.ok) {
          const detail = data?.error ?? data ?? {};
          if (writing && response.status >= 500) throw operationError('unknown_outcome', 'The server or gateway failed after a write. Query the original run or operation before trying again.', { status: response.status, details: { serverCode: detail.code, serverDetails: detail.details }, requestId: detail.requestId });
          throw new CliError(redact(typeof detail.code === 'string' ? detail.code : `http_${response.status}`, secrets), redact(typeof detail.message === 'string' ? detail.message : `ORAFO returned HTTP ${response.status}.`, secrets), redact({ status: response.status, details: detail.details, requestId: detail.requestId, currentRevision: detail.currentRevision }, secrets));
        }
        if (raw) return { data, bytes, headers: response.headers, status: response.status };
        if (response.status === 204 || !bytes.length) return { status: response.status };
        if (data !== undefined) return data;
        throw new CliError('output_required', 'The request completed and returned a file. Supply --output for future file requests; query the original operation before resubmitting this request.', redact({ status: response.status, contentType: type, exitCode: writing ? 3 : 1, ...(writing ? { outcome: 'succeeded', details: identity } : {}) }, secrets));
      } finally {
        await file?.close().catch(() => {});
        if (temporary) await unlink(temporary).catch(() => {});
      }
    },
  };
}

export async function createMultipart(fields = [], files = []) {
  const result = new FormData();
  for (const field of fields) {
    const [name, value] = splitPair(field);
    result.append(name, value);
  }
  for (const field of files) {
    const [name, input] = splitPair(field);
    const file = input.startsWith('@') ? input.slice(1) : input;
    if (!(await stat(file)).isFile()) throw new CliError('invalid_body', 'Multipart inputs must be regular files.');
    result.append(name, await openAsBlob(file), basename(file));
  }
  return result;
}

export function splitPair(value) {
  if (typeof value !== 'string') throw new CliError('invalid_argument', 'Expected a name=value string.');
  const separator = String(value).indexOf('=');
  if (separator < 1) throw new CliError('invalid_argument', `Expected name=value: ${String(value).split('=')[0]}`);
  return [value.slice(0, separator), value.slice(separator + 1)];
}
