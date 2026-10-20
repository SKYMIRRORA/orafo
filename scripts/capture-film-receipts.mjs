import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';

const UUID = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const states = new Set(['queued', 'running', 'waiting_input', 'waiting_approval', 'waiting_external', 'pausing', 'paused', 'cancel_requested', 'cancelled', 'succeeded', 'failed', 'interrupted']);
const terminal = new Set(['succeeded', 'failed', 'cancelled']);
const sha = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
const fail = message => { throw new Error(message); };
const object = value => value && typeof value === 'object' && !Array.isArray(value);
function noLinks(absolute) {
  const parsed = path.parse(absolute); let current = parsed.root;
  for (const part of absolute.slice(parsed.root.length).split(path.sep).filter(Boolean)) {
    current = path.join(current, part);
    if (fs.lstatSync(current).isSymbolicLink()) fail('Linked paths are forbidden');
  }
}
function privateDirectory(directory) {
  fs.mkdirSync(directory, { mode: 0o700 });
  if (process.platform !== 'win32') return;
  // Protect descendants before storing any response. Never store a login or
  // session file, and never substitute POSIX chmod for Windows access control.
  const script = `$ErrorActionPreference='Stop'; $p=$env:ORAFO_CAPTURE_PRIVATE_DIRECTORY; $sid=[Security.Principal.WindowsIdentity]::GetCurrent().User; $acl=New-Object Security.AccessControl.DirectorySecurity; $acl.SetOwner($sid); $acl.SetAccessRuleProtection($true,$false); $inherit=[Security.AccessControl.InheritanceFlags]'ContainerInherit,ObjectInherit'; $prop=[Security.AccessControl.PropagationFlags]::None; foreach($owner in @($sid,[Security.Principal.SecurityIdentifier]::new('S-1-5-18'))) { $acl.AddAccessRule([Security.AccessControl.FileSystemAccessRule]::new($owner,[Security.AccessControl.FileSystemRights]::FullControl,$inherit,$prop,[Security.AccessControl.AccessControlType]::Allow)) }; [IO.Directory]::SetAccessControl($p,$acl); $checked=[IO.Directory]::GetAccessControl($p); if(-not $checked.AreAccessRulesProtected -or $checked.GetOwner([Security.Principal.SecurityIdentifier]).Value -ne $sid.Value) { throw 'Private directory ACL readback failed' }`;
  const executable = path.join(process.env.SystemRoot ?? 'C:\\Windows', 'System32/WindowsPowerShell/v1.0/powershell.exe');
  const result = spawnSync(executable, ['-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-EncodedCommand', Buffer.from(script, 'utf16le').toString('base64')], { windowsHide: true, env: { ...process.env, ORAFO_CAPTURE_PRIVATE_DIRECTORY: directory }, encoding: 'utf8', timeout: 30000 });
  if (result.status !== 0) fail('Private output ACL could not be established; no login sent');
}
function syncDirectory(directory) {
  let fd;
  try { fd = fs.openSync(directory, 'r'); fs.fsyncSync(fd); }
  catch (error) { if (!['EPERM', 'EACCES', 'EINVAL', 'EISDIR'].includes(error.code)) throw error; }
  finally { if (fd !== undefined) fs.closeSync(fd); }
}
async function boundedJSON(response) {
  if (!response.ok) fail(`HTTP ${response.status}; request was not retried`);
  if (!response.headers.get('content-type')?.includes('application/json')) fail('Expected a JSON response');
  const reader = response.body?.getReader(); if (!reader) fail('Missing response body');
  const chunks = []; let size = 0;
  while (true) {
    const item = await reader.read(); if (item.done) break;
    size += item.value.byteLength;
    if (size > 32 * 1024 * 1024) { await reader.cancel(); fail('Response exceeds 32 MiB'); }
    chunks.push(item.value);
  }
  const bytes = Buffer.concat(chunks);
  let data;
  try { data = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes)); }
  catch { fail('Invalid JSON response; response text was suppressed'); }
  return { bytes, data };
}

// The sole write HTTP operation is one existing-account local auth/login.
// Every project/runtime operation is GET, with no retries or redirect following.
export async function captureFilmReceipts({ origin, identityFile, project, branch, out, fetchImpl = fetch }) {
  const url = new URL(origin);
  if (!['http:', 'https:'].includes(url.protocol) || !['localhost', '127.0.0.1', '[::1]'].includes(url.hostname) || url.username || url.password || url.search || url.hash || url.pathname !== '/') fail('Origin must be a local loopback origin');
  origin = url.origin;
  if (!UUID.test(project ?? '') || !UUID.test(branch ?? '')) fail('Explicit project and branch UUIDs are required');
  out = path.resolve(out); identityFile = path.resolve(identityFile);
  const local = absolute => absolute.split(path.sep).includes('.local');
  if (!local(out) || !local(identityFile)) fail('Identity and output must stay in .local private storage');
  if (fs.existsSync(out)) fail('Output already exists; refusing overwrite');
  noLinks(path.dirname(out)); noLinks(identityFile);
  const info = fs.statSync(identityFile);
  if (!info.isFile() || info.size > 16384) fail('Identity must be a bounded regular file');
  let identity;
  try { identity = JSON.parse(fs.readFileSync(identityFile, 'utf8')); }
  catch { fail('Invalid private identity JSON; file contents were suppressed'); }
  if (!object(identity) || Object.keys(identity).some(key => !['name', 'password', 'workspaceId'].includes(key)) || typeof identity.name !== 'string' || !identity.name || typeof identity.password !== 'string' || identity.password.length < 10 || identity.password.length > 1024 || identity.workspaceId != null && !UUID.test(identity.workspaceId)) fail('Identity must contain only existing-account name/password and optional workspaceId');
  privateDirectory(out);
  const files = [], rows = [], counts = {}, pendingReconciliation = [];
  let cookie, cookieValue, csrf, loginSent = false, workspaceId;
  const secrets = [identity.password];
  function save(name, bytes) {
    for (const secret of secrets) if (secret && bytes.includes(Buffer.from(secret))) fail('Response contains an authentication secret; nothing from this response was stored');
    const filename = path.join(out, name); fs.mkdirSync(path.dirname(filename), { recursive: true, mode: 0o700 });
    const fd = fs.openSync(filename, 'wx', 0o600);
    try { fs.writeFileSync(fd, bytes); fs.fsyncSync(fd); } finally { fs.closeSync(fd); }
    const digest = sha(bytes);
    if (sha(fs.readFileSync(filename)) !== digest) fail('Receipt readback digest mismatch');
    syncDirectory(path.dirname(filename));
    const entry = { path: name.replaceAll(path.sep, '/'), size: bytes.length, sha256: digest }; files.push(entry); return entry;
  }
  async function request(method, relative, body) {
    if (method === 'POST') {
      if (relative !== '/auth/login' || loginSent) fail('Only a single local auth/login POST is permitted');
      loginSent = true;
    } else if (method !== 'GET' || body !== undefined) fail('Runtime capture is GET-only');
    const headers = { Accept: 'application/json', ...(cookie ? { Cookie: cookie } : {}), ...(body ? { 'Content-Type': 'application/json' } : {}) };
    let response;
    try { response = await fetchImpl(`${origin}/api/v1${relative}`, { method, headers, redirect: 'manual', signal: AbortSignal.timeout(30000), ...(body ? { body: JSON.stringify(body) } : {}) }); }
    catch { fail(`${method === 'POST' ? 'Login' : 'Read'} request interrupted; no retry was sent`); }
    const value = await boundedJSON(response);
    return { ...value, response };
  }
  function preserve(name, value) {
    const raw = save(`${name}.raw.json`, value.bytes);
    const canonical = save(`${name}.json`, Buffer.from(JSON.stringify(value.data)));
    return { raw, canonical };
  }
  function scope(run) {
    if (!object(run) || !UUID.test(run.id ?? '') || !states.has(run.state) || run.scope?.projectId !== project || run.scope?.branchId !== branch || workspaceId && run.scope.workspaceId !== workspaceId) fail('Run identity/state/project/branch/workspace mismatch');
  }
  try {
    const login = await request('POST', '/auth/login', identity);
    const cookies = login.response.headers.getSetCookie?.() ?? [login.response.headers.get('set-cookie') ?? ''];
    const match = cookies.map(value => /(?:^|[,;]\s*)orafo_session=([^;,\s]+)/.exec(value)).find(Boolean);
    csrf = login.data?.csrfToken;
    if (!match || typeof csrf !== 'string' || !csrf) fail('Login did not return the existing-account session');
    cookieValue = match[1]; cookie = `orafo_session=${cookieValue}`; secrets.push(cookieValue, csrf);
    workspaceId = login.data.workspace?.id;
    const snapshot = await request('GET', `/projects/${project}?${new URLSearchParams({ branchId: branch })}`);
    if (snapshot.data?.project?.id !== project || snapshot.data.project.branchId !== branch || workspaceId && snapshot.data.project.workspaceId !== workspaceId) fail('Snapshot project/branch/workspace mismatch');
    preserve('snapshot-before', snapshot);
    let cursor = ''; const cursors = new Set(), ids = new Set(); const listed = [];
    for (let page = 0; ; page++) {
      if (page >= 1000 || cursors.has(cursor)) fail('Repeated cursor or excessive Run pages'); cursors.add(cursor);
      const query = new URLSearchParams({ projectId: project, branchId: branch, limit: '100', ...(cursor ? { cursor } : {}) });
      const response = await request('GET', `/runtime/runs?${query}`);
      if (!Array.isArray(response.data?.runs)) fail('Invalid Run list');
      for (const run of response.data.runs) { scope(run); if (ids.has(run.id)) fail('Duplicate Run across pages'); ids.add(run.id); listed.push(run.id); }
      preserve(`pages/${String(page).padStart(4, '0')}`, response);
      const next = response.data.nextCursor;
      if (next == null || next === '') break;
      if (typeof next !== 'string' || next.length > 8192) fail('Invalid Run cursor'); cursor = next;
    }
    for (const id of listed) {
      const base = `/runtime/runs/${id}`, response = await request('GET', base); scope(response.data);
      if (response.data.id !== id) fail('Requested original Run identity changed');
      const saved = preserve(`runs/${id}/run`, response), run = response.data;
      const row = { id, state: run.state, step: run.step, modality: run.modality, responseSHA256: saved.canonical.sha256, canonicalFile: saved.canonical.path, rawFile: saved.raw.path };
      counts[run.state] = (counts[run.state] ?? 0) + 1; rows.push(row);
      if (run.state === 'waiting_external') pendingReconciliation.push({ runId: id, originalState: run.state, reconciliation: 'pending', dispatchAllowed: false });
      for (const kind of ['attempts', 'inputs']) {
        const receipt = await request('GET', `${base}/${kind}`), values = receipt.data?.[kind];
        if (!Array.isArray(values) || values.some(value => value.runId !== id)) fail(`Original ${kind} identity mismatch`);
        preserve(`runs/${id}/${kind}`, receipt);
      }
      let after = 0; const seenEvents = new Set();
      for (let page = 0; ; page++) {
        if (page >= 1000) fail('Excessive event pages');
        const receipt = await request('GET', `${base}/events?after=${after}`), events = receipt.data?.events;
        if (!Array.isArray(events)) fail('Invalid event page');
        let last = after;
        for (const event of events) {
          if (event.runId !== id || !Number.isSafeInteger(event.seq) || event.seq <= last || !event.eventId || seenEvents.has(event.eventId)) fail('Repeated or foreign event cursor');
          last = event.seq; seenEvents.add(event.eventId);
        }
        preserve(`runs/${id}/events-${String(page).padStart(4, '0')}`, receipt);
        if (events.length < 500) break;
        after = last;
      }
    }
    const end = await request('GET', `/projects/${project}?${new URLSearchParams({ branchId: branch })}`);
    if (end.data?.project?.id !== project || end.data.project.branchId !== branch || workspaceId && end.data.project.workspaceId !== workspaceId) fail('Final snapshot scope mismatch');
    preserve('snapshot-after', end);
    const handoff = { schemaVersion: 1, checkedAt: new Date().toISOString(), projectId: project, branchId: branch, counts, rows, pendingReconciliation,
      captureComplete: true, allObservedRunsTerminal: rows.every(row => terminal.has(row.state)), fullFilmAccepted: false, dispatchAllowed: false,
      note: 'Read-only observations, not a frozen database transaction or proof of film completion. Unknown original requests remain pending; no generation, resume, account creation or retry was sent.' };
    const handoffFile = save('handoff.json', Buffer.from(JSON.stringify(handoff, null, 2) + '\n'));
    const summary = { schemaVersion: 1, checkedAt: handoff.checkedAt, projectId: project, branchId: branch, captureComplete: true, runCount: rows.length, counts,
      textRunCount: rows.filter(row => row.modality === 'text').length, pendingReconciliation: pendingReconciliation.length, allObservedRunsTerminal: handoff.allObservedRunsTerminal,
      fullFilmAccepted: false, dispatchAllowed: false, loginPOSTs: 1, otherPOSTs: 0, retries: 0, handoffSHA256: handoffFile.sha256, files };
    save('summary.json', Buffer.from(JSON.stringify(summary, null, 2) + '\n'));
    save('CAPTURE_COMPLETE.tmp', Buffer.from(JSON.stringify({ handoffSHA256: handoffFile.sha256 }) + '\n'));
    fs.renameSync(path.join(out, 'CAPTURE_COMPLETE.tmp'), path.join(out, 'CAPTURE_COMPLETE'));
    syncDirectory(out);
    return { output: out, captureComplete: true, runCount: rows.length, counts, textRunCount: summary.textRunCount, pendingReconciliation: pendingReconciliation.length, allObservedRunsTerminal: handoff.allObservedRunsTerminal, handoffSHA256: handoffFile.sha256, savedFileCount: files.length };
  } catch (error) {
    // Deliberately omit exception bodies, which could originate in auth/provider
    // JSON. A partial capture never receives a completed handoff or marker.
    const message = String(error.message ?? 'Capture failed');
    if (secrets.some(secret => secret && message.includes(secret))) throw new Error('Capture failed; authentication values suppressed');
    throw error;
  } finally { cookie = undefined; cookieValue = undefined; csrf = undefined; }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const args = process.argv.slice(2), allowed = new Set(['--origin', '--identity-file', '--project', '--branch', '--out']), options = {};
    if (args.length !== 10) fail('Usage: --origin LOOPBACK_ORIGIN --identity-file PRIVATE_JSON --project UUID --branch UUID --out NEW_PRIVATE_DIRECTORY');
    for (let index = 0; index < args.length; index += 2) { const key = args[index]; if (!allowed.has(key) || Object.hasOwn(options, key) || !args[index + 1]) fail('Invalid or duplicate argument'); options[key] = args[index + 1]; }
    const result = await captureFilmReceipts({ origin: options['--origin'], identityFile: options['--identity-file'], project: options['--project'], branch: options['--branch'], out: options['--out'] });
    process.stdout.write(JSON.stringify(result, null, 2) + '\n');
  } catch (error) { process.stderr.write(`Receipt capture rejected: ${error.message}\n`); process.exitCode = 1; }
}
